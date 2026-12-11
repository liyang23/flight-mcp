#!/usr/bin/env node
'use strict';

/**
 * sidecar 离线自检：**不触网、不开浏览器**，全绿时打印 `ok`。
 *
 * 跑法：
 *   node scripts/qunar-bella-sidecar/test/selftest.js
 *   npm --prefix scripts/qunar-bella-sidecar run selftest
 *
 * 覆盖三块：
 *   1. 纯函数层（请求体构造、请求头挑选、响应归一化、上游码分类）；
 *   2. **风控优先**的上游码归属（code=7 / bstatus.code=10004 不得落到登录态）；
 *   3. 协议层（stdio JSON-RPC 的 ping 往返，全程离线）。
 */

const assert = require('assert');
const path = require('path');
const { spawnSync } = require('child_process');

const qunar = require('../lib/qunar');

let checks = 0;

function check(name, fn) {
  fn();
  checks += 1;
  process.stderr.write('  ok - ' + name + '\n');
}

// ---------------------------------------------------------------- 请求体构造

check('请求体字段与上游 schema 对齐', () => {
  const body = qunar.buildBody({ dep: '北京', arr: '上海', date: '2026-12-20', now: 1700000000000 });
  assert.strictEqual(body.depCity, '北京');
  assert.strictEqual(body.arrCity, '上海');
  assert.strictEqual(body.goDate, '2026-12-20');
  assert.strictEqual(body.from, 'touch_index_search');
  assert.strictEqual(body.firstRequest, true);
  assert.strictEqual(body.startNum, 0);
  assert.strictEqual(body.sort, 5);
  assert.strictEqual(body._v, 2);
  assert.strictEqual(body.underageOption, '');
  assert.strictEqual(body.r, 1700000000000);
  assert.strictEqual(body.st, 1700000000000);
  // Bella 由浏览器算 ⇒ 请求体里不带。
  assert.strictEqual(body.Bella, undefined);
});

// ---------------------------------------------------------------- 请求头挑选

check('请求头只保留签名相关的头 + 随机名 token 头', () => {
  const picked = qunar.pickHeaders({
    pre: 'PRE-VALUE',
    csht: 'CSHT-VALUE',
    wps: '6',
    '09c061': 'TOKEN-VALUE',
    'X-Requested-With': 'XMLHttpRequest',
    'user-agent': 'UA',
    cookie: 'JSESSIONID=SECRET',
    'x-trace-id': 'TRACE',
  });
  assert.strictEqual(picked.pre, 'PRE-VALUE');
  assert.strictEqual(picked.csht, 'CSHT-VALUE');
  assert.strictEqual(picked.wps, '6');
  assert.strictEqual(picked['09c061'], 'TOKEN-VALUE');
  assert.ok(picked['X-Requested-With'] === 'XMLHttpRequest');
  // cookie 头不走上游采集路径（会话 cookie 只由 Go 侧的凭证加载器注入）。
  assert.strictEqual(picked.cookie, undefined);
  assert.strictEqual(picked['x-trace-id'], undefined);
});

check('随机名 token 头识别：6 位小写 hex', () => {
  assert.strictEqual(qunar.isTokenHeaderName('09c061'), true);
  assert.strictEqual(qunar.isTokenHeaderName('3f1e02'), true);
  assert.strictEqual(qunar.isTokenHeaderName('09C061'), false);
  assert.strictEqual(qunar.isTokenHeaderName('09c0611'), false);
  assert.strictEqual(qunar.isTokenHeaderName('pre'), false);
});

// ---------------------------------------------------------------- 上游码分类

check('上游码归属：风控优先（code=7 与 bstatus.code=10004 都归风控）', () => {
  assert.strictEqual(qunar.classify({ code: 7 }).kind, 'risk');
  assert.strictEqual(qunar.classify({ code: 0, bstatus: { code: 10004 } }).kind, 'risk');
  // code=8 与风控信号同时出现 ⇒ 风控优先，**不得**归登录态。
  assert.strictEqual(qunar.classify({ code: 8, bstatus: { code: 10004 } }).kind, 'risk');
  assert.strictEqual(qunar.classify({ code: 7, bstatus: { code: 10004 } }).kind, 'risk');
});

check('上游码归属：登录态失效归 auth', () => {
  assert.strictEqual(qunar.classify({ code: 8 }).kind, 'auth');
});

check('上游码归属：签名失败归 signature（**不得**当无数据）', () => {
  assert.strictEqual(qunar.classify({ code: -1 }).kind, 'signature');
  assert.strictEqual(qunar.classify({ code: 0, bstatus: { code: 1999 } }).kind, 'signature');
});

