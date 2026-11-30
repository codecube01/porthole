// Pure pieces of the Connect page: git host validation and commands, and the
// .porthole file the shell hook reads (mirrors internal/cli).

/** Same rule as `porthole git add`: hostname characters, optional :port. */
export const HOST_RE = /^[A-Za-z0-9.-]+(:[0-9]+)?$/

export function isValidHost(host: string): boolean {
  return HOST_RE.test(host)
}

export const gitAddCommand = (host: string, profile: string) => `porthole git add ${host} --tunnel ${profile}`
export const gitRemoveCommand = (host: string) => `porthole git remove ${host}`
export const gitConfigCommand = (host: string, port: number) =>
  `git config --global http.https://${host}.proxy socks5h://127.0.0.1:${port}`

/** Profile names, as the CLI and the extension accept them. */
export const SLUG_RE = /^[a-z0-9][a-z0-9-]{0,30}$/

/** What porthole writes into a folder's .porthole. */
export function dotportholeContent(tunnel: string): string {
  return `tunnel = ${tunnel}\n`
}

/**
 * The tunnel a .porthole file names, or null when it isn't a valid file.
 * Mirrors parseDotfile in internal/cli: `#` comments, blank lines skipped,
 * the first real line must be `tunnel = <slug>` or the older
 * `profile = <slug>` (slug may be quoted).
 */
export function parseDotporthole(text: string): string | null {
  for (const raw of text.split(/\r?\n/)) {
    const hash = raw.indexOf('#')
    const line = (hash >= 0 ? raw.slice(0, hash) : raw).trim()
    if (!line) continue
    const eq = line.indexOf('=')
    const key = eq < 0 ? '' : line.slice(0, eq).trim()
    if (key !== 'tunnel' && key !== 'profile') return null
    let v = line.slice(eq + 1).trim()
    if (v.length >= 2 && (v[0] === '"' || v[0] === "'") && v[v.length - 1] === v[0]) v = v.slice(1, -1)
    return SLUG_RE.test(v) ? v : null
  }
  return null
}

/** A word safe to paste into zsh/bash: as is when plain, else single-quoted. */
export function shellQuote(s: string): string {
  if (s !== '' && /^[A-Za-z0-9_@%+=:,./~-]+$/.test(s) && !s.startsWith('~')) return s
  return `'${s.replace(/'/g, `'\\''`)}'`
}

/** A path for the shell; a leading ~/ stays unquoted so the shell expands it. */
export function shellPath(p: string): string {
  if (p.startsWith('~/')) return p.length === 2 ? '~/' : `~/${shellQuote(p.slice(2))}`
  return shellQuote(p)
}

export const linkCommand = (dir: string, profile: string) =>
  `porthole link ${dir.trim() ? `${shellPath(dir.trim())} ` : ''}--tunnel ${profile}`
export const unlinkCommand = (dir: string) => `porthole unlink ${shellQuote(dir)}`

/** Last path element ("/a/b/" → "b"). */
export function baseName(p: string): string {
  const parts = p.split('/').filter(Boolean)
  return parts[parts.length - 1] ?? p
}

/** A folder the terminal reported (GET /api/folders). */
export interface TerminalFolder { path: string; profile: string; seen_at: string; source?: string }

/** One line of the Choose folders list. */
export type FolderEntry<B> =
  | { kind: 'terminal'; terminal: TerminalFolder; browser?: B }
  | { kind: 'browser'; browser: B }

/**
 * One list from folders linked in this browser (only their name is known) and
 * folders the terminal reported (full path). A browser folder with the same
 * name and profile as a terminal one is taken to be the same folder and shown
 * once, under its full path — but only when that name and profile pick out
 * exactly one folder on each side. Two `web` folders on one tunnel stay apart,
 * so Unlink on a row never removes .porthole from a folder it doesn't show.
 * Terminal folders come first (newest first, as the server sends them), then
 * the browser-only ones.
 */
export function mergeFolders<B extends { name: string; profile: string }>(browser: B[], terminal: TerminalFolder[]): FolderEntry<B>[] {
  const key = (name: string, profile: string) => `${profile}\u0000${name}`
  const count = (keys: string[]) => keys.reduce((m, k) => m.set(k, (m.get(k) ?? 0) + 1), new Map<string, number>())
  const termCount = count(terminal.map((tf) => key(baseName(tf.path), tf.profile)))
  const browserCount = count(browser.map((b) => key(b.name, b.profile)))
  const left = [...browser]
  const out: FolderEntry<B>[] = terminal.map((tf) => {
    const k = key(baseName(tf.path), tf.profile)
    if (tf.profile === '' || termCount.get(k) !== 1 || browserCount.get(k) !== 1) return { kind: 'terminal', terminal: tf }
    const i = left.findIndex((b) => key(b.name, b.profile) === k)
    if (i < 0) return { kind: 'terminal', terminal: tf }
    const [b] = left.splice(i, 1)
    return { kind: 'terminal', terminal: tf, browser: b }
  })
  return [...out, ...left.map((b) => ({ kind: 'browser' as const, browser: b }))]
}
