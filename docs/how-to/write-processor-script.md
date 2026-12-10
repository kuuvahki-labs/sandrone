# 编写 processor 脚本

本页用两个可执行闭环演示 nodes-stage 与 file-stage 脚本。先完成[第一次使用 Web UI](../tutorials/first-web-ui.md)，保留其中的 `demo-all` 订阅和 Compose 服务，并设置：

```sh
export SANDRONE_API="http://127.0.0.1:1137"
export SANDRONE_TOKEN="sandrone"
```

完整 envelope、API 与 sandbox 契约见[脚本 API 参考](../reference/scripting-api.md)。
多端文件脚本示例见[按域名后缀使用自定义直连 DoH](domain-suffix-doh.md)。

## Nodes-stage：给节点名加前缀

先把脚本保存为 `kind=script` 的受控文件资源：

```sh
curl -sS -X POST "$SANDRONE_API/v1/files" \
  -H "Authorization: Bearer $SANDRONE_TOKEN" \
  -H "Content-Type: application/json" \
  --data '{
    "name": "rename.js",
    "kind": "script",
    "source": {
      "type": "inline",
      "content": "function main(input, api) {\n  var prefix = input.args && input.args.prefix || \"\"\n  input.nodes = input.nodes.map(function (node) {\n    node.name = prefix + node.name\n    return node\n  })\n  return input\n}\n"
    }
  }'
```

预期返回 `{"ok":true}`。再创建一个 collection，在其处理链中引用脚本并传入 `prefix`：

```sh
curl -sS -X POST "$SANDRONE_API/v1/subscriptions" \
  -H "Authorization: Bearer $SANDRONE_TOKEN" \
  -H "Content-Type: application/json" \
  --data '{
    "name": "script-demo",
    "type": "collection",
    "inputs": [{
      "name": "base",
      "type": "subscription",
      "ref": {"kind": "subscription", "name": "demo-all"},
      "required": true
    }],
    "processors": [{
      "type": "script",
      "stage": "nodes",
      "params": [
        {
          "key": "source",
          "value": {
            "type": "file",
            "name": "rename.js"
          },
          "enabled": true
        },
        {
          "key": "args",
          "value": [
            {
              "key": "prefix",
              "value": "script-",
              "enabled": true
            }
          ],
          "enabled": true
        }
      ]
    }]
  }'
```

预览：

```sh
curl -sS -X POST \
  "$SANDRONE_API/v1/subscriptions/script-demo/preview" \
  -H "Authorization: Bearer $SANDRONE_TOKEN" \
  -H "Content-Type: application/json" \
  --data '{}'
```

响应中 `nodes[].after` 的节点名应以 `script-` 开头。只需标准重命名、过滤或排序时，优先使用内建 processor。

## 复用仓库脚本

编写多客户端 file-stage 脚本时，可复制
[`multi-client-file.js`](../../examples/script-templates/multi-client-file.js)。模板把输入校验、
参数解析、客户端选择和成功后的正文写回固定在 `main` 中；每个成品脚本仍是自包含单文件，
不依赖 `require`、`import` 或构建步骤。

