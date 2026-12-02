import { useEffect, useId, useState, type FormEvent } from 'react'
import { ApiError, saveSites } from './api'
import { refreshBySites } from './bridge'
import { BY_SITES } from './browsers'
import { CopyLine } from './Copy'
import { friendlyError } from './errors'
import { relativeTime } from './helpers'
import { useT } from './lang'
import { groupByTunnel } from './sitesModel'
import type { BrowserBinding, Profile, SiteRule, SitesView } from './types'

type Save = (sites: SiteRule[], def: string) => Promise<string | null>

/** One tunnel's sites: removable chips and a field to add one. */
function TunnelGroup({ profile, port, domains, all, save }: {
  profile: string; port?: number; domains: string[]; all: SiteRule[]; save: Save
}) {
  const { t } = useT()
  const s = t.sites
  const [draft, setDraft] = useState('')
  const [err, setErr] = useState('')
  const [busy, setBusy] = useState(false)
  const [confirming, setConfirming] = useState(false)
  const errId = useId()

  const run = async (next: SiteRule[], clear: boolean) => {
    setBusy(true)
    const e = await save(next, '')
    setBusy(false)
    setErr(e ?? '')
    if (!e && clear) setDraft('')
  }
  const add = (ev: FormEvent) => {
    ev.preventDefault()
    if (!draft.trim()) return
    void run([...all, { domain: draft.trim(), profile }], true)
  }

  return (
    <li className="site-group">
      <div className="site-group-head">
        <span className="site-group-name mono">{profile}</span>
        {port ? <span className="note">127.0.0.1:{port}</span> : null}
        {domains.length > 0 && !confirming && (
          <button type="button" className="btn quiet danger push" disabled={busy} onClick={() => setConfirming(true)}>{s.removeAll}</button>
        )}
      </div>
      {confirming && (
        <div className="confirm" role="group" aria-label={t.common.confirmDelete}>
          <span>{s.removeAllAsk(domains.length, profile)}</span>
          <button type="button" className="btn danger" disabled={busy}
            onClick={() => { setConfirming(false); void run(all.filter((r) => r.profile !== profile), false) }}>{s.removeAllYes(domains.length)}</button>
          <button type="button" className="btn quiet" onClick={() => setConfirming(false)}>{s.removeAllKeep}</button>
        </div>
      )}
      <form className="site-chips" onSubmit={add}>
        {domains.length === 0 && <span className="note">{s.noneYet}</span>}
        {domains.map((d) => (
          <span key={d} className="site-chip">
            <span className="site-domain mono">{d}</span>
            <button type="button" aria-label={s.remove(d)} disabled={busy}
              onClick={() => void run(all.filter((r) => r.domain !== d), false)}>✕</button>
          </span>
        ))}
        <span className="site-add-wrap">
          <input className="site-add" value={draft} placeholder={s.addPlaceholder} aria-label={s.addLabel(profile)}
            aria-invalid={err ? true : undefined} aria-describedby={err ? errId : undefined}
            onChange={(e) => { setDraft(e.target.value); setErr('') }} />
          <button type="submit" className="btn" disabled={busy || !draft.trim()}>{s.add}</button>
        </span>
      </form>
      {err && <p id={errId} className="error" role="alert">{err}</p>}
    </li>
  )
}

/**
 * The Sites tab: domains bound to tunnels and where all other sites go,
 * served to macOS (and Chrome profiles on "By Sites") as /proxy.pac.
 * Every change is saved at once (the whole set, one PUT).
 */
