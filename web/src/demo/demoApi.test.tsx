// @vitest-environment happy-dom
import { act } from 'react'
import { createRoot } from 'react-dom/client'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { App } from '../App'
import { LangProvider } from '../lang'
import { demoFetch } from './demoApi'

;(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true

afterEach(() => vi.unstubAllGlobals())

describe('demo API', () => {
  it('answers every request the UI makes and shows the demo tunnels', async () => {
    const seen: { path: string; status: number }[] = []
    vi.stubGlobal('fetch', async (input: string, init?: RequestInit) => {
      const res = await demoFetch(input, init)
      seen.push({ path: input, status: res.status })
      return res
    })
    const el = document.createElement('div')
    document.body.appendChild(el)
    const root = createRoot(el)
    await act(async () => {
      root.render(<LangProvider><App /></LangProvider>)
    })
    await act(async () => { await new Promise((r) => setTimeout(r, 50)) })

    const names = Array.from(el.querySelectorAll('.item-name')).map((h) => h.textContent)
    expect(names).toEqual(['work', 'client-acme', 'research', 'home-lab'])
    expect(seen.length).toBeGreaterThan(0)
    expect(seen.filter((r) => r.status !== 200)).toEqual([])
    act(() => root.unmount())
  })

  it('uses documentation-only addresses', async () => {
    const res = await demoFetch('/api/profiles')
    const ips = ((await res.json()) as { status: { ip: string } }[]).map((p) => p.status.ip)
    for (const ip of ips) expect(ip).toMatch(/^(192\.0\.2|198\.51\.100|203\.0\.113)\./)
  })
})
