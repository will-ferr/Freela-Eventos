<script setup lang="ts">
import { onBeforeUnmount, ref } from 'vue'
import { useRouter } from 'vue-router'

/**
 * Barra fina no topo durante a troca de rota (as páginas são carregadas sob
 * demanda). Só aparece se a navegação passar de 150 ms — sem piscar à toa.
 */
const router = useRouter()
const visible = ref(false)
const width = ref(0)
let delay: ReturnType<typeof setTimeout> | undefined
let tick: ReturnType<typeof setInterval> | undefined

const stopBefore = router.beforeEach(() => {
  clearTimeout(delay)
  delay = setTimeout(() => {
    visible.value = true
    width.value = 15
    tick = setInterval(() => (width.value += (90 - width.value) * 0.1), 120)
  }, 150)
})

function finish() {
  clearTimeout(delay)
  clearInterval(tick)
  if (!visible.value) return
  width.value = 100
  setTimeout(() => {
    visible.value = false
    width.value = 0
  }, 250)
}
const stopAfter = router.afterEach(finish)
const stopError = router.onError(finish)

onBeforeUnmount(() => {
  stopBefore()
  stopAfter()
  stopError()
  clearTimeout(delay)
  clearInterval(tick)
})
</script>

<template>
  <div v-if="visible" class="pointer-events-none fixed inset-x-0 top-0 z-[60] h-0.5" role="progressbar" aria-label="Carregando página">
    <div class="h-full bg-brand shadow-[0_0_8px_var(--brand)] transition-[width] duration-200 ease-out" :style="{ width: `${width}%` }" />
  </div>
</template>
