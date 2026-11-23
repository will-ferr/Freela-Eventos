<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { Star } from 'lucide-vue-next'
import StarRating from '@/components/common/StarRating.vue'
import BaseButton from '@/components/ui/BaseButton.vue'
import BaseCard from '@/components/ui/BaseCard.vue'
import BaseModal from '@/components/ui/BaseModal.vue'
import EmptyState from '@/components/ui/EmptyState.vue'
import FormField from '@/components/ui/FormField.vue'
import SkeletonBlock from '@/components/ui/SkeletonBlock.vue'
import { useAsync } from '@/composables/useAsync'
import { reviewsApi } from '@/services/api'
import { useAuthStore } from '@/stores/auth'
import { useToastStore } from '@/stores/toast'
import type { PendingReview } from '@/types/domain'
import { toApiError } from '@/utils/apiError'
import { fmtDate } from '@/utils/labels'

const auth = useAuthStore()
const toast = useToastStore()
const pending = useAsync(() => reviewsApi.pending())
const received = useAsync(() => reviewsApi.forUser(auth.user!.id, { limit: 50 }))
onMounted(() => Promise.all([pending.execute(), received.execute()]))

const target = ref<PendingReview | null>(null)
const rating = ref(0)
const comment = ref('')
const saving = ref(false)

function open(p: PendingReview) {
  target.value = p
  rating.value = 0
  comment.value = ''
}

async function submit() {
  if (!target.value || !rating.value) return
  saving.value = true
  try {
    await reviewsApi.create({ worker_id: target.value.worker_id, rating: rating.value, comment: comment.value })
    toast.success('Avaliação enviada', 'Obrigado por ajudar a comunidade!')
    target.value = null
    await pending.execute()
  } catch (e) {
    toast.error('Não foi possível avaliar', toApiError(e).message)
  } finally {
    saving.value = false
  }
}
</script>

<template>
  <div class="space-y-6">
    <BaseCard title="Para avaliar" subtitle="Trabalhos concluídos nos últimos 60 dias">
      <SkeletonBlock v-if="!pending.data.value && !pending.error.value" class="h-20" />
      <p v-else-if="pending.data.value && !pending.data.value.length" class="text-sm text-muted">Nenhuma avaliação pendente.</p>
      <ul v-else-if="pending.data.value" class="-my-2 divide-y divide-line">
        <li v-for="p in pending.data.value" :key="p.worker_id" class="flex items-center justify-between gap-3 py-3">
          <div><p class="text-sm font-medium">{{ p.reviewee_name }}</p><p class="text-xs text-muted">{{ p.event_name }} · {{ fmtDate(p.work_ended_at) }}</p></div>
          <BaseButton size="sm" @click="open(p)"><Star class="size-4" /> Avaliar</BaseButton>
        </li>
      </ul>
    </BaseCard>

    <BaseCard title="Avaliações recebidas">
      <SkeletonBlock v-if="!received.data.value && !received.error.value" class="h-24" />
      <EmptyState
v-else-if="received.data.value && !received.data.value.items.length" :icon="Star" title="Nenhuma avaliação ainda"
        description="Depois de cada trabalho concluído, o outro lado pode avaliar você." />
      <ul v-else-if="received.data.value" class="-my-2 divide-y divide-line">
        <li v-for="r in received.data.value.items" :key="r.id" class="py-3">
          <div class="flex flex-wrap items-center gap-2"><StarRating :value="r.rating" /><span class="text-sm font-medium">{{ r.reviewer_name }}</span>
            <span class="text-xs text-muted">· {{ r.event_name }} · {{ fmtDate(r.created_at) }}</span></div>
          <p v-if="r.comment" class="mt-1 text-sm">“{{ r.comment }}”</p>
        </li>
      </ul>
    </BaseCard>

    <BaseModal :open="!!target" :title="`Avaliar ${target?.reviewee_name ?? ''}`" @close="target = null">
      <form id="review-form" class="space-y-4" @submit.prevent="submit">
        <div><p class="mb-1 text-sm font-medium">Nota</p><StarRating :value="rating" editable size="md" @change="(n) => (rating = n)" /></div>
        <FormField v-model="comment" as="textarea" :rows="3" label="Comentário (opcional)" />
      </form>
      <template #footer>
        <BaseButton variant="secondary" @click="target = null">Cancelar</BaseButton>
        <BaseButton type="submit" form="review-form" :disabled="!rating" :loading="saving">Enviar avaliação</BaseButton>
      </template>
    </BaseModal>
  </div>
</template>
