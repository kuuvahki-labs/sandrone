# HTTP API：项目设置、缓存、规则集目录与备份

## 用途

本页定义统一项目设置、持久缓存、内置规则集目录和 Store 整体备份的管理接口。除
`data_dir` 和 bearer token 外，Sandrone 的启动设置、运行默认值、外观语言和
订阅行为都属于同一个项目设置对象，存储位置是所选 Store 的
`settings.json` key。bearer token 只从启动 flag 或环境变量读取，不进入
设置 API、设置文件或备份。

通用鉴权和错误响应见 [HTTP API 约定](README.md)。

## 项目设置

### `GET /v1/settings`

返回存储值、当前进程有效值、启动覆盖来源和需要重启的字段：

```text
SettingsEnvelope {
  settings: SettingsView
  effective: SettingsView
  overrides: object<string, "environment" | "flag">
  restart_required: string[]
}
```

`SettingsView` 的结构示例：

```json
{
  "schema_version": 1,
  "http": {
    "listen": "127.0.0.1:1137"
  },
  "mcp": {
    "path": "/mcp",
    "max_output_bytes": 1048576
  },
  "log": {"level": "info"},
  "remote_defaults": {
    "timeout_ms": 15000
  },
  "probe_defaults": {
    "method": "url_test",
    "core": "sing-box",
    "url": "https://cp.cloudflare.com",
    "ntp_server": "time.apple.com",
    "expected_status": "200-299",
    "timeout_ms": 5000,
    "attempts": 1,
    "concurrency": 10
  },
  "script_defaults": {
    "timeout_ms": 2000
  },
  "cache_defaults": {
    "fetch_ttl_seconds": 0,
    "probe_ttl_seconds": 0,
    "snapshot_ttl_seconds": 0
  },
  "appearance": {"theme_mode": "dark", "locale": "auto"},
  "subscriptions": {"auto_load_traffic": false, "ignored_warnings": []},
  "scheduled_refresh": {
    "enabled": false,
    "schedule": "@every 10m",
    "targets": []
  }
}
```

`settings` 和 `effective` 都使用同一设置结构。`settings` 是持久化目标；
`effective` 是当前进程实际使用的值。启动 token 不属于这两个对象。
`remote_defaults.user_agent` 可选；省略或保存为空时不固定版本，执行远程请求时
动态使用当前二进制的 `sandrone/<version>`。非空值是显式覆盖，并会跨版本保留。
`mcp` 不包含启停开关：统一服务始终挂载 MCP 并注册全部 tools；这两个字段只
控制 MCP 路径和最终内联正文上限。
`mcp.path` 必须以 `/` 开头，且不能是 `/`、`/healthz`、`/version`、`/convert`、
`/s` 或 `/s/*`，避免覆盖无需 bearer token 的公开 route。

`overrides` 的 key 是设置路径，值为 `environment` 或 `flag`。被环境变量或
显式 flag 覆盖的启动字段即使写入文件，也不会进入 `restart_required`，因为
下次启动仍会被相同来源覆盖。

### `PUT /v1/settings`

请求体是完整设置对象，不是 merge patch。未知字段会被忽略，正文上限为
16 MiB；已知字段仍执行类型、范围和枚举校验。成功返回更新后的同一 envelope。

先读取 `settings`，修改需要的字段，再将完整对象提交。例如只切换主题：

```sh
curl -fsS "$SANDRONE_URL/v1/settings" \
  -H "Authorization: Bearer $SANDRONE_TOKEN" |
jq '.settings | .appearance.theme_mode = "system"' |
curl -fsS -X PUT "$SANDRONE_URL/v1/settings" \
  -H "Authorization: Bearer $SANDRONE_TOKEN" \
  -H "Content-Type: application/json" --data-binary @-
```

