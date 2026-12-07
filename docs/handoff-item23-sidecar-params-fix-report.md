# sidecar 采集两处修正（URL 参数名 + 会话一致性）—— 实施报告

**执行人**：orca worker（派工 `task_5ab772cdf327` / `ctx_48b9ca5dc6f7`）
**工作树**：`/Users/liyang129/orca/workspaces/flight-mcp/sandperch` —— 分支 `feature/qunar-list-adapter`
**父提交**：`9dc5597`（`docs(台账): 把 §6.26 移回 §六 段末（§七 之前），章节顺序修正`）—— **未 rebase、未回退**
**日期**：2026-12-07
**预算回填**：**模型调用 31 次 / 工具调用 56 次**（预算 ≤40 / ≤60）

---

## 0. 结论速览

| 派工条目 | 状态 | 说明 |
|---|---|---|
| A. 列表页 URL 参数名改成 `depCity` / `arrCity` / `goDate` / `from` | ✅ 已改 | 纯函数 `qunar.buildListURL(body)`；值取 body 里现成的 `depCity` / `arrCity` / `goDate`，`from` 用 body 里的常量、缺失时兜底 `touch_index_search` |
| A. 采集目标仍是 `POST /flight/api/touchInnerList`（`url().includes('InnerList')` 判据保留、零 UI 交互） | ✅ 未动 | |
| A. `pickHeaders` 白名单覆盖 `pre` / `csht`（空值头）/ `wps` / 6 位 hex 随机名 token 头 | ✅ **核对通过，无需改动** | 白名单 `KEEP_HEADERS` 已含 `pre`/`csht`/`wps`；token 头由 `isTokenHeaderName`（6 位小写 hex）覆盖；空值头因判据是 `hit !== undefined` 而被保留。**未改 `pickHeaders` 既有语义** |
| A. `allHeaders()` 必须 await | ✅ **核对通过，未重复改、未回退** | 仍是另一笔 worker 的写法：先存 promise、抓头窗口结束后再 await（`lib/browser.js:87-114`） |
| B. 采集会话 = 发请求会话（cookie 注入在**打开列表页之前**） | ✅ 已改 | `context.addCookies(...)` 在 `page.goto(...)` **之前**执行；Go 侧 `signInput.Cookies` 真正被用起来 |
| B. 内部协议传 cookie | ✅ **协议里本来就有，无需新增字段** | `signInput.Cookies`（`internal/qunarlist/envelope.go:56`）早就在写进 0600 输入载荷；本轮是 **sidecar 侧第一次真的用它**（`main.js` 把 `input.cookies` 传给 `browser.signRequest`） |
| B. 注入的 cookie 落在去哪儿域 | ✅ 已做（**口径见 §2.2 的说明**） | 域**沿用凭证面记录的 `CookiePair.Domain`**；只做「覆盖关系」判断，不另立域清单 |
| B. 没有可用 cookie ⇒ 如实失败，不造空会话硬跑 | ✅ 已做 | Go 侧：注入集合为空 ⇒ `apperr.ErrNoCredential`（安静缺席）；sidecar 侧：无可注入 cookie ⇒ 直接抛错（不启匿名会话采集） |
| 对外字段集 / 固定文案 / `priceBasis` / `comparable` / PRD 版本号 | ✅ **一字未改** | 本轮改动不触 `internal/price`、不改任何对外契约 |
| 本轮不触网 | ✅ | 全程离线：未 POST 价格接口、未跑真实上游比价、未开真浏览器 |

---

## 1. 改了什么、为什么

### 1.1 A：列表页 URL 的参数名（`scripts/qunar-bella-sidecar/lib/qunar.js` + `lib/browser.js`）

**为什么**：探针实测（`docs/item23-signature-context-probe.md` §2）——页面只认 `depCity` / `arrCity` / `goDate` 这组参数名；用旧的 `dep` / `arr` / `date` 时页面照常加载、却**一条列表请求都不发** ⇒ 采不到 `pre` / `csht` / `wps` / token 头 ⇒ 上游判 `signature_failed`。这是除 `await` 之外的第二处独立缺陷。

**怎么改**：

- 新增纯函数 `qunar.buildListURL(body)`（`lib/qunar.js`）：

  ```js
  function buildListURL(body) {
    const b = body || {};
    const query = [
      'depCity=' + encodeURIComponent(b.depCity || ''),
      'arrCity=' + encodeURIComponent(b.arrCity || ''),
      'goDate=' + encodeURIComponent(b.goDate || ''),
      'from=' + encodeURIComponent(b.from || DEFAULT_FROM),   // DEFAULT_FROM = 'touch_index_search'
    ];
    return LIST_PAGE + '?' + query.join('&');
  }
  ```

  值**直接取请求体里现成的字段**（城市名或三字码都实测可触发，页面把 URL 值原样回显进请求体 ⇒ 不需要额外做城市名解析）；`from` 优先用 body 里的常量、body 没有就按 `touch_index_search` 填。

