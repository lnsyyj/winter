# products · 独立产品目录

本目录存放与 `docs/`（岗位文档体系）解耦的**独立产品**资料。每个产品一个子目录，PRD、原型、设计稿自包含。

| 产品 | 目录 | 状态 | 说明 |
| --- | --- | --- | --- |
| 存储管理平台 | [storage-platform/](./storage-platform/) | 草案 · 待评审 | Region/Zone/Cluster 三级存储控制面；部署复用 `deploy/` 但不修改它 |

## 存储管理平台

- [PRD](./storage-platform/PRD-存储管理平台.md) — 产品需求文档（v0.3）
- [可交互原型](./storage-platform/prototype/index.html) — 11 个页面、三级级联选择器、Grafana 内嵌、向导与任务抽屉，浏览器直接打开

### v0.3 核心设定

1. **Region → Zone → Cluster 三级层级**：顶部级联选择器，所有视图按范围过滤
2. **可插拔身份源**：LDAP 与本地用户并存，适配器接口预留 OIDC/SAML 等后续扩展
3. Grafana 嵌入前台（监控面板页，带层级上下文）
4. 存储类型 = 块存储 / 对象存储 / 文件存储
5. 告警调用 Alertmanager（不自建告警引擎）
6. 服务器基本信息（CPU/内存/磁盘/时间同步/Agent）

> 原型是需求沟通工具，不代表最终视觉设计。所有产物为静态文件，无需构建。
