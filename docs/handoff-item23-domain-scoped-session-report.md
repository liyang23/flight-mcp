# 交接报告：会话判定按域走通（假成功根因修复）+ PRD 成功判据澄清（v1.11 → v1.12）

> 权威任务书 = `docs/handoff-item23-domain-scoped-session.md`（PM 已提交在前面）。
> 依据 = 真机验证第二轮报告 `docs/item23-live-verify-round2-report.md`（`8d16abb`）§1.3 / §6.1。
> 本轮**零触网、零登录、零真浏览器、零上游请求**；桩件里的 cookie 值**全是假值**，不含任何明文凭证。

---

## 0. 结论速览

| 派工条目 | 状态 | 一句话结论 |
|---|---|---|
| 1. 登录成功判据加域条件（`internal/cdp` + `internal/credential`） | ✅ 已落地 | 会话 cookie 与登录态标志 cookie **一律按域**判定；域判定抽成 **一个**可复用函数，三处共用 |
| 2. 判据满足后取**新落定**的快照（`internal/cdp`） | ✅ 已落地 | 判据满足 ⇒ **重新取一次** cookie 再返回；取不到/判据不再成立则退回满足判据的那份（两份都含域合格的会话 cookie） |
| 3. `internal/qunarlist` 空域兜底取消 | ✅ 已落地 | **域为空 ⇒ 不注入**；域覆盖判据不变（仍要求覆盖 `m.flight.qunar.com`） |
| 4. PRD v1.12 + 三处指针同步 | ✅ 已落地 | PRD §3.7.2 第 6 步改写；v1.11 → v1.12；指针三处同步；**规格版本不动**（仍 v1.9） |
| 硬边界 | ✅ 全守 | 未触网 / 未登录 / 未起浏览器 / 未碰 `docs/progress-log.md` / 未新建分支 / 未碰 `main` / 提交用显式路径 `git add` |

**测试结果**：`gofmt -l .` 零输出、`go build ./...` 零输出、`go vet ./...` 零输出、`go test ./... -count=1` **0 FAIL**（顶层 387 PASS / 含子用例 563 PASS / 15 个有测试的包全绿）。

---

## 1. 改了什么、为什么

### 1.1 域判定抽成一个可复用函数（`internal/credential/domain.go`，新增）

**为什么必须按域**（函数注释里已写死）：真机第二轮实测，凭证里 25 条 cookie 全部带非空域，其中唯一的 `JSESSIONID` 与 `_gc_usr_id_*` / `_gc_s_*` **全在外域**（`mpassport.huazhu.com` / `m.huazhu.com`）⇒ **只看 cookie 名**会把外域 passport cookie 当成去哪儿会话 ⇒ 上一轮那次「登录成功」是**假成功**（报告 §1.3 证据二 / §6.1）。

| 导出符号 | 语义 | 方向 |
|---|---|---|
| `QunarRootDomain`（`"qunar.com"`） | 去哪儿域区的根域 | — |
| `DomainInScope(domain, scope)` | cookie 的域是否落在域区内（scope **本身或其子域**） | `user.qunar.com` ∈ `qunar.com` 域区 ✓；`mpassport.huazhu.com` ✗；**空域 ✗** |
| `DomainCoversHost(domain, host)` | cookie 的域是否**覆盖** host（host 本身或其**父域**） | `.qunar.com` 覆盖 `m.flight.qunar.com` ✓；`.log.flight.qunar.com` ✗ |

**为什么放在 `internal/credential`**：它是 `CookiePair.Domain` 的 owner，也是 `internal/cdp`（登录判据）与 `internal/qunarlist`（注入集合）**双方都已在依赖**的包 ⇒ 域口径只有一份，三处不各写一套。

### 1.2 登录成功判据加域条件

