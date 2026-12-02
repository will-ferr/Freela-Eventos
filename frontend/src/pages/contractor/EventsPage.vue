<script setup lang="ts">
import { computed, onMounted, reactive, ref } from 'vue'
import { RouterLink, useRouter } from 'vue-router'
import { CalendarPlus, CircleAlert, Clock, MapPin, PartyPopper, Users } from 'lucide-vue-next'
import PaginationBar from '@/components/common/PaginationBar.vue'
import StatusPill from '@/components/common/StatusPill.vue'
import BaseButton from '@/components/ui/BaseButton.vue'
import BaseCard from '@/components/ui/BaseCard.vue'
import BaseModal from '@/components/ui/BaseModal.vue'
import DateBadge from '@/components/ui/DateBadge.vue'
import EmptyState from '@/components/ui/EmptyState.vue'
import ErrorState from '@/components/ui/ErrorState.vue'
import FormField from '@/components/ui/FormField.vue'
import PageHeader from '@/components/ui/PageHeader.vue'
import ProgressBar from '@/components/ui/ProgressBar.vue'
import SkeletonBlock from '@/components/ui/SkeletonBlock.vue'
import { useAsync } from '@/composables/useAsync'
import { catalogApi, eventsApi } from '@/services/api'
import { useAuthStore } from '@/stores/auth'
import { useToastStore } from '@/stores/toast'
import type { Establishment, EventListItem } from '@/types/domain'
import { toApiError } from '@/utils/apiError'
import { EVENT_STATUS, fmtTime, fromLocalInput } from '@/utils/labels'

const auth = useAuthStore()
const router = useRouter()
const toast = useToastStore()
const canCreate = computed(() => auth.role === 'contractor')

const when = ref<'upcoming' | 'past'>('upcoming')
const establishmentId = ref('')
const offset = ref(0)
const establishments = ref<Establishment[]>([])
const list = useAsync(
  () => eventsApi.list({ when: when.value, establishment_id: establishmentId.value, offset: offset.value, limit: 20 }),
  { keepDataOnError: true },
)
function reload(resetPage = true) {
  if (resetPage) offset.value = 0
  void list.execute()
}

// Eventos que já terminaram e ninguém concluiu: lembrete na aba "Próximos".
const toClose = ref(0)
async function countToClose() {
  try {
    const past = await eventsApi.list({ when: 'past', limit: 50 })
    toClose.value = past.items.filter((e) => needsClosing(e)).length
  } catch {
    toClose.value = 0
  }
}

onMounted(async () => {
  reload()
  void countToClose()
  establishments.value = (await catalogApi.establishments({ limit: 100 })).items
})

/** Terminou, mas ninguém concluiu: a conclusão libera pagamentos e avaliações. */
const needsClosing = (e: EventListItem) => (e.status === 'scheduled' || e.status === 'in_progress') && new Date(e.ends_at) < new Date()
const missing = (e: EventListItem) => Math.max(0, e.slots - e.filled_slots)

const open = ref(false)
const saving = ref(false)
const errors = ref<Record<string, string>>({})
const form = reactive({ establishment_id: '', name: '', description: '', starts_at: '', ends_at: '' })

function create() {
  Object.assign(form, { establishment_id: establishments.value[0]?.id ?? '', name: '', description: '', starts_at: '', ends_at: '' })
  errors.value = {}
  open.value = true
}

async function save() {
  saving.value = true
  errors.value = {}
  try {
    const ev = await eventsApi.create({ ...form, starts_at: fromLocalInput(form.starts_at), ends_at: fromLocalInput(form.ends_at) })
    toast.success('Evento criado', 'Agora publique as vagas.')
    open.value = false
    router.push(`/eventos/${ev.id}`)
  } catch (e) {
    const err = toApiError(e)
    errors.value = Object.fromEntries(err.fields.map((f) => [f.field, f.message]))
    if (!err.fields.length) toast.error('Não foi possível criar', err.message)
  } finally {
    saving.value = false
  }
}
</script>

