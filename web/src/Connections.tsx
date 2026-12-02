import { useCallback, useEffect, useId, useRef, useState } from 'react'
import { getConnections } from './api'
import { connsSummary, formatBytes, formatDuration, hostPort } from './conns'
import { useT } from './lang'
import { latestGuard } from './latest'
import type { ConnGroup, ConnHost, ProfileConns } from './types'

const OPEN_POLL_MS = 5000
const UNAVAILABLE: ProfileConns = { count: 0, upload: 0, download: 0, groups: [], unavailable: true }
const visible = () => document.visibilityState === 'visible'

/** The number columns of a site or host row: connections, ↑, ↓, for how long. */
function Nums({ c }: { c: ConnGroup | ConnHost }) {
  const { t } = useT()
  const d = formatDuration(c.since, t)
  return (
    <>
      <span className="conn-count">{t.conns.perHost(c.connections)}</span>
      <span className="conn-num">
        <span aria-hidden="true">↑ </span><span className="sr-only">{t.conns.sent}</span>{formatBytes(c.upload, t)}
      </span>
      <span className="conn-num">
        <span aria-hidden="true">↓ </span><span className="sr-only">{t.conns.received}</span>{formatBytes(c.download, t)}
      </span>
      <span className="conn-since">{d && t.conns.since(d)}</span>
    </>
  )
}

/** A site: one host inline; several behind an expander. */
function Group({ g }: { g: ConnGroup }) {
  const [open, setOpen] = useState(false)
  const id = useId()
  if (g.hosts.length === 1) {
    const h = g.hosts[0]
    return (
      <li>
        <div className="conn-row">
          <span className="mono conn-host" title={hostPort(h)}>{hostPort(h)}</span>
          <Nums c={h} />
        </div>
      </li>
    )
  }
  return (
    <li>
      <div className="conn-row">
        <button type="button" className="conn-group mono" aria-expanded={open} aria-controls={id} onClick={() => setOpen((o) => !o)}>
          {g.domain}
        </button>
        <Nums c={g} />
      </div>
      {open && (
        <ul id={id} className="conn-hosts">
          {g.hosts.map((h) => (
            <li key={`${h.host}\u0000${h.port}`} className="conn-row">
              <span className="mono conn-host" title={hostPort(h)}>{hostPort(h)}</span>
              <Nums c={h} />
            </li>
          ))}
        </ul>
      )}
    </li>
  )
}

/**
 * The connections of a profile under its status: a link with the count and
 * the download total that expands into the sites it is talking to (grouped by
 * registrable domain). Collapsed it refreshes with the profile list (`tick`);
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
  if (!data.unavailable && data.count === 0) {
    return <div className="conns"><p className="conns-none">{t.conns.noneShort}</p></div>
  }
  const label = data.unavailable ? connsSummary(data, t) : open ? t.conns.hide : t.conns.show(data.count, formatBytes(data.download, t))
  return (
    <div className="conns">
      <button type="button" className={`conns-toggle${data.unavailable ? ' muted' : ''}`} aria-expanded={open} aria-controls={panelId} onClick={() => setOpen((o) => !o)}>
        {label}
      </button>
      {open && (
        <div id={panelId} className="conns-panel">
          <p className="help">{t.conns.explain}</p>
          {data.unavailable ? (
            <p className="help">{t.conns.unavailable}</p>
          ) : (data.groups ?? []).length === 0 ? (
            <p className="help">{t.conns.none}</p>
          ) : (
            <ul className="conn-groups">
              {data.groups.map((g) => <Group key={g.domain} g={g} />)}
            </ul>
          )}
          {data.more ? <p className="help">{t.conns.more(data.more)}</p> : null}
        </div>
      )}
    </div>
  )
}
