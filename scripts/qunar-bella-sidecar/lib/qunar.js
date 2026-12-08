'use strict';

/**
 * 去哪儿列表渠道的**纯函数层**：请求体构造、请求头挑选、响应归一化、上游码分类。
 *
 * 这一层**不碰浏览器、不碰网络** —— sidecar 的离线自检（test/selftest.js）只跑它。
 * 浏览器相关的签名计算（Bella / pre / csht / wps / 随机 token 头）在 lib/browser.js。
 *
 * 事实来源：reference/channel-facts.yaml 的 qunar_list 段（上游接口、请求体字段、
 * 请求头清单、响应字段、response_codes）。
 */

const crypto = require('crypto');

/** 上游列表接口（PRD §3.6.2 / yaml）。 */
const INNER_LIST_URL = 'https://m.flight.qunar.com/flight/api/touchInnerList';

/** 列表页（风控脚本 window.Bella 与签名相关的头都在这个页面里产生）。 */
const LIST_PAGE = 'https://m.flight.qunar.com/ncs/page/flightlist';

/**
 * 列表页 URL 的 `from` 取值（与上游请求体里的 from 同一个常量）。
 *
 * 实测（探针报告 §2）：带不带 `from` 都能触发列表请求；带上时页面 body 里也会多一个
 * `from` 字段 ⇒ 与 Go 侧请求体字段集一致，优先用请求体里现成的值。
 */
const DEFAULT_FROM = 'touch_index_search';

/** 上游 UA（yaml headers 段登记的值）。 */
const USER_AGENT =
  'Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36';

/**
 * 需要原样带上游的头（yaml headers 段 + Python 参考实现的 keep 列表）。
 *
 * 大小写不敏感匹配；命中后保留上游给的**原名**。
 */
const KEEP_HEADERS = [
  'pre',
  'csht',
  'wps',
  'accept',
  'accept-language',
  'origin',
  'x-requested-with',
  'referer',
];

/** 固定请求头（不依赖浏览器采集的部分）。 */
function staticHeaders(cookie) {
  const headers = {
    'User-Agent': USER_AGENT,
    'Content-Type': 'application/json',
    Accept: 'application/json, text/javascript',
    'Accept-Language': 'zh-CN',
    Referer: LIST_PAGE,
    Origin: 'https://m.flight.qunar.com',
    'X-Requested-With': 'XMLHttpRequest',
  };
  if (cookie) headers.Cookie = cookie;
  return headers;
}

/**
 * 构造上游请求体（yaml body.schema 逐字段对齐）。
 *
 * `r` / `st` 是毫秒时间戳（实测服务端不严格校验，但按上游写法带上）；
 * `__m__`（32 位 hex）实测不是服务端必需 ⇒ 不带。
 */
function buildBody({ dep, arr, date, startNum = 0, sort = 5, now = Date.now() }) {
  const ts = typeof now === 'function' ? now() : now;
  return {
    arrCity: arr,
    depCity: dep,
    from: 'touch_index_search',
    goDate: date,
    firstRequest: true,
    startNum,
    sort,
    r: ts,
    _v: 2,
    underageOption: '',
    st: ts,
  };
}

/**
 * 拼 m 站列表页 URL（打开它，页面会自己发出一次 touchInnerList）。
 *
 * **参数名必须是 `depCity` / `arrCity` / `goDate`** —— 实测（探针报告 §2）：
 * 页面只认这组名字；用 `dep` / `arr` / `date` 时页面照常加载却**不发列表请求**
 * ⇒ 采不到签名头 ⇒ 上游判签名失败。`from` 用请求体里现成的常量。
 *
 * 值直接取请求体里的 `depCity` / `arrCity` / `goDate`（城市名或三字码都能触发，
 * 页面把 URL 值原样回显进请求体 ⇒ 不需要额外做城市名解析）。
 */
function buildListURL(body) {
  const b = body || {};
  const query = [
    'depCity=' + encodeURIComponent(b.depCity || ''),
    'arrCity=' + encodeURIComponent(b.arrCity || ''),
    'goDate=' + encodeURIComponent(b.goDate || ''),
    'from=' + encodeURIComponent(b.from || DEFAULT_FROM),
  ];
  return LIST_PAGE + '?' + query.join('&');
}

/**
 * 把凭证 cookie 列表转成 Playwright 的 cookie 结构（供 context.addCookies 用）。
 *
 * - **域以凭证面记录的 Domain 为准**（internal/credential 把 cookie 连同它的域一起带出来；
 *   sidecar 不另立一套域判定）；
 * - Domain 为空 ⇒ 域未知，用列表页 URL 兜底作用域（正好是列表页那个 host）；
 * - Path 为空 ⇒ 补 "/"。
 *
 * **明文纪律**：cookie 值只在内存里流转，不得进日志 / 报告（只允许名字与指纹）。
 */
function toPlaywrightCookies(cookies) {
  if (!Array.isArray(cookies)) return [];
  const out = [];
  for (const c of cookies) {
    if (!c || !c.name) continue;
    const item = {
      name: String(c.name),
      value: c.value === undefined || c.value === null ? '' : String(c.value),
    };
    const domain = c.domain ? String(c.domain) : '';
    if (domain) {
      item.domain = domain;
    } else {
      item.url = LIST_PAGE;
    }
    item.path = c.path ? String(c.path) : '/';
    out.push(item);
  }
  return out;
}

