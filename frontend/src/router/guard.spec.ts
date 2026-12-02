import { beforeEach, describe, expect, it, vi } from 'vitest'
import { createPinia, setActivePinia } from 'pinia'

window.scrollTo = vi.fn() as never // jsdom não implementa; o router chama via scrollBehavior
const refreshSession = vi.fn(async () => null)
vi.mock('@/services/http', () => ({
  http: { post: vi.fn() },
  onSession: vi.fn(),
  refreshSession: () => refreshSession(),
  setAccessToken: vi.fn(),
}))

const { router } = await import('./index')
const { useAuthStore } = await import('@/stores/auth')

function signIn(role: 'admin' | 'contractor' | 'freelancer') {
  const auth = useAuthStore()
  auth.ready = true
  auth.user = { id: '1', email: 'x@y.z', name: 'X', role, status: 'active', email_verified: true, mfa_enabled: false }
}

describe('guarda de rotas', () => {
  beforeEach(async () => {
    setActivePinia(createPinia())
    refreshSession.mockClear()
    await router.replace('/entrar')
  })

  it('com indício de sessão, tenta restaurar uma vez; sem sessão válida, manda ao login com "next"', async () => {
    document.cookie = 'we_session=1; path=/'
    setActivePinia(createPinia()) // store novo: restore ainda não rodou
    refreshSession.mockClear()
    try {
      await router.push('/financeiro')
      expect(router.currentRoute.value.name).toBe('login')
      expect(router.currentRoute.value.query.next).toBe('/financeiro')
      await router.push('/agenda')
      expect(refreshSession).toHaveBeenCalledTimes(1)
    } finally {
      document.cookie = 'we_session=; expires=Thu, 01 Jan 1970 00:00:00 GMT; path=/'
    }
  })

  it('visitante sem sessão não dispara refresh (nenhum 401 à toa)', async () => {
    setActivePinia(createPinia())
    refreshSession.mockClear()
    await router.push('/financeiro')
    expect(router.currentRoute.value.name).toBe('login')
    expect(refreshSession).not.toHaveBeenCalled()
  })

  it('usuário logado não vê a tela de login', async () => {
    signIn('freelancer')
    await router.push('/cadastro')
    expect(router.currentRoute.value.name).toBe('dashboard')
  })

  it('perfil sem permissão é redirecionado ao painel', async () => {
    signIn('freelancer')
    await router.push('/admin/usuarios')
    expect(router.currentRoute.value.name).toBe('dashboard')

    await router.push('/oportunidades')
    expect(router.currentRoute.value.name).toBe('opportunities')
  })

  it('admin acessa a área administrativa, mas não as telas exclusivas do freelancer', async () => {
    signIn('admin')
    await router.push('/admin/categorias')
    expect(router.currentRoute.value.name).toBe('admin-categories')
    await router.push('/candidaturas')
    expect(router.currentRoute.value.name).toBe('dashboard')
  })
})
