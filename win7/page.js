'use strict';
// 弹出的官网窗口的预加载脚本：在与网页隔开的环境里放工具栏，网页自己的脚本碰不到这两个函数。
const { ipcRenderer } = require('electron');
const name = (process.argv.find((a) => a.startsWith('--zb-name=')) || '').slice(10);
window.__zbGrab = (url, html) => ipcRenderer.invoke('zb-grab', url, html);
window.__zbDone = () => ipcRenderer.send('zb-done');
__PAGEJS__
