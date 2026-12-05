'use strict';
/* 昱弘管家 · preload：只暴露白名单能力，不给渲染层 Node 权限 */
const { contextBridge, ipcRenderer } = require('electron');

const ALLOWED = ['sys:info', 'sys:stat', 'core:disk', 'core:stats', 'core:status', 'core:keepawake',
  'core:trash', 'core:check', 'core:apps', 'core:boot', 'core:lid', 'core:appsUninstall', 'action:demo', 'ui:modules',
  'core:procs', 'core:procsKill', 'core:net', 'core:hw', 'core:security', 'core:windows', 'core:boost', 'core:actions', 'core:agent', 'core:extensions', 'core:move', 'core:moveRun', 'core:appsResidue', 'core:bootToggle', 'core:cancel', 'shell:open', 'remote:state', 'remote:start', 'remote:stop',
  'tray:status', 'tray:action', 'tray:allowax',
  'store:status', 'store:installed', 'store:search', 'store:install', 'store:uninstall', 'store:upgrade', 'store:outdated', 'store:task',
  'float:state', 'float:toggle', 'float:hover', 'float:move', 'float:stats', 'float:boost', 'float:go', 'float:menu',
  'ctx:open', 'badges:update', 'theme:get', 'theme:set', 'ledger:export'];
const ON = ['main:nav', 'main:float-do', 'float:dock', 'store:progress',
  'cmdk:open', 'insp:toggle', 'rescan:current', 'nav:goto', 'ledger:export', 'help:shortcuts'];

contextBridge.exposeInMainWorld('steward', {
  platform: process.platform,
  invoke: (channel, payload) => {
    if (!ALLOWED.includes(channel)) {
      return Promise.reject(new Error('channel not allowed: ' + channel));
    }
    return ipcRenderer.invoke(channel, payload);
  },
  on: (channel, cb) => {
    if (!ON.includes(channel)) return;
    ipcRenderer.on(channel, (_e, data) => cb(data));
  }
});
