<script setup lang="ts">
import { computed } from 'vue'
import { ChevronLeft, ChevronRight } from 'lucide-vue-next'
import BaseButton from '@/components/ui/BaseButton.vue'

export interface CalendarItem {
  id: string
  title: string
  subtitle?: string
  start: string
  end: string
  tone?: 'success' | 'danger' | 'info' | 'neutral'
}

/**
 * Calendário com visões mês / semana / dia. Itens são posicionados pelo dia em que
 * começam (um turno 22h–04h aparece no dia de início, como numa escala de trabalho).
 */
export type CalendarViewMode = 'list' | 'month' | 'week' | 'day'
const props = defineProps<{ items: CalendarItem[]; view: CalendarViewMode; date: Date }>()
const emit = defineEmits<{ 'update:view': [v: CalendarViewMode]; 'update:date': [d: Date]; select: [id: string] }>()

const dayKey = (d: Date) => `${d.getFullYear()}-${d.getMonth()}-${d.getDate()}`
const startOfDay = (d: Date) => new Date(d.getFullYear(), d.getMonth(), d.getDate())
const addDays = (d: Date, n: number) => new Date(d.getFullYear(), d.getMonth(), d.getDate() + n)

const byDay = computed(() => {
  const map = new Map<string, CalendarItem[]>()
  for (const it of [...props.items].sort((a, b) => a.start.localeCompare(b.start))) {
    const k = dayKey(new Date(it.start))
    map.set(k, [...(map.get(k) ?? []), it])
  }
  return map
})

const days = computed<Date[]>(() => {
  const d = startOfDay(props.date)
  if (props.view === 'day') return [d]
  if (props.view === 'list') {
    // Lista: só os dias do mês que têm algo agendado (leitura rápida no celular).
    const last = new Date(d.getFullYear(), d.getMonth() + 1, 0).getDate()
    return Array.from({ length: last }, (_, i) => new Date(d.getFullYear(), d.getMonth(), i + 1)).filter((x) => byDay.value.has(dayKey(x)))
  }
  if (props.view === 'week') {
    const first = addDays(d, -d.getDay())
    return Array.from({ length: 7 }, (_, i) => addDays(first, i))
  }
  const first = new Date(d.getFullYear(), d.getMonth(), 1)
  const gridStart = addDays(first, -first.getDay())
  return Array.from({ length: 42 }, (_, i) => addDays(gridStart, i))
})

const cap = (t: string) => t.charAt(0).toUpperCase() + t.slice(1)
const title = computed(() => {
  const d = props.date
  // Só a primeira letra maiúscula ("Dezembro de 2026"); `capitalize` do CSS faria "De".
  if (props.view === 'month' || props.view === 'list') return cap(d.toLocaleDateString('pt-BR', { month: 'long', year: 'numeric' }))
  if (props.view === 'day') return cap(d.toLocaleDateString('pt-BR', { weekday: 'long', day: 'numeric', month: 'long' }))
  const [a, b] = [days.value[0]!, days.value[6]!]
  return `${a.toLocaleDateString('pt-BR', { day: 'numeric', month: 'short' })} – ${b.toLocaleDateString('pt-BR', { day: 'numeric', month: 'short', year: 'numeric' })}`
})

function shift(dir: -1 | 1) {
  const d = props.date
  const next =
    props.view === 'month' || props.view === 'list' ? new Date(d.getFullYear(), d.getMonth() + dir, 1) : addDays(d, dir * (props.view === 'week' ? 7 : 1))
  emit('update:date', next)
}

const isToday = (d: Date) => dayKey(d) === dayKey(new Date())
const inMonth = (d: Date) => d.getMonth() === props.date.getMonth()
const time = (iso: string) => new Date(iso).toLocaleTimeString('pt-BR', { hour: '2-digit', minute: '2-digit' })
const toneClass: Record<string, string> = {
  success: 'border-l-success bg-success-soft',
  danger: 'border-l-danger bg-danger-soft',
  info: 'border-l-info bg-info-soft',
  neutral: 'border-l-line bg-surface-2',
}
const weekdays = ['Dom', 'Seg', 'Ter', 'Qua', 'Qui', 'Sex', 'Sáb']
</script>

