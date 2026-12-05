'use strict';
/* 昱弘管家 · Electron 主进程
 * - macOS：隐藏系统标题栏、保留原生红绿灯（hiddenInset）
 * - Windows：先用系统标题栏（后续如需自绘再切 frame:false）
 * - 安全：contextIsolation + sandbox，渲染层拿不到 Node 能力
 * - 真功能：一切「机器上的事实」都问 Go 核心（steward 二进制），
 *   主进程只负责起进程、把 JSON 递过去。口径只允许有一处（核心），
 *   界面另算一遍迟早会跟核心说出两个数。
 */
const { app, BrowserWindow, ipcMain, shell, screen, Menu, nativeTheme, dialog } = require('electron');
const { execFile, spawn } = require('child_process');
const os = require('os');
const fs = require('fs');
const path = require('path');

const GB = 1024 ** 3;

/* ===== 核心二进制：开发态在 desktop/resources/core，打包态在 resources/core ===== */
const CORE_NAME = process.platform === 'win32' ? 'steward.exe' : 'steward';

function coreBinary() {
  const cands = [
    process.env.STEWARD_CORE,
    app.isPackaged
      ? path.join(process.resourcesPath, 'core', CORE_NAME)
      : path.join(__dirname, '..', '..', 'resources', 'core', CORE_NAME),
    // 开发时仓库根上也常有一份（可能不是本平台架构，放最后兜底）
    path.join(__dirname, '..', '..', '..', CORE_NAME)
  ].filter(Boolean);
  for (const p of cands) {
    try { if (fs.statSync(p).isFile()) return p; } catch (_) { /* 没有就试下一个 */ }
  }
  return null;
}

/* 跑核心一条命令，拿它吐的 JSON。
 * 超时按命令给：status 只是读缓存（秒级），scan 要真走一遍 du（本机实测 230 秒）。
 * raw=true 时核心吐的是人话不是 JSON（keepawake 这类），原样带回。
 * kind：长任务的类别标记（disk/security/move）。带 kind 的子进程登记进 CORE_KIDS，
 * 渲染层任务条上的「取消」经 core:cancel 真杀这一类子进程——取消＝没动任何数据。 */
const CORE_KIDS = new Map(); // kind -> Set<ChildProcess>
function runCore(args, timeoutMs, raw, kind) {
  const bin = coreBinary();
  if (!bin) {
    return Promise.reject(new Error('找不到核心程序 steward：resources/core 里还没有'));
  }
  return new Promise((resolve, reject) => {
    const kid = execFile(bin, args, {
      timeout: timeoutMs || 20000,
      maxBuffer: 32 * 1024 * 1024,
      windowsHide: true,
      env: process.env
    }, (err, stdout, stderr) => {
      if (err) {
        const tail = String(stderr || '').trim().split('\n').slice(-2).join(' ');
        if (err.signal === 'SIGTERM') return reject(new Error('已取消'));
        if (err.killed) return reject(new Error('核心跑超时了（' + Math.round((timeoutMs || 20000) / 1000) + ' 秒）'));
        return reject(new Error(tail || err.message || '核心退出异常'));
      }
      const text = String(stdout || '').trim();
      if (!text) return reject(new Error('核心没吐东西'));
      if (raw) return resolve({ text });
      try {
        resolve(JSON.parse(text));
      } catch (e) {
        reject(new Error('核心输出不是 JSON：' + text.slice(0, 120)));
      }
    });
    if (kind) {
      if (!CORE_KIDS.has(kind)) CORE_KIDS.set(kind, new Set());
      const set = CORE_KIDS.get(kind);
      set.add(kid);
      const rm = () => { set.delete(kid); if (!set.size) CORE_KIDS.delete(kind); };
      kid.on('exit', rm);
      kid.on('error', rm);
    }
  });
}

/* 长任务取消：只杀登记了这一 kind 的核心子进程，不碰别的（kill 失败不吞，照实回报）。 */
ipcMain.handle('core:cancel', (_e, kind) => {
  const set = CORE_KIDS.get(String(kind || ''));
  if (!set || !set.size) return { ok: true, killed: 0, note: '这一类当前没有在跑的核心子进程' };
  let n = 0;
  for (const k of set) { try { k.kill(); n++; } catch (e) { /* 杀不掉的照实不计入 */ } }
  return { ok: true, killed: n };
});

/* 「去浏览器扩展页」：只放行各家浏览器的扩展设置页地址，别的一律不开（渲染层不许传什么开什么）。 */
const OPEN_URL_OK = /^(chrome|brave|edge|vivaldi|opera):\/\/extensions\/?$|^x-apple\.systempreferences:com\.apple\.ExtensionsPreferences$/;
ipcMain.handle('shell:open', (_e, url) => {
  const u = String(url || '');
  if (!OPEN_URL_OK.test(u)) return { ok: false, error: '这个地址不在白名单里（只放行各浏览器的扩展设置页）' };
  return shell.openExternal(u).then(() => ({ ok: true })).catch((e) => ({ ok: false, error: String((e && e.message) || e) }));
});

/* 核心跑不动时的兜底：只读 statfs，至少让「磁盘还剩多少」这一句不是空的。
 * 兜底值只用于 sys:stat 的概览，编目页必须用核心的实测。*/
async function diskFallback() {
  const root = process.platform === 'win32' ? path.parse(process.cwd()).root : '/';
  const st = await fs.promises.statfs(root);
  const total = st.blocks * st.bsize;
  const free = st.bavail * st.bsize;
  return {
    root,
    totalGB: +(total / GB).toFixed(1),
    freeGB: +(free / GB).toFixed(1),
    freePct: total ? Math.round((free / total) * 100) : null
  };
}

app.setName('昱弘管家');

/* ============================================================
 * 原生壳（2026-12-05 重设计 §1/§2/§4）：
 *  · 深浅主题三档（跟随系统/深/浅）走 nativeTheme.themeSource——
 *    它同时驱动渲染层 prefers-color-scheme 与这里 shouldUseDarkColors，
 *    界面令牌与窗口底色永远同源，不另算一遍。
 *  · Dock 徽标 = 待办数；窗口标题带状态（判词只来自核心，渲染层只转发计数）。
 *  · 右键菜单 = Menu.buildFromTemplate + popup（原生菜单，动作由渲染层检查器
 *    同源注册表执行——主进程只弹菜单不执行动作，三步确认仍走渲染层 Sheet）。
 *  ============================================================ */
function syncWindowBg() {
  const w = mainWindow();
  if (!w || w.isDestroyed()) return;
  if (process.platform === 'darwin') return; // vibrancy 窗不吃纯色底：材质由系统给，正文由 CSS 令牌上色
  try { w.setBackgroundColor(nativeTheme.shouldUseDarkColors ? '#1D1F23' : '#F5F5F7'); } catch (_) {}
}
nativeTheme.on('updated', syncWindowBg);

ipcMain.handle('theme:get', () => ({ ok: true, theme: nativeTheme.themeSource, dark: nativeTheme.shouldUseDarkColors }));
ipcMain.handle('theme:set', (_e, mode) => {
  const m = ['system', 'dark', 'light'].includes(mode) ? mode : 'system';
  nativeTheme.themeSource = m;
  syncWindowBg();
  return { ok: true, theme: m, dark: nativeTheme.shouldUseDarkColors };
});

/* Dock 徽标 = 待办数（0 清空）；窗口标题带状态。 */
ipcMain.handle('badges:update', (_e, p) => {
  const n = Math.max(0, Math.min(99, Number(p && p.count) || 0));
  try { app.setBadgeCount(n > 0 ? n : 0); } catch (_) {}
  const w = mainWindow();
  if (w && !w.isDestroyed()) w.setTitle(n > 0 ? '昱弘管家 — ' + n + ' 件待处理' : '昱弘管家');
  return { ok: true, count: n };
});

/* 渲染层行右键 → 原生 popup。items 只带 label（危险项的三步确认在渲染层动作里，
 * 主进程不执行任何动作，选完把序号还给渲染层，由 INSPECTOR_ACTS 走原有确认流）。 */
ipcMain.handle('ctx:open', (_e, p) => new Promise((resolve) => {
  const items = Array.isArray(p && p.items) ? p.items.slice(0, 12) : [];
  if (!items.length) return resolve({ picked: -1 });
  let settled = false;
  const done = (v) => { if (!settled) { settled = true; resolve(v); } };
  const tpl = items.map((it, i) => ({
    label: String((it && it.label) || '').slice(0, 40) || '动作',
    click: () => done({ picked: i })
  }));
  tpl.push({ type: 'separator' }, { label: '取消', click: () => done({ picked: -1 }) });
  const menu = Menu.buildFromTemplate(tpl);
  const w = mainWindow();
  try {
    menu.popup({
      window: w || undefined,
      x: Math.round((p && p.x) || 0),
      y: Math.round((p && p.y) || 0),
      callback: () => setTimeout(() => done({ picked: -1 }), 0)
    });
  } catch (_) { done({ picked: -1 }); }
}));

/* 导出台账：渲染层把核心 actions 文本递来，主进程只管落盘（用户挑路径，不偷写）。 */
ipcMain.handle('ledger:export', async (_e, p) => {
  try {
    const json = typeof (p && p.json) === 'string' ? p.json : '';
    if (!json.trim()) return { ok: false, error: '没有台账数据可导出' };
    const r = await dialog.showSaveDialog(mainWindow(), {
      title: '导出动作台账',
      defaultPath: '昱弘管家台账-' + new Date().toISOString().slice(0, 10) + '.txt',
      filters: [{ name: '文本', extensions: ['txt'] }]
    });
    if (r.canceled || !r.filePath) return { ok: false, error: '已取消' };
    fs.writeFileSync(r.filePath, json, 'utf8');
    return { ok: true, path: r.filePath };
  } catch (e) {
    return { ok: false, error: String((e && e.message) || e) };
  }
});

