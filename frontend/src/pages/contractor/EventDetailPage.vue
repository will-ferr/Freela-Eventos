<script setup lang="ts">
import { computed, onMounted, reactive, ref } from 'vue'
import { RouterLink, useRoute } from 'vue-router'
import { Ban, CheckCheck, Pencil, Play, Plus, Users } from 'lucide-vue-next'
import ReasonDialog from '@/components/common/ReasonDialog.vue'
import StatusPill from '@/components/common/StatusPill.vue'
import BaseButton from '@/components/ui/BaseButton.vue'
import BaseCard from '@/components/ui/BaseCard.vue'
import BaseModal from '@/components/ui/BaseModal.vue'
import ProgressBar from '@/components/ui/ProgressBar.vue'
import ErrorState from '@/components/ui/ErrorState.vue'
import FormField from '@/components/ui/FormField.vue'
import SkeletonBlock from '@/components/ui/SkeletonBlock.vue'
import { useAsync } from '@/composables/useAsync'
import { catalogApi, eventsApi, financeApi, opportunitiesApi, scheduleApi, type OpportunityInput } from '@/services/api'
import { useAuthStore } from '@/stores/auth'
import { useToastStore } from '@/stores/toast'
import type { Category, Opportunity, ScheduleItem } from '@/types/domain'
import { toApiError } from '@/utils/apiError'
import {
  ATTENDANCE_STATUS, EVENT_STATUS, OPPORTUNITY_STATUS, PAYMENT_METHODS, PAY_TYPE, WORKER_STATUS,
  fmtShift, fmtTime, fromLocalInput, money, payLabel, reaisToCents, toLocalInput,
} from '@/utils/labels'

const route = useRoute()
const auth = useAuthStore()
const toast = useToastStore()
const id = String(route.params.id)
const canEdit = computed(() => auth.role === 'contractor')

const detail = useAsync(() => eventsApi.get(id), { keepDataOnError: true })
const roster = useAsync(() => eventsApi.roster(id), { keepDataOnError: true })
const categories = ref<Category[]>([])
const reload = () => Promise.all([detail.execute(), roster.execute()])
onMounted(async () => {
  await reload()
  if (canEdit.value) categories.value = (await catalogApi.categories()).filter((c) => c.is_active)
})

const ev = computed(() => detail.data.value?.event)
// Resumo da equipe: quantas posições, quantas preenchidas e quantos candidatos esperando.
const summary = computed(() => {
  const opps = (detail.data.value?.opportunities ?? []).filter((o) => o.status !== 'cancelled')
  return {
    slots: opps.reduce((n, o) => n + o.slots, 0),
    filled: opps.reduce((n, o) => n + o.filled_slots, 0),
    pending: opps.reduce((n, o) => n + o.pending_applications, 0),
    cost: (roster.data.value ?? []).filter((w) => w.worker_status !== 'cancelled').reduce((n, w) => n + w.estimated_pay_cents, 0),
  }
})

const active = computed(() => ev.value && (ev.value.status === 'scheduled' || ev.value.status === 'in_progress'))

const busy = ref(false)
async function run(label: string, fn: () => Promise<unknown>) {
  busy.value = true
  try {
    await fn()
    toast.success(label)
    await reload()
    return true
  } catch (e) {
    toast.error('Não foi possível concluir', toApiError(e).message)
    return false
  } finally {
    busy.value = false
  }
}

// ---- cancelamentos (evento, vaga, profissional) ----
type CancelTarget = { kind: 'event' } | { kind: 'opportunity'; id: string } | { kind: 'worker'; id: string }
const cancelling = ref<CancelTarget | null>(null)
const cancelTitle = computed(() => ({ event: 'Cancelar evento', opportunity: 'Cancelar vaga', worker: 'Remover profissional da escala' })[cancelling.value?.kind ?? 'event'])
async function confirmCancel(reason: string) {
  const t = cancelling.value
  if (!t) return
  const fn = t.kind === 'event' ? () => eventsApi.cancel(id, reason)
    : t.kind === 'opportunity' ? () => opportunitiesApi.cancel(t.id, reason) : () => scheduleApi.cancel(t.id, reason)
  if (await run('Cancelamento registrado', fn)) cancelling.value = null
}

