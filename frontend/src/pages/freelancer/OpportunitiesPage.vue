<script setup lang="ts">
import { computed, onMounted, reactive, ref, watch } from 'vue'
import { RouterLink } from 'vue-router'
import { CalendarClock, Clock, MapPin, Search, SlidersHorizontal, Timer, X } from 'lucide-vue-next'
import PaginationBar from '@/components/common/PaginationBar.vue'
import BaseCard from '@/components/ui/BaseCard.vue'
import DateBadge from '@/components/ui/DateBadge.vue'
import EmptyState from '@/components/ui/EmptyState.vue'
import ErrorState from '@/components/ui/ErrorState.vue'
import PageHeader from '@/components/ui/PageHeader.vue'
import ProgressBar from '@/components/ui/ProgressBar.vue'
import SkeletonBlock from '@/components/ui/SkeletonBlock.vue'
import { useAsync } from '@/composables/useAsync'
import { catalogApi, opportunitiesApi } from '@/services/api'
import type { Category, Opportunity } from '@/types/domain'
import { PAY_TYPE, UFS, fmtTime, hoursBetween, money, payLabel, reaisToCents } from '@/utils/labels'

const empty = () => ({ state: '', city: '', category_id: '', from: '', to: '', min_pay: '', pay_type: '', fits: false })
const filters = reactive(empty())
const offset = ref(0)
const categories = ref<Category[]>([])
const showMore = ref(false)

const list = useAsync(
  () =>
    opportunitiesApi.search({
      state: filters.state,
      city: filters.city.trim(),
      category_id: filters.category_id,
      from: filters.from,
      to: filters.to,
      min_pay_cents: filters.min_pay ? reaisToCents(filters.min_pay) : undefined,
      pay_type: filters.pay_type,
      fits_availability: filters.fits || undefined,
      offset: offset.value,
      limit: 12,
    }),
  { keepDataOnError: true },
)

onMounted(async () => {
  void list.execute()
  categories.value = await catalogApi.categories()
})

let t: ReturnType<typeof setTimeout> | undefined
watch(filters, () => {
  clearTimeout(t)
  t = setTimeout(() => {
    offset.value = 0
    void list.execute()
  }, 350)
})

function goTo(o: number) {
  offset.value = Math.max(0, o)
  void list.execute()
  window.scrollTo({ top: 0, behavior: 'smooth' })
}

// Filtros ativos viram "chips" removíveis — o usuário vê o que está filtrando.
const chips = computed(() => {
  const out: { key: keyof ReturnType<typeof empty>; label: string }[] = []
  if (filters.category_id) out.push({ key: 'category_id', label: categories.value.find((c) => c.id === filters.category_id)?.name ?? 'Função' })
  if (filters.city.trim()) out.push({ key: 'city', label: filters.city.trim() })
  if (filters.state) out.push({ key: 'state', label: filters.state })
  if (filters.from) out.push({ key: 'from', label: `a partir de ${new Date(filters.from + 'T12:00').toLocaleDateString('pt-BR')}` })
  if (filters.to) out.push({ key: 'to', label: `até ${new Date(filters.to + 'T12:00').toLocaleDateString('pt-BR')}` })
  if (filters.min_pay) out.push({ key: 'min_pay', label: `mín. R$ ${filters.min_pay}` })
  if (filters.pay_type) out.push({ key: 'pay_type', label: PAY_TYPE[filters.pay_type] ?? filters.pay_type })
  if (filters.fits) out.push({ key: 'fits', label: 'cabe na minha agenda' })
  return out
})
const advancedCount = computed(() => chips.value.filter((c) => !['category_id', 'city', 'fits'].includes(c.key)).length)
function clearChip(key: keyof ReturnType<typeof empty>) {
  ;(filters as Record<string, unknown>)[key] = key === 'fits' ? false : ''
}
const clearAll = () => Object.assign(filters, empty())

/** Prazo de candidatura nas próximas 24 h: vale avisar. */
function closingSoon(o: Opportunity) {
  const ms = new Date(o.application_deadline).getTime() - Date.now()
  return ms > 0 && ms < 24 * 3_600_000 ? Math.max(1, Math.round(ms / 3_600_000)) : 0
}

