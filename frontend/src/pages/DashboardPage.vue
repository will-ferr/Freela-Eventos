<script setup lang="ts">
import { computed, onMounted } from 'vue'
import { RouterLink } from 'vue-router'
import { CalendarDays } from 'lucide-vue-next'
import BarChart from '@/components/charts/BarChart.vue'
import StarRating from '@/components/common/StarRating.vue'
import StatusPill from '@/components/common/StatusPill.vue'
import BaseCard from '@/components/ui/BaseCard.vue'
import EmptyState from '@/components/ui/EmptyState.vue'
import ErrorState from '@/components/ui/ErrorState.vue'
import SkeletonBlock from '@/components/ui/SkeletonBlock.vue'
import { useAsync } from '@/composables/useAsync'
import { platformApi } from '@/services/api'
import type { AdminDashboard, ContractorDashboard, FreelancerDashboard } from '@/types/domain'
import { WORKER_STATUS, fmtShift, money } from '@/utils/labels'

const dash = useAsync(() => platformApi.dashboard())
onMounted(() => dash.execute())

const f = computed(() => (dash.data.value?.role === 'freelancer' ? (dash.data.value as FreelancerDashboard) : null))
const c = computed(() => (dash.data.value?.role === 'contractor' ? (dash.data.value as ContractorDashboard) : null))
const a = computed(() => (dash.data.value?.role === 'admin' ? (dash.data.value as AdminDashboard) : null))

const monthLabel = (m: string) => new Date(`${m}-01T12:00:00`).toLocaleDateString('pt-BR', { month: 'short' })
</script>

