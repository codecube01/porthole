// Plain-language versions of the server's messages. Each mapping says what
// happened and what to do; anything unknown is shown as the server wrote it.
import type { Dict } from './i18n'

type Rule = [RegExp, (m: RegExpMatchArray, t: Dict) => string]

const ERRORS: Rule[] = [
  [/ports: (\d+) already used by profile "([^"]+)"/, (m, t) => t.errors.portUsed(m[1], m[2])],
  [/ports: (\d+) outside (\d+)-(\d+)/, (m, t) => t.errors.portOutside(m[1], m[2], m[3])],
  [/ports: (\d+) is the UI port/, (m, t) => t.errors.portUi(m[1])],
  [/ports: (\d+) is reserved for the internal clash_api/, (m, t) => t.errors.portClash(m[1])],
  [/ports: at least one port required/, (_, t) => t.errors.portNone],
  [/nodes: node "([^"]*)" not found in source/, (m, t) => t.errors.nodeGone(m[1])],
  [/nodes: source "[^"]*" does not exist/, (_, t) => t.errors.sourceGone],
  [/nodes: mode node needs exactly 1 node/, (_, t) => t.errors.pickOne],
  [/nodes: mode auto needs at least 1 node/, (_, t) => t.errors.tickOne],
  [/name must match/, (_, t) => t.errors.badName],
  [/profile "([^"]+)": duplicate name/, (m, t) => t.errors.dupName(m[1])],
  [/expected_ip: "([^"]*)" is not an IP or CIDR/, (m, t) => t.errors.badIp(m[1])],
  [/^raw is empty$/, (_, t) => t.errors.rawEmpty],
  [/^no links found$/, (_, t) => t.errors.noLinks],
  [/^not a proxy link: missing scheme$/, (_, t) => t.errors.noLinks],
  [/^amnezia vpn:\/\/ keys are not supported$/, (_, t) => t.errors.amnezia],
  [/^wireguard config: AmneziaWG is not supported$/, (_, t) => t.errors.amneziaWG],
  [/^unsupported scheme "([^"]+)"$/, (m, t) => t.errors.scheme(m[1])],
  [/^subscription yielded no nodes: (.+)$/, (m, t) => t.errors.nothingAdded(sourceProblem(m[1], t).text)],
  [/^subscription yielded no nodes$/, (_, t) => t.errors.subEmpty],
  [/^site "([^"]*)": listed twice$/, (m, t) => t.sites.dup(m[1])],
  [/^site "([^"]*)": (?!unknown tunnel)/, (m, t) => t.sites.bad(m[1])],
  [/^(Failed to fetch|Load failed|NetworkError.*)$/, (_, t) => t.errors.offline],
]

/** A friendlier version of an API error message, or the message itself. */
export function friendlyError(msg: string, t: Dict): string {
  for (const [re, fn] of ERRORS) {
    const m = msg.match(re)
    if (m) return fn(m, t)
  }
  return msg
}

export interface Problem {
  text: string
  /** `error` = the last download failed; `note` = it worked with a caveat. */
  severity: 'error' | 'note'
}

const SOURCE: [RegExp, (m: RegExpMatchArray, t: Dict) => Problem][] = [
  [/^fetch failed: HTTP (\d+)$/, (m, t) => ({ severity: 'error', text: t.source.http(m[1]) })],
  [/^fetch failed: (timeout|cancelled or timed out)$/, (_, t) => ({ severity: 'error', text: t.source.timeout })],
  [/^fetch failed: request failed$/, (_, t) => ({ severity: 'error', text: t.source.unreachable })],
  [/^fetch failed: invalid subscription URL$/, (_, t) => ({ severity: 'error', text: t.source.badUrl })],
  [/^fetch failed/, (_, t) => ({ severity: 'error', text: t.source.failed })],
  [/^subscription has no valid links$/, (_, t) => ({ severity: 'error', text: t.source.noValid })],
  [/^1 link skipped$/, (_, t) => ({ severity: 'note', text: t.source.skipped(1) })],
  [/^(\d+) links skipped$/, (m, t) => ({ severity: 'note', text: t.source.skipped(Number(m[1])) })],
]

/** A source's last_error explained. */
export function sourceProblem(lastError: string, t: Dict): Problem {
  for (const [re, fn] of SOURCE) {
    const m = lastError.match(re)
    if (m) return fn(m, t)
  }
  return { severity: 'error', text: lastError }
}

const WARNINGS: Rule[] = [
  [/^node "([^"]*)" missing from source "([^"]*)" and not cached; skipped$/, (m, t) => t.warnings.nodeSkipped(m[1], m[2])],
  [/^node "([^"]*)" missing from source "([^"]*)"$/, (m, t) => t.warnings.nodeCached(m[1], m[2])],
  [/^port (\d+) is outside the published range (\d+)-(\d+)$/, (m, t) => t.warnings.portOutside(m[1], m[2], m[3])],
  [/^port (\d+) is the UI port$/, (m, t) => t.warnings.portUi(m[1])],
  [/^port (\d+) is reserved for the internal clash_api$/, (m, t) => t.warnings.portClash(m[1])],
]

/** A profile warning explained. */
export function friendlyWarning(w: string, t: Dict): string {
  for (const [re, fn] of WARNINGS) {
    const m = w.match(re)
    if (m) return fn(m, t)
  }
  return w
}
