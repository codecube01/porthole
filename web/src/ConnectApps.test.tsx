// @vitest-environment happy-dom
import { act } from 'react'
import { createRoot } from 'react-dom/client'
import { describe, expect, it, vi } from 'vitest'
import { LangProvider } from './lang'

;(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true

const dir = (name: string) => ({ name }) as unknown as FileSystemDirectoryHandle
const picks: FileSystemDirectoryHandle[] = []
const failScan = new Set<string>()

vi.mock('./fsAccess', () => ({
  canPickFolders: () => true,
  isEncodingError: () => false,
  pickFolder: async () => picks.shift() ?? null,
  subdir: async (h: FileSystemDirectoryHandle) => {
    if (failScan.has(h.name)) throw new Error('permission lost')
    return dir(`${h.name}/.claude`)
  },
  readText: async () => '{}\n',
  writeText: vi.fn(async () => {}),
}))

const { ProjectSettings } = await import('./ConnectApps')

const click = async (el: Element | null | undefined) => {
  await act(async () => { (el as HTMLElement).click() })
}

describe('project settings', () => {
  it('a project whose scan fails shows nothing of the previous project and cannot save into it', async () => {
    picks.push(dir('alpha'), dir('beta'))
    failScan.add('beta')
    const el = document.createElement('div')
    document.body.appendChild(el)
    const root = createRoot(el)
    await act(async () => {
      root.render(<LangProvider><ProjectSettings profile="work" env={[['HTTPS_PROXY', 'http://127.0.0.1:1080']]} loading={false} /></LangProvider>)
    })
    await click(el.querySelector('button'))
    expect(el.textContent).toContain('alpha')
    expect(el.querySelector('.cx-diffs')).not.toBeNull()

    await click(el.querySelector('button')) // pick another → beta, whose scan fails
    expect(el.querySelector('[role=alert]')?.textContent).toContain('permission lost')
    expect(el.querySelector('.cx-diffs')).toBeNull()
    expect(el.textContent).not.toContain('alpha')
    act(() => root.unmount())
  })
})

describe('project settings while the tunnel settings load', () => {
  it('says it is loading, not that nothing is ticked', async () => {
    picks.push(dir('gamma'))
    const el = document.createElement('div')
    document.body.appendChild(el)
    const root = createRoot(el)
    const view = (loading: boolean) => (
      <LangProvider><ProjectSettings profile="work" env={[['HTTPS_PROXY', 'http://127.0.0.1:1080']]} loading={loading} /></LangProvider>
    )
    await act(async () => { root.render(view(false)) })
    await click(el.querySelector('button'))
    await act(async () => { root.render(view(true)) })
    expect(el.textContent).toContain('Loading…')
    expect(el.textContent).not.toContain('Tick a file to save.')
    act(() => root.unmount())
  })
})
