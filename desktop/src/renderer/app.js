/* ===== M2 导航：侧栏 12 组 → 子页 tabs → 检查器（IA 对齐 prototype-v1） =====
 * 分组只是信息架构；每一页的取数与结论仍然只来自助手 JSON。
 * 「C 盘搬家」这个 tab 只在 win32 成立：bootUi 按 ui:modules 判定后再接上，
 * 渲染层不写平台判断。 */
const GROUPS=[
 {id:'today',n:'今日',ic:'home',kbd:'1',pages:[{id:'all',n:'总览',pg:'home',sub:''}]},
 {id:'run',n:'运行',ic:'clock',kbd:'2',pages:[{id:'state',n:'状态台面',pg:'keep',sub:'state'},{id:'ledger',n:'操作记录',pg:'keep',sub:'ledger'}]},
 {id:'procs',n:'进程',ic:'chip',kbd:'3',pages:[{id:'active',n:'活跃应用',pg:'procs',sub:'active'},{id:'all',n:'全部进程',pg:'procs',sub:'all'},{id:'agents',n:'启动项',pg:'procs',sub:'agents'},{id:'resident',n:'常驻审计',pg:'procs',sub:'resident'},{id:'orphan',n:'残留孤儿',pg:'procs',sub:'orphan'}]},
 {id:'storage',n:'存储',ic:'database',kbd:'4',pages:[{id:'map',n:'空间地图',pg:'clean',sub:''},{id:'big',n:'大文件',pg:'storage',sub:'big'},{id:'wechat',n:'微信专项',pg:'storage',sub:'wechat'},{id:'dupe',n:'重复文件',pg:'storage',sub:'dupe'},{id:'trash',n:'快照与废纸篓',pg:'storage',sub:'snap'},{id:'move',n:'C 盘搬家',pg:'move',sub:''}]},
 {id:'apps',n:'应用',ic:'box',kbd:'5',pages:[{id:'installed',n:'已装',pg:'apps',sub:'installed'},{id:'uninst',n:'卸载与残留',pg:'apps',sub:'uninst'},{id:'store',n:'软件商店',pg:'store',sub:''},{id:'ext',n:'扩展中心',pg:'ext',sub:''}]},
 {id:'net',n:'网络',ic:'globe',kbd:'6',pages:[{id:'flow',n:'流量',pg:'net',sub:'flow'},{id:'conns',n:'连接表',pg:'net',sub:'conns'},{id:'ports',n:'端口',pg:'net',sub:'ports'},{id:'dns',n:'DNS 与代理',pg:'net',sub:'dns'}]},
 {id:'checkup',n:'体检',ic:'pulse',kbd:'7',pages:[{id:'result',n:'结论',pg:'checkup',sub:'result'},{id:'detail',n:'判据明细',pg:'checkup',sub:'detail'},{id:'fix',n:'修复引导',pg:'checkup',sub:'fix'}]},
 {id:'desktop',n:'桌面',ic:'window',kbd:'8',pages:[{id:'win',n:'窗口审计',pg:'windows',sub:'win'},{id:'disp',n:'显示器',pg:'windows',sub:'disp'},{id:'menubar',n:'菜单栏图标',pg:'menubar',sub:''}]},
 {id:'hw',n:'硬件',ic:'server',kbd:'9',pages:[{id:'all',n:'总览',pg:'hw',sub:''}]},
 {id:'guard',n:'安全',ic:'shield',kbd:'0',pages:[{id:'lines',n:'五道防线',pg:'guard',sub:'lines'},{id:'resident',n:'常驻账',pg:'guard',sub:'resident'},{id:'hijack',n:'hosts 与主页',pg:'guard',sub:'hijack'}]},
 {id:'remote',n:'远程',ic:'phone',kbd:'',pages:[{id:'pair',n:'配对',pg:'remote',sub:'pair'},{id:'dev',n:'设备',pg:'remote',sub:'dev'},{id:'ph-screen',n:'屏幕',pg:'remote',sub:'ph-screen'},{id:'ph-file',n:'文件',pg:'remote',sub:'ph-file'},{id:'ph-term',n:'终端',pg:'remote',sub:'ph-term'},{id:'ph-alarm',n:'告警',pg:'remote',sub:'ph-alarm'},{id:'audit',n:'审计',pg:'remote',sub:'audit'}]},
 {id:'settings',n:'设置',ic:'gear',kbd:'',pages:[{id:'boot',n:'开机与常用',pg:'settings',sub:'boot'},{id:'perm',n:'权限中心',pg:'settings',sub:'perm'},{id:'about',n:'关于',pg:'settings',sub:'about'}]}
];
/* 旧页面 id → 默认落在哪个组哪个子页（老的内联 onclick 与 main:nav 兼容层） */
const PAGE_HOME={home:['today','all'],keep:['run','state'],procs:['procs','active'],clean:['storage','map'],
  storage:['storage','big'],move:['storage','move'],apps:['apps','installed'],store:['apps','store'],ext:['apps','ext'],
  net:['net','flow'],checkup:['checkup','result'],windows:['desktop','win'],menubar:['desktop','menubar'],
  hw:['hw','all'],guard:['guard','lines'],remote:['remote','pair'],settings:['settings','boot']};
const S={group:'today',tab:{}};
GROUPS.forEach(g=>{S.tab[g.id]=g.pages[0].id;});
/* 原生工具条的页名与副题（每页一句，说明「这一页回答什么问题」） */
const TB_META={
  today:['今日','这台机器现在怎么样、有哪几件事要您处理'],
  run:['运行','临时调整与操作记录；到点自动还原'],
  procs:['进程','谁在吃资源、谁偷偷常驻、谁该退'],
  storage:['存储','空间被谁吃了、哪些能安全收回'],
  apps:['应用','装了什么、卸得干不干净、谁在运行'],
  net:['网络','谁连进来了、谁在往外走'],
  checkup:['体检','一键体检；结论只来自本机实测'],
  desktop:['桌面','窗口、显示器与菜单栏图标'],
  hw:['硬件','这台机器的配置与健康'],
  guard:['安全','五道防线与常驻项；只报告不动手'],
  remote:['远程','同一 WiFi 下的手机助手；不上云不穿透'],
  settings:['设置','常用设置与权限中心']
};
/* ===== 管家风格铺满（2026-12-05 第二批）=====
 * 模块主色制：每页页头强调与主按钮吃本模块主色（与首页宫格 fg-* 同族，
 * 用户从宫格点进哪页，哪页就是那个颜色）；主按钮全部接既有真动作（零新 IPC）；
 * 页头一句摘要只复述已画出的实测，没读到写「还没读到」。 */
const ACC={today:'gold',run:'gold',procs:'indigo',storage:'teal',apps:'blue',net:'cyan',
  checkup:'gold',desktop:'purple',hw:'slate',guard:'green',remote:'orange',settings:'neutral'};
const TB_MAIN={
  run:['zap','一键加速',()=>dockBoost()],
  procs:['zap','一键加速',()=>dockBoost()],
  storage:['clean','扫描可清理',()=>{go('storage','map');const b=document.getElementById('cleanRescan');if(b)b.click();}],
  apps:['box','扫描已装',()=>loadApps()],
  net:['globe','开始体检',()=>loadNet()],
  checkup:['pulse','开始体检',()=>runCheck()],
  desktop:['window','读一遍',()=>rescanCurrent()],
  hw:['server','重读一遍',()=>loadHw()],
  guard:['shield','重新盘一遍',()=>loadSecurity(false)],
  remote:['phone','生成配对码',()=>remotePairMain()],
  settings:['gear','检查一遍',()=>agentInit()]
};
let tbMainFn=null;
function paintTbMain(gid){
  const b=document.getElementById('tbMain');if(!b)return;
  const def=TB_MAIN[gid];
  if(!def){b.style.display='none';tbMainFn=null;return}
  b.style.display='';b.innerHTML=ico(def[0])+'<b>'+def[1]+'</b>';tbMainFn=def[2];
}
document.getElementById('tbMain').addEventListener('click',()=>{if(tbMainFn)tbMainFn()});
/* 页头一句实测摘要：读 KPI 瓦片与状态对象里已画出的数字；「—」=还没读到，绝不印 0 */
const TB_TILES={
  run:[['kTilesBusy','状态'],['kTilesGuard','守护']],
  procs:[['prcN','进程'],['prcMem','内存']],
  net:[['netConns','连接'],['netPorts','监听']],
  desktop:[['winOff','屏外窗'],['winDisp','屏幕']],
  hw:[['hwChip','芯片'],['hwBat','电池']],
  guard:[['secAlarm','要紧'],['secTotal','判了']]
};
function paintTbStatus(){
  const el=document.getElementById('tbSub');if(!el)return;
  const g=S.group;let line='';
  if(g==='storage'){line=(disk.loaded&&disk.data&&disk.data.hasScan)?('可清理约 '+gbText(disk.data.reclaimBytes)+' GB'):'还没扫过';}
  else if(g==='apps'){line=(apps.loaded&&apps.data)?('已装 '+((apps.data.apps)||[]).length+' 个'):'还没扫过';}
  else if(g==='checkup'){
    const cd=checkCache.data&&checkCache.data.ok?checkCache.data.data:null;
    if(cd){const items=cd.items||[];const bad=items.filter(i=>i.status==='warn'||i.status==='alarm').length;
      line=bad?(bad+' 件要处理'):'都正常';}
    else line='还没体检';}
  else if(g==='remote'){line=RM_LAST===true?'手机可以连':RM_LAST===false?'没开':'还没读';}
  else{const spec=TB_TILES[g];
    if(spec){line=spec.map(t=>{const v=document.getElementById(t[0]);if(!v)return'';
      const s=String(v.textContent).trim();
      if(!s||s==='—')return'';
      if(s==='读不到')return t[1]+'读不到';
      return t[1]+' '+s;}).filter(Boolean).join(' · ')||'还没读到';}
    else line=(TB_META[g]||['',''])[1];}
  el.textContent=line.slice(0,48)||(TB_META[g]||['',''])[1];
}
setInterval(()=>{if(!document.hidden)paintTbStatus()},5000);
/* P2#1：业务判定收敛——体检 group→页面路由、CPU/内存阈值，渲染层只留这一处映射表 */
const CK_ROUTE={B:{g:'procs',t:'agents',n:'去进程 · 启动项'},C:{g:'storage',t:'map',n:'去存储 · 空间地图'}};
const THRESH={cpuQuiet:30,cpuBusy:70,memEasy:60,memTight:85};

function curGroup(){return GROUPS.find(g=>g.id===S.group)||GROUPS[0];}
function curPageDef(){const g=curGroup();return g.pages.find(p=>p.id===S.tab[g.id])||g.pages[0];}

/* 组/子页切换的取数钩子：tab 到了就补一次读（各自的 loaded/busy 防重复） */
const TAB_HOOKS={
  'run:state':()=>{hydrateStats&&hydrateStats();},
  'run:ledger':()=>{loadKeepLog&&loadKeepLog();},
  'procs:active':()=>{prc.filter='apps';loadProcs&&loadProcs();paintProcs&&paintProcs();},
  'procs:all':()=>{prc.filter='procs';loadProcs&&loadProcs();paintProcs&&paintProcs();},
  'procs:orphan':()=>{prc.filter='residual';loadProcs&&loadProcs();paintProcs&&paintProcs();},
  'procs:agents':()=>{hydrateBoot&&hydrateBoot();},
  'procs:resident':()=>{hydrateBoot&&hydrateBoot();},
  'storage:map':()=>{if(typeof loadDisk==='function'&&!disk.loaded&&!disk.busy)loadDisk(false);},
  'storage:big':()=>{stg.filter='large';loadStorage&&loadStorage();},
  'storage:dupe':()=>{stg.filter='dupe';loadStorage&&loadStorage();},
  'storage:trash':()=>{stg.filter='snap';loadStorage&&loadStorage();},
  'storage:wechat':()=>{if(typeof loadDisk==='function'&&!disk.loaded&&!disk.busy)loadDisk(false);if(disk.loaded)renderWechat(disk.data);},
  'storage:move':()=>{loadMove&&loadMove();},
  'apps:installed':()=>{loadApps&&loadApps();},
  'apps:uninst':()=>{loadApps&&loadApps();},
  'apps:store':()=>{if(typeof storeInit==='function'&&!store.status)storeInit();},
  'apps:ext':()=>{loadExt&&loadExt();},
  'net:flow':()=>{loadNet&&loadNet();},
  'net:conns':()=>{loadNet&&loadNet();},
  'net:ports':()=>{loadNet&&loadNet();},
  'net:dns':()=>{loadNet&&loadNet();},
  'checkup:result':()=>{if(typeof runCheck==='function'&&!ckBusy&&!checkCache.data)runCheck();},
  'checkup:detail':()=>{if(typeof runCheck==='function'&&!ckBusy&&!checkCache.data)runCheck();},
  'checkup:fix':()=>{if(typeof runCheck==='function'&&!ckBusy&&!checkCache.data)runCheck();},
  'desktop:win':()=>{loadWindows&&loadWindows();},
  'desktop:disp':()=>{loadWindows&&loadWindows();},
  'desktop:menubar':()=>{if(typeof menuScan==='function'&&!mb.loaded&&!mb.busy)menuScan(false);},
  'hw:all':()=>{loadHw&&loadHw();},
  'guard:lines':()=>{loadSecurity&&loadSecurity(false);},
  'guard:resident':()=>{loadSecurity&&loadSecurity(false);},
  'guard:hijack':()=>{loadSecurity&&loadSecurity(false);},
  'remote:pair':()=>{remoteInit&&remoteInit();},
  'remote:dev':()=>{remoteInit&&remoteInit();},
  'remote:audit':()=>{loadRmAudit&&loadRmAudit();},
  'settings:boot':()=>{agentInit&&agentInit();},
  'settings:perm':()=>{agentInit&&agentInit();},
  'settings:about':()=>{agentInit&&agentInit();}
};

