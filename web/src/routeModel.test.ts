import { describe, expect, it } from 'vitest'
import { buildRoute } from './routeModel'
import { DICTS } from './i18n'

const en = DICTS.en
import type { Profile, Source, Status } from './types'

const status = (over: Partial<Status> = {}): Status => ({
  state: 'ok', ip: '203.0.113.7', latency_ms: 84, error: '', hint: '', current_node: '', checked_at: '2026-11-27T12:00:00Z', ...over,
})
const profile = (over: Partial<Profile> = {}): Profile => ({
  name: 'office', ports: [1080, 1081], mode: 'node', expected_ip: [], no_proxy: [], launch: {}, warnings: [],
  nodes: [{ source_id: 's', name: 'kz-reality', server: 'kz.example.com', port: 443 }], status: status(), ...over,
})
const sources: Source[] = [{
  id: 's', kind: 'subscription', name: 'sub', masked: '', refresh_hours: 12, updated_at: '', last_error: '',
  nodes: [
    { name: 'kz-reality', protocol: 'vless', server: 'kz.example.com', port: 443 },
    { name: 'de-hy', protocol: 'hysteria2', server: 'de.example.com', port: 443 },
  ],
}]

describe('buildRoute', () => {
  it('draws a healthy node-mode profile', () => {
    const r = buildRoute(profile(), sources, en)
    expect(r.ports).toEqual([':1080', ':1081'])
    expect(r.hop).toEqual({ label: 'kz-reality', protocol: 'VLESS', auto: '' })
    expect(r.tone).toBe('ok')
    expect(r.broken).toBe(false)
    expect(r.exit).toBe('203.0.113.7')
    expect(r.exitIsIp).toBe(true)
    expect(r.exitNote).toBe('')
    expect(r.suggestExpected).toBe(true)
    expect(r.wrongIp).toBe('')
  })
  it('says the IP matches when an expected IP is set', () => {
    const r = buildRoute(profile({ expected_ip: ['203.0.113.0/24'] }), sources, en)
    expect(r.exitNote).toBe('Matches expected IP')
    expect(r.suggestExpected).toBe(false)
  })
  it('shows the picked node and the pool size in auto mode', () => {
    const p = profile({ mode: 'auto', status: status({ current_node: 'de-hy' }), nodes: [
      { source_id: 's', name: 'kz-reality', server: '', port: 0 }, { source_id: 's', name: 'de-hy', server: '', port: 0 }] })
    expect(buildRoute(p, sources, en).hop).toEqual({ label: 'de-hy', protocol: 'Hysteria2', auto: 'auto: picks the fastest of 2' })
    expect(buildRoute({ ...p, status: status({ current_node: '' }) }, sources, en).hop.label).toBe('Auto')
  })
  it('falls back to the stored ref when sources are not loaded or the node is gone', () => {
    expect(buildRoute(profile(), null, en).hop).toEqual({ label: 'kz-reality', protocol: '', auto: '' })
    const nameless = profile({ nodes: [{ source_id: 'x', name: '', server: 'gone.example.com', port: 8443 }] })
    expect(buildRoute(nameless, sources, en).hop.label).toBe('gone.example.com:8443')
  })
  it('turns red and explains a wrong exit IP', () => {
    const r = buildRoute(profile({ expected_ip: ['198.51.100.1'], status: status({ state: 'wrong_ip' }) }), sources, en)
    expect(r.tone).toBe('bad')
    expect(r.broken).toBe(false)
    expect(r.exitNote).toBe('Not the expected exit')
    expect(r.suggestExpected).toBe(false)
    expect(r.wrongIp).toMatch(/^Not the expected exit \(expected 198\.51\.100\.1\)\. This server exits from another address/)
  })
  it('breaks the line when down or when the engine is stopped', () => {
    const down = buildRoute(profile({ status: status({ state: 'down', ip: '', latency_ms: 0, error: 'EOF' }) }), sources, en)
    expect(down).toMatchObject({ tone: 'bad', broken: true, exit: 'No exit', exitIsIp: false, exitNote: '', suggestExpected: false })
    const core = buildRoute(profile({ status: status({ state: 'core_down', ip: '' }) }), sources, en)
    expect(core).toMatchObject({ broken: true, exit: 'Engine stopped' })
  })
  it('is grey before the first check', () => {
    const r = buildRoute(profile({ status: status({ state: '', ip: '', checked_at: '0001-01-01T00:00:00Z' }) }), sources, en)
    expect(r).toMatchObject({ tone: 'unknown', broken: false, exit: 'Not checked yet', exitIsIp: false })
  })
})
