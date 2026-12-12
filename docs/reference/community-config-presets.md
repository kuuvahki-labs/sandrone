# 社区配置预设

本页说明 Web 社区配置预设的默认状态、用途、可编辑参数和选择后果。
预设是普通 processor 的可编辑副本，完整生成内容可从链接的源码查看。

## 适用范围与所有权

- 目标客户端的依据版本来自 `GET /v1/capabilities/formats`，显示在文件预览中；
  这是当前实现的验证基线，不限制用户编辑配置。
- 基础默认和默认开启的 processor 只影响之后创建的新文件；分组默认只影响之后
  创建的新分组。编辑已有文件或分组不会自动回填或迁移。
- 选择预设会复制一个普通、可编辑的 file-stage `merge` 或 `script` processor。
  副本不会随 Sandrone 升级自动更新。受管身份由各预设的识别规则决定；只有仍被
  识别的副本才能被冲突规划器移除，未识别的自定义 processor 始终归用户所有。三个 Mihomo
  Fake-IP 规则源是例外：它们通过内容首行的 Sandrone marker 保留预设身份；用户再次
  选择同一来源时会显式刷新为当前版本，选择另一来源时会替换旧来源。删除 marker
  后，该副本恢复为普通用户 processor，不再被自动刷新或冲突移除。
- sing-box 的 Tailscale 共存与 Fake-IP 脚本用当前 source、`preset_id` 和合法业务
  参数识别，同时允许 `timeout_ms` 等通用执行参数留在 processor params。
- 已保存 FileSpec 中的旧原生接管或 Tailnet 共享 processor 是普通内联步骤；移除预设
  不会自动修改已有文件，需要在对应 FileSpec 中手动删除旧步骤。
- sing-box 出站适配器同样精确识别上一版“空组即失败”source；再次选择预设会启用
  当前脚本，并保留已保存的名称、`default_outbound`、超时和其它 processor 参数。
- 依赖补齐和冲突移除在一次明确的添加操作中完成，并保留所有非冲突 processor 的
  相对顺序。界面只列出新增依赖和被移除的冲突项。
- 有序规则预设按自己的插入模式放置规则，并保留最终策略。选择通用规则前插入的
  预设会寻找锚点，找不到时整步失败；Shadowrocket Tailscale 预设插在规则顶部。
  调整 processor 顺序会改变后续步骤看到的配置。

版本与字段能力查询见[格式与能力](capabilities.md)。

## 新文件与新分组基础默认

这些是创建行为，不是可追加到已有文件的迁移：

