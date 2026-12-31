# DockerCopilot

<a href="https://www.gnu.org/licenses/agpl-3.0.en.html">
  <img alt="License: AGPLv3" src="https://shields.io/badge/License-AGPL%20v3-blue.svg">
</a>

> 🛠️ 维护版：`3.0.0`
> ❤️ 基于原作者 [onlyLTY/dockerCopilot](https://github.com/onlyLTY/dockerCopilot) 持续演进，感谢原作者开源贡献。

DockerCopilot 是一个面向日常运维的 Docker 管理工具，提供 🖥️ **Web 面板** + 📱 **Mobile 面板** + 🤖 **Telegram Bot（DockUP）** + 🐧 **QQ Bot**，适合 NAS、Linux 主机和家庭服务器统一管理容器、镜像、日志、备份与更新。

## ✨ 3.0.0 看点

本版本基于原项目持续演进，重点把 Telegram 侧整体换成 DockUP 并做了一轮体验与稳定性优化：

### 🤖 Telegram Bot 换成 DockUP
- 删除原 Telegram Bot 实现，完整内嵌 [DockUP](https://github.com/shui1iao/DockUP)（含多 VPS 中心端 + Agent、配对、远程管理），Web 面板、QQ Bot、定时任务保留不变
- DockUP 直接读取面板「Bot 配置」：Token、Chat ID、代理在面板填好保存即生效（热重载），不用再配环境变量；旧 Bot 专属配置项已清理
- 支持多个 Chat ID（逗号分隔）：通知广播到全部会话，每个会话都能操作且互不干扰
- 面板新增 DockUP 专属配置：检查间隔（直接填小时数，如 `12`，旧 `12h` 格式自动转换）、本机主控端公网地址（只填 IP 即可）、更新后清理旧镜像、启动消息、数据路径、本机名称、静态 Agent、Agent 镜像（默认 `wuyangdaily/dockercopilot:latest`，旧默认值自动迁移）
- 自动检查镜像更新：启动时查一轮，之后按间隔定时检查本机与远程 VPS 的容器 / Compose 项目，发现更新在 Telegram 推送带确认按钮的提醒，确认后才更新；手动 / 批量检查保留
- Telegram 更新提醒只由 DockUP 推送，避免和面板通知重复；面板通知关闭时 DockUP 定时检查一并关闭

### 🔄 自更新更可靠
- 修复 TG 里更新自身容器卡死：自身识别改读 `/proc/self/mountinfo` / cgroup 中的容器 ID，不再依赖 hostname，重建过、设过 hostname 都能认出自己并走接力容器流程
- 接力容器启动前先拉取新镜像，保证接力逻辑跑的是新代码；接力容器改无网络模式，只依赖 docker.sock
- host 网络部署下重建不再带冲突的网络端点配置；重建时清掉过期的旧 hostname
- 更新后清理旧镜像改同步执行，修复自更新完旧镜像变悬空镜像不删除的问题
- 修复 DockUP 检查更新时临时容器遗留匿名卷、越查卷越多的的问题

### 📱 Telegram 体验优化
- 容器 / Compose 项目详情文案重新设计：标题一行带状态与健康，单容器不再重复概览与详情段，Compose 逐容器分段；IPv4 / IPv6 重复端口映射自动去重
- 修复详情占用恒为 0：CPU / 内存（扣文件缓存，与 `docker stats` 一致）、网络流量、磁盘读写真实显示
- 检查与更新全程实时拉取进度条：单容器、Compose、批量检查与单 / 批量更新都显示进度、当前容器与拉取百分比（远程 VPS 走 Agent 接口，无拉取进度）
- 单容器检查与更新同格式（容器 / 镜像 / 版本），查到更新直接显示旧 → 新版本，带「更新 / 忽略」按钮；点击检查立即切换消息，无多余提示
- 启动通知与主菜单合并为一条消息共用，自动检查间隔显示为「12 小时」这类直观写法
- 容器详情补全：镜像大小、网络模式与 IP、挂载、重启策略与重启次数、创建 / 启动时间与已运行长、不健康连续失败次数；网络行上传在前（`📡 网络：↑x ·↓y`）
- 命令消息自动删除：自己发的命令 60 秒后删除，Bot 回复消息 12 小时后删除（检查类从检查完成开始计时）；启动通知与更新提醒不删
- 移除与 `/start` 重复的 `/help` 命令，菜单只保留 `/start` `/docker` `/checkall` `/settings`；主菜单按钮顺序优化，添加服务器放最下面
- 添加服务器改生成 `docker run` 命令（容器名 `dockercopilot-agent`，`--restart always`），不再写 compose 文件；接入成功消息正确显示服务器地址

### 🖥️ 面板与部署体验
- 概览存储卡修复：改走 Docker API `/system/df`（原实现调容器内不存在的 Docker CLI，恒显示「部分可用」），显示总占用与镜像 / 容器 / 卷 / 缓存明细，60 秒缓存；容器卡新增健康计数（运行 / 健康 / 停止 / 更新）
- 快捷导航改为服务端持久化（存 `/data` 配置）：排序、隐藏、手动链接清浏览器数据、换设备都不丢，旧浏览器数据自动迁移
- Web 端更新容器（及自动化 / QQ Bot 更新）成功后按开关清理旧镜像，不再留悬空镜像
- 面板更新检测多源容错：某个加速源 403 / 超时自动换其他源并发重试，小众镜像也能查到更新
- 删除远端版本检测与原作者仓库链接，修复「版本不一致」误报与慢请求；移除移动端 Vercel Analytics 统计组件（自托管恒 404）
- 部署只需设置 `secretKey`：`DOCKER_HOST` / `BACKUP_DIR` / `WORKDIR` / `TZ` 镜像内置默认值，且不需要 `--privileged`
- 仓库只保留一条 Docker Hub 构建工作流，上游遗留工作流已删除
- PC 管理端入口改为 `/p`（旧 `/manager` 已移除，访问返回 404），移动端仍为 `/m`，根路径按设备自动跳转
- 时区默认 `Asia/Shanghai`（代码与镜像内置），部署示例和 Agent 安装命令不再需要设置 `TZ`，显式设置仍可覆盖
- 关于页 GitHub / 反馈链接改为本仓库；移除程序更新卡片、上传二进制更新等入口，更新统一走拉取新镜像（或 TG 自更新）
- 镜像发布 `linux/amd64` + `linux/arm64` 双架构，推送 `main` 自动构建并打 `:latest` 与 `:v<版本号>` 标签
- 镜像标签规范化：移除 `authors`，新增 `org.opencontainers.image.source` 与 `org.opencontainers.image.version`
- 多 VPS 接入与面板共用 `12712` 端口，不再单独监听 `8748`，防火墙只放行面板端口；本机主控端公网地址只填 IP，生成安装命令时自动补全，且地址端口与中心端实际端口同步（自定义端口、bridge 映射端口如 `8080:12712` 自动跟随），安装命令、接入成功与远程列表显示一致
- Agent 安装命令带数据目录挂载（`$(pwd)/dockercopilot-agent:/data`），重建不再产生匿名卷；长连接断线自动重连，中心端直接接管连接收发并关闭面板超时中间件，修复共用面板端口时 Agent 显示离线、以及保存配置重载时 `address already in use` 的问题
- 手机面板输入框字号改 16px，点输入框不再触发 iOS 自动放大页面；概览存储明细一行显示且字号与其它卡片一致

## 🖼️ 界面预览

**概览 · 容器 Web 快捷导航**

宫格式罗列已暴露 WebUI 的容器，点击直接在新标签打开对应服务。

![概览快捷导航](docs/screenshots/overview-quick-nav.png)

**概览 · 运行中容器**

一屏总览运行状态、资源占用与快捷操作。

![运行中容器](docs/screenshots/overview-running.png)

**容器列表 · 自动 favicon 图标**

无需手动配置，面板自动抓取各容器站点的 favicon 作为图标，也支持自定义覆盖。

![容器列表 favicon](docs/screenshots/containers-favicon.png)

## 🚀 推荐镜像
```text
wuyangdaily/dockercopilot:latest
```

## 🧭 快速开始
1. 创建部署目录并下载 Compose 示例：

```bash
mkdir -p dockercopilot && cd dockercopilot
curl -fsSLO https://raw.githubusercontent.com/wuyangdaily/dockerCopilot/main/docker-compose.example.yml
```

2. 将 `docker-compose.example.yml` 重命名为 `docker-compose.yml`，并直接修改 `environment.secretKey`。推荐使用下面的配置：

```yaml
services:
  dockercopilot:
    image: wuyangdaily/dockercopilot:latest
    container_name: dockercopilot
    restart: always
    network_mode: host
    volumes:
      - /var/run/docker.sock:/var/run/docker.sock
      # /data 为必须持久化的目录：Bot 配置、备份、图标和自更新结果均在其中
      - ./data:/data
    environment:
      # 直接在这里设置登录密钥，务必替换示例值，不要使用默认值
      secretKey: please-change-me-to-a-long-random-secret
```

> ⚠️ **务必挂载 `/data`**：Telegram/QQ Bot 配置、备份文件、图标和镜像自更新结果都保存在 `/data` 中，未挂载时容器重建会导致配置丢失（旧版本存放于 `/app/config` 的配置会在启动时自动迁移到 `/data/config`）。Bot 的 Token、通知开关等请在面板「Bot 配置」页设置，环境变量方式不受支持。

3. 拉取镜像：

```bash
docker pull wuyangdaily/dockercopilot:latest
```

4. 启动：

```bash
docker compose up -d
```

5. 访问：

```text
PC 管理端： http://宿主机IP:12712/p
移动端：   http://宿主机IP:12712/m
```

- 如果使用 bridge 网络，请先确认已正确映射 `12712:12712`

### docker run 部署命令

不用 Compose 也可以一条命令部署（把 `你的密码` 换成自己的登录密钥）：

```bash
docker run -d \
  --name dockercopilot \
  -v ~/dockercopilot:/data \
  -v /var/run/docker.sock:/var/run/docker.sock \
  -e secretKey=你的密码 \
  --restart always \
  --network host \
  wuyangdaily/dockercopilot:latest
```

## 📱 双手机端 UI 适配
DockerCopilot 同时提供两套适合手机访问的入口，可按使用场景选择：

- `/p`：PC 管理端已做响应式移动端适配，手机浏览器可直接打开，适合需要完整桌面管理能力、并希望手机与电脑界面一致的场景。
- `/m`：独立移动端 UI，布局更轻量，按钮更集中，底部导航更适合触屏操作，适合日常手机巡检、容器启停、镜像更新和日志查看。
- 两个入口共用同一后端 API 与登录态，登录一次后可在 PC 适配页和独立移动页之间切换。
- 在 PC 管理端的手机分辨率下，页面右上角提供“手机传送”入口，可快速跳转到 `/m`。

## 🧩 配置说明
### 推荐部署：host 网络
推荐直接使用 host 网络，WebUI 链接更稳定，也更适合 NAS / 家用服务器。

### 常用环境变量

除 `secretKey` 外，`DOCKER_HOST`、`BACKUP_DIR`、`WORKDIR`、`TZ` 镜像里都已内置默认值，部署时无需再写，需要改时再显式设置覆盖即可。
| 变量 | 说明 |
| --- | --- |
| `secretKey` | Compose `environment` 中直接设置的 Web 登录密钥，建议使用至少 16 位随机字符串；不要使用示例值 |
| `TZ` | 时区，默认 `Asia/Shanghai`（镜像内置），一般无需设置 |
| `DOCKER_HOST` | Docker socket 地址，默认 `unix:///var/run/docker.sock`（镜像内置），一般无需设置 |
| `BACKUP_DIR` | 备份目录，默认 `/data/backups`（镜像内置），一般无需设置 |
| `WORKDIR` | 程序工作目录，默认 `/app`（镜像内置），一般无需设置 |
| `DOCKERCOPILOT_BOT_CONFIG` | Bot 配置文件路径，默认 `/data/config/config.json`，一般无需修改 |
| `DOCKERCOPILOT_CONFIG_FILE_MODE` | `config.json` 文件权限（八进制），默认 `666` 便于宿主机文管直接查看编辑；注重私密性可设为 `600` |
| `PUID` / `PGID` | 设置后 `config.json` 及所在目录的属主会指定为该 UID/GID，适合把配置归属到 NAS 登录账号 |
| `HOST_LAN_IP` | bridge 模式下建议设置宿主机局域网 IP |

> Telegram（DockUP）/ QQ Bot 的 Token、通知开关、自动清理与自动更新等均在面板「Bot 配置」页设置并持久化到 `/data/config/config.json`；环境变量（`TG_BOT_TOKEN`、`TG_CHAT_ID` 等）仅在面板对应字段为空时作为兜底。
>
> `config.json` 默认权限为 `666`，宿主机普通账号可直接查看编辑；启动时会自动修正存量文件的权限。

### bridge 模式提示
如果必须使用 bridge：
- 记得映射 `12712:12712`（面板和 DockUP 多 VPS 接入共用这个端口，不用再映射其他端口）
- 建议补充 `HOST_LAN_IP`
- 容器 WebUI 链接会更准确

### DockUP Agent 模式（远程 VPS）
同一镜像也可作为 DockUP 远程 Agent 运行，不启动 Web 面板，纯环境变量配置：

```bash
docker run -d \
  --name dockercopilot-agent \
  -e DOCKUP_MODE=agent \
  -e DOCKUP_NAME="VPS-1" \
  -e DOCKUP_PUBLIC_URL="http://中心端IP或域名:12712" \
  -e DOCKUP_AGENT_TOKEN="配对令牌" \
  -v $(pwd)/dockercopilot-agent:/data \
  -v /var/run/docker.sock:/var/run/docker.sock \
  --restart always \
  wuyangdaily/dockercopilot:latest
```

## 🤖 机器人
- **Telegram Bot（DockUP）**：Telegram 侧由内嵌的 [DockUP](https://github.com/shui1iao/DockUP)（MIT 协议，源码在 `internal/dockup/`，许可证见 `internal/dockup/LICENSE`）提供。在面板「Bot 配置」页填 Bot Token 和 Chat ID（多个用逗号分隔，都会收到通知且都能操作）保存即生效，代理设置同样在面板里。功能包括：容器 / Compose 项目面板（状态、启动/停止/重启、删除二次确认）、定时检查镜像更新并通过按钮确认更新、手动检查全部/单个项目、多 VPS 管理（中心端 + Agent，Agent 主动连接中心端）。
  - 多 VPS：Agent 接入入口和面板共用 `12712` 端口，不用单独放行其他端口；在面板填写「本机主控端公网地址」（只填 IP 即可）后，在 Telegram 主菜单点「➕ 添加服务器」，按生成的命令在目标服务器部署 Agent 即可。Agent 镜像默认 `wuyangdaily/dockercopilot:latest`（本镜像以 Agent 模式运行），面板可改。
  - DockUP 数据（远程服务器列表、配对信息）保存在 `/data/dockup.json`（面板可改路径），删除远程服务器记录前会自动备份。
  - 面板自身的更新检测/自动清理/自动更新/定时备份照常工作，通知走 QQ Bot 与面板；Telegram 更新提醒只由 DockUP 推送，避免重复。面板「通知开启」关闭时，DockUP 的定时检查也会一并关闭。
- **QQ Bot（初步支持）**：接入 QQ 官方机器人（WebSocket / Webhook 双模式），支持容器与镜像查询、更新检测与通知；消息与按钮交互按 QQ 渠道特性适配，通知精简合并以贴合官方主动消息限制。在设置页填入 AppID / AppSecret 并配置可用会话即可启用。

## 📦 更新说明
- 容器更新：支持 Web / Bot / 批量更新
- **普通容器自动更新**：自动更新调度器只处理普通容器，主动跳过 DockerCopilot 自身，避免定时任务在控制面板重启时失去控制权。
- **面板自身更新（镜像级）**：在 Web 或 QQ 的容器更新交互中选择 DockerCopilot 自身时，使用专用接力流程；在 Telegram（DockUP）中更新自身容器时走 DockUP 的自更新接力容器（停旧建新，保留原有配置与挂载）：拉取新镜像 → 启动一次性接力容器 → 停旧建新（保留原有配置与挂载）→ 启动校验，失败自动回滚，结果通过 Bot 推送。服务会短暂中断，建议单独更新自身，不要与其他容器并行批量更新。
- **手动更新 DockerCopilot 镜像**：如果机器人不可用，在 Compose 目录执行 `docker compose pull dockercopilot && docker compose up -d --no-deps dockercopilot`。
- 黑名单：可避免误更新关键容器

架构规则见 [更新状态与前端拆分架构](docs/architecture/update-state.md)。更新检测、黑名单统计和概览数字以后端 `UpdateStore`、`blacklist.Matcher`、`summary` 为统一口径，前端只做筛选和展示。

## 🛠️ 开发构建

环境要求：Node.js 22、Go 1.23.4 或更高版本。

```bash
# 安装前端依赖（PC + 移动端）
npm install
npm --prefix web-mobile install

# 构建前端，产物输出到 front/pc 和 front/mobile
npm run build:front

# 构建后端（前端会嵌入二进制）
go build -o dockerCopilot .

# 本地运行（面板 http://localhost:12712/p，移动端 /m）
secretKey=你的密码 ./dockerCopilot
```

- 前端必须先构建再编译后端，否则二进制里没有页面；只改后端时可跳过前端构建
- `/p` 已做响应式适配，移动端专用入口仍推荐 `/m`
- 自动构建脚本见 [`scripts`](scripts) 目录：[`build-debian.sh`](scripts/build-debian.sh)、[`build-windows.cmd`](scripts/build-windows.cmd)

## 🙏 致谢
再次感谢原作者 [onlyLTY/dockerCopilot](https://github.com/onlyLTY/dockerCopilot) 的优秀工作与持续维护。

Telegram Bot 功能由 [shui1iao/DockUP](https://github.com/shui1iao/DockUP)（MIT 协议）提供，在此一并致谢。

## 📄 License

本项目遵循 **GNU AGPL v3.0** 协议开源，与原作者 [onlyLTY/dockerCopilot](https://github.com/onlyLTY/dockerCopilot) 保持一致。本仓库为其衍生作品，同样以 AGPL v3.0 授权。

AGPL v3.0 的主要要求：
- **保留版权与许可声明**：分发或修改时须保留原作者版权信息及本许可证副本（见 [LICENSE](LICENSE)）。
- **衍生作品同样开源**：基于本项目的修改和二次开发必须以 AGPL v3.0 继续开源，不得闭源。
- **网络使用也需提供源码**（AGPL 相较 GPL 的核心条款）：即使不分发二进制，只要通过网络向用户提供本软件的服务，也必须向这些用户提供对应的完整源代码。
- **标注改动**：对源码的修改需注明修改者与修改说明。

完整源代码：<https://github.com/wuyangdaily/dockerCopilot>
上游项目：<https://github.com/onlyLTY/dockerCopilot>

许可证全文见 [LICENSE](LICENSE)。