// ---- vaga (criar/editar) ----
const oppOpen = ref(false)
const oppEditing = ref<Opportunity | null>(null)
const oppErrors = ref<Record<string, string>>({})
const opp = reactive({ category_id: '', title: '', description: '', requirements: '', additional_info: '', slots: 1 as number | string,
  pay: '' as string | number, pay_type: 'hourly', starts_at: '', ends_at: '', application_deadline: '' })

function editOpportunity(o?: Opportunity) {
  oppEditing.value = o ?? null
  oppErrors.value = {}
  const e = ev.value!
  Object.assign(opp, o
    ? { category_id: o.category_id, title: o.title, description: o.description, requirements: o.requirements, additional_info: o.additional_info,
        slots: o.slots, pay: (o.pay_amount_cents / 100).toFixed(2).replace('.', ','), pay_type: o.pay_type,
        starts_at: toLocalInput(o.starts_at), ends_at: toLocalInput(o.ends_at), application_deadline: toLocalInput(o.application_deadline) }
    : { category_id: categories.value[0]?.id ?? '', title: '', description: '', requirements: '', additional_info: '', slots: 1, pay: '',
        pay_type: 'hourly', starts_at: toLocalInput(e.starts_at), ends_at: toLocalInput(e.ends_at), application_deadline: '' })
  oppOpen.value = true
}

async function saveOpportunity() {
  const body: OpportunityInput = {
    event_id: id, category_id: opp.category_id, title: opp.title, description: opp.description, requirements: opp.requirements,
    additional_info: opp.additional_info, slots: Number(opp.slots), pay_amount_cents: reaisToCents(opp.pay), pay_type: opp.pay_type,
    starts_at: fromLocalInput(opp.starts_at) || undefined, ends_at: fromLocalInput(opp.ends_at) || undefined,
    application_deadline: fromLocalInput(opp.application_deadline) || undefined,
  }
  busy.value = true
  oppErrors.value = {}
  try {
    if (oppEditing.value) await opportunitiesApi.update(oppEditing.value.id, body)
    else await opportunitiesApi.create(body)
    toast.success(oppEditing.value ? 'Vaga atualizada' : 'Vaga publicada', oppEditing.value ? undefined : 'Profissionais já podem se candidatar.')
    oppOpen.value = false
    await reload()
  } catch (e) {
    const err = toApiError(e)
    oppErrors.value = Object.fromEntries(err.fields.map((f) => [f.field, f.message]))
    if (!err.fields.length) toast.error('Não foi possível salvar', err.message)
  } finally {
    busy.value = false
  }
}

// ---- presença ----
const attendanceFor = ref<ScheduleItem | null>(null)
const att = reactive({ status: 'present', notes: '' })
function openAttendance(w: ScheduleItem) {
  attendanceFor.value = w
  att.status = w.attendance_status === 'pending' ? (w.check_in_at ? (w.late_minutes ? 'late' : 'present') : 'absent') : w.attendance_status
  att.notes = ''
}
async function saveAttendance() {
  const w = attendanceFor.value
  if (w && (await run('Presença registrada', () => scheduleApi.confirm(w.worker_id, { ...att })))) attendanceFor.value = null
}

// ---- pagamento ----
const paymentFor = ref<ScheduleItem | null>(null)
const pay = reactive({ amount: '' as string | number, method: 'pix', due_date: '', notes: '', paid: false })
function openPayment(w: ScheduleItem) {
  paymentFor.value = w
  Object.assign(pay, { amount: (w.estimated_pay_cents / 100).toFixed(2).replace('.', ','), method: 'pix', due_date: '', notes: '', paid: false })
}
async function savePayment() {
  const w = paymentFor.value
  if (!w) return
  const ok = await run('Pagamento registrado', () => financeApi.register({ worker_id: w.worker_id, amount_cents: reaisToCents(pay.amount),
    method: pay.method, due_date: pay.due_date || undefined, notes: pay.notes, paid: pay.paid }))
  if (ok) paymentFor.value = null
}
</script>