/* 应用菜单：全中文、快捷键全在菜单层（渲染层不再自挂 ⌘K 抢菜单）。 */
function sendMain(ch, payload) {
  const w = mainWindow();
  if (w && !w.isDestroyed()) w.webContents.send(ch, payload);
}
function buildAppMenu() {
  const isMac = process.platform === 'darwin';
  const tpl = [];
  if (isMac) {
    tpl.push({
      label: '昱弘管家',
      submenu: [
        { role: 'about', label: '关于昱弘管家' },
        { type: 'separator' },
        { role: 'services', label: '服务' },
        { type: 'separator' },
        { role: 'hide', label: '隐藏昱弘管家' },
        { role: 'hideOthers', label: '隐藏其他' },
        { role: 'unhide', label: '全部显示' },
        { type: 'separator' },
        { role: 'quit', label: '退出昱弘管家' }
      ]
    });
  }
  tpl.push(
    {
      label: '文件',
      submenu: [
        { label: '重新扫描', accelerator: 'CmdOrCtrl+R', click: () => sendMain('rescan:current') },
        { label: '导出台账…', accelerator: 'Shift+CmdOrCtrl+E', click: () => sendMain('ledger:export') },
        { type: 'separator' },
        { role: isMac ? 'close' : 'quit', label: isMac ? '关闭窗口' : '退出' }
      ]
    },
    {
      label: '编辑',
      submenu: [
        { role: 'undo', label: '撤销' }, { role: 'redo', label: '重做' },
        { type: 'separator' },
        { role: 'cut', label: '剪切' }, { role: 'copy', label: '拷贝' },
        { role: 'paste', label: '粘贴' }, { role: 'selectAll', label: '全选' }
      ]
    },
    {
      label: '视图',
      submenu: [
        { label: '命令面板…', accelerator: 'CmdOrCtrl+K', click: () => sendMain('cmdk:open') },
        { label: '显示 / 隐藏检查器', accelerator: 'Alt+CmdOrCtrl+I', click: () => sendMain('insp:toggle') },
        { type: 'separator' },
        { role: 'reload', label: '重新加载' },
        { type: 'separator' },
        { label: '以深色显示', click: () => { nativeTheme.themeSource = 'dark'; syncWindowBg(); } },
        { label: '以浅色显示', click: () => { nativeTheme.themeSource = 'light'; syncWindowBg(); } },
        { label: '跟随系统', click: () => { nativeTheme.themeSource = 'system'; syncWindowBg(); } },
        { type: 'separator' },
        { role: 'togglefullscreen', label: '全屏' }
      ]
    },
    {
      label: '窗口',
      submenu: [
        { role: 'minimize', label: '最小化' },
        { role: 'zoom', label: '缩放' },
        { type: 'separator' },
        { role: 'front', label: '前置全部窗口' }
      ]
    },
    {
      label: '帮助',
      submenu: [
        { label: '快捷键说明', accelerator: 'CmdOrCtrl+/', click: () => sendMain('help:shortcuts') },
        { label: '产品手册', click: () => shell.openExternal('https://github.com/mxyg/yuhox-steward') }
      ]
    }
  );
  // ⌘1~⌘9 / ⌘0 切模块：菜单层注册，动作与页面内键盘快捷键同一入口
  const nav = { label: '前往', submenu: [] };
  for (let i = 1; i <= 9; i++) {
    nav.submenu.push({ label: '第 ' + i + ' 组', accelerator: 'CmdOrCtrl+' + i, click: () => sendMain('nav:goto', i - 1) });
  }
  nav.submenu.push({ label: '第 10 组', accelerator: 'CmdOrCtrl+0', click: () => sendMain('nav:goto', 9) });
  tpl.splice(isMac ? 2 : 1, 0, nav);
  Menu.setApplicationMenu(Menu.buildFromTemplate(tpl));
}

/* ============================================================
 * 界面模块口径表（唯一真源）
 * platforms：这个模块在该平台是否成立（不成立就整块不出现——苹果没有 C 盘，
 *            就不该摆「C 盘搬家」）；status：real=真数据、demo=演示内容、
 *            todo=还没做（页内零控件，只留说明）。
 * 界面只吃这张表，不在页面里写平台判断。口径文档：
 * docs/design/2026-11-26-功能平台对照.md
 * ============================================================ */
const UI_MODULES = [
  { id: 'home', name: '首页', platforms: ['darwin', 'win32', 'linux'], status: 'real', note: '守护/可清理/体检/进程四块都吃核心真读数；待办由体检七条判据生成' },
  { id: 'checkup', name: '一键体检', platforms: ['darwin', 'win32', 'linux'], status: 'real', note: '已接核心 check：七条判据各带出处，读不到的写原因' },
  { id: 'clean', name: '清理瘦身', platforms: ['darwin', 'win32', 'linux'], status: 'real', note: 'macOS 已接核心编目与移入废纸篓；Win/Linux 按核心能力降级' },
  { id: 'move', name: 'C 盘搬家', platforms: ['win32'], status: 'real', note: '已接核心 move：盘点（用户文件夹/聊天数据/AppData 大头，量体积带预算）+ 搬家（复制→验数→留备份→junction 链接→删备份，失败自动还原，台账闭合）；Program Files 软件搬家要管理员，这版不做；Windows 侧真机行为待验收' },
  { id: 'keep', name: '速度与守护', platforms: ['darwin', 'win32', 'linux'], status: 'real', note: '合盖/常亮/内存加速（收残留进程）都接核心；台账读核心 actions；没接真的开关不摆' },
  { id: 'apps', name: '软件管理', platforms: ['darwin', 'win32', 'linux'], status: 'real', note: '已接核心 apps 实扫（签名/架构/体积）与移入废纸篓；「在运行」筛选已接真（与 procs 联表，进程表读不到就如实说）；「应用残留」查询已接核心 apps residue（按包名查，真存在几处以回读为准）' },
  { id: 'store', name: '软件商店', platforms: ['darwin', 'win32'], status: { darwin: 'real', win32: 'demo' }, note: 'macOS 走 Homebrew（真目录、真装卸）；Windows 走 winget，代码已写但还没在这台机器上验过' },
  { id: 'procs', name: '进程', platforms: ['darwin', 'win32', 'linux'], status: { darwin: 'real', win32: 'real', linux: 'todo' }, note: 'darwin 已接核心 procs：按应用归组、残留与孤儿、内存压力；处置只走优雅退出。Windows 侧核心采集已实现（2026-12-04：Toolhelp 枚举 + 全路径 + 工作集 + 内存压力，读不到写读不到），未经真机验收；Linux 侧核心进程采集没做（核心报「这个平台的进程采集还没做」），页内零控件' },
  { id: 'net', name: '网络', platforms: ['darwin', 'win32', 'linux'], status: { darwin: 'real', win32: 'todo', linux: 'todo' }, note: 'darwin 已接核心 net：连接表 / 监听端口与争用 / DNS 与代理 / 谁在走流量（累计字节，不是速率）。Windows/Linux 侧四路采集都没编（核心报「这个平台的…还没做」），页内零控件' },
  { id: 'hw', name: '硬件', platforms: ['darwin', 'win32', 'linux'], status: { darwin: 'real', win32: 'real', linux: 'todo' }, note: 'darwin 已接核心 hw：机器身份 / 电池温度 / 盘与 SMART / 唤醒与睡眠 / 外设，每条带来源。Windows 侧核心只读盘点已实现（2026-12-04：Win32 CIM 一次问全机型/CPU/内存条/盘/电池/显卡 + registry 系统版本，读不到写读不到，唤醒历史与 SMART 明细还没接），未经真机验收；Linux 侧核心报「还没做」，页内零控件' },
  { id: 'storage', name: '存储空间', platforms: ['darwin', 'win32', 'linux'], status: 'real', note: '已接核心 disk：卷容量、空间编目、大文件、本地快照、重复文件按需查；Windows/Linux 侧编目没编，这一页按核心原话报读不到' },
  { id: 'guard', name: '安全防护', platforms: ['darwin', 'win32', 'linux'], status: { darwin: 'real', win32: 'real', linux: 'todo' }, note: 'darwin 已接核心 security：五道防线 + 常驻账 + hosts + 浏览器主页；只摊开不动手，病毒查杀不做。Windows 侧只读盘点已实现（2026-12-04：Defender 状态与威胁记录 / 防火墙三档 / UAC / bootitem 三路自启账 / hosts / Chromium 五家主页，Defender 按系统防线口径不按「说不出来历的常驻」报；签名异常与对外监听口两路没接，以 unread 在场），未经真机验收；Linux 侧核心报 ErrUnsupported，页内零控件' },
  { id: 'ext', name: '扩展中心', platforms: ['darwin', 'win32', 'linux'], status: 'real', note: '已接核心 extensions：Chromium 家五家各 profile 的已装扩展（名字/版本/权限/开关），全站读写与原生通信两条判据在核心里判；Safari 读不到写原话，Firefox 没做；只报不动手；Windows/Linux 走同一套 Chromium 目录约定，未真机验收' },
  { id: 'windows', name: '桌面与窗口', platforms: ['darwin'], status: 'real', note: '已接核心 windows：窗口清单、显示器、屏外窗、全透明窗、窗标题（要屏幕录制权限，没给就报读不到）；只看不动，窗标题里的凭证在核心读取层就脱敏' },
  { id: 'remote', name: '远程助手', platforms: ['darwin', 'win32', 'linux'], status: 'real', note: '局域网小服务全部逻辑在 Go 核心（steward remote serve/stop/status，主进程只起进程/读状态/停进程）：6 位配对码、连错 5 次停服；手机只能看状态与四个安全动作' },
  { id: 'menubar', name: '菜单栏图标', platforms: ['darwin'], status: 'real', note: '已接核心 tray：盘点真读数；隐藏=收进管家菜单栏收纳区（收没收成以重读回执为准），辅助功能要放行' },
  { id: 'settings', name: '设置与安全', platforms: ['darwin', 'win32', 'linux'], status: 'real', note: '悬浮球、开机自动起（LaunchAgent 真装真卸）、辅助功能状态都吃真读数' }
];

ipcMain.handle('ui:modules', () => ({
  platform: process.platform,
  modules: UI_MODULES.filter((m) => m.platforms.includes(process.platform))
    .map((m) => ({
      id: m.id, name: m.name, note: m.note,
      status: typeof m.status === 'string' ? m.status : (m.status[process.platform] || 'todo')
    }))
}));

/* ============================================================
 * 软件商店（真后端）
 * macOS = Homebrew（/opt/homebrew 或 /usr/local），Windows = winget，Linux 未做。
 * 规矩：目录与状态一律问包管理器本身；装/卸/升级是真的动系统，先确认、全程回显、
 * 失败照实说。不认识的软件名一律不许直接塞进命令行（只放行安全字符）。
 * ============================================================ */
