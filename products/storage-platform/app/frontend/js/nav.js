/* ============ NAV ============ */
const PAGE_NAMES={fleet:'集群状态总览',dashboard:'运营看板','cluster-settings':'集群设置',servers:'服务器管理',osds:'OSD 管理',resources:'资源管理',snapshots:'快照与备份',monitor:'监控面板',tasks:'任务中心',alerts:'告警中心',audit:'审计日志',users:'用户与角色',settings:'系统设置'};
let currentRegion='all',currentZone='all',currentCluster='all';
/* 按 Region / Zone / Cluster 三级过滤任意资源 */
function inScope(x){
  if(currentCluster!=='all') return x.cluster===currentCluster;
  if(currentZone!=='all') return x.zone===currentZone;
  if(currentRegion!=='all') return x.region===currentRegion;
  return true;
}
/* 服务器资产是系统级视图：只按 Region / Zone 过滤，不受 Ceph Cluster 选择影响 */
function inServerScope(x){
  if(currentZone!=='all') return x.zone===currentZone;
  if(currentRegion!=='all') return x.region===currentRegion;
  return true;
}
function scopeLabel(){
  const r=currentRegion==='all'?'全部 Region':HIERARCHY[currentRegion].name;
  const z=currentZone==='all'?'': ' / '+HIERARCHY[currentRegion].zones[currentZone]?.name;
  const c=currentCluster==='all'?'': ' / '+currentCluster;
  return r+z+c;
}
function refreshScope(){
  document.getElementById('monitorCluster').textContent=currentCluster==='all'?(currentZone==='all'?(currentRegion==='all'?'全部集群':HIERARCHY[currentRegion].name):HIERARCHY[currentRegion].zones[currentZone]?.name):currentCluster;
  document.getElementById('gfCluster').textContent=document.getElementById('monitorCluster').textContent;
  renderResources();renderServerMgmt();renderOSDs();renderDashboard();updateClusterContext();
}
function updateClusterContext(){
  const has=currentCluster!=='all';
  const name=CLUSTERS.find(c=>c.cluster===currentCluster)?.name||currentCluster;
  ['ctx-resources','ctx-snapshots','ctx-osds','ctx-cluster-settings-name'].forEach(id=>{const el=document.getElementById(id);if(el)el.textContent=has?name:'未选择 Cluster';});
  const badge=document.getElementById('ctx-cluster-settings');if(badge)badge.textContent=has?name:'未选择 Cluster';
  ['gate-resources','gate-snapshots','gate-osds'].forEach(id=>{const el=document.getElementById(id);if(el)el.style.display=has?'none':'block';});
  const snap=document.getElementById('snapContent');if(snap)snap.style.display=has?'block':'none';
  const tabs=document.querySelector('#page-resources .tabs');if(tabs)tabs.style.display=has?'flex':'none';
  const btn=document.getElementById('createImageBtn');if(btn)btn.disabled=!has;
  const policy=document.getElementById('snapshotPolicyBtn');if(policy)policy.disabled=!has;
}
function fillZones(){
  const zs=document.getElementById('zoneSelect');
  zs.innerHTML='<option value="all">全部 Zone</option>';
  if(currentRegion!=='all') for(const [k,v] of Object.entries(HIERARCHY[currentRegion].zones)) zs.innerHTML+=`<option value="${k}">${v.name}</option>`;
  zs.value='all'; currentZone='all'; fillClusters();
}
function fillClusters(){
  const cs=document.getElementById('clusterSelect');
  cs.innerHTML='<option value="all">全部 Cluster</option>';
  const regions=currentRegion==='all'?Object.keys(HIERARCHY):[currentRegion];
  for(const r of regions){
    const zones=currentZone==='all'?Object.keys(HIERARCHY[r].zones):[currentZone];
    for(const z of zones) for(const [k,v] of Object.entries(HIERARCHY[r].zones[z]?.clusters||{})) cs.innerHTML+=`<option value="${k}">${v}</option>`;
  }
  cs.value='all'; currentCluster='all';
}
function onRegionChange(){
  currentRegion=document.getElementById('regionSelect').value;
  fillZones(); refreshScope(); toast('范围：'+scopeLabel());
}
function onZoneChange(){
  currentZone=document.getElementById('zoneSelect').value;
  fillClusters(); refreshScope(); toast('范围：'+scopeLabel());
}
function onClusterChange(){
  currentCluster=document.getElementById('clusterSelect').value;
  refreshScope(); toast('范围：'+scopeLabel());
}
function initScope(){
  const rs=document.getElementById('regionSelect');
  for(const [k,v] of Object.entries(HIERARCHY)) rs.innerHTML+=`<option value="${k}">${v.name}</option>`;
  fillZones(); refreshScope();
}
function showPage(name){
  document.querySelectorAll('.page').forEach(p=>p.classList.remove('active'));
  document.getElementById('page-'+name)?.classList.add('active');
  document.querySelectorAll('.nav-item').forEach(n=>n.classList.toggle('active',n.dataset.page===name));
  document.getElementById('crumb').innerHTML='控制台 / <b>'+(PAGE_NAMES[name]||name)+'</b>';
  const fleet=name==='fleet';
  const rs=document.getElementById('regionSelect'),zs=document.getElementById('zoneSelect'),cs=document.getElementById('clusterSelect');
  if(rs){rs.disabled=fleet;rs.title=fleet?'集群状态总览展示全部集群，不受范围选择影响':'Region';}
  if(zs){zs.disabled=fleet;zs.title=fleet?'集群状态总览展示全部集群，不受范围选择影响':'Zone';}
  if(cs){cs.disabled=fleet||name==='servers';cs.title=fleet?'集群状态总览展示全部集群，不受范围选择影响':name==='servers'?'服务器管理为系统级视图，不使用 Ceph 集群过滤':'Cluster';}
  if(location.hash!=='#'+name) history.replaceState(null,'','#'+name);
  window.scrollTo(0,0);
}
window.addEventListener('hashchange',()=>{
  const n=location.hash.replace('#','');
  if(PAGE_NAMES[n]) showPage(n);
});
document.getElementById('nav').addEventListener('click',e=>{
  const item=e.target.closest('.nav-item'); if(item) showPage(item.dataset.page);
});

