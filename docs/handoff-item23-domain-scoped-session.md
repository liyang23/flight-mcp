# 派工：会话判定按域走通（假成功根因修复）+ PRD 成功判据澄清（v1.11 → v1.12）

**工作树**：`/Users/liyang129/orca/workspaces/flight-mcp/sandperch`，分支 `feature/qunar-list-adapter`。
**父提交**：以你开工时 `git log --oneline -1` 为准（PM 已把本派工信与台账更新提交在前面）；**不要 rebase、不要回退**。
**本轮不触网、不登录、不起浏览器** —— 纯离线修复 + 文档。

---

## 背景（实测事实，**不要重新挖**）

真机验证第二轮（报告 `docs/item23-live-verify-round2-report.md`，提交 `8d16abb`）：

- `qunar_list` 仍 0 条，但失败形态前进：上游从 `signature_failed` 变成 **`code=8`** ⇒ 对外 `errorType=CredentialExpired` / class=credential_invalid ⇒ **sidecar 采集侧已生效**（D③ 注入后页面自己那条列表请求**确实带** `pre` / `csht` / `wps` / 6 位 hex token 头；D④ 空值 `csht` 没被真实 `allHeaders()` 丢掉）。
- **根因（报告 §6）**：凭证里 25 条 cookie **全部带非空域**；其中 **16 条在去哪儿域区**（`.qunar.com` / `m.flight.qunar.com` / `.log.flight.qunar.com`）里 **没有 `JSESSIONID`**；唯一的 `JSESSIONID` 与 `_gc_usr_id_*` / `_gc_s_*` 全在**外域**（`mpassport.huazhu.com` / `m.huazhu.com`）。
- ⇒ **上一轮那次「登录成功」是假成功**：登录成功判据（`internal/cdp` 的 `loginSucceeded` / `hasLoginStateCookie`）与 `internal/credential` 的 `HasSession()` **只看 cookie 名、不看域** ⇒ passport 域的 `JSESSIONID` 一出现就判定成功、提前返回 ⇒ 捕获（`internal/cdp/cdp.go:424-462`，`Storage.getCookies`，**已经带域**）**没等到** `user.qunar.com` 域的会话 cookie 落定 ⇒ 凭证里没有可用会话 cookie ⇒ 上游 `code=8`。
- 真机第二轮 E 项已确证：**默认落地页下不再 2 秒误判 `login_state_missing`**（撑满 303 秒后返回 `login_abandoned`）⇒ 登录流那两处修复（`649977c`）**有效**，**不要动它们的语义**。

## 要改的四处（按此实现）

### 1. 登录成功判据加域条件（`internal/cdp/cdp.go`）

- 「有会话 cookie」= 存在一条**域覆盖去哪儿域区**的 `JSESSIONID`：域须为 `.qunar.com` 或其子域（如 `user.qunar.com` / `flight.qunar.com` / `m.flight.qunar.com`）；`mpassport.huazhu.com` / `m.huazhu.com` / `.huazhu.com` **一律不算**。
- 「登录态标志 cookie」（`_gc_usr_id_*` / `_gc_s_*`）**同样必须同域**（现在外域的 `_gc_usr_id_cs0_d0_sec0_part0` 被误当标志）。
- 成功 = 「域合格的 `JSESSIONID`」**且**（曾观测到登录页 **或** 域合格的登录态标志 cookie）。
- `internal/credential` 的 `HasSession()` 同样按域判定，别只看名字。
- **域判定抽成一个可复用的小函数**，`internal/cdp` / `internal/credential` / `internal/qunarlist` **共用同一套口径**，不要各写一套；函数注释里写明**为什么必须按域**（外域 passport cookie 会造成假成功）。

### 2. 判据满足那一刻要拿到**新落定**的会话 cookie（`internal/cdp`）

