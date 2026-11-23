import { createHmac } from 'node:crypto'
import { expect, type APIRequestContext, type Page } from '@playwright/test'

export const MAILPIT = process.env.MAILPIT_URL ?? 'http://localhost:8025'
export const PASSWORD = 'Senha12345'

let seq = 0
/** E-mail único por execução (o banco pode ter dados de execuções anteriores). */
export function uniqueEmail(prefix: string) {
  return `${prefix}.${Date.now().toString(36)}${(seq++).toString(36)}@e2e.workevent.local`
}

// ---------------- Mailpit (caixa de e-mail de teste) ----------------

interface MailSummary {
  ID: string
  Subject: string
  Created: string
}

/** Espera chegar um e-mail para `to` com o assunto e devolve o link com token. */
export async function linkFromEmail(request: APIRequestContext, to: string, subject: RegExp): Promise<string> {
  let link = ''
  await expect
    .poll(
      async () => {
        const res = await request.get(`${MAILPIT}/api/v1/search`, { params: { query: `to:"${to}"` } })
        const { messages } = (await res.json()) as { messages: MailSummary[] }
        const msg = messages.find((m) => subject.test(m.Subject))
        if (!msg) return ''
        const full = await (await request.get(`${MAILPIT}/api/v1/message/${msg.ID}`)).json()
        link = (full.Text as string).match(/https?:\/\/\S+token=[\w-]+/)?.[0] ?? ''
        return link
      },
      { message: `e-mail "${subject}" para ${to}`, timeout: 15_000 },
    )
    .not.toBe('')
  // Os links apontam para APP_PUBLIC_URL; nos testes, usamos o caminho relativo.
  const url = new URL(link)
  return url.pathname + url.search
}

// ---------------- API (preparação de cenário) ----------------

export interface ApiUser {
  email: string
  token: string
  id: string
}

/** Cadastra pela API e confirma o e-mail pelo link recebido no Mailpit. */
export async function apiUser(request: APIRequestContext, role: 'contractor' | 'freelancer', name: string): Promise<ApiUser> {
  const email = uniqueEmail(role)
  const reg = await request.post('/api/v1/auth/register', { data: { name, email, password: PASSWORD, role } })
  expect(reg.status(), await reg.text()).toBe(201)
  const link = await linkFromEmail(request, email, /Confirme seu e-mail/)
  const token = new URL(link, 'http://x').searchParams.get('token')
  expect((await request.post('/api/v1/auth/verify-email', { data: { token } })).status()).toBe(204)
  const login = await request.post('/api/v1/auth/login', { data: { email, password: PASSWORD } })
  const body = await login.json()
  return { email, token: body.access_token, id: body.user.id }
}

export async function api<T = Record<string, unknown>>(request: APIRequestContext, user: ApiUser, method: 'GET' | 'POST', path: string, data?: unknown): Promise<T> {
  const res = await request.fetch(`/api/v1${path}`, { method, data, headers: { Authorization: `Bearer ${user.token}` } })
  expect(res.ok(), `${method} ${path}: ${res.status()} ${await res.text()}`).toBeTruthy()
  return (await res.json()) as T
}

/** Contratante com estabelecimento, evento daqui a 3 dias e uma vaga aberta. */
export async function contractorWithOpportunity(request: APIRequestContext, title: string) {
  const contractor = await apiUser(request, 'contractor', 'Bar E2E')
  const cats = await api<{ id: string; slug: string }[]>(request, contractor, 'GET', '/categories')
  const est = await api<{ id: string }>(request, contractor, 'POST', '/establishments', {
    name: 'Bar E2E', kind: 'bar', street: 'Rua dos Testes', number: '42', city: 'São Paulo', state: 'SP',
  })
  const start = new Date(Date.now() + 3 * 24 * 3600_000)
  start.setUTCHours(23, 0, 0, 0)
  const end = new Date(start.getTime() + 5 * 3600_000)
  const event = await api<{ id: string }>(request, contractor, 'POST', '/events', {
    establishment_id: est.id, name: 'Festa E2E', starts_at: start.toISOString(), ends_at: end.toISOString(),
  })
  const opp = await api<{ id: string }>(request, contractor, 'POST', '/opportunities', {
    event_id: event.id, category_id: cats.find((c) => c.slug === 'bartender')!.id, title,
    description: 'Drinks clássicos e atendimento no balcão.', slots: 1, pay_amount_cents: 4500, pay_type: 'hourly',
  })
  return { contractor, eventId: event.id, opportunityId: opp.id }
}

// ---------------- UI ----------------

export async function loginUI(page: Page, email: string, password = PASSWORD) {
  await page.goto('/entrar')
  await page.getByLabel('E-mail').fill(email)
  await page.getByLabel('Senha').fill(password)
  await page.getByRole('button', { name: 'Entrar' }).click()
}

// ---------------- TOTP (RFC 6238), igual ao app autenticador ----------------

function base32Decode(s: string): Buffer {
  const alphabet = 'ABCDEFGHIJKLMNOPQRSTUVWXYZ234567'
  let bits = ''
  for (const ch of s.replace(/=+$/, '').toUpperCase()) bits += alphabet.indexOf(ch).toString(2).padStart(5, '0')
  const bytes = bits.match(/.{8}/g) ?? []
  return Buffer.from(bytes.map((b) => parseInt(b, 2)))
}

export function totp(secret: string, at = Date.now()): string {
  const counter = Buffer.alloc(8)
  counter.writeBigUInt64BE(BigInt(Math.floor(at / 1000 / 30)))
  const mac = createHmac('sha1', base32Decode(secret)).update(counter).digest()
  const off = mac[mac.length - 1]! & 0x0f
  const v = (mac.readUInt32BE(off) & 0x7fffffff) % 1_000_000
  return v.toString().padStart(6, '0')
}
