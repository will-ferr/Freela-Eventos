import { expect, test } from '@playwright/test'
import { contractorWithOpportunity, linkFromEmail, loginUI, PASSWORD, uniqueEmail } from './support'

/**
 * Jornada principal: freelancer se cadastra, confirma o e-mail, encontra a vaga e
 * se candidata; o contratante recebe o aviso em tempo real, aprova, e o trabalho
 * aparece na agenda do freelancer.
 */
test('contratação de ponta a ponta com notificação em tempo real', async ({ browser, request }) => {
  const title = `Bartender E2E ${Date.now().toString(36)}`
  const { contractor, opportunityId } = await contractorWithOpportunity(request, title)

  // ---- contratante acompanha os candidatos (stream de notificações aberto) ----
  const cctx = await browser.newContext()
  const cpage = await cctx.newPage()
  await loginUI(cpage, contractor.email)
  await expect(cpage.getByRole('heading', { name: 'Painel' })).toBeVisible()
  await cpage.goto(`/vagas/${opportunityId}/candidatos`)
  await expect(cpage.getByText('Nenhuma candidatura')).toBeVisible()

  // ---- freelancer: cadastro pela interface ----
  const fctx = await browser.newContext()
  const page = await fctx.newPage()
  const email = uniqueEmail('freela')
  await page.goto('/cadastro')
  await page.getByRole('radio', { name: /Sou profissional/ }).click()
  await page.getByLabel('Nome completo').fill('Fernanda E2E')
  await page.getByLabel('E-mail').fill(email)
  await page.getByLabel('Senha').fill(PASSWORD)
  await page.getByRole('button', { name: 'Criar conta' }).click()

  // Sem e-mail confirmado: aviso no topo e candidatura bloqueada pela API.
  await expect(page.getByText(/Confirme seu e-mail/)).toBeVisible()
  await page.goto(`/oportunidades/${opportunityId}`)
  await page.getByRole('button', { name: 'Candidatar-me' }).click()
  await expect(page.getByText(/Confirme seu e-mail para continuar/).first()).toBeVisible()

  // Confirma pelo link do e-mail (Mailpit) no mesmo navegador.
  await page.goto(await linkFromEmail(request, email, /Confirme seu e-mail/))
  await expect(page.getByRole('heading', { name: 'E-mail confirmado!' })).toBeVisible()
  await page.getByRole('link', { name: 'Ir para o painel' }).click()
  await expect(page.getByText(/Confirme seu e-mail \(/)).toHaveCount(0)

  // Busca a vaga e se candidata.
  // A busca lista vagas abertas (o banco de testes acumula vagas de outras execuções,
  // então abrimos a vaga criada por este teste pelo endereço).
  await page.goto('/oportunidades')
  await expect(page.getByText(/vaga\(s\) encontrada\(s\)/)).toBeVisible()
  await expect(page.getByRole('link', { name: /Bartender/ }).first()).toBeVisible()
  await page.goto(`/oportunidades/${opportunityId}`)
  await expect(page.getByRole('heading', { name: title })).toBeVisible()
  await page.getByLabel('Mensagem ao contratante (opcional)').fill('Trabalho com coquetelaria há 5 anos.')
  await page.getByRole('button', { name: 'Candidatar-me' }).click()
  await expect(page.getByText('Candidatura enviada').first()).toBeVisible()

  // ---- contratante: aviso chega sem recarregar (SSE) e a lista é atualizada ----
  await expect(cpage.getByText('Nova candidatura').first()).toBeVisible()
  await cpage.reload()
  await expect(cpage.getByRole('link', { name: 'Fernanda E2E' })).toBeVisible()
  await cpage.getByRole('button', { name: 'Aprovar' }).click()
  await expect(cpage.getByText('Profissional aprovado').first()).toBeVisible()

  // ---- freelancer: aprovado e escalado ----
  await expect(page.getByText(/Você foi aprovado\(a\)/).first()).toBeVisible() // aviso em tempo real
  await page.goto('/candidaturas')
  await expect(page.getByText('Aprovada').first()).toBeVisible()
  await page.goto('/')
  const upcoming = page.getByRole('listitem').filter({ hasText: title }) // próximos trabalhos
  await expect(upcoming).toBeVisible()
  await expect(upcoming).toContainText('Festa E2E')

  await cctx.close()
  await fctx.close()
})
