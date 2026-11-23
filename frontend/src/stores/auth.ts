import { defineStore } from 'pinia'
import { computed, ref } from 'vue'
import { http, onSession, refreshSession, setAccessToken, type SessionResponse } from '@/services/http'

export type Role = 'admin' | 'contractor' | 'freelancer'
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
      await refreshSession()
    } finally {
      ready.value = true
    }
  }

  async function login(email: string, password: string) {
    const { data } = await http.post<SessionResponse>('/auth/login', { email, password })
    apply(data)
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

  return { user, ready, role, isAuthenticated, restore, login, register, logout, clear, setName }
})
