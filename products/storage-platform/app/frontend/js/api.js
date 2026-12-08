/* ============ DEMO API CLIENT ============ */
const API_BASE='http://127.0.0.1:18081/v1';
const DEMO_MODE=true;
async function apiGet(path){
  try{
    const res=await fetch(API_BASE+path,{headers:{'Accept':'application/json'}});
    if(!res.ok) throw new Error('HTTP '+res.status);
    return await res.json();
  }catch(e){
    console.warn('[demo] API unavailable:',e.message);
    return null;
  }
}
function capMap(c){return c==='RBD'?'Ceph RBD':c==='RGW'?'Ceph RGW':'CephFS';}
function clusterFromAPI(x){
  return {id:x.id,name:x.name,type:capMap(x.capability),addr:x.fsid||'—',cap:x.total_tib+' TiB',
    used:x.used_pct,status:x.health==='HEALTH_ERR'?'不可达':'在线',ver:'Ceph '+x.ceph_version,
    cluster:x.name,region:x.region,zone:x.zone};
}
function taskFromAPI(x){
  return {id:x.id,type:x.type,target:x.target,cluster:x.cluster_id,
    status:x.status==='success'?'done':x.status==='failed'?'failed':x.status,
    progress:x.progress,user:x.user,time:x.created_at};
}
async function loadFromAPI(){
  const [clusters,tasks]=await Promise.all([apiGet('/clusters'),apiGet('/tasks')]);
  if(clusters&&Array.isArray(clusters.items)&&clusters.items.length){
    CLUSTERS=clusters.items.map(clusterFromAPI);
  }
  if(tasks&&Array.isArray(tasks.items)&&tasks.items.length){
    TASKS=tasks.items.map(taskFromAPI);
  }
  document.getElementById('dataSource').textContent=(clusters&&tasks)?'后端 API（demo）':'内置数据（API 不可用）';
  renderFleet();renderDashboard();renderTasks();
}

