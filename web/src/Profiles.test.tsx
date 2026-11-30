// @vitest-environment happy-dom
import { act } from 'react'
import { createRoot } from 'react-dom/client'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { LangProvider } from './lang'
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
