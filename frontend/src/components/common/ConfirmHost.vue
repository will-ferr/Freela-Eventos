<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import BaseButton from '@/components/ui/BaseButton.vue'
import BaseModal from '@/components/ui/BaseModal.vue'
import FormField from '@/components/ui/FormField.vue'
import { confirmState, settleConfirm } from '@/composables/useConfirm'

/** Renderiza as confirmações pedidas por `useConfirm()`. Montado uma vez no App. */
const c = computed(() => confirmState.current)
const text = ref('')
const error = ref('')
watch(c, () => {
  text.value = ''
  error.value = ''
})

function confirm() {
  if (c.value?.input?.required && !text.value.trim()) {
    error.value = 'Preencha este campo.'
    return
  }
  settleConfirm(c.value?.input ? text.value.trim() : 'ok')
}
</script>

<template>
  <BaseModal :open="!!c" :title="c?.title ?? ''" compact @close="settleConfirm(null)">
    <form id="confirm-form" class="space-y-4" @submit.prevent="confirm">
      <p v-if="c?.message" class="text-sm text-muted">{{ c.message }}</p>
      <FormField
        v-if="c?.input"
        v-model="text"
        as="textarea"
        :rows="3"
        :label="c.input.label"
        :placeholder="c.input.placeholder"
        :required="c.input.required"
        :error="error"
      />
    </form>
    <template #footer>
      <BaseButton variant="secondary" @click="settleConfirm(null)">{{ c?.cancelLabel ?? 'Voltar' }}</BaseButton>
      <BaseButton type="submit" form="confirm-form" :variant="c?.tone === 'danger' ? 'danger' : 'primary'">
        {{ c?.confirmLabel ?? 'Confirmar' }}
      </BaseButton>
    </template>
  </BaseModal>
</template>