<template>
  <div>
    <div class="mb-4 flex flex-wrap items-center gap-2">
      <BaseButton variant="secondary" size="sm" aria-label="Anterior" @click="shift(-1)"><ChevronLeft class="size-4" /></BaseButton>
      <BaseButton variant="secondary" size="sm" @click="emit('update:date', new Date())">Hoje</BaseButton>
      <BaseButton variant="secondary" size="sm" aria-label="Próximo" @click="shift(1)"><ChevronRight class="size-4" /></BaseButton>
      <h2 class="ml-1 text-base font-semibold">{{ title }}</h2>
      <div class="ml-auto inline-flex rounded-lg border border-line p-0.5 text-sm" role="tablist" aria-label="Visualização">
        <button
          v-for="v in [{ id: 'list', l: 'Lista' }, { id: 'month', l: 'Mês' }, { id: 'week', l: 'Semana' }, { id: 'day', l: 'Dia' }] as const"
          :key="v.id"
          type="button"
          role="tab"
          :aria-selected="view === v.id"
          class="rounded-md px-3 py-1"
          :class="view === v.id ? 'bg-surface-2 font-medium' : 'text-muted'"
          @click="emit('update:view', v.id)"
        >
          {{ v.l }}
        </button>
      </div>
    </div>

    <!-- Mês: grade 7 × 6 -->
    <div v-if="view === 'month'" class="overflow-hidden rounded-xl border border-line">
      <div class="grid grid-cols-7 border-b border-line bg-surface-2 text-center text-xs font-medium text-muted">
        <div v-for="w in weekdays" :key="w" class="py-2">{{ w }}</div>
      </div>
      <div class="grid grid-cols-7">
        <button
          v-for="d in days"
          :key="dayKey(d)"
          type="button"
          class="min-h-20 border-r border-b border-line p-1 text-left align-top last:border-r-0 sm:min-h-24 sm:p-1.5"
          :class="inMonth(d) ? 'bg-surface' : 'bg-surface-2/50 text-muted'"
          :aria-label="d.toLocaleDateString('pt-BR')"
          @click="emit('update:date', d); emit('update:view', 'day')"
        >
          <span
            class="inline-flex size-6 items-center justify-center rounded-full text-xs"
            :class="isToday(d) ? 'bg-brand font-semibold text-brand-ink' : ''"
          >{{ d.getDate() }}</span>
          <div class="mt-1 space-y-1">
            <div
              v-for="it in (byDay.get(dayKey(d)) ?? []).slice(0, 3)"
              :key="it.id"
              class="truncate rounded border-l-2 px-1 py-0.5 text-[10px] sm:text-xs"
              :class="toneClass[it.tone ?? 'info']"
            >
              <span class="hidden sm:inline">{{ time(it.start) }} </span>{{ it.title }}
            </div>
            <p v-if="(byDay.get(dayKey(d))?.length ?? 0) > 3" class="text-[10px] text-muted">
              +{{ (byDay.get(dayKey(d))?.length ?? 0) - 3 }}
            </p>
          </div>
        </button>
      </div>
    </div>

    <!-- Lista do mês: agrupada por dia, só dias com turnos -->
    <div v-else-if="view === 'list'" class="space-y-4">
      <div v-if="!days.length" class="rounded-xl border border-dashed border-line px-4 py-8 text-center text-sm text-muted">
        <slot name="empty">Nada agendado neste mês.</slot>
      </div>
      <section v-for="d in days" :key="dayKey(d)" class="flex gap-3">
        <div class="w-12 shrink-0 pt-1 text-center" :class="isToday(d) ? 'text-brand-strong' : ''">
          <p class="text-[11px] font-semibold uppercase">{{ d.toLocaleDateString('pt-BR', { weekday: 'short' }).replace('.', '') }}</p>
          <p class="text-2xl leading-none font-bold tabular-nums">{{ d.getDate() }}</p>
          <p v-if="isToday(d)" class="mt-0.5 text-[10px] font-semibold">hoje</p>
        </div>
        <ul class="min-w-0 flex-1 space-y-2">
          <li v-for="it in byDay.get(dayKey(d))" :key="it.id">
            <button
              type="button"
              class="w-full rounded-lg border-l-4 px-3 py-2.5 text-left transition-colors hover:brightness-95"
              :class="toneClass[it.tone ?? 'info']"
              @click="emit('select', it.id)"
            >
              <span class="block text-xs font-medium text-muted tabular-nums">{{ time(it.start) }}–{{ time(it.end) }}</span>
              <span class="block truncate text-sm font-semibold">{{ it.title }}</span>
              <span v-if="it.subtitle" class="block truncate text-xs text-muted">{{ it.subtitle }}</span>
            </button>
          </li>
        </ul>
      </section>
    </div>

    <!-- Semana e dia: lista por dia -->
    <div v-else class="space-y-3">
      <section v-for="d in days" :key="dayKey(d)" class="rounded-xl border border-line bg-surface">
        <header class="flex items-center gap-2 border-b border-line px-4 py-2 text-sm" :class="isToday(d) ? 'text-brand-strong' : ''">
          <span class="font-semibold capitalize">{{ d.toLocaleDateString('pt-BR', { weekday: 'long', day: 'numeric', month: 'short' }) }}</span>
          <span v-if="isToday(d)" class="text-xs">· hoje</span>
        </header>
        <p v-if="!byDay.get(dayKey(d))?.length" class="px-4 py-3 text-sm text-muted">Nada agendado.</p>
        <ul v-else class="divide-y divide-line">
          <li v-for="it in byDay.get(dayKey(d))" :key="it.id">
            <button type="button" class="flex w-full items-center gap-3 px-4 py-3 text-left hover:bg-surface-2" @click="emit('select', it.id)">
              <span class="w-24 shrink-0 font-mono text-xs text-muted">{{ time(it.start) }}–{{ time(it.end) }}</span>
              <span class="h-8 w-1 shrink-0 rounded" :class="toneClass[it.tone ?? 'info']" aria-hidden="true" />
              <span class="min-w-0">
                <span class="block truncate text-sm font-medium">{{ it.title }}</span>
                <span v-if="it.subtitle" class="block truncate text-xs text-muted">{{ it.subtitle }}</span>
              </span>
            </button>
          </li>
        </ul>
      </section>
    </div>
  </div>
</template>
