'use strict';
// Win7 版外壳：启动 backend.exe，把它给出的本机页面显示在窗口里。
const { app, BrowserWindow, dialog, ipcMain, Menu } = require('electron');
const { spawn } = require('child_process');
const http = require('http');
const path = require('path');

const win32 = process.platform === 'win32';
app.setName('招标信息采集器');
if (win32) app.setPath('userData', path.join(process.env.LOCALAPPDATA || app.getPath('appData'), 'ZhaobiaoCaiji', 'webview7'));
app.disableHardwareAcceleration(); // 老显卡驱动常导致白屏，这个软件用不着显卡加速
let win = null, back = null, quitting = false, api = null, page = null;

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
    out += d;
    if (win) {
      const l = out.split('\n'); out = l.pop();
      for (const x of l) {
        if (x.startsWith('OPENPAGE ')) openPage(JSON.parse(x.slice(9)));
        else if (x.startsWith('CLOSEPAGE ') && page && page.n === +x.slice(10)) page.w.destroy();
      }
      return;
    }
    const m = out.match(/^(http:\/\/127\.0\.0\.1:\d+)\/\?t=[0-9a-f]+(?=\r?\n)/m);
    if (m) { out = ''; api = { origin: m[1], token: m[0].split('?t=')[1] }; open(m[0], m[1]); }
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
  win.on('closed', () => { win = null; if (page) page.w.destroy(); app.quit(); });
  win.loadURL(url);
}

function post(name, body) {
  return new Promise((done) => {
    const r = http.request(api.origin + '/api/' + name, { method: 'POST', headers: { 'X-Token': api.token } }, (q) => {
      const b = []; q.on('data', (d) => b.push(d)); q.on('end', () => done(Buffer.concat(b).toString()));
    });
    r.on('error', () => done('{"error":"软件主窗口已经关闭"}'));
    r.end(JSON.stringify(body));
  });
}

// 弹出官网，由用户自己输验证码、点查询；页面上显示的公告交给采集程序。
function openPage(p) {
  if (!/^https?:\/\//.test(p.url)) return;
  if (page) page.w.destroy();
  const w = new BrowserWindow({
    width: 1240, height: 800, title: p.name,
    webPreferences: { nodeIntegration: false, contextIsolation: true, sandbox: true, partition: 'persist:page', preload: path.join(__dirname, 'page.js'), additionalArguments: ['--zb-cfg=' + encodeURIComponent(p.cfg)] },
  });
  const me = page = { w, n: p.n, id: p.id };
  w.webContents.setWindowOpenHandler(({ url }) => (/^https?:\/\//.test(url) ? { action: 'allow', overrideBrowserWindowOptions: { webPreferences: { nodeIntegration: false, contextIsolation: true, sandbox: true, partition: 'persist:page', preload: undefined } } } : { action: 'deny' }));
  w.webContents.on('will-navigate', (e, u) => { if (!/^https?:\/\//.test(u)) e.preventDefault(); });
  w.on('closed', () => { if (page === me) page = null; post('pageclosed', { n: p.n }); });
  w.loadURL(p.url).catch(() => {});
}
ipcMain.handle('zb-grab', (e, url, html) => (page && e.sender === page.w.webContents ? post('grab', { id: page.id, url: String(url), html: String(html) }) : '{"error":"窗口已失效"}'));
ipcMain.on('zb-done', (e) => { if (page && e.sender === page.w.webContents) page.w.close(); });

if (!app.requestSingleInstanceLock()) app.quit();
else {
  app.on('second-instance', () => { if (win) { if (win.isMinimized()) win.restore(); win.focus(); } });
  app.whenReady().then(start);
  app.on('before-quit', () => { quitting = true; if (back) back.stdin.end(); });
  app.on('window-all-closed', () => app.quit());
}
