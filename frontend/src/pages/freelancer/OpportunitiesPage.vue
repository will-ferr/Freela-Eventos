<script setup lang="ts">
import { onMounted, reactive, ref, watch } from 'vue'
import { RouterLink } from 'vue-router'
import { MapPin, Search, Users } from 'lucide-vue-next'
import PaginationBar from '@/components/common/PaginationBar.vue'
import BaseCard from '@/components/ui/BaseCard.vue'
import EmptyState from '@/components/ui/EmptyState.vue'
import ErrorState from '@/components/ui/ErrorState.vue'
import SkeletonBlock from '@/components/ui/SkeletonBlock.vue'
import { useAsync } from '@/composables/useAsync'
import { catalogApi, opportunitiesApi } from '@/services/api'
import type { Category } from '@/types/domain'
import { UFS, fmtShift, money, payLabel, reaisToCents } from '@/utils/labels'

const filters = reactive({ state: '', city: '', category_id: '', from: '', to: '', min_pay: '', pay_type: '', fits: false })
const offset = ref(0)
const categories = ref<Category[]>([])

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
}

const fieldClass = 'h-10 w-full rounded-lg border border-line bg-surface px-3 text-sm focus:border-brand focus:outline-none'
</script>

<template>
  <div class="space-y-5">
    <BaseCard>
      <div class="grid gap-3 sm:grid-cols-2 lg:grid-cols-4">
        <label class="text-sm"><span class="mb-1 block font-medium">Função</span>
          <select v-model="filters.category_id" :class="fieldClass"><option value="">Todas</option>
            <option v-for="c in categories" :key="c.id" :value="c.id">{{ c.name }}</option></select></label>
        <label class="text-sm"><span class="mb-1 block font-medium">UF</span>
          <select v-model="filters.state" :class="fieldClass"><option value="">Todas</option><option v-for="u in UFS" :key="u">{{ u }}</option></select></label>
        <label class="text-sm"><span class="mb-1 block font-medium">Cidade</span>
          <input v-model="filters.city" :class="fieldClass" placeholder="Belo Horizonte" /></label>
        <label class="text-sm"><span class="mb-1 block font-medium">Remuneração mínima (R$)</span>
          <input v-model="filters.min_pay" inputmode="decimal" :class="fieldClass" placeholder="0,00" /></label>
        <label class="text-sm"><span class="mb-1 block font-medium">De</span><input v-model="filters.from" type="date" :class="fieldClass" /></label>
        <label class="text-sm"><span class="mb-1 block font-medium">Até</span><input v-model="filters.to" type="date" :class="fieldClass" /></label>
        <label class="text-sm"><span class="mb-1 block font-medium">Tipo de pagamento</span>
          <select v-model="filters.pay_type" :class="fieldClass"><option value="">Qualquer</option><option value="hourly">Por hora</option>
            <option value="daily">Diária</option><option value="fixed">Valor fechado</option></select></label>
        <label class="flex items-end gap-2 pb-2 text-sm"><input v-model="filters.fits" type="checkbox" class="size-4" />
          Só turnos na minha disponibilidade</label>
      </div>
    </BaseCard>

    <div v-if="!list.data.value && !list.error.value" class="grid gap-4 sm:grid-cols-2"><SkeletonBlock v-for="i in 4" :key="i" class="h-40" /></div>
    <BaseCard v-else-if="list.error.value && !list.data.value">
      <ErrorState :error="list.error.value" :retrying="list.loading.value" @retry="list.execute()" />
    </BaseCard>
    <BaseCard v-else-if="list.data.value && !list.data.value.items.length">
      <EmptyState
:icon="Search" title="Nenhuma vaga encontrada"
        :description="filters.fits ? 'Nenhum turno combina com sua disponibilidade. Tente desmarcar o filtro ou ajustar seus horários.' : 'Ajuste os filtros ou volte mais tarde.'" />
    </BaseCard>
    <template v-else-if="list.data.value">
      <div class="grid gap-4 sm:grid-cols-2" :class="{ 'opacity-60': list.loading.value }">
        <RouterLink
v-for="o in list.data.value.items" :key="o.id" :to="`/oportunidades/${o.id}`"
          class="flex flex-col rounded-xl border border-line bg-surface p-4 shadow-sm transition-colors hover:border-brand/60">
          <div class="flex items-start justify-between gap-3">
            <div class="min-w-0">
              <p class="text-xs font-medium tracking-wide text-brand uppercase">{{ o.category_name }}</p>
              <h3 class="truncate font-semibold">{{ o.title }}</h3>
              <p class="truncate text-sm text-muted">{{ o.establishment_name }} · {{ o.event_name }}</p>
            </div>
            <div class="shrink-0 text-right">
              <p class="font-semibold">{{ money(o.estimated_pay_cents) }}</p>
              <p class="text-xs text-muted">{{ payLabel(o.pay_amount_cents, o.pay_type) }}</p>
            </div>
          </div>
          <p class="mt-3 text-sm">{{ fmtShift(o.starts_at, o.ends_at) }}</p>
          <div class="mt-2 flex flex-wrap gap-x-4 gap-y-1 text-xs text-muted">
            <span class="inline-flex items-center gap-1"><MapPin class="size-3.5" />{{ o.city }}/{{ o.state }}</span>
            <span class="inline-flex items-center gap-1"><Users class="size-3.5" />{{ o.slots - o.filled_slots }} de {{ o.slots }} vaga(s)</span>
          </div>
        </RouterLink>
      </div>
      <PaginationBar :total="list.data.value.total" :limit="list.data.value.limit" :offset="list.data.value.offset" @change="goTo" />
    </template>
  </div>
</template>
