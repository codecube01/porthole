# Changelog

All notable changes to porthole are listed here. The format follows
[Keep a Changelog](https://keepachangelog.com/en/1.1.0/), and versions follow
[Semantic Versioning](https://semver.org/). The release workflow uses the
section for the pushed tag as the GitHub release notes.

## [0.1.0]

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
- Env snippets (including `JAVA_TOOL_OPTIONS`) and browser launch commands.
- Local-only security model: Host and Origin checks, JSON-only writes, no CORS,
  no framing, secrets masked in the API and redacted in logs.
