// A fake portholed API for demo.html: made-up keys and tunnels so the real UI
// can be shown (screenshots, docs) without any proxy or secret behind it.
// Addresses are from the documentation ranges (RFC 5737) and example.com.
import type { BrowserBinding, BrowserInfo, ConnGroup, ConnHost, FolderMark, Profile, ProfileConns, SitesView, Snippets, Source, Status } from '../types'

const ago = (sec: number) => new Date(Date.now() - sec * 1000).toISOString()

const SUB = 'src-sub'
const WG = 'src-wg'
const LINK = 'src-link'

const sources = (): Source[] => [
  {
    id: SUB, kind: 'subscription', name: 'Acme VPN', masked: 'https://sub.example.com/•••••', refresh_hours: 12,
    updated_at: ago(3 * 3600), last_error: '',
    nodes: [
      { name: 'NL Amsterdam', protocol: 'vless', server: '198.51.100.10', port: 443 },
      { name: 'DE Frankfurt', protocol: 'hysteria2', server: '198.51.100.24', port: 443 },
      { name: 'FI Helsinki', protocol: 'vless', server: '198.51.100.31', port: 443 },
      { name: 'US Virginia', protocol: 'trojan', server: '198.51.100.77', port: 443 },
    ],
  },
  {
    id: WG, kind: 'wireguard', name: 'Home lab', masked: '[Interface] •••••', refresh_hours: 0,
    updated_at: ago(9 * 86400), last_error: '',
    nodes: [{ name: 'home-lab', protocol: 'wireguard', server: '203.0.113.5', port: 51820 }],
  },
  {
    id: LINK, kind: 'link', name: 'Client VPS', masked: 'trojan://•••••@203.0.113.40:443', refresh_hours: 0,
    updated_at: ago(2 * 86400), last_error: '',
    nodes: [{ name: 'Client VPS', protocol: 'trojan', server: '203.0.113.40', port: 443 }],
  },
]

const ref = (source_id: string, name: string, server: string, port = 443) => ({ source_id, name, server, port })

const ok = (ip: string, latency_ms: number, current_node = ''): Status =>
  ({ state: 'ok', ip, latency_ms, error: '', hint: '', current_node, checked_at: ago(40) })

const profiles = (): Profile[] => [
  {
    name: 'work', ports: [1080], mode: 'node', nodes: [ref(SUB, 'NL Amsterdam', '198.51.100.10')],
    expected_ip: ['198.51.100.10'], no_proxy: [], launch: {}, warnings: [], status: ok('198.51.100.10', 48),
  },
  {
    name: 'client-acme', ports: [1081], mode: 'node', nodes: [ref(LINK, 'Client VPS', '203.0.113.40')],
    expected_ip: ['203.0.113.40'], no_proxy: ['*.internal.example.com'], launch: {}, warnings: [], status: ok('203.0.113.40', 63),
  },
  {
    name: 'research', ports: [1082], mode: 'auto',
    nodes: [ref(SUB, 'DE Frankfurt', '198.51.100.24'), ref(SUB, 'FI Helsinki', '198.51.100.31'), ref(SUB, 'US Virginia', '198.51.100.77')],
    expected_ip: [], no_proxy: [], launch: {}, warnings: [], status: ok('198.51.100.24', 71, 'DE Frankfurt'),
  },
  {
    name: 'home-lab', ports: [1083], mode: 'node', nodes: [ref(WG, 'home-lab', '203.0.113.5', 51820)],
    expected_ip: ['203.0.113.5'], no_proxy: [], launch: {}, warnings: [], status: ok('203.0.113.5', 24),
  },
]

const browsers = (): BrowserBinding[] => [
  { label: 'Work', profile: 'work', seen_at: ago(90) },
  { label: 'Acme client', profile: 'client-acme', seen_at: ago(240) },
]

const folders = (): FolderMark[] => [
  { path: '/Users/me/code/acme-api', profile: 'client-acme', seen_at: ago(120), source: 'terminal' },
  { path: '/Users/me/code/acme-web', profile: 'client-acme', seen_at: ago(3600), source: 'terminal' },
  { path: '/Users/me/code/platform', profile: 'work', seen_at: ago(600), source: 'terminal' },
]

const host = (host: string, connections: number, upload: number, download: number) =>
  ({ host, port: '443', connections, upload, download, since: ago(300) })

/** A site group summed from its hosts. */
const group = (domain: string, hosts: ConnHost[]): ConnGroup => ({
  domain, hosts, since: ago(300),
  connections: hosts.reduce((n, h) => n + h.connections, 0),
  upload: hosts.reduce((n, h) => n + h.upload, 0),
  download: hosts.reduce((n, h) => n + h.download, 0),
})

