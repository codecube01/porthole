import { describe, expect, it } from 'vitest'
import { friendlyError, sourceProblem } from './errors'
import { DICTS, detectLang, ruPlural } from './i18n'
import { statusSummary } from './status'

/** Dotted paths of every leaf, with the kind of value it holds. */
function shape(o: unknown, prefix = ''): string[] {
  if (o === null || typeof o !== 'object' || '$$typeof' in (o as object)) return [`${prefix}:${typeof o === 'function' ? 'fn' : 'value'}`]
  return Object.keys(o as object).sort().flatMap((k) => shape((o as Record<string, unknown>)[k], prefix ? `${prefix}.${k}` : k))
}

describe('dictionaries', () => {
  it('en and ru have the same keys and kinds of values', () => {
    expect(shape(DICTS.ru)).toEqual(shape(DICTS.en))
  })
  it('have no empty strings', () => {
    for (const d of Object.values(DICTS)) {
      const walk = (o: unknown): void => {
        if (typeof o === 'string') expect(o.trim()).not.toBe('')
        else if (o && typeof o === 'object' && !('$$typeof' in o)) Object.values(o).forEach(walk)
      }
      walk(d)
    }
  })
})

describe('ruPlural', () => {
  const f = (n: number) => ruPlural(n, 'сервер', 'сервера', 'серверов')
  it('picks one, few and many forms', () => {
    expect([1, 2, 5, 11, 21, 22].map(f)).toEqual(['сервер', 'сервера', 'серверов', 'серверов', 'сервер', 'сервера'])
    expect(DICTS.ru.keys.servers(3)).toBe('3 сервера')
    expect(DICTS.ru.keys.servers(12)).toBe('12 серверов')
    expect(DICTS.en.keys.servers(1)).toBe('1 server')
  })
})

describe('detectLang', () => {
  it('prefers the stored choice, then the browser language', () => {
    expect(detectLang('ru', 'en-US')).toBe('ru')
    expect(detectLang('en', 'ru-RU')).toBe('en')
    expect(detectLang(null, 'ru-RU')).toBe('ru')
    expect(detectLang(null, 'ru')).toBe('ru')
    expect(detectLang('xx', 'de-DE')).toBe('en')
    expect(detectLang(undefined, undefined)).toBe('en')
  })
})

describe('Russian copy through the helpers', () => {
  const ru = DICTS.ru
  it('maps server errors and keeps unknown ones as they are', () => {
    expect(friendlyError('profile "b": ports: 1080 already used by profile "office"', ru)).toBe('Порт 1080 уже занят туннелем office. Выберите свободный.')
    expect(friendlyError('vless: bad uuid', ru)).toBe('vless: bad uuid')
    expect(sourceProblem('fetch failed: HTTP 403', ru).text).toMatch(/^Не удалось скачать подписку \(HTTP 403\)/)
    expect(sourceProblem('1 link skipped', ru).text).toBe('Не удалось прочитать 1 ссылку из подписки — она пропущена.')
    expect(sourceProblem('5 links skipped', ru).text).toBe('Не удалось прочитать 5 ссылок из подписки — они пропущены.')
  })
  it('summarizes a status', () => {
    const now = Date.parse('2026-11-30T12:00:00Z')
    const s = { state: 'ok' as const, ip: '203.0.113.7', latency_ms: 84, error: '', hint: '', current_node: '', checked_at: new Date(now - 120_000).toISOString() }
    expect(statusSummary(s, ru, now)).toBe('Работает, 84 мс, проверено 2 минуты назад')
  })
})
