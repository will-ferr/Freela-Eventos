<script setup lang="ts">
import { onBeforeUnmount, onMounted, ref } from 'vue'
import { RouterLink, useRouter } from 'vue-router'
import { Bell } from 'lucide-vue-next'
import { useNotificationStream } from '@/composables/useNotificationStream'
import { platformApi } from '@/services/api'
import { useToastStore } from '@/stores/toast'
import type { NotificationItem } from '@/types/domain'
import { fmtDateTime } from '@/utils/labels'

const router = useRouter()
const toast = useToastStore()
const open = ref(false)
const items = ref<NotificationItem[]>([])
const loading = ref(false)

// Tempo real: cada notificação nova atualiza o contador, a lista aberta e mostra um aviso.
const { unread, live } = useNotificationStream((n) => {
  if (open.value) items.value = [n, ...items.value].slice(0, 8)
  toast.info(n.title, n.body)
})

async function toggle() {
  open.value = !open.value
  if (!open.value) return
  loading.value = true
  try {
    items.value = (await platformApi.notifications({ limit: 8 })).items
  } finally {
    loading.value = false
  }
}

async function go(n: NotificationItem) {
  open.value = false
  if (!n.read_at) {
    await platformApi.markRead({ ids: [n.id] })
    unread.value = Math.max(0, unread.value - 1)
  }
  if (n.link) router.push(n.link)
}

async function readAll() {
  await platformApi.markRead({ all: true })
  unread.value = 0
  items.value = items.value.map((n) => ({ ...n, read_at: n.read_at ?? new Date().toISOString() }))
}

function onDocClick(e: MouseEvent) {
  if (!(e.target as HTMLElement).closest('[data-bell]')) open.value = false
}

onMounted(() => document.addEventListener('click', onDocClick))
onBeforeUnmount(() => document.removeEventListener('click', onDocClick))
</script>

<template>
  <div class="relative" data-bell>
    <button
      type="button"
      class="relative rounded-lg p-2 text-muted hover:bg-surface-2 hover:text-ink"
      :aria-label="unread ? `Notificações (${unread} não lidas)` : 'Notificações'"
      :title="live ? 'Notificações em tempo real' : 'Notificações'"
      :aria-expanded="open"
      @click="toggle"
    >
      <Bell class="size-5" />
      <span
        v-if="unread"
        class="absolute top-1 right-1 flex min-w-4 items-center justify-center rounded-full bg-brand px-1 text-[10px] font-bold text-brand-ink"
      >
        {{ unread > 9 ? '9+' : unread }}
      </span>
    </button>
    <div
      v-if="open"
      class="absolute right-0 z-40 mt-2 w-80 max-w-[90vw] overflow-hidden rounded-xl border border-line bg-surface shadow-xl"
    >
      <div class="flex items-center justify-between border-b border-line px-4 py-3">
        <p class="text-sm font-semibold">Notificações</p>
        <button v-if="unread" type="button" class="text-xs text-brand-strong hover:underline" @click="readAll">Marcar todas como lidas</button>
      </div>
      <p v-if="loading" class="px-4 py-6 text-center text-sm text-muted">Carregando…</p>
      <p v-else-if="!items.length" class="px-4 py-6 text-center text-sm text-muted">Nenhuma notificação por aqui.</p>
      <ul v-else class="max-h-96 divide-y divide-line overflow-y-auto">
        <li v-for="n in items" :key="n.id">
          <button type="button" class="w-full px-4 py-3 text-left hover:bg-surface-2" @click="go(n)">
            <p class="flex items-center gap-2 text-sm font-medium">
              <span v-if="!n.read_at" class="size-2 shrink-0 rounded-full bg-brand" aria-label="Não lida" />
              {{ n.title }}
            </p>
            <p class="mt-0.5 line-clamp-2 text-xs text-muted">{{ n.body }}</p>
            <p class="mt-1 text-[11px] text-muted">{{ fmtDateTime(n.created_at) }}</p>
          </button>
        </li>
      </ul>
      <RouterLink to="/notificacoes" class="block border-t border-line px-4 py-2.5 text-center text-sm text-brand-strong hover:bg-surface-2" @click="open = false">
        Ver todas
      </RouterLink>
    </div>
  </div>
</template>
