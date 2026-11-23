<script setup lang="ts">
import { onMounted, reactive, ref } from 'vue'
import PaginationBar from '@/components/common/PaginationBar.vue'
import ReasonDialog from '@/components/common/ReasonDialog.vue'
import BaseButton from '@/components/ui/BaseButton.vue'
import BaseCard from '@/components/ui/BaseCard.vue'
import ErrorState from '@/components/ui/ErrorState.vue'
import SkeletonBlock from '@/components/ui/SkeletonBlock.vue'
import StatusBadge from '@/components/ui/StatusBadge.vue'
import { useAsync } from '@/composables/useAsync'
import { platformApi } from '@/services/api'
import { useToastStore } from '@/stores/toast'
import type { User } from '@/types/domain'
import { toApiError } from '@/utils/apiError'
import { fmtDate, fmtDateTime } from '@/utils/labels'

const ROLES: Record<string, string> = { admin: 'Admin', contractor: 'Contratante', freelancer: 'Freelancer' }
const toast = useToastStore()
const filter = reactive({ q: '', role: '', status: '' })
const offset = ref(0)
const list = useAsync(() => platformApi.users({ ...filter, offset: offset.value, limit: 20 }), { keepDataOnError: true })
onMounted(() => list.execute())

let timer: ReturnType<typeof setTimeout> | undefined
function search() {
  clearTimeout(timer)
  timer = setTimeout(() => { offset.value = 0; list.execute() }, 300)
}

const target = ref<User | null>(null)
const busy = ref(false)
async function setStatus(u: User, status: 'active' | 'suspended', reason: string) {
  busy.value = true
  try {
    await platformApi.setUserStatus(u.id, status, reason)
    toast.success(status === 'suspended' ? 'Conta suspensa' : 'Conta reativada')
    target.value = null
    await list.execute()
  } catch (e) {
    toast.error('Não foi possível alterar', toApiError(e).message)
  } finally {
    busy.value = false
  }
}
const cls = 'h-10 rounded-lg border border-line bg-surface px-3 text-sm'
</script>

<template>
  <div class="space-y-4">
    <div class="flex flex-wrap gap-3">
      <input v-model="filter.q" type="search" placeholder="Buscar nome ou e-mail" :class="[cls, 'min-w-0 flex-1']" aria-label="Buscar" @input="search" />
      <select v-model="filter.role" :class="cls" aria-label="Perfil" @change="search"><option value="">Todos os perfis</option>
        <option v-for="(l, k) in ROLES" :key="k" :value="k">{{ l }}</option></select>
      <select v-model="filter.status" :class="cls" aria-label="Situação" @change="search"><option value="">Todas</option>
        <option value="active">Ativos</option><option value="suspended">Suspensos</option></select>
    </div>
    <SkeletonBlock v-if="!list.data.value && !list.error.value" class="h-60" />
    <BaseCard v-else-if="list.error.value && !list.data.value"><ErrorState :error="list.error.value" @retry="list.execute()" /></BaseCard>
    <BaseCard v-else-if="list.data.value">
      <p v-if="!list.data.value.items.length" class="text-sm text-muted">Nenhum usuário encontrado.</p>
      <div v-else class="-mx-5 overflow-x-auto">
        <table class="w-full min-w-[680px] text-sm">
          <thead class="text-left text-xs text-muted"><tr><th class="px-5 py-2 font-medium">Usuário</th><th class="py-2 font-medium">Perfil</th>
            <th class="py-2 font-medium">Situação</th><th class="py-2 font-medium">Último acesso</th><th class="py-2 font-medium">Desde</th><th /></tr></thead>
          <tbody class="divide-y divide-line">
            <tr v-for="u in list.data.value.items" :key="u.id">
              <td class="px-5 py-2.5"><p class="font-medium">{{ u.name }}</p><p class="text-xs text-muted">{{ u.email }}</p></td>
              <td class="py-2.5">{{ ROLES[u.role] }}</td>
              <td class="py-2.5"><StatusBadge :tone="u.status === 'active' ? 'success' : 'danger'" :label="u.status === 'active' ? 'Ativo' : 'Suspenso'" /></td>
              <td class="py-2.5 text-muted">{{ fmtDateTime(u.last_login_at) }}</td>
              <td class="py-2.5 text-muted">{{ fmtDate(u.created_at) }}</td>
              <td class="py-2.5 pr-5 text-right">
                <template v-if="u.role !== 'admin'">
                  <BaseButton v-if="u.status === 'active'" size="sm" variant="ghost" @click="target = u">Suspender</BaseButton>
                  <BaseButton v-else size="sm" variant="secondary" :disabled="busy" @click="setStatus(u, 'active', 'Reativação pelo administrador')">Reativar</BaseButton>
                </template>
              </td>
            </tr>
          </tbody>
        </table>
      </div>
      <div class="mt-4"><PaginationBar
:total="list.data.value.total" :limit="list.data.value.limit" :offset="list.data.value.offset"
        @change="(o) => { offset = o; list.execute() }" /></div>
    </BaseCard>

    <ReasonDialog
:open="!!target" :title="`Suspender ${target?.name ?? ''}`" confirm-label="Suspender"
      description="A pessoa perde o acesso imediatamente (todas as sessões são encerradas). O motivo fica registrado na auditoria."
      :loading="busy" @close="target = null" @confirm="(r) => target && setStatus(target, 'suspended', r)" />
  </div>
</template>
