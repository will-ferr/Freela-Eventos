<script setup lang="ts">
import { ref } from 'vue'
import { Camera, Trash2 } from 'lucide-vue-next'
import BaseButton from '@/components/ui/BaseButton.vue'
import { accountApi } from '@/services/api'
import { useToastStore } from '@/stores/toast'
import type { Me } from '@/types/domain'
import { toApiError } from '@/utils/apiError'

const props = defineProps<{ url: string; name: string }>()
const emit = defineEmits<{ updated: [me: Me] }>()
const toast = useToastStore()
const input = ref<HTMLInputElement | null>(null)
const busy = ref(false)
const MAX = 5 * 1024 * 1024

async function onFile(e: Event) {
  const file = (e.target as HTMLInputElement).files?.[0]
  ;(e.target as HTMLInputElement).value = ''
  if (!file) return
  if (!/^image\/(jpeg|png|webp)$/.test(file.type)) return toast.error('Formato não suportado', 'Use JPG, PNG ou WebP.')
  if (file.size > MAX) return toast.error('Foto muito grande', 'O limite é 5 MB.')
  busy.value = true
  try {
    emit('updated', await accountApi.uploadPhoto(file))
    toast.success('Foto atualizada')
  } catch (err) {
    toast.error('Não foi possível enviar', toApiError(err).message)
  } finally {
    busy.value = false
  }
}

async function remove() {
  busy.value = true
  try {
    emit('updated', await accountApi.deletePhoto())
  } catch (err) {
    toast.error('Não foi possível remover', toApiError(err).message)
  } finally {
    busy.value = false
  }
}
</script>

<template>
  <div class="flex items-center gap-4">
    <img v-if="props.url" :src="props.url" alt="Sua foto de perfil" class="size-20 rounded-full object-cover" referrerpolicy="no-referrer" />
    <div v-else class="grid size-20 place-items-center rounded-full bg-surface-2 text-2xl font-semibold" aria-hidden="true">
      {{ props.name.charAt(0) }}
    </div>
    <div class="space-y-2">
      <input ref="input" type="file" accept="image/jpeg,image/png,image/webp" class="sr-only" aria-label="Escolher foto" @change="onFile" />
      <div class="flex flex-wrap gap-2">
        <BaseButton size="sm" variant="secondary" :loading="busy" @click="input?.click()"><Camera class="size-4" /> {{ props.url ? 'Trocar foto' : 'Enviar foto' }}</BaseButton>
        <BaseButton v-if="props.url" size="sm" variant="ghost" :disabled="busy" aria-label="Remover foto" @click="remove"><Trash2 class="size-4" /></BaseButton>
      </div>
      <p class="text-xs text-muted">JPG, PNG ou WebP até 5 MB. Recortamos em quadrado e removemos dados de localização.</p>
    </div>
  </div>
</template>
