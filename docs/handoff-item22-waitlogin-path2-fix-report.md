# item 22 修复报告：`internal/cdp` 登录等待「路径 ②」的 SPA 变址自毁误判

- 报告人：Orca worker `orca_session_id:74ac4727-495a-4882-9635-cfcd83e83d1f`
- 派工：`task_f84cd9b6b20d` / `ctx_1056f8efdc2b`
- 仓库：`/Users/liyang129/code/flight-mcp`，基线 HEAD `63917a4`（`main`）
- 缺陷来源：`docs/handoff-item23-live-verify-round6-report.md` §7 / §8（第 6 轮真机复现）
- 改动范围：**只改 `internal/cdp`**（`cdp.go` + 一个新测试文件）+ 本报告；`internal/credential` / `internal/mcpserver` / `internal/qunarlist` / `internal/price` / `internal/channel` **零改动**；台账 / PRD / 规格 / `SKILL.md` / 用例集 **零改动**

---

## 0. 一句话结论

`internal/cdp.waitLogin` 的**路径②** 现在要过**两道「证据门」**（①「换页了」——排除只差 query/fragment 的同文档变址；②「还在工具打开的那个站点上」——排除被 302 甩到别的站点后那个站点自己的 SPA 变址）⇒ 落地页 SPA 的自变址（参数级 / path 级）**不再**被当成「登录页走完了」⇒ owner 动手之前**不自毁关窗**；路径② 判失败前**再取一次 cookie 重判**（与路径① 同口径）⇒ 真登录完成仍**及时**判成功；对外字段集 / 四类失败文案 / `priceBasis` / `comparable` **一字未改**。

---

## 1. 缺陷：判定依据与根因

### 1.1 现象（第 6 轮真机，报告 §7 / §8）

- 复现条件：默认落地页 `https://flight.qunar.com/` ⇒ 302 到 `https://www.qunar.com/` ⇒ 那个首页 **SPA 约 10 s 后自己改一次 URL**。
- 命中发生在 **owner 动手之前** ⇒ 工具自毁（关浏览器、删临时 profile）⇒ 对外 **`login_state_missing`**（两轮实测 **11 s** / **41 s**）。
- 本轮 worker 用 `FLIGHT_MCP_CHROME_PATH` 指向 passport 页绕过 ⇒ **属临时规避**（报告 §8 自述「实测不充分」）。

### 1.2 判定依据（改前的代码）

`internal/cdp/cdp.go` 改前 `:583-586`：

```go
// 路径②：当前 URL 与基线不同 **且** 连续稳定 ≥ stableObservations 次。
if initialURL != "" && !sameURL(pageURL, initialURL) && runCount >= stableObservations {
    return nil, cdpErr(apperr.ErrLoginStateMissing, "登录页已离开但没拿到登录态标志")
}
```

三个条件同时成立即自毁：`initialURL` 已有基线、当前 URL ≠ 基线、当前 URL **连续稳定 2 次**（`stableObservations = 2`）。

### 1.3 根因

**路径② 把「URL 变了且不再变」当成「登录页走完了」的代理信号，而代理信号在「落地页是 SPA」时不成立。**

路径② 的**语义**（PRD §3.7.3 对 `login_state_missing` 的触发条件）是「**登录页走完了，但拿不到登录态**」；它之所以用 URL 当代理，是因为「用户跳走去 passport 登录、1 秒轮询没抓到中间那帧」时路径① 恒不成立（既有注释与 `TestRunLoginStateMissingWithoutLoginPageFrame` 都在守这条）。

但**落地页自己的 SPA 变址**同样满足「URL 变了 + 稳定 2 次」，而它发生在**登录之前** ⇒ 代理信号被**伪信号**污染 ⇒ 自毁。

### 1.4 为什么上一轮的「基线稳定后才记」挡不住

上一轮修的是**第一次**跳转（302）：基线要连续观测到 ≥2 次才记 ⇒ 302 只存活 1 s ⇒ 基线落在重定向后的稳定页上（`internal/cdp/cdp.go` 改前 `:511-516` 的注释）。

本轮这次变址**发生在基线之后**（SPA 约 10 s 后才改），基线早已落定 ⇒ 「稳定 2 次」照样命中 ⇒ 上一次的修法对本缺陷**无效**（真机两轮 11 s / 41 s 自毁就是证据）。

---

## 2. 修法：选了什么、为什么；否掉了什么

### 2.1 报告 §8 四条方向的逐条取舍

