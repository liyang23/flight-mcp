#!/usr/bin/env node
'use strict';

/**
 * 去哪儿 Bella 签名 sidecar —— stdio JSON-RPC（NDJSON，一行一个 JSON 对象）。
 *
 * 协议（Go 侧 internal/sidecar 是客户端）：
 *
 *   请求：{"jsonrpc":"2.0","id":1,"method":"sign","params":{"inputPath":"…","outputPath":"…"}}
 *   成功：{"jsonrpc":"2.0","id":1,"result":{"ok":true,"fingerprint":"ab12cd34"}}
 *   失败：{"jsonrpc":"2.0","id":1,"error":{"code":-32000,"message":"…"}}
 *
 * 输入载荷文件（0600，**内部协议**：不对外暴露、不进 MCP 契约）：
 *   {"body":{…上游请求体…},"cookies":[{"name":"…","value":"…","domain":"…","path":"…"}]}
 *   cookies 来自 Go 侧的凭证面（signInput.Cookies）⇒ 采集会话与发请求会话同源。
 *
 * 方法：
 *   ping   —— 离线握手（不碰浏览器、不触网）。
 *   sign   —— 算 Bella + 签名相关的头，写进 outputPath（0600）。
 *   search —— 算签名 + 发列表请求（POST touchInnerList），响应写进 outputPath（0600）。
 *
 * **密钥面纪律（C-3 / C-4）**：
 *   - stdout 只走**控制数据**：方法名、ok、指纹、错误分类。**绝不**输出 Cookie / Bella / pre 明文；
 *   - stderr 同样只允许指纹与长度；
 *   - 载荷（Bella、签名头、Cookie、请求体、响应体）一律走 **0600 文件**，
 *     由 Go 侧在仓库外的临时目录里创建与销毁 —— 不进日志、不进对话、不进仓库。
 */

const fs = require('fs');
const path = require('path');

const qunar = require('./lib/qunar');
const browser = require('./lib/browser');

const NAME = 'qunar-bella-sidecar';
const VERSION = '0.1.0';
const PROTOCOL = 'jsonrpc-2.0-ndjson';

/** 输出文件权限：0600（明文载荷只落在 0600 文件里）。 */
const FILE_MODE = 0o600;

/** stderr 日志行数上限（诊断用，不含明文）。 */
const MAX_STDERR_LINES = 200;

/** 错误码：与 JSON-RPC 保留段区分。 */
const ERR_FAILED = -32000;

/** 写一行 JSON 到 stdout（协议通道）。 */
function reply(id, result) {
  process.stdout.write(JSON.stringify({ jsonrpc: '2.0', id: id, result: result }) + '\n');
}

/** 写一行 JSON 到 stdout（错误）。 */
function replyError(id, code, message) {
  process.stdout.write(
    JSON.stringify({ jsonrpc: '2.0', id: id, error: { code: code, message: message } }) + '\n'
  );
}

/**
 * 写 stderr 日志。
 *
 * **只允许**方法名、指纹、字节数、错误分类名这类不含凭证明文的短信息。
 */
function log(message) {
  process.stderr.write('[' + NAME + '] ' + message + '\n');
}

/** 把未知异常压成不含明文的短描述（错误分类名 + 消息指纹）。 */
function safeError(err) {
  if (!err) return '未知错误';
  const name = String(err.name || 'Error').slice(0, 40);
  const fp = qunar.fingerprint(String(err.message || ''));
  return name + '（消息指纹 ' + fp + '）';
}

/** 读 JSON 文件。 */
function readJSON(file) {
  return JSON.parse(fs.readFileSync(file, 'utf8'));
}

/** 写 JSON 文件（0600）。 */
function writeJSON(file, value) {
  fs.mkdirSync(path.dirname(file), { recursive: true, mode: 0o700 });
  fs.writeFileSync(file, JSON.stringify(value), { mode: FILE_MODE });
  // umask 可能把权限改窄，但不会改宽；这里再显式收一次，保证「不宽于 0600」。
  fs.chmodSync(file, FILE_MODE);
}

