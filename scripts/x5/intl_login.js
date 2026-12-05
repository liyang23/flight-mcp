// —— 迁移自 /tmp/fzcap（2026-12-05）：原硬编码路径已改为环境变量驱动 ——
// 凭证文件（chrome_cookies.json）**不入库**，必须用 FZ_COOKIE_FILE 指向仓库外的本地文件。
const path = require('path');
const OUT_DIR = process.env.FZ_OUT_DIR || path.join(__dirname, 'out');
const COOKIE_FILE = process.env.FZ_COOKIE_FILE || '';
const PROFILE_DIR = process.env.FZ_PROFILE_DIR || path.join(OUT_DIR, 'profile');
const { chromium } = require('playwright');
const fs = require('fs');
(async () => {
  const ck = JSON.parse(fs.readFileSync(COOKIE_FILE, 'utf8'));
  const browser = await chromium.launch({ headless: true, channel: 'chrome',
    proxy: { server: 'http://127.0.0.1:8899' },
    args: ['--ignore-certificate-errors','--disable-blink-features=AutomationControlled'] });
  const ctx = await browser.newContext({
    userAgent: 'Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/157.0.0.0 Safari/537.36',
    viewport: { width: 1440, height: 900 }, ignoreHTTPSErrors: true, locale: 'zh-CN',
    timezoneId: 'Asia/Shanghai',
  });
  // 注入所有 cookie
  const cookies = [];
  for (const [host, cs] of Object.entries(ck)) {
    for (const [name, value] of Object.entries(cs)) {
      cookies.push({ name, value, domain: host, path: '/', secure: true });
    }
  }
  await ctx.addCookies(cookies);
  console.log('注入 cookie 数:', cookies.length);
  const page = await ctx.newPage();
  page.on('response', async r => {
    if (/poller|fareInfo/.test(r.url())) {
      const t = await r.text().catch(()=> '');
      console.log('RESP', r.status(), r.url().slice(0,120), 'len=' + t.length);
      console.log('   HEAD:', t.slice(0,300).replace(/\n/g,' '));
    }
  });
  const url = 'https://sijipiao.fliggy.com/ie/flight_search_result.htm?tripType=0&depCity=BJS&arrCity=BKK&depCityName=%E5%8C%97%E4%BA%AC&arrCityName=%E6%9B%BC%E8%B0%B7&depDate=2026-12-20&searchBy=1281';
  await page.goto(url, { waitUntil: 'domcontentloaded', timeout: 60000 });
  await page.waitForTimeout(15000);
  const txt = await page.evaluate(() => document.body.innerText.slice(0, 600));
  console.log('=== 页面文本 ===\n' + txt);
  await browser.close();
})();
