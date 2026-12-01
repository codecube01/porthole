# Contributing

Issues and pull requests are welcome. For anything larger than a small fix,
open an issue first so we can agree on the approach.

## Development

You need Docker and `make`; Go and Node run in containers.

```sh
make lint       # gofmt + go vet
make test       # Go tests (T=./internal/cli R=TestName to narrow); golden configs are checked by the real sing-box
make web        # UI tests, then build into web/dist
make ext-test   # extension tests
make demo       # the UI on fake data (web/src/demo) at http://127.0.0.1:5173/demo.html?lang=en
make up         # build the image from this checkout and (re)start the container
make cli        # host CLI -> bin/porthole
```

CI runs the same targets on every pull request. Please add a test with every
behaviour change, and keep secrets and real server addresses out of fixtures
(use `example.com` and `203.0.113.0/24`).

## Releasing

1. Set the new version in `extension/manifest.json` and `web/package.json`.
2. Add a `## [X.Y.Z] - YYYY-MM-DD` section to `CHANGELOG.md`.
3. Commit, then tag and push: `git tag vX.Y.Z && git push origin vX.Y.Z`.

The release workflow checks that the tag matches both manifests, publishes
`ghcr.io/codecube01/porthole:X.Y.Z` (amd64 and arm64), and creates a GitHub
release with the CLI binaries, the extension zip, a `docker-compose.yml` pinned
to the version, and `SHA256SUMS`. The binary version comes from the tag.
