# products · 独立产品目录

本目录存放与 `docs/`（岗位文档体系）解耦的**独立产品**资料。每个产品一个子目录，PRD、原型、设计稿自包含。

| 产品 | 目录 | 状态 | 说明 |
| --- | --- | --- | --- |
| Ceph 存储管理平台 | [storage-platform/](./storage-platform/) | 草案 · 待评审 | 围绕 Ceph 原生能力（RBD/RGW/CephFS）的三级集群控制面；Ceph 层直接调 cephadm，`deploy/` 零修改 |

## Ceph 存储管理平台

- [PRD](./storage-platform/PRD-存储管理平台.md) — 产品需求文档（v0.9）
- [可交互原型](./storage-platform/prototype/index.html) — 13 个页面 + 4 个向导，浏览器直接打开

### v0.9 核心设定

1. **Ceph 中心化**：只围绕 Ceph 原生能力 RBD（块）/ RGW（对象）/ CephFS（文件）设计，不纳管本地盘 / 独立 S3 / NFS
2. **Region → Zone → Cluster 三级层级**：顶部级联选择器是**唯一**层级筛选入口，总览不再重复放置地域筛选器
3. **Day-1 能力**：新建集群向导（7 步）、**系统级服务器硬件台账**（CPU 型号 / 主频 / 插槽、内存型号 / 容量 / 插槽、硬盘型号 / 容量、网卡型号 / 速率，无使用率）、**Ceph 集群成员管理**（增删节点、OSD in/out/权重/增删）、集群设置/详情
4. **Ceph 层直接调 cephadm**（演示口径：Agent 优先、SSH 回退，通道 D7 待决策），`deploy/` 仍零修改
5. **砍掉 Backend 层**：Cluster 直接挂 Pool/Bucket/Share，Ceph 能力是集群属性
6. **可插拔身份源**：LDAP 与本地用户并存，适配器接口预留 OIDC/SAML 等后续扩展
7. Grafana 嵌入前台；告警调用 Alertmanager（不自建告警引擎）
8. **验收与决策**：AC-01~AC-18 可追溯用例；9 项待决策矩阵（D7 执行通道、D9 Ceph 能力语义阻塞开发承诺）

> 版本说明：v0.9 服务器台账改为纯硬件规格，移除使用率 / 水位；v0.8 将服务器管理与 Ceph 解耦（FR-12 系统级资产 vs FR-14 Ceph 成员）；v0.7 补服务器硬件档案详情抽屉；v0.6 把产品边界收紧到 Ceph 原生能力；v0.5 完成验收用例映射与决策矩阵。
>
> 原型是需求沟通工具，不代表最终视觉设计。所有产物为静态文件，无需构建。
