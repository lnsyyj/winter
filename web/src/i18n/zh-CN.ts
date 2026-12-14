// Simplified-Chinese translation dictionary — the SOURCE OF TRUTH for keys.
//
// `TranslationKey` is derived from this object's keys, so every t(...) call in
// the app is compile-checked: adding/removing a key here updates the accepted
// key set everywhere. en-US.ts must mirror the same key set.
//
// Values may contain {name} placeholders interpolated at runtime by i18n/index.
// Side effects: none — plain data object.
// Chinese UI strings. This is the type source: en-US must satisfy the same
// key structure, so a missing translation fails TypeScript compilation.
export const zhCN = {
  // Shell / navigation
  // Layout 侧边栏分组标题：全局功能
  'nav.group.global': '全局',
  // Layout 侧边栏分组标题：运维功能
  'nav.group.ops': '运维',
  // Layout 导航项：集群状态总览页
  'nav.fleet': '集群状态总览',
  // Layout/Fleet 导航项与新建按钮：新建集群
  'nav.newCluster': '新建集群',
  // Layout 导航项：运营看板
  'nav.dashboard': '运营看板',
  // Layout 导航项：容量摘要
  'nav.capacity': '容量摘要',
  // Layout 导航项/Dashboard 跳转：任务中心
  'nav.tasks': '任务中心',
  // Layout Logo 下方副标题
  'shell.tagline': 'Ceph 存储控制面',
  // Layout 侧边栏底部版本信息
  'shell.footer': 'v0.1 · 正式实现 · PostgreSQL',
  // Layout 面包屑根节点与标题回退
  'shell.console': '控制台',
  // Layout 顶栏集群下拉的标签与 aria-label
  'shell.currentCluster': '当前集群',
  // Layout 集群下拉中"全部集群"选项
  'shell.allClusters': '全部集群',
  // Layout 顶栏标识：当前连接真实后端
  'shell.realBackend': '真实后端',
  // Layout 顶栏退出按钮
  'shell.signOut': '退出',
  // Layout 顶栏语言下拉的 aria-label
  'shell.language': '语言',

  // Common
  // Fleet/Tasks 刷新按钮
  'common.refresh': '刷新',
  // NewCluster 取消按钮
  'common.cancel': '取消',
  // 通用确认按钮文案
  'common.confirm': '确认',
  // RequireAuth/Fleet/Tasks/TaskDetail 加载中提示
  'common.loading': '加载中…',
  // 通用重试按钮文案
  'common.retry': '重试',
  // ErrorBoundary/ui.HealthBadge 未知状态回退文案
  'common.unknown': '未知',
  // ErrorBox 中 trace id 的复制提示
  'common.copyTrace': '点击复制，便于报障',
  // ErrorBox 中 trace id 的 title 提示
  'common.copy': '点击复制',
  // ErrorBox 错误前缀
  'common.loadFailed': '加载失败：',
  // ErrorBoundary 兜底页标题（中文 UI 文案）
  'error.title': '页面渲染出错',
  // ErrorBoundary 兜底页说明
  'error.desc': '该页面发生未捕获错误，其他页面不受影响。可刷新重试。',
  // ErrorBoundary 刷新按钮
  'error.reload': '刷新页面',

  // Fleet
  // Fleet 页标题与表格卡标题
  'fleet.title': '集群状态总览',
  // Fleet 页说明
  'fleet.desc': '全部 Ceph 集群一屏可见 · 数据来自后端 API',
  // Fleet 概览卡：集群总数
  'fleet.total': '集群总数',
  // Fleet 总数卡脚注
  'fleet.totalFoot': '全部已纳管集群',
  // Fleet 概览卡：健康分布 / Dashboard 归属说明
  'fleet.health': '健康分布',
  // Fleet 概览卡：Ceph 能力种类数
  'fleet.capability': 'Ceph 能力',
  // Fleet 概览卡：状态漂移
  'fleet.drift': '状态漂移',
  // Fleet 漂移卡脚注
  'fleet.driftFoot': '与 Ceph 实际状态不一致',
  // Fleet capability 过滤下拉"全部"项
  'fleet.allCapability': '全部能力',
  // Fleet health 过滤下拉"全部"项
  'fleet.allHealth': '全部健康',
  // Fleet 表格空态文案
  'fleet.empty': '没有匹配的集群',
  // Fleet 表头：集群名
  'fleet.col.name': '集群名',
  // Fleet 表头：FSID
  'fleet.col.fsid': 'FSID',
  // Fleet 表头：Ceph 能力
  'fleet.col.capability': 'Ceph 能力',
  // Fleet 表头：健康
  'fleet.col.health': '健康',
  // Fleet 表头：版本
  'fleet.col.version': '版本',
  // Fleet 表头：状态漂移
  'fleet.col.drift': '状态漂移',
  // Fleet 表头：最近同步
  'fleet.col.lastSync': '最近同步',
  // Fleet 表格：状态一致徽章
  'fleet.inSync': '一致',
  // Fleet capability 下拉：RBD 块存储
  'fleet.cap.rbd': 'RBD（块）',
  // Fleet capability 下拉：RGW 对象存储
  'fleet.cap.rgw': 'RGW（对象）',
  // Fleet capability 下拉：CephFS 文件存储
  'fleet.cap.cephfs': 'CephFS（文件）',

  // Dashboard
  // Dashboard 页标题
  'dash.title': '运营看板',
  // Dashboard 页说明
  'dash.desc': '当前范围的数字摘要与跳转入口 · 数据来自后端 API',
  // Dashboard 集群数卡标签
  'dash.clusters': '集群数',
  // Dashboard 集群数卡脚注（含跳转提示）
  'dash.clustersFoot': '查看集群状态 →',
  // Dashboard 任务数卡标签 / 归属说明
  'dash.tasks': '任务总数',
  // Dashboard 任务数卡脚注
  'dash.tasksFoot': '去任务中心 →',
  // Dashboard 队列深度卡标签 / 归属说明
  'dash.queue': '队列深度',
  // Dashboard 最老任务卡标签
  'dash.oldest': '最老任务',
  // Dashboard 最老任务卡脚注
  'dash.oldestFoot': '队列健康度',
  // Dashboard 归属说明卡标题
  'dash.ownership': '数据归属',
  // Dashboard 归属说明卡正文（完整句子）
  'dash.ownershipDesc': '集群健康 → 集群状态总览 · 任务执行 → 任务中心 · 队列状态 → 系统接口 /v1/system/queue。',
  // Dashboard 与 TaskDetail 底部说明：本页只做摘要
  'dash.note': '本页只做摘要导航，不展示明细列表。',

  // Capacity
  // Capacity 页标题
  'cap.title': '容量摘要',
  // Capacity 页说明
  'cap.desc': '按当前集群上下文汇总 Ceph 能力分布',
  // Capacity 范围选择：全部集群
  'cap.scopeAll': '全部集群',
  // Capacity 范围选择：当前集群（{name} 占位符）
  'cap.scopeCurrent': '当前：{name}',
  // Capacity 计数单位"个集群"
  'cap.unit': '个集群',
  // Capacity 健康概览区标题
  'cap.overview': '集群健康概览',
  // Capacity 空范围提示
  'cap.empty': '当前范围没有集群',
  // Capacity 表头：集群
  'cap.col.cluster': '集群',
  // Capacity 表头：能力
  'cap.col.capability': '能力',
  // Capacity 表头：健康
  'cap.col.health': '健康',
  // Capacity 表头：状态漂移
  'cap.col.drift': '状态漂移',

  // Tasks
  // Tasks 页标题
  'tasks.title': '任务中心',
  // Tasks 页说明
  'tasks.desc': '平台自发起 Ceph 操作的执行记录 · 写操作先切到目标集群',
  // Tasks 卡片标题：全部任务
  'tasks.all': '全部任务',
  // Tasks 状态过滤下拉"全部状态"项
  'tasks.allStatus': '全部状态',
  // Tasks 表格空态文案
  'tasks.empty': '没有匹配的任务',
  // Tasks 每行"详情"按钮（打开抽屉）
  'tasks.detail': '详情',
  // Tasks 表头：任务 ID
  'tasks.col.id': '任务 ID',
  // Tasks 表头：类型（抽屉基本信息表也复用）
  'tasks.col.type': '类型',
  // Tasks 表头：cluster_id
  'tasks.col.cluster': 'cluster_id',
  // Tasks 表头：状态
  'tasks.col.status': '状态',
  // Tasks 表头：尝试次数
  'tasks.col.attempt': '尝试',
  // Tasks 表头：发起时间
  'tasks.col.created': '发起时间',
  // Tasks 抽屉标题（{id} 占位符）
  'tasks.detailTitle': '任务详情 · {id}',
  // Tasks 抽屉详情加载失败时的错误文案
  'tasks.detailLoadFailed': 'Failed to load task detail',
  // Tasks/TaskDetail/NewCluster 底部：重试取消须切集群的提示
  'tasks.note': '重试/取消属于写操作，须先切换到目标集群后在对应功能页执行。',

  // Task detail
  // TaskDetailPage 页标题
  'taskDetail.title': '任务详情',
  // TaskDetailPage 页说明
  'taskDetail.desc': '异步工单执行状态 · 由 Server worker 抢占并经 Agent 执行',
  // TaskDetailPage 返回任务中心链接
  'taskDetail.back': '← 任务中心',
  // TaskDetail 状态卡标签
  'taskDetail.status': '状态',
  // TaskDetail 尝试次数卡标签
  'taskDetail.attempts': '尝试次数',
  // TaskDetail 类型卡标签
  'taskDetail.type': '任务类型',
  // TaskDetail 下次重试卡标签
  'taskDetail.nextRetry': '下次重试',
  // TaskDetail/NewCluster 基本信息区标题
  'taskDetail.basic': '基本信息',
  // TaskDetail 基本信息表：任务 ID
  'taskDetail.id': '任务 ID',
  // TaskDetail 基本信息表：创建时间
  'taskDetail.created': '创建',
  // TaskDetail 基本信息表：开始时间
  'taskDetail.started': '开始',
  // TaskDetail 基本信息表：结束时间
  'taskDetail.finished': '结束',
  // TaskDetail 基本信息表：执行者（lease_owner）
  'taskDetail.owner': '执行者',
  // TaskDetail 错误信息行：错误码
  'taskDetail.errorCode': '错误码',
  // TaskDetail 错误信息行：错误详情
  'taskDetail.errorMessage': '错误信息',
  // TaskDetail/NewCluster 参数原文区标题
  'taskDetail.params': '任务参数',
  // TaskDetail 状态流转说明（ADR-25）
  'taskDetail.workflow': '状态流转：PENDING → RUNNING → SUCCEEDED / FAILED / CANCELED；瞬时错误进入 RETRYING（ADR-25）。',

  // New cluster wizard
  // NewCluster 页标题
  'new.title': '新建集群',
  // NewCluster 页说明：变更落异步工单
  'new.desc': '所有变更都落为异步工单，提交后到任务中心跟踪进度',
  // NewCluster 向导卡标题
  'new.wizard': '创建向导',
  // NewCluster 步骤计数（{current}/{total} 占位符）
  'new.step': '步骤 {current} / {total}',
  // NewCluster 步骤条：基本信息
  'new.step.basic': '基本信息',
  // NewCluster 步骤条：纳管模式
  'new.step.mode': '纳管模式',
  // NewCluster 步骤条：确认提交
  'new.step.confirm': '确认提交',
  // NewCluster 步骤1：集群名称标签
  'new.name': '集群名称（必填）',
  // NewCluster 步骤1：名称约束提示
  'new.nameHint': '名称在平台内唯一标识一个集群，最长 128 字符。',
  // NewCluster 步骤1：名称输入占位符
  'new.namePlaceholder': '如 ceph-prod-02',
  // NewCluster 步骤2：纳管模式标签
  'new.capability': '纳管模式',
  // NewCluster capability 选项：完全纳管
  'new.cap.managed': 'managed（平台完全纳管）',
  // NewCluster capability 选项：受限纳管
  'new.cap.limited': 'limited（受限纳管）',
  // NewCluster 步骤2：区分纳管模式与存储类型的说明
  'new.capNote': 'managed / limited 是后端的纳管模式，不是 RBD/RGW/CephFS 存储类型。',
  // NewCluster 步骤2：FSID 标签
  'new.fsid': 'FSID（可选，UUID）',
  // NewCluster 步骤2：FSID 占位符（留空自动生成）
  'new.fsidPlaceholder': '留空由 Agent 生成',
  // NewCluster 步骤2：AZ ID 标签
  'new.azid': '可用区 AZ ID（可选，UUID）',
  // NewCluster 步骤2：AZ ID 占位符（留空不绑定）
  'new.azidPlaceholder': '留空则不绑定',
  // NewCluster 步骤3确认表：集群名称行
  'new.confirm.name': '集群名称',
  // NewCluster 步骤3确认表：纳管模式行
  'new.confirm.capability': '纳管模式',
  // NewCluster 确认表 FSID 行（代码中未直接使用，保留兼容）
  'new.confirm.fsid': 'FSID',
  // NewCluster 确认表 AZ ID 行（代码中未直接使用，保留兼容）
  'new.confirm.azid': 'AZ ID',
  // NewCluster 确认表：执行方式行标签
  'new.confirm.execution': '执行方式',
  // NewCluster 确认表：执行方式说明（Agent/bootstrap）
  'new.confirm.executionValue': '异步工单 cluster.create，由 Agent 经 cephadm 完成 bootstrap',
  // NewCluster 确认表：空 FSID 显示"自动"
  'new.auto': '（自动）',
  // NewCluster 确认表：空 AZ ID 显示"不绑定"
  'new.unbound': '（不绑定）',
  // NewCluster 确认表底部：不直接建集群的说明（ADR-35）
  'new.note': '提交后返回 task_id，实际集群创建由 Agent 消费工单完成，本页不直接建集群（ADR-35）。',
  // NewCluster 上一步按钮
  'new.prev': '上一步',
  // NewCluster 下一步按钮
  'new.next': '下一步',
  // NewCluster 提交中按钮文案
  'new.submitting': '提交中…',
  // NewCluster 提交按钮文案
  'new.submit': '提交创建工单',

  // Login
  // Login 页标题
  'login.title': 'Winter 控制台',
  // Login 页副标题
  'login.subtitle': 'Ceph 存储管理平台 · 管理面登录',
  // Login 表单：用户名标签
  'login.username': '用户名',
  // Login 表单：口令标签
  'login.password': '口令',
  // Login 提交按钮
  'login.submit': '登录',
  // Login 提交中按钮文案
  'login.submitting': '登录中…',

  // Validation / error messages shown in UI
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
} as const

// Values are widened to string so other locales can translate them; only the
// key set is fixed. This keeps `satisfies Dict` a completeness check, not a
// literal-value check.
export type Dict = { [K in keyof typeof zhCN]: string }
export type TranslationKey = keyof Dict
