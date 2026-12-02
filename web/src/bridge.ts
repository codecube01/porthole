// Talking to the porthole browser extension from the page. The extension's
// content script listens for {source:"porthole-page"} messages on this window
// and answers with {source:"porthole-ext", type:"state", ...}. No answer in
// time means the extension isn't installed in this browser profile (or this
// tab was open before it was installed).

import { BY_SITES } from './browsers'

export interface ExtState {
  label: string
  /** Profile this browser profile goes through; "" = direct. */
  profile: string
  /** Why a `set` was refused: label-required, unknown-profile, api-unreachable, no-ports, … */
  error?: string
  /** With error "other-port": the porthole port the extension is set to (not this page's). */
  port?: number
}

/** How long `hello` waits before deciding the extension isn't there. */
export const HELLO_TIMEOUT_MS = 700
/** A `set` makes the extension call porthole, so it gets longer. */
export const SET_TIMEOUT_MS = 5000

/** The extension's state from a window message, or null for anything else. */
export function parseExtMessage(data: unknown): ExtState | null {
  if (!data || typeof data !== 'object') return null
  const d = data as Record<string, unknown>
  if (d.source !== 'porthole-ext' || d.type !== 'state' || d.installed !== true) return null
  const out: ExtState = {
    label: typeof d.label === 'string' ? d.label : '',
    profile: typeof d.profile === 'string' ? d.profile : '',
  }
  if (typeof d.error === 'string' && d.error) out.error = d.error
  if (typeof d.port === 'number' && Number.isInteger(d.port)) out.port = d.port
  return out
}

interface MsgEvent { data: unknown; origin: string; source: unknown }

/** The part of `window` the bridge uses (a fake in tests). */
export interface BridgeWindow {
  location: { origin: string }
  postMessage(message: unknown, targetOrigin: string): void
  addEventListener(type: 'message', fn: (e: MsgEvent) => void): void
  removeEventListener(type: 'message', fn: (e: MsgEvent) => void): void
}

interface Timers {
  setTimeout: (fn: () => void, ms: number) => unknown
  clearTimeout: (id: unknown) => void
}

export interface Bridge {
  /** Current state, or null when nothing answered within HELLO_TIMEOUT_MS. */
  hello(): Promise<ExtState | null>
  /** Route this browser profile through `profile` ("" = direct). Null when nothing answered. */
  set(profile: string, label?: string): Promise<ExtState | null>
  /** Every state message, including ones nobody asked for (the extension sends one on page load). */
  subscribe(fn: (s: ExtState) => void): () => void
  close(): void
}

export function createBridge(win: BridgeWindow, timers: Timers = globalThis as unknown as Timers): Bridge {
  const waiters: { resolve: (s: ExtState | null) => void; timer: unknown; match: (s: ExtState) => boolean }[] = []
  const subs = new Set<(s: ExtState) => void>()

  const onMessage = (e: MsgEvent) => {
    if (e.origin !== win.location.origin) return
    if (e.source !== win) return
    const s = parseExtMessage(e.data)
    if (!s) return
    // The oldest waiting request this state answers gets it; a set ignores
    // states that are not its outcome (a late hello, the page-load state).
    const i = waiters.findIndex((w) => w.match(s))
    if (i >= 0) {
      const [w] = waiters.splice(i, 1)
      timers.clearTimeout(w.timer)
      w.resolve(s)
    }
    subs.forEach((fn) => fn(s))
  }
  win.addEventListener('message', onMessage)

  const request = (msg: Record<string, unknown>, ms: number, match: (s: ExtState) => boolean) =>
    new Promise<ExtState | null>((resolve) => {
      const w = {
        resolve,
        match,
        timer: timers.setTimeout(() => {
          const i = waiters.indexOf(w)
          if (i >= 0) waiters.splice(i, 1)
          resolve(null)
        }, ms),
      }
      waiters.push(w)
      win.postMessage({ source: 'porthole-page', ...msg }, win.location.origin)
    })

  return {
    hello: () => request({ type: 'hello' }, HELLO_TIMEOUT_MS, () => true),
    set: (profile, label) => {
      const msg: Record<string, unknown> = { type: 'set', profile }
      const l = label?.trim()
      if (l) msg.label = l
      return request(msg, SET_TIMEOUT_MS, (s) => s.error !== undefined || s.profile === profile)
    },
    subscribe: (fn) => {
      subs.add(fn)
      return () => subs.delete(fn)
    },
    close: () => {
      win.removeEventListener('message', onMessage)
      for (const w of waiters.splice(0)) {
        timers.clearTimeout(w.timer)
        w.resolve(null)
      }
      subs.clear()
    },
  }
}

/**
 * What the page knows about the extension in this browser profile. `otherPort`:
 * it is installed but set to porthole on another port, so it won't talk to this page.
 */
export type ExtView = 'checking' | 'missing' | 'unresponsive' | { otherPort: number } | { label: string; profile: string }

/**
 * Folds a state message into what the page shows. An error reply never wipes
 * a known label/tunnel (the error itself is shown by whoever asked); an error
 * with nothing known yet means the extension is there but not answering.
 */
export function nextExtView(prev: ExtView, s: ExtState): ExtView {
  if (s.error === 'other-port' && s.port !== undefined) return { otherPort: s.port }
  if (!s.error) return { label: s.label, profile: s.profile }
  if (typeof prev === 'object') return prev
  if (s.label || s.profile) return { label: s.label, profile: s.profile }
  return 'unresponsive'
}

/**
 * After a Sites change: if the extension in this browser profile is on By
 * Sites, set it again — it then fetches the new PAC revision, so Chrome loads
 * the changed rules now instead of from its cache. Other Chrome profiles catch
 * up at the extension's next check-in (5 min). Best effort, never throws.
 */
export async function refreshBySites(win: BridgeWindow = window as unknown as BridgeWindow): Promise<void> {
  const br = createBridge(win)
  try {
    const s = await br.hello()
    if (s && !s.error && s.profile === BY_SITES) await br.set(BY_SITES)
  } finally {
    br.close()
  }
}
