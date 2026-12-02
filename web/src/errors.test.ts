import { describe, expect, it } from 'vitest'
import { friendlyError, friendlyWarning, sourceProblem } from './errors'
import { DICTS } from './i18n'

const en = DICTS.en

describe('friendlyError', () => {
  it('explains port problems', () => {
    expect(friendlyError('profile "b": ports: 1080 already used by profile "office"', en)).toBe('Port 1080 is already used by tunnel office. Pick a free port.')
    expect(friendlyError('profile "b": ports: 2000 outside 1080-1099', en)).toBe('Port 2000 is outside the allowed range 1080–1099.')
    expect(friendlyError('profile "b": ports: 2080 is the UI port', en)).toBe('Port 2080 is taken by this web page. Pick another port.')
    expect(friendlyError('profile "b": ports: 9090 is reserved for the internal clash_api', en)).toBe('Port 9090 is reserved by the proxy engine. Pick another port.')
  })
  it('explains node, name and IP problems', () => {
    expect(friendlyError('profile "office": nodes: node "kz" not found in source "s1"', en)).toBe('Server kz is no longer in its key. Pick another server.')
    expect(friendlyError('profile "office": nodes: mode node needs exactly 1 node, got 0', en)).toBe('Pick a server.')
    expect(friendlyError('profile "office": nodes: mode auto needs at least 1 node', en)).toBe('Tick at least one server.')
    expect(friendlyError('profile "OFFICE": name must match ^[a-z0-9][a-z0-9-]{0,30}$', en)).toMatch(/^Name can use lowercase letters/)
    expect(friendlyError('profile "office": duplicate name', en)).toBe('There is already a tunnel called office. Pick another name.')
    expect(friendlyError('profile "office": expected_ip: "1.2.3" is not an IP or CIDR', en)).toMatch(/“1\.2\.3” is not an IP address/)
  })
  it('explains key problems, including a failed first download', () => {
    expect(friendlyError('no links found', en)).toMatch(/^No links found\. Paste a vless:\/\//)
    expect(friendlyError('subscription yielded no nodes: fetch failed: HTTP 403', en))
      .toBe("Couldn't download the subscription (HTTP 403). Check the URL or try again later. Nothing was added.")
  })
  it('names unsupported formats', () => {
    expect(friendlyError('unsupported scheme "ssr"', en)).toMatch(/^Links starting with ssr:\/\/ are not supported\. porthole reads vless:\/\//)
    expect(friendlyError('amnezia vpn:// keys are not supported', en)).toMatch(/^Amnezia keys \(vpn:\/\/\) are not supported/)
    expect(friendlyError('wireguard config: AmneziaWG is not supported', en)).toMatch(/^This is an AmneziaWG config/)
    expect(friendlyError('not a proxy link: missing scheme', en)).toMatch(/^No links found\./)
  })
  it('explains a dead backend', () => {
    expect(friendlyError('Failed to fetch', en)).toMatch(/^porthole is not responding/)
  })
  it('passes unknown messages through', () => {
    expect(friendlyError('vless: bad uuid', en)).toBe('vless: bad uuid')
  })
})

describe('sourceProblem', () => {
  it('explains download failures as errors', () => {
    expect(sourceProblem('fetch failed: HTTP 403', en)).toEqual({ severity: 'error', text: "Couldn't download the subscription (HTTP 403). Check the URL or try again later." })
    expect(sourceProblem('fetch failed: timeout', en).text).toMatch(/didn't answer in time/)
    expect(sourceProblem('fetch failed: cancelled or timed out', en).text).toMatch(/didn't answer in time/)
    expect(sourceProblem('fetch failed', en).severity).toBe('error')
  })
  it('treats skipped links as a note', () => {
    expect(sourceProblem('1 link skipped', en)).toEqual({ severity: 'note', text: "1 link in the subscription couldn't be read and was skipped." })
    expect(sourceProblem('3 links skipped', en).severity).toBe('note')
  })
  it('passes unknown messages through as errors', () => {
    expect(sourceProblem('weird', en)).toEqual({ severity: 'error', text: 'weird' })
  })
})

describe('friendlyWarning', () => {
  it('explains missing nodes and unusable ports', () => {
    expect(friendlyWarning('node "kz" missing from source "sub.example.com"', en)).toBe('Server kz is gone from key sub.example.com; its last known settings are used. Pick another server in Edit.')
    expect(friendlyWarning('node "kz" missing from source "s" and not cached; skipped', en)).toMatch(/is skipped/)
    expect(friendlyWarning('port 1080 is outside the published range 1180-1199', en)).toBe("Port 1080 is outside the published range 1180–1199, so apps can't reach it. Change it in Edit.")
    expect(friendlyWarning('something new', en)).toBe('something new')
  })
})
