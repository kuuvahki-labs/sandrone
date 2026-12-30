# 订阅 HTTP API

## 用途

订阅资源保存节点输入及其 nodes-stage 处理链。`remote` 保存受控远程输入，
`local` 保存原文，`collection` 按顺序引用其他输入。保存定义不会预先抓取、
解析或物化节点；需要观察处理结果时使用 preview，需要读取远程服务声明的套餐
用量时使用 traffic。

通用鉴权、资源名和错误响应见 [HTTP API 约定](README.md)。

## 接口

### `GET /v1/subscriptions`

列出订阅摘要。请求没有正文。

成功时返回 `200` 和 `{ "items": [...] }`。每项以 `kind: "subscription"`
标识资源，并可包含 `name`、`display_name`、`type`、`format`、`size`、
`processors`、`created_at`、`updated_at`、`meta` 或存储解码 `warning`；
`collection` 订阅还会按已保存 `inputs` 返回非零 `input_count` 与按声明顺序去重的引用订阅名 `subscriptions`。
列表不物化节点，也不包含 preview 计数或 traffic。

### `POST /v1/subscriptions`

创建或覆盖同名订阅。请求正文是一个订阅定义：

| 字段 | 契约 |
| --- | --- |
| `name` | 必填资源名，必须是单个 path segment。 |
| `display_name` | 可选显示名；保存时去除首尾空白，不参与引用或路由。 |
| `type` | 必填；接受 `remote`、`local` 或 `collection`。 |
| `format` | `remote`/`local` 的输入格式；省略或使用 `auto` 时自动检测，格式能力见[格式与能力参考](../capabilities.md)。 |
| `content` | `local` 的原文字符串。 |
| `remote` | `remote` 的抓取描述；`remote.url` 必填，另可给出 `user_agent`、`proxy`、`timeout_ms`、`cache_ttl_seconds`。 |
| `inputs` | `collection` 的有序输入列表；引用订阅时使用 `ref.kind: "subscription"` 与 `ref.name`。 |
| `processors` | 按声明顺序执行的处理链；字段和失败语义见 [Processors 参考](../processors.md)。 |
| `snapshot_ttl_seconds` | 可选非负整数；省略继承 runtime subscription-snapshot 默认，显式 `0` 关闭，正数覆盖。 |
| `meta` | 可选字符串键值元数据。 |
| `created_at`、`updated_at` | 可选 RFC 3339 时间戳，随定义往返。 |

服务会按 `type` 规范化互斥字段：`remote` 要求 `remote.url` 并清除
`content`/`inputs`；`local` 清除 `remote`/`inputs`；`collection` 清除
`remote`/`content`/`format`。成功时返回 `201`：

```json
{
  "ok": true
}
```

### `GET /v1/subscriptions/{name}`

返回已保存的完整订阅定义，成功状态为 `200`。该读取不会抓取远程内容、解析
节点或执行 processors；本地订阅的 `content` 仍是原文字符串。

### `DELETE /v1/subscriptions/{name}`

物理删除订阅定义，成功时返回 `200`：

```json
{
  "ok": true
}
```

删除不级联：引用它的 collection、文件或 share 不会被自动删除，之后解析这些
引用时才会失败。

### `POST /v1/subscriptions/{name}/preview`

读取已保存定义，比较该订阅自身 nodes-stage processors 执行前后的节点。请求
正文可省略，也可传入字符串参数和刷新标记：

```json
{
  "args": {
    "environment": "test"
  },
  "refresh": true
}
```

查询参数 `arg.<key>=<value>` 也会进入脚本 `input.args`；正文 `args` 中的同名
键覆盖查询参数。脚本参数的完整合并规则见
[JavaScript 脚本 API](../scripting-api.md)。

成功时返回 `200`，包含：

