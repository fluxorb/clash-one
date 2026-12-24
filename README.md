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

### 方式一：Docker CLI

```bash
docker run -d \
  --name clash-one \
  --restart unless-stopped \
  -p 7890:7890 \
  -p 7893:7893 \
  -v $(pwd)/data:/root/.config/mihomo \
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
      - ./data:/root/.config/mihomo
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

**从 v1.0.0 升级**时，保留原来的 `./data` 挂载，将面板映射改为 `7893:7893`，如有自定义 `WEB_ADDR` 请同步调整。使用新镜像重新创建容器后，记得更新书签和反向代理地址。混合代理端口仍为 `7890`。

**离线恢复**。镜像内置 GeoIP、GeoSite、MetaDB 和 ASN 四个数据库的压缩备份。内核启动前会检查本地文件，仅恢复缺失或校验失败的数据库。热重载前会补齐缺失文件，若内核报告 Geo 错误且修复了文件，会再试一次。更新使用 jsDelivr。在线更新失败时，面板会提示保留本地数据、已恢复备份或具体失败原因。离线备份不保证是最新版本，远程订阅和外部规则仍需联网。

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
| `DATA_DIR` | `/root/.config/mihomo` | 持久化数据目录（存放 `state.json`、`config.yaml` 及 Geo 数据库） |
| `WEB_ADDR` | `:7893` | Web 管理面板容器内监听地址 |
| `MIHOMO_CONTROLLER` | `127.0.0.1:9090` | 内核控制接口监听地址 |

**持久化挂载卷**：将宿主机目录（如 `./data`）映射到容器内 `/root/.config/mihomo`，更新或重建容器时所有订阅与设置均自动保留。

---

## 反馈与贡献

使用中遇到 Bug、NAS 适配问题或有新功能建议，欢迎前往 GitHub 提交 [Issue](https://github.com/fluxorb/clash-one/issues) 或 [Pull Request](https://github.com/fluxorb/clash-one/pulls)。

## License

Geo 数据来自 [MetaCubeX/meta-rules-dat](https://github.com/MetaCubeX/meta-rules-dat)。This product includes GeoLite2 data created by MaxMind, available from [MaxMind](https://www.maxmind.com/).

GNU General Public License v3.0 (GPL-3.0)