check('上游码归属：网关参数错误归 param；成功归 ok', () => {
  assert.strictEqual(qunar.classify({ code: 0, bstatus: { code: -50 } }).kind, 'param');
  assert.strictEqual(qunar.classify({ code: 0, ret: true }).kind, 'ok');
  assert.strictEqual(qunar.classify({ code: 0, data: { bstatus: { code: 10004 } } }).kind, 'risk');
});

// ---------------------------------------------------------------- 响应归一化

check('响应归一化按 fallback 顺序取字段', () => {
  const flights = qunar.normalizeFlights([
    {
      flightCode: 'MU5101',
      airlineName: '东方航空',
      depAirportName: '北京首都',
      depTerminal: 'T2',
      depTime: '08:00',
      arrAirportName: '上海虹桥',
      arrTerminal: 'T1',
      arrTime: '10:20',
      duration: '2h20m',
      stop: 0,
      planeType: '波音737-800',
      price: 780,
    },
    { flightNo: 'CA1501', depAirport: 'PEK', price: '620' },
  ]);
  assert.strictEqual(flights.length, 2);
  assert.strictEqual(flights[0].flightNo, 'MU5101');
  assert.strictEqual(flights[0].airline, '东方航空');
  assert.strictEqual(flights[0].depTerminal, 'T2');
  assert.strictEqual(flights[0].price, 780);
  assert.strictEqual(flights[0].stops, '0');
  // 第二条走 fallback：flightNo / depAirport / 字符串价格。
  assert.strictEqual(flights[1].flightNo, 'CA1501');
  assert.strictEqual(flights[1].depAirport, 'PEK');
  assert.strictEqual(flights[1].price, 620);
  // 非数组 ⇒ 空列表（不抛异常）。
  assert.deepStrictEqual(qunar.normalizeFlights(undefined), []);
});

// ---------------------------------------------------------------- 指纹纪律

check('指纹是 sha256 前 8 位，且与明文无关', () => {
  const fp = qunar.fingerprint('BELLA-PLAINTEXT-VALUE');
  assert.strictEqual(fp.length, 8);
  assert.ok(/^[0-9a-f]{8}$/.test(fp));
  assert.ok(!fp.includes('BELLA'));
  assert.strictEqual(fp, qunar.fingerprint('BELLA-PLAINTEXT-VALUE'));
});

// ---------------------------------------------------------------- 协议层

check('stdio JSON-RPC 的 ping 往返（离线，不起浏览器）', () => {
  const script = path.join(__dirname, '..', 'main.js');
  const child = spawnSync(process.execPath, [script], {
    input: JSON.stringify({ jsonrpc: '2.0', id: 1, method: 'ping', params: {} }) + '\n',
    encoding: 'utf8',
    timeout: 20000,
  });
  assert.strictEqual(child.status, 0, 'sidecar 进程退出码异常');
  const lines = String(child.stdout || '').trim().split('\n').filter(Boolean);
  assert.strictEqual(lines.length, 1, '期望恰好一行 JSON-RPC 响应');
  const reply = JSON.parse(lines[0]);
  assert.strictEqual(reply.jsonrpc, '2.0');
  assert.strictEqual(reply.id, 1);
  assert.strictEqual(reply.result.ok, true);
  assert.strictEqual(reply.result.protocol, 'jsonrpc-2.0-ndjson');
  // ping 的响应里**不得**出现任何载荷。
  assert.ok(!('bella' in reply.result));
  assert.ok(!('headers' in reply.result));
});

check('未知方法回错误对象，且不泄露明文', () => {
  const script = path.join(__dirname, '..', 'main.js');
  const child = spawnSync(process.execPath, [script], {
    input: JSON.stringify({ jsonrpc: '2.0', id: 7, method: 'nope', params: {} }) + '\n',
    encoding: 'utf8',
    timeout: 20000,
  });
  const reply = JSON.parse(String(child.stdout || '').trim());
  assert.strictEqual(reply.id, 7);
  assert.ok(reply.error, '期望错误对象');
  assert.strictEqual(reply.error.code, -32601);
});

// ---------------------------------------------------------------- 列表页 URL

check('列表页 URL 用 depCity / arrCity / goDate / from（参数名不能是 dep / arr / date）', () => {
  const url = qunar.buildListURL({
    depCity: '北京',
    arrCity: '杭州',
    goDate: '2026-12-20',
    from: 'touch_index_search',
  });
  const parsed = new URL(url);
  assert.strictEqual(parsed.origin + parsed.pathname, qunar.LIST_PAGE);
  assert.strictEqual(parsed.searchParams.get('depCity'), '北京');
  assert.strictEqual(parsed.searchParams.get('arrCity'), '杭州');
  assert.strictEqual(parsed.searchParams.get('goDate'), '2026-12-20');
  assert.strictEqual(parsed.searchParams.get('from'), 'touch_index_search');
  const keys = Array.from(parsed.searchParams.keys()).sort();
  assert.deepStrictEqual(keys, ['arrCity', 'depCity', 'from', 'goDate']);
});

