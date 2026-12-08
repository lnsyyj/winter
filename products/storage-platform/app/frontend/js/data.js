/* ============ DATA ============ */
/* 三级层级：Region → Zone → Cluster */
const HIERARCHY={
  'r-north':{name:'华北 Region',zones:{
    'z-north-1':{name:'华北一区',clusters:{'prod':'ceph-prod','test':'ceph-test'}},
    'z-north-2':{name:'华北二区',clusters:{}},
  }},
  'r-east':{name:'华东 Region',zones:{
    'z-east-1':{name:'华东一区',clusters:{'backup':'backup-site'}},
  }},
};
/* 每条资源带 region / zone / cluster 三级归属 */
const SCOPE={prod:{r:'r-north',z:'z-north-1'},test:{r:'r-north',z:'z-north-1'},backup:{r:'r-east',z:'z-east-1'}};

let CLUSTERS=[
  {id:'b-01',name:'ceph-prod',type:'Ceph RBD',addr:'192.168.101.10:6789',cap:'240 TiB',used:78,status:'在线',ver:'Ceph 17.2.6',cluster:'prod',region:'r-north',zone:'z-north-1'},
  {id:'b-02',name:'prod-rbd-01',type:'Ceph RBD',addr:'192.168.101.31',cap:'32 TiB',used:92,status:'在线',ver:'Ceph 17.2.6',cluster:'prod',region:'r-north',zone:'z-north-1'},
  {id:'b-03',name:'prod-rgw-01',type:'Ceph RGW',addr:'192.168.101.50:9000',cap:'40 TiB',used:28,status:'在线',ver:'Ceph 17.2.6',cluster:'prod',region:'r-north',zone:'z-north-1'},
  {id:'b-04',name:'backup-rgw-01',type:'Ceph RGW',addr:'192.168.120.50:9000',cap:'60 TiB',used:44,status:'在线',ver:'Ceph 17.2.6',cluster:'backup',region:'r-east',zone:'z-east-1'},
  {id:'b-05',name:'prod-cephfs-01',type:'CephFS',addr:'192.168.101.40',cap:'60 TiB',used:63,status:'在线',ver:'Ceph 17.2.6',cluster:'prod',region:'r-north',zone:'z-north-1'},
  {id:'b-06',name:'backup-site',type:'CephFS',addr:'192.168.120.41',cap:'30 TiB',used:51,status:'不可达',ver:'Ceph 17.2.6',cluster:'backup',region:'r-east',zone:'z-east-1'},
  {id:'b-07',name:'ceph-test',type:'Ceph RBD',addr:'192.168.101.20:6789',cap:'80 TiB',used:45,status:'在线',ver:'Ceph 17.2.6',cluster:'test',region:'r-north',zone:'z-north-1'},
];

