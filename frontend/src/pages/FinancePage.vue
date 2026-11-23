<script setup lang="ts">
import { computed, onMounted, reactive, ref } from 'vue'
import { BadgeDollarSign } from 'lucide-vue-next'
import BarChart from '@/components/charts/BarChart.vue'
import PaginationBar from '@/components/common/PaginationBar.vue'
import ReasonDialog from '@/components/common/ReasonDialog.vue'
import StatusPill from '@/components/common/StatusPill.vue'
import BaseButton from '@/components/ui/BaseButton.vue'
import BaseCard from '@/components/ui/BaseCard.vue'
import EmptyState from '@/components/ui/EmptyState.vue'
import ErrorState from '@/components/ui/ErrorState.vue'
import SkeletonBlock from '@/components/ui/SkeletonBlock.vue'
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

const now = new Date()
const period = reactive({ from: `${now.getFullYear()}-01-01`, to: '' })
const status = ref('')
const offset = ref(0)

const report = useAsync(() => financeApi.report({ from: period.from, to: period.to }), { keepDataOnError: true })
const payments = useAsync(
  () => financeApi.payments({ status: status.value, from: period.from, to: period.to, offset: offset.value, limit: 15 }),
  { keepDataOnError: true },
)
const reload = () => Promise.all([report.execute(), payments.execute()])
onMounted(reload)

const monthLabel = (m: string) => new Date(`${m}-01T12:00:00`).toLocaleDateString('pt-BR', { month: 'short', year: '2-digit' })

const busy = ref(false)
async function pay(p: Payment) {
  busy.value = true
  try {
    await financeApi.pay(p.id, p.method || 'pix')
    toast.success('Pagamento marcado como pago', 'O profissional foi notificado.')
    await reload()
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
    await reload()
  } catch (e) {
    toast.error('Não foi possível cancelar', toApiError(e).message)
  } finally {
    busy.value = false
  }
}
const inputClass = 'h-10 rounded-lg border border-line bg-surface px-3 text-sm'
</script>

<template>
  <div class="space-y-6">
    <div class="flex flex-wrap items-end gap-3">
      <label class="text-sm"><span class="mb-1 block font-medium">De</span><input v-model="period.from" type="date" :class="inputClass" @change="reload" /></label>
      <label class="text-sm"><span class="mb-1 block font-medium">Até</span><input v-model="period.to" type="date" :class="inputClass" @change="reload" /></label>
    </div>

    <div v-if="!report.data.value && !report.error.value" class="grid gap-4 sm:grid-cols-2"><SkeletonBlock v-for="i in 2" :key="i" class="h-24" /></div>
    <BaseCard v-else-if="report.error.value && !report.data.value">
      <ErrorState :error="report.error.value" :retrying="report.loading.value" @retry="report.execute()" />
    </BaseCard>
    <template v-else-if="report.data.value">
      <div class="grid gap-4 sm:grid-cols-2">
        <BaseCard><p class="text-sm text-muted">{{ isFreelancer ? 'Total recebido' : 'Total pago' }}</p>
          <p class="mt-1 text-2xl font-semibold">{{ money(report.data.value.paid_cents) }}</p>
          <p class="text-xs text-muted">{{ report.data.value.paid_count }} pagamento(s)</p></BaseCard>
        <BaseCard><p class="text-sm text-muted">{{ isFreelancer ? 'A receber' : 'Pendente de pagamento' }}</p>
          <p class="mt-1 text-2xl font-semibold">{{ money(report.data.value.pending_cents) }}</p>
          <p class="text-xs text-muted">{{ report.data.value.pending_count }} lançamento(s)</p></BaseCard>
      </div>

      <BaseCard v-if="report.data.value.by_month.length" title="Por mês">
        <BarChart
