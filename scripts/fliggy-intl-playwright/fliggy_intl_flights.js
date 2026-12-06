#!/usr/bin/env node
/**
 * 飞猪国际机票航班明细查询
 *
 * 为什么必须用浏览器：
 *   接口 https://sijipiao.fliggy.com/ie/flight_search_result_poller.do 强制阿里 x5 人机验证。
 *   未登录 → 返回惩罚页；已登录但非浏览器客户端 → 同样返回惩罚页（x5secdata）。
 *   唯一可行路径是让真实浏览器执行 x5 挑战 JS，因此这里用 Playwright 驱动系统 Chrome。
 *
 * 前置条件：
 *   1. npm install playwright && npx playwright install chrome
 *   2. 提供淘宝登录 cookie：--cookies <file.json>，格式 { ".fliggy.com": { "name": "value", ... } }
 *      可用 scripts/chrome_cookie_dump.py 从本机 Chrome 导出。
 *
 * 用法：
 *   node scripts/fliggy_intl_flights.js --from BJS --to BKK --date 2026-12-20
 *   node scripts/fliggy_intl_flights.js --from 北京 --to 曼谷 --date 2026-12-20 --json out.json
 *   node scripts/fliggy_intl_flights.js --from BJS --to BKK --date 2026-12-20 --back-date 2026-12-28
 */
const fs = require('fs');
const path = require('path');

const UA = 'Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/157.0.0.0 Safari/537.36';
const POLLER = 'https://sijipiao.fliggy.com/ie/flight_search_result_poller.do';
const RESULT_PAGE = 'https://sijipiao.fliggy.com/ie/flight_search_result.htm';

/** 解析命令行参数 */
function parseArgs(argv) {
  const out = { _: [] };
  for (let i = 0; i < argv.length; i++) {
    const a = argv[i];
    if (a.startsWith('--')) {
      const key = a.slice(2);
      const next = argv[i + 1];
      if (!next || next.startsWith('--')) out[key] = true;
      else { out[key] = next; i++; }
    } else out._.push(a);
  }
  return out;
}

/**
 * 修复服务端返回的非法 JSON。
 * 服务端在 promotionSceneCfgMap 等对象里用了裸数字作为 key（如 {124620147974: ...}），
 * 标准 JSON 解析器不接受，这里统一补上引号。
 */
