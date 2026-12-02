import { useCallback, useEffect, useMemo, useRef, useState } from 'react'
import { getBrowsers, getFolders, getMeta, getProfiles, getSites, getSources } from './api'
import { linkedFolderTunnels } from './fsAccess'
import { Connect } from './Connect'
import { LANGS } from './i18n'
import { Keys } from './Keys'
import { useT } from './lang'
import { latestGuard } from './latest'
import { Logs } from './Logs'
import { pacInUse, pathStatus, sitesStatus, type SetupData, type StageId } from './pathStatus'
import { Profiles, type Nav } from './Profiles'
import { Sites } from './Sites'
import type { Meta } from './types'

/** The setup path: the top navigation is these three steps, in order. */
const STAGES: StageId[] = ['Keys', 'Tunnels', 'Apps']
/** Optional pages next to the steps. */
type Extra = 'Sites' | 'Logs'
type Tab = StageId | Extra

const META_MS = 15000
const LANG_NAMES = { en: 'English', ru: 'Русский' } as const

function Engine({ meta, failed, onLogs }: { meta: Meta | null; failed: boolean; onLogs: () => void }) {
  const { t } = useT()
  if (failed) {
    return <p className="engine bad" role="status"><span className="light bad" aria-hidden="true" />{t.engine.offline}</p>
  }
  if (!meta) return <p className="engine" role="status"><span className="light unknown" aria-hidden="true" />{t.engine.checking}</p>
  if (meta.core_running) {
    return <p className="engine" role="status"><span className="light ok" aria-hidden="true" />{t.engine.running}</p>
  }
  return (
    <p className="engine bad" role="status">
      <span className="light bad" aria-hidden="true" />
      <button className="linklike" onClick={onLogs}>{t.engine.stopped}</button>
    </p>
  )
}

function LangSwitch() {
  const { t, lang, setLang } = useT()
  return (
    <div className="lang" role="group" aria-label={t.common.language}>
      {LANGS.map((l) => (
        <button key={l} type="button" lang={l} title={LANG_NAMES[l]} aria-pressed={lang === l} onClick={() => setLang(l)}>
          {l.toUpperCase()}
        </button>
      ))}
    </div>
  )
}

/**
 * Keys → Tunnels → Apps, each with what it is and its live status; then Sites
 * and Logs, optional pages in the same row that are not steps (no number, no
 * "Step N", aria-current="page").
 */
function PathNav({ tab, data, selected, engineDown, onGo }: {
  tab: Tab | null; data: SetupData; selected: string; engineDown: boolean; onGo: (s: Tab) => void
}) {
  const { t } = useT()
  const st = pathStatus(data, selected, t)
  const what: Record<StageId, string> = { Keys: t.nav.keysWhat, Tunnels: t.nav.tunnelsWhat, Apps: t.nav.appsWhat }
  const sites = sitesStatus(data.sites ?? null, t)
  const extras: { id: Extra; what: string; status: string; tone: string }[] = [
    { id: 'Sites', what: t.nav.sitesWhat, status: sites, tone: pacInUse(data.sites ?? null) && data.sites?.sites.length ? 'ok' : 'todo' },
    { id: 'Logs', what: t.nav.logsWhat, status: engineDown ? t.nav.coreDown : '', tone: 'bad' },
  ]
  return (
    <nav className="path" aria-label={t.tabs.sections}>
      <ol>
        {STAGES.map((id, i) => {
          const s = st[id]
          const cls = ['stage', s.done && 'done', s.blocked && 'blocked'].filter(Boolean).join(' ')
          return (
            <li key={id}>
              <button type="button" className={cls} aria-current={tab === id ? 'step' : undefined} onClick={() => onGo(id)}>
                <span className="stage-n" aria-hidden="true">{i + 1}</span>
                <span className="stage-body">
                  <span className="stage-t"><span className="sr-only">{t.nav.step(i + 1)}</span>{t.tabs[id]}</span>
                  <span className="stage-q">{what[id]}</span>
                  <span className={`stage-s ${s.tone}`}>{s.text}</span>
                </span>
              </button>
            </li>
          )
        })}
      </ol>
      <ul className="path-extra">
        {extras.map((x) => (
          <li key={x.id}>
            <button type="button" className="tab-extra" aria-current={tab === x.id ? 'page' : undefined} onClick={() => onGo(x.id)}>
              <span className="stage-body">
                <span className="stage-t">{t.tabs[x.id]}</span>
                <span className="stage-q">{x.what}</span>
                {x.status && <span className={`stage-s ${x.tone}`}>{x.status}</span>}
              </span>
            </button>
          </li>
        ))}
      </ul>
    </nav>
  )
}

const SETUP_MS = 15000

/**
 * What the path needs, refreshed every 15 s, on step changes and when a page
 * says something changed. `settled` turns true once the first keys and tunnels
 * requests have finished (either way).
 */
