# 真机登录轮暴露的登录流两缺陷 + sidecar 采集头缺 `await` —— 修复报告

**派工**：`docs/handoff-item23-login-flow-fix.md`（PM 裁定：改判据，不换落地页）。
**分支 / 父提交**：`feature/qunar-list-adapter` @ `f9a3ffd`（未 rebase、未回退）。
**本轮性质**：**离线**改动——不触网、不弹浏览器、不跑真实上游；真机验证由 PM 另派。

---

## 0. 结论

| 项 | 结果 |
|---|---|
| 缺陷 1（路径② 把「302 重定向」当「登录页走完了」） | **已修**：基线 URL 改成「稳定后才记」，路径② 要求「与基线不同 **且** 连续稳定 ≥2 次」 |
| 缺陷 2（只看 `JSESSIONID` ⇒ 匿名会话假成功） | **已修**：成功判据加严为 `HasSessionCookie` **且**（`sawLoginPage` **或** 登录态标志 cookie） |
| 缺陷 3（sidecar `allHeaders()` 漏 `await` ⇒ 采集头恒空） | **已修**：存 promise、抓头窗口结束后再 `await`（带 `.catch(() => null)`） |
| 路径①（`sawLoginPage`）行为 | **一字未改**，P2-1 的误分类修复仍在 |
| 四类失败的 `errorType` / 逐字文案 / 失败体形态 | **一字未改** |
| PRD / 规格 / `SKILL.md` / 台账 `docs/progress-log.md` | **未碰**（PRD 版本号不动） |
| 验收 | `go build` / `go vet` / `gofmt -l` **零输出**；`go test ./... -count=1` **0 FAIL（370 个顶层 PASS）**；sidecar `npm run selftest` **11/11 ok** |

---

## 1. 改了什么

### 1.1 缺陷 1：`waitLogin` 路径② 的基线 URL 改成「稳定后才记」

**文件:行**：`internal/cdp/cdp.go:56`（新常量 `stableObservations`）、`internal/cdp/cdp.go:515-577`（`waitLogin`）。

改动前（`cdp.go:508` 旧行号）：

```go
if initialURL == "" {
    initialURL = pageURL          // ← 第一次观测到的业务页 URL 立刻当基线
}
...
if sawLoginPage || (initialURL != "" && !sameURL(pageURL, initialURL)) {   // ← 路径②
    return nil, cdpErr(apperr.ErrLoginStateMissing, "登录页已离开但没拿到 JSESSIONID")
}
```

改动后（`cdp.go:544-569`）：

```go
// 稳定性计数：同一个 URL 连续出现 ≥ stableObservations 次才算「稳定」。
if pageURL == lastURL {
    runCount++
} else {
    lastURL = pageURL
    runCount = 1
}
switch {
case isLoginURL(pageURL):
    sawLoginPage = true                              // ← 路径① 判据一字未改
case strings.Contains(pageURL, "qunar.com"):
    // 基线只在「稳定」后才记（重定向是 1 秒瞬态，落地页来不及当基线）。
    if initialURL == "" && runCount >= stableObservations {
        initialURL = pageURL
    }
    if sawLoginPage {                                // ← 路径①
        return nil, cdpErr(apperr.ErrLoginStateMissing, "登录页已离开但没拿到 JSESSIONID")
    }
    // 路径②：当前 URL 与基线不同 **且** 连续稳定 ≥ stableObservations 次。
    if initialURL != "" && !sameURL(pageURL, initialURL) && runCount >= stableObservations {
        return nil, cdpErr(apperr.ErrLoginStateMissing, "登录页已离开但没拿到 JSESSIONID")
    }
}
```

判据的三条性质：

1. **基线「稳定后才记」**：只有同一个 URL **连续观测到 ≥2 次**（poll 默认 1s ⇒ ≈2s）才记为基线 `initialURL`；第一次观测到的 URL 只是候选。落地页 `https://flight.qunar.com/` 只存活约 1 秒（真机 50ms 采样：t+0.0s 是 flight、t+1.0s 已是 www）⇒ 它**来不及**当基线，基线落在稳定的重定向目标上 ⇒ 这次自动跳转不会再命中路径②。
2. **路径② 要求「不同 **且** 稳定」**：重定向是 1 秒瞬态、人工登录是十几秒 ⇒ 稳定判定把二者区分开；「一直停在登录页」不受影响（`isLoginURL` 优先判定，仍走不到路径②）。
3. **路径① 不回归**：`sawLoginPage` 的判据与命中位置与改前逐字一致（只是从 `if sawLoginPage || (...)` 的合并条件里拆出来独立成一条，语义不变）。

