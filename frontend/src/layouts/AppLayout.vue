<script setup lang="ts">
import { ref, watch } from 'vue'
import { RouterLink, RouterView, useRoute, useRouter } from 'vue-router'
import { LogOut, Menu, X, Sun, Moon, MailWarning, ShieldAlert } from 'lucide-vue-next'
import { securityApi } from '@/services/api'
import { useToastStore } from '@/stores/toast'
import { toApiError } from '@/utils/apiError'
import SidebarNav from '@/components/navigation/SidebarNav.vue'
import BrandLogo from '@/components/navigation/BrandLogo.vue'
import NotificationBell from '@/components/navigation/NotificationBell.vue'
import { useAuthStore } from '@/stores/auth'
import { useThemeStore } from '@/stores/theme'

const theme = useThemeStore()
const auth = useAuthStore()
const route = useRoute()
const router = useRouter()
const ROLE_LABEL = { admin: 'Administrador', contractor: 'Contratante', freelancer: 'Freelancer' } as const

async function logout() {
  await auth.logout()
  router.push({ name: 'login' })
}
const drawerOpen = ref(false)
const toast = useToastStore()
const resending = ref(false)

async function resend() {
  resending.value = true
  try {
    await securityApi.resendVerification()
    toast.success('E-mail enviado', `Abra o link enviado para ${auth.user?.email}.`)
  } catch (e) {
    toast.error('Não foi possível reenviar', toApiError(e).message)
  } finally {
    resending.value = false
  }
}

// Fecha o menu mobile ao trocar de rota (inclusive via botão voltar).
watch(
  () => route.fullPath,
  () => (drawerOpen.value = false),
)
</script>

<template>
  <div class="min-h-dvh lg:pl-64">
    <!-- Sidebar fixa (desktop) -->
    <aside class="fixed inset-y-0 left-0 hidden w-64 flex-col bg-sidebar lg:flex">
      <div class="flex h-16 items-center px-6"><BrandLogo /></div>
      <SidebarNav />
    </aside>

    <!-- Drawer (mobile) -->
    <Transition
      enter-from-class="opacity-0"
      enter-active-class="transition-opacity duration-200"
      leave-to-class="opacity-0"
      leave-active-class="transition-opacity duration-150"
    >
      <div v-if="drawerOpen" class="fixed inset-0 z-40 lg:hidden">
        <div class="absolute inset-0 bg-black/50" aria-hidden="true" @click="drawerOpen = false" />
        <aside
          id="mobile-nav"
          class="relative flex h-full w-72 max-w-[85vw] flex-col bg-sidebar"
          aria-label="Menu"
        >
          <div class="flex h-16 items-center justify-between px-6">
            <BrandLogo />
            <button
              type="button"
              class="rounded-lg p-2 text-sidebar-ink hover:bg-sidebar-active"
              aria-label="Fechar menu"
              @click="drawerOpen = false"
            >
              <X class="size-5" />
            </button>
          </div>
          <SidebarNav @navigate="drawerOpen = false" />
        </aside>
      </div>
    </Transition>

    <!-- Topbar -->
    <header
      class="sticky top-0 z-30 flex h-16 items-center gap-3 border-b border-line bg-surface/90 px-4 backdrop-blur sm:px-6"
    >
      <button
        type="button"
        class="rounded-lg p-2 text-muted hover:bg-surface-2 lg:hidden"
        aria-label="Abrir menu"
        aria-controls="mobile-nav"
        :aria-expanded="drawerOpen"
        @click="drawerOpen = true"
      >
        <Menu class="size-5" />
      </button>
      <h1 class="truncate text-base font-semibold">{{ route.meta.title }}</h1>
      <div class="ml-auto flex items-center gap-1">
        <button
          type="button"
          class="rounded-lg p-2 text-muted hover:bg-surface-2 hover:text-ink"
          :aria-label="theme.theme === 'dark' ? 'Usar tema claro' : 'Usar tema escuro'"
          @click="theme.toggle()"
        >
          <Sun v-if="theme.theme === 'dark'" class="size-5" />
          <Moon v-else class="size-5" />
        </button>
        <NotificationBell />
        <div class="ml-1 hidden items-center gap-2 border-l border-line pl-3 sm:flex">
          <div class="text-right leading-tight">
            <p class="max-w-40 truncate text-sm font-medium">{{ auth.user?.name }}</p>
            <p class="text-xs text-muted">{{ auth.role ? ROLE_LABEL[auth.role] : '' }}</p>
          </div>
        </div>
        <button type="button" class="rounded-lg p-2 text-muted hover:bg-surface-2 hover:text-ink" aria-label="Sair" @click="logout">
          <LogOut class="size-5" />
        </button>
      </div>
    </header>

    <main class="mx-auto w-full max-w-6xl px-4 py-6 sm:px-6 lg:py-8">
      <div
        v-if="auth.user && !auth.user.email_verified"
        role="status"
        class="mb-6 flex flex-wrap items-center gap-3 rounded-xl border border-brand/40 bg-brand/10 px-4 py-3 text-sm"
      >
        <MailWarning class="size-5 shrink-0 text-brand" aria-hidden="true" />
        <p class="min-w-0 flex-1">
          Confirme seu e-mail (<strong>{{ auth.user.email }}</strong>) para
          {{ auth.role === 'freelancer' ? 'se candidatar a vagas' : 'publicar vagas' }}.
        </p>
        <button type="button" class="font-medium text-brand hover:underline disabled:opacity-60" :disabled="resending" @click="resend">
          Reenviar e-mail
        </button>
      </div>
      <div
        v-else-if="auth.role === 'admin' && !auth.user?.mfa_enabled"
        role="status"
        class="mb-6 flex flex-wrap items-center gap-3 rounded-xl border border-danger/40 bg-danger/10 px-4 py-3 text-sm"
      >
        <ShieldAlert class="size-5 shrink-0 text-danger" aria-hidden="true" />
        <p class="min-w-0 flex-1">Contas de administrador devem usar verificação em duas etapas.</p>
        <RouterLink to="/conta" class="font-medium text-danger hover:underline">Ativar agora</RouterLink>
      </div>
      <RouterView />
    </main>
  </div>
</template>
