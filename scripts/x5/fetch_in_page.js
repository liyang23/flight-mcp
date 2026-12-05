// —— 迁移自 /tmp/fzcap（2026-12-05）：原硬编码路径已改为环境变量驱动 ——
// 凭证文件（chrome_cookies.json）**不入库**，必须用 FZ_COOKIE_FILE 指向仓库外的本地文件。
const path = require('path');
const OUT_DIR = process.env.FZ_OUT_DIR || path.join(__dirname, 'out');
const COOKIE_FILE = process.env.FZ_COOKIE_FILE || '';
const PROFILE_DIR = process.env.FZ_PROFILE_DIR || path.join(OUT_DIR, 'profile');
const { chromium } = require('playwright');
const fs = require('fs');
const TARGET='https://sijipiao.fliggy.com/ie/flight_search_result.htm?spm=181.11358650.flight.dflightSearch2&tripType=0&depCity=BJS&arrCity=BKK&depCityName=%E5%8C%97%E4%BA%AC&arrCityName=%E6%9B%BC%E8%B0%B7&depDate=2026-12-05';
(async () => {
  const browser = await chromium.launch({ headless: true, channel: 'chrome',
    proxy: { server: 'http://127.0.0.1:8899' }, args: ['--ignore-certificate-errors'] });
  const ctx = await browser.newContext({
    userAgent: 'Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36',
    viewport: { width: 1440, height: 900 }, ignoreHTTPSErrors: true, locale: 'zh-CN' });
  const page = await ctx.newPage();
  await page.goto(TARGET, { waitUntil:'domcontentloaded', timeout:45000 });
  await page.waitForTimeout(8000);

  // 在页面上下文内用 fetch 复现 poller 请求
  const res = await page.evaluate(async () => {
    const journey = [{depCityCode:"BJS",arrCityCode:"BKK",depCityName:"北京",arrCityName:"曼谷",
                      depDate:"2026-12-05",selectedFlights:[]}];
    const p = new URLSearchParams({
      supportMultiTrip:"true", searchBy:"", childPassengerNum:"0", infantPassengerNum:"0",
      searchJourney: JSON.stringify(journey), callback:"jsonp_cb"
    });
    const url = "/ie/flight_search_result_poller.do?" + p.toString();
    try {
      const r = await fetch(url, {credentials:"include", headers:{"Accept":"*/*"}});
      const t = await r.text();
      return {status:r.status, len:t.length, head:t.slice(0,3000)};
    } catch(e) { return {err: String(e)}; }
  });
  console.log('STATUS', res.status, 'LEN', res.len);
  console.log('HEAD:', res.head);
  fs.writeFileSync(path.join(OUT_DIR, 'fetch_result.txt'), res.head || res.err || '');
  await browser.close();
})();
