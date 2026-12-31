<div align="center">
  <img src="./clash-one-avatar.png" alt="Clash One" width="108" />
  <h1>Clash One</h1>
  <p>面向 Docker 与 NAS 的单容器 Mihomo 代理管理面板（<code>linux/amd64</code> / <code>linux/arm64</code>）</p>
  <p>
    <strong>简体中文</strong> · <a href="./docs/README_en.md">English</a> · <a href="https://github.com/fluxorb/clash-one/tree/main/%E8%BD%AF%E4%BB%B6%E7%95%8C%E9%9D%A2">软件界面</a>
  </p>
</div>

**Clash One** 是一款专为 Docker 与 NAS 打造的开源 Web 代理管理面板，内置 [Mihomo](https://github.com/MetaCubeX/mihomo) 内核。它提供简洁现代的中文界面与接近桌面端 Clash Verge 的操作体验，将内核运行、多协议节点解析、订阅聚合、原生分流与在线维护集成在单个轻量容器中。

> [!IMPORTANT]
> 本项目仅供个人学习与合规网络管理使用，不提供任何代理节点或订阅服务。请勿将其用于非法用途。

## 快速部署

任选一种方式。启动后访问 `http://<主机IP>:7893`，直接在网页创建管理员账号与密码。仅在可信网络使用，远程访问请配置 HTTPS。

### 方式一：Docker CLI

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

### 方式二：Docker Compose（推荐）

将以下内容保存为 `docker-compose.yml`：

```yaml
services:
  clash-one:
    image: fluxorb/clash-one:latest # 备用镜像：ghcr.io/fluxorb/clash-one:latest
    container_name: clash-one
    restart: unless-stopped
    ports:
      - "7890:7890" # 混合代理端口 (HTTP / SOCKS5)
      - "7893:7893" # Clash One Web 管理面板
    volumes:
      - ./data:/config
    environment:
      - TZ=Asia/Shanghai
    # 如需开启 TUN 透明代理模式，取消下方注释：
    # cap_add:
    #   - NET_ADMIN
    # devices:
    #   - /dev/net/tun:/dev/net/tun
```

在文件所在目录启动服务：

```bash
docker compose up -d
```

## 端口与数据挂载

| 配置 | 用途 |
| --- | --- |
| `7893` | Web 管理面板 |
| `7890` | HTTP / SOCKS5 混合代理 |
| `./data:/config` | 保存订阅、设置、管理员认证（`auth.json`）、节点选择、内核文件及 Geo 数据库，重建容器时沿用原目录 |

**安装到桌面或主屏幕（PWA）**　使用受信任的 HTTPS 地址打开面板，在 Chrome 或 Edge 菜单中选择安装应用，或在 iPhone Safari 中选择「分享 → 添加到主屏幕」。安装后可从 Clash One 图标独立打开，仍需能连接到面板。应用不做离线缓存。通过局域网 IP 使用普通 HTTP 时可照常访问网页版，但浏览器可能只提供快捷方式。

## 功能

- **代理节点筛选**——可单独开启「延迟排序」和「隐藏超时」。按延迟从低到高排列时，未测速节点排在有效结果之后，超时节点排在最后。隐藏超时仍会保留当前选中节点和未测速节点，浏览器会记住两项偏好。
- **手机布局与桌面安装**——手机上左右滑动顶部菜单，点选切换页面。连接按卡片展示，配置弹窗支持滚动。可将面板作为 PWA 安装到桌面或主屏幕，独立窗口打开。

- **单容器轻量一体**——基于 Alpine Linux，内置官方 Mihomo 内核（默认 `v1.19.36`）与四套 Geo 数据库，原生支持 `linux/amd64` 与 `linux/arm64`，仅需挂载单个 `/config` 目录即可持久化全部数据。
- **纯本地多协议解析**——支持直接粘贴单条或多条节点链接（VLESS / REALITY、VMess、Trojan、Shadowsocks、Hysteria2、TUIC、SOCKS5、HTTP(S)）、Base64 订阅与 Clash YAML 自动识别，无需借助第三方在线转换网站。
- **多订阅聚合与流量统计**——支持多机场订阅与固定节点混贴聚合、定时/手动更新与失败保留快照，按机场来源独立展示剩余可用流量、已用额度与到期时间。
- **内置原生分流模板**——基于 Mihomo 原生 `GEOSITE / GEOIP` 与 `include-all` 动态过滤，提供「ACL4SSR 增强版」与「全球地区智能分流」，涵盖 AI 服务、GitHub、电报、国外媒体、微软、苹果等主流分组；单订阅也支持关闭模板以保留原分流规则。
- **用户流量统计**——点击「代理用户」中的用户名，查看活跃连接、上传下载量和各域名用量。统计基于 Mihomo 的连接采样，可能漏掉短连接。未提供认证用户名的连接不会分配给个人。默认按自然日保留 7 天，可在设置中改为 1、3、7 或 30 天，也可关闭或清空。请保护 `/config/traffic.db` 中的访问记录。
- **实时总览与连通性检测**——保留最近 1 小时上传/下载速率、TCP/UDP 连接趋势与内核内存采样；内置常用网站延迟测试、内核 DNS 查询，以及每 30 秒自动检测并支持多源降级（`ipwho.is` → `ip.sb` → `ipinfo.io`）的出口 IP 监控。
- **内核与 Geo 数据库在线维护**——可在面板内查看并切换 Mihomo 官方稳定版（实时下载进度、SHA-256 校验与失败回滚）；四套 Geo 数据库（`geoip.dat`、`geosite.dat`、`geoip.metadb`、`ASN.mmdb`）支持离线自动恢复、单独/全量更新与定时更新。
- **安全热重载与在线编辑器**——所有配置变更先经内核校验再落盘热重载，坏订阅或错误配置自动回滚；内置支持行号、YAML 语法高亮、缩略图与全屏模式的在线编辑器。
- **灵活的网络与透明代理**——提供 HTTP/SOCKS5 混合代理端口、局域网共享（`allow-lan`）、Fake-IP DNS、TCP 并发、IPv6 与 TUN 透明网关模式，支持分别复制其他 Docker 容器的代理环境变量名和变量值。
- **HTTP / SOCKS5 代理认证**——在「设置 → 代理与网络」首次开启时只需创建账号。跟随引导，在「代理用户」中为各应用复制连接参数、完整代理地址或 Docker 环境变量，查看流量统计。关闭认证会保留账号，能连接该端口的客户端都可免密使用。管理员可查看明文密码，请保护剪贴板和 `/config`，在可信网络或 VPN 中使用代理，远程管理请启用 HTTPS。
- **代理地址与自检**——优先使用手动保存的地址，否则自动使用访问面板的局域网 IPv4。无法识别时可在「代理用户」中填写。端口默认跟随混合端口，也可指定 Docker 映射端口。这些设置仅影响连接参数。总览和代理用户页均可从容器内测试 HTTP CONNECT、SOCKS5、DNS 和外网连通性。
- **网页统一认证**——Web 界面为唯一的管理员初始化与修改账号密码入口，无需配置容器环境变量或命令行初始化码；忘记密码时只需删除挂载目录中的 `auth.json` 并重启容器即可重新初始化，不影响已有订阅与节点。
- **全中文界面与日常监控**——默认浅色，可切换深色或跟随系统，自动记住主题偏好，提供代理节点延迟测速、活跃连接管理、分流规则检索与内核实时日志流。

## 项目信息与致谢

[GitHub](https://github.com/fluxorb/clash-one) · [Docker Hub](https://hub.docker.com/r/fluxorb/clash-one) · [问题反馈](https://github.com/fluxorb/clash-one/issues)

本项目采用 [GPL-3.0](LICENSE) 开源协议，基于 [Mihomo](https://github.com/MetaCubeX/mihomo) 内核；界面交互参考 [Clash Verge Rev](https://github.com/clash-verge-rev/clash-verge-rev)，总览监控与在线更新思路参考 [3X-UI](https://github.com/MHSanaei/3x-ui)。项目独立开发，不提供代理节点或订阅服务。

Geo 数据来自 [MetaCubeX/meta-rules-dat](https://github.com/MetaCubeX/meta-rules-dat)。This product includes GeoLite2 data created by MaxMind, available from [MaxMind](https://www.maxmind.com/).
