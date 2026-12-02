# porthole

Per-project proxy exits for your dev tools. porthole is a local Docker app that turns your proxy links and subscriptions into **tunnels**, each listening on its own `127.0.0.1` port. Point a project, a terminal directory or a browser profile at a port and its traffic leaves through that tunnel's exit.

It is not a system VPN: there is no TUN device and no global routing. Only applications that honour a proxy setting are affected.

<picture>
  <source media="(prefers-color-scheme: dark)" srcset=".github/screenshot-dark.png">
  <img alt="porthole web UI: the Tunnels page with tunnels, their ports, nodes and exit IPs" src=".github/screenshot-light.png">
</picture>

## Quick start

**1. Start it** (you need Docker):

```sh
mkdir porthole && cd porthole
curl -fsSLO https://github.com/codecube01/porthole/releases/latest/download/docker-compose.yml
docker compose up -d
```

**2. Open <http://127.0.0.1:2080>.**

**3. Follow the steps at the top of the page:**

1. **Keys** — paste your proxy link (`vless://…`, `hy2://…`, …), subscription URL or WireGuard config.
2. **Tunnels** — create a tunnel and pick a server. It gets a port, e.g. `127.0.0.1:1080`.
3. **Apps** — send a terminal folder, a Chrome profile or another app through that tunnel.

That's it. The sections below explain each part in detail.

## How it works

```
 curl / git / npm / IDE ─┐
 browser (via extension) ─┼─▶ 127.0.0.1:<port> ─▶ sing-box inbound ─▶ proxy node ─▶ internet
 JVM tools (JAVA_TOOL_…) ─┘     (one per tunnel)       (mixed)
```

One container runs sing-box plus a small Go server with a web UI. Each tunnel gets a `mixed` inbound (SOCKS5 and HTTP on the same port). Pick a node per tunnel in the UI; the config is regenerated and applied for you.

## Supported inputs

- Share links: `vless://`, `hysteria2://` / `hy2://`, `trojan://`, `ss://`, `vmess://`, `tuic://`
- Link transports: plain TCP, `ws`, `grpc`, `httpupgrade`, `http`/`h2`; TLS and Reality where the link specifies them
- Subscriptions: a URL returning a list of links (plain or base64), refreshed periodically (every 12 h by default)
- WireGuard: paste the `[Interface]` / `[Peer]` config text

Not supported:

- AmneziaWG: Amnezia `vpn://` keys and WireGuard configs with AmneziaWG settings (`Jc`, `S1`, `H1`, `I1`, …). porthole runs on upstream sing-box, which has plain WireGuard only, so it rejects these keys instead of creating a tunnel that never connects.
- OpenVPN, ShadowsocksR (`ssr://`), Hysteria v1 (`hysteria://`)
- Bare SOCKS/HTTP proxy addresses (`socks5://…`, `http://user:pass@host:port`)
- Subscriptions that return a ready-made client config (Clash YAML, sing-box JSON) instead of a list of links. porthole builds its own sing-box config from links, so it needs the links themselves

## Ports

| Variable | Default | Meaning |
|---|---|---|
| `PORTHOLE_PORTS` | `1080-1099` | Proxy port range, published on `127.0.0.1` only |
| `PORTHOLE_UI_PORT` | `2080` | Web UI / API port on `127.0.0.1` |

Set them in the environment or in a `.env` file next to `docker-compose.yml` (see `.env.example`):

```sh
PORTHOLE_PORTS=1180-1199 PORTHOLE_UI_PORT=2180 docker compose up -d
```

Tunnel names are slugs: `^[a-z0-9][a-z0-9-]{0,30}$`. State lives in `./data` (mounted at `/data`). (The API and the code call tunnels *profiles*.)

## Using a tunnel

### Shell snippets

The UI generates env snippets for a tunnel (`<p>` is its first port):

- `http_proxy`, `https_proxy` (and uppercase) = `http://127.0.0.1:<p>`
- `all_proxy` / `ALL_PROXY` = `socks5://127.0.0.1:<p>`
- `no_proxy` / `NO_PROXY` = `localhost,127.0.0.1` plus the tunnel's extra list
- `JAVA_TOOL_OPTIONS` = `-DsocksProxyHost=127.0.0.1 -DsocksProxyPort=<p>`

