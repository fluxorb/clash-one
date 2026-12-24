# Clash One

**专为 Docker / NAS 打造的单容器一体代理管理面板**，内置 **Mihomo** 内核、纯本地多协议节点解析引擎与轻量原生分流模板，开箱即用，支持 `linux/amd64` 与 `linux/arm64` 双架构（群晖、飞牛、极空间、Unraid、威联通、软路由通用）。

- **GitHub 源码与问题反馈（Issue / PR）**：https://github.com/fluxorb/clash-one
- **Docker Hub 镜像**：`fluxorb/clash-one:latest`（https://hub.docker.com/r/fluxorb/clash-one ）
- **GHCR 备用镜像**：`ghcr.io/fluxorb/clash-one:latest`

> **开源与免责声明**：本项目为独立开发的 Web 管理面板，底层驱动基于 [MetaCubeX/mihomo](https://github.com/MetaCubeX/mihomo)，界面交互受 [Clash Verge Rev](https://github.com/clash-verge-rev/clash-verge-rev) 启发，与官方团队无关。本项目不提供、不内置任何代理节点或订阅服务，仅用于学习与合法网络代理配置管理，遵循 **GPL-3.0** 开源协议。

---

## 核心特性

- **单容器双架构一体**：内置 Mihomo 内核与现代深浅双色 Web 面板，无需分开部署内核与前端，原生支持 `amd64` / `arm64`。
- **纯本地节点解析与转换**：支持直接粘贴单条/多条节点链接（`vless://`、`vmess://`、`trojan://`、`ss://`、`hysteria2://`、`hy2://`、`tuic://`、`socks5://`、`http://`）、Base64 订阅与 Clash YAML 自动识别，节点全程不经过任何第三方转换站。
- **两套轻量原生分流模板**：基于 Mihomo 原生 `GEOSITE / GEOIP` + `include-all` 动态过滤，配置仅数十行：
  - **ACL4SSR 增强版**（不按国家分组，经典 Emoji 业务分流 + 去广告 + AI 分流 + 自动测速）
  - **全球地区智能分流版**（按香港/台湾/日本/新加坡/美国/欧洲等自动测速分组，自动隐藏空地区）
  - 粘贴节点默认开启本地模板，远程机场订阅默认关闭以保留原订阅规则。
- **高颜值内置编辑器与实时反馈**：支持订阅拉取耗时/流量/到期时间/失败原因实时展示，支持右键卡片编辑配置或直接在线编辑 YAML（带行号、语法高亮、右侧缩略图跳转、一键全屏），保存后自动热重载内核。

---

## 快速部署

### 如何选择导入方式

两个入口都支持节点与订阅混合导入。固定节点优先保留原名，重名的订阅节点自动编号。纯固定节点无需刷新，更新间隔设为 0 时仅手动更新。订阅内容必须通过内核校验，更新失败时保留原配置并显示原因。

- **粘贴节点导入**可以混贴节点链接和订阅地址，每行一条或用 `|` 分隔。预览和导入时会请求订阅服务器，保存的是本地节点快照。也可以单独粘贴 Clash YAML 或 Base64 内容。
- **导入订阅链接**也支持节点和订阅混贴。单个订阅可保留原规则。多来源按输入顺序合并节点，统一使用本地模板。要长期保留手动节点，请将节点链接添加到「编辑配置」的来源列表。手动或定时更新仅拉取订阅，固定节点从原始链接重新解析。重复订阅只拉取一次，同名节点自动编号。来源失败时保留上次成功的配置。单次聚合最多 32 个订阅地址，合计最多 16 MiB。
- **区分代理和订阅**。粘贴时，带端口且没有查询参数和有效路径的 HTTP(S) 地址默认为代理。可使用 `sub:https://example.org:8443` 强制按订阅解析，或使用 `proxy:http://example.org:8080` 强制按代理解析。

### 方式一：Docker CLI

```bash
docker run -d \
  --name clash-one \
  --restart unless-stopped \
  -p 7890:7890 \
  -p 7893:7893 \
  -v "$(pwd)/data:/config" \
  -e TZ=Asia/Shanghai \
  -e WEB_PASSWORD="" \
  fluxorb/clash-one:latest
```

### 方式二：Docker Compose（推荐）

创建 `docker-compose.yml`：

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
      # 公网部署请务必设置访问密码；留空为局域网免密访问
      - WEB_PASSWORD=
    # 如需开启 TUN 透明代理模式，取消下方注释：
    # cap_add:
    #   - NET_ADMIN
    # devices:
    #   - /dev/net/tun:/dev/net/tun
```

启动服务：

```bash
docker compose up -d
```

启动完成后，浏览器访问 `http://<你的IP>:7893` 进入管理面板。

**离线恢复**。镜像内置 GeoIP、GeoSite、MetaDB 和 ASN 四个数据库的压缩备份。启动和在线更新时检查四个库。热重载前检查文件状态，仅重新校验有变化的库，缺失或损坏时自动从镜像恢复。恢复失败会中止本次重载并提示原因。在线更新使用 jsDelivr，离线备份不保证是最新版本。远程订阅和外部规则仍需联网。

---

## 端口说明

| 容器端口 | 协议 | 默认映射 | 含义与用途 |
| :---: | :---: | :---: | :--- |
| `7893` | TCP (HTTP/WS) | `7893:7893` | **Clash One Web 管理面板端口**，提供页面访问、订阅管理与内核接口反代 |
| `7890` | TCP / UDP | `7890:7890` | **混合代理端口（HTTP + SOCKS5）**，供局域网设备或其他 Docker 容器配置代理 |
| `9090` | TCP (仅容器内) | 无需映射 | Mihomo 内核内部控制接口（默认仅监听 `127.0.0.1:9090`，由 Web 面板内部鉴权代理，不建议直接暴露） |

---

## 环境变量与数据卷

| 环境变量 | 默认值 | 说明 |
| :--- | :--- | :--- |
| `WEB_PASSWORD` | 空（免密） | Web 管理面板登录密码；**若映射到公网务必设置强密码** |
| `TZ` | `Asia/Shanghai` | 容器时区（影响日志时间与订阅到期时间显示） |
| `DATA_DIR` | `/config` | 持久化数据目录（存放 `state.json`、`config.yaml` 及 Geo 数据库） |
| `WEB_ADDR` | `:7893` | Web 管理面板容器内监听地址 |
| `MIHOMO_CONTROLLER` | `127.0.0.1:9090` | 内核控制接口监听地址 |

**持久化挂载卷**。将宿主机数据目录映射到容器内 `/config`。已有数据请继续使用原宿主机目录，只更改容器内的挂载目标。确保该目录可写。

---

## 反馈与贡献

使用中遇到 Bug、NAS 适配问题或有新功能建议，欢迎前往 GitHub 提交 [Issue](https://github.com/fluxorb/clash-one/issues) 或 [Pull Request](https://github.com/fluxorb/clash-one/pulls)。

## License

Geo 数据来自 [MetaCubeX/meta-rules-dat](https://github.com/MetaCubeX/meta-rules-dat)。This product includes GeoLite2 data created by MaxMind, available from [MaxMind](https://www.maxmind.com/).

GNU General Public License v3.0 (GPL-3.0)
