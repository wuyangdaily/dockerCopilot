# Bot 交互与官方 QQBot 说明

本文说明 DockerCopilot 当前 Bot 交互边界、配置含义和更新检测交互口径。

## Telegram（DockUP）

Telegram 侧由内嵌的 [DockUP](https://github.com/shui1iao/DockUP)（MIT，源码在 `internal/dockup/`）提供，原 Telegram Bot 已移除。配置仍在面板「Bot 配置」页的 telegram 段（`config.json`），保存后热重载，相关字段变化时才重启 DockUP。

- `telegram.bot_token` / `telegram.chat_ids`：Bot Token 与授权 Chat ID 列表。多个 Chat ID 都会收到通知（更新提醒、启动入口消息），且都能执行命令和按钮回调；交互回复发回操作所在的聊天。未配置 Token 或 Chat ID 时 DockUP 不启动，面板与 QQ Bot 不受影响。环境变量 `TG_BOT_TOKEN` / `TG_CHAT_ID` 仅在面板字段为空时兜底。
- 鉴权：命令和按钮回调按 `chat_ids` 授权。群聊中，列表里是群 ID 时按群授权，是个人 ID 时要求发送者本人匹配。
- `telegram.proxy`：DockUP 访问 Telegram API 时使用的代理（none/http/socks5）。
- `telegram.dockup_check_interval`：DockUP 定时检查镜像更新的间隔（默认 `12h`，`0` 关闭）。面板「通知开启」（`notify_on_update`）关闭时，DockUP 定时检查一并关闭。Telegram 更新提醒只由 DockUP 推送；面板自身的更新检测、自动清理/更新/备份照常运行，通知走 QQ Bot 与面板，避免重复推送。
- 多 VPS：`telegram.dockup_agent_listen`（默认 `:8748`）为中心端监听，`telegram.dockup_public_url` 为远程 Agent 回连的公网地址，`telegram.dockup_agent_image` 为「添加服务器」安装命令里使用的 Agent 镜像，`telegram.dockup_agents` 为可选的静态 Agent 列表，服务器列表与配对信息保存在 `telegram.dockup_data_path`（默认 `/data/dockup.json`）。
- 同一二进制支持 DockUP 独立模式（纯环境变量，不启动面板）：`DOCKUP_MODE=agent` 远程 Agent、`DOCKUP_MODE=pair` 配对、自更新接力容器（`DOCKUP_APPLY_CONTAINER_ID`）。

命令菜单会自动注册：`/start`、`/docker`、`/checkall`、`/settings`、`/help`。发现更新时每个容器单独发一条带「更新 / 忽略」按钮的通知；删除项目和删除远程服务器都需要二次确认。

## 官方 QQBot 范围

QQ 只做官方 QQBot 模块，基于 QQ Bot API v2。

已支持的第一阶段能力：

- `/start` 或等价文本：帮助和入口说明。
- `/status`：容器概览和可更新数量。
- `/updates`：可更新容器列表。
- 开启按钮能力时，支持单个和批量更新确认回调。
- Gateway 模式下通过官方 WebSocket 长连接接收入站事件，无需公网回调地址。
- 兼容保留 Webhook 路由能力：支持官方回调地址验证、请求签名校验、HTTP ACK 和异步命令分发。

明确不支持：

- OneBot
- NapCat
- Lagrange
- go-cqhttp
- llbot
- 其它第三方 QQ 个人号协议桥

QQBot 配置独立存放在 `qqbot` 命名空间。默认关闭，只有显式开启并配置官方 AppID/AppSecret 后才会启动。AppSecret 在 API 返回和 PC 设置页中会以遮罩形式展示。

当前 QQBot 事件接入默认使用 Gateway/WebSocket 长连接。DockerCopilot 启动后会用 AppID/AppSecret 获取 access token，再调用 QQ 官方 `/gateway` 接口取得 WebSocket 地址，完成 Identify、心跳和事件分发。因此 NAS 内网部署不需要配置公网 Webhook。

`event_mode` 固定保存为 `gateway`，`sandbox` 固定保存为 `false`。Webhook 仍作为内部兼容模式保留路由，但 PC 设置页不展示模式切换，避免把用户不需要理解的传输细节变成配置项。

OpenID 白名单可以先留空跑通入站消息。Gateway 收到已通过鉴权的入站事件后，会在配置里记录最近入站身份；PC 设置页会展示最近的用户 OpenID 和群 OpenID，并提供复制和加入白名单入口。