<template>
  <div class="space-y-6">
    <SkeletonBlock v-if="!detail.data.value && !detail.error.value" class="h-48" />
    <BaseCard v-else-if="detail.error.value && !detail.data.value"><ErrorState :error="detail.error.value" @retry="reload" /></BaseCard>
    <template v-else-if="ev && detail.data.value">
      <BaseCard :title="ev.name" :subtitle="fmtShift(ev.starts_at, ev.ends_at)">
        <template #actions><StatusPill :map="EVENT_STATUS" :value="ev.status" /></template>
        <p v-if="ev.description" class="text-sm whitespace-pre-line">{{ ev.description }}</p>
        <p v-if="ev.cancel_reason" class="mt-2 text-sm text-danger">Motivo do cancelamento: {{ ev.cancel_reason }}</p>
        <div v-if="canEdit && active" class="mt-4 flex flex-wrap gap-2">
          <BaseButton v-if="ev.status === 'scheduled'" variant="secondary" :disabled="busy" @click="run('Evento iniciado', () => eventsApi.start(id))">
            <Play class="size-4" /> Iniciar</BaseButton>
          <BaseButton v-if="ev.status === 'in_progress'" :disabled="busy" @click="run('Evento concluído', () => eventsApi.complete(id))">
            <CheckCheck class="size-4" /> Concluir</BaseButton>
          <BaseButton variant="ghost" :disabled="busy" @click="cancelling = { kind: 'event' }"><Ban class="size-4" /> Cancelar evento</BaseButton>
        </div>
      </BaseCard>

      <!-- Resumo da equipe -->
      <div class="grid grid-cols-2 gap-3 lg:grid-cols-4">
        <div class="rounded-xl border border-line bg-surface p-4 shadow-sm lg:col-span-2">
          <div class="flex items-baseline justify-between">
            <p class="text-sm text-muted">Equipe montada</p>
            <p class="text-sm font-semibold tabular-nums">{{ summary.filled }}/{{ summary.slots }}</p>
          </div>
          <ProgressBar class="mt-3" size="md" :value="summary.filled" :max="summary.slots" :label="`${summary.filled} de ${summary.slots} posições preenchidas`" />
          <p class="mt-2 text-xs text-muted">
            {{ summary.slots - summary.filled > 0 ? `Faltam ${summary.slots - summary.filled} profissional(is)` : summary.slots ? 'Equipe completa' : 'Nenhuma vaga publicada' }}
          </p>
        </div>
        <div class="rounded-xl border bg-surface p-4 shadow-sm" :class="summary.pending ? 'border-brand/50 ring-1 ring-brand/20' : 'border-line'">
          <p class="text-2xl font-semibold tabular-nums">{{ summary.pending }}</p>
          <p class="text-sm text-muted">candidatura(s) nova(s)</p>
        </div>
        <div class="rounded-xl border border-line bg-surface p-4 shadow-sm">
          <p class="text-2xl font-semibold tabular-nums">{{ money(summary.cost) }}</p>
          <p class="text-sm text-muted">custo estimado da escala</p>
        </div>
      </div>

      <BaseCard title="Vagas">
        <template v-if="canEdit && ev.status === 'scheduled'" #actions>
          <BaseButton size="sm" @click="editOpportunity()"><Plus class="size-4" /> Nova vaga</BaseButton></template>
        <p v-if="!detail.data.value.opportunities.length" class="text-sm text-muted">Nenhuma vaga cadastrada.</p>
        <ul v-else class="-my-2 divide-y divide-line">
          <li v-for="o in detail.data.value.opportunities" :key="o.id" class="flex flex-wrap items-center justify-between gap-3 py-3">
            <div class="min-w-0 flex-1 sm:max-w-md">
              <p class="font-medium">{{ o.title }} <span class="text-sm font-normal text-muted">· {{ o.category_name }}</span></p>
              <p class="text-sm text-muted">{{ fmtShift(o.starts_at, o.ends_at) }} · {{ payLabel(o.pay_amount_cents, o.pay_type) }}</p>
              <div class="mt-2 flex items-center gap-3">
                <ProgressBar class="max-w-40" :value="o.filled_slots" :max="o.slots" :label="`${o.filled_slots} de ${o.slots} preenchidas`" />
                <span class="shrink-0 text-xs font-medium tabular-nums">{{ o.filled_slots }}/{{ o.slots }}</span>
                <RouterLink
