import AxeBuilder from '@axe-core/playwright'
import { expect, test, type Page } from '@playwright/test'
import { api, contractorWithOpportunity, apiUser, loginUI } from './support'

/**
 * Auditoria de acessibilidade (axe-core, WCAG 2.1 A/AA) nas telas principais, nos
 * temas claro e escuro. Falha com qualquer violação "serious" ou "critical" e lista todas.
 */
async function audit(page: Page, name: string, found: string[]) {
  // Sem "networkidle": o stream de notificações (SSE) mantém uma conexão aberta.
  await page.waitForLoadState('domcontentloaded')
  // (waitForFunction usa eval, bloqueado pela nossa CSP — ótimo sinal; usamos locator.)
  await expect(page.locator('.animate-pulse, [aria-busy="true"]')).toHaveCount(0, { timeout: 15_000 })
  await page.waitForTimeout(300) // transição de página
  const { violations } = await new AxeBuilder({ page }).withTags(['wcag2a', 'wcag2aa', 'wcag21a', 'wcag21aa']).analyze()
  for (const v of violations.filter((x) => x.impact === 'serious' || x.impact === 'critical')) {
    for (const n of v.nodes.slice(0, 5)) {
      const why = (n.any[0]?.message ?? n.failureSummary ?? '').split(String.fromCharCode(10))[0]
      found.push(`[${name}] ${v.id}: ${n.target.join(' ')} — ${why} — ${n.html.slice(0, 90)}`)
    }
  }
}

for (const theme of ['light', 'dark'] as const) {
  test.describe(`acessibilidade — tema ${theme === 'light' ? 'claro' : 'escuro'}`, () => {
    test.beforeEach(async ({ page }) => {
      await page.addInitScript((t) => localStorage.setItem('workevent:theme', t), theme)
    })

    test('telas públicas', async ({ page }) => {
      const found: string[] = []
      for (const [path, name] of [['/entrar', 'login'], ['/cadastro', 'cadastro'], ['/esqueci-senha', 'esqueci a senha']]) {
        await page.goto(path)
        await audit(page, name, found)
      }
      expect(found, found.join(String.fromCharCode(10))).toEqual([])
    })

    test('telas do freelancer', async ({ page, request }) => {
      const found: string[] = []
      const { opportunityId } = await contractorWithOpportunity(request, 'Bartender acessível')
      const f = await apiUser(request, 'freelancer', 'Fabi Acessível')
      await loginUI(page, f.email)
      await page.waitForURL((u) => u.pathname === '/') // login concluído
      for (const [path, name] of [
        ['/', 'painel'],
        ['/oportunidades', 'oportunidades'],
        [`/oportunidades/${opportunityId}`, 'detalhe da vaga'],
        ['/agenda', 'agenda'],
        ['/perfil-profissional', 'perfil profissional'],
        ['/conta', 'minha conta'],
      ]) {
        await page.goto(path)
        await audit(page, name, found)
      }
      expect(found, found.join(String.fromCharCode(10))).toEqual([])
    })

    test('telas do contratante', async ({ page, request }) => {
      const found: string[] = []
      const { contractor, eventId, opportunityId } = await contractorWithOpportunity(request, 'Garçom acessível')
      const f = await apiUser(request, 'freelancer', 'Candidato Acessível')
      await api(request, f, 'POST', `/opportunities/${opportunityId}/applications`, { message: 'Tenho experiência.' })
      await loginUI(page, contractor.email)
      await page.waitForURL((u) => u.pathname === '/') // login concluído
      for (const [path, name] of [
        ['/', 'painel'],
        ['/eventos', 'eventos'],
        [`/eventos/${eventId}`, 'detalhe do evento'],
        [`/vagas/${opportunityId}/candidatos`, 'candidatos'],
        ['/financeiro', 'financeiro'],
        ['/estabelecimentos', 'estabelecimentos'],
      ]) {
        await page.goto(path)
        await audit(page, name, found)
      }
      // Diálogo aberto também precisa passar (foco, rótulos, contraste).
      await page.goto(`/eventos/${eventId}`)
      await page.getByRole('button', { name: 'Nova vaga' }).click()
      await expect(page.getByRole('dialog')).toBeVisible()
      await audit(page, 'diálogo de nova vaga', found)
      expect(found, found.join(String.fromCharCode(10))).toEqual([])
    })
  })
}
