import { useCallback, useEffect, useLayoutEffect, useRef, useState } from 'react'
import { getLogs } from './api'
import { friendlyError } from './errors'
import { isPinned } from './helpers'
import { useT } from './lang'

const POLL_MS = 5000

export function Logs() {
  const { t } = useT()
  const [lines, setLines] = useState<string[] | null>(null)
  const [err, setErr] = useState('')
  const [paused, setPaused] = useState(false)
  const box = useRef<HTMLPreElement>(null)
  const pinned = useRef(true)

  const load = useCallback(() => {
    getLogs().then((r) => { setLines(r.lines); setErr('') }, (e: Error) => setErr(e.message))
  }, [])

  useEffect(() => {
    if (paused) return
    load()
    const t = setInterval(() => { if (document.visibilityState === 'visible') load() }, POLL_MS)
    const onVis = () => { if (document.visibilityState === 'visible') load() }
    document.addEventListener('visibilitychange', onVis)
    return () => {
      clearInterval(t)
      document.removeEventListener('visibilitychange', onVis)
    }
  }, [paused, load])

  useLayoutEffect(() => {
    const el = box.current
    if (el && pinned.current) el.scrollTop = el.scrollHeight
  }, [lines])

  return (
    <section aria-labelledby="logs-title">
      <div className="page-head">
        <h1 id="logs-title">{t.logs.title}</h1>
        <div className="item-actions">
          <span className="note" aria-live="polite">{paused ? t.logs.paused : t.logs.refreshing}</span>
          <button className="btn" onClick={() => setPaused((p) => !p)}>{paused ? t.logs.resume : t.logs.pause}</button>
        </div>
      </div>
      <p className="lead">{t.logs.line}</p>
      {err && <p className="error" role="alert">{friendlyError(err, t)}</p>}
      {lines === null && !err && <p className="muted">{t.common.loading}</p>}
      {lines !== null && (
        <pre ref={box} className="logbox" tabIndex={0} aria-label={t.logs.box}
          onScroll={(e) => { pinned.current = isPinned(e.currentTarget) }}>
          {lines.length ? lines.join('\n') : t.logs.empty}
        </pre>
      )}
    </section>
  )
}
