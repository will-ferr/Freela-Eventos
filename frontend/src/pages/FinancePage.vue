<script setup lang="ts">
import { computed, onMounted, reactive, ref } from 'vue'
import { BadgeDollarSign, CircleCheck, Hourglass } from 'lucide-vue-next'
import BarChart from '@/components/charts/BarChart.vue'
import PaginationBar from '@/components/common/PaginationBar.vue'
import ReasonDialog from '@/components/common/ReasonDialog.vue'
import StatusPill from '@/components/common/StatusPill.vue'
import BaseButton from '@/components/ui/BaseButton.vue'
import BaseCard from '@/components/ui/BaseCard.vue'
import EmptyState from '@/components/ui/EmptyState.vue'
import ErrorState from '@/components/ui/ErrorState.vue'
import PageHeader from '@/components/ui/PageHeader.vue'
import SkeletonBlock from '@/components/ui/SkeletonBlock.vue'
import StatTile from '@/components/ui/StatTile.vue'
import { useAsync } from '@/composables/useAsync'
import { financeApi } from '@/services/api'
import { useAuthStore } from '@/stores/auth'
import { useToastStore } from '@/stores/toast'
import type { Payment } from '@/types/domain'
import { toApiError } from '@/utils/apiError'
import { PAYMENT_METHODS, PAYMENT_STATUS, fmtDate, money } from '@/utils/labels'

const auth = useAuthStore()
const toast = useToastStore()
const isFreelancer = computed(() => auth.role === 'freelancer')
const canManage = computed(() => auth.role === 'contractor')

// Atalhos de período: ninguém pensa em "de 01/01 a 31/03"; pensa em "este mês".
type Preset = 'month' | 'quarter' | 'year' | 'custom'
const preset = ref<Preset>('year')
const iso = (d: Date) => `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, '0')}-${String(d.getDate()).padStart(2, '0')}`
const period = reactive({ from: '', to: '' })
function applyPreset(p: Preset) {
  preset.value = p
  const now = new Date()
  if (p === 'month') Object.assign(period, { from: iso(new Date(now.getFullYear(), now.getMonth(), 1)), to: '' })
  if (p === 'quarter') Object.assign(period, { from: iso(new Date(now.getFullYear(), now.getMonth() - 2, 1)), to: '' })
  if (p === 'year') Object.assign(period, { from: iso(new Date(now.getFullYear(), 0, 1)), to: '' })
  if (p !== 'custom') reload()
}
const presets: { id: Preset; label: string }[] = [
  { id: 'month', label: 'Este mês' },
  { id: 'quarter', label: '3 meses' },
  { id: 'year', label: 'Este ano' },
  { id: 'custom', label: 'Personalizado' },
]

const status = ref('')
const offset = ref(0)
const report = useAsync(() => financeApi.report({ from: period.from, to: period.to }), { keepDataOnError: true })
const payments = useAsync(
  () => financeApi.payments({ status: status.value, from: period.from, to: period.to, offset: offset.value, limit: 15 }),
  { keepDataOnError: true },
)
function reload() {
  offset.value = 0
  return Promise.all([report.execute(), payments.execute()])
}
onMounted(() => applyPreset('year'))

const monthLabel = (m: string) => new Date(`${m}-01T12:00:00`).toLocaleDateString('pt-BR', { month: 'short', year: '2-digit' })

const busy = ref(false)
async function pay(p: Payment) {
  busy.value = true
  try {
    await financeApi.pay(p.id, p.method || 'pix')
    toast.success('Pagamento marcado como pago', 'O profissional foi notificado.')
    await Promise.all([report.execute(), payments.execute()])
  } catch (e) {
    toast.error('Não foi possível atualizar', toApiError(e).message)
  } finally {
    busy.value = false
  }
}

const cancelling = ref<Payment | null>(null)
async function cancel(reason: string) {
  const p = cancelling.value
  if (!p) return
  busy.value = true
  try {
    await financeApi.cancel(p.id, reason)
    cancelling.value = null
    toast.success('Pagamento cancelado', 'O registro continua no histórico.')
    await Promise.all([report.execute(), payments.execute()])
  } catch (e) {
    toast.error('Não foi possível cancelar', toApiError(e).message)
  } finally {
    busy.value = false
  }
}
const dateOf = (p: Payment) => (p.paid_at ? fmtDate(p.paid_at) : p.due_date ? `vence ${fmtDate(p.due_date)}` : '—')
const field = 'h-10 rounded-lg border border-line bg-surface px-3 text-sm'
</script>

