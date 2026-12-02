<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { RouterLink } from 'vue-router'
import { LogIn, LogOut, XCircle } from 'lucide-vue-next'
import CalendarView, { type CalendarItem, type CalendarViewMode } from '@/components/calendar/CalendarView.vue'
import ReasonDialog from '@/components/common/ReasonDialog.vue'
import StatusPill from '@/components/common/StatusPill.vue'
import BaseButton from '@/components/ui/BaseButton.vue'
import BaseCard from '@/components/ui/BaseCard.vue'
import BaseModal from '@/components/ui/BaseModal.vue'
import ErrorState from '@/components/ui/ErrorState.vue'
import { useAsync } from '@/composables/useAsync'
import { catalogApi, scheduleApi } from '@/services/api'
import { useAuthStore } from '@/stores/auth'
import { useToastStore } from '@/stores/toast'
import type { Establishment, ScheduleItem } from '@/types/domain'
import { toApiError } from '@/utils/apiError'
import { ATTENDANCE_STATUS, WORKER_STATUS, fmtShift, fmtTime, money } from '@/utils/labels'

const auth = useAuthStore()
const toast = useToastStore()
const isFreelancer = computed(() => auth.role === 'freelancer')

// Celular abre na lista (a grade do mês não cabe em 390 px); desktop no mês.
const view = ref<CalendarViewMode>(window.innerWidth < 640 ? 'list' : 'month')
const date = ref(new Date())
const establishmentId = ref('')
const establishments = ref<Establishment[]>([])

// Intervalo buscado: a grade visível do mês (com folga) ou a semana/dia.
const range = computed(() => {
  const d = date.value
  const from = new Date(d.getFullYear(), d.getMonth() - (view.value === 'month' ? 0 : 0), 1 - 7)
  const to = new Date(d.getFullYear(), d.getMonth() + 1, 8)
  return { from: from.toISOString(), to: to.toISOString() }
})

const schedule = useAsync(() => scheduleApi.list({ ...range.value, establishment_id: establishmentId.value }), { keepDataOnError: true })
watch([range, establishmentId], () => schedule.execute(), { immediate: true })
if (!isFreelancer.value) catalogApi.establishments({ limit: 100 }).then((r) => (establishments.value = r.items))

const tone = (w: ScheduleItem): CalendarItem['tone'] =>
  w.worker_status === 'cancelled' || w.worker_status === 'no_show' ? 'danger' : w.worker_status === 'completed' ? 'neutral' : 'success'

const items = computed<CalendarItem[]>(() =>
  (schedule.data.value ?? []).map((w) => ({
    id: w.worker_id,
    title: isFreelancer.value ? `${w.opportunity_title} · ${w.establishment_name}` : `${w.freelancer_name} · ${w.category_name}`,
    subtitle: isFreelancer.value ? `${w.event_name} · ${w.city}` : w.event_name,
    start: w.starts_at,
    end: w.ends_at,
    tone: tone(w),
  })),
)

const selected = ref<ScheduleItem | null>(null)
function select(id: string) {
  selected.value = schedule.data.value?.find((w) => w.worker_id === id) ?? null
}

const busy = ref(false)
async function run(label: string, fn: () => Promise<unknown>) {
  busy.value = true
  try {
    await fn()
    toast.success(label)
    await schedule.execute()
    if (selected.value) select(selected.value.worker_id)
  } catch (e) {
    toast.error('Não foi possível concluir', toApiError(e).message)
  } finally {
    busy.value = false
  }
}

/** Check-in com geolocalização quando o navegador permitir (opcional). */
function checkIn(w: ScheduleItem) {
  const send = (coords?: { latitude: number; longitude: number }) => run('Check-in registrado', () => scheduleApi.checkIn(w.worker_id, coords))
  if (!('geolocation' in navigator)) return send()
  navigator.geolocation.getCurrentPosition(
    (p) => send({ latitude: p.coords.latitude, longitude: p.coords.longitude }),
    () => send(),
    { timeout: 5000 },
  )
}

const cancelOpen = ref(false)
function confirmCancel(reason: string) {
  const w = selected.value
  if (!w) return
  cancelOpen.value = false
  void run('Participação cancelada', () => scheduleApi.cancel(w.worker_id, reason))
}

