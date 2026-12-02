<script setup lang="ts">
import { nextTick, onBeforeUnmount, onMounted, ref } from 'vue'
import { RouterLink, useRouter } from 'vue-router'
import { ChevronDown, LogOut, Moon, ShieldCheck, Sun, UserRound } from 'lucide-vue-next'
import UserAvatar from '@/components/ui/UserAvatar.vue'
import { useAuthStore } from '@/stores/auth'
import { useThemeStore } from '@/stores/theme'

/** Menu da conta: identidade, atalhos, tema e sair. Navegável por teclado (Esc fecha). */
const auth = useAuthStore()
const theme = useThemeStore()
const router = useRouter()
const open = ref(false)
const root = ref<HTMLElement | null>(null)
const ROLE = { admin: 'Administrador', contractor: 'Contratante', freelancer: 'Freelancer' } as const

async function toggle() {
  open.value = !open.value
  if (open.value) {
    await nextTick()
    root.value?.querySelector<HTMLElement>('[role=menuitem]')?.focus()
  }
}
function close() {
  open.value = false
}
async function logout() {
  close()
  await auth.logout()
  router.push({ name: 'login' })
}
function onDoc(e: MouseEvent) {
  if (root.value && !root.value.contains(e.target as Node)) close()
}
function onKey(e: KeyboardEvent) {
  if (e.key === 'Escape' && open.value) {
    close()
    root.value?.querySelector<HTMLElement>('button')?.focus()
  }
}
onMounted(() => {
  document.addEventListener('click', onDoc)
  document.addEventListener('keydown', onKey)
})
onBeforeUnmount(() => {
  document.removeEventListener('click', onDoc)
  document.removeEventListener('keydown', onKey)
})
const item = 'flex w-full items-center gap-3 rounded-lg px-3 py-2 text-left text-sm hover:bg-surface-2 focus-visible:bg-surface-2'
</script>

<template>
  <div v-if="auth.user" ref="root" class="relative">
    <button
      type="button"
      class="flex items-center gap-2 rounded-full p-0.5 pr-1 hover:bg-surface-2 sm:pr-2"
      :aria-expanded="open"
      aria-haspopup="menu"
      aria-label="Menu da conta"
      @click="toggle"
    >
      <UserAvatar :name="auth.user.name" size="sm" />
      <span class="hidden max-w-36 truncate text-sm font-medium sm:block">{{ auth.user.name.split(' ')[0] }}</span>
      <ChevronDown class="hidden size-4 text-muted sm:block" aria-hidden="true" />
    </button>

    <Transition
      enter-from-class="opacity-0 -translate-y-1"
      enter-active-class="transition duration-150"
      leave-to-class="opacity-0"
      leave-active-class="transition duration-100"
    >
      <div
        v-if="open"
        role="menu"
        class="absolute right-0 z-40 mt-2 w-64 rounded-xl border border-line bg-surface p-1.5 shadow-xl"
      >
        <div class="flex items-center gap-3 border-b border-line px-3 pt-2 pb-3">
          <UserAvatar :name="auth.user.name" />
          <div class="min-w-0">
            <p class="truncate text-sm font-semibold">{{ auth.user.name }}</p>
            <p class="truncate text-xs text-muted">{{ auth.user.email }}</p>
            <p class="mt-0.5 inline-flex items-center gap-1 text-xs text-muted">
              {{ auth.role ? ROLE[auth.role] : '' }}
              <ShieldCheck v-if="auth.user.mfa_enabled" class="size-3.5 text-success" aria-label="Verificação em duas etapas ativa" />
            </p>
          </div>
        </div>
        <div class="pt-1.5">
          <RouterLink to="/conta" role="menuitem" :class="item" @click="close">
            <UserRound class="size-4 text-muted" aria-hidden="true" /> Minha conta
          </RouterLink>
          <button type="button" role="menuitem" :class="item" @click="theme.toggle()">
            <Sun v-if="theme.theme === 'dark'" class="size-4 text-muted" aria-hidden="true" />
            <Moon v-else class="size-4 text-muted" aria-hidden="true" />
            {{ theme.theme === 'dark' ? 'Tema claro' : 'Tema escuro' }}
          </button>
          <button type="button" role="menuitem" :class="[item, 'text-danger']" @click="logout">
            <LogOut class="size-4" aria-hidden="true" /> Sair
          </button>
        </div>
      </div>
    </Transition>
  </div>
</template>