失败文案 `"登录页已离开但没拿到 JSESSIONID"`、`errorType`（`login_state_missing`）、失败体形态（`ok=false` + 带 `data` 且只装 `coverage`）**一字未改**——`internal/mcpserver/reauth.go:38` 的用户可见文案与 `internal/apperr` 的分类映射都没碰。

### 1.2 缺陷 2：成功判据加严

**文件:行**：`internal/cdp/cdp.go:590`（`loginSucceeded`）、`internal/cdp/cdp.go:603`（`hasLoginStateCookie`）、`internal/cdp/cdp.go:58-60`（两个 cookie 名前缀常量）。

```go
func loginSucceeded(cookies []credential.CookiePair, sawLoginPage bool) bool {
    if !credential.HasSessionCookie(cookies) {   // JSESSIONID
        return false
    }
    if sawLoginPage {                             // 轮询观测到过登录页
        return true
    }
    return hasLoginStateCookie(cookies)           // _gc_usr_id_* / _gc_s_*
}
```

- 依据：真机登录成功的凭证里 cookie 名单**同时**含 `JSESSIONID` 与 `_gc_usr_id_*` / `_gc_s_*`（`docs/item23-live-upstream-report.md` §2.2「登录态判据」行）；匿名页面**不产生**后两个。
- 只看 **cookie 名**前缀，不看值（值是明文凭证，不许进日志/错误）；本轮没有打印任何 cookie / Bella / `pre` 的明文或片段。
- 四类失败分支名、逐字文案、失败体形态一律不变。

### 1.3 缺陷 3：sidecar 采集头补 `await`

**文件:行**：`scripts/qunar-bella-sidecar/lib/browser.js:59-67`（存 promise）、`:88-92`（窗口结束后再 `await`）。

```js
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
...
// 抓头窗口结束后再取结果：allHeaders() 是 Promise，此刻 await 才拿得到真头。
let captured = null;
if (capturedPromise) {
  captured = await capturedPromise.catch(() => null);
}
```

**只改这一处逻辑**：采集目标（哪些头）、URL 构造、`pickHeaders` 的挑选规则、`postList` 一律没动（采集目标是另一笔调查的结论）。

---

## 2. 为什么

- **缺陷 1 的根因**（`docs/item23-live-upstream-report.md` §2.1 / §6.3 选项 ②）：旧路径②把「当前 URL ≠ 首个观测到的 URL」直接当成「登录页走完了」，而匿名打开 `https://flight.qunar.com/` 会被去哪儿 **302 到 `https://www.qunar.com/`** ⇒ 第 1 次轮询记下 `initialURL=flight`、第 2 次轮询 URL 变了 ⇒ **2 秒内**误判 `login_state_missing`，owner 连操作窗口都没有。PM 裁定改判据、不换落地页 ⇒ 按「基线稳定后才记 + 路径② 要求稳定」实现。
- **缺陷 2 的根因**（同上 §6.3 第 2 条）：`passport.qunar.com` **匿名访问就会带 `JSESSIONID`** ⇒ 只看 `JSESSIONID` 存在会把「匿名会话」当成登录成功（假成功）。加严成「有 `JSESSIONID` **且**（观测到过登录页 **或** 有 `_gc_usr_id_*` / `_gc_s_*`）」⇒ 匿名会话拿不到这两个标志 ⇒ 不会被判成功。
- **为什么路径① 保持原样**：路径① 是 item 22 第 1 期复核 P2-1 修过的行为（`docs/item22-phase1-fixes-report.md` 任务 C），派工明写「不许回归」⇒ 只改路径② 与成功判据。

---

## 3. 测试

### 3.1 假件改造（沿用同一套 fake session 手法）