check('列表页 URL：body 里没有 from 时按 touch_index_search 兜底', () => {
  const url = qunar.buildListURL({ depCity: 'PEK', arrCity: 'HGH', goDate: '2026-12-20' });
  const parsed = new URL(url);
  assert.strictEqual(parsed.searchParams.get('from'), 'touch_index_search');
  assert.strictEqual(parsed.searchParams.get('depCity'), 'PEK');
  assert.strictEqual(parsed.searchParams.get('arrCity'), 'HGH');
});

// ---------------------------------------------------------------- cookie 转换

check('cookie 转换：域沿用凭证面记录的 Domain，域空则按列表页 URL 兜底', () => {
  const list = qunar.toPlaywrightCookies([
    { name: 'JSESSIONID', value: 'FAKE-A', domain: '.qunar.com', path: '/' },
    { name: 'QN1', value: 'FAKE-B', domain: '', path: '' },
    { name: '', value: 'FAKE-C', domain: '.qunar.com' },
  ]);
  assert.strictEqual(list.length, 2);
  assert.strictEqual(list[0].name, 'JSESSIONID');
  assert.strictEqual(list[0].domain, '.qunar.com');
  assert.strictEqual(list[0].path, '/');
  assert.strictEqual(list[0].url, undefined);
  assert.strictEqual(list[1].name, 'QN1');
  assert.strictEqual(list[1].domain, undefined);
  assert.strictEqual(list[1].url, qunar.LIST_PAGE);
  assert.strictEqual(list[1].path, '/');
});

// ---------------------------------------------------------------- 反自动化护栏

check('浏览器启动参数带 AutomationControlled（t1000 反自动化死循环的唯一防线）', () => {
  const browser = require('../lib/browser');
  const args = browser.LAUNCH_ARGS;
  assert.ok(Array.isArray(args), 'LAUNCH_ARGS 必须是数组');
  assert.ok(
    args.indexOf('--disable-blink-features=AutomationControlled') >= 0,
    '启动参数里必须有 --disable-blink-features=AutomationControlled：' + JSON.stringify(args)
  );
  // 少了它：上游响应里下发的 t1000 会检测到 navigator.webdriver===true ⇒ 死循环 ⇒ 渲染进程崩溃。
  assert.ok(args.length > 0);
});

