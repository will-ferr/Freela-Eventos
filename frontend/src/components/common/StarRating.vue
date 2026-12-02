<script setup lang="ts">
import { Star } from 'lucide-vue-next'

/** Exibe a nota; com `editable`, permite escolher de 1 a 5 (acessível por teclado). */
const props = withDefaults(defineProps<{ value: number; editable?: boolean; size?: 'sm' | 'md' }>(), {
  editable: false,
  size: 'sm',
})
const emit = defineEmits<{ change: [value: number] }>()
</script>

<template>
  <div
    class="inline-flex items-center gap-0.5"
    :role="editable ? 'radiogroup' : 'img'"
    :aria-label="editable ? 'Nota' : `Nota ${value.toFixed(1)} de 5`"
  >
    <component
      :is="editable ? 'button' : 'span'"
      v-for="n in 5"
      :key="n"
      :type="editable ? 'button' : undefined"
      :role="editable ? 'radio' : undefined"
      :aria-checked="editable ? Math.round(props.value) === n : undefined"
      :aria-label="editable ? `${n} estrela${n > 1 ? 's' : ''}` : undefined"
      :class="editable ? 'rounded p-0.5 hover:scale-110' : ''"
      @click="editable && emit('change', n)"
    >
      <Star
        :class="[size === 'md' ? 'size-6' : 'size-4', n <= Math.round(value) ? 'fill-brand text-brand-strong' : 'text-line']"
        aria-hidden="true"
      />
    </component>
  </div>
</template>