export function Sites({ data, profiles, browsers, onChanged, onOpenApps }: {
  data: SitesView | null; profiles: Profile[]; browsers: BrowserBinding[]; onChanged: () => void
  /** The Apps page, where a browser or Chrome profile gets its own tunnel. */
  onOpenApps?: () => void
}) {
  const { t } = useT()
  const s = t.sites
  const [view, setView] = useState<SitesView | null>(data)
  /** Tunnels picked in "Bind sites to…" that have no sites yet. */
  const [picked, setPicked] = useState<string[]>([])
  const [defErr, setDefErr] = useState('')
  const [tunnel, setTunnel] = useState('')

  // a newer server copy replaces ours (the App polls)
  useEffect(() => { if (data) setView(data) }, [data])
  useEffect(() => {
    if (view?.default) setTunnel(view.default)
  }, [view?.default])

  const save: Save = async (sites, def) => {
    try {
      const next = await saveSites(sites, def)
      setView(next)
      onChanged()
      void refreshBySites() // this Chrome profile on By Sites: load the new rules now
      return null
    } catch (e) {
      return friendlyError(e instanceof ApiError || e instanceof Error ? e.message : String(e), t)
    }
  }

  if (!view) {
    return (
      <section aria-labelledby="sites-title">
        <div className="page-head"><h1 id="sites-title">{t.tabs.Sites}</h1></div>
        <p className="muted">{t.common.loading}</p>
      </section>
    )
  }

  const ports = new Map(profiles.map((p) => [p.name, p.ports[0]]))
  const groups = groupByTunnel(view.sites)
  for (const p of picked) if (!groups.some((g) => g.profile === p) && ports.has(p)) groups.push({ profile: p, domains: [] })
  const free = profiles.map((p) => p.name).filter((n) => !groups.some((g) => g.profile === n))
  const chosen = tunnel && ports.has(tunnel) ? tunnel : profiles[0]?.name ?? ''
  const viaTunnel = view.default !== ''
  const seenAgo = relativeTime(view.pac_seen_at, t)
  const chrome = browsers.filter((b) => b.profile === BY_SITES).map((b) => b.label)

  const setDefault = async (def: string) => {
    setDefErr((await save(view.sites, def)) ?? '')
  }
  // a group's save keeps the current default
  const saveRows: Save = (sites) => save(sites, view.default)

  return (
    <section aria-labelledby="sites-title">
      <div className="page-head"><h1 id="sites-title">{t.tabs.Sites}</h1></div>
      <p className="lead">{s.lead}</p>
      <p className="help site-optional">
        {s.optional}{' '}
        {onOpenApps && <button type="button" className="linklike" onClick={onOpenApps}>{s.optionalLink}</button>}
      </p>

      {profiles.length === 0 ? (
        <p className="help">{s.noTunnels}</p>
      ) : (
        <>
          {groups.length === 0 && <p className="help site-empty">{s.empty}</p>}
          {groups.length > 0 && (
            <ul className="site-groups">
              {groups.map((g) => (
                <TunnelGroup key={g.profile} profile={g.profile} port={ports.get(g.profile)} domains={g.domains} all={view.sites} save={saveRows} />
              ))}
            </ul>
          )}
          {free.length > 0 && (
            <select className="site-bind" aria-label={s.bindLabel} value=""
              onChange={(e) => { const v = e.target.value; if (v) setPicked((p) => [...p, v]) }}>
              <option value="">{groups.length ? s.bindAnother : s.bindFirst}</option>
              {free.map((n) => <option key={n} value={n}>{n}</option>)}
            </select>
          )}

          <fieldset className="field site-default">
            <legend>{s.otherTitle}</legend>
            <label className="option">
              <input type="radio" name="site-default" value="direct" checked={!viaTunnel} onChange={() => void setDefault('')} />
              <span className="option-title">{s.direct}</span>
            </label>
            <label className="option">
              <input type="radio" name="site-default" value="tunnel" checked={viaTunnel} disabled={!chosen}
                onChange={() => void setDefault(chosen)} />
              <span className="option-title site-through">
                {s.through}
                <select className="site-default-tunnel" aria-label={s.throughLabel} value={viaTunnel ? view.default : chosen}
                  onChange={(e) => { setTunnel(e.target.value); if (viaTunnel) void setDefault(e.target.value) }}>
                  {profiles.map((p) => <option key={p.name} value={p.name}>{p.name}</option>)}
                </select>
              </span>
            </label>
            {defErr && <p className="error" role="alert">{defErr}</p>}
          </fieldset>
        </>
      )}

      <section className="site-setup" aria-labelledby="site-setup-title">
        <h2 id="site-setup-title">{s.setupTitle}</h2>
        <ol>
          <li>{s.step1}</li>
          <li>{s.step2}<CopyLine text={view.pac_url} label={s.pacLabel} /></li>
          <li>{s.step3}</li>
        </ol>
        <p className={`site-seen ${seenAgo ? 'ok' : 'todo'}`}>{seenAgo ? s.seen(seenAgo) : s.notSeen}</p>
        <p className="help warn">{s.stopped}</p>
        {chrome.length > 0 && <p className="site-chrome">{s.chrome(chrome.join(', '), chrome.length)}</p>}
      </section>
    </section>
  )
}
