# 格式与能力参考

本页是节点输入 parser、节点输出 renderer、协议覆盖和字段兼容状态的现行契约。
它不描述完整客户端文件；`mihomo-proxies`、`sing-box-outbounds` 和
`shadowrocket-proxies` 都是节点输出。Mihomo、sing-box 完整文件以及
Shadowrocket 无节点配置由 [FileSpec](file-spec.md) 和对应 typed-file driver
生成。

## 运行时能力发现

`sandrone inspect` 返回当前二进制的轻量运行时摘要：

- `formats.parse`、`formats.render`：已注册输入、输出格式；
- `processors.nodes`、`processors.file`：公开 processor 名称；
- `file_kinds`、`probe.methods`、`probe.backends`：typed-file 与实际 probe
  backend 摘要；
- `store`：是否配置 store；配置时包含 subscription、file 数量。

字段级 format capability 不再内嵌到 inspect。调用方先读取格式索引，再按
`direction` 与 `format` 读取单条详情：

| 入口 | 格式索引 | 单条详情 |
| --- | --- | --- |
| CLI | `sandrone capability formats` | `sandrone capability format <parse|render> <format>` |
| HTTP | `GET /v1/capabilities/formats` | `GET /v1/capabilities/formats/{direction}/{format}` |
| MCP | `sandrone://capabilities/formats` | `sandrone://capabilities/formats/{direction}/{format}` |

索引中的每项包含 `direction`、`format`、`node_types`、`reversible`、
`field_counts`、`revisions` 和协议入口链接；字段级详情才包含 `types`、
`fields`、`lossy` 与 `raw_only`。

面向 Web UI 的功能显示能力通过 `GET /v1/capabilities/ui` 获取。它只返回
后端计算后的稳定 feature 状态，不包含固定的产品导航入口。当前 feature 包括：

- `probe.enabled`：是否有可执行的测活 backend；
- `scheduler.enabled`：服务是否提供调度器能力，与
  `settings.scheduled_refresh.enabled`（用户是否开启定时刷新）不同；
- `core.mihomo`、`core.sing_box`：对应测活 core backend 是否可用。

