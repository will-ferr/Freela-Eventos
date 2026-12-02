<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { RouterLink, useRoute } from 'vue-router'
import { ArrowLeft, Check, Clock, MapPin, MessageSquareQuote, UserSearch, X } from 'lucide-vue-next'
import StarRating from '@/components/common/StarRating.vue'
import StatusPill from '@/components/common/StatusPill.vue'
import BaseButton from '@/components/ui/BaseButton.vue'
import BaseCard from '@/components/ui/BaseCard.vue'
import EmptyState from '@/components/ui/EmptyState.vue'
import ErrorState from '@/components/ui/ErrorState.vue'
import PageHeader from '@/components/ui/PageHeader.vue'
import ProgressBar from '@/components/ui/ProgressBar.vue'
import SkeletonBlock from '@/components/ui/SkeletonBlock.vue'
import UserAvatar from '@/components/ui/UserAvatar.vue'
import { useAsync } from '@/composables/useAsync'
import { useConfirm } from '@/composables/useConfirm'
import { applicationsApi, opportunitiesApi } from '@/services/api'
import { useAuthStore } from '@/stores/auth'
import { useToastStore } from '@/stores/toast'
import type { Application } from '@/types/domain'
import { APPLICATION_STATUS, OPPORTUNITY_STATUS, fmtDateTime, fmtShift, payLabel } from '@/utils/labels'
import { toApiError } from '@/utils/apiError'

const route = useRoute()
const auth = useAuthStore()
const toast = useToastStore()
const { ask, askText } = useConfirm()
const id = String(route.params.id)
const canDecide = computed(() => auth.role === 'contractor')

// Busca todas uma vez e filtra no cliente: as abas mostram contagens sem novas requisições.
const opp = useAsync(() => opportunitiesApi.get(id))
const apps = useAsync(() => opportunitiesApi.applications(id), { keepDataOnError: true })
const reload = () => Promise.all([opp.execute(), apps.execute()])
onMounted(reload)

const o = computed(() => opp.data.value?.opportunity)
const open = computed(() => o.value && (o.value.status === 'open' || o.value.status === 'under_review'))
const remaining = computed(() => (o.value ? o.value.slots - o.value.filled_slots : 0))

type Tab = 'pending' | 'approved' | 'other'
const tab = ref<Tab>('pending')
const sort = ref<'rating' | 'recent'>('rating')
const tabs: { id: Tab; label: string }[] = [
  { id: 'pending', label: 'Para analisar' },
  { id: 'approved', label: 'Aprovados' },
  { id: 'other', label: 'Encerradas' },
]
const inTab = (a: Application, t: Tab) => (t === 'other' ? a.status !== 'pending' && a.status !== 'approved' : a.status === t)
const count = (t: Tab) => (apps.data.value ?? []).filter((a) => inTab(a, t)).length
const visible = computed(() => {
  const list = (apps.data.value ?? []).filter((a) => inTab(a, tab.value))
  return sort.value === 'rating'
    ? [...list].sort((x, y) => y.freelancer_rating - x.freelancer_rating || y.freelancer_reviews - x.freelancer_reviews)
    : [...list].sort((x, y) => y.created_at.localeCompare(x.created_at))
})

const busy = ref<string | null>(null)
async function approve(a: Application) {
  if (remaining.value === 1 && count('pending') > 1) {
    const ok = await ask({
      title: `Aprovar ${a.freelancer_name}?`,
      message: 'É a última posição desta vaga: as demais candidaturas ficarão sem vaga disponível.',
      confirmLabel: 'Aprovar',
    })
    if (!ok) return
  }
  await decide(a, true, '')
}
async function reject(a: Application) {
  const note = await askText({
    title: `Recusar ${a.freelancer_name}?`,
    message: 'O profissional é avisado. Um retorno curto ajuda na próxima candidatura.',
    confirmLabel: 'Recusar',
    tone: 'danger',
    input: { label: 'Motivo (opcional, visível ao profissional)', placeholder: 'Ex.: buscamos alguém com experiência em open bar.' },
  })
  if (note !== null) await decide(a, false, note)
}
async function decide(a: Application, approved: boolean, note: string) {
  busy.value = a.id
  try {
    if (approved) await applicationsApi.approve(a.id)
    else await applicationsApi.reject(a.id, note)
    toast.success(approved ? 'Profissional aprovado' : 'Candidatura recusada', approved ? `${a.freelancer_name} entrou na escala do evento.` : undefined)
    await reload()
  } catch (e) {
    toast.error('Não foi possível concluir', toApiError(e).message)
  } finally {
    busy.value = null
  }
}
</script>

