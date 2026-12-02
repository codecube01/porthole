import { useCallback, useEffect, useRef, useState } from 'react'
import { checkProfile, getBrowsers, getProfiles, getSites, getSources } from './api'
import { BindingList } from './BindingList'
import { appsEnd, bindingsFor, unlinkedBindings, unlinkedReason } from './browsers'
import { Connections } from './Connections'
import { friendlyError, friendlyWarning } from './errors'
import { useT } from './lang'
import { Next } from './Next'
import { ProfileEditor } from './ProfileEditor'
import { buildRoute } from './routeModel'
import { RouteLine } from './RouteLine'
import { examplePort } from './prefs'
import { statusSummary } from './status'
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

  return (
    <li className="profile">
      <div className="item-head">
        <h2 className="item-name">{p.name}</h2>
        <div className="item-actions">
          <button className="btn primary" onClick={() => nav.connect(p.name)}>{t.profiles.connect}<span className="sr-only"> {p.name}</span></button>
          <button className="btn" onClick={onEdit}>{t.profiles.edit}</button>
        </div>
      </div>
      <RouteLine name={p.name} model={model} apps={appsEnd(bindings, t, Date.now(), siteCount)} state={s.state} pulse={pulse} onPulseEnd={() => setPulse(false)} onEdit={onEdit} />
      <p className="status-line">
        <span>{statusSummary(s, t)}</span>
        <button className="linklike" onClick={check} disabled={checking}>{checking ? t.profiles.checking : t.profiles.checkNow}</button>
      </p>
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
    </li>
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
        <ul className="items">
          {list.map((p) => (
            <ProfileItem key={p.name} p={p} sources={sources} bindings={bindingsFor(p.name, browsers)} siteCount={siteCount(p.name)} tick={tick} nav={nav}
              onChanged={load} onError={setErr} onEdit={() => setEditing(p)} />
          ))}
        </ul>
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
