import { relativeTime } from './helpers'
import type { Dict } from './i18n'
import type { HealthState, Status } from './types'

/** The three navigation-light colors a status can take. */
export type Tone = 'ok' | 'bad' | 'unknown'

export function statusTone(state: HealthState | string): Tone {
  switch (state) {
    case 'ok':
      return 'ok'
    case 'wrong_ip':
    case 'down':
    case 'core_down':
      return 'bad'
    default:
      return 'unknown'
  }
}

/** Short state name for screen readers and the status line. */
export function statusLabel(state: HealthState | string, t: Dict): string {
  switch (state) {
    case 'ok':
    case 'wrong_ip':
    case 'down':
    case 'core_down':
      return t.status[state]
    default:
      return t.status.notChecked
  }
}

/** "Healthy, 84 ms, checked 20 s ago"; "Not checked yet" before the first check. */
export function statusSummary(s: Status, t: Dict, now: number = Date.now()): string {
  if (statusTone(s.state) === 'unknown') return t.status.notChecked
  const parts = [statusLabel(s.state, t)]
  if ((s.state === 'ok' || s.state === 'wrong_ip') && s.latency_ms > 0) parts.push(t.status.ms(s.latency_ms))
  const ago = relativeTime(s.checked_at, t, now)
  if (ago) parts.push(t.status.checked(ago))
  return parts.join(', ')
}

const PROTOCOLS: Record<string, string> = {
  vless: 'VLESS',
  vmess: 'VMess',
  trojan: 'Trojan',
  shadowsocks: 'Shadowsocks',
  hysteria2: 'Hysteria2',
  tuic: 'TUIC',
  wireguard: 'WireGuard',
}

/** Display name of a protocol as the server reports it ("vless" → "VLESS"). Never translated. */
export function protocolName(p: string): string {
  return PROTOCOLS[p.toLowerCase()] ?? p
}

/** Display name of a source kind. */
export function kindName(k: string, t: Dict): string {
  return t.keys.kind[k] ?? k
}