| 位置 | 改前 | 改后 |
|---|---|---|
| `internal/credential/credential.go` `HasSessionCookie()` | 只按 cookie **名**匹配 `JSESSIONID` | 名字 **且** 域落在去哪儿域区（`DomainInScope`） |
| `internal/credential/types.go` `(*Credential).HasSession()` | 自己遍历、只按名 | 委托 `HasSessionCookie` ⇒ **同一口径** |
| `internal/cdp/cdp.go` `loginSucceeded()` | `HasSessionCookie`（名）且（观测到登录页 或 有登录态标志） | `HasSessionCookie`（**域合格**）且（观测到登录页 或 **域合格**的登录态标志） |
| `internal/cdp/cdp.go` `hasLoginStateCookie()` | 只按名字前缀 `_gc_usr_id_*` / `_gc_s_*` | 前缀 **且** 域落在去哪儿域区 |

⇒ **成功 = 域合格的 `JSESSIONID`** 且（曾观测到登录页 **或** 域合格的登录态标志 cookie）。
⇒ **失败沿用既有类与逐字文案**：判据在等待窗口内一直不满足 ⇒ 仍是 `login_state_missing`（`apperr.ErrLoginStateMissing`，文案「登录页已离开但没拿到 JSESSIONID」**一字未动**）；超时仍是 `login_abandoned`。**没有新造文案、没有新造错误类。**

### 1.3 判据满足后取新快照（`internal/cdp/cdp.go` `waitLogin`）

改前：判据满足 ⇒ 直接返回**当次轮询**取到的快照。
改后：判据满足 ⇒ **重新取一次** cookie；重新取的那份**仍满足判据**就返回它（它含刚种下的会话 cookie），否则退回满足判据的那份（它必然含域合格的会话 cookie）。

⇒ **两条路都不会返回一个「没有会话 cookie」的快照**；改后返回的快照**一定**是判据满足之后的那一份。

### 1.4 空域兜底取消（`internal/qunarlist/cookies.go`）

改前：`Domain` 为空 ⇒ 按列表页 URL 兜底作用域（**跨域 cookie 冒充去哪儿域会话**的入口）。
改后：**域为空 ⇒ 不注入**（注释写明理由）；域非空 ⇒ 仍要求覆盖 `m.flight.qunar.com`（判据不变）。
⇒ 注入集合为空 ⇒ 仍是 `apperr.ErrNoCredential` / class=`auth_required` **如实失败**（既有实现，**文案未改**）。
⇒ `internal/qunarlist` 本地的 `domainCoversHost()` 已删，改调 `credential.DomainCoversHost` ⇒ 与另两处**共用同一套**。

### 1.5 PRD v1.12 + 三处指针

| 文件 | 改动 |
|---|---|
| `docs/spec/prd-flight-mcp.md` | 版本号 **v1.11 → v1.12**；日期行同步（2026-12-07）；变更记录追加 **v1.12 变更**一条；**§3.7.2 第 6 步**改写为「会话 cookie 必须域覆盖去哪儿域区 / 外域 passport cookie 不算会话 / 成功判据 / 判据不满足 ⇒ login_state_missing / 判据满足 ⇒ 取当次快照」 |
| `docs/spec/skill-flight-price-planner.md` | 「与 PRD 的分工」一节的 PRD 版本指针 **v1.11 → v1.12**（**规格版本不动，仍 v1.9** ⇒ L4 golden 基准仍 = 规格 v1.9，**不重跑**） |
| `skills/flight-price-planner/SKILL.md` | §0 指针表 PRD 指针 **v1.11 → v1.12**（规格指针不动） |
| `docs/step1-symbol-inventory.md` | §6.2 指针表 **PRD 版本号 v1.11 → v1.12** + 来源行同步 + 「PRD 文件自身 commit」行的「现 v1.11 → 现 v1.12」；变更记录**追加一行**（PRD 指针前移） |

---

## 2. 测试结果

### 2.1 守门命令（全部离线）

| 命令 | 结果 |
|---|---|
| `gofmt -l .` | **零输出** |
| `go build ./...` | **零输出** |
| `go vet ./...` | **零输出** |
| `go test ./... -count=1` | **0 FAIL** —— 顶层 **387** PASS / 含子用例 **563** PASS / 15 个有测试的包全绿 |

### 2.2 新增离线用例（13 个顶层用例，三个包各若干条）

