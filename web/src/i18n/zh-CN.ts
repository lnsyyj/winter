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
  'nav.group.global': '全局',
  'nav.group.ops': '运维',
  'nav.fleet': '集群状态总览',
  'nav.newCluster': '新建集群',
  'nav.dashboard': '运营看板',
  'nav.capacity': '容量摘要',
  'nav.tasks': '任务中心',
  'shell.tagline': 'Ceph 存储控制面',
  'shell.footer': 'v0.1 · 正式实现 · PostgreSQL',
  'shell.console': '控制台',
  'shell.currentCluster': '当前集群',
  'shell.allClusters': '全部集群',
  'shell.realBackend': '真实后端',
  'shell.signOut': '退出',
  'shell.language': '语言',

  // Common
  'common.refresh': '刷新',
  'common.cancel': '取消',
  'common.confirm': '确认',
  'common.loading': '加载中…',
  'common.retry': '重试',
  'common.unknown': '未知',
  'common.copyTrace': '点击复制，便于报障',
  'common.copy': '点击复制',
  'common.loadFailed': '加载失败：',
  'error.title': '页面渲染出错',
  'error.desc': '该页面发生未捕获错误，其他页面不受影响。可刷新重试。',
  'error.reload': '刷新页面',

  // Fleet
  'fleet.title': '集群状态总览',
  'fleet.desc': '全部 Ceph 集群一屏可见 · 数据来自后端 API',
  'fleet.total': '集群总数',
  'fleet.totalFoot': '全部已纳管集群',
  'fleet.health': '健康分布',
  'fleet.capability': 'Ceph 能力',
  'fleet.drift': '状态漂移',
  'fleet.driftFoot': '与 Ceph 实际状态不一致',
  'fleet.allCapability': '全部能力',
  'fleet.allHealth': '全部健康',
  'fleet.empty': '没有匹配的集群',
  'fleet.col.name': '集群名',
  'fleet.col.fsid': 'FSID',
  'fleet.col.capability': 'Ceph 能力',
  'fleet.col.health': '健康',
  'fleet.col.version': '版本',
  'fleet.col.drift': '状态漂移',
  'fleet.col.lastSync': '最近同步',
  'fleet.inSync': '一致',
  'fleet.cap.rbd': 'RBD（块）',
  'fleet.cap.rgw': 'RGW（对象）',
  'fleet.cap.cephfs': 'CephFS（文件）',

  // Dashboard
  'dash.title': '运营看板',
  'dash.desc': '当前范围的数字摘要与跳转入口 · 数据来自后端 API',
  'dash.clusters': '集群数',
  'dash.clustersFoot': '查看集群状态 →',
  'dash.tasks': '任务总数',
  'dash.tasksFoot': '去任务中心 →',
  'dash.queue': '队列深度',
  'dash.oldest': '最老任务',
  'dash.oldestFoot': '队列健康度',
  'dash.ownership': '数据归属',
  'dash.ownershipDesc': '集群健康 → 集群状态总览 · 任务执行 → 任务中心 · 队列状态 → 系统接口 /v1/system/queue。',
  'dash.note': '本页只做摘要导航，不展示明细列表。',

  // Capacity
  'cap.title': '容量摘要',
  'cap.desc': '按当前集群上下文汇总 Ceph 能力分布',
  'cap.scopeAll': '全部集群',
  'cap.scopeCurrent': '当前：{name}',
  'cap.unit': '个集群',
  'cap.overview': '集群健康概览',
  'cap.empty': '当前范围没有集群',
  'cap.col.cluster': '集群',
  'cap.col.capability': '能力',
  'cap.col.health': '健康',
  'cap.col.drift': '状态漂移',

  // Tasks
  'tasks.title': '任务中心',
  'tasks.desc': '平台自发起 Ceph 操作的执行记录 · 写操作先切到目标集群',
  'tasks.all': '全部任务',
  'tasks.allStatus': '全部状态',
  'tasks.empty': '没有匹配的任务',
  'tasks.detail': '详情',
  'tasks.col.id': '任务 ID',
  'tasks.col.type': '类型',
  'tasks.col.cluster': 'cluster_id',
  'tasks.col.status': '状态',
  'tasks.col.attempt': '尝试',
  'tasks.col.created': '发起时间',
  'tasks.detailTitle': '任务详情 · {id}',
  'tasks.detailLoadFailed': 'Failed to load task detail',
  'tasks.note': '重试/取消属于写操作，须先切换到目标集群后在对应功能页执行。',

  // Task detail
  'taskDetail.title': '任务详情',
  'taskDetail.desc': '异步工单执行状态 · 由 Server worker 抢占并经 Agent 执行',
  'taskDetail.back': '← 任务中心',
  'taskDetail.status': '状态',
  'taskDetail.attempts': '尝试次数',
  'taskDetail.type': '任务类型',
  'taskDetail.nextRetry': '下次重试',
  'taskDetail.basic': '基本信息',
  'taskDetail.id': '任务 ID',
  'taskDetail.created': '创建',
  'taskDetail.started': '开始',
  'taskDetail.finished': '结束',
  'taskDetail.owner': '执行者',
  'taskDetail.errorCode': '错误码',
  'taskDetail.errorMessage': '错误信息',
  'taskDetail.params': '任务参数',
  'taskDetail.workflow': '状态流转：PENDING → RUNNING → SUCCEEDED / FAILED / CANCELED；瞬时错误进入 RETRYING（ADR-25）。',

  // New cluster wizard
  'new.title': '新建集群',
  'new.desc': '所有变更都落为异步工单，提交后到任务中心跟踪进度',
  'new.wizard': '创建向导',
  'new.step': '步骤 {current} / {total}',
  'new.step.basic': '基本信息',
  'new.step.mode': '纳管模式',
  'new.step.confirm': '确认提交',
  'new.name': '集群名称（必填）',
  'new.nameHint': '名称在平台内唯一标识一个集群，最长 128 字符。',
  'new.namePlaceholder': '如 ceph-prod-02',
  'new.capability': '纳管模式',
  'new.cap.managed': 'managed（平台完全纳管）',
  'new.cap.limited': 'limited（受限纳管）',
  'new.capNote': 'managed / limited 是后端的纳管模式，不是 RBD/RGW/CephFS 存储类型。',
  'new.fsid': 'FSID（可选，UUID）',
  'new.fsidPlaceholder': '留空由 Agent 生成',
  'new.azid': '可用区 AZ ID（可选，UUID）',
  'new.azidPlaceholder': '留空则不绑定',
  'new.confirm.name': '集群名称',
  'new.confirm.capability': '纳管模式',
  'new.confirm.fsid': 'FSID',
  'new.confirm.azid': 'AZ ID',
  'new.confirm.execution': '执行方式',
  'new.confirm.executionValue': '异步工单 cluster.create，由 Agent 经 cephadm 完成 bootstrap',
  'new.auto': '（自动）',
  'new.unbound': '（不绑定）',
  'new.note': '提交后返回 task_id，实际集群创建由 Agent 消费工单完成，本页不直接建集群（ADR-35）。',
  'new.prev': '上一步',
  'new.next': '下一步',
  'new.submitting': '提交中…',
  'new.submit': '提交创建工单',

  // Login
  'login.title': 'Winter 控制台',
  'login.subtitle': 'Ceph 存储管理平台 · 管理面登录',
  'login.username': '用户名',
  'login.password': '口令',
  'login.submit': '登录',
  'login.submitting': '登录中…',

  // Validation / error messages shown in UI
  'validate.nameRequired': 'Cluster name is required',
  'validate.nameTooLong': 'Cluster name exceeds 128 characters',
  'validate.fsidInvalid': 'FSID must be a valid UUID',
  'validate.azidInvalid': 'AZ ID must be a valid UUID',
  'validate.submitFailed': 'Submit failed, please retry',
  'validate.signInFailed': 'Sign-in failed, please retry',
} as const

// Values are widened to string so other locales can translate them; only the
// key set is fixed. This keeps `satisfies Dict` a completeness check, not a
// literal-value check.
export type Dict = { [K in keyof typeof zhCN]: string }
export type TranslationKey = keyof Dict
