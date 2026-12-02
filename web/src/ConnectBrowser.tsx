import { useEffect, useId, useRef, useState } from 'react'
import { getBrowserList, getLaunch, saveLaunch } from './api'
import { BindingList } from './BindingList'
import { createBridge, nextExtView, type Bridge, type ExtView } from './bridge'
import { bindingsFor, BY_SITES } from './browsers'
import { CopyLine } from './Copy'
import { Source, Step } from './ConnectStep'
import { friendlyError } from './errors'
import { relativeTime } from './helpers'
import { useT } from './lang'
import { latestGuard } from './latest'
import type { BrowserBinding, BrowserInfo, OS, Profile } from './types'

type Ext = ExtView

/** The porthole extension in the browser profile this page is open in. */
function ThisBrowser({ profile, ext, bridge, onChanged }: {
  profile: string
  ext: Ext
  bridge: Bridge | null
  onChanged: () => void
}) {
  const { t } = useT()
  const b = t.connect.browser
  const [busy, setBusy] = useState(false)
  const [err, setErr] = useState('')
  /** The profile a refused set wanted, while the page asks for a label. */
  const [needLabel, setNeedLabel] = useState<string | null>(null)
  const [label, setLabel] = useState('')
  const labelId = useId()

  const message = (code: string, p: string) => {
    switch (code) {
      case 'unknown-profile': return b.errUnknownProfile(p)
      case 'api-unreachable': return b.errApi
      case 'no-ports': return b.errNoPorts(p)
      case 'extension-unavailable': return b.errUnavailable
      default: return b.errOther(code)
    }
  }

  const set = async (p: string, withLabel?: string) => {
    if (!bridge) return
    setBusy(true)
    setErr('')
    const r = await bridge.set(p, withLabel)
    setBusy(false)
    if (!r) return setErr(b.noAnswer)
    if (r.error === 'label-required') return setNeedLabel(p)
    if (r.error) return setErr(message(r.error, p === BY_SITES ? b.bySites : p || b.directName))
    setNeedLabel(null)
    setLabel('')
    onChanged()
  }

  if (ext === 'checking') return <p className="help">{b.checking}</p>
  if (ext === 'unresponsive') {
    return (
      <>
        <p className="error">{b.unresponsive}</p>
        <div><button type="button" className="btn" onClick={() => location.reload()}>{b.reload}</button></div>
      </>
    )
  }
  if (ext === 'missing') {
    return (
      <>
        <p>{b.notInstalled}</p>
        <ol className="cx-manual">
          <li>{b.s1}</li>
          <li>{b.s2}</li>
          <li>{b.i3}</li>
        </ol>
        <div><button type="button" className="btn" onClick={() => location.reload()}>{b.reload}</button></div>
      </>
    )
  }
  if ('otherPort' in ext) {
    return (
      <>
        <p className="error">{b.otherPort(ext.otherPort, location.port || '80')}</p>
        <div><button type="button" className="btn" onClick={() => location.reload()}>{b.reload}</button></div>
      </>
    )
  }
  const routed = ext.profile === profile
  return (
    <>
      <p>
        {b.found(ext.label)}{' '}
        {ext.profile === BY_SITES ? b.goesBySites : ext.profile ? b.goesVia(<strong>{ext.profile}</strong>) : b.goesDirect}
      </p>
      {needLabel !== null ? (
        <form className="cx-label" onSubmit={(e) => { e.preventDefault(); if (label.trim()) void set(needLabel, label) }}>
          <p>{b.labelAsk}</p>
          <label htmlFor={labelId} className="sr-only">{b.labelField}</label>
          <div className="cx-row">
            <input id={labelId} value={label} maxLength={40} autoFocus placeholder={b.labelPlaceholder}
              onChange={(e) => setLabel(e.target.value)} />
            <button type="submit" className="btn primary" disabled={busy || !label.trim()}>{busy ? b.switching : b.labelSave}</button>
            <button type="button" className="btn quiet" onClick={() => { setNeedLabel(null); setErr('') }}>{t.common.cancel}</button>
          </div>
        </form>
      ) : (
        <div className="cx-row">
          {!routed && (
            <button type="button" className="btn primary" onClick={() => set(profile)} disabled={busy}>
              {busy ? b.switching : b.route(profile)}
            </button>
          )}
          {ext.profile !== '' && (
            <button type="button" className="btn" onClick={() => set('')} disabled={busy}>{b.keepDirect}</button>
          )}
          {ext.profile !== BY_SITES && (
            <button type="button" className="btn" onClick={() => set(BY_SITES)} disabled={busy} title={b.bySitesHint}>{b.bySites}</button>
          )}
        </div>
      )}
      {err && <p className="error" role="alert">{err}</p>}
    </>
  )
}

const platform = () => navigator.platform || ''
const defaultOS = (): OS => (/mac/i.test(platform()) ? 'mac' : 'linux')

/**
 * The command that opens a separate browser window through the profile.
 * Launch prefs saved earlier for this browser apply; they are shown read-only
 * with a reset.
 */