这些 feature 不只是 Web 展示提示。`probe.enabled=false` 时，内建 `probe`
processor 按[处理器契约](processors.md#probe)降级为 warning 并继续处理链；
显式 Probe 调用仍报错，但可以复用共享 Store 中由有能力运行时物化的兼容订阅快照。
`scheduler.enabled=false` 时，导入或保存的定时配置原样保留，
但 effective 设置强制为未启用，当前进程不创建 cron 或执行目标。这样备份迁移到
具备相应能力的运行时后不需要重建配置。

`probe_methods` 的封闭集合是 `tcp_connect`、`udp_ntp` 和 `url_test`；
具体可用 core/backend 仍以当前进程返回的 `probe.backends` 为准。

每条 adapter capability 包含：

| 字段 | 含义 |
| --- | --- |
| `format` | canonical 输入或输出格式名 |
| `direction` | `parse` 或 `render` |
| `types` | 声明支持的 canonical `NodeIR.type` |
| `fields` | `supported` 字段 |
| `lossy` | renderer 已知不能完整表达的字段 |
| `raw_only` | parser 只保留到 `NodeIR.raw` 的字段 |
| `reversible` | 是否声明可逆 |

字段项还带 `protocol`、`ir_field`、`status`、`source_ref`，必要时有
`notes`。Mihomo 字段依据固定到 v1.19.36，sing-box 字段依据固定到
v1.14.11；Shadowrocket 字段引用固定的上游 revision。调用方需要精确、可审计
的字段清单时，应读取对应的单条详情，而不是根据目标名称猜测。

## 输入格式

| format | 接受的输入 | 可逆 |
| --- | --- | --- |
| `uri` | 单个分享 URI | 否 |
| `uri-list` | 逐行分享 URI；空行和 `#` 注释行忽略 | 否 |
| `base64` | Base64 包装的 URI 列表 | 否 |
| `mihomo` | `proxies` 列表或单个带 `type` 的 Mihomo YAML/JSON 对象 | 否 |
| `sing-box` | 带 `outbounds`、`endpoints` 的 JSON，或单个带 `type` 的对象 | 否 |
| `json-nodes` | `NodeIR` JSON 数组或 `{ "nodes": [...] }` | 是 |

远程输入省略格式时，只在内层 `uri-list`、`mihomo`、`sing-box` 之间自动检测；
`uri` 和 `json-nodes` 不属于自动检测候选。检测前允许一次有界 envelope 解包：
原文、整体 `PathUnescape`、忽略 ASCII 空白后的 strict Base64，以及
PathUnescape 后的 strict Base64。不会递归或双重解码，也不会用会把 `+` 改为空格
的 query unescape。结构化顶层键会让 `sing-box` 或 `mihomo` 优先，每个候选必须
实际解析出至少一个节点；source format 记录解包后的内层格式。

显式 `uri-list`/`base64` 解析会对每行先尝试 URI，并兼容单行 JSON/YAML
节点；远程自动检测使用严格 URI-list，不接受该单行结构化回退。

VMess URI 输入同时接受 legacy `vmess://Base64(JSON)` 与 Discussion #716
风格的 `vmess://UUID@host:port?...` URL；URL 输入只提升当前 `NodeIR` 可表达
的字段，未支持参数保留为 Raw 并产生 warning。VMess URI 输出仍为 legacy
Base64 JSON，不承诺对 #716 的完整或无损往返。

节点显示名中的非法 UTF-8 统一替换为 `U+FFFD`，诊断文本同步处理。其它节点字段必须
能表示为合法 UTF-8 JSON，否则按节点拒绝；不会替换认证或连接字段来绕过校验。

VMess `cipher` 接受 `auto`、`none`、`zero`、`aes-128-cfb`、`aes-128-gcm`
和 `chacha20-poly1305`，已知值统一为小写；空值沿用目标默认行为。
字符串 `"null"` 等未知值由共享校验剔除并报告 `node_validation_dropped`，
不会猜测为 `auto` 或 `none`。JSON null 与字段缺失仍按缺省值处理。

Mihomo 平铺 WireGuard 配置的默认路由按本地地址族展开为 `0.0.0.0/0`
和／或 `::/0`，裸地址规范化为 `/32` 或 `/128`；显式 `peers` 的
`allowed-ips` 必须是非空 CIDR 列表，不补默认路由。单 peer 的受限路由
输出到 Mihomo 时保留 `peers` 表达，避免平铺配置的默认路由扩大访问范围。

启用的 ECH 静态配置接受单个 `ECHConfigList` 的标准 Base64（可省略 padding）或
`ECH CONFIGS` PEM；渲染到 sing-box 时输出 PEM，Mihomo 输出标准 Base64，
配置字节保持不变。畸形编码或不完整的列表会导致目标跳过节点；配置缺省时仍使用
目标的 DNS 发现，不会删除 ECH 后降级为普通 TLS。

URI parser 还以严格完整匹配接受 Shadowrocket 的 VMess/VLESS Base64 authority
方言，并把 `vmess1://` 作为 VMess scheme alias。VMess `aid`/`alterId` 冲突、
无法唯一拆分的 legacy v1 `host;/path`、非法 authority 或未知历史组合都会拒绝，
不会用宽松正则猜测。URI `packetEncoding=packet` 与 Mihomo
`packet-encoding: packet` 都规范化为 canonical `packetaddr`。

VMess 与 VLESS 的非空用户 ID 遵循上游核心兼容语义：能解析为 UUID 时规范化为
canonical UUID 字符串，否则静默映射为以 nil UUID 为 namespace、原字符串为 name
的 UUIDv5。映射后的 UUID 写入 `NodeIR.UUID`，使所有目标 renderer 使用同一线级
身份；这项语义保持规范化不产生 warning。空用户 ID 仍无效。TUIC 不使用该映射，
其 UUID/password 凭据中的 UUID 必须能被标准 UUID parser 接受。

VLESS 的 canonical `flow` 只接受空值或 `xtls-rprx-vision`；已知 Vision 值会
去除首尾空白并统一大小写。解析阶段遇到 Vision 搭配非 TCP transport 时会移除
flow，产生 `node_normalized_incompatible_flow`；缺省、`tcp`、`raw` transport
保留 Vision。未知 flow 交给 validation 隔离，不按前缀猜测兼容。

Reality TLS 的有效 client fingerprint 也在共享 service 边界规范化：顶层
`tls.reality` 或 xHTTP download TLS 包含 Reality、但
`tls.client_fingerprint` 为空时，Sandrone 静默补为 `chrome`。共享 validation 仅拦截
包含空白、控制字符或斜杠的非法标识符，不会按单一核心白名单提前丢弃其它客户端合法
的值：

- Mihomo 原生接受共同 uTLS 值域（`chrome`、`firefox`、`edge`、`safari`、`360`、
  `qq`、`ios`、`android`、`random`、`randomized`、`chrome_psk`、
  `chrome_psk_shuffle`、`chrome_padding_psk_shuffle`、`chrome_pq`、
  `chrome_pq_psk`）以及 `chrome120`、`firefox120`、`safari16` 和普通 TLS 下的
  `none`；
- sing-box 原生接受上述 15 个共同 uTLS 值，并将 `chrome120`、`firefox120`、
  `safari16` 映射为对应基类指纹并产生 `render_lossy_field`，普通 TLS 下的 `none`
  省略 `utls`；
- 目标核心不识别的单 token 指纹（或 Reality 下的 `none`）在 Reality 连接上回退为
  `chrome`，在普通 TLS 上省略客户端指纹配置，并产生 `render_lossy_field`，既不因
  非法枚举阻断核心启动，也不丢弃仍可连接的节点。

sing-box 的 Hysteria、Hysteria2 和 TUIC outbound 基于 QUIC，不支持 uTLS；这些协议
携带的 `tls.client_fingerprint` 不会写入 sing-box 配置，并产生
`render_lossy_field`，避免因无效 `utls` 配置让整个 probe core 拒绝启动。

Reality client 的 `public_key` 是连接必需字段，必须是无 padding 的 URL-safe
Base64，且解码后恰好 32 字节。字段缺失或非法时，节点在 shared validation 阶段以
`tls.reality.public_key` 隔离，不会让单个无效 Reality 节点阻断整批 renderer 或
probe core，也不会由目标客户端退化成普通 TLS。

Reality 的 `tls.reality.support_x25519mlkem768` 是可选布尔值，控制客户端是否
保留 X25519MLKEM768 key share；未声明与显式 `false`、`true` 分别保存，不为旧节点
自动开启。VLESS URI 的 `support-x25519mlkem768` 与 Mihomo
`reality-opts.support-x25519mlkem768` 双向映射，包括 Mihomo xHTTP 下载连接的
Reality 配置；JSON nodes 与脚本 envelope 保存该字段。当前 sing-box `v1.14.11`
outbound schema 没有该独立开关，握手直接沿用所选 uTLS 指纹自带的 key share（例如
默认 `chrome` 与 `firefox` 保留 `X25519MLKEM768`，部分旧指纹不包含）：未声明时按
目标默认行为无损输出，显式 `true` 或 `false` 均输出节点并产生 `render_lossy_field`
告警，由目标客户端或 `url_test` 按远端服务端实际兼容性握手验证。URI 在非 VLESS 协议
或 xHTTP 下载连接中无法表达该提示字段，同样输出节点并产生 `render_lossy_field` 告警。

上述 Mihomo 开关语义见锁定的
[v1.19.36 实现](https://github.com/MetaCubeX/mihomo/blob/v1.19.36/component/tls/reality.go)，
sing-box 行为见
[v1.14.11 实现](https://github.com/SagerNet/sing-box/blob/v1.14.11/common/tls/reality_client.go)。

VLESS URI 的 `pqv` 与 `spx` 分别映射到 canonical
`tls.reality.mldsa65_verify` 和 `tls.reality.spider_x`，URI parser/renderer 会双向
保留。`mldsa65_verify` 必须是无 padding 的 URL-safe Base64，解码后恰好 1952
字节；`spider_x` 非空时必须以 `/` 开头。Mihomo 与当前 sing-box outbound schema
都无法表达这两个字段；renderer/probe 仍会使用传统 Reality 验证路径输出和测活，
同时为未执行的 ML-DSA-65 额外证书验证和未表达的 SpiderX 产生
`render_lossy_field`，避免把基础连通性结果误报为完整扩展语义验证成功。

## 输出格式

| format | 产物 |
| --- | --- |
| `json-nodes` | 缩进的 `NodeIR` JSON 数组 |
| `mihomo-proxies` | 带顶层 `proxies` 的 YAML 节点文档 |
| `sing-box-outbounds` | 带 `outbounds` 和/或 `endpoints` 的 JSON 节点文档 |
| `shadowrocket-proxies` | 面向 Shadowrocket Subscribe 的 Clash YAML 节点文档；wire shape 与 `mihomo-proxies` 相同 |
| `uri-list` | 未做 Base64 包装的逐行分享 URI |
| `base64` | 标准 Base64 编码的 URI 列表；协议与字段边界同 `uri-list` |

`shadowrocket-proxies` 是纯输出 adapter，不参与自动检测。它表示 Shadowrocket
Subscribe 所消费的 Clash YAML，不表示原生 INI。Shadowrocket 分享 URI 仍由
通用 URI parser 严格识别，不新增独立输入 format。

## 协议矩阵

下表的“是”表示 adapter 声明该节点类型；具体字段仍须服从后续的
`supported`/`lossy`/`raw_only` 规则。

| `NodeIR.type` | URI 输入/输出 | Mihomo 输入/输出 | sing-box 输入/输出 | JSON 输入/输出 | Shadowrocket 输出 |
| --- | --- | --- | --- | --- | --- |
| `ss` | 是 | 是 | 是 | 是 | 是 |
| `ssr` | 是 | 是 | 否 | 是 | 是 |
| `vmess` | 是 | 是 | 是 | 是 | 是 |
| `vless` | 是 | 是 | 是 | 是 | 是 |
| `trojan` | 是 | 是 | 是 | 是 | 是 |
| `hysteria` | 是 | 是 | 是 | 是 | 是 |
| `hysteria2` | 是 | 是 | 是 | 是 | 是 |
| `tuic` | 是 | 是 | 是 | 是 | 是 |
| `mieru` | 是 | 是 | 否 | 是 | 是 |
| `socks` | 是 | 是 | 是 | 是 | 是 |
| `http` | 是 | 是 | 是 | 是 | 是 |
| `wireguard` | 否 | 是 | 是 | 是 | 是 |
| `snell` | 否 | 是 | 否 | 是 | 是 |
| `anytls` | 是 | 是 | 是 | 是 | 是 |

URI parser 接受常用别名，例如 `hy://`、`hy2://`、`socks5://`、`vmess1://`；
Mieru 使用 `mierus://`。这些语法别名最终都规范化为表中的 canonical type。

## 字段状态语义

字段能否进入 canonical `NodeIR` 不由 warning 数量、字段名称或单一目标支持决定；
准入证据和处置流程见[节点管线](../architecture/node-pipeline.md#字段接纳与-warning-处置)。

### `supported`

parser 能将该源字段提升到稳定 `NodeIR` 字段，或 renderer 能按目标 schema
输出该字段。`supported` 不是“任意字段组合都有效”：连接所需字段缺失、目标
语法不允许的认证组合或不受支持的 transport 仍可能使单节点被跳过。

### `raw_only`

parser 识别到字段但没有稳定 IR 抽象时，将原始值保存在 `NodeIR.raw`，并用
`parse_unknown_field` 报告。当前显式声明的重点包括：

- Mihomo VLESS xHTTP padding，以及 VMess/VLESS/Trojan 的部分 gRPC
  私有字段；
- sing-box Hysteria2 Realm HTTP client 中尚未提升的 headers、版本、fallback 与
  Dialer 子字段；
- sing-box WireGuard 的部分旧式扁平 endpoint 字段。

`raw` 不是跨目标透传通道。除非目标 renderer 明确消费某个 raw key，未输出的
raw 字段会产生 `render_lossy_field`。`json-nodes` 会原样承载 `raw`，适合诊断
或保存规范化 IR。

下列上游字段在指定值域内映射到已有 IR 字段，或作为无操作兼容项消费，
不产生 `parse_unknown_field`：

- URI TLS 查询参数 `disable_sni` 映射到 `TLS.DisableSNI`，包括显式
  `0`/`false`；`allowInsecure`、`allowinsecure`、`allow_insecure`、
  `allow-insecure`、`skip-cert-verify` 和 `insecure` 均映射到
  `TLS.InsecureSkipVerify`；
- VMess AEAD、VLESS 和 Trojan WebSocket URI 接受正整数 `ed` 与可选非空
  `eh`，分别映射到 `transport.max_early_data` 和
  `transport.early_data_header_name`；缺少 `eh` 时使用
  `Sec-WebSocket-Protocol`，非法或冲突值仍保留到 `raw` 并告警；
- VLESS/TCP 仅接受 `quicSecurity=none`；其它值以及 TCP 上的 `mode` 仍保留到
  `raw` 并告警。`spx` 仅在 Reality 上映射为 canonical `spider_x`，其它安全模式下
  仍保留到 `raw` 并告警；
- URI 中空的 `headerType=` 与 `headerType=none` 都按无语义默认值消费；其它值仍按
  对应 transport 语义处理或保留到 `raw`；
- Mihomo Hysteria2 仅接受布尔值 `udp: true`，gRPC 仅接受
  `grpc-mode: gun`；`udp: false`、非法 UDP 值、其它 gRPC mode 和
  `dialer-proxy` 仍保留到 `raw` 并告警；
- sing-box SOCKS 仅接受字符串或数值 `version: 5`；`4`、`4a` 和其它值仍
  保留到 `raw` 并告警。
- URI `splithttp` 规范化为 `xhttp`；Hysteria/Hysteria2 `mport` 映射到
  `server_ports`；TUIC 的 hyphen aliases 只在严格值域内映射到既有字段。
- legacy `socks://Base64(user:pass)` 只在 strict Base64、UTF-8 和非空凭据
  同时成立时提升；`socks5://` 不套用。Trojan presence-only `udp`/`tfo`/`ws`
  只在无冲突 transport 时映射到既有 dialer/WebSocket 字段。
- Shadowsocks URI 的 `uot`/`tfo` 与 AnyTLS 的 `udp` 只接受严格布尔值；未知值
  保留到 `raw`。SS/SSR 已知 cipher alias 由 URI 与 Mihomo parser 共享规范化，
  未知 cipher 保留原值交后续 validation/core 判定。

这些边界只表示当前输入与既有 IR 语义等价，不新增 IR 字段，也不代表 parser
支持同名上游能力的其它取值。

### `lossy`

字段已进入稳定 IR，但目标 renderer 无法等价表达。可选字段通常保留节点并产生
`render_lossy_field`；若缺失的是安全连接所需信息，或现有组合会改变连接语义，
renderer 跳过整个节点并产生 `render_node_skipped`。

只有 `json-nodes` 的 parse/render capability 声明 `reversible: true`。其它
格式即使某个样本没有 warning，也不承诺往返完全等价。

## 共同字段边界

- `name`、`type`、`server`、`port` 是普通代理的共同核心字段；认证字段按协议
  分别使用 `password`、`uuid`、`username`、`cipher` 等。
- `tls.client_fingerprint` 表示单 token uTLS client fingerprint，由各目标
  renderer 按客户端原生指纹表输出或降级告警；`tls.fingerprint`、URI
  `pinSHA256`/`pcs` 表示证书 fingerprint 或 pin，两者不可互换。
- `dialer.udp_relay` 是 Sandrone 的显式 UDP 转发策略。sing-box 的
  `network` 是 TCP/UDP 协议选择器，不是等价字段。
- canonical `NodeIR.network` 只接受 `tcp`/`udp`，与
  `NodeIR.transport.type` 相互独立。Mihomo 的 VMess/VLESS/Trojan
  `network` 和 URI 的 `type`/`net`/`transport` 都解析到后者；输出到无法表达
  TCP/UDP 协议选择器的格式时报告有损字段，不借用同名字段改写语义。
- VMess、VLESS 和 Trojan URI 的 TCP `headerType=http` 使用
  `NodeIR.transport.header_type=http` 表达 HTTP header obfs，与
  `transport.type=http` 所表示的 H2 transport 分离；Mihomo 可以为
  VMess/VLESS 渲染该语义；目标没有等价 transport 时跳过节点，不删除 header
  obfs 后生成另一个连接配置。
- `transport.type=raw` 与无附加参数的 `tcp` 一样按默认 stream transport 处理；
  type 为空却带 path/host/header/xHTTP 等连接参数时，Mihomo 与 sing-box 都跳过
  节点，不静默删除参数。
- WebSocket early-data、gRPC、xHTTP、Reality、ECH、multiplex、UDP-over-TCP
  都是独立字段族；某个 renderer 支持 transport 基础字段，并不表示它支持该族
  的所有扩展。
- parser 保留的 `NodeIR.warnings`、`source_format`、`tags`、`meta` 和 `raw`
  只有 `json-nodes` 能完整表达；其它 renderer 按字段能力产生 warning。

### Hysteria v1 带宽规范化

可渲染的 canonical Hysteria v1 节点对上传、下载各使用且只使用一种表示：

| 方向 | 显式单位字符串 | 整数 Mbps |
| --- | --- | --- |
| 上传 | `hysteria.up` | `hysteria.up_mbps` |
| 下载 | `hysteria.down` | `hysteria.down_mbps` |

同一方向不能同时填两个字段，也不能两个都为空。`*_mbps` 必须是正整数，且不能
超过 platform `int` 与 `math.MaxUint64 / 1,000,000` 两者中的较小值；这个界限保证
后续换算为 bit/s 不会溢出。字符串必须是“正整数、一个 ASCII 空格、单位”的
canonical 形式，例如 `55 Bps` 或 `640 KBps`。单位区分大小写，使用十进制倍率：

| 单位 | 每单位 bit rate |
| --- | --- |
| `bps`、`Kbps`、`Mbps`、`Gbps`、`Tbps` | `1`、`1,000`、`1,000,000`、`1,000,000,000`、`1,000,000,000,000` bit/s |
| `Bps`、`KBps`、`MBps`、`GBps`、`TBps` | 对应 byte/s，换算为上一行同级单位的 8 倍 bit/s |

能够无损换成整数 Mbps 的显式速率会提升到 `*_mbps`，例如 `125 KBps` 变成
`1` Mbps；不能整除的速率保留显式单位字符串。裸数的含义只由输入格式决定：

| 输入字段 | 裸数假定 | 诊断 |
| --- | --- | --- |
| Mihomo Hysteria `up` / `down` | Mbps | 无；`up-speed` / `down-speed` 是显式 Mbps 兼容字段，只有正整数值才优先；`0` 视为未设置，非法值保留到 `raw` 后回退到原生字段 |
| sing-box Hysteria JSON-number `up` / `down` | Bps | 无；`up_mbps` / `down_mbps` 是显式 Mbps 兼容字段，仅在原生字段为空时使用 |
| Hysteria URI `up` / `down` | Mbps | `parse_implicit_bandwidth_unit`；正整数 `upmbps` / `downmbps` 优先且不需要假定 |
| legacy `json-nodes` 或 inline node | `source_format` 为 sing-box 时是 Bps；为 Mihomo/URI、`json-nodes`、缺失或未知时是 Mbps | 只有 `source_format` 为 `json-nodes`、缺失或未知，且实际采用裸数字符串时产生 `parse_implicit_bandwidth_unit` |

legacy JSON/inline 同一方向同时带字符串和 `*_mbps` 时也按来源消歧：sing-box
provenance 的非空字符串优先；其它 provenance 的正整数 `*_mbps` 优先，没有正整数
兼容值时才采用字符串。

显式单位输入不需要单位假定。不能规范化的源值保留在 `raw` 并产生
`parse_unknown_field`，不会以歧义裸数进入 canonical 字段。

目标输出继续服从同一语义：Mihomo 用带显式单位的原生 `up` / `down`。canonical
层支持 lowercase `bps`，但 locked sing-box rate decoder 不支持这个单位；sing-box
renderer 会把能被 8 整除的值无损转换为 `Bps`（例如 `56 bps` 变成 `7 Bps`），
不能整除时向非零整数 `Bps` 截断并产生 `render_lossy_field` 告警。其它可到达
renderer 的显式单位与整数 Mbps 按目标原生字段输出并保持互斥。Shadowrocket 复用
Mihomo 的带宽输出。URI 只表达整数 Mbps，因此只转换可精确换算的显式速率，其余方向省略并产生
`render_lossy_field`。Mihomo 和 sing-box renderer 遇到缺方向、双字段、超出安全
Mbps 界限或其它无效 canonical 速率时只跳过该节点，不会使仍可渲染的同批节点
失败。

### Hysteria2 跨核心语义

Hysteria2 使用一个 typed compatibility union 保存两端已经审计的字段，而不是把
Mihomo YAML 或 sing-box JSON 当作互相透传的配置：

- `server_ports` 与 `hop_interval`/`hop_interval_max` 表达端口跳跃。Mihomo 的正整数
  秒或 `min-max` 秒区间可无损映射到 sing-box duration；只有正整数秒能反向无损
  映射。有端口跳跃而目标不能表达 hop duration 时跳过节点，没有端口跳跃时可省略
  该调优并报告 `render_lossy_field`。
- Salamander 与 Gecko 共用 canonical obfs 入口。Gecko 未显式填写 packet size 时
  使用两端共同默认 `512/1200`；显式值必须满足 `0 < min <= max <= 2048`，其它 obfs
  不接受 Gecko 参数。
- `hysteria.quic` 是有兼容 JSON 往返的 typed 对象。sing-box 单一 stream/connection
  receive window 输出到 Mihomo 时同时写 initial/max；Mihomo 的 initial/max 只有相等
  时能无损回到 sing-box。idle、keepalive、max streams、initial packet 与 path-MTU
  discovery 等单端调优按字段报告损失；未知键只由 `json-nodes` 保存，不透传给核心。
- BBR profile、CWND、UDP-MTU、handshake timeout、`brutal_debug` 与
  `disable_chrome_parrot` 保留为明确字段；renderer 只输出目标核心有等价语义的部分，
  其余报告损失。
- Realm 保存共同的 server URL、token、Realm ID、STUN servers，以及 sing-box 的
  IP version、port mapping 和 Realm HTTP TLS。sing-box Realm 可以不带普通 endpoint，
  但不能与 `server_ports` 并用；Mihomo Realm 仍要求普通 server/port。已具备普通
  server/port 时，Mihomo 对 `ip_version` 和 `port_mapping` 偏好项输出基础
  `realm-opts` 并报告 `render_lossy_field`；Realm-only 或未建模且会影响连接的
  HTTP client 选项不能跨目标降级，renderer 会跳过节点。
- 主连接和 Realm HTTP 连接各有 Hysteria2 专用 TLS identity：certificate verify
  name、Mihomo DER fingerprint、sing-box public-key pin、client certificate/key 不与
  通用 uTLS fingerprint 混用。分离的 SNI 与 verify name、或不可等价的两种 pin
  不跨目标转换。

完整字段状态、目标差异和每个子字段的固定上游依据以
`capability format <parse|render> <format>` 返回值为准。

## 各 renderer 的关键边界

### `mihomo-proxies`

- 覆盖矩阵中的全部 14 种类型，包括 SSR、Snell、Mieru 与 AnyTLS。
- 支持 Mihomo 的 TLS/Reality、WS early-data、gRPC 和类型化 xHTTP 主字段；
  未建模的实现私有子字段留在 `raw`。
- `ss`、`vmess`、`vless`、`trojan`、`mieru`、`socks` 和 WireGuard
  可表达 `dialer.udp_relay`；其它协议不能据此推断有等价开关。
- 已声明的典型有损项包括 ECH 单节点 `tls.ech.dns` 与 force-query 扩展（Mihomo
  复用自身配置的 DNS 查询 ECH HTTPS 记录）、未知 uTLS client fingerprint、
  multiplex、Hysteria v1 QUIC 调优、Hysteria2 的 sing-box-only QUIC/调试字段、
  Realm `ip_version`/`port_mapping` 与 Mbps 字段、TUIC zero-RTT/heartbeat，以及
  HTTP path。
- VMess、VLESS 和 Trojan 的非默认 transport 若无法由 Mihomo 等价表达，或
  transport 附加连接参数缺少 type，会跳过节点并产生 `render_node_skipped`。
- SS `v2ray-plugin` 只在 SIP002 options 能完整解析为 Mihomo 的
  `mode`/`host`/`path`/`tls`/`skip-cert-verify`/`mux` 时输出；未知、非法、
  重复冲突参数会跳过节点，不删除连接参数后继续转换或 Probe。

### `sing-box-outbounds`

- 不声明 SSR、Snell 或 Mieru；WireGuard 输出到顶层 `endpoints`，其它协议输出到
  `outbounds`。
- 支持 AnyTLS，以及 sing-box 的 TLS、transport、multiplex、network、
  UDP-over-TCP 等协议适用字段。
- 没有通用 `dialer.udp_relay` 等价项；该字段不能用 `network` 代替。
- 已声明的典型有损项包括证书 fingerprint、非原生 uTLS client fingerprint、Reality
  显式 `support_x25519mlkem768` 开关、ECH 单节点 `tls.ech.dns` 与 force-query 扩展
  （sing-box 复用自身配置的 DNS 路由查询 ECH HTTPS 记录）、Hysteria `protocol`、
  非整字节 `bps` 速率与 QUIC 调优、Hysteria2 字符串速率及 Mihomo-only
  `cwnd`/`udp_mtu`/`handshake_timeout`、TUIC 非原生拥塞控制算法及
  token/reduce-RTT/UDP-over-stream version、SOCKS TLS。Hysteria2 Realm、BBR、
  Gecko 与相容的 receive window 已按上一节逐字段处理，不再作为笼统 raw 字段丢弃。
- VMess、VLESS 和 Trojan 的非默认 transport 若无法由 sing-box 等价表达（包括
  xHTTP 与 TCP HTTP header obfs），以及非 `none` 的 VLESS `encryption`，会跳过
  节点并产生 `render_node_skipped`，不会删除连接关键字段后输出或进入 probe。
- SS `v2ray-plugin` 的结构化 Mihomo options 会把布尔 `mux` 映射为 SIP003 整数；
  `skip-cert-verify: false` 作为无操作默认值消费，`true` 因目标插件无法表达而跳过节点。
- SS 插件仅支持 `obfs-local`（含 `obfs`、`simple-obfs` 别名）和 `v2ray-plugin`；
  其它插件跳过节点并报告 `render_node_skipped`，不移除插件后降级连接。
- SS 加密方式按目标核心能力检查；例如 Mihomo 支持的 `chacha20` 在 sing-box
  输出中跳过，不改写为线级语义不同的 `chacha20-ietf`。
- TUIC 拥塞控制仅原生输出 sing-box 支持的 `cubic`、`new_reno`、`bbr`；遇到
  Mihomo 专有算法等其它值时省略 `congestion_control` 交由 sing-box 使用自身默认拥塞
  控制，并产生 `render_lossy_field`。Mihomo 的专有算法和默认行为不受影响。
- HTTPUpgrade、WebSocket 和 HTTP 路径中的非法百分号转义在 sing-box 输出前
  跳过，合法路径保持原样，不猜测或补齐损坏的转义。
- Hysteria v1 `hop_interval` 只有在目标 sing-box duration schema 能接受时才输出；
  Hysteria2 的秒区间则拆成 `hop_interval`/`hop_interval_max`。

### `uri-list`

- URI profile 不覆盖 WireGuard 与 Snell；这两类节点会被跳过，同时报告
  `uri_profile_unsupported` 和 `render_node_skipped`。
- URI 能稳定表达每种协议的分享字段子集，不等价于客户端完整 schema。
- 常见有损字段包括 TFO、UDP relay、multiplex、UDP-over-TCP、额外 headers、
  path、network、部分 TLS/ECH/Reality 信息、transport 扩展和 QUIC 调优。
- Hysteria v1 的 URI `obfs` 是 mode，`obfsParam` 是密码；Mihomo/sing-box
  的单字段 `obfs` 规范化到密码字段，不能把两种含义混写。

### `shadowrocket-proxies`

- 面向 Shadowrocket 首页 Subscribe 输出带顶层 `proxies` 的 Clash YAML；正文
  与 `mihomo-proxies` 使用同一 serializer，避免两个 Clash dialect 漂移。
- 节点类型、字段状态、跳过条件和有损边界与 `mihomo-proxies` 相同；warning 的
  `target` 保持为 `shadowrocket-proxies`，便于识别调用方选择的客户端目标。
- 这不是 Shadowrocket 原生 `[Proxy]` section。Shadowrocket FileSpec 只生成
  与订阅分离的无节点 `.conf`：它清空 `[Proxy]`，并管理 `[General]`、
  `[Proxy Group]` 和 `[Rule]`。节点通过 Subscribe 独立导入。

## 部分成功与 warning 策略

列表 parser 和 renderer 以节点为隔离边界：

- URI-list 的坏行产生 `parse_line_failed` 或 `parse_line_skipped`；
- Mihomo 的坏列表项产生 `parse_proxy_skipped`；
- sing-box 的坏节点项产生 `parse_outbound_skipped`，明确的非节点 outbound
  会静默忽略；
- 未提升字段产生 `parse_unknown_field`；
- 未表达字段产生 `render_lossy_field`；
- 不可渲染节点产生 `render_node_skipped`。

只要仍有有效节点，操作可以成功并在 report 返回 warnings。非空输入最终没有
任何可解析或可渲染节点时，操作返回 `parse_failed` 或 `render_failed`。
warning 的结构、report 聚合和原始输入敏感性见
[错误与诊断参考](errors.md)。
