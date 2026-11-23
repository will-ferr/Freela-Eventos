<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { useRouter } from 'vue-router'
import { Bell } from 'lucide-vue-next'
import PaginationBar from '@/components/common/PaginationBar.vue'
import BaseButton from '@/components/ui/BaseButton.vue'
import BaseCard from '@/components/ui/BaseCard.vue'
import EmptyState from '@/components/ui/EmptyState.vue'
import ErrorState from '@/components/ui/ErrorState.vue'
import SkeletonBlock from '@/components/ui/SkeletonBlock.vue'
import { useAsync } from '@/composables/useAsync'
import { platformApi } from '@/services/api'
import type { NotificationItem } from '@/types/domain'
import { fmtDateTime } from '@/utils/labels'

const router = useRouter()
const offset = ref(0)
const unreadOnly = ref(false)
const list = useAsync(() => platformApi.notifications({ offset: offset.value, limit: 20, unread: unreadOnly.value || undefined }), { keepDataOnError: true })
onMounted(() => list.execute())

async function open(n: NotificationItem) {
  if (!n.read_at) await platformApi.markRead({ ids: [n.id] })
  if (n.link) router.push(n.link)
  else await list.execute()
}

async function readAll() {
  await platformApi.markRead({ all: true })
  await list.execute()
}
</script>

<template>
  <BaseCard>
    <template #actions>
      <label class="flex items-center gap-2 text-sm"><input v-model="unreadOnly" type="checkbox" @change="offset = 0; list.execute()" /> Só não lidas</label>
      <BaseButton size="sm" variant="secondary" @click="readAll">Marcar todas como lidas</BaseButton>
    </template>
    <SkeletonBlock v-if="!list.data.value && !list.error.value" class="h-40" />
    <ErrorState v-else-if="list.error.value && !list.data.value" :error="list.error.value" @retry="list.execute()" />
    <EmptyState v-else-if="list.data.value && !list.data.value.items.length" :icon="Bell" title="Nada por aqui" description="Avisos sobre candidaturas, escalas e pagamentos aparecem aqui." />
    <template v-else-if="list.data.value">
      <ul class="-my-2 divide-y divide-line">
        <li v-for="n in list.data.value.items" :key="n.id">
          <button type="button" class="flex w-full items-start gap-3 py-3 text-left hover:opacity-80" @click="open(n)">
            <span class="mt-1.5 size-2 shrink-0 rounded-full" :class="n.read_at ? 'bg-transparent' : 'bg-brand'" :aria-label="n.read_at ? undefined : 'Não lida'" />
            <span><span class="block text-sm font-medium">{{ n.title }}</span><span class="block text-sm text-muted">{{ n.body }}</span>
              <span class="block text-xs text-muted">{{ fmtDateTime(n.created_at) }}</span></span>
          </button>
        </li>
      </ul>
      <div class="mt-4"><PaginationBar
:total="list.data.value.total" :limit="list.data.value.limit" :offset="list.data.value.offset"
        @change="(o) => { offset = o; list.execute() }" /></div>
    </template>
  </BaseCard>
</template>
