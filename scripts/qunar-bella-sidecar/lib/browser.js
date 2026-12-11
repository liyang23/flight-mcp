'use strict';

/**
 * 浏览器层：用 Playwright 打开去哪儿列表页，拿到签名与签名相关的请求头。
 *
 * 为什么必须用浏览器（Bella 的 envHash 依赖浏览器环境）：
 *   Bella = june_v + '##' + sha1 + '##' + envHash + '##' + nonce + '##' + keyArray，
 *   其中 envHash = enhanceBase(JSON.stringify(envMap), ver)，
 *   enhanceBase / nonSecure / buildBParam 是上游自研加密（yaml:690-711），
 *   纯 node crypto 复现没有成功先例 ⇒ 只能让真实浏览器算。
 *
 * **绝不打印 Bella / pre / Cookie 的明文**（C-3 / C-4）：本模块只把结果**返回**给调用方，
 * 由 main.js 写进 0600 文件；任何 console / stderr 只允许出现指纹与长度。
 */

const qunar = require('./qunar');

/**
 * 浏览器启动参数 —— 里面的抗自动化开关是**承重参数**，不是可选项。
 *
 * ⚠️ `--disable-blink-features=AutomationControlled` 让 `navigator.webdriver` 为 false。
 * 上游在**响应里下发**一段 `t1000` 解码 JS 源码，页面拿到响应后由上游自带的
 * `Judge.doom` 去 `eval` 它；那段源码**检测 `navigator.webdriver === true`**，
 * 命中就进入**死循环** ⇒ 渲染进程崩溃（Playwright 报 "Target crashed" / 渲染进程 OOM）。
 *
 * ⚠️ 这条崩溃路径在**当前实现里就是活的**：`signRequest` 的 `page.goto(列表页)`
 * 会让**页面自己**发一次列表请求，页面就会 eval 那段 `t1000`。
 * 实测（2026-12-07 真机，见 docs/handoff-item23-r5-decode-report.md §④）：
 * 带本参数时命中 `t1000` 的**非 webdriver 分支**（N=541）⇒ 页面正常解码、不崩。
 *
 * ⇒ **删掉这个参数 = 让渲染进程崩**（不是「签名算不出来」，是浏览器进程挂掉）。
 * test/selftest.js 有一条**离线**断言钉住它，别靠口口相传。
 */
const LAUNCH_ARGS = [
  '--disable-blink-features=AutomationControlled',
  '--ignore-certificate-errors',
];

/**
 * 启动浏览器：优先用系统 Chrome（与 scripts/fliggy-intl-playwright 同款），
 * 没有就回落到 Playwright 自带的 Chromium。
 */
async function launchBrowser() {
  // 延迟 require：没装 playwright 时 sidecar 仍要能起来（ping / 纯函数自检不依赖它）。
  const { chromium } = require('playwright');
  const base = {
    headless: true,
    args: LAUNCH_ARGS.slice(),
  };
  try {
    return await chromium.launch(Object.assign({ channel: 'chrome' }, base));
  } catch (err) {
    return await chromium.launch(base);
  }
}

/**
 * 把凭证 cookie 注入浏览器上下文。
 *
 * **会话一致性**：采集会话（算 Bella / 采头）必须与发请求会话**同源**
 * ⇒ cookie 必须在**打开列表页之前**注入同一个 context。
 *
 * 没有可用 cookie 时的行为**由调用方决定**（`requireCookies`）：
 *
 *   - `requireCookies = true`（sign 路径）：**直接失败**。Go 侧带 cookie 发请求，
 *     采集却在匿名浏览器会话里 ⇒ 采到的头与发请求的会话**不同源**。
 *   - `requireCookies = false`（search 路径）：**允许空 cookie**。sidecar 采、
 *     sidecar 发，**采集与发请求在同一个浏览器会话里** ⇒ 同源自洽，
 *     匿名采集 + 匿名发请求（Cookie 头也为空，两边一致）是一条完整链路。
 *
 * @param {object} context Playwright 的 BrowserContext。
 * @param {Array} cookies 凭证 cookie 列表（**明文只在内存里流转**）。
 * @param {boolean} requireCookies 空 cookie 时是否拒绝（默认 true）。
 * @returns {Promise<Array>} 实际注入的 cookie 结构（不含明文日志）。
 */
