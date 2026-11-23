import axios, { AxiosError, type AxiosResponse, type InternalAxiosRequestConfig } from 'axios'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'

type Handler = (config: InternalAxiosRequestConfig) => { status: number; data: unknown }

/** Adapter falso: responde por rota e registra as chamadas (com o Authorization usado). */
function fakeServer(handler: Handler) {
  const calls: { url: string; auth: string | undefined }[] = []
  axios.defaults.adapter = async (config) => {
    calls.push({ url: config.url ?? '', auth: config.headers?.Authorization as string | undefined })
    await new Promise((r) => setTimeout(r, 1))
    const { status, data } = handler(config)
    const res: AxiosResponse = { status, data, statusText: '', headers: {}, config }
    if (status >= 400) throw new AxiosError('fail', 'ERR_BAD_RESPONSE', config, null, res)
    return res
  }
  return calls
}

const expired = { status: 401, data: { error: { code: 'TOKEN_EXPIRED', message: 'expirado' } } }
const session = (token: string) => ({
  status: 200,
  data: { access_token: token, expires_in: 900, user: { id: '1', email: 'a@b.c', name: 'A', role: 'freelancer', status: 'active' } },
})

async function load() {
  vi.resetModules()
  return import('./http')
}

describe('http — sessão e refresh', () => {
  const original = axios.defaults.adapter
  beforeEach(() => vi.useRealTimers())
  afterEach(() => {
    axios.defaults.adapter = original
  })

  it('envia o access token em memória como Bearer', async () => {
    const calls = fakeServer(() => ({ status: 200, data: {} }))
    const mod = await load()
    mod.setAccessToken('abc')
    await mod.http.get('/me')
    expect(calls[0]!.auth).toBe('Bearer abc')
  })

  it('várias requisições expiradas disparam UM refresh e são repetidas com o token novo', async () => {
    const calls = fakeServer((c) => {
      if (c.url === '/auth/refresh') return session('novo')
      return c.headers.Authorization === 'Bearer novo' ? { status: 200, data: { ok: c.url } } : expired
    })
    const mod = await load()
    const refreshed = vi.fn()
    mod.onSession({ lost: vi.fn(), refreshed })
    mod.setAccessToken('velho')

    const results = await Promise.all([mod.http.get('/a'), mod.http.get('/b'), mod.http.get('/c')])

    expect(results.map((r) => r.data.ok)).toEqual(['/a', '/b', '/c'])
    expect(calls.filter((c) => c.url === '/auth/refresh')).toHaveLength(1)
    expect(refreshed).toHaveBeenCalledOnce()
  })

  it('se o refresh falhar, avisa que a sessão caiu e rejeita com ApiError', async () => {
    fakeServer((c) => (c.url === '/auth/refresh' ? { status: 401, data: { error: { code: 'NOT_AUTHENTICATED' } } } : expired))
    const mod = await load()
    const lost = vi.fn()
    mod.onSession({ lost, refreshed: vi.fn() })
    mod.setAccessToken('velho')

    await expect(mod.http.get('/me')).rejects.toMatchObject({ status: 401 })
    expect(lost).toHaveBeenCalled()
  })

  it('erro passageiro no refresh (429) tenta de novo em vez de derrubar a sessão', async () => {
    let refreshCalls = 0
    fakeServer((c) => {
      if (c.url === '/auth/refresh') {
        refreshCalls++
        return refreshCalls === 1 ? { status: 429, data: { error: { code: 'RATE_LIMITED' } } } : session('novo')
      }
      return { status: 200, data: {} }
    })
    const mod = await load()
    const lost = vi.fn()
    mod.onSession({ lost, refreshed: vi.fn() })

    expect(await mod.refreshSession()).toBe('novo')
    expect(refreshCalls).toBe(2)
    expect(lost).not.toHaveBeenCalled()
  })

  it('não tenta refresh em rotas de autenticação (login errado não vira loop)', async () => {
    const calls = fakeServer(() => ({ status: 401, data: { error: { code: 'INVALID_CREDENTIALS', message: 'x' } } }))
    const mod = await load()
    const lost = vi.fn()
    mod.onSession({ lost, refreshed: vi.fn() })

    await expect(mod.http.post('/auth/login', {})).rejects.toMatchObject({ code: 'INVALID_CREDENTIALS' })
    expect(calls).toHaveLength(1)
    expect(lost).not.toHaveBeenCalled()
  })

  it('não repete a mesma requisição duas vezes', async () => {
    const calls = fakeServer((c) => (c.url === '/auth/refresh' ? session('novo') : expired))
    const mod = await load()
    mod.onSession({ lost: vi.fn(), refreshed: vi.fn() })

    await expect(mod.http.get('/me')).rejects.toBeTruthy()
    expect(calls.filter((c) => c.url === '/me')).toHaveLength(2)
  })
})