- `subscription_name`、可选 `type` 与 `format`；
- `before_count`、`after_count`；
- `status_counts`，键固定为 `added`、`modified`、`removed`、`unchanged`；
- `inputs`（仅 `collection` 订阅返回），按声明顺序列出每个子输入的 `index`、`name`、`kind`、可选 `ref_name`、`status`（`ok` / `empty` / `error`）、`before_count`、`after_count`，以及适用的 `probe` 存活/失败计数或结构化 `error`；
- `probe`（仅该订阅自身处理链执行了节点探测时返回），汇总本次探测的 `total_count`、`alive_count`、`failed_count`、可选 `unsupported_count`、`cache_hit_count`、`method`、`core` 与 `checked_at`；
- `nodes` 差异；每项含本次物化链路内稳定的 `runtime_id`、`status`，适用的 `before`、`after`，`collection` 下的可选来源序号 `input_index`，以及被本次探测观测到的可选 `probe`（含被 `fail_mode: "drop"` 移除的节点）；
- 有 `after` 的节点可带 `target_names.shadowrocket`，表示真实
  Shadowrocket renderer 归一化后的目标名；空字符串表示该节点会被跳过；
- `warnings`，无 warning 时仍为 `[]`。warning 结构见
  [错误与诊断参考](../errors.md)。

成功响应同时返回 `X-Sandrone-Subscription-Snapshot` header，值为 `hit`、`miss`、
`bypass` 或 `disabled`，分别表示根订阅复用执行快照、未命中后重新执行、因
`refresh: true` 主动绕过、或有效 snapshot TTL 为 `0`。该状态不进入 JSON 正文。

节点完成规范化和校验后会获得仅运行时存在的 `RuntimeID`；preview 只按
`RuntimeID` 关联前后节点，不使用名称、数组位置、连接字段或内容相等作为兜底。保留的
节点即使被改名、重排或修改连接字段也仍按同一节点计算，变化表现为 `modified`；
过滤、排除或去重表现为 `removed`。processor 新建或手工重建且未继承 `RuntimeID` 的
节点表现为 `added`，对应的原节点表现为 `removed`。`RuntimeID` 不属于 NodeIR JSON，
不会出现在 `before`、`after` 或资源定义中。缓存命中后的 diff 仍遵守同一关联语义。

远程订阅按保存的抓取设置读取，正数
`cache_ttl_seconds` 可以复用该订阅资源自己的 remote-fetch 缓存，不与其它订阅
共享。preview 不返回 traffic，
也不会把节点或 report 写回订阅。有效的 `snapshot_ttl_seconds` 会让
preview、不同格式 render、typed file、share 与脚本订阅调用共享同一份处理前后
`NodeSet`。`refresh: true` 跳过本次 snapshot、remote-fetch 与 probe
缓存读取，并在成功时按当前 TTL 重新填充。

### `POST /v1/subscriptions/{name}/traffic`

读取远程订阅响应头中的运行时用量。请求正文可省略；需要强制重新抓取远程订阅时传入：

```json
{
  "refresh": true
}
```

`refresh: true` 绕过本次底层 remote-fetch 缓存。traffic 没有独立缓存层；响应头中的
用量可以独立返回，但只有正文也能解析为有效节点时，本次响应才会回填共享的
remote-fetch cache。
成功时返回 `200`：

```json
{
  "subscription_name": "provider",
  "type": "remote",
  "format": "uri-list",
  "traffic": {
    "source_name": "provider",
    "source_url": "https://nodes.example.invalid/subscription",
    "upload_bytes": 1024,
    "download_bytes": 2048,
    "used_bytes": 3072,
    "total_bytes": 10240,
    "remaining_bytes": 7168,
    "plan_name": "Example Plan"
  }
}
```

`traffic` 来自 `Subscription-Userinfo`、`Profile-Web-Page-Url`、`Plan-Name` 或
`Profile-Title` 等远程响应头；没有可识别信息时省略。它可能包含
`observed_at`、到期时间、剩余天数、重置日或应用 URL 等可选字段，但不会写回
订阅定义。URL fragment 中的 `noFlow`/`noflow` 会禁用本次用量识别。

traffic 只适用于 `remote`；它不执行订阅的 nodes processors，不返回节点统计
或完整节点。`local` 和 `collection` 请求会失败，collection 也不会聚合来源
订阅的用量。