- 确认判据满足时取的那次 cookie 快照**包含刚种下的会话 cookie**（现在每次轮询都重新 `Storage.getCookies` ⇒ 应当已满足）；**若不是**，改成「判据满足后**重新取一次** cookie 再返回」，不要用判据之前的旧快照。
- 判据在等待窗口内**一直不满足**（去哪儿域会话 cookie 没落定）⇒ **如实失败**，沿用既有失败类与逐字文案（`login_state_missing`），**不要新造文案、不要新造错误类**。
- **四类失败的 `errorType` 与文案以 PRD §3.7.3 为准，一字不改。**

### 3. `internal/qunarlist` 的「空域兜底」取消（`internal/qunarlist/cookies.go`）

- 现在「Domain 为空 ⇒ 按列表页 URL 兜底作用域」⇒ 这是**跨域 cookie 冒充去哪儿域会话**的入口 ⇒ 改为：**域为空 ⇒ 不注入**（注释写明理由）。
- 域覆盖判据不变（`scopedSignCookies` 要求域覆盖 `m.flight.qunar.com`）。
- 注入集合为空 ⇒ 仍是 `ErrNoCredential`（class=auth_required）如实失败 ✔（已实现，别改文案）。

### 4. PRD 成功判据澄清（**v1.11 → v1.12**）+ 三处指针同步

- PRD `docs/spec/prd-flight-mcp.md` §3.7.2 第 6 步（**按文字定位**，当前约 :508-509 的「缺 / 取到 `JSESSIONID`」二分）改写成明确口径：**会话 cookie 必须域覆盖去哪儿域区**；成功判据 = 域合格的 `JSESSIONID` 且（曾观测到登录页 或 域合格的登录态标志 cookie）；补一句「外域 passport cookie 不算会话」。
- **版本号 v1.11 → v1.12**（口径变更 ⇒ +1），文档日期行同步。
- **四类失败的逐字文案一字不动**；对外字段集、`priceBasis` / `comparable` 不动。
- 同步指针（三处，**只改版本指针**）：`docs/spec/skill-flight-price-planner.md` 的「与 PRD 的分工」里 PRD 版本指针（**规格版本不动** ⇒ L4 golden 基准仍 = 规格 v1.9，**不重跑**）、`skills/flight-price-planner/SKILL.md` §0 指针表、`docs/step1-symbol-inventory.md` §6.2 指针表（PRD 指针行 + 变更记录追加一行）。
- **用例集在仓库外**（测试侧维护，当前 v4.28）⇒ **你不要改**；在报告里写清「用例集指针需由测试侧从 v4.28 同步到 v4.29（PRD 指针 v1.12）」，PM 负责 handoff。

## 测试要求（离线可跑）

- `gofmt -l .` / `go build ./...` / `go vet ./...` **零输出**；`go test ./... -count=1` **0 FAIL**。
- 新增离线用例：① 外域 `JSESSIONID`（`mpassport.huazhu.com`）**不算**会话；② 外域 `_gc_usr_id_*` **不算**登录态标志；③ 域合格（`user.qunar.com` / `.qunar.com`）**算**；④ 域判定三处共用同一函数（`internal/credential` / `internal/cdp` / `internal/qunarlist` 各一条）；⑤ `scopedSignCookies` 遇空域 cookie **不注入**；⑥ `internal/cdp` 的「判据满足后取到新快照」用例（桩件驱动，不真浏览器）。
- 既有断言**不许删改**（只允许新增）；桩件里**不得含明文**。

## 硬边界

- **本轮不触网、不登录、不起浏览器、不跑真实上游**（真机复验由 PM 另派一轮）。
- 不打印 cookie / `Bella` / `pre` 的明文或片段。
- 提交用**显式路径 `git add`**（禁 `git add -A`）；只提自己改的文件。
- **台账 `docs/progress-log.md` 不要碰**（PM 单独改）；不新建分支、不合并、不碰 `main`。

## 报告

新文件 `docs/handoff-item23-domain-scoped-session-report.md`（入库）：改了什么 / 为什么 / 测试结果 / **实际模型调用数与工具调用数**（预算 ≤60 模型调用 / ≤90 工具调用）/ 未做事项 / **逐字文案未改的证据**（列出核对过的四处文案与位置）。