const HW_BASE={vendor:'Dell',model:'PowerEdge R650',os:'CentOS Stream 9',kernel:'5.14.0-503.el9.x86_64',cpuModel:'Intel Xeon Silver 4314',cpuFreq:'2.40 GHz',cpuSockets:2,coresPerSocket:16,threads:64,arch:'x86_64',memModel:'DDR4-3200 ECC RDIMM',memTotal:'64 GB',memDetail:'16 GB × 4',memSlots:16,memUsed:4,memFreq:'3200 MHz',diskModel:'Samsung PM983',diskSpec:'960 GB SSD × 2 + 1.92 TB NVMe × 6',diskBrief:'960G SSD×2 + 1.92T NVMe×6',nicModel:'Intel X710',nicSpeed:'10 GbE'};
const SERVERS=[
  {name:'node-01',ip:'192.168.101.11',assetId:'SRV-N01',sn:'CN-7X2K01',usage:'应用服务器',...HW_BASE,diskCount:8,nicCount:2,agent:'在线',region:'r-north',zone:'z-north-1'},
  {name:'node-02',ip:'192.168.101.12',assetId:'SRV-N02',sn:'CN-7X2K02',usage:'应用服务器',...HW_BASE,diskCount:8,nicCount:2,agent:'在线',region:'r-north',zone:'z-north-1'},
  {name:'node-03',ip:'192.168.101.13',assetId:'SRV-N03',sn:'CN-7X2K03',usage:'应用服务器',...HW_BASE,diskCount:8,nicCount:2,agent:'在线',region:'r-north',zone:'z-north-1'},
  {name:'node-04',ip:'192.168.101.14',assetId:'SRV-N04',sn:'CN-7X2K04',usage:'计算服务器',...HW_BASE,cpuModel:'Intel Xeon Gold 6330',cpuFreq:'2.00 GHz',coresPerSocket:28,threads:112,memTotal:'128 GB',memDetail:'32 GB × 4',memUsed:8,diskSpec:'960 GB SSD × 2 + 3.84 TB NVMe × 10',diskBrief:'960G SSD×2 + 3.84T NVMe×10',diskCount:12,nicCount:2,agent:'在线',region:'r-north',zone:'z-north-1'},
  {name:'node-05',ip:'192.168.101.15',assetId:'SRV-N05',sn:'CN-7X2K05',usage:'计算服务器',...HW_BASE,cpuModel:'Intel Xeon Gold 6330',cpuFreq:'2.00 GHz',coresPerSocket:28,threads:112,memTotal:'128 GB',memDetail:'32 GB × 4',memUsed:8,diskSpec:'960 GB SSD × 2 + 3.84 TB NVMe × 10',diskBrief:'960G SSD×2 + 3.84T NVMe×10',diskCount:12,nicCount:2,agent:'在线',region:'r-north',zone:'z-north-1'},
  {name:'node-06',ip:'192.168.101.16',assetId:'SRV-N06',sn:'CN-7X2K06',usage:'网关服务器',...HW_BASE,vendor:'HPE',model:'ProLiant DL380 Gen10',cpuModel:'Intel Xeon Bronze 3204',cpuFreq:'1.90 GHz',coresPerSocket:6,threads:12,memTotal:'32 GB',memDetail:'16 GB × 2',memUsed:2,diskModel:'HPE 480 GB SSD',diskSpec:'480 GB SSD × 2',diskBrief:'480G SSD×2',diskCount:2,nicModel:'Broadcom BCM57416',nicSpeed:'25 GbE',nicCount:4,agent:'离线',region:'r-north',zone:'z-north-1'},
  {name:'bk-01',ip:'192.168.120.11',assetId:'SRV-E01',sn:'CN-9M4B01',usage:'备份服务器',...HW_BASE,vendor:'Lenovo',model:'ThinkSystem SR650',cpuModel:'Intel Xeon Silver 4214',cpuFreq:'2.20 GHz',coresPerSocket:12,threads:48,memUsed:4,diskModel:'Seagate 1.92 TB SAS SSD',diskSpec:'1.92 TB SAS SSD × 6',diskBrief:'1.92T SAS SSD×6',diskCount:6,nicCount:2,agent:'在线',region:'r-east',zone:'z-east-1'},
  {name:'tst-01',ip:'192.168.101.21',assetId:'SRV-N07',sn:'CN-7X2K07',usage:'测试服务器',...HW_BASE,cpuModel:'Intel Xeon E-2236',cpuFreq:'3.40 GHz',cpuSockets:1,coresPerSocket:6,threads:12,memDetail:'32 GB × 2',memUsed:2,diskSpec:'960 GB SSD × 4',diskBrief:'960G SSD×4',diskCount:4,nicCount:2,agent:'在线',region:'r-north',zone:'z-north-1'},
];