| # | 方向（报告 §8） | 取舍 | 理由 |
|---|---|---|---|
| 1 | **落地页可配置**（入参 / 环境变量指定落到 passport 页） | **否** | 改 `reauth_channel` 的对外入参 = 改对外契约（派工硬边界③）；且 PM 上一轮已拍板「**改判据、不换落地页**」（`docs/handoff-item23-login-flow-fix-report.md` §2）。本批不重复该决定。 |
| 2 | **路径② 排除 SPA/hash-only 变化**（只认 path 段变化，不认 hash/query-only 变化） | **采纳（实现为证据门①）** | 与真机证据吻合：SPA 是 `pushState`/`replaceState` 换地址 ⇒ **同一个文档**、只差 query/fragment；早前一轮的 wrapper 落地页正是**预置**了 SPA 自己会加的 `_firstScreen=1&_gogokid=12` 才能让 URL 逐字不变（`docs/item23-live-upstream-report.md` §2.2）⇒ 「只差 query/fragment」是 SPA 变址的可靠指纹。 |
| 3 | **成功判据收敛到标志家族**（URL 变化只作提示信号；「URL 变了但标志没齐」⇒ 继续等，而不是直接判 `login_state_missing`） | **采纳（但不动成功判据本身）** | 派工明写「**不要动 `loginSucceeded` 的判据**」⇒ 只把「URL 变化」降级成**提示信号**：路径② 不再因 URL 变化**直接**判失败。成功判据仍是 `internal/credential.HasQunarLoginState` 的 8 条标志（`internal/cdp/cdp.go:661`，**未动**）。 |
| 4 | **失败话术可分辨**（把「owner 未完成登录」与「登录后标志缺失」分开） | **否（且不需要）** | 四类失败文案是 PRD §3.7.3 的**逐字权威**（派工硬边界③）⇒ 动文案 = 改契约。**本修法在不改任何文案的前提下达到了同样的区分效果**：owner 什么都没做 ⇒ 走 `login_abandoned`（「去哪儿登录没有完成」）；owner 登了但没标志 ⇒ 走 `login_state_missing`（「看起来成功了，但没拿到登录态」）。 |

### 2.2 实际实现的修法

**路径② 要过两道「证据门」**（改后 `internal/cdp/cdp.go:610-618`）：

```go
// 路径② 是「登录页走完了」的**代理信号** ⇒ 判失败之前要有**证据**
if samePage(pageURL, initialURL) || !onLandingSite(pageURL, landingHost) {
    initialURL = pageURL          // 不是证据 ⇒ 挪基线，继续等 owner
} else {
    // 再取一次 cookie 并重判（与路径① 同口径）：标志 cookie 可能比这一帧的
    // 页面跳转晚一步落进 cookie 列表 ⇒ 只看循环开头那份快照会把「刚登成」
    // 误判成「没拿到登录态」。
    if fresh, ferr := sess.cookies(ctx); ferr == nil && loginSucceeded(fresh) {
        return fresh, nil
    }
    return nil, cdpErr(apperr.ErrLoginStateMissing, "登录页已离开但没拿到登录态标志")
}
```

