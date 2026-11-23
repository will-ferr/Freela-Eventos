<script setup lang="ts">
import { onMounted, reactive, ref } from 'vue'
import { Pencil, Plus } from 'lucide-vue-next'
import BaseButton from '@/components/ui/BaseButton.vue'
import BaseCard from '@/components/ui/BaseCard.vue'
import BaseModal from '@/components/ui/BaseModal.vue'
import ErrorState from '@/components/ui/ErrorState.vue'
import FormField from '@/components/ui/FormField.vue'
import SkeletonBlock from '@/components/ui/SkeletonBlock.vue'
import StatusBadge from '@/components/ui/StatusBadge.vue'
import { useAsync } from '@/composables/useAsync'
import { catalogApi } from '@/services/api'
import { useToastStore } from '@/stores/toast'
import type { Category } from '@/types/domain'
import { toApiError } from '@/utils/apiError'

const toast = useToastStore()
const list = useAsync(() => catalogApi.categories(), { keepDataOnError: true })
onMounted(() => list.execute())

const open = ref(false)
const editing = ref<Category | null>(null)
const form = reactive({ name: '', description: '', is_active: true })
const errors = ref<Record<string, string>>({})
const saving = ref(false)

function edit(c?: Category) {
  editing.value = c ?? null
  Object.assign(form, c ? { name: c.name, description: c.description, is_active: c.is_active } : { name: '', description: '', is_active: true })
  errors.value = {}
  open.value = true
}

async function save() {
  saving.value = true
  errors.value = {}
  try {
    if (editing.value) await catalogApi.updateCategory(editing.value.id, { ...form })
    else await catalogApi.createCategory({ name: form.name, description: form.description })
    toast.success('Categoria salva')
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
</script>

<template>
  <div class="space-y-4">
    <div class="flex justify-end"><BaseButton @click="edit()"><Plus class="size-4" /> Nova categoria</BaseButton></div>
    <SkeletonBlock v-if="!list.data.value && !list.error.value" class="h-60" />
    <BaseCard v-else-if="list.error.value && !list.data.value"><ErrorState :error="list.error.value" @retry="list.execute()" /></BaseCard>
    <BaseCard v-else-if="list.data.value">
      <ul class="-my-2 divide-y divide-line">
        <li v-for="c in list.data.value" :key="c.id" class="flex items-center justify-between gap-3 py-3">
          <div class="min-w-0"><p class="font-medium">{{ c.name }}</p><p class="truncate text-sm text-muted">{{ c.description || '—' }}</p></div>
          <div class="flex items-center gap-2">
            <StatusBadge :tone="c.is_active ? 'success' : 'neutral'" :label="c.is_active ? 'Ativa' : 'Inativa'" />
            <BaseButton size="sm" variant="ghost" :aria-label="`Editar ${c.name}`" @click="edit(c)"><Pencil class="size-4" /></BaseButton>
          </div>
        </li>
      </ul>
    </BaseCard>

    <BaseModal :open="open" :title="editing ? 'Editar categoria' : 'Nova categoria'" @close="open = false">
      <form id="cat-form" class="space-y-4" @submit.prevent="save">
        <FormField v-model="form.name" label="Nome" required :error="errors.name" />
        <FormField v-model="form.description" as="textarea" :rows="2" label="Descrição" :error="errors.description" />
        <label v-if="editing" class="flex items-center gap-2 text-sm"><input v-model="form.is_active" type="checkbox" /> Ativa (aparece para novas vagas)</label>
      </form>
      <template #footer>
        <BaseButton variant="secondary" @click="open = false">Cancelar</BaseButton>
        <BaseButton type="submit" form="cat-form" :loading="saving">Salvar</BaseButton>
      </template>
    </BaseModal>
  </div>
</template>