v-if="o.pending_applications" :to="`/vagas/${o.id}/candidatos`"
                  class="shrink-0 rounded-full bg-brand-soft px-2 py-0.5 text-xs font-semibold text-brand-strong hover:underline">
                  {{ o.pending_applications }} nova(s)</RouterLink>
              </div>
            </div>
            <div class="flex flex-wrap items-center gap-2">
              <StatusPill :map="OPPORTUNITY_STATUS" :value="o.status" />
              <RouterLink :to="`/vagas/${o.id}/candidatos`" class="inline-flex h-8 items-center gap-1 rounded-lg border border-line px-3 text-sm hover:bg-surface-2">
                <Users class="size-4" /> Candidatos</RouterLink>
              <template v-if="canEdit && (o.status === 'open' || o.status === 'under_review' || o.status === 'filled')">
                <BaseButton size="sm" variant="ghost" :aria-label="`Editar ${o.title}`" @click="editOpportunity(o)"><Pencil class="size-4" /></BaseButton>
                <BaseButton size="sm" variant="ghost" :aria-label="`Cancelar ${o.title}`" @click="cancelling = { kind: 'opportunity', id: o.id }"><Ban class="size-4" /></BaseButton>
              </template>
            </div>
          </li>
        </ul>
      </BaseCard>

      <BaseCard title="Escala" subtitle="Profissionais confirmados, presença e pagamento">
        <p v-if="roster.data.value && !roster.data.value.length" class="text-sm text-muted">Ninguém escalado ainda. Aprove candidatos nas vagas.</p>
        <div v-else-if="roster.data.value" class="-mx-5 overflow-x-auto">
          <table class="w-full min-w-[720px] text-sm">
            <thead class="text-left text-xs text-muted"><tr>
              <th class="px-5 py-2 font-medium">Profissional</th><th class="py-2 font-medium">Turno</th><th class="py-2 font-medium">Status</th>
              <th class="py-2 font-medium">Presença</th><th class="py-2 font-medium">Estimado</th><th v-if="canEdit" /></tr></thead>
            <tbody class="divide-y divide-line">
              <tr v-for="w in roster.data.value" :key="w.worker_id">
                <td class="px-5 py-2.5"><RouterLink :to="`/freelancers/${w.freelancer_id}`" class="font-medium hover:text-brand-strong">{{ w.freelancer_name }}</RouterLink>
                  <p class="text-xs text-muted">{{ w.opportunity_title }}</p></td>
                <td class="py-2.5">{{ fmtShift(w.starts_at, w.ends_at) }}</td>
                <td class="py-2.5"><StatusPill :map="WORKER_STATUS" :value="w.worker_status" /></td>
                <td class="py-2.5"><StatusPill :map="ATTENDANCE_STATUS" :value="w.attendance_status" />
                  <p v-if="w.check_in_at" class="text-xs text-muted">{{ fmtTime(w.check_in_at) }}–{{ w.check_out_at ? fmtTime(w.check_out_at) : '…' }}</p></td>
                <td class="py-2.5">{{ money(w.estimated_pay_cents) }}</td>
                <td v-if="canEdit" class="py-2.5 pr-5 text-right whitespace-nowrap">
                  <BaseButton v-if="w.worker_status !== 'cancelled' && new Date(w.starts_at) <= new Date()" size="sm" variant="secondary" @click="openAttendance(w)">Presença</BaseButton>
                  <BaseButton v-if="w.worker_status === 'completed'" size="sm" variant="ghost" @click="openPayment(w)">Pagamento</BaseButton>
                  <BaseButton v-if="w.worker_status === 'confirmed' && !w.check_in_at" size="sm" variant="ghost" @click="cancelling = { kind: 'worker', id: w.worker_id }">Remover</BaseButton>
                </td>
              </tr>
            </tbody>
          </table>
        </div>
      </BaseCard>
    </template>

    <ReasonDialog
