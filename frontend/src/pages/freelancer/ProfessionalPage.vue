<script setup lang="ts">
import { computed, onMounted, reactive, ref } from 'vue'
import { Plus, Trash2 } from 'lucide-vue-next'
import BaseButton from '@/components/ui/BaseButton.vue'
import BaseCard from '@/components/ui/BaseCard.vue'
import EmptyState from '@/components/ui/EmptyState.vue'
import ErrorState from '@/components/ui/ErrorState.vue'
import FormField from '@/components/ui/FormField.vue'
import SkeletonBlock from '@/components/ui/SkeletonBlock.vue'
import { useAsync } from '@/composables/useAsync'
import { useConfirm } from '@/composables/useConfirm'
import { accountApi, catalogApi } from '@/services/api'
import { useToastStore } from '@/stores/toast'
import type { AvailabilitySlot, Category, Skill } from '@/types/domain'
import { toApiError } from '@/utils/apiError'
import { WEEKDAYS, fmtDate } from '@/utils/labels'

const toast = useToastStore()
const { ask } = useConfirm()
const prof = useAsync(() => accountApi.professional())
const categories = ref<Category[]>([])
const skills = ref<Skill[]>([])
const slots = ref<AvailabilitySlot[]>([])
const saving = ref('')

onMounted(async () => {
  const [p, cats] = await Promise.all([prof.execute(), catalogApi.categories()])
  categories.value = cats
  if (p) {
    skills.value = p.skills.map((s) => ({ ...s }))
    slots.value = p.availability.map((s) => ({ ...s }))
  }
})

const catName = (id: string) => categories.value.find((c) => c.id === id)?.name ?? ''
const available = computed(() => categories.value.filter((c) => !skills.value.some((s) => s.category_id === c.id)))
const newSkill = ref('')

function addSkill() {
  if (!newSkill.value) return
  skills.value.push({ category_id: newSkill.value, years_experience: 0 })
  newSkill.value = ''
}

async function save(kind: 'skills' | 'availability') {
  saving.value = kind
  try {
    if (kind === 'skills') await accountApi.setSkills(skills.value)
    else await accountApi.setAvailability(slots.value)
    toast.success(kind === 'skills' ? 'Funções salvas' : 'Disponibilidade salva')
  } catch (e) {
    const err = toApiError(e)
    toast.error('Não foi possível salvar', err.fields[0]?.message ?? err.message)
  } finally {
    saving.value = ''
  }
}

const exp = reactive({ title: '', company: '', description: '', start_date: '', end_date: '' })
const expErrors = ref<Record<string, string>>({})
async function addExperience() {
  expErrors.value = {}
  saving.value = 'exp'
  try {
    await accountApi.addExperience({ ...exp, end_date: exp.end_date || undefined })
    Object.assign(exp, { title: '', company: '', description: '', start_date: '', end_date: '' })
    await prof.execute()
    toast.success('Experiência adicionada')
  } catch (e) {
    const err = toApiError(e)
    expErrors.value = Object.fromEntries(err.fields.map((f) => [f.field, f.message]))
    if (!err.fields.length) toast.error('Não foi possível adicionar', err.message)
  } finally {
    saving.value = ''
  }
}

async function removeExperience(id: string) {
  if (!(await ask({ title: 'Remover experiência?', message: 'Ela deixa de aparecer no seu perfil para os contratantes.', confirmLabel: 'Remover', tone: 'danger' }))) return
  await accountApi.deleteExperience(id)
  await prof.execute()
}
</script>

