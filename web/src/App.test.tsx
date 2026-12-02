// @vitest-environment happy-dom
import { act } from 'react'
import { createRoot } from 'react-dom/client'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { App } from './App'
import { LangProvider } from './lang'

;(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true

const responses: Record<string, unknown> = {
  '/api/meta': { port_range: '1080-1099', ui_port: 2080, core_running: true, version: 'test' },
  '/api/profiles': [],
  '/api/sources': [],
  '/api/browsers': [],
  '/api/logs': { lines: [] },
  '/api/sites': { sites: [], default: '', pac_url: 'http://127.0.0.1:2080/proxy.pac', pac_seen_at: '' },
}

beforeEach(() => {
  localStorage.clear()
  vi.stubGlobal('fetch', vi.fn(async (path: string) => new Response(JSON.stringify(responses[path] ?? {}), { status: 200 })))
})
afterEach(() => vi.unstubAllGlobals())

async function mount(el: HTMLElement) {
  const root = createRoot(el)
  await act(async () => {
    root.render(<LangProvider><App /></LangProvider>)
  })
  return root
}

describe('language switch', () => {
  it('switches the UI to Russian and remembers the choice', async () => {
    const el = document.createElement('div')
    document.body.appendChild(el)
    const root = await mount(el)
    expect(el.querySelector('h1')?.textContent).toBe('Keys')
    expect(el.querySelector('.engine')?.textContent).toBe('Proxy engine running')

    const ru = Array.from(el.querySelectorAll<HTMLButtonElement>('.lang button')).find((b) => b.textContent === 'RU')!
    expect(ru.getAttribute('aria-pressed')).toBe('false')
    await act(async () => ru.click())

    expect(el.querySelector('h1')?.textContent).toBe('Ключи')
    expect(el.querySelector('.engine')?.textContent).toBe('Прокси работает')
    expect(ru.getAttribute('aria-pressed')).toBe('true')
    expect(localStorage.getItem('porthole.lang')).toBe('ru')
    expect(document.documentElement.lang).toBe('ru')

    // a fresh page load starts in Russian
    await act(async () => root.unmount())
    const again = await mount(el)
    expect(el.querySelector('h1')?.textContent).toBe('Ключи')
    await act(async () => again.unmount())
  })
})

describe('navigation', () => {
  const tabsOf = (el: HTMLElement) => Array.from(el.querySelectorAll<HTMLButtonElement>('nav.path button'))

  it('has three numbered steps, then Sites and Logs as plain tabs', async () => {
    const el = document.createElement('div')
    document.body.appendChild(el)
    const root = await mount(el)
    const steps = Array.from(el.querySelectorAll('nav.path .stage .stage-t')).map((s) => s.textContent)
    expect(steps).toEqual(['Step 1: Keys', 'Step 2: Tunnels', 'Step 3: Apps'])
    const extra = Array.from(el.querySelectorAll<HTMLButtonElement>('nav.path .tab-extra'))
    expect(extra.map((b) => b.querySelector('.stage-t')?.textContent)).toEqual(['Sites', 'Logs'])
    for (const b of extra) {
      expect(b.classList.contains('stage')).toBe(false)
      expect(b.querySelector('.stage-n')).toBeNull()
      expect(b.textContent).not.toContain('Step')
    }
    expect(tabsOf(el)).toHaveLength(5)
    expect(el.querySelector('.logs-link')).toBeNull()

    await act(async () => extra[0].click())
    expect(extra[0].getAttribute('aria-current')).toBe('page')
    expect(el.querySelector('nav.path [aria-current="step"]')).toBeNull()
    expect(el.querySelector('h1')?.textContent).toBe('Sites')

    await act(async () => extra[1].click())
    expect(extra[1].getAttribute('aria-current')).toBe('page')
    expect(extra[0].getAttribute('aria-current')).toBeNull()
    await act(async () => root.unmount())
  })

  it('the "Proxy engine stopped" button opens the Logs tab', async () => {
    vi.stubGlobal('fetch', vi.fn(async (path: string) => {
      const body = path === '/api/meta' ? { ...(responses['/api/meta'] as object), core_running: false } : (responses[path] ?? {})
      return new Response(JSON.stringify(body), { status: 200 })
    }))
    const el = document.createElement('div')
    document.body.appendChild(el)
    const root = await mount(el)
    await act(async () => el.querySelector<HTMLButtonElement>('.engine .linklike')!.click())
    const logs = tabsOf(el).find((b) => b.textContent?.includes('Logs'))!
    expect(logs.getAttribute('aria-current')).toBe('page')
    await act(async () => root.unmount())
  })
})

describe('Connect page', () => {
  const profile = {
    name: 'work', ports: [1080], mode: 'node', nodes: [], expected_ip: [], no_proxy: [], launch: {}, warnings: [],
    status: { state: 'ok', ip: '203.0.113.7', latency_ms: 50, error: '', hint: '', current_node: '', checked_at: '' },
  }
  const withProfile = (hookSeen: string): Record<string, unknown> => ({
    ...responses,
    '/api/meta': { ...(responses['/api/meta'] as object), hook_seen_at: hookSeen },
    '/api/profiles': [profile, { ...profile, name: 'client-b', ports: [1081] }],
    '/api/folders': [{ path: '/Users/me/code/acme', profile: 'client-b', seen_at: new Date(Date.now() - 300_000).toISOString(), source: 'terminal' }],
    '/api/profiles/client-b/connections': { count: 2, upload: 0, download: 0, groups: [
      { domain: 'example.com', connections: 1, upload: 0, download: 0, since: '',
        hosts: [{ host: 'api.example.com', port: '443', connections: 1, upload: 0, download: 0, since: '' }] },
      { domain: 'example.org', connections: 1, upload: 0, download: 0, since: '',
        hosts: [{ host: 'git.example.org', port: '443', connections: 1, upload: 0, download: 0, since: '' }] },
    ] },
    '/api/profiles/client-b/snippets': {
      shell: '', jvm: '-DsocksProxyHost=127.0.0.1 -DsocksProxyPort=1081', gitconfig: '',
      claude_json: '{\n  "env": {\n    "HTTPS_PROXY": "http://127.0.0.1:1081"\n  }\n}',
    },
  })
  const stub = (r: Record<string, unknown>) =>
    vi.stubGlobal('fetch', vi.fn(async (path: string) => new Response(JSON.stringify(r[path] ?? {}), { status: 200 })))

  it('has a Safari card that says how many sites go through the tunnel and opens Sites', async () => {
    stub({
      ...withProfile(''),
      '/api/sites': { sites: [{ domain: 'example.com', profile: 'client-b' }, { domain: 'example.org', profile: 'client-b' }], default: '', pac_url: 'http://127.0.0.1:2080/proxy.pac', pac_seen_at: '' },
    })
    const el = document.createElement('div')
    document.body.appendChild(el)
    const root = await mount(el)
    const buttons = Array.from(el.querySelectorAll<HTMLButtonElement>('.item-actions .btn')).filter((b) => b.textContent?.startsWith('Connect'))
    await act(async () => buttons[1].click())
    const card = el.querySelector('#cx-safari')!.closest('section')!
    expect(card.querySelector('h2')?.textContent).toBe('Safari and other macOS apps')
    expect(card.textContent).toContain('2 sites go through client-b.')
    await act(async () => Array.from(card.querySelectorAll<HTMLButtonElement>('button')).find((b) => b.textContent === 'Open Sites')!.click())
    expect(el.querySelector('h1')?.textContent).toBe('Sites')
    await act(async () => root.unmount())
  })

  it('opens from a profile’s Connect button with that profile picked', async () => {
    stub(withProfile(new Date(Date.now() - 120_000).toISOString()))
    const el = document.createElement('div')
    document.body.appendChild(el)
    const root = await mount(el)
    const stages = Array.from(el.querySelectorAll<HTMLButtonElement>('.stage .stage-t')).map((b) => b.textContent)
    expect(stages).toEqual(['Step 1: Keys', 'Step 2: Tunnels', 'Step 3: Apps'])

    const buttons = Array.from(el.querySelectorAll<HTMLButtonElement>('.item-actions .btn')).filter((b) => b.textContent?.startsWith('Connect'))
    expect(buttons).toHaveLength(2)
    await act(async () => buttons[1].click())

    expect(el.querySelector('h1')?.textContent).toBe('Apps')
    expect(el.querySelector('.stage[aria-current="step"] .stage-t')?.textContent).toBe('Step 3: Apps')
    expect(el.querySelector<HTMLSelectElement>('.cx-target select')?.value).toBe('client-b')
    expect(el.querySelector('.cx-status.ok')?.textContent).toBe('Terminal connected · last signal 2 minutes ago')
    expect(el.querySelector('.cx-live')?.textContent).toBe('Right now 2 connections go through client-b: example.com and example.org.')
    expect(el.textContent).toContain('porthole git add git.example.com --tunnel client-b')
    expect(el.textContent).toContain('-DsocksProxyPort=1081')
    // a folder linked from the terminal is listed with its full path
    const folder = Array.from(el.querySelectorAll('.cx-item')).find((li) => li.textContent?.includes('/Users/me/code/acme'))
    expect(folder?.textContent).toContain('last used in the terminal 5 minutes ago')
    expect(folder?.textContent).toContain('through client-b')
    const unlink = folder!.querySelector<HTMLButtonElement>('button')!
    await act(async () => unlink.click())
    expect(folder?.textContent).toContain('porthole unlink /Users/me/code/acme')
    await act(async () => root.unmount())
  })

  it('shows "no ports" instead of loading or 127.0.0.1:0 for a profile without ports', async () => {
    stub({ ...withProfile(''), '/api/profiles': [{ ...profile, ports: [] }] })
    const el = document.createElement('div')
    document.body.appendChild(el)
    const root = await mount(el)
    await act(async () => Array.from(el.querySelectorAll<HTMLButtonElement>('.stage')).find((b) => b.textContent?.includes('Apps'))!.click())
    expect(el.textContent).toContain('This tunnel has no ports.')
    expect(el.textContent).not.toContain('127.0.0.1:0')
    expect(el.querySelector('.cx-source:nth-of-type(3)')?.textContent).not.toContain('Loading')
    await act(async () => root.unmount())
  })

  it('a browser binding for the tunnel marks the Browser step, the summary chip and the path alike', async () => {
    const seen = new Date(Date.now() - 60_000).toISOString()
    stub({ ...withProfile(''), '/api/browsers': [{ label: 'comet', profile: 'client-b', seen_at: seen }] })
    const el = document.createElement('div')
    document.body.appendChild(el)
    const root = await mount(el)
    const buttons = Array.from(el.querySelectorAll<HTMLButtonElement>('.item-actions .btn')).filter((b) => b.textContent?.startsWith('Connect'))
    await act(async () => buttons[1].click()) // client-b
    const browser = el.querySelector('#cx-browser')!.closest('section')!
    const other = Array.from(browser.querySelectorAll('.cx-step')).find((s) => s.textContent?.includes('Other browser profiles'))!
    expect(other.classList.contains('done')).toBe(true)
    expect(other.textContent).toContain('comet')
    const chip = Array.from(el.querySelectorAll('.cx-sum-row')).find((r) => r.textContent?.includes('Browser'))!.querySelector('.cx-chip')!
    expect(chip.textContent).toBe('✓ connected')
    expect(el.querySelectorAll('.stage-s')[2].textContent).toBe('client-b: ✓ browser')

    // another tunnel without a binding: neither is marked
    const select = el.querySelector<HTMLSelectElement>('.cx-target select')!
    await act(async () => {
      select.value = 'work'
      select.dispatchEvent(new Event('change', { bubbles: true }))
    })
    const other2 = Array.from(el.querySelector('#cx-browser')!.closest('section')!.querySelectorAll('.cx-step')).find((s) => s.textContent?.includes('Other browser profiles'))!
    expect(other2.classList.contains('done')).toBe(false)
    expect(Array.from(el.querySelectorAll('.cx-sum-row')).find((r) => r.textContent?.includes('Browser'))!.querySelector('.cx-chip')!.textContent).toBe('not set up')
    expect(el.querySelectorAll('.stage-s')[2].textContent).toBe('work: not set up yet')
    await act(async () => root.unmount())
  })

  it('remembers Automatically / Manually per step', async () => {
    stub(withProfile(''))
    const el = document.createElement('div')
    document.body.appendChild(el)
    const root = await mount(el)
    const tab = Array.from(el.querySelectorAll<HTMLButtonElement>('.stage')).find((b) => b.textContent?.includes('Apps'))!
    await act(async () => tab.click())
    expect(el.querySelector('.cx-status')?.textContent).toBe('Not connected yet')

    const firstStep = el.querySelector('.cx-step')!
    const [auto, manual] = Array.from(firstStep.querySelectorAll<HTMLButtonElement>('.cx-mode button'))
    expect(auto.getAttribute('aria-pressed')).toBe('true')
    await act(async () => manual.click())
    expect(manual.getAttribute('aria-pressed')).toBe('true')
    expect(localStorage.getItem('porthole.connect.mode.terminal')).toBe('manual')
    const panes = firstStep.querySelectorAll<HTMLElement>('.cx-pane')
    expect(panes[0].hidden).toBe(true)
    expect(panes[1].hidden).toBe(false)
    expect(panes[1].textContent).toContain('eval "$(porthole hook zsh)"')

    await act(async () => root.unmount())
    const again = await mount(el)
    await act(async () => Array.from(el.querySelectorAll<HTMLButtonElement>('.stage')).find((b) => b.textContent?.includes('Apps'))!.click())
    expect(el.querySelector('.cx-step .cx-mode button[aria-pressed="true"]')?.textContent).toBe('Manually')
    await act(async () => again.unmount())
  })
})

describe('setup data polling', () => {
  // A slow response from an earlier poll must not overwrite a newer one.
  it('ignores a response that arrives after a newer poll answered', async () => {
    vi.useFakeTimers()
    let releaseFirst: (r: Response) => void = () => {}
    let profileCalls = 0
    const profile = {
      name: 'work', ports: [1080], mode: 'node', nodes: [], expected_ip: [], no_proxy: [], launch: {}, warnings: [],
      status: { state: 'ok', ip: '', latency_ms: 0, error: '', hint: '', current_node: '', checked_at: '' },
    }
    vi.stubGlobal('fetch', vi.fn(async (path: string) => {
      if (path === '/api/profiles') {
        profileCalls++
        // first poll: slow, says there is a tunnel; later polls: none
        if (profileCalls === 1) return new Promise<Response>((res) => { releaseFirst = res })
        return new Response('[]', { status: 200 })
      }
      return new Response(JSON.stringify(responses[path] ?? {}), { status: 200 })
    }))
    const el = document.createElement('div')
    document.body.appendChild(el)
    const root = await mount(el)
    await act(async () => { await vi.advanceTimersByTimeAsync(15_000) }) // second poll answers: no tunnels
    await act(async () => { releaseFirst(new Response(JSON.stringify([profile]), { status: 200 })) })
    await act(async () => { await vi.advanceTimersByTimeAsync(0) })
    // the latest poll (no keys, no tunnels) wins over the late one ("✓ work works")
    expect(el.querySelectorAll('.stage-s')[1].textContent).toBe('Add a key first')
    await act(async () => root.unmount())
    vi.useRealTimers()
  })
})
