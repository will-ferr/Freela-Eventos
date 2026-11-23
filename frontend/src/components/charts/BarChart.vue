<script setup lang="ts">
import { computed } from 'vue'

/**
 * Gráfico de barras agrupadas em SVG puro (sem biblioteca): leve, acessível e
 * responsivo. Cada série tem rótulo e cor via token do tema.
 */
const props = withDefaults(
  defineProps<{
    labels: string[]
    series: { name: string; values: number[]; color: string }[]
    format?: (v: number) => string
    height?: number
  }>(),
  { format: (v: number) => String(v), height: 200 },
)

const max = computed(() => Math.max(1, ...props.series.flatMap((s) => s.values)))
const groupWidth = computed(() => 100 / Math.max(1, props.labels.length))
const barWidth = computed(() => (groupWidth.value * 0.7) / Math.max(1, props.series.length))
</script>

<template>
  <figure>
    <svg
:viewBox="`0 0 100 ${height / 4}`" preserveAspectRatio="none" class="w-full" :style="{ height: `${height}px` }" role="img"
      :aria-label="`Gráfico: ${series.map((s) => s.name).join(', ')}`">
      <g v-for="(label, i) in labels" :key="label">
        <rect
          v-for="(s, j) in series"
          :key="s.name"
          :x="i * groupWidth + groupWidth * 0.15 + j * barWidth"
          :y="height / 4 - ((s.values[i] ?? 0) / max) * (height / 4 - 2)"
          :width="barWidth * 0.9"
          :height="((s.values[i] ?? 0) / max) * (height / 4 - 2)"
          :style="{ fill: s.color }"
          rx="0.4"
        >
          <title>{{ label }} · {{ s.name }}: {{ format(s.values[i] ?? 0) }}</title>
        </rect>
      </g>
    </svg>
    <div class="mt-1 flex justify-between text-[10px] text-muted sm:text-xs">
      <span v-for="label in labels" :key="label" class="flex-1 text-center">{{ label }}</span>
    </div>
    <figcaption class="mt-3 flex flex-wrap gap-4 text-xs text-muted">
      <span v-for="s in series" :key="s.name" class="inline-flex items-center gap-1.5">
        <span class="size-2.5 rounded-sm" :style="{ background: s.color }" aria-hidden="true" />{{ s.name }}
      </span>
    </figcaption>
  </figure>
</template>
