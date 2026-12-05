// —— 迁移自 /tmp/fzcap（2026-12-05）：原硬编码路径已改为环境变量驱动 ——
// 凭证文件（chrome_cookies.json）**不入库**，必须用 FZ_COOKIE_FILE 指向仓库外的本地文件。
const path = require('path');
const OUT_DIR = process.env.FZ_OUT_DIR || path.join(__dirname, 'out');
const COOKIE_FILE = process.env.FZ_COOKIE_FILE || '';
const PROFILE_DIR = process.env.FZ_PROFILE_DIR || path.join(OUT_DIR, 'profile');
const { chromium } = require('playwright');
(async () => {
  const browser = await chromium.launch({ headless: true, channel: 'chrome',
    proxy: { server: 'http://127.0.0.1:8899' }, args: ['--ignore-certificate-errors'] });
  const ctx = await browser.newContext({
    userAgent: 'Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36',
    viewport: { width: 1440, height: 900 }, ignoreHTTPSErrors: true, locale: 'zh-CN' });
  const page = await ctx.newPage();
  await page.goto('https://r.fliggy.com/', { waitUntil:'domcontentloaded', timeout:45000 });
  await page.waitForTimeout(2000);
  const direct = await page.evaluate(async () => {
    const u='/cheapestCalendar/pc?bizType=1&searchBy=&depCityCode=BJS&arrCityCode=BKK&leaveDate=2026-12-05&calendarType=0&tripType=0';
    const r = await fetch(u, {credentials:'omit'});
    return (await r.text()).slice(0,600);
  });
  console.log('SAME-ORIGIN DIRECT:', direct);
  await browser.close();
})();
