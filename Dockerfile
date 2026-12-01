# Dev toolchain: Go + sing-box (for `sing-box check` in tests)
FROM golang:1.27.4-alpine AS dev
COPY --from=ghcr.io/sagernet/sing-box:v1.14.4 /usr/local/bin/sing-box /usr/local/bin/sing-box

# --- production image ---
# web and build run on the builder's own platform and cross-compile, so a
# multi-arch build does not emulate npm and the Go compiler.
FROM --platform=$BUILDPLATFORM node:22.12-alpine3.19 AS web
WORKDIR /web
COPY web/package.json web/package-lock.json ./
RUN npm ci
COPY web/ ./
RUN npm run build

FROM --platform=$BUILDPLATFORM golang:1.27.4-alpine AS build
ARG TARGETOS TARGETARCH
ARG VERSION=dev
WORKDIR /src
COPY go.mod go.sum* ./
RUN go mod download
COPY . .
COPY --from=web /web/dist ./web/dist
RUN CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH go build -trimpath \
      -ldflags "-s -w -X github.com/codecube01/porthole/internal/version.Version=$VERSION" \
      -o /portholed ./cmd/portholed

FROM ghcr.io/sagernet/sing-box:v1.14.4 AS final
LABEL org.opencontainers.image.source=https://github.com/codecube01/porthole \
      org.opencontainers.image.description="Per-project proxy exits for dev tools" \
      org.opencontainers.image.licenses=MIT
COPY --from=build /portholed /usr/local/bin/portholed
ENV PORTHOLE_DATA=/data \
    PORTHOLE_SINGBOX=/usr/local/bin/sing-box \
    PORTHOLE_PORT_RANGE=1080-1099 \
    PORTHOLE_UI_PORT=2080
VOLUME /data
ENTRYPOINT ["/usr/local/bin/portholed"]
