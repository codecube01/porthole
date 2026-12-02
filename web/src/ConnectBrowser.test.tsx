// @vitest-environment happy-dom
import { act } from 'react'
import { createRoot } from 'react-dom/client'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { ConnectBrowser } from './ConnectBrowser'
import { LangProvider } from './lang'
import type { Profile } from './types'

;(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true

afterEach(() => vi.unstubAllGlobals())

const profile = {
  name: 'work', ports: [1080], mode: 'node', nodes: [], expected_ip: [], no_proxy: [], launch: {}, warnings: [],
  status: { state: 'ok', ip: '', latency_ms: 0, error: '', hint: '', current_node: '', checked_at: '' },
} as unknown as Profile

describe('this browser profile', () => {
  it('says the extension is set to another porthole port instead of "not installed"', async () => {
    vi.stubGlobal('fetch', vi.fn(async () => new Response('[]', { status: 200 })))
    // the extension's content script: answers the page's hello with other-port
    const ext = (e: MessageEvent) => {
      if (e.data?.source !== 'porthole-page') return
      // happy-dom's postMessage doesn't set event.source; the bridge requires it
      const data = { source: 'porthole-ext', type: 'state', installed: true, label: '', profile: '', error: 'other-port', port: 2080 }
      setTimeout(() => window.dispatchEvent(new MessageEvent('message', { data, origin: location.origin, source: window })), 0)
    }
    window.addEventListener('message', ext)
    const el = document.createElement('div')
    document.body.appendChild(el)
    const root = createRoot(el)
    await act(async () => {
      root.render(<LangProvider><ConnectBrowser profile={profile} browsers={[]} onBindingsChanged={() => {}} onProfileChanged={() => {}} /></LangProvider>)
    })
    await act(async () => { await new Promise((r) => setTimeout(r, 50)) })
    const here = location.port || '80'
    expect(el.textContent).toContain(`set to porthole on port 2080 and this page is on port ${here}`)
    expect(el.textContent).not.toContain('isn’t installed')
    window.removeEventListener('message', ext)
    act(() => root.unmount())
  })
})

describe('By Sites', () => {
  /** A fake extension: answers hello with `state`, records each set and answers it. */
  function fakeExt(state: { label: string; profile: string }) {
    const sets: Record<string, unknown>[] = []
    let cur = { ...state }
    const ext = (e: MessageEvent) => {
      if (e.data?.source !== 'porthole-page') return
      if (e.data.type === 'set') {
        sets.push(e.data)
        cur = { label: cur.label, profile: e.data.profile }
      }
      const data = { source: 'porthole-ext', type: 'state', installed: true, ...cur }
      setTimeout(() => window.dispatchEvent(new MessageEvent('message', { data, origin: location.origin, source: window })), 0)
    }
    window.addEventListener('message', ext)
    return { sets, off: () => window.removeEventListener('message', ext) }
  }

  async function render() {
    vi.stubGlobal('fetch', vi.fn(async () => new Response('[]', { status: 200 })))
    const el = document.createElement('div')
    document.body.appendChild(el)
    const root = createRoot(el)
    await act(async () => {
      root.render(<LangProvider><ConnectBrowser profile={profile} browsers={[]} onBindingsChanged={() => {}} onProfileChanged={() => {}} /></LangProvider>)
    })
    await act(async () => { await new Promise((r) => setTimeout(r, 50)) })
    return { el, root }
  }

  it('a By Sites button sends @sites to the extension', async () => {
    const ext = fakeExt({ label: 'Work', profile: '' })
    const { el, root } = await render()
    const btn = Array.from(el.querySelectorAll<HTMLButtonElement>('button')).find((b) => b.textContent === 'By Sites')!
    await act(async () => { btn.click(); await new Promise((r) => setTimeout(r, 50)) })
    expect(ext.sets.map((s) => s.profile)).toEqual(['@sites'])
    ext.off()
    act(() => root.unmount())
  })

  it('says when this Chrome profile goes by Sites', async () => {
    const ext = fakeExt({ label: 'Work', profile: '@sites' })
    const { el, root } = await render()
    expect(el.textContent).toContain('Right now it goes by Sites.')
    expect(Array.from(el.querySelectorAll('button')).some((b) => b.textContent === 'By Sites')).toBe(false)
    expect(Array.from(el.querySelectorAll('button')).some((b) => b.textContent === 'Keep direct')).toBe(true)
    ext.off()
    act(() => root.unmount())
  })
})
