<script setup lang="ts">
import { reactive, ref } from 'vue'
import { RouterLink, useRouter } from 'vue-router'
import { Building2, UserRound } from 'lucide-vue-next'
import BrandLogo from '@/components/navigation/BrandLogo.vue'
import BaseButton from '@/components/ui/BaseButton.vue'
import FormField from '@/components/ui/FormField.vue'
import { useAuthStore } from '@/stores/auth'
import { toApiError } from '@/utils/apiError'

const auth = useAuthStore()
const router = useRouter()
const form = reactive({ role: 'freelancer' as 'freelancer' | 'contractor', name: '', email: '', phone: '', password: '' })
const errors = ref<Record<string, string>>({})
const general = ref('')
const loading = ref(false)

async function submit() {
  errors.value = {}
  general.value = ''
  loading.value = true
  try {
    await auth.register({ ...form })
    router.push(form.role === 'freelancer' ? '/perfil-profissional' : '/estabelecimentos')
  } catch (e) {
    const err = toApiError(e)
    errors.value = Object.fromEntries(err.fields.map((f) => [f.field, f.message]))
    if (!err.fields.length) general.value = err.message
  } finally {
    loading.value = false
  }
}

const roles = [
  { id: 'freelancer', label: 'Sou profissional', hint: 'Quero encontrar trabalhos', icon: UserRound },
  { id: 'contractor', label: 'Sou contratante', hint: 'Bar, restaurante, organizador', icon: Building2 },
] as const
</script>

<template>
  <div class="flex min-h-dvh items-center justify-center bg-sidebar px-4 py-10">
    <div class="w-full max-w-md">
      <div class="mb-6 flex justify-center"><BrandLogo /></div>
      <form class="space-y-4 rounded-2xl border border-line bg-surface p-6 shadow-xl" @submit.prevent="submit">
        <h1 class="text-lg font-semibold">Criar conta</h1>
        <div class="grid grid-cols-2 gap-2" role="radiogroup" aria-label="Tipo de conta">
          <button
            v-for="r in roles"
            :key="r.id"
            type="button"
            role="radio"
            :aria-checked="form.role === r.id"
            class="rounded-xl border p-3 text-left transition-colors"
            :class="form.role === r.id ? 'border-brand bg-brand-soft' : 'border-line hover:bg-surface-2'"
            @click="form.role = r.id"
          >
            <component :is="r.icon" class="mb-1 size-5 text-brand" aria-hidden="true" />
            <p class="text-sm font-medium">{{ r.label }}</p>
            <p class="text-xs text-muted">{{ r.hint }}</p>
          </button>
        </div>
        <FormField v-model="form.name" :label="form.role === 'contractor' ? 'Seu nome ou da empresa' : 'Nome completo'" autocomplete="name" required :error="errors.name" />
        <FormField v-model="form.email" label="E-mail" type="email" autocomplete="email" required :error="errors.email" />
        <FormField v-model="form.phone" label="Celular" type="tel" autocomplete="tel" placeholder="(31) 99999-0000" :error="errors.phone" />
        <FormField v-model="form.password" label="Senha" type="password" autocomplete="new-password" hint="Mínimo de 8 caracteres, com letras e números." required :error="errors.password" />
        <p v-if="general" role="alert" class="text-sm text-danger">{{ general }}</p>
        <BaseButton type="submit" class="w-full" :loading="loading">Criar conta</BaseButton>
        <p class="text-center text-sm text-muted">
          Já tem conta? <RouterLink to="/entrar" class="font-medium text-brand hover:underline">Entrar</RouterLink>
        </p>
      </form>
    </div>
  </div>
</template>
