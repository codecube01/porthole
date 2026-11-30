import { describe, expect, it } from 'vitest'
import { kindName, protocolName, statusLabel, statusSummary, statusTone } from './status'
import { DICTS } from './i18n'

const en = DICTS.en
import type { Status } from './types'

const now = Date.parse('2026-11-27T12:00:00Z')
const st = (over: Partial<Status>): Status => ({
  state: 'ok', ip: '', latency_ms: 0, error: '', hint: '', current_node: '',
  checked_at: new Date(now - 20_000).toISOString(), ...over,
})

describe('statusTone', () => {
  it('maps states to navigation-light colors', () => {
    expect(statusTone('ok')).toBe('ok')
    expect(statusTone('wrong_ip')).toBe('bad')
    expect(statusTone('down')).toBe('bad')
    expect(statusTone('core_down')).toBe('bad')
    expect(statusTone('')).toBe('unknown')
    expect(statusTone('unknown')).toBe('unknown')
    expect(statusTone('no_profiles')).toBe('unknown')
  })
})

describe('statusLabel / statusSummary', () => {
  it('labels each state', () => {
    expect(statusLabel('ok', en)).toBe('Healthy')
    expect(statusLabel('wrong_ip', en)).toBe('Wrong exit IP')
    expect(statusLabel('core_down', en)).toBe('Proxy engine stopped')
    expect(statusLabel('', en)).toBe('Not checked yet')
  })
  it('joins label, latency and check time', () => {
    expect(statusSummary(st({ latency_ms: 84 }), en, now)).toBe('Healthy, 84 ms, checked just now')
    expect(statusSummary(st({ state: 'down', latency_ms: 0, checked_at: new Date(now - 180_000).toISOString() }), en, now))
      .toBe('No connection, checked 3 minutes ago')
  })
  it('has no latency for down states and nothing but the label without a time', () => {
    expect(statusSummary(st({ state: 'core_down', latency_ms: 5, checked_at: '0001-01-01T00:00:00Z' }), en, now)).toBe('Proxy engine stopped')
  })
  it('says not checked yet before the first check', () => {
    expect(statusSummary(st({ state: '', checked_at: '0001-01-01T00:00:00Z' }), en, now)).toBe('Not checked yet')
  })
})

describe('protocolName / kindName', () => {
  it('uses display names and passes unknown values through', () => {
    expect(protocolName('vless')).toBe('VLESS')
    expect(protocolName('hysteria2')).toBe('Hysteria2')
    expect(protocolName('wireguard')).toBe('WireGuard')
    expect(protocolName('naive')).toBe('naive')
    expect(kindName('subscription', en)).toBe('Subscription')
    expect(kindName('wireguard', en)).toBe('WireGuard config')
    expect(kindName('x', en)).toBe('x')
  })
})
