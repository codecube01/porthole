import { useCallback, useEffect, useId, useRef, useState, type ReactNode } from 'react'
import { getBrowsers, getConnections, getFolders, getProfiles, getSnippets, getSources } from './api'
import { bindingsFor } from './browsers'
import { ConnectApps } from './ConnectApps'
import { ConnectBrowser } from './ConnectBrowser'
import { ConnectFolders } from './ConnectFolders'
import { Source } from './ConnectStep'
import { friendlyError } from './errors'
import { linkedFolderTunnels } from './fsAccess'
import { useT } from './lang'
import { latestGuard } from './latest'
import { Next } from './Next'
import { appGroups, connectedNames } from './pathStatus'
import { buildRoute } from './routeModel'
import { statusLabel } from './status'
import type { BrowserBinding, FolderMark, Meta, Profile, ProfileConns, SitesView, Snippets, Source as KeySource } from './types'

const REFRESH_MS = 15000
const CONNS_MS = 5000
const visible = () => document.visibilityState === 'visible'

/** ports — server — porthole — exit, on one line next to the profile picker. */
function CompactRoute({ p, sources }: { p: Profile; sources: KeySource[] | null }) {
  const { t } = useT()
  const m = buildRoute(p, sources, t)
  return (
    <div className="cx-route" role="group" aria-label={t.route.of(p.name)}>
      <span className="mono"><span className="sr-only">{t.route.localPorts}</span>{m.ports.join(' ')}</span>
      <span className="cx-line" aria-hidden="true" />
      <span><span className="sr-only">{t.route.server}</span>{m.hop.label}{m.hop.protocol && <span className="proto">{m.hop.protocol}</span>}</span>
      <span className="cx-line" aria-hidden="true" />
      <span className={`porthole small ${m.tone}`} role="img" aria-label={statusLabel(p.status.state, t)} />
      <span className={m.exitIsIp ? 'mono' : undefined}><span className="sr-only">{t.route.exit}</span>{m.exit}</span>
    </div>
  )
}

/** Live connections of the profile: count and the first few hosts. */
function Check({ name, onOpenProfiles }: { name: string; onOpenProfiles: () => void }) {
  const { t } = useT()
  const c = t.connect.check
  const [data, setData] = useState<ProfileConns | null>(null)
  const guard = useRef(latestGuard())
  const load = useCallback(() => {
    if (!visible()) return
    const id = guard.current.next()
    getConnections(name).then(
      (d) => { if (guard.current.isLatest(id)) setData(d) },
      () => { if (guard.current.isLatest(id)) setData({ count: 0, upload: 0, download: 0, groups: [], unavailable: true }) },
    )
  }, [name])
  useEffect(() => {
    setData(null)
    load()
    const timer = setInterval(load, CONNS_MS)
    const onVis = () => { if (visible()) load() }
    document.addEventListener('visibilitychange', onVis)
    return () => {
      clearInterval(timer)
      document.removeEventListener('visibilitychange', onVis)
    }
  }, [load])

  const p = <strong>{name}</strong>
  let line: ReactNode = t.common.loading
  if (data?.unavailable) line = t.conns.unavailable
  else if (data && !data.count) line = c.none(p)
  else if (data) {
    const top = (data.groups ?? []).map((g) => g.domain)
    const shown = top.slice(0, 3)
    const rest = top.length - shown.length + (data.more ?? 0)
    const parts: ReactNode[] = []
    shown.forEach((h, i) => {
      if (i > 0) parts.push(rest === 0 && i === shown.length - 1 ? c.and : ', ')
      parts.push(<span key={h} className="mono">{h}</span>)
    })
    if (rest > 0) parts.push(` ${t.conns.more(rest)}`)
    line = c.now(data.count, p, parts)
  }
  return (
    <>
      <p className="cx-live" aria-live="polite">{line}</p>
      <div><button type="button" className="btn" onClick={onOpenProfiles}>{c.open}</button></div>
    </>
  )
}

