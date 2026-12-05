// —— 迁移自 /tmp/fzcap（2026-12-05）：原硬编码路径已改为环境变量驱动 ——
// 凭证文件（chrome_cookies.json）**不入库**，必须用 FZ_COOKIE_FILE 指向仓库外的本地文件。
const path = require('path');
const OUT_DIR = process.env.FZ_OUT_DIR || path.join(__dirname, 'out');
const COOKIE_FILE = process.env.FZ_COOKIE_FILE || '';
const PROFILE_DIR = process.env.FZ_PROFILE_DIR || path.join(OUT_DIR, 'profile');
const { chromium } = require('playwright');
const fs = require('fs');

/**
 * 飞猪国际机票 poller 查询（浏览器上下文内发请求）
 * 复用页面真实 cookie + x5 风控凭证，避免独立 HTTP 客户端被判定
 */
async function createSession(cookieJsonPath) {
  const ck = JSON.parse(fs.readFileSync(cookieJsonPath, 'utf8'));
  const browser = await chromium.launch({
    headless: true, channel: 'chrome',
    args: ['--ignore-certificate-errors', '--disable-blink-features=AutomationControlled'],
  });
  const ctx = await browser.newContext({
    userAgent: 'Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/157.0.0.0 Safari/537.36',
    viewport: { width: 1440, height: 900 },
    ignoreHTTPSErrors: true, locale: 'zh-CN', timezoneId: 'Asia/Shanghai',
  });
  const cookies = [];
  for (const [host, cs] of Object.entries(ck))
    for (const [name, value] of Object.entries(cs))
      cookies.push({ name, value, domain: host, path: '/', secure: true });
  await ctx.addCookies(cookies);

  // 先访问一次结果页，让页面拿到 x5 凭证
  const page = await ctx.newPage();
  await page.goto('https://sijipiao.fliggy.com/ie/flight_search_result.htm?tripType=0&depCity=BJS&arrCity=BKK&depCityName=%E5%8C%97%E4%BA%AC&arrCityName=%E6%9B%BC%E8%B0%B7&depDate=2026-12-20&searchBy=1281',
    { waitUntil: 'domcontentloaded', timeout: 60000 });
  await page.waitForTimeout(4000);
  return { browser, ctx, page };
}

function buildUrl(depCode, arrCode, depName, arrName, depDate, arrDate) {
  const journey = [{
    depCityCode: depCode, arrCityCode: arrCode,
    depCityName: encodeURIComponent(depName),
    arrCityName: encodeURIComponent(arrName),
    depDate, selectedFlights: [],
  }];
  if (arrDate) journey[0].arrDate = arrDate;
  const p = new URLSearchParams({
    _ksTS: `${Date.now()}_${Math.floor(Math.random() * 9000 + 1000)}`,
    callback: 'jsonp1',
    supportMultiTrip: 'true', searchBy: '1281',
    childPassengerNum: '0', infantPassengerNum: '0',
    searchJourney: JSON.stringify(journey),
    tripType: arrDate ? '1' : '0',
    searchCabinType: '0', agentId: '-1', controller: '1',
    searchMode: '0', b2g: '0', formNo: '-1', cardId: '',
    needMemberPrice: 'true',
  });
  return 'https://sijipiao.fliggy.com/ie/flight_search_result_poller.do?' + p.toString();
}

/** 在页面上下文内用 fetch 发请求（自动带 x5 凭证） */
async function query(page, depCode, arrCode, depName, arrName, depDate, arrDate) {
  const url = buildUrl(depCode, arrCode, depName, arrName, depDate, arrDate);
  const raw = await page.evaluate(async (u) => {
    const r = await fetch(u, { credentials: 'include' });
    return await r.text();
  }, url);
  if (!raw.startsWith('jsonp')) return { ok: false, reason: 'challenge', len: raw.length, raw: raw.slice(0, 300) };
  const body = raw.slice(raw.indexOf('(') + 1, raw.lastIndexOf(')'));
  // 修复服务端返回的非法 JSON（裸数字 key）
  const fixed = body.replace(/([{,])(\d+):/g, '$1"$2":');
  try {
    const p = JSON.parse(fixed);
    if (p.success === 0) return { ok: false, reason: 'api', err: `${p.err_code}: ${p.err_msg}` };
    return { ok: true, data: p.data, rawLen: raw.length };
  } catch (e) {
    return { ok: false, reason: 'parse', err: String(e) };
  }
}

module.exports = { createSession, query, buildUrl };

if (require.main === module) {
  (async () => {
    const { browser, page } = await createSession(COOKIE_FILE);
    const cases = [
      ['BJS', 'BKK', '北京', '曼谷', '2026-12-20'],
      ['BJS', 'TYO', '北京', '东京', '2026-12-20'],
      ['SZX', 'SIN', '深圳', '新加坡', '2026-12-20'],
      ['SHA', 'TYO', '上海', '东京', '2026-12-22'],
      ['BJS', 'ICN', '北京', '首尔', '2026-12-21'],
      ['CAN', 'DPS', '广州', '巴厘岛', '2026-12-25'],
      ['BJS', 'HKG', '北京', '中国香港', '2026-12-20'],
      ['PVG', 'ICN', '上海浦东', '首尔仁川', '2026-12-23'],
    ];
    for (const [dc, ac, dn, an, d] of cases) {
      const r = await query(page, dc, ac, dn, an, d);
      if (r.ok) {
        const fi = r.data.flightItems || [];
        const prices = fi.map(f => f.totalAdultPrice / 100);
        console.log(`OK   ${dc}->${ac} ${d}: ${fi.length}班 最低¥${prices.length ? Math.min(...prices).toFixed(0) : '-'} raw=${r.rawLen}B`);
      } else {
        console.log(`FAIL ${dc}->${ac} ${d}: ${r.reason} ${r.err || ''} len=${r.len || ''}`);
      }
      await page.waitForTimeout(3000);
    }
    await browser.close();
  })();
}
