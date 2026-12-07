# 派工：修「真机登录轮」暴露的登录流两个缺陷 + sidecar 采集头缺 `await`

**工作树**：`/Users/liyang129/orca/workspaces/flight-mcp/sandperch`，分支 `feature/qunar-list-adapter`。
**父提交**：以你开工时 `git log --oneline -1` 为准（PM 已把本派工信与台账更新提交在前面）；**不要 rebase、不要回退**。
**改动范围**：只改 `internal/cdp/`（登录流判据）+ `scripts/qunar-bella-sidecar/lib/browser.js`（一处 `await`）+ 对应测试。
**一律不动**：PRD / 规格 / `SKILL.md` / 台账 `docs/progress-log.md` / `internal/price` / `internal/redact` / `internal/apperr` / `internal/qunarlist` / `internal/sidecar`。
⇒ 对外字段集、固定文案、`priceBasis` / `comparable` 一字不改；**PRD 版本号不动**。

---

## 缺陷 1（PM 裁定：改判据，不换落地页）

`internal/cdp/cdp.go` 的 `waitLogin` **路径②**：把「当前 qunar.com URL ≠ 首次观测到的 URL」当成「登录页走完了」。

**真机实测**：匿名打开 `https://flight.qunar.com/` 被去哪儿 **302 到 `https://www.qunar.com/`**（t+0.0s 是 flight，t+1.0s 已是 www）⇒ 第 2 次轮询命中「URL 不同」⇒ **2 秒内误判 `login_state_missing`**，owner 连操作窗口都没有。**这不是风控，也不是 owner 操作问题。**

**照此实现（不要另选方案）**：

1. **基线 URL 要「稳定后才记」**：只有同一个 URL **连续观测到 ≥2 次**（≈2s，poll 默认 1s）才记为基线 `initialURL`；第一次观测到的 URL 只是候选，不立刻当基线。
2. **路径② 只在「当前 URL 与基线不同 **且** 连续稳定 ≥2 次」时命中**（重定向是 1 秒瞬态；人工登录是十几秒 ⇒ 稳定判定能区分二者）。
3. **路径①（`sawLoginPage`）保持原样** —— 那是 item 22 第 1 期独立复核 P2-1 修过的行为，**不许回归**：轮询观测到过登录页 URL（`passport.qunar.com` / 含 `login` 的路径）且现在落在含 `qunar.com` 的业务页 ⇒ 仍直接判 `login_state_missing`。
4. 「一直停在登录页」不能被路径②误伤（`isLoginURL` 优先判定，保留）。
5. 超时无活动仍是 `login_abandoned`；四类失败的 `errorType` 与**逐字文案一字不改**（PRD §3.7.3）；失败体形态不变（带 `data`、只装 `coverage`）。

## 缺陷 2（PM 裁定：成功判据加严）

**真机实测**：`passport.qunar.com` **匿名访问就会带 `JSESSIONID`** ⇒ 只看 `JSESSIONID` 存在就判成功，有「拿到匿名会话」的假成功风险。

**成功判据改为**：`HasSessionCookie(cookies)`（含 `JSESSIONID`）**且**（`sawLoginPage == true` **或** 存在登录态标志 cookie：`_gc_usr_id_*` 或 `_gc_s_*` 前缀任一）⇒ 才算成功。

依据：真机登录成功的凭证里 cookie 名单含 `JSESSIONID` **且**含 `_gc_usr_id_*` / `_gc_s_*`；匿名页面不产生这两个。

- 四类失败分支名、逐字文案、失败体形态一律不变。
- **PRD 一律不动**；请在报告里**引用** PRD 里描述成功判据的原文行号（只引用、不改），PM 另开一轮做口径对齐。

## 缺陷 3（sidecar 一处）

`scripts/qunar-bella-sidecar/lib/browser.js:63`：`captured = request.allHeaders();` **缺 `await`** —— playwright 的 `allHeaders()` 返回 Promise ⇒ `pickHeaders` 恒得 `{}` ⇒ 签名相关头（`pre` / `csht` / `wps` 与随机 token 头）永远采不到（真机实测落盘 `headers` 字段数 = 0，只有 `bella` 非空）。

修法：把 promise 存下来，等抓头窗口结束后再 `await`（并 `.catch(() => null)`）。**只改这一处逻辑，不改采集目标 / 不改 URL 构造**（采集目标是另一笔调查的结论，这轮不要动）。

---

## 测试要求（离线可跑，不触网）

先读 `internal/cdp` 现有测试与桩件写法，沿用同一套 fake session 手法补用例：

1. **瞬态重定向**（URL 变一次后稳定在别处）⇒ **不**判 `login_state_missing`，继续等人工登录；
2. 观测到登录页 URL 后回到业务页且无会话 ⇒ 判 `login_state_missing`（**路径① 不回归**）；
3. 只有 `JSESSIONID`、无登录态标志 cookie、且从未观测到登录页 ⇒ **不判成功**；
4. `JSESSIONID` + `_gc_usr_id_*` ⇒ 判成功；`JSESSIONID` + 曾观测到登录页 ⇒ 也判成功；
5. 无活动超时 ⇒ `login_abandoned`。

验收：

- `go build ./...` / `go vet ./...` / `gofmt -l .` **零输出**；
- `go test ./... -count=1` **0 FAIL**（顶层 PASS 数会因新增用例上升，**如实报，不要改旧断言去凑数**）；
- `cd scripts/qunar-bella-sidecar && npm run selftest` **11/11 仍 ok**（`node_modules` 不入库）。

## 硬边界

- **本轮不触网、不弹浏览器、不跑真实上游**（真机验证由 PM 另派，需要 owner 配合登录）。
- **绝不打印 cookie / Bella / `pre` 的明文或片段**；只允许 `sha256[:8]` 指纹与字段名 / cookie 名前缀。
- 提交用**显式路径 `git add`**，禁 `git add -A`；只提自己改的文件。
- **台账 `docs/progress-log.md` 不要碰**（PM 单独改，避免同一工作树两个写入者）。

## 报告

新文件 `docs/handoff-item23-login-flow-fix-report.md`（入库）：改了什么 / 为什么 / 测试结果 / **实际模型调用数与工具调用数**（预算 ≤40 模型调用 / ≤60 工具调用）/ 未做事项 / 你引用的 PRD 原文行号。