const field = 'h-11 w-full rounded-lg border border-line bg-surface px-3 text-sm focus:border-brand focus:outline-none'
</script>

<template>
  <div class="space-y-5">
    <PageHeader title="Encontre seu próximo trabalho" description="Vagas abertas em bares, casas de show e eventos. Candidate-se em um toque." />

    <!-- Barra de busca -->
    <section aria-label="Filtros" class="space-y-3 rounded-xl border border-line bg-surface p-3 shadow-sm sm:p-4">
      <div class="grid gap-2 sm:grid-cols-[minmax(0,1fr)_minmax(0,1fr)_auto]">
        <label class="relative">
          <span class="sr-only">Função</span>
          <select v-model="filters.category_id" :class="field">
            <option value="">Todas as funções</option>
            <option v-for="c in categories" :key="c.id" :value="c.id">{{ c.name }}</option>
          </select>
        </label>
        <label class="relative">
          <span class="sr-only">Cidade</span>
          <MapPin class="pointer-events-none absolute top-1/2 left-3 size-4 -translate-y-1/2 text-muted" aria-hidden="true" />
          <input v-model="filters.city" :class="[field, 'pl-9']" placeholder="Cidade" autocomplete="address-level2" />
        </label>
        <button
          type="button"
          class="inline-flex h-11 items-center justify-center gap-2 rounded-lg border border-line px-4 text-sm font-medium hover:bg-surface-2"
          :aria-expanded="showMore"
          aria-controls="mais-filtros"
          @click="showMore = !showMore"
        >
          <SlidersHorizontal class="size-4" aria-hidden="true" /> Filtros
          <span v-if="advancedCount" class="grid size-5 place-items-center rounded-full bg-brand text-[11px] font-bold text-brand-ink">{{ advancedCount }}</span>
        </button>
      </div>

      <label class="flex cursor-pointer items-center justify-between gap-3 rounded-lg bg-surface-2 px-3 py-2.5 text-sm">
        <span class="flex items-center gap-2"><CalendarClock class="size-4 text-brand-strong" aria-hidden="true" /> Só turnos que cabem na minha disponibilidade</span>
        <span class="relative inline-flex">
          <input v-model="filters.fits" type="checkbox" class="peer sr-only" />
          <span class="h-6 w-11 rounded-full bg-line transition-colors peer-checked:bg-brand peer-focus-visible:outline-2 peer-focus-visible:outline-offset-2 peer-focus-visible:outline-brand" />
          <span class="absolute top-0.5 left-0.5 size-5 rounded-full bg-white shadow transition-transform peer-checked:translate-x-5" />
        </span>
      </label>

      <div v-show="showMore" id="mais-filtros" class="grid gap-3 border-t border-line pt-3 sm:grid-cols-2 lg:grid-cols-5">
        <label class="text-sm"><span class="mb-1 block font-medium">UF</span>
          <select v-model="filters.state" :class="field"><option value="">Todas</option><option v-for="u in UFS" :key="u">{{ u }}</option></select></label>
        <label class="text-sm"><span class="mb-1 block font-medium">De</span><input v-model="filters.from" type="date" :class="field" /></label>
        <label class="text-sm"><span class="mb-1 block font-medium">Até</span><input v-model="filters.to" type="date" :class="field" /></label>
        <label class="text-sm"><span class="mb-1 block font-medium">Valor mínimo (R$)</span>
          <input v-model="filters.min_pay" inputmode="decimal" :class="field" placeholder="0,00" /></label>
        <label class="text-sm"><span class="mb-1 block font-medium">Pagamento</span>
          <select v-model="filters.pay_type" :class="field"><option value="">Qualquer</option><option value="hourly">Por hora</option>
            <option value="daily">Diária</option><option value="fixed">Valor fechado</option></select></label>
      </div>
    </section>

    <!-- Resumo + chips -->
    <div class="flex flex-wrap items-center gap-2" aria-live="polite">
      <p class="mr-2 text-sm text-muted">
        <template v-if="list.data.value"><strong class="text-ink">{{ list.data.value.total }}</strong> vaga(s) encontrada(s)</template>
        <template v-else>Buscando vagas…</template>
      </p>
      <button
        v-for="c in chips"
        :key="c.key"
        type="button"
        class="inline-flex items-center gap-1 rounded-full border border-line bg-surface py-1 pr-1.5 pl-3 text-xs font-medium hover:border-brand/60"
        :aria-label="`Remover filtro ${c.label}`"
        @click="clearChip(c.key)"
      >
        {{ c.label }} <X class="size-3.5 text-muted" aria-hidden="true" />
      </button>
      <button v-if="chips.length > 1" type="button" class="text-xs font-medium text-brand-strong hover:underline" @click="clearAll">Limpar tudo</button>
    </div>

    <!-- Resultados -->
    <div v-if="!list.data.value && !list.error.value" class="grid gap-4 md:grid-cols-2">
      <SkeletonBlock v-for="i in 4" :key="i" class="h-44" />
    </div>
    <BaseCard v-else-if="list.error.value && !list.data.value">
      <ErrorState :error="list.error.value" :retrying="list.loading.value" @retry="list.execute()" />
    </BaseCard>
    <BaseCard v-else-if="list.data.value && !list.data.value.items.length">
      <EmptyState
        :icon="Search"
        title="Nenhuma vaga com esses filtros"
        :description="filters.fits ? 'Nenhum turno combina com sua disponibilidade. Desmarque o filtro ou ajuste seus horários no perfil.' : 'Tente outra função, outra cidade ou remova algum filtro.'"
      >
        <button v-if="chips.length" type="button" class="text-sm font-semibold text-brand-strong hover:underline" @click="clearAll">Limpar filtros</button>
      </EmptyState>
    </BaseCard>
    <template v-else-if="list.data.value">
      <ul class="grid gap-4 md:grid-cols-2" :class="{ 'opacity-60 transition-opacity': list.loading.value }">
        <li v-for="o in list.data.value.items" :key="o.id" class="min-w-0">
          <RouterLink
            :to="`/oportunidades/${o.id}`"
            class="group flex h-full flex-col rounded-xl border border-line bg-surface p-4 shadow-sm transition-all hover:-translate-y-0.5 hover:border-brand/60 hover:shadow-md"
          >
            <div class="flex gap-4">
              <DateBadge :date="o.starts_at" />
              <div class="min-w-0 flex-1">
                <p class="text-xs font-semibold tracking-wide text-brand-strong uppercase">{{ o.category_name }}</p>
                <h3 class="truncate font-semibold group-hover:text-brand-strong">{{ o.title }}</h3>
                <p class="truncate text-sm text-muted">{{ o.establishment_name }} · {{ o.event_name }}</p>
              </div>
            </div>
            <div class="mt-4 flex items-end justify-between gap-3">
              <div class="space-y-1 text-sm text-muted">
                <p class="flex items-center gap-1.5"><Clock class="size-4" aria-hidden="true" />
                  {{ fmtTime(o.starts_at) }}–{{ fmtTime(o.ends_at) }} <span class="text-xs">({{ hoursBetween(o.starts_at, o.ends_at) }}h)</span></p>
                <p class="flex items-center gap-1.5"><MapPin class="size-4" aria-hidden="true" /> {{ o.city }}/{{ o.state }}</p>
              </div>
              <div class="text-right">
                <p class="text-xl font-bold tracking-tight tabular-nums">{{ money(o.estimated_pay_cents) }}</p>
                <p class="text-xs text-muted">{{ payLabel(o.pay_amount_cents, o.pay_type) }}</p>
              </div>
            </div>
            <div class="mt-4 space-y-1.5 border-t border-line pt-3">
              <div class="flex items-center justify-between text-xs">
                <span class="font-medium">{{ o.slots - o.filled_slots }} de {{ o.slots }} vaga(s) disponível(is)</span>
                <span v-if="closingSoon(o)" class="inline-flex items-center gap-1 font-semibold text-danger">
                  <Timer class="size-3.5" aria-hidden="true" /> encerra em {{ closingSoon(o) }}h
                </span>
              </div>
              <ProgressBar :value="o.filled_slots" :max="o.slots" :label="`${o.filled_slots} de ${o.slots} vagas preenchidas`" />
            </div>
          </RouterLink>
        </li>
      </ul>
      <PaginationBar :total="list.data.value.total" :limit="list.data.value.limit" :offset="list.data.value.offset" @change="goTo" />
    </template>
  </div>
</template>