| 示例 | 适用场景 |
| --- | --- |
| [`normalize-nodes.js`](../../examples/scripts/normalize-nodes.js) | 过滤信息节点、去重和规范化名称；会删除不满足配置的节点，使用前预览结果。 |
| [`reindex-normalized-nodes.js`](../../examples/scripts/reindex-normalized-nodes.js) | 在最终顺序确定后重编规范化名称的序号，不排序或增删节点。`template`、`separator` 需与名称规范化配置一致。 |
| [`subscription-filter-group.js`](../../examples/scripts/subscription-filter-group.js) | 为 Mihomo、sing-box 或 Shadowrocket 增加由 `filter` 参数筛选的订阅分组。默认启用，文件 URL 加 `?arg.filter_group=0` 跳过，`?arg.filter_group=1` 启用。 |
| [`custom-routing.js`](../../examples/scripts/custom-routing.js) | 从 `rules` 及可选 `routes` 参数生成三端路由规则。 |
| [`custom-hosts.js`](../../examples/scripts/custom-hosts.js) | 从 `hosts` 参数写入三端精确主机名映射。 |
| [`real-ip-domains.js`](../../examples/scripts/real-ip-domains.js) | 从 `domain` / `domain_suffix` 参数为三端添加 FakeIP 例外。 |
| [`domain-suffix-doh.js`](../../examples/scripts/domain-suffix-doh.js) | 为三端指定域名后缀的 DoH；另见[使用说明](domain-suffix-doh.md)。 |
| [`chain-proxy.js`](../../examples/scripts/chain-proxy.js) | 为 Mihomo 或 sing-box 配置链式代理和对应选择组。默认启用，文件 URL 加 `?arg.chain_proxy=0` 跳过，`?arg.chain_proxy=1` 启用。 |
| [`tailscale-native.js`](../../examples/scripts/tailscale-native.js) | 在文件或分享 URL 加 `?arg.tailscale=1`，按请求启用 Mihomo 或 sing-box 原生 Tailscale。[子网与认证配置](../reference/community-config-presets.md#tailscale-模式与安全边界) |
| [`home-network.js`](../../examples/scripts/home-network.js) | 为 Mihomo、sing-box 与 Shadowrocket 配置家庭 DNS 与局域网直连，放在原生 Tailscale 处理器之后：sing-box 按 Wi-Fi SSID 或网卡网段动态切换；Shadowrocket 按 `[Host]` 的 `ssid:` 切家庭 DNS（启用原生 `TAILSCALE` 规则时须填 `wifi_ssids`）；Mihomo 为静态家庭模式，不能与 `tailscale=1` 同时开启（检测到原生 Tailscale 代理时报错）。`home_network` 默认关闭，在文件或分享参数/URL 加 `?arg.home_network=1` 启用（`?arg.home_network=0` 关闭）；必填 `home_cidrs`、`dns_server`，可选 `wifi_ssids`、`rule_sets`，详情见脚本头部。 |

参数、模板变量和默认值由脚本头部维护。在仓库根目录用 `jq` 登记脚本，例如：

```sh
jq -Rs '{
  name: "normalize-nodes.js",
  kind: "script",
  source: {type: "inline", content: .}
}' examples/scripts/normalize-nodes.js |
curl -fsS -X POST "$SANDRONE_API/v1/files" \
  -H "Authorization: Bearer $SANDRONE_TOKEN" \
  -H "Content-Type: application/json" \
  --data-binary @-
```

然后在订阅处理链引用它；按需修改 `args`：

```json
{
  "type": "script",
  "stage": "nodes",
  "params": [
    {
      "key": "source",
      "value": {
        "type": "file",
        "name": "normalize-nodes.js"
      },
      "enabled": true
    },
    {
      "key": "args",
      "value": [
        {
          "key": "protocol_mode",
          "value": "main",
          "enabled": true
        }
      ],
      "enabled": true
    }
  ]
}
```

重编号脚本使用同样的登记和引用方法，放在会改变节点顺序的处理器之后。

文件资源如何生成脚本正文见[脚本来源](../reference/scripting-api.md#file)。

## File-stage：补充 YAML 字段

保存一个读取当前文件、修改 `mixed-port` 再序列化的脚本：

```sh
curl -sS -X POST "$SANDRONE_API/v1/files" \
  -H "Authorization: Bearer $SANDRONE_TOKEN" \
  -H "Content-Type: application/json" \
  --data '{
    "name": "patch-yaml.js",
    "kind": "script",
    "source": {
      "type": "inline",
      "content": "function main(input, api) {\n  var document = api.yaml.parse(input.file.content)\n  document[\"mixed-port\"] = Number(input.args && input.args.port || 7890)\n  input.file.content = api.yaml.stringify(document)\n  return input\n}\n"
    }
  }'
```

创建 typed file，并在编译后的 file-stage 引用脚本：

```sh
curl -sS -X POST "$SANDRONE_API/v1/files" \
  -H "Authorization: Bearer $SANDRONE_TOKEN" \
  -H "Content-Type: application/json" \
  --data '{
    "name": "script-demo.yaml",
    "kind": "mihomo",
    "source": {},
    "config": {
      "subscriptions": ["script-demo"],
      "settings": {
        "groups": [{
          "name": "Proxy",
          "type": "select",
          "proxies": ["$nodes", "DIRECT"]
        }],
        "rule_sets": [],
        "rules": ["MATCH,Proxy"]
      }
    },
    "processors": [{
      "type": "script",
      "stage": "file",
      "params": [
        {
          "key": "source",
          "value": {
            "type": "file",
            "name": "patch-yaml.js"
          },
          "enabled": true
        },
        {
          "key": "args",
          "value": [
            {
              "key": "port",
              "value": 7891,
              "enabled": true
            }
          ],
          "enabled": true
        }
      ]
    }]
  }'
```

渲染并检查参数已经生效：

```sh
curl -fsS \
  -H "Authorization: Bearer $SANDRONE_TOKEN" \
  "$SANDRONE_API/v1/files/script-demo.yaml" |
  grep '^mixed-port: 7891$'
```

仅做 YAML、JSON 或 INI 的确定性结构合并时，优先使用 file-stage `merge`；脚本用于条件或计算逻辑。

## 默认参数与客户端覆盖

沿用“文件”页的新建文件入口，名称以 `.js` 结尾时会自动选择“脚本”类型；手动改过类型后以手选为准。
填写内容来源和默认参数，客户端仍在原脚本处理器中选择文件引用，并按需填写自己的参数。

接续上一节，为 `patch-yaml.js` 设置默认端口：

```sh
curl -fsS -H "Authorization: Bearer $SANDRONE_TOKEN" \
  "$SANDRONE_API/v1/files/patch-yaml.js?mode=spec" |
jq '.args = [{key:"port",value:7890,enabled:true}]' |
curl -fsS -X POST "$SANDRONE_API/v1/files" \
  -H "Authorization: Bearer $SANDRONE_TOKEN" \
  -H "Content-Type: application/json" --data-binary @-
```

原客户端的 `port=7891` 仍覆盖默认端口；不提供本地 `port` 的客户端使用 `7890`：

```sh
curl -fsS -H "Authorization: Bearer $SANDRONE_TOKEN" \
  "$SANDRONE_API/v1/files/script-demo.yaml" | grep '^mixed-port: 7891$'
```

默认参数、客户端参数和请求参数都进入原有 `input.args`，脚本中已有的参数过滤逻辑继续适用。
修改脚本默认值不改写客户端定义，完整优先级见[脚本 API](../reference/scripting-api.md#inputargs-合并)。

## 查看 warning

脚本可通过 `api.warn({code, message, node, field})` 报告可恢复问题。例如：

```javascript
if (!input.nodes || input.nodes.length === 0) {
  api.warn({code: "empty_nodes", message: "no nodes available"})
}
```

warning 会出现在 subscription preview，或文件渲染的 JSON 包装响应中：

```sh
curl -sS \
  -H "Authorization: Bearer $SANDRONE_TOKEN" \
  "$SANDRONE_API/v1/files/script-demo.yaml?response=json"
```

warning 不等于静默失败；processor 无法继续时，service 返回结构化错误。

## 失败排查

按以下顺序检查：

1. processor 的 `stage` 是否与脚本输入一致；
2. 按来源检查内联正文、已登记的文件资源名，或远程 URL 与可选摘要；
3. `main(input, api)` 是否返回完整 envelope 或 `undefined`；
4. 保存的 `args` 是否是参数数组、启用项的值类型是否符合脚本预期；运行时 `input.args` 则是键值对象；
5. file-stage 脚本是否使用与目标内容一致的解析器；
6. preview、JSON 包装响应或 report 是否指出 processor 和错误码。

脚本运行在受控 sandbox 中。不要使用 `require`、Node.js 模块、任意文件系统、子进程、环境变量或通用网络访问；这些能力不会被注入。
