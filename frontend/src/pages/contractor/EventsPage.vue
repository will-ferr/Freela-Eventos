<script setup lang="ts">
import { computed, onMounted, reactive, ref } from 'vue'
import { RouterLink, useRouter } from 'vue-router'
import { CalendarPlus, PartyPopper } from 'lucide-vue-next'
import PaginationBar from '@/components/common/PaginationBar.vue'
import StatusPill from '@/components/common/StatusPill.vue'
import BaseButton from '@/components/ui/BaseButton.vue'
import BaseCard from '@/components/ui/BaseCard.vue'
import BaseModal from '@/components/ui/BaseModal.vue'
import EmptyState from '@/components/ui/EmptyState.vue'
import ErrorState from '@/components/ui/ErrorState.vue'
import FormField from '@/components/ui/FormField.vue'
import SkeletonBlock from '@/components/ui/SkeletonBlock.vue'
import { useAsync } from '@/composables/useAsync'
import { catalogApi, eventsApi } from '@/services/api'
import { useAuthStore } from '@/stores/auth'
import { useToastStore } from '@/stores/toast'
import type { Establishment } from '@/types/domain'
import { toApiError } from '@/utils/apiError'
import { EVENT_STATUS, fmtShift, fromLocalInput } from '@/utils/labels'

const auth = useAuthStore()
const router = useRouter()
const toast = useToastStore()
const canCreate = computed(() => auth.role === 'contractor')

const establishmentId = ref('')
const offset = ref(0)
const establishments = ref<Establishment[]>([])
const list = useAsync(() => eventsApi.list({ establishment_id: establishmentId.value, offset: offset.value, limit: 20 }), { keepDataOnError: true })
const estName = (id: string) => establishments.value.find((e) => e.id === id)?.name ?? ''

onMounted(async () => {
  await list.execute()
  establishments.value = (await catalogApi.establishments({ limit: 100 })).items
})

const open = ref(false)
const saving = ref(false)
const errors = ref<Record<string, string>>({})
const form = reactive({ establishment_id: '', name: '', description: '', starts_at: '', ends_at: '' })

function create() {
  Object.assign(form, { establishment_id: establishments.value[0]?.id ?? '', name: '', description: '', starts_at: '', ends_at: '' })
  errors.value = {}
  open.value = true
}

async function save() {
  saving.value = true
  errors.value = {}
  try {
    const ev = await eventsApi.create({ ...form, starts_at: fromLocalInput(form.starts_at), ends_at: fromLocalInput(form.ends_at) })
    toast.success('Evento criado', 'Agora cadastre as vagas.')
    open.value = false
    router.push(`/eventos/${ev.id}`)
  } catch (e) {
    const err = toApiError(e)
    errors.value = Object.fromEntries(err.fields.map((f) => [f.field, f.message]))
    if (!err.fields.length) toast.error('Não foi possível criar', err.message)
  } finally {
    saving.value = false
  }
}
</script>

<template>
  <div class="space-y-4">
    <div class="flex flex-wrap items-center justify-between gap-3">
      <select
v-model="establishmentId" class="h-10 rounded-lg border border-line bg-surface px-3 text-sm" aria-label="Estabelecimento"
        @change="offset = 0; list.execute()">
        <option value="">Todos os estabelecimentos</option>
        <option v-for="e in establishments" :key="e.id" :value="e.id">{{ e.name }}</option>
      </select>
      <BaseButton v-if="canCreate" :disabled="!establishments.length" @click="create"><CalendarPlus class="size-4" /> Novo evento</BaseButton>
    </div>
    <p v-if="canCreate && list.data.value && !establishments.length" class="text-sm text-muted">
      Cadastre um <RouterLink to="/estabelecimentos" class="text-brand-strong hover:underline">estabelecimento</RouterLink> antes de criar eventos.</p>

    <SkeletonBlock v-if="!list.data.value && !list.error.value" class="h-40" />
    <BaseCard v-else-if="list.error.value && !list.data.value"><ErrorState :error="list.error.value" @retry="list.execute()" /></BaseCard>
    <BaseCard v-else-if="list.data.value && !list.data.value.items.length">
      <EmptyState :icon="PartyPopper" title="Nenhum evento" description="Crie um evento e publique vagas para encontrar profissionais." />
    </BaseCard>
    <template v-else-if="list.data.value">
      <ul class="space-y-3">
        <li v-for="e in list.data.value.items" :key="e.id">
          <RouterLink :to="`/eventos/${e.id}`" class="block rounded-xl border border-line bg-surface p-4 transition-colors hover:border-brand">
            <div class="flex flex-wrap items-center justify-between gap-2">
              <p class="font-medium">{{ e.name }}</p><StatusPill :map="EVENT_STATUS" :value="e.status" /></div>
            <p class="mt-1 text-sm text-muted">{{ fmtShift(e.starts_at, e.ends_at) }}{{ estName(e.establishment_id) ? ` · ${estName(e.establishment_id)}` : '' }}</p>
          </RouterLink>
        </li>
      </ul>
      <PaginationBar
:total="list.data.value.total" :limit="list.data.value.limit" :offset="list.data.value.offset"
        @change="(o) => { offset = o; list.execute() }" />
    </template>

    <BaseModal :open="open" title="Novo evento" @close="open = false">
      <form id="event-form" class="grid gap-4 sm:grid-cols-2" @submit.prevent="save">
        <FormField v-model="form.establishment_id" class="sm:col-span-2" as="select" label="Estabelecimento" required :error="errors.establishment_id">
          <option v-for="e in establishments" :key="e.id" :value="e.id">{{ e.name }}</option></FormField>
        <FormField v-model="form.name" class="sm:col-span-2" label="Nome do evento" required :error="errors.name" />
        <FormField v-model="form.starts_at" type="datetime-local" label="Início" required :error="errors.starts_at" />
        <FormField v-model="form.ends_at" type="datetime-local" label="Fim" required :error="errors.ends_at" />
        <FormField v-model="form.description" class="sm:col-span-2" as="textarea" :rows="3" label="Descrição" :error="errors.description" />
      </form>
      <template #footer>
        <BaseButton variant="secondary" @click="open = false">Cancelar</BaseButton>
        <BaseButton type="submit" form="event-form" :loading="saving">Criar evento</BaseButton>
      </template>
    </BaseModal>
  </div>
</template>
