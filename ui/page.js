// 注入到弹出的官网页面：底部一条工具栏，把页面上显示的公告交给软件。只在用户打开的这个窗口里运行。
(() => {
  if (window !== window.top || window.__zbBar) return; window.__zbBar = 1;
  const CFG = __CFG__, NAME = CFG.name; let total = 0, auto = false, busy = false, last = '', began = false, bar, msg, bAuto;
  const st = (e, o) => Object.assign(e.style, o), wait = (ms) => new Promise((r) => setTimeout(r, ms));
  const docs = () => { const a = [document]; document.querySelectorAll('iframe,frame').forEach((f) => { try { if (f.contentDocument && f.contentDocument.body) a.push(f.contentDocument); } catch (e) { } }); return a; };
  const sig = () => docs().map((d) => [...d.querySelectorAll('a')].map((a) => a.textContent.trim()).filter((t) => t.length > 9).join('|')).join('#');
  const pwd = () => docs().some((d) => [...d.querySelectorAll('input[type=password]')].some((e) => e.getClientRects().length));
  const idle = CFG.login ? '请登录您自己的账号，再打开公告列表，列表出来后会自动收下' : '请在网页上输入验证码、点查询，列表出来后会自动收下';
  async function grab(hand) {
    if (!hand && pwd()) { last = sig(); say(CFG.login ? '请登录您自己的账号。账号密码只交给这个网站，软件不读取也不保存' : idle); return null; } // 登录页的内容不收
    if (busy) return null; busy = true; let r = { found: 0, added: 0, done: false };
    try {
      for (const d of docs()) {
        const c = d.documentElement.cloneNode(true); c.querySelectorAll('script,style,svg,img,#zb-bar').forEach((e) => e.remove());
        const x = JSON.parse(await window.__zbGrab(d.URL && d.URL.startsWith('http') ? d.URL : location.href, c.outerHTML));
        if (x.error) { say(x.error); return null; } r.found += x.found; r.added += x.added; r.done = r.done || x.done;
      }
      total += r.added; last = sig();
      say(r.found ? `这一页认出 ${r.found} 条，新收 ${r.added} 条，共收 ${total} 条` : (hand ? '这一页没有认出招标公告。' + (CFG.login ? '请登录后打开公告列表' : '请先输入验证码并点网页上的“查询”，等列表出来') : idle));
      if (CFG.login && r.found && !hand && !auto && !began) { began = true; setTimeout(() => auto || turn(), 1500); } // 登录后认出列表，自己接着往后翻
      return r;
    } catch (e) { say('没有收成：' + e.message); return null; } finally { busy = false; }
  }
  const say = (t) => { if (msg) msg.textContent = t; };
  function next() {
    for (const d of docs()) for (const a of d.querySelectorAll('a,button,li,span')) {
      const t = (a.textContent || a.title || '').replace(/\s/g, ''); if (!/^(下一页|下页|后一页|>|›|»|下一页[>»]+)$/.test(t)) continue;
      if (a.disabled || /disabled|dis\b/.test(a.className + ' ' + (a.parentNode && a.parentNode.className)) || !a.getClientRects().length) continue; return a;
    } return null;
  }
  const keep = (v) => { try { v ? sessionStorage.setItem('zbAuto', JSON.stringify(v)) : sessionStorage.removeItem('zbAuto'); } catch (e) { } };
  const kept = () => { try { const v = JSON.parse(sessionStorage.getItem('zbAuto')); sessionStorage.removeItem('zbAuto'); return v && Date.now() - v.t < 60000 ? v : null; } catch (e) { return null; } };
  async function turn() {
    auto = !auto; bAuto.textContent = auto ? '停止翻页' : '自动翻页'; let r = auto && await grab(true);
    while (auto) {
      if (!r || !r.found) { say('没有认出公告，先停下。如果又要验证码，请输入后再点“自动翻页”'); break; }
      if (r.done) { say(`已经翻到所选时间之前，共收 ${total} 条。可以点“完成”`); break; }
      const n = next(); if (!n) { say(`没有下一页了，共收 ${total} 条。可以点“完成”`); break; }
      const old = sig(); await wait(CFG.login ? 18000 + Math.random() * 12000 : CFG.slow ? 6400 + Math.random() * 4800 : 3500 + Math.random() * 3000); if (!auto) break; keep({ t: Date.now(), total }); n.click(); // 整页刷新的网站，刷新后接着翻
      let i = 0; while (auto && i++ < 60 && sig() === old) await wait(300);
      if (sig() === old) { keep(); say('页面没有变化，先停下。如果弹出了验证码，请输入后再点“自动翻页”'); break; }
      keep(); await wait(600); r = await grab(true);
    } auto = false; bAuto.textContent = '自动翻页';
  }
  function build() {
    if (!document.body || document.getElementById('zb-bar')) return;
    bar = document.createElement('div'); bar.id = 'zb-bar';
    st(bar, { position: 'fixed', left: '0', right: '0', bottom: '0', zIndex: '2147483647', background: '#0f3b2e', color: '#fff', font: '14px/1.5 "Microsoft YaHei",sans-serif', padding: '10px 16px', display: 'flex', alignItems: 'center', boxSizing: 'border-box' });
    const b = (t, f, main) => { const e = document.createElement('button'); e.type = 'button'; e.textContent = t; st(e, { font: 'inherit', marginLeft: '10px', padding: '6px 14px', border: '1px solid #f2c14e', borderRadius: '6px', cursor: 'pointer', background: main ? '#f2c14e' : 'transparent', color: main ? '#1c2b24' : '#fff', width: 'auto', height: 'auto', flex: 'none' }); e.onclick = f; return e; };
    const n = document.createElement('b'); n.textContent = NAME; st(n, { marginRight: '14px', flex: 'none' });
    msg = document.createElement('span'); st(msg, { flex: '1', minWidth: '0' });
    bAuto = b('自动翻页', turn);
    if (CFG.view) { say('看公告'); bar.append(n, msg, b('关闭', () => window.__zbDone(), true)); document.body.append(bar); return; }
    bar.append(n, msg); if (CFG.login) bar.append(b('打开公告列表', () => { location.href = CFG.home; })); bar.append(b('采集本页', () => grab(true)), bAuto, b('完成', () => window.__zbDone(), true));
    document.body.append(bar); document.body.style.paddingBottom = '64px';
    const k = kept(); if (k) { total = k.total; setTimeout(turn, 800); } else grab();
    let t; new MutationObserver(() => { clearTimeout(t); t = setTimeout(() => { if (!auto && sig() !== last) grab(); }, 1200); }).observe(document.documentElement, { childList: true, subtree: true });
  }
  document.readyState === 'loading' ? document.addEventListener('DOMContentLoaded', build) : build();
})();