远程 proxy 只接受带 host 的 `http`、`https` 或 `socks5` URL。probe method
只接受 `tcp_connect`、`udp_ntp`、`url_test`，core 只接受 `mihomo` 或
`sing-box`。`expected_status` 使用 probe processor 的相同表达式语义，默认
`200-299`；显式 `*` 接受任意状态。`probe_defaults` 另支持可选非负整数
`connect_timeout_ms`（初段连接超时；大于 `0` 时与后续请求阶段 `timeout_ms` 分段独立计时，`0` 或省略表示两阶段共用 `timeout_ms`）及布尔值
`auto_detect_interface`（默认 `false`；开启后将探测及节点 HTTP 请求 socket 绑定至默认物理网卡以绕过本机 TUN）。TTL 必须非负；远程、probe 与 script 默认 timeout 以及 attempts 和
concurrency 归一化后必须为正数。`script_defaults.timeout_ms` 省略或为 `0` 时使用
2000 ms；正数作为没有显式 `params.timeout_ms` 的 script processor 的执行时限。
`snapshot_ttl_seconds` 独立控制订阅执行快照；它可以大于 fetch
或 probe TTL，此时表示用户选择在更长时间内冻结节点、测活观测和处理器排序结果。
主题接受 `system`、`light`、`dark`，语言接受 `auto`、
`zh-CN`、`en-US`。

`subscriptions.ignored_warnings` 是服务器持久化的全局订阅 warning 展示规则；每条
规则必须包含非空 `code`，并可用 `field`、`source`、`target` 缩小范围。四个字段
完全相同时视为重复并拒绝保存。Web UI 使用这些字段匹配所有订阅预览，不使用易变的
`message`、节点名称、节点序号或 `node_context`。规则只隐藏前端展示和计数，不改写
订阅执行结果，也不从 HTTP、CLI 或诊断 report 删除原始 warning。

远程、probe、script、cache、appearance、subscriptions 和 scheduled-refresh 组保存后立即生效。
缓存默认值只控制已保存 Subscription/File 作用域；临时输入不创建持久缓存。
HTTP listen、MCP 设置和日志级别属于启动组，保存后列入 `restart_required`；
当前 listener、MCP 路径与 tool catalog、鉴权边界和其它启动组件不会热切换。

设置记录不存在时使用内建默认值；第一次成功保存才创建。文件系统后端使用原子替换
并保持 `0600` 权限；S3 后端写入对象存储。

## 定时更新

`scheduled_refresh.schedule` 接受 robfig/cron v3 的标准五字段表达式和 descriptor，
例如 `0 * * * *`、`@hourly`、`@daily`、`@every 10m`。不接受秒字段；
`@every` 间隔不得小于一分钟。计划始终使用服务器本地时区，因此拒绝
`CRON_TZ=` 和 `TZ=` 前缀。

