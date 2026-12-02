import { isValidElement } from 'react'
import { renderToStaticMarkup } from 'react-dom/server'
import { describe, expect, it } from 'vitest'
import { DICTS } from './i18n'
import { appGroups, pathStatus, sitesStatus, type SetupData } from './pathStatus'
import type { Profile, SitesView, Source } from './types'

const en = DICTS.en
const ru = DICTS.ru
const NOW = Date.parse('2026-11-30T12:00:00Z')
const recent = new Date(NOW - 60_000).toISOString()

const source = (nodes: number): Source => ({
  id: 's', kind: 'subscription', name: 'k', masked: '', refresh_hours: 12, updated_at: '', last_error: '',
  nodes: Array.from({ length: nodes }, (_, i) => ({ name: `n${i}`, protocol: 'vless', server: 'x', port: 443 })),
})
const tunnel = (name: string, state = 'ok'): Profile => ({
  name, ports: [1080], mode: 'node', nodes: [], expected_ip: [], no_proxy: [], launch: {}, warnings: [],
  status: { state: state as Profile['status']['state'], ip: '', latency_ms: 0, error: '', hint: '', current_node: '', checked_at: '' },
})
const data = (d: Partial<SetupData>): SetupData => ({ sources: [], profiles: [], browsers: [], folders: [], hookSeenAt: '', ...d })

