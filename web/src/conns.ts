import type { Dict } from './i18n'
import type { ConnHost, ProfileConns } from './types'

const nf = new Map<string, Intl.NumberFormat>()
function cached(key: string, make: () => Intl.NumberFormat): Intl.NumberFormat {
  let f = nf.get(key)
  if (!f) nf.set(key, (f = make()))
  return f
}

/** "0 B", "1.5 KB", "12 MB" (1024-based), with the locale's decimal mark and units. */
export function formatBytes(n: number, t: Dict): string {
  const units = t.conns.units
  let v = Math.max(0, n)
  let i = 0
  while (v >= 1024 && i < units.length - 1) {
    v /= 1024
    i++
  }
  const digits = i > 0 && v < 10 ? 1 : 0
  return `${cached(`${t.locale}:${digits}`, () => new Intl.NumberFormat(t.locale, { maximumFractionDigits: digits, useGrouping: false })).format(v)} ${units[i]}`
}

/** How long ago `iso` was, as a short duration: "45 sec", "12 min", "3 hr", "2 days". Empty when unknown. */
export function formatDuration(iso: string, t: Dict, now: number = Date.now()): string {
  const at = Date.parse(iso)
  if (!iso || Number.isNaN(at) || at <= 0 || iso.startsWith('0001-')) return ''
  const s = Math.max(0, Math.round((now - at) / 1000))
  const [unit, value]: [string, number] =
    s < 60 ? ['second', s] : s < 3600 ? ['minute', Math.floor(s / 60)] : s < 86400 ? ['hour', Math.floor(s / 3600)] : ['day', Math.floor(s / 86400)]
  return cached(`${t.locale}:${unit}`, () => new Intl.NumberFormat(t.locale, { style: 'unit', unit, unitDisplay: 'short' })).format(value)
}

/** host:port, with IPv6 addresses in brackets. */
export function hostPort(h: Pick<ConnHost, 'host' | 'port'>): string {
  const host = h.host.includes(':') ? `[${h.host}]` : h.host
  return h.port ? `${host}:${h.port}` : host
}

/** The one-line summary under a profile's status. */
export function connsSummary(c: ProfileConns, t: Dict): string {
  return c.unavailable ? t.conns.unavailableShort : t.conns.count(c.count)
}
