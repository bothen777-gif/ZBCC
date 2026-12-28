// 真正打开窗口走一遍：node smoke.js 调试端口 截图目录 [full]
const fs = require('fs'), [, , port, dir, full] = process.argv, wait = (ms) => new Promise((r) => setTimeout(r, ms));
(async () => {
  let t; for (let i = 0; i < 60 && !t; i++) { try { t = (await (await fetch(`http://127.0.0.1:${port}/json`)).json()).find((x) => x.type === 'page' && x.url.startsWith('http://127.0.0.1')); } catch { } await wait(1000); }
  if (!t) throw Error('窗口没有打开');
  const ws = new WebSocket(t.webSocketDebuggerUrl), P = new Map(); let id = 0; await new Promise((r) => (ws.onopen = r));
  const errs = []; ws.onmessage = (m) => { const d = JSON.parse(m.data); if (d.id) { P.get(d.id)(d); P.delete(d.id); } else if (d.method === 'Runtime.exceptionThrown') errs.push(d.params.exceptionDetails.exception?.description || d.params.exceptionDetails.text); };
  const send = (method, params = {}) => new Promise((r) => { P.set(++id, r); ws.send(JSON.stringify({ id, method, params })); });
  const ev = async (e) => { const r = (await send('Runtime.evaluate', { expression: e, awaitPromise: true, returnByValue: true, userGesture: true })).result; if (r.exceptionDetails) throw Error(e + ' → ' + r.exceptionDetails.exception?.description); return r.result.value; };
  const until = async (e, s = 30) => { for (let i = 0; i < s * 4; i++) { if (await ev(e)) return; await wait(250); } throw Error('等不到：' + e); };
  const shot = async (n) => fs.writeFileSync(`${dir}/${n}.png`, Buffer.from((await send('Page.captureScreenshot')).result.data, 'base64'));
  await send('Runtime.enable'); await until("!!document.querySelector('.empty,.row') && !!document.querySelector('.ck')");
  console.log('内核', (await (await fetch(`http://127.0.0.1:${port}/json/version`)).json()).Browser, '窗口', await ev("document.title+' '+innerWidth+'x'+innerHeight"));
  await ev("bNew.click()"); await until("dNew.open"); await wait(300); await shot('1-new'); console.log(await ev("catN.textContent"));
  if (full) { await ev("nGo.click()"); await until("!!document.querySelector('.row')"); await ev("document.querySelector('.row').click()"); await until("!!document.querySelector('#body table')"); await shot('2-detail'); await ev("dX.click()"); } else await ev("dNew.close()");
  await ev("bSites.click()"); await until("dSites.open"); await wait(300); await shot('3-sites'); console.log(await ev("cSum.textContent")); await ev("dSites.close()");
  await ev("bReg.click()"); await until("dLic.open"); await wait(300); await shot('4-reg'); console.log(await ev("lP.textContent"), /^([A-Z2-9]{4}-){3}[A-Z2-9]{4}$/.test(await ev("lM.value")));
  await ev("lI.value='abc';lF.requestSubmit()"); await until("lE.textContent.includes('不对')"); await ev("dLic.close()");
  if (errs.length) throw Error(errs.join('\n')); console.log('SMOKE OK'); await Promise.race([send('Page.close'), wait(1500)]); process.exit(0);
})().catch((e) => { console.error('SMOKE FAIL', e.message); process.exit(1); });
