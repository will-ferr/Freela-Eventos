// Formatação e rótulos do domínio (pt-BR, fuso local do navegador).

export type Tone = 'success' | 'danger' | 'info' | 'neutral'

const brl = new Intl.NumberFormat('pt-BR', { style: 'currency', currency: 'BRL' })
export const money = (cents: number) => brl.format((cents ?? 0) / 100)

const dayFmt = new Intl.DateTimeFormat('pt-BR', { weekday: 'short', day: '2-digit', month: '2-digit' })
const timeFmt = new Intl.DateTimeFormat('pt-BR', { hour: '2-digit', minute: '2-digit' })
const dateFmt = new Intl.DateTimeFormat('pt-BR', { dateStyle: 'medium' })
const dtFmt = new Intl.DateTimeFormat('pt-BR', { dateStyle: 'short', timeStyle: 'short' })

export const fmtDate = (iso?: string | null) => (iso ? dateFmt.format(new Date(iso)) : '—')
export const fmtDateTime = (iso?: string | null) => (iso ? dtFmt.format(new Date(iso)) : '—')
export const fmtTime = (iso?: string | null) => (iso ? timeFmt.format(new Date(iso)) : '—')

/** "sex., 05/12 · 22:00–04:00 (+1)" — indica quando o turno termina no dia seguinte. */
export function fmtShift(start: string, end: string): string {
  const s = new Date(start)
  const e = new Date(end)
  const nextDay = e.toDateString() !== s.toDateString() ? ' (+1)' : ''
  return `${dayFmt.format(s)} · ${timeFmt.format(s)}–${timeFmt.format(e)}${nextDay}`
}

export function hoursBetween(start: string, end: string): number {
  return Math.round(((new Date(end).getTime() - new Date(start).getTime()) / 3_600_000) * 10) / 10
}

export const PAY_TYPE: Record<string, string> = { hourly: 'por hora', daily: 'por diária', fixed: 'valor fechado' }
export const payLabel = (cents: number, type: string) => `${money(cents)} ${PAY_TYPE[type] ?? ''}`.trim()

const status = (label: string, tone: Tone) => ({ label, tone })

export const OPPORTUNITY_STATUS: Record<string, { label: string; tone: Tone }> = {
  open: status('Aberta', 'success'),
  under_review: status('Em análise', 'info'),
  filled: status('Preenchida', 'info'),
  in_progress: status('Em andamento', 'info'),
  completed: status('Finalizada', 'neutral'),
  cancelled: status('Cancelada', 'danger'),
}

export const EVENT_STATUS: Record<string, { label: string; tone: Tone }> = {
  scheduled: status('Agendado', 'info'),
  in_progress: status('Em andamento', 'success'),
  completed: status('Concluído', 'neutral'),
  cancelled: status('Cancelado', 'danger'),
}

export const APPLICATION_STATUS: Record<string, { label: string; tone: Tone }> = {
  pending: status('Em análise', 'info'),
  approved: status('Aprovada', 'success'),
  rejected: status('Não aprovada', 'danger'),
  withdrawn: status('Retirada', 'neutral'),
  cancelled: status('Cancelada', 'neutral'),
}

export const WORKER_STATUS: Record<string, { label: string; tone: Tone }> = {
  confirmed: status('Confirmado', 'success'),
  completed: status('Concluído', 'neutral'),
  no_show: status('Não compareceu', 'danger'),
  cancelled: status('Cancelado', 'danger'),
}

export const ATTENDANCE_STATUS: Record<string, { label: string; tone: Tone }> = {
  pending: status('Aguardando', 'neutral'),
  present: status('Presente', 'success'),
  late: status('Atrasado', 'info'),
  absent: status('Ausente', 'danger'),
}

export const PAYMENT_STATUS: Record<string, { label: string; tone: Tone }> = {
  pending: status('Pendente', 'info'),
  paid: status('Pago', 'success'),
  cancelled: status('Cancelado', 'neutral'),
}

export const PAYMENT_METHODS: Record<string, string> = { pix: 'Pix', cash: 'Dinheiro', bank_transfer: 'Transferência', other: 'Outro' }

export const WEEKDAYS = ['Domingo', 'Segunda', 'Terça', 'Quarta', 'Quinta', 'Sexta', 'Sábado']

export const ESTABLISHMENT_KINDS: Record<string, string> = {
  bar: 'Bar',
  pub: 'Pub',
  restaurant: 'Restaurante',
  nightclub: 'Casa noturna',
  venue: 'Espaço de eventos',
  festival: 'Festival',
  other: 'Outro',
}

export const UFS = 'AC AL AP AM BA CE DF ES GO MA MT MS MG PA PB PR PE PI RJ RN RS RO RR SC SP SE TO'.split(' ')

/** ISO → valor de <input type="datetime-local"> no fuso local. */
export function toLocalInput(iso?: string | null): string {
  if (!iso) return ''
  const d = new Date(iso)
  const pad = (n: number) => String(n).padStart(2, '0')
  return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}T${pad(d.getHours())}:${pad(d.getMinutes())}`
}

/** Valor de datetime-local → ISO (UTC). */
export function fromLocalInput(v: string): string {
  return v ? new Date(v).toISOString() : ''
}

export function reaisToCents(v: string | number): number {
  const n = typeof v === 'number' ? v : Number(String(v).replace(/\./g, '').replace(',', '.'))
  return Number.isFinite(n) ? Math.round(n * 100) : 0
}
