# JavaScript 脚本 API

Sandrone 的 `script` processor 在受限的 JavaScript 运行时中处理节点或完整文件。本页是脚本参数、输入 envelope、注入 API、返回值和失败边界的现行契约。processor 的阶段、声明顺序及其他内建 processor 见 [Processors](processors.md)。

## Processor 参数

`script` 同时注册在 `nodes` 和 `file` 阶段，因此 `stage` 必须显式填写：

```yaml
processors:
  - type: script
    stage: nodes
    params:
      - key: source
        enabled: true
        value:
          type: inline
          content: |
            function main(input, api) {
              input.nodes = input.nodes.filter((node) => node.type !== "http");
              return input;
            }
      - key: args
        enabled: true
        value:
          - {key: environment, value: production, enabled: true, comment: "运行环境"}
      - {key: timeout_ms, value: 1000, enabled: true}
```

`params` 使用[有序参数数组](processors.md#参数集合)。以下字段名对应启用项的 `key`，
字段类型对应其 `value`；未知的启用字段会得到 `processor_config_invalid`。

| 字段 | 类型 | 当前语义 |
| --- | --- | --- |
| `source` | object | 必填且只能指定一个脚本来源，见下一节 |
| `engine` | string | 省略时为 `js`；当前只接受 `js` |
| `args` | array | 脚本参数数组；过滤禁用项后合并为运行时对象 `input.args` |
| `timeout_ms` | integer | 大于 `0` 时覆盖执行超时；省略、`0` 或负数继承项目 `script_defaults.timeout_ms` |
| `id` | string | inline 脚本的诊断标识；省略时为 `<inline>` |
| `permissions` | object | 保留配置；当前不授予原生宿主能力 |

脚本 schema 可通过 `sandrone://schemas/script-api/v1` 与
`sandrone://schemas/processors/{stage}/script` 读取，目录见
[MCP 参考](mcp.md#resources-与-schema-templates)。

## 脚本来源

### `inline`

`content` 必须是非空脚本文本：

```yaml
source:
  type: inline
  content: |
    function main(input) {
      return input;
    }
```

### `file`

`name` 是 Sandrone 中已登记的文件资源名，不是宿主文件系统路径，也不能写成内部存储键（例如 `files/example.js`）：

```yaml
source:
  type: file
  name: normalize.js
```

加载器以 `render` 模式执行该文件资源，并把最终正文当作 JavaScript。也就是说，
typed 编译和该资源自身的 file-stage processors 都会生效；这些 processors 使用
各自配置的参数，当前 script processor 的参数和请求参数不会传入脚本文件渲染。
文件资源自身只能使用支持的 inline 或 remote FileSource；非法、绝对、越界或
写成内部 `files/` key 的资源名会被拒绝。

### `remote`

`remote.url` 必填。获取过程走 Sandrone 的受控远程 fetcher、运行时默认值和缓存边界，不向脚本暴露通用 HTTP 客户端：

```yaml
source:
  type: remote
  remote:
    url: https://example.com/scripts/normalize.js
    timeout_ms: 5000
    cache_ttl_seconds: 300
  sha256: 0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef
```

`sha256` 可选；出现时必须与抓取内容的 SHA-256 十六进制摘要一致，否则得到 `processor_config_invalid`。远程输入本身的字段与安全边界见 [FileSpec](file-spec.md)。

## 入口函数

脚本必须在顶层定义可调用的：

```js
function main(input, api) {
  return input;
}
```

- 脚本顶层代码先执行，然后调用 `main(input, api)`。
- `input` 是普通 JavaScript 对象，可以在本次调用内修改。
- `api` 是受控注入对象；同一对象也以全局变量 `api` 提供。
- `main` 是同步接口；返回的 Promise 不会被等待。
- 缺少可调用的 `main`、顶层求值失败或 `main` 抛出异常均为 `script_runtime`。

## 通用 envelope

两个阶段都接收版本为 `1` 的 envelope：

```js
{
  version: 1,
  stage: "nodes",          // "nodes" 或 "file"
  target: "...",           // 可能省略
  render_options: {},
  context: {},
  request: {},
  response: {},
  args: {},
  nodes: [],
  file: {},
  parts: [],
  warnings: []
}
```

JSON 中带 `omitempty` 的成员在无值时可能不存在。脚本应对 `args`、`nodes`、`file`、`parts` 和 `warnings` 做缺省保护，不应依赖空数组或空对象必然出现。

| 字段 | 语义 |
| --- | --- |
| `version` | envelope 版本，当前为 `1` |
| `stage` | 当前阶段：`nodes` 或 `file` |
| `target` | 当前目标格式或调用方给出的 target；已保存 Subscription 的 canonical nodes-stage 执行中为空 |
| `render_options` | 渲染选项对象；当前公开字段为可选 `format` |
| `context` | 节点阶段的输入名、依赖、来源与 metadata；文件阶段当前为空 |
| `request` | 请求信息：可选 `trace_id`、字符串 `args` 与字符串 `meta` |
| `response` | 响应信息：可选 `headers` 与 `status`；当前处理入口通常为空 |
| `args` | 合并后的脚本参数，规则见下文 |
| `warnings` | processor 级 warning 数组 |

### `nodes` 阶段

`input.nodes` 是当前 processor 链传入的节点数组。节点字段使用 Sandrone `NodeIR` 的 JSON 名称，包括：

- 展示与端点：`name`、`type`、`server`、`port`；
- 认证与协议：`username`、`password`、`uuid`、`cipher`、`alter_id`、`flow`、`encryption`、`token`；
- 网络与扩展选项：`network`、`packet_encoding`、`plugin`、`plugin_options`、`headers`、`path`、`tls`、`dialer`、`transport`、`multiplex`、`udp_over_tcp`；
- 协议专属对象：`shadowsocksr`、`snell`、`anytls`、`hysteria`、`tuic`、`mieru`、`wireguard`；
- 诊断与来源：`tags`、`meta`、`raw`、`lossy`、`warnings`、`source_format`；
- `ext`：脚本自定义扩展字段。

返回转换时，每个节点都必须保留非空 `name` 和 `type`。`ext` 的每个键会存入节点的 `raw["script.ext."+key]`，并产生一个 `script_ext_field` warning；任意值无法 JSON 编码时转换失败。

节点完成规范化和校验后会获得不属于上述 JSON 字段的 `RuntimeID`。
原地修改节点、筛选数组、排序以及用 `{...node}` 展开已有节点都会保留它；
它不会出现在 `Object.keys(node)`、`JSON.stringify(node)`、NodeIR JSON 或节点详情中。
如果脚本只从上述公开字段手工构造一个新对象，preview 会把它视为新节点，同时把
未返回的原节点视为已删除，不会再按连接字段猜测两者是同一个节点。

### `file` 阶段

`input.file` 是当前完整文件：

```js
{
  name: "config.yaml",
  kind: "mihomo",
  media_type: "application/yaml",
  encoding: "utf-8",
  content: "...",
  meta: {},
  warnings: []
}
```

`content` 始终以字符串交给脚本，返回后转回字节。返回的 `name`、`kind` 和 `content` 会覆盖当前文件；非空 `media_type`、非空 `encoding`、非 `null` 的 `meta` 与 `warnings` 才覆盖原值。

## `input.args` 合并

`params` 中 `key: args` 的 `value` 是参数数组。先从其中启用的项生成键值对象，
再由请求携带的 `request.args` 按同名键覆盖。请求参数在 HTTP/CLI/内部调用边界上是字符串；
processor 级值可以是任意可 JSON 编码值。禁用项的备注和值保留在定义中，不进入基值；
显式请求仍可提供同名参数。运行时 `input.args` 和子调用的 `options.args` 继续使用对象。

通过 `source.type: file` 引用 `kind: script` 的文件时，先读取该文件的 `args` 默认参数，
再应用当前处理器中启用的 `args`，最后应用请求参数：**脚本默认参数 < 客户端参数 < 请求参数**。
禁用的客户端项继承默认值；同名数组或对象整体替换，不递归拼接。默认参数保留 JSON 类型、
备注和禁用状态，引用方只保存自己的参数。默认参数或已保存的脚本正文变化会使相关订阅快照失效；
远程正文仍遵守抓取与快照缓存的有效期。

默认参数只供执行该 JS 的处理器使用，不进入脚本文件自身用于生成正文的 file-stage 处理链。
读取、预览或分享脚本文件仍返回 JS 正文，不执行其中的 `main`，也不向正文注入参数代码。
Web 在原文件编辑页的“脚本”类型下编辑“默认参数”；处理链的“文件”候选按脚本类型筛选，
已保存的旧文件引用继续保留。直接内联或远程来源没有文件级默认参数。

如果没有任何生效参数，`input.args` 可能不存在：

```js
const prefix = (input.args && input.args.prefix) || "";
```

`api.subscription.produce` 与 `api.file.content` 的 `options.args` 只接受字符串
键值，并作为子调用的完整参数集。省略 `options.args` 表示子调用无参数；父文件
请求参数和当前脚本 `input.args` 都不会隐式继承。

## 注入 API

### 纯计算与诊断

| API | 返回与行为 |
| --- | --- |
| `api.log(...values)` | 接收并格式化本次运行的诊断文本，返回 `undefined`；当前输出与 report 不公开这些日志 |
| `api.warn(warning)` | 追加 warning，返回 `undefined`；缺少 `code` 时补为 `script_warning` |
| `api.yaml.parse(text)` | 将 YAML 解码为普通 JS 值；无参数返回 `undefined` |
| `api.yaml.stringify(value)` | 返回 YAML 字符串；无参数返回空字符串 |
| `api.json.parse(text)` | 返回普通 JS 值；无参数返回 `undefined` |
| `api.json.stringify(value)` | 返回紧凑 JSON 字符串；无参数返回空字符串 |
| `api.ini.parse(text)` | 返回保留顺序与重复 section 的 INI 文档；无参数返回 `undefined` |
| `api.ini.stringify(document)` | 严格校验并返回 INI 字符串；无参数返回空字符串 |
| `api.ini.override(base, patch)` | 按 `ini_override` 的 section 规则覆盖正文；两个参数都必需 |
| `api.base64.encode(text)` | 返回标准、有 padding 的 Base64；无参数返回空字符串 |
| `api.base64.decode(text)` | 解码标准 Base64 并返回字符串；无参数返回空字符串 |
| `api.hash.sha256(text)` | 返回小写十六进制 SHA-256；无参数返回空字符串 |

`api.warn` 接受 warning 的当前字段：`code`、`message`、`node`、`node_index`、`node_context`、`field`、`source`、`target`。无法转换为该结构的值不会产生 warning。

### INI 文档模型

`api.ini.parse` 不会把 INI 折叠为 section/key object。返回值保留 physical
section 的顺序、重复 section、注释、空行和 Shadowrocket 的非 assignment
记录：

```js
{
  bom: false,
  newline: "\n",
  trailing_newline: true,
  preamble: ["# generated"],
  sections: [
    {name: "General", lines: ["dns-server = 1.1.1.1"]},
    {name: "Rule", lines: ["FINAL,Proxy"]}
  ]
}
```

`newline` 只能是 `"\n"` 或 `"\r\n"`；`preamble`、`sections` 和每个
section 的 `lines` 都必须是数组。section 名必须是已去除首尾空白的非空名称，
且不能包含方括号或换行。单行不能包含 CR/LF，也不能伪装成新的 section
header；未知字段同样会使 `api.ini.stringify` 失败。输出统一使用 `newline`
并规范化为 `[name]` header，因此混合换行和原 header 外观不会逐字节保留。

`api.ini.override(base, patch)` 直接使用 file-stage
`merge(mode: ini_override)` 的同一套覆盖实现，包括 section 合并、前插、追加、
替换和删除语义；具体 patch 写法见 [Processors](processors.md#merge)。

### `api.probe(nodes, options?)`

仅在 `nodes` 阶段提供。`nodes` 必须是原始 `input.nodes` 的逐项精确子集；不能借此探测脚本新建或已改写的任意目标。允许重复项的数量也不能超过输入。

`options` 可含：

```js
{
  layer: "protocol",
  method: "tcp_connect",
  core: "",
  url: "",
  ntp_server: "",
  expected_status: "",
  timeout_ms: 1000,
  attempts: 1,
  concurrency: 4,
  cache_ttl_seconds: 60,
  meta: { source: "script" }
}
```

返回对象含 `results` 与 `report`，形状与普通 probe 结果一致。probe report 中的 warnings 会追加到脚本输出 warning。调用服从脚本总超时；不可用、参数非法、后端错误或返回空结果会令脚本失败。
脚本处于已保存 Subscription 的执行作用域时，`cache_ttl_seconds` 使用该资源的
持久 probe cache；临时脚本管线不会读写持久缓存。

### `api.http.request(nodes, options)`

仅在 `nodes` 阶段提供，节点约束与 `api.probe` 相同：传入原始输入的逐项精确子集，
包括重复次数限制；应先请求，再改名或写 metadata。它没有直连网络入口。

```js
const results = api.http.request(input.nodes, {
  url: "https://www.cloudflare.com/cdn-cgi/trace",
  method: "GET",                 // GET 或 HEAD，默认 GET
  core: "sing-box",              // sing-box 或 mihomo，默认 sing-box
  headers: { Accept: "text/plain" },
  timeout_ms: 5000,               // 单节点初始化和请求超时，不含排队
  concurrency: 4,
  max_response_bytes: 65536       // 正文上限
});
```

必须提供 HTTP(S) `url`，不接受 userinfo、fragment 或覆盖 Host 的请求头。数值省略或为
0 时使用上述默认值，负值、非法请求头和未知 options 字段报错。返回数组与本次传入的
子集等长且顺序相同；`index` 是该子集内从 0 开始的位置，与原始输入数组索引不一定相同。
每项含 `index`、`status_code`（收到响应时）、`headers`（值为字符串数组）、`body`、
`duration_ms` 和失败时的 `error`。正文和响应头作为 UTF-8 文本返回，无效字节用替换字符表示。
`duration_ms` 包含节点初始化和请求，不含等待并发槽的时间。
非 2xx 状态仍返回响应，由脚本决定是否可接受。

请求经对应节点，不使用环境代理、不在失败时直连回退、不跟随重定向，不持久缓存。
所选核心必须编译进当前二进制：sing-box 使用 `probe_singbox`，Mihomo 使用 `probe_mihomo`，
也可同时启用。核心未编译时返回 `probe_backend_unavailable`，不会切换到另一核心；
省略 `core` 始终选择 sing-box。
正文超限时返回错误及空正文，响应头最多 64 KiB；单节点构造、启动或请求失败
保留在该项的 `error` 中，不取消其他节点。非法参数、核心缺失或整体 payload 无效
使整个调用失败。调用服从 script 总超时及调用方取消；
总超时或取消使整个调用失败，不返回尚未完成的部分数组。同名节点使用独立临时标识，
不会改变输入节点名称。

出口查询示例 [exit-info.js](../../examples/scripts/exit-info.js) 对每个节点只做一次 GET，
校验响应、IP、国家代码和耗时，写入 `meta["exit.valid"]`（字符串 `"true"` 或 `"false"`）。
成功时记录 `exit.ip`、`exit.country`、`exit.duration_ms`；失败时清除这些旧观测值并发出
warning。它保留全部节点、原名称和原顺序，不负责过滤、命名、排序或截断。
耗时沿用 HTTP API 的 `duration_ms`，包含初始化和请求，不含并发排队时间；
metadata 按 NodeIR 契约保存为毫秒数字字符串。结果只代表本次请求观测。

过滤、命名和数量限制等调用方策略可放在后续 inline script 处理器中，读取已有
metadata 完成，无需重复请求。查询脚本的内容填入 script 处理器的
`source: { type: "inline", content: "…" }`，与其它处理器合成 `pipeline.json`。
受控 `source.type=file` 不表示任意本地路径。

```sh
sandrone convert --input-urls urls.txt --processors pipeline.json --to json-nodes --output nodes.json
```

出口查询处理器应按节点数及并发设置足够的 script 总时限，如 `timeout_ms: 3600000`；
出口查询的 `args.url` 可替换为返回同样 trace 格式的
服务，`args.core` 可选择核心，`args.timeout_ms` 与 `args.concurrency` 可调整单节点时限与并发。

### `api.subscription.produce(name, options?)`

解析已登记订阅。`options` 可含 `target` 与字符串 `args`；`args` 是该子调用的
完整参数集，不继承父调用：

- 没有 `target` 时返回 `{kind: "nodes", nodes, report}`；
- 有 `target` 时用对应 renderer 返回 `{kind: "content", target, content, report}`；
- `target` 只选择返回内容的 renderer，不改变被调用 Subscription 的 canonical nodes-stage 结果；
- 返回对象的 `report` 描述该订阅的依赖、来源和 warning；调用发生在另一订阅或文件执行中时，直接订阅及其传递依赖会记入外层结果。

声明式和脚本动态订阅调用共享递归检测与请求内 memo。空名称、未知订阅、递归解析
失败或未知 target 会令脚本失败。

### `api.file.content(name, options?)`

读取另一个已登记文件的最终处理结果，返回内容字符串。`options.args` 是传给
该文件的完整字符串参数集，省略时不会继承父调用参数。该 API 只在文件渲染
上下文中可用，并记录动态文件依赖；依赖环得到 `file_dependency_cycle`。

## 返回值与转换

- 返回值必须是可解码为 envelope 的 JSON 对象，不能直接返回裸节点数组或裸 file 对象。通常应修改并返回整个 `input`；若返回部分对象，省略字段先变为零值，再由当前阶段选取其输出。
- 返回 `undefined`、`null` 或没有显式 `return` 时，保留调用前的 envelope；对 `input` 的普通修改不会回写，但 `api.warn` 产生的 warning 仍会追加。
- 返回值必须可 JSON 编码且能解码为 envelope；函数、循环引用或类型不兼容会得到 `script_runtime`。
- `nodes` 阶段只采用返回 envelope 的 `nodes` 与 `warnings`。
- `file` 阶段只采用返回 envelope 的 `file` 与 `warnings`；对其他顶层字段或 `parts` 的修改不构成输出。

## 超时、隔离与敏感信息

每次执行有一个总超时。未配置 processor 级正数 `timeout_ms` 时继承项目
`script_defaults.timeout_ms`，该项目默认值为 2000 ms。它覆盖顶层求值、`main`、`api.probe`、`api.http.request`
及执行期间的受控资源调用；超时返回 `script_timeout`。脚本 source 的加载和
编译发生在该执行时限之前，remote source 使用自己的抓取超时。调用方 context
取消也会中断执行，但不伪装成脚本自身超时。

运行时是 Go 内嵌 ECMAScript 引擎，不是 Node.js，也不是通用代码执行环境。
脚本没有 `require`、Node.js 模块、任意文件系统、子进程、环境变量或通用网络
API。即使填写保留的 `permissions` object，也不会出现这些能力。远程脚本抓取、
订阅生成、文件读取、节点探测及经输入节点的 HTTP 请求只能通过 Sandrone 的受控边界进行。

envelope 含节点凭据与请求信息；脚本日志和 warning 不会自动脱敏。
错误码、warning/report 和对外分享前的检查见[错误与诊断](errors.md#敏感诊断边界)。