- `lib/browser.js` 里原先那段手拼的 `?dep=&arr=&date=` 换成 `qunar.buildListURL(body)`；**采集判据（`url().includes('InnerList')`）、零 UI 交互、`allHeaders()` 的 await 写法一律保留**。

### 1.2 B：会话一致性（采集会话 = 发请求会话）

**为什么**：原先 `lib/browser.js` 用 `browser.newContext()` 起**全新匿名** context，而 Go 侧 `internal/qunarlist/request.go` 用**凭证文件里的登录 cookie** 发请求 ⇒ 算 Bella / 采头的风控会话与发请求的会话**不同源**（探针报告 §4.2 B 项）。

**怎么改**：

1. **sidecar 侧**（`lib/browser.js`）：新增 `injectSessionCookies(context, cookies)`，在 `newContext()` 之后、**`page.goto()` 之前**调用：

   ```js
   const context = await browser.newContext({ ... });
   // 会话一致性：**先注入 cookie，再打开列表页**（顺序是硬要求）。
   await injectSessionCookies(context, cookies);
   ...
   const url = qunar.buildListURL(body);
   await page.goto(url, { ... });
   ```

   注入结构由纯函数 `qunar.toPlaywrightCookies(cookies)` 生成：域**沿用凭证面记录的 `Domain`**；`Domain` 为空（域未知）⇒ 用列表页 URL 兜底作用域；`Path` 为空 ⇒ 补 `/`。
   **没有可用 cookie ⇒ 直接抛错**（`没有可用的凭证 cookie：拒绝以匿名会话采集签名头`）——不造匿名会话硬跑。

2. **协议侧**（`main.js`）：`handleSign` / `handleSearch` 把 `input.cookies` 传给 `browser.signRequest(body, cookies)`。
   **协议不需要新增字段**：`signInput.Cookies` 早就在内部协议的输入载荷里（`envelope.go:56` + `adapter.go` 写 0600 文件），Go 侧早就在带 —— 本轮只是**第一次被 sidecar 真正用起来**。这是「内部协议」不是对外 MCP 契约，对外字段集一字未动。

3. **Go 侧**（`internal/qunarlist/`）：把注入集合从「凭证里的全部 cookie」收成「**作用域覆盖列表页**的 cookie」：

   - 新增 `internal/qunarlist/cookies.go`：`scopedSignCookies()` + `domainCoversHost()`；
   - `adapter.go` 的 `fetch()` 里 `signInput.Cookies` 改用 `scopedSignCookies(cred.Cookies)`，并在其为空时**如实失败**：

     ```go
     input := signInput{Body: body, Cookies: scopedSignCookies(cred.Cookies)}
     if len(input.Cookies) == 0 {
         return nil, apperr.New(apperr.ErrNoCredential, apperr.ClassAuthRequired,
             channelid.QunarList.String(), opQuery, "本地凭证里没有可用于列表页的会话 cookie")
     }
     ```

### 1.3 ⚠️ 域判定口径的一处说明（**判断项，请 PM 复核**）

派工写「按 `internal/credential` 里既有的域判定逻辑来，不要自己另立一套」。**实查：`internal/credential` 里没有 cookie 的域判定函数** —— 它只有两样与域相关的东西：

- `CookiePair.Domain`（域由凭证面**连同 cookie 一起**带出来）；
- 凭证文件按渠道分桶（`f.Channels[channel]`）⇒ 渠道归属由凭证面决定。

因此本轮的落法是：**不另立域清单**，直接沿用凭证面记录的 `Domain`，只补一个「覆盖关系」判断（cookie 的域必须覆盖列表页 host `m.flight.qunar.com`：本身或其父域）。判据与 `internal/httpx` 的 host 白名单（`hostAllowed`，允许 host 本身与其子域）**同形、方向相反**：

```go
func domainCoversHost(domain, host string) bool {
	d := strings.ToLower(strings.TrimPrefix(strings.TrimSpace(domain), "."))
	h := strings.ToLower(strings.TrimSpace(host))
	if d == "" || h == "" { return false }
	return d == h || strings.HasSuffix(h, "."+d)
}
```

