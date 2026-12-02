<script setup lang="ts">
/** Marca. `compact` (topbar do celular) usa texto escuro/claro conforme o tema. */
defineProps<{ compact?: boolean; light?: boolean }>()
</script>

<template>
  <div class="flex items-center gap-2.5">
    <svg viewBox="0 0 32 32" class="shrink-0" :class="compact ? 'size-7' : 'size-8'" aria-hidden="true">
      <rect width="32" height="32" rx="8" fill="#1e293b" />
      <path
        d="M7 10l3.2 12L13.5 13l2.5 9 2.5-9 3.3 9L25 10"
        fill="none"
        stroke="#f59e0b"
        stroke-width="2.6"
        stroke-linecap="round"
        stroke-linejoin="round"
      />
    </svg>
    <span class="font-semibold tracking-tight" :class="[compact ? 'text-sm text-ink' : 'text-base', !compact && !light ? 'text-white' : '', light ? 'text-ink' : '']">
      Work<span :class="light || compact ? 'text-brand-strong' : 'text-amber-400'">Event</span>
    </span>
  </div>
</template>
