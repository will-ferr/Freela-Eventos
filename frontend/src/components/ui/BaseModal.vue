<script setup lang="ts">
import { nextTick, onBeforeUnmount, ref, useId, watch } from 'vue'
import { X } from 'lucide-vue-next'

/**
 * Diálogo acessível.
 * - Celular: tela cheia, cabeçalho fixo e barra de ações fixa no rodapé (o botão
 *   principal fica sempre ao alcance do polegar, mesmo em formulários longos).
 *   `compact` mantém um cartão inferior para confirmações curtas.
 * - Desktop: cartão centralizado.
 * - Foco: vai para o primeiro campo, fica preso no diálogo (Tab/Shift+Tab) e volta
 *   para o elemento que abriu ao fechar. A página de fundo não rola.
 */
const props = withDefaults(defineProps<{ open: boolean; title: string; size?: 'md' | 'lg'; compact?: boolean; description?: string }>(), {
  size: 'md',
  compact: false,
  description: '',
})
const emit = defineEmits<{ close: [] }>()
const panel = ref<HTMLElement | null>(null)
const titleId = useId()
let opener: HTMLElement | null = null

const FOCUSABLE = 'a[href], button:not([disabled]), input:not([disabled]), select:not([disabled]), textarea:not([disabled]), [tabindex]:not([tabindex="-1"])'

function onKey(e: KeyboardEvent) {
  if (!props.open || !panel.value) return
  if (e.key === 'Escape') {
    e.stopPropagation()
    emit('close')
    return
  }
  if (e.key !== 'Tab') return
  const items = [...panel.value.querySelectorAll<HTMLElement>(FOCUSABLE)].filter((el) => el.offsetParent !== null)
  if (!items.length) return
  const first = items[0]!
  const last = items[items.length - 1]!
  if (e.shiftKey && document.activeElement === first) {
    e.preventDefault()
    last.focus()
  } else if (!e.shiftKey && document.activeElement === last) {
    e.preventDefault()
    first.focus()
  }
}

function lock(on: boolean) {
  document.documentElement.style.overflow = on ? 'hidden' : ''
}

watch(
  () => props.open,
  async (open) => {
    if (open) {
      opener = document.activeElement as HTMLElement | null
      lock(true)
      document.addEventListener('keydown', onKey)
      await nextTick()
      const field = panel.value?.querySelector<HTMLElement>('input:not([type=hidden]), textarea, select')
      ;(field ?? panel.value?.querySelector<HTMLElement>(FOCUSABLE) ?? panel.value)?.focus()
    } else {
      lock(false)
      document.removeEventListener('keydown', onKey)
      opener?.focus?.()
      opener = null
    }
  },
  { immediate: true },
)
onBeforeUnmount(() => {
  if (props.open) lock(false)
  document.removeEventListener('keydown', onKey)
})
</script>

<template>
  <Teleport to="body">
    <Transition
      enter-from-class="opacity-0 [&>[role=dialog]]:translate-y-4"
      enter-active-class="transition duration-200 [&>[role=dialog]]:transition-transform [&>[role=dialog]]:duration-200"
      leave-to-class="opacity-0"
      leave-active-class="transition-opacity duration-100"
    >
      <div v-if="open" class="fixed inset-0 z-50 flex items-end justify-center sm:items-center sm:p-4">
        <div class="absolute inset-0 bg-black/50 backdrop-blur-[1px]" aria-hidden="true" @click="emit('close')" />
        <div
          ref="panel"
          role="dialog"
          aria-modal="true"
          :aria-labelledby="titleId"
          tabindex="-1"
          class="relative flex w-full flex-col border-line bg-surface shadow-xl outline-none sm:max-h-[90dvh] sm:rounded-2xl sm:border"
          :class="[
            compact ? 'max-h-[92dvh] rounded-t-2xl border-t' : 'h-dvh sm:h-auto',
            size === 'lg' ? 'sm:max-w-3xl' : 'sm:max-w-lg',
          ]"
        >
          <header class="flex shrink-0 items-start justify-between gap-3 border-b border-line px-5 py-4">
            <div class="min-w-0">
              <h2 :id="titleId" class="text-base font-semibold">{{ title }}</h2>
              <p v-if="description" class="mt-0.5 text-sm text-muted">{{ description }}</p>
            </div>
            <button
              type="button"
              class="-mr-1.5 rounded-lg p-1.5 text-muted hover:bg-surface-2 hover:text-ink"
              aria-label="Fechar"
              @click="emit('close')"
            >
              <X class="size-5" />
            </button>
          </header>
          <div class="min-h-0 flex-1 overflow-y-auto overscroll-contain p-5">
            <slot />
          </div>
          <footer
            v-if="$slots.footer"
            class="flex shrink-0 flex-col-reverse gap-2 border-t border-line bg-surface px-5 pt-3 pb-[max(0.75rem,env(safe-area-inset-bottom))] sm:flex-row sm:justify-end sm:pb-3 [&>*]:w-full sm:[&>*]:w-auto"
          >
            <slot name="footer" />
          </footer>
        </div>
      </div>
    </Transition>
  </Teleport>
</template>
