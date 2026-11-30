import { describe, expect, it } from 'vitest'
import { examplePort, HOWTO_KEY, KEYS_HELP_KEY, readCollapsed, writeCollapsed } from './prefs'

function memory() {
  const m = new Map<string, string>()
  return { getItem: (k: string) => m.get(k) ?? null, setItem: (k: string, v: string) => void m.set(k, v) }
}
const broken = {
  getItem: () => { throw new Error('denied') },
  setItem: () => { throw new Error('denied') },
}

describe('collapsed state of explanation blocks', () => {
  it('round-trips through storage, each block under its own key', () => {
    const s = memory()
    expect(readCollapsed(HOWTO_KEY, s)).toBe(false)
    writeCollapsed(HOWTO_KEY, true, s)
    expect(readCollapsed(HOWTO_KEY, s)).toBe(true)
    expect(readCollapsed(KEYS_HELP_KEY, s)).toBe(false)
    writeCollapsed(HOWTO_KEY, false, s)
    expect(readCollapsed(HOWTO_KEY, s)).toBe(false)
  })
  it('survives storage that throws or is missing', () => {
    expect(readCollapsed(HOWTO_KEY, broken)).toBe(false)
    expect(() => writeCollapsed(HOWTO_KEY, true, broken)).not.toThrow()
    expect(readCollapsed(HOWTO_KEY, undefined)).toBe(false)
  })
})

describe('examplePort', () => {
  it('takes the start of the range', () => {
    expect(examplePort('1180-1199')).toBe(1180)
    expect(examplePort(undefined)).toBe(1080)
    expect(examplePort('junk')).toBe(1080)
  })
})

describe('blocked site data', () => {
  // With site data blocked, merely reading window.localStorage throws.
  it('reading the localStorage property itself throws: defaults, no crash', async () => {
    const { readStepMode, writeStepMode } = await import('./prefs')
    const saved = Object.getOwnPropertyDescriptor(globalThis, 'localStorage')
    Object.defineProperty(globalThis, 'localStorage', {
      configurable: true,
      get() { throw new Error('SecurityError: access denied') },
    })
    try {
      expect(readCollapsed(HOWTO_KEY)).toBe(false)
      expect(() => writeCollapsed(HOWTO_KEY, true)).not.toThrow()
      expect(readStepMode('folders')).toBe('auto')
      expect(() => writeStepMode('folders', 'manual')).not.toThrow()
    } finally {
      if (saved) Object.defineProperty(globalThis, 'localStorage', saved)
      else delete (globalThis as { localStorage?: unknown }).localStorage
    }
  })
})
