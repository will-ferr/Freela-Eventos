<script setup lang="ts">
/**
 * Cabeçalho de página: título, contexto curto e a ação principal à direita.
 * Em telas pequenas a ação desce para baixo do título, ocupando a largura toda.
 */
defineProps<{ title: string; description?: string; eyebrow?: string }>()
</script>

<template>
  <header class="flex flex-col gap-4 sm:flex-row sm:items-end sm:justify-between">
    <div class="min-w-0">
      <p v-if="eyebrow" class="text-xs font-semibold tracking-wider text-brand-strong uppercase">{{ eyebrow }}</p>
      <h2 class="text-xl font-semibold tracking-tight text-balance sm:text-2xl">{{ title }}</h2>
      <p v-if="description" class="mt-1 max-w-2xl text-sm text-muted text-pretty">{{ description }}</p>
    </div>
    <div v-if="$slots.actions" class="flex shrink-0 flex-wrap gap-2 [&>*]:flex-1 sm:[&>*]:flex-none">
      <slot name="actions" />
    </div>
  </header>
</template>
