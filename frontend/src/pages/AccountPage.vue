<script setup lang="ts">
import { onMounted, reactive, ref } from 'vue'
import BaseButton from '@/components/ui/BaseButton.vue'
import BaseCard from '@/components/ui/BaseCard.vue'
import ErrorState from '@/components/ui/ErrorState.vue'
import FormField from '@/components/ui/FormField.vue'
import SkeletonBlock from '@/components/ui/SkeletonBlock.vue'
import PhotoUploader from '@/components/account/PhotoUploader.vue'
import SecurityCard from '@/components/account/SecurityCard.vue'
import { useAsync } from '@/composables/useAsync'
import { accountApi } from '@/services/api'
import { useAuthStore } from '@/stores/auth'
import { useToastStore } from '@/stores/toast'
import type { Me } from '@/types/domain'
import { toApiError } from '@/utils/apiError'
import { UFS } from '@/utils/labels'

const auth = useAuthStore()
const toast = useToastStore()
const me = useAsync(() => accountApi.me())
const form = reactive({ name: '', phone: '', bio: '', city: '', state: '', photo_url: '', company_name: '', document: '' })
const errors = ref<Record<string, string>>({})
const saving = ref(false)

onMounted(async () => {
  const m = await me.execute()
  if (!m) return
  Object.assign(form, { name: m.user.name, phone: m.user.phone ?? '' }, m.freelancer ?? {}, m.contractor ?? {})
})

async function save() {
  errors.value = {}
  saving.value = true
  try {
    const m = await accountApi.update({ ...form })
    me.data.value = m
    auth.setName(m.user.name)
    toast.success('Dados atualizados')
  } catch (e) {
    const err = toApiError(e)
    errors.value = Object.fromEntries(err.fields.map((f) => [f.field, f.message]))
    if (!err.fields.length) toast.error('Não foi possível salvar', err.message)
  } finally {
    saving.value = false
  }
}

function photoUpdated(m: Me) {
  me.data.value = m
  form.photo_url = m.freelancer?.photo_url ?? ''
}

const pwd = reactive({ current: '', next: '' })
const pwdError = ref('')
async function changePassword() {
  pwdError.value = ''
  try {
    await accountApi.changePassword(pwd.current, pwd.next)
    pwd.current = pwd.next = ''
    toast.success('Senha alterada', 'Suas outras sessões foram encerradas.')
  } catch (e) {
    const err = toApiError(e)
    pwdError.value = err.fields[0]?.message ?? err.message
  }
}
</script>

<template>
  <div class="space-y-6">
    <SkeletonBlock v-if="!me.data.value && !me.error.value" class="h-72" />
    <BaseCard v-else-if="me.error.value && !me.data.value"><ErrorState :error="me.error.value" @retry="me.execute()" /></BaseCard>
    <template v-else-if="me.data.value">
      <BaseCard title="Seus dados" :subtitle="me.data.value.user.email">
        <form class="grid gap-4 sm:grid-cols-2" @submit.prevent="save">
          <FormField v-model="form.name" label="Nome" required :error="errors.name" />
          <FormField v-model="form.phone" label="Celular" type="tel" :error="errors.phone" />
          <template v-if="me.data.value.contractor">
            <FormField v-model="form.company_name" label="Empresa" :error="errors.company_name" />
            <FormField v-model="form.document" label="CPF ou CNPJ" hint="Somente números" :error="errors.document" />
          </template>
          <FormField v-model="form.city" label="Cidade" :error="errors.city" />
          <FormField v-model="form.state" as="select" label="UF" :error="errors.state"><option value="">—</option><option v-for="u in UFS" :key="u">{{ u }}</option></FormField>
          <template v-if="me.data.value.freelancer">
            <div class="sm:col-span-2"><PhotoUploader :url="me.data.value.freelancer.photo_url" :name="me.data.value.user.name" @updated="photoUpdated" /></div>
            <FormField v-model="form.bio" class="sm:col-span-2" as="textarea" :rows="4" label="Sobre você" hint="Aparece para os contratantes quando você se candidata." :error="errors.bio" />
          </template>
          <div class="sm:col-span-2"><BaseButton type="submit" :loading="saving">Salvar</BaseButton></div>
        </form>
      </BaseCard>
      <SecurityCard :me="me.data.value" @changed="me.execute()" />
      <BaseCard title="Senha">
        <form class="grid gap-4 sm:grid-cols-2" @submit.prevent="changePassword">
          <FormField v-model="pwd.current" type="password" label="Senha atual" autocomplete="current-password" required />
          <FormField v-model="pwd.next" type="password" label="Nova senha" autocomplete="new-password" hint="8+ caracteres com letras e números" required />
          <p v-if="pwdError" role="alert" class="text-sm text-danger sm:col-span-2">{{ pwdError }}</p>
          <div class="sm:col-span-2"><BaseButton type="submit" variant="secondary">Alterar senha</BaseButton></div>
        </form>
      </BaseCard>
    </template>
  </div>
</template>