function useSetupData(meta: Meta | null) {
  const [d, setD] = useState<Omit<SetupData, 'hookSeenAt'>>({ sources: null, profiles: null, browsers: [], folders: [], browserFolders: [], sites: null })
  const [settled, setSettled] = useState(false)
  const guard = useRef(latestGuard())
  const reload = useCallback(() => {
    // a slow answer from an earlier poll must not overwrite a newer one
    const n = guard.current.next()
    const put = (patch: Partial<typeof d>) => { if (guard.current.isLatest(n)) setD((x) => ({ ...x, ...patch })) }
    const keys = getSources().then((sources) => put({ sources }), () => undefined)
    const tunnels = getProfiles().then((profiles) => put({ profiles }), () => undefined)
    getBrowsers().then((browsers) => put({ browsers: Array.isArray(browsers) ? browsers : [] }), () => undefined)
    getFolders().then((folders) => put({ folders: Array.isArray(folders) ? folders : [] }), () => undefined)
    getSites().then((sites) => put({ sites: sites && Array.isArray(sites.sites) ? sites : null }), () => undefined)
    void linkedFolderTunnels().then((browserFolders) => put({ browserFolders }))
    void Promise.all([keys, tunnels]).then(() => setSettled(true))
  }, [])
  useEffect(() => {
    reload()
    const timer = setInterval(reload, SETUP_MS)
    return () => clearInterval(timer)
  }, [reload])
  const data: SetupData = useMemo(() => ({ ...d, hookSeenAt: meta?.hook_seen_at ?? '' }), [d, meta?.hook_seen_at])
  return { data, reload, settled }
}

export function App() {
  const { t } = useT()
  /** null until the first data load decides where to start (no flash of the wrong step). */
  const [tab, setTab] = useState<Tab | null>(null)
  const [meta, setMeta] = useState<Meta | null>(null)
  const [metaFailed, setMetaFailed] = useState(false)
  const [addingKey, setAddingKey] = useState(false)
  const [newProfile, setNewProfile] = useState(false)
  /** The tunnel the Apps page works on; shared with the Connect apps buttons on Tunnels. */
  const [connectTo, setConnectTo] = useState('')
  const startedNew = useCallback(() => setNewProfile(false), [])
  const { data, reload, settled } = useSetupData(meta)

  useEffect(() => {
    const load = () => getMeta().then((m) => { setMeta(m); setMetaFailed(false) }, () => setMetaFailed(true))
    load()
    const timer = setInterval(load, META_MS)
    return () => clearInterval(timer)
  }, [])

  // Where to start: Keys when nothing is set up, else Tunnels. Decided once,
  // after the first load; a step the user already picked is never overridden.
  useEffect(() => {
    if (!settled) return
    setTab((cur) => cur ?? (!data.sources?.length && !data.profiles?.length && data.sources !== null ? 'Keys' : 'Tunnels'))
  }, [settled, data.sources, data.profiles])

  const go = useCallback((id: Tab) => {
    setTab(id)
    setAddingKey(false)
    reload()
    window.scrollTo?.(0, 0)
  }, [reload])
  const nav: Nav = useMemo(() => ({
    showKeys: () => go('Keys'),
    addKey: () => { go('Keys'); setAddingKey(true) },
    newProfile: () => { go('Tunnels'); setNewProfile(true) },
    showLogs: () => go('Logs'),
    connect: (name: string) => { setConnectTo(name); go('Apps') },
    showApps: (preselect?: string) => {
      if (preselect) setConnectTo((cur) => cur || preselect)
      go('Apps')
    },
  }), [go])
  const showProfiles = useCallback(() => go('Tunnels'), [go])
  const showSites = useCallback(() => go('Sites'), [go])

  return (
    <div className="shell">
      <header className="topbar">
        <div className="topbar-inner">
          <div className="brand">
            <span className="brand-mark" aria-hidden="true" />
            <span className="brand-name">porthole</span>
          </div>
          <div className="utility">
            <Engine meta={meta} failed={metaFailed} onLogs={nav.showLogs} />
            <LangSwitch />
          </div>
        </div>
      </header>
      <div className="path-wrap">
        <PathNav tab={tab} data={data} selected={connectTo} engineDown={meta?.core_running === false} onGo={go} />
      </div>
      <main className="page">
        {tab === 'Tunnels' && <Profiles meta={meta} nav={nav} startNew={newProfile} onStartedNew={startedNew} onChanged={reload} />}
        {tab === 'Keys' && <Keys adding={addingKey} setAdding={setAddingKey} onChanged={reload} onNext={showProfiles} />}
        {tab === 'Apps' && <Connect meta={meta} selected={connectTo} sites={data.sites ?? null} onSelect={setConnectTo} onOpenProfiles={showProfiles} onOpenSites={showSites} />}
        {tab === 'Sites' && <Sites data={data.sites ?? null} profiles={data.profiles ?? []} browsers={data.browsers} onChanged={reload} onOpenApps={() => go('Apps')} />}
        {tab === 'Logs' && <Logs />}
        {tab === null && <p className="muted page-loading" role="status">{t.common.loading}</p>}
      </main>
    </div>
  )
}
