<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { RouterLink } from 'vue-router'
import { Check, ChevronRight, Rocket, X } from 'lucide-vue-next'
import ProgressBar from '@/components/ui/ProgressBar.vue'
import { accountApi, catalogApi } from '@/services/api'
import { useAuthStore } from '@/stores/auth'
import type { ContractorDashboard, FreelancerDashboard, Me, Professional } from '@/types/domain'

/**
 * "Primeiros passos": guia a conta nova até a primeira candidatura (freelancer)
 * ou a primeira vaga publicada (contratante). Cada item é calculado a partir dos
 * dados reais — some sozinho quando tudo está feito (ou se a pessoa dispensar).
 */
const props = defineProps<{ dashboard: FreelancerDashboard | ContractorDashboard }>()
const auth = useAuthStore()
const me = ref<Me | null>(null)
const professional = ref<Professional | null>(null)
const establishments = ref<number | null>(null)
const storageKey = computed(() => `workevent:onboarding-dismissed:${auth.user?.id}`)
const dismissed = ref(false)

onMounted(async () => {
  try {
    dismissed.value = localStorage.getItem(storageKey.value) === '1'
  } catch {
    /* sem storage (modo privado): mostra normalmente */
  }
  if (dismissed.value) return
  const [m, extra] = await Promise.all([
    accountApi.me().catch(() => null),
    props.dashboard.role === 'freelancer'
      ? accountApi.professional().catch(() => null)
      : catalogApi.establishments({ limit: 1 }).catch(() => null),
  ])
  me.value = m
  if (props.dashboard.role === 'freelancer') professional.value = extra as Professional | null
  else establishments.value = (extra as { total: number } | null)?.total ?? null
})

function dismiss() {
  dismissed.value = true
  try {
    localStorage.setItem(storageKey.value, '1')
  } catch {
    /* ignora */
  }
}

interface Step {
  label: string
  hint: string
  to: string
  done: boolean
}
const steps = computed<Step[] | null>(() => {
  if (!me.value) return null
  const verified = !!auth.user?.email_verified
  const d = props.dashboard
  if (d.role === 'freelancer') {
    const p = me.value.freelancer
    const prof = professional.value
    return [
      { label: 'Confirmar seu e-mail', hint: 'Libera as candidaturas.', to: '/conta', done: verified },
      { label: 'Adicionar uma foto', hint: 'Perfis com foto recebem mais aprovações.', to: '/conta', done: !!p?.photo_url },
      { label: 'Contar sobre você e sua cidade', hint: 'Aparece para o contratante ao avaliar você.', to: '/conta', done: !!(p?.bio && p?.city) },
      { label: 'Escolher suas funções', hint: 'Garçom, bartender, segurança…', to: '/perfil-profissional', done: !!prof?.skills.length },
      { label: 'Informar sua disponibilidade', hint: 'Filtra vagas que cabem na sua agenda.', to: '/perfil-profissional', done: d.stats.availability_slots > 0 },
      {
        label: 'Fazer sua primeira candidatura',
        hint: 'Escolha uma vaga e candidate-se.',
        to: '/oportunidades',
        done: d.stats.pending_applications > 0 || d.stats.completed_works > 0 || d.upcoming.length > 0,
      },
    ]
  }
  const c = me.value.contractor
  return [
    { label: 'Confirmar seu e-mail', hint: 'Libera a publicação de vagas.', to: '/conta', done: verified },
    { label: 'Completar dados da empresa', hint: 'Nome e CPF/CNPJ passam confiança aos profissionais.', to: '/conta', done: !!(c?.company_name && c?.document) },
    { label: 'Cadastrar um estabelecimento', hint: 'O endereço onde os turnos acontecem.', to: '/estabelecimentos', done: (establishments.value ?? 0) > 0 },
    { label: 'Criar um evento', hint: 'Data, horário e local.', to: '/eventos', done: d.stats.active_events > 0 },
    { label: 'Publicar a primeira vaga', hint: 'Profissionais da região já podem se candidatar.', to: '/eventos', done: d.stats.open_opportunities > 0 || d.stats.hired_professionals > 0 },
  ]
})
const doneCount = computed(() => steps.value?.filter((s) => s.done).length ?? 0)
const next = computed(() => steps.value?.find((s) => !s.done))
</script>

<template>
  <section
    v-if="!dismissed && steps && next"
    aria-labelledby="onboarding-title"
    class="relative overflow-hidden rounded-xl border border-brand/40 bg-surface shadow-sm"
  >
    <div class="pointer-events-none absolute -top-16 -right-10 size-48 rounded-full bg-brand/10 blur-2xl" aria-hidden="true" />
    <div class="relative p-5">
      <div class="flex items-start justify-between gap-3">
        <div class="flex items-start gap-3">
          <span class="grid size-10 shrink-0 place-items-center rounded-xl bg-brand text-brand-ink"><Rocket class="size-5" aria-hidden="true" /></span>
          <div>
            <h2 id="onboarding-title" class="font-semibold">Primeiros passos</h2>
            <p class="text-sm text-muted">{{ doneCount }} de {{ steps.length }} concluídos — próximo: {{ next.label.toLowerCase() }}.</p>
          </div>
        </div>
        <button type="button" class="rounded-lg p-1.5 text-muted hover:bg-surface-2 hover:text-ink" aria-label="Dispensar primeiros passos" @click="dismiss">
          <X class="size-4" />
        </button>
      </div>
      <ProgressBar class="mt-4" size="md" :value="doneCount" :max="steps.length" :label="`${doneCount} de ${steps.length} passos concluídos`" />
      <ol class="mt-4 grid gap-2 sm:grid-cols-2">
        <li v-for="s in steps" :key="s.label" class="min-w-0">
          <RouterLink
            :to="s.to"
            class="group flex items-center gap-3 rounded-lg border px-3 py-2.5 transition-colors"
            :class="s.done ? 'border-transparent bg-surface-2/60' : s === next ? 'border-brand/60 bg-brand-soft/50 hover:border-brand' : 'border-line hover:border-brand/60'"
          >
            <span
              class="grid size-6 shrink-0 place-items-center rounded-full border text-xs"
              :class="s.done ? 'border-success bg-success text-white' : 'border-line'"
              :aria-label="s.done ? 'Concluído' : 'Pendente'"
            >
              <Check v-if="s.done" class="size-3.5" aria-hidden="true" />
            </span>
            <span class="min-w-0 flex-1">
              <span class="block text-sm font-medium" :class="s.done ? 'text-muted line-through' : ''">{{ s.label }}</span>
              <span v-if="!s.done" class="block truncate text-xs text-muted">{{ s.hint }}</span>
            </span>
            <ChevronRight v-if="!s.done" class="size-4 text-muted group-hover:text-brand-strong" aria-hidden="true" />
          </RouterLink>
        </li>
      </ol>
    </div>
  </section>
</template>