const STORE = (() => {
  if (process.platform === 'darwin') {
    const bin = ['/opt/homebrew/bin/brew', '/usr/local/bin/brew'].find((p) => {
      try { return fs.statSync(p).isFile(); } catch (_) { return false; }
    });
    return bin ? { source: 'homebrew', label: 'Homebrew', bin } : null;
  }
  if (process.platform === 'win32') return { source: 'winget', label: 'winget', bin: 'winget.exe' };
  return null;
})();

const STORE_NAME_OK = /^[A-Za-z0-9@._+/-]{1,120}$/; // 只放行包名安全字符

let storeTask = null; // { id, name, action, log, done, ok, error }
function storeEmit(chunk) {
  if (!storeTask) return;
  storeTask.log.push(chunk);
  if (storeTask.log.length > 400) storeTask.log.shift();
  const main = mainWindow();
  if (main) main.webContents.send('store:progress', { id: storeTask.id, chunk });
}

function runStore(args, timeoutMs) {
  if (!STORE) return Promise.reject(new Error('这台机器还没有可用的包管理器'));
  return new Promise((resolve, reject) => {
    execFile(STORE.bin, args, {
      timeout: timeoutMs || 120000,
      maxBuffer: 64 * 1024 * 1024,
      windowsHide: true,
      env: { ...process.env, PATH: '/opt/homebrew/bin:/usr/local/bin:' + (process.env.PATH || '') }
    }, (err, stdout, stderr) => {
      if (err) {
        const tail = String(stderr || '').trim().split('\n').slice(-2).join(' ');
        return reject(new Error(tail || err.message || '命令失败'));
      }
      resolve(String(stdout || ''));
    });
  });
}

function storeInstalledSet() {
  return runStore(['list', '--formula'], 20000).then((f) => {
    const formulas = String(f).trim().split('\n').filter(Boolean);
    return runStore(['list', '--cask'], 20000).catch(() => '').then((c) => {
      const casks = String(c).trim().split('\n').filter(Boolean);
      const set = new Set();
      formulas.forEach((n) => set.add(n.trim()));
      casks.forEach((n) => set.add(n.trim()));
      return { set, formulas, casks };
    });
  });
}

ipcMain.handle('store:status', async () => {
  if (!STORE) return { ok: false, error: '这台机器没有可用的包管理器（Linux 版商店还没做）' };
  try {
    if (STORE.source === 'homebrew') {
      const v = await runStore(['--version'], 15000);
      const { formulas, casks } = await storeInstalledSet();
      return { ok: true, source: STORE.source, label: STORE.label, version: String(v).split('\n')[0],
        installedCount: formulas.length + casks.length, running: !!storeTask };
    }
    const v = await runStore(['--version'], 15000);
    return { ok: true, source: STORE.source, label: STORE.label, version: String(v).split('\n')[0] };
  } catch (e) {
    return { ok: false, error: String((e && e.message) || e) };
  }
});

ipcMain.handle('store:installed', async () => {
  if (!STORE) return { ok: false, error: '没有可用的包管理器' };
  try {
    if (STORE.source === 'homebrew') {
      const { formulas, casks } = await storeInstalledSet();
      // 版本号要分开问：brew list --versions 只给 formulae，不给 casks。
      // 读不到（比如这台机器有未被信任的第三方 tap）就带 error 回去，界面明说，不给空版本冒充。
      let verErr = null;
      const [vf, vc] = await Promise.all([
        runStore(['list', '--versions'], 30000).catch((e) => { verErr = verErr || String((e && e.message) || e); return ''; }),
        runStore(['list', '--versions', '--cask'], 30000).catch((e) => { verErr = verErr || String((e && e.message) || e); return ''; })
      ]);
      const vmap = {};
      [vf, vc].forEach((txt) => String(txt).trim().split('\n').filter(Boolean).forEach((line) => {
        const p = line.trim().split(/\s+/);
        if (p.length >= 2) vmap[p[0]] = p.slice(1).join(' ').replace(/[()]/g, '');
      }));
      const rows = [];
      casks.forEach((n) => rows.push({ name: n, kind: 'cask', version: vmap[n] || '' }));
      formulas.forEach((n) => rows.push({ name: n, kind: 'formula', version: vmap[n] || '' }));
      // 错误只留要害：给用户一句人话 + 修复命令，不贴整段英文报错
      let verShort = null;
      if (verErr) {
        const tap = (verErr.match(/from untrusted tap (\S+)/) || [])[1];
        verShort = tap
          ? '第三方源 ' + tap + ' 未被信任，部分版本号读不到。想补全可在终端运行：brew trust ' + tap.replace(/\/tap.*$/, '/tap')
          : String(verErr).slice(0, 100);
      }
      return { ok: true, rows, total: rows.length, versionError: verShort };
    }
    const out = await runStore(['list', '--accept-source-agreements'], 60000);
    const rows = String(out).split('\n').slice(2).filter((l) => l.trim()).map((l) => {
      const f = l.trim().split(/\s{2,}/);
      return { name: f[0] || '', version: f[1] || '', kind: 'winget' };
    }).filter((r) => r.name);
    return { ok: true, rows };
  } catch (e) {
    return { ok: false, error: String((e && e.message) || e) };
  }
});

ipcMain.handle('store:search', async (_e, q) => {
  if (!STORE) return { ok: false, error: '没有可用的包管理器' };
  const kw = String(q || '').trim();
  if (!STORE_NAME_OK.test(kw)) return { ok: false, error: '搜索词里有不认识的字符，换个写法试试' };
  try {
    if (STORE.source !== 'homebrew') {
      const out = await runStore(['search', kw, '--accept-source-agreements'], 60000);
      const rows = String(out).split('\n').slice(2).filter((l) => l.trim()).map((l) => {
        const f = l.trim().split(/\s{2,}/);
        return { name: f[0] || '', desc: f.slice(1).join(' '), kind: 'winget' };
      }).filter((r) => r.name);
      return { ok: true, rows };
    }
    const [fs, cs] = await Promise.all([
      runStore(['search', '--formula', kw], 30000).catch(() => ''),
      runStore(['search', '--cask', kw], 30000).catch(() => '')
    ]);
    const names = [];
    String(fs).split('\n').forEach((n) => { if (n.trim() && !n.startsWith('==')) names.push({ name: n.trim(), kind: 'formula' }); });
    String(cs).split('\n').forEach((n) => { if (n.trim() && !n.startsWith('==')) names.push({ name: n.trim(), kind: 'cask' }); });
    // 描述一次批量问，问不到就留空，不编
    let descs = {};
    if (names.length) {
      try {
        const info = JSON.parse(await runStore(['info', '--json=v2', ...names.slice(0, 12).map((x) => x.name)], 45000));
        (info.formulae || []).forEach((f) => { descs[f.name] = f.desc || ''; });
        (info.casks || []).forEach((c) => { descs[c.token] = c.desc || ''; });
      } catch (_) { /* 描述读不到就不显示，不编 */ }
    }
    const { set } = await storeInstalledSet().catch(() => ({ set: new Set() }));
    const rows = names.map((x) => ({ ...x, desc: descs[x.name] || '', installed: set.has(x.name) }));
    return { ok: true, rows };
  } catch (e) {
    return { ok: false, error: String((e && e.message) || e) };
  }
});

/* 装 / 卸 / 升级：真动系统，同一个时刻只跑一件 */
function startStoreTask(action, name, args, timeoutMs) {
  if (storeTask && !storeTask.done) return { ok: false, error: '还有一件正在跑（' + storeTask.name + '），等它跑完' };
  const id = Date.now().toString(36);
  storeTask = { id, name, action, log: [], done: false, ok: null, error: null };
  const proc = execFile(STORE.bin, args, {
    timeout: timeoutMs || 900000,
    maxBuffer: 8 * 1024 * 1024,
    windowsHide: true,
    env: { ...process.env, PATH: '/opt/homebrew/bin:/usr/local/bin:' + (process.env.PATH || ''), HOMEBREW_NO_AUTO_UPDATE: '1', CI: '1' }
  }, (err, stdout, stderr) => {
    storeTask.done = true;
    if (err) {
      storeTask.ok = false;
      const tail = String(stderr || '').trim().split('\n').slice(-3).join(' ');
      storeTask.error = tail || err.message || '失败';
      storeEmit('\n✗ ' + storeTask.error + '\n');
    } else {
      storeTask.ok = true;
      storeEmit('\n✓ 完成\n');
    }
    const main = mainWindow();
    if (main) main.webContents.send('store:progress', { id, chunk: '', done: true, ok: storeTask.ok, error: storeTask.error });
  });
  proc.stdout.on('data', (d) => storeEmit(String(d)));
  proc.stderr.on('data', (d) => storeEmit(String(d)));
  return { ok: true, id };
}

ipcMain.handle('store:install', (_e, p) => {
  if (!STORE) return { ok: false, error: '没有可用的包管理器' };
  const name = String((p && p.name) || '').trim();
  if (!STORE_NAME_OK.test(name)) return { ok: false, error: '软件名不认识，拒绝执行' };
  if (STORE.source === 'homebrew') {
    const args = p.kind === 'cask' ? ['install', '--cask', name] : ['install', name];
    return startStoreTask('install', name, args);
  }
  return startStoreTask('install', name, ['install', '--id', name, '--silent', '--accept-package-agreements', '--accept-source-agreements']);
});

ipcMain.handle('store:uninstall', (_e, p) => {
  if (!STORE) return { ok: false, error: '没有可用的包管理器' };
  const name = String((p && p.name) || '').trim();
  if (!STORE_NAME_OK.test(name)) return { ok: false, error: '软件名不认识，拒绝执行' };
  if (STORE.source === 'homebrew') {
    const args = p.kind === 'cask' ? ['uninstall', '--cask', name] : ['uninstall', name];
    return startStoreTask('uninstall', name, args);
  }
  return startStoreTask('uninstall', name, ['uninstall', '--id', name, '--silent']);
});

ipcMain.handle('store:upgrade', (_e, p) => {
  if (!STORE) return { ok: false, error: '没有可用的包管理器' };
  const name = String((p && p.name) || '').trim();
  if (!STORE_NAME_OK.test(name)) return { ok: false, error: '软件名不认识，拒绝执行' };
  if (STORE.source === 'homebrew') {
    const args = p.kind === 'cask' ? ['upgrade', '--cask', name] : ['upgrade', name];
    return startStoreTask('upgrade', name, args);
  }
  return startStoreTask('upgrade', name, ['upgrade', '--id', name, '--silent', '--accept-package-agreements', '--accept-source-agreements']);
});

