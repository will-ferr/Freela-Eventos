import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { defineComponent, h } from 'vue'

const streamTicket = vi.fn(async () => ({ ticket: 't-1' }))
const unreadCount = vi.fn(async () => ({ unread: 0 }))
vi.mock('@/services/api', () => ({ platformApi: { streamTicket: () => streamTicket(), unreadCount: () => unreadCount() } }))

const { useNotificationStream } = await import('./useNotificationStream')

/** EventSource falso: permite disparar eventos e erros a partir do teste. */
class FakeSource {
  static last: FakeSource | null = null
  static count = 0
  url: string
  closed = false
  onerror: (() => void) | null = null
  private listeners: Record<string, ((e: MessageEvent) => void)[]> = {}
  constructor(url: string) {
    this.url = url
    FakeSource.last = this
    FakeSource.count++
  }
  addEventListener(name: string, fn: (e: MessageEvent) => void) {
    ;(this.listeners[name] ??= []).push(fn)
  }
  emit(name: string, data: unknown) {
    this.listeners[name]?.forEach((fn) => fn(new MessageEvent(name, { data: JSON.stringify(data) })))
  }
  close() {
    this.closed = true
  }
}

function mountWith(onNotification = vi.fn()) {
  let state!: ReturnType<typeof useNotificationStream>
  const C = defineComponent({
    setup() {
      state = useNotificationStream(onNotification)
      return () => h('div')
    },
  })
  const wrapper = mount(C)
  return { wrapper, state: () => state, onNotification }
}

describe('useNotificationStream', () => {
  beforeEach(() => {
    vi.stubGlobal('EventSource', FakeSource)
    FakeSource.count = 0
    streamTicket.mockClear()
  })
  afterEach(() => {
    vi.unstubAllGlobals()
    vi.useRealTimers()
  })

  it('abre o stream com o ticket e atualiza o contador em tempo real', async () => {
    const { state, onNotification, wrapper } = mountWith()
    await flushPromises()
    const src = FakeSource.last!
    expect(src.url).toBe('/api/v1/notifications/stream?ticket=t-1')

    src.emit('ready', { unread: 2 })
    expect(state().live.value).toBe(true)
    expect(state().unread.value).toBe(2)

    src.emit('notification', { notification: { id: 'n1', title: 'Nova candidatura' }, unread: 3 })
    expect(state().unread.value).toBe(3)
    expect(onNotification).toHaveBeenCalledWith(expect.objectContaining({ title: 'Nova candidatura' }))

    wrapper.unmount()
    expect(src.closed).toBe(true)
  })

  it('reconecta com um ticket novo quando a conexão cai', async () => {
    vi.useFakeTimers()
    const { state } = mountWith()
    await flushPromises()
    FakeSource.last!.emit('ready', { unread: 0 })
    FakeSource.last!.onerror?.()
    expect(state().live.value).toBe(false)

    await vi.advanceTimersByTimeAsync(2500)
    expect(streamTicket).toHaveBeenCalledTimes(2)
    expect(FakeSource.count).toBe(2)
  })
})