效果（见 `TestScopedSignCookies`）：`.qunar.com` / `flight.qunar.com` / `m.flight.qunar.com` / 域为空 ⇒ 注入；`passport.qunar.com` / `.example.com` ⇒ 不注入（免得把别的域的凭证带进列表页上下文）。
**若 PM 认为该另设显式的「去哪儿域清单」，请另派一笔**（改动点集中在 `cookies.go` 的一个函数）。

---

## 2. 测试结果（**全部离线，本轮不触网**）

### 2.1 必跑项

| 命令 | 结果 |
|---|---|
| `npm --prefix scripts/qunar-bella-sidecar run selftest` | ✅ **16 项通过**（既有 **11 项全部保留、一字未删改**，新增 5 项）；末行 `ok` |
| `go build ./...` | ✅ 零输出 |
| `go vet ./...` | ✅ 零输出 |
| `gofmt -l .` | ✅ 零输出 |
| `go test ./... -count=1` | ✅ **0 FAIL**（退出码 0，15 个包全 ok） |

### 2.2 新增用例

**JS 侧（`scripts/qunar-bella-sidecar/test/selftest.js`，新增 5 项，既有 11 项原样保留）**：

1. 列表页 URL 用 `depCity` / `arrCity` / `goDate` / `from`，参数名集合**正好**是这四个（防回退到 `dep` / `arr` / `date`）；
2. body 里没有 `from` 时按 `touch_index_search` 兜底；
3. cookie 转换：域沿用凭证记录的 `Domain`、域空则按列表页 URL 兜底、空 `Path` 补 `/`；
4. **cookie 注入发生在打开列表页之前**，且采集头保留**空值头 `csht`**（子进程探针 + 假浏览器，全程不触网、不起真浏览器）；
5. 没有可用 cookie 时**如实失败**（不造匿名会话硬跑）。

**Go 侧（`internal/qunarlist/session_test.go` 新增 4 条 + `internal/qunarlist/cookies.go`）**：

| 用例 | 断言 |
|---|---|
| `TestScopedSignCookies` | 注入集合的域作用域判定（含「域为空 ⇒ 保留」） |
| `TestQunarList_SignInputCookiesFromCredential` | 注入集合来自 `signInput.Cookies`，而 `signInput.Cookies` 来自**凭证面**；域/路径原样带出 |
| `TestQunarList_NoUsableCookieFailsHonestly` | 凭证里的会话 cookie 作用域覆盖不到列表页 ⇒ `apperr.ErrNoCredential`（安静缺席），**sidecar 一次都没被调用** |
| **`TestQunarList_CookieInjectionBeforeListPage`** | **派工点名的那条**：用**假 playwright 桩件**驱动**真实的 sidecar 脚本**（`main.js` + `lib/browser.js`，复制到临时目录 + 临时 `node_modules/playwright` 桩件 ⇒ **不碰仓库里真的 playwright、不开浏览器、不触网**），断言：① `addCookies` 发生在 `goto` **之前**；② 注入的 cookie 集合来自 `signInput.Cookies`（`JSESSIONID` / `QN1`）；③ 列表页 URL 的参数名与取值；④ 空值头 `csht` 被保留；⑤ **cookie 明文没有出现在 sidecar 的 stdout、也没有出现在桩件事件里** |

> 环境里没有 `node` 时该用例会 `t.Skip`（不静默通过）。本机实测 `node v24.14.0`，用例**实际执行**（0.04s）。

### 2.3 突变验证（证明新用例有牙齿，不是空跑）

| 突变 | 结果 |
|---|---|
| 把 `injectSessionCookies` 挪到 `page.goto` **之后** | ❌ 用例失败：`cookie 注入必须发生在打开列表页之前（addCookies@1，goto@0）` |
| 把 URL 参数名改回 `dep` / `arr` / `date` | ❌ 用例失败：`列表页 URL 的 depCity = ""，期望 "北京"` + `参数名集合 = [arr date dep from]` |

两次突变后均已**还原**（`git diff` 只剩本轮的预期改动）。

---

## 3. 明文纪律（C-3 / C-4）

- cookie 值**只在内存与 0600 载荷文件之间流动**：不打印、不落盘、不进日志、不进本报告（本报告只出现 cookie **名字**：`JSESSIONID` / `QN1` 与**假值** `FAKE-*`）。
- 桩件只记 cookie **名字与域**，**不记值** ⇒ 桩件里不含明文（Go 用例与 JS 用例都断言了这一点）。
- sidecar 的 stdout 仍是控制数据（方法名 / ok / 指纹），注入失败时的错误文案也不含 cookie 明文。
- 未新增任何明文落盘路径；未改 `internal/redact`。

---

