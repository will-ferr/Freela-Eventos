<script setup lang="ts">
import { ref, watch } from 'vue'
import BaseButton from '@/components/ui/BaseButton.vue'
import BaseModal from '@/components/ui/BaseModal.vue'
import FormField from '@/components/ui/FormField.vue'

/** Confirmação com motivo obrigatório — cancelamentos sempre ficam registrados no histórico. */
const props = withDefaults(
  defineProps<{ open: boolean; title: string; description?: string; confirmLabel?: string; loading?: boolean }>(),
  { description: '', confirmLabel: 'Confirmar', loading: false },
)
const emit = defineEmits<{ close: []; confirm: [reason: string] }>()
const reason = ref('')
const error = ref('')

watch(
  () => props.open,
  (o) => {
    if (o) {
      reason.value = ''
      error.value = ''
    }
  },
)

function submit() {
  if (reason.value.trim().length < 5) {
    error.value = 'Descreva o motivo (mínimo de 5 caracteres).'
    return
  }
  emit('confirm', reason.value.trim())
}
</script>

<template>
  <BaseModal :open="open" :title="title" compact @close="emit('close')">
    <p v-if="description" class="mb-4 text-sm text-muted">{{ description }}</p>
    <form id="reason-form" @submit.prevent="submit">
      <FormField v-model="reason" as="textarea" :rows="3" label="Motivo" required :error="error" />
    </form>
    <template #footer>
      <BaseButton variant="secondary" @click="emit('close')">Voltar</BaseButton>
      <BaseButton type="submit" form="reason-form" variant="danger" :loading="loading">{{ confirmLabel }}</BaseButton>
    </template>
  </BaseModal>
</template>