<template>
  <div class="space-y-6">
    <div v-if="!dash.data.value && !dash.error.value" class="grid gap-4 sm:grid-cols-3">
      <SkeletonBlock v-for="i in 6" :key="i" class="h-24" />
    </div>
    <BaseCard v-else-if="dash.error.value && !dash.data.value">
      <ErrorState :error="dash.error.value" :retrying="dash.loading.value" @retry="dash.execute()" />
    </BaseCard>

    <!-- ===== Freelancer ===== -->
    <template v-else-if="f">
      <div class="grid gap-4 sm:grid-cols-2 lg:grid-cols-3">
        <BaseCard><p class="text-sm text-muted">Ganhos do mês</p><p class="mt-1 text-2xl font-semibold">{{ money(f.stats.earned_month_cents) }}</p>
          <p class="text-xs text-muted">{{ money(f.stats.pending_cents) }} a receber</p></BaseCard>
        <BaseCard><p class="text-sm text-muted">Candidaturas em andamento</p><p class="mt-1 text-2xl font-semibold">{{ f.stats.pending_applications }}</p>
          <RouterLink to="/candidaturas" class="text-xs text-brand hover:underline">Ver candidaturas</RouterLink></BaseCard>
        <BaseCard><p class="text-sm text-muted">Trabalhos concluídos</p><p class="mt-1 text-2xl font-semibold">{{ f.stats.completed_works }}</p></BaseCard>
        <BaseCard><p class="text-sm text-muted">Avaliação média</p>
          <div class="mt-1 flex items-center gap-2"><span class="text-2xl font-semibold">{{ f.stats.rating_avg.toFixed(1) }}</span><StarRating :value="f.stats.rating_avg" /></div>
          <p class="text-xs text-muted">{{ f.stats.rating_count }} avaliação(ões)</p></BaseCard>
        <BaseCard><p class="text-sm text-muted">Disponibilidade</p><p class="mt-1 text-2xl font-semibold">{{ f.stats.availability_slots }} janela(s)</p>
          <RouterLink to="/perfil-profissional" class="text-xs text-brand hover:underline">
            {{ f.stats.availability_slots ? 'Ajustar horários' : 'Cadastre seus horários para filtrar vagas' }}</RouterLink></BaseCard>
      </div>
      <BaseCard title="Próximos trabalhos">
        <EmptyState v-if="!f.upcoming.length" :icon="CalendarDays" title="Nenhum trabalho agendado" description="Candidate-se a oportunidades para preencher sua agenda.">
          <RouterLink to="/oportunidades" class="text-sm font-medium text-brand hover:underline">Buscar oportunidades</RouterLink>
        </EmptyState>
        <ul v-else class="-my-2 divide-y divide-line">
          <li v-for="w in f.upcoming" :key="w.worker_id" class="flex items-center justify-between gap-3 py-3">
            <div class="min-w-0">
              <p class="truncate text-sm font-medium">{{ w.opportunity_title }} · {{ w.event_name }}</p>
              <p class="text-xs text-muted">{{ fmtShift(w.starts_at, w.ends_at) }} · {{ w.establishment_name }}, {{ w.city }}</p>
            </div>
            <StatusPill :map="WORKER_STATUS" :value="w.worker_status" />
          </li>
        </ul>
      </BaseCard>
    </template>

    <!-- ===== Contratante ===== -->
    <template v-else-if="c">
      <div class="grid gap-4 sm:grid-cols-2 lg:grid-cols-3">
        <BaseCard><p class="text-sm text-muted">Eventos ativos</p><p class="mt-1 text-2xl font-semibold">{{ c.stats.active_events }}</p>
          <RouterLink to="/eventos" class="text-xs text-brand hover:underline">Gerenciar eventos</RouterLink></BaseCard>
        <BaseCard><p class="text-sm text-muted">Vagas abertas</p><p class="mt-1 text-2xl font-semibold">{{ c.stats.open_opportunities }}</p></BaseCard>
        <BaseCard><p class="text-sm text-muted">Candidaturas para analisar</p><p class="mt-1 text-2xl font-semibold">{{ c.stats.pending_applications }}</p></BaseCard>
        <BaseCard><p class="text-sm text-muted">Profissionais contratados</p><p class="mt-1 text-2xl font-semibold">{{ c.stats.hired_professionals }}</p>
          <p class="text-xs text-muted">em escalas futuras</p></BaseCard>
        <BaseCard><p class="text-sm text-muted">Gastos do mês</p><p class="mt-1 text-2xl font-semibold">{{ money(c.stats.spent_month_cents) }}</p>
          <p class="text-xs text-muted">{{ money(c.stats.pending_cents) }} pendentes</p></BaseCard>
      </div>
      <BaseCard title="Próximas escalas">
        <EmptyState v-if="!c.upcoming.length" :icon="CalendarDays" title="Nenhum profissional escalado" description="Crie um evento, publique vagas e aprove candidatos.">
          <RouterLink to="/eventos" class="text-sm font-medium text-brand hover:underline">Criar evento</RouterLink>
        </EmptyState>
        <ul v-else class="-my-2 divide-y divide-line">
          <li v-for="w in c.upcoming" :key="w.worker_id">
            <RouterLink :to="`/eventos/${w.event_id}`" class="flex items-center justify-between gap-3 py-3 hover:opacity-80">
              <div class="min-w-0">
                <p class="truncate text-sm font-medium">{{ w.freelancer_name }} · {{ w.category_name }}</p>
                <p class="text-xs text-muted">{{ w.event_name }} · {{ fmtShift(w.starts_at, w.ends_at) }}</p>
              </div>
              <StatusPill :map="WORKER_STATUS" :value="w.worker_status" />
            </RouterLink>
          </li>
        </ul>
      </BaseCard>
    </template>

    <!-- ===== Admin ===== -->
    <template v-else-if="a">
      <div class="grid gap-4 sm:grid-cols-2 lg:grid-cols-3">
        <BaseCard><p class="text-sm text-muted">Freelancers</p><p class="mt-1 text-2xl font-semibold">{{ a.stats.freelancers }}</p></BaseCard>
        <BaseCard><p class="text-sm text-muted">Contratantes</p><p class="mt-1 text-2xl font-semibold">{{ a.stats.contractors }}</p></BaseCard>
        <BaseCard><p class="text-sm text-muted">Eventos cadastrados</p><p class="mt-1 text-2xl font-semibold">{{ a.stats.events }}</p></BaseCard>
        <BaseCard><p class="text-sm text-muted">Trabalhos realizados</p><p class="mt-1 text-2xl font-semibold">{{ a.stats.completed_works }}</p></BaseCard>
        <BaseCard><p class="text-sm text-muted">Volume financeiro registrado</p><p class="mt-1 text-2xl font-semibold">{{ money(a.stats.paid_cents) }}</p></BaseCard>
        <BaseCard><p class="text-sm text-muted">Vagas abertas</p><p class="mt-1 text-2xl font-semibold">{{ a.stats.open_opportunities }}</p></BaseCard>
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
        <BaseCard title="Trabalhos concluídos e volume pago" subtitle="Últimos 12 meses">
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