:labels="report.data.value.by_month.map((m) => monthLabel(m.key))" :format="money"
          :series="[{ name: 'Pago', values: report.data.value.by_month.map((m) => m.paid_cents), color: 'var(--success)' },
                    { name: 'Pendente', values: report.data.value.by_month.map((m) => m.pending_cents), color: 'var(--brand)' }]" />
      </BaseCard>

      <div class="grid gap-6" :class="report.data.value.by_freelancer ? 'lg:grid-cols-2' : ''">
        <BaseCard title="Por evento">
          <p v-if="!report.data.value.by_event.length" class="text-sm text-muted">Sem lançamentos no período.</p>
          <table v-else class="w-full text-sm"><tbody class="divide-y divide-line">
            <tr v-for="g in report.data.value.by_event" :key="g.key">
              <td class="py-2">{{ g.label }}</td>
              <td class="py-2 text-right font-medium">{{ money(g.paid_cents) }}</td>
              <td class="py-2 pl-3 text-right text-xs text-muted">{{ g.pending_cents ? `+${money(g.pending_cents)} pend.` : '' }}</td>
            </tr></tbody></table>
        </BaseCard>
        <BaseCard v-if="report.data.value.by_freelancer" title="Por profissional">
          <p v-if="!report.data.value.by_freelancer.length" class="text-sm text-muted">Sem lançamentos no período.</p>
          <table v-else class="w-full text-sm"><tbody class="divide-y divide-line">
            <tr v-for="g in report.data.value.by_freelancer" :key="g.key">
              <td class="py-2">{{ g.label }}</td>
              <td class="py-2 text-right font-medium">{{ money(g.paid_cents) }}</td>
              <td class="py-2 pl-3 text-right text-xs text-muted">{{ g.pending_cents ? `+${money(g.pending_cents)} pend.` : '' }}</td>
            </tr></tbody></table>
        </BaseCard>
      </div>
    </template>

    <BaseCard title="Histórico de pagamentos">
      <template #actions>
        <select v-model="status" class="h-8 rounded-lg border border-line bg-surface px-2 text-sm" aria-label="Status" @change="offset = 0; payments.execute()">
          <option value="">Todos</option><option value="pending">Pendentes</option><option value="paid">Pagos</option><option value="cancelled">Cancelados</option>
        </select>
      </template>
      <SkeletonBlock v-if="!payments.data.value && !payments.error.value" class="h-40" />
      <EmptyState
v-else-if="payments.data.value && !payments.data.value.items.length" :icon="BadgeDollarSign" title="Nenhum pagamento"
        :description="canManage ? 'Registre pagamentos na escala de cada evento.' : 'Os pagamentos dos seus trabalhos aparecem aqui.'" />
      <div v-else-if="payments.data.value" class="-mx-5 overflow-x-auto">
        <table class="w-full min-w-[640px] text-sm">
          <thead class="text-left text-xs text-muted"><tr>
            <th class="px-5 py-2 font-medium">Trabalho</th><th class="py-2 font-medium">{{ isFreelancer ? 'Evento' : 'Profissional' }}</th>
            <th class="py-2 font-medium">Valor</th><th class="py-2 font-medium">Status</th><th class="py-2 font-medium">Data</th><th v-if="canManage" />
          </tr></thead>
          <tbody class="divide-y divide-line">
            <tr v-for="p in payments.data.value.items" :key="p.id">
              <td class="px-5 py-2.5"><p class="font-medium">{{ p.opportunity_title }}</p><p class="text-xs text-muted">{{ fmtDate(p.work_starts_at) }}</p></td>
              <td class="py-2.5">{{ isFreelancer ? p.event_name : p.freelancer_name }}</td>
              <td class="py-2.5 font-medium">{{ money(p.amount_cents) }}<p class="text-xs font-normal text-muted">{{ PAYMENT_METHODS[p.method] ?? '' }}</p></td>
              <td class="py-2.5"><StatusPill :map="PAYMENT_STATUS" :value="p.status" /></td>
              <td class="py-2.5 text-muted">{{ p.paid_at ? fmtDate(p.paid_at) : p.due_date ? `vence ${fmtDate(p.due_date)}` : '—' }}</td>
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
