# Clash One

面向 Docker 和 NAS 的代理管理面板，内置 Mihomo，支持 `linux/amd64` 和 `linux/arm64`。可在本地解析节点、聚合多个订阅，并按机场查看流量和到期时间。

## 快速部署

任选一种方式。启动后访问 `http://<主机IP>:7893`。首次使用请从 `docker logs clash-one` 获取最新的一次性初始化码，在网页创建管理员账号。仅在可信网络使用，远程访问请配置 HTTPS。

### 方式一：Docker CLI

```bash
docker run -d \
  --name clash-one \
  --restart unless-stopped \
  -p 7890:7890 \
  -p 7893:7893 \
  -v "$(pwd)/data:/config" \
  -e TZ=Asia/Shanghai \
  -v clash-one-core-key:/var/lib/clash-one \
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
      - core-key:/var/lib/clash-one
    environment:
      - TZ=Asia/Shanghai
    # 如需开启 TUN 透明代理模式，取消下方注释：
    # cap_add:
    #   - NET_ADMIN
    # devices:
    #   - /dev/net/tun:/dev/net/tun

volumes:
  core-key:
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
| `/var/lib/clash-one` | 内核校验密钥卷，重建时保留并与配置目录分开存放 |
| `WEB_USERNAME` / `WEB_PASSWORD` | 可选，仅首次初始化使用。指定密码时用户名默认 admin，初始化后可移除 |

## 账号与安全

密码至少 8 个字符。可在「设置 → 账号与安全」修改用户名、密码、登录有效期或退出其他设备。勾选「记住登录状态」可在关闭浏览器后保持登录，服务重启后需要重新登录。忘记密码时，先执行 `docker exec clash-one /usr/local/bin/clash-one reset-auth`，再执行 `docker restart clash-one`，用日志中的新初始化码重新创建管理员。重置不删除订阅和节点。

已启用配置时，总览默认每 5 分钟通过当前代理策略访问 ipwho.is 查询出口信息。可在出口 IP 卡片关闭自动刷新，偏好保存在当前浏览器。

镜像基于 Alpine Linux，内置 Mihomo 和四个 Geo 数据库。首次启动直接解压到 `/config/geodata/`，后续启动和重载仅修复缺失或损坏的文件。远程订阅和外部规则仍需联网。

**目录变化**　新版本的四个数据库与内核缓存 `cache.db` 位于 `/config/geodata/`。不迁移或删除原先放在 `/config` 根目录的数据库与缓存，首次切换后可能需要重新选择节点。面板配置仍在 `/config/state.json`，挂载方式不变。

## 内核与数据库更新

在「设置」中打开「内核管理」。默认通过当前内核代理访问 GitHub 官方源，代理不可用时不会自动直连。已启用配置时，容器启动后第 1 分钟和第 10 分钟各检查一次面板和内核版本，此后每 24 小时检查一次。点击总览的黄色内核更新按钮可直接选择已查到的版本，确认后才下载安装。面板更新按钮打开对应的发布说明。

Geo 数据库支持单独更新、全部更新和恢复内置文件。自动更新默认关闭，可在「更新设置」中选择周期和容器时间，默认每 7 天 04:00 更新。

登录后，点击「检查版本」可选择 Mihomo 官方稳定版。列表最多显示 10 项，官方最新版置顶，保留当前版本。下载时显示文件进度，下载完成后校验文件与当前配置，切换失败会尝试回滚。内核或数据库切换会短暂中断代理。下载的内核存放在 `/config/core/`，更改面板密码不会切换内核。更换内置版本或丢失校验密钥后会回到内置内核。

自行构建时可通过构建参数 `MIHOMO_VERSION` 指定内置版本，默认为 `v1.19.35`。构建阶段需能访问 GitHub 官方发布资源。

## 项目信息

[GitHub](https://github.com/fluxorb/clash-one) · [Docker Hub](https://hub.docker.com/r/fluxorb/clash-one) · [问题反馈](https://github.com/fluxorb/clash-one/issues)

本项目采用 [GPL-3.0](LICENSE)，基于 [Mihomo](https://github.com/MetaCubeX/mihomo)，界面参考 [Clash Verge Rev](https://github.com/clash-verge-rev/clash-verge-rev)。项目独立开发，不提供代理节点或订阅服务。

Geo 数据来自 [MetaCubeX/meta-rules-dat](https://github.com/MetaCubeX/meta-rules-dat)。This product includes GeoLite2 data created by MaxMind, available from [MaxMind](https://www.maxmind.com/).
