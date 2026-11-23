<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { RouterLink, useRoute } from 'vue-router'
import { Check, UserSearch, X } from 'lucide-vue-next'
import StarRating from '@/components/common/StarRating.vue'
import StatusPill from '@/components/common/StatusPill.vue'
import BaseButton from '@/components/ui/BaseButton.vue'
import BaseCard from '@/components/ui/BaseCard.vue'
import EmptyState from '@/components/ui/EmptyState.vue'
import ErrorState from '@/components/ui/ErrorState.vue'
import SkeletonBlock from '@/components/ui/SkeletonBlock.vue'
import { useAsync } from '@/composables/useAsync'
import { applicationsApi, opportunitiesApi } from '@/services/api'
import { useAuthStore } from '@/stores/auth'
import { useToastStore } from '@/stores/toast'
import type { Application } from '@/types/domain'
import { toApiError } from '@/utils/apiError'
import { APPLICATION_STATUS, OPPORTUNITY_STATUS, fmtDateTime, fmtShift, payLabel } from '@/utils/labels'

const route = useRoute()
const auth = useAuthStore()
const toast = useToastStore()
const id = String(route.params.id)
const canDecide = computed(() => auth.role === 'contractor')
const status = ref('')

const opp = useAsync(() => opportunitiesApi.get(id))
const apps = useAsync(() => opportunitiesApi.applications(id, status.value), { keepDataOnError: true })
const reload = () => Promise.all([opp.execute(), apps.execute()])
onMounted(reload)

const o = computed(() => opp.data.value?.opportunity)
const open = computed(() => o.value && (o.value.status === 'open' || o.value.status === 'under_review'))

const busy = ref<string | null>(null)
async function decide(a: Application, approve: boolean) {
  const note = approve ? '' : (prompt('Motivo (opcional, visível ao profissional):') ?? null)
  if (note === null) return
  busy.value = a.id
  try {
    if (approve) await applicationsApi.approve(a.id)
    else await applicationsApi.reject(a.id, note)
    toast.success(approve ? 'Profissional aprovado' : 'Candidatura recusada', approve ? 'Ele entrou na escala do evento.' : undefined)
    await reload()
  } catch (e) {
    toast.error('Não foi possível concluir', toApiError(e).message)
  } finally {
    busy.value = null
  }
}
</script>

<template>
  <div class="space-y-6">
    <SkeletonBlock v-if="!o && !opp.error.value" class="h-28" />
    <BaseCard v-else-if="opp.error.value"><ErrorState :error="opp.error.value" @retry="reload" /></BaseCard>
    <BaseCard v-else-if="o" :title="o.title" :subtitle="`${o.event_name} · ${fmtShift(o.starts_at, o.ends_at)}`">
      <template #actions><StatusPill :map="OPPORTUNITY_STATUS" :value="o.status" /></template>
      <p class="text-sm">{{ o.category_name }} · {{ payLabel(o.pay_amount_cents, o.pay_type) }} · <strong>{{ o.filled_slots }}/{{ o.slots }}</strong> vagas preenchidas</p>
      <RouterLink :to="`/eventos/${o.event_id}`" class="mt-2 inline-block text-sm text-brand hover:underline">Voltar ao evento</RouterLink>
    </BaseCard>

    <BaseCard title="Candidatos">
      <template #actions>
        <select v-model="status" class="h-8 rounded-lg border border-line bg-surface px-2 text-sm" aria-label="Status" @change="apps.execute()">
          <option value="">Todos</option><option value="pending">Pendentes</option><option value="approved">Aprovados</option><option value="rejected">Recusados</option>
        </select>
      </template>
      <SkeletonBlock v-if="!apps.data.value && !apps.error.value" class="h-32" />
      <EmptyState v-else-if="apps.data.value && !apps.data.value.length" :icon="UserSearch" title="Nenhuma candidatura" description="Assim que profissionais se candidatarem, eles aparecem aqui." />
      <ul v-else-if="apps.data.value" class="-my-2 divide-y divide-line">
        <li v-for="a in apps.data.value" :key="a.id" class="flex flex-wrap items-start justify-between gap-3 py-3">
          <div class="min-w-0">
            <RouterLink :to="`/freelancers/${a.freelancer_id}`" class="font-medium hover:text-brand">{{ a.freelancer_name }}</RouterLink>
            <div class="flex flex-wrap items-center gap-2 text-xs text-muted">
              <StarRating :value="a.freelancer_rating" /><span>{{ a.freelancer_reviews }} avaliação(ões)</span>
              <span v-if="a.freelancer_city">· {{ a.freelancer_city }}</span><span>· {{ fmtDateTime(a.created_at) }}</span>
            </div>
            <p v-if="a.message" class="mt-1 text-sm">“{{ a.message }}”</p>
          </div>
          <div class="flex items-center gap-2">
            <StatusPill :map="APPLICATION_STATUS" :value="a.status" />
            <template v-if="canDecide && a.status === 'pending' && open">
              <BaseButton size="sm" :loading="busy === a.id" @click="decide(a, true)"><Check class="size-4" /> Aprovar</BaseButton>
              <BaseButton size="sm" variant="ghost" :disabled="!!busy" @click="decide(a, false)"><X class="size-4" /> Recusar</BaseButton>
            </template>
          </div>
        </li>
      </ul>
    </BaseCard>
  </div>
</template>
