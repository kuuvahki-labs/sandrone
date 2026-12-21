# 客户端路由、DNS 与 IP 兜底

本页是 Sandrone Web 新建 Mihomo、sing-box 和 Shadowrocket 文件时，规则模板、
DNS 路径与 IP 兜底行为。以下是可编辑的默认方案；改变 source、settings 或
processors 可以选择其他路由策略，已有文件不会自动回填这些默认值。

## 隐私边界

默认目标不是“任何解析器都看不到域名”，而是避免普通公网域名通过明文 DNS 或
不受控的系统 fallback 离开客户端：

- canonical 中国域名可以交给直连的中国加密 DNS；DNS 服务商仍会知道查询名，
  但本地网络只能看到加密 DNS 连接。这是为国内 CDN 和可用性保留的显式取舍。
- 已知境外域名和应用自带的已知 DoH/DoT 流量优先进入代理保护的路径。
- 未知域名在 Mihomo 中使用不绑定路由规则的境外加密 DNS，sing-box 使用经代理
  转发的境外加密 DNS；Shadowrocket 为执行中国 IP 兜底，可能先使用中国加密 DNS，
  具体限制见下文。
- LAN、私有域名可以使用本地/系统 resolver；Mihomo、sing-box 中 APNs 域名也使用系统
  resolver，以便取得可直接连接的真实地址。
- Shadowrocket 的 `*.apple.com`、`*.icloud.com = server:system` 是有意保留的
  iOS 兼容例外。系统 resolver 是否使用明文传输由当前网络决定；该例外不扩展成
  全局 system fallback。

这些默认保留了国内 CDN 与系统兼容例外。客户端、操作系统或应用绕过 TUN，
或使用规则集未识别的自定义 DNS 时，实际解析路径仍可能不同。

## 默认规则顺序

生成模板按下列层次匹配：

1. 目标端口 `853` 和 `category-doh` 进入主代理策略；
2. 广告和私有域名；
3. 服务域名按具体子服务优先、宽泛父服务在后的顺序匹配；
4. `cn` 域名和 `geolocation-!cn` 域名；
5. 解析边界；
6. 专用服务 IP、私有 IP；
7. 中国 IP 兜底；
8. 最终策略。

默认服务规则由对应策略组控制，Microsoft、Apple 组优先直连；具体子服务放在
宽泛父规则之前，例如 GitHub、Xbox 在 Microsoft 前，避免被父规则提前匹配。调整顺序或
增加前置例外会改变实际控制流。Shadowrocket 默认直接使用内建 `PROXY`；可按需
编辑分组，不要求另外创建主代理组。

规则集和默认组定义见 [Web 客户端驱动](../../web/app/features/files/drivers)。
客户端能力有以下差别：

- Mihomo 提供原生 `fallback`；sing-box 没有等价的有序 fallback outbound。
- Shadowrocket 的规则策略与分组成员值域不同；`REJECT-DROP` 可作规则策略，
  不能直接作为这里的固定组成员，广告组默认使用 `REJECT`、`DIRECT`。
- sing-box 默认广告策略使用 `block` outbound。
- Shadowrocket 默认使用已验证的 DOMAIN-SET/RULE-SET 来源；不能仅凭文件后缀
  就把其他客户端的域名列表当作可互换输入。

Mihomo 和 sing-box 分别使用 MetaCubeX 的 `cn-ip` MRS/SRS 规则集；
Shadowrocket 使用 `GEOIP,CN`。三者都是域名规则之后的**解析型兜底**：它们能
覆盖没有收录在域名规则集、但解析结果属于中国 IP 的主机。它们不能替代域名规则，
也受 IP 数据库更新及时性、CDN 地址和 anycast 归属准确性的限制。

## `no-resolve` 如何保证

`no-resolve` 只控制“评估 IP 类规则时是否为了当前域名额外发起解析”，不是 DNS
加密或防泄漏开关：

- Mihomo 的专用 `*-ip` 规则带 `no-resolve`，但 `cn-ip` 故意不带；
- Shadowrocket 的私有/专用 IP 规则可带 `no-resolve`，但最终
  `GEOIP,CN` 故意不带；