<template>
  <div class="space-y-6">
    <PageHeader title="Financeiro" :description="isFreelancer ? 'O que você recebeu e o que ainda tem a receber.' : 'Pagamentos da sua equipe, por evento e por profissional.'" />

    <!-- Período -->
    <div class="space-y-3">
      <div role="radiogroup" aria-label="Período" class="flex flex-wrap gap-2">
        <button
          v-for="p in presets"
          :key="p.id"
          type="button"
          role="radio"
          :aria-checked="preset === p.id"
          class="rounded-full border px-3.5 py-1.5 text-sm font-medium transition-colors"
          :class="preset === p.id ? 'border-brand bg-brand-soft text-brand-strong' : 'border-line bg-surface text-muted hover:text-ink'"
          @click="applyPreset(p.id)"
        >
          {{ p.label }}
        </button>
      </div>
      <div v-if="preset === 'custom'" class="flex flex-wrap items-end gap-3">
        <label class="text-sm"><span class="mb-1 block font-medium">De</span><input v-model="period.from" type="date" :class="field" @change="reload" /></label>
        <label class="text-sm"><span class="mb-1 block font-medium">Até</span><input v-model="period.to" type="date" :class="field" @change="reload" /></label>
      </div>
    </div>

    <div v-if="!report.data.value && !report.error.value" class="grid grid-cols-2 gap-3"><SkeletonBlock v-for="i in 2" :key="i" class="h-32" /></div>
    <BaseCard v-else-if="report.error.value && !report.data.value">
      <ErrorState :error="report.error.value" :retrying="report.loading.value" @retry="report.execute()" />
    </BaseCard>
    <template v-else-if="report.data.value">
      <div class="grid grid-cols-2 gap-3">
        <StatTile
:icon="CircleCheck" :label="isFreelancer ? 'Recebido' : 'Pago'" :value="money(report.data.value.paid_cents)"
          :hint="`${report.data.value.paid_count} pagamento(s)`" />
        <StatTile
:icon="Hourglass" :label="isFreelancer ? 'A receber' : 'Pendente'" :value="money(report.data.value.pending_cents)"
          :hint="`${report.data.value.pending_count} lançamento(s)`" :highlight="report.data.value.pending_cents > 0" />
      </div>

      <BaseCard v-if="report.data.value.by_month.length > 1" title="Por mês">
        <BarChart
:labels="report.data.value.by_month.map((m) => monthLabel(m.key))" :format="money"
          :series="[{ name: 'Pago', values: report.data.value.by_month.map((m) => m.paid_cents), color: 'var(--success)' },
                    { name: 'Pendente', values: report.data.value.by_month.map((m) => m.pending_cents), color: 'var(--brand)' }]" />
      </BaseCard>

      <div class="grid gap-6" :class="report.data.value.by_freelancer ? 'lg:grid-cols-2' : ''">
        <BaseCard v-for="g in [{ title: 'Por evento', rows: report.data.value.by_event }, ...(report.data.value.by_freelancer ? [{ title: 'Por profissional', rows: report.data.value.by_freelancer }] : [])]" :key="g.title" :title="g.title">
          <p v-if="!g.rows.length" class="text-sm text-muted">Sem lançamentos no período.</p>
          <ul v-else class="-my-2 divide-y divide-line">
            <li v-for="r in g.rows" :key="r.key" class="flex items-baseline justify-between gap-3 py-2.5 text-sm">
              <span class="min-w-0 truncate">{{ r.label }}</span>
              <span class="shrink-0 text-right">
                <span class="font-semibold tabular-nums">{{ money(r.paid_cents) }}</span>
                <span v-if="r.pending_cents" class="block text-xs text-muted">+{{ money(r.pending_cents) }} pendente</span>
              </span>
            </li>
          </ul>
        </BaseCard>
      </div>
    </template>

    <BaseCard title="Pagamentos">
      <template #actions>
        <select v-model="status" class="h-8 rounded-lg border border-line bg-surface px-2 text-sm" aria-label="Situação" @change="offset = 0; payments.execute()">
          <option value="">Todos</option><option value="pending">Pendentes</option><option value="paid">Pagos</option><option value="cancelled">Cancelados</option>
        </select>
      </template>
      <SkeletonBlock v-if="!payments.data.value && !payments.error.value" class="h-40" />
      <EmptyState
