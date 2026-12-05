// —— 迁移自 /tmp/fzcap（2026-12-05）：原硬编码路径已改为环境变量驱动 ——
// 凭证文件（chrome_cookies.json）**不入库**，必须用 FZ_COOKIE_FILE 指向仓库外的本地文件。
const path = require('path');
const OUT_DIR = process.env.FZ_OUT_DIR || path.join(__dirname, 'out');
const COOKIE_FILE = process.env.FZ_COOKIE_FILE || '';
const PROFILE_DIR = process.env.FZ_PROFILE_DIR || path.join(OUT_DIR, 'profile');
const { chromium } = require('playwright');
(async () => {
  // 有头模式 + 真实 Chrome 指纹
  const browser = await chromium.launch({ headless: false, channel: 'chrome',
    proxy: { server: 'http://127.0.0.1:8899' },
    args: ['--ignore-certificate-errors','--disable-blink-features=AutomationControlled','--start-maximized'] });
  const ctx = await browser.newContext({
    userAgent: 'Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36',
    viewport: { width: 1440, height: 900 }, ignoreHTTPSErrors: true, locale: 'zh-CN',
    extraHTTPHeaders: { 'Accept-Language': 'zh-CN,zh;q=0.9' } });
  // 去掉 webdriver 标记
  await ctx.addInitScript(() => { Object.defineProperty(navigator,'webdriver',{get:()=>undefined}); });
  const page = await ctx.newPage();
  const hits=[];
  page.on('response', async r => {
    if (/poller/.test(r.url())) {
      const t = await r.text().catch(()=>'');
      hits.push({url:r.url().slice(0,120), status:r.status(), len:t.length, cap:/captcha|x5secdata/.test(t)});
    }
  });
  await page.goto('https://sijipiao.fliggy.com/ie/flight_search_result.htm?tripType=0&depCity=BJS&arrCity=BKK&depCityName=%E5%8C%97%E4%BA%AC&arrCityName=%E6%9B%BC%E8%B0%B7&depDate=2026-12-05',
    { waitUntil:'domcontentloaded', timeout:45000 });
  await page.waitForTimeout(15000);
  console.log('TITLE', await page.title());
  console.log('POLLER RESPONSES:', JSON.stringify(hits, null, 1));
  const txt = await page.evaluate(()=>document.body.innerText.slice(0,600));
  console.log('BODY:', txt);
  await page.screenshot({path: path.join(OUT_DIR, 'headed.png')});
  await browser.close();
})();