| # | 派工要求的用例 | 落点 | 状态 |
|---|---|---|---|
| ① | 外域 `JSESSIONID`（`mpassport.huazhu.com`）**不算**会话 | `internal/credential/domain_test.go` `TestHasSessionCookieRequiresQunarDomain`；`internal/cdp/domain_session_test.go` `TestLoginSucceededRequiresQunarDomain` + `TestRunOuterDomainSessionIsNotSuccess` | ✅ |
| ② | 外域 `_gc_usr_id_*` **不算**登录态标志 | `internal/cdp/domain_session_test.go` `TestLoginSucceededRequiresQunarDomain`（外域标志兜不住） | ✅ |
| ③ | 域合格（`user.qunar.com` / `.qunar.com`）**算** | `internal/credential/domain_test.go` `TestHasSessionCookieRequiresQunarDomain` + `TestDomainInScope`；`internal/cdp/domain_session_test.go` 同名用例 | ✅ |
| ④ | 域判定**三处共用同一函数** | `internal/credential` `TestCredentialDomainScopeIsSingleOwner`；`internal/cdp` `TestLoginSucceededSharesCredentialDomainScope`；`internal/qunarlist` `TestScopedSignCookiesSharesCredentialDomainScope` | ✅ |
| ⑤ | `scopedSignCookies` 遇**空域** cookie **不注入** | `internal/qunarlist/cookies_domain_test.go` `TestScopedSignCookiesSkipsEmptyDomain` + `TestQunarList_EmptyDomainCookieNotInjected` | ✅ |
| ⑥ | `internal/cdp`「判据满足后取到**新快照**」（桩件驱动，不真浏览器） | `internal/cdp/domain_session_test.go` `TestRunReturnsFreshSnapshotAfterCriteriaMet` | ✅ |

另加：`TestDomainCoversHost`（覆盖关系）、`TestHasSessionCookieEmptyDomainIsNotSession`（空域边界）、`TestRunSessionMustSettleBeforeTimeout`（判据一直不满足 ⇒ 沿用 `login_state_missing`）。

### 2.3 红-绿证据（先看到红，再改生产码）

| 用例 | 撤掉生产改动后的实测（红） | 恢复后（绿） |
|---|---|---|
| `TestRunReturnsFreshSnapshotAfterCriteriaMet` | **FAIL**：`返回的快照必须是判据满足后重新取的那一份（含刚落定的 QN621），实际 cookie = map[JSESSIONID:true _gc_usr_id_cs0_d0_sec0_part0:true qfuid:true]` | PASS |
| `TestHasSessionCookieRequiresQunarDomain` | **FAIL**：`外域（mpassport.huazhu.com）的 JSESSIONID 不得算会话` 等 3 条 | PASS |
| `TestLoginSucceededRequiresQunarDomain` | **FAIL**：`外域 JSESSIONID 不算会话` / `外域 _gc_usr_id_* 不算登录态标志` | PASS |
| `TestRunOuterDomainSessionIsNotSuccess` | **FAIL**：`外域 cookie 不得判登录成功，实际返回了 2 条 cookie` | PASS |
| `TestScopedSignCookiesSkipsEmptyDomain` | **FAIL**：`注入集合 = [JSESSIONID QN1 QN2 NO_DOMAIN BLANK_DOMAIN]，期望 [JSESSIONID QN1 QN2]` | PASS |

（做法：把四个生产文件的改动暂存成 patch ⇒ `git checkout --` 回退 ⇒ 跑新用例 ⇒ `git apply` 恢复 ⇒ 复跑全绿。）

---

## 3. 偏离登记（**1 条**，如实记）

**既有断言被改动 1 处**：`internal/qunarlist/session_test.go` 的 `TestScopedSignCookies` —— 期望集合由 `[JSESSIONID QN1 QN2 QN3]` 收窄为 `[JSESSIONID QN1 QN2]`（`QN3` 是**域为空**那条），并同步了用例注释。