const POOLS=[
  {id:'pool-ceph-a',name:'pool-ceph-a',storageType:'Ceph RBD',total:'120 TiB',used:94,status:'告警',cluster:'prod',region:'r-north',zone:'z-north-1'},
  {id:'pool-ceph-b',name:'pool-ceph-b',storageType:'Ceph RBD',total:'80 TiB',used:62,status:'正常',cluster:'prod',region:'r-north',zone:'z-north-1'},
  {id:'pool-local-1',name:'pool-local-1',storageType:'Ceph RBD',total:'32 TiB',used:92,status:'告警',cluster:'prod',region:'r-north',zone:'z-north-1'},
  {id:'pool-nfs-bak',name:'pool-nfs-bak',storageType:'CephFS',total:'60 TiB',used:63,status:'不可达',cluster:'backup',region:'r-east',zone:'z-east-1'},
];
const VOLUMES=[
  {id:'vol-appdata',name:'appdata',storageType:'Ceph RBD',total:'20 TiB',used:74,status:'正常',cluster:'prod',region:'r-north',zone:'z-north-1'},
  {id:'vol-pgdata',name:'pgdata',storageType:'Ceph RBD',total:'8 TiB',used:88,status:'正常',cluster:'prod',region:'r-north',zone:'z-north-1'},
  {id:'vol-media',name:'media',storageType:'Ceph RBD',total:'40 TiB',used:41,status:'正常',cluster:'prod',region:'r-north',zone:'z-north-1'},
  {id:'vol-localtmp',name:'local-tmp',storageType:'Ceph RBD',total:'4 TiB',used:96,status:'告警',cluster:'prod',region:'r-north',zone:'z-north-1'},
];
const BUCKETS=[
  {id:'bk-web',name:'web-assets',storageType:'Ceph RGW',total:'10 TiB',used:64,status:'正常',cluster:'prod',region:'r-north',zone:'z-north-1'},
  {id:'bk-logs',name:'log-archive',storageType:'Ceph RGW',total:'20 TiB',used:38,status:'正常',cluster:'prod',region:'r-north',zone:'z-north-1'},
  {id:'bk-bak',name:'backup-obj',storageType:'Ceph RGW',total:'60 TiB',used:44,status:'不可达',cluster:'backup',region:'r-east',zone:'z-east-1'},
];
const SHARES=[
  {id:'sh-home',name:'home',storageType:'CephFS',total:'20 TiB',used:71,status:'正常',cluster:'prod',region:'r-north',zone:'z-north-1'},
  {id:'sh-shared',name:'shared',storageType:'CephFS',total:'40 TiB',used:58,status:'正常',cluster:'prod',region:'r-north',zone:'z-north-1'},
  {id:'sh-bak',name:'backup-share',storageType:'CephFS',total:'30 TiB',used:51,status:'不可达',cluster:'backup',region:'r-east',zone:'z-east-1'},
];
const QUOTAS=[
  {id:'q-team-a',name:'团队 A',storageType:'配额',total:'30 TiB',used:81,status:'正常',cluster:'prod',region:'r-north',zone:'z-north-1'},
  {id:'q-team-b',name:'团队 B',storageType:'配额',total:'25 TiB',used:55,status:'正常',cluster:'prod',region:'r-north',zone:'z-north-1'},
  {id:'q-bak',name:'备份组',storageType:'Ceph RGW',total:'50 TiB',used:63,status:'不可达',cluster:'backup',region:'r-east',zone:'z-east-1'},
];

