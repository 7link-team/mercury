FROM node:22-bookworm-slim AS web
WORKDIR /src
COPY web/package.json web/package-lock.json ./
RUN npm ci
COPY web/index.html web/console.html web/help.html web/tsconfig.json web/vite.config.js web/release-info.mjs ./
COPY web/src ./src
# The release the built-in Help names (web/release-info.mjs); empty for a development image.
ARG IM_RELEASE_TAG=""
ARG GITHUB_REPOSITORY=""
RUN npm run build && find dist -type f -exec gzip -kn {} +

FROM golang:1.26.11-bookworm AS service
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY cmd ./cmd
COPY internal ./internal
COPY pkg ./pkg
COPY --from=web /src/dist/ ./cmd/7link-im/webdist/
RUN CGO_ENABLED=0 go build -trimpath -o /out/7link-im ./cmd/7link-im

FROM debian:bookworm-slim AS server
RUN apt-get update && apt-get install -y --no-install-recommends ca-certificates curl && rm -rf /var/lib/apt/lists/*
COPY --from=service /out/7link-im /usr/local/bin/7link-im
COPY LICENSE /usr/share/doc/mercury/LICENSE
# Downloaded GeoIP databases; mount a volume here to keep them across restarts.
RUN install -d -o 65534 -g 65534 /var/lib/mercury/geoip
USER 65534:65534
ENTRYPOINT ["/usr/local/bin/7link-im"]