- sing-box 不使用这个字符串参数，而是在所有域名规则后插入
  `{ "action": "resolve" }`，再评估 IP 规则集。

因此，请求以域名进入时，专用 IP 规则不会抢先触发本地解析；只有到达最终中国 IP
兜底前才执行受控解析。请求本来就是 IP 地址时，`no-resolve` 不妨碍 IP 规则匹配。

## TUN 与 Fake-IP 能力边界

三种产物只对齐路由和 DNS 的结果语义，不强求客户端字段相同：

- Mihomo base 直接包含并开启完整 TUN 块；需要关闭时可修改 base、添加后置
  processor，或在目标客户端关闭。base 默认使用 fake-IP，并由基础 `fake-ip-filter` 和三个互斥的可选扩展控制
  哪些域名返回真实 IP。APNs 域名固定使用系统 resolver 返回真实 IP，Apple 公布的
  推送专用 IPv4/IPv6 网段绕过 TUN。
- sing-box base 默认由 `tun-in` 接管 IPv4 流量，不额外设置平台
  HTTP proxy；需要关闭时可修改 base 或添加后置 processor。mixed inbound 监听 IPv4
  wildcard 供 loopback/RFC1918 LAN 使用，首条路由规则拒绝其他来源。base 默认配置
  1.14 FakeIP server，普通 A 查询返回 IPv4 FakeIP，AAAA 返回空结果；本地、校时/NTP、
  STUN、iCloud、Xiaomi 和 APNs 等兼容域名走真实 resolver。APNs 使用系统 resolver，
  并将 Apple 公布的推送专用 IPv4/IPv6 网段排除在 TUN 自动路由之外；这避免锁屏后的
  长连接因 FakeIP、sniff 或代理重连而延迟恢复，同时不把整个 Apple `17.0.0.0/8`
  都排除，保留其他 Apple 服务的策略组控制。
- Shadowrocket 是否以 TUN 接管流量由 App 的代理类型或 `compatibility-mode` 决定；
  `tun-excluded-routes` 和 `hijack-dns` 只描述启用后的处理方式。其 TUN DNS 支持
  fake IP，也可用 `always-real-ip` 指定真实 IP 例外；当前 base 不默认扩大该列表，
  Apple/iCloud 的系统解析例外仍由 `[Host]` 承担。

## 各客户端 DNS 路径

### Mihomo

- bootstrap、节点域名和直连域名使用直连的阿里 IP DoH；不配置明文 bootstrap；
- `rule-set:cn` 使用同一组中国 DoH，`geosite:private` 与 APNs 是限定范围的 system 例外；
- `push.apple.com`、`akadns.net` 同时进入 `fake-ip-filter` 与 `nameserver-policy: system`，
  避免只跳过 sniff、却仍向设备返回 FakeIP；
- 默认 resolver 是不绑定路由规则的 Cloudflare/Google DoH；
- `category-doh` 与端口 `853` 先进入主代理策略；
- base TUN 开启 `strict-route` 并劫持 TCP/UDP 53，同时把 mDNS 目标
  `224.0.0.251/32`、`ff02::fb/128` 以及 Apple 公布的 APNs IPv4/IPv6 网段排除在
  TUN 自动路由之外。

这里的 `#DIRECT` 明确固定中国 DNS 请求自身的出站路径。默认境外 DoH URL 不携带
`#RULES`，base 也不启用 `respect-rules`；这避免与 `prefer-h3: true` 组成上游不建议的
组合，但不保证境外 DoH 连接本身经过代理。除上述私有域名与 APNs 的限定例外外，
查询内容仍由 HTTPS 加密，不会交给系统 resolver。`fake-ip-filter` 只决定返回真实 IP
还是 fake IP，不决定查询应交给哪个 resolver。fake-IP 的独立边界见
[Mihomo fake-IP 默认与边界](mihomo-fake-ip.md)。

### sing-box

- `dns-local` 通过 `preferred_by` 优先接管系统 hosts、邻居主机和原生 `.local` mDNS；
  单标签以及 `.lan`、`.localdomain`、`.localhost`、`.local`、`.home.arpa`、
  `.internal`、`.example`、`.invalid`、`.test` 作为稳定兜底；
