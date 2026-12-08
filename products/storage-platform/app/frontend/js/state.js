/* ============ STATE ============ */
let wizType='import', wizStep=0;
const WIZ_IMPORT=[
  {title:'基本信息',html:`<div class="field"><label>集群名称 <span class="req">*</span></label><input class="input" placeholder="如 ceph-prod-02" value="ceph-prod-02"></div>
    <div class="field"><label>Ceph 能力 <span class="req">*</span></label><select class="select2" onchange="toast('能力切换：资源模型将随之变化（原型）')"><option>Ceph RBD（块）</option><option>Ceph RGW（对象）</option><option>CephFS（文件）</option></select></div>
    <div class="field"><label>所属 Region / Zone <span class="req">*</span></label><select class="select2"><option>华北 Region / 华北一区</option><option>华北 Region / 华北二区</option><option>华东 Region / 华东一区</option></select></div>`},
  {title:'接入方式',html:`<div class="field"><label>接入地址 <span class="req">*</span></label><input class="input" placeholder="IP:PORT 或 URL" value="192.168.101.60:6789"></div>
    <div class="field"><label>认证方式</label><select class="select2"><option>密钥文件</option><option>账号密码</option><option>免认证</option></select></div>
    <div class="field"><label>凭据</label><input class="input" placeholder="加密存储，不明文展示" value="••••••••••••"></div>`},
  {title:'连通性校验',html:`<div style="text-align:center;padding:30px 0">
    <div style="font-size:36px;color:var(--ok)">✓</div>
    <div style="font-size:15px;font-weight:600;margin:10px 0">校验通过</div>
    <div style="color:var(--muted);font-size:12px;line-height:2">API 可达：✓ &nbsp; 认证成功：✓<br>版本读取：17.2.6 &nbsp; 容量读取：✓</div>
  </div>`},
  {title:'完成',html:`<div style="text-align:center;padding:30px 0">
    <div style="font-size:36px;color:var(--primary)">◈</div>
    <div style="font-size:15px;font-weight:600;margin:10px 0">准备就绪</div>
    <div style="color:var(--muted);font-size:12px">将纳管 <b>ceph-prod-02</b>，采集周期 5 分钟。<br>纳管后可在总览看到其容量与健康状态。</div>
  </div>`},
];
const WIZ_VOLUME=[
  {title:'选择存储池',html:`<div class="field"><label>目标存储池 <span class="req">*</span></label><select class="select2"><option>pool-ceph-b (剩余 30 TiB)</option><option>pool-ceph-a (剩余 7 TiB · 告警)</option></select></div>
    <div class="field"><label>所属集群</label><input class="input" value="ceph-prod" readonly style="background:#f8fafc"></div>`},
  {title:'镜像配置',html:`<div class="field"><label>镜像名称 <span class="req">*</span></label><input class="input" placeholder="如 newdata" value="newdata"></div>
    <div class="field"><label>容量 <span class="req">*</span></label><input class="input" value="2" style="display:inline-block;width:120px"> <span style="color:var(--muted)">TiB</span></div>
    <div class="field"><label>描述</label><textarea class="textarea" rows="2" placeholder="可选">业务数据镜像</textarea></div>`},
  {title:'预览参数',html:`<div style="background:#f8fafc;border-radius:8px;padding:16px;font-size:13px;line-height:2.2">
    <div>存储池：<b>pool-ceph-b</b></div><div>镜像名称：<b>newdata</b></div>
    <div>容量：<b>2 TiB</b></div><div>集群：<b>ceph-prod</b></div>
    <div>操作类型：<b>创建 RBD 镜像</b></div>
  </div><div class="hint" style="margin-top:10px">提交后将生成异步任务，可在任务中心跟踪进度。</div>`},
  {title:'完成',html:`<div style="text-align:center;padding:30px 0"><div style="font-size:36px;color:var(--ok)">✓</div>
    <div style="font-size:15px;font-weight:600;margin:10px 0">任务已提交</div>
    <div style="color:var(--muted);font-size:12px">任务 ID：T-2842<br>可在任务中心查看步骤时间线与实时日志。</div></div>`},
];

