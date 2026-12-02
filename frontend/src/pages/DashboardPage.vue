<script setup lang="ts">
import { computed, onMounted } from 'vue'
import { RouterLink } from 'vue-router'
import {
  ArrowRight,
  BadgeDollarSign,
  BriefcaseBusiness,
  Building2,
  CalendarCheck,
  CalendarDays,
  CalendarPlus,
  CircleAlert,
  Clock,
  ListChecks,
  Search,
  Star,
  UserCheck,
  Users,
  Wallet,
} from 'lucide-vue-next'
import BarChart from '@/components/charts/BarChart.vue'
import OnboardingChecklist from '@/components/onboarding/OnboardingChecklist.vue'
import StarRating from '@/components/common/StarRating.vue'
import StatusPill from '@/components/common/StatusPill.vue'
import BaseCard from '@/components/ui/BaseCard.vue'
import DateBadge from '@/components/ui/DateBadge.vue'
import EmptyState from '@/components/ui/EmptyState.vue'
import ErrorState from '@/components/ui/ErrorState.vue'
import PageHeader from '@/components/ui/PageHeader.vue'
import SkeletonBlock from '@/components/ui/SkeletonBlock.vue'
import StatTile from '@/components/ui/StatTile.vue'
import { useAsync } from '@/composables/useAsync'
import { platformApi } from '@/services/api'
import { useAuthStore } from '@/stores/auth'
import type { AdminDashboard, ContractorDashboard, FreelancerDashboard, ScheduleItem } from '@/types/domain'
import { WORKER_STATUS, fmtTime, money } from '@/utils/labels'

const auth = useAuthStore()
const dash = useAsync(() => platformApi.dashboard())
onMounted(() => dash.execute())

const f = computed(() => (dash.data.value?.role === 'freelancer' ? (dash.data.value as FreelancerDashboard) : null))
const c = computed(() => (dash.data.value?.role === 'contractor' ? (dash.data.value as ContractorDashboard) : null))
const a = computed(() => (dash.data.value?.role === 'admin' ? (dash.data.value as AdminDashboard) : null))

const greeting = computed(() => {
  const h = new Date().getHours()
  const first = auth.user?.name.split(' ')[0] ?? ''
  return `${h < 12 ? 'Bom dia' : h < 18 ? 'Boa tarde' : 'Boa noite'}, ${first}`
})
const today = new Date().toLocaleDateString('pt-BR', { weekday: 'long', day: 'numeric', month: 'long' })
const monthLabel = (m: string) => new Date(`${m}-01T12:00:00`).toLocaleDateString('pt-BR', { month: 'short' })

/** "Hoje", "Amanhã" ou "em N dias" — mais rápido de ler que a data. */
function relative(iso: string) {
  const start = new Date(new Date().toDateString()).getTime()
  const days = Math.round((new Date(new Date(iso).toDateString()).getTime() - start) / 86_400_000)
  return days <= 0 ? 'Hoje' : days === 1 ? 'Amanhã' : `Em ${days} dias`
}

interface Todo {
  text: string
  to: string
  cta: string
}
// O que pede ação agora, em ordem de urgência. Lista vazia = tudo em dia.
const todos = computed<Todo[]>(() => {
  const out: Todo[] = []
  if (f.value) {
    const s = f.value.stats
    if (!s.availability_slots)
      out.push({ text: 'Cadastre seus horários disponíveis para ver vagas que cabem na sua agenda.', to: '/perfil-profissional', cta: 'Definir horários' })
    if (s.pending_cents)
      out.push({ text: `Você tem ${money(s.pending_cents)} a receber de trabalhos concluídos.`, to: '/financeiro', cta: 'Ver extrato' })
  }
  if (c.value) {
    const s = c.value.stats
    if (s.pending_applications)
      out.push({ text: `${s.pending_applications} candidatura(s) esperando sua decisão.`, to: '/eventos', cta: 'Analisar' })
    if (s.pending_cents)
      out.push({ text: `${money(s.pending_cents)} em pagamentos pendentes para a equipe.`, to: '/financeiro', cta: 'Pagar' })
    if (!s.active_events) out.push({ text: 'Nenhum evento ativo. Crie um e publique as vagas.', to: '/eventos', cta: 'Criar evento' })
  }
  return out
})

const nextUp = (list: ScheduleItem[]) => list.slice(0, 6)
</script>

