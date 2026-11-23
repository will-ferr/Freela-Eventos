import axios, { type AxiosError, type AxiosInstance, type InternalAxiosRequestConfig } from 'axios'
import { toApiError } from '@/utils/apiError'

/**
 * Sessão (ADR-0003):
 * - access token fica SÓ em memória (nunca em localStorage — imune a XSS persistente);
 * - refresh token é um cookie httpOnly que o JS não lê; POST /auth/refresh troca por um novo;
 * - várias requisições que expiram juntas disparam um único refresh (fila).
 */
let accessToken: string | null = null
let refreshing: Promise<string | null> | null = null
let onSessionLost: (() => void) | null = null
let onSessionRefreshed: ((data: SessionResponse) => void) | null = null

export interface SessionResponse {
  access_token: string
  expires_in: number
  user: { id: string; email: string; name: string; role: 'admin' | 'contractor' | 'freelancer'; phone?: string; status: string }
}

export function setAccessToken(token: string | null) {
  accessToken = token
}

export function onSession(handlers: { lost: () => void; refreshed: (s: SessionResponse) => void }) {
  onSessionLost = handlers.lost
  onSessionRefreshed = handlers.refreshed
}

const baseURL = import.meta.env.VITE_API_BASE_URL ?? '/api/v1'

// Cliente sem interceptores, usado só para o refresh (evita recursão).
const bare = axios.create({ baseURL, timeout: 15_000, withCredentials: true })

export async function refreshSession(): Promise<string | null> {
  refreshing ??= bare
    .post<SessionResponse>('/auth/refresh')
    .then((res) => {
      accessToken = res.data.access_token
      onSessionRefreshed?.(res.data)
      return accessToken
    })
    .catch(() => {
      accessToken = null
      return null
    })
    .finally(() => {
      refreshing = null
    })
  return refreshing
}

type RetryConfig = InternalAxiosRequestConfig & { _retried?: boolean }

export function createHttpClient(): AxiosInstance {
  const client = axios.create({ baseURL, timeout: 20_000, withCredentials: true, headers: { Accept: 'application/json' } })

  client.interceptors.request.use((config) => {
    if (accessToken) config.headers.set('Authorization', `Bearer ${accessToken}`)
    return config
  })

  client.interceptors.response.use(
    (res) => res,
    async (err: AxiosError) => {
      const config = err.config as RetryConfig | undefined
      const code = (err.response?.data as { error?: { code?: string } } | undefined)?.error?.code
      const isAuthRoute = config?.url?.startsWith('/auth/')
      if (err.response?.status === 401 && code === 'TOKEN_EXPIRED' && config && !config._retried && !isAuthRoute) {
        config._retried = true
        const token = await refreshSession()
        if (token) {
          config.headers.set('Authorization', `Bearer ${token}`)
          return client(config)
        }
        onSessionLost?.()
      } else if (err.response?.status === 401 && !isAuthRoute) {
        onSessionLost?.()
      }
      return Promise.reject(toApiError(err))
    },
  )
  return client
}

export const http = createHttpClient()
