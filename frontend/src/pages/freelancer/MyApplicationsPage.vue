<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { RouterLink } from 'vue-router'
import { ListChecks } from 'lucide-vue-next'
import PaginationBar from '@/components/common/PaginationBar.vue'
import StatusPill from '@/components/common/StatusPill.vue'
import BaseButton from '@/components/ui/BaseButton.vue'
import BaseCard from '@/components/ui/BaseCard.vue'
import EmptyState from '@/components/ui/EmptyState.vue'
import ErrorState from '@/components/ui/ErrorState.vue'
import SkeletonBlock from '@/components/ui/SkeletonBlock.vue'
import { useAsync } from '@/composables/useAsync'
import { useConfirm } from '@/composables/useConfirm'
import { applicationsApi } from '@/services/api'
import { useToastStore } from '@/stores/toast'
import { toApiError } from '@/utils/apiError'
import { APPLICATION_STATUS, fmtDate, fmtShift } from '@/utils/labels'

const toast = useToastStore()
const { ask } = useConfirm()
const offset = ref(0)
const list = useAsync(() => applicationsApi.mine({ offset: offset.value, limit: 20 }), { keepDataOnError: true })
onMounted(() => list.execute())

async function withdraw(id: string) {
  if (!(await ask({ title: 'Retirar candidatura?', message: 'O contratante deixa de ver seu interesse nesta vaga. Você pode se candidatar de novo enquanto ela estiver aberta.', confirmLabel: 'Retirar', tone: 'danger' }))) return
  try {
    await applicationsApi.withdraw(id)
    toast.success('Candidatura retirada')
    await list.execute()
  } catch (e) {
    toast.error('Não foi possível retirar', toApiError(e).message)
  }
}
</script>

<template>
  <div class="space-y-4">
    <div v-if="!list.data.value && !list.error.value" class="space-y-2"><SkeletonBlock v-for="i in 4" :key="i" class="h-20" /></div>
    <BaseCard v-else-if="list.error.value && !list.data.value">
      <ErrorState :error="list.error.value" :retrying="list.loading.value" @retry="list.execute()" />
    </BaseCard>
    <BaseCard v-else-if="list.data.value && !list.data.value.items.length">
      <EmptyState :icon="ListChecks" title="Você ainda não se candidatou" description="Encontre trabalhos que combinam com você.">
        <RouterLink to="/oportunidades" class="text-sm font-medium text-brand-strong hover:underline">Ver oportunidades</RouterLink>
      </EmptyState>
    </BaseCard>
    <template v-else-if="list.data.value">
      <ul class="space-y-2">
        <li v-for="a in list.data.value.items" :key="a.id" class="flex flex-col gap-3 rounded-xl border border-line bg-surface p-4 shadow-sm sm:flex-row sm:items-center">
          <RouterLink :to="`/oportunidades/${a.opportunity_id}`" class="min-w-0 flex-1 hover:opacity-80">
            <p class="truncate font-medium">{{ a.opportunity_title }}</p>
            <p class="truncate text-sm text-muted">{{ a.event_name }} · {{ a.starts_at && a.ends_at ? fmtShift(a.starts_at, a.ends_at) : '' }}</p>
            <p class="text-xs text-muted">Enviada em {{ fmtDate(a.created_at) }}</p>
          </RouterLink>
          <div class="flex items-center gap-3">
            <StatusPill :map="APPLICATION_STATUS" :value="a.status" />
            <BaseButton v-if="a.status === 'pending'" variant="ghost" size="sm" @click="withdraw(a.id)">Retirar</BaseButton>
            <RouterLink v-if="a.status === 'approved'" to="/agenda" class="text-sm text-brand-strong hover:underline">Ver na agenda</RouterLink>
          </div>
        </li>
      </ul>
      <PaginationBar
:total="list.data.value.total" :limit="list.data.value.limit" :offset="list.data.value.offset"
        @change="(o) => { offset = o; list.execute() }" />
    </template>
  </div>
</template>
