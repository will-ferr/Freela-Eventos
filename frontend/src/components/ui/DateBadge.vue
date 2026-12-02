<script setup lang="ts">
import { computed } from 'vue'

/** "Folhinha" de calendário: leitura da data em meio segundo numa lista de turnos. */
const props = defineProps<{ date: string; tone?: 'brand' | 'neutral' }>()
const d = computed(() => new Date(props.date))
const month = computed(() => d.value.toLocaleDateString('pt-BR', { month: 'short' }).replace('.', ''))
const weekday = computed(() => d.value.toLocaleDateString('pt-BR', { weekday: 'short' }).replace('.', ''))
</script>

<template>
  <div
    class="flex w-12 shrink-0 flex-col items-center overflow-hidden rounded-lg border text-center leading-none"
    :class="tone === 'neutral' ? 'border-line bg-surface-2' : 'border-brand/30 bg-brand-soft'"
    :aria-label="d.toLocaleDateString('pt-BR', { weekday: 'long', day: 'numeric', month: 'long' })"
    role="img"
  >
    <span
      class="w-full py-0.5 text-[10px] font-semibold tracking-wide uppercase"
      :class="tone === 'neutral' ? 'bg-line text-muted' : 'bg-brand text-brand-ink'"
    >{{ month }}</span>
    <span class="pt-1 text-lg font-bold tabular-nums">{{ d.getDate() }}</span>
    <span class="pb-1 text-[10px] text-muted capitalize">{{ weekday }}</span>
  </div>
</template>