ipcMain.handle('store:outdated', async () => {
  if (!STORE) return { ok: false, error: '没有可用的包管理器' };
  try {
    if (STORE.source === 'homebrew') {
      const j = JSON.parse(await runStore(['outdated', '--json=v2'], 60000));
      const rows = [];
      (j.formulae || []).forEach((f) => rows.push({ name: f.name, kind: 'formula', from: (f.installed_versions || [])[0] || '', to: f.current_version || '' }));
      (j.casks || []).forEach((c) => rows.push({ name: c.name, kind: 'cask', from: (c.installed_versions || [])[0] || '', to: c.current_version || '' }));
      return { ok: true, checked: true, rows };
    }
    // winget 的版本核对这一版没编：查不了就明说查不了，不许拿空清单冒充「都已是新版」。
    return { ok: true, checked: false, rows: [], note: 'winget 的可升级检查这一版还没接，查不了哪些软件有新版' };
  } catch (e) {
    return { ok: false, error: String((e && e.message) || e) };
  }
});

ipcMain.handle('store:task', () => (storeTask ? { ...storeTask, log: storeTask.log.slice(-120) } : null));

/* 品牌图标：真源在仓库 assets/brand/（npm start 前由 scripts/copy-brand.js 同步进
   src/renderer/brand/），主窗任务栏/Dock、悬浮球、标题栏统一吃这一份。 */
const BRAND_ICON = path.join(__dirname, '..', 'renderer', 'brand', 'icon.png');

/* ============================================================
 * 屏幕悬浮球（对标电脑管家）：独立小窗贴屏幕右缘，可全屏拖动；
 * 悬停展开实时网速/CPU/内存/GPU，点击球一键加速（演示打点）。
 * 主窗口里不再画球——球要浮在屏幕上，必须是一扇独立窗。
 * ============================================================ */
const FB_SMALL = { width: 64, height: 64 };
const FB_BIG = { width: 292, height: 262 }; // 展开态：球在窗口右下角，面板向左上铺开
let floatWin = null;
let floatPos = null; // 收起态球的屏幕坐标（=窗口左上角，贴边时是「滑出来」后的位置）
let floatVisible = true;

/* ---- 贴边自动隐藏（对标 macOS Dock 的自动隐藏）----
   松手时球离工作区边 ≤ FB_DOCK_SNAP 就贴边：整扇窗滑出屏、只留 FB_REVEAL 像素一条边；
   鼠标靠近露出的球才滑出来（floatPeeked），走远了或收起面板后贴回去。
   floatPos 永远存「滑出来」的可视位置，贴边坐标每次由它现算。 */
const FB_DOCK_SNAP = Number(process.env.FB_TEST_SNAP) || 28;  // 松手时离工作区边多近算「要贴边」
const FB_REVEAL = 8;      // 贴边时露出几像素的球边
const FB_DOCK_NEAR = Number(process.env.FB_TEST_NEAR) || 34;  // 鼠标离露出的球多近算「要出来了」
const FB_DOCK_FAR = Number(process.env.FB_TEST_FAR) || 120;  // 滑出来之后走多远算「人走了」
let floatDock = null;     // 'left'|'right'|'top'|'bottom' | null
let floatPeeked = false;  // 贴边球此刻是否已滑出来
let floatBig = false;     // 展开态（展开着不许贴回去）

function floatDockBounds(side) {
  const wa = screen.getDisplayNearestPoint({ x: Math.round(floatPos.x), y: Math.round(floatPos.y) }).workArea;
  const offX = FB_SMALL.width - FB_REVEAL, offY = FB_SMALL.height - FB_REVEAL;
  switch (side) {
    case 'left':   return { x: wa.x - offX, y: floatPos.y };
    case 'right':  return { x: wa.x + wa.width - FB_REVEAL, y: floatPos.y };
    case 'top':    return { x: floatPos.x, y: wa.y - offY };
    case 'bottom': return { x: floatPos.x, y: wa.y + wa.height - FB_REVEAL };
  }
}
function floatApplyDock() {
  if (!floatWin || !floatDock) return;
  floatPeeked = false;
  floatWin.setBounds({ ...floatDockBounds(floatDock), ...FB_SMALL });
  floatWin.webContents.send('float:dock', floatDock);
}
function floatPeek() {
  if (!floatWin) return;
  floatPeeked = true;
  floatWin.setBounds({ ...floatPos, ...FB_SMALL });
  floatWin.webContents.send('float:dock', null);
}

function floatCfgFile() { return path.join(app.getPath('userData'), 'floatball.json'); }
function floatLoadCfg() {
  try { return JSON.parse(fs.readFileSync(floatCfgFile(), 'utf8')); } catch (_) { return {}; }
}
function floatSaveCfg(patch) {
  try { fs.writeFileSync(floatCfgFile(), JSON.stringify({ ...floatLoadCfg(), ...patch })); } catch (_) {}
}
function floatClamp(x, y) {
  const wa = screen.getDisplayNearestPoint({ x: Math.round(x), y: Math.round(y) }).workArea;
  return {
    x: Math.min(Math.max(wa.x, x), wa.x + wa.width - FB_SMALL.width),
    y: Math.min(Math.max(wa.y, y), wa.y + wa.height - FB_SMALL.height)
  };
}
function floatShow() {
  if (!floatWin) return;
  if (floatVisible) floatWin.setBounds({ ...floatPos, ...FB_SMALL });
  if (floatVisible) floatWin.showInactive(); else floatWin.hide();
}
function mainWindow() { return BrowserWindow.getAllWindows().find((w) => w !== floatWin); }

function createFloatBall() {
  const cfg = floatLoadCfg();
  floatVisible = cfg.visible !== false;
  floatDock = cfg.dock || null;
  const wa = screen.getPrimaryDisplay().workArea;
  const pos = cfg.pos || { x: wa.x + wa.width - 84, y: wa.y + Math.round(wa.height * 0.34) };
  floatPos = floatClamp(pos.x, pos.y);
  floatWin = new BrowserWindow({
    ...FB_SMALL, x: floatPos.x, y: floatPos.y,
    frame: false, transparent: true, resizable: false,
    // 透明窗的命门（2026-11-26 白方块根因，实测定位）：
    // 窗口创建即显示（默认 show:true）时，页面第一帧还没合成出来，macOS 合成器
    // 就把整扇窗按不透明白底钉死在屏幕上，之后哪怕页面画好了也照样白块，
    // 只有 resize（悬停展开）才把它救回来。所以必须 show:false，
    // 等首帧就绪（ready-to-show / did-finish-load 兜底）再 showInactive。
    show: false,
    backgroundColor: '#00000000', // 原生层也全透明：软件渲染兜底时窗底不许变白
    alwaysOnTop: true, skipTaskbar: true, hasShadow: false,
    focusable: false, // 点球不抢主窗口焦点
    webPreferences: {
      preload: path.join(__dirname, 'preload.js'),
      contextIsolation: true, nodeIntegration: false,
      sandbox: true, spellcheck: false,
      backgroundThrottling: false // 不悬停时渲染器不许被节流，帧要一直在
    }
  });
  floatWin.setAlwaysOnTop(true, 'screen-saver');
  floatWin.setVisibleOnAllWorkspaces(true, { visibleOnFullScreen: true });
  floatWin.loadFile(path.join(__dirname, '..', 'renderer', 'floatball.html'));
  // 首帧就绪才上屏：贴边球先摆到贴边位，再显示，最后把贴边状态补给渲染端
  let floatShown = false;
  const floatFirstShow = () => {
    if (floatShown || !floatWin || floatWin.isDestroyed()) return;
    floatShown = true;
    if (floatDock) floatApplyDock();
    if (floatVisible) floatWin.showInactive();
    floatWin.webContents.send('float:dock', floatDock);
  };
  floatWin.once('ready-to-show', floatFirstShow);
  floatWin.webContents.once('did-finish-load', () => setTimeout(floatFirstShow, 0)); // 兜底
  // 贴边球的心跳：鼠标靠近露出的球边就滑出来，人走远了（且没展开面板）再贴回去
  setInterval(() => {
    if (!floatWin || !floatVisible || !floatDock || floatBig) return;
    const c = screen.getCursorScreenPoint();
    if (!c) return;
    const b = floatWin.getBounds();
    const px = Math.min(Math.max(c.x, b.x), b.x + b.width);
    const py = Math.min(Math.max(c.y, b.y), b.y + b.height);
    const dist = Math.hypot(c.x - px, c.y - py);
    if (!floatPeeked && dist <= FB_DOCK_NEAR) floatPeek();
    else if (floatPeeked && dist >= FB_DOCK_FAR) floatApplyDock();
  }, 160);

  // 开发自检：FB_SHOT=/tmp/x.png 时给悬浮球自己拍照（收起+展开各一张，不依赖屏幕合成）
  if (process.env.FB_SHOT) {
    floatWin.webContents.once('did-finish-load', () => {
      setTimeout(async () => {
        const img1 = await floatWin.webContents.capturePage();
        fs.writeFileSync(process.env.FB_SHOT.replace('.png', '-small.png'), img1.toPNG());
        await floatWin.webContents.executeJavaScript('setBig(true)', true).catch(() => {});
        await new Promise((r) => setTimeout(r, 1800));
        const img2 = await floatWin.webContents.capturePage();
        fs.writeFileSync(process.env.FB_SHOT.replace('.png', '-big.png'), img2.toPNG());
        console.log('[fb-shot] saved');
        app.quit();
      }, 1200);
    });
  }
}

