<script setup lang="ts">
import { computed, ref } from 'vue'
import { Copy, MailWarning, ShieldCheck, ShieldOff } from 'lucide-vue-next'
import BaseButton from '@/components/ui/BaseButton.vue'
import BaseCard from '@/components/ui/BaseCard.vue'
import BaseModal from '@/components/ui/BaseModal.vue'
import FormField from '@/components/ui/FormField.vue'
import { securityApi } from '@/services/api'
import { useAuthStore } from '@/stores/auth'
import { useToastStore } from '@/stores/toast'
import type { Me } from '@/types/domain'
import { toApiError } from '@/utils/apiError'

const props = defineProps<{ me: Me }>()
const emit = defineEmits<{ changed: [] }>()
const auth = useAuthStore()
const toast = useToastStore()
const user = computed(() => props.me.user)

// ---- e-mail ----
const resending = ref(false)
async function resend() {
  resending.value = true
  try {
    await securityApi.resendVerification()
    toast.success('E-mail enviado', `Abra o link enviado para ${user.value.email}.`)
  } catch (e) {
    toast.error('Não foi possível reenviar', toApiError(e).message)
  } finally {
    resending.value = false
  }
}

// ---- ativação em etapas: senha → QR code → código → códigos de recuperação ----
type Step = 'password' | 'scan' | 'codes'
const setupOpen = ref(false)
const step = ref<Step>('password')
const password = ref('')
const code = ref('')
const secret = ref('')
const qr = ref('')
const recovery = ref<string[]>([])
const error = ref('')
const busy = ref(false)

function startSetup() {
  password.value = code.value = secret.value = qr.value = error.value = ''
  step.value = 'password'
  setupOpen.value = true
}

async function generate() {
  busy.value = true
  error.value = ''
  try {
    const s = await securityApi.mfaSetup(password.value)
    password.value = ''
    secret.value = s.secret
    // A biblioteca de QR code só é baixada aqui (quase ninguém abre esta etapa).
    const { toDataURL } = await import('qrcode')
    qr.value = await toDataURL(s.otpauth_uri, { margin: 1, width: 220 })
    step.value = 'scan'
  } catch (e) {
    const err = toApiError(e)
    error.value = err.fields[0]?.message ?? err.message
  } finally {
    busy.value = false
  }
}

async function enable() {
  busy.value = true
  error.value = ''
  try {
    const r = await securityApi.mfaEnable(code.value)
    // A API trocou a sessão por uma "com segundo fator" (as outras foram encerradas).
    auth.apply(r)
    recovery.value = r.recovery_codes
    step.value = 'codes'
    emit('changed')
  } catch (e) {
    error.value = toApiError(e).message
  } finally {
    busy.value = false
  }
}

function finish() {
  setupOpen.value = false
  recovery.value = []
  toast.success('Verificação em duas etapas ativada')
}

async function copyCodes() {
  await navigator.clipboard?.writeText(recovery.value.join('\n'))
  toast.success('Códigos copiados')
}

function downloadCodes() {
  const blob = new Blob([`Códigos de recuperação WorkEvent (${user.value.email})\n\n${recovery.value.join('\n')}\n\nCada código funciona uma única vez.\n`], { type: 'text/plain' })
  const a = document.createElement('a')
  a.href = URL.createObjectURL(blob)
  a.download = 'workevent-codigos-de-recuperacao.txt'
  a.click()
  URL.revokeObjectURL(a.href)
}

// ---- novos códigos / desativar ----
const action = ref<'disable' | 'regenerate' | null>(null)
async function confirmAction() {
  busy.value = true
  error.value = ''
  try {
    if (action.value === 'disable') {
      await securityApi.mfaDisable(password.value, code.value)
      auth.patchUser({ mfa_enabled: false })
      toast.success('Verificação em duas etapas desativada')
      action.value = null
    } else {
      recovery.value = (await securityApi.recoveryCodes(code.value)).recovery_codes
      step.value = 'codes'
      action.value = null
      setupOpen.value = true
    }
    emit('changed')
  } catch (e) {
    const err = toApiError(e)
    error.value = err.fields[0]?.message ?? err.message
  } finally {
    busy.value = false
  }
}
function openAction(a: 'disable' | 'regenerate') {
  password.value = code.value = error.value = ''
  action.value = a
}
</script>

