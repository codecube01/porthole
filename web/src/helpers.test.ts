import { describe, expect, it } from 'vitest'
import { isPinned, isSubscription, relativeTime, resolveRef } from './helpers'
import { DICTS } from './i18n'

const en = DICTS.en
import type { Source } from './types'

describe('isSubscription', () => {
  it('detects a single http(s) URL', () => {
    expect(isSubscription(' https://example.com/sub ')).toBe(true)
    expect(isSubscription('HTTP://example.com/sub')).toBe(true)
  })
  it('rejects links, configs and multi-line text', () => {
    expect(isSubscription('vless://11111111-2222-3333-4444-555555555555@example.com:443')).toBe(false)
    expect(isSubscription('[Interface]\nPrivateKey = x')).toBe(false)
    expect(isSubscription('https://example.com/a\nvless://x')).toBe(false)
    expect(isSubscription('')).toBe(false)
  })
})

describe('relativeTime', () => {
  const now = Date.parse('2026-11-27T12:00:00Z')
  const ago = (sec: number) => new Date(now - sec * 1000).toISOString()
  it('formats units', () => {
    expect(relativeTime(ago(5), en, now)).toBe('just now')
    expect(relativeTime(ago(120), en, now)).toBe('2 minutes ago')
    expect(relativeTime(ago(3 * 3600), en, now)).toBe('3 hours ago')
    expect(relativeTime(ago(5 * 86400), en, now)).toBe('5 days ago')
  })
  it('speaks Russian with the ru dictionary', () => {
    const ru = DICTS.ru
    expect(relativeTime(ago(5), ru, now)).toBe('только что')
    expect(relativeTime(ago(120), ru, now)).toBe('2 минуты назад')
    expect(relativeTime(ago(5 * 60), ru, now)).toBe('5 минут назад')
    expect(relativeTime(ago(3600), ru, now)).toBe('1 час назад')
    expect(relativeTime(ago(21 * 86400), ru, now)).toBe('21 день назад')
  })
  it('is empty for zero or invalid times', () => {
    expect(relativeTime('0001-01-01T00:00:00Z', en, now)).toBe('')
    expect(relativeTime('', en, now)).toBe('')
    expect(relativeTime('nope', en, now)).toBe('')
  })
})

describe('isPinned', () => {
  it('is true near the bottom only', () => {
    expect(isPinned({ scrollTop: 900, clientHeight: 100, scrollHeight: 1000 })).toBe(true)
    expect(isPinned({ scrollTop: 500, clientHeight: 100, scrollHeight: 1000 })).toBe(false)
  })
})

describe('resolveRef', () => {
  const n = (name: string, server: string, port: number) => ({ name, protocol: 'vless', server, port })
  const src: Source = { id: 's', kind: 'subscription', name: '', masked: '', refresh_hours: 12, updated_at: '', last_error: '',
    nodes: [n('kz', 'new.example.com', 443), n('dup', 'a.example.com', 1), n('dup', 'b.example.com', 2), n('', 'c.example.com', 3)] }
  it('matches by name even when the server changed', () => {
    expect(resolveRef({ source_id: 's', name: 'kz', server: 'old.example.com', port: 8443 }, [src])).toEqual(src.nodes[0])
  })
  it('disambiguates duplicate names by address', () => {
    expect(resolveRef({ source_id: 's', name: 'dup', server: 'b.example.com', port: 2 }, [src])).toEqual(src.nodes[2])
    expect(resolveRef({ source_id: 's', name: 'dup', server: 'x.example.com', port: 9 }, [src])).toBeNull()
  })
  it('matches nameless refs by address and rejects unknown ones', () => {
    expect(resolveRef({ source_id: 's', name: '', server: 'c.example.com', port: 3 }, [src])).toEqual(src.nodes[3])
    expect(resolveRef({ source_id: 's', name: 'gone', server: '', port: 0 }, [src])).toBeNull()
    expect(resolveRef({ source_id: 'other', name: 'kz', server: '', port: 0 }, [src])).toBeNull()
  })
})
