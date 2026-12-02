// The Sites page model: the flat rule list as the server stores it, grouped
// by tunnel for display. Pure.
import type { SiteRule } from './types'

export interface TunnelSites {
  profile: string
  domains: string[]
}

/** Rules grouped by tunnel: tunnels in first-appearance order, domains in row order. */
export function groupByTunnel(sites: SiteRule[]): TunnelSites[] {
  const out: TunnelSites[] = []
  const at = new Map<string, TunnelSites>()
  for (const s of sites) {
    let g = at.get(s.profile)
    if (!g) {
      g = { profile: s.profile, domains: [] }
      at.set(s.profile, g)
      out.push(g)
    }
    g.domains.push(s.domain)
  }
  return out
}
