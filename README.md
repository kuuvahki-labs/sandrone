<div align="center">
  <img src="docs/sandrone.png" width="168" alt="Sandrone logo">
  <h1>Sandrone</h1>
  <p>A self-hosted proxy configuration workbench — from subscription sources to client-ready configs.</p>
  <p>
    <a href="https://github.com/kuuvahki-labs/sandrone/actions/workflows/ci.yml"><img src="https://github.com/kuuvahki-labs/sandrone/actions/workflows/ci.yml/badge.svg" alt="CI status"></a>
    <a href="https://github.com/kuuvahki-labs/sandrone/releases"><img src="https://img.shields.io/github/v/release/kuuvahki-labs/sandrone?display_name=tag&sort=semver" alt="GitHub release"></a>
    <a href="LICENSE"><img src="https://img.shields.io/github/license/kuuvahki-labs/sandrone" alt="AGPL-3.0-or-later license"></a>
    <a href="Dockerfile"><img src="https://img.shields.io/badge/container-amd64%20%7C%20arm64-2496ED?logo=docker&logoColor=white" alt="Multi-architecture container image"></a>
  </p>
</div>

Sandrone 是可自托管的订阅与客户端配置工作台。用网页组合远程订阅、本地节点和已有
订阅，保存筛选、去重或探测等处理步骤，再从模板生成配置。可以编辑代理组、规则集、
分流规则和基础配置，预览节点变化和兼容性提醒后下载或分享结果。

Mihomo 和 sing-box 支持把节点编入完整配置，Shadowrocket 的配置与节点订阅分别交付。
输入、输出和格式限制见[格式与能力参考](docs/reference/capabilities.md)，节点和文件
的处理步骤见 [Processors 参考](docs/reference/processors.md)。

[![模板选择与代理组编辑](docs/screenshots/config-editor.png)](docs/screenshots/config-editor.png)

## 本地启动

需要 Docker 与 Docker Compose：

```sh
git clone https://github.com/kuuvahki-labs/sandrone.git
cd sandrone
docker compose run --rm --pull always --publish 127.0.0.1:1137:1137 sandrone serve
```

打开 <http://127.0.0.1:1137>。Compose 默认使用仅供本地试用的 bearer token
`sandrone`，数据保存在 `sandrone-data` volume。对外提供服务前必须设置新的
`SANDRONE_TOKEN`。

用以下命令查看正在运行的版本：

```sh
curl http://127.0.0.1:1137/version
```

首次使用可从 [Web UI 教程](docs/tutorials/first-web-ui.md)生成 Mihomo 配置，或通过
[CLI 教程](docs/tutorials/first-conversion.md)转换节点。

## 界面示例

[![组合订阅与节点处理链](docs/screenshots/subscription-processors.png)](docs/screenshots/subscription-processors.png)

[![分流规则的匹配条件与目标策略编辑](docs/screenshots/routing-rules.png)](docs/screenshots/routing-rules.png)

[查看规则集与分流配置](docs/screenshots/config-editor-lower.png)。

## 部署与集成

单机部署无需数据库，资源可[备份与恢复](docs/reference/http-api/settings.md#备份与恢复)。

| 场景 | 入口 |
| --- | --- |
| 本机或服务器自托管 | [Docker Compose](docker-compose.yaml) |
| OpenWrt、NAS 或独立主机 | [GitHub Releases](https://github.com/kuuvahki-labs/sandrone/releases) 中的多架构单文件包 |
| Vercel + 私有对象存储 | [部署到 Vercel 与 Cloudflare R2](docs/how-to/deploy-vercel-r2.md) |
| Shell 与自动化任务 | [CLI 参考](docs/reference/cli.md) |
| 应用或前端集成 | [HTTP API 参考](docs/reference/http-api/README.md) |
| AI Agent | [MCP 参考](docs/reference/mcp.md)与 [`skills/sandrone`](skills/sandrone) |
| Go 程序内嵌 | [`pkg/sandrone`](pkg/sandrone) |

[文档索引](docs/README.md) · [贡献指南](CONTRIBUTING.md) · [安全策略](SECURITY.md)

Sandrone 采用 [AGPL-3.0-or-later](LICENSE) 许可证。

<details>
<summary>致谢</summary>

Sandrone 的格式与客户端生态建立在这些项目和协议实现之上：

- [MetaCubeX/mihomo](https://github.com/MetaCubeX/mihomo)
- [SagerNet/sing-box](https://github.com/SagerNet/sing-box)
- [LOWERTOP/Shadowrocket](https://github.com/LOWERTOP/Shadowrocket)
- [blackmatrix7/ios_rule_script](https://github.com/blackmatrix7/ios_rule_script)
- [tindy2013/subconverter](https://github.com/tindy2013/subconverter)
- [sub-store-org/Sub-Store](https://github.com/sub-store-org/Sub-Store)
- [shadowsocks/shadowsocks-org](https://github.com/shadowsocks/shadowsocks-org)
- [v2fly/v2fly-github-io](https://github.com/v2fly/v2fly-github-io)
- [XTLS/Xray-core](https://github.com/XTLS/Xray-core)
- [trojan-gfw/trojan](https://github.com/trojan-gfw/trojan)
- [apernet/hysteria](https://github.com/apernet/hysteria)
- [tuic-protocol/tuic](https://github.com/tuic-protocol/tuic)
- [WireGuard/wireguard-go](https://github.com/WireGuard/wireguard-go)

</details>