/* ---- 实时采样：CPU / 内存 / 网速 / GPU。读不到的给 null，界面照实印「读不到」 ---- */
const sampler = { gpuPct: null, gpuName: null, net: null, prevCpu: null, cpuPct: null, prevNetMap: null, prevNetT: 0 };
function sampleCpu() {
  const cpus = os.cpus();
  let busy = 0, total = 0;
  for (const c of cpus) {
    const t = c.times;
    const b = t.user + t.nice + t.sys + t.irq;
    busy += b; total += b + t.idle;
  }
  /* 每拍各算各的即时占用率，存 sampler.cpuPct 给界面取：
     旧写法是"累加、取数时清零"，两个消费方一抢或清零时机一错，界面就一直等不到数
     （老板实测：悬浮球 CPU 长时间停在「测着呢」。滚动采样没有这个坑，首拍之后永远有值）。 */
  if (sampler.prevCpu) {
    const db = busy - sampler.prevCpu.busy, dt = total - sampler.prevCpu.total;
    if (dt > 0) sampler.cpuPct = Math.min(99, Math.max(0, Math.round((db / dt) * 100)));
  }
  sampler.prevCpu = { busy, total };
}
function sampleNet() {
  if (process.platform !== 'darwin') return; // Windows 版后续接系统 API
  execFile('/usr/sbin/netstat', ['-ib'], { timeout: 2000 }, (err, stdout) => {
    if (err) { sampler.net = null; return; }
    const now = Date.now();
    /* netstat -ib 每行：Name Mtu Network Address Ipkts Ierrs Ibytes Opkts Oerrs Obytes …
       字节在 f[6]（收）和 f[9]（发）。旧版上行取的 f[7] 是 Opkts——包数不是字节数，
       上行速率因此整个是错的（老板报的「网速不准」就是它）。 */
    const rows = [];
    for (const line of String(stdout).split('\n').slice(1)) {
      const f = line.trim().split(/\s+/);
      if (f.length < 10) continue;
      const name = f[0];
      // 回环不算网速：本机进程互聊（含 Electron 自己的 IPC）都会记在 lo0 上，
      // 按"累计流量最大"选接口时它还会把真网卡挤掉。
      if (!name || /^lo\d*$/.test(name)) continue;
      const ib = parseInt(f[6], 10), ob = parseInt(f[9], 10);
      if (!Number.isFinite(ib) || !Number.isFinite(ob)) continue;
      rows.push({ name, ib, ob });
    }
    if (!rows.length) { sampler.net = null; sampler.prevNetMap = null; sampler.prevNetT = 0; return; }
    const map = {};
    for (const r of rows) map[r.name] = r;
    const prevMap = sampler.prevNetMap, prevT = sampler.prevNetT;
    sampler.prevNetMap = map;
    sampler.prevNetT = now;
    if (!prevMap || !prevT || now - prevT < 300) return; // 头一拍只记基线
    const ds = Math.max(0.5, (now - prevT) / 1000);
    /* 按「这一拍谁跑的字节最多」选接口，不再按累计总量：
       VPN（utun）、有线无线切换、回环大流量都不会再把选择带偏。 */
    let best = null;
    for (const r of rows) {
      const p = prevMap[r.name];
      if (!p) continue;
      const dIb = r.ib - p.ib, dOb = r.ob - p.ob;
      if (dIb < 0 || dOb < 0) continue; // 计数器被系统清过（换网/重置）：这一拍不比
      if (!best || dIb + dOb > best.dIb + best.dOb) {
        best = { name: r.name, dIb, dOb, down: dIb / ds, up: dOb / ds };
      }
    }
    // 没比出来（刚换网卡还没有基线）：留着上一拍的数，下一拍就有新基线了
    if (best) sampler.net = { down: best.down, up: best.up, name: best.name };
  });
}
function sampleGpu() {
  if (process.platform !== 'darwin') return;
  execFile('/usr/sbin/ioreg', ['-r', '-d', '1', '-c', 'IOGPUDevice', '-k', 'PerformanceStatistics'],
    { timeout: 2500 }, (err, stdout) => {
      if (err) { sampler.gpuPct = null; return; }
      const m = String(stdout).match(/"Device Utilization %"\s*=\s*(\d+)/);
      const n = String(stdout).match(/"Model"\s*=\s*"([^"]+)"/);
      sampler.gpuPct = m ? parseInt(m[1], 10) : null;
      if (n) sampler.gpuName = n[1];
    });
}
setInterval(sampleCpu, 1000);
/* 内存口径以核心为准：os.freemem() 在 macOS 只算 free，会把「用满 99%」说得像真的一样。 */
async function sampleMem() {
  try {
    const d = await runCore(['stats', '--json'], 12000);
    if (d && d.mem && d.mem.total) sampler.mem = { used: d.mem.used, total: d.mem.total };
  } catch (e) {}
}
setInterval(sampleMem, 5000);
app.whenReady().then(() => setTimeout(sampleMem, 1500));
setInterval(() => { sampleNet(); sampleGpu(); }, 2000);

function fmtSpeed(bps) {
  if (!Number.isFinite(bps)) return '读不到';
  if (bps >= 1024 * 1024) return (bps / 1024 / 1024).toFixed(1) + ' MB/s';
  if (bps >= 1024) return (bps / 1024).toFixed(0) + ' KB/s';
  return Math.round(bps) + ' B/s';
}

/* ---- 悬浮球 IPC ---- */
ipcMain.handle('float:state', () => ({ visible: floatVisible, pos: floatPos, dock: floatDock, peeked: floatPeeked }));
ipcMain.handle('float:toggle', () => {
  floatVisible = !floatVisible;
  floatSaveCfg({ visible: floatVisible });
  floatShow();
  return { visible: floatVisible };
});
ipcMain.handle('float:hover', (_e, p) => {
  if (!floatWin) return;
  const big = !!(p && p.hover);
  floatBig = big;
  const b = big ? FB_BIG : FB_SMALL;
  // 球固定在窗口右下角：展开时窗口向左上生长，球不动
  const pos = floatClamp(floatPos.x + FB_SMALL.width - b.width, floatPos.y + FB_SMALL.height - b.height);
  floatWin.setBounds({ ...pos, ...b });
  // 展开时窗回屏内、球完整可见，贴边 class 得摘掉（不然 docked-* 的圆裁剪会裁面板）；
  // 收起时按当前贴边状态恢复
  floatWin.webContents.send('float:dock', big ? null : floatDock);
});
ipcMain.handle('float:move', (_e, p) => {
  if (!floatWin || !p) return;
  floatPos = floatClamp(p.x, p.y);
  // 拖动途中不许贴边（不然窗会自己滑出屏，拖球的人一懵）；松手那一刻才判贴不贴
  floatDock = null;
  floatPeeked = false;
  floatWin.setBounds({ ...floatPos, ...FB_SMALL });
  if (!p.end) {
    floatSaveCfg({ pos: floatPos });
    if (floatWin.webContents) floatWin.webContents.send('float:dock', null);
    return { dock: null };
  }
  const wa = screen.getDisplayNearestPoint({ x: Math.round(floatPos.x), y: Math.round(floatPos.y) }).workArea;
  const dl = Math.abs(floatPos.x - wa.x), dr = Math.abs(wa.x + wa.width - (floatPos.x + FB_SMALL.width));
  const dt = Math.abs(floatPos.y - wa.y), db = Math.abs(wa.y + wa.height - (floatPos.y + FB_SMALL.height));
  const cands = [];
  if (dl <= FB_DOCK_SNAP) cands.push(['left', dl]);
  if (dr <= FB_DOCK_SNAP) cands.push(['right', dr]);
  if (dt <= FB_DOCK_SNAP) cands.push(['top', dt]);
  if (db <= FB_DOCK_SNAP) cands.push(['bottom', db]);
  if (cands.length) {
    cands.sort((a, b) => a[1] - b[1]); // 角上两条边都够近：贴更近的那条
    floatDock = cands[0][0];
    floatSaveCfg({ dock: floatDock, pos: floatPos });
    floatApplyDock();
    return { dock: floatDock };
  }
  floatSaveCfg({ dock: null, pos: floatPos });
  return { dock: null };
});
ipcMain.handle('float:stats', () => {
  // CPU 用滚动采样那一份（每秒自算，取数不清零）：永远有上一拍的值，不会停在「测着呢」。
  const cpu = sampler.cpuPct;
  const memTotalGB = os.totalmem() / GB;
  const memUsedPct = sampler.mem ? Math.round((sampler.mem.used / sampler.mem.total) * 100) : null;
  const memUsedGB = sampler.mem ? +(sampler.mem.used / GB).toFixed(1) : +(memTotalGB - os.freemem() / GB).toFixed(1);
  return {
    cpu,
    memUsedPct: memUsedPct,
    memUsedGB: memUsedGB,
    memTotalGB: +memTotalGB.toFixed(1),
    gpu: sampler.gpuPct,
    gpuName: sampler.gpuName,
    net: sampler.net
      ? { down: fmtSpeed(sampler.net.down), up: fmtSpeed(sampler.net.up), name: sampler.net.name }
      : null
  };
});
/* 一键加速：真动手，但只动核心判过「已登记、可回收」的残留进程（优雅退出，白名单在核心里拦）。
 * 不碰正在用的应用、不强制、不清理你的文件；
 * 释放量只报「动手前后两次实扫的差值」（能力矩阵红线 1）：动手前先把每个目标 pid 的
 * 实测 RSS 记下来，退完再实扫一遍，活着没退的按差值算、真退掉的（复查里已不在）按
 * 动手前的实测值算；复查失败就不报释放量，只报退了几个——绝不拿动手前的预合计冒充实测。 */
const BOOST_BATCH = 12; // 一次最多收 12 个；超出的如实在结果里留数，不静默吞掉
async function runBoost() {
  let rep;
  try {
    rep = await runCore(['procs', 'status', '--json'], 30000);
  } catch (e) {
    return { ok: false, error: '读不到进程表，没动手：' + String((e && e.message) || e).slice(0, 120) };
  }
  const targets = (rep.residual || []).filter((x) => x && x.reclaimable && Number(x.pid) > 1);
  if (!targets.length) {
    return { ok: true, killed: 0, freedMB: 0, note: '没有可回收的残留进程，没什么需要加速的' };
  }
  const before = new Map(targets.map((x) => [String(x.pid), Number(x.rssKB || 0)]));
  const batch = targets.slice(0, BOOST_BATCH);
  const skipped = targets.length - batch.length;
  let killed = 0;
  const failed = [];
  for (const x of batch) {
    try {
      await runCore(['procs', 'kill', '--pid', String(x.pid), '--mode', 'grace', '--json'], 15000);
      killed++;
    } catch (e) {
      failed.push(String(x.name || x.pid) + '：' + String((e && e.message) || e).slice(0, 40));
    }
  }
  // 实测差值：动手后再实扫一遍进程表，按前后两次实测对账
  let freedKB = null;
  try {
    const after = await runCore(['procs', 'status', '--json'], 30000);
    const pool = [].concat(after.residual || [], after.procs || [], after.apps || []);
    const afterMap = new Map(pool.map((p) => [String(p && p.pid), Number(p && p.rssKB || 0)]));
    freedKB = 0;
    for (const x of batch) {
      const pid = String(x.pid), b = before.get(pid) || 0;
      if (afterMap.has(pid)) freedKB += Math.max(0, b - (afterMap.get(pid) || 0));
      else freedKB += b; // 复查里这个 pid 已经不在了：退出属实，按动手前的实测值计
    }
  } catch (e) { freedKB = null; /* 复查读不到：不报释放量，只报退了几个 */ }
  const freedPart = freedKB == null
    ? ''
    : '，前后两次实扫差值 ' + Math.round(freedKB / 1024) + ' MB 常驻内存';
  return {
    ok: killed > 0,
    killed,
    total: targets.length,
    skipped,
    freedMB: freedKB == null ? null : Math.round(freedKB / 1024),
    failed,
    note: (killed
      ? '让 ' + killed + ' 个残留进程优雅退出' + freedPart
      : '一个都没退成，可能都在忙或受系统保护')
      + (skipped > 0 ? '；另有 ' + skipped + ' 个这轮没收（一次最多 ' + BOOST_BATCH + ' 个，重按一次继续收）' : '')
      + (freedKB == null && killed > 0 ? '（退完后的复查没读到，这趟不报释放量）' : '')
  };
}
ipcMain.handle('float:boost', () => runBoost());
ipcMain.handle('core:boost', () => runBoost());