/** 拼 Cookie 头（浏览器采集或凭证加载器给的 cookie 列表）。 */
function cookieHeader(cookies) {
  if (!Array.isArray(cookies) || cookies.length === 0) return '';
  return cookies
    .filter((c) => c && c.name)
    .map((c) => c.name + '=' + c.value)
    .join('; ');
}

/** 处理 sign：算签名，把载荷写进 outputPath。 */
async function handleSign(params) {
  const input = readJSON(params.inputPath);
  // cookies 走**内部协议**的输入载荷（不是对外 MCP 契约）：sidecar 用它把采集会话
  // 与 Go 侧发请求的会话对齐（同一个登录 cookie 面）。
  const signed = await browser.signRequest(input.body || {}, input.cookies || []);
  if (!signed.bella) {
    throw new Error('签名计算失败：上游风控脚本没有产出 Bella');
  }
  writeJSON(params.outputPath, { bella: signed.bella, headers: signed.headers || {} });
  return { ok: true, fingerprint: qunar.fingerprint(signed.bella) };
}

/** 处理 search：算签名 + 发列表请求，把响应写进 outputPath。 */
async function handleSearch(params) {
  const input = readJSON(params.inputPath);
  // requireCookies = false：**采集与发请求都在 sidecar 自己的浏览器会话里** ⇒ 同源
  // ⇒ 允许空 cookie（匿名采集 + 匿名发请求，Cookie 头也为空，两边一致）。
  const signed = await browser.signRequest(input.body || {}, input.cookies || [], null, false);
  if (!signed.bella) {
    throw new Error('签名计算失败：上游风控脚本没有产出 Bella');
  }
  const response = await browser.postList(
    input.body || {},
    signed.bella,
    signed.headers || {},
    cookieHeader(input.cookies)
  );
  writeJSON(params.outputPath, { status: response.status, bodyText: response.bodyText });
  return { ok: true, fingerprint: qunar.fingerprint(response.bodyText || '') };
}

/** 方法路由。 */
async function handle(method, params) {
  switch (method) {
    case 'ping':
      // 离线握手：不 require playwright、不起浏览器、不触网。
      return { ok: true, name: NAME, version: VERSION, protocol: PROTOCOL };
    case 'sign':
      return await handleSign(params || {});
    case 'search':
      return await handleSearch(params || {});
    default:
      const err = new Error('未知方法：' + String(method).slice(0, 40));
      err.rpcCode = -32601;
      throw err;
  }
}

/** 处理一行请求。 */
async function handleLine(line) {
  const trimmed = line.trim();
  if (!trimmed) return;
  let request;
  try {
    request = JSON.parse(trimmed);
  } catch (err) {
    replyError(null, -32700, '请求不是合法 JSON');
    return;
  }
  const id = request && request.id !== undefined ? request.id : null;
  const method = String((request && request.method) || '').slice(0, 40);
  try {
    const result = await handle(method, request && request.params);
    reply(id, result);
  } catch (err) {
    const code = err && err.rpcCode ? err.rpcCode : ERR_FAILED;
    const message = err && err.rpcCode ? String(err.message).slice(0, 200) : safeError(err);
    log('方法 ' + method + ' 失败：' + message);
    replyError(id, code, message);
  }
}

/** 逐行读 stdin。 */
function main() {
  let buffer = '';
  process.stdin.setEncoding('utf8');
  process.stdin.on('data', (chunk) => {
    buffer += chunk;
    let index;
    while ((index = buffer.indexOf('\n')) >= 0) {
      const line = buffer.slice(0, index);
      buffer = buffer.slice(index + 1);
      void handleLine(line);
    }
  });
  process.stdin.on('end', () => {
    if (buffer.trim()) void handleLine(buffer);
    process.exit(0);
  });
  process.on('uncaughtException', (err) => {
    log('未捕获异常：' + safeError(err));
  });
}

main();
