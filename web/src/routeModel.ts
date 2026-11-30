import { resolveRef } from './helpers'
import type { Dict } from './i18n'
import { protocolName, statusTone, type Tone } from './status'
import type { Profile, Source } from './types'

/** Everything the route line draws for one profile: apps → ports → server → exit. */
export interface RouteModel {
  ports: string[]
  hop: {
    /** The server traffic goes through (in auto mode: the one picked right now). */
    label: string
    protocol: string
    /** Auto mode explanation, empty in node mode. */
    auto: string
  }
  tone: Tone
  /** Traffic does not get through: the line is drawn dashed after the ports. */
  broken: boolean
  /** Exit IP, or a short phrase when there is none. */
  exit: string
  exitIsIp: boolean
  /** One line under the exit (e.g. "Matches expected IP"); may be empty. */
  exitNote: string
  /** The wrong-exit explanation, shown under the route; empty otherwise. */
  wrongIp: string
  /** No expected IP is set while an exit IP is known: suggest setting one. */
  suggestExpected: boolean
}

const refLabel = (r: { name: string; server: string; port: number }) => r.name || `${r.server}:${r.port}`

export function buildRoute(p: Profile, sources: Source[] | null, t: Dict): RouteModel {
  const s = p.status
  const tone = statusTone(s.state)
  const resolved = p.nodes.map((r) => resolveRef(r, sources ?? []))

  let hop: RouteModel['hop']
  if (p.mode === 'auto') {
    const n = p.nodes.length
    const current = s.current_node
    const node = current ? resolved.find((x) => x?.name === current) : null
    hop = {
      label: current || t.route.auto,
      protocol: node ? protocolName(node.protocol) : '',
      auto: n === 1 ? t.route.autoOne : t.route.autoOf(n),
    }
  } else if (p.nodes.length > 0) {
    const node = resolved[0]
    hop = { label: node ? refLabel(node) : refLabel(p.nodes[0]), protocol: node ? protocolName(node.protocol) : '', auto: '' }
  } else {
    hop = { label: t.route.noServer, protocol: '', auto: '' }
  }

  let exit = t.route.notChecked
  let exitIsIp = false
  let exitNote = ''
  let wrongIp = ''
  if (s.ip) {
    exit = s.ip
    exitIsIp = true
  } else if (s.state === 'down') {
    exit = t.route.noExit
  } else if (s.state === 'core_down') {
    exit = t.route.engineStopped
  }
  if (s.state === 'ok') {
    if (p.expected_ip.length) exitNote = t.route.matches
  } else if (s.state === 'wrong_ip') {
    exitNote = t.route.notExpected
    wrongIp = t.route.wrongIp(p.expected_ip.join(', ') || s.ip)
  }

  return {
    ports: p.ports.map((n) => `:${n}`),
    hop,
    tone,
    broken: s.state === 'down' || s.state === 'core_down',
    exit,
    exitIsIp,
    exitNote,
    wrongIp,
    suggestExpected: exitIsIp && p.expected_ip.length === 0,
  }
}
