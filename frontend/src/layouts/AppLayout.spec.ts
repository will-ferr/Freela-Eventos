import { beforeEach, describe, expect, it, vi } from 'vitest'

// Sem rede nos testes de layout: o sino de notificações chamaria a API de verdade.
vi.mock('@/services/api', () => ({
  platformApi: {
    unreadCount: vi.fn(async () => ({ unread: 0 })),
    streamTicket: vi.fn(async () => ({ ticket: 't' })),
    notifications: vi.fn(async () => ({ items: [], total: 0, limit: 8, offset: 0 })),
    markRead: vi.fn(),
  },
  securityApi: { resendVerification: vi.fn() },
}))
import { flushPromises, mount } from '@vue/test-utils'
import { createPinia } from 'pinia'
import { defineComponent } from 'vue'
import { createMemoryHistory, createRouter } from 'vue-router'
import AppLayout from './AppLayout.vue'
import { useAuthStore } from '@/stores/auth'

const Stub = defineComponent({ template: '<p>conteúdo</p>' })

function setup() {
  const router = createRouter({
    history: createMemoryHistory(),
    routes: [
      {
        path: '/',
        component: AppLayout,
        children: [
          { path: 'status', component: Stub, meta: { title: 'Status do sistema' } },
          { path: 'outra', component: Stub, meta: { title: 'Outra' } },
          { path: ':rest(.*)*', component: Stub, meta: { title: 'Outras telas' } },
        ],
      },
    ],
  })
  return { router, pinia: createPinia() }
}

describe('AppLayout', () => {
  beforeEach(() => {
    localStorage.clear()
    document.documentElement.classList.remove('dark')
  })

  it('exibe o título da rota e o conteúdo da página', async () => {
    const { router, pinia } = setup()
    await router.push('/status')
    const w = mount({ template: '<RouterView />' }, { global: { plugins: [router, pinia] } })
    await flushPromises()

    expect(w.find('header h1').text()).toBe('Status do sistema')
    expect(w.text()).toContain('conteúdo')
  })

  it('abre o menu mobile e fecha ao navegar', async () => {
    const { router, pinia } = setup()
    await router.push('/status')
    const w = mount({ template: '<RouterView />' }, { global: { plugins: [router, pinia] } })
    await flushPromises()

    const open = w.find('button[aria-label="Abrir menu"]')
    expect(open.attributes('aria-expanded')).toBe('false')
    await open.trigger('click')
    expect(w.find('#mobile-nav').exists()).toBe(true)

    await router.push('/outra')
    await flushPromises()
    expect(w.find('#mobile-nav').exists()).toBe(false)
  })

  it('alterna o tema pelo menu da conta', async () => {
    localStorage.setItem('workevent:theme', 'light')
    const { router, pinia } = setup()
    useAuthStore(pinia).apply({ access_token: 't', expires_in: 900, user: { id: '1', email: 'a@b.co', name: 'Ana Lima', role: 'freelancer', status: 'active', email_verified: true, mfa_enabled: false } })
    await router.push('/status')
    const w = mount({ template: '<RouterView />' }, { global: { plugins: [router, pinia] }, attachTo: document.body })
    await flushPromises()

    await w.find('button[aria-label="Menu da conta"]').trigger('click')
    expect(w.find('[role="menu"]').text()).toContain('a@b.co')
    const toggle = w.findAll('[role="menuitem"]').find((b) => b.text().includes('Tema escuro'))!
    await toggle.trigger('click')
    expect(document.documentElement.classList.contains('dark')).toBe(true)
    w.unmount()
  })

  it('barra inferior mostra as abas do perfil e o "Mais" abre o menu completo', async () => {
    const { router, pinia } = setup()
    useAuthStore(pinia).apply({ access_token: 't', expires_in: 900, user: { id: '1', email: 'c@b.co', name: 'Bar', role: 'contractor', status: 'active', email_verified: true, mfa_enabled: false } })
    await router.push('/status')
    const w = mount({ template: '<RouterView />' }, { global: { plugins: [router, pinia] } })
    await flushPromises()

    const tabs = w.find('nav[aria-label="Navegação rápida"]')
    expect(tabs.text()).toContain('Eventos')
    expect(tabs.text()).not.toContain('Vagas')
    await tabs.findAll('button').at(-1)!.trigger('click')
    expect(w.find('#mobile-nav').exists()).toBe(true)
  })
})