`internal/cdp/cdp_test.go` 的假 CDP 服务新增 **cookie 时间线**（`startFakeCDPSeq` / `newTestRunnerSeq`）：每轮轮询取 cookie 走时间线的下一格，走完后保持最后一格。原来的 `startFakeCDP` / `newTestRunner` 签名与行为**不变**（单格时间线 = 恒定 cookie 集合），既有 9 条用例的写法不受影响。

### 3.2 新增用例（6 条）

| 用例 | 覆盖 | 期望 |
|---|---|---|
| `TestRunTransientRedirectNotStateMissing`（`:400`） | **缺陷 1**：落地页只存活一轮就被 302 走，之后稳定在重定向目标；第 4 轮用户登录完成 | **不判** `login_state_missing`，流程继续等到成功并返回带 `JSESSIONID` 的 cookie |
| `TestRunLoginStateMissingAfterSawLoginPage`（`:433`） | **路径① 不回归**：观测到登录页 URL → 回到业务页、无会话 | `login_state_missing`（`errorType` 同查） |
| `TestRunAnonymousSessionIsNotSuccess`（`:454`） | **缺陷 2**：只有 `JSESSIONID`、无登录态标志 cookie、从未观测到登录页 | **不判成功**（且不判 `login_state_missing`）⇒ `login_abandoned` |
| `TestRunSuccessWithLoginStateCookie`（`:483`） | **缺陷 2**：`JSESSIONID` + `_gc_usr_id_*` | 判成功 |
| `TestRunSuccessAfterSawLoginPage`（`:502`） | **缺陷 2**：`JSESSIONID` + 曾观测到登录页 | 判成功 |
| `TestRunLoginAbandonedOnNoActivity`（`:524`） | 无活动超时 | `login_abandoned`（`errorType` 同查） |

### 3.3 两条**既有用例**的假数据调整（必须让 PM 过目）

判据变了 ⇒ 旧假数据的前提不再成立；**断言一个字没改**，只调整了喂给假服务的时间线：

| 用例 | 调整 | 为什么必须调 |
|---|---|---|
| `TestRunSuccess`（`:290`） | cookie 列表**加一个** `_gc_usr_id_1234` | 新成功判据要求「`JSESSIONID` + 登录态标志（或观测到登录页）」；旧假数据只有 `JSESSIONID` + `qfuid` ⇒ 按新判据**本就不该**判成功（那正是缺陷 2 要拦的匿名会话） |
| `TestRunLoginStateMissingWithoutLoginPageFrame`（`:359`） | URL 时间线由 `flight → flightlist` 改为 `flight → flight → flightlist` | 基线现在「稳定后才记」⇒ 落地页必须**连续出现两次**才能当基线，否则它只是候选、`flightlist` 自己成了基线 ⇒ 路径② 无从触发。真实场景里落地页在用户点登录前会停留数秒（1s 轮询下必然被观测 ≥2 次），新假数据才是真机时序 |

> ⚠️ 这两条是**判据语义变化**导致的假数据更新，不是「改断言凑数」：两条用例的**断言（期望 errorType / 期望返回）逐字未动**，PASS 数只因新增用例上升。

### 3.4 红-绿证明（新用例在旧判定下确实红）

把 `internal/cdp/cdp.go` 临时换回 `HEAD` 版本（`git show HEAD:internal/cdp/cdp.go`）再跑：

```
--- FAIL: TestRunTransientRedirectNotStateMissing (0.03s)
--- FAIL: TestRunAnonymousSessionIsNotSuccess (0.00s)
FAIL	flight-mcp/internal/cdp	1.779s
```

恰好两条针对两个缺陷的新用例红，其余全绿 ⇒ 新用例确实在守这两个缺陷。恢复新实现后 `internal/cdp` 15/15 全绿。

### 3.5 验收命令与结果（全部离线）

