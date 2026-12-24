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

# Stage 3: Single all-in-one image based on official metacubex/mihomo
FROM metacubex/mihomo:latest AS mihomo-base
FROM --platform=$BUILDPLATFORM backend-builder AS geo-builder
COPY --from=mihomo-base /root/.config/mihomo/geoip.dat /root/.config/mihomo/geosite.dat /root/.config/mihomo/geoip.metadb /geo/
RUN (wget -T 60 -O /geo/ASN.mmdb https://github.com/MetaCubeX/meta-rules-dat/releases/download/latest/GeoLite2-ASN.mmdb || \
     wget -T 60 -O /geo/ASN.mmdb https://testingcf.jsdelivr.net/gh/MetaCubeX/meta-rules-dat@release/GeoLite2-ASN.mmdb) && \
    tar -czf /geo-backup.tar.gz -C /geo geoip.dat geosite.dat geoip.metadb ASN.mmdb && \
    GEO_TEST_ARCHIVE=/geo-backup.tar.gz go test -count=1 ./internal/mihomo -run '^TestImageArchive$'

# Copy the runtime filesystem without inheriting the upstream anonymous volume.
FROM scratch
COPY --from=mihomo-base --exclude=root/.config/mihomo / /
VOLUME ["/config"]
COPY --from=geo-builder /geo-backup.tar.gz /opt/clash-one/geo-backup.tar.gz
LABEL org.opencontainers.image.title="Clash One" \
      org.opencontainers.image.version="v1.2.0" \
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