const scrollTo = (id: string) => {
  const el = document.getElementById(id)?.closest('section') ?? document.getElementById(id)
  const smooth = !globalThis.matchMedia?.('(prefers-reduced-motion: reduce)').matches
  el?.scrollIntoView?.({ behavior: smooth ? 'smooth' : 'auto', block: 'start' })
}

/** The three app groups with what is connected to this tunnel; a row jumps to its section. */
function Summary({ name, browsers, folders, browserFolders, hookSeen }: { name: string; browsers: BrowserBinding[]; folders: FolderMark[]; browserFolders: string[]; hookSeen: string }) {
  const { t } = useT()
  const c = t.connect
  const g = appGroups(name, { browsers, folders, browserFolders, hookSeenAt: hookSeen })
  const mineFolders = folders.filter((f) => f.profile === name).map((f) => f.path)
  const mineBrowsers = bindingsFor(name, browsers).map((b) => b.label)
  const list = (items: string[]) => (
    <>{items.slice(0, 2).map((x, i) => <span key={x}>{i > 0 && ', '}<span className="mono">{x}</span></span>)}{items.length > 2 && ` ${t.conns.more(items.length - 2)}`}</>
  )
  const rows = [
    {
      id: 'cx-folders', title: c.sumTerminal, covers: c.sumTerminalCovers, text: c.sumTerminalText,
      now: mineFolders.length ? list(mineFolders) : !hookSeen ? c.sumNoHook : null, state: g.terminal ? 'ok' : 'todo',
    },
    { id: 'cx-browser', title: c.sumBrowser, covers: c.sumBrowserCovers, text: c.sumBrowserText, now: mineBrowsers.length ? list(mineBrowsers) : null, state: g.browser ? 'ok' : 'todo' },
    { id: 'cx-apps', title: c.sumPrograms, covers: c.sumProgramsCovers, text: c.sumProgramsText, now: null, state: 'neutral' },
  ] as const
  return (
    <section className="cx-summary" aria-labelledby="cx-summary-title">
      <h2 id="cx-summary-title" className="sr-only">{c.summary}</h2>
      <ul>
        {rows.map((row) => (
          <li key={row.id}>
            <button type="button" className="cx-sum-row" onClick={() => scrollTo(row.id)} aria-label={`${row.title}: ${row.state === 'ok' ? c.connected : row.state === 'todo' ? c.notSet : c.inSection}. ${c.goTo(row.title)}`}>
              <span className="cx-sum-name">
                <span className="cx-sum-title">{row.title}</span>
                <span className="cx-sum-covers">{row.covers}</span>
              </span>
              <span className="cx-sum-text">{row.text}{row.now && <> {c.sumNow(row.now)}</>}</span>
              <span className={`cx-chip ${row.state}`}>{row.state === 'ok' ? c.connected : row.state === 'todo' ? c.notSet : c.inSection}</span>
            </button>
          </li>
        ))}
      </ul>
    </section>
  )
}

/**
 * The Apps page: every way to send traffic through one profile, step by
 * step, each step done automatically or by hand.
 */
