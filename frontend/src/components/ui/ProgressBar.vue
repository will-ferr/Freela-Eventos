<script setup lang="ts">
import { computed } from 'vue'

const props = withDefaults(defineProps<{ value: number; max: number; label: string; size?: 'sm' | 'md' }>(), { size: 'sm' })
const pct = computed(() => (props.max > 0 ? Math.min(100, Math.round((props.value / props.max) * 100)) : 0))
const tone = computed(() => (pct.value >= 100 ? 'bg-success' : pct.value > 0 ? 'bg-brand' : 'bg-line'))
</script>

<template>
  <div
    role="progressbar"
    :aria-valuenow="value"
    :aria-valuemin="0"
    :aria-valuemax="max"
    :aria-label="label"
    class="w-full overflow-hidden rounded-full bg-surface-2"
    :class="size === 'md' ? 'h-2' : 'h-1.5'"
  >
    <div class="h-full rounded-full transition-[width] duration-500" :class="tone" :style="{ width: `${pct}%` }" />
  </div>
</template>
