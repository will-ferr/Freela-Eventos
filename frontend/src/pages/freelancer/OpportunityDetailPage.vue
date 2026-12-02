<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { useRoute } from 'vue-router'
import { CalendarClock, MapPin, Send, Users } from 'lucide-vue-next'
import StatusPill from '@/components/common/StatusPill.vue'
import BaseButton from '@/components/ui/BaseButton.vue'
import BaseCard from '@/components/ui/BaseCard.vue'
import ErrorState from '@/components/ui/ErrorState.vue'
import FormField from '@/components/ui/FormField.vue'
import SkeletonBlock from '@/components/ui/SkeletonBlock.vue'
import { useAsync } from '@/composables/useAsync'
import { useConfirm } from '@/composables/useConfirm'
import { applicationsApi, opportunitiesApi } from '@/services/api'
import { useToastStore } from '@/stores/toast'
import { toApiError } from '@/utils/apiError'
import { APPLICATION_STATUS, OPPORTUNITY_STATUS, fmtDateTime, fmtShift, hoursBetween, money, payLabel } from '@/utils/labels'

const route = useRoute()
const toast = useToastStore()
const { ask } = useConfirm()
const id = String(route.params.id)
const detail = useAsync(() => opportunitiesApi.get(id), { keepDataOnError: true })
const message = ref('')
const busy = ref(false)

onMounted(() => detail.execute())

async function apply() {
  busy.value = true
  try {
    await opportunitiesApi.apply(id, message.value)
    toast.success('Candidatura enviada', 'O contratante foi notificado. Acompanhe em Candidaturas.')
    await detail.execute()
  } catch (e) {
    toast.error('Não foi possível se candidatar', toApiError(e).message)
  } finally {
    busy.value = false
  }
}

async function withdraw(appId: string) {
  if (!(await ask({ title: 'Retirar candidatura?', message: 'O contratante deixa de ver seu interesse nesta vaga. Você pode se candidatar de novo enquanto ela estiver aberta.', confirmLabel: 'Retirar', tone: 'danger' }))) return
  busy.value = true
  try {
    await applicationsApi.withdraw(appId)
    toast.success('Candidatura retirada')
    await detail.execute()
  } catch (e) {
    toast.error('Não foi possível retirar', toApiError(e).message)
  } finally {
    busy.value = false
  }
}
</script>

<template>
  <div class="space-y-6">
    <SkeletonBlock v-if="!detail.data.value && !detail.error.value" class="h-72" />
    <BaseCard v-else-if="detail.error.value && !detail.data.value">
      <ErrorState :error="detail.error.value" :retrying="detail.loading.value" @retry="detail.execute()" />
    </BaseCard>
    <template v-else-if="detail.data.value">
      <div class="grid gap-6 lg:grid-cols-3">
        <BaseCard class="lg:col-span-2">
          <p class="text-xs font-medium tracking-wide text-brand-strong uppercase">{{ detail.data.value.opportunity.category_name }}</p>
          <div class="flex flex-wrap items-center gap-2">
            <h2 class="text-xl font-semibold">{{ detail.data.value.opportunity.title }}</h2>
            <StatusPill :map="OPPORTUNITY_STATUS" :value="detail.data.value.opportunity.status" />
          </div>
          <p class="text-sm text-muted">{{ detail.data.value.opportunity.establishment_name }} · {{ detail.data.value.opportunity.event_name }}</p>

          <dl class="mt-5 grid gap-4 text-sm sm:grid-cols-2">
            <div><dt class="flex items-center gap-1.5 text-muted"><CalendarClock class="size-4" aria-hidden="true" />Turno</dt><dd class="font-medium">{{ fmtShift(detail.data.value.opportunity.starts_at, detail.data.value.opportunity.ends_at) }}</dd>
                <dd class="text-xs text-muted">{{ hoursBetween(detail.data.value.opportunity.starts_at, detail.data.value.opportunity.ends_at) }} horas</dd></div>
            <div><dt class="flex items-center gap-1.5 text-muted"><MapPin class="size-4" aria-hidden="true" />Local</dt><dd class="font-medium">{{ detail.data.value.opportunity.address }}</dd>
                <dd class="text-xs text-muted">{{ detail.data.value.opportunity.city }}/{{ detail.data.value.opportunity.state }}</dd></div>
            <div><dt class="flex items-center gap-1.5 text-muted"><Users class="size-4" aria-hidden="true" />Vagas</dt><dd class="font-medium">{{ detail.data.value.opportunity.slots - detail.data.value.opportunity.filled_slots }} disponíveis de {{ detail.data.value.opportunity.slots }}</dd></div>
            <div><dt class="text-muted">Candidaturas até</dt><dd class="font-medium">{{ fmtDateTime(detail.data.value.opportunity.application_deadline) }}</dd></div>
          </dl>

          <h3 class="mt-6 text-sm font-semibold">Descrição do serviço</h3>
          <p class="mt-1 text-sm whitespace-pre-line">{{ detail.data.value.opportunity.description }}</p>
          <template v-if="detail.data.value.opportunity.requirements">
            <h3 class="mt-4 text-sm font-semibold">Requisitos</h3>
            <p class="mt-1 text-sm whitespace-pre-line">{{ detail.data.value.opportunity.requirements }}</p>
          </template>
          <template v-if="detail.data.value.opportunity.additional_info">
            <h3 class="mt-4 text-sm font-semibold">Informações adicionais</h3>
            <p class="mt-1 text-sm whitespace-pre-line">{{ detail.data.value.opportunity.additional_info }}</p>
          </template>
        </BaseCard>

        <BaseCard title="Remuneração">
          <p class="text-3xl font-semibold">{{ money(detail.data.value.opportunity.estimated_pay_cents) }}</p>
          <p class="text-sm text-muted">estimado para o turno · {{ payLabel(detail.data.value.opportunity.pay_amount_cents, detail.data.value.opportunity.pay_type) }}</p>

          <div v-if="detail.data.value.my_application" class="mt-6 space-y-3 border-t border-line pt-4">
            <div class="flex items-center gap-2 text-sm">Sua candidatura:
              <StatusPill :map="APPLICATION_STATUS" :value="detail.data.value.my_application.status" /></div>
            <p v-if="detail.data.value.my_application.decision_note" class="text-sm text-muted">“{{ detail.data.value.my_application.decision_note }}”</p>
            <BaseButton
v-if="detail.data.value.my_application.status === 'pending'" variant="secondary" class="w-full" :loading="busy"
              @click="withdraw(detail.data.value.my_application.id)">Retirar candidatura</BaseButton>
          </div>
          <form v-else-if="detail.data.value.opportunity.status === 'open'" class="mt-6 space-y-3 border-t border-line pt-4" @submit.prevent="apply">
            <FormField v-model="message" as="textarea" :rows="3" label="Mensagem ao contratante (opcional)" placeholder="Conte sua experiência com esse tipo de trabalho" />
            <BaseButton type="submit" class="w-full" :loading="busy"><Send v-if="!busy" class="size-4" /> Candidatar-me</BaseButton>
          </form>
          <p v-else class="mt-6 border-t border-line pt-4 text-sm text-muted">Esta vaga não está recebendo candidaturas.</p>
        </BaseCard>
      </div>
    </template>
  </div>
</template>
