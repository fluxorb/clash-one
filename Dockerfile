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
FROM metacubex/mihomo:latest
LABEL org.opencontainers.image.title="Clash One" \
      org.opencontainers.image.version="v1.0.0" \
      org.opencontainers.image.source="https://github.com/fluxorb/clash-one" \
      org.opencontainers.image.description="All-in-one Docker/NAS Web dashboard & local subscription manager powered by Mihomo" \
      org.opencontainers.image.licenses="GPL-3.0"

COPY --from=backend-builder /out/clash-one /usr/local/bin/clash-one

ENV TZ=Asia/Shanghai \
    DATA_DIR=/root/.config/mihomo \
    MIHOMO_BIN=/mihomo \
    MIHOMO_CONTROLLER=127.0.0.1:9090 \
    WEB_ADDR=:8080

EXPOSE 7890 8080

ENTRYPOINT ["/usr/local/bin/clash-one"]
