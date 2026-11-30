# porthole

Per-project proxy exits for your dev tools. porthole is a local Docker app that turns your proxy links and subscriptions into **tunnels**, each listening on its own `127.0.0.1` port. Point a project, a terminal directory or a browser profile at a port and its traffic leaves through that tunnel's exit.

It is not a system VPN: there is no TUN device and no global routing. Only applications that honour a proxy setting are affected.

<!-- TODO: add docs/screenshot.png (dashboard with a couple of tunnels) and reference it here -->

## How it works

```
 curl / git / npm / IDE ─┐
 browser (via extension) ─┼─▶ 127.0.0.1:<port> ─▶ sing-box inbound ─▶ proxy node ─▶ internet
 JVM tools (JAVA_TOOL_…) ─┘     (one per tunnel)       (mixed)
```

One container runs sing-box plus a small Go server with a web UI. Each tunnel gets a `mixed` inbound (SOCKS5 and HTTP on the same port). Pick a node per tunnel in the UI; the config is regenerated and applied for you.

## Quick start

```sh
docker compose up -d
```

Open <http://127.0.0.1:2080> and follow the three steps at the top: **Keys** (paste a proxy link, subscription URL or WireGuard config), **Tunnels** (create a tunnel and choose its node), **Apps** (connect project folders, a browser profile and other apps to the tunnel — each step automatically or by hand).

## Supported inputs

- Share links: `vless://`, `hysteria2://` / `hy2://`, `trojan://`, `ss://`, `vmess://`, `tuic://`
- Link transports: plain TCP, `ws`, `grpc`, `httpupgrade`, `http`/`h2`; TLS and Reality where the link specifies them
- Subscriptions: a URL returning a list of links (plain or base64), refreshed periodically (every 12 h by default)
- WireGuard: paste the `[Interface]` / `[Peer]` config text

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

Build the host CLI (macOS, uses Docker to compile) and put it on your `PATH`:

```sh
make cli                              # -> bin/porthole
sudo cp bin/porthole /usr/local/bin/    # or any directory on PATH
```

Enable the hook — `porthole setup` adds it to your shell's startup file (it asks first): `.zshrc` (in `$ZDOTDIR` when set), `~/.bashrc`, or on macOS `~/.bash_profile` unless that already sources `~/.bashrc`. Or add it yourself:

```sh
eval "$(porthole hook zsh)"
```

Then link a project directory — `porthole link [dir] --tunnel my-project`, the Apps page, or by hand: a `.porthole` file (found in parent directories too) with

```
tunnel = my-project   # '#' starts a comment; TOML quotes ("my-project") are fine too
```

Files with the older `profile = my-project` keep working. New files use `tunnel =`, which CLI builds from before the rename can't read — rebuild with `make cli`.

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

`go install` is not available until the module is published.

### Browser extension (Chrome MV3)

Sets a proxy per Chrome profile. In `chrome://extensions` enable Developer mode, choose "Load unpacked" and select the `extension/` directory. In the popup, name the Chrome profile and pick one of your tunnels — or do it from the Apps page, which talks to the extension in the browser profile it is open in. The UI shows each Chrome profile on the route of the tunnel it uses and on the Apps page; Remove clears an entry, but a Chrome profile that still has the extension set to a tunnel re-registers within 5 minutes. The extension talks to porthole on port 2080; with a different `PORTHOLE_UI_PORT`, set the same number in **porthole port** at the bottom of the popup (the Apps page tells you when they differ). Its page bridge runs on `localhost` / `127.0.0.1` pages; only the porthole UI on that port gets its state or can change it; other local pages hear nothing unless they ask, and then learn only which port it is set to. After updating the repository, click Reload for the extension on `chrome://extensions` and reload open porthole tabs.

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
- The Chrome extension and launch commands cover Chromium-family browsers only.
- Single-user, local use; do not publish the ports.

## Development

```sh
make test            # Go tests in a container (T=./pkg R=TestName to narrow)
make web             # UI tests and build into web/dist
make ext-test        # extension unit tests
make image           # build the production image
make cli             # host CLI -> bin/porthole
```

## License

MIT, see [LICENSE](LICENSE).