describe('setup path status', () => {
  it('nothing set up: keys to do, tunnels and apps blocked with what to do first', () => {
    const s = pathStatus(data({}), '', en, NOW)
    expect(s.Keys).toEqual({ done: false, blocked: false, text: 'No keys yet', tone: 'todo' })
    expect(s.Tunnels).toEqual({ done: false, blocked: true, text: 'Add a key first', tone: 'todo' })
    expect(s.Apps).toEqual({ done: false, blocked: true, text: 'Create a tunnel first', tone: 'todo' })
  })
  it('counts keys and servers, names a working tunnel', () => {
    const s = pathStatus(data({ sources: [source(2), source(1)], profiles: [tunnel('office')] }), '', en, NOW)
    expect(s.Keys.text).toBe('✓ 2 keys, 3 servers')
    expect(s.Tunnels).toEqual({ done: true, blocked: false, text: '✓ office works', tone: 'ok' })
    expect(s.Apps).toEqual({ done: false, blocked: false, text: 'office: not set up yet', tone: 'todo' })
    expect(pathStatus(data({ sources: [source(1)] }), '', en, NOW).Tunnels.text).toBe('No tunnels yet')
  })
  it('keys without servers are not done and block tunnels', () => {
    const s = pathStatus(data({ sources: [source(0)] }), '', en, NOW)
    expect(s.Keys).toEqual({ done: false, blocked: false, text: 'Keys without servers — refresh or check them', tone: 'warn' })
    expect(s.Tunnels).toEqual({ done: false, blocked: true, text: 'Get servers from a key first', tone: 'todo' })
  })
  it('maps each tunnel state', () => {
    const one = (state: string) => pathStatus(data({ sources: [source(1)], profiles: [tunnel('office', state)] }), '', ru, NOW).Tunnels
    expect(one('ok')).toEqual({ done: true, blocked: false, text: '✓ office работает', tone: 'ok' })
    expect(one('wrong_ip')).toEqual({ done: false, blocked: false, text: 'office: не тот IP выхода', tone: 'warn' })
    expect(one('down')).toEqual({ done: false, blocked: false, text: 'office: нет соединения', tone: 'bad' })
    expect(one('core_down')).toEqual({ done: false, blocked: false, text: 'Прокси остановлен', tone: 'bad' })
    expect(one('')).toEqual({ done: false, blocked: false, text: 'Проверяется…', tone: 'todo' })
    expect(one('unknown').text).toBe('Проверяется…')
  })
  it('several tunnels: any working wins, else the worst state with a count', () => {
    const many = (...states: string[]) =>
      pathStatus(data({ sources: [source(1)], profiles: states.map((st, i) => tunnel(`t${i}`, st)) }), '', ru, NOW).Tunnels.text
    expect(many('ok', 'ok', 'down')).toBe('✓ работают 2 туннеля')
    expect(many('ok', 'down')).toBe('✓ t0 работает')
    expect(many('down', 'down', 'wrong_ip')).toBe('2 туннеля без соединения')
    expect(many('wrong_ip', 'down')).toBe('t1: нет соединения')
    expect(many('wrong_ip', 'wrong_ip', '')).toBe('у 2 туннелей не тот IP выхода')
    expect(many('down', 'core_down')).toBe('Прокси остановлен')
    expect(many('', 'unknown')).toBe('Проверяется…')
  })
  it('Russian verb and noun agree with the count', () => {
    expect([1, 2, 5, 21].map(ru.nav.tunnelsOk)).toEqual(['✓ работает 1 туннель', '✓ работают 2 туннеля', '✓ работают 5 туннелей', '✓ работает 21 туннель'])
    expect([1, 2, 5, 21].map(ru.nav.tunnelsBad)).toEqual(['1 туннель без соединения', '2 туннеля без соединения', '5 туннелей без соединения', '21 туннель без соединения'])
    expect(en.nav.tunnelsOk(3)).toBe('✓ 3 tunnels work')
  })
  it('apps: terminal needs the hook heard from and a folder of this tunnel; browser needs a live binding', () => {
    const folders = [{ path: '/a', profile: 'office', seen_at: recent, source: 'terminal' }]
    const linked = [{ path: '/l', profile: 'office', seen_at: recent, source: 'link' }]
    const browsers = [{ label: 'work', profile: 'office', seen_at: recent }]
    const base = { sources: [source(1)], profiles: [tunnel('office'), tunnel('b')] }
    const apps = (d: Partial<SetupData>, sel = 'office') => pathStatus(data({ ...base, ...d }), sel, en, NOW).Apps.text
    // hook_seen_at comes from the server (it already counts folders the hook reported)
    expect(apps({ folders, hookSeenAt: recent })).toBe('office: ✓ terminal')
    // porthole link alone: a folder, but no sign of the hook
    expect(apps({ folders: linked })).toBe('office: not set up yet')
    expect(apps({ folders: linked, hookSeenAt: recent })).toBe('office: ✓ terminal')
    // a folder linked in this browser counts once the hook has been heard from
    expect(apps({ browserFolders: ['office'] })).toBe('office: not set up yet')
    expect(apps({ browserFolders: ['office'], hookSeenAt: recent })).toBe('office: ✓ terminal')
    expect(apps({ browserFolders: ['b'], hookSeenAt: recent })).toBe('office: not set up yet')
    // the hook alone, without a folder of this tunnel, is not a connection
    expect(apps({ hookSeenAt: recent })).toBe('office: not set up yet')
    expect(pathStatus(data({ ...base, folders, browsers, hookSeenAt: recent }), 'office', en, NOW).Apps)
      .toEqual({ done: true, blocked: false, text: 'office: ✓ terminal, browser', tone: 'ok' })
    expect(apps({ folders, browsers, hookSeenAt: recent }, 'b')).toBe('b: not set up yet')
    // a binding silent for over a day doesn't count
    expect(appGroups('office', { browsers: [{ label: 'x', profile: 'office', seen_at: '2026-11-01T00:00:00Z' }], folders: [], hookSeenAt: '' }, NOW).browser).toBe(false)
  })
  it('apps with several tunnels and none picked: each group with its tunnels', () => {
    const base = { sources: [source(1)], profiles: [tunnel('office'), tunnel('client-b'), tunnel('c')], hookSeenAt: recent }
    const folders = [{ path: '/a', profile: 'office', seen_at: recent, source: 'terminal' }, { path: '/b', profile: 'c', seen_at: recent, source: 'terminal' }]
    const browsers = [{ label: 'x', profile: 'client-b', seen_at: recent }]
    expect(pathStatus(data({ ...base, folders, browsers }), '', en, NOW).Apps.text).toBe('✓ terminal (office, c), browser (client-b)')
    expect(pathStatus(data({ ...base, folders, browsers }), 'gone', ru, NOW).Apps.text).toBe('✓ терминал (office, c), браузер (client-b)')
    expect(pathStatus(data(base), '', en, NOW).Apps).toEqual({ done: false, blocked: false, text: 'Not set up yet', tone: 'todo' })
    // a single tunnel is named even without a pick
    expect(pathStatus(data({ sources: [source(1)], profiles: [tunnel('office')] }), '', en, NOW).Apps.text).toBe('office: not set up yet')
  })
  it('Russian with plural forms', () => {
    const s = pathStatus(data({ sources: [source(5)], profiles: [tunnel('office')], folders: [{ path: '/a', profile: 'office', seen_at: recent, source: 'terminal' }], hookSeenAt: recent }), 'office', ru, NOW)
    expect(s.Keys.text).toBe('✓ 1 ключ, 5 серверов')
    expect(s.Tunnels.text).toBe('✓ office работает')
    expect(s.Apps.text).toBe('office: ✓ терминал')
  })
})

