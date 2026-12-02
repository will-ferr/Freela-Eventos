<script setup lang="ts">
import { ref, watch } from 'vue'
import { RouterLink, RouterView, useRoute } from 'vue-router'
import { MailWarning, Menu, ShieldAlert, X } from 'lucide-vue-next'
import BottomNav from '@/components/navigation/BottomNav.vue'
import BrandLogo from '@/components/navigation/BrandLogo.vue'
import NotificationBell from '@/components/navigation/NotificationBell.vue'
import RouteProgress from '@/components/navigation/RouteProgress.vue'
import SidebarNav from '@/components/navigation/SidebarNav.vue'
import UserMenu from '@/components/navigation/UserMenu.vue'
import { securityApi } from '@/services/api'
import { useAuthStore } from '@/stores/auth'
import { useToastStore } from '@/stores/toast'
import { toApiError } from '@/utils/apiError'

const auth = useAuthStore()
const route = useRoute()
const toast = useToastStore()
const drawerOpen = ref(false)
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

// Fecha o menu mobile ao trocar de rota (inclusive via botão voltar) e com Esc.
watch(
  () => route.fullPath,
  () => (drawerOpen.value = false),
)
function onKey(e: KeyboardEvent) {
  if (e.key === 'Escape') drawerOpen.value = false
}
</script>

<template>
  <div class="min-h-dvh lg:pl-64" @keydown="onKey">
    <a
      href="#conteudo"
      class="sr-only focus:not-sr-only focus:fixed focus:top-3 focus:left-3 focus:z-[70] focus:rounded-lg focus:bg-brand focus:px-4 focus:py-2 focus:text-sm focus:font-semibold focus:text-brand-ink"
    >
      Pular para o conteúdo
    </a>
    <RouteProgress />

    <!-- Sidebar fixa (desktop) -->
    <aside class="fixed inset-y-0 left-0 hidden w-64 flex-col bg-sidebar lg:flex">
      <div class="flex h-16 items-center px-6"><BrandLogo /></div>
      <SidebarNav />
      <p class="px-6 pb-4 text-[11px] text-slate-400">WorkEvent · freelancers para eventos</p>
    </aside>

    <!-- Drawer (mobile): menu completo, aberto pelo "Mais" da barra inferior -->
    <Transition
      enter-from-class="opacity-0"
      enter-active-class="transition-opacity duration-200"
      leave-to-class="opacity-0"
      leave-active-class="transition-opacity duration-150"
    >
      <div v-if="drawerOpen" class="fixed inset-0 z-40 lg:hidden">
        <div class="absolute inset-0 bg-black/50" aria-hidden="true" @click="drawerOpen = false" />
        <aside id="mobile-nav" class="relative flex h-full w-72 max-w-[85vw] flex-col bg-sidebar" aria-label="Menu">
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
    <header class="sticky top-0 z-30 flex h-14 items-center gap-2 border-b border-line bg-surface/90 px-4 backdrop-blur sm:h-16 sm:px-6">
      <h1 class="truncate text-base font-semibold">{{ route.meta.title }}</h1>
      <div class="ml-auto flex items-center gap-1 sm:gap-2">
        <NotificationBell />
        <button
          type="button"
          class="hidden rounded-lg p-2 text-muted hover:bg-surface-2 md:block lg:hidden"
          aria-label="Abrir menu"
          aria-controls="mobile-nav"
          :aria-expanded="drawerOpen"
          @click="drawerOpen = true"
        >
          <Menu class="size-5" />
        </button>
        <UserMenu />
      </div>
    </header>

    <main id="conteudo" tabindex="-1" class="mx-auto w-full max-w-6xl px-4 pt-5 pb-28 outline-none sm:px-6 lg:pt-8 lg:pb-10">
      <div
        v-if="auth.user && !auth.user.email_verified"
        role="status"
        class="mb-6 flex flex-wrap items-center gap-3 rounded-xl border border-brand/40 bg-brand-soft px-4 py-3 text-sm"
      >
        <MailWarning class="size-5 shrink-0 text-brand-strong" aria-hidden="true" />
        <p class="min-w-0 flex-1">
          Confirme seu e-mail (<strong>{{ auth.user.email }}</strong>) para
          {{ auth.role === 'freelancer' ? 'se candidatar a vagas' : 'publicar vagas' }}.
        </p>
        <button type="button" class="font-medium text-brand-strong hover:underline disabled:opacity-60" :disabled="resending" @click="resend">
          Reenviar e-mail
        </button>
      </div>
      <div
        v-else-if="auth.role === 'admin' && !auth.user?.mfa_enabled"
        role="status"
        class="mb-6 flex flex-wrap items-center gap-3 rounded-xl border border-danger/40 bg-danger-soft px-4 py-3 text-sm"
      >
        <ShieldAlert class="size-5 shrink-0 text-danger" aria-hidden="true" />
        <p class="min-w-0 flex-1">Contas de administrador devem usar verificação em duas etapas.</p>
        <RouterLink to="/conta" class="font-medium text-danger hover:underline">Ativar agora</RouterLink>
      </div>
      <RouterView v-slot="{ Component, route: r }">
        <Transition
          mode="out-in"
          enter-from-class="opacity-0 translate-y-1"
          enter-active-class="transition duration-200 ease-out"
          leave-to-class="opacity-0"
          leave-active-class="transition duration-100"
        >
          <component :is="Component" :key="r.path" />
        </Transition>
      </RouterView>
    </main>

    <BottomNav @more="drawerOpen = true" />
  </div>
</template>
