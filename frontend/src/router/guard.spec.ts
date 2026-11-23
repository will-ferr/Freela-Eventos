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

  it('tenta restaurar a sessão uma vez e manda visitante para o login com "next"', async () => {
    await router.push('/financeiro')
    expect(router.currentRoute.value.name).toBe('login')
    expect(router.currentRoute.value.query.next).toBe('/financeiro')
    await router.push('/agenda')
    expect(refreshSession).toHaveBeenCalledTimes(1)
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
