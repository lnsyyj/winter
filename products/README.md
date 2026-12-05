# products · 独立产品目录

本目录存放与 `docs/`（岗位文档体系）解耦的**独立产品**资料。每个产品一个子目录，PRD、原型、设计稿自包含。

| 产品 | 目录 | 状态 | 说明 |
| --- | --- | --- | --- |
| 存储管理平台 | [storage-platform/](./storage-platform/) | 草案 · 待评审 | Region/Zone/Cluster 三级存储全生命周期控制面；Ceph 层直接调 cephadm，`deploy/` 零修改 |

## 存储管理平台

- [PRD](./storage-platform/PRD-存储管理平台.md) — 产品需求文档（v0.5）
- [可交互原型](./storage-platform/prototype/index.html) — 13 个页面 + 4 个向导，浏览器直接打开

### v0.5 核心设定

1. **Region → Zone → Cluster 三级层级**：顶部级联选择器，所有视图按范围过滤
2. **Day-1 能力**：新建集群向导（7 步）、集群内服务器管理（增删节点）、OSD 管理（in/out/权重/增删）、集群设置/详情
3. **Ceph 层直接调 cephadm**（演示口径：Agent 优先、SSH 回退，通道 D7 待决策），`deploy/` 仍零修改
4. **砍掉 Backend 层**：Cluster 直接挂 Pool/Bucket/Share，存储类型是集群属性
5. **可插拔身份源**：LDAP 与本地用户并存，适配器接口预留 OIDC/SAML 等后续扩展
6. Grafana 嵌入前台；告警调用 Alertmanager（不自建告警引擎）
7. **验收与决策**：AC-01~AC-18 可追溯用例；9 项待决策矩阵（D7 执行通道、D9 存储类型语义阻塞开发承诺）

> 版本说明：v0.5 修正 PRD 标题版本号与页面数表述，把验收标准细化为用例映射，把待决策升级为决策矩阵，并清除原型中的 Backend 概念残留与失效导航。
>
> 原型是需求沟通工具，不代表最终视觉设计。所有产物为静态文件，无需构建。
