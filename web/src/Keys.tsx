import { useCallback, useEffect, useId, useState, type FormEvent } from 'react'
import { addSource, ApiError, deleteSource, getSources, refreshSource } from './api'
import { Collapsible } from './Collapsible'
import { Drawer } from './Drawer'
import { friendlyError, sourceProblem } from './errors'
import { isSubscription, relativeTime } from './helpers'
import type { Dict } from './i18n'
import { useT } from './lang'
import { Next } from './Next'
import { KEYS_HELP_KEY } from './prefs'
import { kindName, protocolName } from './status'
import type { Source } from './types'

// "Sources" in the API are called keys in the UI.

const SHOW_ALL = 8

function updatedLine(s: Source, t: Dict): string {
  const ago = relativeTime(s.updated_at, t)
  if (s.kind !== 'subscription') return ago ? t.keys.added(ago) : ''
  const h = s.refresh_hours > 0 ? s.refresh_hours : 12 // 0 = the server default
  return ago ? t.keys.updated(ago, h) : t.keys.neverDownloaded(h)
}

function KeyItem({ s, onChanged }: { s: Source; onChanged: () => void }) {
  const { t } = useT()
  const k = t.keys
  const [busy, setBusy] = useState(false)
  const [confirming, setConfirming] = useState(false)
  const [err, setErr] = useState('')
  const [usedBy, setUsedBy] = useState<string[]>([])
  const title = s.name || s.id

  const refresh = async () => {
    setBusy(true)
    setErr('')
    try {
      await refreshSource(s.id)
      onChanged()
    } catch (e) {
      setErr((e as Error).message)
    } finally {
      setBusy(false)
    }
  }
  const remove = async () => {
    setErr('')
    setUsedBy([])
    try {
      await deleteSource(s.id)
      onChanged()
    } catch (e) {
      if (e instanceof ApiError && e.status === 409 && Array.isArray(e.body.profiles)) {
        setUsedBy((e.body.profiles as unknown[]).map(String))
      } else {
        setErr((e as Error).message)
      }
      setConfirming(false)
    }
  }

  const problem = s.last_error ? sourceProblem(s.last_error, t) : null
  const servers = (
    <ul className="servers">
      {s.nodes.map((n, i) => (
        <li key={`${i}:${n.name}:${n.server}:${n.port}`}>
          <span className="server-name">{n.name || k.unnamed}</span>
          <span className="server-proto">{protocolName(n.protocol)}</span>
          <span className="mono server-addr">{n.server}:{n.port}</span>
        </li>
      ))}
    </ul>
  )
  const count = k.servers(s.nodes.length)
  return (
    <li className="key">
      <div className="item-head">
        <h2 className="item-name">{title}</h2>
        <div className="item-actions">
          {confirming ? (
            <div className="confirm" role="group" aria-label={t.common.confirmDelete}>
              <span>{k.confirmDelete(title)}</span>
              <button className="btn danger" onClick={remove}>{t.common.deleteNamed(title)}</button>
              <button className="btn quiet" onClick={() => setConfirming(false)}>{t.common.keepIt}</button>
            </div>
          ) : (
            <>
              {s.kind === 'subscription' && (
                <button className="btn" onClick={refresh} disabled={busy}>{busy ? k.refreshing : k.refresh}</button>
              )}
              <button className="btn quiet danger" onClick={() => setConfirming(true)}>{k.delete}</button>
            </>
          )}
        </div>
      </div>
      <p className="key-meta">
        <span className="kind">{kindName(s.kind, t)}</span>
        <span className="mono masked">{s.masked}</span>
      </p>
      {updatedLine(s, t) && <p className="status-line">{updatedLine(s, t)}</p>}
      {problem && (
        <p className={problem.severity === 'error' ? 'mark-line bad' : 'mark-line note'} role={problem.severity === 'error' ? 'alert' : undefined}>
          {problem.text}{problem.severity === 'error' && s.nodes.length > 0 ? k.lastGood : ''}
        </p>
      )}
      {err && <p className="error" role="alert">{friendlyError(err, t)}</p>}
      {usedBy.length > 0 && (
        <p className="error" role="alert">{k.usedBy(usedBy.join(', '))}</p>
      )}
      {s.nodes.length > SHOW_ALL ? (
        <details className="servers-more">
          <summary>{count}</summary>
          {servers}
        </details>
      ) : (
        <>
          <p className="sr-only">{count}</p>
          {servers}
        </>
      )}
    </li>
  )
}

