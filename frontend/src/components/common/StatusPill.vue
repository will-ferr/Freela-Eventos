<script setup lang="ts">
import { computed } from 'vue'
import StatusBadge from '@/components/ui/StatusBadge.vue'
import type { Tone } from '@/utils/labels'

const props = defineProps<{ map: Record<string, { label: string; tone: Tone }>; value: string }>()
const item = computed(() => props.map[props.value] ?? { label: props.value, tone: 'neutral' as Tone })
</script>

<template>
  <StatusBadge :tone="item.tone" :label="item.label" />
</template>