function fixJson(text) {
  return text.replace(/([{,])(\d+):/g, '$1"$2":');
}

function parseJsonp(raw) {
  if (!raw.startsWith('jsonp')) {
    return { ok: false, reason: 'challenge', len: raw.length, snippet: raw.slice(0, 200) };
  }
  const body = raw.slice(raw.indexOf('(') + 1, raw.lastIndexOf(')'));
  let payload;
  try {
    payload = JSON.parse(fixJson(body));
  } catch (e) {
    return { ok: false, reason: 'parse', err: String(e) };
  }
  if (payload.success === 0) {
    return { ok: false, reason: 'api', err: `${payload.err_code}: ${payload.err_msg}` };
  }
  return { ok: true, data: payload.data };
}

function buildUrl(depCode, arrCode, depName, arrName, depDate, arrDate) {
  const journey = [{
    depCityCode: depCode,
    arrCityCode: arrCode,
    // 注意：这里必须做一次编码，浏览器端会再编码一层，形成双重编码
    depCityName: encodeURIComponent(depName),
    arrCityName: encodeURIComponent(arrName),
    depDate,
    selectedFlights: [],
  }];
  if (arrDate) journey[0].arrDate = arrDate;

  const p = new URLSearchParams({
    _ksTS: `${Date.now()}_${Math.floor(Math.random() * 9000 + 1000)}`,
    callback: 'jsonp1',
    supportMultiTrip: 'true',
    searchBy: '1281',
    childPassengerNum: '0',
    infantPassengerNum: '0',
    searchJourney: JSON.stringify(journey),
    tripType: arrDate ? '1' : '0',
    searchCabinType: '0',
    agentId: '-1',
    controller: '1',
    searchMode: '0',
    b2g: '0',
    formNo: '-1',
    cardId: '',
    needMemberPrice: 'true',
  });
  return `${POLLER}?${p.toString()}`;
}

/** 启动浏览器并注入登录 cookie */
async function createSession(cookieFile) {
  const { chromium } = require('playwright');
  const raw = JSON.parse(fs.readFileSync(cookieFile, 'utf8'));

  const browser = await chromium.launch({
    headless: true,
    channel: 'chrome',
    args: [
      '--ignore-certificate-errors',
      '--disable-blink-features=AutomationControlled',
    ],
  });

  const ctx = await browser.newContext({
    userAgent: UA,
    viewport: { width: 1440, height: 900 },
    ignoreHTTPSErrors: true,
    locale: 'zh-CN',
    timezoneId: 'Asia/Shanghai',
  });

  const cookies = [];
  for (const [host, cs] of Object.entries(raw)) {
    for (const [name, value] of Object.entries(cs)) {
      cookies.push({ name, value, domain: host, path: '/', secure: true });
    }
  }
  await ctx.addCookies(cookies);
  return { browser, ctx, cookieCount: cookies.length };
}

/**
 * 查询一条航线。
 * 走「打开结果页 → 捕获页面自身发出的 poller 响应」，
 * 这样请求头、cookie、x5 凭证都与真实用户完全一致。
 */
async function queryRoute(ctx, route) {
  const { depCode, arrCode, depName, arrName, depDate, arrDate } = route;
  const page = await ctx.newPage();
  let captured = null;

  page.on('response', async (r) => {
    if (!r.url().includes('poller') || captured) return;
    const t = await r.text().catch(() => '');
    if (t.startsWith('jsonp')) captured = t;
  });

  try {
    const qs = new URLSearchParams({
      tripType: arrDate ? '1' : '0',
      depCity: depCode, arrCity: arrCode,
      depCityName: depName, arrCityName: arrName,
      depDate, searchBy: '1281',
    });
    if (arrDate) qs.set('arrDate', arrDate);
    await page.goto(`${RESULT_PAGE}?${qs.toString()}`, {
      waitUntil: 'domcontentloaded', timeout: 60000,
    });
    // 等页面自身的 poller 往返
    await page.waitForTimeout(9000);

    if (!captured) {
      return { ok: false, reason: 'blocked', err: '页面未发出 poller 请求（触发 x5 风控）' };
    }
    const parsed = parseJsonp(captured);
    if (!parsed.ok) {
      return { ...parsed, err: parsed.err || '响应被拦截' };
    }
    return { ok: true, data: parsed.data };
  } finally {
    await page.close().catch(() => {});
  }
}

/** 扁平化为便于比对的行 */
function normalize(items) {
  return items.map((f) => {
    const info = (f.flightInfo && f.flightInfo[0]) || {};
    const seg = (info.flightSegments && info.flightSegments[0]) || {};
    const pick = (...cands) => {
      for (const c of cands) {
        const v = c();
        if (v !== undefined && v !== null && v !== '') return v;
      }
      return '';
    };
    return {
      airline: pick(() => info.airlineInfo, () => info.airlineNames?.[0]),
      flightNo: pick(() => seg.marketingFlightNo, () => seg.operatingFlightNo,
                     () => info.flightNo, () => info.flightNumber),
      depAirport: pick(() => info.depAirportFullName, () => info.depAirportName,
                        () => seg.depAirportFullName),
      depAirportCode: pick(() => seg.depAirportCode, () => info.depAirportCode),
      depTerm: pick(() => info.depTerm, () => seg.depTerm),
      depTime: pick(() => info.depTimeStr, () => info.depTime),
      arrAirport: pick(() => info.arrAirportFullName, () => info.arrAirportName,
                        () => seg.arrAirportFullName),
      arrAirportCode: pick(() => seg.arrAirportCode, () => info.arrAirportCode),
      arrTerm: pick(() => info.arrTerm, () => seg.arrTerm),
      arrTime: pick(() => info.arrTimeStr, () => info.arrTime),
      spanDays: pick(() => seg.arrSpanDays),
      duration: pick(() => info.duration, () => f.duration),
      equipType: pick(() => info.equipTypeInfo?.[0]),
      codeShare: pick(() => seg.codeShare),
      price: f.adultPrice != null ? f.adultPrice / 100 : null,
      tax: f.adultTax != null ? f.adultTax / 100 : null,
      totalPrice: f.totalAdultPrice != null ? f.totalAdultPrice / 100 : null,
      childPrice: f.childPrice != null ? f.childPrice / 100 : null,
      childTotal: f.totalChildPrice != null ? f.totalChildPrice / 100 : null,
      agentId: f.agentId,
      productCode: pick(() => seg.productCode, () => info.productCode),
      fareItemIds: pick(() => f.fareItemIds),
    };
  });
}

async function main() {
  const args = parseArgs(process.argv.slice(2));
  const cookieFile = args.cookies || path.join(__dirname, '..', '.cache', 'cookies.json');

  if (!args.from || !args.to || !args.date) {
    console.error('用法: node fliggy_intl_flights.js --from <城市码> --to <城市码> --date YYYY-MM-DD [--back-date YYYY-MM-DD] [--cookies file.json] [--json out.json]');
    process.exit(2);
  }
  if (!fs.existsSync(cookieFile)) {
    console.error(`[FAIL] 找不到 cookie 文件: ${cookieFile}`);
    console.error('请先运行: python3 scripts/chrome_cookie_dump.py');
    process.exit(2);
  }

  // 城市名可省略，仅用城市码查询（poller 不校验名称一致性）
  const route = {
    depCode: args.from, arrCode: args.to,
    depName: args['from-name'] || args.from,
    arrName: args['to-name'] || args.to,
    depDate: args.date,
    arrDate: args['back-date'] || null,
  };

  const { browser, ctx, cookieCount } = await createSession(cookieFile);
  console.error(`[INFO] 已注入 ${cookieCount} 个 cookie`);

  try {
    const r = await queryRoute(ctx, route);
    if (!r.ok) {
      console.error(`[FAIL] ${r.reason}: ${r.err || ''}`);
      process.exit(1);
    }
    const items = r.data.flightItems || [];
    const rows = normalize(items);
    if (args.json) {
      fs.writeFileSync(args.json, JSON.stringify(rows, null, 1), 'utf8');
    }
    console.log(`共 ${rows.length} 个航班`);
    if (rows.length) {
      const prices = rows.map((x) => x.totalPrice).filter((x) => x != null);
      console.log(`最低总价 ¥${Math.min(...prices).toFixed(0)}，最高 ¥${Math.max(...prices).toFixed(0)}`);
      console.log('');
      for (const x of rows.slice(0, Number(args.limit) || 15)) {
        const depT = String(x.depTime).slice(11, 16);
        const arrT = String(x.arrTime).slice(11, 16);
        const plus = x.spanDays ? `+${x.spanDays}天` : '';
        console.log(
          `${String(x.flightNo).padEnd(9)} ${depT.padEnd(5)} ` +
          `${String(x.depAirport).padEnd(12)}${String(x.depTerm).padEnd(4)} -> ` +
          `${String(x.arrAirport).padEnd(12)}${String(x.arrTerm).padEnd(4)} ` +
          `${arrT.padEnd(5)}${plus.padEnd(4)} ` +
          `${String(x.totalPrice).padStart(8)} ` +
          `票面${String(x.price).padStart(7)} 税${String(x.tax).padStart(6)}  ${x.airline}`
        );
      }
    }
  } finally {
    await browser.close().catch(() => {});
  }
}

if (require.main === module) {
  main().catch((e) => {
    console.error('[ERROR]', e);
    process.exit(1);
  });
}

module.exports = { createSession, queryRoute, buildUrl, parseJsonp, normalize };