async function injectSessionCookies(context, cookies, requireCookies) {
  const list = qunar.toPlaywrightCookies(cookies);
  if (list.length === 0 && requireCookies !== false) {
    throw new Error('没有可用的凭证 cookie：拒绝以匿名会话采集签名头');
  }
  await context.addCookies(list);
  return list;
}

/**
 * 算出 Bella 签名与签名相关的请求头。
 *
 * 流程照 Python 参考实现（reference/python/qunar_flight/qunar_session.py）的行为规格：
 *   1. **先注入凭证 cookie**（会话与发请求的会话同源）；
 *   2. 打开列表页（带出发地 / 目的地 / 日期，页面会自己发一次 touchInnerList）；
 *   3. 从这次请求里抓 `pre` / `csht` / `wps` / 随机名 token 头；
 *   4. 等风控脚本就位（window.Bella 是函数），在**页面上下文内**算 Bella。
 *
 * @param {object} body 上游请求体（不含 Bella）。
 * @param {Array} cookies 凭证 cookie 列表（明文只在内存里流转，不得进日志）。
 * @param {Function} launch 浏览器启动函数（默认 launchBrowser；离线自检注入假实现）。
 * @param {boolean} requireCookies 空 cookie 时是否拒绝（默认 true；见 injectSessionCookies）。
 * @returns {Promise<{bella: string, headers: object}>}
 */
async function signRequest(body, cookies, launch, requireCookies) {
  const startBrowser = launch || launchBrowser;
  const browser = await startBrowser();
  try {
    const context = await browser.newContext({
      userAgent: qunar.USER_AGENT,
      viewport: { width: 1440, height: 900 },
      locale: 'zh-CN',
      timezoneId: 'Asia/Shanghai',
      ignoreHTTPSErrors: true,
    });
    // 会话一致性：**先注入 cookie，再打开列表页**（顺序是硬要求）。
    await injectSessionCookies(context, cookies, requireCookies);

    const page = await context.newPage();

    let capturedPromise = null;
    const onRequest = (request) => {
      if (request.url().includes('InnerList')) {
        try {
          // playwright 的 allHeaders() 返回 **Promise**：这里先把 promise 存下来，
          // 等抓头窗口结束后再 await（漏 await 会让 pickHeaders 恒得 {}）。
          capturedPromise = request.allHeaders();
        } catch (err) {
          capturedPromise = null;
        }
      }
    };
    page.on('request', onRequest);

    // 参数名必须是 depCity / arrCity / goDate（用 dep / arr / date 页面不会发列表请求）。
    const url = qunar.buildListURL(body);
    await page.goto(url, { waitUntil: 'domcontentloaded', timeout: 90000 });
    // 风控脚本是异步注入的：等 window.Bella 就位。
    await page.waitForFunction('() => typeof window.Bella === "function"', { timeout: 30000 });
    // 给页面自己那次列表请求留出时间（抓 pre / token 头要用）。
    await page.waitForTimeout(3000);
    page.removeListener('request', onRequest);

    // 抓头窗口结束后再取结果：allHeaders() 是 Promise，此刻 await 才拿得到真头。
    let captured = null;
    if (capturedPromise) {
      captured = await capturedPromise.catch(() => null);
    }

    const bella = await page.evaluate((raw) => {
      const copy = Object.assign({}, raw);
      copy.Bella = window.Bella(copy);
      return copy.Bella;
    }, body);

    return {
      bella: String(bella || ''),
      headers: qunar.pickHeaders(captured || {}),
    };
  } finally {
    await browser.close().catch(() => {});
  }
}

/**
 * 用 Node 自带的 fetch 发列表请求（浏览器只负责算签名）。
 *
 * 请求头 = 固定头 + 浏览器采集的签名头 + Cookie。
 */
async function postList(body, bella, headers, cookie) {
  const signed = Object.assign({}, body);
  signed.Bella = bella;

  const requestHeaders = qunar.staticHeaders(cookie);
  for (const key of Object.keys(headers || {})) {
    requestHeaders[key] = headers[key];
  }
  const response = await fetch(qunar.INNER_LIST_URL, {
    method: 'POST',
    headers: requestHeaders,
    body: JSON.stringify(signed),
  });
  const text = await response.text();
  return { status: response.status, bodyText: text };
}

module.exports = { launchBrowser, signRequest, injectSessionCookies, postList, LAUNCH_ARGS };