describe('rename: no porthole "profile" left in the UI copy', () => {
  // "browser profile" / «профиль браузера» is the browser's own concept and stays
  // JSX copy is rendered to text, so words inside elements are checked too
  const text = (v: unknown): string[] =>
    typeof v === 'string' ? [v] : isValidElement(v) ? [renderToStaticMarkup(v).replace(/<[^>]+>/g, '')] : []
  const strings = (d: unknown): string[] =>
    typeof d === 'function' ? text((d as (...a: unknown[]) => unknown)('x', 'y', 'z')) :
      typeof d === 'string' || isValidElement(d) ? text(d) :
        d && typeof d === 'object' ? Object.values(d).flatMap(strings) : []
  it('the walker sees JSX copy', () => {
    expect(strings(DICTS.en.connect.folders).join(' ')).toContain('Put the porthole program into a folder on your PATH')
  })
  it('en', () => {
    const left = strings(DICTS.en).filter((s) => /profile/i.test(s.replace(/(browser|chrome) profiles?/gi, '')))
    expect(left).toEqual([])
  })
  it('ru', () => {
    const left = strings(DICTS.ru).filter((s) => /профил/i.test(s.replace(/профил[а-я]* (браузера|Chrome)|(этот|этом|отдельный) профиль/gi, '')))
    expect(left).toEqual([])
  })
})

describe('Sites tab status', () => {
  const rows = (n: number) => Array.from({ length: n }, (_, i) => ({ domain: `s${i}.example.com`, profile: 'work' }))
  const view = (n: number, seen: string): SitesView => ({ sites: rows(n), default: '', pac_url: 'http://127.0.0.1:2080/proxy.pac', pac_seen_at: seen })
  const daysAgo = (d: number) => new Date(NOW - d * 86_400_000).toISOString()
  it('says whether rules exist and the PAC was fetched this week', () => {
    expect(sitesStatus(null, en, NOW)).toBe('')
    expect(sitesStatus(view(0, ''), en, NOW)).toBe('Not set up')
    expect(sitesStatus(view(3, ''), en, NOW)).toBe('3 sites')
    expect(sitesStatus(view(1, ''), en, NOW)).toBe('1 site')
    expect(sitesStatus(view(3, daysAgo(2)), en, NOW)).toBe('3 sites · in use')
    expect(sitesStatus(view(3, daysAgo(8)), en, NOW)).toBe('3 sites')
    expect(sitesStatus(view(0, daysAgo(1)), en, NOW)).toBe('Not set up')
    expect(sitesStatus(view(3, daysAgo(2)), ru, NOW)).toBe('3 сайта · используется')
  })
})

describe('sites in the Apps step', () => {
  const sites = (seen: string): SitesView => ({
    sites: [{ domain: 'example.com', profile: 'work' }, { domain: 'example.org', profile: 'work' }],
    default: '', pac_url: 'http://127.0.0.1:2080/proxy.pac', pac_seen_at: seen,
  })
  const base = { sources: [source(1)], profiles: [tunnel('work'), tunnel('office')] }
  it('a tunnel with sites counts once the PAC has been fetched', () => {
    expect(pathStatus(data({ ...base, sites: sites(recent) }), '', en, NOW).Apps.text).toBe('✓ sites (work)')
    expect(pathStatus(data({ ...base, sites: sites(recent) }), 'work', en, NOW).Apps).toEqual({ done: true, blocked: false, text: 'work: ✓ sites', tone: 'ok' })
    expect(pathStatus(data({ ...base, sites: sites(recent) }), 'office', en, NOW).Apps.done).toBe(false)
    expect(appGroups('work', { browsers: [], folders: [], hookSeenAt: '', sites: sites(recent) }, NOW).sites).toBe(true)
  })
  it('not before anything fetched the PAC', () => {
    expect(pathStatus(data({ ...base, sites: sites('') }), 'work', en, NOW).Apps.done).toBe(false)
    expect(pathStatus(data({ ...base, sites: sites('') }), '', en, NOW).Apps.done).toBe(false)
  })
  it('lists sites after terminal and browser', () => {
    const browsers = [{ label: 'x', profile: 'work', seen_at: recent }]
    expect(pathStatus(data({ ...base, browsers, sites: sites(recent) }), 'work', ru, NOW).Apps.text).toBe('work: ✓ браузер, сайты')
  })
})