<template>
  <BaseCard title="Segurança">
    <div class="space-y-5">
      <div class="flex flex-wrap items-start justify-between gap-3">
        <div class="flex items-start gap-3">
          <MailWarning v-if="!user.email_verified" class="mt-0.5 size-5 text-brand-strong" aria-hidden="true" />
          <ShieldCheck v-else class="mt-0.5 size-5 text-success" aria-hidden="true" />
          <div>
            <p class="text-sm font-medium">E-mail {{ user.email_verified ? 'confirmado' : 'não confirmado' }}</p>
            <p class="text-sm text-muted">
              {{ user.email_verified ? user.email : 'Confirme para publicar vagas e se candidatar a trabalhos.' }}
            </p>
          </div>
        </div>
        <BaseButton v-if="!user.email_verified" size="sm" variant="secondary" :loading="resending" @click="resend">Reenviar e-mail</BaseButton>
      </div>

      <div class="flex flex-wrap items-start justify-between gap-3 border-t border-line pt-5">
        <div class="flex items-start gap-3">
          <ShieldCheck v-if="user.mfa_enabled" class="mt-0.5 size-5 text-success" aria-hidden="true" />
          <ShieldOff v-else class="mt-0.5 size-5 text-muted" aria-hidden="true" />
          <div>
            <p class="text-sm font-medium">Verificação em duas etapas {{ user.mfa_enabled ? 'ativa' : 'desativada' }}</p>
            <p class="text-sm text-muted">
              <template v-if="user.mfa_enabled">{{ me.recovery_codes_left }} código(s) de recuperação disponíveis.</template>
              <template v-else>Além da senha, pede um código do app autenticador (Google Authenticator, Authy, 1Password…).</template>
            </p>
          </div>
        </div>
        <div class="flex gap-2">
          <BaseButton v-if="!user.mfa_enabled" size="sm" @click="startSetup">Ativar</BaseButton>
          <template v-else>
            <BaseButton size="sm" variant="secondary" @click="openAction('regenerate')">Novos códigos</BaseButton>
            <BaseButton size="sm" variant="ghost" @click="openAction('disable')">Desativar</BaseButton>
          </template>
        </div>
      </div>
    </div>

    <BaseModal :open="setupOpen" title="Verificação em duas etapas" @close="step === 'codes' ? finish() : (setupOpen = false)">
      <form v-if="step === 'password'" id="mfa-form" class="space-y-4" @submit.prevent="generate">
        <p class="text-sm text-muted">Confirme sua senha para continuar.</p>
        <FormField v-model="password" type="password" label="Senha" autocomplete="current-password" required :error="error" />
      </form>
      <form v-else-if="step === 'scan'" id="mfa-form" class="space-y-4" @submit.prevent="enable">
        <p class="text-sm">1. Escaneie o QR code com o app autenticador.</p>
        <img :src="qr" alt="QR code para o app autenticador" class="mx-auto size-56 rounded-lg bg-white p-2" />
        <details class="text-sm">
          <summary class="cursor-pointer text-muted">Não consegue escanear? Digite a chave</summary>
          <code class="mt-2 block rounded-lg bg-surface-2 p-2 font-mono text-xs break-all select-all">{{ secret }}</code>
        </details>
        <FormField v-model="code" label="2. Digite o código de 6 dígitos" autocomplete="one-time-code" placeholder="000000" required :error="error" />
      </form>
      <div v-else class="space-y-4">
        <p class="text-sm">
          <strong>Guarde estes códigos de recuperação</strong> em um lugar seguro. Cada um funciona uma única vez,
          caso você perca o celular. Eles não serão mostrados de novo.
        </p>
        <ul class="grid grid-cols-2 gap-2 rounded-lg bg-surface-2 p-3 font-mono text-sm">
          <li v-for="c in recovery" :key="c" class="text-center select-all">{{ c }}</li>
        </ul>
        <div class="flex gap-2">
          <BaseButton size="sm" variant="secondary" @click="copyCodes"><Copy class="size-4" /> Copiar</BaseButton>
          <BaseButton size="sm" variant="secondary" @click="downloadCodes">Baixar .txt</BaseButton>
        </div>
      </div>
      <template #footer>
        <template v-if="step !== 'codes'">
          <BaseButton variant="secondary" @click="setupOpen = false">Cancelar</BaseButton>
          <BaseButton type="submit" form="mfa-form" :loading="busy">{{ step === 'password' ? 'Continuar' : 'Ativar' }}</BaseButton>
        </template>
        <BaseButton v-else @click="finish">Já guardei os códigos</BaseButton>
      </template>
    </BaseModal>

    <BaseModal :open="!!action" :title="action === 'disable' ? 'Desativar verificação em duas etapas' : 'Gerar novos códigos de recuperação'" @close="action = null">
      <form id="mfa-action" class="space-y-4" @submit.prevent="confirmAction">
        <FormField v-if="action === 'disable'" v-model="password" type="password" label="Senha" autocomplete="current-password" required />
        <FormField v-model="code" :label="action === 'disable' ? 'Código do app (ou de recuperação)' : 'Código do app'" autocomplete="one-time-code" required />
        <p v-if="action === 'regenerate'" class="text-sm text-muted">Os códigos antigos deixam de funcionar.</p>
        <p v-if="error" role="alert" class="text-sm text-danger">{{ error }}</p>
      </form>
      <template #footer>
        <BaseButton variant="secondary" @click="action = null">Cancelar</BaseButton>
        <BaseButton type="submit" form="mfa-action" :variant="action === 'disable' ? 'danger' : 'primary'" :loading="busy">Confirmar</BaseButton>
      </template>
    </BaseModal>
  </BaseCard>
</template>
