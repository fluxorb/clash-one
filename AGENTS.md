# Mihomo Verge Docker (mihomo-verge)

## 项目概述
基于 `metacubex/mihomo:latest` 官方镜像构建的单容器一体代理管理方案，提供接近桌面端 **Clash Verge** 的 Web 管理体验，并针对纯内核面板的痛点做以下增强：
1. **内置多协议节点解析与订阅转换**：支持直接粘贴单条/多条节点链接（`vless://`、`vmess://`、`trojan://`、`ss://`、`hysteria2://`、`hy2://`、`tuic://`、`socks5://`、`http://`）、Base64 订阅与 Clash YAML 自动识别，无需借助外部在线转换网站。
2. **订阅更新与配置重载实时反馈**：更新订阅时展示实时进度、成功/失败具体原因、耗时、节点数量与 `subscription-userinfo`（流量/到期时间），切换或修改配置后自动热重载 `mihomo` 并反馈结果。
3. **内置分流与多模板引擎**：基于 Mihomo 原生 `GEOSITE / GEOIP` + `include-all` 动态过滤，内置「ACL4SSR 增强版（不按国家分组）」与「全球地区智能分流版（按国家/地区自动测速分组）」两套轻量模板，也支持保留原订阅规则（粘贴节点默认开启本地模板，远程机场订阅默认关闭）。

技术栈：
- **底层内核**：`metacubex/mihomo:latest`
- **管理后端**：Go（`backend/`，通过 `embed.FS` 嵌入前端静态资源，守护 `mihomo` 子进程，提供 REST API 与 `/api/mihomo/*` HTTP/WebSocket 反向代理）
- **管理前端**：Vue 3 + Vite + TypeScript + Tailwind CSS v4 + shadcn-vue 风格组件（Reka UI + Lucide + vue-sonner，默认中文界面）

## 开发环境
- 本地已验证工具链：Go `1.27.0`、Node `v26.2.0`、npm `11.13.0`、Docker `29.8.0`。
- 环境变量：复制 `.env.example` 为 `.env`（已加入 `.gitignore`，禁止提交真实密码或密钥）。
  - `WEB_PASSWORD`：可选，设置后开启 Web 管理面板登录密码保护；留空为局域网免密访问。
  - `DATA_DIR`：配置与持久化数据目录（容器内默认 `/root/.config/mihomo`）。
  - `MIHOMO_BIN`：`mihomo` 可执行文件路径（容器内默认 `/mihomo`）。
  - `MIHOMO_CONTROLLER`：内部控制接口地址（默认 `127.0.0.1:9090`）。
  - `WEB_ADDR`：Web 面板监听地址（默认 `:8080`）。

常用命令：
- 后端单元测试：`go -C backend test -v ./...`
- 前端构建并嵌入后端：`npm --prefix frontend run build:embed`
- 后端本地编译：`go -C backend build -o ../bin/mihomo-verge .`
- Docker 一键构建并启动：`docker compose up -d --build`

## 版本规范
- 采用语义化版本号 `v主版本.次版本.修订号`（`v0.1.0` 起步）。
- 每次提交前，必须在 `docs/changelogs/YYYY-MM.md` 中追加带时间戳的变更记录。

## 常见问题
- **开启 TUN 透明代理模式**：需在 `docker-compose.yml` 中取消 `cap_add: [NET_ADMIN]` 与 `/dev/net/tun` 挂载注释，并在 Web 面板「设置」中开启 TUN 开关后保存应用。
- **本地无 `mihomo` 二进制时开发**：后端启动时会自动检测 `MIHOMO_BIN` 与 `/mihomo`，未找到时进入待机模式，不阻塞 Web UI 与订阅解析功能调试。

## 其他备忘
- 前端页面默认使用中文，支持浅色/深色主题自动记忆。
- 端口规划：宿主机 `7890` 为混合代理端口（HTTP/SOCKS5），`8080` 为 Mihomo Verge Web 管理面板端口。
- 已于 2026-12-23 在本地 Docker Desktop 完成首次镜像构建与实机运行验证（内置内核 `mihomo v1.19.35`，已补充 `.dockerignore` 排除宿主机依赖目录）。

- 已于 2026-12-24 正式发布 **Clash One `v1.0.0`** 至 GitHub（`https://github.com/fluxorb/clash-one`），并通过 GitHub Actions 自动构建发布 `linux/amd64` + `linux/arm64` 双架构镜像至 GHCR（`ghcr.io/fluxorb/clash-one:latest` / `v1.0.0`）。
