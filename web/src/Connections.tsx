import { useCallback, useEffect, useId, useRef, useState } from 'react'
import { getConnections } from './api'
import { connsSummary, formatBytes, formatDuration, hostPort } from './conns'
import { useT } from './lang'
import { latestGuard } from './latest'
import type { ProfileConns } from './types'

const OPEN_POLL_MS = 5000
const UNAVAILABLE: ProfileConns = { count: 0, upload: 0, download: 0, hosts: [], unavailable: true }
const visible = () => document.visibilityState === 'visible'

/**
 * "N connections right now" under a profile; expands into the hosts it is
 * talking to. Collapsed it refreshes with the profile list (`tick`);
 * expanded it polls every 5 s while the page is visible.
 */
export function Connections({ name, tick }: { name: string; tick: number }) {
  const { t } = useT()
  const [data, setData] = useState<ProfileConns | null>(null)
  const [open, setOpen] = useState(false)
  const guard = useRef(latestGuard())
  const panelId = useId()

  const load = useCallback(() => {
    if (!visible()) return
    const id = guard.current.next()
    getConnections(name).then(
      (d) => { if (guard.current.isLatest(id)) setData(d) },
      () => { if (guard.current.isLatest(id)) setData(UNAVAILABLE) },
    )
  }, [name])

  useEffect(load, [load, tick])
  useEffect(() => {
    if (!open) return
    load()
    const timer = setInterval(load, OPEN_POLL_MS)
    const onVis = () => { if (visible()) load() }
    document.addEventListener('visibilitychange', onVis)
    return () => {
      clearInterval(timer)
      document.removeEventListener('visibilitychange', onVis)
    }
  }, [open, load])

  if (!data) return null
  return (
    <div className="conns">
      <button type="button" className="conns-toggle" aria-expanded={open} aria-controls={panelId} onClick={() => setOpen((o) => !o)}>
        {connsSummary(data, t)}
      </button>
      {open && (
        <div id={panelId} className="conns-panel">
          <p className="help">{t.conns.explain}</p>
          {data.unavailable ? (
            <p className="help">{t.conns.unavailable}</p>
          ) : data.hosts.length === 0 ? (
            <p className="help">{t.conns.none}</p>
          ) : (
            <ul className="conn-hosts">
              {data.hosts.map((h) => (
                <li key={`${h.host}\u0000${h.port}`}>
                  <span className="mono conn-host" title={hostPort(h)}>{hostPort(h)}</span>
                  <span className="conn-count">{t.conns.perHost(h.connections)}</span>
                  <span className="conn-num">
                    <span aria-hidden="true">↑ </span><span className="sr-only">{t.conns.sent}</span>{formatBytes(h.upload, t)}
                  </span>
                  <span className="conn-num">
                    <span aria-hidden="true">↓ </span><span className="sr-only">{t.conns.received}</span>{formatBytes(h.download, t)}
                  </span>
                  <span className="conn-since">{formatDuration(h.since, t) && t.conns.since(formatDuration(h.since, t))}</span>
                </li>
              ))}
            </ul>
          )}
          {data.more ? <p className="help">{t.conns.more(data.more)}</p> : null}
        </div>
      )}
    </div>
  )
}
