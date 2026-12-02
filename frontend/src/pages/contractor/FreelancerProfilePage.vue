<script setup lang="ts">
import { computed, onMounted } from 'vue'
import { useRoute } from 'vue-router'
import { Mail, MapPin, Phone } from 'lucide-vue-next'
import StarRating from '@/components/common/StarRating.vue'
import BaseCard from '@/components/ui/BaseCard.vue'
import ErrorState from '@/components/ui/ErrorState.vue'
import SkeletonBlock from '@/components/ui/SkeletonBlock.vue'
import { useAsync } from '@/composables/useAsync'
import { accountApi, catalogApi, reviewsApi } from '@/services/api'
import { WEEKDAYS, fmtDate } from '@/utils/labels'

const route = useRoute()
const id = String(route.params.id)
const profile = useAsync(() => accountApi.freelancer(id))
const reviews = useAsync(() => reviewsApi.forUser(id, { limit: 10 }))
const categories = useAsync(() => catalogApi.categories())
onMounted(() => Promise.all([profile.execute(), reviews.execute(), categories.execute()]))

const catName = (cid: string) => categories.data.value?.find((c) => c.id === cid)?.name ?? '—'
const f = computed(() => profile.data.value)
</script>

<template>
  <div class="space-y-6">
    <SkeletonBlock v-if="!f && !profile.error.value" class="h-48" />
    <BaseCard v-else-if="profile.error.value"><ErrorState :error="profile.error.value" @retry="profile.execute()" /></BaseCard>
    <template v-else-if="f">
      <BaseCard>
        <div class="flex flex-wrap items-start gap-4">
          <img v-if="f.profile.photo_url" :src="f.profile.photo_url" alt="" class="size-16 rounded-full object-cover" referrerpolicy="no-referrer" />
          <div v-else class="grid size-16 place-items-center rounded-full bg-surface-2 text-xl font-semibold">{{ f.name.charAt(0) }}</div>
          <div class="min-w-0 flex-1">
            <h2 class="text-lg font-semibold">{{ f.name }}</h2>
            <div class="flex flex-wrap items-center gap-2 text-sm text-muted">
              <StarRating :value="f.profile.rating_avg" /><span>{{ f.profile.rating_avg.toFixed(1) }} ({{ f.profile.rating_count }})</span>
              <span v-if="f.profile.city" class="inline-flex items-center gap-1"><MapPin class="size-4" />{{ f.profile.city }}/{{ f.profile.state }}</span>
            </div>
            <div v-if="f.email || f.phone" class="mt-2 flex flex-wrap gap-4 text-sm">
              <a v-if="f.email" :href="`mailto:${f.email}`" class="inline-flex items-center gap-1 hover:text-brand-strong"><Mail class="size-4" />{{ f.email }}</a>
              <a v-if="f.phone" :href="`tel:${f.phone}`" class="inline-flex items-center gap-1 hover:text-brand-strong"><Phone class="size-4" />{{ f.phone }}</a>
            </div>
            <p v-else class="mt-2 text-xs text-muted">O contato aparece depois que o profissional trabalhar com você.</p>
          </div>
        </div>
        <p v-if="f.profile.bio" class="mt-4 text-sm whitespace-pre-line">{{ f.profile.bio }}</p>
      </BaseCard>

      <div class="grid gap-6 lg:grid-cols-2">
        <BaseCard title="Funções">
          <p v-if="!f.professional.skills.length" class="text-sm text-muted">Nenhuma função informada.</p>
          <ul v-else class="flex flex-wrap gap-2">
            <li v-for="s in f.professional.skills" :key="s.category_id" class="rounded-full bg-surface-2 px-3 py-1 text-sm">
              {{ catName(s.category_id) }} · {{ s.years_experience }} ano(s)</li>
          </ul>
        </BaseCard>
        <BaseCard title="Disponibilidade">
          <p v-if="!f.professional.availability.length" class="text-sm text-muted">Não informada.</p>
          <ul v-else class="space-y-1 text-sm">
            <li v-for="(a, i) in f.professional.availability" :key="i">{{ WEEKDAYS[a.weekday] }}: {{ a.start_time }}–{{ a.end_time }}</li>
          </ul>
        </BaseCard>
      </div>

      <BaseCard v-if="f.professional.experiences.length" title="Experiência">
        <ul class="-my-2 divide-y divide-line">
          <li v-for="e in f.professional.experiences" :key="e.id" class="py-3">
            <p class="font-medium">{{ e.title }} <span class="font-normal text-muted">· {{ e.company }}</span></p>
            <p class="text-xs text-muted">{{ fmtDate(e.start_date) }} – {{ e.end_date ? fmtDate(e.end_date) : 'atual' }}</p>
            <p v-if="e.description" class="mt-1 text-sm">{{ e.description }}</p>
          </li>
        </ul>
      </BaseCard>

      <BaseCard title="Avaliações recentes">
        <p v-if="reviews.data.value && !reviews.data.value.items.length" class="text-sm text-muted">Sem avaliações ainda.</p>
        <ul v-else-if="reviews.data.value" class="-my-2 divide-y divide-line">
          <li v-for="r in reviews.data.value.items" :key="r.id" class="py-3">
            <div class="flex flex-wrap items-center gap-2"><StarRating :value="r.rating" /><span class="text-sm font-medium">{{ r.reviewer_name }}</span>
              <span class="text-xs text-muted">· {{ fmtDate(r.created_at) }}</span></div>
            <p v-if="r.comment" class="mt-1 text-sm">“{{ r.comment }}”</p>
          </li>
        </ul>
      </BaseCard>
    </template>
  </div>
</template>
