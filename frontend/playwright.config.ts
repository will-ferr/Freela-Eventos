import { defineConfig, devices } from '@playwright/test'

/**
 * Testes E2E contra a stack em execução (docker compose up):
 *   E2E_BASE_URL (padrão http://localhost:8000) e MAILPIT_URL (padrão http://localhost:8025).
 *
 * Os fluxos criam contas novas a cada execução (e-mails únicos), então podem
 * rodar quantas vezes for preciso no mesmo banco.
 */
export default defineConfig({
  testDir: './e2e',
  timeout: 60_000,
  expect: { timeout: 10_000 },
  fullyParallel: false,
  workers: 1,
  retries: process.env.CI ? 1 : 0,
  reporter: process.env.CI ? [['list'], ['html', { open: 'never' }]] : 'list',
  use: {
    baseURL: process.env.E2E_BASE_URL ?? 'http://localhost:8000',
    locale: 'pt-BR',
    timezoneId: 'America/Sao_Paulo',
    trace: 'retain-on-failure',
    screenshot: 'only-on-failure',
  },
  projects: [
    { name: 'desktop', use: { ...devices['Desktop Chrome'] }, testIgnore: /mobile\.spec\.ts/ },
    { name: 'mobile', use: { ...devices['Pixel 7'] }, testMatch: /mobile\.spec\.ts/ },
  ],
})
