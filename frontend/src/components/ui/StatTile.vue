<script setup lang="ts">
import type { Component } from 'vue'
import { RouterLink } from 'vue-router'
import { ChevronRight } from 'lucide-vue-next'

/**
 * Indicador compacto. Com `to`, o bloco inteiro vira link (área de toque grande
 * no celular) e mostra a seta; `highlight` chama atenção para o que pede ação.
 */
defineProps<{ label: string; value: string | number; hint?: string; icon: Component; to?: string; highlight?: boolean }>()
</script>

<template>
  <component
    :is="to ? RouterLink : 'div'"
    :to="to"
    class="group relative flex flex-col gap-3 rounded-xl border bg-surface p-4 shadow-sm transition-colors"
    :class="[highlight ? 'border-brand/50 ring-1 ring-brand/20' : 'border-line', to ? 'hover:border-brand/60' : '']"
  >
    <div class="flex items-center justify-between">
      <span
        class="grid size-9 place-items-center rounded-lg"
        :class="highlight ? 'bg-brand text-brand-ink' : 'bg-surface-2 text-muted group-hover:text-brand-strong'"
      >
        <component :is="icon" class="size-4.5" aria-hidden="true" />
      </span>
      <ChevronRight v-if="to" class="size-4 text-muted transition-transform group-hover:translate-x-0.5" aria-hidden="true" />
    </div>
    <div>
      <p class="text-2xl font-semibold tracking-tight tabular-nums">{{ value }}</p>
      <p class="text-sm text-muted">{{ label }}</p>
      <p v-if="hint" class="mt-0.5 text-xs text-muted">{{ hint }}</p>
    </div>
  </component>
</template>
