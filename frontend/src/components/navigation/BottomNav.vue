<script setup lang="ts">
import { computed } from 'vue'
import { RouterLink, useRoute } from 'vue-router'
import { Menu } from 'lucide-vue-next'
import { mobileTabsFor } from '@/router/navigation'
import { useAuthStore } from '@/stores/auth'

/**
 * Barra de abas do celular (alcance do polegar). As 4 telas mais usadas pelo
 * perfil + "Mais", que abre o menu completo.
 */
defineEmits<{ more: [] }>()
const auth = useAuthStore()
const route = useRoute()
const tabs = computed(() => mobileTabsFor(auth.role))
const active = (to: string) => (to === '/' ? route.path === '/' : route.path.startsWith(to))
</script>

<template>
  <nav
    aria-label="Navegação rápida"
    class="fixed inset-x-0 bottom-0 z-30 border-t border-line bg-surface/95 pb-[env(safe-area-inset-bottom)] backdrop-blur lg:hidden"
  >
    <ul class="grid grid-cols-5">
      <li v-for="t in tabs" :key="t.to">
        <RouterLink
          :to="t.to"
          class="flex h-16 flex-col items-center justify-center gap-1 text-[11px] font-medium transition-colors"
          :class="active(t.to) ? 'text-brand-strong' : 'text-muted hover:text-ink'"
          :aria-current="active(t.to) ? 'page' : undefined"
        >
          <span class="grid h-7 w-12 place-items-center rounded-full transition-colors" :class="active(t.to) ? 'bg-brand-soft' : ''">
            <component :is="t.icon" class="size-5" aria-hidden="true" />
          </span>
          {{ t.short ?? t.label }}
        </RouterLink>
      </li>
      <li>
        <button
          type="button"
          class="flex h-16 w-full flex-col items-center justify-center gap-1 text-[11px] font-medium text-muted hover:text-ink"
          aria-controls="mobile-nav"
          @click="$emit('more')"
        >
          <span class="grid h-7 w-12 place-items-center"><Menu class="size-5" aria-hidden="true" /></span>
          Mais
        </button>
      </li>
    </ul>
  </nav>
</template>