/* 常驻核心：装/卸用户级 LaunchAgent（不需要管理员密码）。 */
ipcMain.handle('core:agent', async (_e, opt) => {
  const on = !!(opt && opt.on);
  try {
    return { ok: true, data: await runCore([on ? 'install-agent' : 'uninstall-agent'], 30000) };
  } catch (e) {
    return { ok: false, error: String((e && e.message) || e) };
  }
});

/* 动作台账：核心记的每一笔（改了什么、原值、怎么回滚、验没验成）。 */
ipcMain.handle('core:actions', async () => {
  try {
    return { ok: true, data: await runCore(['actions', '--json'], 20000) };
  } catch (e) {
    return { ok: false, error: String((e && e.message) || e) };
  }
});
ipcMain.handle('float:go', (_e, page) => {
  const main = mainWindow();
  if (main) { main.show(); main.focus(); main.webContents.send('main:nav', String(page || 'home')); }
});
ipcMain.handle('float:menu', () => {
  if (!floatWin) return;
  Menu.buildFromTemplate([
    { label: '🛡️ 打开管家', click: () => { const m = mainWindow(); if (m) { m.show(); m.focus(); } } },
    { type: 'separator' },
    { label: '🙈 隐藏悬浮球（设置页可再开）', click: () => { floatVisible = false; floatSaveCfg({ visible: false }); floatShow(); } }
  ]).popup();
});

/* ===== 开发调试旗：--page=clean --shot=/tmp/x.png --scroll=600 ===== */
function argOf(name) {
  const hit = process.argv.slice(1).find((a) => a.startsWith('--' + name + '='));
  return hit ? hit.split('=').slice(1).join('=') : null;
}

function createWindow() {
  // 尺寸跟屏幕走：侧栏项目多，小窗会把底下几项裁掉点不到。取可用高度的九成、上限 920。
  const wa = (screen.getPrimaryDisplay().workAreaSize) || { width: 1300, height: 840 };
  const winW = Math.max(1120, Math.min(1360, wa.width - 160));
  const winH = Math.max(720, Math.min(920, wa.height - 70));
  const win = new BrowserWindow({
    width: winW,
    height: winH,
    minWidth: 1120,
    minHeight: 720,
    show: false,
    // 原生壳（2026-12-05 重设计）：macOS 侧栏吃系统泛光材质（vibrancy:'sidebar'），
    // 窗口不再写死一个背景色——正文由 CSS 令牌上色（跟随系统深浅即时切换），
    // 侧栏容器透明，泛光从底下透出来，这就是「软件不是网页」的分界线。
    // Win/Linux 没有 vibrancy：给一个跟主题令牌同源的底色，避免透明。
    ...(process.platform === 'darwin'
      ? { vibrancy: 'sidebar', visualEffectState: 'active' }
      : { backgroundColor: nativeTheme.shouldUseDarkColors ? '#1D1F23' : '#F5F5F7' }),
    title: '昱弘管家',
    icon: BRAND_ICON, // Win/Linux 的任务栏与窗口图标；mac 由 app.dock.setIcon 负责
    // macOS：首击即生效，避免刚打开第一次按标题栏只激活窗口
    acceptFirstMouse: true,
    titleBarStyle: process.platform === 'darwin' ? 'hiddenInset' : 'default',
    trafficLightPosition: { x: 16, y: 14 }, // 对齐侧栏首行光学中线
    webPreferences: {
      preload: path.join(__dirname, 'preload.js'),
      contextIsolation: true,
      nodeIntegration: false,
      sandbox: true,
      spellcheck: false
    }
  });

  // 等页面彻底加载完（样式/脚本/拖动区都到位）再显示，避免「刚打开拖不动」
  win.webContents.once('did-finish-load', () => {
    if (!win.isDestroyed()) { win.setMovable(true); win.show(); win.focus(); }
  });

  // 渲染层日志转发到终端（开发期排错用）
  win.webContents.on('console-message', (_e, _level, message, line, sourceId) => {
    console.log(`[renderer] ${message} (${path.basename(String(sourceId))}:${line})`);
  });

  // 外部链接一律走系统浏览器，不在应用内开新窗
  win.webContents.setWindowOpenHandler(({ url }) => {
    if (/^https?:/i.test(url)) shell.openExternal(url);
    return { action: 'deny' };
  });

  const page = argOf('page');
  win.loadFile(path.join(__dirname, '..', 'renderer', 'index.html'), page ? { hash: page } : undefined);

  // 自截图：不依赖屏幕录制权限，也不会被别的窗口挡在前面
  const shot = argOf('shot');
  if (shot) {
    win.webContents.once('did-finish-load', () => {
      const scroll = parseInt(argOf('scroll') || '0', 10) || 0;
      setTimeout(async () => {
        if (scroll) {
          await win.webContents.executeJavaScript('window.scrollTo(0,' + scroll + ')', true).catch(() => {});
          await new Promise((r) => setTimeout(r, 400));
        }
        const img = await win.webContents.capturePage();
        fs.writeFileSync(shot, img.toPNG());
        console.log('[shot] saved: ' + shot);
        app.quit();
      }, parseInt(argOf('shotdelay') || '2600', 10));
    });
  }
  return win;
}

/* ===== IPC：系统信息（快，不依赖核心） ===== */
ipcMain.handle('sys:info', () => ({
  platform: process.platform,
  arch: process.arch,
  hostname: os.hostname(),
  username: os.userInfo().username,
  uptime: os.uptime(),
  totalMemGB: +(os.totalmem() / GB).toFixed(1),
  freeMemGB: +(os.freemem() / GB).toFixed(1),
  electron: process.versions.electron,
  chrome: process.versions.chrome,
  appVersion: app.getVersion()
}));

ipcMain.handle('sys:stat', async () => {
  const memTotalGB = os.totalmem() / GB;
  const memFreeGB = os.freemem() / GB;
  let disk = null;
  try { disk = await diskFallback(); } catch (e) { disk = { error: String((e && e.message) || e) }; }
  return {
    platform: process.platform,
    hostname: os.hostname(),
    cpuCount: os.cpus().length,
    load1: +os.loadavg()[0].toFixed(2),
    memTotalGB: +memTotalGB.toFixed(1),
    memUsedGB: +(memTotalGB - memFreeGB).toFixed(1),
    memUsedPct: Math.round((1 - memFreeGB / memTotalGB) * 100),
    uptimeDays: +(os.uptime() / 86400).toFixed(1),
    uptimeHours: Math.floor(os.uptime() / 3600),
    freeDisk: disk
  };
});

/* ===== IPC：核心（磁盘编目 / 实时指标） ===== */
ipcMain.handle('core:disk', async (_e, opt) => {
  const scan = !!(opt && opt.scan);
  const dupes = !!(opt && opt.dupes);
  const args = scan ? ['disk', 'scan', '--json'] : ['disk', 'status', '--json'];
  if (dupes) args.push('--dupes');
  try {
    const data = await runCore(args, scan ? 320000 : (dupes ? 320000 : 25000), false, 'disk');
    return { ok: true, scan, dupes, data };
  } catch (e) {
    return { ok: false, scan, error: String((e && e.message) || e) };
  }
});

ipcMain.handle('core:stats', async () => {
  try {
    return { ok: true, data: await runCore(['stats', '--json'], 15000) };
  } catch (e) {
    return { ok: false, error: String((e && e.message) || e) };
  }
});

ipcMain.handle('core:status', async () => {
  try {
    return { ok: true, data: await runCore(['status', '--json'], 15000) };
  } catch (e) {
    return { ok: false, error: String((e && e.message) || e) };
  }
});

/* 进程实采：按应用归组（核心自采 ps）。处置只发优雅退出，白名单在核心里拦。 */
ipcMain.handle('core:procs', async () => {
  try {
    return { ok: true, data: await runCore(['procs', 'status', '--json'], 30000) };
  } catch (e) {
    return { ok: false, error: String((e && e.message) || e) };
  }
});

/* 浏览器扩展只读盘点（extensions 单跑一趟，毫秒级，进扩展页才调）。 */
ipcMain.handle('core:extensions', async () => {
  try {
    return { ok: true, data: await runCore(['extensions', 'status', '--json'], 30000) };
  } catch (e) {
    return { ok: false, error: String((e && e.message) || e) };
  }
});

/* C 盘搬家（Windows 能力）：status 只读盘点；run 一次搬一家，动手前有守卫与台账。 */
ipcMain.handle('core:move', async (_e, opt) => {
  const budget = Math.min(Math.max(Number(opt && opt.budget) || 60, 10), 600);
  try {
    return { ok: true, data: await runCore(['move', 'status', '--budget', String(budget), '--json'], budget * 1000 + 30000) };
  } catch (e) {
    return { ok: false, error: String((e && e.message) || e) };
  }
});
ipcMain.handle('core:moveRun', async (_e, opt) => {
  const src = String((opt && opt.path) || '');
  const to = String((opt && opt.to) || '');
  if (!src || !to) return { ok: false, error: '参数不齐（--path/--to），没动手' };
  try {
    return { ok: true, data: await runCore(['move', 'run', '--path', src, '--to', to, '--json'], 3600000, false, 'move') };
  } catch (e) {
    return { ok: false, error: String((e && e.message) || e) };
  }
});


