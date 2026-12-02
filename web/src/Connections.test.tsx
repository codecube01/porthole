// @vitest-environment happy-dom
import { act } from 'react'
import { createRoot, type Root } from 'react-dom/client'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { Connections } from './Connections'
import { LangProvider } from './lang'
import type { ProfileConns } from './types'

;(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true

const since = new Date(Date.now() - 90_000).toISOString()
const host = (h: string, connections: number) => ({ host: h, port: '443', connections, upload: 0, download: 0, since })

const BUSY: ProfileConns = {
  count: 5, upload: 1000, download: 4_300_000,
  groups: [
    { domain: 'github.com', connections: 3, upload: 0, download: 4_000_000, since,
      hosts: [host('api.github.com', 2), host('codeload.github.com', 1)] },
    { domain: 'example.com', connections: 2, upload: 0, download: 300_000, since,
      hosts: [host('www.example.com', 2)] },
  ],
}

let root: Root | null = null
let el: HTMLDivElement

async function render(data: ProfileConns) {
  vi.stubGlobal('fetch', vi.fn(async () => new Response(JSON.stringify(data), { status: 200 })))
  el = document.createElement('div')
  document.body.appendChild(el)
  root = createRoot(el)
  await act(async () => {
    root!.render(<LangProvider><Connections name="work" tick={0} /></LangProvider>)
  })
}

async function click(b: Element | null | undefined) {
  if (!b) throw new Error('nothing to click')
  await act(async () => { (b as HTMLElement).click() })
}

afterEach(() => {
  if (root) act(() => root!.unmount())
  root = null
  el?.remove()
  vi.unstubAllGlobals()
})

describe('connections under a tunnel', () => {
  it('shows a visible toggle with the count and the download total', async () => {
    await render(BUSY)
    const toggle = el.querySelector('button.conns-toggle')
    expect(toggle?.textContent).toBe('Show 5 connections · ↓ 4.1 MB')
    expect(toggle?.getAttribute('aria-expanded')).toBe('false')
    await click(toggle)
    expect(el.querySelector('button.conns-toggle')?.textContent).toBe('Hide connections')
  })

  it('lists sites; a site with several hosts expands into them', async () => {
    await render(BUSY)
    await click(el.querySelector('button.conns-toggle'))
    const rows = [...el.querySelectorAll('.conn-groups > li')]
    expect(rows).toHaveLength(2)
    const gh = rows[0]
    const expander = gh.querySelector('button.conn-group')
    expect(expander?.textContent).toContain('github.com')
    expect(gh.querySelector('.conn-count')?.textContent).toBe('3 connections')
    expect(gh.textContent).not.toContain('api.github.com')
    await click(expander)
    expect(expander?.getAttribute('aria-expanded')).toBe('true')
    const hosts = [...gh.querySelectorAll('.conn-hosts li .conn-host')].map((h) => h.textContent)
    expect(hosts).toEqual(['api.github.com:443', 'codeload.github.com:443'])
  })

  it('shows a one-host site inline, without an expander', async () => {
    await render(BUSY)
    await click(el.querySelector('button.conns-toggle'))
    const one = el.querySelectorAll('.conn-groups > li')[1]
    expect(one.querySelector('button')).toBeNull()
    expect(one.querySelector('.conn-host')?.textContent).toBe('www.example.com:443')
  })

  it('with no connections shows muted text, not a link', async () => {
    await render({ count: 0, upload: 0, download: 0, groups: [] })
    expect(el.querySelector('button')).toBeNull()
    expect(el.querySelector('.conns-none')?.textContent).toBe('No connections right now')
  })

  it('keeps the unavailable state', async () => {
    await render({ count: 0, upload: 0, download: 0, groups: [], unavailable: true })
    const toggle = el.querySelector('button.conns-toggle')
    expect(toggle?.textContent).toBe('Connections: not available right now')
    await click(toggle)
    expect(el.textContent).toContain('Not available right now — the proxy engine is not answering.')
  })
})
