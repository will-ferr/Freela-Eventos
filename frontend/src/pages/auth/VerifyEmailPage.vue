<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { RouterLink, useRoute } from 'vue-router'
import { CircleCheck, CircleX, LoaderCircle } from 'lucide-vue-next'
import AuthLayout from '@/layouts/AuthLayout.vue'
import { securityApi } from '@/services/api'
import { useAuthStore } from '@/stores/auth'
import { toApiError } from '@/utils/apiError'

const route = useRoute()
const auth = useAuthStore()
const state = ref<'loading' | 'ok' | 'error'>('loading')
const message = ref('')

onMounted(async () => {
  const token = typeof route.query.token === 'string' ? route.query.token : ''
  try {
    await securityApi.verifyEmail(token)
    state.value = 'ok'
    // Logado neste navegador: renova a sessão para liberar vagas/candidaturas na hora.
    if (auth.isAuthenticated) await auth.reload()
  } catch (e) {
    state.value = 'error'
    message.value = toApiError(e).message
  }
})
</script>

<template>
  <AuthLayout>
      <div class="space-y-3 rounded-2xl border border-line bg-surface p-6 text-center shadow-xl" aria-live="polite">
        <template v-if="state === 'loading'">
          <LoaderCircle class="mx-auto size-10 animate-spin text-muted" aria-hidden="true" />
          <p class="text-sm text-muted">Confirmando seu e-mail…</p>
        </template>
        <template v-else-if="state === 'ok'">
          <CircleCheck class="mx-auto size-10 text-success" aria-hidden="true" />
          <h1 class="text-xl font-semibold tracking-tight">E-mail confirmado!</h1>
          <p class="text-sm text-muted">Agora você pode publicar vagas e se candidatar a trabalhos.</p>
          <RouterLink :to="auth.isAuthenticated ? '/' : '/entrar'" class="inline-flex h-10 items-center rounded-lg bg-brand px-4 text-sm font-medium text-brand-ink">
            {{ auth.isAuthenticated ? 'Ir para o painel' : 'Entrar' }}
          </RouterLink>
        </template>
        <template v-else>
          <CircleX class="mx-auto size-10 text-danger" aria-hidden="true" />
          <h1 class="text-xl font-semibold tracking-tight">Não foi possível confirmar</h1>
          <p class="text-sm text-muted">{{ message }} Entre na sua conta para receber um novo link.</p>
          <RouterLink to="/" class="text-sm font-medium text-brand-strong hover:underline">Ir para o app</RouterLink>
        </template>
      </div>
  </AuthLayout>
</template>