ipcMain.handle('core:procsKill', async (_e, opt) => {
  const pid = Number(opt && opt.pid);
  if (!Number.isInteger(pid) || pid <= 1) return { ok: false, error: 'pid 不成立，没动手' };
  const mode = opt && opt.mode === 'force' ? 'force' : 'grace';
  try {
    return { ok: true, data: await runCore(['procs', 'kill', '--pid', String(pid), '--mode', mode, '--json'], 20000) };
  } catch (e) {
    return { ok: false, error: String((e && e.message) || e) };
  }
});

/* 网络实读四路：连接表 / 监听端口 / DNS 与代理 / 谁在走流量。 */
ipcMain.handle('core:net', async () => {
  try {
    return { ok: true, data: await runCore(['net', 'status', '--json', '--budget', '12'], 45000) };
  } catch (e) {
    return { ok: false, error: String((e && e.message) || e) };
  }
});

/* 硬件五块：system_profiler 七个类型 + pmset 日志，本机十几秒。 */
ipcMain.handle('core:hw', async () => {
  try {
    return { ok: true, data: await runCore(['hw', 'status', '--json'], 90000) };
  } catch (e) {
    return { ok: false, error: String((e && e.message) || e) };
  }
});

/* 安全盘点：只摊开不动手。--refresh 才现跑苹果那本常驻账（会弹一次授权）。 */
ipcMain.handle('core:security', async (_e, opt) => {
  const args = ['security', 'status', '--json'];
  if (opt && opt.refresh) args.push('--refresh');
  try {
    return { ok: true, data: await runCore(args, 120000, false, 'security') };
  } catch (e) {
    return { ok: false, error: String((e && e.message) || e) };
  }
});

/* 桌面与窗口只读一趟（窗标题要屏幕录制权限，没给就报读不到）。 */
ipcMain.handle('core:windows', async () => {
  try {
    return { ok: true, data: await runCore(['windows', 'status', '--json'], 30000) };
  } catch (e) {
    return { ok: false, error: String((e && e.message) || e) };
  }
});


/* ============================================================
 * 远程助手：局域网小服务。全部逻辑在 Go 核心（internal/remote +
 * `steward remote serve/stop/status`），主进程只做三件事
 * （契约唯一依据：docs/design/remote-IPC-契约.md）：
 *   起：spawn `steward remote serve`（stdio pipe，等 stdout「远程助手已在」前缀行才算起好，§1.1）；
 *   读：`steward remote status --json`（§1.2 的 JSON，判词只来自核心，界面不另算）；
 *   停：`steward remote stop`（没在跑时报非 0，按幂等处理，§1.3）。
 * 主进程不再自己起 node:http —— 手机页面直连核心的端口，这里不代理不中转（§0）。
 * ============================================================ */
let remoteKid = null; // serve 子进程；App 退出时必须 kill（SIGTERM，serve 自己收摊摘定态，§1.1）

function remoteStateView() {
  return runCore(['remote', 'status', '--json'], 15000);
}

/* 起 serve：前台长跑进程。失败（端口占用/绑址守卫拒绝）进程非 0 退出、stderr 带人话，
 * 原样带回；起好了 resolve 的是子进程本身（退出钩子要杀它）。 */
function remoteServeSpawn() {
  const bin = coreBinary();
  if (!bin) return Promise.reject(new Error('找不到核心程序 steward：resources/core 里还没有'));
  return new Promise((resolve, reject) => {
    let kid;
    try {
      kid = spawn(bin, ['remote', 'serve'], { stdio: ['ignore', 'pipe', 'pipe'], windowsHide: true, env: process.env });
    } catch (e) {
      return reject(new Error('起不了核心进程：' + String((e && e.message) || e)));
    }
    let buf = '', errbuf = '', done = false;
    const giveUp = (msg) => {
      if (done) return;
      done = true;
      clearTimeout(timer);
      try { kid.kill(); } catch (_) { /* 收不掉也让 exit 回调收尾 */ }
      reject(new Error(msg));
    };
    const timer = setTimeout(() => giveUp('核心 serve 起了 20 秒还没报「已起来」，先按失败收场'), 20000);
    kid.stdout.on('data', (d) => {
      buf += String(d);
      // 契约 §1.1：按前缀解析（「远程助手已在 …」），不按行号
      if (!done && buf.split('\n').some((l) => l.startsWith('远程助手已在'))) {
        done = true;
        clearTimeout(timer);
        resolve(kid);
      }
    });
    kid.stderr.on('data', (d) => { errbuf += String(d); });
    kid.on('exit', (code) => {
      remoteKid = null;
      giveUp(errbuf.trim().split('\n').slice(-2).join(' ').trim() || ('serve 自己退出了（退出码 ' + code + '）'));
    });
    kid.on('error', (e) => giveUp('起不了核心进程：' + String((e && e.message) || e)));
  });
}

ipcMain.handle('remote:state', async () => {
  try {
    return await remoteStateView(); // §1.2 的 JSON 原样递给渲染层
  } catch (e) {
    return { ok: false, running: false, reason: '核心读不到：' + String((e && e.message) || e) };
  }
});

ipcMain.handle('remote:start', async () => {
  // 已经在跑就不重复起：serve 起第二趟会顶掉定态文件，旧进程就成了没名分的孤儿
  try {
    const cur = await remoteStateView();
    if (cur && cur.running) return cur;
  } catch (_) { /* 状态读不到也照样试着起 */ }
  if (remoteKid) { try { remoteKid.kill(); } catch (_) {} remoteKid = null; }
  try {
    remoteKid = await remoteServeSpawn();
  } catch (e) {
    return { ok: false, running: false, reason: '起不来：' + String((e && e.message) || e) };
  }
  try {
    return await remoteStateView();
  } catch (e) {
    return { ok: false, running: false, reason: '进程起了，但状态读不到：' + String((e && e.message) || e) };
  }
});

ipcMain.handle('remote:stop', async () => {
  try {
    // remote stop 吐的是人话回执（「已通知 pid … 收摊」）不是 JSON，走 raw 模式
    await runCore(['remote', 'stop'], 15000, true);
  } catch (e) {
    const msg = String((e && e.message) || e);
    // §1.3：没在跑时 stop 报错非 0，按幂等处理；别的错才算真没停成
    if (!/没在跑|已经不在/.test(msg)) return { ok: false, running: false, reason: '停没成：' + msg };
  }
  try {
    return await remoteStateView();
  } catch (e) {
    return { ok: false, running: false, reason: '停完了，但状态读不到：' + String((e && e.message) || e) };
  }
});

app.on('will-quit', () => {
  if (remoteKid) { try { remoteKid.kill(); } catch (_) {} } // SIGTERM：serve 停服→摘定态→退 0
});

/* 体检：七条便宜判据，核心实查约 2 秒。 */
ipcMain.handle('core:check', async () => {
  try {
    return { ok: true, data: await runCore(['check', '--json'], 30000) };
  } catch (e) {
    return { ok: false, error: String((e && e.message) || e) };
  }
});

/* 装机清单：四个安装位置实扫，每个应用要开 Info.plist + codesign（本机实测 15 秒上下）。 */
ipcMain.handle('core:apps', async () => {
  try {
    return { ok: true, data: await runCore(['apps', 'status', '--json'], 90000) };
  } catch (e) {
    return { ok: false, error: String((e && e.message) || e) };
  }
});

/* 启动项与后台常驻审计：launchctl + plist + 登录项 + crontab。 */
ipcMain.handle('core:boot', async () => {
  try {
    return { ok: true, data: await runCore(['boot', 'status', '--json'], 60000) };
  } catch (e) {
    return { ok: false, error: String((e && e.message) || e) };
  }
});

/* 合盖保护：核心 lid on/off。开的那一下会弹一次系统授权（核心自己带到期还原）。 */
ipcMain.handle('core:lid', async (_e, opt) => {
  const on = !!(opt && opt.on);
  const minutes = Math.max(5, Math.min(720, parseInt((opt && opt.minutes) || '60', 10) || 60));
  const args = on ? ['lid', 'on', '--minutes', String(minutes)] : ['lid', 'off'];
  try {
    const out = await runCore(args, 90000, true);
    let status = null;
    try { status = await runCore(['status', '--json'], 15000); } catch (_) { /* 回读失败就只带回执 */ }
    return { ok: true, text: out.text, status };
  } catch (e) {
    return { ok: false, error: String((e && e.message) || e) };
  }
});

/* 卸载应用：路径必须来自核心 apps 的实测清单，界面不许自己拼路径。 */
ipcMain.handle('core:appsUninstall', async (_e, paths) => {
  const list = Array.isArray(paths) ? paths.filter((p) => typeof p === 'string' && p.endsWith('.app')).slice(0, 20) : [];
  if (!list.length) return { ok: false, error: '没给合法的 .app 路径' };
  const args = ['apps', 'uninstall', '--json'];
  for (const p of list) args.push('--path', p);
  try {
    return { ok: true, data: await runCore(args, 120000) };
  } catch (e) {
    return { ok: false, error: String((e && e.message) || e) };
  }
});

/* 应用残留查询：核心 apps residue，按 --bundle-id 查；不给就不查（乱猜包名会把
 * 别人的支持目录报成残留——这条规矩是核心定的，主进程只做字符白名单）。 */
ipcMain.handle('core:appsResidue', async (_e, opt) => {
  const bundle = opt && typeof opt.bundleId === 'string' ? opt.bundleId.trim().slice(0, 200) : '';
  if (!bundle || !STORE_NAME_OK.test(bundle)) return { ok: false, error: '要一个形如 com.example.app 的包名' };
  try {
    return { ok: true, data: await runCore(['apps', 'residue', '--bundle-id', bundle, '--json'], 60000) };
  } catch (e) {
    return { ok: false, error: String((e && e.message) || e) };
  }
});

/* 启动项停用/启用：核心 boot disable|enable，只动用户域；--label 必须来自核心
 * boot status 刚扫出来的实测清单（核心会拿 label 反查那份清单，查不到就停手）。
 * 改完核心自己再扫一遍回读，ok 只认「回读到的那一态正好是要的那一态」。 */
ipcMain.handle('core:bootToggle', async (_e, opt) => {
  const on = !!(opt && opt.on);
  const label = opt && typeof opt.label === 'string' ? opt.label.trim().slice(0, 300) : '';
  if (!label) return { ok: false, error: '要 --label 指一条启动项；不给就不动' };
  try {
    return { ok: true, data: await runCore(['boot', on ? 'enable' : 'disable', '--label', label, '--json'], 60000) };
  } catch (e) {
    return { ok: false, error: String((e && e.message) || e) };
  }
});