- mixed inbound 收到上述域名时先用 `dns-local` 和 `ipv4_only` 显式解析，避免
  `default_domain_resolver` 把本地域名交给中国公网 DNS；
- `push.apple.com` 及其 `akadns.net` 别名在 FakeIP catch-all 前使用 `dns-local`
  返回真实地址，并在基础路由中固定直连；
- 校时/NTP/STUN、iCloud 和 Xiaomi 等稳定兼容例外交给真实 resolver；
- 其余 A/AAAA 查询交给 `dns-fakeip`，包含普通中国域名；
- FakeIP catch-all 未接管的 `cn` 查询交给直连的中国 HTTPS DNS，其余查询交给通过
  主代理 detour 的境外 HTTPS DNS；
- `default_domain_resolver` 使用中国加密 DNS，避免 detour 建立前依赖全局 system
  resolver；
- 远程规则集通过显式的 `rule-set-direct` HTTP client 直连下载，不依赖
  `route.final` 或尚未完成选优的 `urltest`；
- base 先检查 LAN 来源，执行 sniff 和本地域名解析，再按
  [sing-box 客户端示例](https://sing-box.sagernet.org/manual/proxy/client/) 的顺序执行
  `hijack-dns` 和 `ip_is_private` 直连。私网 IP 直连优先于 Clash 模式和后续模板规则，
  覆盖 `mixed-in`、FakeIP 还原后的私网目标及 `tun-in` 自身网段。自定义 base 时，
  若要保持这一行为，需在 base 中保留这两条规则。
- `tun-in.route_exclude_address` 排除 `10.0.0.0/8`、`192.168.0.0/16`、扣除
  `172.19.0.0/30` 后的 `172.16.0.0/12` 其余子网及 IPv6 ULA `fc00::/7`。这既保留
  `tun-in` 接口地址（`172.19.0.1`）和自动派生的 TUN DNS 劫持地址（`172.19.0.2`）
  进入 TUN，又让局域网与虚拟机 Host-only 通信及内核回程包（如入站 ICMP Echo Reply、
  TCP `SYN-ACK` 和单播 mDNS 响应）留在原网卡；`outbound: "direct"` 只对经过
  sing-box 发起的流量拨号，不转发主机内核回程包。非 `systemd-resolved` /
  NetworkExtension / `VpnService` 环境下若系统或应用直接向私网 IP 的 53 端口发明文
  DNS，对应请求也会随私网排除项绕过 TUN（包括 Linux `auto_redirect` 的前置排除集）；
  此类环境需将系统 DNS 指向 TUN/非私网地址，或在仅 Linux 配置中启用 `auto_redirect`
  并改由其内建的本地网段集合放行局域网。
- base TUN 启用 `strict_route`，base sniff/DNS 规则以逻辑规则劫持 protocol DNS 或目标
  端口 53；`224.0.0.251/32`、`ff02::fb/128` 则在进入该识别规则前绕开 TUN，
  让 mDNS 留在本地链路，同时保留对其他非标准端口明文 DNS 的协议识别。
- APNs 的 `17.249.0.0/16`、`17.252.0.0/16`、`17.57.144.0/22`、
  `17.188.128.0/18`、`17.188.20.0/23` 以及 Apple 公布的四个 IPv6 网段同样绕开
  TUN。若所在网络阻断 APNs 直连，应移除这些排除项，并为 APNs 域名单独选择代理。

base 不再维护不完整的 connectivity-check 域名摘录。Android captive portal 包排除、
Apple 网络检测等由相应图形客户端或平台集成负责；Mihomo 继续保留其原生
`geosite:connectivity-check`，这项差异不视为跨核心缺失。

真实解析例外都直接内联在 base 的 DNS rules，不依赖用户可删除的 structured
rule-set；默认 `private` inline rule-set 只包含域名，私网 IP 路由仍由
`ip_is_private` 或模板中的 `private-ip` 负责。可选 Fake-IP 兼容扩展也只接受域名
匹配，并把所选真实 resolver 规则插到所有 FakeIP 规则之前。

`strict_route` 是配置层的跨平台默认；sing-box for Android 的 VpnService 当前不实现
该选项，不能把桌面端的 fail-closed 行为直接视为 Android 保证。

需要双栈时，在基础配置中给 `tun-in.address` 加入 IPv6 前缀，设置 FakeIP 的
`inet6_range`，并将 `dns.strategy` 改为允许 IPv6 的策略，例如 `prefer_ipv4`；若所选
TUN IPv6 前缀位于 `fc00::/7`（如 `fdfe:dcba:9876::1/126`），需同步从
`route_exclude_address` 中移出或拆分 `fc00::/7`，避免覆盖派生的 IPv6 TUN DNS 地址。

sing-box 新版不依赖已弃用的 legacy GeoIP 数据库；中国 IP 兜底由远程 IP-CIDR
SRS 规则集完成。

### Shadowrocket

- 主 resolver 是中国 IP DoH；节点域名也使用这组 DoH；
- fallback 是带 `#proxy` 的 Cloudflare/Google IP DoH，不回退到 system；
- `hijack-dns = :53` 劫持任意目标的 53 端口；
- Apple/iCloud 的 Host system 覆盖和 localhost 映射继续保留。

Shadowrocket 当前配置语义不能像 sing-box 那样按 canonical rule-set 为每个普通
查询选择 resolver。已被境外域名规则命中的连接可由代理端解析；为了执行末尾的
`GEOIP,CN`，未命中域名规则的未知主机则可能先由中国 DoH 解析。fallback 只在
主查询失败或超时时接管。这是该客户端默认在国内解析成功率、iOS 兼容性和
resolver 最小暴露之间的折中，不应描述为严格的按域名双路 DNS。

## 上游语义依据

- Mihomo：[DNS](https://wiki.metacubex.one/en/config/dns/)、
  [规则](https://wiki.metacubex.one/en/config/rules/)与
  [TUN](https://wiki.metacubex.one/en/config/inbound/tun/)；
- sing-box：[DNS](https://sing-box.sagernet.org/configuration/dns/)、
  [规则动作](https://sing-box.sagernet.org/configuration/route/rule_action/)、
  [TUN](https://sing-box.sagernet.org/configuration/inbound/tun/)与
  [废弃项](https://sing-box.sagernet.org/deprecated/)；
- APNs：[Apple 网络要求](https://support.apple.com/102266)，以及 sing-box 中
  [透明代理故障记录](https://github.com/SagerNet/sing-box/issues/760)和
  [sniff 后重解析故障记录](https://github.com/SagerNet/sing-box/issues/1375)，以及
  Mihomo 中 [APNs 进入代理出口的记录](https://github.com/MetaCubeX/mihomo/issues/1993)；
- Shadowrocket：[LOWERTOP 配置与手册](https://github.com/LOWERTOP/Shadowrocket)；
- DoH 传输语义：[RFC 8484](https://www.rfc-editor.org/rfc/rfc8484)。

## 验证最终文件

使用这套默认路由目标时，检查最终渲染结果：

- 模板中的域名规则位于 IP 规则集之前，sing-box base 的 DNS 劫持优先于私网直连；
- 中国 IP 兜底位于境外域名规则之后，且没有 `no-resolve`；
- 没有明文公网 nameserver 或全局 system fallback；
- 应用 DoH/DoT 规则位于普通服务规则之前；
- base TUN 的 DNS hijack 与路由配置仍存在且顺序正确；
- Mihomo APNs 域名同时使用 system resolver 与真实 IP，APNs 地址位于 TUN 排除列表；
- sing-box 本地域名解析位于 FakeIP 与公网 resolver 之前，LAN 来源守卫位于 sniff
  和普通路由规则之前；
- sing-box APNs 域名位于 FakeIP 之前并固定直连，APNs 地址位于 TUN 排除列表；
- sing-box 默认 DNS、FakeIP 与 TUN 地址保持 IPv4-only。

自定义 source、手动删除模板 rule set、改变 processor 顺序或使用全局路由模式，
都可能改变上述结果。
