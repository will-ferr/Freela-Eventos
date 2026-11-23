<script setup lang="ts">
import { computed } from 'vue'
import { RouterLink, useRoute } from 'vue-router'
import { navigationFor } from '@/router/navigation'
import { useAuthStore } from '@/stores/auth'

defineEmits<{ navigate: [] }>()
const auth = useAuthStore()
const route = useRoute()
const items = computed(() => navigationFor(auth.role))
// "Painel" só fica ativo na raiz; os demais, também nas subpáginas.
const active = (to: string) => (to === '/' ? route.path === '/' : route.path.startsWith(to))
</script>

<template>
  <nav aria-label="Navegação principal" class="flex flex-1 flex-col gap-1 overflow-y-auto px-3 pb-4">
    <RouterLink
      v-for="item in items"
      :key="item.to"
      :to="item.to"
      class="flex items-center gap-3 rounded-lg px-3 py-2 text-sm font-medium text-sidebar-ink transition-colors hover:bg-sidebar-active hover:text-white"
      :class="{ 'bg-sidebar-active !text-white': active(item.to) }"
      :aria-current="active(item.to) ? 'page' : undefined"
      @click="$emit('navigate')"
    >
      <component :is="item.icon" class="size-4.5 shrink-0" aria-hidden="true" />
      {{ item.label }}
    </RouterLink>
  </nav>
</template>