export function Connect({ meta, selected, sites, onSelect, onOpenProfiles, onOpenSites }: {
  meta: Meta | null
  /** Profile picked here or with a profile's Connect button; "" = the first one. */
  selected: string
  onSelect: (name: string) => void
  onOpenProfiles: () => void
  /** GET /api/sites (null until loaded): the Safari card and the "connected" list. */
  sites: SitesView | null
  onOpenSites: () => void
}) {
  const { t } = useT()
  const c = t.connect
  const [list, setList] = useState<Profile[] | null>(null)
  const [sources, setSources] = useState<KeySource[] | null>(null)
  const [browsers, setBrowsers] = useState<BrowserBinding[]>([])
  const [folders, setFolders] = useState<FolderMark[]>([])
  const [browserFolders, setBrowserFolders] = useState<string[]>([])
  const [snip, setSnip] = useState<Snippets | null>(null)
  const [snipErr, setSnipErr] = useState('')
  const [err, setErr] = useState('')
  const pickId = useId()

  const loadBrowsers = useCallback(() => { getBrowsers().then(setBrowsers, () => undefined) }, [])
  const load = useCallback(() => {
    getProfiles().then((l) => { setList(l); setErr('') }, (e: Error) => setErr(e.message))
    getSources().then(setSources, () => undefined) // only the route label depends on it
    getFolders().then((l) => setFolders(Array.isArray(l) ? l : []), () => undefined) // only the summary depends on it
    void linkedFolderTunnels().then(setBrowserFolders)
    loadBrowsers()
  }, [loadBrowsers])
  useEffect(() => {
    load()
    const timer = setInterval(load, REFRESH_MS)
    return () => clearInterval(timer)
  }, [load])

  const profile = list?.find((p) => p.name === selected) ?? list?.[0] ?? null
  const name = profile?.name ?? ''
  useEffect(() => {
    if (name && name !== selected) onSelect(name)
  }, [name, selected, onSelect])

  const guard = useRef(latestGuard())
  useEffect(() => {
    setSnip(null)
    setSnipErr('')
    const id = guard.current.next()
    if (!name || !profile?.ports.length) return // a profile without ports has no settings to load
    getSnippets(name).then((s) => { if (guard.current.isLatest(id)) setSnip(s) }, (e: Error) => { if (guard.current.isLatest(id)) setSnipErr(e.message) })
  }, [name, profile?.ports.join(','), profile?.no_proxy.join(',')])

  return (
    <section aria-labelledby="connect-title" className="cx">
      <div className="cx-head">
        <h1 id="connect-title">{c.title}</h1>
        <p className="lead">{c.lead}</p>
        {err && <p className="error" role="alert">{friendlyError(err, t)}</p>}
        {list === null && !err && <p className="muted">{t.common.loading}</p>}
        {list !== null && list.length === 0 && (
          <div className="cx-empty">
            <p>{c.noProfiles}</p>
            <button type="button" className="btn primary" onClick={onOpenProfiles}>{c.openProfiles}</button>
          </div>
        )}
        {profile && list && (
          <div className="cx-target">
            <label htmlFor={pickId} className="cx-target-label">{c.pick}</label>
            <div className="cx-target-row">
              <select id={pickId} className="cx-target-select" value={profile.name} onChange={(e) => onSelect(e.target.value)} aria-describedby={`${pickId}h`}>
                {list.map((p) => <option key={p.name} value={p.name}>{p.name}</option>)}
              </select>
              <CompactRoute p={profile} sources={sources} />
            </div>
            <p id={`${pickId}h`} className="cx-target-hint">{c.pickHint}</p>
          </div>
        )}
      </div>
      {profile && <Summary name={profile.name} browsers={browsers} folders={folders} browserFolders={browserFolders} hookSeen={meta?.hook_seen_at ?? ''} />}
      {profile && (
        <div className="cx-sources">
          <ConnectFolders profile={profile} meta={meta} />
          <ConnectBrowser profile={profile} browsers={browsers} onBindingsChanged={loadBrowsers} onProfileChanged={load} />
          <ConnectApps profile={profile} snip={snip} snipErr={snipErr} />
          <Source id="cx-safari" title={c.safari.title} text={c.safari.text} covers={c.safari.covers}>
            <div className="cx-stack">
              {(() => {
                const n = (sites?.sites ?? []).filter((s) => s.profile === profile.name).length
                return <p className="cx-safari-now">{n > 0 ? c.safari.bound(n, profile.name) : c.safari.none(profile.name)}</p>
              })()}
              <button type="button" className="btn" onClick={onOpenSites}>{c.safari.open}</button>
            </div>
          </Source>
          <Source id="cx-check" title={c.check.title} text={c.check.text}>
            <Check name={profile.name} onOpenProfiles={onOpenProfiles} />
          </Source>
        </div>
      )}
      {profile && (() => {
        const names = connectedNames(profile.name, { browsers, folders, browserFolders, hookSeenAt: meta?.hook_seen_at ?? '', sites }, t)
        return names.length
          ? <Next done={t.next.appsDone(names.join(', '))} text={t.next.appsDoneText} action={t.next.toTunnelsBack} onAction={onOpenProfiles} />
          : <Next text={t.next.appsTodo} action={t.next.toTunnelsBack} onAction={onOpenProfiles} />
      })()}
    </section>
  )
}