function goG(groupId,tabId,anchor){
  const g=GROUPS.find(x=>x.id===groupId)||GROUPS[0];
  const page=g.pages.find(p=>p.id===tabId);
  S.group=g.id;
  if(page)S.tab[g.id]=page.id;else tabId=S.tab[g.id];
  const def=curPageDef();
  const pageEl=document.getElementById('p-'+def.pg);
  if(!pageEl)return false; // 这一页在本平台不成立（被收口撤掉），不许跳过去
  document.querySelectorAll('.page').forEach(e=>e.classList.remove('on'));
  pageEl.classList.add('on');
  document.querySelectorAll('.nitem').forEach(e=>e.classList.toggle('on',e.dataset.g===g.id));
  renderTabs();
  applySub(def.sub);
  /* 模块主色切换：C 盘搬家 tab 用红（宫格同族），其余按组吃模块色 */
  const mainEl=document.querySelector('.main');
  if(mainEl)mainEl.dataset.acc=(g.id==='storage'&&def.id==='move')?'red':(ACC[g.id]||'gold');
  paintTbMain(g.id);
  paintTbStatus();
  const mt=TB_META[g.id];
  if(mt){const tn=document.getElementById('tbName'),ts=document.getElementById('tbSub');
    if(tn)tn.textContent=mt[0];if(ts)ts.textContent=mt[1];}
  try{history.replaceState(null,'','#g/'+g.id+'/'+def.id)}catch(_){location.hash='g/'+g.id+'/'+def.id}
  const hook=TAB_HOOKS[g.id+':'+def.id];
  if(hook){try{hook()}catch(_){/* 状态对象还没初始化：各自有自己的入口 */}}
  if(anchor!=null&&anchor!=='')flashAnchor(anchor);
  return true;
}
function go(p,tabOrAnchor,anchor){
  // 兼容层：go('procs') 旧页面 id；go('run','ledger') 新组+子页；go('checkup',锚点)
  if(GROUPS.some(g=>g.id===p))return goG(p,tabOrAnchor,anchor);
  const home=PAGE_HOME[p];
  if(!home)return false;
  if(tabOrAnchor!=null&&GROUPS.find(g=>g.id===home[0]).pages.some(x=>x.id===tabOrAnchor))
    return goG(home[0],tabOrAnchor,anchor);
  return goG(home[0],home[1],tabOrAnchor);
}
/* 子页卡片过滤：data-sub="a,b" 的卡片只在这几个子页显示；没有 data-sub 的常驻 */
function applySub(sub){
  const page=document.querySelector('.page.on');if(!page)return;
  page.querySelectorAll('[data-sub]').forEach(el=>{
    const subs=String(el.dataset.sub||'').split(',').map(s=>s.trim());
    el.style.display=subs.includes(String(sub))?'':'none';
  });
}
function renderTabs(){
  const bar=document.getElementById('tabsbar');if(!bar)return;
  const g=curGroup();
  bar.innerHTML=g.pages.filter(p=>document.getElementById('p-'+p.pg)).map(p=>
    '<button class="tab '+(p.id===S.tab[g.id]?'on':'')+'" data-tg="'+g.id+'" data-t="'+p.id+'">'+p.n+'</button>').join('');
}
document.getElementById('tabsbar').addEventListener('click',e=>{
  const b=e.target.closest('.tab');if(!b)return;
  goG(b.dataset.tg,b.dataset.t);
});
document.querySelectorAll('.nitem').forEach(e=>e.addEventListener('click',()=>goG(e.dataset.g)));
/* 锚点跳转高亮：data-anchor 接线——落页后滚到目标行并高亮一秒半 */
function flashAnchor(anchor){
  setTimeout(()=>{
    let el=null;
    try{el=document.querySelector('.page.on [data-anchor="'+String(anchor).replace(/"/g,'')+'"]');}catch(_){}
    if(!el)return;
    try{el.scrollIntoView({block:'center'})}catch(_){}
    const row=el.closest('tr')||el.closest('.approw')||el.closest('.clean-item')||el.closest('.res')||el.closest('.setrow')||el;
    if(row){row.classList.add('flash');setTimeout(()=>row.classList.remove('flash'),1800);}
  },90);
}
/* 桌面端适配：macOS 用原生红绿灯，标题栏给左侧让位 */
document.body.classList.add(window.steward&&window.steward.platform==='darwin'?'mac':'other');
document.addEventListener('keydown',e=>{
  if(pal.open){
    if(e.key==='ArrowDown'){e.preventDefault();pal.cur=Math.min(pal.items.length-1,pal.cur+1);palPaint();return}
    if(e.key==='ArrowUp'){e.preventDefault();pal.cur=Math.max(0,pal.cur-1);palPaint();return}
    if(e.key==='Enter'){e.preventDefault();const it=pal.items[pal.cur];if(it){palClose();it.run()}return}
    return; /* 其余按键交给输入框 */
  }
  if((e.metaKey||e.ctrlKey)&&(e.key==='r'||e.key==='R')){
    e.preventDefault();rescanCurrent();return; // ⌘R 重读当前组，不让整窗刷新
  }
  if(e.key==='Escape'){closeModal();hideCtx();hideInspector();palClose();return}
  if(e.target.tagName==='INPUT')return;
  if((e.metaKey||e.ctrlKey)&&/^[0-9]$/.test(e.key)){
    e.preventDefault();
    const idx=e.key==='0'?9:+e.key-1;
    if(GROUPS[idx])goG(GROUPS[idx].id);
    return;
  }
  if(e.key==='ArrowDown'||e.key==='ArrowUp'){
    const rows=[...document.querySelectorAll('.page.on [data-insp]')];
    if(!rows.length)return;
    e.preventDefault();
    let i=rows.findIndex(r=>r.classList.contains('selrow'));
    i=e.key==='ArrowDown'?Math.min(rows.length-1,i+1):Math.max(0,i<0?0:i-1);
    rows[i].click();try{rows[i].scrollIntoView({block:'nearest'})}catch(_){}
    return;
  }
  if(e.key==='Enter'){
    const sel=document.querySelector('.page.on [data-insp].selrow');
    if(sel){sel.click()}
  }
});

/* ===== 真实数据（只读，走主进程 IPC） ===== */
const TAG='<span class="badge ok" style="margin-left:8px;vertical-align:1px">本机实测</span>';
async function hydrateReal(){
  if(!window.steward||!window.steward.invoke)return;
  let s;try{s=await window.steward.invoke('sys:stat')}catch(_){return}
  if(!s)return;
  const up=s.uptimeDays>=1?s.uptimeDays+' 天':s.uptimeHours+' 小时';
  const hero=document.getElementById('heroSub');
  if(hero&&s.freeDisk&&!s.freeDisk.error)
    hero.innerHTML='开机 '+up+' · 内存用了 '+s.memUsedGB+' / '+s.memTotalGB+' GB（'+s.memUsedPct+'%）· 磁盘还有 '+s.freeDisk.freeGB+' GB（剩 '+s.freeDisk.freePct+'%）。要处理几件事由助手体检判，读到了就摆下面的待办里。'+TAG;
  const d=s.freeDisk||{};
  const db=document.getElementById('ckDiskB'),dp=document.getElementById('ckDiskP');
  if(db&&!d.error){
    db.innerHTML='磁盘剩余 '+d.freeGB+' GB（剩 '+d.freePct+'%，共 '+d.totalGB+' GB）'+TAG;
    if(dp)dp.textContent=d.freePct>=20?'很充裕。低于 15% 我们才会提醒你，不会天天拿磁盘吓人。':'偏紧了，建议去「清理瘦身」腾一点。低于 10% 会影响系统更新。';
  }
  const mb=document.getElementById('ckMemB'),mp=document.getElementById('ckMemP');
  if(mb){
    mb.innerHTML='内存'+(s.memUsedPct<THRESH.memEasy?'很轻松':s.memUsedPct<THRESH.memTight?'偏紧':'吃紧')+TAG;
    if(mp)mp.textContent='用了 '+s.memUsedGB+' GB / '+s.memTotalGB+' GB（'+s.memUsedPct+'%，'+s.cpuCount+' 核 CPU）。';
  }
  const su=document.getElementById('statUptime');
  if(su)su.innerHTML='<span class="mini-dot" style="background:var(--ok)"></span>本机开机 '+up+' · '+s.hostname;
}
hydrateReal();
setInterval(()=>{if(!document.hidden)hydrateReal()},15000);

/* ===== 清理瘦身：接助手 disk 清理清单 =====
 * 三条规矩跟助手同源：
 *  1. measured=false 的项一律印「读不到」，不许印 0、不许按 0 计入合计；
 *  2. 「可腾出」用助手给的 reclaimBytes（它按路径去过重），界面绝不再加一遍；
 *  3. 只有 reclaim=trash 的项能勾；report-only / needs-admin 给锁，明写管家不动手。
 */
const GB2=1024**3;
const DISK_RISK={
  'trash':['safe','可清 · 会自动重建'],
  'report-only':['ask','只报数 · 管家不动手'],
  'needs-admin':['danger','要管理员 · 只报数']
};
const disk={data:null,loaded:false,busy:false,expanded:false,rows:[],picked:new Set()};

function humanSize(b){
  if(!b)return '0 B';
  const u=['B','KB','MB','GB','TB'];let i=0,v=b;
  while(v>=1024&&i<u.length-1){v/=1024;i++}
  return (i<=1?Math.round(v):v.toFixed(v>=100?0:1))+' '+u[i];
}
function gbText(bytes){const g=bytes/GB2;return g>=10?String(Math.round(g)):g.toFixed(1)}
function esc(s){return String(s==null?'':s).replace(/[&<>"]/g,c=>({'&':'&amp;','<':'&lt;','>':'&gt;','"':'&quot;'}[c]))}

async function loadDisk(forceScan){
  if(!window.steward||!window.steward.invoke){markCleanOffline();return}
  if(disk.busy)return;
  disk.busy=true;
  const btn=document.getElementById('cleanRescan');
  if(btn){btn.disabled=true;btn.textContent=forceScan?'正在扫（本机可能要几分钟）…':'正在读取…'}
  try{
    const r=await window.steward.invoke('core:disk',{scan:!!forceScan});
    if(!r||!r.ok){renderDiskError(r&&r.error);return}
    disk.data=r.data;disk.loaded=true;renderDisk(r.data);
    if(forceScan)toast(ico('search'),'这一趟真扫完了：'+(r.data.entries||[]).length+' 格清理清单已更新');
  }catch(e){renderDiskError(String((e&&e.message)||e))}
  finally{
    disk.busy=false;
    if(btn){btn.disabled=false;btn.textContent='重新扫描'}
  }
}

function markCleanOffline(){
  document.getElementById('cleanTag').textContent='浏览器预览 · 本机数据读不到';
  document.getElementById('cleanSub').textContent='当前是纯网页预览，读不到本机清理清单。装成应用后再看这一页。';
}

function renderDiskError(msg){
  const tag=document.getElementById('cleanTag');
  tag.className='badge alarm';tag.textContent='没有查到';
  document.getElementById('cleanSub').textContent='没读成：'+(msg||'未知原因')+'。这一格空着，不拿假数字填。';
  document.getElementById('cleanLine').textContent=''+(msg||'');
  const list=document.getElementById('cleanList');
  const viz=document.getElementById('stgViz');
  if(viz)viz.style.display='none';
  list.innerHTML='<div class="clean-item"><div class="ck lock"></div><div><b>没读到清理清单</b><p>'+esc(msg||'')+'</p></div><span class="sz">读不到</span></div>';
}

function renderDisk(d){
  const entries=(d.entries||[]).slice().sort((a,b)=>(b.bytes||0)-(a.bytes||0));
  const volFree=d.volumeMeasured?d.volumeFree/GB2:null;

  const num=document.getElementById('cleanNum'),unit=document.getElementById('cleanUnit');
  if(d.hasScan&&typeof d.reclaimBytes==='number'){
    num.textContent=gbText(d.reclaimBytes);
    unit.textContent='GB 敢动手（'+d.reclaimNonEmpty+' 格非空 / 共 '+d.reclaimKept+' 格）';
  }else{
    num.textContent='—';unit.textContent='还没有实测';
  }

  const sub=document.getElementById('cleanSub');
  const volTxt=volFree==null?'卷余量读不到（'+(d.volumeErr||'原因没给')+'）':'卷上还剩 '+volFree.toFixed(1)+' GB';
  if(!d.hasScan){
    sub.innerHTML=esc(volTxt)+'。'+(d.scanNote?('垃圾表还没有数：'+esc(d.scanNote)):'')+' 按「重新扫描」真跑一趟才敢报能腾多少——现在报 0 是假的。';
  }else{
    const stale=d.scanAge&&d.scanAge!=='刚刚'&&/天|小时/.test(d.scanAge);
    sub.innerHTML='这数是 <b>'+esc(d.scannedAtText||'')+'</b> 扫的（'+esc(d.scanAge||'')+'）；'+esc(volTxt)+'。'+
      (stale?'<b>隔得久了，盘上的样子早变了，建议点「重新扫描」跑一趟。</b>':'盘上的样子还是这一趟的。');
  }

  const tag=document.getElementById('cleanTag');
  tag.className='badge '+(d.hasScan?(d.fromCache?'warn':'ok'):'mute');
  tag.textContent=d.hasScan?(d.fromCache?'上一趟实测 · '+d.scanAge:'刚扫完'):'没扫过';

  const lineEl=document.getElementById('cleanLine');
  lineEl.textContent=''+(d.line||'（这次没给结论，再读一次就有）');

  disk.rows=entries.map(e=>{
    const [cls,label]=DISK_RISK[e.reclaim]||['ask','只报数'];
    const canPick=e.reclaim==='trash'&&e.measured&&e.bytes>0;
    return {e,cls,label,canPick};
  });
  disk.expanded=false;
  /* 勾选默认全开（可清项都算上）；用户取消的勾在展开/收起重画时不丢——勾选存状态对象，不存 DOM */
  disk.picked=new Set(disk.rows.filter(r=>r.canPick).map(r=>r.e.key));
  paintDiskRows();
  paintDiskDonut(d);
  syncHomeClean(d);
  renderWechat(d); /* 存储 · 微信专项子页吃同一份清理清单 */
  markFresh();
  paintHomeGrid();
}

/* 首页那张「可清理」瓦片也吃同一份实测——不能一处真数一处假数 */
function syncHomeClean(d){
  const v=document.getElementById('homeClean'),n=document.getElementById('homeCleanN'),bar=document.getElementById('homeCleanBar');
  if(!v)return;
  if(!d.hasScan){
    v.textContent='—';
    if(n)n.textContent='还没扫过，点进来看';
    if(bar)bar.style.width='0%';
    return;
  }
  v.textContent=gbText(d.reclaimBytes);
  const pct=d.volumeMeasured&&d.volumeTotal?Math.round(d.volumeFree/d.volumeTotal*100):0;
  if(bar)bar.style.width=Math.max(4,Math.min(100,pct))+'%';
  if(n)n.textContent=d.reclaimNonEmpty+' 格非空 · 数是 '+d.scanAge+'扫的';
}

function paintDiskRows(){
  const top=12;
  const show=disk.expanded?disk.rows:disk.rows.slice(0,top);
  const list=document.getElementById('cleanList');
  list.innerHTML=show.map(row=>{
    const {e,cls,label,canPick}=row;
    const size=e.measured?humanSize(e.bytes):'读不到';
    const ck=canPick?'<div class="ck'+(disk.picked.has(e.key)?' on':'')+'" data-key="'+esc(e.key)+'"></div>':'<div class="ck lock"></div>';
    const ops=canPick?'<div class="ops"><button class="btn btn-ghost btn-sm" data-prev="'+esc(e.key)+'">看位置</button></div>':'';
    const insp={icon:ico('clean'),title:e.name,badge:label,
      tone:cls==='safe'?'ok':cls==='danger'?'alarm':cls==='ask'?'warn':'mute',
      rows:[
        {k:'处置',v:label},{k:'体积',v:size},
        {k:'说明',v:esc(e.why||'')+(e.note?'（'+esc(e.note)+'）':''),wide:1},
        {k:'实际位置',v:(e.paths||[]).map(p=>esc(p)).join('<br>')||'（没拿到路径）',wide:1}
      ],
      actions:canPick?[{label:'看位置',act:'clean.preview',arg:{title:e.name,paths:e.paths||[]}}]:[]};
    return '<div class="clean-item" data-insp="'+inspAttr(insp)+'">'+ck+
      '<div style="min-width:0"><b><span class="risk '+cls+'">'+label+'</span>'+esc(e.name)+'</b>'+
      '<p>'+esc(e.why||'')+(e.note?'（'+esc(e.note)+'）':'')+'</p></div>'+
      '<span class="sz" style="color:'+(e.measured?'':'var(--faint)')+'">'+size+'</span>'+ops+'</div>';
  }).join('')||'<div class="clean-item"><div class="ck lock"></div><div><b>清理清单是空的</b><p>助手这一趟一条都没量到，按「重新扫描」再试。</p></div><span class="sz">读不到</span></div>';

  list.querySelectorAll('.ck[data-key]').forEach(c=>c.addEventListener('click',()=>{
    c.classList.toggle('on');
    if(c.classList.contains('on'))disk.picked.add(c.dataset.key);else disk.picked.delete(c.dataset.key);
  }));
  list.querySelectorAll('[data-prev]').forEach(b=>b.addEventListener('click',()=>{
    const row=disk.rows.find(r=>r.e.key===b.dataset.prev);if(!row)return;
    const paths=(row.e.paths||[]).map(p=>'<div style="font-size:12px;margin:2px 0">'+esc(p)+'</div>').join('');
    preview(row.e.name+' · 实际位置',paths||'（没拿到路径）');
  }));

  const more=document.getElementById('cleanMore');
  const rest=disk.rows.length-top;
  if(rest>0){
    more.style.display='block';
    more.textContent=disk.expanded?'收起 ▴':'展开其余 '+rest+' 项 ▾';
  }else{more.style.display='none'}
}

document.getElementById('cleanMore').addEventListener('click',()=>{
  disk.expanded=!disk.expanded;paintDiskRows();
});

document.getElementById('cleanRescan').addEventListener('click',()=>{
  /* 长任务任务条：du 全量重扫本机实测可达数分钟——进度+已用时+心跳+取消 */
  const btn=document.getElementById('cleanRescan');
  if(btn)btn.textContent='正在扫（看顶部任务条）…';
  runLongTask('disk','存储重新扫描（du 安全清单目录）',()=>loadDisk(true),
    ['du 安全清单目录…','清理清单到 ~/Library/Logs…','比对上次快照…'])
    .catch(()=>{if(btn&&!disk.busy)btn.textContent='重新扫描';/* 已取消/失败：任务条自己给结论 */});
});

document.getElementById('cleanGo').addEventListener('click',()=>{
  if(!disk.loaded){toast(ico('hourglass'),'还在读清理清单，稍等一下再点');return}
  const picked=[...disk.picked].filter(k=>disk.rows.some(r=>r.e.key===k));
  if(!picked.length){toast(ico('check'),'没有勾选任何一项——那就什么都不动');return}
  const bytes=picked.reduce((s,k)=>{const r=disk.rows.find(x=>x.e.key===k);return s+(r?r.e.bytes:0)},0);
  confirmTrash(picked,bytes);
});

function confirmTrash(keys,bytes){
  // 长辈档：17px 一句话 + 一个大按钮 + 术语折叠「想看再看」；「先不动」按钮仍在（可发现的取消路径）
  confirmElder('要清理勾选的 '+keys.length+' 项吗？',
    '放心：只清理<b>缓存和临时文件</b>，你的文档、照片、聊天记录<b>一概不碰</b>。删掉的东西先进废纸篓，后悔随时找得回。',
    '会清理：'+esc(humanSize(bytes))+'（'+keys.length+' 项）　不会动：文档、照片、聊天记录　反悔：从废纸篓拖回来即可',
    '移到废纸篓',
    '术语与路径说明（给想看的人）：助手会先扫一遍确认这些仍是「可清」的缓存条目，再逐条移入废纸篓并核对验证；每一条都写入操作记录。废纸篓不会被自动清空。',
    async()=>{
      toast(ico('clean'),'正在动手：助手先扫一遍再逐条移…');
      try{
        const r=await window.steward.invoke('core:trash',keys);
        if(r&&r.ok&&r.data&&r.data.ok){
          toast(ico('check'),'已移到废纸篓 '+r.data.okCount+' 项 · 已记入操作记录，可还原');
        }else{
          const d=(r&&r.data)||{};
          toast(ico('warn'),(d.line||(r&&r.error)||'没动成：没办成或没验成').slice(0,120));
        }
        await loadDisk(false);
      }catch(e){toast(ico('warn'),'动手失败：'+String((e&&e.message)||e))}
    });
}

/* ===== 开关（守护类先确认） ===== */
function toggleAsk(sw,name){
  if(sw.classList.contains('on')){
    sw.classList.remove('on');toast(ico('check'),'已关闭「'+name+'」，相关系统设置已自动还原，已记入操作记录');
  }else{
    confirmAct('开启「'+name+'」','会修改一项系统休眠设置，改了什么、原值是多少都记在操作记录里，关掉开关即自动还原。','toggle','开启');
  }
}
/* 时长档选择：真改下一次「合盖不断网」用的分钟数；已经开着就按新档重下一次 */
function chipMinutes(el){
  const t=(el.textContent||'').trim();
  if(/\d+\s*分/.test(t))return parseInt(t,10);
  if(/\d+\s*时/.test(t))return parseInt(t,10)*60;
  return 240;
}
document.querySelectorAll('.durchip').forEach(d=>d.addEventListener('click',async()=>{
  d.parentElement.querySelectorAll('.durchip').forEach(x=>x.classList.remove('on'));
  d.classList.add('on');
  const mins=chipMinutes(d);
  const on=(document.getElementById('swLid')||{}).classList&&document.getElementById('swLid').classList.contains('on');
  if(!on){toast(ico('clock'),'时长已选 '+mins+' 分钟；下次打开「合盖不断网」就用这一档');return}
  try{
    const r=await window.steward.invoke('core:lid',{on:true,minutes:mins});
    if(r&&r.ok){toast(ico('check'),'已按 '+mins+' 分钟这一档重下，助手核对结果为准');hydrateStats();}
    else toast(ico('warn'),'没改成：'+String((r&&r.error)||'没有查到').slice(0,70));
  }catch(e){toast(ico('warn'),'没改成：'+String(e&&e.message||e).slice(0,60))}
}));
/* 其余开关一律要有自己的 onclick：没有 handler 的开关点了不许「假装开了」 */
document.querySelectorAll('.sw2:not(.dis)').forEach(s=>{
  if(!s.getAttribute('onclick')){
    s.style.pointerEvents='none';
    s.setAttribute('title','这一项还没接真，不给点');
  }
});

/* 清理勾选进状态对象：重扫/重画不再丢勾选（勾的是清理清单 key，不是 DOM） */
document.querySelectorAll('.ck:not(.lock)').forEach(c=>c.addEventListener('click',()=>c.classList.toggle('on')));

/* ===== 折叠更多 ===== */
function toggleMore(btn){
  const st=btn.nextElementSibling;
  const open=st.classList.toggle('open');
  btn.textContent=open?'收起更多清理项 ▴':'展开更多清理项（重复文件 · 大文件 · 深度扫描）▾';
}

/* ===== 场景 / Toast ===== */
function scene(msg){toast(ico('play'),msg)}
function toast(ic,msg){
  const t=document.createElement('div');t.className='toast';
  t.innerHTML='<span>'+ic+'</span><span>'+msg+'</span>';
  document.getElementById('toasts').appendChild(t);
  setTimeout(()=>{t.style.opacity='0';t.style.transition='opacity .3s';setTimeout(()=>t.remove(),320)},3400);
}
function preview(title,body){
  document.getElementById('mIc').innerHTML=ico('eye');
  document.getElementById('mIc').style.background='var(--ok-soft)';
  document.getElementById('mTitle').textContent='预览 · '+title;
  document.getElementById('mBody').textContent='下面是具体会涉及的内容，看清楚了再决定：';
  document.getElementById('mFate').innerHTML='<b>'+body+'</b>';
  const ok=document.getElementById('mOk');ok.textContent='明白了';ok.className='btn btn-gan';
  ok.onclick=()=>{closeModal();};
  openModalFx();
}

/* ===== 确认弹窗（风险分级） ===== */
const FATE={
  'restart-safe':ico('check')+' 会做：保存数据 → 重启这一个服务 → 给你前后对比。<br>'+ico('ban')+' 不会做：不碰其他程序、不动你的文件。<br>'+ico('undo')+' 出问题：操作记录可逐条还原。',
  'clean-all':ico('check')+' 会做：只清勾选类别的安全清单路径；先进废纸篓（管家不会自动清空废纸篓）。<br>'+ico('ban')+' 不会做：文档、照片、聊天记录、桌面，一概不碰。<br>'+ico('undo')+' 反悔：从废纸篓拖回来即可。',
  'speedup':ico('check')+' 会做：3 个小调整，全部记录、全部可还原。<br>'+ico('ban')+' 不会做：不结束你正在用的软件。<br>'+ico('chart')+' 做完给前后对比。',
  'launch':ico('check')+' 会做：停用 2 个自启动项（软件本体不受影响）。<br>'+ico('undo')+' 反悔：操作记录里一键恢复自启动。',
  'quit-app':ico('check')+' 会做：先请它保存、再退出。<br>'+ico('ban')+' 不会做：不删任何数据；不响应就跳过，绝不硬来。',
  'uninstall':ico('trash')+' 会删：应用 + 它的残留文件（清单先给你看）。<br>'+ico('ban')+' 不会做：不动你用这些软件做出的任何文件。<br>'+ico('undo')+' 找回：应用本体进了废纸篓（管家不自动清空废纸篓）。',
  'del-file':ico('trash')+' 会删：只有这一个文件。<br>'+ico('undo')+' 找回：先放进废纸篓（管家不自动清空废纸篓）。',
  'cmd-ask':'对方屏幕会弹「允许吗？」，点了才执行。<br>'+ico('scroll')+' 执行过程双方都有记录，随时可远程还原。',
  'cmd-danger':ico('warn')+' 大动作：双方屏幕都要确认，执行前 10 秒可反悔。<br>'+ico('scroll')+' 全程记录，谁执行的一清二楚。',
  'toggle':ico('gear')+' 会做：改一项系统设置并记录原值。<br>'+ico('undo')+' 反悔：关掉开关自动还原。',
  'pair':ico('key')+' 只有拿到对方屏幕上的配对码才能连上。<br>'+ico('ban')+' 连错 5 次自动停服；全程可取消。',
  'disc':ico('phone')+' 断开后双方横幅立即消失，会话写入日志。',
  'mv-home':ico('check')+' 会做：先复制到目标盘 → 逐文件验证 → 指向新位置 → 确认后才删原件。<br>'+ico('ban')+' 不会做：不动聊天记录内容本身；目标盘满了会先停下问你。<br>'+ico('undo')+' 反悔：任何一步失败会自动还原（原件原位不丢）；「一键搬回」这一版还没做，想搬回去得照操作记录里的搬家记录手工搬。',
  'restore':ico('warn')+' 该文件会恢复可运行状态。除非确认是误判，不建议还原。',
  'purge':ico('trash')+' 彻底删除，<b>不可恢复</b>（不进废纸篓）。',
  'upgrade':ico('check')+' 会做：逐个升级，数据全部保留。<br>'+ico('ban')+' 不会做：不改动你的配置和文件。失败的话错误原样给你看，包管理器留不留旧版本由它自己决定。',
  'install':ico('check')+' 由这台机器的包管理器安装（装的是它源里的货，我们不下安装包、不校签名）。<br>'+ico('scroll')+' 装完记入操作记录；要卸载回「软件商店」的已装清单里点卸载（只卸应用本体，残留另查）。',
  'plugin':ico('check')+' 这是浏览器扩展的只读盘点：能干什么权限都写在每条里。<br>'+ico('ban')+' 管家不代装卸，装卸在浏览器自己的扩展页做。'
};
function askConfirm(title,body,okText,danger,onOk){
  document.getElementById('mIc').innerHTML=danger?ico('warn'):ico('check');
  document.getElementById('mIc').style.background=danger?'var(--alarm-soft)':'var(--ok-soft)';
  document.getElementById('mTitle').textContent=title;
  document.getElementById('mBody').textContent=body;
  document.getElementById('mFate').innerHTML=danger?ico('scroll')+' 全程记录，能撤回就撤回；撤不回的一定先说清。':ico('scroll')+' 全程记录，执行过程逐行给你看。';
  const ok=document.getElementById('mOk');ok.textContent=okText;ok.className='btn '+(danger?'btn-danger':'btn-gan');
  ok.onclick=()=>{closeModal();if(typeof onOk==='function')onOk();};
  openModalFx();
}
function confirmAct(title,body,kind,okText){
  const danger=kind==='cmd-danger'||kind==='uninstall'||kind==='del-file';
  document.getElementById('mIc').innerHTML=danger?ico('warn'):ico('check');
  document.getElementById('mIc').style.background=danger?'var(--alarm-soft)':'var(--ok-soft)';
  document.getElementById('mTitle').textContent=title;
  document.getElementById('mBody').textContent=body;
  document.getElementById('mFate').innerHTML=FATE[kind]||ico('scroll')+' 全程记录，可还原。';
  const ok=document.getElementById('mOk');ok.textContent=okText;ok.className='btn '+(danger?'btn-danger':'btn-gan');
  ok.onclick=async()=>{
    closeModal();
    if(kind==='boost'){
      toast(ico('zap'),'正在让助手判过的残留进程优雅退出…');
      try{
        const r=await window.steward.invoke('core:boost');
        if(r&&r.ok)toast(ico('check'),r.note||'加速完成');
        else toast(ico('warn'),String((r&&(r.error||r.note))||'这次没办成').slice(0,90));
        loadKeepLog();hydrateHome();
      }catch(e){toast(ico('warn'),'没办成：'+String(e&&e.message||e).slice(0,60))}
      return;
    }
    // 没接真的动作，绝不假装做完
    toast(ico('warn'),'「'+title+'」还没接真，没有动你的系统');
  };
  openModalFx();
}
function confirmDanger(title,body,kind,okText){confirmAct(title,body,kind,okText);}
function closeModal(){document.getElementById('modalOv').style.display='none';}
document.getElementById('modalOv').addEventListener('click',e=>{if(e.target.id==='modalOv')closeModal()});

/* ===== 右键菜单：统一走文末 showCtxItems（原生壳：应用内弹原生 Menu.popup，见 v3 区）===== */
function hideCtx(){document.getElementById('ctxMenu').style.display='none';}

/* ===== 拖拽：首页瓦片排序 ===== */
(function(){
  const box=document.getElementById('homeTiles');
  let dragEl=null;
  box.addEventListener('dragstart',e=>{
    const t=e.target.closest('.tile');if(!t)return;
    dragEl=t;t.classList.add('dragging');e.dataTransfer.effectAllowed='move';
  });
  box.addEventListener('dragover',e=>{
    e.preventDefault();
    if(!dragEl)return;
    const after=[...box.querySelectorAll('.tile:not(.dragging)')].find(el=>e.clientY<el.getBoundingClientRect().top+el.offsetHeight/2);
    if(after)box.insertBefore(dragEl,after);else box.appendChild(dragEl);
  });
  box.addEventListener('dragend',()=>{if(dragEl){dragEl.classList.remove('dragging');dragEl=null;toast(ico('puzzle'),'首页顺序已调整（只在这次打开里有效，这版还不记忆顺序）')}});
})();

/* ===== 拖文件进清理区：这一版没接真删除路径，不放假控件。
 * （清理清单勾选→废纸篓那条路是通的；单个任意文件的安全删除排在后面版本。） ===== */

/* ===== 体检：真查（助手 check，八条判据各带出处） ===== */
/* P2#2：core:check 启动重复跑收敛——一处单飞缓存（15 秒 TTL），
 * 体检页 / 首页 hydrateHome / 底栏 paintStatusBar 全走这一处，不再各跑各的。 */
const checkCache={p:null,data:null,at:0};
const CHECK_TTL=15000;
function getCheck(force){
  if(!force&&checkCache.data&&Date.now()-checkCache.at<CHECK_TTL)return Promise.resolve(checkCache.data);
  if(checkCache.p)return checkCache.p;
  if(!window.steward||!window.steward.invoke)return Promise.resolve({ok:false,error:'浏览器预览读不到本机数据'});
  checkCache.p=window.steward.invoke('core:check').then(r=>{
    if(r&&r.ok){checkCache.data=r;checkCache.at=Date.now();markFresh();}
    checkCache.p=null;return r;
  }).catch(e=>{checkCache.p=null;return{ok:false,error:String((e&&e.message)||e)}});
  return checkCache.p;
}
let ckBusy=false;
async function runCheck(){
  if(ckBusy)return;
  if(!window.steward||!window.steward.invoke){toast(ico('warn'),'纯网页预览读不到体检，装成应用后再来');return}
  ckBusy=true;
  const bar=document.getElementById('ckbar'),msg=document.getElementById('ckmsg');
  const btn=document.getElementById('ckRun');
  const bh=document.getElementById('bhScan');
  if(btn)btn.disabled=true;
  if(bh)bh.disabled=true;
  bar.style.width='30%';msg.textContent='正在体检…（本机实查约 2~3 秒）';
  try{
    const r=await getCheck(true);
    bar.style.width='100%';
    if(!r||!r.ok){
      msg.textContent='没查成：'+((r&&r.error)||'没有查到')+'。这一格空着，不拿假结论填。';
      ringScore(null);
      toast(ico('warn'),'体检没查成，原因写在进度条下面');
      return;
    }
    const d=r.data||{};
    msg.innerHTML=ico('check')+' 查完了：'+(d.line||('共 '+((d.items||[]).length)+' 条'));
    renderCheck(d);
    toast(ico('pulse'),'体检完成：'+(d.line||''));
  }catch(e){
    msg.textContent='没查成：'+String((e&&e.message)||e);
  }finally{ckBusy=false;if(btn)btn.disabled=false;if(bh)bh.disabled=false}
}

const CK_ST={
  ok:['var(--ok-soft)','var(--ok)',ico('check')],
  warn:['var(--warn-soft)','var(--warn)',ico('warn')],
  unread:['var(--unreach-soft)','var(--faint)',ico('question')],
  alarm:['var(--alarm-soft)','var(--alarm)',ico('alarm')]
};
function renderCheck(d){
  const items=(d.items||[]).slice();
  const rank={alarm:0,warn:1,unread:2,ok:3};
  items.sort((a,b)=>(rank[a.status]??9)-(rank[b.status]??9));
  const tag=document.getElementById('ckTag');
  const warns=items.filter(x=>x.status==='warn'||x.status==='alarm').length;
  tag.className='badge '+(warns?'warn':'ok');
  tag.textContent=d.line||('共 '+items.length+' 条');
  document.getElementById('ckList').innerHTML=items.map((x,i)=>{
    const [bg,fg,ic]=CK_ST[x.status]||CK_ST.unread;
    const label=x.status==='ok'?'正常':x.status==='warn'?'要处理':x.status==='alarm'?'要紧':'读不到';
    const fix=x.fix&&x.status!=='ok'?'<div class="what">建议：'+esc(x.fix)+'</div>':'';
    const src=x.source?'<div class="what">出处：'+esc(x.source)+'</div>':'';
    // 体检的 Fix/Group 全由助手给（没病不给药方，界面只复述）；
    // group→页面路由收敛到 CK_ROUTE 一处映射表；跳转带 data-anchor，落页高亮到行（P1 锚点接线）。
    let op='';
    if(x.status!=='ok'&&x.group&&CK_ROUTE[x.group]){
      const r=CK_ROUTE[x.group];
      op='<button class="btn btn-ghost btn-sm" onclick="go(\''+r.g+'\',\''+r.t+'\','+i+')">'+r.n+'</button>';
    }
    return '<div class="res" data-anchor="ck'+i+'"><div class="st" style="background:'+bg+';color:'+fg+'">'+ic+'</div>'+
      '<div><b><span class="risk '+(x.status==='ok'?'safe':x.status==='warn'?'ask':x.status==='alarm'?'danger':'mute')+'">'+label+'</span>'+esc(x.title)+'</b>'+
      '<p>'+esc(x.value)+'</p>'+fix+src+'</div>'+op+'</div>';
  }).join('');
  document.getElementById('ckLine').textContent=''+(d.line||'')+'（'+(d.scope||'本机')+'，用时 '+(d.tookMs||0)+' ms）';
  // 磁盘/内存那两格如果助手判了 warn，hydrateReal 的概览保持不动——两处口径必须都是真的
  document.getElementById('ck-progress').querySelector('.desc').textContent='这一趟实测用时 '+(d.tookMs||0)+' ms。';
  ringScore(items);
  renderCheckDetail(items);
  updateStrip({ok:true,data:d}); // 状态条与 Dock 徽标同步（结论只来自实测）
}
/* 判据明细 + 修复引导：两张子页吃同一份助手 items；明细表可点行开检查器 */
function renderCheckDetail(items){
  const dt=document.getElementById('ckDetail');
  if(dt){
    if(!items.length){dt.innerHTML='<div class="hint">这一趟没有条目。</div>';}
    else dt.innerHTML='<div class="tw"><table class="tbl"><thead><tr><th>判据</th><th>实测</th><th>出处</th><th>状态</th></tr></thead><tbody>'+
      items.map((x,i)=>{
        const label=x.status==='ok'?'正常':x.status==='warn'?'要处理':x.status==='alarm'?'要紧':'读不到';
        const tone=x.status==='ok'?'safe':x.status==='warn'?'ask':x.status==='alarm'?'danger':'mute';
        const insp={icon:ico('pulse'),title:x.title,badge:label,tone,
          rows:[{k:'实测',v:esc(x.value||'—'),wide:1},{k:'结论来源',v:'实测引擎 Go check（界面只复述）'},
                {k:'出处',v:esc(x.source||'—'),wide:1}],
          actions:(x.fix&&x.status!=='ok')?[{label:'看修复引导',act:'checkup.goto',arg:{i:i}}]:[]};
        return '<tr data-insp="'+inspAttr(insp)+'"><td><b>'+esc(x.title)+'</b></td><td>'+esc(x.value||'—')+'</td>'+
          '<td class="mono" style="font-size:10.5px">'+esc(x.source||'—')+'</td>'+
          '<td><span class="risk '+tone+'">'+label+'</span></td></tr>';
      }).join('')+'</tbody></table></div>'+
      '<div class="trunc">结论来源：<b>实测引擎 Go check</b>，界面只复述、不自行判定 · 共 '+items.length+' 条</div>';
  }
  const fx=document.getElementById('ckFix');
  if(fx){
    const rows=items.filter(x=>x.fix&&x.status!=='ok');
    if(!rows.length){
      fx.innerHTML='<div class="err empty"><div class="eic">'+ico('sun')+'</div><div><b>这一趟没有需要修的</b><p>没拿到任何修复建议——空着是好事，不印假药方。</p></div></div>';
    }else{
      fx.innerHTML=rows.map((x,i)=>{
        const r=(x.group&&CK_ROUTE[x.group])||null;
        const btn=r?'<button class="btn btn-gan btn-sm" onclick="go(\''+r.g+'\',\''+r.t+'\',\'ck'+i+'\')">'+r.n+' →</button>'
                   :'<span class="badge mute">没拿到去处，按建议自行处理</span>';
        return '<div class="res" data-anchor="fix'+i+'"><div class="st" style="background:var(--warn-soft);color:var(--warn)">'+ico('gear')+'</div>'+
          '<div><b>'+esc(x.title)+'</b><p>'+esc(x.fix)+'</p></div>'+btn+'</div>';
      }).join('');
    }
  }
}

/* ===== 应用管理：装机清单（助手 apps 实扫） ===== */
const apps={data:null,loaded:false,busy:false,filter:'all',expanded:false,running:null,runningErr:'',q:''};
/* 「在运行」联表：装机清单 × 助手进程表。
 * 匹配口径：从运行进程的可执行路径里提「某.app/Contents/…」的包名，
 * 与装机条目的 name / path 末段比（小写）。拿不到进程表就如实说，不装作「都在运行」。 */
function runningSetFrom(d){
  const set=new Set();
  (d&&d.apps||[]).forEach(a=>{if(a&&a.name)set.add(String(a.name).toLowerCase())});
  (d&&d.procs||[]).forEach(p=>{
    const s=((p&&p.args)||'')+' '+((p&&p.comm)||'');
    const m=s.match(/\/([^/]+)\.app\//i);
    if(m)set.add(m[1].toLowerCase());
  });
  return set;
}
async function ensureRunning(){
  if(apps.running||apps.runningBusy)return;
  apps.runningBusy=true;
  try{
    const r=await window.steward.invoke('core:procs');
    if(r&&r.ok){apps.running=runningSetFrom(r.data);apps.runningErr='';}
    else{apps.runningErr=(r&&r.error)||'没有查到';}
  }catch(e){apps.runningErr=String((e&&e.message)||e)}
  finally{apps.runningBusy=false}
}
function isRunning(x){
  if(!apps.running)return false;
  if(apps.running.has(String(x.name||'').toLowerCase()))return true;
  const m=String(x.path||'').match(/\/([^/]+)\.app$/i);
  return !!(m&&apps.running.has(m[1].toLowerCase()));
}
async function loadApps(){
  if(apps.busy)return;
  if(!window.steward||!window.steward.invoke){
    document.getElementById('appsTag').textContent='浏览器预览 · 本机数据读不到';
    return;
  }
  apps.busy=true;
  const btn=document.getElementById('appsRescan');
  if(btn){btn.disabled=true;btn.textContent='正在实扫（约 15 秒）…'}
  try{
    const r=await window.steward.invoke('core:apps');
    if(!r||!r.ok){renderAppsError(r&&r.error);return}
    apps.data=r.data;apps.loaded=true;
    ensureRunning().then(()=>{if(apps.filter==='running')paintApps()});
    renderApps(r.data);
  }catch(e){renderAppsError(String((e&&e.message)||e))}
  finally{
    apps.busy=false;
    if(btn){btn.disabled=false;btn.innerHTML=ico('refresh')+' 重扫一遍'}
  }
}
function renderAppsError(msg){
  const tag=document.getElementById('appsTag');
  tag.className='badge alarm';tag.textContent='没有查到';
  document.getElementById('appsLine').textContent='没扫成：'+(msg||'未知原因')+'。不拿假清单填。';
  ['appsCnt','appsSize','appsUnsigned'].forEach(id=>{const el=document.getElementById(id);if(el){el.textContent='读不到';el.style.color='var(--faint)'}});
  document.getElementById('appsList').innerHTML='<div class="approw"><div class="apic">'+ico('warn')+'</div><div><b>没读到装机清单</b><p>'+esc(msg||'')+'</p></div><span class="sz">读不到</span></div>';
}
function appFilter(x){
  if(apps.filter==='big')return (x.bytes||0)>=1024**3;
  if(apps.filter==='unsigned')return !/签名可读|App Store/.test(x.signed||'');
  if(apps.filter==='system')return !!x.system;
  if(apps.filter==='running'){
    if(apps.runningErr)return false;
    return isRunning(x);
  }
  return true;
}
function renderApps(d){
  const list=(d.apps||[]).slice().sort((a,b)=>(b.bytes||0)-(a.bytes||0));
  const tag=document.getElementById('appsTag');
  tag.className='badge ok';tag.textContent=list.length+' 个应用（实测）';
  document.getElementById('appsLine').textContent=d.line||'';
  apps.rows=list;
  /* 模块数字卡（装机清单实测）：只复述这一趟扫出来的，量不到的写读不到 */
  const aCnt=document.getElementById('appsCnt'),aSz=document.getElementById('appsSize'),aUn=document.getElementById('appsUnsigned');
  if(aCnt){aCnt.textContent=list.length;aCnt.style.color='var(--ink)'}
  if(aSz){const ms=list.filter(x=>x.measured);
    aSz.textContent=ms.length?humanSize(ms.reduce((s,x)=>s+(x.bytes||0),0)):'读不到';
    aSz.style.color=ms.length?'var(--ink)':'var(--faint)'}
  if(aUn){aUn.textContent=list.filter(x=>!/签名可读|App Store/.test(x.signed||'')).length;aUn.style.color='var(--ink)'}
  paintApps();
}
function paintApps(){
  const top=25;
  if(apps.filter==='running'&&!apps.running&&!apps.runningErr){
    /* P1#8「在运行」假空窗修掉：进程表还没回来就明说在联表，绝不显示成空清单 */
    const m=document.getElementById('appsMore');if(m)m.style.display='none';
    document.getElementById('appsList').innerHTML='<div class="approw"><div class="apic">'+ico('hourglass')+'</div><div><b>正在联进程表…</b><p>「在运行」要拿助手进程表来对；读不到会如实说，不装作「都在运行」，也不装作「都没在」。</p></div><span class="sz">—</span></div>';
    return;
  }
  if(apps.filter==='running'&&apps.runningErr){
    const m=document.getElementById('appsMore');if(m)m.style.display='none';
    document.getElementById('appsList').innerHTML='<div class="approw"><div class="apic">'+ico('warn')+'</div><div><b>进程表读不到，「在运行」这一筛没法判</b><p>'+readFailLine(apps.runningErr)+' 不装作「都在运行」，也不装作「都没在」。</p></div><span class="sz">—</span></div>';
    return;
  }
  const rows=(apps.rows||[]).filter(appFilter).filter(x=>qMatch(apps.q,[x.name,x.path,x.bundleId,x.version]));
  const show=apps.expanded?rows:rows.slice(0,top);
  const box=document.getElementById('appsList');
  box.innerHTML=show.map(x=>{
    const size=x.measured?humanSize(x.bytes):'读不到';
    const signed=(x.signed||'').startsWith('签名可读')?'':' · '+esc(x.signed||'签名没查');
    const risk=x.system?'<span class="risk mute">系统</span>':((x.signed||'').startsWith('签名可读')?'<span class="risk safe">签名可读</span>':'<span class="risk ask">签名存疑</span>');
    const meta=[x.version?'v'+esc(x.version):'',esc((x.arch||'').replace('x86_64','Intel').replace('arm64','Apple Silicon'))].filter(Boolean).join(' · ');
    const op=x.system?'':('<div class="ops">'
      +(x.bundleId?'<button class="btn btn-ghost btn-sm" data-res="'+esc(x.bundleId)+'">查残留</button>':'')
      +'<button class="btn btn-danger btn-sm" data-un="'+esc(x.path)+'">卸载</button></div>');
    const insp={icon:x.system?ico('gear'):ico('box'),title:x.name||'(没名字)',
      badge:x.system?'系统自带':((x.signed||'').startsWith('签名可读')?'签名可读':'签名存疑'),
      tone:x.system?'mute':((x.signed||'').startsWith('签名可读')?'ok':'warn'),
      rows:[
        {k:'路径',v:esc(x.path||'—'),wide:1},
        {k:'包名',v:esc(x.bundleId||'读不到')},
        {k:'版本',v:esc(x.version||'读不到')},
        {k:'架构',v:esc((x.arch||'').replace('x86_64','Intel').replace('arm64','Apple Silicon'))||'读不到'},
        {k:'签名',v:esc(x.signed||'没查')},
        {k:'体积',v:size},
        {k:'运行中',v:isRunning(x)?'是':'否 / 判不了'}
      ],
      actions:x.system?[]:[].concat(
        x.bundleId?[{label:'查残留',act:'apps.residue',arg:{bundleId:x.bundleId}}]:[],
        [{label:'卸载',cls:'btn-danger',act:'apps.uninstall',arg:{path:x.path,name:x.name||''}}])};
    return '<div class="approw" data-insp="'+inspAttr(insp)+'"><div class="apic">'+(x.system?ico('gear'):ico('box'))+'</div>'+
      '<div style="min-width:0"><b>'+risk+esc(x.name||'(没名字)')+'</b>'+
      '<p>'+esc(x.path||'')+(meta?' · '+meta:'')+signed+'</p></div>'+
      '<span class="sz" style="flex:0 0 auto;white-space:nowrap;color:'+(x.measured?'':'var(--faint)')+'">'+size+'</span>'+op+'</div>';
  }).join('')||'<div class="approw"><div class="apic">·</div><div><b>这一筛没有应用</b><p>换个筛法看看。</p></div><span class="sz">—</span></div>';
  box.querySelectorAll('[data-res]').forEach(b=>b.addEventListener('click',()=>{
    const inp=document.getElementById('resBundle');
    if(inp)inp.value=b.dataset.res;
    queryResidue();
  }));
  box.querySelectorAll('[data-un]').forEach(b=>b.addEventListener('click',()=>{
    askConfirm('卸载「'+b.closest('.approw').querySelector('b').textContent.replace(/^签名可读|^签名存疑|^系统/,'')+'」？',
      '只把这一个 .app 移进废纸篓（管家不会自动清空废纸篓，后悔随时拖回来）。它的残留文件（偏好设置、缓存）之后可用下面的「应用残留」单独查。',
      '移到废纸篓',true,async()=>{
        try{
          const r=await window.steward.invoke('core:appsUninstall',[b.dataset.un]);
          if(r&&r.ok){toast(ico('check'),'已移到废纸篓（核对验成）· 已记入操作记录');await loadApps();}
          else toast(ico('warn'),'没动成：'+((r&&r.error)||'没办成'));
        }catch(e){toast(ico('warn'),'没动成：'+String((e&&e.message)||e))}
      });
  }));
  const more=document.getElementById('appsMore');
  const rest=rows.length-top;
  if(rest>0){more.style.display='block';more.textContent=apps.expanded?'收起 ▴':'展开其余 '+rest+' 个 ▾'}
  else more.style.display='none';
  paintHomeGrid();
}
document.getElementById('appsMore').addEventListener('click',()=>{apps.expanded=!apps.expanded;paintApps();});
document.getElementById('appsRescan').addEventListener('click',()=>loadApps());

/* ===== 应用残留：助手 apps residue（按 --bundle-id 查，不给就不查） =====
 * 「清理清单推出来的位置」与「真存在的残留」必须分开报：只报找到几处是吓唬人。
 * 界面只复述助手核对，敢不敢移到废纸篓以助手的 reclaim 字段为准。 */
let resBusy=false;
async function queryResidue(){
  if(resBusy)return;
  const inp=document.getElementById('resBundle');
  const bundle=(inp&&inp.value||'').trim();
  if(!bundle){toast(ico('info'),'先填包名（点上面清单里的「查残留」能自动带进来）');return}
  if(!window.steward||!window.steward.invoke){toast(ico('warn'),'浏览器预览读不到本机数据');return}
  resBusy=true;
  const btn=document.getElementById('resGo');
  if(btn){btn.disabled=true;btn.textContent='在查…'}
  try{
    const r=await window.steward.invoke('core:appsResidue',{bundleId:bundle});
    const box=document.getElementById('resList'),tag=document.getElementById('resTag');
    if(!r||!r.ok){
      box.innerHTML=rowHtml(ico('warn'),'残留读不到',readFailLine(r&&r.error),'');
      if(tag){tag.className='badge alarm';tag.textContent='读不到'}
      return;
    }
    const d=r.data||{};
    const list=d.residue||[],present=list.filter(x=>x.exists);
    if(tag){tag.className='badge ok';tag.textContent=(d.line||'').slice(0,60)}
    if(!list.length){
      box.innerHTML=rowHtml(ico('check'),'这个包名什么位置都没推出来','助手按这个 bundle-id 没推出任何已知位置——检查包名是不是写对了。','');
      return;
    }
    if(!present.length){
      box.innerHTML=rowHtml(ico('check'),'真存在的残留：0 处',''+esc(d.line||'清理清单推出来的位置这台机器上都没有。'),'');
      return;
    }
    box.innerHTML=list.map(x=>{
      const st=x.exists?(x.reclaim==='trash'?'<span class="badge ok">敢移废纸篓</span>':'<span class="badge mute">只报数</span>'):'<span class="badge mute">不存在</span>';
      const size=x.exists?(x.measured?humanSize(x.bytes):'读不到'):'—';
      const why=x.why?esc(x.why):'';
      const note=x.note?('（'+esc(x.note)+'）'):'';
      const insp={icon:x.exists?ico('copy'):'·',title:String(x.path).split('/').pop(),
        badge:st.replace(/<[^>]+>/g,''),tone:x.reclaim==='trash'?'ok':'mute',
        rows:[
          {k:'完整路径',v:esc(x.path||'—'),wide:1},
          {k:'状态',v:x.exists?(x.reclaim==='trash'?'敢移废纸篓':'只报数'):'不存在'},
          {k:'体积',v:size},
          {k:'说明',v:why+note||'—',wide:1}
        ]};
      return '<div class="approw" data-insp="'+inspAttr(insp)+'"><div class="apic">'+(x.exists?ico('copy'):'·')+'</div>'
        +'<div style="min-width:0"><b>'+esc(x.path)+'</b><p>'+why+note+'</p></div>'
        +'<span class="sz" style="color:'+(x.exists&&x.measured?'':'var(--faint)')+'">'+size+'</span>'+st+'</div>';
    }).join('')
    +'<div class="hint" style="margin-top:8px">'+esc(d.line||'')+'</div>';
  }catch(e){
    document.getElementById('resList').innerHTML=rowHtml(ico('warn'),'残留读不到',readFailLine(e&&e.message),'');
  }finally{
    resBusy=false;
    if(btn){btn.disabled=false;btn.textContent='查残留'}
  }
}
document.getElementById('resGo').addEventListener('click',queryResidue);

/* ===== 开机加速：真数（助手 boot 审计） ===== */
let bootBusy=false;
async function showBoot(){
  if(bootBusy)return;
  bootBusy=true;
  try{
    const r=await window.steward.invoke('core:boot');
    if(!r||!r.ok){toast(ico('warn'),'启动项读不到：'+((r&&r.error)||'没有查到'));return}
    const d=r.data||{};
    const items=(d.items||[]);
    const user=items.filter(x=>x.scope==='user');
    const sys=items.length-user.length;
    const unread=(d.unread||[]).map(u=>'· '+u).join('<br>');
    const rows=user.slice(0,14).map(x=>'· '+esc(x.label||'(没名字)')).join('<br>')+(user.length>14?('<br>… 还有 '+(user.length-14)+' 条'):'');
    preview('开机常驻审计（助手实扫）',
      '<b>用户域 '+user.length+' 条（能管理的就是这些）：</b><br>'+rows+
      '<br><br><b>系统域 '+sys+' 条</b>：改不动，也不拿它吓人。'+
      (unread?'<br><br><b style="color:var(--warn)">另有几路读不到：</b><br>'+unread:''));
    const n=document.getElementById('cmdBootN');
    if(n)n.textContent='用户域 '+user.length+' 条 · 系统域 '+sys+' 条（点看明细）';
  }catch(e){toast(ico('warn'),'启动项读不到：'+String((e&&e.message)||e))}
  finally{bootBusy=false}
}

/* ===== 合盖保护：真命令（助手 lid）===== */
async function toggleLid(sw){
  if(!window.steward||!window.steward.invoke){sw.classList.toggle('on');return}
  if(sw.dataset.busy)return;
  const on=!sw.classList.contains('on');
  const chip=document.querySelector('.durchip.on');
  // 档位文案是「15 分 / 1 时 / 4 时」：带「时」的换算成分钟，带「分」的就是分钟本身。
  const m=chip?(parseInt(chip.textContent,10)||1):60;
  const minutes=/时/.test(chip?chip.textContent:'')?m*60:m;
  if(on){
    askConfirm('开启「合盖不断网」（'+(minutes>=60?(minutes/60)+' 小时':minutes+' 分')+'档）',
      '会弹一次系统授权；授权后合上盖子任务照跑，到点自动还原。改了什么、原值多少，操作记录都有。',
      '去授权（弹窗后点允许）',false,()=>doLid(sw,true,minutes));
  }else{
    sw.classList.add('busy1');
    await doLid(sw,false,0);
  }
}
async function doLid(sw,on,minutes){
  sw.dataset.busy='1';
  sw.classList.toggle('on',on);
  try{
    const r=await window.steward.invoke('core:lid',{on,minutes});
    if(r&&r.ok){
      const s=(r.status&&r.status.ok)?r.status.data:null;
      if(on&&(s&&s.state==='on')){toast(ico('check'),'合盖保护已生效（'+minutes+' 分钟档，到期自动还原）');}
      else if(on){sw.classList.remove('on');toast(ico('warn'),'开关写进去了，但系统还没认——授权弹窗点了「允许」吗？没生效就再试一次');}
      else{toast(ico('check'),'合盖保护已撤，休眠行为恢复系统默认');}
      if(s)syncGuardSwitches(s);
    }else{
      sw.classList.toggle('on',!on);
      toast(ico('warn'),'没动成：'+((r&&r.error)||'没办成'));
    }
  }catch(e){sw.classList.toggle('on',!on);toast(ico('warn'),'没动成：'+String((e&&e.message)||e))}
  finally{delete sw.dataset.busy}
}

/* 应用筛选（只接管装机清单的筛选条；其他 chipbar 各有各的 wiring，不在这里统一兜） */
document.querySelectorAll('#appsBar .fchipbtn').forEach(b=>b.addEventListener('click',()=>{
  document.querySelectorAll('#appsBar .fchipbtn').forEach(x=>x.classList.remove('on'));
  b.classList.add('on');
  if(b.dataset.f){apps.filter=b.dataset.f;if(apps.loaded)paintApps();}
}));

/* ===== 悬浮球（真正的球是独立屏幕悬浮窗，这里只管设置开关与联动） ===== */
async function syncBallSwitch(){
  const sw=document.getElementById('ballSw');
  if(!sw||!window.steward)return;
  try{const st=await window.steward.invoke('float:state');
    sw.classList.toggle('on',!!(st&&st.visible));
  }catch(_){}
}
async function toggleBall(sw){
  if(!window.steward||!window.steward.invoke)return;
  try{
    const st=await window.steward.invoke('float:toggle');
    sw.classList.toggle('on',!!st.visible);
    toast(ico('bot'),st.visible?'悬浮球已显示，常驻屏幕右侧，可拖到任意位置':'悬浮球已隐藏，随时回这里再打开');
  }catch(_){toast(ico('bot'),'悬浮球开关没反应，重启管家再试试');}
}
syncBallSwitch();
window.steward&&window.steward.on&&window.steward.on('main:nav',p=>{go(p)});

/* ===== 原生壳菜单事件（快捷键全在应用菜单层注册，这里只接动作）=====
 * ⌘K 命令面板 / ⌥⌘I 检查器 / ⌘R 重读 / ⌘1~0 切组 / ⇧⌘E 导出操作记录 / ⌘/ 快捷键说明 */
if(window.steward&&window.steward.on){
  window.steward.on('cmdk:open',()=>palOpen());
  window.steward.on('insp:toggle',()=>{
    const ins=document.getElementById('inspector');
    if(ins&&ins.classList.contains('open')){hideInspector();return}
    const row=document.querySelector('.page.on [data-insp]');
    if(row)row.click();
  });
  window.steward.on('rescan:current',()=>{if(typeof rescanCurrent==='function')rescanCurrent()});
  window.steward.on('nav:goto',idx=>{const g=GROUPS[Number(idx)];if(g)goG(g.id)});
  window.steward.on('ledger:export',async()=>{
    if(!window.steward||!window.steward.invoke)return;
    const r=await getActions(true);
    const recs=((r&&r.ok&&r.data&&r.data.records)||[]).slice().reverse();
    if(!recs.length){toast(ico('info'),'操作记录还没有记录，没东西可导出');return}
    const lines=['昱弘管家 · 操作记录（导出于 '+new Date().toLocaleString()+'）',''];
    recs.forEach(x=>{lines.push('- '+(x.at||x.ts||'—')+' · '+(x.capability||'动作')+' · '+(x.intent||'')+(x.verified===false?' · 没验成':' · 已记录'))});
    lines.push('','出处：助手 actions（原值与回滚方式见「运行 · 操作记录」）');
    try{
      const er=await window.steward.invoke('ledger:export',{json:lines.join('\n')});
      toast(er&&er.ok?ico('check'):ico('warn'),er&&er.ok?('已导出：'+er.path):('没导出：'+((er&&er.error)||'已取消')));
    }catch(e){toast(ico('warn'),'没导出：'+String(e&&e.message||e).slice(0,80))}
  });
  window.steward.on('help:shortcuts',()=>toast(ico('kbd'),'⌘K 命令面板 · ⌘R 重读本页 · ⌘1~0 切模块 · ⌥⌘I 检查器 · ↑↓ 选行 · ⏎ 详情 · Esc 关闭'));
}

/* ===== 外观三档（跟随系统/深/浅）：走 nativeTheme.themeSource，
 * 渲染层 prefers-color-scheme 与窗口底色同源联动，不另算一遍 ===== */
(function(){
  const seg=document.getElementById('themeSeg');if(!seg)return;
  const paint=cur=>seg.querySelectorAll('.durchip').forEach(b=>b.classList.toggle('on',(b.dataset.th||'system')===cur));
  seg.querySelectorAll('.durchip').forEach(b=>b.addEventListener('click',async()=>{
    const m=b.dataset.th||'system';
    if(!window.steward||!window.steward.invoke){paint(m);return}
    try{const r=await window.steward.invoke('theme:set',m);paint(r&&r.theme||m);}
    catch(_){paint(m)}
  }));
  if(window.steward&&window.steward.invoke){
    window.steward.invoke('theme:get').then(t=>paint(t&&t.theme||'system')).catch(()=>{});
  }
})();

/* ===== 按平台收口界面（唯一口径来自主进程 ui:modules） =====
 * 三条规矩：
 *  1. 平台不成立的模块整块撤掉（侧栏、页面、快捷键一起），苹果没有 C 盘就不摆 C 盘搬家；
 *  2. status=todo 的模块：页内零控件，只留「还没做」说明，不演假功能；
 *  3. status=demo 的模块：页顶挂一条「演示内容」横幅，数字当示例看，别当真账。
 * 另外按平台换词：废纸篓↔回收站、访达↔资源管理器、⌘↔Ctrl。
 */
function osWord(text){
  const win=window.steward&&window.steward.platform==='win32';
  const lin=window.steward&&window.steward.platform==='linux';
  if(!win&&!lin) return text;
  const dict=win
    ?[['废纸篓','回收站'],['访达','资源管理器'],['菜单栏','任务栏'],['⌘','Ctrl'],['dmg','安装包']]
    :[['废纸篓','回收站'],['访达','文件管理器'],['菜单栏','顶栏'],['⌘','Ctrl']];
  let out=text;
  for(const [a,b] of dict) out=out.split(a).join(b);
  return out;
}
function localizeWords(root){
  const walk=document.createTreeWalker(root,NodeFilter.SHOW_TEXT,{acceptNode(n){
    const p=n.parentElement;
    if(!p||/^(SCRIPT|STYLE)$/.test(p.tagName))return NodeFilter.FILTER_REJECT;
    return NodeFilter.FILTER_ACCEPT;
  }});
  const nodes=[];while(walk.nextNode())nodes.push(walk.currentNode);
  for(const n of nodes){const t=osWord(n.nodeValue);if(t!==n.nodeValue)n.nodeValue=t;}
}
async function bootUi(){
  let info=null;
  try{info=await window.steward.invoke('ui:modules')}catch(_){}
  if(!info||!Array.isArray(info.modules)||!info.modules.length){localizeWords(document.body);return}
  const ok=new Set(info.modules.map(m=>m.id));
  const byId={};for(const m of info.modules)byId[m.id]=m;

  // 1) 平台不成立的页面：整页撤掉；组里一页都不剩的连侧栏项一起撤
  document.querySelectorAll('.page[id^="p-"]').forEach(el=>{
    if(!ok.has(el.id.slice(2))) el.remove();
  });
  // 首页功能宫格：目标页不存在的格子一起撤（不摆死入口）
  document.querySelectorAll('#funcGrid .fg').forEach(el=>{
    if(!document.getElementById('p-'+el.dataset.pg))el.remove();
  });
  GROUPS.forEach(g=>{
    g.pages=g.pages.filter(p=>ok.has(p.pg));
    const nav=document.querySelector('.nitem[data-g="'+g.id+'"]');
    if(nav&&!g.pages.length)nav.remove();
  });
  // 2) 平台成立的 tab：C 盘搬家只在 win32 的 GROUPS 里（上面按 p-move 存在性已过滤）
  // 侧栏序号跟着剩下的组重排（⌘1~9、0）
  const alive=GROUPS.filter(g=>g.pages.length);
  document.querySelectorAll('.nitem[data-g]').forEach(el=>{
    const k=el.querySelector('.kbd');
    if(!k)return;
    const i=alive.findIndex(g=>g.id===el.dataset.g);
    k.textContent=(i>=0&&i<9)?String(i+1):(i===9?'0':'');
  });

  for(const m of info.modules){
    const page=document.getElementById('p-'+m.id);
    if(!page)continue;
    if(m.status==='todo'){
      const nav=(()=>{const h=PAGE_HOME[m.id];return h?document.querySelector('.nitem[data-g="'+h[0]+'"]'):null})();
      if(nav&&!nav.querySelector('.bdg')){const s=document.createElement('span');s.className='bdg';s.style.cssText='background:var(--line);color:var(--muted);font-weight:600';s.textContent='未上线';nav.appendChild(s);}
      // 零控件：除页头说明文字外全部收起（页头里的按钮也算控件，一起收），只留一句实话
      [...page.children].forEach(c=>{if(!c.classList.contains('pg-head'))c.style.display='none';});
      page.querySelectorAll('.pg-head .btn,.pg-head button').forEach(b=>{b.style.display='none';});
      const card=document.createElement('div');
      card.className='card';
      card.style.cssText='margin-top:18px;padding:28px;text-align:center';
      card.innerHTML='<div style="font-size:26px">'+ico('warn')+'</div>'+
        '<div style="font-weight:700;margin:10px 0 6px">这个功能还没做</div>'+
        '<div style="color:var(--muted);font-size:13px;line-height:1.7;max-width:520px;margin:0 auto">'+
        (m.note||'还在排队')+'<br>没做就先不摆按钮——摆出来点了没反应的，比不摆更烦人。</div>';
      page.appendChild(card);
    }
    if(m.status==='demo'&&!page.querySelector('.demo-banner')){
      /* 状态条语汇（原生壳 §3）：琥珀点+一句话，不再整条横幅 */
      const b=document.createElement('div');
      b.className='demo-banner';
      b.textContent='示例数据演示中：标「本机实测」的才是真账，其余当示例看。';
      const head=page.querySelector('.pg-acts');
      (head?head.after(b):page.prepend(b));
    }
  }
  // 3) 当前 hash 指向被撤掉的页 → 回今日
  const cur=(location.hash||'').slice(1);
  const mG=cur.match(/^g\/([\w-]+)\/([\w-]+)$/);
  if(mG){if(!goG(mG[1],mG[2]))go('today');}
  else if(cur&&!ok.has(cur)){go('home');}
  localizeWords(document.body);
}
bootUi();

/* ===== 软件商店：目录与装卸都问这台机器的包管理器（macOS=Homebrew / Windows=winget） ===== */
const store={status:null,rows:[],mode:'installed',busy:false,checked:null};
function storeKind(k){return k==='cask'?'应用':k==='formula'?'命令行':'软件';}
function storeRowHtml(r){
  const inst=r.installed?'<span class="badge ok">已装</span>':'';
  const ops=[];
  if(r.installed){
    ops.push('<button class="btn btn-ghost btn-sm" data-act="upgrade" data-name="'+r.name+'" data-kind="'+(r.kind||'')+'">升级</button>');
    ops.push('<button class="btn btn-danger btn-sm" data-act="uninstall" data-name="'+r.name+'" data-kind="'+(r.kind||'')+'">卸载</button>');
  }else{
    ops.push('<button class="btn btn-gan btn-sm" data-act="install" data-name="'+r.name+'" data-kind="'+(r.kind||'')+'">安装</button>');
  }
  return rowInsp('<div class="approw" style="align-items:center">'+
    '<div class="apic">'+(r.kind==='cask'?ico('monitor'):r.kind==='formula'?ico('kbd'):ico('box'))+'</div>'+
    '<div style="min-width:0"><b>'+r.name+'</b> '+inst+
      '<p style="white-space:nowrap;overflow:hidden;text-overflow:ellipsis;max-width:640px">'+
      (r.desc?r.desc:(r.from&&r.to?'版本 '+r.from+' → '+r.to:(r.version?'版本 '+r.version:'目录里的软件')))+' · '+storeKind(r.kind)+'</p></div>'+
    '<div class="ops">'+ops.join('')+'</div></div>',
    {icon:r.kind==='cask'?ico('monitor'):r.kind==='formula'?ico('kbd'):ico('box'),title:r.name,
      badge:r.installed?'已装':'未装',tone:r.installed?'ok':'mute',
      rows:[
        {k:'种类',v:storeKind(r.kind)},
        {k:'描述',v:esc(r.desc||'—'),wide:1},
        {k:'版本',v:esc(r.version||'—')+(r.from&&r.to?('（'+esc(r.from)+' → '+esc(r.to)+'）'):'')},
        {k:'来源',v:esc((store.status&&store.status.label)||'这台机器的包管理器')}
      ],
      actions:[{label:r.installed?'升级':'安装',cls:r.installed?'btn-ghost':'btn-gan',
        act:'store.'+(r.installed?'upgrade':'install'),arg:{name:r.name,kind:r.kind||''}}]
        .concat(r.installed?[{label:'卸载',cls:'btn-danger',act:'store.uninstall',arg:{name:r.name,kind:r.kind||''}}]:[])});
}
function storeRender(){
  const list=document.getElementById('storeList'),cnt=document.getElementById('storeCount');
  if(!list)return;
  if(!store.rows.length){
    list.innerHTML=(store.mode==='outdated'&&store.checked===false)
      ?'<div class="hint">这一版还没接版本检查，读不到可升级清单——不是「都已是新版」。</div>'
      :'<div class="hint">没有条目。换个关键词，或点「刷新」。</div>';
  }
  else list.innerHTML=store.rows.map(storeRowHtml).join('');
  if(cnt)cnt.textContent=store.rows.length+' 条';
  list.querySelectorAll('button[data-act]').forEach(b=>b.addEventListener('click',()=>{
    const name=b.dataset.name,kind=b.dataset.kind,act=b.dataset.act;
    if(act==='install')storeInstall(name,kind);else if(act==='uninstall')storeUninstall(name,kind);else storeUpgrade(name,kind);
  }));
}
function storeLog(line){
  const card=document.getElementById('storeLogCard'),pre=document.getElementById('storeLog');
  if(!card||!pre)return;
  card.style.display='block';
  pre.textContent+=line;
  pre.scrollTop=pre.scrollHeight;
}
function storeBusy(on,msg){
  store.busy=on;
  const el=document.getElementById('storeBusy');
  if(el){el.style.display=on?'inline':'none';if(msg)el.innerHTML=ico('hourglass')+' '+msg}
}
async function storeInit(){
  const note=document.getElementById('storeNote');
  try{
    const st=await window.steward.invoke('store:status');
    store.status=st;
    if(!st.ok){if(note)note.textContent='这台机器还装不了软件：'+st.error;return;}
    const src=document.getElementById('storeSrc');
    if(src)src.textContent='目录来自这台机器的 '+st.label+'（'+st.version+'）：上万个软件，装、卸、升级都是真的。';
    await storeShow('installed');
  }catch(e){if(note)note.textContent='商店没启动起来：'+e}
}
async function storeRefresh(){
  if(store.mode==='installed')await storeShow('installed');
  else if(store.mode==='outdated')await storeShow('outdated');
  else await storeSearch();
}
async function storeShow(mode){
  store.mode=mode;
  const title=document.getElementById('storeListTitle'),note=document.getElementById('storeNote');
  ['storeTabInstalled','storeTabOutdated'].forEach(id=>{const b=document.getElementById(id);if(b)b.className='btn btn-ghost';});
  if(title)title.textContent=mode==='outdated'?'有新版本的软件':'已安装的软件';
  const tab=document.getElementById(mode==='outdated'?'storeTabOutdated':'storeTabInstalled');
  if(tab)tab.className='btn btn-gan';
  storeBusy(true,'读目录…');
  try{
    const r=mode==='outdated'?await window.steward.invoke('store:outdated'):await window.steward.invoke('store:installed');
    if(!r.ok){store.rows=[];store.checked=null;storeRender();if(note)note.textContent='读不到：'+r.error;return}
    store.checked=r.checked;
    store.rows=(r.rows||[]).map(x=>({...x,installed:true}));
    if(note)note.textContent=(mode==='outdated'
      ?(r.checked===false
        ?'可升级检查这一版还没接（'+((r.note||'版本核对没编').slice(0,80))+'），所以读不到「哪些有新版」——这不是「都已经是新版」。'
        :(store.rows.length?'这些是新版本可升的。升级由包管理器执行，配置与数据保留。':'都已经是新版，没有要升的。'))
      :'这是这台机器上真正装着的（'+store.rows.length+' 个）。卸载是真卸，命令会先给你看。')
      +(r.versionError?' 版本号这一趟读不到：'+r.versionError:'');
    storeRender();
  }catch(e){if(note)note.textContent='读不到：'+e}
  finally{storeBusy(false);}
}
async function storeSearch(){
  const q=document.getElementById('storeQ');
  const kw=(q&&q.value||'').trim();
  if(!kw){toast(ico('search'),'先输个软件名，比如 wget、ffmpeg');return}
  store.mode='search';
  ['storeTabInstalled','storeTabOutdated'].forEach(id=>{const b=document.getElementById(id);if(b)b.className='btn btn-ghost';});
  const title=document.getElementById('storeListTitle'),note=document.getElementById('storeNote');
  if(title)title.textContent='搜索：'+kw;
  storeBusy(true,'搜目录…');
  try{
    const r=await window.steward.invoke('store:search',kw);
    if(!r.ok){store.rows=[];storeRender();if(note)note.textContent='搜不了：'+r.error;return}
    store.rows=r.rows||[];
    if(note)note.textContent=store.rows.length?'找到 '+store.rows.length+' 个。装之前会让你确认，装完回「已安装」看。':'没搜到。换个名字试试（英文名更准）。';
    storeRender();
  }catch(e){if(note)note.textContent='搜不了：'+e}
  finally{storeBusy(false);}
}
async function storeRun(action,name,kind){
  storeBusy(true,'执行中：'+name);
  const card=document.getElementById('storeLogCard'),pre=document.getElementById('storeLog');
  if(card)card.style.display='block';if(pre)pre.textContent='$ '+store.status.label+' '+action+' '+name+'\n';
  try{
    const r=await window.steward.invoke('store:'+action,{name:name,kind:kind});
    if(!r.ok){toast(ico('warn'),'没跑起来：'+r.error);storeBusy(false);}
  }catch(e){toast(ico('warn'),'没跑起来：'+e);storeBusy(false);}
}
function storeInstall(name,kind){
  askConfirm('安装 '+name+'？','来源：'+(store.status&&store.status.label||'包管理器')+'。执行命令会原样回显，装完立即能查到。这一步会真装到这台电脑上。','安装',false,()=>storeRun('install',name,kind));
}
function storeUninstall(name,kind){
  askConfirm('卸载 '+name+'？','会真从这台电脑上卸载。属于「危险·不替你做」那一档，所以要你亲手点。','卸载',true,()=>storeRun('uninstall',name,kind));
}
function storeUpgrade(name,kind){
  askConfirm('升级 '+name+'？','由包管理器执行，配置与数据保留；万一失败，错误会原样给你看。','升级',false,()=>storeRun('upgrade',name,kind));
}
if(window.steward&&window.steward.on)window.steward.on('store:progress',p=>{
  if(p&&p.chunk)storeLog(p.chunk);
  if(p&&p.done){
    storeBusy(false);
    toast(p.ok?ico('check'):ico('warn'),p.ok?'执行完成':'执行失败，看下面的输出');
    if(store.mode==='installed')storeShow('installed');else if(store.mode==='search')storeSearch();
  }
});

/* ===== 速度与守护：接助手 stats / status =====
 * 指标只认助手的实测；取不到就写「读不到」+ 助手的原因，
 * 绝不拿「CPU 18%」这种看着舒服的假数糊上去。
 */
let statsBusy=false;
async function hydrateStats(){
  if(!window.steward||!window.steward.invoke||statsBusy)return;
  statsBusy=true;
  try{
    const [r,st]=await Promise.all([
      window.steward.invoke('core:stats').catch(e=>({ok:false,error:String((e&&e.message)||e)})),
      window.steward.invoke('core:status').catch(e=>({ok:false,error:String((e&&e.message)||e)}))
    ]);
    const busy=document.getElementById('kTilesBusy'),busyN=document.getElementById('kTilesBusyN');
    const hot=document.getElementById('kTilesHot'),hotN=document.getElementById('kTilesHotN');
    if(r&&r.ok){
      const d=r.data||{},cpu=Math.round((d.cpu&&d.cpu.busyPct)||0);
      const mt=(d.mem&&d.mem.total)||0,mu=(d.mem&&d.mem.used)||0;
      if(busy){
        busy.textContent=cpu<THRESH.cpuQuiet?'轻松':cpu<THRESH.cpuBusy?'有点忙':'忙得很';
        busy.style.color=cpu<THRESH.cpuQuiet?'var(--ok)':cpu<THRESH.cpuBusy?'var(--warn)':'var(--alarm)';
      }
      if(busyN&&mt)busyN.textContent='CPU '+cpu+'% · 内存 '+(mu/GB2).toFixed(1)+'/'+(mt/GB2).toFixed(0)+' GB（'+Math.round(mu/mt*100)+'%）';
      const ps=Array.isArray(d.procs)?d.procs:[];
      if(ps.length&&hot){
        const top=ps.slice().sort((a,b)=>(b.cpuPct||0)-(a.cpuPct||0))[0];
        hot.style.color='var(--ink)';
        hot.textContent=String((top.comm||'?')).split('/').pop().slice(0,14);
        if(hotN){
          const c=typeof top.cpuPct==='number'?top.cpuPct.toFixed(1):top.cpuPct;
          const m=typeof top.memPct==='number'?top.memPct.toFixed(1):top.memPct;
          hotN.textContent='CPU '+c+'% · 内存占 '+m+'%';
        }
      }else if(hot){
        hot.textContent='读不到';hot.style.color='var(--faint)';
        if(hotN)hotN.textContent=(d.procsError||'这一趟没取到进程榜').slice(0,46);
      }
    }else{
      if(busy){busy.textContent='读不到';busy.style.color='var(--faint)'}
      if(busyN)busyN.textContent='没有查到：'+((r&&r.error)||'未知');
      if(hot){hot.textContent='读不到';hot.style.color='var(--faint)'}
      if(hotN)hotN.textContent='没有查到';
    }
    syncGuardSwitches(st&&st.ok?st.data:null);
    const g=document.getElementById('kTilesGuard'),gN=document.getElementById('kTilesGuardN');
    if(g&&st&&st.ok){
      const s=st.data||{};
      if(s.state==='on'||s.lidClosed||s.sleepDisabled>0){
        g.style.color='var(--gan)';g.textContent='合盖不断网';
        gN.textContent=s.until?('到 '+String(s.until).slice(5,16).replace('T',' ')+' 自动还原'):'断电休眠已挡住（'+s.sleepDisabled+' 分钟档）';
      }else if(s.keepAwakeActive){
        g.style.color='var(--gan)';g.textContent='屏幕常亮中';gN.textContent='只是防锁屏，没改系统设置';
      }else{
        g.style.color='var(--muted)';g.textContent='没在守护';
        gN.textContent='合盖就正常休眠'+(s.agentLoaded?' · 常驻助手在跑':'');
      }
    }else if(g){
      g.textContent='读不到';gN.textContent='没有查到';
    }
  }finally{statsBusy=false}
}
setInterval(()=>{
  if(document.hidden)return;
  const page=document.querySelector('.page.on');
  if(page&&page.id==='p-keep')hydrateStats();
},10000);

/* ===== 菜单栏图标：接助手 tray（只读盘点 + 收纳区真隐藏）=====
 * 界面不判任何事：哪格是谁、能不能动、动成没成，全是助手核对的原话。
 * 隐藏的真实效果由管家的菜单栏收纳格完成（图标真消失），这里只发指令、复述结果。 */
const mb={loaded:false,busy:false,data:null};
function mbEsc(s){return esc(s)}
async function menuScan(force){
  if(!window.steward||!window.steward.invoke)return;
  if(mb.busy)return;
  mb.busy=true;
  const btn=document.getElementById('mbRescan');
  if(btn){btn.disabled=true;btn.textContent='正在看…'}
  try{
    const r=await window.steward.invoke('tray:status');
    if(!r||!r.ok){mbError(r&&r.error);return}
    mb.data=r.data;mb.loaded=true;renderMenu(r.data);
  }catch(e){mbError(String((e&&e.message)||e))}
  finally{mb.busy=false;if(btn){btn.disabled=false;btn.textContent='重新看一次'}}
}
function mbError(msg){
  const t=document.getElementById('mbSummary');
  if(t)t.innerHTML='<b style="color:var(--alarm)">读不到：</b>'+esc(msg||'没有查到');
  const rows=document.getElementById('mbRows');
  if(rows)rows.innerHTML='';
}
function renderMenu(d){
  const icons=(d.items||[]).filter(it=>it.shape==='一格图标');
  const s=document.getElementById('mbSummary');
  if(s)s.innerHTML=esc(d.line||('菜单栏上 '+icons.length+' 格图标'))+
    '<span class="badge ok" style="margin-left:8px;vertical-align:1px">本机实测</span>'+
    ((d.errors||[]).length?'<div style="color:var(--warn);font-size:12px;margin-top:4px">少了一处：'+d.errors.map(mbEsc).join('；')+'</div>':'');
  const ax=document.getElementById('mbAx');
  if(ax)ax.style.display=d.axTrusted?'none':'flex';
  const scope=document.getElementById('mbScope');
  if(scope){scope.style.display='block';scope.textContent='口径：'+(d.scope||'没拿到口径句');}
  const rows=document.getElementById('mbRows');
  if(!rows)return;
  if(!icons.length){rows.innerHTML='<p class="desc">这一趟菜单栏上一格图标都没读到——上面那句总结写了具体是哪一路没读到，不是「你的菜单栏很空」。</p>';return}
  let html='';
  for(const it of icons){
    const name=it.label&&it.label!==it.owner?(it.owner+'（'+it.label+'）'):it.owner;
    const meta=[it.kind,it.hidden?(it.phantom?'已隐藏（这一趟不在菜单栏上）':(it.route==='stash'?'已收进收纳区':'已隐藏')):null]
      .filter(Boolean).map(x=>esc(x)).join(' ｜ ');
    let ops='';
    if(it.hidden){
      if(it.canHide&&it.key)ops='<button class="btn btn-ghost btn-sm" onclick="menuAct(\'show\',\''+encodeURIComponent(it.key)+'\',this)">显示回来</button>';
    }else{
      if(it.canHide&&it.key)ops+='<button class="btn btn-gan btn-sm" onclick="menuHide(\''+encodeURIComponent(it.key)+'\',\''+esc(name).replace(/'/g,'')+'\',this)">收起来</button>';
    }
    if(it.canClose&&it.key)ops+='<button class="btn btn-ghost btn-sm" style="color:var(--alarm)" onclick="menuClose(\''+encodeURIComponent(it.key)+'\',\''+esc(name).replace(/'/g,'')+'\',this)">退出应用</button>';
    const note=it.hidden&&it.hideNote?'<p style="font-size:11.5px;color:var(--muted)">'+esc(it.hideNote)+'</p>':(!it.hidden&&!it.canHide&&it.hideNote?'<p style="font-size:11.5px;color:var(--muted)">'+esc(it.hideNote)+'</p>':'');
    html+='<div class="clean-item" style="align-items:flex-start"><span class="dot" style="background:'+(it.hidden?'var(--muted)':it.kind==='第三方'?'var(--gan)':'var(--ok)')+';margin-top:8px"></span>'+
      '<div><b>'+esc(name)+'</b><p style="font-size:12px;color:var(--muted)">'+meta+'</p>'+note+'</div>'+
      '<span style="flex:1"></span><div style="display:flex;gap:8px;flex-wrap:wrap">'+ops+'</div></div>';
  }
  rows.innerHTML=html;
  const more=(d.items||[]).length-icons.length;
  if(more>0)rows.innerHTML+='<p class="desc">另有 '+more+' 格不是图标（覆盖层/占位窗），不作为开关对象，没铺出来。</p>';
}
function menuHide(key,name,btn){
  const k=decodeURIComponent(key);
  askConfirm('收起「'+name+'」？','会尝试把它从菜单栏收起来（系统格直接拿走；应用图标收进管家收纳区），收没收成以收起后的重读回执为准。应用继续跑，随时能显示回来。','收起来',false,()=>menuRun('hide',k,btn));
}
function menuClose(key,name,btn){
  const k=decodeURIComponent(key);
  askConfirm('让「'+name+'」退出？','图标跟着应用一起消失。属于会动到别人的操作，所以要你亲手点。苹果自带的不从这里关。','退出',true,()=>menuRun('close',k,btn));
}
async function menuRun(act,key,btn){
  if(btn){btn.disabled=true}
  try{
    const r=await window.steward.invoke('tray:action',{act,key});
    const line=r&&r.ok&&r.data&&r.data.line?r.data.line:(r&&r.error?r.error:'没拿到结论');
    toast(r&&r.ok?ico('check'):ico('warn'),line);
    menuScan(false);
  }catch(e){toast(ico('warn'),String((e&&e.message)||e));if(btn)btn.disabled=false}
}
async function menuAllowAx(){
  try{
    const r=await window.steward.invoke('tray:allowax');
    toast(r&&r.ok?ico('check'):ico('warn'),(r&&r.data&&r.data.line)||'已请系统弹出授权，放行后可能要再开一次管家');
    menuScan(false);
  }catch(e){toast(ico('warn'),String((e&&e.message)||e))}
}

/* ===== 启动：先取一轮真数，再走深链 ===== */
if(window.steward&&window.steward.invoke){
  loadDisk(false);
  hydrateStats();
  hydrateHome();
}
if(location.hash)go(location.hash.slice(1));


/* ===== 守护开关与真状态对齐 =====
 * 开关画成什么样，以助手 status 的核对结果为准；「看起来开着、系统里没开」
 * 是最害人的那种错，这里绝不许出现。*/
function syncGuardSwitches(s){
  const lidOn=!!(s&&(s.state==='on'||s.sleepDisabled>0));
  const lid=document.getElementById('swLid');
  if(lid&&!lid.dataset.busy)lid.classList.toggle('on',lidOn);
  const keep=document.getElementById('swKeep');
  if(keep&&!keep.dataset.busy)keep.classList.toggle('on',!!(s&&s.keepAwakeActive));
  const hg=document.getElementById('homeGuard'),hgN=document.getElementById('homeGuardN');
  if(hg){
    if(lidOn){hg.style.color='var(--ok)';hg.textContent='守护中';
      if(hgN)hgN.textContent='合盖不断网'+(s.until?' · 到 '+String(s.until).slice(5,16):'')}
    else{hg.style.color='var(--muted)';hg.textContent='没在守护';
      if(hgN)hgN.textContent='合盖就正常休眠，需要时去开'}
  }
}

/* 屏幕常亮：真命令（助手 keepawake）。生效没生效只认 status 核对。 */
async function toggleKeepAwake(sw){
  if(!window.steward||!window.steward.invoke){sw.classList.toggle('on');return}
  if(sw.dataset.busy)return;
  sw.dataset.busy='1';
  const on=!sw.classList.contains('on');
  sw.classList.toggle('on',on);
  try{
    const r=await window.steward.invoke('core:keepawake',{on});
    if(r&&r.ok){
      const s=(r.status&&r.status.ok)?r.status.data:null;
      if(s&&s.keepAwakeActive){
        sw.classList.add('on');
        toast(ico('check'),'屏幕常亮已生效'+(s.keepDisplay?'（外接屏幕一起保）':''));
      }else if(on){
        sw.classList.remove('on');
        toast(ico('warn'),'开关写进去了，但常驻助手没在跑，还没生效——装好常驻后自动生效');
      }else{
        toast(ico('check'),'屏幕常亮已撤，锁屏行为恢复系统默认');
      }
      if(s)syncGuardSwitches(s);
    }else{
      sw.classList.toggle('on',!on);
      toast(ico('warn'),'没动成：'+((r&&r.error)||'没办成'));
    }
  }catch(e){
    sw.classList.toggle('on',!on);
    toast(ico('warn'),'没动成：'+String((e&&e.message)||e));
  }finally{delete sw.dataset.busy}
}

/* 开机加速那颗卡的实数：进守护页时静默取一次（不弹窗），点卡片才给明细；
 * 用户域常驻清单同步铺到「开机常驻」卡里，停用/启用都是助手动作，
 * 改完由助手自己再扫一遍核对实际状态——开关的位置落回实测，不落在「我刚发过命令」。 */
let bootDone=false;
async function loadBootReport(){
  const r=await window.steward.invoke('core:boot');
  if(!r||!r.ok)throw new Error((r&&r.error)||'没有查到');
  return r.data||{};
}
function bootStateText(x){
  if(x.loaded===true)return '<span class="badge ok">在跑</span>';
  if(x.loaded===false)return '<span class="badge mute">没在跑</span>';
  return '<span class="badge ask">在不在跑读不到</span>';
}
function paintBootList(d){
  const box=document.getElementById('bootList'),tag=document.getElementById('bootTag');
  if(!box)return;
  const d0=d||{};
  const items=(d0.items||[]);
  const user=items.filter(x=>x.scope==='user');
  const unread=(d0.unread||[]);
  if(tag){
    if(user.length)tag.className='badge ok';
    else tag.className='badge mute';
    tag.textContent=user.length?('用户域 '+user.length+' 条'):'这一趟没扫到用户域常驻';
  }
  if(!user.length){
    box.innerHTML=rowHtml(items.length?ico('info'):ico('warn'),'这一趟没有可管理的用户域常驻',
      (items.length?'只扫到系统域 '+items.length+' 条（改不动，也不摆假开关）。':'')+(unread.length?('另有几路读不到：'+esc(unread.join('；'))):''),'');
    return;
  }
  box.innerHTML=user.map(x=>{
    const sched=x.schedule?(' · '+esc(x.schedule)):'';
    const note=x.note?('（'+esc(x.note)+'）'):'';
    const can=x.writable&&x.label;
    const anchor=esc(x.label||'');
    const ops=can
      ?('<div class="ops">'
        +(x.loaded===false
          ?'<button class="btn btn-gan btn-sm" data-boot-on="'+esc(x.label)+'">启用</button>'
          :(x.loaded===true?'<button class="btn btn-ghost btn-sm" data-boot-off="'+esc(x.label)+'">停用</button>':''))
        +(x.loaded==null?'<span class="sz" style="font-size:11.5px;color:var(--faint)">在不在跑读不到，按钮先不给</span>':'')
        +'</div>')
      :('<span class="sz" style="font-size:11.5px;color:var(--faint)">'+esc(x.writable===false?'这条改不动（助手判它不是用户域可写）':'没名字/没路径，动不了')+'</span>');
    return rowInsp(rowHtml(ico('rocket'),esc(x.label||'(没名字)')+' '+bootStateText(x),
      esc(x.program||x.path||'')+sched+note,esc(x.kind||''),ops),
      {icon:ico('rocket'),title:x.label||'(没名字)',badge:x.loaded===true?'在跑':x.loaded===false?'没在跑':'在不在跑读不到',
        tone:x.loaded===true?'ok':x.loaded===false?'mute':'warn',
        rows:[
          {k:'状态',v:x.loaded===true?'在跑':x.loaded===false?'没在跑':'读不到'},
          {k:'种类',v:esc(x.kind||'—')},
          {k:'程序',v:esc(x.program||x.path||'—'),wide:1},
          {k:'计划',v:esc(x.schedule||'—')},
          {k:'说明',v:esc(x.note||'—'),wide:1},
          {k:'可管理',v:x.writable?'是（用户域）':'否（改不动）'}
        ]}).replace('<div class="approw"','<div class="approw" data-anchor="boot-'+anchor+'"');
  }).join('')
  +'<div class="hint" style="margin-top:8px">停用＝写取消标记并核对 launchctl；启用＝开回来。两下都记入操作记录，哪一下没成助手都照实说。</div>';
  box.querySelectorAll('[data-boot-off]').forEach(b=>b.addEventListener('click',()=>bootSet(b.dataset.bootOff,false)));
  box.querySelectorAll('[data-boot-on]').forEach(b=>b.addEventListener('click',()=>bootSet(b.dataset.bootOn,true)));
  paintBootResident(d);
}
/* 常驻审计子页：同一份 boot 数据，连系统域一起摊开（只报数，不摆开关） */
function paintBootResident(d){
  const box=document.getElementById('residentList');if(!box)return;
  const d0=d||{};const items=(d0.items||[]);
  const tag=document.getElementById('residentTag');
  if(tag){tag.textContent='共 '+items.length+' 条（用户域可管理，系统域只报数）'}
  if(!items.length){
    box.innerHTML=rowHtml(ico('check'),'这一趟没扫到常驻项','助手的结论见下面那行。','');
    return;
  }
  const cut=40;
  const rows=items.slice(0,cut);
  box.innerHTML=rows.map(x=>{
    const st=x.loaded===true?['ok','在跑']:x.loaded===false?['mute','没在跑']:['ask','在不在跑读不到'];
    /* 处置引导跳转：用户域条目带「去启动项」直达（锚点=该条 label，落页高亮那一行）——
     * 审计与处置连起来，不再只摊开。系统域改不动，不给假按钮。 */
    const jump=x.scope==='user'&&x.label
      ?'<button class="btn btn-ghost btn-sm" data-rjump="'+esc(x.label)+'">去启动项 →</button>':'';
    return rowInsp(rowHtml(x.scope==='user'?ico('rocket'):ico('shield'),esc(x.label||'(没名字)')+' <span class="badge '+st[0]+'">'+st[1]+'</span>',
      esc((x.scope==='user'?'用户域':'系统域')+' · '+(x.kind||'')+(x.program?(' · '+x.program):'')),esc(x.scope||''),jump),
      {icon:x.scope==='user'?ico('rocket'):ico('shield'),title:x.label||'(没名字)',badge:x.scope==='user'?'用户域（可在启动项停用）':'系统域（只报数）',
        tone:x.scope==='user'?'ok':'mute',rows:[
        {k:'域',v:x.scope==='user'?'用户域':'系统域'},
        {k:'种类',v:esc(x.kind||'—')},
        {k:'程序',v:esc(x.program||x.path||'—'),wide:1},
        {k:'说明',v:esc(x.note||'—'),wide:1}
      ],actions:(x.scope==='user'&&x.label)?[{label:'去启动项停用/核对',act:'boot.goto',arg:{label:x.label}}]:[]});
  }).join('')
  +(items.length>cut?('<div class="trunc">共 '+items.length+' 条，这里显示前 '+cut+' 条 · 全量清单出处 <span class="mono">launchctl + plist + 登录项 + cron</span></div>'):'')
  +'<div class="hint" style="margin-top:8px">说不出来历的条目，最实用的处置是到「启动项」把可疑的停用（随时能启回来，全程留操作记录）。识别「哪条常驻在弹广告」的特征库还没做（能力矩阵 J 组排期），这里不冒充弹窗归因，只给真做得动的那条路。</div>';
  box.querySelectorAll('[data-rjump]').forEach(b=>b.addEventListener('click',()=>goG('procs','agents','boot-'+b.dataset.rjump)));
}
async function hydrateBoot(){
  if(bootDone||!window.steward||!window.steward.invoke)return;
  bootDone=true;
  try{
    const d=await loadBootReport();
    paintBootList(d);
    const n=document.getElementById('cmdBootN');
    if(n){
      const items=(d.items||[]);
      const user=items.filter(x=>x.scope==='user').length;
      n.textContent='用户域常驻 '+user+' 条 · 系统域 '+(items.length-user)+' 条（点看明细）';
    }
  }catch(e){
    const box=document.getElementById('bootList');
    if(box)box.innerHTML=rowHtml(ico('warn'),'常驻清单读不到',readFailLine(e&&e.message),'');
    const tag=document.getElementById('bootTag');
    if(tag){tag.className='badge alarm';tag.textContent='读不到'}
    const n=document.getElementById('cmdBootN');
    if(n)n.textContent='常驻读不到：'+String((e&&e.message)||'没有查到').slice(0,40);
  }
}
async function bootSet(label,on){
  const name=label||'这一条';
  askConfirm((on?'启用「':'停用「')+name+'」？',
    on?'助手会把这条常驻开回来，改完自己再扫一遍核对实际状态；成没成以核对结果为准，全程留操作记录。'
      :'只停用户域的这一条（软件本体不动），停完随时能一键启用；改完助手会再扫一遍核对实际状态，全程留操作记录。',
    on?'启用':'停用',false,async()=>{
      const box=document.getElementById('bootList');
      if(box)box.querySelectorAll('button').forEach(b=>b.disabled=true);
      try{
        const r=await window.steward.invoke('core:bootToggle',{on,label});
        if(r&&r.ok&&r.data){
          const d=r.data;
          if(d.ok){
            const now=d.loadedNow;
            toast(ico('check'),(on?'已启用':'已停用')+'「'+name+'」，助手核对：'+(now===true?'在跑':now===false?'没在跑':'在不在跑读不到'));
          }else{
            toast(ico('warn'),'没办成：'+String(d.line||d.error||'没办成').slice(0,110));
          }
        }else{
          toast(ico('warn'),'没办成：'+String((r&&r.error)||'没有查到').slice(0,110));
        }
        // 重新扫一遍：清单与开关位置都按最新实测重画
        const d=await loadBootReport();
        paintBootList(d);
      }catch(e){
        toast(ico('warn'),'没办成：'+String((e&&e.message)||e).slice(0,110));
        try{paintBootList(await loadBootReport())}catch(_){/* 保持原样，不编数 */}
      }
    });
}

/* ============================================================
 * 进程 / 网络 / 硬件 / 存储空间
 * 四页全吃助手真读数：procs / net / hw / disk。
 * 口径同全站：measured=false 一律印「读不到」并带原因，不印 0、不当 0 计入合计。
 * ============================================================ */

function readFailLine(err){return '<b>读不到</b>：'+esc(String(err||'没有查到').slice(0,160))}
function rowHtml(icon,title,sub,right,ops){
  return '<div class="approw"><div class="apic">'+icon+'</div><div style="min-width:0;flex:1"><b>'+title+'</b><p>'+sub+'</p></div>'
    +(right?'<span class="sz">'+right+'</span>':'')+(ops?'<div class="ops">'+ops+'</div>':'')+'</div>';
}

/* ---------- 进程 ---------- */
const prc={data:null,loaded:false,busy:false,filter:'apps',q:''};
async function loadProcs(force){
  if(!window.steward||!window.steward.invoke)return;
  if(prc.busy)return;
  prc.busy=true;
  const btn=document.getElementById('prcRescan');
  if(btn){btn.disabled=true;btn.textContent='正在读…'}
  try{
    const r=await window.steward.invoke('core:procs');
    if(!r||!r.ok){
      const why=(r&&r.error)||'没有查到';
      ['prcN','prcMem','prcHot'].forEach(id=>{const el=document.getElementById(id);if(el){el.textContent='读不到';el.style.color='var(--faint)'}});
      document.getElementById('prcNN').textContent='这一趟没读到';document.getElementById('prcMemN').textContent='这一趟没读到';document.getElementById('prcHotN').textContent='这一趟没读到';
      document.getElementById('prcList').innerHTML=rowHtml(ico('warn'),'读不到进程表',readFailLine(why),'');
      document.getElementById('prcLine').textContent=''+String(why).slice(0,200);
      return;
    }
    prc.data=r.data;prc.loaded=true;paintProcs();
  }catch(e){
    document.getElementById('prcList').innerHTML=rowHtml(ico('warn'),'读不到进程表',readFailLine(e&&e.message),'');
  }finally{
    prc.busy=false;
    if(btn){btn.disabled=false;btn.innerHTML=ico('refresh')+' 重读一遍'}
  }
}
function paintProcs(){
  const d=prc.data;if(!d)return;
  const apps=d.apps||[],procs=d.procs||[],residual=d.residual||[];
  rollNum(document.getElementById('prcN'),procs.length||'—');
  document.getElementById('prcNN').textContent=d.countLine||'这一趟的进程表';
  const pm=document.getElementById('prcMem');
  if(d.pressureErr){pm.textContent='读不到';pm.style.color='var(--faint)';document.getElementById('prcMemN').textContent=d.pressureErr}
  else{pm.textContent=d.pressureFreePct+'%';pm.style.color='var(--ok)';document.getElementById('prcMemN').textContent=d.pressureNote||'剩余可用的比例'}
  const top=[...apps].sort((a,b)=>b.rssKB-a.rssKB)[0];
  const hot=document.getElementById('prcHot');
  if(top){hot.textContent=top.name;hot.style.color='var(--ink)';document.getElementById('prcHotN').textContent='占 '+humanSize(top.rssKB*1024)+' · '+top.count+' 个进程'}
  else{hot.textContent='读不到';document.getElementById('prcHotN').textContent='这一趟没有进程读数'}

  const box=document.getElementById('prcList');
  const f=prc.filter;
  document.querySelectorAll('#prcBar .fchipbtn').forEach(b=>b.classList.toggle('on',b.dataset.f===f));
  if(f==='apps'){
    document.getElementById('prcTitle').textContent='按应用';
    document.getElementById('prcDesc').textContent='同一家的主进程和助手进程归成一行；「退出」只发优雅退出请求，系统关键进程由助手安全清单拦着。';
    if(!apps.length){box.innerHTML=rowHtml(ico('warn'),'这一趟没读到应用',readFailLine((d.errors||[]).join('；')),'');return}
    const shown=apps.filter(a=>qMatch(prc.q,[a.name]));
    const cut=shown.length-40;
    if(cut>0)document.getElementById('prcDesc').textContent='同一家的主进程和助手进程归成一行；「退出」只发优雅退出请求，「强制退出」走助手 force（可能丢未保存内容），系统关键进程由助手安全清单拦着。清单长，只列前 40 家（还有 '+cut+' 家没列出来）——找特定的用右上搜索框。';
    box.innerHTML=shown.slice(0,40).map(a=>{
      const canExit=a.primaryPid>0&&!a.critical;
      // P1#5：优雅/强制两档并排（助手 procs kill --mode grace|force 都在）
      const ops=canExit?(' <button class="btn btn-ghost btn-sm" data-kill="'+a.primaryPid+'" data-name="'+esc(a.name)+'">退出</button>'
        +'<button class="btn btn-danger btn-sm" data-force="'+a.primaryPid+'" data-name="'+esc(a.name)+'">强制退出</button>'):'';
      const why=a.critical?'系统关键进程，管家不动':(a.primaryNote||a.guardNote||'判不出该退哪个，按钮就不亮');
      return rowInsp(rowHtml(ico('puzzle'),esc(a.name)+' <span class="badge mute">'+a.count+' 个</span>',
        'CPU '+a.cpuPct.toFixed(1)+'% · '+esc(why),humanSize(a.rssKB*1024),ops),
        {icon:ico('puzzle'),title:a.name,badge:a.count+' 个进程',tone:'mute',rows:[
          {k:'CPU',v:a.cpuPct.toFixed(1)+'%'},
          {k:'内存',v:humanSize(a.rssKB*1024)},
          {k:'进程数',v:String(a.count)},
          {k:'退出判定',v:esc(why),wide:1}
        ],actions:canExit?[{label:'请它退出',act:'procs.kill',arg:{pid:a.primaryPid,name:a.name}},
            {label:'强制退出',cls:'btn-danger',act:'procs.killforce',arg:{pid:a.primaryPid,name:a.name}}]:[]});
    }).join('');
    box.querySelectorAll('[data-kill]').forEach(b=>b.onclick=()=>killProc(+b.dataset.kill,b.dataset.name,'grace'));
    box.querySelectorAll('[data-force]').forEach(b=>b.onclick=()=>killProc(+b.dataset.force,b.dataset.name,'force'));
  }else if(f==='procs'){
    document.getElementById('prcTitle').textContent='全部进程';
    document.getElementById('prcDesc').textContent='按内存占用从大到小；这一页只看，不动手（动单个 pid 在这条清单里太容易点错）。';
    const all=[...procs].filter(p=>qMatch(prc.q,[p.comm,p.args,String(p.pid)])).sort((a,b)=>b.rssKB-a.rssKB);
    const rows=all.slice(0,60);
    const cut=all.length-rows.length;
    if(!rows.length){box.innerHTML=rowHtml(ico('warn'),'这一趟没读到进程',readFailLine((d.errors||[]).join('；')),'');return}
    box.innerHTML=rows.map(p=>rowInsp(rowHtml(ico('gear'),esc(p.comm)+' <span class="badge mute">#'+p.pid+'</span>',
      '用户 '+esc(p.user)+' · CPU '+p.cpuPct.toFixed(1)+'% · '+esc((p.args||'').slice(0,90)),humanSize(p.rssKB*1024),''),
      {icon:ico('gear'),title:p.comm,badge:'#'+p.pid,tone:'mute',rows:[
        {k:'PID',v:String(p.pid)},{k:'用户',v:esc(p.user||'—')},
        {k:'CPU',v:p.cpuPct.toFixed(1)+'%'},{k:'内存',v:humanSize(p.rssKB*1024)},
        {k:'命令行',v:esc(p.args||'—'),wide:1}
      ]})).join('');
    if(cut>0)box.innerHTML+='<p class="desc">进程表一共 '+all.length+' 行，这里只摆了内存最大的前 '+rows.length+' 行；还有 '+cut+' 行没显示——找特定进程请用上面的搜索框。</p>';
  }else{
    document.getElementById('prcTitle').textContent='残留与孤儿';
    document.getElementById('prcDesc').textContent='应用卸了但进程还在（残留）、父进程没了还挂着的（孤儿）。已登记的才判可回收，其余只报告。';
    if(!residual.length){box.innerHTML=rowHtml(ico('check'),'没有残留与孤儿','这一趟没发现该收的进程。','');return}
    box.innerHTML=residual.map(x=>{
      // P1#5：已登记可回收的给「回收」按钮（动线闭合），只报告的不给
      const ops=x.reclaimable?'<button class="btn btn-gan btn-sm" data-recl="'+x.pid+'" data-name="'+esc(x.name||('#'+x.pid))+'">回收</button>':'';
      return rowInsp(rowHtml(x.reclaimable?ico('clean'):ico('ghost'),esc(x.name||('#'+x.pid))+' <span class="badge '+(x.reclaimable?'warn':'mute')+'">'+(x.reclaimable?'已登记':'只报告')+'</span>',
        esc(x.detail||''),'#'+x.pid,ops),
        {icon:x.reclaimable?ico('clean'):ico('ghost'),title:x.name||('#'+x.pid),badge:x.reclaimable?'已登记可回收':'只报告',tone:x.reclaimable?'warn':'mute',rows:[
          {k:'PID',v:String(x.pid)},{k:'判定',v:esc(x.detail||'—'),wide:1}
        ],actions:x.reclaimable?[{label:'回收',act:'procs.reclaim',arg:{pid:x.pid,name:x.name||('#'+x.pid)}}]:[]});
    }).join('');
    box.querySelectorAll('[data-recl]').forEach(b=>b.onclick=()=>killProc(+b.dataset.recl,b.dataset.name,'reclaim'));
  }
  document.getElementById('prcLine').textContent=''+(d.countLine||d.pressureNote||'（这次没给结论，再读一次就有）');
}
async function killProc(pid,name,mode){
  const m=mode==='force'?'force':mode==='reclaim'?'reclaim':'grace';
  const title=m==='force'?('强制退出「'+name+'」？（危险档）')
    :m==='reclaim'?('回收残留「'+name+'」？')
    :('让「'+name+'」退出？');
  const body=m==='force'?'直接杀进程，可能丢失未保存内容。优雅退出是更稳的那一档，两颗按钮都在旁边。'
    :m==='reclaim'?'应用卸了但进程还在常驻；助手已判它「已登记可回收」，动手只停这一个进程，记入操作记录。'
    :'只发一次优雅退出请求（相当于点它的「退出」）。它不响应就停下、不强制，也不会动别家进程。';
  const okText=m==='force'?'仍要强制退出':m==='reclaim'?'回收':'退出';
  askConfirm(title,body,okText,m==='force',async ()=>{
    try{
      const r=await window.steward.invoke('core:procsKill',{pid:pid,mode:m==='force'?'force':'grace'});
      if(r&&r.ok){toast(m==='force'?ico('alarm'):ico('check'),(m==='reclaim'?'已请求回收「':'已请求「')+name+'」（'+(m==='force'?'强制':'优雅')+'），结果以助手核对结果为准');}
      else{toast(ico('warn'),'没能退出：'+String((r&&r.error)||'没有查到').slice(0,80));}
      loadProcs(true);
    }catch(e){toast(ico('warn'),'没能退出：'+String(e&&e.message||e).slice(0,80))}
  });
}
document.getElementById('prcRescan')&&(document.getElementById('prcRescan').onclick=()=>loadProcs(true));
document.querySelectorAll('#prcBar .fchipbtn').forEach(b=>b.onclick=()=>{prc.filter=b.dataset.f;paintProcs()});

/* ---------- 网络 ---------- */
const netSt={data:null,loaded:false,busy:false};
async function loadNet(){
  if(!window.steward||!window.steward.invoke)return;
  if(netSt.busy)return;
  netSt.busy=true;
  const btn=document.getElementById('netRescan');
  if(btn){btn.disabled=true;btn.textContent='正在读…'}
  try{
    const r=await window.steward.invoke('core:net');
    if(!r||!r.ok){document.getElementById('netTalk').innerHTML=rowHtml(ico('warn'),'读不到网络',readFailLine(r&&r.error),'');return}
    netSt.data=r.data;netSt.loaded=true;paintNet();
  }catch(e){
    document.getElementById('netTalk').innerHTML=rowHtml(ico('warn'),'读不到网络',readFailLine(e&&e.message),'');
  }finally{
    netSt.busy=false;
    if(btn){btn.disabled=false;btn.innerHTML=ico('refresh')+' 重读一遍'}
  }
}
function paintNet(){
  const d=netSt.data;if(!d)return;
  const conns=(d.conns&&d.conns.rows)||[],listeners=(d.ports&&d.ports.listeners)||[],talk=d.talk||[],dns=d.dns||{};
  document.getElementById('netConns').textContent=conns.length||'—';
  document.getElementById('netConnsN').textContent=(d.conns&&d.conns.line)||'这一趟的连接表';
  document.getElementById('netPorts').textContent=listeners.length||'—';
  const conf=(d.ports&&d.ports.conflicts)||0;
  document.getElementById('netPortsN').textContent=conf?('其中 '+conf+' 个有争用'):'没有端口争用';
  const gw=document.getElementById('netGw');
  if(dns.gateway){gw.textContent=dns.gateway;gw.style.color='var(--ink)'}
  else{gw.textContent='读不到';gw.style.color='var(--faint)'}
  document.getElementById('netGwN').textContent=(dns.nameservers&&dns.nameservers.length)?('DNS '+dns.nameservers.join(' / ')):'DNS 读不到';

  const tag=document.getElementById('netTalkTag');
  const tb=document.getElementById('netTalk');
  if(!d.talkRan){tag.textContent='这一趟没跑';tb.innerHTML=rowHtml(ico('warn'),'这一路没跑',esc(d.talkNote||'没拿到原因'),'')}
  else if(!talk.length){tag.textContent='0 条';tb.innerHTML=rowHtml(ico('check'),'没有进程在走流量','nettop 这一趟没看到有收发字节的进程。','')}
  else{
    tag.textContent=talk.length+' 条';
    tb.innerHTML=talk.slice(0,12).map(t=>rowHtml(ico('signal'),esc(t.name)+' <span class="badge mute">#'+t.pid+'</span>',
      '网卡 '+esc(t.iface||'—'),humanSize((t.in||0)+(t.out||0)),'')).join('');
  }
  document.getElementById('netPortList').innerHTML=listeners.slice(0,14).map(l=>{
    const who=(l.commands||[]).join(', ')||'—';
    const bind=(l.binds||[]).join(', ')||'—';
    return rowHtml(ico('plug'),'口 '+l.port+' <span class="badge '+(l.conflict?'warn':'mute')+'">'+esc(l.proto)+'</span>',
      esc(who)+' · 绑在 '+esc(bind),'', '');
  }).join('')||rowHtml('—','没有在听的端口','这一路读到 0 个 TCP 监听口。','');
  document.getElementById('netDnsLine').textContent=''+(dns.line||'（DNS 这一路这次没给结论，再读一次就有）');
  document.getElementById('netLine').textContent=''+(d.line||'（这次没给结论，再读一次就有）');
  renderNetConns(d);
  renderNetDns(d);
  markFresh();
  paintHomeGrid();
}
/* P1#4：91 条连接采到了就渲染 91 条——连接表做成数据表（搜索 + 表头排序 + 截断留数） */
let connSort={k:null,dir:1};
function paintNetConns(){
  if(netSt.data)renderNetConns(netSt.data);
}
function renderNetConns(d){
  const box=document.getElementById('netConnTbl');if(!box)return;
  const conns=((d.conns&&d.conns.rows)||[]);
  const tag=document.getElementById('netConnTag');
  if(tag){
    tag.textContent=conns.length?conns.length+' 条'+((d.conns&&d.conns.skipped)?('（另 '+d.conns.skipped+' 条因权限没读到）'):''):'0 条';
    tag.className='badge '+(conns.length?'ok':'mute');
  }
  if(!d.conns){
    box.innerHTML=errBox('nodata','连接表这一路没读到','没拿到连接表（其余几路照常显示——单路塌不带走整趟）','');
    return;
  }
  if(!conns.length){
    box.innerHTML=errBox('empty','这一趟没有连接条目',''+esc((d.conns&&d.conns.line)||'（这次没给结论，再读一次就有）'),'');
    return;
  }
  const q=String((document.getElementById('connQ')||{}).value||'').trim().toLowerCase();
  let rows=conns;
  if(q)rows=conns.filter(c=>[c.command,c.user,c.local,c.remote,c.state,String(c.pid)].some(f=>String(f==null?'':f).toLowerCase().includes(q)));
  const sk=connSort.k||'command';
  const dir=connSort.dir;
  rows=[...rows].sort((a,b)=>{
    const x=a[sk],y=b[sk];
    const nx=unitVal(x),ny=unitVal(y);
    if(typeof nx==='number'&&typeof ny==='number')return (nx-ny)*dir;
    return String(x==null?'':x).localeCompare(String(y==null?'':y),'zh')*dir;
  });
  const cols=[['command','进程'],['proto','协议'],['local','本地'],['remote','远端'],['state','状态'],['pid','PID']];
  const th=cols.map(([k,n])=>'<th data-ck="'+k+'">'+n+(sk===k?'<span class="arw">'+(dir>0?'▲':'▼')+'</span>':'')+'</th>').join('');
  box.innerHTML='<div class="tw"><table class="tbl"><thead><tr>'+th+'</tr></thead><tbody>'+
    rows.map(c=>'<tr data-insp="'+inspAttr({icon:ico('link'),title:c.command||'(没名字)',badge:c.state||'',tone:c.state==='LISTEN'?'warn':'mute',rows:[
      {k:'进程',v:esc(c.command||'—')+'（'+esc(c.user||'—')+'）'},{k:'PID',v:String(c.pid||'—')},
      {k:'协议',v:esc(c.proto||'—')},{k:'本地',v:esc(c.local||'—')},{k:'远端',v:esc(c.remote||'—')},
      {k:'状态',v:esc(c.state||'—')},{k:'出处',v:esc((d.conns&&d.conns.source)||'lsof'),wide:1}]})+'">'+
      '<td><b>'+esc(c.command||'(没名字)')+'</b><span style="color:var(--faint);font-size:11px"> · '+esc(c.user||'—')+'</span></td>'+
      '<td class="mono">'+esc(c.proto||'—')+'</td><td class="mono" style="font-size:11px">'+esc(c.local||'—')+'</td>'+
      '<td class="mono" style="font-size:11px">'+esc(c.remote||'—')+'</td>'+
      '<td><span class="risk '+(c.state==='LISTEN'?'warn':'mute')+'">'+esc(c.state||'—')+'</span></td>'+
      '<td class="mono">'+esc(String(c.pid||'—'))+'</td></tr>').join('')+
    '</tbody></table></div>'+
    '<div class="trunc">本机共 <b>'+conns.length+'</b> 条连接'+(q?('，搜索后剩 '+rows.length+' 条'):'')+'，全量渲染'+((d.conns&&d.conns.skipped)?('（另有 '+d.conns.skipped+' 条因权限没读到，出处里写了）'):'')+' · 出处 <span class="mono">'+esc((d.conns&&d.conns.source)||'lsof -i')+'</span>'+(d.conns&&d.conns.errors&&d.conns.errors.length?(' · 读取报错：'+esc(d.conns.errors.join('；'))):'')+'</div>';
  box.querySelectorAll('th[data-ck]').forEach(thEl=>thEl.onclick=()=>{
    const k=thEl.dataset.ck;
    connSort=connSort.k===k?{k,dir:-connSort.dir}:{k,dir:1};
    renderNetConns(netSt.data);
  });
}
/* DNS 与代理卡：dns.proxies 是 networksetup 读回来的实测（Enabled 只认它自己写的 Yes/No） */
function renderNetDns(d){
  const box=document.getElementById('netDnsBox');if(!box)return;
  const dns=d.dns||{};
  const parts=[];
  parts.push('<div class="setrow"><div><b>网关</b><p>'+(dns.gateway?esc(dns.gateway):'读不到（'+esc((dns.errors||[]).join('；')||'这一路没给原因')+'）')+'</p></div><span class="risk '+(dns.gateway?'safe':'mute')+'">'+(dns.gateway?'实测':'读不到')+'</span></div>');
  parts.push('<div class="setrow"><div><b>DNS 服务器</b><p>'+((dns.nameservers&&dns.nameservers.length)?esc(dns.nameservers.join(' / ')):('读不到'+(dns.manualDns===true?'（检测到手改过 DNS）':'')))+'</p></div><span class="risk '+((dns.nameservers&&dns.nameservers.length)?(dns.manualDns?'ask':'safe'):'mute')+'">'+((dns.nameservers&&dns.nameservers.length)?(dns.manualDns?'手动指定':'自动获取'):'读不到')+'</span></div>');
  const px=dns.proxies||[];
  if(px.length){
    parts.push(px.map(p=>'<div class="setrow"><div><b>'+esc(p.kind||'代理')+'（'+esc(p.service||'')+'）</b><p>'+
      (p.enabled?('启用了：'+esc([p.server,p.port].filter(Boolean).join(':'))+(p.pac?(' · PAC '+esc(p.pac)):''))
        :(p.server?('配了 '+esc([p.server,p.port].filter(Boolean).join(':'))+' 但当前未启用'):'未启用'))+'</p></div>'+
      '<span class="risk '+(p.enabled?'warn':'safe')+'">'+(p.enabled?'启用':'未启用')+'</span></div>').join(''));
  }else{
    parts.push('<div class="setrow"><div><b>系统代理</b><p>networksetup 这一路没读到代理配置，或这台机器没配代理——两种情况助手都写了出处，这里不猜。</p></div><span class="risk mute">读不到</span></div>');
  }
  if(dns.errors&&dns.errors.length)parts.push('<div class="err blocked"><div class="eic">'+ico('warn')+'</div><div><b>这一路有一段被掐了</b><p>'+esc(dns.errors.join('；'))+'。其余各格照常显示——单路塌不带走整趟。</p></div></div>');
  box.innerHTML=parts.join('');
}
document.getElementById('netRescan')&&(document.getElementById('netRescan').onclick=loadNet);

/* ---------- 硬件 ---------- */
const hwSt={data:null,loaded:false,busy:false};
async function loadHw(){
  if(!window.steward||!window.steward.invoke)return;
  if(hwSt.busy)return;
  hwSt.busy=true;
  const btn=document.getElementById('hwRescan');
  if(btn){btn.disabled=true;btn.textContent='正在读（十几秒）…'}
  try{
    const r=await window.steward.invoke('core:hw');
    if(!r||!r.ok){document.getElementById('hwCards').innerHTML='<div class="card">'+readFailLine(r&&r.error)+'</div>';return}
    hwSt.data=r.data;hwSt.loaded=true;paintHw();
  }catch(e){
    document.getElementById('hwCards').innerHTML='<div class="card">'+readFailLine(e&&e.message)+'</div>';
  }finally{
    hwSt.busy=false;
    if(btn){btn.disabled=false;btn.innerHTML=ico('refresh')+' 重读一遍'}
  }
}
function hwFind(groups,key){for(const g of groups){for(const it of (g.items||[])){if(it.key===key)return it}}return null}
function paintHw(){
  const d=hwSt.data;if(!d)return;
  const all=[{items:d.system||[]},{items:d.power||[]},{items:d.disks||[]},{items:d.wakes||[]},{items:d.periphs||[]}];
  const chip=hwFind(all,'system.chip')||hwFind(all,'system.model_id');
  const mem=hwFind(all,'system.mem');
  const bat=(d.power||[]).find(x=>/health|健康/i.test(x.label||''))||(d.power||[]).find(x=>/电池/.test(x.label||''));
  const setT=(id,idn,it,fb)=>{const v=document.getElementById(id),n=document.getElementById(idn);
    if(!v)return;
    if(it&&it.measured){v.textContent=it.value;v.style.color='var(--ink)';n.textContent=(it.label||'')}
    else{v.textContent='读不到';v.style.color='var(--faint)';n.textContent=(it&&it.value)||fb||'这一路没读到'}};
  setT('hwChip','hwChipN',chip,'没拿到芯片读数');
  const memShort=mem&&mem.measured?String(mem.value).split('（')[0]:null;
  setT('hwMem','hwMemN',memShort?Object.assign({},mem,{value:memShort}):mem,'没拿到内存容量');
  setT('hwBat','hwBatN',bat,'这一趟没读到电池');
  const groups=[['机器身份','system',ico('monitor')],['电池与温度','power',ico('battery')],['盘与 SMART','disks',ico('database')],['唤醒与睡眠','wakes',ico('clock')],['外设','periphs',ico('printer')]];
  const html=groups.map(([name,key,ic])=>{
    const items=d[key]||[];
    if(!items.length)return '<div class="card"><h3>'+ic+' '+name+'</h3><p class="desc">这一块没读到。</p></div>';
    return '<div class="card"><h3>'+ic+' '+name+' <span class="badge mute">'+items.length+' 项</span></h3><p class="desc">来源：'+esc((items[0]&&items[0].source)||'—')+'</p>'
      +items.map(it=>'<div class="setrow"><div style="min-width:0"><b>'+esc(it.label||it.key)+'</b><p>'+esc(it.measured?it.source||'':(it.value||'读不到'))+'</p></div>'
        +'<span style="margin-left:auto;font-weight:600;font-size:12.5px;'+(it.measured?'':'color:var(--faint)')+'">'+esc(it.value||'—')+'</span></div>').join('')
      +'</div>';
  }).join('');
  document.getElementById('hwCards').innerHTML=html;
  document.getElementById('hwLine').textContent=''+(d.line||'（这次没给结论，再读一次就有）');
}
document.getElementById('hwRescan')&&(document.getElementById('hwRescan').onclick=loadHw);

/* ---------- 存储空间 ---------- */
const stg={data:null,loaded:false,busy:false,filter:'cat',dupRan:false};
async function loadStorage(force){
  if(!window.steward||!window.steward.invoke)return;
  if(stg.busy)return;
  stg.busy=true;
  const btn=document.getElementById('stgRescan');
  if(btn){btn.disabled=true;btn.textContent='正在读…'}
  try{
    const opt=(stg.filter==='dupe')?{dupes:true}:{};
    const r=await window.steward.invoke('core:disk',opt);
    if(!r||!r.ok){document.getElementById('stgList').innerHTML=rowHtml(ico('warn'),'读不到存储',readFailLine(r&&r.error),'');return}
    stg.data=r.data;stg.loaded=true;if(opt.dupes)stg.dupRan=true;paintStorage();
  }catch(e){
    document.getElementById('stgList').innerHTML=rowHtml(ico('warn'),'读不到存储',readFailLine(e&&e.message),'');
  }finally{
    stg.busy=false;
    if(btn){btn.disabled=false;btn.innerHTML=ico('refresh')+' 重读一遍'}
  }
}
function paintStorage(){
  const d=stg.data;if(!d)return;
  const T=document.getElementById('stgTotal'),F=document.getElementById('stgFree'),R=document.getElementById('stgReclaim');
  if(d.volumeMeasured){T.textContent=humanSize(d.volumeTotal);T.style.color='var(--ink)';document.getElementById('stgTotalN').textContent='这台的系统卷'}
  else{T.textContent='读不到';T.style.color='var(--faint)';document.getElementById('stgTotalN').textContent=d.volumeErr||'助手没读到容量'}
  if(d.volumeMeasured){F.textContent=humanSize(d.volumeFree);F.style.color='var(--ok)';document.getElementById('stgFreeN').textContent=((d.volumeFree/d.volumeTotal)*100).toFixed(0)+'% 可用'}
  else{F.textContent='读不到';F.style.color='var(--faint)'}
  // 「敢动手的」合计：没扫过（没拿到数）就印「—」，绝不印 0 B 冒充实测；扫过的 0 是实测结论，照印。
  if(d.reclaimBytes==null){R.textContent='—';R.style.color='var(--faint)'}
  else{R.textContent=humanSize(d.reclaimBytes);R.style.color='var(--ink)'}
  document.getElementById('stgReclaimN').textContent=(d.scannedAtText?('上一趟实扫 '+d.scannedAtText+(d.scanAge?'（'+d.scanAge+'）':'')):'还没扫过');

  const f=stg.filter;
  document.querySelectorAll('#stgBar .fchipbtn').forEach(b=>b.classList.toggle('on',b.dataset.f===f));
  const box=document.getElementById('stgList'),title=document.getElementById('stgTitle'),desc=document.getElementById('stgDesc');
  if(f==='cat'){
    title.textContent='空间清单';desc.textContent='按助手的清理清单摊开：能清的、只报数的、要管理员的各是什么，都写在每行里。';
    const rows=[...((d.entries)||[])].sort((a,b)=>(b.bytes||0)-(a.bytes||0)).slice(0,30);
    box.innerHTML=rows.map(e=>{
      const st=DISK_RISK[e.reclaim]||['mute','只报数'];
      const rawNote=String(e.note||'').replace(/^读不到：/,'');
      const note=e.measured?'':(rawNote?'读不到：'+rawNote.slice(0,90):'读不到：这一路没读到');
      return rowInsp(rowHtml(e.reclaim==='trash'?ico('clean'):ico('database'),esc(e.name)+' <span class="badge '+st[0]+'">'+st[1]+'</span>',
        esc(note||(e.why||'').slice(0,110)),e.measured?humanSize(e.bytes):'读不到',''),
        {icon:e.reclaim==='trash'?ico('clean'):ico('database'),title:e.name,badge:st[1],
          tone:st[0]==='ok'?'ok':st[0]==='danger'?'alarm':st[0]==='ask'?'warn':'mute',
          rows:[
            {k:'处置',v:st[1]},{k:'体积',v:e.measured?humanSize(e.bytes):'读不到'},
            {k:'说明',v:esc(note||(e.why||'—')),wide:1},
            {k:'实际位置',v:(e.paths||[]).map(p=>esc(p)).join('<br>')||'（没拿到路径）',wide:1}
          ]});
    }).join('')||rowHtml('—','清理清单是空的','这一趟没有条目。','');
  }else if(f==='large'){
    title.textContent='大文件';desc.textContent='助手这一趟按体积排的前几名；扫不完会说明，数字偏小不是没东西。';
    const rows=d.large||[];
    box.innerHTML=rows.map(x=>rowInsp(rowHtml(ico('file'),esc(String(x.path||'').split('/').pop())+' <span class="badge mute">'+esc(String(x.path||'').replace(/^\/Users\/[^/]+/,'~').slice(0,60))+'</span>',
      esc(x.modTime||''),humanSize(x.bytes),''),
      {icon:ico('file'),title:String(x.path||'').split('/').pop(),badge:humanSize(x.bytes),tone:'mute',rows:[
        {k:'完整路径',v:esc(x.path||'—'),wide:1},{k:'修改时间',v:esc(x.modTime||'读不到')},{k:'大小',v:humanSize(x.bytes)}
      ]})).join('')||rowHtml('—','没有大文件条目','助手这一趟没给。','');
    if(d.largeNote)desc.textContent=d.largeNote;
  }else if(f==='snap'){
    title.textContent='本地快照';desc.textContent='只列不删——删快照是 Time Machine 的事，要管理员权限，管家不动手。';
    const rows=d.snapshots||[];
    box.innerHTML=rows.map(s=>rowHtml(ico('clock'),esc(typeof s==='string'?s:(s.name||s.date||JSON.stringify(s))),'本地快照（Time Machine）','','')).join('')
      ||rowHtml('—','没有本地快照','这一趟读到 0 个。','');
    if(d.snapNote)desc.textContent=d.snapNote;
  }else{
    title.textContent='重复文件';desc.textContent='要把整棵树走一遍，所以只在点这颗页签时才查；查完这一趟的数留着。助手只报候选、不代删（哪份是原件要人判断），查完可以复制成清单去访达处置。';
    const rows=d.dupes||[];
    if(!stg.dupRan&&!rows.length){box.innerHTML=rowHtml(ico('search'),'还没查','点「重复文件」页签会现查一遍，可能要一两分钟。','')}
    else box.innerHTML=rows.slice(0,25).map(g=>{
      const arr=Array.isArray(g)?g:[];
      const paths=arr.map(x=>x.path||'').filter(Boolean);
      const one=arr[0]||{};
      const wasted=(one.bytes||0)*Math.max(0,paths.length-1);
      return rowHtml(ico('copy'),'一组 '+paths.length+' 份 · 可省 '+humanSize(wasted),
        esc(paths.slice(0,2).join(' / ')),humanSize(one.bytes||0),'');
    }).join('')
      +(rows.length?('<div style="margin-top:10px;display:flex;gap:10px;align-items:center;flex-wrap:wrap"><button class="btn btn-gan btn-sm" id="dupeExport">复制全部 '+rows.length+' 组为可操作清单</button><span style="font-size:12px;color:var(--muted)">助手不代删重复文件（哪份是原件要你自己判断）；清单含全路径，可直接在访达里用。</span></div>'):'')
      ||rowHtml(ico('check'),'没有重复文件','这一趟查完，没发现同尺寸同内容的。','');
    if(d.dupNote)desc.textContent+=' '+d.dupNote;
  }
  const de=document.getElementById('dupeExport');
  if(de)de.addEventListener('click',()=>copyText(dupeExportText(d.dupes||[])));
  document.getElementById('stgLine').textContent=''+(d.line||'（这次没给结论，再读一次就有）');
}
document.getElementById('stgRescan')&&(document.getElementById('stgRescan').onclick=()=>{
  runLongTask('disk','存储重新扫描（du 安全清单目录）',()=>loadStorage(true),
    ['du 安全清单目录…','清理清单到 ~/Library/Logs…','比对上次快照…']).catch(()=>{});
});
/* 重复文件可操作清单：助手只报候选（dup.go：哪份是原件是人的判断，Reclaim 只收清理清单 trash key），
 * 管家绝不替用户决定删哪份——把全部组带全路径导出，供访达处置。 */
function dupeExportText(groups){
  const lines=['重复文件清单（助手只报候选，不代删：哪份是原件要你自己判断）',
    '导出时间：'+new Date().toLocaleString(),''];
  (groups||[]).forEach((g,i)=>{
    const arr=Array.isArray(g)?g:[];
    const one=arr[0]||{};
    lines.push('【组 '+(i+1)+'】'+arr.length+' 份 · 单份 '+humanSize(one.bytes||0)+' · 可省 '+humanSize((one.bytes||0)*Math.max(0,arr.length-1)));
    arr.forEach(x=>{if(x&&x.path)lines.push('  - '+x.path)});
  });
  lines.push('','处置建议：核对后把不要的那几份拖进废纸篓（可反悔）；拿不准哪份是原件的，宁可不删。');
  return lines.join('\n');
}
document.querySelectorAll('#stgBar .fchipbtn').forEach(b=>b.onclick=()=>{stg.filter=b.dataset.f;loadStorage()});

/* ---------- 安全防护（助手 security：只摊开不动手） ---------- */
const sec={data:null,loaded:false,busy:false};
const SEC_ST={ok:['ok','没问题'],warn:['warn','要看一眼'],alarm:['alarm','要紧'],unread:['mute','读不到']};
async function loadSecurity(refresh){
  if(!window.steward||!window.steward.invoke)return;
  if(sec.busy)return;
  /* 子页间切换（无 refresh）直接重画上一趟的实测，不再重复跑助手 */
  if(!refresh&&sec.loaded&&sec.data){paintSecurity();return}
  sec.busy=true;
  const b1=document.getElementById('secRescan'),b2=document.getElementById('secDeep');
  if(b1){b1.disabled=true;b1.textContent='正在读…'}
  if(b2)b2.disabled=true;
  try{
    const r=await window.steward.invoke('core:security',{refresh:!!refresh});
    if(!r||!r.ok){document.getElementById('secList').innerHTML=rowHtml(ico('warn'),'读不到安全盘点',readFailLine(r&&r.error),'');return}
    sec.data=r.data;sec.loaded=true;paintSecurity();
  }catch(e){
    document.getElementById('secList').innerHTML=rowHtml(ico('warn'),'读不到安全盘点',readFailLine(e&&e.message),'');
  }finally{
    sec.busy=false;
    if(b1){b1.disabled=false;b1.innerHTML=ico('refresh')+' 重读一遍'}
    if(b2)b2.disabled=false;
  }
}
/* 安全子页分类：界面上只是「分组展示」，结论仍全部来自助手 item。
 * hosts/浏览器主页 → hijack；btm/启动项/签名 → resident；其余防线 → lines。 */
function secCat(it){
  const k=String(it.key||'')+' '+String(it.title||'');
  if(/host|主页|homepage|search|browser-/i.test(k))return 'hijack';
  if(/btm|launch|agent|daemon|login|cron|signature/i.test(k))return 'resident';
  return 'lines';
}
function paintSecurity(){
  const d=sec.data;if(!d)return;
  const items=d.items||[];
  const warn=items.filter(i=>i.status==='warn'||i.status==='alarm');
  const unread=items.filter(i=>i.status==='unread');
  const A=document.getElementById('secAlarm');
  A.textContent=warn.length;
  A.style.color=warn.length?'var(--warn)':'var(--ok)';
  document.getElementById('secAlarmN').textContent=warn.length?warn.map(i=>i.title).slice(0,3).join('、'):'五道防线这一趟没挑出毛病';
  const U=document.getElementById('secUnread');U.textContent=unread.length;U.style.color=unread.length?'var(--muted)':'var(--ok)';
  document.getElementById('secTotal').textContent=d.total||items.length;document.getElementById('secTotal').style.color='var(--ink)';
  document.getElementById('secTotalN').textContent='用时 '+((d.tookMs||0)/1000).toFixed(1)+' 秒 · '+(d.scope?'只摊开不动手':'');
  document.getElementById('secTag').textContent='判了 '+(d.total||items.length)+' 格';
  document.getElementById('secDesc').textContent=d.scope||'五道防线＋常驻账＋hosts＋浏览器主页；只报告，改不改由你。';
  const sub=S.tab.guard||'lines';
  const HEADS={lines:['五道防线与监听口','SIP、磁盘加密、Gatekeeper、防火墙、对外监听口。管家只报告，改不改由你。'],
    resident:['常驻账（BTM / 启动项 / 签名）','苹果那本常驻账与启动项签名核对。深读要弹授权，走页头的「深读常驻账」；某一路被掐只塌那一格，其余照常显示。'],
    hijack:['hosts 与浏览器主页','有没有被劫持、指到哪里，全部当场读。要改去系统设置/浏览器设置，管家不代劳。']};
  const head=HEADS[sub]||HEADS.lines;
  document.getElementById('secTitle').textContent=head[0];
  document.getElementById('secDesc').textContent=head[1];
  const show=items.filter(it=>secCat(it)===sub);
  const box=document.getElementById('secList');
  if(!show.length){
    box.innerHTML=errBox('empty','这一类这一趟没有条目','助手判了 '+items.length+' 格，只是没有落进「'+head[0]+'」这一类——空着是好事，不印假数。','');
  }else{
  box.innerHTML=show.map(it=>{
    const st=SEC_ST[it.status]||['mute',it.status||'未知'];
    const right='<span class="badge '+st[0]+'">'+st[1]+'</span>';
    /* 常驻账里有毛病的条目带「去启动项核对」：审计与处置连起来（助手 Fix 原话就是"看 B 组那一份启动项"） */
    const jump=(sub==='resident'&&it.status!=='ok'&&it.status!=='unread')
      ?'<button class="btn btn-ghost btn-sm" onclick="go(\'procs\',\'agents\')">去启动项核对 →</button>':'';
    const insp={icon:it.status==='ok'?ico('check'):it.status==='unread'?ico('question'):ico('warn'),title:it.title||it.key,
      badge:st[1],tone:st[0]==='ok'?'ok':st[0]==='warn'?'warn':st[0]==='alarm'?'alarm':'mute',
      rows:[
        {k:'状态',v:st[1]},
        {k:'这一趟读到',v:esc(it.value||'—'),wide:1},
        {k:'出处',v:esc(it.source||'—'),wide:1}
      ]};
    return '<div class="approw" data-insp="'+inspAttr(insp)+'" style="align-items:flex-start"><div class="apic">'+(it.status==='ok'?ico('check'):it.status==='unread'?ico('question'):ico('warn'))+'</div>'
      +'<div style="min-width:0;flex:1"><b>'+esc(it.title||it.key)+'</b><p>'+esc(it.value||'')+'</p>'
      +'<p style="color:var(--faint);font-size:11px;margin-top:3px">出处：'+esc(it.source||'—')+'</p></div>'
      +'<div style="margin-left:auto;flex:0 0 auto;display:flex;gap:8px;align-items:center">'+jump+right+'</div></div>';
  }).join('');
  }
  /* 弹窗归因最小条目：识别能力未做（能力矩阵 J 组），但给可执行的替代路径，
   * 不留任务级空白——画像三第一问从「无解」变「有处可去」。 */
  if(sub==='resident'){
    const g=document.getElementById('popupGuide');
    if(g)g.remove();
    const guide=document.createElement('div');
    guide.className='res';guide.id='popupGuide';
    guide.innerHTML='<div class="st" style="background:var(--warn-soft);color:var(--warn)">'+ico('bell')+'</div>'+
      '<div><b><span class="risk ask">能力未上线</span>谁在弹窗（弹窗来源归因）</b>'+
      '<p>识别「哪条常驻在弹广告」的特征库这一版还没做（能力矩阵 J 组排期）。可执行的替代路径：多数营销弹窗来自开机常驻——把下面说不出来历/有毛病的常驻项到「进程 · 启动项」逐条核对，可疑的停用（随时能启回来，全程留操作记录）；管家不冒充弹窗归因，只给真做得动的那条路。</p></div>'+
      '<button class="btn btn-gan btn-sm" onclick="go(\'procs\',\'agents\')">去启动项核对 →</button>';
    box.prepend(guide);
  }
  document.getElementById('secLine').textContent=''+(d.line||'（这次没给结论，再读一次就有）');
  markFresh();
  paintHomeGrid();
}
document.getElementById('secRescan')&&(document.getElementById('secRescan').onclick=()=>loadSecurity(false));
document.getElementById('secDeep')&&(document.getElementById('secDeep').onclick=()=>{
  askConfirm('深读常驻账？','这一趟会现跑苹果那本常驻登记（BTSS），屏幕上会弹一次系统授权窗；点了允许才拿得到新账。不点也不影响别的判据。','开始深读',false,()=>{
    /* 长任务任务条：深读本机实测约 120 秒——进度+已用时+心跳+取消，失败只塌这一格 */
    runLongTask('security','常驻账深读（BTSS）',()=>loadSecurity(true),
      ['launchctl dump 全量读取…','签名校验进行中…','比对已登记清单…']).catch(()=>{});
  });
});

/* ===== 扩展中心：浏览器扩展只读盘点（助手 extensions，毫秒级） =====
 * 判据（全站读写/原生通信）在助手里判好，界面只照抄布尔值 —— 界面不含业务判定。 */
const ext={data:null,loaded:false,busy:false,filter:'all'};
async function loadExt(){
  if(!window.steward||!window.steward.invoke)return;
  if(ext.busy)return;
  ext.busy=true;
  const b=document.getElementById('extRescan');
  if(b){b.disabled=true;b.textContent='正在读…'}
  try{
    const r=await window.steward.invoke('core:extensions');
    if(!r||!r.ok){
      document.getElementById('extBrowsers').innerHTML=rowHtml(ico('warn'),'读不到扩展盘点',readFailLine(r&&r.error),'');
      const t=document.getElementById('extTotal');if(t){t.textContent='读不到';t.style.color='var(--faint)'}
      return;
    }
    ext.data=r.data;ext.loaded=true;paintExt();
  }catch(e){
    document.getElementById('extBrowsers').innerHTML=rowHtml(ico('warn'),'读不到扩展盘点',readFailLine(e&&e.message),'');
  }finally{
    ext.busy=false;
    if(b){b.disabled=false;b.innerHTML=ico('refresh')+' 重读一遍'}
  }
}
function paintExt(){
  const d=ext.data;if(!d)return;
  const items=d.items||[],browsers=d.browsers||[];
  const chromium=items.filter(i=>i.browser!=='Safari');
  const unread=items.filter(i=>String(i.enabled||'').startsWith('读不到'));
  const broad=items.filter(i=>i.broadHosts||i.nativeMsg);
  const T=document.getElementById('extTotal');
  T.textContent=chromium.length;T.style.color='var(--ink)';
  document.getElementById('extTotalN').textContent='用时 '+(d.tookMs||0)+' ms · 只报不动手';
  const B=document.getElementById('extBroad');
  B.textContent=broad.length;B.style.color=broad.length?'var(--warn)':'var(--ok)';
  document.getElementById('extBroadN').textContent=broad.length
    ?broad.map(i=>i.name).slice(0,2).join('、')+(broad.length>2?' 等':'')
    :'这一趟没有要全站权限的';
  const U=document.getElementById('extUnread');
  U.textContent=unread.length;U.style.color=unread.length?'var(--muted)':'var(--ok)';
  document.getElementById('extTag').textContent='盘了 '+browsers.length+' 家';
  const bx=document.getElementById('extBrowsers');
  bx.innerHTML=browsers.map(b=>{
    const st=b.installed?'<span class="badge ok">已装</span>':'<span class="badge mute">没装</span>';
    const n=b.installed?(b.profiles+' 个 profile · '+b.exts+' 条扩展'):'';
    return '<div class="approw"><div class="apic">'+ico('globe')+'</div><div><b>'+esc(b.browser)+'</b><p>'+esc(b.note||n||'—')+'</p></div>'+st+'</div>';
  }).join('')||rowHtml('—','这一趟没有浏览器小结','没拿到。','');
  const box=document.getElementById('extList');
  /* P1#7：按浏览器筛选分组（chips 由实测的 browsers 生成，不编组）＋ 每条带「去浏览器扩展页」 */
  const extBrowsers=[...new Set(items.map(i=>i.browser).filter(Boolean))];
  const f=ext.filter||'all';
  const shown=f==='all'?items:items.filter(i=>i.browser===f);
  const chips='<div class="chipbar" style="margin:2px 0 10px">'
    +'<button class="fchipbtn '+(f==='all'?'on':'')+'" data-xf="all">全部 '+items.length+'</button>'
    +extBrowsers.map(b=>{
      const n=items.filter(i=>i.browser===b).length;
      return '<button class="fchipbtn '+(f===b?'on':'')+'" data-xf="'+esc(b)+'">'+esc(b)+' '+n+'</button>';
    }).join('')+'</div>';
  const extUrlFor=(browser)=>{
    const m={Chrome:'chrome://extensions',Edge:'edge://extensions',Brave:'brave://extensions',Vivaldi:'vivaldi://extensions',Opera:'opera://extensions'};
    if(m[browser])return m[browser];
    if(browser==='Safari')return 'x-apple.systempreferences:com.apple.ExtensionsPreferences';
    return null; // 不认识的浏览器不给按钮，不瞎猜地址
  };
  box.innerHTML=chips+(shown.map(it=>{
    const tags=(it.broadHosts?'<span class="risk ask">全站读写</span>':'')+(it.nativeMsg?'<span class="risk ask">原生通信</span>':'');
    const en=String(it.enabled||'读不到（没读到）');
    const enBadge=en==='开'?'<span class="badge ok">开</span>':(en==='关'?'<span class="badge mute">关</span>':'<span class="badge ask">读不到</span>');
    const meta=[esc(it.browser),'v'+esc(it.version||'?')].join(' · ');
    const url=extUrlFor(it.browser);
    const goBtn=url?(' <button class="btn btn-ghost btn-sm" data-exturl="'+esc(url)+'">去'+esc(it.browser)+'扩展页 →</button>'):'';
    const insp={icon:ico('puzzle'),title:it.name||it.id,
      badge:(it.broadHosts?'权限大':(en==='开'?'开':en==='关'?'关':'读不到')),
      tone:it.broadHosts?'warn':(en==='开'?'ok':'mute'),
      rows:[
        {k:'浏览器',v:esc(it.browser||'—')},
        {k:'版本',v:esc(it.version||'读不到')},
        {k:'启用状态',v:esc(en)},
        {k:'全站读写',v:it.broadHosts?'是 — 能看改你在任何网站的页面':'否'},
        {k:'原生通信',v:it.nativeMsg?'是 — 能唤起本机程序':'否'},
        {k:'主机权限',v:esc((it.hosts||[]).join('、')||'—'),wide:1},
        {k:'出处',v:esc(it.where||'—'),wide:1}
      ],actions:url?[{label:'去'+(it.browser||'')+'扩展页',act:'ext.open',arg:{url:url}}]:[]};
    return '<div class="approw" data-insp="'+inspAttr(insp)+'" style="align-items:flex-start"><div class="apic">'+ico('puzzle')+'</div>'
      +'<div style="min-width:0;flex:1"><b>'+tags+esc(it.name||it.id)+'</b>'
      +'<p>'+meta+' · '+esc(en)+'</p>'
      +(it.hosts&&it.hosts.length?'<p style="color:var(--faint);font-size:11px">主机权限：'+esc(it.hosts.join('、').slice(0,120))+'</p>':'')
      +'<p style="color:var(--faint);font-size:11px;margin-top:3px">出处：'+esc(it.where||'—')+'</p></div>'
      +'<div style="margin-left:auto;flex:0 0 auto;display:flex;gap:8px;align-items:center">'+goBtn+enBadge+'</div></div>';
  }).join('')||rowHtml(ico('check'),'这一趟没盘出扩展','各家浏览器的扩展目录都是空的，或如实写在读不到里。',''))
  +(shown.length?'<div class="trunc">共 '+items.length+' 条，当前筛 '+shown.length+' 条 · 处置在浏览器自己的扩展页做（管家不代劳） · 出处 <span class="mono">各浏览器 Profile 扩展目录扫描</span></div>':'');
  box.querySelectorAll('[data-xf]').forEach(b=>b.onclick=()=>{ext.filter=b.dataset.xf;paintExt();});
  box.querySelectorAll('[data-exturl]').forEach(b=>b.onclick=async()=>{
    try{
      const r=await window.steward.invoke('shell:open',b.dataset.exturl);
      toast(r&&r.ok?ico('puzzle'):ico('warn'),r&&r.ok?('已打开 '+b.dataset.exturl):('没打开：'+((r&&r.error)||'主进程拒绝')));
    }catch(e){toast(ico('warn'),'没打开：'+String(e&&e.message||e).slice(0,80))}
  });
  document.getElementById('extLine').textContent=''+(d.line||'（这次没给结论，再读一次就有）')+' '+(d.scope||'');
}
document.getElementById('extRescan')&&(document.getElementById('extRescan').onclick=()=>loadExt());

/* ===== C 盘搬家（Windows 能力；macOS 上这一页整块不出现） =====
 * 勾一家 + 选一块盘 → 逐家调 move run（助手守卫 + 操作记录 + 失败自动还原）。
 * 界面不自己判「能不能搬」：可搬与否吃助手的 movable 字段。 */
var mv={data:null,loaded:false,busy:false,sel:null,drive:null};
async function loadMove(){
  if(!window.steward||!window.steward.invoke)return;
  if(mv.busy)return;
  mv.busy=true;
  const b=document.getElementById('mvRescan');
  if(b){b.disabled=true;b.textContent='正在盘点…'}
  try{
    const r=await window.steward.invoke('core:move',{budget:120});
    if(!r||!r.ok){
      document.getElementById('mvList').innerHTML=rowHtml(ico('warn'),'读不到搬家盘点',readFailLine(r&&r.error),'');
      const f=document.getElementById('mvFree');if(f){f.textContent='读不到';f.style.color='var(--faint)'}
      return;
    }
    mv.data=r.data;mv.loaded=true;mv.sel=null;
    paintMove();
  }catch(e){
    document.getElementById('mvList').innerHTML=rowHtml(ico('warn'),'读不到搬家盘点',readFailLine(e&&e.message),'');
  }finally{
    mv.busy=false;
    if(b){b.disabled=false;b.innerHTML=ico('refresh')+' 重扫一遍'}
  }
}
function paintMove(){
  const d=mv.data;if(!d)return;
  const cands=d.candidates||[],drives=d.drives||[];
  const sys=drives.find(x=>x.system);
  const F=document.getElementById('mvFree');
  if(sys){
    F.innerHTML=(sys.freeGB||0)+' <small>GB</small>';
    F.style.color=(sys.freeGB||0)<50?'var(--warn)':'var(--ok)';
    const total=sys.totalGB||sys.freeGB||1;
    document.getElementById('mvFreeBar').style.width=Math.min(100,Math.round((1-(sys.freeGB||0)/total)*100))+'%';
    document.getElementById('mvFreeN').textContent='剩 '+sys.freeGB+' GB / 共 '+sys.totalGB+' GB';
  }else{
    F.textContent='读不到';F.style.color='var(--faint)';
    document.getElementById('mvFreeN').textContent='盘单这一趟没读到（不编一块 C 出来）';
  }
  const okItems=cands.filter(x=>x.movable==='可以'&&x.measured);
  const sumB=okItems.reduce((a,x)=>a+(x.bytes||0),0);
  const T=document.getElementById('mvTotal');
  T.innerHTML=okItems.length?humanSize(sumB):'—';
  T.style.color=okItems.length?'var(--ink)':'var(--faint)';
  document.getElementById('mvTotalN').textContent=okItems.length?('可搬 '+okItems.length+' 项 · 都量完了'):'这一趟没有可搬的大头';
  const linked=cands.filter(x=>x.link).length;
  const L=document.getElementById('mvLinked');
  L.textContent=linked;L.style.color=linked?'var(--muted)':'var(--ok)';
  document.getElementById('mvTag').textContent='盘了 '+cands.length+' 项';
  const bx=document.getElementById('mvList');
  bx.innerHTML=cands.map((x,i)=>{
    const can=x.movable==='可以';
    const ck=can?'<div class="ck'+(mv.sel===x.path?' on':'')+'" data-sel="'+i+'"></div>':'<div class="ck lock"></div>';
    const size=x.link?'链接':(x.measured?humanSize(x.bytes||0):'没量完');
    return '<div class="clean-item">'+ck+'<div><b>'+esc(x.kind)+'：'+esc(x.path.split('\\').pop().split('/').pop())+'</b>'
      +'<p>'+esc(x.note||x.path)+' </p><p style="color:'+(can?'var(--ok)':'var(--faint)')+';font-size:11.5px">'+esc(x.movable)+'</p></div>'
      +'<span class="sz">'+size+'</span></div>';
  }).join('')||rowHtml(ico('check'),'这一趟没盘出大头','各家目录要么很小、要么已是链接、要么写不进去，都如实写在上面的 movable 里。','');
  bx.querySelectorAll('[data-sel]').forEach(el=>el.addEventListener('click',()=>{
    const x=cands[+el.dataset.sel];
    if(!x||x.movable!=='可以')return;
    mv.sel=(mv.sel===x.path)?null:x.path;
    paintMove();
  }));
  const dv=document.getElementById('mvDrives');
  const targets=drives.filter(x=>!x.system);
  if(!mv.drive&&targets.length)mv.drive=targets.sort((a,b)=>b.freeGB-a.freeGB)[0].letter;
  dv.innerHTML=targets.map(x=>
    '<div class="drive" data-drv="'+x.letter+'" style="cursor:pointer;'+(mv.drive===x.letter?'outline:2px solid var(--xi);outline-offset:-2px':'')+'">'
    +'<div class="dic">'+ico('database')+'</div><div style="flex:1"><b>'+esc(x.letter)+': 盘'+(x.label?'「'+esc(x.label)+'」':'')+'</b>'
    +'<p style="font-size:11.5px;color:var(--muted)">放常用文件'+(x.freeGB>=50?'，空间够':'，剩余偏少')+'</p></div>'
    +'<span class="cap2">剩 '+x.freeGB+' GB</span></div>'
  ).join('')||rowHtml(ico('question'),'没读到别的盘','只有系统盘一块的机器没地方可搬，这不算故障。','');
  dv.querySelectorAll('[data-drv]').forEach(el=>el.addEventListener('click',()=>{mv.drive=el.dataset.drv;paintMove();}));
  document.getElementById('mvLine').textContent=''+(d.line||'（这次没给结论，再读一次就有）')+' '+(d.scope||'');
}
async function runMoveOne(x){
  const targetRoot=mv.drive+':\\昱弘管家搬家';
  const name=x.path.split('\\').pop().split('/').pop();
  const target=targetRoot+'\\'+name;
  const r=await window.steward.invoke('core:moveRun',{path:x.path,to:target});
  if(r&&r.ok&&r.data&&r.data.ok){
    toast(ico('check'),'「'+name+'」搬成了：原位置已变成指向新家的链接，原件备份已清');
    return true;
  }
  const d=r&&r.data;
  if(d&&d.rolledBack){toast(ico('warn'),'「'+name+'」没搬成，已自动还原（原件原位没丢）：'+String(d.error||'').slice(0,100));}
  else if(d){toast(ico('warn'),'「'+name+'」没搬成：'+String(d.error||'没拿到原因').slice(0,120));}
  else{toast(ico('warn'),'「'+name+'」没搬成：'+((r&&r.error)||'没有查到'));}
  return false;
}
function bindMoveGo(){
  const btn=document.getElementById('mvGo');
  if(!btn)return;
  btn.onclick=()=>{
    if(!mv.data)return toast(ico('info'),'先等盘点回来再搬');
    const cands=(mv.data.candidates||[]).filter(x=>x.path===mv.sel);
    if(!cands.length)return toast(ico('info'),'先在上面勾一家要搬的');
    const x=cands[0];
    const gb=x.measured?humanSize(x.bytes||0):'体积没量完';
    askConfirm('把「'+x.path.split('\\').pop().split('/').pop()+'」搬到 '+mv.drive+': 盘？',
      '先完整复制到 '+mv.drive+':\\昱弘管家搬家 → 核对验数 → 原目录留备份 → 原位置建链接（junction）→ 确认后才删备份。任何一步失败自动还原，原件不会丢。'+(x.note?('注意：'+x.note):'')+'（这一项约 '+gb+'）',
      '开始搬',false,async()=>{
        btn.disabled=true;
        try{
          /* 长任务任务条：搬家本机口径可到 1 小时级——进度+已用时+心跳+取消（取消会杀助手搬家子进程） */
          await runLongTask('move','搬家：'+x.path.split('\\').pop().split('/').pop(),()=>runMoveOne(x),
            ['复制到目标盘…','核对验数…','原位置建链接…']);
        }catch(e){toast(ico('warn'),'没搬成：'+String((e&&e.message)||e).slice(0,120));}
        finally{btn.disabled=false;}
        loadMove();
      });
  };
}
bindMoveGo();
document.getElementById('mvRescan')&&(document.getElementById('mvRescan').onclick=()=>loadMove());

/* ============================================================
 * 首页真数据 + 系统加速真动作 + 操作记录
 * 原则同全站：助手读不到的写「读不到」，动作没接真的不许摆按钮。
 * ============================================================ */
var homeBusy=false;
async function hydrateHome(){
  if(!window.steward||!window.steward.invoke||homeBusy)return;
  homeBusy=true;
  try{
    const [ck,pr,st]=await Promise.all([
      getCheck(false),
      window.steward.invoke('core:procs').catch(e=>({ok:false,error:String((e&&e.message)||e)})),
      window.steward.invoke('core:stats').catch(e=>({ok:false,error:String((e&&e.message)||e)}))
    ]);
    // 1) 体检瓦片 + 待办（跳转带锚点：落页高亮到那一行）
    const ckEl=document.getElementById('homeCk'),ckN=document.getElementById('homeCkN');
    const todo=document.getElementById('homeTodo');
    let need=0,unread=0,total=0;
    if(ck&&ck.ok){
      const items=(ck.data&&ck.data.items)||[];
      total=items.length;
      const bad=items.filter(i=>i.status==='warn'||i.status==='alarm');
      unread=items.filter(i=>i.status==='unread').length;
      need=bad.length;
      if(ckEl){
        ckEl.innerHTML=need+' <small>件要处理</small>';
        ckEl.style.color=need?'var(--warn)':'var(--ok)';
      }
      if(ckN)ckN.textContent=need?('另有 '+unread+' 项读不到'):('其余 '+(total-unread)+' 项正常'+(unread?(' · '+unread+' 项读不到'):''));
      if(todo){
        const rows=[];
        S.todoSel=new Set();S.todoKeyOf=new Map();
        for(const i of bad){
          const idx=items.indexOf(i);
          const risk=i.status==='alarm'?'alarm':'warn';
          const r=(i.group&&CK_ROUTE[i.group])||{g:'checkup',t:'result',n:'看明细'};
          const key=i.key||('ck'+idx);
          S.todoKeyOf.set(key,i);
          rows.push('<div class="todo"><span class="ck" data-tdk="'+esc(key)+'" title="勾上这条一起处理"></span><span class="dot" style="background:var(--'+risk+')"></span><div><b><span class="risk ask">要看一眼</span>'+esc(i.title)+'</b>'
            +'<p>'+esc(i.value||'')+'</p></div><button class="btn btn-ghost btn-sm" onclick="go(\''+r.g+'\',\''+r.t+'\',\'ck'+idx+'\')">'+r.n+' →</button></div>');
        }
        for(const i of items.filter(i=>i.status==='unread').slice(0,2)){
          const idx=items.indexOf(i);
          rows.push('<div class="todo"><span class="dot" style="background:var(--faint)"></span><div><b>'+esc(i.title)+' <span class="badge mute">读不到</span></b>'
            +'<p>'+esc(i.value||'这项这一趟没读到，不等于没问题。')+'</p></div><button class="btn btn-ghost btn-sm" onclick="go(\'checkup\',\'result\',\'ck'+idx+'\')">看原话</button></div>');
        }
        if(!rows.length)rows.push('<div class="todo"><span class="dot" style="background:var(--ok)"></span><div><b>这一趟没挑出要动手的事</b><p>八条判据里能判的都正常；读不到的几条在体检页写了原因。</p></div><button class="btn btn-ghost btn-sm" onclick="go(\'checkup\')">看体检</button></div>');
        if(bad.length)rows.push('<div id="todoAct" style="display:flex;gap:8px;align-items:center;margin-top:12px;flex-wrap:wrap">'
          +'<button class="btn btn-ghost btn-sm" id="todoAll">全选</button>'
          +'<button class="btn btn-gan btn-sm" id="todoGo" disabled>处理所选</button>'
          +'<span style="font-size:11.5px;color:var(--muted)">勾上要处理的事一次执行；启动项这类要需要逐条选择的，管家只由您逐条选择。</span></div>');
        todo.innerHTML=rows.join('');
        if(bad.length){
          const goBtn=document.getElementById('todoGo'),allBtn=document.getElementById('todoAll');
          const syncGo=()=>{
            if(!goBtn)return;
            const n=S.todoSel.size;
            goBtn.disabled=!n;
            goBtn.textContent=n?('处理所选（'+n+'）'):'处理所选';
          };
          todo.querySelectorAll('[data-tdk]').forEach(c=>c.addEventListener('click',()=>{
            c.classList.toggle('on');
            if(c.classList.contains('on'))S.todoSel.add(c.dataset.tdk);else S.todoSel.delete(c.dataset.tdk);
            syncGo();
          }));
          if(allBtn)allBtn.addEventListener('click',()=>{
            const cks=[...todo.querySelectorAll('[data-tdk]')];
            const on=cks.some(c=>!c.classList.contains('on'));
            cks.forEach(c=>{c.classList.toggle('on',on);if(on)S.todoSel.add(c.dataset.tdk);else S.todoSel.delete(c.dataset.tdk)});
            syncGo();
          });
          if(goBtn)goBtn.addEventListener('click',()=>todoRunSelected(bad));
        }
      }
    }else{
      if(ckEl){ckEl.textContent='读不到';ckEl.style.color='var(--faint)'}
      if(ckN)ckN.textContent='没有查到';
      if(todo)todo.innerHTML='<div class="todo"><span class="dot" style="background:var(--faint)"></span><div><b>体检读不到</b><p>'+esc((ck&&ck.error)||'没拿到结果')+'</p></div></div>';
    }
    // 2) 进程瓦片
    const pv=document.getElementById('homeProc'),pn=document.getElementById('homeProcN');
    if(pr&&pr.ok){
      const apps=(pr.data&&pr.data.apps)||[];const ps=(pr.data&&pr.data.procs)||[];
      const top=[...apps].sort((a,b)=>b.cpuPct-a.cpuPct)[0];
      if(pv){pv.textContent=ps.length||'—';pv.style.color='var(--ink)';rollNum(pv,ps.length||'—')}
      if(pn)pn.textContent=top?('最忙 '+top.name+' '+top.cpuPct.toFixed(1)+'%'):'这一趟没有应用读数';
    }else if(pv){pv.textContent='读不到';pv.style.color='var(--faint)';if(pn)pn.textContent='这一趟读不到进程表'}
    // 3) 顶栏一句 + 小昱一句：只复述助手结论
    const heroTitle=document.getElementById('heroTitle');
    if(heroTitle&&ck&&ck.ok){
      const d=ck.data||{};
      heroTitle.textContent=need?('这台电脑有 '+need+' 件事要你看一眼'):'这台电脑这一趟没挑出要动手的事';
    }else if(heroTitle){heroTitle.textContent='这台电脑的体检没读到'}
    const chip=document.getElementById('ckChip');
    if(chip){
      if(ck&&ck.ok&&ck.data){
        const at=String(ck.data.generatedAt||'').slice(5,16).replace('T',' ');
        chip.textContent='体检 '+(at||'刚刚')+' · 用时 '+((ck.data.tookMs||0)/1000).toFixed(1)+' 秒';
      }else chip.textContent='这次体检没读到';
    }
    const hero=document.getElementById('heroSub');
    if(hero&&ck&&ck.ok){
      const d=ck.data||{};
      hero.textContent=(d.line||'体检读完了')+'。要动手的事都摆在下面的待办里，每条都能点开看原话。';
    }
    const buddy=document.getElementById('homeBuddy');
    if(buddy){
      buddy.innerHTML=ck&&ck.ok
        ? '<b>小昱（你的助手）</b>：'+(need?('这一趟挑出 '+need+' 件要看一眼的事，都摆在上面的待办里。'):'这八条判据里能判的都正常。')+(unread?('还有 '+unread+' 项读不到，我照实写了原因，没把它算成正常。'):'')+'凡是要动手的，我都会先问你。'
        : '<b>小昱（你的助手）</b>：这一趟体检没读到（'+esc(String((ck&&ck.error)||'没有查到').slice(0,60))+'）。读不到我不会编。';
    }
    // 4) 最忙瓦片顺手对齐守护页
    if(st&&st.ok&&typeof hydrateStatsFrom==='function')hydrateStatsFrom(st.data);
    // 5) 管家状态条 + Dock 徽标/窗口标题（与待办同一份助手结论）
    updateStrip(ck);
  }finally{homeBusy=false}
}

/* 待办整条处理：勾选多条 → 一次「处理所选」，逐条按各自动作执行并核对。
 * 分诊口径（只做助手真支持的，其余如实由您逐条选择）：
 *  · disk（磁盘剩余）→ 清理清单可清项：core:trash（废纸篓、核对、操作记录）
 *  · residual / mem_pressure / leak_trend / swap → 回收残留进程：core:boost（前后实测差值、操作记录）
 *  · boot_items（常驻启动项）→ 助手要求逐条选择停用，管家不代劳：打开启动项列表
 *  · thermal / high_load → 只读判据，无自动处置：如实说明
 * 执行前一次总确认；每一类只发一条真命令，结果按助手回执逐类回报；最后重查体检实际状态。 */
const TODO_BOOST_KEYS=['residual','mem_pressure','leak_trend','swap'];
async function todoRunSelected(badItems){
  if(!window.steward||!window.steward.invoke){toast(ico('warn'),'浏览器预览读不到本机数据，装成应用后再用');return}
  const chosen=(S.todoKeyOf?[...S.todoSel].map(k=>S.todoKeyOf.get(k)).filter(Boolean):[]);
  if(!chosen.length){toast(ico('info'),'先勾上要处理的事');return}
  const wantTrash=chosen.some(i=>i.key==='disk');
  const boostItems=chosen.filter(i=>TODO_BOOST_KEYS.includes(i.key));
  const guides=chosen.filter(i=>i.key==='boot_items'||i.key==='thermal'||i.key==='high_load');
  // 磁盘类先备好清理清单：没量过就不报能清多少（不预合计冒充实测）
  let trashKeys=[],trashBytes=0,trashReady=false;
  if(wantTrash){
    if(!disk.loaded&&!disk.busy)await loadDisk(false);
    if(disk.loaded&&disk.data&&disk.data.hasScan){
      trashKeys=disk.rows.filter(r=>r.canPick).map(r=>r.e.key);
      trashBytes=trashKeys.reduce((s,k)=>{const r=disk.rows.find(x=>x.e.key===k);return s+(r?r.e.bytes:0)},0);
      trashReady=trashKeys.length>0;
    }
  }
  const parts=[];
  if(trashReady)parts.push('清理清单可清项 '+trashKeys.length+' 项（'+humanSize(trashBytes)+'，先进废纸篓可反悔，操作记录逐条记）');
  else if(wantTrash)parts.push('磁盘这条：清理清单还没有可清的实测（没扫过或无可清项），这次先不动，去空间地图看原因');
  if(boostItems.length)parts.push('让助手判过的残留进程优雅退出（'+boostItems.map(i=>i.title).join('、')+'；释放量按前后两次实扫差值，以核对结果为准）');
  if(guides.length)parts.push('另有 '+guides.length+' 条管家不自动动手：'+(guides.some(i=>i.key==='boot_items')?'启动项要你逐条选择停用（打开启动项列表）；':'')+(guides.some(i=>i.key==='thermal'||i.key==='high_load')?'热告警/高负载是只读判据，没有一键修；':'')+'执行完按钮还在待办里');
  if(!parts.length){toast(ico('info'),'这几条暂时没有可执行的动作');return}
  askConfirm('处理所选的 '+chosen.length+' 件？',parts.join('。')+'。做完会重查体检，数字以核对结果为准。','逐条执行',false,async()=>{
    const msgs=[];
    try{
      if(trashReady){
        try{
          const r=await window.steward.invoke('core:trash',trashKeys);
          if(r&&r.ok&&r.data&&r.data.ok)msgs.push('清理清单清理：已移废纸篓 '+r.data.okCount+' 项（操作记录已记）');
          else msgs.push('清理清单清理没动成：'+String((r&&r.data&&r.data.line)||((r&&r.error)||'没办成')).slice(0,90));
        }catch(e){msgs.push('清理清单清理没动成：'+String(e&&e.message||e).slice(0,90))}
        loadDisk(false).catch(()=>{});
      }
      if(boostItems.length){
        try{
          const r=await window.steward.invoke('core:boost');
          msgs.push(r&&r.ok?(r.note||'加速完成'):'加速没办成：'+String((r&&(r.error||r.note))||'没有查到').slice(0,90));
        }catch(e){msgs.push('加速没办成：'+String(e&&e.message||e).slice(0,90))}
      }
      const anyOk=msgs.some(m=>/已移废纸篓|优雅退出|加速完成/.test(m));
      toast(anyOk?ico('check'):ico('warn'),msgs.join('；').slice(0,170)||'没有可执行的');
    }finally{
      // 核对实际状态：体检重跑一趟，待办按新实测重画（已处理掉的条目会自己消失）
      try{await getCheck(true)}catch(_){}
      hydrateHome();
    }
  });
}

/* 演示模式：真开系统防休眠（与守护页同一个助手动作），再点一次关掉 */
async function sceneDemo(){
  const on=document.getElementById('swKeep')&&document.getElementById('swKeep').classList.contains('on');
  const body=on?'这次会把「屏幕常亮」撤掉，系统恢复到正常休眠。':'会调用系统的防休眠断言（caffeinate），屏幕不会熄灭；不改任何系统设置，随时点一下就能关。';
  askConfirm(on?'关掉屏幕常亮？':'屏幕常亮？',body,on?'关掉':'打开',false,async()=>{
    try{
      const r=await window.steward.invoke('core:keepawake',{on:!on});
      if(r&&r.ok){toast(ico('check'),on?'已撤掉屏幕常亮':'屏幕已保持常亮，演示完点同一处关掉');hydrateStats();}
      else toast(ico('warn'),'没办成：'+String((r&&r.error)||'没有查到').slice(0,60));
    }catch(e){toast(ico('warn'),'没办成：'+String(e&&e.message||e).slice(0,60))}
  });
}

/* 挂机：真开合盖不断网 4 小时（助手自带到期还原） */
function sceneHang(){
  askConfirm('挂机 4 小时？','合上盖子任务照跑，4 小时后自动还原。开的时候会弹一次系统授权，授权后由常驻助手执行。','挂机',false,async()=>{
    try{
      const r=await window.steward.invoke('core:lid',{on:true,minutes:240});
      if(r&&r.ok){toast(ico('check'),'已挂机 4 小时，到点自动还原');hydrateStats();}
      else toast(ico('warn'),'没办成：'+String((r&&r.error)||'没有查到').slice(0,80));
    }catch(e){toast(ico('warn'),'没办成：'+String(e&&e.message||e).slice(0,60))}
  });
}

/* 睡前清理：一步直达——把清理清单里全部「可清」项预勾好带到空间地图（勾选可改，动手前仍走确认弹窗）。
 * 清理清单没读到就帮您打开页面 + 如实说明，不装「已预勾选」。 */
async function sceneClean(){
  if(!window.steward||!window.steward.invoke){toast(ico('warn'),'浏览器预览读不到本机数据，装成应用后再用');return}
  if(!disk.loaded&&!disk.busy)await loadDisk(false);
  if(!disk.loaded||!disk.data||!disk.data.hasScan){
    go('storage','map');
    toast(ico('info'),'清理清单还没有实测：先在空间地图按一次「重新扫描」，量完才能预勾——不量就报数是假的');
    return;
  }
  const keys=disk.rows.filter(r=>r.canPick).map(r=>r.e.key);
  if(!keys.length){
    go('storage','map');
    toast(ico('info'),'这一趟清理清单里没有可清项，去页里看助手的结论');
    return;
  }
  disk.picked=new Set(keys);
  go('storage','map');
  const bytes=keys.reduce((s,k)=>{const r=disk.rows.find(x=>x.e.key===k);return s+(r?r.e.bytes:0)},0);
  toast(ico('clean'),'睡前清理：已预勾选 '+keys.length+' 项可清项（'+humanSize(bytes)+'）——核对后点「清理勾选的」，先进废纸篓');
}

/* 把给定清理清单 key 预勾选并落到空间地图（微信专项/检查器跳转共用）。
 * 只勾助手判过 reclaim=trash 且量到的条目；不合法的 key 如实剔除并说明。 */
function cleanPickGo(keys){
  if(!window.steward||!window.steward.invoke){toast(ico('warn'),'浏览器预览读不到本机数据');return}
  if(!disk.loaded){toast(ico('info'),'清理清单还没读到，稍等一下再点');return}
  const valid=(keys||[]).filter(k=>disk.rows.some(r=>r.e.key===k&&r.canPick));
  if(!valid.length){toast(ico('warn'),'这几条助手判定不可清（只报数或没量到），不预勾');return}
  disk.picked=new Set(valid);
  go('storage','map');
  const bytes=valid.reduce((s,k)=>{const r=disk.rows.find(x=>x.e.key===k);return s+(r?r.e.bytes:0)},0);
  toast(ico('clean'),'已预勾选 '+valid.length+' 条（'+humanSize(bytes)+'）——到「清理勾选的」一键执行，先进废纸篓');
}

/* 操作记录：助手 actions 真记录 */
var logBusy=false;
async function loadKeepLog(){
  if(!window.steward||!window.steward.invoke||logBusy)return;
  logBusy=true;
  try{
    const r=await window.steward.invoke('core:actions');
    const box=document.getElementById('keepLog'),tag=document.getElementById('keepLogTag');
    if(!box)return;
    if(!r||!r.ok){box.innerHTML=rowHtml(ico('warn'),'读不到操作记录',readFailLine(r&&r.error),'');if(tag)tag.textContent='读不到';return}
    const recs=((r.data&&r.data.records)||[]).slice().reverse();
    if(tag)tag.textContent=recs.length?('共 '+recs.length+' 笔'):'还没有记录';
    if(!recs.length){box.innerHTML=rowHtml(ico('scroll'),'还没有动作记录','这台机器上管家还没动过系统项。',''); return}
    box.innerHTML=recs.slice(0,12).map(x=>{
      const when=String(x.at||x.ts||'').slice(5,16).replace('T',' ');
      const ok=x.verified===false?'warn':'ok';
      return rowHtml(ico('shield'),esc(x.capability||'动作')+' <span class="badge '+ok+'">'+(x.verified===false?'没验成':'已记录')+'</span>',
        esc((x.intent||'').slice(0,120))+(when?(' · '+esc(when)):''),'','');
    }).join('');
  }finally{logBusy=false}
}

/* ---------- 设置页：开机自动起（真装/卸 LaunchAgent）、辅助功能状态 ---------- */
var agentBusy=false;
async function agentInit(){
  if(!window.steward||!window.steward.invoke||agentBusy)return;
  agentBusy=true;
  try{
    const about=document.getElementById('aboutVer');
    if(about&&about.textContent.indexOf('版本 —')>=0){
      try{const inf=await window.steward.invoke('sys:info');
        if(inf&&inf.appVersion)about.textContent='版本 '+inf.appVersion+' · 辽宁昱弘智能科技有限公司';
      }catch(_){}
    }
    const r=await window.steward.invoke('core:status').catch(()=>({ok:false}));
    const sw=document.getElementById('agentSw');
    if(sw&&r&&r.ok){
      sw.classList.toggle('on',!!(r.data&&r.data.agentLoaded));
      sw.dataset.loaded='1';
    }
    const t=await window.steward.invoke('tray:status').catch(()=>({ok:false}));
    const tag=document.getElementById('axTag');
    if(tag){
      if(t&&t.ok&&t.data){
        const ax=!!t.data.axTrusted;
        tag.textContent=ax?'已放行':'还没放行';
        tag.className='badge '+(ax?'ok':'warn');
      }else{tag.textContent='读不到';tag.className='badge mute'}
    }
  }finally{agentBusy=false}
}
async function toggleAgent(sw){
  if(!sw||sw.dataset.busy)return;
  const on=!sw.classList.contains('on');
  sw.dataset.busy='1';
  try{
    const r=await window.steward.invoke('core:agent',{on:on});
    if(r&&r.ok){sw.classList.toggle('on',on);toast(ico('check'),on?'已装成登录即起的常驻助手':'已卸载常驻助手，登录不会再起')}
    else toast(ico('warn'),'没办成：'+String((r&&r.error)||'没有查到').slice(0,80));
  }catch(e){toast(ico('warn'),'没办成：'+String(e&&e.message||e).slice(0,60))}
  finally{delete sw.dataset.busy}
}
function askAxFromSettings(){menuAllowAx()}

/* ---------- 远程助手（局域网服务；逻辑全在助手，页面只复述 remote status --json 的核对） ---------- */
var rmBusy=false;
var rmWasRunning=null; // 上一轮核对的服务状态：用于抓「连错 5 次自动停服后开关还挂着 on」的假状态
function rmUrl(r){
  if(r&&r.url)return r.url+'/';
  const st=(r&&r.state)||{};
  return st.addr&&st.port?('http://'+st.addr+':'+st.port+'/'):'（地址读不到）';
}
async function remoteInit(){
  if(!window.steward||!window.steward.invoke||rmBusy)return;
  rmBusy=true;
  var r=null;
  try{
    r=await window.steward.invoke('remote:state');
    const sw=document.getElementById('rmSw'),box=document.getElementById('rmBox');
    if(sw)sw.classList.toggle('on',!!(r&&r.running));
    // 开关画什么样以助手核对结果为准：上一轮还在跑、这一轮没了（连错 5 次自动停服/进程退了），当场说明，不留假开关
    if(rmWasRunning===true&&r&&!r.running)toast(ico('warn'),'远程服务已经停了'+(r&&r.reason?('（'+r.reason+'）'):'（连错 5 次配对码会自动停服）')+'，开关按实际状态收回，手机要再连得重新打开');
    rmWasRunning=!!(r&&r.running);
    if(!r||(r.ok===false)){
      if(box)box.innerHTML=errBox('nodata','远程服务状态读不到',(r&&r.reason)?('没有查到：'+esc(r.reason)+'。开关没动，下一轮轮询再试。'):'主进程答不上来。开关没动，下一轮轮询再试。','');
    }else if(!r.running){
      if(box)box.innerHTML='<div class="hint">现在是关着的'+(r.reason?('（'+esc(r.reason)+'）'):'')+'。打开上面的开关，这里就会显示手机该输的地址和配对码。</div>';
    }else{
      const st=r.state||{};
      const addrs=(r.addrs&&r.addrs.length)?r.addrs:[];
      const html='<div class="card" style="margin:0;background:var(--canvas)">'
        +'<div class="k" style="font-size:12px;color:var(--muted)">手机上打开浏览器，输入这个地址</div>'
        +'<div style="font-size:20px;font-weight:700;margin:4px 0 10px;font-family:\'DIN Alternate\',sans-serif">'+esc(rmUrl(r))+'</div>'
        +'<div class="k" style="font-size:12px;color:var(--muted)">配对码</div>'
        +'<div style="font-size:34px;font-weight:800;letter-spacing:8px;color:var(--xi);font-family:\'DIN Alternate\',sans-serif">'+esc(st.code||'读不到')+'</div>'
        +'<div class="hint" style="margin-top:8px">'
        +((addrs.length>1)?('别的网卡地址：'+addrs.slice(1,4).map(esc).join('、')+'（端口同上） · '):'')
        +(st.pid?('服务 pid '+st.pid+' · '):'')+'开于 '+esc(String(st.startedAt||'').slice(5,16).replace('T',' ')||'读不到')
        +'</div><div class="hint">已配对会话的清单助手 remote status 里没有这一格，这里不编；手机上的每个动作都落助手操作记录，在下面「审计」子页可查。</div></div>';
      if(box)box.innerHTML=html;
    }
  }catch(e){
    r=null;
    const box=document.getElementById('rmBox');
    if(box)box.innerHTML=errBox('nodata','远程服务状态读不到','主进程答不上来：'+esc(String(e&&e.message||e).slice(0,120)),'');
  }finally{rmBusy=false}
  paintRmDev(r);
}
/* 远程 · 设备卡：只按助手 remote status --json 核对画（在不在跑、监听哪、开多久）；
 * 已配对会话清单助手状态里没有，这里不编——连没连上以手机页为准，动作记录看「审计」子页。 */
function paintRmDev(r){
  const box=document.getElementById('rmDev');if(!box)return;
  const tag=document.getElementById('rmDevTag');
  if(!r||(r.ok===false)){
    box.innerHTML=errBox('nodata','远程服务状态读不到',(r&&r.reason)?esc(r.reason):'没有查到，开关状态以「配对」子页的核对结果为准。','');
    if(tag){tag.textContent='读不到';tag.className='badge alarm'}
    return;
  }
  if(!r.running){
    box.innerHTML=errBox('empty','服务没在跑，没有设备连接','现在是关着的——空着是好事。要连就去「配对」子页打开开关（有确认弹窗）。','');
    if(tag){tag.textContent='0 台（服务关着）';tag.className='badge mute'}
    return;
  }
  const st=r.state||{};
  if(tag){tag.textContent='在跑 · pid '+(st.pid||'?');tag.className='badge ok'}
  box.innerHTML='<div class="setrow"><div><b>服务在跑</b><p>监听 '+esc(rmUrl(r))+' · 开于 '+esc(String(st.startedAt||'').slice(5,16).replace('T',' ')||'读不到')+'</p></div><span class="badge ok">在跑</span></div>'
    +'<div class="setrow"><div><b>已配对会话</b><p>助手 remote status 里没有会话清单这一格——连了几台这里不编；手机连上后做的每个动作都落操作记录，「审计」子页可查。</p></div><span class="risk mute">不编</span></div>'
    +'<div class="trunc">3 秒轮询助手核对 · 口径来自 steward remote status --json（docs/design/remote-IPC-契约.md）</div>';
  paintHomeGrid();
}
/* 状态轮询：远程页开着时每 3 秒核对一次，服务被停（连错 5 次）开关不装作还开着 */
setInterval(()=>{
  if(document.hidden)return;
  const pg=document.getElementById('p-remote');
  if(pg&&pg.classList.contains('on')&&window.steward&&window.steward.invoke&&!rmBusy)remoteInit();
},3000);
async function toggleRemote(sw){
  if(!sw||sw.dataset.busy)return;
  const on=!sw.classList.contains('on');
  const run=async()=>{
    sw.dataset.busy='1';
    try{
      const r=await window.steward.invoke(on?'remote:start':'remote:stop');
      // 结论只来自实测核对：start/stop 都回 §1.2 的状态 JSON，成没成以 running 是否到位为准
      if(r&&r.running===on){sw.classList.toggle('on',on);toast(ico('check'),on?'助手把局域网服务起好了，手机按上面的地址连':'已关掉，所有手机立刻断开');}
      else toast(ico('warn'),'没办成：'+String((r&&r.reason)||'没有查到').slice(0,80));
    }catch(e){toast(ico('warn'),'没办成：'+String(e&&e.message||e).slice(0,60))}
    finally{delete sw.dataset.busy;remoteInit()}
  };
  if(on){
    askConfirm('开放局域网连接？','只会在这台电脑所在的局域网里开一个小服务，手机必须拿到屏幕上的 6 位配对码才能进；连错 5 次自动停服。关掉开关立刻断开。','打开',false,run);
  }else run();
}
/* 主按钮「生成配对码」：服务开着=直接到配对页亮码；没开=走开关同一条确认流（零新 IPC） */
function remotePairMain(){
  if(RM_LAST!==true){
    const sw=document.getElementById('rmSw');
    if(sw&&!sw.classList.contains('on')){toggleRemote(sw);return;}
  }
  go('remote','pair');
  if(remoteInit)remoteInit();
}
document.getElementById('rmFix')&&(document.getElementById('rmFix').onclick=async()=>{
  // 换码不是无感动作：服务没在跑时不许顺手把服务开起来（开服必须走开关那道确认）；
  // 在跑时换码会断开所有手机，也要先说清再动手。
  let st=null;
  try{st=await window.steward.invoke('remote:state')}catch(e){toast(ico('warn'),'主进程答不上来，没换码');return}
  if(!st||!st.running){toast(ico('info'),'服务现在是关的，没有配对码可换。要开服务请用上面的开关（有确认）。');return}
  askConfirm('换配对码？','会先把局域网服务关掉再重新开：所有已连上的手机立刻断开，要用屏幕上显示的新码重新连。','换码',false,async()=>{
    try{
      await window.steward.invoke('remote:stop');await window.steward.invoke('remote:start');
      remoteInit();toast(ico('key'),'配对码已换新，手机上要重新连一次');
    }catch(e){toast(ico('warn'),'没换成：'+String(e&&e.message||e).slice(0,80));remoteInit()}
  });
});

/* ============================================================
 * 桌面与窗口（助手 windows：只读一趟，只看不动）
 * 判定全部在助手算好（Finding 的 status/value/fix），界面只复述；
 * 读不到的写「读不到」并带助手的原因（缺屏幕录制权限就是这么报的）。
 * ============================================================ */
var winSt={data:null,loaded:false,busy:false};
async function loadWindows(){
  if(!window.steward||!window.steward.invoke)return;
  if(winSt.busy)return;
  winSt.busy=true;
  const btn=document.getElementById('winRescan');
  if(btn){btn.disabled=true;btn.textContent='正在读…'}
  try{
    const r=await window.steward.invoke('core:windows');
    if(!r||!r.ok){
      document.getElementById('winList').innerHTML=rowHtml(ico('warn'),'读不到窗口盘点',readFailLine(r&&r.error),'');
      ['winOff','winGhost','winDisp'].forEach(id=>{const el=document.getElementById(id);if(el){el.textContent='读不到';el.style.color='var(--faint)'}});
      document.getElementById('winTag').className='badge alarm';
      document.getElementById('winTag').textContent='没有查到';
      return;
    }
    winSt.data=r.data;winSt.loaded=true;paintWindows();
  }catch(e){
    document.getElementById('winList').innerHTML=rowHtml(ico('warn'),'读不到窗口盘点',readFailLine(e&&e.message),'');
  }finally{
    winSt.busy=false;
    if(btn){btn.disabled=false;btn.innerHTML=ico('refresh')+' 重读一遍'}
  }
}
function paintWindows(){
  const d=winSt.data;if(!d)return;
  const OFF=CK_ST;
  const setTile=(id,idn,v,warn)=>{
    const el=document.getElementById(id),n=document.getElementById(idn);
    if(!el)return;
    el.textContent=String(v);el.style.color=warn?'var(--warn)':'var(--ink)';
    if(n)n.textContent=warn?'这几扇在上面列了名字':'这一趟没有';
  };
  const dispKnown=(d.displays||[]).length;
  setTile('winOff','winOffN',d.offscreen==null?'读不到':d.offscreen,d.offscreen>0);
  setTile('winGhost','winGhostN',d.ghost==null?'读不到':d.ghost,d.ghost>0);
  const dv=document.getElementById('winDisp');
  if(dv){
    if(d.displayKnown){dv.textContent=dispKnown+' 块';dv.style.color='var(--ink)'}
    else{dv.textContent='读不到';dv.style.color='var(--faint)'}
  }
  document.getElementById('winDispN').textContent=d.displayKnown
    ?(d.displays||[]).map(x=>x.name).join('；')||'没拿到屏的名字'
    :'显示器清单这一路没读到（无头跑或远程会话会这样）';

  const tag=document.getElementById('winTag');
  tag.className='badge '+(d.worst==='warn'?'warn':d.worst==='unread'?'mute':'ok');
  tag.textContent=d.worst==='unread'?'有没判出来的':(d.worst==='warn'?'有要处理的':'都正常');
  document.getElementById('winList').innerHTML=(d.items||[]).map(x=>{
    const [bg,fg,ic]=OFF[x.status]||OFF.unread;
    const label=x.status==='ok'?'正常':x.status==='warn'?'要处理':x.status==='unread'?'读不到':(x.status||'未知');
    return '<div class="res"><div class="st" style="background:'+bg+';color:'+fg+'">'+ic+'</div>'
      +'<div><b><span class="risk '+(x.status==='ok'?'safe':x.status==='warn'?'ask':x.status==='unread'?'mute':'danger')+'">'+label+'</span>'+esc(x.title||x.key)+'</b>'
      +'<p>'+esc(x.value||'')+'</p>'
      +(x.fix?'<div class="what">怎么说：'+esc(x.fix)+'</div>':'')
      +'<div class="what">出处：'+esc(x.source||'—')+'</div></div></div>';
  }).join('')||rowHtml('—','这一趟没有条目','没拿到判据。','');

  const appsRows=d.apps||[];
  document.getElementById('winAppTag').textContent=appsRows.length?('窗最多的在前 · 共 '+appsRows.length+' 家'):'这一趟没读到分组';
  /* 截断必须留数：不再静默 slice(0,10) */
  document.getElementById('winApps').innerHTML=appsRows.map(a=>{
    const tail=(a.offscreen>0||a.ghost>0)?('，屏外 '+a.offscreen+' 扇 / 画不出 '+a.ghost+' 扇'):'';
    return rowHtml(ico('window'),esc(a.owner)+' <span class="badge mute">'+a.windows+' 扇</span>',
      '进程 '+a.pids.join(', ')+tail,'','');
  }).join('')||'<p class="desc">这一趟没读到按家分组（窗口清单没读到时分组也起不来）。</p>'
    +(appsRows.length>12?('<div class="trunc">共 '+appsRows.length+' 家，全量渲染如上（按窗数排）· 出处 <span class="mono">CGWindowListCopyWindowInfo</span></div>'):'');

  const bad=(d.windows||[]).filter(w=>w.offscreen||w.ghost);
  document.getElementById('winBad').innerHTML=bad.map(w=>{
    const why=w.offscreen?'在屏外':'画不出东西';
    // P1#6：断头路补「下一步去哪」——苹果没给程序化移窗的公开手段，管家不假装能移，
    // 给的是可执行的下一步：把窗拖回主屏 / 检查是不是副屏拔掉后遗留。
    const next=w.offscreen?'下一步：把这扇窗拖回主屏即可（拖一次就记住了）；如果它是副屏拔掉后遗落的，到「显示器」子页看屏的清单。'
      :'下一步：这扇窗画不出东西多半是应用自己卡了，先切过去让它前台化一次；还不出就重启那个应用。';
    return rowInsp(rowHtml(ico('warn'),esc(w.owner)+' <span class="badge warn">'+why+'</span>',
      esc(w.title||'(没标题)')+' · 位置 '+w.bounds.x+','+w.bounds.y+' · 大小 '+w.bounds.w+'×'+w.bounds.h
      +(w.titleRedacted?' · 标题里的凭证已在读取层换掉':'')+'<br>'+next,'',''),
      {icon:ico('warn'),title:w.owner||'(没名字)',badge:why,tone:'warn',rows:[
        {k:'判定',v:why},
        {k:'窗口标题',v:esc(w.title||'(没标题)')+(w.titleRedacted?'（凭证已换掉）':''),wide:1},
        {k:'位置',v:w.bounds.x+', '+w.bounds.y},
        {k:'大小',v:w.bounds.w+' × '+w.bounds.h},
        {k:'下一步',v:esc(next),wide:1}
      ]});
  }).join('')||'<p class="desc">这一趟没有窗被判出毛病（屏外 / 全透明都是 0）。</p>'
    +(bad.length?('<div class="trunc">共 '+bad.length+' 扇有毛病，全量渲染如上 · 程序化移窗苹果没给公开手段，管家只给下一步不假装能移</div>'):'');

  const dl=document.getElementById('winDispList');
  if(dl){
    if(d.displayKnown&&(d.displays||[]).length){
      dl.innerHTML=(d.displays||[]).map(x=>'<div class="setrow"><div><b>'+esc(x.name||'(没名字)')+'</b><p>'+
        esc((x.main?'主屏 · ':'')+((x.bounds&&x.bounds.w&&x.bounds.h)?(x.bounds.w+' × '+x.bounds.h):'尺寸这一路没拿到字段，这里不猜'))+'</p></div>'+
        '<span class="risk '+(x.main?'safe':'mute')+'">'+(x.main?'主屏':'显示器')+'</span></div>').join('')
        +'<div class="hint">出处 <span class="mono">CGDisplay bounds</span>。屏外窗多半是副屏拔掉后遗落的——把窗拖回主屏即可。</div>';
    }else{
      dl.innerHTML=errBox('nodata','显示器清单读不到','助手没读到显示器列表（无头跑或远程会话会这样）'+(d.displayErr?('：'+esc(d.displayErr)):''),'');
    }
  }
  document.getElementById('winLine').textContent=''+(d.line||'（这次没给结论，再读一次就有）')+' '+(d.scope||'');
  markFresh();
  paintHomeGrid();
}
document.getElementById('winRescan')&&(document.getElementById('winRescan').onclick=()=>loadWindows());

/* ---------- 深链兜底：页面在状态对象声明前就切过去了，这里补一次加载 ---------- */
(function(){
  let cur=(location.hash||'').slice(1);
  const mG=cur.match(/^g\/([\w-]+)\/([\w-]+)$/);
  if(mG){cur=null;goG(mG[1],mG[2]);}
  const cur2=(location.hash||'').slice(1);
  try{
    if(cur2&&!GROUPS.some(g=>g.id===cur2)){
      const home=PAGE_HOME[cur2];
      if(home)goG(home[0],home[1]);
      if(cur2==='procs'&&!prc.loaded)loadProcs();
      else if(cur2==='net'&&!netSt.loaded)loadNet();
      else if(cur2==='hw'&&!hwSt.loaded)loadHw();
      else if(cur2==='clean'&&!disk.loaded)loadDisk(false);
      else if(cur2==='storage'&&!stg.loaded)loadStorage();
      else if(cur2==='guard'&&!sec.loaded)loadSecurity(false);
      else if(cur2==='ext'&&!ext.loaded)loadExt();
      else if(cur2==='move'&&!mv.loaded)loadMove();
      else if(cur2==='windows'&&!winSt.loaded)loadWindows();
      else if(cur2==='remote')remoteInit();
      else if(cur2==='settings')agentInit();
    }
  }catch(_){}
})();

/* ============================================================
 * 360 式管家首页（2026-12-05）：大圆钮「一键体检」+ 状态环 +
 * 功能宫格（每格一行真实数据摘要，读不到如实写）+ 底部工具 dock。
 * 结论与数字只来自实测；不新增 IPC，dock 徽标沿用已有 badges:update 通道。
 * ============================================================ */
var RM_LAST=null; /* 远程服务上一轮核对（底栏轮询缓存，宫格摘要复用） */
function updateHero(ck){
  const line=document.getElementById('bhLine'),sub=document.getElementById('bhSub'),ring=document.getElementById('bhRing');
  if(!line||!ring)return;
  if(!ck||!ck.ok){
    ring.className='bh-ring mute';
    line.textContent='体检没读到';
    sub.textContent=String((ck&&ck.error)||'没有查到').slice(0,60)+'——读不到不等于没问题，可以再试一次。';
    return;
  }
  const items=(ck.data&&ck.data.items)||[];
  const bad=items.filter(i=>i.status==='warn'||i.status==='alarm');
  const unread=items.filter(i=>i.status==='unread').length;
  if(bad.length){
    ring.className='bh-ring warn';
    line.textContent='发现 '+bad.length+' 件要处理的事';
    sub.textContent=bad.slice(0,2).map(i=>i.title).join('、')+(bad.length>2?' 等':'')+'。点大圆钮重新体检，或在下面待办里勾选处理。';
  }else{
    ring.className='bh-ring ok';
    line.textContent='这台电脑状态不错';
    sub.textContent='能判的 '+items.filter(i=>i.status==='ok').length+' 项都正常'+(unread?('，另有 '+unread+' 项没读到'):'')+'。';
  }
}
function dockBoost(){
  confirmAct('内存加速','释放残留程序占用的内存，立刻松快。不动您正在用的软件。','boost','开始加速');
}
/* 宫格摘要：只复述各页状态对象已有的实测；没读过就写「还没读过」，绝不印 0 */
function paintHomeGrid(){
  const set=(id,t)=>{const el=document.getElementById(id);if(el)el.textContent=t};
  const cd=checkCache.data&&checkCache.data.ok?checkCache.data.data:null;
  if(cd){const items=cd.items||[];
    const bad=items.filter(i=>i.status==='warn'||i.status==='alarm').length;
    set('fgCheckup',bad?(bad+' 件要处理'):'都正常');}
  set('fgClean',(disk.loaded&&disk.data&&disk.data.hasScan)?('可清理约 '+gbText(disk.data.reclaimBytes)+' GB'):'还没扫过');
  set('fgApps',(apps.loaded&&apps.data)?('已装 '+((apps.data.apps)||[]).length+' 个'):'还没扫过');
  set('fgNet',(netSt.loaded&&netSt.data&&netSt.data.conns)?(((netSt.data.conns.rows)||[]).length+' 条连接'):'还没读过');
  if(sec.loaded&&sec.data){
    const w=(sec.data.items||[]).filter(i=>i.status==='warn'||i.status==='alarm').length;
    set('fgGuard',w?('发现 '+w+' 处要看一眼'):'五道防线都正常');
  }else set('fgGuard','还没盘过');
  if(winSt.loaded&&winSt.data){
    const off=winSt.data.offscreen;
    set('fgWin',off==null?'读不到':(off>0?(off+' 扇屏外窗'):'窗口都正常'));
  }else set('fgWin','还没读过');
  set('fgRemote',RM_LAST===true?'手机可以连':RM_LAST===false?'没开':'还没读');
  if(mv.loaded&&mv.data){
    const n=(mv.data.candidates||[]).filter(x=>x.movable==='可以'&&x.measured).length;
    set('fgMove',n?('可搬 '+n+' 项'):'没有可搬的大头');
  }else set('fgMove','还没盘过');
  paintTbStatus(); /* 页头摘要与宫格摘要同源同步 */
}
/* 大圆钮 / 一键加速 / dock 的接线（动作全部走既有确认流与真实 IPC） */
(function(){
  const s=document.getElementById('bhScan');
  if(s)s.addEventListener('click',()=>runCheck());
  const b=document.getElementById('bhBoost');
  if(b)b.addEventListener('click',dockBoost);
  const d=document.getElementById('dockBoost');
  if(d)d.addEventListener('click',dockBoost);
})();

/* ---------- 底栏：只写真读数（连了几台手机 / 几件要看一眼） ---------- */
/* ===== 管家状态条（原生壳 §4）：结论只来自实测体检；条数与 Dock 徽标、窗口标题同步。
 *  · 有事=金点+一句话+「去处理」（跳第一个待处理项的模块子页，同一条动线）
 *  · 没事=绿点+「都看着呢 · 上次体检 …」
 *  · 读不到=灰空心点+原因+「重试」，绝不印 0、绝不折算正常 */
function syncBadge(n){
  try{if(window.steward&&window.steward.invoke){
    const r=window.steward.invoke('badges:update',{count:n});
    if(r&&r.catch)r.catch(()=>{});
  }}catch(_){}
}
function updateStrip(ck){
  const dot=document.getElementById('stripDot'),txt=document.getElementById('stripText'),go=document.getElementById('stripGo');
  updateHero(ck); /* 首页大圆钮与状态环吃同一份助手体检结果 */
  paintHomeGrid();
  if(!dot||!txt)return;
  if(!ck||!ck.ok){
    dot.className='dot mute';
    txt.textContent='体检没读到（'+String((ck&&ck.error)||'没有查到').slice(0,60)+'）——读不到不是没问题';
    if(go){go.style.display='';go.textContent='重试';go.onclick=()=>{if(typeof runCheck==='function')runCheck()}}
    syncBadge(0);
    return;
  }
  const d=ck.data||{},items=d.items||[];
  const bad=items.filter(i=>i.status==='warn'||i.status==='alarm');
  const at=String(d.generatedAt||'').slice(5,16).replace('T',' ');
  if(bad.length){
    dot.className='dot warn';
    txt.textContent=bad.length+' 件事要你处理：'+bad.slice(0,2).map(i=>i.title).join('、')+(bad.length>2?' 等':'');
    if(go){
      go.style.display='';go.textContent='去处理';
      const first=bad[0];
      const r=(first.group&&CK_ROUTE[first.group])||{g:'checkup',t:'result'};
      go.onclick=()=>goG(r.g,r.t);
    }
  }else{
    dot.className='dot ok';
    txt.textContent='都看着呢'+(at?(' · 上次体检 '+at):'');
    if(go)go.style.display='none';
  }
  syncBadge(bad.length);
}
async function paintStatusBar(){
  if(!window.steward||!window.steward.invoke)return;
  const dev=document.getElementById('sbDevice'),todo=document.getElementById('sbTodo');
  try{
    const r=await window.steward.invoke('remote:state');
    RM_LAST=!!(r&&r.running);
    if(dev){
      if(r&&r.running){dev.innerHTML='<span class="mini-dot" style="background:var(--ok)"></span>远程助手开着（连错 5 次码会自动停）';}
      else{dev.innerHTML='<span class="mini-dot" style="background:var(--faint)"></span>远程没开';}
    }
  }catch(_){}
  try{
    const c=await getCheck(false);
    if(todo){
      if(c&&c.ok){
        const items=(c.data&&c.data.items)||[];
        const n=items.filter(i=>i.status==='warn'||i.status==='alarm').length;
        todo.innerHTML='<span class="mini-dot" style="background:var(--'+(n?'warn':'ok')+')"></span>'+n+' 件待办';
        /* 记录池：每轮体检核对的真实「要处理」计数进点列（供今日瓦片 sparkline） */
        SAMP.ck.push({t:Date.now(),v:n});if(SAMP.ck.length>SAMP.MAX)SAMP.ck.shift();
        paintHomeSparks();
      }else{todo.innerHTML='<span class="mini-dot" style="background:var(--faint)"></span>体检读不到'}
    }
    updateStrip(c);
  }catch(_){}
}
paintStatusBar();setInterval(paintStatusBar,60000);

/* ============================================================
 * UX 基座 v1.1：检查器（点行看全量出处）· 行内搜索 · ⌘R 重读 ·
 * 弹窗焦点安全（默认焦点在「先不动」）。
 * ============================================================ */
function inspAttr(o){return esc(JSON.stringify(o))}  /* 挂到行 data-insp 属性上 */
function qMatch(q,fields){/* 行内搜索：空词全过，大小写不敏感 */
  const s=String(q||'').trim().toLowerCase();
  if(!s)return true;
  return fields.some(f=>String(f==null?'':f).toLowerCase().includes(s));
}
function rowInsp(html,obj){/* 给 rowHtml 生成的行补挂检查器数据（兼容带 style 的行） */
  return html.replace('<div class="approw"','<div class="approw" data-insp="'+inspAttr(obj)+'"');
}
/* 弹窗打开：焦点落在「先不动」上——危险动作三步的第二步，回车不会误执行 */
function openModalFx(){
  const ov=document.getElementById('modalOv');
  ov.style.display='flex';
  const c=document.getElementById('mCancel');
  if(c)c.focus();
}

/* --- 检查器 --- */
let __inspRow=null;
function openInspector(d){
  const ins=document.getElementById('inspector');
  if(!ins)return;
  document.getElementById('inspIc').innerHTML=d.icon||ico('box');
  document.getElementById('inspTitle').textContent=d.title||'';
  const bd=document.getElementById('inspBadge');
  bd.textContent=d.badge||'';
  bd.className='insp-badge '+(d.tone||'mute');
  bd.style.display=d.badge?'inline-block':'none';
  document.getElementById('inspBody').innerHTML=(d.rows||[]).map(r=>{
    /* 宽行（路径/出处/命令）带复制钮：复制的是去标签后的纯文本，点了就 toast 回执 */
    const plain=String(r.v==null?'':r.v).replace(/<br\s*\/?>/gi,'\n').replace(/<[^>]+>/g,'').trim();
    const cp=(r.wide&&plain&&plain!=='—')?'<span class="icopy" data-cp="'+esc(plain)+'" title="复制">'+ico('copy')+'</span>':'';
    const body=cp?'<div class="cpwrap"><span class="cpt">'+(r.v||'—')+'</span>'+cp+'</div>':(r.v||'—');
    return '<div class="insp-kv'+(r.wide?' wide':'')+'"><span class="ik">'+r.k+'</span><span class="iv">'+body+'</span></div>';
  }).join('')+(d.note?'<div class="insp-note">'+d.note+'</div>':'');
  const acts=document.getElementById('inspActs');
  const list=(d.actions||[]).filter(a=>a&&INSPECTOR_ACTS[a.act]);
  acts.style.display=list.length?'flex':'none';
  acts.innerHTML=list.map((a,i)=>'<button class="btn '+(a.cls||'btn-ghost')+'" data-iact="'+i+'">'+esc(a.label)+'</button>').join('');
  acts.querySelectorAll('[data-iact]').forEach(b=>b.onclick=()=>{
    const a=list[+b.dataset.iact];
    try{INSPECTOR_ACTS[a.act](a.arg||{})}catch(e){toast(ico('warn'),'这个动作没接上：'+String(e&&e.message||e).slice(0,60))}
  });
  ins.classList.add('open');
  document.getElementById('inspOv').classList.add('on');
  ins.setAttribute('aria-hidden','false');
}
function hideInspector(){
  const ins=document.getElementById('inspector');
  if(!ins)return;
  ins.classList.remove('open');
  document.getElementById('inspOv').classList.remove('on');
  ins.setAttribute('aria-hidden','true');
  if(__inspRow){__inspRow.classList.remove('selrow');__inspRow=null}
}
/* 点行开检查器：行内的按钮/开关/复选框/筛选器不触发 */
document.addEventListener('click',e=>{
  if(e.target.closest('button,input,.sw2,.ck,.ops,.more,.grip,.drive,.fchipbtn,.durchip,.ctx,.modal,.inspector,.toasts,.tile,.nitem,.scene,.cmd,a'))return;
  const row=e.target.closest('[data-insp]');
  if(!row)return;
  let d;try{d=JSON.parse(row.dataset.insp)}catch(_){return}
  if(__inspRow)__inspRow.classList.remove('selrow');
  __inspRow=row;row.classList.add('selrow');
  openInspector(d);
});

/* --- 检查器动作注册表：act 字符串 → 真函数（复用各页已有确认流） --- */
const INSPECTOR_ACTS={
  'apps.residue':(a)=>{
    const inp=document.getElementById('resBundle');
    if(inp)inp.value=a.bundleId||'';
    hideInspector();go('apps');
    setTimeout(queryResidue,60);
  },
  'apps.uninstall':(a)=>{
    hideInspector();
    askConfirm('卸载「'+a.name+'」？',
      '只把这一个 .app 移进废纸篓（管家不会自动清空废纸篓，后悔随时拖回来）。它的残留文件（偏好设置、缓存）之后可用「应用残留」单独查。',
      '移到废纸篓',true,async()=>{
        try{
          const r=await window.steward.invoke('core:appsUninstall',[a.path]);
          if(r&&r.ok){toast(ico('check'),'已移到废纸篓（核对验成）· 已记入操作记录');loadApps();}
          else toast(ico('warn'),'没动成：'+((r&&r.error)||'没办成'));
        }catch(e){toast(ico('warn'),'没动成：'+String(e&&e.message||e))}
      });
  },
  'procs.kill':(a)=>{hideInspector();killProc(a.pid,a.name,'grace');},
  'procs.killforce':(a)=>{hideInspector();killProc(a.pid,a.name,'force');},
  'procs.reclaim':(a)=>{hideInspector();killProc(a.pid,a.name,'reclaim');},
  'ext.open':(a)=>{hideInspector();(async()=>{try{
      const r=await window.steward.invoke('shell:open',a.url);
      toast(r&&r.ok?ico('puzzle'):ico('warn'),r&&r.ok?('已打开 '+a.url):('没打开：'+((r&&r.error)||'主进程拒绝')));
    }catch(e){toast(ico('warn'),'没打开：'+String(e&&e.message||e).slice(0,80))}})();},
  'checkup.goto':(a)=>{hideInspector();go('checkup','fix','fix'+a.i);},
  'boot.goto':(a)=>{hideInspector();goG('procs','agents','boot-'+String(a.label||''));},
  'clean.goto':(a)=>{hideInspector();if(a&&Array.isArray(a.keys)&&a.keys.length){cleanPickGo(a.keys);}else{go('storage','map');}},
  'store.install':(a)=>{hideInspector();storeInstall(a.name,a.kind);},
  'store.uninstall':(a)=>{hideInspector();storeUninstall(a.name,a.kind);},
  'store.upgrade':(a)=>{hideInspector();storeUpgrade(a.name,a.kind);},
  'clean.preview':(a)=>{
    const paths=(a.paths||[]).map(p=>'<div style="font-size:12px;margin:2px 0">'+esc(p)+'</div>').join('');
    preview(a.title+' · 实际位置',paths||'（没拿到路径）');
  }
};

/* --- ⌘R：重读当前组（不是刷新整窗） --- */
const RESCAN={
  today:()=>{hydrateHome();hydrateReal();loadHomeLedger();},
  run:()=>{if(S.tab.run==='ledger')loadKeepLog();else{hydrateStats();}},
  procs:()=>{const t=S.tab.procs;if(t==='agents'||t==='resident'){bootDone=false;hydrateBoot();}else loadProcs(true);},
  storage:()=>{const t=S.tab.storage;
    if(t==='map')loadDisk(false);
    else if(t==='wechat'){if(!disk.loaded)loadDisk(false);else renderWechat(disk.data);}
    else if(t==='move')loadMove();
    else loadStorage(true);},
  apps:()=>{const t=S.tab.apps;if(t==='store'){if(store.status)storeRefresh();}else if(t==='ext')loadExt();else loadApps();},
  net:()=>loadNet(),
  checkup:()=>runCheck(),
  desktop:()=>{const t=S.tab.desktop;if(t==='menubar')menuScan(false);else loadWindows();},
  hw:()=>loadHw(),
  guard:()=>loadSecurity(false),
  remote:()=>{if(S.tab.remote==='audit')loadRmAudit();else remoteInit();},
  settings:()=>agentInit()
};
function rescanCurrent(){
  const f=RESCAN[S.group]||RESCAN.today;
  if(f){f();toast(ico('refresh'),'正在重读这一组（数字以助手下一趟核对结果为准）…');}
}

/* ============================================================
 * M2 组件层：统一错误态 / 新鲜度 / 操作记录前置条 / 长任务任务条 /
 * 长辈档弹窗 / 微信专项 / 远程审计与设备卡 / unitVal 数值排序。
 * 铁律不变：结论只来自实测 JSON；读不到写读不到，不印 0。
 * ============================================================ */
/* 三口径统一错误态：nodata 读不到（缺什么+去哪补）/ blocked 被掐（单路塌不带走整趟）/ empty 空（不印 0） */
function errBox(kind,title,text,actHtml){
  const ic={nodata:ico('eyeoff'),blocked:ico('warn'),empty:ico('sun')}[kind]||ico('eyeoff');
  return '<div class="err '+kind+'"><div class="eic">'+ic+'</div><div><b>'+title+'</b><p>'+text+'</p></div>'+(actHtml||'')+'</div>';
}
/* 带单位数值排序键：「1.4 GB」>「412 MB」，解析成数值再比；解析不了原样返回 */
function unitVal(v){
  if(typeof v==='number')return v;
  const m=String(v).match(/^([\d.,]+)\s*(B|KB|MB|GB|TB)$/i);
  if(!m)return v;
  const u={b:1,kb:1024,mb:1024*1024,gb:1024**3,tb:1024**4}[m[2].toLowerCase()];
  return parseFloat(m[1].replace(/,/g,''))*u;
}
/* 新鲜度：任何一路助手核对成功就 markFresh；底栏走秒标注，>30 分钟转琥珀 */
const FRESH={at:0};
function markFresh(){FRESH.at=Date.now();tickFresh();}
function tickFresh(){
  const el=document.getElementById('freshChip');
  if(!el)return;
  if(!FRESH.at){el.style.display='none';return}
  el.style.display='';
  const t=Math.round((Date.now()-FRESH.at)/1000);
  el.dataset.t=t;
  el.textContent=t<60?t+' 秒前实测':t<3600?Math.round(t/60)+' 分钟前实测':Math.round(t/3600)+' 小时前实测';
  el.className='fresh'+(t>1800?' stale':'');
}
setInterval(()=>{if(!document.hidden)tickFresh()},1000);
/* 操作记录前置条：今日 / 远程·审计 / 运行·操作记录三处共用同一份助手 actions */
let ledgerBusy=false,ledgerCache=null,ledgerAt=0;
async function getActions(force){
  if(!force&&ledgerCache&&Date.now()-ledgerAt<15000)return ledgerCache;
  if(ledgerBusy)return ledgerCache;
  ledgerBusy=true;
  try{
    const r=await window.steward.invoke('core:actions');
    if(r&&r.ok){ledgerCache=r;ledgerAt=Date.now();markFresh();}
    return ledgerCache;
  }catch(e){return {ok:false,error:String((e&&e.message)||e)}}
  finally{ledgerBusy=false}
}
function renderLedger(recs,box,tag,limit){
  if(!box)return;
  if(tag)tag.textContent=recs.length?('共 '+recs.length+' 笔'):'还没有记录';
  if(!recs.length){
    box.innerHTML='<div class="hint">这台机器上管家还没动过系统项——空着是好事。</div>';
    return;
  }
  box.innerHTML='<div class="ledger">'+recs.slice(0,limit||5).map(x=>{
    const when=String(x.at||x.ts||'').slice(5,16).replace('T',' ');
    return '<div class="lrow"><span class="lt">'+esc(when||'—')+'</span>'+
      '<span class="lw">'+esc(x.capability||'动作')+' · '+esc((x.intent||'').slice(0,110))+'</span>'+
      '<span class="lsrc">'+esc(x.capability||'')+'</span>'+
      '<span class="lundo">'+(x.verified===false?ico('warn')+' 没验成':ico('undo')+' 操作记录可查')+'</span></div>';
  }).join('')+'</div>';
}
async function loadHomeLedger(){
  if(!window.steward||!window.steward.invoke)return;
  const r=await getActions(false);
  const recs=((r&&r.ok&&r.data&&r.data.records)||[]).slice().reverse();
  renderLedger(recs,document.getElementById('homeLedger'),document.getElementById('homeLedgerTag'),5);
}
async function loadRmAudit(){
  if(!window.steward||!window.steward.invoke)return;
  const r=await getActions(false);
  const recs=((r&&r.ok&&r.data&&r.data.records)||[]).slice().reverse();
  renderLedger(recs,document.getElementById('rmAudit'),document.getElementById('rmAuditTag'),12);
  const box=document.getElementById('rmAudit');
  if(box&&recs.length)box.innerHTML+='<div class="hint" style="margin-top:8px">远程动作与本地动作混编在同一条助手操作记录里；远程来源的标注以助手记录字段为准，助手没标远程来源的这里不替它标。</div>';
}
/* 长任务任务条：进度条走不实际状态动画（助手不给逐条进度，界面绝不编造百分比）+
 * 已用时走秒 + 心跳文案 + 取消（真杀那一类助手子进程，取消＝没动任何数据不记入操作记录） */
const HB_POOL=['还在数，助手在跑…','在按安全清单逐条核对…','快了，正在核对验证…','还在跑，没卡住…'];
let task=null;
function runLongTask(kind,name,fn,hb){
  if(task)return Promise.reject(new Error('已有一个长任务在跑'));
  const bar=document.getElementById('taskbar');
  document.getElementById('tbName2').textContent=name;
  document.getElementById('tbHb').textContent=(hb&&hb[0]||HB_POOL[0]);
  document.getElementById('tbTime').textContent='已用时 0s';
  bar.classList.add('on');
  task={kind,t0:Date.now(),hi:0,hb:hb&&hb.length?hb:HB_POOL};
  task.iv=setInterval(()=>{
    const el=(Date.now()-task.t0)/1000;
    document.getElementById('tbTime').textContent='已用时 '+el.toFixed(0)+'s';
    const hi=Math.min(Math.floor(el/3),task.hb.length-1);
    if(hi!==task.hi){task.hi=hi;document.getElementById('tbHb').textContent=task.hb[hi];}
  },250);
  const finish=(msg,ic)=>{
    clearInterval(task.iv);bar.classList.remove('on');task=null;
    if(msg)toast(ic||ico('check'),msg);
    markFresh();
  };
  document.getElementById('tbCancel').onclick=async()=>{
    try{await window.steward.invoke('core:cancel',kind)}catch(_){/* 杀不掉也让 promise 自己收场 */}
    finish('已取消——没动任何数据，操作记录不会记未发生的动作',ico('ban'));
  };
  return Promise.resolve().then(fn).then(r=>{
    finish(null);return r;
  }).catch(e=>{
    if(task)finish('任务中断：'+String((e&&e.message)||e).slice(0,90),ico('warn'));
    throw e;
  });
}
/* 长辈档确认弹窗：17px 一句话 + 大按钮 + 术语折叠；「先不动」次按钮保留可发现 */
function confirmElder(title,line,fateHtml,okText,detail,onOk){
  const box=document.getElementById('modalBox');
  box.classList.add('elder');
  document.getElementById('mIc').innerHTML=ico('clean');
  document.getElementById('mIc').style.background='var(--ok-soft)';
  document.getElementById('mStep').style.display='none';
  document.getElementById('mTitle').textContent=title;
  document.getElementById('mBody').textContent='';
  document.getElementById('mBody').style.display='none';
  const lineEl=document.getElementById('mLine');
  lineEl.innerHTML=line;lineEl.style.display='block';
  document.getElementById('mList').style.display='none';
  document.getElementById('mCkLine').style.display='none';
  document.getElementById('mFate').innerHTML=fateHtml;
  const det=document.getElementById('mDetail');
  if(detail){det.style.display='block';document.getElementById('mDetailText').innerHTML=detail;}
  else det.style.display='none';
  const ok=document.getElementById('mOk');
  ok.textContent=okText;ok.className='btn btn-xi btn-lg';
  ok.onclick=()=>{box.classList.remove('elder');closeModal();if(onOk)onOk();};
  openModalFx();
}
/* 微信/QQ 专项：只从助手清理清单里按路径归出相关条目，清理清单里没有就明说没有，绝不编数 */
function wechatHits(d){
  const RE=/wechat|weixin|微信|\/QQ\/|tencent.*QQ|com\.tencent\.xinWeChat/i;
  return (d.entries||[]).filter(e=>RE.test(String(e.name||''))||((e.paths||[]).some(p=>RE.test(String(p)))));
}
/* 首页「微信 / QQ 清理」场景卡：清单量到了才出现（没量到不占版面、不印 0），点开直达专项子页 */
function syncHomeWechat(d){
  const card=document.getElementById('sceneWechat');
  if(!card)return;
  const hits=(d&&d.hasScan)?wechatHits(d):[];
  if(!hits.length){card.style.display='none';return}
  const bytes=hits.reduce((s,e)=>s+(e.measured?e.bytes:0),0);
  card.style.display='';
  const n=document.getElementById('sceneWechatN');
  if(n)n.textContent='清单量到 '+hits.length+' 条微信/QQ 条目'+(bytes>0?(' · 共 '+humanSize(bytes)):('（部分读不到体积）'))+'，点开专项逐条看。';
}
function renderWechat(d){
  const box=document.getElementById('wxList');if(!box)return;
  if(!d){return}
  syncHomeWechat(d);
  const hits=wechatHits(d);
  const tag=document.getElementById('wxTag');
  if(tag){
    tag.textContent=d.hasScan?(hits.length?(hits.length+' 条相关清理清单'):'清理清单里没有微信/QQ 相关条目'):'还没扫过清理清单';
    tag.className='badge '+(d.hasScan?(hits.length?'ok':'mute'):'warn');
  }
  if(!d.hasScan){
    box.innerHTML=errBox('nodata','清理清单还没扫','先到「空间地图」按一次「重新扫描」，助手量完这里才有数——没量过就报数是假的。','<button class="btn btn-gan btn-sm" onclick="go(\'storage\',\'map\')">去空间地图</button>');
    return;
  }
  if(!hits.length){
    box.innerHTML=errBox('empty','清理清单里没有微信 / QQ 相关条目','这一趟的清理清单里没有落在微信/QQ 目录下的条目——空着是好事，不印 0。','');
    return;
  }
  const trashKeys=hits.filter(e=>e.reclaim==='trash'&&e.measured&&e.bytes>0).map(e=>e.key);
  box.innerHTML=hits.map(e=>{
    const risk=DISK_RISK[e.reclaim]||['mute','只报数'];
    const canGo=e.reclaim==='trash'&&e.measured&&e.bytes>0;
    return rowInsp('<div class="approw"><div class="apic">'+ico('message')+'</div><div style="min-width:0"><b>'+esc(e.name)+'</b>'+
      '<p>'+esc(e.why||'')+(e.note?('（'+esc(e.note)+'）'):'')+'</p></div>'+
      '<span class="sz" style="color:'+(e.measured?'':'var(--faint)')+'">'+(e.measured?humanSize(e.bytes):'读不到')+'</span>'+
      (canGo?'<div class="ops"><button class="btn btn-gan btn-sm" data-wxpick="'+esc(e.key)+'">勾选这条去清理</button></div>':'')+
      '<span class="risk '+risk[0]+'">'+risk[1]+'</span></div>',
      {icon:ico('message'),title:e.name,badge:risk[1],tone:risk[0]==='safe'?'ok':risk[0]==='danger'?'alarm':'mute',
        rows:[{k:'处置',v:risk[1]},{k:'体积',v:e.measured?humanSize(e.bytes):'读不到'},
          {k:'说明',v:esc(e.why||'—'),wide:1},
          {k:'实际位置',v:(e.paths||[]).map(p=>esc(p)).join('<br>')||'（没拿到路径）',wide:1}],
        actions:canGo?[{label:'勾选这条去清理',act:'clean.goto',arg:{keys:[e.key]}}]:[]});
  }).join('')
  +(trashKeys.length?('<div style="margin-top:10px;display:flex;gap:10px;align-items:center"><button class="btn btn-xi" id="wxGoClean">把能清的 '+trashKeys.length+' 条预勾选并去清理</button><span style="font-size:12px;color:var(--muted)">只勾助手判过「可清」的条目；聊天记录数据库不在任何清理范围，动手前仍会确认。</span></div>'):'')
  +'<div class="trunc">出处 <span class="mono">du（安全清单扫描，按路径归出微信/QQ 相关条）</span> · 共 '+hits.length+' 条 · 聊天记录数据库不在任何清理范围内</div>';
  box.querySelectorAll('[data-wxpick]').forEach(b=>b.addEventListener('click',()=>cleanPickGo([b.dataset.wxpick])));
  const goBtn=document.getElementById('wxGoClean');
  if(goBtn)goBtn.addEventListener('click',()=>cleanPickGo(trashKeys));
}

/* ============================================================
 * v2.0 界面高级化：图标助手 / 可视化 / 数字滚动 / 记录池 /
 * ⌘K 命令面板 / 行右键菜单 / 出处复制反馈。
 * 铁律不变：图与线只吃逐次实测的真实读数；点不够或读不到就不画，
 * 绝不拿插值或假数据撑图面。出处一律标注「每 15s 一采的界面记录」。
 * ============================================================ */

/* —— 图标助手：ico(name) → 内联 sprite 引用（stroke 1.6 / currentColor） —— */
function ico(n,style){
  return '<svg class="isvg"'+(style?' style="'+style+'"':'')+'><use href="#i-'+n+'"/></svg>';
}

/* —— 数字滚动：真实值变化时 500ms ease-out 滚过去；读不到/「—」不参与 —— */
const __roll=new WeakMap();
function rollNum(el,to){
  if(!el)return;
  if(typeof to!=='number'||window.matchMedia&&window.matchMedia('(prefers-reduced-motion: reduce)').matches){
    el.textContent=String(to);__roll.set(el,null);return;
  }
  const from=__roll.get(el);
  __roll.set(el,to);
  if(from==null||from===to||isNaN(from)){el.textContent=String(to);return}
  const t0=performance.now(),D=500;
  const step=t=>{
    const k=Math.min(1,(t-t0)/D),e=1-Math.pow(1-k,3);
    el.textContent=String(Math.round(from+(to-from)*e));
    if(k<1)requestAnimationFrame(step);
  };
  requestAnimationFrame(step);
}

/* —— 可视化基元（纯函数，输出 svg 字符串） —— */
const VIZ_COLORS=['var(--xi)','var(--ok)','var(--gan)','var(--warn)','var(--alarm)','var(--faint)'];
function seriesPath(pts,W,H,PAD,mx,mn){
  const span=(mx-mn)||1;
  const X=i=>pts.length===1?W/2:PAD+i*(W-2*PAD)/(pts.length-1);
  const Y=v=>pts.length===1?H/2:H-PAD-((v-mn)/span)*(H-2*PAD);
  return pts.map((p,i)=>(i?'L':'M')+X(i).toFixed(1)+' '+Y(p.v).toFixed(1)).join(' ');
}
/* sparkline：单线+淡填充+末点。<2 点只画末点，不画假线 */
function sparkSVG(pts,o){
  o=o||{};
  const W=o.w||120,H=o.h||24,PAD=2;
  if(!pts||!pts.length)return '';
  const vs=pts.map(p=>p.v);
  const mx=o.max!=null?o.max:Math.max(...vs),mn=o.min!=null?o.min:Math.min(...vs);
  const col=o.color||'var(--xi)';
  const line=pts.length>1?seriesPath(pts,W,H,PAD,mx,mn):'';
  const last=pts[pts.length-1];
  const X=i=>pts.length===1?W/2:PAD+i*(W-2*PAD)/(pts.length-1);
  const span=(mx-mn)||1;
  const Y=v=>H-PAD-((v-mn)/span)*(H-2*PAD);
  return '<svg viewBox="0 0 '+W+' '+H+'" preserveAspectRatio="none">'
    +(line?'<path d="'+line+' L'+X(pts.length-1).toFixed(1)+' '+H+' L'+X(0).toFixed(1)+' '+H+' Z" fill="'+col+'" opacity=".10"/>':'')
    +(line?'<path d="'+line+'" fill="none" stroke="'+col+'" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round"/>':'')
    +'<circle cx="'+X(pts.length-1).toFixed(1)+'" cy="'+Y(last.v).toFixed(1)+'" r="2.2" fill="'+col+'"/></svg>';
}
/* 双线迷你图（CPU/内存）：第二根只描线不填充 */
function spark2SVG(a,b,o){
  o=o||{};
  const W=o.w||120,H=o.h||24,PAD=2;
  const A=a||[],B=b||[];
  if(!A.length&&!B.length)return '';
  const all=[].concat(A,B).map(p=>p.v);
  const mx=Math.max(...all),mn=Math.min(...all);
  const da=A.length>1?seriesPath(A,W,H,PAD,mx,mn):'';
  const db=B.length>1?seriesPath(B,W,H,PAD,mx,mn):'';
  const dot=(pts,col)=>{if(!pts.length)return '';const p=pts[pts.length-1];
    const span=(mx-mn)||1;
    const X=i=>pts.length===1?W/2:PAD+i*(W-2*PAD)/(pts.length-1);
    const Y=v=>H-PAD-((v-mn)/span)*(H-2*PAD);
    return '<circle cx="'+X(pts.length-1).toFixed(1)+'" cy="'+Y(p.v).toFixed(1)+'" r="2.2" fill="'+col+'"/>';};
  return '<svg viewBox="0 0 '+W+' '+H+'" preserveAspectRatio="none">'
    +(da?'<path d="'+da+'" fill="none" stroke="var(--xi)" stroke-width="1.5" stroke-linecap="round"/>':'')
    +(db?'<path d="'+db+'" fill="none" stroke="var(--muted)" stroke-width="1.5" stroke-linecap="round" stroke-dasharray="3 3"/>':'')
    +dot(A,'var(--xi)')+dot(B,'var(--muted)')+'</svg>';
}
/* 环形图：真实清理清单条目占比；value<=0 不进图 */
function donutSVG(items,o){
  o=o||{};
  const segs=(items||[]).filter(x=>x.value>0);
  if(!segs.length)return null;
  const total=segs.reduce((s,x)=>s+x.value,0);
  const R=o.r||34,SW=o.sw||13,C=R+SW+2,S=2*C;
  let off=0;
  const arc=segs.map((x,i)=>{
    const dash=x.value/total*100;
    const el='<circle cx="'+C+'" cy="'+C+'" r="'+R+'" fill="none" stroke="'+(x.color||VIZ_COLORS[i%VIZ_COLORS.length])
      +'" stroke-width="'+SW+'" pathLength="100" stroke-dasharray="'+dash.toFixed(2)+' '+(100-dash).toFixed(2)
      +'" stroke-dashoffset="'+(-off).toFixed(2)+'" transform="rotate(-90 '+C+' '+C+')"><title>'+esc(x.label||'')+'</title></circle>';
    off+=dash;return el;
  }).join('');
  return '<svg viewBox="0 0 '+S+' '+S+'" style="width:'+(2*R+16)+'px;height:'+(2*R+16)+'px">'+arc+'</svg>';
}
/* 存储环形图：core:disk 清理清单实测条目，unmeasured 不计入并如实旁注 */
function paintDiskDonut(d){
  const box=document.getElementById('stgViz');if(!box)return;
  const entries=(d.entries||[]).filter(e=>e.measured&&e.bytes>0).sort((a,b)=>b.bytes-a.bytes);
  const all=(d.entries||[]).length;
  if(!entries.length||all<2){box.style.display='none';return}
  const top=entries.slice(0,7);
  const rest=entries.slice(7).reduce((s,e)=>s+e.bytes,0);
  const items=top.map(e=>({label:e.name,value:e.bytes}));
  if(rest>0)items.push({label:'其余 '+(entries.length-top.length)+' 条',value:rest});
  const svg=donutSVG(items,{});
  if(!svg){box.style.display='none';return}
  const total=items.reduce((s,x)=>s+x.value,0);
  const legend=items.map((x,i)=>'<div class="dl"><i style="background:'+VIZ_COLORS[i%VIZ_COLORS.length]+'"></i><span>'+esc(x.label)+'</span><b>'+Math.round(x.value/total*100)+'% · '+humanSize(x.value)+'</b></div>').join('');
  const unmeasured=all-entries.length;
  box.style.display='block';
  box.innerHTML='<div class="vizwrap"><div class="viz" style="flex:0 0 auto">'+svg+'</div><div class="donut-legend">'+legend+
    '<div class="vnote">清理清单实测 '+entries.length+' 条'+(unmeasured>0?(' · 另有 '+unmeasured+' 条读不到，不进图'):'')+' · 出处：助手 du 安全清单扫描</div></div></div>';
}
/* 体检环形分卡：大环=能判条目的正常占比（rAF 扫入动画），外圈每条判据一盏灯 */
function ringScore(items){
  const box=document.getElementById('ckRing');if(!box)return;
  const c={ok:0,warn:0,alarm:0,unread:0};
  (items||[]).forEach(x=>{if(c[x.status]!=null)c[x.status]++;else c.unread++});
  const judged=c.ok+c.warn+c.alarm;
  if(!judged&&!c.unread){box.style.display='none';return}
  box.style.display='block';
  const pct=judged?c.ok/judged*100:0;
  const C=42,R=30,SW=9;
  const col=pct>=80?'var(--ok)':pct>=50?'var(--warn)':'var(--alarm)';
  const lamps=(items||[]).map(x=>'<div class="lamp"><i class="'+(x.status||'unread')+'"></i><span>'+esc(x.title||'')+'</span></div>').join('');
  const note='能判的 '+judged+' 条里 '+c.ok+' 条正常'+(c.warn?(' · '+c.warn+' 条要处理'):'')+(c.alarm?(' · '+c.alarm+' 条要紧'):'')+(c.unread?(' · '+c.unread+' 条读不到'):'')+' · 结论只来自实测';
  const draw=p=>{
    const dash=(pct*p);
    box.innerHTML='<div class="ringwrap"><svg viewBox="0 0 '+2*C+' '+2*C+'" style="width:84px;height:84px;flex:0 0 84px">'
      +'<circle cx="'+C+'" cy="'+C+'" r="'+R+'" fill="none" stroke="var(--line)" stroke-width="'+SW+'"/>'
      +'<circle cx="'+C+'" cy="'+C+'" r="'+R+'" fill="none" stroke="'+col+'" stroke-width="'+SW+'" pathLength="100"'
      +' stroke-dasharray="'+dash.toFixed(1)+' '+(100-dash).toFixed(1)+'" stroke-linecap="round" transform="rotate(-90 '+C+' '+C+')"/>'
      +'<text x="'+C+'" y="'+(C+7)+'" text-anchor="middle" font-size="21" font-weight="700" fill="var(--ink)" font-family="var(--num)">'+Math.round(pct*p)+'</text></svg>'
      +'<div class="rlamps">'+lamps+'</div><div class="vnote" style="flex-basis:100%">'+note+'</div></div>';
  };
  if(window.matchMedia&&window.matchMedia('(prefers-reduced-motion: reduce)').matches){draw(1);return}
  const t0=performance.now();
  const step=t=>{const k=Math.min(1,(t-t0)/600);draw(1-Math.pow(1-k,3));if(k<1)requestAnimationFrame(step)};
  requestAnimationFrame(step);
}
/* 网络实时折线：core:stats 的 rxPerSec/txPerSec（助手差值量的真实速率）逐点连线 */
function paintNetFlowLine(){
  const box=document.getElementById('netFlowLine');if(!box)return;
  const rx=SAMP.rx,tx=SAMP.tx;
  if(rx.length+tx.length===0){box.style.display='none';return}
  box.style.display='block';
  const W=560,H=110,PAD=6;
  const all=[].concat(rx,tx).map(p=>p.v);
  const mx=Math.max(...all,1);
  const path=pts=>pts.length<2?'':seriesPath(pts,W,H,PAD,mx,0);
  const fmt=v=>v>=1048576?(v/1048576).toFixed(1)+' MB/s':v>=1024?(v/1024).toFixed(1)+' KB/s':Math.round(v)+' B/s';
  const last=arr=>arr.length?fmt(arr[arr.length-1].v):'—';
  box.innerHTML='<svg viewBox="0 0 '+W+' '+H+'" preserveAspectRatio="none" style="width:100%;height:110px;display:block">'
    +(path(tx)?'<path d="'+path(tx)+'" fill="none" stroke="var(--muted)" stroke-width="1.5" stroke-dasharray="4 3"/>':'')
    +(path(rx)?'<path d="'+path(rx)+'" fill="none" stroke="var(--xi)" stroke-width="2" stroke-linejoin="round"/>':'')
    +'</svg><div class="lnote"><b style="color:var(--xi)">下行 '+last(rx)+'</b><b style="color:var(--muted)">上行 '+last(tx)+'</b>'
    +'<span>助手差值量速率 · 界面每 15s 一采 · '+Math.max(rx.length,tx.length)+' 点 · 只画采到的</span></div>';
}

/* —— 记录池：界面每 15 秒问一次助手，攒「逐次实测」点列（会话内，不落盘） —— */
const SAMP={cpu:[],mem:[],disk:[],proc:[],ck:[],rx:[],tx:[],MAX:120};
let sampBusy=false;
async function sampTick(){
  if(sampBusy||document.hidden||!window.steward||!window.steward.invoke)return;
  sampBusy=true;
  const t=Date.now();
  const push=(arr,v)=>{if(v!=null&&isFinite(v)){arr.push({t,v});if(arr.length>SAMP.MAX)arr.shift()}};
  try{
    const r=await window.steward.invoke('core:stats').catch(()=>null);
    if(r&&r.ok&&r.data){
      const d=r.data;
      push(SAMP.cpu,(d.cpu&&typeof d.cpu.busyPct==='number')?Math.round(d.cpu.busyPct):null);
      const mt=(d.mem&&d.mem.total)||0,mu=(d.mem&&d.mem.used)||0;
      push(SAMP.mem,mt?Math.round(mu/mt*100):null);
      if(d.net&&typeof d.net.rxPerSec==='number'){push(SAMP.rx,d.net.rxPerSec);push(SAMP.tx,d.net.txPerSec)}
      paintHomeSparks();paintNetFlowLine();
    }
  }catch(_){}
  try{
    const s=await window.steward.invoke('sys:stat').catch(()=>null);
    if(s&&s.freeDisk&&!s.freeDisk.error&&typeof s.freeDisk.freePct==='number'){
      push(SAMP.disk,s.freeDisk.freePct);paintHomeSparks();
    }
  }catch(_){}
  try{
    const p=await window.steward.invoke('core:procs').catch(()=>null);
    if(p&&p.ok&&p.data&&Array.isArray(p.data.procs)){
      push(SAMP.proc,p.data.procs.length);paintHomeSparks();
    }
  }catch(_){}
  sampBusy=false;
}
/* 今日四瓦片的迷你线：每张只画自己采到的；点不够就单点，绝不画假线 */
function paintHomeSparks(){
  const set=(id,html,note)=>{const el=document.getElementById(id);if(!el)return;
    el.innerHTML=html;if(note)el.title=note;else el.removeAttribute('title');};
  const N=Math.max(SAMP.cpu.length,SAMP.mem.length);
  set('sp-guard',spark2SVG(SAMP.cpu,SAMP.mem),
    N?('CPU（金）/ 内存（灰）· '+N+' 次逐点实测 · 每 15s 一采'):'');
  set('sp-disk',sparkSVG(SAMP.disk,{color:'var(--gan)'}),
    SAMP.disk.length?('磁盘剩余 % · '+SAMP.disk.length+' 次逐点实测'):'');
  set('sp-ck',sparkSVG(SAMP.ck,{color:'var(--ok)',min:0}),
    SAMP.ck.length?('体检要处理件数 · '+SAMP.ck.length+' 轮实测'):'');
  set('sp-proc',sparkSVG(SAMP.proc,{color:'var(--muted)',min:0}),
    SAMP.proc.length?('进程总数 · '+SAMP.proc.length+' 次逐点实测'):'');
}
sampTick();setInterval(sampTick,15000);

/* —— ⌘K 命令面板：页面 / 进程 / 应用 三类；↑↓ ⏎ Esc，全键盘可达 —— */
const pal={open:false,items:[],cur:0};
function palOpen(){
  const ov=document.getElementById('palOv');if(!ov)return;
  pal.open=true;ov.classList.add('on');
  const q=document.getElementById('palQ');q.value='';palBuild('');
  try{q.focus()}catch(_){}
}
function palClose(){
  if(!pal.open)return;
  pal.open=false;
  const ov=document.getElementById('palOv');if(ov)ov.classList.remove('on');
}
function palBuild(q){
  q=String(q||'').trim().toLowerCase();
  const items=[];
  GROUPS.forEach(g=>g.pages.forEach(p=>{
    if(document.getElementById('p-'+p.pg))
      items.push({t:g.n+' · '+p.n,ic:g.ic||'home',sec:g.kbd?('⌘'+g.kbd):'页面',run:()=>goG(g.id,p.id)});
  }));
  if(prc.data&&prc.data.apps&&prc.data.apps.length)
    prc.data.apps.forEach(a=>{if(!a.name)return;
      items.push({t:a.name,ic:'chip',sec:a.count+' 个进程',run:()=>{prc.q=a.name;go('procs');paintProcs();}});});
  if(apps.rows&&apps.rows.length)
    apps.rows.forEach(x=>{if(!x.name)return;
      items.push({t:x.name,ic:'box',sec:x.measured?humanSize(x.bytes||0):'应用',run:()=>{
        apps.q=x.name;const inp=document.getElementById('appsQ');if(inp)inp.value=x.name;go('apps');paintApps();}});});
  pal.items=(q?items.filter(x=>qMatch(q,[x.t])):items.slice(0,40)).slice(0,40);
  pal.cur=0;palPaint();
}
function palPaint(){
  const list=document.getElementById('palList');if(!list)return;
  if(!pal.items.length){
    list.innerHTML='<div class="pal-empty">没有匹配的页面、进程或应用——进程和应用要等对应组读过一次才进搜索。</div>';
    return;
  }
  list.innerHTML=pal.items.map((x,i)=>'<div class="pitem'+(i===pal.cur?' cur':'')+'" data-pi="'+i+'">'+ico(x.ic)
    +'<span>'+esc(x.t)+'</span><span class="psec">'+esc(x.sec||'')+'</span></div>').join('');
}
document.getElementById('palQ').addEventListener('input',e=>palBuild(e.target.value));
document.getElementById('palList').addEventListener('click',e=>{
  const it=e.target.closest('[data-pi]');if(!it)return;
  const item=pal.items[+it.dataset.pi];
  if(item){palClose();item.run()}
});
document.getElementById('palOv').addEventListener('click',e=>{if(e.target.id==='palOv')palClose()});
document.getElementById('palBtn').addEventListener('click',palOpen);

/* —— 右键菜单：任意带检查器数据的行 = 检查器同款动作 + 查看详情 ——
 * 原生壳（2026-12-05）：应用内一律弹主进程的原生菜单（Menu.popup，ipc ctx:open），
 * 主进程只弹菜单不执行动作——选中序号还给渲染层，仍由 INSPECTOR_ACTS 走原有确认流
 * （危险动作的三步确认 Sheet 一点不少）。没有本机助手的网页预览回落自绘菜单。 */
function showCtxItems(x,y,items){
  if(window.steward&&window.steward.invoke){
    window.steward.invoke('ctx:open',{items:items.map(it=>({label:it.label})),x:x,y:y})
      .then(r=>{
        if(r&&typeof r.picked==='number'&&r.picked>=0){
          const it=items[r.picked];
          if(it&&it.run)try{it.run()}catch(_){/* 动作自己兜错 */}
        }
      }).catch(()=>{});
    return;
  }
  const c=document.getElementById('ctxMenu');
  c.innerHTML=items.map((it,i)=>'<div data-ci="'+i+'">'+(it.ic?ico(it.ic):'')+esc(it.label)+'</div>').join('')
    +'<div class="sep"></div><div data-ci="-1">'+ico('close')+'取消</div>';
  c.style.display='block';
  c.style.left=Math.min(x,window.innerWidth-190)+'px';
  c.style.top=Math.min(y,window.innerHeight-36-items.length*32)+'px';
  c.querySelectorAll('[data-ci]').forEach(el=>el.addEventListener('click',()=>{
    hideCtx();
    const it=items[+el.dataset.ci];
    if(it&&it.run)try{it.run()}catch(_){/* 动作自己兜错 */}
  }));
}
/* 首页瓦片的右键（固定/收起）沿用原语义，改走统一菜单构造 */
document.querySelectorAll('#homeTiles .tile').forEach(t=>{
  t.addEventListener('contextmenu',e=>{e.preventDefault();
    showCtxItems(e.clientX,e.clientY,[
      {label:'固定到最前',ic:'pin',run:()=>{t.parentElement.prepend(t);toast(ico('pin'),'已固定到最前（只在这次打开里有效，这版还不记忆顺序）');}},
      {label:'从首页收起',ic:'eyeoff',run:()=>{toast(ico('eyeoff'),'已从首页收起（只在这次打开里有效，下次打开管家会重新出现）');t.style.display='none';}}
    ]);
  });
});
document.addEventListener('contextmenu',e=>{
  if(e.target.closest('#homeTiles .tile'))return; /* 瓦片走上面那条 */
  const row=e.target.closest('[data-insp]');
  if(!row)return;
  let d;try{d=JSON.parse(row.dataset.insp)}catch(_){return}
  e.preventDefault();
  const items=[{label:'查看详情',ic:'eye',run:()=>{__inspRow=row;row.classList.add('selrow');openInspector(d);}}];
  (d.actions||[]).forEach(a=>{if(a&&INSPECTOR_ACTS[a.act])items.push({label:a.label,ic:'zap',run:()=>INSPECTOR_ACTS[a.act](a.arg||{})})});
  showCtxItems(e.clientX,e.clientY,items);
});
/* 旧 tile more 按钮也走统一菜单 */
document.querySelectorAll('#homeTiles .tile .more').forEach(m=>{
  m.addEventListener('click',e=>{e.stopPropagation();
    const t=m.closest('.tile');
    const r=t.getBoundingClientRect();
    showCtxItems(r.right-170,r.bottom+4,[
      {label:'固定到最前',ic:'pin',run:()=>{t.parentElement.prepend(t);toast(ico('pin'),'已固定到最前（只在这次打开里有效，这版还不记忆顺序）');}},
      {label:'从首页收起',ic:'eyeoff',run:()=>{toast(ico('eyeoff'),'已从首页收起（只在这次打开里有效，下次打开管家会重新出现）');t.style.display='none';}}
    ]);
  });
});
document.addEventListener('click',hideCtx);

/* —— 出处复制反馈：检查器宽行加复制钮，点击落剪贴板并 toast —— */
function copyText(s,btn){
  const done=()=>toast(ico('copy'),'已复制到剪贴板');
  const fallback=()=>{
    const ta=document.createElement('textarea');ta.value=s;
    ta.style.cssText='position:fixed;opacity:0;left:-999px';
    document.body.appendChild(ta);ta.select();
    let ok=false;
    try{ok=document.execCommand('copy')}catch(_){ok=false}
    ta.remove();
    toast(ok?ico('copy'):ico('warn'),ok?'已复制到剪贴板':'复制没成功——请选中文字手动 ⌘C');
  };
  try{
    if(navigator.clipboard&&navigator.clipboard.writeText){
      navigator.clipboard.writeText(s).then(done,fallback);return;
    }
  }catch(_){}
  fallback();
}
document.getElementById('inspBody').addEventListener('click',e=>{
  const cp=e.target.closest('[data-cp]');
  if(cp)copyText(cp.dataset.cp);
});