const connections: Record<string, ProfileConns> = {
  work: { count: 5, upload: 182_000, download: 4_250_000, groups: [
    group('github.com', [host('github.com', 2, 100_000, 2_900_000), host('codeload.github.com', 1, 20_000, 1_000_000)]),
    group('npmjs.org', [host('registry.npmjs.org', 2, 62_000, 350_000)]),
  ] },
  'client-acme': { count: 3, upload: 64_000, download: 910_000, groups: [
    group('example.com', [host('git.example.com', 2, 51_000, 820_000), host('api.example.com', 1, 13_000, 90_000)]),
  ] },
  research: { count: 1, upload: 9_000, download: 220_000, groups: [group('arxiv.org', [host('arxiv.org', 1, 9_000, 220_000)])] },
  'home-lab': { count: 0, upload: 0, download: 0, groups: [] },
}

const browserList: BrowserInfo[] = [
  { id: 'chrome', title: 'Google Chrome', mac_app: 'Google Chrome', linux_bin: 'google-chrome' },
  { id: 'chromium', title: 'Chromium', mac_app: 'Chromium', linux_bin: 'chromium' },
  { id: 'brave', title: 'Brave', mac_app: 'Brave Browser', linux_bin: 'brave-browser' },
]

function snippets(port: number): Snippets {
  const http = `http://127.0.0.1:${port}`
  const env: [string, string][] = [
    ['http_proxy', http], ['https_proxy', http], ['HTTP_PROXY', http], ['HTTPS_PROXY', http],
    ['all_proxy', `socks5://127.0.0.1:${port}`], ['ALL_PROXY', `socks5://127.0.0.1:${port}`],
    ['no_proxy', 'localhost,127.0.0.1'], ['NO_PROXY', 'localhost,127.0.0.1'],
  ]
  return {
    shell: env.map(([k, v]) => `export ${k}='${v}'`).join('\n'),
    claude_json: JSON.stringify({ env: Object.fromEntries(env) }, null, 2),
    jvm: `-DsocksProxyHost=127.0.0.1 -DsocksProxyPort=${port}`,
    gitconfig: `[http "https://git.example.com/"]\n\tproxy = ${http}`,
  }
}

const logs = () => ({
  lines: [
    `${ago(400)} portholed: config applied (4 tunnels)`,
    `${ago(380)} sing-box: inbound/mixed[work]: tcp server started at 127.0.0.1:1080`,
    `${ago(380)} sing-box: inbound/mixed[client-acme]: tcp server started at 127.0.0.1:1081`,
    `${ago(380)} sing-box: inbound/mixed[research]: tcp server started at 127.0.0.1:1082`,
    `${ago(380)} sing-box: inbound/mixed[home-lab]: tcp server started at 127.0.0.1:1083`,
    `${ago(60)} portholed: health: 4 ok`,
  ],
})

const sites = (): SitesView => ({
  sites: [
    { domain: 'acme.example', profile: 'client-acme' },
    { domain: 'acme-cdn.example', profile: 'client-acme' },
    { domain: 'github.com', profile: 'work' },
    { domain: 'npmjs.org', profile: 'work' },
  ],
  default: '',
  pac_url: 'http://127.0.0.1:2080/proxy.pac',
  pac_seen_at: ago(120),
})

function json(data: unknown, status = 200): Response {
  return new Response(JSON.stringify(data), { status, headers: { 'Content-Type': 'application/json' } })
}

/** fetch() replacement answering the porthole API from the demo data. Writes are accepted and change nothing. */
export async function demoFetch(input: RequestInfo | URL, init?: RequestInit): Promise<Response> {
  const url = new URL(typeof input === 'string' ? input : input instanceof URL ? input.href : input.url, 'http://demo')
  const method = (init?.method ?? 'GET').toUpperCase()
  const p = url.pathname
  const parts = p.split('/').filter(Boolean).map(decodeURIComponent) // ['api', 'profiles', name, sub]
  const profile = parts[1] === 'profiles' && parts[2] ? profiles().find((x) => x.name === parts[2]) : undefined

  if (method !== 'GET') {
    if (p === '/api/sites') return json(sites())
    if (profile && parts[3] === 'check') return json(profile.status)
    if (profile) return json(profile)
    return json({})
  }
  switch (p) {
    case '/api/meta': return json({ port_range: '1080-1099', ui_port: 2080, core_running: true, version: '0.1.0', hook_seen_at: ago(120) })
    case '/api/profiles': return json(profiles())
    case '/api/sources': return json(sources())
    case '/api/browsers': return json(browsers())
    case '/api/browsers-list': return json(browserList)
    case '/api/folders': return json(folders())
    case '/api/logs': return json(logs())
    case '/api/sites': return json(sites())
  }
  if (profile) {
    const port = profile.ports[0]
    if (parts[3] === 'connections') return json(connections[profile.name])
    if (parts[3] === 'snippets') return json(snippets(port))
    if (parts[3] === 'launch') {
      const dir = `$HOME/.porthole/chrome-${profile.name}`
      return json({ command: `open -na "Google Chrome" --args --user-data-dir="${dir}" --proxy-server=socks5://127.0.0.1:${port}` })
    }
    if (parts.length === 3) return json(profile)
  }
  return json({ error: 'not in the demo' }, 404)
}
