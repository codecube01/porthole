// Per-viewer UI conveniences in localStorage. Storage can be missing or
// throw (private windows, blocked site data — there even reading the
// window.localStorage property throws, so it is looked up inside the try):
// reads fall back, writes are best effort.

/** The page's localStorage, looked up lazily (call inside a try). */
const local = (): Storage | undefined => globalThis.localStorage

/** Storage keys of the collapsible explanation blocks. */
export const HOWTO_KEY = 'porthole.howto.collapsed'
export const KEYS_HELP_KEY = 'porthole.keys-help.collapsed'

export function readCollapsed(key: string, storage?: Pick<Storage, 'getItem'>): boolean {
  try {
    return (storage ?? local())?.getItem(key) === '1'
  } catch {
    return false
  }
}

export function writeCollapsed(key: string, collapsed: boolean, storage?: Pick<Storage, 'setItem'>): void {
  try {
    (storage ?? local())?.setItem(key, collapsed ? '1' : '0')
  } catch {
    // not remembered; the block still works
  }
}

/** First port of a "1080-1099" range, for examples; 1080 when unknown. */
export function examplePort(range: string | undefined): number {
  const n = Number((range ?? '').split('-')[0])
  return Number.isInteger(n) && n > 0 ? n : 1080
}

/** How a Connect step is done: automatically by porthole or by hand. */
export type StepMode = 'auto' | 'manual'

const stepKey = (step: string) => `porthole.connect.mode.${step}`

/** The last mode picked for a Connect step; Auto when nothing (valid) is stored. */
export function readStepMode(step: string, storage?: Pick<Storage, 'getItem'>): StepMode {
  try {
    return (storage ?? local())?.getItem(stepKey(step)) === 'manual' ? 'manual' : 'auto'
  } catch {
    return 'auto'
  }
}

export function writeStepMode(step: string, mode: StepMode, storage?: Pick<Storage, 'setItem'>): void {
  try {
    (storage ?? local())?.setItem(stepKey(step), mode)
  } catch {
    // not remembered; the switch still works for this visit
  }
}