/* 屏幕常亮：用户级命令，不用管理员。开没真的生效以 status 回读为准——
 * 常驻核心没在跑时开关写了也不生效，核心自己会直说，界面照搬。 */
ipcMain.handle('core:keepawake', async (_e, opt) => {
  const on = !!(opt && opt.on);
  const display = !!(opt && opt.display);
  const args = on ? ['keepawake', 'on'] : ['keepawake', 'off'];
  if (on && display) args.push('--display');
  try {
    const out = await runCore(args, 15000, true);
    let status = null;
    try { status = await runCore(['status', '--json'], 15000); } catch (_) { /* 回读失败就只带回执 */ }
    return { ok: true, text: out.text, status };
  } catch (e) {
    return { ok: false, error: String((e && e.message) || e) };
  }
});

/* 真动手：把勾选的编目项移到废纸篓。
 * keys 只当"勾了哪几条"看，够不够格动手仍由核心按编目自己判（reclaim/measured），
 * 主进程不替它下这个结论。*/
ipcMain.handle('core:trash', async (_e, keys) => {
  const list = Array.isArray(keys) ? keys.filter((k) => typeof k === 'string' && k).slice(0, 60) : [];
  if (!list.length) return { ok: false, error: '没勾任何一项' };
  const args = ['disk', 'trash', '--json'];
  for (const k of list) args.push('--key', k);
  try {
    return { ok: true, data: await runCore(args, 180000) };
  } catch (e) {
    return { ok: false, error: String((e && e.message) || e) };
  }
});

/* ===== IPC：菜单栏图标（核心 tray；只有 macOS 成立） =====
 * 盘点只读；hide/show/close 才动手。key 是核心认的身份（盘上路径或 owner:归属名），
 * 主进程只当一条字符串搬运，够不够格动仍由核心判。 */
ipcMain.handle('tray:status', async () => {
  if (process.platform !== 'darwin') return { ok: false, error: '菜单栏图标管理只在 macOS 上成立' };
  try { return { ok: true, data: await runCore(['tray', 'status', '--json'], 25000) }; }
  catch (e) { return { ok: false, error: String((e && e.message) || e) }; }
});

ipcMain.handle('tray:action', async (_e, opt) => {
  if (process.platform !== 'darwin') return { ok: false, error: '菜单栏图标管理只在 macOS 上成立' };
  const act = opt && opt.act;
  const key = opt && typeof opt.key === 'string' ? opt.key.slice(0, 400) : '';
  const routes = { hide: 'hide', show: 'show', close: 'close' };
  if (!routes[act]) return { ok: false, error: '不认识这个动作' };
  if (!key) return { ok: false, error: '没给这一格的身份（key）' };
  try {
    const data = await runCore(['tray', routes[act], '--key', key, '--json'], act === 'close' ? 90000 : 60000);
    return { ok: true, data };
  } catch (e) {
    return { ok: false, error: String((e && e.message) || e) };
  }
});

ipcMain.handle('tray:allowax', async () => {
  if (process.platform !== 'darwin') return { ok: false, error: '菜单栏图标管理只在 macOS 上成立' };
  try { return { ok: true, data: await runCore(['tray', 'allow-ax', '--json'], 30000) }; }
  catch (e) { return { ok: false, error: String((e && e.message) || e) }; }
});

ipcMain.handle('action:demo', (_e, payload) => {
  // 还没接上真动作的按钮落在这里，只记日志不执行操作
  console.log('[action:demo]', JSON.stringify(payload));
  return { ok: true, recorded: payload && payload.title ? payload.title : 'unknown' };
});

app.whenReady().then(() => {
  // 自检/截图辅助：--theme=dark|light|system 指定外观（nativeTheme 同源驱动界面令牌）
  const themeArg = argOf('theme');
  if (['dark', 'light', 'system'].includes(themeArg)) nativeTheme.themeSource = themeArg;
  buildAppMenu(); // 原生中文应用菜单（快捷键全在菜单层）
  // 品牌：Dock/任务栏图标用正牌资产（mac 走 app.dock，Win/Linux 走窗参 icon）
  if (process.platform === 'darwin' && app.dock) app.dock.setIcon(BRAND_ICON);
  // 开发自检：FB_DOCK_TEST=1 时跑贴边全流程，不碰真实 userData。
  // 光标换成假光标（真实光标没法编程挪动），贴边→靠近滑出→走远贴回→展开全部确定性地过一遍。
  if (process.env.FB_DOCK_TEST) {
    app.setPath('userData', fs.mkdtempSync(path.join(os.tmpdir(), 'fb-test-')));
    createFloatBall();
    floatWin.webContents.once('did-finish-load', () => {
      setTimeout(async () => {
        try {
          const wa = screen.getPrimaryDisplay().workArea;
          const realCursor = screen.getCursorScreenPoint.bind(screen);
          let fakeCursor = { x: wa.x + wa.width / 2, y: wa.y + wa.height / 2 }; // 初始：离球远
          screen.getCursorScreenPoint = () => fakeCursor;
          const out = {};
          // 1. 品牌资产真的进球了（不许 emoji 兜底）；窗体收起态裁成圆、展开态放开
          out.brand = await floatWin.webContents.executeJavaScript(
            "document.querySelector('.ball img').naturalWidth > 0");
          out.clip = await floatWin.webContents.executeJavaScript(
            "getComputedStyle(document.body).clipPath");
          // 2. 松手贴边：松手点离右缘 SNAP 内 → 窗滑出屏、只留一条边，渲染端球滑到左缘
          out.dock = await floatWin.webContents.executeJavaScript(
            `steward.invoke('float:move',{x:${wa.x + wa.width - 20},y:${wa.y + 200},end:true})`);
          await new Promise((r) => setTimeout(r, 350));
          const b1 = floatWin.getBounds();
          out.dockOffscreen = b1.x >= wa.x + wa.width - FB_REVEAL - 1;
          out.dockClass = await floatWin.webContents.executeJavaScript(
            'document.body.className');
          // 3. 假光标挪到露出的球上 → 心跳把它滑出来
          fakeCursor = { x: wa.x + wa.width - 4, y: b1.y + 32 };
          await new Promise((r) => setTimeout(r, 400));
          const b2 = floatWin.getBounds();
          out.peekInBounds = b2.x + b2.width <= wa.x + wa.width;
          out.peekClass = await floatWin.webContents.executeJavaScript(
            'document.body.className');
          // 4. 人走远 → 心跳贴回去
          fakeCursor = { x: wa.x + wa.width / 2, y: wa.y + wa.height / 2 };
          await new Promise((r) => setTimeout(r, 400));
          const b3 = floatWin.getBounds();
          out.redocked = b3.x >= wa.x + wa.width - FB_REVEAL - 1;
          out.redockClass = await floatWin.webContents.executeJavaScript(
            'document.body.className');
          // 5. 贴边球也能展开面板（展开时窗回屏内）；展开着不许贴回去。
          //    走渲染端 setBig（真实悬停路径），IPC 直调不经过它、看不见 body.big。
          fakeCursor = { x: wa.x + wa.width - 4, y: b3.y + 32 };
          await floatWin.webContents.executeJavaScript('setBig(true)');
          await new Promise((r) => setTimeout(r, 350));
          const b4 = floatWin.getBounds();
          out.bigWidth = b4.width === 292;
          out.bigClip = await floatWin.webContents.executeJavaScript(
            "getComputedStyle(document.body).clipPath");
          out.bigInBounds = b4.x + b4.width <= wa.x + wa.width;
          out.bigStayedOut = b4.x >= wa.x + wa.width - FB_REVEAL - 1 ? false : true;
          await floatWin.webContents.executeJavaScript('setBig(false)');
          // 6. 其余三条边：各贴一次，方向都要对
          const sides = [];
          for (const s of ['left', 'top', 'bottom']) {
            fakeCursor = { x: wa.x + wa.width / 2, y: wa.y + wa.height / 2 }; // 先走远免得又被滑出
            const t = { left: [wa.x + 20, wa.y + 300], top: [wa.x + 400, wa.y + 20],
              bottom: [wa.x + 400, wa.y + wa.height - 20] }[s];
            const r = await floatWin.webContents.executeJavaScript(
              `steward.invoke('float:move',{x:${t[0]},y:${t[1]},end:true})`);
            await new Promise((r2) => setTimeout(r2, 120));
            const bb = floatWin.getBounds();
            const off = s === 'left' ? bb.x <= wa.x + 1
              : s === 'top' ? bb.y <= wa.y + 1
              : bb.y + bb.height >= wa.y + wa.height - FB_REVEAL + 1;
            sides.push(s + ':' + r.dock + (off ? '/滑对方向' : '/方向不对!'));
          }
          out.sides = sides.join(' ');
          screen.getCursorScreenPoint = realCursor;
          console.log('[fb-dock-test] ' + JSON.stringify(out));
          const ok = out.brand && out.dock.dock === 'right' && out.dockOffscreen &&
            /docked-right/.test(out.dockClass) && out.peekInBounds &&
            !/docked/.test(out.peekClass) && out.redocked &&
            /docked-right/.test(out.redockClass) && out.bigWidth &&
            out.bigInBounds && out.bigStayedOut &&
            out.sides === 'left:left/滑对方向 top:top/滑对方向 bottom:bottom/滑对方向' &&
            /circle/.test(out.clip) && out.bigClip === 'none';
          console.log(ok ? 'SELF-CHECK-OK' : 'SELF-CHECK-FAIL');
          app.exit(ok ? 0 : 1);
        } catch (e) { console.error('[fb-dock-test] err', e); app.exit(1); }
      }, 800);
    });
    return;
  }
  createWindow();
  createFloatBall();
  // 临时诊断（FB_DIAG=1）：同进程再造一扇最简透明窗，跟悬浮球并排对比
  if (process.env.FB_DIAG) {
    const d = new BrowserWindow({
      x: 1000, y: 0, width: 120, height: 120, frame: false, transparent: true,
      hasShadow: false, alwaysOnTop: true, resizable: false,
      webPreferences: { sandbox: true, contextIsolation: true, nodeIntegration: false }
    });
    d.loadURL('data:text/html,<body style="margin:0;background:transparent">' +
      '<div style="position:absolute;left:8px;top:8px;width:104px;height:104px;' +
      'border-radius:50%;background:rgb(178,34,34)"></div></body>');
    d.showInactive();
  }
  app.on('activate', () => {
    if (!mainWindow()) createWindow();
  });
});

app.on('window-all-closed', () => {
  if (process.platform !== 'darwin') app.quit();
});
