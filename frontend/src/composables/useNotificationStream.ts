import { onBeforeUnmount, onMounted, ref } from 'vue'
import { platformApi } from '@/services/api'
import type { NotificationItem } from '@/types/domain'

/**
 * Notificações em tempo real via Server-Sent Events.
 *
 * - O EventSource não envia o header Authorization, então pedimos um ticket de
 *   1 minuto à API e o passamos na URL (o ticket só serve para abrir o stream).
 * - Se a conexão cair, reconecta com backoff exponencial (até 60 s) e um ticket novo.
 * - Enquanto não houver stream (ou sem suporte a EventSource), o polling de 60 s
 *   mantém o contador correto.
 */
export function useNotificationStream(onNotification?: (n: NotificationItem) => void) {
  const unread = ref(0)
  const live = ref(false)
  let source: EventSource | null = null
  let retry = 0
  let retryTimer: ReturnType<typeof setTimeout> | undefined
  let pollTimer: ReturnType<typeof setInterval> | undefined
  let stopped = false

  async function poll() {
    if (live.value || document.visibilityState !== 'visible') return
    try {
      unread.value = (await platformApi.unreadCount()).unread
    } catch {
      /* falha silenciosa: o sino só não atualiza */
    }
  }

  function scheduleReconnect() {
    live.value = false
    source?.close()
    source = null
    if (stopped) return
    const delay = Math.min(60_000, 1000 * 2 ** retry) + Math.random() * 1000
    retry++
    retryTimer = setTimeout(connect, delay)
  }

  async function connect() {
    if (stopped || typeof EventSource === 'undefined') return
    try {
      const { ticket } = await platformApi.streamTicket()
      const base = import.meta.env.VITE_API_BASE_URL ?? '/api/v1'
      source = new EventSource(`${base}/notifications/stream?ticket=${encodeURIComponent(ticket)}`)
    } catch {
      return scheduleReconnect()
    }
    source.addEventListener('ready', (e) => {
      retry = 0
      live.value = true
      unread.value = JSON.parse((e as MessageEvent).data).unread
    })
    source.addEventListener('notification', (e) => {
      const data = JSON.parse((e as MessageEvent).data) as { notification: NotificationItem; unread: number }
      unread.value = data.unread
      onNotification?.(data.notification)
    })
    // O ticket expira: o EventSource não pode reconectar sozinho com a mesma URL.
    source.onerror = scheduleReconnect
  }

  // Ao voltar para a aba, reconecta na hora se o stream caiu enquanto estava oculta.
  function onVisible() {
    if (document.visibilityState === 'visible' && !source && !stopped) {
      clearTimeout(retryTimer)
      retry = 0
      void connect()
    }
  }

  onMounted(() => {
    void poll()
    void connect()
    pollTimer = setInterval(poll, 60_000)
    document.addEventListener('visibilitychange', onVisible)
  })
  onBeforeUnmount(() => {
    stopped = true
    source?.close()
    clearTimeout(retryTimer)
    clearInterval(pollTimer)
    document.removeEventListener('visibilitychange', onVisible)
  })

  return { unread, live }
}
