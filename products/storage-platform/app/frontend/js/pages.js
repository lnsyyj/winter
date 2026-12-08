/* ============ RENDER ============ */
function pctClass(v){return v>=90?'danger':v>=80?'warn':''}
function badgeStatus(s){
  if(s==='在线'||s==='正常'||s==='就绪'||s==='成功') return '<span class="badge b-ok"><span class="dot-s d-ok"></span>'+s+'</span>';
  if(s==='告警'||s==='警告'||s==='不可达'||s==='失败') return '<span class="badge b-danger"><span class="dot-s d-danger"></span>'+s+'</span>';
  if(s==='创建中') return '<span class="badge b-warn"><span class="dot-s d-warn"></span>'+s+'</span>';
  return '<span class="badge b-gray">'+s+'</span>';
}
function bar(v){return `<div class="bar" style="display:inline-block;width:80px;vertical-align:middle"><i class="${pctClass(v)}" style="width:${v}%"></i></div> <span style="font-size:12px;color:${v>=90?'var(--danger)':v>=80?'var(--warn)':'var(--muted)'}">${v}%</span>`}

function enterCluster(id){
  const b=CLUSTERS.find(x=>x.cluster===id)||CLUSTERS[0];
  currentRegion=b.region;document.getElementById('regionSelect').value=currentRegion;fillZones();
  currentZone=b.zone;document.getElementById('zoneSelect').value=currentZone;fillClusters();
  currentCluster=id;document.getElementById('clusterSelect').value=id;
  refreshScope();showPage('cluster-settings');toast('已进入集群：'+b.name);
}
function renderFleet(){
  const alertMap={prod:2,backup:1,test:0};
  const health=b=>b.status==='不可达'?'HEALTH_ERR':b.used>=85?'HEALTH_WARN':'HEALTH_OK';
  const pill=h=>h==='HEALTH_OK'?'<span class="badge b-ok">HEALTH_OK</span>':h==='HEALTH_WARN'?'<span class="badge b-warn">HEALTH_WARN</span>':'<span class="badge b-danger">HEALTH_ERR</span>';
  const list=CLUSTERS;
  const errs=list.filter(b=>health(b)==='HEALTH_ERR').length;
  const warns=list.filter(b=>health(b)==='HEALTH_WARN').length;
  const oks=list.length-errs-warns;
  const cap=Math.round(list.reduce((a,b)=>a+parseFloat(b.cap),0));
  const alerts=Object.values(alertMap).reduce((a,b)=>a+b,0);
  document.getElementById('fleetStats').innerHTML=`
    <div class="card stat"><div class="stat-label">集群总数</div><div class="stat-val">${list.length}</div><div class="stat-foot">${HIERARCHY['r-north'].name} / ${HIERARCHY['r-east'].name}</div></div>
    <div class="card stat"><div class="stat-label">健康分布</div><div class="stat-val" style="color:var(--ok)">${oks} <span style="font-size:14px;color:var(--muted)">OK</span></div><div class="stat-foot"><span style="color:var(--warn)">${warns} WARN</span> · <span style="color:var(--danger)">${errs} ERR</span></div></div>
    <div class="card stat" style="cursor:pointer" onclick="showPage('resources')"><div class="stat-label">总容量 <span style="margin-left:auto">→</span></div><div class="stat-val">${cap} <span style="font-size:14px;color:var(--muted)">TiB</span></div><div class="stat-foot">容量明细见资源管理 →</div></div>
    <div class="card stat" style="cursor:pointer" onclick="showPage('alerts')"><div class="stat-label">活跃告警 <span style="margin-left:auto">→</span></div><div class="stat-val" style="color:var(--danger)">${alerts}</div><div class="stat-foot">去告警中心 →</div></div>`;
  document.getElementById('fleetTable').innerHTML=list.map(b=>`
    <tr><td><b>${b.name}</b><div style="font-size:11px;color:var(--muted)">${b.id}</div></td>
    <td>${HIERARCHY[b.region]?.name||'—'} / ${HIERARCHY[b.region]?.zones[b.zone]?.name||'—'}</td>
    <td><span class="badge ${b.type==='Ceph RBD'?'b-info':b.type==='Ceph RGW'?'b-ok':'b-warn'}">${b.type}</span></td>
    <td>${pill(health(b))}</td><td style="font-size:12px">${b.ver}</td>
    <td><button class="btn btn-sm" onclick="showPage('osds')">查看 →</button></td>
    <td><button class="btn btn-sm" onclick="showPage('resources')">${b.used}% →</button></td>
    <td><button class="btn btn-sm" onclick="showPage('alerts')">查看 →</button></td>
    <td><button class="btn btn-sm" onclick="enterCluster('${b.cluster}')">进入</button></td></tr>`).join('');
}
function renderDashboard(){
  const scopedCaps=[...POOLS,...VOLUMES,...BUCKETS,...SHARES].filter(inScope);
  const scopedClusters=CLUSTERS.filter(inScope);
  const totalCap=scopedCaps.reduce((a,x)=>a+parseFloat(x.total),0);
  const usedCap=scopedCaps.reduce((a,x)=>a+parseFloat(x.total)*x.used/100,0);
  const pct=totalCap?Math.round(usedCap/totalCap*100):0;
  const running=TASKS.filter(t=>t.status==='running').length;
  // 只写摘要数字，不渲染任何列表/图表（铁律 2）
  document.getElementById('dashScope').textContent=scopeLabel();
  document.getElementById('dashClusterCount').textContent=scopedClusters.length;
  document.getElementById('dashCapPct').innerHTML=`${pct}<span style="font-size:14px;color:var(--muted)">%</span>`;
  document.getElementById('dashRunningTasks').textContent=running;
}
let resTab='pool';
function switchResTab(t){
  resTab=t;
  document.querySelectorAll('[data-tab]').forEach(x=>x.classList.toggle('active',x.dataset.tab===t));
  document.getElementById('resTh1').textContent='名称';
  document.getElementById('resTh2').textContent='资源类型';
  renderResources();
}
function renderResources(){
  if(currentCluster==='all'){
    document.getElementById('resTable').innerHTML=`<tr><td colspan="7"><div class="empty">请先选择 Cluster</div></td></tr>`;
    return;
  }
  const d=resTab==='pool'?POOLS:resTab==='volume'?VOLUMES:resTab==='bucket'?BUCKETS:resTab==='share'?SHARES:QUOTAS;
  const list=d.filter(inScope);
  document.getElementById('resTable').innerHTML=list.length?list.map(x=>`
    <tr><td><span class="link" onclick="toast('详情：${x.name}（原型简化）')">${x.name}</span><div style="font-size:11px;color:var(--muted)">${x.id}</div></td>
    <td>${x.storageType}</td><td>${x.total} / ${Math.round(parseFloat(x.total)*x.used/100)} TiB</td>
    <td>${bar(x.used)}</td><td>${badgeStatus(x.status)}</td><td>${x.cluster}</td>
    <td><button class="btn btn-sm" onclick="toast('详情：${x.name}')">详情</button>${resTab==='volume'?' <button class="btn btn-sm" onclick="toast(\'已创建快照任务（原型）\')">快照</button>':''}</td></tr>`).join('')
    :`<tr><td colspan="7"><div class="empty">当前集群下无资源</div></td></tr>`;
}
function renderServerMgmt(){
  const list=SERVERS.filter(inServerScope);
  document.getElementById('serverMgmtTable').innerHTML=list.length?list.map(s=>`
    <tr><td><b>${s.name}</b><div style="font-size:11px;color:var(--muted)">${s.assetId} · ${s.model}</div></td>
    <td style="font-family:monospace;font-size:12px">${s.ip}</td>
    <td style="font-size:12px">${s.cpuModel}<div style="font-size:11px;color:var(--muted)">${s.cpuFreq} · ${s.cpuSockets} 插槽</div></td>
    <td>${s.memTotal}<div style="font-size:11px;color:var(--muted)">${s.memModel}</div></td>
    <td style="font-size:12px">${s.diskBrief}</td>
    <td style="font-size:12px">${s.nicCount} × ${s.nicSpeed}</td>
    <td style="font-size:12px">5.14.0-503.el9</td>
    <td>${s.agent==='在线'?'<span class="badge b-ok">在线</span>':'<span class="badge b-gray">离线</span>'}</td>
    <td><button class="btn btn-sm" onclick="openServerDetail('${s.name}')">详情</button></td></tr>`).join('')
    :`<tr><td colspan="9"><div class="empty">当前 Region / Zone 无服务器</div></td></tr>`;
}
function renderOSDs(){
  if(currentCluster==='all'){
    document.getElementById('osdTable').innerHTML=`<tr><td colspan="8"><div class="empty">请先选择 Cluster</div></td></tr>`;
    return;
  }
  const list=OSDS.filter(inScope);
  document.getElementById('osdTable').innerHTML=list.map(o=>`
    <tr><td><b>osd.${o.id}</b></td><td>${o.host}</td><td style="font-family:monospace;font-size:12px">${o.disk}</td>
    <td>${o.cap}</td><td>${o.in?'<span class="badge b-ok">in</span>':'<span class="badge b-warn">out</span>'} / ${o.up?'<span class="badge b-ok">up</span>':'<span class="badge b-danger">down</span>'}</td>
    <td>${o.weight}</td><td>${bar(o.used)}</td>
    <td><button class="btn btn-sm" onclick="toast('osd.${o.id} ${o.in?'标记 out':'标记 in'}（原型）')">${o.in?'mark out':'mark in'}</button>
        <button class="btn btn-sm" onclick="toast('调整 osd.${o.id} 权重（原型）')">权重</button>
        ${o.in?'<button class="btn btn-sm btn-danger" onclick="toast(\'删除 osd.'+o.id+'：需二次确认（原型）\')">删除</button>':''}</td></tr>`).join('');
}
let taskFilter='all';
function switchTaskTab(t){
  taskFilter=t;
  document.querySelectorAll('[data-tt]').forEach(x=>x.classList.toggle('active',x.dataset.tt===t));
  renderTasks();
}
function taskStatus(s){
  return s==='running'?'<span class="badge b-info"><span class="dot-s d-ok" style="background:var(--primary)"></span>进行中</span>'
    :s==='done'?'<span class="badge b-ok">成功</span>'
    :'<span class="badge b-danger">失败</span>';
}
function taskRow(t,withBtn=true){
  return `<tr><td class="link" onclick="openTask('${t.id}')">${t.id}</td><td>${t.type}</td><td>${t.target}</td>
    <td><span class="badge b-gray">${t.cluster||'—'}</span></td>
    <td>${taskStatus(t.status)}</td><td>${bar(t.progress)}</td><td>${t.user}</td><td>${t.time}</td>
    ${withBtn?`<td><button class="btn btn-sm" onclick="openTask('${t.id}')">详情</button></td>`:''}</tr>`;
}
function renderTasks(){
  const d=TASKS.filter(t=>taskFilter==='all'||(taskFilter==='running'&&t.status==='running')||(taskFilter==='failed'&&t.status==='failed')||(taskFilter==='done'&&t.status==='done'));
  document.getElementById('taskTable').innerHTML=d.length?d.map(t=>taskRow(t)).join(''):`<tr><td colspan="8"><div class="empty">无任务</div></td></tr>`;
}
function renderAudit(){
  const q=(document.getElementById('auditSearch')?.value||'').toLowerCase();
  const d=AUDIT.filter(a=>!q||Object.values(a).some(v=>String(v).toLowerCase().includes(q)));
  document.getElementById('auditTable').innerHTML=d.map(a=>`
    <tr><td style="font-family:monospace;font-size:12px">${a.time}</td><td>${a.user}</td><td>${a.op}</td>
    <td class="link" onclick="toast('资源详情（原型简化）')">${a.res}</td>
    <td>${a.result==='成功'?'<span class="badge b-ok">成功</span>':'<span class="badge b-danger">失败</span>'}</td>
    <td style="font-family:monospace;font-size:11px;color:var(--muted)">${a.trace}</td>
    <td><button class="btn btn-sm" onclick="toast('审计详情抽屉（原型简化）')">详情</button></td></tr>`).join('');
}