target 的 `kind` 只能是 `subscription` 或 `file`，`name` 去除首尾空白后必须
非空，同一 `kind`/`name` 不能重复。启用时至少需要一个 target。保存设置时不
检查目标当前是否存在，因此已删除资源仍能保留在设置中；实际触发时该目标失败，
后续目标继续执行。调度与缓存的完整执行边界见[存储架构](../../architecture/storage.md#定时更新)。

### `POST /v1/settings/scheduled-refresh/run`

使用当前 effective 设置中的 targets 异步执行一次更新，不接收请求体。该动作要求
运行时提供 `scheduler.enabled` 能力，并且当前定时更新设置已启用。成功登记运行状态后
返回 `202 Accepted`：

```json
{
  "accepted": true
}
```

动作不会写入项目设置，也不改变 `next_run_at` 或下一次 cron 触发时间；执行结果通过
下方状态接口观察。若已有更新正在运行，本次请求复用调度器的重叠保护，计入 skipped
并不排队。定时更新未启用时返回 `400 invalid_argument`，当前运行模式不提供调度器时
返回 `503 not_implemented`。Web UI 的“保存后立即执行一次”只是一项本地一次性选择：
它先保存设置，再调用本接口，不进入 `settings.json` 或备份。

### `GET /v1/settings/scheduled-refresh-status`

返回当前进程的内存状态，不重新读取或修改项目设置：

```json
{
  "enabled": true,
  "running": false,
  "next_run_at": "2026-08-11T16:00:00+08:00",
  "last_started_at": "2026-08-11T15:50:00+08:00",
  "last_completed_at": "2026-08-11T15:50:08+08:00",
  "last_success_count": 2,
  "last_failure_count": 0,
  "skipped_count": 0
}
```

`next_run_at`、`last_started_at`、`last_completed_at` 和 `last_skipped_at` 在尚无
对应事件时省略。success/failure 是最近一次已完成运行的目标计数；skipped 是
本进程启动后的累计重叠跳过次数。该接口与其它 `/v1/*` 一样受 bearer token
保护。

## 缓存管理

### `DELETE /v1/cache`

调用底层 Cache 的全量清理，删除 service 管理的全部持久缓存 key；成功返回
`204 No Content` 和 `Cache-Control: no-store`。空缓存同样成功。

若 Cache 清理失败，接口返回 `500 cache_operation_failed`。并发请求可以在清理
期间或之后重新写入缓存，因此成功响应不承诺缓存会持续为空。

该接口不处理请求内 memo，不提供统计、分层清理、条目浏览或单项删除，也不修改
TTL、`refresh=true` 语义或各业务缓存 value。服务不会在启动或后台定时调用它。

## 规则集目录

### `GET /v1/rule-set-catalog?target=<target>`

`target` 必须是 `mihomo`、`sing-box` 或 `shadowrocket`。响应为构建时嵌入的
目录，不提供搜索、分页、预览或刷新。目录快照缺失或损坏时返回 `503`。

## 备份与恢复

在来源端「设置 → 数据管理」复制备份链接，在目标端同一页面粘贴并确认恢复。
浏览器需能访问两端，HTTPS 页面可能无法读取 HTTP 来源。只使用可信实例的链接。

### `POST /v1/backup/link` 与 `POST /v1/backup/redeem`

来源端管理接口 `link` 返回 `{"ticket":"..."}`。Web 将其拼为
`https://source.example/v1/backup/redeem#<ticket>`。持有者在 5 分钟内可重复读取
**拉取时**的完整备份，请勿公开链接。

目标端浏览器向来源端 `redeem` 发送纯文本正文 `<ticket>`，无需 Bearer。
该接口允许跨域读取，凭据无效或过期返回 `401`。成功响应与下方 ZIP 下载相同，
浏览器再将其提交给目标端的恢复接口。

### `GET /v1/backup`

下载全部非 cache Store 数据的 ZIP。响应使用 `application/zip`、
`Cache-Control: no-store` 和安全的 `Content-Disposition` 文件名。
`settings.json` 会以原始 bytes 进入归档。启动 token 不在其中，但订阅 URL、
节点凭据、脚本和其它 Store 数据仍可能包含敏感内容，因此备份仍是敏感明文。

### `POST /v1/backup/restore`

正文是原始 ZIP，不是 JSON 或 multipart。压缩正文上限 32 MiB，解码后总大小
上限 64 MiB，最多 10,000 个数据文件。结构为：

```text
manifest.json
data/<safe-store-key>
```

manifest 必须恰好包含 `format`、`storage_schema_version`、`created_at` 和
`app_version`。恢复只接受当前 `storage_schema_version=1`。

归档会在任何 Store 修改前完整校验。成功替换后，动态设置
立即刷新，启动设置变化进入 `restart_required`。不含 `settings.json` 的备份
仍然有效，恢复后使用内建默认值。

恢复是单进程协调边界内的全量替换和 best-effort rollback，不提供进程崩溃或
多进程原子性。详细锁与回滚顺序见[存储架构](../../architecture/storage.md#备份与恢复边界)。

下载和恢复示例：

```sh
curl -fsS \
  -H "Authorization: Bearer ${SANDRONE_TOKEN}" \
  -o sandrone-backup.zip \
  "${SANDRONE_URL}/v1/backup"

curl -fsS -X POST \
  -H "Authorization: Bearer ${SANDRONE_TOKEN}" \
  -H "Content-Type: application/zip" \
  --data-binary @sandrone-backup.zip \
  "${SANDRONE_URL}/v1/backup/restore"
```

统一错误 envelope、备份错误码和 HTTP status 映射见[错误与诊断参考](../errors.md)。
