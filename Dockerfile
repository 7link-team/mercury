FROM golang:1.26.11-bookworm AS service
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY cmd ./cmd
COPY internal ./internal
COPY pkg ./pkg
RUN CGO_ENABLED=0 go build -trimpath -o /out/7link-im ./cmd/7link-im

FROM node:22-bookworm-slim AS web
WORKDIR /src
COPY web/package.json web/package-lock.json ./
RUN npm ci
COPY web/index.html web/console.html web/help.html web/tsconfig.json web/vite.config.js ./
COPY web/src ./src
RUN npm run build

FROM debian:bookworm-slim AS api
RUN apt-get update && apt-get install -y --no-install-recommends ca-certificates curl && rm -rf /var/lib/apt/lists/*
COPY --from=service /out/7link-im /usr/local/bin/7link-im
COPY LICENSE /usr/share/doc/mercury/LICENSE
# Downloaded GeoIP databases; mount a volume here to keep them across restarts.
RUN install -d -o 65534 -g 65534 /var/lib/mercury/geoip
USER 65534:65534
ENTRYPOINT ["/usr/local/bin/7link-im"]

FROM nginx:1.28-alpine AS gateway
COPY LICENSE /usr/share/doc/mercury/LICENSE
COPY deploy/nginx.conf /etc/nginx/conf.d/default.conf
COPY --from=web /src/dist /usr/share/nginx/html