<template>
  <div class="space-y-5">
    <PageHeader title="Eventos e vagas" description="Acompanhe a equipe de cada evento e decida as candidaturas.">
      <template v-if="canCreate" #actions>
        <BaseButton :disabled="!establishments.length" @click="create"><CalendarPlus class="size-4" /> Novo evento</BaseButton>
      </template>
    </PageHeader>
    <p v-if="canCreate && list.data.value && !establishments.length" class="text-sm text-muted">
      Cadastre um <RouterLink to="/estabelecimentos" class="text-brand-strong">estabelecimento</RouterLink> antes de criar eventos.
    </p>

    <div class="flex flex-wrap items-center justify-between gap-3">
      <div role="tablist" aria-label="Período" class="inline-flex rounded-lg border border-line bg-surface p-1">
        <button
          v-for="t in [{ id: 'upcoming', l: 'Próximos' }, { id: 'past', l: 'Anteriores' }] as const"
          :key="t.id"
          type="button"
          role="tab"
          :aria-selected="when === t.id"
          class="rounded-md px-4 py-1.5 text-sm font-medium transition-colors"
          :class="when === t.id ? 'bg-surface-2 text-ink' : 'text-muted hover:text-ink'"
          @click="when = t.id; reload()"
        >
          {{ t.l }}
        </button>
      </div>
      <select
        v-if="establishments.length > 1"
        v-model="establishmentId"
        class="h-10 rounded-lg border border-line bg-surface px-3 text-sm"
        aria-label="Estabelecimento"
        @change="reload()"
      >
        <option value="">Todos os estabelecimentos</option>
        <option v-for="e in establishments" :key="e.id" :value="e.id">{{ e.name }}</option>
      </select>
    </div>

    <button
      v-if="when === 'upcoming' && toClose"
      type="button"
      class="flex w-full items-center gap-3 rounded-xl border border-brand/40 bg-brand-soft px-4 py-3 text-left text-sm"
      @click="when = 'past'; reload()"
    >
      <CircleAlert class="size-5 shrink-0 text-brand-strong" aria-hidden="true" />
      <span class="min-w-0 flex-1">
        <strong>{{ toClose }} evento(s) já terminaram</strong> e aguardam conclusão — é ela que libera pagamentos e avaliações.
      </span>
      <span class="shrink-0 font-semibold text-brand-strong">Ver</span>
    </button>

    <div v-if="!list.data.value && !list.error.value" class="space-y-3"><SkeletonBlock v-for="i in 3" :key="i" class="h-28" /></div>
    <BaseCard v-else-if="list.error.value && !list.data.value"><ErrorState :error="list.error.value" @retry="list.execute()" /></BaseCard>
    <BaseCard v-else-if="list.data.value && !list.data.value.items.length">
      <EmptyState
        :icon="PartyPopper"
        :title="when === 'upcoming' ? 'Nenhum evento pela frente' : 'Nenhum evento anterior'"
        :description="when === 'upcoming' ? 'Crie um evento e publique vagas para encontrar profissionais.' : 'Eventos já realizados aparecem aqui, com a equipe e os pagamentos.'"
      >
        <BaseButton v-if="canCreate && when === 'upcoming' && establishments.length" @click="create"><CalendarPlus class="size-4" /> Criar evento</BaseButton>
      </EmptyState>
    </BaseCard>
    <template v-else-if="list.data.value">
      <ul class="space-y-3" :class="{ 'opacity-60 transition-opacity': list.loading.value }">
        <li v-for="e in list.data.value.items" :key="e.id" class="min-w-0">
          <RouterLink
            :to="`/eventos/${e.id}`"
            class="group flex gap-4 rounded-xl border bg-surface p-4 shadow-sm transition-colors hover:border-brand/60"
            :class="needsClosing(e) || e.pending_applications ? 'border-brand/40' : 'border-line'"
          >
            <DateBadge :date="e.starts_at" :tone="e.status === 'cancelled' || e.status === 'completed' ? 'neutral' : 'brand'" />
            <div class="min-w-0 flex-1">
              <div class="flex flex-wrap items-start justify-between gap-2">
                <p class="min-w-0 truncate font-semibold group-hover:text-brand-strong">{{ e.name }}</p>
                <span v-if="needsClosing(e)" class="inline-flex items-center gap-1 rounded-full bg-brand-soft px-2 py-0.5 text-xs font-semibold text-brand-strong">
                  <CircleAlert class="size-3.5" aria-hidden="true" /> Concluir evento
                </span>
                <StatusPill v-else :map="EVENT_STATUS" :value="e.status" />
              </div>
              <p class="mt-0.5 flex flex-wrap items-center gap-x-3 gap-y-1 text-sm text-muted">
                <span class="inline-flex items-center gap-1"><Clock class="size-3.5" aria-hidden="true" />{{ fmtTime(e.starts_at) }}–{{ fmtTime(e.ends_at) }}</span>
                <span class="inline-flex items-center gap-1"><MapPin class="size-3.5" aria-hidden="true" />{{ e.establishment_name }}</span>
              </p>
              <div v-if="e.status !== 'cancelled'" class="mt-3 flex flex-wrap items-center gap-3">
                <template v-if="e.slots">
                  <ProgressBar class="max-w-48 flex-1" :value="e.filled_slots" :max="e.slots" :label="`${e.filled_slots} de ${e.slots} posições preenchidas`" />
                  <span class="inline-flex items-center gap-1 text-xs font-medium tabular-nums"><Users class="size-3.5 text-muted" aria-hidden="true" />{{ e.filled_slots }}/{{ e.slots }}</span>
                  <span v-if="when === 'upcoming' && missing(e)" class="text-xs text-muted">faltam {{ missing(e) }}</span>
                </template>
                <span v-else-if="when === 'upcoming'" class="text-xs text-muted">Nenhuma vaga publicada ainda</span>
                <span v-if="e.pending_applications" class="rounded-full bg-brand px-2 py-0.5 text-xs font-semibold text-brand-ink">
                  {{ e.pending_applications }} candidatura(s) para analisar
                </span>
              </div>
            </div>
          </RouterLink>
        </li>
      </ul>
      <PaginationBar
