/* ============ MODALS ============ */
let toastTimer;
function toast(msg){
  const el=document.getElementById('toast'); el.textContent=msg; el.classList.add('show');
  clearTimeout(toastTimer); toastTimer=setTimeout(()=>el.classList.remove('show'),2400);
}
function openWizard(type){
  wizType=type; wizStep=0; renderWizard();
  document.getElementById('wizardMask').classList.add('show');
}
function closeWizard(){document.getElementById('wizardMask').classList.remove('show')}
function renderWizard(){
  const steps=WIZARDS[wizType]||WIZ_IMPORT;
  document.getElementById('wizTitle').textContent=WIZ_TITLES[wizType]||'向导';
  document.getElementById('wizSteps').innerHTML=steps.map((s,i)=>`
    <div class="step ${i<wizStep?'done':i===wizStep?'active':''}">
      <div class="step-num">${i<wizStep?'✓':i+1}</div><div class="step-label">${s.title}</div>
      ${i<steps.length-1?'<div class="step-line"></div>':''}
    </div>`).join('');
  document.getElementById('wizBody').innerHTML=steps[wizStep].html;
  document.getElementById('wizPrev').style.display=wizStep>0?'inline-flex':'none';
  document.getElementById('wizNext').textContent=wizStep===steps.length-1?'完成':'下一步';
}
function wizNext(){
  const steps=WIZARDS[wizType]||WIZ_IMPORT;
  if(wizStep<steps.length-1){wizStep++;renderWizard()}
  else{
    closeWizard();
    const msg={import:'纳管任务已提交，可在任务中心查看',volume:'创建任务已提交，任务 ID：T-2842',
      cluster:'集群创建任务已提交（cephadm），任务 ID：T-2843',addserver:'节点加入任务已提交，任务 ID：T-2844'};
    toast(msg[wizType]||'任务已提交');
  }
}
function wizPrev(){if(wizStep>0){wizStep--;renderWizard()}}
function jumpToTaskCluster(cluster,action){
  closeDrawer();
  const sel=document.getElementById('clusterSelect');
  if(sel.querySelector(`option[value="${cluster}"]`)){
    sel.value=cluster; onClusterChange();
  } else {
    document.getElementById('regionSelect').value='all'; onRegionChange();
    sel.value=cluster; onClusterChange();
  }
  showPage(action==='retry'?'resources':'tasks');
  toast('已切换到集群 '+cluster+'，写操作请在对应功能页执行（原型）');
}
function openTask(id){
  const t=TASKS.find(x=>x.id===id)||TASKS[0];
  document.getElementById('drawerTitle').textContent='任务详情 · '+t.id;
  const steps=[
    {cls:'ok',title:'接收任务',meta:t.time+' · 调度器'},
    {cls:'ok',title:'参数校验',meta:'通过 · 3 项参数'},
    {cls:t.status==='failed'?'fail':'ok',title:t.type,meta:t.status==='failed'?'失败：目标资源不可达':'执行成功'},
    {cls:t.status==='running'?'run':t.status==='done'?'ok':'gray',title:'结果确认',meta:t.status==='running'?'等待中':t.status==='done'?'已确认':'已跳过'},
  ];
  document.getElementById('drawerBody').innerHTML=`
    <div class="card" style="box-shadow:none;margin-bottom:16px"><div class="card-body">
      <table><tbody>
        <tr><td style="color:var(--muted);width:90px">类型</td><td>${t.type}</td></tr>
        <tr><td style="color:var(--muted)">目标资源</td><td>${t.target}</td></tr>
        <tr><td style="color:var(--muted)">状态</td><td>${taskStatus(t.status)}</td></tr>
        <tr><td style="color:var(--muted)">发起人</td><td>${t.user}</td></tr>
        <tr><td style="color:var(--muted)">创建时间</td><td>2026-${t.time}</td></tr>
      </tbody></table>
    </div></div>
    <div style="font-weight:600;margin-bottom:14px">执行时间线</div>
    <div class="timeline">${steps.map(s=>`<div class="tl-item ${s.cls}"><div class="tl-dot"></div><div class="tl-title">${s.title}</div><div class="tl-meta">${s.meta}</div></div>`).join('')}</div>
    <div style="font-weight:600;margin:16px 0 10px">任务日志</div>
    <pre style="background:#0f172a;color:#94a3b8;padding:14px;border-radius:8px;font-size:11px;line-height:1.7;overflow:auto;max-height:180px;font-family:Consolas,Monaco,monospace">[10:32:01] INFO  接收任务 ${t.id}
[10:32:02] INFO  参数校验通过
[10:32:03] INFO  开始执行 ${t.type}
[10:32:04] INFO  连接集群 ${t.cluster}:6789
[10:32:05] ${t.status==='failed'?'ERROR 目标资源不可达':'INFO  操作完成'}
[10:32:06] INFO  写入审计 trace_id=a1b2c3d4</pre>
    <div style="font-size:11px;color:var(--muted);margin-top:6px">此处展示 Ceph 集群层任务日志。deploy/ 的 ansible 部署由运维在后台人工执行，平台不接入其日志。</div>
    <div style="display:flex;gap:10px;margin-top:16px">
      <button class="btn" onclick="jumpToTaskCluster('${t.cluster}','retry')">↻ 切换集群后重试</button>
      <button class="btn btn-danger" onclick="jumpToTaskCluster('${t.cluster}','cancel')">切换集群后取消</button>
    </div>`;
  document.getElementById('drawer').classList.add('show');
  document.getElementById('drawerMask').classList.add('show');
}
function openServerDetail(name){
  const s=SERVERS.find(x=>x.name===name)||SERVERS[0];
  const oct=s.ip.split('.').pop();
  const macTail=Number(oct).toString(16).padStart(2,'0');
  const sysDisk='/boot 1 GiB (xfs) · / 100 GiB (xfs) · swap 4 GiB';
  const lvm='VG system → LV root 100 GiB · LV var 40 GiB · 数据盘未分配';
  const segs=['192.168.101','10.10.101','172.16.101','192.168.201'];
  const nics=[];
  for(let i=1;i<=s.nicCount;i++){
    nics.push({name:'eth'+(i-1),mac:`52:54:00:0a:0${i}:${macTail}`,ip:`${segs[i-1]||'192.168.202'}.${oct}`,gw:i===1?'192.168.101.1':'—'});
  }
  const row=(k,v)=>`<tr><td style="color:var(--muted);width:112px">${k}</td><td>${v}</td></tr>`;
  const sec=(title,body)=>`<div style="font-weight:600;margin:18px 0 10px">${title}</div><div class="card" style="box-shadow:none"><div class="card-body" style="padding:0"><table><tbody>${body}</tbody></table></div></div>`;
  document.getElementById('drawerTitle').textContent='服务器详情 · '+s.name;
  document.getElementById('drawerBody').innerHTML=
    sec('资产标识',row('主机名',s.name)+row('资产编号',s.assetId)+row('序列号',s.sn)+row('厂商',s.vendor)+row('机型',s.model)+row('用途',s.usage)+row('管理 IP',`<span style="font-family:monospace">${s.ip}</span>`)+row('操作系统',s.os)+row('内核版本',s.kernel))+
    sec('CPU',row('型号',s.cpuModel)+row('主频',s.cpuFreq)+row('插槽数',s.cpuSockets)+row('每槽核数',s.coresPerSocket)+row('逻辑线程',s.threads)+row('架构',s.arch))+
    sec('内存',row('型号',s.memModel)+row('总容量',s.memTotal)+row('单条配置',s.memDetail)+row('插槽数',s.memSlots)+row('已用插槽',s.memUsed)+row('频率',s.memFreq)+row('ECC','是'))+
    sec('存储',row('磁盘数量',s.diskCount+' 块')+row('硬盘型号',s.diskModel)+row('容量 / 配置',s.diskSpec)+row('系统盘分区',sysDisk)+row('LVM',lvm))+
    sec('网络',row('物理网卡数量',s.nicCount+' 块')+row('网卡型号',s.nicModel)+row('端口速率',s.nicSpeed)+nics.map(n=>row(n.name,`MAC ${n.mac} · IP ${n.ip} · 网关 ${n.gw}`)).join(''))+
    sec('采集信息',row('Agent',s.agent==='在线'?'<span class="badge b-ok">在线</span>':'<span class="badge b-gray">离线</span>')+row('采集时间','2026-12-05 10:42:18'))+
    `<div class="hint" style="margin-top:14px">台账只登记静态硬件规格；运行指标请在监控面板查看。</div>`;
  document.getElementById('drawer').classList.add('show');
  document.getElementById('drawerMask').classList.add('show');
}
function closeDrawer(){
  document.getElementById('drawer').classList.remove('show');
  document.getElementById('drawerMask').classList.remove('show');
}
function goResource(id){showPage('resources');toast('已定位到资源：'+id)}