const canCheckIn = (w: ScheduleItem) => {
  const now = Date.now()
  return w.worker_status === 'confirmed' && !w.check_in_at && now >= new Date(w.starts_at).getTime() - 3_600_000 && now < new Date(w.ends_at).getTime()
}
</script>

<template>
  <div class="space-y-4">
    <div v-if="!isFreelancer && establishments.length > 1" class="flex justify-end">
      <select v-model="establishmentId" class="h-10 rounded-lg border border-line bg-surface px-3 text-sm" aria-label="Estabelecimento">
        <option value="">Todos os estabelecimentos</option>
        <option v-for="e in establishments" :key="e.id" :value="e.id">{{ e.name }}</option>
      </select>
    </div>
    <BaseCard v-if="schedule.error.value && !schedule.data.value">
      <ErrorState :error="schedule.error.value" :retrying="schedule.loading.value" @retry="schedule.execute()" />
    </BaseCard>
    <BaseCard v-else>
      <CalendarView v-model:view="view" v-model:date="date" :items="items" @select="select">
        <template #empty>
          Nenhum trabalho neste mês.
          <RouterLink v-if="isFreelancer" to="/oportunidades" class="mt-2 block font-semibold text-brand-strong">Buscar oportunidades</RouterLink>
        </template>
      </CalendarView>
      <p v-if="view !== 'list' && schedule.data.value && !schedule.data.value.length" class="mt-4 text-center text-sm text-muted">
        Nenhum trabalho neste período.
        <RouterLink v-if="isFreelancer" to="/oportunidades" class="text-brand-strong hover:underline">Buscar oportunidades</RouterLink>
      </p>
    </BaseCard>

    <BaseModal :open="!!selected" :title="selected?.opportunity_title ?? ''" @close="selected = null">
      <template v-if="selected">
        <dl class="space-y-3 text-sm">
          <div class="flex flex-wrap gap-2"><StatusPill :map="WORKER_STATUS" :value="selected.worker_status" />
            <StatusPill :map="ATTENDANCE_STATUS" :value="selected.attendance_status" /></div>
          <div><dt class="text-muted">Quando</dt><dd class="font-medium">{{ fmtShift(selected.starts_at, selected.ends_at) }}</dd></div>
          <div><dt class="text-muted">Onde</dt><dd class="font-medium">{{ selected.establishment_name }} · {{ selected.city }}</dd><dd>{{ selected.event_name }}</dd></div>
          <div v-if="!isFreelancer"><dt class="text-muted">Profissional</dt><dd class="font-medium">{{ selected.freelancer_name }} · {{ selected.category_name }}</dd></div>
          <div><dt class="text-muted">Valor estimado</dt><dd class="font-medium">{{ money(selected.estimated_pay_cents) }}</dd></div>
          <div v-if="selected.check_in_at"><dt class="text-muted">Entrada / saída</dt>
            <dd>{{ fmtTime(selected.check_in_at) }} – {{ selected.check_out_at ? fmtTime(selected.check_out_at) : '…' }}
              <span v-if="selected.late_minutes" class="text-danger"> ({{ selected.late_minutes }} min de atraso)</span></dd></div>
        </dl>
      </template>
      <template #footer>
        <template v-if="selected && isFreelancer">
          <BaseButton v-if="selected.worker_status === 'confirmed' && !selected.check_in_at" variant="ghost" :disabled="busy" @click="cancelOpen = true">
            <XCircle class="size-4" /> Desistir</BaseButton>
          <BaseButton v-if="canCheckIn(selected)" :loading="busy" @click="checkIn(selected)"><LogIn class="size-4" /> Check-in</BaseButton>
          <BaseButton v-if="selected.check_in_at && !selected.check_out_at" :loading="busy" @click="run('Check-out registrado', () => scheduleApi.checkOut(selected!.worker_id))">
            <LogOut class="size-4" /> Check-out</BaseButton>
        </template>
        <RouterLink v-else-if="selected" :to="`/eventos/${selected.event_id}`" class="inline-flex h-10 items-center rounded-lg bg-brand px-4 text-sm font-medium text-brand-ink">
          Abrir escala do evento</RouterLink>
      </template>
    </BaseModal>

    <ReasonDialog
:open="cancelOpen" title="Desistir do trabalho" confirm-label="Desistir"
      description="Desistências só são possíveis até 12h antes do turno. O contratante será avisado e o motivo fica no histórico."
      :loading="busy" @close="cancelOpen = false" @confirm="confirmCancel" />
  </div>
</template>