check('浏览器层不 eval 上游下发的脚本（Go 侧复刻算法，见 internal/qunarlist/decode.go）', () => {
  // 上游响应里带一段解码 JS 源码，页面靠 eval 它解 data 字段。
  // sidecar 只让**页面**自己 eval（那是上游页面自己的行为），sidecar 与 Go 侧都不得 eval。
  // 断言只看**代码**（先剥掉块注释与行注释）⇒ 注释里可以写这段说明。
  const fs = require('fs');
  const files = [
    path.join(__dirname, '..', 'lib', 'browser.js'),
    path.join(__dirname, '..', 'lib', 'qunar.js'),
    path.join(__dirname, '..', 'main.js'),
  ];
  for (const file of files) {
    const code = fs
      .readFileSync(file, 'utf8')
      .replace(/\/\*[\s\S]*?\*\//g, '')
      .replace(/^\s*\/\/.*$/gm, '');
    assert.ok(
      code.indexOf('t1000') < 0,
      file + ' 的代码里出现了上游下发的解码脚本名 —— 不得引入对它的 eval'
    );
    assert.ok(
      code.indexOf('eval(') < 0,
      file + ' 的代码里出现了 eval( —— 不得执行上游下发的代码'
    );
  }
});

// ---------------------------------------------------------------- 采集会话一致性

check('cookie 注入发生在打开列表页之前，且采集头保留空值头 csht', () => {
  // 探针脚本跑在子进程里（不触网、不起真浏览器）：假浏览器只记录调用顺序与 cookie 名。
  const browserPath = path.join(__dirname, '..', 'lib', 'browser.js');
  const probe = `
const browser = require(${JSON.stringify(browserPath)});
const events = [];
const page = {
  handlers: [],
  on(event, handler) { if (event === 'request') this.handlers.push(handler); },
  removeListener(event, handler) { this.handlers = this.handlers.filter((h) => h !== handler); },
  async goto(url) {
    events.push('goto');
    const request = {
      url: () => 'https://m.flight.qunar.com/flight/api/touchInnerList',
      allHeaders: () => Promise.resolve({
        pre: 'FAKE-PRE-VALUE',
        csht: '',
        wps: '21',
        '971383': 'FAKE-TOKEN-VALUE',
      }),
    };
    for (const handler of this.handlers.slice()) handler(request);
  },
  async waitForFunction() {},
  async waitForTimeout() {},
  async evaluate() { return 'FAKE-BELLA-VALUE'; },
};
const context = {
  async addCookies(list) {
    events.push('addCookies:' + (list || []).map((c) => c.name).join(','));
  },
  async newPage() { return page; },
};
const fakeBrowser = {
  async newContext() { return context; },
  async close() {},
};
(async () => {
  const out = await browser.signRequest(
    { depCity: '北京', arrCity: '杭州', goDate: '2026-12-20' },
    [{ name: 'JSESSIONID', value: 'FAKE-SESSION-VALUE', domain: '.qunar.com', path: '/' }],
    async () => fakeBrowser,
  );
  if (events.join('|') !== 'addCookies:JSESSIONID|goto') {
    throw new Error('注入顺序不对：' + events.join('|'));
  }
  if (!('csht' in out.headers)) {
    throw new Error('空值头 csht 丢了');
  }
  if (out.headers.csht !== '') {
    throw new Error('空值头 csht 的值不对：' + JSON.stringify(out.headers.csht));
  }
  if (out.headers['971383'] !== 'FAKE-TOKEN-VALUE') {
    throw new Error('随机名 token 头丢了');
  }
  process.stdout.write('ok');
})().catch((err) => {
  process.stderr.write(String((err && err.message) || err));
  process.exit(1);
});
`;
  const child = spawnSync(process.execPath, ['-e', probe], { encoding: 'utf8', timeout: 20000 });
  assert.strictEqual(child.status, 0, '注入顺序探针失败：' + String(child.stderr || ''));
  assert.strictEqual(String(child.stdout || '').trim(), 'ok');
});

check('没有可用 cookie 时如实失败（不造匿名会话硬跑）', () => {
  const browserPath = path.join(__dirname, '..', 'lib', 'browser.js');
  const probe = `
const browser = require(${JSON.stringify(browserPath)});
const fakeBrowser = { async newContext() { return { async addCookies() {} }; }, async close() {} };
browser.signRequest({ depCity: '北京' }, [], async () => fakeBrowser)
  .then(() => { process.stderr.write('应当失败却成功了'); process.exit(1); })
  .catch((err) => { process.stdout.write(String(err && err.message ? 'failed' : 'failed')); });
`;
  const child = spawnSync(process.execPath, ['-e', probe], { encoding: 'utf8', timeout: 20000 });
  assert.strictEqual(child.status, 0, '无 cookie 时应当失败：' + String(child.stderr || ''));
  assert.strictEqual(String(child.stdout || '').trim(), 'failed');
});

// 2026-12-11：search 路径（sidecar 采 + sidecar 发）允许空 cookie ——
// 采集与发请求在**同一个浏览器会话**里 ⇒ 同源自洽 ⇒ 匿名链路完整。
check('显式允许匿名时（requireCookies=false），空 cookie 不再失败', () => {
  const browserPath = path.join(__dirname, '..', 'lib', 'browser.js');
  const probe = `
const browser = require(${JSON.stringify(browserPath)});
const events = [];
const page = {
  async goto() { events.push('goto'); },
  on() {},
  removeListener() {},
  async waitForFunction() {},
  async waitForTimeout() {},
  async evaluate() { return 'FAKE-BELLA-VALUE'; },
};
const fakeBrowser = {
  async newContext() {
    return { async addCookies(list) { events.push('addCookies:' + (list || []).length); }, async newPage() { return page; } };
  },
  async close() {},
};
browser.signRequest({ depCity: '北京' }, [], async () => fakeBrowser, false)
  .then((out) => {
    if (out.bella !== 'FAKE-BELLA-VALUE') { process.stderr.write('签名没拿到'); process.exit(1); }
    if (events.join('|') !== 'addCookies:0|goto') { process.stderr.write('顺序不对：' + events.join('|')); process.exit(1); }
    process.stdout.write('ok');
  })
  .catch((err) => { process.stderr.write(String((err && err.message) || err)); process.exit(1); });
`;
  const child = spawnSync(process.execPath, ['-e', probe], { encoding: 'utf8', timeout: 20000 });
  assert.strictEqual(child.status, 0, '允许匿名时应当成功：' + String(child.stderr || ''));
  assert.strictEqual(String(child.stdout || '').trim(), 'ok');
});

process.stderr.write('selftest: ' + checks + ' 项通过\n');
process.stdout.write('ok\n');