v-else-if="payments.data.value && !payments.data.value.items.length" :icon="BadgeDollarSign" title="Nenhum pagamento no período"
        :description="canManage ? 'Registre pagamentos na escala de cada evento concluído.' : 'Os pagamentos dos seus trabalhos aparecem aqui.'" />
      <template v-else-if="payments.data.value">
        <!-- Celular: cartões -->
        <ul class="-my-2 divide-y divide-line sm:hidden">
          <li v-for="p in payments.data.value.items" :key="p.id" class="py-3">
            <div class="flex items-start justify-between gap-3">
              <div class="min-w-0">
                <p class="truncate font-medium">{{ isFreelancer ? p.event_name : p.freelancer_name }}</p>
                <p class="truncate text-xs text-muted">{{ p.opportunity_title }} · {{ fmtDate(p.work_starts_at) }}</p>
              </div>
              <p class="shrink-0 text-right font-semibold tabular-nums">{{ money(p.amount_cents) }}</p>
            </div>
            <div class="mt-2 flex items-center justify-between gap-2 text-xs text-muted">
              <span class="flex items-center gap-2"><StatusPill :map="PAYMENT_STATUS" :value="p.status" />{{ dateOf(p) }}</span>
              <span>{{ PAYMENT_METHODS[p.method] ?? '' }}</span>
            </div>
            <div v-if="canManage && p.status === 'pending'" class="mt-3 grid grid-cols-2 gap-2">
              <BaseButton size="sm" variant="secondary" :disabled="busy" @click="cancelling = p">Cancelar</BaseButton>
              <BaseButton size="sm" :disabled="busy" @click="pay(p)">Marcar pago</BaseButton>
            </div>
          </li>
        </ul>
        <!-- Desktop: tabela -->
        <div class="-mx-5 hidden overflow-x-auto sm:block">
          <table class="w-full min-w-[640px] text-sm">
            <thead class="text-left text-xs text-muted"><tr>
              <th class="px-5 py-2 font-medium">Trabalho</th><th class="py-2 font-medium">{{ isFreelancer ? 'Evento' : 'Profissional' }}</th>
              <th class="py-2 text-right font-medium">Valor</th><th class="py-2 pl-6 font-medium">Situação</th><th class="py-2 font-medium">Data</th><th v-if="canManage"><span class="sr-only">Ações</span></th>
            </tr></thead>
            <tbody class="divide-y divide-line">
              <tr v-for="p in payments.data.value.items" :key="p.id">
                <td class="px-5 py-2.5"><p class="font-medium">{{ p.opportunity_title }}</p><p class="text-xs text-muted">{{ fmtDate(p.work_starts_at) }}</p></td>
                <td class="py-2.5">{{ isFreelancer ? p.event_name : p.freelancer_name }}</td>
                <td class="py-2.5 text-right font-semibold tabular-nums">{{ money(p.amount_cents) }}<p class="text-xs font-normal text-muted">{{ PAYMENT_METHODS[p.method] ?? '' }}</p></td>
                <td class="py-2.5 pl-6"><StatusPill :map="PAYMENT_STATUS" :value="p.status" /></td>
                <td class="py-2.5 text-muted">{{ dateOf(p) }}</td>
                <td v-if="canManage" class="py-2.5 pr-5 text-right whitespace-nowrap">
                  <template v-if="p.status === 'pending'">
                    <BaseButton size="sm" :disabled="busy" @click="pay(p)">Marcar pago</BaseButton>
                    <BaseButton size="sm" variant="ghost" :disabled="busy" @click="cancelling = p">Cancelar</BaseButton>
                  </template>
                </td>
              </tr>
            </tbody>
          </table>
        </div>
      </template>
      <div class="mt-4">
        <PaginationBar
v-if="payments.data.value" :total="payments.data.value.total" :limit="payments.data.value.limit" :offset="payments.data.value.offset"
          @change="(o) => { offset = o; payments.execute() }" />
      </div>
    </BaseCard>

    <ReasonDialog
:open="!!cancelling" title="Cancelar pagamento" confirm-label="Cancelar pagamento"
      description="O lançamento não é apagado: fica como cancelado no histórico, com o motivo." :loading="busy"
      @close="cancelling = null" @confirm="cancel" />
  </div>
</template>
