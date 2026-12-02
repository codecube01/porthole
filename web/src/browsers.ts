import { relativeTime } from './helpers'
import type { Dict } from './i18n'
import type { BrowserBinding } from './types'

/** A browser binding's profile for "By Sites": the Chrome profile follows the PAC (Sites tab). */
export const BY_SITES = '@sites'

/** The extension checks in every 5 minutes; a day of silence means it is gone. */
export const STALE_MS = 24 * 3600 * 1000

/** True when the binding has not checked in for over a day (or never did). */
export function isStale(b: BrowserBinding, now: number = Date.now()): boolean {
  const t = Date.parse(b.seen_at)
  if (!b.seen_at || Number.isNaN(t) || t <= 0 || b.seen_at.startsWith('0001-')) return true
  return now - t > STALE_MS
}

/** Chrome profiles currently going out through `profile`. */
export function bindingsFor(profile: string, list: BrowserBinding[], now: number = Date.now()): BrowserBinding[] {
  return list.filter((b) => b.profile === profile && !isStale(b, now))
}

/** Chrome profiles not linked to any existing profile: Direct, a deleted profile, or silent for a day.
 *  By Sites ones are not listed: they follow the Sites tab, which shows them. */
export function unlinkedBindings(list: BrowserBinding[], profiles: string[], now: number = Date.now()): BrowserBinding[] {
  const names = new Set(profiles)
  return list.filter((b) => b.profile !== BY_SITES && (!names.has(b.profile) || isStale(b, now)))
}

/** Why a binding is in the unlinked list, from the user's side. */
export function unlinkedReason(b: BrowserBinding, profiles: string[], t: Dict, now: number = Date.now()): string {
  const seen = relativeTime(b.seen_at, t, now)
  const last = seen ? t.bindings.lastSeen(seen) : t.bindings.neverSeen
  if (!b.profile) return t.bindings.direct(last)
  if (!profiles.includes(b.profile)) return t.bindings.deleted(b.profile, last)
  return t.bindings.silent(b.profile, last)
}

/** The start of a profile's route: its Chrome profiles and bound sites, or "your apps". */
export function appsEnd(bindings: BrowserBinding[], t: Dict, now: number = Date.now(), sites = 0): { label: string; title: string } {
  const withSites = (label: string) => (sites > 0 ? [label, t.route.sites(sites)].filter(Boolean).join(' · ') : label)
  if (!bindings.length) return { label: sites > 0 ? withSites('') : t.route.yourApps, title: '' }
  return {
    label: withSites(t.route.chrome(bindings.map((b) => b.label).join(', '))),
    title: bindings.map((b) => t.route.seen(b.label, relativeTime(b.seen_at, t, now) || t.time.never)).join('\n'),
  }
}