```
$ gofmt -l .                     # 零输出
$ go build ./...                 # 通过
$ go vet ./...                   # 通过（零输出）
$ go test ./... -count=1         # 0 FAIL
ok  	flight-mcp/internal/apperr	0.436s
ok  	flight-mcp/internal/cdp	3.642s
ok  	flight-mcp/internal/channel	0.713s
ok  	flight-mcp/internal/channel/fliggy	1.908s
ok  	flight-mcp/internal/channel/qunar	1.521s
ok  	flight-mcp/internal/coverage	1.110s
ok  	flight-mcp/internal/credential	3.019s
ok  	flight-mcp/internal/geo	3.564s
ok  	flight-mcp/internal/httpx	4.713s
ok  	flight-mcp/internal/mcpserver	35.679s
ok  	flight-mcp/internal/price	5.185s
ok  	flight-mcp/internal/qunarlist	5.540s
ok  	flight-mcp/internal/redact	5.652s
ok  	flight-mcp/internal/sidecar	6.009s
ok  	flight-mcp/internal/suggest	5.741s
（cmd/flightmcp、internal/channelid、internal/channelset、internal/config 无测试文件）

顶层 PASS 数：370（`go test ./... -count=1 -v | grep -c "^--- PASS"`），FAIL 数：0。
internal/cdp 包内用例：9 → 15（新增 6 条，见 §3.2）。

$ cd scripts/qunar-bella-sidecar && npm run selftest
  ok - 请求体字段与上游 schema 对齐
  ok - 请求头只保留签名相关的头 + 随机名 token 头
  ok - 随机名 token 头识别：6 位小写 hex
  ok - 上游码归属：风控优先（code=7 与 bstatus.code=10004 都归风控）
  ok - 上游码归属：登录态失效归 auth
  ok - 上游码归属：签名失败归 signature（**不得**当无数据）
  ok - 上游码归属：网关参数错误归 param；成功归 ok
  ok - 响应归一化按 fallback 顺序取字段
  ok - 指纹是 sha256 前 8 位，且与明文无关
  ok - stdio JSON-RPC 的 ping 往返（离线，不起浏览器）
  ok - 未知方法回错误对象，且不泄露明文
selftest: 11 项通过
ok
```

---

## 4. 引用的 PRD 原文行号（**只引用、未改**）

本轮**没有**改 PRD 一字（含版本号）。以下是与「登录成功/失败判据」相关的原文坐标，供 PM 另开一轮做口径对齐：

| PRD 行号 | 原文（摘录） | 与本轮的关系 |
|---|---|---|
| `docs/spec/prd-flight-mcp.md:507` | `6. 服务：在浏览器上下文中读取 .qunar.com 域 cookie` | 成功判据的流程位置 |
| `docs/spec/prd-flight-mcp.md:508` | `├─ 缺 JSESSIONID → 返回 login_state_missing（§3.7.3）` | **只把 `JSESSIONID` 当成功/失败分界**——本轮已加严（缺陷 2），此处口径待对齐 |
| `docs/spec/prd-flight-mcp.md:509` | `└─ 取到 → 提取 JSESSIONID 等会话 cookie` | 同上：「取到」的含义现在是「取到 **且** 有登录态标志」 |
| `docs/spec/prd-flight-mcp.md:526` | `\| login_state_missing \| 登录页走完了，但拿不到含 JSESSIONID 的 cookie \| 不写凭证文件 \| 「去哪儿登录看起来成功了，但没拿到登录态（缺 JSESSIONID），本次去哪儿渠道未启用。可以再试一次，或先看其他渠道的结果。」` | §3.7.3 四条失败分支之一；**逐字文案未改**，但「登录页走完了」的判定现在含稳定性条件 |
| `docs/spec/prd-flight-mcp.md:527` | `\| credential_store_unwritable \| …` | 同表另一行，**未改**（供对照口径） |
| `docs/spec/prd-flight-mcp.md:585` | `\| login_state_missing \| CDP 登录流程：登录完成但没取到含 JSESSIONID 的 cookie \| 说明登录态缺失、建议重试一次；其余渠道结果照常返回 \|` | skill 侧错误语义映射，**未改** |
| `docs/spec/prd-flight-mcp.md:947` | `\| login_state_missing \| 登录完成但没取到含 JSESSIONID 的 cookie \|` | §4.0 错误类型表，**未改** |
| `docs/spec/prd-flight-mcp.md:1156` | `\| **CDP 登录：登录后仍无登录态**（缺 JSESSIONID） \| 同上 \| login_state_missing \| 进 channelsFailed \| 该渠道缺席 \| 「…（缺 JSESSIONID）…」` | §7.1 降级矩阵行，**未改** |