:open="!!cancelling" :title="cancelTitle" confirm-label="Confirmar"
      :description="cancelling?.kind === 'event' ? 'Todas as vagas, candidaturas e escalas do evento serão canceladas e os profissionais avisados.' : 'Os envolvidos serão notificados com o motivo.'"
      :loading="busy" @close="cancelling = null" @confirm="confirmCancel" />

    <BaseModal :open="oppOpen" :title="oppEditing ? 'Editar vaga' : 'Nova vaga'" @close="oppOpen = false">
      <form id="opp-form" class="grid gap-4 sm:grid-cols-2" @submit.prevent="saveOpportunity">
        <FormField v-model="opp.title" class="sm:col-span-2" label="Título" placeholder="Ex.: Bartender para open bar" required :error="oppErrors.title" />
        <FormField v-model="opp.category_id" as="select" label="Função" required :error="oppErrors.category_id">
          <option v-for="c in categories" :key="c.id" :value="c.id">{{ c.name }}</option></FormField>
        <FormField v-model="opp.slots" type="number" label="Vagas" required :error="oppErrors.slots" />
        <FormField v-model="opp.pay" label="Valor (R$)" placeholder="0,00" required :error="oppErrors.pay_amount_cents" />
        <FormField v-model="opp.pay_type" as="select" label="Forma" :error="oppErrors.pay_type">
          <option v-for="(label, k) in PAY_TYPE" :key="k" :value="k">{{ label }}</option></FormField>
        <FormField v-model="opp.starts_at" type="datetime-local" label="Início do turno" :error="oppErrors.starts_at" />
        <FormField v-model="opp.ends_at" type="datetime-local" label="Fim do turno" :error="oppErrors.ends_at" />
        <FormField
v-model="opp.application_deadline" class="sm:col-span-2" type="datetime-local" label="Prazo para candidaturas"
          hint="Vazio = até o início do turno" :error="oppErrors.application_deadline" />
        <FormField v-model="opp.description" class="sm:col-span-2" as="textarea" :rows="3" label="Descrição" required :error="oppErrors.description" />
        <FormField v-model="opp.requirements" class="sm:col-span-2" as="textarea" :rows="2" label="Requisitos" :error="oppErrors.requirements" />
        <FormField v-model="opp.additional_info" class="sm:col-span-2" as="textarea" :rows="2" label="Informações adicionais" hint="Uniforme, alimentação, transporte…" :error="oppErrors.additional_info" />
      </form>
      <template #footer>
        <BaseButton variant="secondary" @click="oppOpen = false">Cancelar</BaseButton>
        <BaseButton type="submit" form="opp-form" :loading="busy">{{ oppEditing ? 'Salvar' : 'Publicar vaga' }}</BaseButton>
      </template>
    </BaseModal>

    <BaseModal :open="!!attendanceFor" :title="`Presença — ${attendanceFor?.freelancer_name ?? ''}`" @close="attendanceFor = null">
      <form id="att-form" class="space-y-4" @submit.prevent="saveAttendance">
        <FormField v-model="att.status" as="select" label="Situação">
          <option value="present">Presente</option><option value="late">Atrasado</option><option value="absent">Faltou</option></FormField>
        <FormField v-model="att.notes" as="textarea" :rows="2" label="Observações" />
      </form>
      <template #footer>
        <BaseButton variant="secondary" @click="attendanceFor = null">Cancelar</BaseButton>
        <BaseButton type="submit" form="att-form" :loading="busy">Confirmar</BaseButton>
      </template>
    </BaseModal>

    <BaseModal :open="!!paymentFor" :title="`Pagamento — ${paymentFor?.freelancer_name ?? ''}`" @close="paymentFor = null">
      <form id="pay-form" class="grid gap-4 sm:grid-cols-2" @submit.prevent="savePayment">
        <FormField v-model="pay.amount" label="Valor (R$)" hint="Pré-preenchido com o estimado do turno" required />
        <FormField v-model="pay.method" as="select" label="Forma">
          <option v-for="(label, k) in PAYMENT_METHODS" :key="k" :value="k">{{ label }}</option></FormField>
        <FormField v-model="pay.due_date" type="date" label="Vencimento" />
        <label class="flex items-center gap-2 self-end pb-2 text-sm"><input v-model="pay.paid" type="checkbox" /> Já foi pago</label>
        <FormField v-model="pay.notes" class="sm:col-span-2" as="textarea" :rows="2" label="Observações" />
      </form>
      <template #footer>
        <BaseButton variant="secondary" @click="paymentFor = null">Cancelar</BaseButton>
        <BaseButton type="submit" form="pay-form" :loading="busy">Registrar</BaseButton>
      </template>
    </BaseModal>
  </div>
</template>
