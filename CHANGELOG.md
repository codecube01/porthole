# Changelog

All notable changes to porthole are listed here. The format follows
[Keep a Changelog](https://keepachangelog.com/en/1.1.0/), and versions follow
[Semantic Versioning](https://semver.org/). The release workflow uses the
section for the pushed tag as the GitHub release notes.

## [0.2.0] - 2026-12-02

### Changed

- New look: an ops console. A sidebar with the setup steps, Sites and Logs replaces
  the top bar; slate surfaces with green for actions and "up", Fira Sans and Fira Code.
  The Tunnels page is a table (tunnel, ports, server, exit, state) under a row of
  metrics; light and dark themes both meet WCAG AA contrast. New README screenshots.
- Keys: the Add a key form and the Keys help name the supported link schemes
  and what is not supported (AmneziaWG, OpenVPN, `ssr://`, Hysteria v1, bare
  SOCKS/HTTP proxies, subscriptions that return a Clash or sing-box config
  instead of links); so does the README.
- Keys: an unsupported link scheme gets a plain-language error that lists the
  supported ones; an Amnezia `vpn://` key gets its own explanation.

### Fixed

- A WireGuard config with AmneziaWG settings (`Jc`, `S1`, `H1`, `I1`, …) is
  rejected. It used to be accepted as plain WireGuard, losing those settings,
  and its tunnel never connected.

## [0.1.0] - 2026-12-02

First public release.

### Added

- Docker app (sing-box + `portholed`) with a web UI on `127.0.0.1:2080`.
- Keys: share links (`vless`, `hysteria2`/`hy2`, `trojan`, `ss`, `vmess`, `tuic`),
  subscription URLs with periodic refresh, and WireGuard configs.
- Tunnels: one `mixed` (SOCKS5 + HTTP) inbound per tunnel on `127.0.0.1`,
  a chosen node or automatic selection, health checks with exit IP and latency.
- Apps page: connect project folders, a Chrome profile and other tools to a tunnel.
- Host CLI `porthole` for macOS and Linux: a zsh/bash hook driven by `.porthole`
  files, plus `status`, `env`, `ip`, `link`, `unlink`, `folders`, `git add|remove`,
  `setup` and `version`.
- Chrome MV3 extension that sets a proxy per Chrome profile and talks to the UI.
  Besides a tunnel it offers Direct (ignores any system proxy) and By Sites.
- Sites tab: bind sites (a domain and its subdomains) to tunnels and pick where
  all other sites go; porthole serves the rules as a PAC file at `/proxy.pac`
  for Safari and other macOS apps that use the system proxy.
- Connections under each tunnel, grouped by site (`api.github.com` and
  `codeload.github.com` under `github.com`).
- Env snippets (including `JAVA_TOOL_OPTIONS`) and browser launch commands.
- Local-only security model: Host and Origin checks, JSON-only writes, no CORS,
  no framing, secrets masked in the API and redacted in logs.
