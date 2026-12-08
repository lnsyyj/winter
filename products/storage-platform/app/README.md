# 存储管理平台 · 可运行 Demo

> **这是评审用的 demo，不是生产实现。** 前端基于 13 页原型改造为前后端分离；后端是内存 mock API，不依赖 PostgreSQL。真正的后端在 `../../server/`（Go + Gin + PG）。

## 一键启动

```bash
cd products/storage-platform/app
bash start.sh
```

然后打开 **http://127.0.0.1:18080** 。

- 前端：静态页面（Python http.server），13 个页面 + 4 个向导，与原型一致
- 后端：Go mock API，监听 `127.0.0.1:18081`

停止：`Ctrl+C`。

## 接口

| 方法 | 路径 | 返回 |
| --- | --- | --- |
| GET | `/healthz` | `{status, mode:"demo", db:"in-memory"}` |
| GET | `/v1/me` | 当前用户（admin / local） |
| GET | `/v1/clusters` | 集群列表（4 条，带健康/水位） |
| GET | `/v1/tasks` | 任务列表（4 条，带状态/进度） |
| GET | `/v1/system/queue` | 队列深度（demo） |

前端顶栏的绿色徽标显示数据来源：API 可用时显示「后端 API（demo）」，不可用时自动回退到内置数据，页面照样能看。

## 与生产后端的边界

| 项 | demo | 生产 `server/` |
| --- | --- | --- |
| 数据 | 内存 mock | PostgreSQL |
| 鉴权 | 无（直接返回 admin） | JWT + refresh |
| 任务 | 静态列表 | PG `tasks` 表 + SKIP LOCKED |
| 审计 | 无 | 独立审计库 + 链式哈希 |
| Agent | 无 | mTLS 长连接 |

**不要把 demo 部署到任何环境。** 它只是让你看到"前台 + 后台连起来"的效果。

## 目录

```
app/
├── backend/    Go mock API（标准库，无外部依赖）
├── frontend/   前后端分离前端（从原型改造）
├── start.sh    一键启动
└── README.md
```

## 代码分层（易扩展）

```
backend/
├── main.go          启动（薄）
├── handler/         路由 + JSON 序列化
├── service/         业务逻辑
└── store/           内存数据（加资源 = 加一个文件）

frontend/
├── index.html       页面骨架（561 行）
├── styles.css       样式
└── js/
    ├── api.js       数据层：API 客户端 + 字段转换
    ├── data.js      内置 mock 数据（API 不可用时回退）
    ├── state.js     全局状态 + 三级层级过滤
    ├── nav.js       页面路由 + 导航
    ├── pages.js     各页面渲染函数
    ├── modals.js    向导 + 抽屉
    └── app.js       初始化入口
```

**加一种资源的扩展点**：
- 后端：`store/<resource>.go` + `service` 加方法 + `handler` 加路由（三层各自独立，不动 main.go）
- 前端：`js/api.js` 加一个 fetch 方法 + `js/pages.js` 加一个渲染函数（不动其他文件）
- 换真后端：只改 `js/api.js` 的 baseURL 和鉴权头，页面代码不动