> 说明：本轮**未**回写 PRD。上面 508 / 509 行的「缺 / 取到 JSESSIONID」二分，与本轮实现的新成功判据（`JSESSIONID` **且**（观测到登录页 **或** `_gc_usr_id_*` / `_gc_s_*`））**不再完全等价**；§3.7.3 L526 的触发条件表述同理。**口径对齐由 PM 另开一轮做**（PRD 版本号本轮不动）。

---

## 5. 未做事项 / 残留风险 / 需要 PM 知道的事

**未做（本轮明确不做）**：

1. **不触网、不弹浏览器、不跑真实上游**——本轮全部离线；真机验证（owner 配合登录）由 PM 另派。
2. **不改 PRD / 规格 / `SKILL.md` / 台账 `docs/progress-log.md`**（台账由 PM 单独改，避免同工作树两个写入者）。
3. **不改** `internal/price` / `internal/redact` / `internal/apperr` / `internal/qunarlist` / `internal/sidecar`；对外字段集、固定文案、`priceBasis` / `comparable` 一字未动。
4. **不改 sidecar 的采集目标与 URL 构造**（那是另一笔调查的结论）；sidecar 自检仍是 11 项（**没加第 12 项**，因为「11/11 仍 ok」是本轮验收口径；`browser.js` 的 `await` 修复**没有离线单测**——playwright 的 `allHeaders()` 需要真浏览器才能验证，属真机轮范围）。
5. **没做 PRD 回写**（见 §4）。

**残留风险（据实记录）**：

1. **落地页若被连续观测到 ≥2 次，仍可能被路径② 命中**：基线取「第一个稳定下来的 URL」。真机实测落地页只存活约 1 秒（默认 poll 1s ⇒ 通常只被观测到 1 次）⇒ 落地页当不了基线；但**若**落地页活过 2 秒（例如网络慢、或落地页换成不重定向的地址），它就会成为基线，而重定向目标稳定后仍与基线不同 ⇒ 路径② 会命中。派工给定的是这一套判据（照此实现），此处如实标注该边界，供 PM 知悉；真机轮可顺带观察「落地页存活时长 vs. 轮询观测次数」。
2. **成功判据加严 ⇒ 极窄场景下的假失败**：若真实登录后的 cookie 名单里既没有 `_gc_usr_id_*` / `_gc_s_*`，轮询又恰好**没观测到**登录页 URL，则本轮判据会判「未登录成功」并最终落到 `login_state_missing`（文案不变）。真机成功样本（`docs/item23-live-upstream-report.md` §2.2）里这两个标志都存在 ⇒ 正常路径不受影响；但这属于「判据更严 ⇒ 假失败风险更高」的已知代价。
3. **`login_state_missing` 的文案仍写「缺 JSESSIONID」**：新判据下也可能是「有 `JSESSIONID` 但没有登录态标志 cookie」。文案是 PRD §3.7.3 逐字固定的，本轮**一字未改** ⇒ 提示语与真实原因可能不完全贴合；口径对齐留给 PM 那轮（改文案要走 PRD）。

**给 PM 的两条提醒**：

1. §3.3 的两条既有用例假数据调整（断言未动）需要你过目确认——这是判据语义变化的直接后果，不是凑数。
2. 本轮 `internal/cdp` 的失败文案、错误分类、失败体形态全部未动 ⇒ 对外契约零变更；**唯一对外可见的行为变化**是：① 不会再被 302 误判成「登录页走完了」；② 匿名会话不再被当成登录成功。

---

## 6. 预算回填

| 预算项 | 上限 | 实际 |
|---|---|---|
| 模型调用次数 | ≤40 | **≈36 次**（含写报告、提交、验收复跑、回报） |
| 工具调用次数 | ≤60 | **≈50 次**（含读代码/改代码/跑测试/提交/回报） |

改动文件清单（**显式路径 `git add`，未用 `git add -A`**）：

- `internal/cdp/cdp.go`
- `internal/cdp/cdp_test.go`
- `scripts/qunar-bella-sidecar/lib/browser.js`
- `docs/handoff-item23-login-flow-fix-report.md`（本文件）
