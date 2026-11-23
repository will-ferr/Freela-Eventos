<script setup lang="ts">
import { ref } from 'vue'
import { RouterLink, useRoute, useRouter } from 'vue-router'
import BrandLogo from '@/components/navigation/BrandLogo.vue'
import BaseButton from '@/components/ui/BaseButton.vue'
import FormField from '@/components/ui/FormField.vue'
import { securityApi } from '@/services/api'
import { useAuthStore } from '@/stores/auth'
import { useToastStore } from '@/stores/toast'
import { toApiError } from '@/utils/apiError'

const route = useRoute()
const router = useRouter()
const auth = useAuthStore()
const toast = useToastStore()
const token = typeof route.query.token === 'string' ? route.query.token : ''
const password = ref('')
const confirm = ref('')
const error = ref('')
const loading = ref(false)

async function submit() {
  error.value = ''
  if (password.value !== confirm.value) {
    error.value = 'As senhas não conferem.'
    return
  }
  loading.value = true
  try {
    await securityApi.resetPassword(token, password.value)
    auth.clear() // todas as sessões foram encerradas
    toast.success('Senha alterada', 'Entre com a nova senha.')
    router.replace({ name: 'login' })
  } catch (e) {
    const err = toApiError(e)
    error.value = err.fields[0]?.message ?? err.message
  } finally {
    loading.value = false
  }
}
</script>

<template>
  <div class="flex min-h-dvh items-center justify-center bg-sidebar px-4">
    <div class="w-full max-w-sm">
      <div class="mb-6 flex justify-center"><BrandLogo /></div>
      <div class="rounded-2xl border border-line bg-surface p-6 shadow-xl">
        <div v-if="!token" class="space-y-3">
          <h1 class="text-lg font-semibold">Link incompleto</h1>
          <p class="text-sm text-muted">Abra o link exatamente como chegou no e-mail ou peça um novo.</p>
          <RouterLink to="/esqueci-senha" class="text-sm font-medium text-brand hover:underline">Pedir novo link</RouterLink>
        </div>
        <form v-else class="space-y-4" @submit.prevent="submit">
          <div>
            <h1 class="text-lg font-semibold">Criar nova senha</h1>
            <p class="text-sm text-muted">Por segurança, você sairá de todos os dispositivos.</p>
          </div>
          <FormField v-model="password" label="Nova senha" type="password" autocomplete="new-password" hint="8+ caracteres com letras e números" required />
          <FormField v-model="confirm" label="Repita a senha" type="password" autocomplete="new-password" required />
          <p v-if="error" role="alert" class="text-sm text-danger">
            {{ error }}
            <RouterLink v-if="error.includes('expirado')" to="/esqueci-senha" class="font-medium text-brand hover:underline">Pedir novo link</RouterLink>
          </p>
          <BaseButton type="submit" class="w-full" :loading="loading">Salvar nova senha</BaseButton>
        </form>
      </div>
    </div>
  </div>
</template>