### `POST /v1/subscriptions/{name}/render`

读取已保存的 Subscription，物化输入并按定义执行 nodes-stage processors，再
渲染成请求指定格式。请求体不会覆盖或写回 Subscription，也不会持久化生成正文
或 report。

请求体为：

| 字段 | 类型 | 契约 |
| --- | --- | --- |
| `format` | string | 必填且非空；目标 renderer 格式。 |
| `args` | object | 可选 string-to-string 参数，传给本次脚本/资源执行。 |
| `refresh` | boolean | 可选；为 `true` 时跳过 snapshot、remote-fetch 和 probe 缓存读取；各缓存按自身有效性边界重新填充。 |

查询参数 `arg.<key>=<value>` 也进入本次 args；body `args` 的同名键覆盖查询值。
processor 和脚本参数的完整执行语义分别见
[Processors](../processors.md)与[JavaScript 脚本 API](../scripting-api.md)。

成功返回 `200` 和完整 render 结果：

```json
{
  "content_type": "application/json",
  "body": "[\n  {\n    \"name\": \"example-node\",\n    \"type\": \"ss\",\n    \"server\": \"proxy.example.invalid\",\n    \"port\": 8388,\n    \"password\": \"example-password\",\n    \"cipher\": \"aes-128-gcm\"\n  }\n]",
  "report": {
    "kind": "render",
    "status": "ok",
    "created_at": "2026-01-01T00:00:00Z",
    "dependencies": [
      {
        "kind": "subscription",
        "name": "example"
      }
    ],
    "warnings": [],
    "render": {
      "success_count": 1,
      "lost_fields": 0
    }
  }
}
```

`body` 是目标正文的 JSON string，`content_type` 描述正文格式；外层响应仍是
JSON。`report` 返回本次完整 dependencies、source refs、warnings 与 render statistics，字段语义与
敏感边界见[错误与诊断](../errors.md#report)。

名称或 format 无效、订阅不存在、输入无法读取、processor 或 renderer 失败时
返回结构化 service error。render 可能抓取远程订阅、读缓存或执行 processor
的受控副作用；调用不会修改 Subscription、FileSpec 或 share。

```sh
curl -sS "$SANDRONE_URL/v1/subscriptions/example/render?arg.environment=test" \
  -H "Authorization: Bearer $SANDRONE_TOKEN" \
  -H "Content-Type: application/json" \
  --data '{
    "format": "json-nodes",
    "args": {
      "prefix": "synthetic-"
    }
  }'
```

## 失败与安全边界

- 远程输入只能经 Sandrone 的受控 fetcher 读取；不要在示例、日志或
  `meta` 中暴露真实订阅 URL、凭据或套餐标识。
- preview 会返回处理前后的节点对象，其中可能含连接凭据；应把响应按敏感数据
  处理。
- 保存或删除订阅会清理其拥有的 remote-fetch、probe 与 subscription-snapshot
  缓存；执行快照还会在命中时校验传递依赖 revision。

## 最小示例

保存一个脱敏的本地订阅：

```sh
curl -X POST http://127.0.0.1:1137/v1/subscriptions \
  -H "Authorization: Bearer $SANDRONE_TOKEN" \
  -H "Content-Type: application/json" \
  --data '{
    "name": "demo",
    "type": "local",
    "format": "uri-list",
    "content": "ss://YWVzLTEyOC1nY206UkVEQUNURUQ=@node.example.invalid:8388#demo",
    "processors": [
      {
        "type": "rename",
        "stage": "nodes",
        "params": [
          {
            "key": "mode",
            "value": "prefix",
            "enabled": true
          },
          {
            "key": "value",
            "value": "test-",
            "enabled": true
          }
        ]
      }
    ]
  }'
```

预览处理前后差异：

```sh
curl -X POST \
  -H "Authorization: Bearer $SANDRONE_TOKEN" \
  http://127.0.0.1:1137/v1/subscriptions/demo/preview
```
