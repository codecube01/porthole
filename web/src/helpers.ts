import type { Dict } from './i18n'
import type { NodeRef, NodeView, Source } from './types'

/** True when the pasted text is a single http(s) URL, i.e. a subscription (mirrors the server). */
export function isSubscription(raw: string): boolean {
  const t = raw.trim()
  return !/[\r\n]/.test(t) && /^https?:\/\//i.test(t)
}

const rtfs = new Map<string, Intl.RelativeTimeFormat>()
const rtf = (locale: string) => {
  let f = rtfs.get(locale)
  if (!f) rtfs.set(locale, (f = new Intl.RelativeTimeFormat(locale, { numeric: 'always' })))
  return f
}

/** "just now", "2 minutes ago", "3 hours ago", "5 days ago" in the dictionary's
 *  locale; empty for an unparsable or zero time. */
export function relativeTime(iso: string, t: Dict, now: number = Date.now()): string {
  const at = Date.parse(iso)
  if (!iso || Number.isNaN(at) || at <= 0 || iso.startsWith('0001-')) return ''
  const s = Math.max(0, Math.round((now - at) / 1000))
  if (s < 45) return t.time.justNow
  const m = Math.round(s / 60)
  if (m < 60) return rtf(t.locale).format(-m, 'minute')
  const h = Math.round(m / 60)
  if (h < 24) return rtf(t.locale).format(-h, 'hour')
  return rtf(t.locale).format(-Math.round(h / 24), 'day')
}

/** Pinned means within a few pixels of the bottom. */
export function isPinned(el: { scrollTop: number; clientHeight: number; scrollHeight: number }): boolean {
  return el.scrollHeight - el.scrollTop - el.clientHeight < 24
}

/**
 * The node a stored ref points at in the current sources, or null.
 * Mirrors state.Resolve: name first, server+port only to disambiguate
 * (or to match a nameless ref).
 */
export function resolveRef(ref: NodeRef, sources: Source[]): NodeView | null {
  const src = sources.find((s) => s.id === ref.source_id)
  if (!src) return null
  const hasAddr = ref.server !== '' || ref.port !== 0
  const addr = (n: NodeView) => n.server === ref.server && n.port === ref.port
  if (ref.name === '') return (hasAddr && src.nodes.find(addr)) || null
  const byName = src.nodes.filter((n) => n.name === ref.name)
  if (byName.length === 0) return null
  if (hasAddr) {
    const exact = byName.find(addr)
    if (exact) return exact
    if (byName.length > 1) return null
  }
  return byName[0]
}