- **为什么必须改**：派工信 §3 明写「**域为空 ⇒ 不注入**」，测试要求 ⑤ 也要新增「空域 cookie **不注入**」的用例 —— 原断言与派工信**直接互斥**，同一函数不可能同时满足两者。⇒ 这条断言编码的正是**被派工取消的旧行为**，必须随之更新。
- **改动范围**：只动了**期望集合里的一项**与**用例注释**；覆盖关系、域覆盖判据、其余断言**一字未动**。
- **除这一处外，既有断言一条未删、未改**（其余新用例全部是**新增**的顶层函数）。

---

## 4. 逐字文案未改的证据

**核对方式**：`git show HEAD:<file> | grep -c -F "<文案>"` 与 `grep -c -F "<文案>" <file>` 逐条比对，**四处文案在三个文件里的出现次数改动前后完全一致**（PRD 各 2 次、规格 1 次、SKILL.md 1 次）。

| # | errorType | 逐字文案 | 核对位置（改动后行号） |
|---|---|---|---|
| 1 | `browser_unavailable` | 「没能拉起本地浏览器，无法完成去哪儿登录。请手动安装/允许 Chrome 后重试，或先看其他渠道的结果。」 | PRD **L538**（§3.7.3 表）/ PRD **L1168**（§7.1 降级矩阵）/ 规格 **L323**（§6.4）/ SKILL.md **L318**（§6.4） |
| 2 | `login_abandoned` | 「去哪儿登录没有完成，本次比价未包含去哪儿列表渠道。其他渠道的结果不受影响。」 | PRD **L539** / PRD **L1169** / 规格 **L324** / SKILL.md **L319** |
| 3 | `login_state_missing` | 「去哪儿登录看起来成功了，但没拿到登录态（缺 JSESSIONID），本次去哪儿渠道未启用。可以再试一次，或先看其他渠道的结果。」 | PRD **L540** / PRD **L1170** / 规格 **L325** / SKILL.md **L320** |
| 4 | `credential_store_unwritable` | 「登录成功了，但凭证没能保存到本地（无法写入 ~/.config/flight-mcp/credentials.json）。本次去哪儿渠道未启用，请检查该目录权限。」 | PRD **L541** / PRD **L1171** / 规格 **L326** / SKILL.md **L321** |

**代码侧逐字文案同样未改**：`internal/cdp/cdp.go` 的四类失败构造（`apperr.ErrBrowserUnavailable` / `ErrLoginAbandoned` / `ErrLoginStateMissing` / `ErrCredentialStoreUnwritable`）**一行未动** —— `git diff internal/cdp/cdp.go` 里只出现判据逻辑与注释，**没有任何 `cdpErr(...)` 的文案改动**；`internal/qunarlist/adapter.go` 的两条失败文案（「本地凭证里没有会话标识」「本地凭证里没有可用于列表页的会话 cookie」）**一字未动**（该文件本轮未改）。

**对外字段集 / `priceBasis` / `comparable`**：`internal/price`、`internal/redact`、`internal/apperr`、`internal/mcpserver` **零改动** ⇒ 对外字段集与固定文案未动。

---

## 5. 未做事项（如实登记）

1. **真机复验**：本轮**未触网、未登录、未起浏览器、未跑真实上游**（派工硬边界）⇒ 「按域走通后上游是否出真实报价」**尚未验证**，留给 PM 另派的一轮真机轮。
2. **`internal/qunarlist/request.go` 的 `Cookie` 头仍不按目标 host 收窄**（报告 §6.3 第 3 条）：现在发**全部** cookie（含外域），而注入集合已按域收窄 ⇒ **注入集合与发请求集合仍不一致**。派工信的四条**未包含**这一项，本轮**未改**；本次的 `HasSession()` 按域判定只保证「**没有**域合格会话时不发请求」，若凭证里**同时**有域合格会话与外域 cookie，外域那几条仍会被发出去。⇒ 建议下一轮一并收窄。
3. **`docs/step1-symbol-inventory.md` §1 符号清单未刷新**：`internal/credential` 新增了导出符号 `DomainCoversHost` / `DomainInScope` / `QunarRootDomain` ⇒ §1 相对当前实现已不完整。派工硬边界只让改 §6.2 ⇒ 本轮**未动 §1**（L4 只取五节、不取 §1，**不影响 L4 结论**）。
4. **用例集指针未改**：用例集在**仓库外**（测试侧维护，当前 **v4.28**）⇒ 本轮**未碰**。**需由测试侧把指针从 v4.28 同步到 v4.29（PRD 指针 v1.12 / 规格指针仍 v1.9）**，PM 负责 handoff。
5. **L4 golden 未复跑**：规格版本**不动**（仍 v1.9）⇒ 基准不变，**按派工信不重跑**。本次 PRD 改动**不涉及**规格那五节（§3.1 / §3.3 / §6 / §7.1 / §8）引用的 PRD 逐字文案（§3.7.3 四类文案一字未动）⇒ 基准仍有效。
6. **台账未碰**：`docs/progress-log.md` 按派工硬边界**未改**（PM 单独改）。

