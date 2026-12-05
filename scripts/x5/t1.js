// —— 迁移自 /tmp/fzcap（2026-12-05）：原硬编码路径已改为环境变量驱动 ——
// 凭证文件（chrome_cookies.json）**不入库**，必须用 FZ_COOKIE_FILE 指向仓库外的本地文件。
const path = require('path');
const OUT_DIR = process.env.FZ_OUT_DIR || path.join(__dirname, 'out');
const COOKIE_FILE = process.env.FZ_COOKIE_FILE || '';
const PROFILE_DIR = process.env.FZ_PROFILE_DIR || path.join(OUT_DIR, 'profile');
const { createSession, query } = require('./fliggy_intl_session.js');
(async () => {
  console.log('启动浏览器...');
  const { browser, page } = await createSession(COOKIE_FILE);
  console.log('session 就绪');
  console.time('query');
  const r = await Promise.race([
    query(page, 'BJS', 'BKK', '北京', '曼谷', '2026-12-20'),
    new Promise(res => setTimeout(() => res({ok:false, reason:'timeout'}), 60000)),
  ]);
  console.timeEnd('query');
  console.log('结果:', r.ok ? `OK ${(r.data.flightItems||[]).length}班` : `${r.reason} ${r.err||''} len=${r.len||''}`);
  console.log('raw head:', (r.raw||'').slice(0,200));
  await browser.close();
})();
