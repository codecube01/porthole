import { describe, expect, it } from 'vitest'
import { appsEnd, bindingsFor, BY_SITES, isStale, unlinkedBindings, unlinkedReason } from './browsers'
import { DICTS } from './i18n'

const en = DICTS.en
const ru = DICTS.ru

const now = Date.parse('2026-11-30T12:00:00Z')
const ago = (sec: number) => new Date(now - sec * 1000).toISOString()
const b = (label: string, profile: string, seenSec: number) => ({ label, profile, seen_at: ago(seenSec) })

const list = [
  b('personal', 'office', 60),
  b('work', 'office', 25 * 3600),       // silent for a day
  b('qa', 'client-b', 120),
  b('old', 'gone', 300),            // profile deleted
  b('plain', '', 30),               // Direct
]

describe('isStale', () => {
  it('is true after a day of silence or without a time', () => {
    expect(isStale(b('x', 'office', 23 * 3600), now)).toBe(false)
    expect(isStale(b('x', 'office', 25 * 3600), now)).toBe(true)
    expect(isStale({ label: 'x', profile: 'office', seen_at: '0001-01-01T00:00:00Z' }, now)).toBe(true)
    expect(isStale({ label: 'x', profile: 'office', seen_at: '' }, now)).toBe(true)
  })
})

describe('bindingsFor / unlinkedBindings', () => {
  it('groups live bindings per profile', () => {
    expect(bindingsFor('office', list, now).map((x) => x.label)).toEqual(['personal'])
    expect(bindingsFor('client-b', list, now).map((x) => x.label)).toEqual(['qa'])
    expect(bindingsFor('nobody', list, now)).toEqual([])
  })
  it('collects stale, Direct and dangling bindings', () => {
    expect(unlinkedBindings(list, ['office', 'client-b'], now).map((x) => x.label)).toEqual(['work', 'old', 'plain'])
  })
  it('explains why each one is unlinked', () => {
    const names = ['office', 'client-b']
    expect(unlinkedReason(list[4], names, en, now)).toBe('Set to Direct in the extension, last seen just now')
    expect(unlinkedReason(list[3], names, en, now)).toBe('Picked gone, which no longer exists, last seen 5 minutes ago')
    expect(unlinkedReason(list[1], names, en, now)).toMatch(/^Picked office, but the extension hasn't checked in for over a day \(last seen 1 day ago\)$/)
  })
})

describe('appsEnd', () => {
  it('names the Chrome profiles or falls back to your apps', () => {
    expect(appsEnd([], en, now)).toEqual({ label: 'your apps', title: '' })
    expect(appsEnd([list[0], list[2]], en, now)).toEqual({ label: 'Chrome: personal, qa', title: 'personal, seen 1 minute ago\nqa, seen 2 minutes ago' })
  })
})

describe('By Sites bindings', () => {
  it('are not unlinked: they follow the Sites tab', () => {
    const l = [{ label: 'Work', profile: BY_SITES, seen_at: new Date(now - 60_000).toISOString() }]
    expect(unlinkedBindings(l, ['office'], now)).toEqual([])
  })
})

describe('appsEnd with sites', () => {
  it('adds the number of sites bound to the tunnel', () => {
    expect(appsEnd([], en, now, 2)).toEqual({ label: 'Sites: 2', title: '' })
    expect(appsEnd([list[0]], en, now, 1).label).toBe('Chrome: personal · Sites: 1')
    expect(appsEnd([], ru, now, 3).label).toBe('Сайты: 3')
  })
})
