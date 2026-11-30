// Editing project settings files of editors and AI agents: parse as strict
// JSON, change one thing, write it back with the file's own indentation, line
// endings and final newline (two spaces, LF and a final newline for a new
// file). The rest is re-serialized by JSON.stringify, so numbers are written
// in their shortest form (1.0 → 1, 1e3 → 1000, integers beyond 2^53 lose
// precision) and a repeated key keeps only its last value; the preview diff
// shows any such change before Save. Files with comments, trailing commas or
// a byte-order mark are left for a manual edit.

type Obj = Record<string, unknown>

export type ParseFailure = 'bom' | 'not-json' | 'not-object' | 'not-utf8'

export type EditResult =
  | { ok: true; text: string; changed: boolean }
  | { ok: false; reason: ParseFailure | 'env-not-object' }

const isObj = (v: unknown): v is Obj => v !== null && typeof v === 'object' && !Array.isArray(v)

/** Strict JSON object, or why not. Empty text counts as a new, empty file. */
export function parseSettings(text: string): { ok: true; value: Obj } | { ok: false; reason: ParseFailure } {
  if (text.startsWith('\uFEFF')) return { ok: false, reason: 'bom' }
  if (text.trim() === '') return { ok: true, value: {} }
  let v: unknown
  try {
    v = JSON.parse(text)
  } catch {
    return { ok: false, reason: 'not-json' }
  }
  return isObj(v) ? { ok: true, value: v } : { ok: false, reason: 'not-object' }
}

/** The indentation the file already uses (first indented line), else two spaces. */
export function detectIndent(text: string): string {
  const m = /^([ \t]+)\S/m.exec(text)
  return m ? m[1] : '  '
}

function render(value: Obj, original: string): string {
  const eol = original.includes('\r\n') ? '\r\n' : '\n'
  // JSON.stringify escapes newlines inside strings, so every real newline is a line break
  let text = JSON.stringify(value, null, detectIndent(original))
  if (eol !== '\n') text = text.replace(/\n/g, eol)
  const finalNewline = original.trim() === '' || /\n$/.test(original)
  return finalNewline ? text + eol : text
}

function finish(value: Obj, original: string): EditResult {
  const text = render(value, original)
  // Same data as before: nothing to write, whatever the formatting.
  const before = parseSettings(original)
  const same = before.ok && JSON.stringify(before.value) === JSON.stringify(value)
  return { ok: true, text: same ? original : text, changed: !same }
}

/**
 * Claude Code `settings.local.json`: set the profile's variables in `env`,
 * keeping every other key and the order of existing ones. A new `env`
 * block goes first.
 */
export function mergeClaudeEnv(original: string, env: [string, string][]): EditResult {
  const parsed = parseSettings(original)
  if (!parsed.ok) return parsed
  const obj = parsed.value
  const had = Object.prototype.hasOwnProperty.call(obj, 'env')
  if (had && !isObj(obj.env)) return { ok: false, reason: 'env-not-object' }
  const nextEnv: Obj = had ? { ...(obj.env as Obj) } : {}
  for (const [k, v] of env) nextEnv[k] = v
  const next: Obj = had ? { ...obj, env: nextEnv } : { env: nextEnv, ...obj }
  return finish(next, original)
}

/** The profile's env pairs from the snippets endpoint's `claude_json` ({"env": {...}}), in order. */
export function envFromClaudeSnippet(claudeJson: string): [string, string][] {
  const p = parseSettings(claudeJson)
  if (!p.ok || !isObj(p.value.env)) return []
  return Object.entries(p.value.env).filter((e): e is [string, string] => typeof e[1] === 'string')
}

/** One ticked file: what it held when scanned (null = didn't exist) and what to write. */
export interface SaveItem { key: string; before: string | null; after: string }

/** File access for saveChecked (the File System Access API in the page, a fake in tests). */
export interface SaveIO {
  read(key: string): Promise<string | null>
  write(key: string, text: string): Promise<void>
}

export interface SaveOutcome {
  written: string[]
  /** Changed on disk since the scan: not written, needs a fresh look. */
  changed: string[]
  failed: { key: string; error: string }[]
}

/**
 * Writes each file only if it still holds what the preview was built from;
 * a file edited in the meantime is skipped and reported, never overwritten.
 */
export async function saveChecked(items: SaveItem[], io: SaveIO): Promise<SaveOutcome> {
  const out: SaveOutcome = { written: [], changed: [], failed: [] }
  for (const it of items) {
    try {
      const now = await io.read(it.key)
      if (now !== it.before) {
        out.changed.push(it.key)
        continue
      }
      await io.write(it.key, it.after)
      out.written.push(it.key)
    } catch (e) {
      out.failed.push({ key: it.key, error: (e as Error).message })
    }
  }
  return out
}

/**
 * Strict UTF-8 decoding of a settings file: null when the bytes aren't valid
 * UTF-8 (such a file is left for a manual edit). A byte-order mark is kept.
 */
export function decodeUtf8(bytes: ArrayBuffer | Uint8Array): string | null {
  try {
    return new TextDecoder('utf-8', { fatal: true, ignoreBOM: true }).decode(bytes)
  } catch {
    return null
  }
}
