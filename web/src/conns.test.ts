import { describe, expect, it } from 'vitest'
import { connsSummary, formatBytes, formatDuration, hostPort } from './conns'
import { DICTS } from './i18n'

const { en, ru } = DICTS

describe('formatBytes', () => {
  it('scales by 1024 with one decimal below 10', () => {
    expect(formatBytes(0, en)).toBe('0 B')
    expect(formatBytes(999, en)).toBe('999 B')
    expect(formatBytes(1536, en)).toBe('1.5 KB')
    expect(formatBytes(13898, en)).toBe('14 KB')
    expect(formatBytes(5 * 1024 * 1024 + 200 * 1024, en)).toBe('5.2 MB')
    expect(formatBytes(3 * 1024 ** 4, en)).toBe('3 TB')
  })
  it('uses Russian units and decimal comma', () => {
    expect(formatBytes(1536, ru)).toBe('1,5 КБ')
    expect(formatBytes(1023, ru)).toBe('1023 Б')
    expect(formatBytes(200 * 1024 * 1024, ru)).toBe('200 МБ')
  })
})

describe('formatDuration', () => {
  const now = Date.parse('2026-11-30T12:00:00Z')
  const ago = (s: number) => new Date(now - s * 1000).toISOString()
  it('picks the largest whole unit', () => {
    expect(formatDuration(ago(45), en, now)).toBe('45 sec')
    expect(formatDuration(ago(12 * 60 + 30), en, now)).toBe('12 min')
    expect(formatDuration(ago(3 * 3600 + 59), en, now)).toBe('3 hr')
    expect(formatDuration(ago(2 * 86400), en, now)).toBe('2 days')
    expect(formatDuration(ago(12 * 60), ru, now)).toBe('12 мин')
    expect(formatDuration(ago(3 * 3600), ru, now)).toBe('3 ч')
    expect(formatDuration('0001-01-01T00:00:00Z', en, now)).toBe('')
  })
})

describe('hostPort', () => {
  it('brackets IPv6', () => {
    expect(hostPort({ host: 'gitlab.example.com', port: '443' })).toBe('gitlab.example.com:443')
    expect(hostPort({ host: '2001:db8::1', port: '443' })).toBe('[2001:db8::1]:443')
    expect(hostPort({ host: '203.0.113.7', port: '' })).toBe('203.0.113.7')
  })
})

describe('connection counts', () => {
  const c = (count: number, unavailable = false) => ({ count, upload: 0, download: 0, groups: [], unavailable })
  it('reads naturally in both languages', () => {
    expect(connsSummary(c(0), en)).toBe('No connections')
    expect(connsSummary(c(1), en)).toBe('1 connection right now')
    expect(connsSummary(c(4), en)).toBe('4 connections right now')
    expect([0, 1, 2, 5, 11, 21, 22].map((n) => connsSummary(c(n), ru))).toEqual([
      'Нет соединений', 'Сейчас 1 соединение', 'Сейчас 2 соединения', 'Сейчас 5 соединений',
      'Сейчас 11 соединений', 'Сейчас 21 соединение', 'Сейчас 22 соединения',
    ])
    expect(connsSummary(c(3, true), ru)).toBe('Соединения: сейчас недоступно')
    expect(ru.conns.more(3)).toBe('и ещё 3 сайта')
  })
})
