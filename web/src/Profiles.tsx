import { useCallback, useEffect, useRef, useState } from 'react'
import { checkProfile, getBrowsers, getProfiles, getSites, getSources } from './api'
import { BindingList } from './BindingList'
import { appsEnd, bindingsFor, unlinkedBindings, unlinkedReason } from './browsers'
import { Connections } from './Connections'
import { friendlyError, friendlyWarning } from './errors'
import { useT } from './lang'
import { Next } from './Next'
import { ProfileEditor } from './ProfileEditor'
import { relativeTime } from './helpers'
import { buildRoute } from './routeModel'
import { examplePort } from './prefs'
import { statusLabel } from './status'
import type { BrowserBinding, Meta, Profile, SiteRule, Source } from './types'

const REFRESH_MS = 15000

export interface Nav {
  showKeys: () => void
  addKey: () => void
  newProfile: () => void
  showLogs: () => void
  /** Open the Apps page with this tunnel picked. */
  connect: (name: string) => void
  /** Open the Apps page; `preselect` is picked only if no tunnel is picked there yet. */
  showApps: (preselect?: string) => void
}

function ProfileItem({ p, sources, bindings, siteCount, tick, nav, onEdit, onChanged, onError }: {
  p: Profile
  sources: Source[] | null
  bindings: BrowserBinding[]
  /** Sites bound to this tunnel on the Sites tab. */
  siteCount: number
  /** Bumped on every profile-list refresh. */
  tick: number
  nav: Nav
  onEdit: () => void
  onChanged: () => void
  onError: (m: string) => void
}) {
  const { t } = useT()
  const [checking, setChecking] = useState(false)
  const [pulse, setPulse] = useState(false)
  const s = p.status
  const model = buildRoute(p, sources, t)
  const tone = model.tone

  // The porthole pulses once when a check the user asked for completes, or
  // when the light changes color — not on every background check.
  const prevTone = useRef(tone)
  const userCheck = useRef(false)
  const prevChecked = useRef(s.checked_at)
  useEffect(() => {
    const changed = prevTone.current !== tone
    const fresh = prevChecked.current !== s.checked_at
    prevTone.current = tone
    prevChecked.current = s.checked_at
    if ((changed || (fresh && userCheck.current)) && tone !== 'unknown') setPulse(true)
    if (fresh) userCheck.current = false
  }, [tone, s.checked_at])

  const check = async () => {
    setChecking(true)
    userCheck.current = true
    try {
      await checkProfile(p.name)
      onChanged()
    } catch (e) {
      userCheck.current = false
      onError((e as Error).message)
    } finally {
      setChecking(false)
    }
  }

  const apps = appsEnd(bindings, t, Date.now(), siteCount)
  const { hop } = model
  const ago = relativeTime(s.checked_at, t)
  const fast = (s.state === 'ok' || s.state === 'wrong_ip') && s.latency_ms > 0
  return (
    <li className="profile">
      <div className={model.broken ? 'trow broken' : 'trow'} role="group" aria-label={t.route.of(p.name)}>
        <div className="tc tc-name">
          <h2 className="item-name">{p.name}</h2>
          <span className="tc-sub" title={apps.title || undefined}>{apps.label}</span>
        </div>
        <div className="tc tc-ports mono"><span className="sr-only">{t.route.localPorts}</span>{model.ports.join(' ')}</div>
        <div className="tc tc-hop">
          <span className="tc-line">
            <span className="sr-only">{t.route.server}</span><span className="hop-name" title={hop.label}>{hop.label}</span>
            {hop.protocol && <span className="proto">{hop.protocol}</span>}
          </span>
          {hop.auto && <span className="tc-sub">{hop.auto}</span>}
        </div>
        <div className="tc tc-exit">
          <span className="tc-line">
            <span className={`porthole ${model.tone}${pulse ? ' pulse' : ''}`} role="img" aria-label={statusLabel(s.state, t)}
              onAnimationEnd={() => setPulse(false)} />
            {/* without an IP the State column already says why; the exit cell stays a dash */}
            {model.exitIsIp
              ? <span className="mono ip"><span className="sr-only">{t.route.exit}</span>{model.exit}</span>
              : <span className="muted" title={model.exit}><span className="sr-only">{t.route.exit}{model.exit}</span><span aria-hidden="true">—</span></span>}
          </span>
          {model.exitNote && <span className="tc-sub">{model.exitNote}</span>}
          {model.suggestExpected && (
            <span className="tc-sub">{t.route.suggest} <button type="button" className="linklike" onClick={onEdit}>{t.profiles.edit}</button></span>
          )}
        </div>
        <div className="tc tc-state">
          <span className={`state-pill ${model.tone}`}>{statusLabel(s.state, t)}{fast ? ` · ${t.status.ms(s.latency_ms)}` : ''}</span>
          <span className="tc-sub">
            {ago && <span>{t.status.checked(ago)} </span>}
            <button className="linklike" onClick={check} disabled={checking}>{checking ? t.profiles.checking : t.profiles.checkNow}</button>
          </span>
        </div>
        <div className="tc tc-acts item-actions">
          <button className="btn primary" onClick={() => nav.connect(p.name)}>{t.profiles.connect}<span className="sr-only"> {p.name}</span></button>
          <button className="btn" onClick={onEdit}>{t.profiles.edit}</button>
        </div>
      </div>
      <div className="tmore">
      <Connections name={p.name} tick={tick} />
      {model.wrongIp && <p className="mark-line bad">{model.wrongIp}</p>}
      {s.state === 'down' && s.error && (
        <p className="mark-line bad">{t.profiles.downReason} <span className="mono">{s.error}</span></p>
      )}
      {s.state === 'core_down' && (
        <p className="mark-line bad">
          {t.profiles.coreDown(<button className="linklike" onClick={nav.showLogs}>{t.profiles.openLogs}</button>)}
        </p>
      )}
      {s.hint && <p className="mark-line note">{s.hint}</p>}
      {p.warnings.map((w, i) => <p key={`${i}:${w}`} className="mark-line note">{friendlyWarning(w, t)}</p>)}
      </div>
    </li>
  )
}

