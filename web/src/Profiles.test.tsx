// @vitest-environment happy-dom
import { act } from 'react'
import { createRoot } from 'react-dom/client'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { LangProvider } from './lang'
import { ProfileEditor } from './ProfileEditor'
import { Profiles } from './Profiles'

;(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true

afterEach(() => {
  vi.useRealTimers()
  vi.unstubAllGlobals()
})

describe('Tunnels page polling', () => {
  // App polls the setup data itself every 15 s; the page's own refresh must
  // not trigger a second full reload through onChanged.
  it('the periodic refresh does not call onChanged', async () => {
    vi.useFakeTimers()
    vi.stubGlobal('fetch', vi.fn(async () => new Response('[]', { status: 200 })))
    const onChanged = vi.fn()
    const nav = { showKeys() {}, addKey() {}, newProfile() {}, showLogs() {}, connect() {}, showApps() {} }
    const el = document.createElement('div')
    document.body.appendChild(el)
    const root = createRoot(el)
    await act(async () => {
      root.render(<LangProvider><Profiles meta={null} nav={nav} onChanged={onChanged} startNew={false} onStartedNew={() => {}} /></LangProvider>)
    })
    const first = onChanged.mock.calls.length
    await act(async () => { await vi.advanceTimersByTimeAsync(31_000) })
    expect(onChanged.mock.calls.length).toBe(first)
    act(() => root.unmount())
  })
})

describe('deleting a tunnel with sites', () => {
  it('the confirmation says how many sites it unbinds', async () => {
    vi.stubGlobal('fetch', vi.fn(async () => new Response('[]', { status: 200 })))
    const profile = {
      name: 'work', ports: [1080], mode: 'node' as const, nodes: [], expected_ip: [], no_proxy: [], launch: {}, warnings: [],
      status: { state: 'ok' as const, ip: '', latency_ms: 0, error: '', hint: '', current_node: '', checked_at: '' },
    }
    const el = document.createElement('div')
    document.body.appendChild(el)
    const root = createRoot(el)
    await act(async () => {
      root.render(<LangProvider><ProfileEditor profile={profile} meta={null} siteCount={2} onClose={() => {}} onSaved={() => {}} onDeleted={() => {}} onAddKey={() => {}} /></LangProvider>)
    })
    const del = Array.from(document.querySelectorAll<HTMLButtonElement>('button')).find((b) => b.textContent === 'Delete tunnel')!
    await act(async () => del.click())
    expect(document.querySelector('.confirm')?.textContent).toContain('Its 2 sites will go the way all other sites go.')
    act(() => root.unmount())
    el.remove()
  })
})
