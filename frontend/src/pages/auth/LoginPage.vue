<script setup lang="ts">
import { reactive, ref } from 'vue'
import { RouterLink, useRoute, useRouter } from 'vue-router'
import { ShieldCheck } from 'lucide-vue-next'
import BrandLogo from '@/components/navigation/BrandLogo.vue'
import BaseButton from '@/components/ui/BaseButton.vue'
import FormField from '@/components/ui/FormField.vue'
import { useAuthStore } from '@/stores/auth'
import { toApiError } from '@/utils/apiError'

const auth = useAuthStore()
const router = useRouter()
const route = useRoute()
const form = reactive({ email: '', password: '' })
const mfaToken = ref('')
const code = ref('')
const useRecovery = ref(false)
const error = ref('')
const loading = ref(false)

function done() {
  const raw = typeof route.query.next === 'string' ? route.query.next : ''
  router.push(raw.startsWith('/') && !raw.startsWith('//') ? raw : '/') // nada de redirecionamento externo
}

async function submit() {
  error.value = ''
  loading.value = true
  try {
    const challenge = await auth.login(form.email, form.password)
    if (challenge) {
      mfaToken.value = challenge.mfaToken
      form.password = '' // a senha não fica na memória da página
    } else done()
  } catch (e) {
    error.value = toApiError(e).message
  } finally {
    loading.value = false
  }
}

async function submitCode() {
  error.value = ''
  loading.value = true
  try {
    await auth.completeMfa(mfaToken.value, code.value)
    done()
  } catch (e) {
    const err = toApiError(e)
    error.value = err.message
    if (err.code === 'MFA_CHALLENGE_EXPIRED') {
      mfaToken.value = ''
      code.value = ''
    }
  } finally {
    loading.value = false
  }
}
</script>

<template>
  <div class="flex min-h-dvh items-center justify-center bg-sidebar px-4">
    <div class="w-full max-w-sm">
      <div class="mb-6 flex justify-center"><BrandLogo /></div>
      <form v-if="!mfaToken" class="space-y-4 rounded-2xl border border-line bg-surface p-6 shadow-xl" @submit.prevent="submit">
        <div>
          <h1 class="text-lg font-semibold">Entrar</h1>
          <p class="text-sm text-muted">Gestão de freelancers para bares, eventos e festivais.</p>
        </div>
        <FormField v-model="form.email" label="E-mail" type="email" autocomplete="email" required />
        <FormField v-model="form.password" label="Senha" type="password" autocomplete="current-password" required />
        <div class="-mt-2 text-right">
          <RouterLink to="/esqueci-senha" class="text-xs text-muted hover:text-brand">Esqueci minha senha</RouterLink>
        </div>
        <p v-if="error" role="alert" class="text-sm text-danger">{{ error }}</p>
        <BaseButton type="submit" class="w-full" :loading="loading">Entrar</BaseButton>
        <p class="text-center text-sm text-muted">
          Ainda não tem conta? <RouterLink to="/cadastro" class="font-medium text-brand hover:underline">Criar conta</RouterLink>
        </p>
      </form>

      <form v-else class="space-y-4 rounded-2xl border border-line bg-surface p-6 shadow-xl" @submit.prevent="submitCode">
        <div class="flex items-start gap-3">
          <ShieldCheck class="mt-0.5 size-6 shrink-0 text-brand" aria-hidden="true" />
          <div>
            <h1 class="text-lg font-semibold">Verificação em duas etapas</h1>
            <p class="text-sm text-muted">
              {{ useRecovery ? 'Digite um dos seus códigos de recuperação (ex.: ABCD-2345).' : 'Digite o código de 6 dígitos do seu app autenticador.' }}
            </p>
          </div>
        </div>
        <FormField
          v-model="code"
          :label="useRecovery ? 'Código de recuperação' : 'Código'"
          :autocomplete="useRecovery ? 'off' : 'one-time-code'"
          :placeholder="useRecovery ? 'XXXX-XXXX' : '000000'"
          required
        />
        <p v-if="error" role="alert" class="text-sm text-danger">{{ error }}</p>
        <BaseButton type="submit" class="w-full" :loading="loading">Confirmar</BaseButton>
        <div class="flex justify-between text-xs">
          <button type="button" class="text-muted hover:text-brand" @click="useRecovery = !useRecovery; code = ''">
            {{ useRecovery ? 'Usar o app autenticador' : 'Perdi o acesso ao app' }}
          </button>
          <button type="button" class="text-muted hover:text-ink" @click="mfaToken = ''; code = ''; error = ''">Voltar</button>
        </div>
      </form>
    </div>
  </div>
</template>
