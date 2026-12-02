import { expect, test } from '@playwright/test'
import { apiUser, linkFromEmail, loginUI, PASSWORD, totp } from './support'

test('recuperação de senha pelo e-mail', async ({ page, request }) => {
  const user = await apiUser(request, 'freelancer', 'Rita Esquecida')

  await page.goto('/entrar')
  await page.getByRole('link', { name: 'Esqueci minha senha' }).click()
  await page.getByLabel('E-mail').fill(user.email)
  await page.getByRole('button', { name: 'Enviar link' }).click()
  await expect(page.getByRole('heading', { name: 'Confira seu e-mail' })).toBeVisible()

  await page.goto(await linkFromEmail(request, user.email, /Redefinição de senha/))
  await page.getByLabel('Nova senha').fill('NovaSenha987')
  await page.getByLabel('Repita a senha').fill('NovaSenha987')
  await page.getByRole('button', { name: 'Salvar nova senha' }).click()
  await expect(page).toHaveURL(/\/entrar/)

  await loginUI(page, user.email, PASSWORD)
  await expect(page.getByRole('alert')).toContainText('E-mail ou senha incorretos')
  await loginUI(page, user.email, 'NovaSenha987')
  await expect(page.getByRole('heading', { name: 'Painel' })).toBeVisible()
})

test('verificação em duas etapas: ativar, entrar com código e com código de recuperação', async ({ page, request }) => {
  const user = await apiUser(request, 'contractor', 'Tiago Seguro')
  await loginUI(page, user.email)
  await expect(page.getByRole('heading', { name: 'Painel' })).toBeVisible()
  await page.getByRole('link', { name: 'Minha conta' }).click()

  await page.getByRole('button', { name: 'Ativar' }).click()
  const dialog = page.getByRole('dialog')
  await dialog.getByLabel('Senha').fill(PASSWORD)
  await dialog.getByRole('button', { name: 'Continuar' }).click()
  await expect(dialog.getByAltText('QR code para o app autenticador')).toBeVisible()
  await dialog.getByText('Não consegue escanear? Digite a chave').click()
  const secret = (await dialog.locator('code').textContent())!.trim()
  await dialog.getByLabel(/código de 6 dígitos/).fill(totp(secret))
  await dialog.getByRole('button', { name: 'Ativar' }).click()

  const codes = dialog.locator('ul li')
  await expect(codes).toHaveCount(10)
  const recovery = (await codes.first().textContent())!.trim()
  await dialog.getByRole('button', { name: 'Já guardei os códigos' }).click()
  await expect(page.getByText('Verificação em duas etapas ativa', { exact: true })).toBeVisible()

  // Novo login pede o código do app (o código anterior não serve de novo: espera a próxima janela).
  await page.getByRole('button', { name: 'Menu da conta' }).click()
  await page.getByRole('menuitem', { name: 'Sair' }).click()
  await loginUI(page, user.email)
  await expect(page.getByRole('heading', { name: 'Verificação em duas etapas' })).toBeVisible()
  await page.getByLabel('Código').fill('000000')
  await page.getByRole('button', { name: 'Confirmar' }).click()
  await expect(page.getByRole('alert')).toContainText('Código inválido')
  await page.getByRole('button', { name: 'Perdi o acesso ao app' }).click()
  await page.getByLabel('Código de recuperação').fill(recovery)
  await page.getByRole('button', { name: 'Confirmar' }).click()
  await expect(page.getByRole('heading', { name: 'Painel' })).toBeVisible()

  await page.getByRole('link', { name: 'Minha conta' }).click()
  await expect(page.getByText('9 código(s) de recuperação disponíveis.')).toBeVisible()
})