/** 判断一个头名是不是「随机名 token 头」（6 位小写 hex，如 09c061 / 3f1e02 / cc7519）。 */
function isTokenHeaderName(name) {
  return typeof name === 'string' && /^[0-9a-f]{6}$/.test(name);
}

/**
 * 从浏览器抓到的全部请求头里挑出签名相关的头。
 *
 * 含固定清单（pre / csht / wps …）与随机名 token 头；其余头一律丢弃
 * （避免把无关的 cookie / 追踪头带出去）。
 */
function pickHeaders(all) {
  const source = all || {};
  const lower = new Map();
  for (const key of Object.keys(source)) {
    lower.set(key.toLowerCase(), key);
  }
  const out = {};
  for (const want of KEEP_HEADERS) {
    const hit = lower.get(want);
    if (hit !== undefined) out[hit] = source[hit];
  }
  for (const key of Object.keys(source)) {
    if (isTokenHeaderName(key)) out[key] = source[key];
  }
  return out;
}

/** 把任意值转成整数；转不了返回 null（**不返回 0**：0 与「没有这个字段」不是一回事）。 */
function intOf(value) {
  if (value === null || value === undefined || value === '') return null;
  const n = Number(value);
  if (!Number.isFinite(n)) return null;
  return Math.trunc(n);
}

/**
 * 上游码 → 语义分类。
 *
 * 归属关系（照 yaml response_codes + 缺口报告 §2.5，**风控优先**）：
 *
 *   code=7 / bstatus.code=10004 → risk      （风控：滑块 / 通用验证码）
 *   code=8                       → auth      （登录态缺失或失效）
 *   code=-1 / bstatus.code=1999  → signature （**签名校验失败**，不是「没航班」）
 *   bstatus.code=-50             → param     （网关参数校验失败）
 *   code=0                       → ok
 *
 * 上游同时给出风控信号与失效信号时**风控优先**（code=8 + bstatus.code=10004 ⇒ risk）。
 */
function classify(payload) {
  const p = payload || {};
  const code = intOf(p.code);
  const bstatus = p.bstatus || (p.data && p.data.bstatus) || null;
  const bcode = bstatus ? intOf(bstatus.code) : null;

  if (code === 7 || bcode === 10004) {
    return { kind: 'risk', code: bcode === 10004 ? bcode : code };
  }
  if (code === 8) return { kind: 'auth', code };
  if (code === -1 || bcode === 1999) {
    return { kind: 'signature', code: code === -1 ? code : bcode };
  }
  if (bcode === -50) return { kind: 'param', code: bcode };
  if (code === 0) return { kind: 'ok', code };
  return { kind: 'unknown', code: code === null ? bcode : code };
}

/**
 * 归一化上游航班条目（字段名有多套，按 yaml 的 normalization_fallback 顺序取）。
 *
 * 只做**字段归一**，不做价格与时长换算 —— 那是 Go 侧 internal/qunarlist 的职责。
 */
function pick(raw, names) {
  for (const name of names) {
    const value = raw ? raw[name] : undefined;
    if (value !== undefined && value !== null && value !== '') return value;
  }
  return '';
}

/** 归一化上游 flights 数组。 */
function normalizeFlights(flights) {
  if (!Array.isArray(flights)) return [];
  return flights.map((raw) => ({
    flightNo: String(pick(raw, ['flightCode', 'flightNo', 'flightNumber'])),
    airline: String(pick(raw, ['airlineName', 'airline'])),
    depAirport: String(pick(raw, ['depAirportName', 'depAirport'])),
    depTerminal: String(pick(raw, ['depTerminal', 'depTerm'])),
    depTime: String(pick(raw, ['depTime'])),
    arrAirport: String(pick(raw, ['arrAirportName', 'arrAirport'])),
    arrTerminal: String(pick(raw, ['arrTerminal', 'arrTerm'])),
    arrTime: String(pick(raw, ['arrTime'])),
    duration: String(pick(raw, ['duration', 'flyTime'])),
    stops: String(pick(raw, ['stop', 'stops'])),
    aircraft: String(pick(raw, ['planeType', 'aircraft'])),
    price: intOf(raw ? raw.price : null),
  }));
}

/**
 * 指纹：sha256 前 8 位（与 Go 侧 internal/redact.Fingerprint 同口径）。
 *
 * **只允许指纹进日志 / stdout** —— Bella / pre / Cookie 的明文一律不许出现（C-3 / C-4）。
 */
function fingerprint(value) {
  return crypto.createHash('sha256').update(String(value), 'utf8').digest('hex').slice(0, 8);
}

module.exports = {
  INNER_LIST_URL,
  LIST_PAGE,
  DEFAULT_FROM,
  USER_AGENT,
  KEEP_HEADERS,
  buildBody,
  buildListURL,
  staticHeaders,
  pickHeaders,
  isTokenHeaderName,
  toPlaywrightCookies,
  intOf,
  classify,
  pick,
  normalizeFlights,
  fingerprint,
};
