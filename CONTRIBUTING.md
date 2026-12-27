# 贡献指南

参与讨论和提交变更即表示你同意遵守[行为准则](CODE_OF_CONDUCT.md)。

## 准备开发环境

在仓库根目录运行 Go 与 Make 命令。Go 版本见 [go.mod](go.mod)，`golangci-lint` 版本见
[CI](.github/workflows/ci.yml)。Makefile 兼容 macOS 自带 GNU Make 3.81 与 GNU Make 4.x。
Web 环境和依赖安装见 [Web README](web/README.md#环境与安装)（Corepack 按 `web/package.json`
解析 `pnpm` 版本，直接执行 `pnpm` 时需先进入 `web/` 目录，或在根目录使用 `make *-webui` targets），
验证容器运行路径需要 Docker 与 Docker Compose。

运行 `make help` 可以查看维护的 Make targets。`make build` 和 `make build-bin` 会按锁定
版本生成规则集目录快照；默认质量门 `make check` 使用已有源码完成检查，不依赖该下载
步骤。发布构建的 `VERSION`、`REVISION` 和容器 metadata 契约见
[构建身份](docs/reference/build-info.md)。

## 贡献流程

1. 检查工作树和邻近代码、测试，保留无关改动。按[架构总览](docs/architecture/overview.md)
   确认职责，按[文档索引](docs/README.md)查相关契约。
2. 实现变更，在最接近契约的位置测试数据丢失、竞态、安全、对外格式和业务规则等回归风险。
   用可观察结果验证契约。纯文案、样式和机械整理使用现有检查。
3. 按风险选择验证，更新拥有变化事实的文档。删除或重命名时用 `rg` 查找旧标识，
   清理失效说明和测试，保留仍有效的兼容说明和回归覆盖。

## 任务完成标准

| 任务 | 完成条件 |
| --- | --- |
| 只读审查或方案 | 给出有位置与证据的问题、影响及调整方案；用户要求确认后修改时，在此等待。 |
| 实现或修复 | 完成已授权结果、匹配风险的验证、必要文档与本任务清理；交付实际结果及残余限制。 |
| 本地提交 | 通过下文的提交检查，确认 commit 和剩余工作树状态。 |
| PR、发布或部署 | 仅在任务包含该动作时执行，满足相应检查和授权边界，并确认动作结果。 |

验证受阻时记录具体命令、环境缺口和替代检查。

## 选择验证范围

所有修改交付前检查 `git diff --check`，其余按风险选择；下列覆盖可组合。

| 改动 | 本地交付验证 |
| --- | --- |
| 纯文档、规则说明、Skill 指令 | 检查相关链接/锚点、命令与规则一致性、示例脱敏；Skill 另做结构校验。不要求 Go/Web 全量检查。 |
| Go 实现 | 相关包或行为窄测后运行 `make check`，包含 Go lint。 |
| Web 局部逻辑或组件 | 相关 Vitest（行为变化时）、`make typecheck-webui` 与 `make lint-webui`（或在 `web/` 下运行 `pnpm typecheck`、`pnpm lint`）；纯文案/样式无需新增单元测试。 |
| Web 共享模型、状态、驱动或依赖 | 运行 `make check-webui`（并行执行 typecheck、lint 与 `test:run`）；涉及构建或依赖时加 `(cd web && pnpm build)`。 |
| Web 路由、浏览器集成或响应式布局 | 在相关静态检查基础上运行对应 Playwright 用例：`(cd web && pnpm test:e2e)` 可带用例路径，或运行 `make test-webui-e2e`。合并 Web 变更或发版前运行完整 smoke。 |
| Shell、构建、CI 或部署配置 | 语法/配置校验及受影响命令或构建路径的验证；不因文件后缀是文档就省略可执行示例的必要检查。 |

`make check` 是完整 Go 门禁：格式检查后并行执行 `go vet`、Go lint、CLI 编译检查和默认 Go 测试，
不包含 Web 检查；跨前后端改动可用 `make check-all` 并行执行完整 Go 与 Web 检查。远端
[CI](.github/workflows/ci.yml) 将 Web 静态检查、完整 Vitest 与 built SPA Playwright smoke
拆为并行 job；三者通过后才进入部署或发布阶段。日常编码迭代时可运行 `make check-fast`
仅针对当前工作树修改的 Go 包与关联 Web 用例执行秒级增量检查，或单独运行 `make test`、
`make vet`、`make lint`（均支持 `PKGS=./internal/...`）；完整门禁通过后无需重复运行单项。

使用 `make fmt` 自动格式化 Go 文件并排序 import，按标准库、第三方、本项目分组；
`make lint` 会检查同一套 `gci` / `goimports` 规则。不要手动调整 import 排序。

Playwright 默认启动 built SPA，已包含 `pnpm build`；成功的默认 E2E 可计入同一版本的
构建验证。使用外部 server 时需确认其产物来自当前修改，否则不能据此声称构建已验证。
构建并复制 Go 嵌入资源时使用 `make build-webui`。

Makefile 默认使用
`GOFLAGS=-mod=readonly -tags=probe_singbox,with_quic,with_wireguard,with_utls,with_gvisor`。
运行窄测试时也应保留这些 flag：

```sh
go test -mod=readonly -tags=probe_singbox,with_quic,with_wireguard,with_utls,with_gvisor ./internal/service
go test -mod=readonly -tags=probe_singbox,with_quic,with_wireguard,with_utls,with_gvisor -run '^TestName$' ./internal/service
make test PKGS=./internal/service TESTFLAGS='-run ^TestName$'
```

按变更类型选择额外覆盖：

- adapter：按下方影响矩阵确定受影响路径，检查 parse/render、validation、capability
  和 warning 是否仍一致。新增 IR 语义的判断见
  [字段接纳与 warning 处置](docs/architecture/node-pipeline.md#字段接纳与-warning-处置)。
- processor、service、store、entrypoint：在最接近公开或层间契约的位置测试；文件流不要只依赖 renderer golden。
- probe：默认门禁覆盖 sing-box；修改 Mihomo backend 时额外运行
  `go test -mod=readonly -tags probe_mihomo ./internal/probe ./internal/service`。
- 用户可见 API、CLI、文件模型或 processor 行为：同时核对 canonical reference 和相关 tutorial/how-to。

### 跨协议与客户端影响矩阵

按语义与依赖确定影响面，用调用关系或测试验证判断。局部修复检查受影响的转换
边界；共享语义变化沿调用者展开。交付说明只记录相关结论和未验证的风险。

| 修改触点 | 关注的影响 |
| --- | --- |
| `NodeIR` 字段、协议语义、normalize/validation | 使用该语义的输入与输出、JSON/script 表达、clone、identity 与缓存比较 |
| shared helper 或客户端共享映射 | 全部调用者及受影响协议；其它 renderer 是否解释相同语义 |
| parser 来源映射或 renderer 输出 | 跨格式转换、未知字段、skip/lossy warning、capability 声明 |
| service 或 processor 编排 | 直接转换、保存订阅与文件流程，以及处理前后校验 |
| capability、warning 或 report | 生成与聚合行为，以及受影响的 HTTP/CLI/MCP 展示 |
| probe backend 或 payload | 受影响核心、节点隔离和保存订阅处理链；共享语义修复应在转换边界完成 |
| 删除功能或兼容分支 | 调用者、fixture、公开契约与迁移影响 |

跨格式或跨协议回归选择能区分语义的代表性输入，避免只证明报错 fixture 已通过。
新增字段不要求每个目标都能表达，但应明确相关目标的等价输出、有损或跳过行为。

## 文档政策

每段内容都应能说明：省略后，读者会产生什么具体误解或漏掉什么操作。
没有实际影响就删除，不以行数、篇幅或减字比例决定取舍。

- 教程和操作指南保留完成任务所需输入、命令、前提和预期结果。
- Reference 说明当前接口语义及无法从字段形状推断的行为；可发现 schema 和源码
  清单直接链接，避免维护完整副本。
- Architecture 解释职责、关系、原因与运行后果；当前实现常量和算法留在源码。
- 同一事实在所属文档完整维护，其他页面按需摘要或链接。任务自包含所需的短例子
  可以重复；流程与字段清单不必复制。入口见[文档索引](docs/README.md)。
- 区分当前默认、实现选择和必须遵守的契约。要求应说明触发条件及违反后的影响，
  不将一次修复、某个客户端或现有目录布局扩成永久禁令。

示例使用占位凭据和文档保留地址；说明公共服务的实际用法时可引用其公开地址。
不提交真实订阅、私密配置或运行数据，安全报告按 [SECURITY.md](SECURITY.md)。

删除或重命名时更新本任务相关链接和旧内容。实施材料失效后清理；仍有操作、兼容或
设计价值的内容归入相应文档，用户要求的交付材料保留。不要把执行日志加入产品文档。

## Commit 与 Pull Request

提交信息使用项目现有的 Conventional Commit 前缀，例如 `feat:`、`fix:`、`refactor:`、`docs:` 和 `chore:`；有明确子域时可使用 scope。每个 commit 应只有一个可独立审阅的关注点。

PR 使用[模板](.github/pull_request_template.md)，说明具体变化和实际验证结果。
仅在触发时填写文档、跨格式、兼容性与迁移影响，删除不适用章节；无需为每个无关项写说明。
界面变化难以用文字说明时，附能展示结果的脱敏截图或录屏。

提交时检查暂存范围和敏感数据，并运行 `git diff --cached --check`。
