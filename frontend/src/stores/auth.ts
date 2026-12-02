import { defineStore } from 'pinia'
import { computed, ref } from 'vue'
import { http, onSession, refreshSession, setAccessToken, type SessionResponse } from '@/services/http'

export type Role = 'admin' | 'contractor' | 'freelancer'

const hasSessionHint = () => typeof document !== 'undefined' && /(?:^|;\s*)we_session=1/.test(document.cookie)
export type SessionUser = SessionResponse['user']

export const useAuthStore = defineStore('auth', () => {
  const user = ref<SessionUser | null>(null)
  const ready = ref(false)

  const role = computed<Role | null>(() => user.value?.role ?? null)
  const isAuthenticated = computed(() => !!user.value)

  function apply(s: SessionResponse) {
    setAccessToken(s.access_token)
    user.value = s.user
  }

  function clear() {
    setAccessToken(null)
    user.value = null
  }

  onSession({ lost: clear, refreshed: apply })

  /** Ao abrir o app, tenta recuperar a sessão pelo cookie de refresh. */
  async function restore() {
    if (ready.value) return
    try {
      // Só tenta renovar se o servidor indicou que há sessão (cookie "we_session",
      // sem segredo). Visitante novo não gera um 401 à toa a cada página.
      if (hasSessionHint()) await refreshSession()
    } finally {
      ready.value = true
    }
  }

  /**
   * Primeira etapa do login. Com verificação em duas etapas ativa, devolve o
   * desafio (mfa_token) e a sessão só é aberta em `completeMfa`.
   */
  async function login(email: string, password: string): Promise<{ mfaToken: string } | null> {
    const { data } = await http.post<SessionResponse | { mfa_required: true; mfa_token: string }>('/auth/login', { email, password })
    if ('mfa_required' in data) return { mfaToken: data.mfa_token }
    apply(data)
    return null
  }

  async function completeMfa(mfaToken: string, code: string) {
    const { data } = await http.post<SessionResponse>('/auth/mfa', { mfa_token: mfaToken, code })
    apply(data)
  }

  /** Renova a sessão para o token refletir mudanças (e-mail confirmado, MFA). */
  async function reload() {
    await refreshSession()
  }

  function patchUser(p: Partial<SessionUser>) {
    if (user.value) user.value = { ...user.value, ...p }
  }

  async function register(body: { name: string; email: string; password: string; phone?: string; role: 'contractor' | 'freelancer' }) {
    const { data } = await http.post<SessionResponse>('/auth/register', body)
    apply(data)
  }

  async function logout() {
    try {
      await http.post('/auth/logout')
    } finally {
      clear()
    }
  }

  function setName(name: string) {
    if (user.value) user.value = { ...user.value, name }
  }

  return { user, ready, role, isAuthenticated, restore, login, completeMfa, register, logout, clear, setName, reload, apply, patchUser }
})
