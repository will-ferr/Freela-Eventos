<script setup lang="ts">
import { computed, ref } from 'vue'

/** Foto ou iniciais; a cor de fundo é derivada do nome (estável entre telas). Luminosidade 0,48:
 * texto branco ≥ 4,5:1 em qualquer matiz. */
const props = withDefaults(defineProps<{ name: string; src?: string; size?: 'sm' | 'md' | 'lg' }>(), { src: '', size: 'md' })
const failed = ref(false)

const initials = computed(() => {
  const parts = props.name.trim().split(/\s+/)
  return ((parts[0]?.[0] ?? '') + (parts.length > 1 ? (parts.at(-1)?.[0] ?? '') : '')).toUpperCase()
})
const hue = computed(() => [...props.name].reduce((h, ch) => (h * 31 + ch.charCodeAt(0)) % 360, 7))
const sizeClass = { sm: 'size-8 text-xs', md: 'size-10 text-sm', lg: 'size-16 text-xl' }
</script>

<template>
  <img
    v-if="src && !failed"
    :src="src"
    :alt="`Foto de ${name}`"
    :class="sizeClass[size]"
    class="shrink-0 rounded-full object-cover ring-2 ring-surface"
    referrerpolicy="no-referrer"
    @error="failed = true"
  />
  <span
    v-else
    :class="sizeClass[size]"
    class="inline-grid shrink-0 place-items-center rounded-full font-semibold text-white ring-2 ring-surface select-none"
    :style="{ background: `oklch(0.48 0.12 ${hue})` }"
    aria-hidden="true"
  >
    {{ initials }}
  </span>
</template>
