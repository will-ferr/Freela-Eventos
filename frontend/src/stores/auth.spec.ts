import { beforeEach, describe, expect, it, vi } from 'vitest'
import { createPinia, setActivePinia } from 'pinia'

const post = vi.fn()
const setAccessToken = vi.fn()
vi.mock('@/services/http', () => ({
  http: { post: (...a: unknown[]) => post(...a) },
  onSession: vi.fn(),
  refreshSession: vi.fn(async () => null),
  setAccessToken: (t: string | null) => setAccessToken(t),
}))

const { useAuthStore } = await import('./auth')

const session = {
  access_token: 'tok',
  expires_in: 900,
  user: { id: '1', email: 'a@b.co', name: 'Ana', role: 'freelancer', status: 'active', email_verified: true, mfa_enabled: true },
}

describe('auth store — login em duas etapas', () => {
  beforeEach(() => {
    setActivePinia(createPinia())
    post.mockReset()
    setAccessToken.mockReset()
  })

  it('login sem MFA abre a sessão direto', async () => {
    post.mockResolvedValueOnce({ data: { ...session, user: { ...session.user, mfa_enabled: false } } })
    const auth = useAuthStore()
    expect(await auth.login('a@b.co', 'x')).toBeNull()
    expect(auth.isAuthenticated).toBe(true)
    expect(setAccessToken).toHaveBeenCalledWith('tok')
  })

  it('com MFA devolve o desafio e só autentica após o código', async () => {
    post.mockResolvedValueOnce({ data: { mfa_required: true, mfa_token: 'desafio' } })
    const auth = useAuthStore()
    const challenge = await auth.login('a@b.co', 'x')

    expect(challenge).toEqual({ mfaToken: 'desafio' })
    expect(auth.isAuthenticated).toBe(false)
    expect(setAccessToken).not.toHaveBeenCalled()

    post.mockResolvedValueOnce({ data: session })
    await auth.completeMfa('desafio', '123456')
    expect(post).toHaveBeenLastCalledWith('/auth/mfa', { mfa_token: 'desafio', code: '123456' })
    expect(auth.user?.mfa_enabled).toBe(true)
  })

  it('patchUser atualiza campos sem perder a sessão', () => {
    const auth = useAuthStore()
    auth.apply(session as never)
    auth.patchUser({ mfa_enabled: false })
    expect(auth.user).toMatchObject({ name: 'Ana', mfa_enabled: false })
  })
})
