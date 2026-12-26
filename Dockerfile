# syntax=docker/dockerfile:1.19
# Stage 1: Build Vue 3 + Tailwind frontend (runs natively on build host for fast multi-arch builds)
FROM --platform=$BUILDPLATFORM node:22-alpine AS frontend-builder
WORKDIR /src/frontend
COPY frontend/package*.json ./
RUN npm ci || npm install
COPY frontend/ ./
RUN npm run build

# Stage 2: Cross-compile Go backend with embedded frontend
FROM --platform=$BUILDPLATFORM golang:1.24-alpine AS backend-builder
ARG TARGETOS=linux
ARG TARGETARCH
WORKDIR /src/backend
COPY backend/go.mod backend/go.sum ./
RUN go mod download
COPY backend/ ./
COPY --from=frontend-builder /src/frontend/dist ./web/dist
RUN CGO_ENABLED=0 GOOS=${TARGETOS} GOARCH=${TARGETARCH} go build -ldflags="-s -w" -o /out/clash-one .

# Fetch and verify official releases natively, including when cross-compiling.
FROM --platform=$BUILDPLATFORM golang:1.24-alpine AS resources
ARG MIHOMO_VERSION=v1.19.36
ARG TARGETARCH
WORKDIR /src/backend
COPY backend/go.mod backend/go.sum ./
RUN go mod download
COPY backend/internal/ ./internal/
COPY backend/cmd/resources/ ./cmd/resources/
RUN go run ./cmd/resources "${MIHOMO_VERSION}" "${TARGETARCH}" /out && \
    tar -czf /out/geo-backup.tar.gz -C /out/geo geoip.dat geosite.dat geoip.metadb ASN.mmdb && \
    GEO_TEST_ARCHIVE=/out/geo-backup.tar.gz go test -count=1 ./internal/mihomo -run '^TestImageArchive$'

FROM alpine:3.23
RUN apk add --no-cache ca-certificates tzdata iptables
COPY --from=resources --chmod=0755 /out/mihomo /mihomo
COPY --from=resources /out/geo-backup.tar.gz /opt/clash-one/geo-backup.tar.gz
RUN mkdir -p /var/lib/clash-one && chown 1000:1000 /var/lib/clash-one && chmod 700 /var/lib/clash-one
VOLUME ["/config", "/var/lib/clash-one"]
ENV CORE_DATA_DIR=/var/lib/clash-one
LABEL org.opencontainers.image.title="Clash One" \
      org.opencontainers.image.version="v1.5.0" \
      org.opencontainers.image.source="https://github.com/fluxorb/clash-one" \
      org.opencontainers.image.description="All-in-one Docker/NAS Web dashboard & local subscription manager powered by Mihomo" \
      org.opencontainers.image.licenses="GPL-3.0"

COPY --from=backend-builder /out/clash-one /usr/local/bin/clash-one

ENV TZ=Asia/Shanghai \
    DATA_DIR=/config \
    MIHOMO_BIN=/mihomo \
    MIHOMO_CONTROLLER=127.0.0.1:9090 \
    WEB_ADDR=:7893

EXPOSE 7890 7893

ENTRYPOINT ["/usr/local/bin/clash-one"]