<template>
  <div class="space-y-6">
    <PageHeader :title="greeting" :eyebrow="today">
      <template v-if="auth.role === 'freelancer'" #actions>
        <RouterLink to="/oportunidades" class="inline-flex h-10 items-center justify-center gap-2 rounded-lg bg-brand px-4 text-sm font-semibold text-brand-ink hover:brightness-110">
          <Search class="size-4" aria-hidden="true" /> Buscar vagas
        </RouterLink>
      </template>
      <template v-else-if="auth.role === 'contractor'" #actions>
        <RouterLink to="/eventos" class="inline-flex h-10 items-center justify-center gap-2 rounded-lg bg-brand px-4 text-sm font-semibold text-brand-ink hover:brightness-110">
          <CalendarPlus class="size-4" aria-hidden="true" /> Novo evento
        </RouterLink>
      </template>
    </PageHeader>

    <div v-if="!dash.data.value && !dash.error.value" class="grid grid-cols-2 gap-3 lg:grid-cols-4">
      <SkeletonBlock v-for="i in 4" :key="i" class="h-32" />
      <SkeletonBlock class="col-span-2 h-48 lg:col-span-4" />
    </div>
    <BaseCard v-else-if="dash.error.value && !dash.data.value">
      <ErrorState :error="dash.error.value" :retrying="dash.loading.value" @retry="dash.execute()" />
    </BaseCard>

    <template v-else-if="f || c">
      <OnboardingChecklist :dashboard="(f ?? c)!" />
      <!-- Indicadores -->
      <div v-if="f" class="grid grid-cols-2 gap-3 lg:grid-cols-4">
        <StatTile
:icon="Wallet" label="Ganhos do mês" :value="money(f.stats.earned_month_cents)"
          :hint="f.stats.pending_cents ? `${money(f.stats.pending_cents)} a receber` : undefined" to="/financeiro" />
        <StatTile :icon="ListChecks" label="Candidaturas em análise" :value="f.stats.pending_applications" to="/candidaturas" />
        <StatTile :icon="CalendarCheck" label="Trabalhos concluídos" :value="f.stats.completed_works" to="/agenda" />
        <StatTile
:icon="Star" label="Sua avaliação" :value="f.stats.rating_count ? f.stats.rating_avg.toFixed(1) : '—'"
          :hint="`${f.stats.rating_count} avaliação(ões)`" to="/avaliacoes" />
      </div>
      <div v-else-if="c" class="grid grid-cols-2 gap-3 lg:grid-cols-4">
        <StatTile
:icon="ListChecks" label="Candidaturas para analisar" :value="c.stats.pending_applications" to="/eventos"
          :highlight="c.stats.pending_applications > 0" />
        <StatTile
:icon="BriefcaseBusiness" label="Vagas abertas" :value="c.stats.open_opportunities"
          :hint="`${c.stats.active_events} evento(s) ativo(s)`" to="/eventos" />
        <StatTile :icon="UserCheck" label="Profissionais escalados" :value="c.stats.hired_professionals" hint="em turnos futuros" to="/agenda" />
        <StatTile
:icon="BadgeDollarSign" label="Pago no mês" :value="money(c.stats.spent_month_cents)"
          :hint="c.stats.pending_cents ? `${money(c.stats.pending_cents)} pendentes` : undefined" to="/financeiro" />
      </div>

      <div class="grid gap-6 lg:grid-cols-[minmax(0,1fr)_20rem]">
        <!-- Próximos turnos -->
        <BaseCard :title="f ? 'Seus próximos trabalhos' : 'Próximas escalas'">
          <template #actions>
            <RouterLink to="/agenda" class="inline-flex items-center gap-1 text-sm font-medium text-brand-strong hover:underline">
              Agenda <ArrowRight class="size-4" aria-hidden="true" />
            </RouterLink>
          </template>
          <template v-if="f">
            <EmptyState
v-if="!f.upcoming.length" :icon="CalendarDays" title="Nenhum trabalho agendado"
              description="Candidate-se a vagas: quando o contratante aprovar, o turno aparece aqui.">
              <RouterLink to="/oportunidades" class="text-sm font-semibold text-brand-strong hover:underline">Ver vagas abertas</RouterLink>
            </EmptyState>
            <ul v-else class="-my-2 divide-y divide-line">
              <li v-for="w in nextUp(f.upcoming)" :key="w.worker_id" class="flex items-center gap-4 py-3">
                <DateBadge :date="w.starts_at" />
                <div class="min-w-0 flex-1">
                  <p class="truncate font-medium">{{ w.opportunity_title }}</p>
                  <p class="truncate text-sm text-muted">{{ w.establishment_name }} · {{ w.event_name }}</p>
                  <p class="mt-0.5 flex items-center gap-1 text-xs text-muted">
                    <Clock class="size-3.5" aria-hidden="true" /> {{ relative(w.starts_at) }} · {{ fmtTime(w.starts_at) }}–{{ fmtTime(w.ends_at) }}
                    · <span class="font-medium text-ink">{{ money(w.estimated_pay_cents) }}</span>
                  </p>
                </div>
                <StatusPill class="hidden sm:inline-flex" :map="WORKER_STATUS" :value="w.worker_status" />
              </li>
            </ul>
          </template>
          <template v-else-if="c">
            <EmptyState