<template>
  <div class="space-y-5">
    <RouterLink v-if="o" :to="`/eventos/${o.event_id}`" class="inline-flex items-center gap-1 text-sm text-muted hover:text-ink">
      <ArrowLeft class="size-4" aria-hidden="true" /> {{ o.event_name }}
    </RouterLink>

    <SkeletonBlock v-if="!o && !opp.error.value" class="h-28" />
    <BaseCard v-else-if="opp.error.value"><ErrorState :error="opp.error.value" @retry="reload" /></BaseCard>
    <template v-else-if="o">
      <PageHeader :title="o.title" :eyebrow="o.category_name" :description="`${fmtShift(o.starts_at, o.ends_at)} · ${payLabel(o.pay_amount_cents, o.pay_type)}`">
        <template #actions><StatusPill :map="OPPORTUNITY_STATUS" :value="o.status" /></template>
      </PageHeader>
      <div class="rounded-xl border border-line bg-surface p-4 shadow-sm">
        <div class="flex items-baseline justify-between text-sm">
          <span class="font-medium">{{ remaining > 0 ? `${remaining} posição(ões) em aberto` : 'Vaga preenchida' }}</span>
          <span class="tabular-nums text-muted">{{ o.filled_slots }}/{{ o.slots }}</span>
        </div>
        <ProgressBar class="mt-2" size="md" :value="o.filled_slots" :max="o.slots" :label="`${o.filled_slots} de ${o.slots} posições preenchidas`" />
      </div>
    </template>

    <div class="flex flex-wrap items-center justify-between gap-3">
      <div role="tablist" aria-label="Situação das candidaturas" class="inline-flex rounded-lg border border-line bg-surface p-1">
        <button
          v-for="t in tabs"
          :key="t.id"
          role="tab"
          type="button"
          :aria-selected="tab === t.id"
          class="rounded-md px-3 py-1.5 text-sm font-medium transition-colors"
          :class="tab === t.id ? 'bg-surface-2 text-ink' : 'text-muted hover:text-ink'"
          @click="tab = t.id"
        >
          {{ t.label }}
          <span class="ml-1 rounded-full px-1.5 text-xs tabular-nums" :class="t.id === 'pending' && count('pending') ? 'bg-brand text-brand-ink' : 'bg-surface-2 text-muted'">{{ count(t.id) }}</span>
        </button>
      </div>
      <label class="flex items-center gap-2 text-sm text-muted">Ordenar
        <select v-model="sort" class="h-9 rounded-lg border border-line bg-surface px-2 text-sm text-ink">
          <option value="rating">Melhor avaliados</option><option value="recent">Mais recentes</option>
        </select>
      </label>
    </div>

    <SkeletonBlock v-if="!apps.data.value && !apps.error.value" class="h-40" />
    <BaseCard v-else-if="apps.error.value && !apps.data.value"><ErrorState :error="apps.error.value" @retry="apps.execute()" /></BaseCard>
    <BaseCard v-else-if="!visible.length">
      <EmptyState
:icon="UserSearch" :title="tab === 'pending' ? 'Nenhuma candidatura para analisar' : 'Nada por aqui'"
        :description="tab === 'pending' ? 'Quando profissionais se candidatarem, eles aparecem aqui — você também recebe um aviso na hora.' : undefined" />
    </BaseCard>
    <ul v-else class="grid gap-3 md:grid-cols-2">
      <li v-for="a in visible" :key="a.id" class="flex min-w-0 flex-col rounded-xl border border-line bg-surface p-4 shadow-sm">
        <div class="flex items-start gap-3">
          <UserAvatar :name="a.freelancer_name ?? '?'" />
          <div class="min-w-0 flex-1">
            <RouterLink :to="`/freelancers/${a.freelancer_id}`" class="block truncate font-semibold hover:text-brand-strong">{{ a.freelancer_name }}</RouterLink>
            <div class="mt-0.5 flex flex-wrap items-center gap-x-2 gap-y-1 text-xs text-muted">
              <span class="inline-flex items-center gap-1">
                <StarRating :value="a.freelancer_rating" />
                <span v-if="a.freelancer_reviews" class="font-medium text-ink">{{ a.freelancer_rating.toFixed(1) }}</span>
                ({{ a.freelancer_reviews ? `${a.freelancer_reviews} avaliação(ões)` : 'sem avaliações' }})
              </span>
              <span v-if="a.freelancer_city" class="inline-flex items-center gap-1"><MapPin class="size-3.5" aria-hidden="true" />{{ a.freelancer_city }}</span>
            </div>
          </div>
          <StatusPill v-if="a.status !== 'pending'" :map="APPLICATION_STATUS" :value="a.status" />
        </div>
        <p v-if="a.message" class="mt-3 flex gap-2 rounded-lg bg-surface-2 p-3 text-sm">
          <MessageSquareQuote class="mt-0.5 size-4 shrink-0 text-muted" aria-hidden="true" /> {{ a.message }}
        </p>
        <p class="mt-3 flex items-center gap-1 text-xs text-muted"><Clock class="size-3.5" aria-hidden="true" /> Candidatou-se em {{ fmtDateTime(a.created_at) }}</p>
        <div v-if="canDecide && a.status === 'pending' && open" class="mt-4 grid grid-cols-2 gap-2 border-t border-line pt-3">
          <BaseButton variant="secondary" :disabled="!!busy" @click="reject(a)"><X class="size-4" /> Recusar</BaseButton>
          <BaseButton :loading="busy === a.id" @click="approve(a)"><Check class="size-4" /> Aprovar</BaseButton>
        </div>
        <RouterLink v-else :to="`/freelancers/${a.freelancer_id}`" class="mt-4 border-t border-line pt-3 text-sm font-medium text-brand-strong hover:underline">Ver perfil completo</RouterLink>
      </li>
    </ul>
  </div>
</template>
