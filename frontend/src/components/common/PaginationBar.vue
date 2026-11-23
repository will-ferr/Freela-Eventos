<script setup lang="ts">
import { computed } from 'vue'
import BaseButton from '@/components/ui/BaseButton.vue'

const props = defineProps<{ total: number; limit: number; offset: number }>()
const emit = defineEmits<{ change: [offset: number] }>()
const page = computed(() => Math.floor(props.offset / props.limit) + 1)
const pages = computed(() => Math.max(1, Math.ceil(props.total / props.limit)))
</script>

<template>
  <div v-if="pages > 1" class="flex items-center justify-between gap-3 text-sm">
    <span class="text-muted">{{ total }} resultado(s) · página {{ page }} de {{ pages }}</span>
    <div class="flex gap-2">
      <BaseButton variant="secondary" size="sm" :disabled="page <= 1" @click="emit('change', offset - limit)">Anterior</BaseButton>
      <BaseButton variant="secondary" size="sm" :disabled="page >= pages" @click="emit('change', offset + limit)">Próxima</BaseButton>
    </div>
  </div>
</template>