v-if="!c.upcoming.length" :icon="Users" title="Ninguém escalado ainda"
              description="Publique vagas nos seus eventos e aprove candidatos para montar a equipe.">
              <RouterLink to="/eventos" class="text-sm font-semibold text-brand-strong hover:underline">Ir para eventos</RouterLink>
            </EmptyState>
            <ul v-else class="-my-2 divide-y divide-line">
              <li v-for="w in nextUp(c.upcoming)" :key="w.worker_id">
                <RouterLink :to="`/eventos/${w.event_id}`" class="flex items-center gap-4 py-3 hover:opacity-80">
                  <DateBadge :date="w.starts_at" />
                  <div class="min-w-0 flex-1">
                    <p class="truncate font-medium">{{ w.freelancer_name }}</p>
                    <p class="truncate text-sm text-muted">{{ w.category_name }} · {{ w.event_name }}</p>
                    <p class="mt-0.5 text-xs text-muted">{{ relative(w.starts_at) }} · {{ fmtTime(w.starts_at) }}–{{ fmtTime(w.ends_at) }}</p>
                  </div>
                  <StatusPill class="hidden sm:inline-flex" :map="WORKER_STATUS" :value="w.worker_status" />
                </RouterLink>
              </li>
            </ul>
          </template>
        </BaseCard>

        <!-- Pendências -->
        <div class="space-y-6">
          <BaseCard title="Para fazer agora">
            <p v-if="!todos.length" class="flex items-center gap-2 text-sm text-muted">
              <CalendarCheck class="size-4 text-success" aria-hidden="true" /> Tudo em dia por aqui.
            </p>
            <ul v-else class="space-y-3">
              <li v-for="t in todos" :key="t.text" class="flex gap-3">
                <CircleAlert class="mt-0.5 size-4 shrink-0 text-brand-strong" aria-hidden="true" />
                <div class="min-w-0 text-sm">
                  <p>{{ t.text }}</p>
                  <RouterLink :to="t.to" class="font-semibold text-brand-strong hover:underline">{{ t.cta }}</RouterLink>
                </div>
              </li>
            </ul>
          </BaseCard>
          <BaseCard v-if="f" title="Sua reputação">
            <div class="flex items-center gap-3">
              <span class="text-3xl font-semibold tabular-nums">{{ f.stats.rating_count ? f.stats.rating_avg.toFixed(1) : '—' }}</span>
              <div>
                <StarRating :value="f.stats.rating_avg" />
                <p class="text-xs text-muted">{{ f.stats.rating_count }} avaliação(ões) de contratantes</p>
              </div>
            </div>
            <p class="mt-3 text-xs text-muted">Boas avaliações aparecem para os contratantes quando você se candidata.</p>
          </BaseCard>
          <BaseCard v-else-if="c" title="Atalhos">
            <div class="grid grid-cols-2 gap-2 text-sm">
              <RouterLink to="/estabelecimentos" class="flex items-center gap-2 rounded-lg border border-line p-3 hover:border-brand/60">
                <Building2 class="size-4 text-muted" aria-hidden="true" /> Locais</RouterLink>
              <RouterLink to="/avaliacoes" class="flex items-center gap-2 rounded-lg border border-line p-3 hover:border-brand/60">
                <Star class="size-4 text-muted" aria-hidden="true" /> Avaliar</RouterLink>
            </div>
          </BaseCard>
        </div>
      </div>
    </template>

    <!-- ===== Admin ===== -->
    <template v-else-if="a">
      <div class="grid grid-cols-2 gap-3 lg:grid-cols-3">
        <StatTile :icon="Users" label="Freelancers" :value="a.stats.freelancers" to="/admin/usuarios" />
        <StatTile :icon="Building2" label="Contratantes" :value="a.stats.contractors" to="/admin/usuarios" />
        <StatTile :icon="CalendarDays" label="Eventos cadastrados" :value="a.stats.events" to="/eventos" />
        <StatTile :icon="CalendarCheck" label="Trabalhos realizados" :value="a.stats.completed_works" />
        <StatTile :icon="BadgeDollarSign" label="Volume pago registrado" :value="money(a.stats.paid_cents)" to="/financeiro" />
        <StatTile :icon="BriefcaseBusiness" label="Vagas abertas" :value="a.stats.open_opportunities" />
      </div>
      <div class="grid gap-6 lg:grid-cols-2">
        <BaseCard title="Novos cadastros" subtitle="Últimos 12 meses">
          <BarChart
            :labels="a.growth.map((g) => monthLabel(g.month))"
            :series="[
              { name: 'Freelancers', values: a.growth.map((g) => g.freelancers), color: 'var(--brand)' },
              { name: 'Contratantes', values: a.growth.map((g) => g.contractors), color: 'var(--info)' },
            ]"
          />
        </BaseCard>
        <BaseCard title="Volume pago" subtitle="Últimos 12 meses">
          <BarChart
            :labels="a.growth.map((g) => monthLabel(g.month))"
            :series="[{ name: 'Volume pago', values: a.growth.map((g) => g.paid_cents), color: 'var(--success)' }]"
            :format="money"
          />
        </BaseCard>
      </div>
    </template>
  </div>
</template>
