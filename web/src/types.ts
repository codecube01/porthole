// Mirrors the portholed JSON 1:1 (internal/api, internal/state, internal/health).

export type HealthState = 'ok' | 'wrong_ip' | 'down' | 'core_down' | 'no_profiles' | 'unknown' | ''

export interface Status {
  state: HealthState
  ip: string
  latency_ms: number
  error: string
  hint: string
  current_node: string
  checked_at: string
}

export interface NodeRef {
  source_id: string
  name: string
  server: string
  port: number
}

export interface LaunchPrefs {
  user_data_dir: string
  extra_args: string
}

export type Mode = 'node' | 'auto'

/** What the editor sends; the server ignores `cached`, and keeps `launch` when omitted. */
export interface ProfileInput {
  name: string
  ports: number[]
  mode: Mode | string
  nodes: NodeRef[]
  expected_ip: string[]
  no_proxy: string[]
}

export interface Profile extends ProfileInput {
  launch: Record<string, LaunchPrefs>
  status: Status
  warnings: string[]
}

export interface NodeView {
  name: string
  protocol: string
  server: string
  port: number
}

export interface Source {
  id: string
  kind: 'link' | 'wireguard' | 'subscription' | string
  name: string
  masked: string
  refresh_hours: number
  updated_at: string
  last_error: string
  nodes: NodeView[]
}

export interface Snippets {
  shell: string
  claude_json: string
  jvm: string
  gitconfig: string
}

export interface BrowserBinding {
  label: string
  profile: string
  seen_at: string
}

export interface BrowserInfo {
  id: string
  title: string
  mac_app: string
  linux_bin: string
}

export interface Meta {
  port_range: string
  ui_port: number
  core_running: boolean
  version: string
  /** Last time a terminal hook called porthole (RFC3339), "" if never since start. */
  hook_seen_at?: string
}

export type OS = 'mac' | 'linux'

/** One destination of a profile's open connections (GET /api/profiles/{name}/connections). */
export interface ConnHost {
  host: string
  port: string
  connections: number
  upload: number
  download: number
  since: string
}

/** One site (registrable domain: api.github.com -> github.com) and its destinations. */
export interface ConnGroup {
  domain: string
  connections: number
  upload: number
  download: number
  since: string
  hosts: ConnHost[]
}

export interface ProfileConns {
  count: number
  upload: number
  download: number
  groups: ConnGroup[]
  /** Sites left out (the server lists at most 50). */
  more?: number
  /** The proxy engine or its API is down; nothing is known right now. */
  unavailable?: boolean
}

/** A project folder the terminal reported (GET /api/folders). */
export interface FolderMark {
  path: string
  profile: string
  seen_at: string
  source: string
}

/** A site rule: the domain and its subdomains go through the tunnel `profile`. */
export interface SiteRule {
  domain: string
  profile: string
}

/** GET /api/sites. `default` is where other sites go: "" = direct, else a tunnel. */
export interface SitesView {
  sites: SiteRule[]
  default: string
  pac_url: string
  /** Changes with the PAC's content (the extension puts it in the PAC URL). */
  pac_rev?: string
  /** When the PAC was last fetched (RFC3339), "" if never. */
  pac_seen_at: string
}
