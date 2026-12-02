// @vitest-environment happy-dom
import { act } from 'react'
import { createRoot, type Root } from 'react-dom/client'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { HELLO_TIMEOUT_MS } from './bridge'
import { LangProvider } from './lang'
import { Sites } from './Sites'
import type { BrowserBinding, Profile, SitesView } from './types'

;(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true

const tunnel = (name: string, port: number): Profile => ({
  name, ports: [port], mode: 'node', nodes: [], expected_ip: [], no_proxy: [], launch: {}, warnings: [],
  status: { state: 'ok', ip: '', latency_ms: 0, error: '', hint: '', current_node: '', checked_at: '' },
})
const PROFILES = [tunnel('client-acme', 1081), tunnel('work', 1080)]
const VIEW: SitesView = {
  sites: [
    { domain: 'acme.example', profile: 'client-acme' },
    { domain: 'github.com', profile: 'work' },
    { domain: 'acme-cdn.example', profile: 'client-acme' },
  ],
  default: '',
  pac_url: 'http://127.0.0.1:2080/proxy.pac',
  pac_seen_at: new Date(Date.now() - 125_000).toISOString(),
}

let root: Root | null = null
let el: HTMLDivElement
let puts: { sites: { domain: string; profile: string }[]; default: string }[] = []

/** fetch stub: PUT /api/sites records the body and answers with `reply` (normalizing like the server). */
function stubFetch(reply?: (body: { sites: { domain: string; profile: string }[]; default: string }) => Response) {
  puts = []
  vi.stubGlobal('fetch', vi.fn(async (_path: string, init?: RequestInit) => {
    const body = JSON.parse(String(init?.body ?? '{}'))
    puts.push(body)
    if (reply) return reply(body)
    const sites = body.sites.map((s: { domain: string; profile: string }) => ({
      ...s, domain: s.domain.toLowerCase().replace(/^https?:\/\//, '').replace(/[/:].*$/, ''),
    }))
    return new Response(JSON.stringify({ ...VIEW, sites, default: body.default }), { status: 200 })
  }))
}

let openedApps = 0

async function render(data: SitesView | null = VIEW, browsers: BrowserBinding[] = []) {
  openedApps = 0
  el = document.createElement('div')
  document.body.appendChild(el)
  root = createRoot(el)
  await act(async () => {
    root!.render(<LangProvider><Sites data={data} profiles={PROFILES} browsers={browsers} onChanged={() => {}} onOpenApps={() => { openedApps++ }} /></LangProvider>)
  })
}

const group = (name: string) => Array.from(el.querySelectorAll<HTMLElement>('.site-group')).find((g) => g.querySelector('.site-group-name')?.textContent === name)!
const chips = (name: string) => Array.from(group(name).querySelectorAll('.site-chip .site-domain')).map((c) => c.textContent)

async function type(input: HTMLInputElement, value: string) {
  await act(async () => {
    Object.getOwnPropertyDescriptor(HTMLInputElement.prototype, 'value')!.set!.call(input, value)
    input.dispatchEvent(new Event('input', { bubbles: true }))
  })
}

async function addSite(tunnelName: string, value: string) {
  const g = group(tunnelName)
  await type(g.querySelector<HTMLInputElement>('input.site-add')!, value)
  await act(async () => { g.querySelector<HTMLFormElement>('form')!.requestSubmit() })
}

afterEach(() => {
  if (root) act(() => root!.unmount())
  root = null
  el?.remove()
  vi.unstubAllGlobals()
})

describe('Sites page', () => {
  it('groups the rules by tunnel', async () => {
    stubFetch()
    await render()
    expect(Array.from(el.querySelectorAll('.site-group-name')).map((n) => n.textContent)).toEqual(['client-acme', 'work'])
    expect(chips('client-acme')).toEqual(['acme.example', 'acme-cdn.example'])
    expect(chips('work')).toEqual(['github.com'])
  })

  it('adds a pasted URL and shows what the server stored', async () => {
    stubFetch()
    await render()
    await addSite('work', 'HTTPS://Git.Example.com/x')
    expect(puts).toHaveLength(1)
    expect(puts[0].sites[puts[0].sites.length - 1]).toEqual({ domain: 'HTTPS://Git.Example.com/x', profile: 'work' })
    expect(puts[0].sites).toHaveLength(4)
    expect(chips('work')).toEqual(['github.com', 'git.example.com'])
    expect(group('work').querySelector<HTMLInputElement>('input.site-add')!.value).toBe('')
  })

  it('shows a rejected site next to its field', async () => {
    stubFetch(() => new Response(JSON.stringify({ error: 'site "com": a public suffix, not a site' }), { status: 400 }))
    await render()
    await addSite('work', 'com')
    const err = group('work').querySelector('.error')
    expect(err?.textContent).toContain('“com”')
    expect(group('client-acme').querySelector('.error')).toBeNull()
    expect(group('work').querySelector<HTMLInputElement>('input.site-add')!.value).toBe('com')
    expect(chips('work')).toEqual(['github.com'])
  })

  it('removes a site with its chip button', async () => {
    stubFetch()
    await render()
    await act(async () => group('client-acme').querySelector<HTMLButtonElement>('button[aria-label="Remove acme.example"]')!.click())
    expect(puts[0].sites.map((s) => s.domain)).toEqual(['github.com', 'acme-cdn.example'])
    expect(chips('client-acme')).toEqual(['acme-cdn.example'])
  })

  it('sends all other sites through a chosen tunnel', async () => {
    stubFetch()
    await render()
    const direct = el.querySelector<HTMLInputElement>('input[type="radio"][value="direct"]')!
    expect(direct.checked).toBe(true)
    const select = el.querySelector<HTMLSelectElement>('select.site-default-tunnel')!
    await act(async () => {
      select.value = 'work'
      select.dispatchEvent(new Event('change', { bubbles: true }))
    })
    expect(puts).toHaveLength(0) // picking the tunnel alone changes nothing while "Directly" is on
    await act(async () => el.querySelector<HTMLInputElement>('input[type="radio"][value="tunnel"]')!.click())
    expect(puts).toHaveLength(1)
    expect(puts[0].default).toBe('work')
    expect(puts[0].sites).toHaveLength(3)
  })

  it('explains the macOS setup with the PAC URL and its status', async () => {
    stubFetch()
    await render()
    expect(el.querySelector('.site-setup code')?.textContent).toBe('http://127.0.0.1:2080/proxy.pac')
    expect(el.querySelector('.site-seen')?.textContent).toBe('✓ The PAC was fetched 2 minutes ago')
    expect(el.textContent).toContain('When porthole is stopped, these sites open directly, not through the tunnel.')
  })

  it('says when nothing has fetched the PAC yet', async () => {
    stubFetch()
    await render({ ...VIEW, pac_seen_at: '' })
    expect(el.querySelector('.site-seen')?.textContent).toBe('✗ Nothing has asked for the PAC yet')
  })

  it('names Chrome profiles that follow these rules', async () => {
    stubFetch()
    await render(VIEW, [
      { label: 'Work', profile: '@sites', seen_at: new Date().toISOString() },
      { label: 'Home', profile: '', seen_at: new Date().toISOString() },
    ])
    expect(el.querySelector('.site-chrome')?.textContent).toBe('Chrome: Work follows these rules (By Sites in the extension).')
  })

  it('binds sites to another tunnel from the picker', async () => {
    stubFetch()
    await render({ ...VIEW, sites: [{ domain: 'github.com', profile: 'work' }] })
    const pick = el.querySelector<HTMLSelectElement>('select.site-bind')!
    expect(Array.from(pick.options).map((o) => o.value)).toEqual(['', 'client-acme'])
    await act(async () => {
      pick.value = 'client-acme'
      pick.dispatchEvent(new Event('change', { bubbles: true }))
    })
    expect(group('client-acme')).toBeTruthy()
    expect(chips('client-acme')).toEqual([])
    expect(puts).toHaveLength(0)
  })
})

describe('Sites page and the extension', () => {
  it('after a change, asks this Chrome profile’s extension to reload the PAC when it is on By Sites', async () => {
    await act(async () => { await new Promise((r) => setTimeout(r, HELLO_TIMEOUT_MS + 50)) }) // earlier tests' bridges time out first
    const sets: unknown[] = []
    const ext = (e: MessageEvent) => {
      if (e.data?.source !== 'porthole-page') return
      if (e.data.type === 'set') sets.push(e.data.profile)
      const data = { source: 'porthole-ext', type: 'state', installed: true, label: 'Work', profile: '@sites' }
      setTimeout(() => window.dispatchEvent(new MessageEvent('message', { data, origin: location.origin, source: window })), 0)
    }
    window.addEventListener('message', ext)
    stubFetch()
    await render()
    await addSite('work', 'example.org')
    await act(async () => { await new Promise((r) => setTimeout(r, 50)) })
    expect(sets).toEqual(['@sites'])
    window.removeEventListener('message', ext)
  })

  it('leaves the extension alone when this Chrome profile uses a tunnel', async () => {
    await act(async () => { await new Promise((r) => setTimeout(r, HELLO_TIMEOUT_MS + 50)) }) // earlier tests' bridges time out first
    const sets: unknown[] = []
    const ext = (e: MessageEvent) => {
      if (e.data?.source !== 'porthole-page') return
      if (e.data.type === 'set') sets.push(e.data.profile)
      const data = { source: 'porthole-ext', type: 'state', installed: true, label: 'Work', profile: 'work' }
      setTimeout(() => window.dispatchEvent(new MessageEvent('message', { data, origin: location.origin, source: window })), 0)
    }
    window.addEventListener('message', ext)
    stubFetch()
    await render()
    await addSite('work', 'example.org')
    await act(async () => { await new Promise((r) => setTimeout(r, 50)) })
    expect(sets).toEqual([])
    window.removeEventListener('message', ext)
  })
})

describe('Remove all', () => {
  it('asks first, then removes the tunnel’s sites', async () => {
    stubFetch()
    await render()
    const btn = Array.from(group('client-acme').querySelectorAll<HTMLButtonElement>('button')).find((b) => b.textContent === 'Remove all')!
    await act(async () => btn.click())
    expect(puts).toHaveLength(0)
    expect(group('client-acme').querySelector('.confirm')?.textContent).toContain('Remove all 2 sites of client-acme?')
    const keep = Array.from(group('client-acme').querySelectorAll<HTMLButtonElement>('.confirm button')).find((b) => b.textContent === 'Keep them')!
    await act(async () => keep.click())
    expect(group('client-acme').querySelector('.confirm')).toBeNull()
    expect(puts).toHaveLength(0)
    await act(async () => Array.from(group('client-acme').querySelectorAll<HTMLButtonElement>('button')).find((b) => b.textContent === 'Remove all')!.click())
    await act(async () => Array.from(group('client-acme').querySelectorAll<HTMLButtonElement>('.confirm button')).find((b) => b.textContent === 'Remove 2 sites')!.click())
    expect(puts).toHaveLength(1)
    expect(puts[0].sites.map((s) => s.domain)).toEqual(['github.com'])
  })
})

describe('Sites is optional', () => {
  it('says a tunnel per browser or Chrome profile is usually simpler, and links to Apps', async () => {
    stubFetch()
    await render()
    const tip = el.querySelector('.site-optional')!
    expect(tip.textContent).toContain('Optional.')
    expect(tip.textContent).toContain('give each browser or Chrome profile its own tunnel')
    await act(async () => tip.querySelector<HTMLButtonElement>('button')!.click())
    expect(openedApps).toBe(1)
  })
})