## 4. 未做事项（本轮**故意不做**）

1. **不触网 / 不 POST 价格接口 / 不跑真实上游比价** —— 真机验证由 PM 另派一轮。
2. **不改 `internal/price` / `internal/redact` / `internal/apperr` / `internal/cdp/`**，不改 PRD / 规格 / `SKILL.md`，**不碰台账 `docs/progress-log.md`**（PM 单独改）。
3. **不改对外字段集 / 固定文案 / `priceBasis` / `comparable`**；PRD 版本号不动。
4. **不改 Go 侧发请求的 Cookie 头**：`request.go` 仍然发**凭证里的全部 cookie**（本轮只收窄了**注入浏览器上下文**的那一份）。
   ⇒ **一处需要披露的行为变化**：`ModeSidecarSearch` 模式下，sidecar 自己 POST 时用的 cookie 是**输入载荷里那一份**（现在是作用域覆盖列表页的子集，不再是全部）。该模式不是生产默认路径（默认 `ModeSignThenPost`），且收窄方向与目标 host 一致。
5. **没做城市名解析**：URL 值直接用 body 里的 `depCity` / `arrCity`（城市名或三字码都实测可触发）。
6. **没做 UI 交互**：仍是「打开列表页 ⇒ 页面自动发列表请求 ⇒ 从这条请求上取头」。
7. **没改 `pickHeaders` 的既有语义**（白名单本来就覆盖四类头）。
8. **没动 `allHeaders()` 的 await 写法**（另一笔 worker 已修，核对无误）。
9. **没写「去哪儿域清单」**：见 §1.3 —— 若 PM 裁定要显式清单，改动点集中在 `internal/qunarlist/cookies.go` 的一个函数。

---

## 5. 未确证项（**原样照抄派工，未自行下结论**）

① 「跨会话采集的头 + 外部 cookie」是否真被上游拒 —— 本轮按上面 B 修（成本低、无副作用），**是否真被拒留给下一轮真机验证**；

② `wps` 恒为 21 是否影响上游接受 —— **未实测**，留给下一轮真机验证（在真发一次请求的结果里看）。

**本轮补充的未确证项（供下一轮真机验证时一并看）**：

③ 「注入 cookie 后，页面自己那条列表请求是否**真的带上了** `pre` / `csht` / `wps` / token 头」—— 本轮**没有真浏览器实测**（离线桩件），真机轮需确认「带登录 cookie 的 context 里，页面仍会发列表请求、且头仍在」。
④ 「`csht` 空值头在真实 `allHeaders()` 里会不会被浏览器丢掉」—— 探针报告记的是**存在且为空**；本轮只验证了 sidecar 侧的 `pickHeaders` 会保留空值（真机轮需再确认浏览器侧）。
⑤ 注入的 cookie 会不会让上游从「匿名态」变成「登录态」从而改变返回码（例如 `code=8` 与 `code=-1` 的分布）—— 真机轮看。

---

## 6. 改动清单

| 文件 | 改了什么 |
|---|---|
| `scripts/qunar-bella-sidecar/lib/qunar.js` | 新增 `DEFAULT_FROM` 常量、`buildListURL(body)`、`toPlaywrightCookies(cookies)`；导出这三项。**既有函数语义一字未改** |
| `scripts/qunar-bella-sidecar/lib/browser.js` | `signRequest(body, cookies, launch)`：新增 cookie 注入（**在 `page.goto` 之前**）、列表页 URL 改用 `buildListURL`；新增并导出 `injectSessionCookies`。**`allHeaders()` 的 await 写法保留未动** |
| `scripts/qunar-bella-sidecar/main.js` | `handleSign` / `handleSearch` 把 `input.cookies` 传给 `signRequest`；协议注释补上输入载荷形状（内部协议） |
| `scripts/qunar-bella-sidecar/test/selftest.js` | 新增 5 项断言（既有 11 项原样保留） |
| `internal/qunarlist/cookies.go`（新） | `scopedSignCookies()` + `domainCoversHost()`（域作用域判定） |
| `internal/qunarlist/adapter.go` | `fetch()` 用 `scopedSignCookies` 构造 `signInput.Cookies`；为空时如实失败（`ErrNoCredential`） |
| `internal/qunarlist/session_test.go`（新） | 4 条用例（含派工点名的「注入发生在打开列表页之前」） |
| `docs/handoff-item23-sidecar-params-fix-report.md`（新） | 本报告 |

**未改**：PRD / 规格 / `SKILL.md` / `docs/progress-log.md` / `internal/price` / `internal/redact` / `internal/apperr` / `internal/cdp/`。
