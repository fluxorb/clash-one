# Clash One

面向 Docker 和 NAS 的代理管理面板，内置 Mihomo，支持 `linux/amd64` 和 `linux/arm64`。可在本地解析节点、聚合多个订阅，并按机场查看流量和到期时间。

## 快速部署

任选一种方式。启动后访问 `http://<主机IP>:7893`。默认无需登录，仅限可信局域网使用。设置 `WEB_PASSWORD` 可启用面板登录。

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

将以下内容保存为 `docker-compose.yml`。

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
      - WEB_PASSWORD=
    # 如需开启 TUN 透明代理模式，取消下方注释：
    # cap_add:
    #   - NET_ADMIN
    # devices:
    #   - /dev/net/tun:/dev/net/tun
```

在文件所在目录启动服务。

```bash
docker compose up -d
```

## 端口与数据

| 配置 | 用途 |
| --- | --- |
| `7893` | Web 管理面板 |
| `7890` | HTTP 和 SOCKS5 混合代理 |
| `./data:/config` | 保存订阅、设置、节点选择和 Geo 数据库。重建容器时沿用原目录 |
| `WEB_PASSWORD` | 面板密码，默认为空 |

镜像内置四个 Geo 数据库的离线备份，启动或热重载时可自动恢复缺失或损坏的文件。远程订阅和外部规则仍需联网。

## 项目信息

[GitHub](https://github.com/fluxorb/clash-one) · [Docker Hub](https://hub.docker.com/r/fluxorb/clash-one) · [问题反馈](https://github.com/fluxorb/clash-one/issues)

本项目采用 [GPL-3.0](LICENSE)，基于 [Mihomo](https://github.com/MetaCubeX/mihomo)，界面参考 [Clash Verge Rev](https://github.com/clash-verge-rev/clash-verge-rev)。项目独立开发，不提供代理节点或订阅服务。

Geo 数据来自 [MetaCubeX/meta-rules-dat](https://github.com/MetaCubeX/meta-rules-dat)。This product includes GeoLite2 data created by MaxMind, available from [MaxMind](https://www.maxmind.com/).
