import { reactive } from 'vue'

/**
 * Confirmações no padrão visual do app (no lugar de `window.confirm/prompt`,
 * que destoam, não seguem o tema e são bloqueantes). Uso:
 *
 *   const { ask } = useConfirm()
 *   if (!(await ask({ title: 'Remover?', confirmLabel: 'Remover', tone: 'danger' }))) return
 *
 * Com `input`, devolve o texto digitado (ou null se cancelar).
 */
export interface ConfirmOptions {
  title: string
  message?: string
  confirmLabel?: string
  cancelLabel?: string
  tone?: 'danger' | 'primary'
  input?: { label: string; placeholder?: string; required?: boolean }
}

interface Pending extends ConfirmOptions {
  resolve: (value: string | null) => void
}

export const confirmState = reactive<{ current: Pending | null }>({ current: null })

function open(opts: ConfirmOptions): Promise<string | null> {
  confirmState.current?.resolve(null) // só uma confirmação por vez
  return new Promise((resolve) => {
    confirmState.current = { ...opts, resolve }
  })
}

export function settleConfirm(value: string | null) {
  const c = confirmState.current
  confirmState.current = null
  c?.resolve(value)
}

export function useConfirm() {
  return {
    /** true se confirmou. */
    ask: async (opts: Omit<ConfirmOptions, 'input'>) => (await open(opts)) !== null,
    /** Texto digitado, ou null se cancelou. */
    askText: (opts: ConfirmOptions & { input: NonNullable<ConfirmOptions['input']> }) => open(opts),
  }
}