### Per-directory CLI hook (`.porthole`)

Install the host CLI (macOS or Linux) on your `PATH`. Release binaries are `porthole-darwin-arm64`, `porthole-darwin-amd64`, `porthole-linux-amd64` and `porthole-linux-arm64`:

```sh
curl -fsSL -o porthole https://github.com/codecube01/porthole/releases/latest/download/porthole-darwin-arm64
chmod +x porthole && sudo mv porthole /usr/local/bin/
porthole version
```

Or, with Go: `go install github.com/codecube01/porthole/cmd/porthole@latest`. Or from a checkout: `make cli` (builds `bin/porthole` in Docker). Checksums are in each release's `SHA256SUMS`.

Enable the hook — `porthole setup` adds it to your shell's startup file (it asks first): `.zshrc` (in `$ZDOTDIR` when set), `~/.bashrc`, or on macOS `~/.bash_profile` unless that already sources `~/.bashrc`. Or add it yourself:

```sh
eval "$(porthole hook zsh)"
```

Then link a project directory — `porthole link [dir] --tunnel my-project`, the Apps page, or by hand: a `.porthole` file (found in parent directories too) with

```
tunnel = my-project   # '#' starts a comment; TOML quotes ("my-project") are fine too
```

The older spelling `profile = my-project` is accepted too.

On `cd` into the directory the proxy variables are exported; when you leave, the previous values are restored, direnv-style. Variables that were not exported before are unset on leave, and manual edits to the managed variables are overwritten on leave. If a folder's tunnel can't be resolved (porthole is down and nothing is cached, or the tunnel is gone), the proxy is turned off rather than left on the previous folder's tunnel.

Unlike direnv there is no approval step: a `.porthole` that comes with a cloned repository takes effect on `cd`. It can only pick one of your own tunnels by name, never add one.

Other commands:

```
porthole status                        # tunnels, ports, state, exit IP
porthole env <tunnel>                  # print the env (--format shell|json)
porthole ip <tunnel>                   # exit IP seen through the tunnel
porthole link [dir] --tunnel <name>    # write .porthole (--force to switch tunnels)
porthole unlink [dir]                  # remove .porthole and forget the folder
porthole folders                       # folders the terminal reported
porthole git add <host> --tunnel <name>   # git for one host through a tunnel (git remove <host> undoes)
```

The hook tells porthole which folder switched the shell, so the Apps page lists folders linked from the terminal too.

The CLI talks to `http://127.0.0.1:2080`. If you changed `PORTHOLE_UI_PORT`, export `PORTHOLE_URL` (e.g. `export PORTHOLE_URL=http://127.0.0.1:2180`) before the hook line.
### Browser extension (Chrome MV3)