| 门 | 判据 | 挡住的误判 | 实现 |
|---|---|---|---|
| ① **换页了** | 新旧 URL 的 scheme/host/**path** 全同（只差 query / fragment）⇒ 是**同一个文档** | 落地页 SPA 的**参数级**自变址（真机已证：SPA 自己加 `_firstScreen` / `_gogokid` 之类参数） | `samePage`（`cdp.go:681`）+ `pagePath`（`cdp.go:696`） |
| ② **还在工具打开的那个站点上** | 当前页 host ≠ **落地页 URL**（`opts.LoginURL`）的 host | 浏览器被 302 甩到别的站点后，**那个站点自己的 SPA** 变址（path 级也挡） | `onLandingSite`（`cdp.go:706`）+ `hostOf`（`cdp.go:714`） |

**为什么门② 需要**：只做门① 的话，SPA 若把 **path 段**也改了（`www.qunar.com/` → `www.qunar.com/home`），路径② 照样命中 ⇒ 缺陷复现。门② 用「工具请求的落地页 host」当锚（**不是**「首次观测到的 URL」——1 秒轮询下首次观测**可能已经是 302 之后的页面**，用它当锚等于没锚），把「302 目标站点上的任何变址」都判为「那个站点自己的行为」。

**任一门不成立 ⇒ 不判失败，挪基线继续等**：基线挪到当前 URL，保证**后面真正的换页仍能命中路径②**（不把路径② 废掉）。

**为什么「挪基线」而不是「忽略这次变化」**：忽略的话，旧基线会一直挂着，下一次真实换页仍要靠它比对；挪基线后比对基准始终是「最近一次稳定地址」，语义更准。

**落地页 URL 未知时**（`opts.LoginURL` 空 / 解析不了 ⇒ `landingHost == ""`）：门② 不生效（`onLandingSite` 一律当真）⇒ 保持旧行为，不引入新风险。

### 2.3 未动的部分（逐条）

- **路径①**（`sawLoginPage` ⇒ 落在业务页 ⇒ `login_state_missing`）：**一字未动**。它在真机里由「观测到过 passport 页」触发，与本次 SPA 变址缺陷无关；且它有 3 条既有用例守着不许回归。
- **成功判据** `loginSucceeded`（`cdp.go:661`）：**一字未动**（仍是 `internal/credential.HasQunarLoginState(cookies, listPageHost)`）。
- **`internal/credential`**：零改动（域判定与 8 条标志的唯一 owner，已验收）。

---

## 3. 改动清单（逐文件）

| 文件 | 性质 | 改动 |
|---|---|---|
| `internal/cdp/cdp.go` | 改 | +87 / -1 行：① `waitLogin` 函数头注释补「路径② 两道证据门」的说明；② 新增 `landingHost := hostOf(opts.LoginURL)`（`:562`）；③ 路径② 判据改为两道门 + 挪基线（`:610-625`）；④ 路径② 判失败前**再取一次 cookie 重判**（与路径① 同口径，`:617-623`）；⑤ 新增 4 个小工具函数 `samePage`（`:688`）/ `pagePath`（`:703`）/ `onLandingSite`（`:713`）/ `hostOf`（`:721`） |
| `internal/cdp/waitlogin_spa_test.go` | 新增 | 6 条用例（§4） |
| `docs/handoff-item22-waitlogin-path2-fix-report.md` | 新增 | 本报告 |

`git diff --stat`：`internal/cdp/cdp.go | 88 +++---`（1 file changed, 87 insertions(+), 1 deletion(-))；另有 1 个未跟踪新文件 `internal/cdp/waitlogin_spa_test.go`（263 行）。

### 3.1 关于「路径② 判失败前再取一次 cookie 重判」

路径①（观测到过登录页 → 落到业务页）在 item 22 第 1 期复核 P2-1 时**已经有**这道「再取一次 cookie 重判」（标志 cookie 可能比页面跳转晚一步进 cookie 列表），路径② 一直没有。

本次**路径② 的命中条件变严了**（多了两道证据门 ⇒ 落地页站点内的真实换页会更常走到路径②）⇒ 若不给它同样的重判，就等于新造了一个「刚登成被判失败」的窗口 ⇒ **与派工要求②「真登录完成后仍要及时判成功」直接相关** ⇒ 补上（**复用**路径① 的既有写法，不是新机制）。用 ⑥ 号用例钉住（§4.2 有红-绿证明）。

---

## 4. 测试

### 4.1 新增用例（`internal/cdp/waitlogin_spa_test.go`）

| # | 用例 | 钉住什么 | 期望 |
|---|---|---|---|
| ① | `TestRunSPAURLChurnOnRedirectTargetDoesNotSelfDestruct` | **本次缺陷原样复现**：落地页 302 到 `www.qunar.com/`，那个首页 SPA **自己加参数**改 URL，且改完**连续稳定 2 次**（旧路径② 的命中条件） | **不得**判 `login_state_missing`；owner 什么都没做 ⇒ 等满无活动超时后如实 `login_abandoned`（`errorType` 同查） |
| ② | `TestRunSPAURLPathChurnOnRedirectTargetDoesNotSelfDestruct` | 同一缺陷的 **path 级**形态（`www.qunar.com/` → `www.qunar.com/home`）⇒ 单独钉住**门②** | 同上 |
| ③ | `TestRunSPAURLChurnOnLandingHostDoesNotSelfDestruct` | 落地页**自身**（不重定向）的 SPA **参数级**变址 ⇒ host 与落地页一致 ⇒ 挡不住它的只有**门①** | 同上 |
| ④ | `TestRunRealLoginAfterSPAURLChurnStillSucceeds` | **正向用例（放宽不得过头）**：照样 302、照样 SPA 变址（且稳定 2 次）⇒ 之后 owner **真登成**（8 条标志齐备） | **仍判成功**（返回的 cookie 含齐备标志）**且及时**（超时阈值 5 s，实际 ≪2 s ⇒ 不是「等满超时」） |
| ⑤ | `TestRunPathChangeOnLandingSiteStillStateMissing` | **反向锁**：放宽不得把路径② 整个废掉 —— 落地页**站点内换页**（path 变、host 不变）仍判 `login_state_missing` | `login_state_missing`（`errorType` 同查） |
| ⑥ | `TestRunLoginSuccessLandedOneTickLate` | **标志晚一步落进 cookie 列表**：登录成功后浏览器换页，标志 cookie 比这一帧的跳转**晚一步**进列表 ⇒ 只看循环开头那份快照会把「刚登成」误判成失败 | 路径② 命中前**再取一次 cookie 重判**（与路径① 同口径）⇒ 仍判成功 |

①②③ 额外断言「等满无活动超时」（`elapsed ≥ timeout - 100ms`）⇒ 不只是 errorType 对，**还必须真的没有提前收摊**。

### 4.2 红-绿证明（改前红 / 改后绿）

新文件落地、**生产代码未动**时跑：

```
=== RUN   TestRunSPAURLChurnOnRedirectTargetDoesNotSelfDestruct
    waitlogin_spa_test.go:117: 落地页 SPA 变址不得判 login_state_missing（自毁），实际 = op=cdp.login class=login_required 登录页已离开但没拿到登录态标志
--- FAIL: TestRunSPAURLChurnOnRedirectTargetDoesNotSelfDestruct (0.09s)
=== RUN   TestRunSPAURLPathChurnOnRedirectTargetDoesNotSelfDestruct
    waitlogin_spa_test.go:140: 落地页 SPA 变址不得判 login_state_missing（自毁），实际 = op=cdp.login class=login_required 登录页已离开但没拿到登录态标志
--- FAIL: TestRunSPAURLPathChurnOnRedirectTargetDoesNotSelfDestruct (0.09s)
=== RUN   TestRunSPAURLChurnOnLandingHostDoesNotSelfDestruct
    waitlogin_spa_test.go:161: 落地页 SPA 变址不得判 login_state_missing（自毁），实际 = op=cdp.login class=login_required 登录页已离开但没拿到登录态标志
--- FAIL: TestRunSPAURLChurnOnLandingHostDoesNotSelfDestruct (0.07s)
=== RUN   TestRunRealLoginAfterSPAURLChurnStillSucceeds
    waitlogin_spa_test.go:193: 真登录完成后应当判成功：op=cdp.login class=login_required 登录页已离开但没拿到登录态标志
--- FAIL: TestRunRealLoginAfterSPAURLChurnStillSucceeds (0.09s)
=== RUN   TestRunPathChangeOnLandingSiteStillStateMissing
--- PASS: TestRunPathChangeOnLandingSiteStillStateMissing (0.07s)
FAIL	flight-mcp/internal/cdp	0.836s
```

⇒ 4 条新用例在旧判定下**确实红**，且红的症状与真机**逐字同形**（`登录页已离开但没拿到登录态标志` = 对外 `login_state_missing`）；第 5 条（反向锁）红改前就绿 ⇒ 既有语义未被破坏。实现落地后 **27/27 全绿**。

**⑥ 号用例（路径② 的「再取一次 cookie 重判」）的红-绿证明**：临时把那段重判从 `cdp.go` 里摘掉再跑：

```
=== RUN   TestRunLoginSuccessLandedOneTickLate
    waitlogin_spa_test.go:233: 标志晚一步落进 cookie 列表时**不得**判失败：op=cdp.login class=login_required 登录页已离开但没拿到登录态标志
--- FAIL: TestRunLoginSuccessLandedOneTickLate (0.07s)
FAIL	flight-mcp/internal/cdp	0.488s
```

恢复后：`ok flight-mcp/internal/cdp 0.280s` ⇒ 该用例确实在守这道重判。

实现落地后 `internal/cdp` **28/28 全绿**（22 条既有 + 6 条新增）。

### 4.3 既有断言未删改

`internal/cdp` 既有 **22 条顶层用例**（`cdp_test.go` 15 条 + `domain_session_test.go` 7 条）**逐条保留、断言逐字未动**，改后全绿：

`TestRunSuccess` / `TestRunLoginStateMissing` / `TestRunLoginAbandoned` / `TestRunLoginStateMissingWithoutLoginPageFrame` / `TestRunLoginAbandonedWhenPageNeverLeft` / `TestRunTransientRedirectNotStateMissing` / `TestRunLoginStateMissingAfterSawLoginPage` / `TestRunAnonymousSessionIsNotSuccess` / `TestRunSuccessWithRealLoginState` / `TestRunSawLoginPageWithAnonymousSessionIsNotSuccess` / `TestRunLoginAbandonedOnNoActivity` / `TestMakeProfileDirRejectsRepoInternalPath` / `TestProfileDirFromEnvInsideRepoIsRejected` / `TestRunBrowserUnavailableWhenLaunchFails` / `TestPickPortSkipsBusyPorts` / `TestLoginSucceededRequiresRealLoginState`（含 6 条子用例）/ `TestLoginSucceededUsesCredentialDomainScope` / `TestRunAnonymousPassportSessionIsNotSuccess` / `TestRunOuterDomainSessionIsNotSuccess` / `TestRunReturnsFreshSnapshotAfterCriteriaMet` / `TestRunSessionMustSettleBeforeTimeout`。

**既有测试文件 `cdp_test.go` / `domain_session_test.go` 零改动**（`git diff --stat` 只有 `cdp.go`；两个测试文件既没改也没新增行）⇒ 假 CDP 服务、cookie 时间线、既有用例写法全部原样。

---

## 5. 验收（原始输出摘要）

全部**离线**：不触网、不发上游请求、不弹浏览器窗口、不做真机登录（GUI 弹窗在 worker 环境不生效）；驱动 `waitLogin` 的一律是仓库既有的**假 CDP 服务**（`startFakeCDPSeq`）。

| 命令 | 结果 |
|---|---|
| `gofmt -l .` | **零输出**（改前首轮曾列出 `internal/cdp/waitlogin_spa_test.go`，已 `gofmt -w` 修正，复跑零输出） |
| `go build ./...` | **零输出**（exit 0） |
| `go vet ./...` | **零输出**（exit 0） |
| `go test ./... -count=1` | **0 FAIL**；19 个包（`cmd/flightmcp` 无测试文件）；**顶层 428**（基线 422 **+6**，即本批新增 6 条）、**子用例 206**（与基线**持平**，新增用例不含子用例）；末行 `PASS` |
| `scripts/verify-fixtures.sh` | `汇总：通过 28 项 / 跳过 0 项 / 失败 0 项`、`结果：全部通过`（含 3 个 golden 的 sha256 逐字节一致） |
| `git status --porcelain` | 收尾只列本次两个文件（`M internal/cdp/cdp.go` / `?? internal/cdp/waitlogin_spa_test.go`）+ 本报告；**无其它脏路径** |

基线（改前）对照：`go test ./... -count=1` ⇒ 19 包全 `ok`、0 FAIL。

---

## 6. 「对外契约未变」的自证

**依据一：本次 diff 只碰 `internal/cdp`。** `git status --porcelain` 收尾只有 `internal/cdp/cdp.go`、`internal/cdp/waitlogin_spa_test.go`、`docs/handoff-item22-waitlogin-path2-fix-report.md` ⇒ 对外契约的 owner **一个字节都没被改**。

**依据二：四类失败文案逐字未改。** 文案常量在 `internal/mcpserver/reauth.go:32-47`：

| errorType | 常量 | 行号 | 本次是否改动 |
|---|---|---|---|
| `browser_unavailable` | `msgBrowserUnavailable` | `internal/mcpserver/reauth.go:34` | **未改**（文件不在 diff 内） |
| `login_abandoned` | `msgLoginAbandoned` | `internal/mcpserver/reauth.go:36` | **未改** |
| `login_state_missing` | `msgLoginStateMissing` | `internal/mcpserver/reauth.go:43` | **未改** |
| `credential_store_unwritable` | `msgCredentialStoreUnwritable` | `internal/mcpserver/reauth.go:45` | **未改** |

（对外 `errorType` 字符串本身在 `internal/mcpserver/reauth.go:153-159` 的 switch 里映射到上面四条，同样未改。）

**依据三：`priceBasis` / `comparable` 未改。** 口径 owner 在 `internal/price`：`ComparableFormula`（`internal/price/basis.go:120`）、`EvaluateComparable`（`:126`）、`BasisComparable`（`:136`）、`PriceBasis` 取值（`tax_excluded` / `tax_included` / `tax_unknown`）⇒ **该包不在 diff 内**；`internal/channel` / `internal/qunarlist` 亦**不在 diff 内**。

**依据四：对外字段集未改。** 响应包络与字段集由 `internal/mcpserver` 组装，本次**未触碰**；本包（`internal/cdp`）只产出 `[]credential.CookiePair` 与 `apperr` 分类错误，**对外错误分类仍由 `apperr.KindCode` 决定**（`internal/cdp/cdp.go` 里四类哨兵 `ErrBrowserUnavailable` / `ErrLoginAbandoned` / `ErrLoginStateMissing` / `ErrCredentialStoreUnwritable` 的用法未变）。

**依据五：成功判据未改。** `loginSucceeded`（`internal/cdp/cdp.go:661-663`）仍是 `credential.HasQunarLoginState(cookies, listPageHost)`；`internal/credential/loginstate.go`（8 条标志家族 + `HasQunarLoginState`）与 `internal/credential/domain.go`（`DomainCoversHost`）**零改动**。

**依据六：`cdp.go` 的 diff 逐 hunk 核对**（`git diff internal/cdp/cdp.go`）：改动只有四处 —— ① `waitLogin` **函数头注释**（补证据门说明）；② 路径② 的判据块（两道门 + 挪基线 + 判失败前再取一次 cookie 重判，`:610-625`）；③ 4 个**新增**小工具函数（`:688-726`）。`loginSucceeded`、`isLoginURL`、`sameURL`、`Options`、`Runner.Run`、浏览器拉起 / profile / 端口逻辑**均未出现在 diff 里**。

---

## 7. 行为变化、已知限制与待 PM 过目

### 7.1 行为变化（**文案未改**，但 errorType 归属变了，须 PM 过目）

| 场景 | 改前 | 改后 | 依据 |
|---|---|---|---|
| owner **什么都没做**、落地页 SPA 自己变址 | `login_state_missing`（「看起来成功了，但没拿到登录态」——**不实**） | **`login_abandoned`**（「登录没有完成」——**如实**） | PRD §3.7.3：`login_state_missing` 的触发条件是「**登录页走完了**」；owner 没动手 ⇒ 登录页**没走完** ⇒ 属 `login_abandoned`（「放弃或超时（默认 5 分钟无活动即判定放弃）」） |
| owner **登了但标志没齐** | `login_state_missing` | `login_state_missing`（**不变**；路径② 命中前会**再取一次 cookie 重判**，标志晚一步落进列表时判成功） | 路径① / 路径②（有证据时）照旧 |
| owner **登成了** | 成功 | 成功（**不变，且更及时**） | 成功判据（8 条标志）在每轮轮询**开头**检查，与 URL 逻辑无关 |

⇒ **未改任何 PRD / 规格的措辞**；相反，本次实现让代码**更贴** PRD §3.7.3 已写的触发条件（「登录页走完了」才报 `login_state_missing`）。

### 7.2 已知限制（**未修**，显式列出）

1. **同 host 的 path 级 SPA 变址仍会命中路径②**：若落地页**不重定向**、且它自己的 SPA 改的是 **path 段**（而不只是 query），门① 挡不住、门② 也挡不住（host 相同）⇒ 仍会判 `login_state_missing`。**这是与既有用例语义的硬冲突**：`TestRunLoginStateMissingWithoutLoginPageFrame` 钉住的正是「同 host 换 path ⇒ `login_state_missing`」⇒ 两者不可兼得，本批选了**保住既有用例**（派工：既有断言一条不得删改）。真机默认落地页会 302 到 `www.qunar.com` ⇒ 落在这个限制**之外**（门② 生效）。
2. **路径① 未动**：报告 §8 提到「临时规避（指向 passport 页）实测仍 41 s 自毁」。若那次自毁由**路径①** 触发（观测到过 passport 页、随后落到业务页），本次**未修**（路径① 有 3 条既有用例守着，且与本次派工界定的「路径② 的自毁条件」不同）。⇒ **留给 PM 裁定是否另开一批**。⇒ **归属判定见 §10**（PM 已派工项：路径① 一字未动 ⇒ 归 worker 判定）。
3. **真机未复跑**：worker 环境里 GUI 弹窗不生效 ⇒ 本次全部离线验证；真机「owner 有操作窗口」的端到端复验需 PM 拉窗口。
4. `landingHost` 用的是 `opts.LoginURL`（工具**请求**的落地页），不是首次观测到的 URL —— 1 秒轮询下首次观测**可能已是 302 之后的页面**，用它当锚等于没锚。

### 7.3 未改动的文档面

`docs/progress-log.md`（台账，PM 归口）、`docs/handoff-item23-live-verify-round6-report.md`、`docs/l4-golden-report-v1.12-d19-fix.md`、PRD、规格、`SKILL.md`、用例集（仓库外 `/Users/liyang129/.orca/bots/bot-6/flight-mcp-test-cases.md`）⇒ **全部零改动**。

---

## 8. 真实数据边界

- 本次全程**离线**：不触网、不发任何上游请求、不弹浏览器窗口、不做真机登录。
- 测试桩件里的 cookie **值全是假值**（`FAKE-*` 前缀），域为 `.qunar.com` / `passport.qunar.com` 等**构造值**；**无任何真实凭证 / cookie / 响应体入库**。
- 报告里出现的 URL（`flight.qunar.com` / `www.qunar.com` / `passport.qunar.com` / `m.flight.qunar.com`）是**页面地址**，不含任何凭证。

---

## 9. 用量自述

- 模型调用数：约 **14** 轮（估）。
- 工具调用数：约 **42** 次（估；含读代码 / grep / 写文件 / 跑测试 / 验收命令 / 红-绿对照）。
- 派工预算（≤60 模型 / ≤90 工具）⇒ **未超**。

---

## 10. 追加：第 6 轮两次自毁（11 s / 41 s）的**路径① / 路径② 归属判定**

> 追加说明：本节是 PM 裁定第 3 点的回信（`task_d8cb580cc791` / `ctx_a8a6a20a2de9`）——「路径① 一字未动 ⇒ 归你判定：第 6 轮那两次自毁（11 秒 / 41 秒）分别命中路径① 还是路径②，请给证据（判据 + URL 序列），并说明新两道门为何仍放行」。
> 本节**只做判定与说明，不改任何代码**（代码改动见上文 §3，提交 `6fc9995`）。

### 10.1 判据（四个可在仓库里复核的代码事实）

| 编号 | 事实 | 出处 |
|---|---|---|
| **A** | 全仓 `login_state_missing` **只有两个产出点**：`cdp.go:606`（**路径①**：`sawLoginPage` 后落到业务页）与 `cdp.go:624`（**路径②**：URL ≠ 基线且连续稳定 ≥ 2 次）。没有第三个包产出这个错误（`internal/apperr` 只有哨兵与分类）。⇒ 那两次自毁**必**是这两者之一，别无第三种可能 | `grep -rn "ErrLoginStateMissing" internal/cdp/*.go`（排除 `_test`）|
| **B** | **路径① 与 路径② 在同一次运行里互斥**：业务页分支里 `if sawLoginPage { return … }`（路径①）**排在**路径② 分支**之前**；而 URL 落在登录页时 switch 直接走 `isLoginURL` 分支、两个路径都不判 ⇒ ①一旦观测到过登录页，路径② **结构上不可达**；②全程没观测到登录页 ⇒ `sawLoginPage` 恒假 ⇒ 路径① **不可达** | `internal/cdp/cdp.go:590-626`（switch 在 `:590`，`isLoginURL` 分支 `:591`，业务页分支 `:593`）|
| **C** | `isLoginURL(u)` = URL 含 `passport.qunar.com` **或**含 `login`（大小写不敏感）⇒ 要把某一帧认成「登录页」，URL 里必须出现这两者之一 | `internal/cdp/cdp.go:673-676` |
| **D** | **时序签名不同**：路径① **没有稳定性要求** ⇒ 观测到登录页之后的**第一帧**业务页就判失败；路径② 要求 `runCount >= stableObservations`（= 2）⇒ 变址之后要**再等一次轮询**（1 s）才判失败 | `internal/cdp/cdp.go:56`、`:599-607`、`:608-626` |

⇒ **归属判据因此收敛成一句话**：**那一次运行到底有没有观测到过「登录页 URL」**（有 ⇒ 只可能是路径①；没有 ⇒ 只可能是路径②）。

### 10.2 11 s 那次 ⇒ **路径②**（证据链闭合）

1. **场景**：第 6 轮报告 §8 那条 bullet 的主语是**默认落地页** `https://flight.qunar.com/`（302 到 `https://www.qunar.com/`），「实测两次：第一次 **11 s** 自毁（owner 完全没窗口）」就写在这条 bullet 里（`docs/handoff-item23-live-verify-round6-report.md:188-190`）。
2. **决定性证据 —— 默认落地页这条流程全程没有登录页帧**：同仓库 `docs/item23-live-upstream-report.md:52`（同一条默认落地页流程的上一轮实测）对**同一次两秒收摊**的记法是「**全程没有任何 passport / login 帧**（排除「登录页被观测到」那条路径①）」⇒ `sawLoginPage = false` ⇒ 按事实 B，**路径① 结构上不可达** ⇒ 11 s 那次**只能是路径②**。
3. **时序吻合**：报告记的 SPA 变址时刻是「约 10 s」，路径② 还要多等一次轮询凑「连续稳定 2 次」（+1 s）⇒ **≈ 11 s**，与实测秒数对上；路径① 若成立则会在「离开登录页那一帧」当场报（+0 s），且前提是先观测到登录页 —— 默认落地页没有 ⇒ 排除。
4. **旁证排除**：默认落地页上要被 `isLoginURL` 认成登录页，URL 必须含 `login`；真机实测该首页 SPA 自加的参数是 `_firstScreen` / `_gogokid`（不含 `login`），报告也未记录任何含 `login` 的 URL ⇒ 事实 C 亦排除路径①。

### 10.3 41 s 那次 ⇒ **取决于那一次实际打开的落地页**（报告把 41 s 同时挂在两处）

原文有**两处**「41 s」，两种读法都成立，我不替 PM 选：

- **读法 (A)（报告 line 190 的字面读法）**：41 s 那次**也是默认落地页**（同一 bullet 的「实测两次」= 两次默认落地页实测）。⇒ 与 11 s **同型 = 路径②**（只是那次 SPA 首帧改写被推迟到 ≈ 39 s：冷启动 + 资源慢时首页首次 pushState 会晚）⇒ **本批已修**。
- **读法 (B)（报告 line 192 的字面读法）**：41 s 那次是**passport 规避**那次（「临时规避…实测**仍然 41 s 自毁**」）。⇒ 落地页 `https://passport.qunar.com/passport/login.jsp` 从**第一帧**起 `isLoginURL` 为真 ⇒ `sawLoginPage = true` ⇒ 按事实 B **路径② 结构上不可达** ⇒ **只能是路径①**：passport 流程中页面跳去业务页（`www.qunar.com` 等），而此刻**一个登录态标志都还没有** ⇒ 路径① **第一帧**业务页就判 `login_state_missing`（事实 D）⇒ **本批未修**。

⇒ **两种读法下 11 s 那次都是路径②**；**41 s 那次的归属取决于「那一次的实际落地 URL」—— 而报告没有记下这一项，这是唯一的证据缺口**（要一锤定音，只需那一轮的真实落地 URL：`flight.qunar.com` ⇒ 路径②；`passport.qunar.com/passport/login.jsp` ⇒ 路径①）。

### 10.4 新两道门对那两次自毁的作用：**路径② 是挡住，路径① 是「管不到」**

先纠正提问口径：新门**不是「放行」了那两次自毁**，而是**结构上只对路径② 生效**：

- **对路径②**（11 s 那次，以及读法 (A) 下的 41 s）：**两道门把它挡住了**。
  - **门②**（仍在工具请求的那个站点上）生效：变址时页面在 `www.qunar.com`，而工具请求的落地页 host 是 `flight.qunar.com` ⇒ `onLandingSite` 为假 ⇒ 直接挡下（**参数级**、**path 级**两种形态都挡）。
  - **门①**（换没换页）额外挡住**参数级**变址（只差 query/fragment ⇒ 同一个文档）。
  - ⇒ 这两次路径② 的自毁**本批已修**：新增的 `TestRunSPAURLChurnOnRedirectTargetDoesNotSelfDestruct`（参数级）与 `TestRunSPAURLPathChurnOnRedirectTargetDoesNotSelfDestruct`（path 级）就是照这两个形态钉的。
  - **仍会放行的只剩一种**：落地页**不重定向**、且它自己的 SPA 改的是 **path 段**（同 host ⇒ 门① 不挡、门② 不挡）⇒ 即 §7.2-1 已登记的已知边界。
- **对路径①**（读法 (B) 下的 41 s）：**两道门结构上不适用** —— 它们写在**路径② 的分支里、且在 `sawLoginPage` 早退之后**（`cdp.go:599-607` 早退，`:608-626` 才是路径② 分支）⇒ 路径① 命中时**根本走不到门** ⇒ 路径① 仍然是「第一帧业务页就自毁」。这不是门「放行」，是门**管不到**。

⇒ 换个说法：新门修的是「**代理信号被污染**」（路径② 把「URL 变了且不动了」当成「登录页走完了」）；路径① 的自毁信号是「**观测到过登录页、之后落到业务页**」—— 在 passport 规避那次里，41 s 内发生的事并不难推断：passport 页面在自己流程里跳去了业务页，而此时 owner 还在操作、标志 cookie 一个都没有。**这里缺的是「owner 正在慢慢登录」的证据门，不是「URL 变址」的证据门。**

### 10.5 对下一批的三条硬提醒（下一批已另派，同一工作树）

1. **落地页改去 passport 后，`sawLoginPage` 从第一帧就为真 ⇒ 路径② 永久不可达** ⇒ 下一批那条流程里的**任何**自毁**都只能是路径①**；把证据门加在路径② 上等于加在一条走不到的分支上。**连带**：我这两道门在 passport 落地页下也变成惰性的（`landingHost` 变成 `passport.qunar.com`，而业务页 `www.qunar.com` 虽不同 host，但路径② 压根到不了）。⇒ **下一批的落点必须是路径①。**
2. **路径① 目前没有任何证据门**：只要观测到过登录页、之后**第一帧**业务页就判 `login_state_missing` —— 无稳定性要求、无「owner 可能还在点」的宽限（唯一兜底是判失败前**再取一次 cookie 重判**）。⇒ 下一批要加的「owner 正在慢慢登录期间不得自毁」必须落在路径① 上。可选判据（供下一批参考，本批**不实现**）：① 业务页也**连续稳定 N 次**才判失败；② 判失败前**再取一次 cookie 重判**（路径① 已有、路径② 本批补齐）；③ 「登录页确实走完」的证据应包含「**登录页被观测到之后，页面上出现过登录态标志**」—— 没有标志就说明 owner 还没登成，不该判 `login_state_missing`。
3. **passport 流程里可能有不含 `login` 的 URL**（短信校验 / 滑块 / 风控页常在别的 host 上，例如 `captcha.qunar.com`）⇒ `isLoginURL` 认不出 ⇒ 会落进「业务页」分支 ⇒ 在 owner 正输验证码时判自毁。⇒ 下一批必须把这类 URL 也算作「**还在登录流程中**」（判据只能由 `internal/cdp` 自己拥有；`internal/credential` 的域判定不动）。

### 10.6 一句话结论

- **11 s = 路径②**（默认落地页全程无登录页帧 ⇒ 路径① 不可达；10 s 变址 + 1 s 稳定 = 11 s）⇒ **本批已修**（两道门挡住）。
- **41 s = 路径② 或 路径①，取决于那一次的落地页**（报告把 41 s 同时挂在默认落地页与 passport 规避两处，未记落地 URL）⇒ 默认落地页 ⇒ 本批已修；passport 规避 ⇒ **路径①** ⇒ 本批**未修**且**结构上无法被本批的两道门覆盖**。
- ⇒ 无论哪种读法，**下一批的必做项都是给路径① 加证据门**：passport 落地页一旦落地，`sawLoginPage` 从第一帧为真 ⇒ 路径② 永久不可达。

