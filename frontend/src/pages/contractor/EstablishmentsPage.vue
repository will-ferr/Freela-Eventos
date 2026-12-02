<script setup lang="ts">
import { onMounted, reactive, ref } from 'vue'
import { Building2, Pencil, Plus, Trash2 } from 'lucide-vue-next'
import BaseButton from '@/components/ui/BaseButton.vue'
import BaseCard from '@/components/ui/BaseCard.vue'
import BaseModal from '@/components/ui/BaseModal.vue'
import EmptyState from '@/components/ui/EmptyState.vue'
import ErrorState from '@/components/ui/ErrorState.vue'
import FormField from '@/components/ui/FormField.vue'
import SkeletonBlock from '@/components/ui/SkeletonBlock.vue'
import { useAsync } from '@/composables/useAsync'
import { useConfirm } from '@/composables/useConfirm'
import { catalogApi } from '@/services/api'
import { useToastStore } from '@/stores/toast'
import type { Establishment } from '@/types/domain'
import { toApiError } from '@/utils/apiError'
import { ESTABLISHMENT_KINDS, UFS } from '@/utils/labels'

const toast = useToastStore()
const { ask } = useConfirm()
const list = useAsync(() => catalogApi.establishments({ limit: 100 }), { keepDataOnError: true })
onMounted(() => list.execute())

const empty = () => ({ name: '', kind: 'bar', phone: '', street: '', number: '', district: '', city: '', state: '', zip_code: '' })
const form = reactive(empty())
const editing = ref<Establishment | null>(null)
const open = ref(false)
const saving = ref(false)
const errors = ref<Record<string, string>>({})

function edit(e?: Establishment) {
  editing.value = e ?? null
  Object.assign(form, empty(), e ? { name: e.name, kind: e.kind, phone: e.phone, street: e.street, number: e.number,
    district: e.district, city: e.city, state: e.state, zip_code: e.zip_code } : {})
  errors.value = {}
  open.value = true
}

async function save() {
  saving.value = true
  errors.value = {}
  try {
    const body = { ...form, zip_code: form.zip_code.replace(/\D/g, '') }
    if (editing.value) await catalogApi.updateEstablishment(editing.value.id, body)
    else await catalogApi.createEstablishment(body)
    toast.success(editing.value ? 'Estabelecimento atualizado' : 'Estabelecimento cadastrado')
    open.value = false
    await list.execute()
  } catch (e) {
    const err = toApiError(e)
    errors.value = Object.fromEntries(err.fields.map((f) => [f.field, f.message]))
    if (!err.fields.length) toast.error('Não foi possível salvar', err.message)
  } finally {
    saving.value = false
  }
}

async function remove(e: Establishment) {
  if (!(await ask({ title: `Remover "${e.name}"?`, message: 'Eventos passados continuam no histórico. Não é possível remover com eventos ativos.', confirmLabel: 'Remover', tone: 'danger' }))) return
  try {
    await catalogApi.deleteEstablishment(e.id)
    toast.success('Estabelecimento removido')
    await list.execute()
  } catch (err) {
    toast.error('Não foi possível remover', toApiError(err).message)
  }
}
</script>

<template>
  <div class="space-y-4">
    <div class="flex justify-end"><BaseButton @click="edit()"><Plus class="size-4" /> Novo estabelecimento</BaseButton></div>
    <SkeletonBlock v-if="!list.data.value && !list.error.value" class="h-40" />
    <BaseCard v-else-if="list.error.value && !list.data.value"><ErrorState :error="list.error.value" @retry="list.execute()" /></BaseCard>
    <BaseCard v-else-if="list.data.value && !list.data.value.items.length">
      <EmptyState :icon="Building2" title="Nenhum estabelecimento" description="Cadastre seu bar, casa ou espaço para criar eventos e vagas." />
    </BaseCard>
    <div v-else-if="list.data.value" class="grid gap-4 md:grid-cols-2">
      <BaseCard v-for="e in list.data.value.items" :key="e.id" :title="e.name" :subtitle="e.kind_label">
        <template #actions>
          <BaseButton size="sm" variant="ghost" :aria-label="`Editar ${e.name}`" @click="edit(e)"><Pencil class="size-4" /></BaseButton>
          <BaseButton size="sm" variant="ghost" :aria-label="`Remover ${e.name}`" @click="remove(e)"><Trash2 class="size-4" /></BaseButton>
        </template>
        <p class="text-sm">{{ e.street }}{{ e.number ? `, ${e.number}` : '' }}{{ e.district ? ` — ${e.district}` : '' }}</p>
        <p class="text-sm text-muted">{{ e.city }}/{{ e.state }}{{ e.phone ? ` · ${e.phone}` : '' }}</p>
      </BaseCard>
    </div>

    <BaseModal :open="open" :title="editing ? 'Editar estabelecimento' : 'Novo estabelecimento'" @close="open = false">
      <form id="est-form" class="grid gap-4 sm:grid-cols-2" @submit.prevent="save">
        <FormField v-model="form.name" class="sm:col-span-2" label="Nome" required :error="errors.name" />
        <FormField v-model="form.kind" as="select" label="Tipo" required :error="errors.kind">
          <option v-for="(label, k) in ESTABLISHMENT_KINDS" :key="k" :value="k">{{ label }}</option></FormField>
        <FormField v-model="form.phone" label="Telefone" type="tel" :error="errors.phone" />
        <FormField v-model="form.zip_code" label="CEP" :error="errors.zip_code" />
        <FormField v-model="form.street" label="Rua" required :error="errors.street" />
        <FormField v-model="form.number" label="Número" :error="errors.number" />
        <FormField v-model="form.district" label="Bairro" :error="errors.district" />
        <FormField v-model="form.city" label="Cidade" required :error="errors.city" />
        <FormField v-model="form.state" as="select" label="UF" required :error="errors.state">
          <option value="">—</option><option v-for="u in UFS" :key="u">{{ u }}</option></FormField>
      </form>
      <template #footer>
        <BaseButton variant="secondary" @click="open = false">Cancelar</BaseButton>
        <BaseButton type="submit" form="est-form" :loading="saving">Salvar</BaseButton>
      </template>
    </BaseModal>
  </div>
</template>
