// The setup path in the top navigation: Keys → Tunnels → Apps, each with a
// one-line live status. Pure: everything comes in as data.
import { bindingsFor } from './browsers'
import type { Dict } from './i18n'
import type { BrowserBinding, FolderMark, Profile, SitesView, Source } from './types'

export type StageId = 'Keys' | 'Tunnels' | 'Apps'

export interface StageStatus {
  done: boolean
  /** The step before isn't done: shown muted, `text` says what to do first. */
  blocked: boolean
  text: string
  tone: 'ok' | 'warn' | 'bad' | 'todo'
}

export interface SetupData {
  sources: Source[] | null
  profiles: Profile[] | null
  browsers: BrowserBinding[]
  /** Folders the terminal reported (GET /api/folders). */
  folders: FolderMark[]
  /** Tunnels named by folders linked in this browser whose .porthole could be read. */
  browserFolders?: string[]
  hookSeenAt: string
  /** GET /api/sites; null until loaded. */
  sites?: SitesView | null
}

type GroupData = Pick<SetupData, 'browsers' | 'folders' | 'hookSeenAt' | 'browserFolders' | 'sites'>

/** The order groups are listed in. */
const GROUPS = ['terminal', 'browser', 'sites'] as const

/**
 * The app groups connected to a tunnel that porthole can see (editors and
 * other apps it can't). Terminal: the hook has been heard from (hook_seen_at,
 * which also counts folders the hook reported, so it survives restarts) and
 * the tunnel has a linked folder — reported by the terminal or `porthole
 * link`, or linked in this browser with a readable .porthole.
 */
export function appGroups(tunnel: string, d: GroupData, now: number = Date.now()) {
  return {
    terminal: d.hookSeenAt !== '' && (d.folders.some((f) => f.profile === tunnel) || (d.browserFolders ?? []).includes(tunnel)),
    browser: bindingsFor(tunnel, d.browsers, now).length > 0,
    // sites: the tunnel has site rules and something (macOS, a browser) has fetched the PAC
    sites: !!d.sites?.pac_seen_at && d.sites.sites.some((s) => s.profile === tunnel),
  }
}

/** Worst first: what the Tunnels step reports when no tunnel works. */
const SEVERITY = ['core_down', 'down', 'wrong_ip'] as const

/** Group names connected to the tunnel, in a fixed order (terminal, browser, sites). */
export function connectedNames(tunnel: string, d: GroupData, t: Dict, now: number = Date.now()): string[] {
  const g = appGroups(tunnel, d, now)
  return GROUPS.filter((k) => g[k]).map((k) => t.nav.groups[k])
}

export function pathStatus(d: SetupData, selected: string, t: Dict, now: number = Date.now()): Record<StageId, StageStatus> {
  const n = t.nav
  const sources = d.sources ?? []
  const servers = sources.reduce((sum, s) => sum + s.nodes.length, 0)
  let keys: StageStatus
  if (sources.length === 0) keys = { done: false, blocked: false, text: n.keysNone, tone: 'todo' }
  else if (servers === 0) keys = { done: false, blocked: false, text: n.keysNoServers, tone: 'warn' }
  else keys = { done: true, blocked: false, text: n.keysDone(sources.length, servers), tone: 'ok' }

  const profiles = d.profiles ?? []
  let tunnels: StageStatus
  if (profiles.length === 0) {
    tunnels = keys.done
      ? { done: false, blocked: false, text: n.tunnelsNone, tone: 'todo' }
      : { done: false, blocked: true, text: sources.length ? n.needServers : n.needKey, tone: 'todo' }
  } else {
    const ok = profiles.filter((p) => p.status.state === 'ok')
    const worst = SEVERITY.find((st) => profiles.some((p) => p.status.state === st))
    const bad = worst ? profiles.filter((p) => p.status.state === worst) : []
    if (ok.length === 1) tunnels = { done: true, blocked: false, text: n.tunnelOk(ok[0].name), tone: 'ok' }
    else if (ok.length > 1) tunnels = { done: true, blocked: false, text: n.tunnelsOk(ok.length), tone: 'ok' }
    else if (worst === 'core_down') tunnels = { done: false, blocked: false, text: n.coreDown, tone: 'bad' }
    else if (worst === 'down') {
      tunnels = { done: false, blocked: false, text: bad.length === 1 ? n.tunnelBad(bad[0].name) : n.tunnelsBad(bad.length), tone: 'bad' }
    } else if (worst === 'wrong_ip') {
      tunnels = { done: false, blocked: false, text: bad.length === 1 ? n.tunnelWrongIp(bad[0].name) : n.tunnelsWrongIp(bad.length), tone: 'warn' }
    } else tunnels = { done: false, blocked: false, text: n.checking, tone: 'todo' }
  }

  let apps: StageStatus
  const known = profiles.find((p) => p.name === selected)?.name ?? (profiles.length === 1 ? profiles[0].name : '')
  if (profiles.length === 0) apps = { done: false, blocked: true, text: n.needTunnel, tone: 'todo' }
  else if (known) {
    // one tunnel in focus: name it
    const names = connectedNames(known, d, t, now)
    apps = names.length
      ? { done: true, blocked: false, text: n.appsFor(known, n.appsDone(names.join(', '))), tone: 'ok' }
      : { done: false, blocked: false, text: n.appsFor(known, n.appsNoneFor), tone: 'todo' }
  } else {
    // several tunnels, none picked yet: each group with the tunnels it goes through
    const by = GROUPS.map((k) => {
      const ts = profiles.filter((p) => appGroups(p.name, d, now)[k]).map((p) => p.name)
      return ts.length ? n.appsIn(n.groups[k], ts.join(', ')) : ''
    }).filter(Boolean)
    apps = by.length
      ? { done: true, blocked: false, text: n.appsDone(by.join(', ')), tone: 'ok' }
      : { done: false, blocked: false, text: n.appsNone, tone: 'todo' }
  }
  return { Keys: keys, Tunnels: tunnels, Apps: apps }
}

/** "In use" on the Sites tab: the PAC was fetched within this. */
export const PAC_IN_USE_MS = 7 * 86_400_000

/** True when the PAC was fetched within PAC_IN_USE_MS. */
export function pacInUse(v: SitesView | null, now: number = Date.now()): boolean {
  const at = v?.pac_seen_at ? Date.parse(v.pac_seen_at) : NaN
  return !Number.isNaN(at) && now - at < PAC_IN_USE_MS
}

/** The Sites tab's one-line status: "Not set up", "3 sites", "3 sites · in use"; "" while loading. */
export function sitesStatus(v: SitesView | null, t: Dict, now: number = Date.now()): string {
  if (!v) return ''
  const n = v.sites.length
  if (n === 0) return t.nav.sitesNone
  return pacInUse(v, now) ? t.nav.sitesInUse(n) : t.nav.sitesCount(n)
}
