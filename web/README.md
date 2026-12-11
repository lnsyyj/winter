# Winter Console · 前端（正式实现）

Ceph 存储管理平台的**正式前端**，React + TypeScript + Vite，连接 `../server/` 的真实 API。**不是 demo**；demo 在 `../products/storage-platform/app/`。

## 技术栈

- React 19 + TypeScript 5.7
- React Router 7（受保护路由）
- Vite 6（dev proxy → server 8081）
- 无 UI 组件库，样式见 `src/styles.css`

## 运行

```bash
# 1. 启动后端（需 PostgreSQL，见 server/README.md）
cd ../server && go run .

# 2. 启动前端
cd web
npm install
npm run dev
```

打开 http://127.0.0.1:5173 。Vite 把 `/api/*` 代理到 `http://127.0.0.1:8081` 并剥掉 `/api` 前缀，与生产环境 nginx 行为一致（ADR）。

生产构建：

```bash
npm run build
# 产物在 dist/，由 nginx 静态托管 + /api 反代到 winter-server
```

## 已实现页面（更新于 2026-12-10）

| 页面 | 路径 | 数据来源 |
| --- | --- | --- |
| 登录 | `/login` | `POST /v1/auth/login` |
| 集群状态总览 | `/fleet` | `GET /v1/clusters` |
| 新建集群 | `/clusters/new` | `POST /v1/clusters` → 202 + task_id |
| 运营看板 | `/dashboard` | clusters + tasks + `/v1/system/queue` |
| 任务中心 | `/tasks` | `GET /v1/tasks` |
| 任务详情 | `/tasks/:id` | `GET /v1/tasks/:id` |
| 容量摘要 | `/capacity` | 复用集群 Context（扩展性实测页） |

鉴权按 ADR-34 用 HttpOnly Cookie + 双提交 CSRF，浏览器端不存储令牌。

**Day-1 闭环**：新建集群向导提交后拿到 `task_id`，直接跳到任务详情页跟踪进度。后端只落异步工单，实际 bootstrap 由 Agent 经 cephadm 完成（ADR-35）。

注意后端 `capability` 是纳管模式 `managed` / `limited`，不是存储类型 RBD/RGW/CephFS；FSID 与 AZ ID 若填必须是合法 UUID。

## 目录

```
src/
├── api/
│   ├── client.ts       fetch 封装：JWT、401 刷新、统一错误
│   └── resources.ts    按资源的 API 方法
├── components/
│   ├── Layout.tsx      侧边栏 + 顶栏 + 受保护出口
│   ├── ui.tsx          Badge / Bar / HealthBadge / StatusBadge 等
│   ├── ErrorBoundary   渲染错误兜底，单页崩溃不白屏
│   ├── Toast.tsx       全局通知（useToast）
│   ├── Confirm.tsx     危险操作二次确认（useConfirm，Promise API）
│   └── RequireRole.tsx 角色门禁，对齐后端 viewer/operator/admin
├── hooks/
│   └── useRequest.ts   统一 data/loading/error/reload，页面不重复写状态
├── config.ts           环境配置（VITE_API_BASE）
├── i18n/               国际化：Provider + zh-CN/en-US 类型安全语言包
├── pages/              页面组件
├── stores/auth.tsx     鉴权 Context
├── types/api.ts        后端响应类型（与 Go json tag 对齐）
├── styles.css          全局样式
└── main.tsx            路由入口
```

## 国际化（i18n）

- 顶栏右上角 `中文 / English` 切换；选择持久化到 `localStorage.winter.locale`，首次按浏览器语言自动选择
- 语言包在 `src/i18n/zh-CN.ts`（类型源）与 `en-US.ts`（`satisfies Dict`）；**英文包少一个 key 会导致 `tsc` 失败**，加文案时不会漏翻译
- 用法：`const { t } = useI18n()`，JSX 里 `{t('fleet.title')}`；带变量用 `{t('cap.scopeCurrent', { name })}`（模板 `{name}` 插值）
- 加新语言：新建 `src/i18n/<locale>.ts` 并 `satisfies Dict`，在 `index.tsx` 的 `dictionaries` 注册，在切换器加 `<option>`
- 错误/校验提示按 AGENTS.md §4.1 保持英文（两种语言一致）；`ErrorBoundary` 是最外层兜底、在 Provider 外，错误页文案固定中文，不依赖 i18n

## 鉴权

- token 存 localStorage（`winter.tokens`）
- access token 过期自动用 refresh token 换新；刷新失败清空并跳 `/login`
- 所有业务接口带 `Authorization: Bearer <access>`

## Trace ID 与排障

- 后端审计中间件为每个写操作生成 UUID trace_id，注入请求上下文；错误响应体带 `trace_id`
- 后端 `requestLog` 用 slog 输出结构化 JSON（method/path/status/duration_ms/trace_id/client_ip），与 VictoriaLogs 接入对齐
- 前端 `ApiFailure` 接住 trace_id，`useRequest` 透出，错误提示里显示且可点击复制，报障时带上它即可反查审计链

## 扩展性

- 加页面：在 `src/pages/` 加组件 + `main.tsx` 加路由 + `Layout.tsx` 加导航项（**已实测**：容量摘要页只改这 3 处，复用 Context 与 ui 组件，未动 api/types）
- 全局集群上下文：`src/stores/cluster.tsx` 提供 `currentClusterId`，顶栏选择器切换；写操作页面从中取 cluster_id。后端 clusters 目前不返回 region/zone，所以是单级集群选择器，不是三级级联
- 加资源 API：在 `src/types/api.ts` 加类型 + `src/api/resources.ts` 加方法，页面代码只调用封装后的 API
- 换后端：只改 `vite.config.ts` 的 proxy target 和 `.env` 的 `VITE_API_BASE`
- 读数据：页面用 `useRequest(() => xxxApi.list(), [deps])`，自带 loading/error/reload；deps 必须是**固定长度**的基本值数组（会展开进 useEffect 依赖）
- 写操作：用 `useConfirm()` 做二次确认、`useToast()` 反馈结果；用 `RequireRole` 包住入口（viewer 只读）

模块依赖与改动影响面见 [实现层模块独立性](../docs/02-研发线/04-架构师/实现层模块独立性.md)。

## 边界

- 前端**不直连 Ceph / Agent / PostgreSQL**，只走 `winter-server` 的 `/api/v1`
- 业务写操作在后端是 `202 + task_id` 异步工单，前端不假设同步结果
- 控制面与数据面分离（AGENTS.md 铁律）