:total="list.data.value.total" :limit="list.data.value.limit" :offset="list.data.value.offset"
        @change="(o) => { offset = o; reload(false) }" />
    </template>

    <BaseModal :open="open" title="Novo evento" description="Depois de criar, você publica as vagas do evento." @close="open = false">
      <form id="event-form" class="grid gap-4 sm:grid-cols-2" @submit.prevent="save">
        <FormField v-model="form.establishment_id" class="sm:col-span-2" as="select" label="Estabelecimento" required :error="errors.establishment_id">
          <option v-for="e in establishments" :key="e.id" :value="e.id">{{ e.name }}</option></FormField>
        <FormField v-model="form.name" class="sm:col-span-2" label="Nome do evento" placeholder="Ex.: Sexta do Rock" required :error="errors.name" />
        <FormField v-model="form.starts_at" type="datetime-local" label="Início" required :error="errors.starts_at" />
        <FormField v-model="form.ends_at" type="datetime-local" label="Fim" hint="Pode passar da meia-noite" required :error="errors.ends_at" />
        <FormField v-model="form.description" class="sm:col-span-2" as="textarea" :rows="3" label="Descrição" :error="errors.description" />
      </form>
      <template #footer>
        <BaseButton variant="secondary" @click="open = false">Cancelar</BaseButton>
        <BaseButton type="submit" form="event-form" :loading="saving">Criar evento</BaseButton>
      </template>
    </BaseModal>
  </div>
</template>