---

## 6. 调用预算（如实登记：**两项均小幅超预算**）

| 指标 | 实际 | 预算 | 结论 |
|---|---|---|---|
| **模型调用（轮次）** | **约 65** | ≤60 | ⚠️ **超约 5** |
| **工具调用** | **约 94** | ≤90 | ⚠️ **超约 4** |

**统计口径**：本轮从开工到提交完成的**全部**模型轮次与工具调用（含最后修正本节数字的一次编辑 + amend + `worker_done`）；计数为逐轮清点，误差约 ±2 轮。

**超出的部分花在哪儿**（如实登记，不粉饰）：
- **红-绿取证**：把四个生产文件的改动暂存成 patch ⇒ `git checkout --` 回退 ⇒ 分批跑新用例看红 ⇒ `git apply` 恢复 ⇒ 复跑全绿（4 轮 / 4 次工具调用）。这一轮是为了给出「先看到红、再改生产码」的证据，不是重复劳动。
- **逐字文案逐条核对**：四条文案 × 三个文件 = 12 组计数比对（1 轮 / 1 次工具调用）。
- **上下文回捞**：分批读 `internal/cdp` / `internal/credential` / `internal/qunarlist` 与 PRD 原文，用了较多**只读**轮次（Read / Bash grep）。

⇒ **超出的部分没有多发一条上游请求、没有多起一次浏览器、没有多跑一轮全量测试**（全量测试只跑了 3 次：改前基线 1 次、改后 1 次、提交后复跑 1 次）。

---

## 7. 改动清单（提交用显式路径 `git add`）

| 文件 | 类型 |
|---|---|
| `internal/credential/domain.go` | **新增** —— 域判定的唯一 owner（`QunarRootDomain` / `DomainInScope` / `DomainCoversHost`） |
| `internal/credential/domain_test.go` | **新增** —— 5 个用例 |
| `internal/credential/credential.go` | 改 —— `HasSessionCookie` 按域 |
| `internal/credential/types.go` | 改 —— `HasSession` 委托同一口径 |
| `internal/cdp/cdp.go` | 改 —— `loginSucceeded` / `hasLoginStateCookie` 按域；`waitLogin` 判据满足后重取快照 |
| `internal/cdp/domain_session_test.go` | **新增** —— 5 个用例 |
| `internal/qunarlist/cookies.go` | 改 —— 空域不注入；改调 `credential.DomainCoversHost`；删本地重复的 `domainCoversHost` |
| `internal/qunarlist/cookies_domain_test.go` | **新增** —— 3 个用例 |
| `internal/qunarlist/session_test.go` | 改 —— **1 处期望集合**（见 §3 偏离登记） |
| `docs/spec/prd-flight-mcp.md` | 改 —— v1.12 + §3.7.2 第 6 步 + 变更记录 |
| `docs/spec/skill-flight-price-planner.md` | 改 —— PRD 版本指针 |
| `skills/flight-price-planner/SKILL.md` | 改 —— §0 PRD 版本指针 |
| `docs/step1-symbol-inventory.md` | 改 —— §6.2 PRD 指针行 + 变更记录 |
| `docs/handoff-item23-domain-scoped-session-report.md` | **新增** —— 本报告 |
