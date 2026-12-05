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
    args: ['--ignore-certificate-errors','--disable-blink-features=AutomationControlled'] });
  const ctx = await browser.newContext({
    userAgent: 'Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/157.0.0.0 Safari/537.36',
    viewport: { width: 1440, height: 900 }, ignoreHTTPSErrors: true, locale: 'zh-CN', timezoneId: 'Asia/Shanghai' });
  const cookies = [];
  for (const [host, cs] of Object.entries(ck))
    for (const [name, value] of Object.entries(cs))
      cookies.push({ name, value, domain: host, path: '/', secure: true });
  await ctx.addCookies(cookies);
  const page = await ctx.newPage();
  await page.goto('https://sijipiao.fliggy.com/ie/flight_search_result.htm?tripType=0&depCity=BJS&arrCity=BKK&depCityName=%E5%8C%97%E4%BA%AC&arrCityName=%E6%9B%BC%E8%B0%B7&depDate=2026-12-20&searchBy=1281',
    { waitUntil:'domcontentloaded', timeout:60000 });
  await page.waitForTimeout(6000);
  console.log('页面已加载, 试 context.request');
  const url = 'https://sijipiao.fliggy.com/ie/flight_search_result_poller.do?callback=jsonp1&supportMultiTrip=true&searchBy=1281&childPassengerNum=0&infantPassengerNum=0&searchJourney=' +
    encodeURIComponent(JSON.stringify([{depCityCode:'BJS',arrCityCode:'BKK',depCityName:'%E5%8C%97%E4%BA%AC',arrCityName:'%E6%9B%BC%E8%B0%B7',depDate:'2026-12-20',selectedFlights:[]}])) +
    '&tripType=0&searchCabinType=0&agentId=-1&controller=1&searchMode=0&b2g=0&formNo=-1&cardId=&needMemberPrice=true';
  console.time('ctxRequest');
  try {
    const resp = await ctx.request.get(url, { headers: { 'Referer': 'https://sijipiao.fliggy.com/ie/flight_search_result.htm' }, timeout: 40000 });
    const t = await resp.text();
    console.timeEnd('ctxRequest');
    console.log('status', resp.status(), 'len', t.length, 'head', t.slice(0,80));
  } catch(e) { console.timeEnd('ctxRequest'); console.log('ERR', String(e).slice(0,150)); }
  await browser.close();
})();
