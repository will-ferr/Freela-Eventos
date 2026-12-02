import { expect, test } from '@playwright/test'
import { apiUser, loginUI } from './support'

// Uso típico do freelancer: celular. Menu em gaveta, sem rolagem horizontal.
test('navegação no celular', async ({ page, request }) => {
  const user = await apiUser(request, 'freelancer', 'Lia Mobile')
  await loginUI(page, user.email)
  await expect(page.getByRole('heading', { name: 'Painel' })).toBeVisible()

  const overflow = await page.evaluate(() => document.documentElement.scrollWidth - document.documentElement.clientWidth)
  expect(overflow).toBeLessThanOrEqual(0)

  // Abas inferiores ao alcance do polegar
  const tabs = page.getByRole('navigation', { name: 'Navegação rápida' })
  await tabs.getByRole('link', { name: 'Vagas' }).click()
  await expect(page).toHaveURL(/\/oportunidades/)
  await expect(tabs.getByRole('link', { name: 'Vagas' })).toHaveAttribute('aria-current', 'page')

  // "Mais" abre o menu completo
  await tabs.getByRole('button', { name: 'Mais' }).click()
  await page.getByRole('link', { name: 'Perfil profissional' }).click()
  await expect(page).toHaveURL(/\/perfil-profissional/)
  await expect(page.locator('#mobile-nav')).toHaveCount(0) // gaveta fechou
})