const WIZ_CLUSTER=[
  {title:'位置与命名',html:`<div class="field"><label>Region <span class="req">*</span></label><select class="select2"><option>华北 Region</option><option>华东 Region</option></select></div>
    <div class="field"><label>Zone <span class="req">*</span></label><select class="select2"><option>华北一区</option><option>华北二区</option></select></div>
    <div class="field"><label>集群名称 <span class="req">*</span></label><input class="input" value="ceph-new-01"></div>`},
  {title:'Ceph 能力',html:`<div class="field"><label>能力 <span class="req">*</span></label><select class="select2"><option>Ceph RBD（块）</option><option>Ceph RGW（对象）</option><option>CephFS（文件）</option></select></div>
    <div class="field"><label>Ceph 版本</label><select class="select2"><option>17.2.6 quincy</option><option>18.2.x reef</option></select></div>
    <div class="field"><label>副本数</label><select class="select2"><option>3（默认）</option><option>2（测试环境）</option></select></div>`},
  {title:'选择服务器',html:`<div style="font-size:12px;color:var(--muted);margin-bottom:10px">勾选要加入集群的服务器（需已完成 OS 初始化）</div>
    <label style="display:block;padding:8px;border:1px solid var(--line);border-radius:6px;margin-bottom:6px"><input type="checkbox" checked> node-01　192.168.101.11　8C/64G</label>
    <label style="display:block;padding:8px;border:1px solid var(--line);border-radius:6px;margin-bottom:6px"><input type="checkbox" checked> node-02　192.168.101.12　8C/64G</label>
    <label style="display:block;padding:8px;border:1px solid var(--line);border-radius:6px"><input type="checkbox" checked> node-03　192.168.101.13　8C/64G</label>`},
  {title:'前置检查',html:`<div style="text-align:center;padding:30px 0">
    <div style="font-size:36px;color:var(--ok)">✓</div><div style="font-size:15px;font-weight:600;margin:10px 0">全部检查通过</div>
    <div style="color:var(--muted);font-size:12px;line-height:2">OS 基线 ✓　时钟同步 ✓　内核参数 ✓<br>网络连通 ✓　磁盘可用 ✓　端口空闲 ✓</div>
  </div>`},
  {title:'配置确认',html:`<div style="background:#f8fafc;border-radius:8px;padding:16px;font-size:13px;line-height:2.2">
    <div>集群名：<b>ceph-new-01</b>　位置：<b>华北 / 华北一区</b></div>
    <div>能力：<b>Ceph RBD</b>　版本：<b>17.2.6</b>　副本数：<b>3</b></div>
    <div>服务器：<b>3 台</b>　执行方式：<b>平台直接调 cephadm</b></div>
  </div>`},
  {title:'部署执行',html:`<div style="padding:20px 0">
    <div style="font-size:13px;margin-bottom:14px">正在通过 cephadm 部署…</div>
    <div class="timeline">
      <div class="tl-item ok"><div class="tl-dot"></div><div class="tl-title">bootstrap 初始化</div><div class="tl-meta">完成 · 3s</div></div>
      <div class="tl-item ok"><div class="tl-dot"></div><div class="tl-title">部署 monitor / mgr</div><div class="tl-meta">完成 · 18s</div></div>
      <div class="tl-item run"><div class="tl-dot"></div><div class="tl-title">部署初始 OSD</div><div class="tl-meta">进行中 · 2/3</div></div>
    </div></div>`},
  {title:'验收',html:`<div style="text-align:center;padding:30px 0"><div style="font-size:36px;color:var(--ok)">✓</div>
    <div style="font-size:15px;font-weight:600;margin:10px 0">集群创建完成</div>
    <div style="color:var(--muted);font-size:12px">HEALTH_OK · 3 monitor · 3 OSD in/up<br>可在集群状态总览与 OSD 管理中查看。</div></div>`},
];
const WIZ_ADDSERVER=[
  {title:'选择服务器',html:`<div class="field"><label>主机 <span class="req">*</span></label><select class="select2"><option>node-06（192.168.101.16）</option><option>node-07（192.168.101.17）</option></select></div>
    <div class="field"><label>加入角色</label><select class="select2"><option>OSD 节点</option><option>monitor</option></select></div>`},
  {title:'前置检查',html:`<div style="text-align:center;padding:30px 0"><div style="font-size:36px;color:var(--ok)">✓</div>
    <div style="font-size:15px;font-weight:600;margin:10px 0">检查通过</div><div style="color:var(--muted);font-size:12px">OS ✓ 时钟 ✓ 磁盘 ✓ 网络 ✓</div></div>`},
  {title:'完成',html:`<div style="text-align:center;padding:30px 0"><div style="font-size:36px;color:var(--primary)">▣</div>
    <div style="font-size:15px;font-weight:600;margin:10px 0">准备加入集群</div>
    <div style="color:var(--muted);font-size:12px">将经 cephadm 加入 node-06 并部署 OSD。</div></div>`},
];
const WIZARDS={import:WIZ_IMPORT,volume:WIZ_VOLUME,cluster:WIZ_CLUSTER,addserver:WIZ_ADDSERVER};
const WIZ_TITLES={import:'纳管已有集群',volume:'创建 RBD 镜像',cluster:'新建集群',addserver:'添加服务器'};

