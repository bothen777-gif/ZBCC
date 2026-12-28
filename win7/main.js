'use strict';
// Win7 版外壳：启动 backend.exe，把它给出的本机页面显示在窗口里。
const { app, BrowserWindow, dialog, Menu } = require('electron');
const { spawn } = require('child_process');
const path = require('path');

const win32 = process.platform === 'win32';
app.setName('招标信息采集器');
if (win32) app.setPath('userData', path.join(process.env.LOCALAPPDATA || app.getPath('appData'), 'ZhaobiaoCaiji', 'webview7'));
app.disableHardwareAcceleration(); // 老显卡驱动常导致白屏，这个软件用不着显卡加速
let win = null, back = null, quitting = false;

function fail(msg) {
  if (quitting) return;
  quitting = true;
  dialog.showErrorBox('招标信息采集器', msg);
  app.quit();
}

function start() {
  Menu.setApplicationMenu(null);
  back = spawn(path.join(__dirname, win32 ? 'backend.exe' : 'backend'), [], { stdio: ['pipe', 'pipe', 'pipe'], windowsHide: true });
  let out = '', err = '';
  back.on('error', (e) => fail('采集程序启动失败，可能被杀毒软件拦截：' + e.message));
  back.on('exit', (code) => fail(`采集程序意外退出（${code}）。${err.slice(-400)}`));
  back.stderr.on('data', (d) => { err = (err + d).slice(-4000); });
  back.stdout.on('data', (d) => {
    if (win) return;
    out += d;
    const m = out.match(/^(http:\/\/127\.0\.0\.1:\d+)\/\?t=[0-9a-f]+(?=\r?\n)/m);
    if (m) open(m[0], m[1]);
  });
}

function open(url, origin) {
  win = new BrowserWindow({
    width: 1360, height: 860, minWidth: 960, minHeight: 600, show: false, title: '招标信息采集器',
    webPreferences: { nodeIntegration: false, contextIsolation: true, sandbox: true },
  });
  win.webContents.setWindowOpenHandler(() => ({ action: 'deny' }));
  win.webContents.on('will-navigate', (e, u) => { if (!u.startsWith(origin + '/')) e.preventDefault(); });
  win.once('ready-to-show', () => { win.show(); });
  win.on('closed', () => { win = null; app.quit(); });
  win.loadURL(url);
}

if (!app.requestSingleInstanceLock()) app.quit();
else {
  app.on('second-instance', () => { if (win) { if (win.isMinimized()) win.restore(); win.focus(); } });
  app.whenReady().then(start);
  app.on('before-quit', () => { quitting = true; if (back) back.stdin.end(); });
  app.on('window-all-closed', () => app.quit());
}
