<script setup lang="ts">
import { computed } from 'vue'
import { RouterLink, useRoute } from 'vue-router'
import { SECTION_LABEL, navigationFor, type NavItem } from '@/router/navigation'
import { useAuthStore } from '@/stores/auth'

defineEmits<{ navigate: [] }>()
const auth = useAuthStore()
const route = useRoute()

// Agrupa por seção, mantendo a ordem de declaração.
const groups = computed(() => {
  const out: { section: NavItem['section']; items: NavItem[] }[] = []
  for (const item of navigationFor(auth.role)) {
    const g = out.find((x) => x.section === item.section)
    if (g) g.items.push(item)
    else out.push({ section: item.section, items: [item] })
  }
  return out
})
// "Painel" só fica ativo na raiz; os demais, também nas subpáginas.
const active = (to: string) => (to === '/' ? route.path === '/' : route.path.startsWith(to))
</script>

<template>
  <nav aria-label="Navegação principal" class="flex flex-1 flex-col gap-5 overflow-y-auto px-3 pb-4">
    <div v-for="g in groups" :key="g.section">
      <p class="mb-1 px-3 text-[11px] font-semibold tracking-wider text-sidebar-ink/50 uppercase">{{ SECTION_LABEL[g.section] }}</p>
      <ul class="space-y-0.5">
        <li v-for="item in g.items" :key="item.to">
          <RouterLink
            :to="item.to"
            class="relative flex items-center gap-3 rounded-lg px-3 py-2 text-sm font-medium text-sidebar-ink transition-colors hover:bg-sidebar-active hover:text-white"
            :class="{ 'bg-sidebar-active !text-white': active(item.to) }"
            :aria-current="active(item.to) ? 'page' : undefined"
            @click="$emit('navigate')"
          >
            <span
              v-if="active(item.to)"
              class="absolute inset-y-1.5 left-0 w-0.5 rounded-full bg-brand"
              aria-hidden="true"
            />
            <component :is="item.icon" class="size-4.5 shrink-0" :class="active(item.to) ? 'text-brand' : ''" aria-hidden="true" />
            {{ item.label }}
          </RouterLink>
        </li>
      </ul>
    </div>
  </nav>
</template>
