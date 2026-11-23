import { expect, test } from '@playwright/test'
import { apiUser, loginUI } from './support'

// Uso típico do freelancer: celular. Menu em gaveta, sem rolagem horizontal.
test('navegação no celular', async ({ page, request }) => {
  const user = await apiUser(request, 'freelancer', 'Lia Mobile')
  await loginUI(page, user.email)
  await expect(page.getByRole('heading', { name: 'Painel' })).toBeVisible()

  const overflow = await page.evaluate(() => document.documentElement.scrollWidth - document.documentElement.clientWidth)
  expect(overflow).toBeLessThanOrEqual(0)

  await page.getByRole('button', { name: 'Abrir menu' }).click()
  await page.getByRole('link', { name: 'Oportunidades', exact: true }).click()
  await expect(page).toHaveURL(/\/oportunidades/)
  await expect(page.getByRole('button', { name: 'Abrir menu' })).toBeVisible() // gaveta fechou
})
