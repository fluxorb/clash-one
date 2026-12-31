<div align="center">
  <img src="../clash-one-avatar.png" alt="Clash One" width="108" />
  <h1>Clash One</h1>
  <p>All-in-one self-hosted Mihomo Web dashboard for Docker & NAS (<code>linux/amd64</code> / <code>linux/arm64</code>)</p>
  <p>
    <a href="../README.md">简体中文</a> · <strong>English</strong> · <a href="https://github.com/fluxorb/clash-one/tree/main/%E8%BD%AF%E4%BB%B6%E7%95%8C%E9%9D%A2">Screenshots</a>
  </p>
</div>

**Clash One** is an open-source, single-container Web management panel built for Docker and NAS environments with [Mihomo](https://github.com/MetaCubeX/mihomo) built in. Inspired by desktop Clash Verge workflows, it combines Mihomo runtime management, local multi-protocol link parsing, subscription aggregation, native Geo routing templates, real-time monitoring, and in-panel core/Geo maintenance in one lightweight container.

> [!IMPORTANT]
> This project is intended for personal learning and compliant network management only. It does not provide any proxy nodes or subscription services. Do not use it for illegal purposes.

## Quick Start

Choose either method below, then open `http://<host-ip>:7893` to create your admin account directly in the browser. Use only on trusted networks, or place behind HTTPS for remote access.

### Option 1: Docker CLI

```bash
docker run -d \
  --name clash-one \
  --restart unless-stopped \
  -p 7890:7890 \
  -p 7893:7893 \
  -v "$(pwd)/data:/config" \
  -e TZ=Asia/Shanghai \
  fluxorb/clash-one:latest
```

### Option 2: Docker Compose (Recommended)

Save the following as `docker-compose.yml`:

```yaml
services:
  clash-one:
    image: fluxorb/clash-one:latest # Mirror: ghcr.io/fluxorb/clash-one:latest
    container_name: clash-one
    restart: unless-stopped
    ports:
      - "7890:7890" # Mixed proxy port (HTTP / SOCKS5)
      - "7893:7893" # Clash One Web UI
    volumes:
      - ./data:/config
    environment:
      - TZ=Asia/Shanghai
    # Uncomment to enable TUN transparent proxy mode:
    # cap_add:
    #   - NET_ADMIN
    # devices:
    #   - /dev/net/tun:/dev/net/tun
```

Start the container:

```bash
docker compose up -d
```

## Ports & Persistence

| Config | Purpose |
| --- | --- |
| `7893` | Web management dashboard |
| `7890` | HTTP / SOCKS5 mixed proxy |
| `./data:/config` | Persists subscriptions, settings, admin auth (`auth.json`), proxy selections, core binaries/keys, and Geo databases |

**Install on your desktop or home screen (PWA).** Open the panel over trusted HTTPS. Choose the install option in Chrome or Edge, or use Share → Add to Home Screen in Safari on iPhone. Clash One opens in its own window and needs a connection to the panel. It does not cache content for offline use. The web panel still works over HTTP on a LAN IP, but your browser may offer only a shortcut.

## Features

- **Proxy sorting and filtering** — Sort by latency, hide timed-out nodes, or use both options together. Untested nodes follow measured results and precede timeouts. The timeout filter keeps the current selection and untested nodes visible. Your browser remembers both preferences.
- **Mobile layout and app installation** — Swipe across the top menu and tap to switch pages. On phones, connections appear as cards and configuration dialogs scroll. Install the dashboard as a PWA to open it in a separate window.

- **Single-Container & Lightweight** — Built on Alpine Linux with official Mihomo (`v1.19.36` by default) and four Geo databases bundled for `linux/amd64` and `linux/arm64`. Only a single `/config` volume is required for full persistence.
- **100% Local Multi-Protocol Parser** — Paste single or multiple share links (VLESS / REALITY, VMess, Trojan, Shadowsocks, Hysteria2, TUIC, SOCKS5, HTTP(S)), Base64 subscriptions, or Clash YAML directly without relying on third-party online converters.
- **Subscription Aggregation & Usage Tracking** — Mix multiple remote subscriptions with pinned nodes, schedule automatic updates with last-known-good snapshots, and track per-provider traffic usage and expiration dates.
- **Native Geo Routing Templates** — Built on Mihomo native `GEOSITE / GEOIP` and dynamic `include-all` filters with *ACL4SSR Enhanced* and *Global Regional Auto* presets (including dedicated AI, GitHub, Telegram, Media, Microsoft, and Apple groups), or keep original rules for single subscriptions.
- **Per-user traffic** — Select a proxy user to inspect transfer totals and domain usage. Sampling may miss short connections. Traffic without an authenticated username remains unassigned. The default retention period is 7 calendar days. Choose 1, 3, 7 or 30 days, pause collection or clear history in Settings. Protect `/config/traffic.db` because it contains usage records.
- **Real-Time Overview & Diagnostics** — Keeps 1-hour in-memory traffic, TCP/UDP connection, and core memory history; includes built-in website latency tests, Mihomo DNS queries, and 30-second exit IP monitoring with automatic multi-provider fallback (`ipwho.is` → `ip.sb` → `ipinfo.io`).
- **In-Panel Core & Geo Maintenance** — Browse and switch official Mihomo stable releases with live download progress, SHA-256 verification, and rollback on failure; auto-recover, update, or schedule updates for all four Geo databases (`geoip.dat`, `geosite.dat`, `geoip.metadb`, `ASN.mmdb`).
- **Safe Hot-Reload & YAML Editor** — Every config change is validated by Mihomo before committing and hot-reloading, with automatic rollback on invalid configs; includes a syntax-highlighted YAML editor with line numbers, minimap, and fullscreen mode.
- **Flexible Networking & TUN** — Supports HTTP/SOCKS5 mixed port, LAN sharing (`allow-lan`), Fake-IP DNS, TCP concurrent, IPv6, TUN transparent proxy mode, and one-click proxy environment snippets for other Docker containers.
- **HTTP / SOCKS5 proxy authentication** — Enable authentication in Settings and create your first account. The walkthrough shows how to copy connection details, proxy URLs and Docker variables and view traffic in Proxy Users. Disabling authentication keeps accounts and lets anyone who can reach the proxy use it without a password. Admins can view saved passwords. Protect the clipboard and `/config`. Use a trusted network or VPN and HTTPS for remote administration.
- **Proxy address and diagnostics** — A saved address takes priority. Otherwise, the panel uses the LAN IPv4 address from the browser URL when available. Set an address in Proxy Users if needed. The port follows the mixed port unless you specify a Docker host port. These settings only affect connection examples. Overview and Proxy Users both offer in-container checks for HTTP CONNECT, SOCKS5, DNS and internet access.
- **Web-Only Admin Auth** — Create and update the admin account directly in the Web UI with no environment passwords or CLI bootstrap codes; reset credentials anytime by deleting `auth.json` inside the mounted data directory and restarting.
- **Modern Dashboard Experience** — Light mode is the default. Choose dark mode or follow the system theme. The browser remembers your choice. Tools include node latency testing, active connection management, rule search, and live kernel log streaming.

## Project & Credits

[GitHub](https://github.com/fluxorb/clash-one) · [Docker Hub](https://hub.docker.com/r/fluxorb/clash-one) · [Issues](https://github.com/fluxorb/clash-one/issues)

Licensed under [GPL-3.0](../LICENSE). Powered by [Mihomo](https://github.com/MetaCubeX/mihomo). UI workflow inspired by [Clash Verge Rev](https://github.com/clash-verge-rev/clash-verge-rev); overview monitoring and in-panel updater design inspired by [3X-UI](https://github.com/MHSanaei/3x-ui). Independently developed; does not provide proxy nodes or subscription services.

Geo data from [MetaCubeX/meta-rules-dat](https://github.com/MetaCubeX/meta-rules-dat). This product includes GeoLite2 data created by MaxMind, available from [MaxMind](https://www.maxmind.com/).