function LaunchCommand({ p, onProfileChanged }: { p: Profile; onProfileChanged: () => void }) {
  const profile = p.name
  const { t } = useT()
  const b = t.connect.browser
  const [browsers, setBrowsers] = useState<BrowserInfo[]>([])
  const [browser, setBrowser] = useState('')
  const [cmd, setCmd] = useState('')
  const [err, setErr] = useState('')
  const [resetting, setResetting] = useState(false)
  const guard = useRef(latestGuard())
  const os = defaultOS()
  const windows = /^win/i.test(platform())
  const id = useId()
  const prefs = p.launch?.[browser]
  const prefsKey = `${prefs?.user_data_dir ?? ''}\u0000${prefs?.extra_args ?? ''}`

  useEffect(() => {
    getBrowserList().then((l) => {
      setBrowsers(l)
      if (l.length) setBrowser(l[0].id)
    }, (e: Error) => setErr(e.message))
  }, [])
  useEffect(() => {
    if (!browser) return
    const n = guard.current.next()
    getLaunch(profile, browser, os).then(
      (r) => { if (guard.current.isLatest(n)) { setCmd(r.command); setErr('') } },
      (e: Error) => { if (guard.current.isLatest(n)) { setCmd(''); setErr(e.message) } },
    )
  }, [profile, browser, os, prefsKey])

  const reset = async () => {
    setResetting(true)
    try {
      await saveLaunch(profile, { browser, user_data_dir: '', extra_args: '' })
      onProfileChanged() // new prefs come back with the profile list, which refreshes the command
    } catch (e) {
      setErr((e as Error).message)
    } finally {
      setResetting(false)
    }
  }

  const noBin = os === 'linux' && browsers.find((x) => x.id === browser)?.linux_bin === ''
  return (
    <div className="cx-pane">
      <p className="help">{b.windowText}</p>
      <div className="cx-row">
        <label htmlFor={id} className="help">{b.browser}</label>
        <select id={id} className="cx-select" value={browser} onChange={(e) => setBrowser(e.target.value)}>
          {browsers.map((x) => <option key={x.id} value={x.id}>{x.title}</option>)}
        </select>
      </div>
      {err && <p className="error" role="alert">{friendlyError(err, t)}</p>}
      {windows && <p className="note">{b.windowsNote}</p>}
      {noBin && !err && <p className="note">{b.noLinux}</p>}
      {cmd && !err && <CopyLine text={cmd} />}
      {(prefs?.user_data_dir || prefs?.extra_args) && (
        <div className="cx-prefs">
          <p className="help">{b.savedPrefs}</p>
          <dl>
            {prefs.user_data_dir && <><dt>{b.dataFolder}</dt><dd className="mono">{prefs.user_data_dir}</dd></>}
            {prefs.extra_args && <><dt>{b.extraFlags}</dt><dd className="mono">{prefs.extra_args}</dd></>}
          </dl>
          <div><button type="button" className="btn" onClick={reset} disabled={resetting}>{resetting ? b.resetting : b.resetPrefs}</button></div>
        </div>
      )}
    </div>
  )
}

export function ConnectBrowser({ profile, browsers, onBindingsChanged, onProfileChanged }: {
  profile: Profile
  browsers: BrowserBinding[]
  onBindingsChanged: () => void
  /** Reload profiles (after launch prefs were reset). */
  onProfileChanged: () => void
}) {
  const { t } = useT()
  const b = t.connect.browser
  const name = profile.name
  const [ext, setExt] = useState<Ext>('checking')
  const [bridge, setBridge] = useState<Bridge | null>(null)

  useEffect(() => {
    const br = createBridge(window as unknown as Parameters<typeof createBridge>[0])
    setBridge(br)
    const unsub = br.subscribe((s) => setExt((prev) => nextExtView(prev, s)))
    let live = true
    br.hello().then((s) => {
      if (live && !s) setExt((prev) => (prev === 'checking' ? 'missing' : prev))
    })
    return () => {
      live = false
      unsub()
      br.close()
    }
  }, [])

  const [windowOpen, setWindowOpen] = useState(false)
  const mine = bindingsFor(name, browsers)
  return (
    <Source id="cx-browser" title={b.title} text={b.text} covers={b.covers}>
      <Step n={1} title={b.thisTitle} done={typeof ext === 'object' && 'profile' in ext && ext.profile === name} modeKey="thisBrowser"
        auto={<ThisBrowser profile={name} ext={ext} bridge={bridge} onChanged={onBindingsChanged} />}
        manual={
          <ol className="cx-manual">
            <li>{b.s1}</li>
            <li>{b.s2}</li>
            <li>{b.s3(<strong>{name}</strong>)}</li>
          </ol>
        }
      />
      <Step n={2} title={b.otherTitle} done={mine.length > 0}>
        <p>{b.otherText}</p>
        {mine.length === 0 ? (
          <p className="help">{b.noneYet}</p>
        ) : (
          <>
            <BindingList items={mine} onRemoved={onBindingsChanged}
              detail={(x) => b.lastSeen(relativeTime(x.seen_at, t) || t.time.never)} />
            <p className="help">{b.removeNote(name)}</p>
          </>
        )}
      </Step>
      <details className="cx-more" onToggle={(e) => setWindowOpen((e.target as HTMLDetailsElement).open)}>
        <summary>{b.windowTitle}</summary>
        {windowOpen && <LaunchCommand p={profile} onProfileChanged={onProfileChanged} />}
      </details>
    </Source>
  )
}