| 客户端 | 只对新对象生效的默认 | 风险/边界 | 来源 |
| --- | --- | --- | --- |
| Mihomo | base 内置 Sniffer、TUN、APNs 真实解析/直连与 loopback Clash API；`allow-lan: true`；`lan-allowed-ips` 包含回环地址 `127.0.0.0/8`、`::1/128`、RFC1918 IPv4 与 `fc00::/7`，允许本机系统代理连接；Geo 数据自动更新且间隔 24 小时；显式设置 `disable-keep-alive: true`；新建 `url-test` 分组写入 `tolerance: 50`。 | TUN 默认接管系统路由和 DNS，但绕过 Apple 公布的 APNs 网段；需要关闭或让受限网络中的 APNs 走代理时修改 base 或添加后置 processor。API 不对 LAN 暴露，但本机进程可访问，且与同机使用 `127.0.0.1:9090` 的进程冲突。默认值不回填已有文件或分组。 | [Mihomo 全局配置](https://wiki.metacubex.one/en/config/general/)、[Mihomo DNS](https://wiki.metacubex.one/en/config/dns/)、[Mihomo Sniffer](https://wiki.metacubex.one/en/config/sniff/)、[Mihomo TUN](https://wiki.metacubex.one/en/config/inbound/tun/)、[Apple APNs network requirements](https://support.apple.com/102266) |
| sing-box | base 内置 LAN 来源守卫、sniff、本地域名解析、DNS hijack、IPv4 TUN、APNs 真实解析/直连、loopback Clash API 与 `direct`/`global` 模式规则；mixed inbound 监听 `0.0.0.0:2080`，仅接受 loopback/RFC1918 来源。DNS 和 FakeIP 默认为 IPv4-only；系统 hosts、邻居主机、mDNS、APNs 与稳定本地域名走 `dns-local`；新建 `urltest` 写入 `tolerance: 50`。 | TUN 默认接管系统路由和 DNS，但绕过 Apple 公布的 APNs 网段，且不额外启用平台 HTTP proxy；需要关闭或让受限网络中的 APNs 走代理时修改 base 或添加后置 processor。LAN mixed 未配置认证，只应在受信任网络使用；Clash API 仍只监听本机，且会与同机 `127.0.0.1:9090` 冲突。connectivity/captive portal 由平台客户端负责。默认值不回填已有文件或分组。 | [sing-box Clash API](https://sing-box.sagernet.org/configuration/experimental/clash-api/)、[sing-box Local DNS](https://sing-box.sagernet.org/configuration/dns/server/local/)、[sing-box FakeIP](https://sing-box.sagernet.org/configuration/dns/server/fakeip/)、[sing-box TUN](https://sing-box.sagernet.org/configuration/inbound/tun/)、[Apple APNs network requirements](https://support.apple.com/102266)、[sing-box URLTest](https://sing-box.sagernet.org/configuration/outbound/urltest/) |
| Shadowrocket | `close-if-proxy-chain-missing=true`、`dns-direct-fallback-proxy=false`、`udp-policy-not-supported-behaviour=REJECT`、`block-quic=all-proxy`、`ipv6=false`、`prefer-ipv6=false`。 | 可编辑 source 或通过后置处理器调整。 | [Shadowrocket 社区配置](https://github.com/LOWERTOP/Shadowrocket/blob/5f1916b5897fc59fb7172aca59ae52050a3532fe/lazy.conf) |

## 通用与 Mihomo 预设

表中的“默认开”仍只表示新建文件会复制该 processor。

| 预设 | 动机与客户端 | 默认 | 生成行为 | 风险 | 依赖 / 冲突 | 主要来源 |
| --- | --- | --- | --- | --- | --- | --- |
| Fake-IP 兼容扩展（稳定） | 为常见校时、软件更新、媒体、本地登录、银行、P2P、加速器和远控端点返回真实 IP；Mihomo。 | 关 | 仅通过 `fake-ip-filter+` 追加项目维护的静态域名与通配清单；离线、自包含，不改规则、resolver 或 TUN。列表与配置入口见 [Mihomo fake-IP](mihomo-fake-ip.md#稳定兼容扩展)。 | 例外域名的 DNS 与路由行为会改变；它们不会因此自动变成 `DIRECT`。 | 与 OpenClash、ShellCrash Fake-IP 规则互斥。 | [Mihomo DNS](https://wiki.metacubex.one/en/config/dns/)、[社区配置索引](https://gui-for-cores.github.io/guide/gfs/community) |
| OpenClash Fake-IP 规则（跟随上游） | 使用 OpenClash 维护的完整兼容列表；Mihomo。 | 关 | 添加唯一 `domain`/`text` HTTP rule-provider，并通过 `fake-ip-filter+` 引用；每 86400 秒检查 jsDelivr 上的 OpenClash `master`。 | 初次下载失败时扩展列表不生效；列表包含 `+.qq.com` 等较宽规则，真实 IP 范围更大。 | 与稳定、ShellCrash Fake-IP 规则互斥。 | [OpenClash 列表](https://github.com/vernesong/OpenClash/blob/master/luci-app-openclash/root/etc/openclash/custom/openclash_custom_fake_filter.list) |
| ShellCrash Fake-IP 规则（跟随上游） | 使用 ShellCrash 维护的完整兼容列表；Mihomo。 | 关 | 添加唯一 `domain`/`text` HTTP rule-provider，并通过 `fake-ip-filter+` 引用；每 86400 秒检查 jsDelivr 上的 ShellCrash `dev`。 | 初次下载失败时扩展列表不生效；上游变更会在用户未修改 FileSpec 时改变实际命中集合。 | 与稳定、OpenClash Fake-IP 规则互斥。 | [ShellCrash 列表](https://github.com/juewuy/ShellCrash/blob/dev/public/fake_ip_filter.list) |
| QUIC 强制回退 | 绕开质量差或受限的 UDP/443 路径；Mihomo。 | 关 | 在通用规则前拒绝 UDP 目标端口 443。 | 强制 TCP 回退、失去 HTTP/3 优势；依赖 UDP/443 的应用可能失败。 | 无。 | [RFC 9000](https://www.rfc-editor.org/rfc/rfc9000)、[社区配置索引](https://gui-for-cores.github.io/guide/gfs/community) |
| Tailscale 共存 | 让系统中独立运行的 Tailscale 与 Mihomo TUN 共存；Mihomo。 | 关 | `tailscale.com` 在通用规则前使用 `DIRECT`；标准 Tailnet IPv4/IPv6 段也使用 `DIRECT` 兜底；`ts.net` 保持 MagicDNS，并把这些地址排除出 TUN。完整内容见[共存配置](../../web/app/features/files/drivers/mihomo/preset-content/tailscale-external.yaml)。 | `ts.net` 不添加域名级 `DIRECT`，以保留 `nameserver-policy` 对 MagicDNS 的选择；系统 Tailscale 和 base TUN 必须仍然存在并正确配置。 | 无内建依赖或冲突；原生示例需手动替换此处理器。 | [Tailscale MagicDNS](https://tailscale.com/docs/features/magicdns)、[Tailscale DNS](https://tailscale.com/docs/reference/dns-in-tailscale) |

## sing-box 预设

### 出站配置适配

此 sing-box JS 预设负责正则分组转换和显式默认出口设置。新建文件默认在处理链
首位启用，并将当前命名语言下的默认锚点组名保存为脚本参数 `default_outbound`；
基础模板不重复声明 `route.final`。副本是可编辑、可排序、可禁用和可删除的普通
file-stage processor。

在组编辑器选择“正则筛选”，填写包含正则和可选排除正则。本次编辑首次出现正则组
且缺少该预设时，前端添加一次。手动或配置触发添加到已有文件时，默认出口参数
留空，不覆盖已有 base。自动和手动添加共用依赖、冲突与去重规则。
重新打开已有文件不补回缺失的处理器。仍有正则组但缺少启用的内置处理器时，
界面只提示、仍允许保存，调用方可以提供自定义替代脚本。

在处理器“参数”中使用 `default_outbound=Proxy` 指定默认出口；中文配置的新建值
为 `default_outbound=🚀 节点选择`。非空值覆盖 `route.final`，缺失或空白保持原值
或缺失状态，不推断替代默认。目标须在执行时的 `outbounds` 和 `endpoints` 中按
完整 tag 唯一存在；不存在、重复或需要修改的 route 结构非法时，生成失败。若目标
由另一处理器生成，应将其排在适配之前。请求参数不能覆盖保存的 `default_outbound`。
分组改名后需要同步该参数；当前分组里找不到目标时界面非阻断提示，最终以执行时
产物为准。没有设置参数时，不额外校验原 base 的 `route.final`。
路由规则仍按原顺序优先匹配，`default_outbound` 只控制 `route.final` 字段。

调整名称、超时或业务参数不改变内置身份；编辑过脚本正文的副本归用户管理。

组定义保存 `filter`、可选 `exclude-filter` 和 `outbounds: ["$nodes"]`。
driver 先展开成功渲染的订阅节点名（包括 endpoint），JS 再筛选组成员、保序去重，
并删除两个扩展字段；不删除节点定义。当次没有成员的正则组会从产物删除，其 tag
也会从其它 selector/urltest 成员中移除；不会插入 `direct` 冒充地区节点。若这会让
父组为空，或 route/outbound detour 仍直接引用被删除 tag，则生成失败，避免发布悬空
配置。JS 只处理执行到该步时的成员名单，因此调整处理器顺序会改变它看到的输入。
重复执行已展开结果保持不变。
这两个正则字段属于此脚本的输入，不是 sing-box 原生字段；API/CLI 调用也必须
显式携带[脚本](../../web/app/features/files/processors/scripts/sing-box-outbound-adapter.js)
或等价处理器，后端不会自动添加。仅需固定默认出口时，也可以在显式 base 中配置。

表达式采用 JavaScript 正则语法，默认区分大小写，支持开头的 `(?i)` 标记。
例如 `(?i)HK|香港` 可匹配香港节点，排除正则 `Home` 仅排除大小写一致的名称。
正则为空、语法错误，或非动态引用使清理后的配置不完整时，生成失败并指出组名；
不会自动回退到全部节点或直连。正则组自己的显式 `default` 若随空组引用一起消失，
只在当次产物省略，保存的 FileSpec 不变。其它不属于动态删除的无效 `default` 仍失败。
失败不会发布部分配置。

新生成的自适应地区组会保存所有明确选择的正则定义，不因当前预览匹配数为零而跳过
或显示警告；已有固定成员组保持原样。每次 Sandrone 生成文件都会重新筛选当次订阅
结果，所以暂时消失的地区组在节点再次出现时会恢复。订阅快照缓存仍遵守原有策略；
客户端已经下载的文件不会自行重新匹配。Mihomo、Shadowrocket 继续使用各自原生
正则字段，统一编辑入口不代表三种正则引擎支持所有相同语法。保存了旧版“空组即失败”
脚本的文件不会被动改写；重新选择内置出站适配预设会刷新为当前脚本。

### 其他预设

| 预设 | 动机 | 默认 | 生成行为 | 风险 | 依赖 / 冲突 | 主要来源 |
| --- | --- | --- | --- | --- | --- | --- |
| QUIC 强制回退 | 迫使兼容流量回退至 TCP。 | 关 | 在通用规则前插入 `{protocol:"quic",action:"reject"}`；协议识别由 base 的 sniff 规则提供。 | 失去 HTTP/3 优势；若用户移除 base sniff，规则可能不再命中。 | 无。 | [RFC 9000](https://www.rfc-editor.org/rfc/rfc9000)、[sing-box Protocol](https://sing-box.sagernet.org/configuration/route/rule/#protocol) |
| Fake-IP 兼容扩展（稳定） | 让额外的兼容域名返回真实 IP。 | 关 | 从 `domain`、`domain_suffix`、`domain_regex` 参数建立一个受管的纯域名 inline rule-set，并把真实 resolver 规则插在所有 FakeIP 规则之前；可显式指定 resolver。 | 例外只改变 DNS 答案，不自动改变路由策略；列表或 resolver 非法时生成失败。 | 需要现有 FakeIP server；与 DustinWin 上游规则互斥，并与 base 内置例外叠加。 | [sing-box DNS rule](https://sing-box.sagernet.org/configuration/dns/rule/)、[sing-box FakeIP](https://sing-box.sagernet.org/configuration/dns/server/fakeip/) |
| DustinWin Fake-IP 规则 | 用 sing-box 原生远程 rule-set 跟随社区维护的真实 IP 例外。 | 关 | 建立固定来源的 binary remote rule-set，以显式 HTTP client 下载并每 `1d` 检查；真实 resolver 规则插在最早的 FakeIP 规则之前，可显式指定 resolver。不添加 `DIRECT` 路由，也不改 DNS 或路由最终策略。 | 内容和较宽的关键字匹配由第三方上游动态维护；CDN 缓存可能推迟新版本可见时间，`1d` 不是更新到达保证。例外只改变 DNS 答案。 | 需要现有 FakeIP server，以及 `route.default_http_client` 引用的 HTTP client；未指定默认时只接受唯一一个已配置 client。与稳定扩展互斥，切换时原位替换。 | [DustinWin ruleset_geodata](https://github.com/DustinWin/ruleset_geodata)、[sing-box Rule Set](https://sing-box.sagernet.org/configuration/rule-set/)、[sing-box DNS rule](https://sing-box.sagernet.org/configuration/dns/rule/) |
| Tailscale 共存 | 让系统 Tailscale 与 sing-box TUN 共存。 | 关 | `tailscale.com` 和标准 Tailnet IPv4/IPv6 段在路由规则前使用 `direct`；`ts.net` 继续使用 MagicDNS，并绕开 TUN；FakeIP 下 `tailscale.com` 走原默认真实 DNS（条件见下文）。不创建 endpoint，不改最终策略；完整内容见[脚本](../../web/app/features/files/processors/scripts/sing-box-tailscale-external.js)。 | 系统 Tailscale 和 base TUN 必须仍然存在并正确配置；FakeIP 的默认 DNS 不符合复用条件时处理器报错。 | 无内建依赖或冲突；原生示例需手动替换此处理器。 | [Tailscale MagicDNS](https://tailscale.com/docs/features/magicdns)、[Tailscale DNS](https://tailscale.com/docs/reference/dns-in-tailscale) |

Fake-IP 扩展的保存参数是 `preset_id:"fakeip-compat"`、三个字符串数组
`domain`/`domain_suffix`/`domain_regex` 和可选 `server` tag；三个数组合计至少一项。
DustinWin 上游规则的保存参数仅是 `preset_id:"fakeip-ruleset-geodata"` 和可选
`server` tag。来源 URL、`binary` 格式、受管 tag 和 `1d` 检查间隔固定为预设身份，
不会由请求参数临时替换。脚本优先使用 `route.default_http_client` 指向的唯一 client；
未设置时仅在 `http_clients` 恰有一个带 tag 的项目时使用它，否则生成失败。上游当前
转换内容包含 `ntp`、`stun`、`time` 等较宽的关键字规则，具体命中范围可随后续发布变化；
sing-box 的 `1d` 只控制重新检查间隔，不能绕过 jsDelivr 缓存或保证一天内取得新产物。
Mihomo 与 sing-box 的原生接管不再作为内建预设；需要客户端自身拥有 Tailscale
endpoint 时，可登记并使用[原生接管示例脚本](../../examples/scripts/tailscale-native.js)。
该示例只支持 Mihomo 与 sing-box，`auth_key` 为空时保留客户端的交互式登录行为。
使用前移除同一文件的 Tailscale 共存预设；家庭网络自动分流脚本放在原生接管之后。它不参与
内建预设的冲突规划。Mihomo、sing-box 都需要现有 TUN 与可安全插入的路由锚点。
登记为 `kind:"script"` 的脚本资源后，文件处理器可用
`source:{"type":"file","name":"tailscale-native.js"}` 引用，并在脚本参数 `auth_key` 中
填写目标核心的 Auth Key；脚本参数不需要 `preset_id`。
Shadowrocket 的原生 `TAILSCALE` policy 仍由 Shadowrocket 自己的预设和客户端 key
配置负责，语义独立于这个示例。

## Shadowrocket 预设

| 预设 | 动机 | 默认 | 生成行为 | 风险 | 依赖 / 冲突 | 主要来源 |
| --- | --- | --- | --- | --- | --- | --- |
| Tailscale 原生接管 | 使用 Shadowrocket 自身的 TAILSCALE policy。 | 关 | 在第一段规则顶部把 Tailnet 域名及标准 IPv4/IPv6 地址交给内建 `TAILSCALE`。 | Tailscale 的可用性和认证由 Shadowrocket 自身控制。 | 与外部共存冲突。 | [Shadowrocket 社区配置](https://github.com/LOWERTOP/Shadowrocket/blob/5f1916b5897fc59fb7172aca59ae52050a3532fe/lazy.conf) |
| Tailscale 共存 | 把 Tailnet 流量交给当前 LAN 中运行 Tailscale 的路由器；Shadowrocket。 | 关 | 将标准 Tailnet 地址加入 `skip-proxy`、`tun-excluded-routes`，并在规则顶部加入 `tailscale.com`、`ts.net` 与 Tailnet IPv4/IPv6 的 `DIRECT` 规则；DNS 仍由现有配置处理。 | LAN 网关必须拥有对应 Tailnet 路由；MagicDNS 需要用户现有 DNS 或独立 Host 配置支持。离开该网络后继续使用此配置会把 Tailnet 流量旁路到错误的物理网关。 | 与原生接管冲突。 | [Shadowrocket Tailscale 与通用参数](https://github.com/LOWERTOP/Shadowrocket/wiki/) |

## Tailscale 模式与安全边界

Mihomo、sing-box 的内建 Tailscale 选项只有关闭和外部共存：没有 Tailscale processor
时关闭；外部共存表示本机系统 Tailscale 负责 Tailnet。Shadowrocket 另外保留自己的
原生 `TAILSCALE` policy，由客户端 key 和 Shadowrocket 自身认证负责。

Shadowrocket 共存会把 Tailnet 流量旁路到物理网络，不支持同机双 VPN 共存语义；
离开有 Tailnet 路由的 LAN 后，需要切换模式或重新配置。

原生接管示例只在 `args.tailscale` 为字符串 `"1"` 时运行。按需启用时，在文件或分享链接上
加 `?arg.tailscale=1`（已有查询参数时加 `&arg.tailscale=1`）。若希望默认启用，可在
处理器的 `args` 里保存 `"tailscale":"1"`，单次请求加 `arg.tailscale=0` 即可关闭。

原生接管示例在 processor `args` 中使用可编辑 `auth_key`。非空值会随文件配置保存并
写入目标核心；空值则省略该字段，由目标核心提供交互式登录。认证由目标客户端完成。
要让本机应用通过 sing-box TUN 访问远端子网，在这个脚本处理器的 `args` 中填写
`{"subnets":"192.0.2.0/24"}`，然后用 `?arg.tailscale=1` 获取配置。也可在单次请求中使用
`?arg.tailscale=1&arg.subnets=192.0.2.0%2F24`。多个 IPv4 或 IPv6 网段可在处理器参数中填 CIDR 数组。远端子网路由器
须发布相应网段，Tailnet 已批准路由并允许访问。访问 IPv6 子网前，在 sing-box 的
TUN inbound `address`（默认模板为 `tun-in.address`）中配置 IPv6 前缀。省略 `subnets` 时按原设置访问 Tailnet 节点。

从原始配置重新生成文件，在客户端加载并开启 TUN 后，应用可以直接访问子网 IP。
脚本开启 `ts-ep.accept_routes`，把指定网段路由到 `ts-ep`，并从已有的
`route_exclude_address` 中精确扣除它们。指定子网路由优先于 DNS 劫持和
[默认私网直连](client-routing-dns.md#各客户端-dns-路径)。若启用了家庭分流且当前在家，
匹配的家庭网段优先走本地直连。
`subnets` 适用于 sing-box；Mihomo 子网及 Exit Node 等选项仍需按客户端语义编辑示例脚本。

sing-box 的固定目标 v1.14.4 在 route 与 DNS rule 都使用 `preferred_by` 匹配
endpoint 提供的 MagicDNS 域名和 allowed IP。原生示例的 `ts-dns` 开启
`accept_search_domain`，使 Tailnet 中存在的无点短名也能匹配；DNS 规则位于
`custom-hosts` 和 `preferred_by` 本地规则之后、单标签 `local` DNS（默认模板为 `dns-local`）规则之前，
未找到单标签规则时放在 FakeIP 之前。路由中的节点名规则位于来源访问控制和 sniff
之后、本地 DNS 的 resolve 之前，避免 mixed inbound 的短名先被本地解析接管。
MagicDNS server 关闭 `accept_default_resolvers`，普通查询不会把 Tailscale resolver
当作全局 fallback。共存预设将 `ts.net`、
`tailscale.com` 的 DNS 规则放在 FakeIP 规则之前，并把后者及 Tailnet 地址段的
`direct` 路由放在安全锚点之前。

sing-box 共存预设按 v1.14 识别带 tag 的 `type:"fakeip"` server；仅在存在
FakeIP server 时添加 `domain_suffix:["tailscale.com"]` 真实 DNS 规则。
该规则复用原 `dns.final` 指向的 server；未指定 `dns.final` 时按核心语义取原首个
server。所选 server 必须有非空 tag 且为通用真实 DNS；默认引用无效、指向 FakeIP、
MagicDNS 或其他非通用 resolver 时明确报错，不另选上游。两条域名规则均优先于原有
规则，避免通配 FakeIP 抢先匹配；`tailscale.com` 不使用 MagicDNS。参见
[sing-box DNS 默认 server](https://sing-box.sagernet.org/configuration/dns/#final)。

## 可编辑 GitHub 加速快捷项

Mihomo、sing-box 和 Shadowrocket 新建文件默认启用此项。添加时复制一个普通
file-stage inline script；删除该步骤即停止正文改写，结构化规则集字段不迁移。

| 脚本参数名 | 含义 |
| --- | --- |
| `preset_id` | `github-rule-source-mirror`，用于识别内置副本 |
| `replacements` | 有序的 `[source, destination]` 字符串二元组数组 |

例如脚本 `args` 的参数数组为：

```json
[
  {"key":"preset_id","value":"github-rule-source-mirror","enabled":true},
  {"key":"replacements","value":[["https://source.example.com/", "https://mirror.example.com/"]],"enabled":true}
]
```

[替换脚本](../../web/app/features/files/processors/scripts/replace-strings.js)按数组顺序
替换全部字面匹配，不使用正则；参数格式错误会使该步骤失败，无匹配则保持正文。
这两个保存参数不接受请求参数覆盖。用户可直接编辑保存的映射，脚本不绑定特定镜像。

当前[默认映射](../../web/app/features/files/processors/github-rule-source-mirror-preset.ts)
把 MetaCubeX、blackmatrix7 和 iab0x00 的已知 GitHub Raw 前缀改写为 jsDelivr；
分发语义见 [jsDelivr GitHub 文档](https://www.jsdelivr.com/documentation#id-github)。
旧 marker `sandrone:file-preset=github-rule-source-rewrite` 仍用于识别已有副本、
避免重复添加，不会自动改写其正文。

新建文件与新添加预设的名称使用当时的界面语言；已保存名称保持原样。
