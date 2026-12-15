# deploy 文档索引

部署框架的可执行手册集中在这里。所有命令在服务端 `.189` 的
`/root/github/winter/deploy` 目录执行（本机 Windows 的 ansible 有 GBK locale 问题）。

| 文档 | 用途 |
| --- | --- |
| [roles-reference.md](./roles-reference.md) | **Role 速查手册**：26 个 role 逐个列出「检查什么 / 部署什么 / 检查方式 / 部署方式」，含通用机制、生命周期 role 与命令速查。 |
| [roles-deploy-reference.md](./roles-deploy-reference.md) | **Role 部署参考**：26 个 role 逐个列出「部署什么 / 怎么部署 / 每个 task 的手动命令」，324 行 task 表含模块与等价 shell。 |
| [manual.md](./manual.md) | **从零手动部署总手册**：前置 → 系统初始化 → 全组件 → HA → 迁移 → LVS → 验收 → 排障 → 回滚。按 tag 逐条命令，可直接复制执行。 |
| [test-report-2026-11-25.md](./test-report-2026-11-25.md) | **完整链路测试报告**：从零部署到 HA/LVS 的逐项结果、发现的 3 个 bug、已知限制与回滚。 |
| [etcd.md](./etcd.md) | **单独部署 etcd**：DCS 集群的独立入口（tag `etcd`）、前置、3 节点引导、健康验证、幂等性与重建。 |

## 文档约定

- 每篇手册的命令都在真机验证过，标注实测输出与验收点。
- 前置条件、配置项、验证命令、故障排查、重建步骤是必备章节。
- 命名遵循 ADR-50：配置项前缀 = 所属 role 的软件名（`etcd.*` / `winter_server.*` 等，见 ADR-50/52）。
- 新增组件手册时，同步更新本索引和总手册的对应章节。

## 相关设计文档

- 部署框架总设计：`docs/02-研发线/04-架构师/ADR-17-部署框架.md`
- 单入口架构：`ADR-42-单入口部署架构.md`
- 全量逻辑入 role：`ADR-43-全量逻辑入role.md`
- 组件命名：`ADR-49-组名统一为软件名.md`、`ADR-50-配置项命名统一为软件名.md`
