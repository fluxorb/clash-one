# Clash One (fluxorb/clash-one)

## 项目概述
基于 `metacubex/mihomo:latest` 官方镜像构建的单容器一体代理管理方案（专为 Docker / NAS 场景打造，开源协议 **GPL-3.0**），提供接近桌面端 **Clash Verge** 的 Web 管理体验，并针对纯内核面板的痛点做以下增强：
1. **内置多协议节点解析与订阅转换**：支持直接粘贴单条/多条节点链接（`vless://`、`vmess://`、`trojan://`、`ss://`、`hysteria2://`、`hy2://`、`tuic://`、`socks5://`、`http://`）、Base64 订阅与 Clash YAML 自动识别，无需借助外部在线转换网站。
2. **订阅更新与配置重载实时反馈**：更新订阅时展示实时进度、成功/失败具体原因、耗时、节点数量与 `subscription-userinfo`（流量/到期时间），支持右键菜单编辑配置与在线语法高亮 YAML 编辑器（行号/缩略图/一键全屏），保存或切换配置后自动热重载 `mihomo`。
3. **内置分流与多模板引擎**：基于 Mihomo 原生 `GEOSITE / GEOIP` + `include-all` 动态过滤，内置「ACL4SSR 增强版（不按国家分组）」与「全球地区智能分流版（按国家/地区自动测速分组，自动隐藏空地区）」两套轻量模板，也支持保留原订阅规则（粘贴节点默认开启本地模板，远程机场订阅默认关闭）。

技术栈：
- **底层内核**：`metacubex/mihomo:latest`
- **管理后端**：Go（`backend/`，通过 `embed.FS` 嵌入前端静态资源，守护 `mihomo` 子进程，提供 REST API 与 `/api/mihomo/*` HTTP/WebSocket 反向代理）
- **管理前端**：Vue 3 + Vite + TypeScript + Tailwind CSS v4 + shadcn-vue 风格组件（Reka UI + Lucide + vue-sonner，默认中文界面）

## 开发环境
- 本地已验证工具链：Go `1.27.0`、Node `v26.2.0`、npm `11.13.0`、Docker `29.8.0`。
- 环境变量：复制 `.env.example` 为 `.env`（已加入 `.gitignore`，禁止提交真实密码或密钥）。
  - `WEB_PASSWORD`：可选，设置后开启 Web 管理面板登录密码保护；留空为局域网免密访问（公网部署务必设置）。
  - `DATA_DIR`：配置与持久化数据目录（容器内默认 `/root/.config/mihomo`）。
  - `MIHOMO_BIN`：`mihomo` 可执行文件路径（容器内默认 `/mihomo`）。
  - `MIHOMO_CONTROLLER`：内部控制接口地址（默认 `127.0.0.1:9090`）。
  - `WEB_ADDR`：Web 面板监听地址（默认 `:7893`）。

常用命令：
- 后端单元测试：`go -C backend test -v ./...`
- 前端构建并嵌入后端：`npm --prefix frontend run build:embed`
- 后端本地编译：`go -C backend build -o ../bin/clash-one .`
- Docker 一键构建并启动：`docker compose up -d --build`

## 版本规范与云端双发流程
- 采用语义化版本号 `v主版本.次版本.修订号`（当前源码版本 `v1.0.1`，版本号维护在 `backend/internal/server/handlers.go` 的 `AppVersion` 常量）。
- 每次提交前，必须在 `docs/changelogs/YYYY-MM.md` 中追加带时间戳的变更记录。
- **GitHub 仓库与匿名提交约定**：
  - 官方仓库：`https://github.com/fluxorb/clash-one`（Public，遵循根目录 `LICENSE` GNU GPL-3.0）。
  - 本地仓库已单独配置匿名作者：`user.name = fluxorb`、`user.email = fluxorb@users.noreply.github.com`。
- **GitHub Actions 云端双平台同步发布**（`.github/workflows/docker-publish.yml`）：
  - 使用 `Dockerfile` 的 `--platform=$BUILDPLATFORM` 原生交叉编译，一次云端构建 `linux/amd64` + `linux/arm64` 双架构镜像。
  - 同时推送至 **Docker Hub**（`fluxorb/clash-one`）与 **GitHub Container Registry**（`ghcr.io/fluxorb/clash-one`）。
  - 鉴权方式：GHCR 使用内置 `GITHUB_TOKEN`（`packages: write`）；Docker Hub 使用 GitHub 仓库 **Repository secrets** 中的 `DOCKERHUB_TOKEN`（不在代码或文档中存放明文 Token）。
  - 标签策略：仅保留带 `v` 前缀的版本号标签与 `latest`（不再生成无 `v` 的重复标签）；推送 `v*` 标签（如 `git tag v1.0.1 && git push origin v1.0.1`）自动发布 `v1.0.1` 并同步将 `latest` 更新指向该版本，历史版本标签永久保留。

## 常见问题
- 挂载空数据目录会遮住原镜像的 Geo 文件。构建时将 geoip.dat、geosite.dat、geoip.metadb 和 ASN.mmdb 打包到 `/opt/clash-one/geo-backup.tar.gz`。启动、更新和重载时由 `backend/internal/mihomo/geo.go` 检查并按需恢复。恢复失败时检查数据目录写权限、磁盘空间和备份完整性。
- 测试真实备份时将 `GEO_TEST_ARCHIVE` 设为压缩包绝对路径，再执行 `go -C backend test -count=1 ./internal/mihomo`。MetaDB 的描述字段可为空，严格的 MaxMind Verify 会误判，使用读取元数据和查询测试代替。
- **开启 TUN 透明代理模式**：需在 `docker-compose.yml` 中取消 `cap_add: [NET_ADMIN]` 与 `/dev/net/tun` 挂载注释，并在 Web 面板「设置」中开启 TUN 开关后保存应用。
- **本地无 `mihomo` 二进制时开发**：后端启动时会自动检测 `MIHOMO_BIN` 与 `/mihomo`，未找到时进入待机模式，不阻塞 Web UI 与订阅解析功能调试。
- **GitHub Actions 同步 Docker Hub 简介报 403**：Docker Hub 要求修改仓库简介的 PAT 需具备更高权限；工作流中该步骤已设置 `continue-on-error: true`，不影响双架构镜像发布。

## 其他备忘
- 品牌标识：项目名 **Clash One**，采用无损 SVG「全球节点星轨」图标（`frontend/public/favicon.svg` 与 512×512 PNG `clash-one-avatar.png`）。
- 前端页面默认使用中文，支持浅色/深色主题自动记忆；侧边栏左上角仅展示图标与名称，软件版本与 Mihomo 内核版本统一展示在「设置」页。
- 端口规划：宿主机 `7890` 为混合代理端口（HTTP/SOCKS5），`7893` 为 Clash One Web 管理面板端口。
- 已于 2026-12-24 正式发布 **Clash One `v1.0.0`**，完成 GitHub 开源仓库、GHCR 与 Docker Hub 双架构镜像同步上线。
