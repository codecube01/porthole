import { describe, expect, it, vi } from 'vitest'
import { createBridge, HELLO_TIMEOUT_MS, nextExtView, parseExtMessage, SET_TIMEOUT_MS, type BridgeWindow } from './bridge'
import {
  baseName, dotportholeContent, gitAddCommand, gitConfigCommand, gitRemoveCommand, isValidHost, linkCommand, mergeFolders, parseDotporthole, shellQuote, unlinkCommand,
} from './connectModel'
import { lineDiff, withContext } from './lineDiff'
import { readStepMode, writeStepMode } from './prefs'
import { decodeUtf8, detectIndent, envFromClaudeSnippet, mergeClaudeEnv, parseSettings, saveChecked, type SaveIO } from './settingsEdit'

const ENV: [string, string][] = [
  ['HTTPS_PROXY', 'http://127.0.0.1:1080'],
  ['NO_PROXY', 'localhost,127.0.0.1'],
]

describe('mergeClaudeEnv', () => {
  it('adds an env block first and keeps the other keys in order', () => {
    const before = '{\n  "permissions": {\n    "allow": ["Bash(ls)"]\n  },\n  "model": "x"\n}\n'
    const r = mergeClaudeEnv(before, ENV)
    expect(r.ok && r.changed).toBe(true)
    if (!r.ok) return
    expect(Object.keys(JSON.parse(r.text))).toEqual(['env', 'permissions', 'model'])
    expect(JSON.parse(r.text).env).toEqual(Object.fromEntries(ENV))
    expect(JSON.parse(r.text).permissions).toEqual({ allow: ['Bash(ls)'] })
    expect(r.text).toMatch(/^\{\n {2}"env": \{\n {4}"HTTPS_PROXY"/)
    expect(r.text.endsWith('}\n')).toBe(true)
  })
  it('merges into an existing env, keeping its other variables and their order', () => {
    const before = JSON.stringify({ env: { FOO: '1', HTTPS_PROXY: 'old' }, other: true }, null, 2)
    const r = mergeClaudeEnv(before, ENV)
    if (!r.ok) throw new Error('not ok')
    const v = JSON.parse(r.text)
    expect(Object.keys(v)).toEqual(['env', 'other'])
    expect(Object.entries(v.env)).toEqual([['FOO', '1'], ['HTTPS_PROXY', 'http://127.0.0.1:1080'], ['NO_PROXY', 'localhost,127.0.0.1']])
  })
  it('is idempotent and reports no change the second time', () => {
    const once = mergeClaudeEnv('{"a":1}', ENV)
    if (!once.ok) throw new Error('not ok')
    const twice = mergeClaudeEnv(once.text, ENV)
    expect(twice).toEqual({ ok: true, text: once.text, changed: false })
  })
  it('starts a new file with two-space JSON', () => {
    const r = mergeClaudeEnv('', ENV)
    expect(r).toEqual({ ok: true, changed: true, text: '{\n  "env": {\n    "HTTPS_PROXY": "http://127.0.0.1:1080",\n    "NO_PROXY": "localhost,127.0.0.1"\n  }\n}\n' })
  })
  it('refuses files that are not strict JSON objects', () => {
    expect(mergeClaudeEnv('{\n  // comment\n  "a": 1\n}', ENV)).toEqual({ ok: false, reason: 'not-json' })
    expect(mergeClaudeEnv('{"a": 1,}', ENV)).toEqual({ ok: false, reason: 'not-json' })
    expect(mergeClaudeEnv('[1]', ENV)).toEqual({ ok: false, reason: 'not-object' })
    expect(mergeClaudeEnv('{"env": "x"}', ENV)).toEqual({ ok: false, reason: 'env-not-object' })
  })
})

describe('mergeClaudeEnv keeps the file indentation', () => {
  it('tabs stay tabs', () => {
    const r = mergeClaudeEnv('{\n\t"a": 1\n}\n', [['X', '1']])
    expect(r).toEqual({ ok: true, changed: true, text: '{\n\t"env": {\n\t\t"X": "1"\n\t},\n\t"a": 1\n}\n' })
  })
})

describe('line endings and byte-order mark', () => {
  it('keeps CRLF line endings', () => {
    const r = mergeClaudeEnv('{\r\n  "a": 1\r\n}\r\n', [['X', '1']])
    expect(r).toEqual({ ok: true, changed: true, text: '{\r\n  "env": {\r\n    "X": "1"\r\n  },\r\n  "a": 1\r\n}\r\n' })
    if (r.ok) expect(mergeClaudeEnv(r.text, [['X', '1']])).toEqual({ ok: true, changed: false, text: r.text })
  })
  it('keeps a missing final newline missing', () => {
    const r = mergeClaudeEnv('{\n  "a": 1\n}', ENV)
    expect(r.ok && r.text.endsWith('}')).toBe(true)
    const crlf = mergeClaudeEnv('{"a": 1}\r\n', ENV)
    expect(crlf.ok && crlf.text.endsWith('}\r\n') && !/[^\r]\n/.test(crlf.text)).toBe(true)
  })
  it('refuses a byte-order mark with its own reason', () => {
    expect(mergeClaudeEnv('\uFEFF{}', ENV)).toEqual({ ok: false, reason: 'bom' })
  })
})

describe('decodeUtf8', () => {
  it('decodes valid UTF-8 (BOM kept) and refuses invalid bytes', () => {
    expect(decodeUtf8(new TextEncoder().encode('{"a": "привет"}'))).toBe('{"a": "привет"}')
    expect(decodeUtf8(new Uint8Array([0xef, 0xbb, 0xbf, 0x7b, 0x7d]))).toBe('\uFEFF{}')
    expect(decodeUtf8(new Uint8Array([0x7b, 0xff, 0x7d]))).toBeNull()
    expect(decodeUtf8(new Uint8Array([0xc3]))).toBeNull() // cut-off sequence
  })
})

describe('saveChecked', () => {
  function disk(files: Record<string, string | null>) {
    const writes: string[] = []
    const io: SaveIO = {
      read: async (k) => files[k] ?? null,
      write: async (k, text) => {
        if (k === 'broken') throw new Error('disk full')
        files[k] = text
        writes.push(k)
      },
    }
    return { io, files, writes }
  }
  it('writes files that still hold what was previewed', async () => {
    const d = disk({ a: '{}\n', b: null })
    const out = await saveChecked([{ key: 'a', before: '{}\n', after: 'A' }, { key: 'b', before: null, after: 'B' }], d.io)
    expect(out).toEqual({ written: ['a', 'b'], changed: [], failed: [] })
    expect(d.files).toEqual({ a: 'A', b: 'B' })
  })
  it('never overwrites a file edited after the scan', async () => {
    const d = disk({ a: '{"edited": true}\n', b: '{}', c: 'appeared' })
    const out = await saveChecked([
      { key: 'a', before: '{}\n', after: 'A' },
      { key: 'b', before: '{}', after: 'B' },
      { key: 'c', before: null, after: 'C' },
    ], d.io)
    expect(out).toEqual({ written: ['b'], changed: ['a', 'c'], failed: [] })
    expect(d.files.a).toBe('{"edited": true}\n')
    expect(d.files.c).toBe('appeared')
  })
  it('reports a failed write and carries on', async () => {
    const d = disk({ broken: '', ok: '' })
    const out = await saveChecked([{ key: 'broken', before: '', after: 'x' }, { key: 'ok', before: '', after: 'y' }], d.io)
    expect(out).toEqual({ written: ['ok'], changed: [], failed: [{ key: 'broken', error: 'disk full' }] })
  })
})

describe('settings helpers', () => {
  it('parses empty text as a new file', () => {
    expect(parseSettings('  \n')).toEqual({ ok: true, value: {} })
  })
  it('detects indentation', () => {
    expect(detectIndent('{\n    "a": 1\n}')).toBe('    ')
    expect(detectIndent('{"a":1}')).toBe('  ')
  })
  it('reads env pairs from the claude_json snippet in order', () => {
    expect(envFromClaudeSnippet('{\n  "env": {\n    "b": "2",\n    "a": "1"\n  }\n}')).toEqual([['b', '2'], ['a', '1']])
    expect(envFromClaudeSnippet('junk')).toEqual([])
  })
})

describe('lineDiff', () => {
  it('marks added and removed lines', () => {
    expect(lineDiff('a\nb\nc\n', 'a\nx\nc\n')).toEqual([
      { kind: 'same', text: 'a' }, { kind: 'del', text: 'b' }, { kind: 'add', text: 'x' }, { kind: 'same', text: 'c' },
    ])
  })
  it('treats a new file as all additions and equal text as unchanged', () => {
    expect(lineDiff('', 'a\nb')).toEqual([{ kind: 'add', text: 'a' }, { kind: 'add', text: 'b' }])
    expect(lineDiff('a\n', 'a\n')).toEqual([{ kind: 'same', text: 'a' }])
  })
  it('folds long unchanged runs', () => {
    const before = ['1', '2', '3', '4', '5', '6', '7', '8'].join('\n')
    const after = ['1', '2', '3', '4', '5', '6', '7', 'X'].join('\n')
    expect(withContext(lineDiff(before, after), 2)).toEqual([
      { kind: 'skip', count: 5 }, { kind: 'same', text: '6' }, { kind: 'same', text: '7' },
      { kind: 'del', text: '8' }, { kind: 'add', text: 'X' },
    ])
  })
})

describe('git host', () => {
  it('validates like the CLI', () => {
    for (const ok of ['git.example.com', 'example.com:8443', 'a-b.c', 'localhost']) expect(isValidHost(ok)).toBe(true)
    for (const bad of ['', 'https://x.com', 'x.com/path', 'a b', 'x.com:', 'x.com:80a', 'ex;rm']) expect(isValidHost(bad)).toBe(false)
  })
  it('builds the commands', () => {
    expect(gitAddCommand('git.example.com', 'work')).toBe('porthole git add git.example.com --tunnel work')
    expect(gitRemoveCommand('git.example.com')).toBe('porthole git remove git.example.com')
    expect(gitConfigCommand('git.example.com', 1080)).toBe('git config --global http.https://git.example.com.proxy socks5h://127.0.0.1:1080')
  })
})

describe('.porthole', () => {
  it('round-trips', () => {
    expect(dotportholeContent('work')).toBe('tunnel = work\n')
    expect(parseDotporthole(dotportholeContent('work'))).toBe('work')
  })
  it('reads tunnel = and the older profile =', () => {
    expect(parseDotporthole('tunnel = work\n')).toBe('work')
    expect(parseDotporthole('profile = work\n')).toBe('work')
    expect(parseDotporthole('# old\ntunnel="client-b"')).toBe('client-b')
    expect(parseDotporthole('tunnels = work')).toBeNull()
    expect(parseDotporthole('\uFEFFtunnel = work\n')).toBe('work') // same as the CLI
  })
  it('reads the formats the CLI reads', () => {
    expect(parseDotporthole('# folder\n\n  profile="client-b"  # note\n')).toBe('client-b')
    expect(parseDotporthole("profile = 'x1'")).toBe('x1')
    expect(parseDotporthole('profile=work\r\n')).toBe('work')
  })
  it('rejects what the CLI rejects', () => {
    expect(parseDotporthole('')).toBeNull()
    expect(parseDotporthole('name = work')).toBeNull()
    expect(parseDotporthole('profile = Work')).toBeNull()
    expect(parseDotporthole('garbage')).toBeNull()
  })
})

describe('step mode', () => {
  const memory = () => {
    const m = new Map<string, string>()
    return { getItem: (k: string) => m.get(k) ?? null, setItem: (k: string, v: string) => void m.set(k, v) }
  }
  it('defaults to auto and remembers per step', () => {
    const s = memory()
    expect(readStepMode('git', s)).toBe('auto')
    writeStepMode('git', 'manual', s)
    expect(readStepMode('git', s)).toBe('manual')
    expect(readStepMode('folders', s)).toBe('auto')
    s.setItem('porthole.connect.mode.folders', 'junk')
    expect(readStepMode('folders', s)).toBe('auto')
  })
  it('survives storage that throws', () => {
    const broken = { getItem: () => { throw new Error('x') }, setItem: () => { throw new Error('x') } }
    expect(readStepMode('git', broken)).toBe('auto')
    expect(() => writeStepMode('git', 'manual', broken)).not.toThrow()
  })
})

describe('extension bridge', () => {
  type Fn = (e: { data: unknown; origin: string; source: unknown }) => void
  function fakeWindow() {
    const listeners = new Set<Fn>()
    const posted: unknown[] = []
    const win: BridgeWindow & { posted: unknown[]; deliver: (data: unknown, origin?: string, source?: unknown) => void; listeners: Set<Fn> } = {
      location: { origin: 'http://127.0.0.1:2080' },
      posted,
      listeners,
      postMessage: (m) => void posted.push(m),
      addEventListener: (_t, fn) => void listeners.add(fn),
      removeEventListener: (_t, fn) => void listeners.delete(fn),
      deliver: (data, origin = 'http://127.0.0.1:2080', source = win) => listeners.forEach((fn) => fn({ data, origin, source })),
    }
    return win
  }
  const state = (extra: Record<string, unknown> = {}) => ({ source: 'porthole-ext', type: 'state', installed: true, label: 'home', profile: '', ...extra })

  it('parses only extension state messages', () => {
    expect(parseExtMessage(state({ profile: 'work' }))).toEqual({ label: 'home', profile: 'work' })
    expect(parseExtMessage(state({ error: 'label-required' }))).toEqual({ label: 'home', profile: '', error: 'label-required' })
    expect(parseExtMessage(state({ error: 'other-port', port: 2080 }))).toEqual({ label: 'home', profile: '', error: 'other-port', port: 2080 })
    expect(parseExtMessage(state({ error: 'other-port', port: '2080' }))).toEqual({ label: 'home', profile: '', error: 'other-port' })
    expect(parseExtMessage({ source: 'porthole-page', type: 'hello' })).toBeNull()
    expect(parseExtMessage({ source: 'porthole-ext', type: 'state' })).toBeNull()
    expect(parseExtMessage(null)).toBeNull()
    expect(parseExtMessage('x')).toBeNull()
  })

  it('hello resolves with the answer, set sends profile and label', async () => {
    vi.useFakeTimers()
    const win = fakeWindow()
    const b = createBridge(win)
    const hello = b.hello()
    expect(win.posted).toEqual([{ source: 'porthole-page', type: 'hello' }])
    win.deliver(state())
    await expect(hello).resolves.toEqual({ label: 'home', profile: '' })

    const set = b.set('work', '  laptop ')
    expect(win.posted[1]).toEqual({ source: 'porthole-page', type: 'set', profile: 'work', label: 'laptop' })
    win.deliver(state({ label: 'laptop', profile: 'work' }))
    await expect(set).resolves.toEqual({ label: 'laptop', profile: 'work' })

    b.set('', '')
    expect(win.posted[2]).toEqual({ source: 'porthole-page', type: 'set', profile: '' })
    b.close()
    vi.useRealTimers()
  })

  it('set resolves only on its own outcome: the requested profile or an error', async () => {
    vi.useFakeTimers()
    const win = fakeWindow()
    const b = createBridge(win)
    let got: unknown = 'pending'
    const set = b.set('work').then((v) => { got = v; return v })
    win.deliver(state({ profile: '' })) // a late hello / page-load state
    await Promise.resolve()
    expect(got).toBe('pending')
    win.deliver(state({ profile: 'work' }))
    await expect(set).resolves.toEqual({ label: 'home', profile: 'work' })

    const refused = b.set('work', '')
    win.deliver(state({ profile: '', error: 'label-required' }))
    await expect(refused).resolves.toEqual({ label: 'home', profile: '', error: 'label-required' })

    const direct = b.set('')
    win.deliver(state({ profile: 'work' })) // not the outcome of going direct
    win.deliver(state({ profile: '' }))
    await expect(direct).resolves.toEqual({ label: 'home', profile: '' })

    const lost = b.set('client-b')
    win.deliver(state({ profile: 'work' }))
    vi.advanceTimersByTime(SET_TIMEOUT_MS)
    await expect(lost).resolves.toBeNull()
    b.close()
    vi.useRealTimers()
  })

  it('hello gives null when nothing answers in time; set waits longer', async () => {
    vi.useFakeTimers()
    const win = fakeWindow()
    const b = createBridge(win)
    const hello = b.hello()
    vi.advanceTimersByTime(HELLO_TIMEOUT_MS)
    await expect(hello).resolves.toBeNull()

    let settled = false
    const set = b.set('work').then((v) => { settled = true; return v })
    vi.advanceTimersByTime(HELLO_TIMEOUT_MS)
    await Promise.resolve()
    expect(settled).toBe(false)
    vi.advanceTimersByTime(SET_TIMEOUT_MS)
    await expect(set).resolves.toBeNull()
    b.close()
    vi.useRealTimers()
  })

  it('ignores other origins and sources, tells subscribers about unsolicited state, and cleans up', async () => {
    vi.useFakeTimers()
    const win = fakeWindow()
    const b = createBridge(win)
    const seen: unknown[] = []
    b.subscribe((s) => seen.push(s))
    const hello = b.hello()
    win.deliver(state({ profile: 'evil' }), 'http://evil.example')
    win.deliver(state({ profile: 'evil' }), undefined, {})
    win.deliver(state({ profile: 'evil' }), undefined, null)
    win.deliver(state({ profile: 'work' }))
    await expect(hello).resolves.toEqual({ label: 'home', profile: 'work' })
    win.deliver(state({ profile: '' })) // nobody asked
    expect(seen).toEqual([{ label: 'home', profile: 'work' }, { label: 'home', profile: '' }])

    const pending = b.hello()
    b.close()
    await expect(pending).resolves.toBeNull()
    expect(win.listeners.size).toBe(0)
    vi.useRealTimers()
  })
})

describe('folder list merge', () => {
  const tf = (path: string, profile = 'office') => ({ path, profile, seen_at: '2026-11-30T12:00:00Z', source: 'terminal' })
  const br = (name: string, profile = 'office') => ({ name, profile })
  it('shows a browser folder matching a terminal one once, under the full path', () => {
    const out = mergeFolders([br('acme-api'), br('notes', 'client-b')], [tf('/Users/me/code/acme-api'), tf('/Users/me/code/web')])
    expect(out).toEqual([
      { kind: 'terminal', terminal: tf('/Users/me/code/acme-api'), browser: br('acme-api') },
      { kind: 'terminal', terminal: tf('/Users/me/code/web') },
      { kind: 'browser', browser: br('notes', 'client-b') },
    ])
  })
  it('does not merge on a different profile, an unknown profile, or twice', () => {
    expect(mergeFolders([br('acme', 'client-b')], [tf('/x/acme')]).map((e) => e.kind)).toEqual(['terminal', 'browser'])
    expect(mergeFolders([br('acme', '')], [tf('/x/acme')]).map((e) => e.kind)).toEqual(['terminal', 'browser'])
  })
  it('does not merge when the name is ambiguous: Unlink must not hit another folder', () => {
    // two terminal folders with the same name and tunnel: the browser one may be either
    const twoTerminal = mergeFolders([br('web')], [tf('/a/web'), tf('/b/web')])
    expect(twoTerminal.map((e) => e.kind)).toEqual(['terminal', 'terminal', 'browser'])
    expect(twoTerminal.some((e) => e.kind === 'terminal' && e.browser)).toBe(false)
    // two browser folders with the same name and tunnel: same
    const twoBrowser = mergeFolders([br('web'), br('web')], [tf('/a/web')])
    expect(twoBrowser.map((e) => e.kind)).toEqual(['terminal', 'browser', 'browser'])
    // the same name on another tunnel does not make it ambiguous
    expect(mergeFolders([br('web')], [tf('/a/web'), tf('/b/web', 'other')])[0]).toMatchObject({ terminal: tf('/a/web'), browser: br('web') })
  })
  it('handles empty sides and trailing slashes', () => {
    expect(mergeFolders([], [])).toEqual([])
    expect(baseName('/a/b/')).toBe('b')
    expect(mergeFolders([br('b')], [tf('/a/b/')])[0]).toMatchObject({ kind: 'terminal', browser: br('b') })
  })
})

describe('link commands', () => {
  it('quotes paths only when needed', () => {
    expect(shellQuote('/Users/me/code/acme-api')).toBe('/Users/me/code/acme-api')
    expect(shellQuote('/Users/me/My Projects')).toBe("'/Users/me/My Projects'")
    expect(shellQuote("/tmp/it's")).toBe("'/tmp/it'\\''s'")
    expect(shellQuote('/a/$(rm -rf)')).toBe("'/a/$(rm -rf)'")
    expect(shellQuote('~/code')).toBe("'~/code'")
    expect(linkCommand('', 'office')).toBe('porthole link --tunnel office')
    expect(linkCommand(' /x/y ', 'office')).toBe('porthole link /x/y --tunnel office')
    expect(linkCommand('~/code/My App', 'office')).toBe("porthole link ~/'code/My App' --tunnel office")
    expect(linkCommand('~/code', 'office')).toBe('porthole link ~/code --tunnel office')
    expect(unlinkCommand('/Users/me/My Projects')).toBe("porthole unlink '/Users/me/My Projects'")
  })
})

describe('extension view', () => {
  it('an error reply keeps the known label and tunnel', () => {
    const known = { label: 'work', profile: 'office' }
    expect(nextExtView(known, { label: '', profile: '', error: 'extension-unavailable' })).toBe(known)
    expect(nextExtView(known, { label: 'work', profile: '' })).toEqual({ label: 'work', profile: '' })
  })
  it('an error with nothing known: use what it carries, else not responding', () => {
    expect(nextExtView('checking', { label: 'work', profile: 'office', error: 'api-unreachable' })).toEqual({ label: 'work', profile: 'office' })
    expect(nextExtView('checking', { label: '', profile: '', error: 'extension-unavailable' })).toBe('unresponsive')
    expect(nextExtView('missing', { label: '', profile: '', error: 'x' })).toBe('unresponsive')
    expect(nextExtView('unresponsive', { label: 'a', profile: '' })).toEqual({ label: 'a', profile: '' })
  })
  it('other-port: installed but set to porthole on another port', () => {
    expect(nextExtView('checking', { label: '', profile: '', error: 'other-port', port: 2080 })).toEqual({ otherPort: 2080 })
    // without the port it is just an unexplained error
    expect(nextExtView('checking', { label: '', profile: '', error: 'other-port' })).toBe('unresponsive')
  })
})
