<script setup lang="ts">
import { reactive, ref } from 'vue'
import { RouterLink, useRoute, useRouter } from 'vue-router'
import BrandLogo from '@/components/navigation/BrandLogo.vue'
import BaseButton from '@/components/ui/BaseButton.vue'
import FormField from '@/components/ui/FormField.vue'
import { useAuthStore } from '@/stores/auth'
import { toApiError } from '@/utils/apiError'

const auth = useAuthStore()
const router = useRouter()
const route = useRoute()
const form = reactive({ email: '', password: '' })
const error = ref('')
const loading = ref(false)

async function submit() {
  error.value = ''
  loading.value = true
  try {
    await auth.login(form.email, form.password)
    const raw = typeof route.query.next === 'string' ? route.query.next : ''
    router.push(raw.startsWith('/') && !raw.startsWith('//') ? raw : '/') // nada de redirecionamento externo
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
      <form class="space-y-4 rounded-2xl border border-line bg-surface p-6 shadow-xl" @submit.prevent="submit">
        <div>
          <h1 class="text-lg font-semibold">Entrar</h1>
          <p class="text-sm text-muted">Gestão de freelancers para bares, eventos e festivais.</p>
        </div>
        <FormField v-model="form.email" label="E-mail" type="email" autocomplete="email" required />
        <FormField v-model="form.password" label="Senha" type="password" autocomplete="current-password" required />
        <p v-if="error" role="alert" class="text-sm text-danger">{{ error }}</p>
        <BaseButton type="submit" class="w-full" :loading="loading">Entrar</BaseButton>
        <p class="text-center text-sm text-muted">
          Ainda não tem conta? <RouterLink to="/cadastro" class="font-medium text-brand hover:underline">Criar conta</RouterLink>
        </p>
      </form>
    </div>
  </div>
</template>
