# AGENTS.md

- 开发、验证与提交按[贡献指南](CONTRIBUTING.md)执行。
- 修改模块或依赖前查[架构总览](docs/architecture/overview.md)，修改 Web 另读
  [Web 模块约定](web/AGENTS.md)。
- 转换变更按 [NodeIR 语义与调用者](CONTRIBUTING.md#跨协议与客户端影响矩阵)判断影响面。
- 维护文档时查[文档政策](CONTRIBUTING.md#文档政策)，按[文档索引](docs/README.md)找到对应契约。
- 示例脚本和模板集中在 `examples/scripts/`，脚本头简述用途和限制，逐项保留参数名、必填条件、默认值和可选值。
  不为示例另写文档或测试。核心功能测试使用独立的最小输入，不读取示例文件。
- 提交内容须脱敏并排除本机配置。漏洞报告按[安全策略](SECURITY.md)执行。
