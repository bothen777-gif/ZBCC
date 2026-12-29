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
  await send('Runtime.enable'); await until("!!document.querySelector('.empty,.row') && !!document.querySelector('.cat')");
  console.log('内核', (await (await fetch(`http://127.0.0.1:${port}/json/version`)).json()).Browser, '窗口', await ev("document.title+' '+innerWidth+'x'+innerHeight"));
  await shot('0-list'); await ev("nGoP.click()"); await until("!pGo.hidden"); await wait(300); await shot('1-go'); console.log(await ev("sA4.textContent"));
  if (full) { await ev("document.querySelector('#cS label:last-child input').click();nGo.click()"); await until("!!document.querySelector('.row')"); await ev("document.querySelector('.row').click()"); await until("!!document.querySelector('#body table')"); await shot('2-detail'); await ev("dX.click()"); }
  await ev("nCat.click()"); await until("cSum.textContent.includes('共 8')"); await wait(300); await shot('3-sites'); console.log(await ev("cSum.textContent"));
  if (await ev("document.body.innerText.includes('安徽省')")) throw Error('目录里不该列出具体网站');
  // 自己加一个网站，弹出真网页，看工具栏能不能收到公告
  await ev("[...document.querySelectorAll('#cMine button')].find(b=>b.textContent==='添加一个网站').click();(()=>{const [a,u]=document.querySelectorAll('.siter .in');a.value='宿州市发展改革委';u.value='https://fagaiwei.ahsz.gov.cn/';a.oninput();u.oninput()})();[...document.querySelectorAll('#cMine button')].find(b=>b.textContent==='保存').click()");
  await until("S.sites&&S.sites.length===1&&[...document.querySelectorAll('.siter button')].some(b=>b.textContent==='打开网页'&&!b.disabled)"); await ev("[...document.querySelectorAll('.siter button')].find(b=>b.textContent==='打开网页').click()");
  let p2; for (let i = 0; i < 80 && !p2; i++) { p2 = (await (await fetch(`http://127.0.0.1:${port}/json`)).json()).find((x) => x.type === 'page' && x.url.includes('ahsz.gov.cn')); await wait(500); }
  if (!p2) throw Error('网页没有弹出来');
  const w2 = new WebSocket(p2.webSocketDebuggerUrl), P2 = new Map(); let i2 = 0; await new Promise((r) => (w2.onopen = r)); w2.onmessage = (m) => { const d = JSON.parse(m.data); if (P2.has(d.id)) { P2.get(d.id)(d.result); P2.delete(d.id); } };
  const s2 = (method, params) => new Promise((r) => { P2.set(++i2, r); w2.send(JSON.stringify({ id: i2, method, params })); }), e2 = async (e) => (await Promise.race([s2('Runtime.evaluate', { expression: e, returnByValue: true }), wait(5000)]))?.result?.value;
  const go2 = (u) => s2('Page.navigate', { url: u }); await go2('https://fagaiwei.ahsz.gov.cn/fgzx/zhzx/tzgg/index.html');
  let bar = ''; for (let i = 0; i < 120 && !/认出 \d+ 条/.test(bar); i++) { await wait(500); bar = await e2("document.getElementById('zb-bar')?.innerText||''") || ''; }
  console.log('弹出网页', bar.replace(/\s+/g, ' ')); if (!/认出 \d+ 条/.test(bar)) throw Error('没有收到公告'); if (await e2("typeof __zbGrab") !== 'undefined') throw Error('网页能碰到采集函数');
  fs.writeFileSync(`${dir}/5-page.png`, Buffer.from((await s2('Page.captureScreenshot')).data, 'base64'));
  await e2("[...document.querySelectorAll('#zb-bar button')].pop().click()"); await wait(1500); if ((await (await fetch(`http://127.0.0.1:${port}/json`)).json()).some((x) => x.url.includes('ahsz.gov.cn'))) throw Error('点完成后没有关窗');
  await until("+nN.textContent>0"); await ev("nList.click();pill.hidden||pill.click()"); await until("!!document.querySelector('.row')"); await shot('6-got');
  await ev("bReg.click()"); await until("dLic.open"); await wait(300); await shot('4-reg'); console.log(await ev("document.querySelector('.cust').innerText")); console.log(await ev("lP.textContent"), /^([A-Z2-9]{4}-){3}[A-Z2-9]{4}$/.test(await ev("lM.value")));
  await ev("lI.value='abc';lF.requestSubmit()"); await until("lE.textContent.includes('不对')"); await ev("dLic.close()");
  if (errs.length) throw Error(errs.join('\n')); console.log('SMOKE OK'); await Promise.race([send('Page.close'), wait(1500)]); process.exit(0);
})().catch((e) => { console.error('SMOKE FAIL', e.message); process.exit(1); });
