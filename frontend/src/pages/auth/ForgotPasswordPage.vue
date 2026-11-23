<script setup lang="ts">
import { ref } from 'vue'
import { RouterLink } from 'vue-router'
import { MailCheck } from 'lucide-vue-next'
import BrandLogo from '@/components/navigation/BrandLogo.vue'
import BaseButton from '@/components/ui/BaseButton.vue'
import FormField from '@/components/ui/FormField.vue'
import { securityApi } from '@/services/api'
import { toApiError } from '@/utils/apiError'

const email = ref('')
const sent = ref(false)
const error = ref('')
const loading = ref(false)

async function submit() {
  error.value = ''
  loading.value = true
  try {
    await securityApi.forgotPassword(email.value)
    sent.value = true // mesma resposta exista ou não a conta
  } catch (e) {
    error.value = toApiError(e).message
  } finally {
    loading.value = false
  }
}
</script>

<template>
  <div class="flex min-h-dvh items-center justify-center bg-sidebar px-4">
    <div class="w-full max-w-sm">
      <div class="mb-6 flex justify-center"><BrandLogo /></div>
      <div class="space-y-4 rounded-2xl border border-line bg-surface p-6 shadow-xl">
        <template v-if="sent">
          <MailCheck class="size-10 text-success" aria-hidden="true" />
          <h1 class="text-lg font-semibold">Confira seu e-mail</h1>
          <p class="text-sm text-muted">
            Se existir uma conta com <strong>{{ email }}</strong>, enviamos um link para criar uma nova senha.
            Ele vale por 1 hora. Não chegou? Veja a caixa de spam.
          </p>
          <RouterLink to="/entrar" class="block text-center text-sm font-medium text-brand hover:underline">Voltar para o login</RouterLink>
        </template>
        <form v-else class="space-y-4" @submit.prevent="submit">
          <div>
            <h1 class="text-lg font-semibold">Esqueci minha senha</h1>
            <p class="text-sm text-muted">Informe o e-mail da conta e enviaremos um link para redefinir a senha.</p>
          </div>
          <FormField v-model="email" label="E-mail" type="email" autocomplete="email" required />
          <p v-if="error" role="alert" class="text-sm text-danger">{{ error }}</p>
          <BaseButton type="submit" class="w-full" :loading="loading">Enviar link</BaseButton>
          <RouterLink to="/entrar" class="block text-center text-sm text-muted hover:text-ink">Voltar para o login</RouterLink>
        </form>
      </div>
    </div>
  </div>
</template>
