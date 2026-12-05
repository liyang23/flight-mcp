// —— 迁移自 /tmp/fzcap（2026-12-05）：原硬编码路径已改为环境变量驱动 ——
// 凭证文件（chrome_cookies.json）**不入库**，必须用 FZ_COOKIE_FILE 指向仓库外的本地文件。
const path = require('path');
const OUT_DIR = process.env.FZ_OUT_DIR || path.join(__dirname, 'out');
const COOKIE_FILE = process.env.FZ_COOKIE_FILE || '';
const PROFILE_DIR = process.env.FZ_PROFILE_DIR || path.join(OUT_DIR, 'profile');
const { chromium } = require('playwright');
const fs = require('fs');

const UA = 'Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/157.0.0.0 Safari/537.36';

function buildUrl(dc, ac, dn, an, depDate, arrDate) {
  const journey = [{ depCityCode: dc, arrCityCode: ac,
    depCityName: encodeURIComponent(dn), arrCityName: encodeURIComponent(an),
    depDate, selectedFlights: [] }];
  if (arrDate) journey[0].arrDate = arrDate;
  const p = new URLSearchParams({
    _ksTS: `${Date.now()}_${Math.floor(Math.random()*9000+1000)}`,
    callback: 'jsonp1', supportMultiTrip: 'true', searchBy: '1281',
    childPassengerNum: '0', infantPassengerNum: '0',
    searchJourney: JSON.stringify(journey),
    tripType: arrDate ? '1' : '0', searchCabinType: '0', agentId: '-1',
    controller: '1', searchMode: '0', b2g: '0', formNo: '-1',
    cardId: '', needMemberPrice: 'true',
  });
  return 'https://sijipiao.fliggy.com/ie/flight_search_result_poller.do?' + p.toString();
}

function parseRaw(raw) {
  if (!raw.startsWith('jsonp')) return { ok: false, reason: 'challenge', len: raw.length };
  const body = raw.slice(raw.indexOf('(')+1, raw.lastIndexOf(')'));
  const fixed = body.replace(/([{,])(\d+):/g, '$1"$2":');
  const p = JSON.parse(fixed);
  if (p.success === 0) return { ok: false, reason: 'api', err: `${p.err_code}: ${p.err_msg}` };
  return { ok: true, data: p.data };
}

(async () => {
  const ck = JSON.parse(fs.readFileSync(COOKIE_FILE, 'utf8'));
  const browser = await chromium.launch({ headless: true, channel: 'chrome',
    args: ['--ignore-certificate-errors','--disable-blink-features=AutomationControlled'] });
  const ctx = await browser.newContext({ userAgent: UA,
    viewport:{width:1440,height:900}, ignoreHTTPSErrors:true, locale:'zh-CN', timezoneId:'Asia/Shanghai' });
  const cookies = [];
  for (const [host, cs] of Object.entries(ck))
    for (const [name, value] of Object.entries(cs))
      cookies.push({ name, value, domain: host, path:'/', secure:true });
  await ctx.addCookies(cookies);

  // 访问结果页激活 x5
  const page = await ctx.newPage();
  await page.goto('https://sijipiao.fliggy.com/ie/flight_search_result.htm?tripType=0&depCity=BJS&arrCity=BKK&depCityName=%E5%8C%97%E4%BA%AC&arrCityName=%E6%9B%BC%E8%B0%B7&depDate=2026-12-20&searchBy=1281',
    { waitUntil:'domcontentloaded', timeout:60000 });
  await page.waitForTimeout(5000);

  const cases = [
    ['BJS','BKK','北京','曼谷','2026-12-20'],
    ['BJS','TYO','北京','东京','2026-12-20'],
    ['SZX','SIN','深圳','新加坡','2026-12-20'],
    ['SHA','TYO','上海','东京','2026-12-22'],
    ['BJS','SEL','北京','首尔','2026-12-21'],
    ['CAN','DPS','广州','巴厘岛','2026-12-25'],
    ['BJS','HKG','北京','中国香港','2026-12-20'],
    ['PVG','ICN','上海浦东','首尔仁川','2026-12-23'],
    ['BJS','BKK','北京','曼谷','2026-12-25'],
  ];
  let ok=0, fail=0;
  for (const [dc,ac,dn,an,d] of cases) {
    const url = buildUrl(dc,ac,dn,an,d);
    try {
      const resp = await ctx.request.get(url, { headers:{ Referer:'https://sijipiao.fliggy.com/ie/flight_search_result.htm' }, timeout:40000 });
      const t = await resp.text();
      const r = parseRaw(t);
      if (r.ok) {
        const fi = r.data.flightItems || [];
        const pr = fi.map(f=>f.totalAdultPrice/100);
        ok++;
        console.log(`OK   ${dc}->${ac} ${d}: ${fi.length}班 最低¥${pr.length?Math.min(...pr).toFixed(0):'-'} 最高¥${pr.length?Math.max(...pr).toFixed(0):'-'}`);
      } else { fail++; console.log(`FAIL ${dc}->${ac} ${d}: ${r.reason} ${r.err||''} len=${t.length}`); }
    } catch(e) { fail++; console.log(`FAIL ${dc}->${ac} ${d}: EXC ${String(e).slice(0,80)}`); }
    await page.waitForTimeout(2500);
  }
  console.log(`\n成功 ${ok}/${ok+fail}`);
  await browser.close();
})();