const OSDS=[
  {id:0,host:'node-01',disk:'/dev/sdb',cap:'2 TiB',in:true,up:true,weight:'1.00',used:72,cluster:'prod',region:'r-north',zone:'z-north-1'},
  {id:1,host:'node-01',disk:'/dev/sdc',cap:'2 TiB',in:true,up:true,weight:'1.00',used:68,cluster:'prod',region:'r-north',zone:'z-north-1'},
  {id:2,host:'node-02',disk:'/dev/sdb',cap:'2 TiB',in:true,up:true,weight:'1.00',used:81,cluster:'prod',region:'r-north',zone:'z-north-1'},
  {id:3,host:'node-02',disk:'/dev/sdc',cap:'2 TiB',in:true,up:true,weight:'1.00',used:75,cluster:'prod',region:'r-north',zone:'z-north-1'},
  {id:4,host:'node-03',disk:'/dev/sdb',cap:'2 TiB',in:true,up:true,weight:'1.00',used:64,cluster:'prod',region:'r-north',zone:'z-north-1'},
  {id:5,host:'node-03',disk:'/dev/sdc',cap:'2 TiB',in:true,up:true,weight:'1.00',used:70,cluster:'prod',region:'r-north',zone:'z-north-1'},
  {id:6,host:'node-04',disk:'/dev/sdb',cap:'4 TiB',in:true,up:true,weight:'2.00',used:88,cluster:'prod',region:'r-north',zone:'z-north-1'},
  {id:7,host:'node-04',disk:'/dev/sdc',cap:'4 TiB',in:false,up:true,weight:'2.00',used:45,cluster:'prod',region:'r-north',zone:'z-north-1'},
  {id:8,host:'node-05',disk:'/dev/sdb',cap:'4 TiB',in:true,up:true,weight:'2.00',used:86,cluster:'prod',region:'r-north',zone:'z-north-1'},
  {id:9,host:'node-05',disk:'/dev/sdc',cap:'4 TiB',in:true,up:true,weight:'2.00',used:79,cluster:'prod',region:'r-north',zone:'z-north-1'},
  {id:10,host:'tst-01',disk:'/dev/sdb',cap:'1 TiB',in:true,up:true,weight:'1.00',used:42,cluster:'test',region:'r-north',zone:'z-north-1'},
  {id:11,host:'bk-01',disk:'/dev/sdb',cap:'2 TiB',in:true,up:true,weight:'1.00',used:55,cluster:'backup',region:'r-east',zone:'z-east-1'},
];

let TASKS=[
  {id:'T-2841',type:'创建 RBD 镜像',target:'vol-newdata',status:'running',progress:68,user:'storage-01',time:'12-04 10:32',cluster:'prod'},
  {id:'T-2840',type:'扩容',target:'pool-ceph-a',status:'done',progress:100,user:'admin',time:'12-04 09:40',cluster:'prod'},
  {id:'T-2839',type:'快照',target:'vol-appdata',status:'failed',progress:45,user:'storage-01',time:'12-04 08:15',cluster:'prod'},
  {id:'T-2838',type:'纳管集群',target:'obj-gateway',status:'done',progress:100,user:'admin',time:'12-03 17:20',cluster:'backup'},
  {id:'T-2837',type:'删除 RBD 镜像',target:'vol-oldtmp',status:'done',progress:100,user:'ops-01',time:'12-03 15:10',cluster:'prod'},
  {id:'T-2836',type:'配额变更',target:'团队 A',status:'failed',progress:30,user:'admin',time:'12-03 14:02',cluster:'test'},
];

const AUDIT=[
  {time:'2026-12-04 10:32:11',user:'storage-01',op:'创建 RBD 镜像',res:'vol-newdata',result:'成功',trace:'a1b2c3d4'},
  {time:'2026-12-04 09:40:02',user:'admin',op:'扩容',res:'pool-ceph-a',result:'成功',trace:'e5f6a7b8'},
  {time:'2026-12-04 08:15:33',user:'storage-01',op:'快照',res:'vol-appdata',result:'失败',trace:'c9d0e1f2'},
  {time:'2026-12-03 17:20:18',user:'admin',op:'纳管集群',res:'obj-gateway',result:'成功',trace:'b3c4d5e6'},
  {time:'2026-12-03 15:10:44',user:'ops-01',op:'删除 RBD 镜像',res:'vol-oldtmp',result:'成功',trace:'f7a8b9c0'},
  {time:'2026-12-03 14:02:09',user:'admin',op:'配额变更',res:'团队 A',result:'失败',trace:'d1e2f3a4'},
];