function AddKey({ onClose, onAdded }: { onClose: () => void; onAdded: () => void }) {
  const { t } = useT()
  const k = t.keys
  const [raw, setRaw] = useState('')
  const [name, setName] = useState('')
  const [hours, setHours] = useState('12')
  const [adding, setAdding] = useState(false)
  const [err, setErr] = useState('')
  const id = useId()

  const sub = isSubscription(raw)
  const amnezia = /^\s*vpn:\/\//i.test(raw)
  const add = async (e: FormEvent) => {
    e.preventDefault()
    if (!raw.trim()) return
    setAdding(true)
    setErr('')
    try {
      const h = Math.max(1, Math.floor(Number(hours)) || 12)
      await addSource(raw.trim(), name.trim(), sub ? h : undefined)
      setRaw('')
      setName('')
      setHours('12')
      onAdded()
    } catch (e2) {
      // The server message never contains the pasted text; the textarea keeps it so the user can fix it.
      setErr((e2 as Error).message)
      setAdding(false)
    }
  }

  const formId = `${id}form`
  return (
    <Drawer title={k.addTitle} onClose={onClose} intro={k.addIntro}
      footer={
        <>
          {err && <p className="error" role="alert">{friendlyError(err, t)}</p>}
          <button className="btn primary" type="submit" form={formId} disabled={adding || !raw.trim()}>{adding ? k.adding : k.submit}</button>
          <button className="btn quiet" type="button" onClick={onClose}>{t.common.cancel}</button>
        </>
      }>
      <form id={formId} className="form" onSubmit={add}>
        <div className="field">
          <label htmlFor={`${id}k`}>{k.key}</label>
          <textarea id={`${id}k`} value={raw} onChange={(e) => setRaw(e.target.value)} rows={6} className="mono" autoFocus
            autoComplete="off" autoCorrect="off" autoCapitalize="off" spellCheck={false} aria-describedby={`${id}kf ${id}kh`}
            placeholder="vless://…" />
          {amnezia && <p className="help warn" role="status">{k.looksAmnezia}</p>}
          {sub && <p className="note">{k.looksSub}</p>}
          <dl id={`${id}kf`} className="help formats">
            <dt>{k.keyOk}</dt><dd>{k.keyOkList}</dd>
            <dt>{k.keyNo}</dt><dd>{k.keyNoList}</dd>
          </dl>
          <p id={`${id}kh`} className="help">{k.keyHelp}</p>
        </div>
        <div className="field">
          <label htmlFor={`${id}n`}>{k.name} <span className="optional">{k.optional}</span></label>
          <input id={`${id}n`} value={name} onChange={(e) => setName(e.target.value)} autoComplete="off" aria-describedby={`${id}nh`} />
          <p id={`${id}nh`} className="help">{k.nameHelp}</p>
        </div>
        {sub && (
          <div className="field">
            <label htmlFor={`${id}h`}>{k.refreshEvery}</label>
            <input id={`${id}h`} type="number" min={1} value={hours} onChange={(e) => setHours(e.target.value)} className="narrow" aria-describedby={`${id}hh`} />
            <p id={`${id}hh`} className="help">{k.refreshHelp}</p>
          </div>
        )}
      </form>
    </Drawer>
  )
}

export function Keys({ adding, setAdding, onChanged, onNext }: {
  adding: boolean
  setAdding: (v: boolean) => void
  /** Keys were loaded or changed (the setup path refreshes). */
  onChanged: () => void
  /** Go to the next setup step (Tunnels). */
  onNext: () => void
}) {
  const { t } = useT()
  const k = t.keys
  const [list, setList] = useState<Source[] | null>(null)
  const [err, setErr] = useState('')

  const load = useCallback(() => {
    getSources().then((l) => { setList(l); setErr(''); onChanged() }, (e: Error) => setErr(e.message))
  }, [onChanged])
  useEffect(load, [load])

  return (
    <section aria-labelledby="keys-title">
      <div className="page-head">
        <h1 id="keys-title">{k.title}</h1>
        <button className="btn primary" onClick={() => setAdding(true)}>{k.addKey}</button>
      </div>
      {(list !== null || err) && (
        <Collapsible title={k.helpTitle} storageKey={KEYS_HELP_KEY} alwaysOpen={list !== null && list.length === 0}>
          <div className="explain">
            <p>{k.explain}</p>
            <ul>
              <li>{k.link}</li>
              <li>{k.sub}</li>
              <li>{k.wg}</li>
            </ul>
            <p>{k.after}</p>
            <p>{k.notIntro}</p>
            <ul className="not">
              {k.not.map((item, i) => <li key={i}>{item}</li>)}
            </ul>
          </div>
        </Collapsible>
      )}
      {err && <p className="error" role="alert">{friendlyError(err, t)}</p>}
      {list === null && !err && <p className="muted">{t.common.loading}</p>}
      {list !== null && list.length === 0 && <p className="empty">{k.empty}</p>}
      {list !== null && list.length > 0 && (
        <ul className="items">
          {list.map((s) => <KeyItem key={s.id} s={s} onChanged={load} />)}
        </ul>
      )}
      {list !== null && (list.length === 0
        ? <Next text={t.next.keysEmpty} />
        : list.some((s) => s.nodes.length > 0)
          ? <Next done={t.next.keysReady} text={t.next.keysReadyText} action={t.next.toTunnels} onAction={onNext} />
          : <Next text={t.next.keysNoServers} />)}
      {adding && <AddKey onClose={() => setAdding(false)} onAdded={() => { setAdding(false); load() }} />}
    </section>
  )
}
