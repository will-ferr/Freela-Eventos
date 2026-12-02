<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { RouterLink } from 'vue-router'
import { CalendarCheck, Clock, ListChecks, MessageSquareText, Search } from 'lucide-vue-next'
import StatusPill from '@/components/common/StatusPill.vue'
import BaseButton from '@/components/ui/BaseButton.vue'
import BaseCard from '@/components/ui/BaseCard.vue'
import DateBadge from '@/components/ui/DateBadge.vue'
import EmptyState from '@/components/ui/EmptyState.vue'
import ErrorState from '@/components/ui/ErrorState.vue'
import PageHeader from '@/components/ui/PageHeader.vue'
import SkeletonBlock from '@/components/ui/SkeletonBlock.vue'
import { useAsync } from '@/composables/useAsync'
import { useConfirm } from '@/composables/useConfirm'
import { applicationsApi } from '@/services/api'
import { useToastStore } from '@/stores/toast'
import type { Application } from '@/types/domain'
import { toApiError } from '@/utils/apiError'
import { APPLICATION_STATUS, fmtDate, fmtTime } from '@/utils/labels'

const toast = useToastStore()
const { ask } = useConfirm()
// Freelancer tem poucas candidaturas: carrega até 100 e separa por situação na tela.
const list = useAsync(() => applicationsApi.mine({ limit: 100 }), { keepDataOnError: true })
onMounted(async () => {
  await list.execute()
  // Abre na primeira aba com conteúdo (não adianta mostrar "Em análise" vazia).
  tab.value = tabs.find((t) => count(t.id) > 0)?.id ?? 'pending'
})

type Tab = 'pending' | 'approved' | 'closed'
const tab = ref<Tab>('pending')
const tabs: { id: Tab; label: string }[] = [
  { id: 'pending', label: 'Em análise' },
  { id: 'approved', label: 'Aprovadas' },
  { id: 'closed', label: 'Encerradas' },
]
const inTab = (a: Application, t: Tab) => (t === 'closed' ? a.status !== 'pending' && a.status !== 'approved' : a.status === t)
const count = (t: Tab) => (list.data.value?.items ?? []).filter((a) => inTab(a, t)).length
const visible = computed(() => (list.data.value?.items ?? []).filter((a) => inTab(a, tab.value)))

async function withdraw(id: string) {
  if (!(await ask({ title: 'Retirar candidatura?', message: 'O contratante deixa de ver seu interesse nesta vaga. Você pode se candidatar de novo enquanto ela estiver aberta.', confirmLabel: 'Retirar', tone: 'danger' }))) return
  try {
    await applicationsApi.withdraw(id)
    toast.success('Candidatura retirada')
    await list.execute()
  } catch (e) {
    toast.error('Não foi possível retirar', toApiError(e).message)
  }
}

const emptyText: Record<Tab, string> = {
  pending: 'Nenhuma candidatura esperando resposta.',
  approved: 'Quando um contratante aprovar você, o trabalho aparece aqui e na sua agenda.',
  closed: 'Candidaturas recusadas, retiradas ou canceladas ficam aqui.',
}
</script>

<template>
  <div class="space-y-5">
    <PageHeader title="Minhas candidaturas" description="Acompanhe a resposta dos contratantes.">
      <template #actions>
        <RouterLink to="/oportunidades" class="inline-flex h-10 items-center justify-center gap-2 rounded-lg border border-line bg-surface px-4 text-sm font-medium hover:bg-surface-2">
          <Search class="size-4" aria-hidden="true" /> Buscar vagas
        </RouterLink>
      </template>
    </PageHeader>

    <div role="tablist" aria-label="Situação" class="grid grid-cols-3 rounded-lg border border-line bg-surface p-1 sm:inline-grid">
      <button
        v-for="t in tabs"
        :key="t.id"
        type="button"
        role="tab"
        :aria-selected="tab === t.id"
        class="rounded-md px-2 py-1.5 text-sm font-medium whitespace-nowrap transition-colors sm:px-3"
        :class="tab === t.id ? 'bg-surface-2 text-ink' : 'text-muted hover:text-ink'"
        @click="tab = t.id"
      >
        {{ t.label }}
        <span class="ml-1 rounded-full bg-surface-2 px-1.5 text-xs tabular-nums text-muted">{{ count(t.id) }}</span>
      </button>
    </div>

    <div v-if="!list.data.value && !list.error.value" class="space-y-3"><SkeletonBlock v-for="i in 3" :key="i" class="h-24" /></div>
    <BaseCard v-else-if="list.error.value && !list.data.value">
      <ErrorState :error="list.error.value" :retrying="list.loading.value" @retry="list.execute()" />
    </BaseCard>
    <BaseCard v-else-if="list.data.value && !list.data.value.items.length">
      <EmptyState :icon="ListChecks" title="Você ainda não se candidatou" description="Encontre turnos perto de você e candidate-se em um toque.">
        <RouterLink to="/oportunidades" class="text-sm font-semibold text-brand-strong">Ver vagas abertas</RouterLink>
      </EmptyState>
    </BaseCard>
    <BaseCard v-else-if="!visible.length"><p class="py-6 text-center text-sm text-muted">{{ emptyText[tab] }}</p></BaseCard>
    <ul v-else class="space-y-3">
      <li v-for="a in visible" :key="a.id" class="min-w-0 rounded-xl border border-line bg-surface p-4 shadow-sm">
        <div class="flex gap-4">
          <DateBadge v-if="a.starts_at" :date="a.starts_at" :tone="tab === 'closed' ? 'neutral' : 'brand'" />
          <div class="min-w-0 flex-1">
            <div class="flex items-start justify-between gap-2">
              <RouterLink :to="`/oportunidades/${a.opportunity_id}`" class="min-w-0 truncate font-semibold hover:text-brand-strong">{{ a.opportunity_title }}</RouterLink>
              <StatusPill :map="APPLICATION_STATUS" :value="a.status" />
            </div>
            <p class="truncate text-sm text-muted">{{ a.event_name }}</p>
            <p class="mt-0.5 flex flex-wrap items-center gap-x-3 text-xs text-muted">
              <span v-if="a.starts_at && a.ends_at" class="inline-flex items-center gap-1"><Clock class="size-3.5" aria-hidden="true" />{{ fmtTime(a.starts_at) }}–{{ fmtTime(a.ends_at) }}</span>
              <span>Enviada em {{ fmtDate(a.created_at) }}</span>
            </p>
          </div>
        </div>
        <p v-if="a.decision_note" class="mt-3 flex gap-2 rounded-lg bg-surface-2 p-3 text-sm">
          <MessageSquareText class="mt-0.5 size-4 shrink-0 text-muted" aria-hidden="true" />
          <span><span class="font-medium">Retorno do contratante:</span> {{ a.decision_note }}</span>
        </p>
        <div v-if="a.status === 'pending' || a.status === 'approved'" class="mt-3 flex justify-end gap-2 border-t border-line pt-3">
          <BaseButton v-if="a.status === 'pending'" variant="ghost" size="sm" @click="withdraw(a.id)">Retirar candidatura</BaseButton>
          <RouterLink v-else to="/agenda" class="inline-flex h-8 items-center gap-1.5 rounded-lg bg-brand px-3 text-sm font-semibold text-brand-ink">
            <CalendarCheck class="size-4" aria-hidden="true" /> Ver na agenda
          </RouterLink>
        </div>
      </li>
    </ul>
  </div>
</template>
