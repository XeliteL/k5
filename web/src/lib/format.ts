export function formatDuration(totalSec: number): string {
  const s = Math.max(0, Math.floor(totalSec))
  const h = Math.floor(s / 3600)
  const m = Math.floor((s % 3600) / 60)
  const sec = String(s % 60).padStart(2, '0')
  return h > 0 ? `${h}:${String(m).padStart(2, '0')}:${sec}` : `${m}:${sec}`
}

const plural = new Intl.PluralRules('ru')

function pluralize(n: number, one: string, few: string, many: string): string {
  const rule = plural.select(n)
  return rule === 'one' ? one : rule === 'few' ? few : many
}

const compact = new Intl.NumberFormat('ru', { notation: 'compact', maximumFractionDigits: 1 })

export function formatViews(n: number): string {
  return `${compact.format(n)} ${pluralize(n, 'просмотр', 'просмотра', 'просмотров')}`
}

const relative = new Intl.RelativeTimeFormat('ru', { numeric: 'auto' })
const units: [Intl.RelativeTimeFormatUnit, number][] = [
  ['year', 365 * 24 * 3600],
  ['month', 30 * 24 * 3600],
  ['week', 7 * 24 * 3600],
  ['day', 24 * 3600],
  ['hour', 3600],
  ['minute', 60],
]

export function formatRelative(iso: string): string {
  const diffSec = (new Date(iso).getTime() - Date.now()) / 1000
  for (const [unit, size] of units) {
    if (Math.abs(diffSec) >= size) return relative.format(Math.round(diffSec / size), unit)
  }
  return 'только что'
}

export function formatBytes(bytes: number): string {
  if (bytes < 1024 * 1024) return `${(bytes / 1024).toFixed(0)} КБ`
  if (bytes < 1024 ** 3) return `${(bytes / 1024 ** 2).toFixed(1)} МБ`
  return `${(bytes / 1024 ** 3).toFixed(2)} ГБ`
}

export function errorMessage(err: unknown): string {
  return err instanceof Error ? err.message : 'Неизвестная ошибка'
}