/** The metrics row above the table: what an operator checks first. */
function Stats({ list, sources }: { list: Profile[]; sources: Source[] | null }) {
  const { t } = useT()
  const st = t.profiles.stats
  const up = list.filter((p) => p.status.state === 'ok')
  const lat = up.map((p) => p.status.latency_ms).filter((ms) => ms > 0)
  const servers = (sources ?? []).reduce((n, s) => n + s.nodes.length, 0)
  const ports = list.reduce((n, p) => n + p.ports.length, 0)
  const items: [string, string][] = [
    [`${up.length} / ${list.length}`, st.up],
    [lat.length ? t.status.ms(Math.min(...lat)) : '—', st.fastest],
    [String(ports), st.ports],
    [sources === null ? '—' : String(servers), st.servers],
  ]
  return (
    <dl className="tstats">
      {items.map(([v, label]) => (
        <div key={label} className="tstat"><dt>{label}</dt><dd>{v}</dd></div>
      ))}
    </dl>
  )
}

export function Profiles({ meta, nav, startNew, onStartedNew, onChanged }: {
  meta: Meta | null
  nav: Nav
  /** Tunnels were loaded or changed (the setup path refreshes). */
  onChanged: () => void
  /** Open the new-profile editor on arrival (from the Keys page). */
  startNew: boolean
  onStartedNew: () => void
}) {
  const { t } = useT()
  const [list, setList] = useState<Profile[] | null>(null)
  const [sources, setSources] = useState<Source[] | null>(null)
  const [browsers, setBrowsers] = useState<BrowserBinding[]>([])
  const [sites, setSites] = useState<SiteRule[]>([])
  const [err, setErr] = useState('')
  const [editing, setEditing] = useState<Profile | 'new' | null>(null)
  const [tick, setTick] = useState(0)

  const loadBrowsers = useCallback(() => {
    getBrowsers().then(setBrowsers, () => undefined) // only extras depend on it
  }, [])
  /** `notify`: tell the setup path too. The timer doesn't — App polls on its own. */
  const load = useCallback((notify = true) => {
    getProfiles().then((l) => { setList(l); setErr(''); setTick((n) => n + 1); if (notify) onChanged() }, (e: Error) => setErr(e.message))
    getSources().then(setSources, () => undefined) // only labels depend on it
    getSites().then((v) => setSites(Array.isArray(v?.sites) ? v.sites : []), () => undefined) // only the route line's "Sites: N"
    loadBrowsers()
  }, [loadBrowsers, onChanged])
  useEffect(() => {
    load()
    const t = setInterval(() => load(false), REFRESH_MS)
    return () => clearInterval(t)
  }, [load])
  useEffect(() => {
    if (!startNew) return
    setEditing('new')
    onStartedNew()
  }, [startNew, onStartedNew])

  const empty = list !== null && list.length === 0
  const working = (list ?? []).find((p) => p.status.state === 'ok')
  const noKeys = sources !== null && sources.length === 0
  const names = (list ?? []).map((p) => p.name)
  const unlinked = list === null ? [] : unlinkedBindings(browsers, names)
  const siteCount = (name: string) => sites.filter((s) => s.profile === name).length

  return (
    <section aria-labelledby="profiles-title">
      <div className="page-head">
        <h1 id="profiles-title">{t.profiles.title}</h1>
        <button className="btn primary" onClick={() => setEditing('new')} disabled={noKeys}>{t.profiles.newProfile}</button>
      </div>
      <p className="lead">{t.profiles.explain(<code>127.0.0.1:{examplePort(meta?.port_range)}</code>)}</p>
      {err && <p className="error" role="alert">{friendlyError(err, t)}</p>}
      {list === null && !err && <p className="muted">{t.common.loading}</p>}
      {empty && <p className="empty">{noKeys ? t.profiles.emptyNoKeys : t.profiles.empty}</p>}
      {list !== null && list.length > 0 && (
        <>
          <Stats list={list} sources={sources} />
          <div className="tunnels">
            <div className="trow thead" aria-hidden="true">
              <span>{t.profiles.cols.tunnel}</span><span>{t.profiles.cols.ports}</span><span>{t.profiles.cols.server}</span>
              <span>{t.profiles.cols.exit}</span><span>{t.profiles.cols.state}</span><span />
            </div>
            <ul className="tunnel-list">
              {list.map((p) => (
                <ProfileItem key={p.name} p={p} sources={sources} bindings={bindingsFor(p.name, browsers)} siteCount={siteCount(p.name)} tick={tick} nav={nav}
                  onChanged={load} onError={setErr} onEdit={() => setEditing(p)} />
              ))}
            </ul>
          </div>
        </>
      )}
      {unlinked.length > 0 && (
        <section className="unlinked" aria-labelledby="unlinked-title">
          <h2 id="unlinked-title" className="subhead">{t.profiles.unlinkedTitle}</h2>
          <p className="help">{t.profiles.unlinkedHelp}</p>
          <BindingList items={unlinked} detail={(b) => unlinkedReason(b, names, t)} onRemoved={loadBrowsers} />
        </section>
      )}
      {list !== null && (
        empty ? (
          noKeys
            ? <Next text={t.next.tunnelsNoKeys} action={t.keys.addKey} onAction={nav.addKey} />
            : <Next text={t.next.tunnelsEmpty} action={t.profiles.newProfile} onAction={() => setEditing('new')} />
        ) : working ? (
          <Next done={t.next.tunnelsReady} text={t.next.tunnelsReadyText} action={t.next.toApps} onAction={() => nav.showApps(working.name)} />
        ) : (
          <Next text={t.next.tunnelsBroken} action={t.next.toApps} onAction={() => nav.showApps()} />
        )
      )}
      {editing !== null && (
        <ProfileEditor key={editing === 'new' ? 'new' : editing.name} profile={editing === 'new' ? null : editing} meta={meta}
          siteCount={editing === 'new' ? 0 : siteCount(editing.name)}
          onClose={() => setEditing(null)} onSaved={() => { setEditing(null); load() }} onDeleted={() => { setEditing(null); load() }}
          onAddKey={() => { setEditing(null); nav.addKey() }} />
      )}
    </section>
  )
}
