// English translation dictionary.
//
// Must mirror the key set of zh-CN.ts (the source of truth for TranslationKey).
// Values may contain {name} placeholders interpolated by i18n/index.interpolate.
// Side effects: none — plain data object.
// English UI strings. `satisfies Dict` forces every key in zh-CN to exist here,
// so adding a Chinese key without an English translation fails typecheck.
// Error/validation messages stay in English per AGENTS.md §4.1.
import type { Dict } from './zh-CN'

export const enUS = {
  // Layout 侧边栏分组标题：全局功能
  'nav.group.global': 'General',
  // Layout 侧边栏分组标题：运维功能
  'nav.group.ops': 'Operations',
  // Layout 导航项：集群状态总览页
  'nav.fleet': 'Cluster overview',
  // Layout/Fleet 导航项与新建按钮：新建集群
  'nav.newCluster': 'New cluster',
  // Layout 导航项：运营看板
  'nav.dashboard': 'Dashboard',
  // Layout 导航项：容量摘要
  'nav.capacity': 'Capacity summary',
  // Layout 导航项/Dashboard 跳转：任务中心
  'nav.tasks': 'Task center',
  // Layout Logo 下方副标题
  'shell.tagline': 'Ceph control plane',
  // Layout 侧边栏底部版本信息
  'shell.footer': 'v0.1 · Production build · PostgreSQL',
  // Layout 面包屑根节点与标题回退
  'shell.console': 'Console',
  // Layout 顶栏集群下拉的标签与 aria-label
  'shell.currentCluster': 'Current cluster',
  // Layout 集群下拉中"全部集群"选项
  'shell.allClusters': 'All clusters',
  // Layout 顶栏标识：当前连接真实后端
  'shell.realBackend': 'Live backend',
  // Layout 顶栏退出按钮
  'shell.signOut': 'Sign out',
  // Layout 顶栏语言下拉的 aria-label
  'shell.language': 'Language',

  // Fleet/Tasks 刷新按钮
  'common.refresh': 'Refresh',
  // NewCluster 取消按钮
  'common.cancel': 'Cancel',
  // 通用确认按钮文案
  'common.confirm': 'Confirm',
  // RequireAuth/Fleet/Tasks/TaskDetail 加载中提示
  'common.loading': 'Loading…',
  // 通用重试按钮文案
  'common.retry': 'Retry',
  // ErrorBoundary/ui.HealthBadge 未知状态回退文案
  'common.unknown': 'Unknown',
  // ErrorBox 中 trace id 的复制提示
  'common.copyTrace': 'Click to copy for support',
  // ErrorBox 中 trace id 的 title 提示
  'common.copy': 'Click to copy',
  // ErrorBox 错误前缀
  'common.loadFailed': 'Load failed: ',
  // ErrorBoundary 兜底页标题（中文 UI 文案）
  'error.title': 'Page render error',
  // ErrorBoundary 兜底页说明
  'error.desc': 'This page hit an uncaught error. Other pages are unaffected. Refresh to retry.',
  // ErrorBoundary 刷新按钮
  'error.reload': 'Reload page',

  // Fleet 页标题与表格卡标题
  'fleet.title': 'Cluster overview',
  // Fleet 页说明
  'fleet.desc': 'All managed Ceph clusters at a glance · data from backend API',
  // Fleet 概览卡：集群总数
  'fleet.total': 'Total clusters',
  // Fleet 总数卡脚注
  'fleet.totalFoot': 'All managed clusters',
  // Fleet 概览卡：健康分布 / Dashboard 归属说明
  'fleet.health': 'Health distribution',
  // Fleet 概览卡：Ceph 能力种类数
  'fleet.capability': 'Ceph capabilities',
  // Fleet 概览卡：状态漂移
  'fleet.drift': 'State drift',
  // Fleet 漂移卡脚注
  'fleet.driftFoot': 'Diverged from actual Ceph state',
  // Fleet capability 过滤下拉"全部"项
  'fleet.allCapability': 'All capabilities',
  // Fleet health 过滤下拉"全部"项
  'fleet.allHealth': 'All health states',
  // Fleet 表格空态文案
  'fleet.empty': 'No matching clusters',
  // Fleet 表头：集群名
  'fleet.col.name': 'Name',
  // Fleet 表头：FSID
  'fleet.col.fsid': 'FSID',
  // Fleet 表头：Ceph 能力
  'fleet.col.capability': 'Capability',
  // Fleet 表头：健康
  'fleet.col.health': 'Health',
  // Fleet 表头：版本
  'fleet.col.version': 'Version',
  // Fleet 表头：状态漂移
  'fleet.col.drift': 'State drift',
  // Fleet 表头：最近同步
  'fleet.col.lastSync': 'Last sync',
  // Fleet 表格：状态一致徽章
  'fleet.inSync': 'In sync',
  // Fleet capability 下拉：RBD 块存储
  'fleet.cap.rbd': 'RBD (block)',
  // Fleet capability 下拉：RGW 对象存储
  'fleet.cap.rgw': 'RGW (object)',
  // Fleet capability 下拉：CephFS 文件存储
  'fleet.cap.cephfs': 'CephFS (file)',

  // Dashboard 页标题
  'dash.title': 'Dashboard',
  // Dashboard 页说明
  'dash.desc': 'Summary and shortcuts for the current scope · data from backend API',
  // Dashboard 集群数卡标签
  'dash.clusters': 'Clusters',
  // Dashboard 集群数卡脚注（含跳转提示）
  'dash.clustersFoot': 'View cluster status →',
  // Dashboard 任务数卡标签 / 归属说明
  'dash.tasks': 'Total tasks',
  // Dashboard 任务数卡脚注
  'dash.tasksFoot': 'Go to task center →',
  // Dashboard 队列深度卡标签 / 归属说明
  'dash.queue': 'Queue depth',
  // Dashboard 最老任务卡标签
  'dash.oldest': 'Oldest task',
  // Dashboard 最老任务卡脚注
  'dash.oldestFoot': 'Queue health',
  // Dashboard 归属说明卡标题
  'dash.ownership': 'Data ownership',
  // Dashboard 归属说明卡正文（完整句子）
  'dash.ownershipDesc': 'Cluster health → Overview · Task execution → Task center · Queue → GET /v1/system/queue.',
  // Dashboard 与 TaskDetail 底部说明：本页只做摘要
  'dash.note': 'This page is a summary and navigation hub; no detail lists.',

  // Capacity 页标题
  'cap.title': 'Capacity summary',
  // Capacity 页说明
  'cap.desc': 'Ceph capability distribution for the current cluster context',
  // Capacity 范围选择：全部集群
  'cap.scopeAll': 'All clusters',
  // Capacity 范围选择：当前集群（{name} 占位符）
  'cap.scopeCurrent': 'Current: {name}',
  // Capacity 计数单位"个集群"
  'cap.unit': 'clusters',
  // Capacity 健康概览区标题
  'cap.overview': 'Cluster health overview',
  // Capacity 空范围提示
  'cap.empty': 'No clusters in scope',
  // Capacity 表头：集群
  'cap.col.cluster': 'Cluster',
  // Capacity 表头：能力
  'cap.col.capability': 'Capability',
  // Capacity 表头：健康
  'cap.col.health': 'Health',
  // Capacity 表头：状态漂移
  'cap.col.drift': 'State drift',

  // Tasks 页标题
  'tasks.title': 'Task center',
  // Tasks 页说明
  'tasks.desc': 'Execution log of platform-initiated Ceph operations · switch cluster before writes',
  // Tasks 卡片标题：全部任务
  'tasks.all': 'All tasks',
  // Tasks 状态过滤下拉"全部状态"项
  'tasks.allStatus': 'All statuses',
  // Tasks 表格空态文案
  'tasks.empty': 'No matching tasks',
  // Tasks 每行"详情"按钮（打开抽屉）
  'tasks.detail': 'Details',
  // Tasks 表头：任务 ID
  'tasks.col.id': 'Task ID',
  // Tasks 表头：类型（抽屉基本信息表也复用）
  'tasks.col.type': 'Type',
  // Tasks 表头：cluster_id
  'tasks.col.cluster': 'cluster_id',
  // Tasks 表头：状态
  'tasks.col.status': 'Status',
  // Tasks 表头：尝试次数
  'tasks.col.attempt': 'Attempts',
  // Tasks 表头：发起时间
  'tasks.col.created': 'Created',
  // Tasks 抽屉标题（{id} 占位符）
  'tasks.detailTitle': 'Task detail · {id}',
  // Tasks 抽屉详情加载失败时的错误文案
  'tasks.detailLoadFailed': 'Failed to load task detail',
  // Tasks/TaskDetail/NewCluster 底部：重试取消须切集群的提示
  'tasks.note': 'Retry/cancel are write operations; switch to the target cluster first, then act on its page.',

  // TaskDetailPage 页标题
  'taskDetail.title': 'Task detail',
  // TaskDetailPage 页说明
  'taskDetail.desc': 'Async work order status · claimed by Server worker, executed by Agent',
  // TaskDetailPage 返回任务中心链接
  'taskDetail.back': '← Task center',
  // TaskDetail 状态卡标签
  'taskDetail.status': 'Status',
  // TaskDetail 尝试次数卡标签
  'taskDetail.attempts': 'Attempts',
  // TaskDetail 类型卡标签
  'taskDetail.type': 'Task type',
  // TaskDetail 下次重试卡标签
  'taskDetail.nextRetry': 'Next retry',
  // TaskDetail/NewCluster 基本信息区标题
  'taskDetail.basic': 'Basic information',
  // TaskDetail 基本信息表：任务 ID
  'taskDetail.id': 'Task ID',
  // TaskDetail 基本信息表：创建时间
  'taskDetail.created': 'Created',
  // TaskDetail 基本信息表：开始时间
  'taskDetail.started': 'Started',
  // TaskDetail 基本信息表：结束时间
  'taskDetail.finished': 'Finished',
  // TaskDetail 基本信息表：执行者（lease_owner）
  'taskDetail.owner': 'Executed by',
  // TaskDetail 错误信息行：错误码
  'taskDetail.errorCode': 'Error code',
  // TaskDetail 错误信息行：错误详情
  'taskDetail.errorMessage': 'Error',
  // TaskDetail/NewCluster 参数原文区标题
  'taskDetail.params': 'Task parameters',
  // TaskDetail 状态流转说明（ADR-25）
  'taskDetail.workflow': 'Flow: PENDING → RUNNING → SUCCEEDED / FAILED / CANCELED; transient errors enter RETRYING (ADR-25).',

  // NewCluster 页标题
  'new.title': 'New cluster',
  // NewCluster 页说明：变更落异步工单
  'new.desc': 'All changes become async work orders; track progress in the task center',
  // NewCluster 向导卡标题
  'new.wizard': 'Creation wizard',
  // NewCluster 步骤计数（{current}/{total} 占位符）
  'new.step': 'Step {current} / {total}',
  // NewCluster 步骤条：基本信息
  'new.step.basic': 'Basic info',
  // NewCluster 步骤条：纳管模式
  'new.step.mode': 'Management mode',
  // NewCluster 步骤条：确认提交
  'new.step.confirm': 'Review & submit',
  // NewCluster 步骤1：集群名称标签
  'new.name': 'Cluster name (required)',
  // NewCluster 步骤1：名称约束提示
  'new.nameHint': 'The name uniquely identifies a cluster on the platform, up to 128 characters.',
  // NewCluster 步骤1：名称输入占位符
  'new.namePlaceholder': 'e.g. ceph-prod-02',
  // NewCluster 步骤2：纳管模式标签
  'new.capability': 'Management mode',
  // NewCluster capability 选项：完全纳管
  'new.cap.managed': 'managed (fully managed by platform)',
  // NewCluster capability 选项：受限纳管
  'new.cap.limited': 'limited (restricted management)',
  // NewCluster 步骤2：区分纳管模式与存储类型的说明
  'new.capNote': 'managed / limited are backend management modes, not RBD/RGW/CephFS storage types.',
  // NewCluster 步骤2：FSID 标签
  'new.fsid': 'FSID (optional, UUID)',
  // NewCluster 步骤2：FSID 占位符（留空自动生成）
  'new.fsidPlaceholder': 'Leave empty to let Agent generate',
  // NewCluster 步骤2：AZ ID 标签
  'new.azid': 'Availability zone AZ ID (optional, UUID)',
  // NewCluster 步骤2：AZ ID 占位符（留空不绑定）
  'new.azidPlaceholder': 'Leave empty to leave unbound',
  // NewCluster 步骤3确认表：集群名称行
  'new.confirm.name': 'Cluster name',
  // NewCluster 步骤3确认表：纳管模式行
  'new.confirm.capability': 'Management mode',
  // NewCluster 确认表 FSID 行（代码中未直接使用，保留兼容）
  'new.confirm.fsid': 'FSID',
  // NewCluster 确认表 AZ ID 行（代码中未直接使用，保留兼容）
  'new.confirm.azid': 'AZ ID',
  // NewCluster 确认表：执行方式行标签
  'new.confirm.execution': 'Execution',
  // NewCluster 确认表：执行方式说明（Agent/bootstrap）
  'new.confirm.executionValue': 'Async work order cluster.create, bootstrap via cephadm by Agent',
  // NewCluster 确认表：空 FSID 显示"自动"
  'new.auto': '(auto)',
  // NewCluster 确认表：空 AZ ID 显示"不绑定"
  'new.unbound': '(unbound)',
  // NewCluster 确认表底部：不直接建集群的说明（ADR-35）
  'new.note': 'Submitting returns a task_id; cluster creation is consumed by Agent, not done on this page (ADR-35).',
  // NewCluster 上一步按钮
  'new.prev': 'Previous',
  // NewCluster 下一步按钮
  'new.next': 'Next',
  // NewCluster 提交中按钮文案
  'new.submitting': 'Submitting…',
  // NewCluster 提交按钮文案
  'new.submit': 'Submit work order',

  // Login 页标题
  'login.title': 'Winter Console',
  // Login 页副标题
  'login.subtitle': 'Ceph management platform · admin sign-in',
  // Login 表单：用户名标签
  'login.username': 'Username',
  // Login 表单：口令标签
  'login.password': 'Password',
  // Login 提交按钮
  'login.submit': 'Sign in',
  // Login 提交中按钮文案
  'login.submitting': 'Signing in…',

  // NewCluster 校验：名称必填错误
  'validate.nameRequired': 'Cluster name is required',
  // NewCluster 校验：名称超 128 字符错误
  'validate.nameTooLong': 'Cluster name exceeds 128 characters',
  // NewCluster 校验：FSID 非 UUID 错误
  'validate.fsidInvalid': 'FSID must be a valid UUID',
  // NewCluster 校验：AZ ID 非 UUID 错误
  'validate.azidInvalid': 'AZ ID must be a valid UUID',
  // NewCluster 提交失败兜底文案
  'validate.submitFailed': 'Submit failed, please retry',
  // Login 登录失败兜底文案
  'validate.signInFailed': 'Sign-in failed, please retry',
} satisfies Dict

export type { Dict }