Sets a proxy per Chrome profile. It is not in the Chrome Web Store yet: download `porthole-extension.zip` from the [latest release](https://github.com/codecube01/porthole/releases/latest) and unzip it (or use `extension/` in a checkout), then in `chrome://extensions` enable Developer mode, choose "Load unpacked" and select that directory. In the popup, name the Chrome profile and pick one of your tunnels — or do it from the Apps page, which talks to the extension in the browser profile it is open in. The UI shows each Chrome profile on the route of the tunnel it uses and on the Apps page; Remove clears an entry, but a Chrome profile that still has the extension set to a tunnel re-registers within 5 minutes. The extension talks to porthole on port 2080; with a different `PORTHOLE_UI_PORT`, set the same number in **porthole port** at the bottom of the popup (the Apps page tells you when they differ). Its page bridge runs on `localhost` / `127.0.0.1` pages; only the porthole UI on that port gets its state or can change it; other local pages hear nothing unless they ask, and then learn only which port it is set to. After updating it, click Reload for the extension on `chrome://extensions` and reload open porthole tabs.

In the popup and on the Apps page, besides a tunnel there are two more choices: **Direct** sends this Chrome profile straight out, ignoring any system proxy, and **By Sites** makes it follow the Sites tab (below) through porthole's PAC file. An extension loaded before these existed keeps its old behaviour (Direct falls back to the system proxy) until you reload it.

### Sites (Safari and other macOS apps)

This is an optional extra. Most of the time it is simpler to give each browser, or each Chrome profile, its own tunnel (the extension or a launch command, see above) and leave Sites empty. Use Sites when you need Safari, which can't be split that way, or want one browser to send different sites through different tunnels.

Safari has no proxy API for extensions and no proxy per window or profile: it always uses the macOS system proxy. The **Sites** tab covers it by site instead: bind domains to tunnels (a domain includes its subdomains; a pasted URL keeps only the host) and choose where all other sites go — directly or through a tunnel. porthole serves these rules as a PAC file at `http://127.0.0.1:2080/proxy.pac`, generated on every request, so a change applies on the next fetch.

Set it up once: System Settings → Network → (your network) → Details → Proxies → turn on **Automatic proxy configuration** and paste that URL. Safari, Mail, Slack and other apps that use the system proxy then follow the rules; restart Safari if a change does not show up. The tab shows when the PAC was last fetched, so you can see the setting is in place.

- Browsers and macOS cache the PAC. A Chrome profile on By Sites reloads it at once when you change the rules in the porthole tab open in that profile, and other Chrome profiles within 5 minutes; Safari and other apps may need a restart.
- Local names (`localhost`, plain host names, `*.local`) and private IP addresses always go direct.
- porthole's own servers always go direct too: the nodes of your keys (with the TLS names they present — for Reality that is some other site) and the subscription hosts. Docker Desktop sends container traffic through the system proxy, so without this a tunnel would loop into itself.
- A bound site never falls back to direct while porthole runs: if its tunnel is down, the site fails rather than leaking.
- When porthole is stopped, macOS cannot fetch the PAC and falls back to direct, so bound sites open directly. Stop porthole only when that is fine, or turn the setting off.
- Only the system fetcher and the browser's own proxy code may read the PAC: requests a web page makes for it are refused, so other sites can't learn your site list.

### Browser launch commands

For Chrome, Comet, Chromium, Brave and Arc the UI generates a command (macOS or Linux) that starts a separate browser instance with its own `--user-data-dir` and `--proxy-server=socks5://127.0.0.1:<port>`.

## Security model

- Everything binds to `127.0.0.1`; nothing is exposed to the network.
- The API rejects requests whose `Host` is not `localhost`/`127.0.0.1` with the UI port (DNS rebinding), and non-GET requests whose `Origin` is not the UI itself (CSRF; the extension is allowed only for registering its browser). Writes must be `application/json`. No CORS headers are sent, and no other site may frame the UI (`X-Frame-Options: DENY`, `frame-ancestors 'none'`).
- There is no password, by design: the app is reachable only from your machine.
- The API never returns keys or raw links (they are masked), and logs are redacted.
- `data/` holds your secrets (state is written with mode `0600`). Never commit it or share it.

## Limitations

- Only proxy-aware applications are covered; there is no TUN or system-wide mode.
- The Chrome extension and launch commands cover Chromium-family browsers only; Safari is covered per site through the Sites tab (macOS system proxy), not per profile.
- Single-user, local use; do not publish the ports.
- The CLI hook supports zsh and bash on macOS and Linux; Windows is not supported.

## Development

```sh
make lint            # gofmt + go vet
make test            # Go tests in a container (T=./pkg R=TestName to narrow)
make web             # UI tests and build into web/dist
make demo            # UI with made-up tunnels at http://127.0.0.1:5173/demo.html?lang=en (screenshots)
make ext-test        # extension unit tests
make up              # build the image from this checkout and (re)start it
make cli             # host CLI -> bin/porthole
make dist            # release assets -> dist/
```

See [CONTRIBUTING.md](CONTRIBUTING.md) for the release steps and [SECURITY.md](SECURITY.md) for reporting vulnerabilities. Changes are listed in [CHANGELOG.md](CHANGELOG.md).

## License

MIT, see [LICENSE](LICENSE).