<template>
  <div class="space-y-6">
    <SkeletonBlock v-if="!prof.data.value && !prof.error.value" class="h-72" />
    <BaseCard v-else-if="prof.error.value && !prof.data.value">
      <ErrorState :error="prof.error.value" :retrying="prof.loading.value" @retry="prof.execute()" />
    </BaseCard>
    <template v-else-if="prof.data.value">
      <BaseCard title="Funções" subtitle="As funções que você exerce e há quanto tempo">
        <ul class="space-y-2">
          <li v-for="(s, i) in skills" :key="s.category_id" class="flex items-center gap-3 rounded-lg bg-surface-2 px-3 py-2 text-sm">
            <span class="flex-1 font-medium">{{ catName(s.category_id) }}</span>
            <label class="flex items-center gap-2 text-muted">Anos
              <input v-model.number="s.years_experience" type="number" min="0" max="60" class="h-8 w-16 rounded-md border border-line bg-surface px-2 text-ink" /></label>
            <button type="button" class="text-muted hover:text-danger" :aria-label="`Remover ${catName(s.category_id)}`" @click="skills.splice(i, 1)"><Trash2 class="size-4" /></button>
          </li>
        </ul>
        <div class="mt-3 flex gap-2">
          <select v-model="newSkill" class="h-10 min-w-0 flex-1 rounded-lg border border-line bg-surface px-3 text-sm" aria-label="Adicionar função">
            <option value="">Adicionar função…</option>
            <option v-for="c in available" :key="c.id" :value="c.id">{{ c.name }}</option>
          </select>
          <BaseButton variant="secondary" :disabled="!newSkill" aria-label="Adicionar função" @click="addSkill"><Plus class="size-4" /><span class="hidden sm:inline">Adicionar</span></BaseButton>
        </div>
        <div class="mt-4 flex justify-end border-t border-line pt-4">
          <BaseButton class="w-full sm:w-auto" :loading="saving === 'skills'" @click="save('skills')">Salvar funções</BaseButton>
        </div>
      </BaseCard>

      <BaseCard title="Disponibilidade semanal" subtitle="Usada para filtrar vagas que cabem na sua rotina. Fim antes do início = vira a noite.">
        <p v-if="!slots.length" class="text-sm text-muted">Nenhum horário cadastrado.</p>
        <ul class="space-y-2">
          <li v-for="(s, i) in slots" :key="i" class="grid grid-cols-[1fr_auto_auto_auto] items-center gap-2 text-sm">
            <select v-model.number="s.weekday" class="h-9 rounded-lg border border-line bg-surface px-2" :aria-label="`Dia ${i + 1}`">
              <option v-for="(d, n) in WEEKDAYS" :key="d" :value="n">{{ d }}</option></select>
            <input v-model="s.start_time" type="time" class="h-9 rounded-lg border border-line bg-surface px-2" aria-label="Início" />
            <input v-model="s.end_time" type="time" class="h-9 rounded-lg border border-line bg-surface px-2" aria-label="Fim" />
            <button type="button" class="text-muted hover:text-danger" aria-label="Remover horário" @click="slots.splice(i, 1)"><Trash2 class="size-4" /></button>
            <p v-if="s.end_time && s.start_time && s.end_time <= s.start_time" class="col-span-4 -mt-1 text-xs text-muted">
              Termina no dia seguinte ({{ WEEKDAYS[(s.weekday + 1) % 7] }}) às {{ s.end_time }}.
            </p>
          </li>
        </ul>
        <BaseButton class="mt-3" variant="secondary" @click="slots.push({ weekday: 5, start_time: '18:00', end_time: '02:00' })"><Plus class="size-4" /> Adicionar horário</BaseButton>
        <div class="mt-4 flex justify-end border-t border-line pt-4">
          <BaseButton class="w-full sm:w-auto" :loading="saving === 'availability'" @click="save('availability')">Salvar disponibilidade</BaseButton>
        </div>
      </BaseCard>

      <BaseCard title="Experiências profissionais">
        <EmptyState v-if="!prof.data.value.experiences.length" title="Nenhuma experiência cadastrada" description="Experiências aumentam suas chances de aprovação." />
        <ul v-else class="mb-4 divide-y divide-line">
          <li v-for="e in prof.data.value.experiences" :key="e.id" class="flex items-start justify-between gap-3 py-3">
            <div>
              <p class="font-medium">{{ e.title }}<span v-if="e.company" class="font-normal text-muted"> · {{ e.company }}</span></p>
              <p class="text-xs text-muted">{{ fmtDate(e.start_date) }} – {{ e.end_date ? fmtDate(e.end_date) : 'atual' }}</p>
              <p v-if="e.description" class="mt-1 text-sm">{{ e.description }}</p>
            </div>
            <button type="button" class="text-muted hover:text-danger" aria-label="Remover experiência" @click="removeExperience(e.id)"><Trash2 class="size-4" /></button>
          </li>
        </ul>
        <form class="grid gap-3 border-t border-line pt-4 sm:grid-cols-2" @submit.prevent="addExperience">
          <FormField v-model="exp.title" label="Função" placeholder="Bartender" required :error="expErrors.title" />
          <FormField v-model="exp.company" label="Onde" placeholder="Nome do bar ou evento" />
          <FormField v-model="exp.start_date" type="date" label="Início" required :error="expErrors.start_date" />
          <FormField v-model="exp.end_date" type="date" label="Fim (vazio se atual)" :error="expErrors.end_date" />
          <FormField v-model="exp.description" as="textarea" :rows="2" class="sm:col-span-2" label="O que você fazia" />
          <div class="sm:col-span-2"><BaseButton type="submit" variant="secondary" :loading="saving === 'exp'"><Plus class="size-4" /> Adicionar experiência</BaseButton></div>
        </form>
      </BaseCard>
    </template>
  </div>
</template>
