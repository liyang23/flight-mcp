# 测试侧 handoff：L1/L2 批次（老大-测试）

> 用途：单会话超 150 轮强制换会话（PM 台账纪律，2026-12-05）。新会话**只读这一份**即可续跑，**不需要重做任何决策**。
> 写于 2026-12-05 · 作者：老大-测试（bot-6）· 对应条目：item 3「flight-mcp Go 版测试方案与验收清单」

## 0. 一句话状态

用例集 **v4.11 / 166 条 / 🔒 47 / 追溯 111-111**，基准指针已切到 **PRD v1.7 `c328638` + skill 规格 v1.5 `94ac67b`**；**L0 44 条全通**、**L1/L2 那三条红已修并复跑全绿**（HEAD `7d449b0`）；**整体超时用例等第三批聚合层**，**L1 渠道适配器等研发 Step 2 第二批**。

## 1. 指针（commit id / 路径）

| 对象 | 指针 |
|---|---|
| PRD | **v1.7 = `c328638`**（§7.1 降级矩阵 22 行；新增 AC-1.8） |
| skill 规格 | **v1.5 = `94ac67b`**（§9 SP-17 行「对应测试用例」列 = `TC-AC9-11【二期】`） |
| 研发实现 | `cdcbd69`（渠道级超时 → `ChannelUnavailable`）、`f53e035`（凭证格式非法 → `channelsSkipped`）、`7d449b0`（渠道级兜底预算注释） |
| PM 台账 | `docs/progress-log.md` = `4686b3d` |
| 研发 Step 1 符号清单 | `docs/step1-symbol-inventory.md`（**正式基准**，§1 是快照，以代码为准） |
| 边界清单 v2（25 行） | `/Users/liyang129/.orca/bots/bot-5/outbox/boundary-list-v2.md`（只读） |
| **用例集** | `/Users/liyang129/.orca/bots/bot-6/flight-mcp-test-cases.md`（**v4.11**） |
| 策略稿 | `/Users/liyang129/.orca/bots/bot-6/flight-mcp-test-strategy.md` |

## 2. 已落地的 8 处（不用再改）

1. **§1.2.4 → 研发的边界清单 v2（25 行）**：第 17 行改写 + 新增第 25 行，**其余 23 行逐字未动**（脚本逐行 diff 断言过）。§1.2.4 即 **L1 的断言基准**。
2. **§1.2.3「凭证格式非法」→ `channelsSkipped`**：内部 `credential_invalid`（细分 `malformed_credential`）、对外 `CredentialExpired`（诊断用）、coverage 进 `channelsSkipped`（`reason == "malformed_credential"`）、**不进 `channelsFailed`、不在 `channelsQueried`**、不重试、整体 `ok == true`、`dataEmpty` 不由它决定（理由 = AC-5.9 不变式①）。与研发 `f53e035` 的 `coverage.ReasonMalformedCredential` 对上。
3. **§1.3 白名单约束**：**出站域名白名单校验在注入的 transport 之前生效、不得被绕过**（注入点只换「谁来发请求」，不换「这个域名能不能被请求」）；假上游指向不在白名单里的域名 → **假上游收到的请求数 == 0**。研发已核代码形态（`internal/httpx/client.go:137` 的 `resolveTarget` 在出站前拦截）。
4. **三条红修好（只换哨兵，断言与期望值一字未改）**：见 §3。
5. **TC-AC4-11 标 `NoData` 为例外**：「逐一构造其余 11 种 errorType」，`NoData` 例外（无数据不是错误、不作为 `errorType` 出现；PRD §4.0 v1.7「仅供内部诊断、不进响应体 `errorType`」），保留「枚举外视为失败」「内部 kind 不得出现在 `errorType`」两句。
6. **TC-SUP-7 拆三条**：**TC-SUP-7 = 403 → `ChallengeRequired`**（状态码即判据、无条件）／**TC-SUP-13 = 429 → `RateLimited`**（带 `retryAfterSec`）／**TC-SUP-14 = 503 → `ChannelUnavailable`**；2xx+HTML+风控关键词那条未动（TC-AC5-17 / 清单第 7 行）。
7. **§7.1 覆盖补到 22 行**：**TC-AC5-1**（表驱动）覆盖 PRD v1.7 §7.1 全部 22 行；AC-5.1 行已改成「v1.7 起共 22 行」。
8. **TC-AC9-11【二期】登记 + 指针切换**：附录 C 的 AC-1.8 行用 **PRD v1.7 原文逐字**；头部指针切 PRD v1.7 `c328638` + 规格 v1.5 `94ac67b`，全部「待落库」标注清除。

**另记（验证结果，非用例集改动）**：**L0 44 条全通**（见 §4）。

## 3. fixture 改法（三条红的修法，逐字）

**根因：注入的哨兵用错，不是实现错。** `internal/coverage` 的 `errorType` 由 `apperr.KindCode(err)` 得出 ⇒ 注入 `apperr.ErrTimeout` 必然得到 `"Timeout"`。研发改的是 `internal/httpx` 的 `classifyTransport` 路径，**与直接注入无关**，所以不会因 `cdcbd69` 转绿。

| 哨兵 | 含义 | 对外 errorType |
|---|---|---|
| `apperr.ErrChannelUnavailable` | **渠道请求自身**超时 | `ChannelUnavailable` |
| `apperr.ErrTimeout` | **整个比价流程**超时 | `Timeout`（`ok=false`、四集合全空） |

改动（**只换符号，断言/期望值一字未动**）：

- `internal/apperr/apperr_l1_test.go`：case 表那行 + `TestL1_TCAC5_13` 造错处 → `apperr.ErrChannelUnavailable`；期望值 `"ChannelUnavailable"` 不动。
- `internal/coverage/coverage_l2_test.go`：§7.1 矩阵「渠道级超时」行 → `apperr.ErrChannelUnavailable`；期望 map 不动。
- `internal/apperr/apperr_l1l2_pending_test.go`：**缺失清单① 撤回**（**不需要 `ErrOverallTimeout`**，`ErrTimeout` 收窄后就是整体超时的专属哨兵）；隔离断言改成「整体超时 = `ErrTimeout`、渠道级 = `ErrChannelUnavailable`」。
- **保留** `KindCode(apperr.ErrTimeout) == "Timeout"` 断言（整体超时哨兵的正确值），并新增枚举 case `{"Timeout：整体超时（整个比价流程超时、未取得任何渠道结果）", apperr.ErrTimeout, "Timeout"}`。

**修复前的报错原文（存档）**：

```
--- FAIL: TestL2_TCAC5_1_DegradationMatrix/渠道级超时（PM_裁定：对外_ChannelUnavailable）
    coverage_l2_test.go:825: channelsFailed 的 errorType = map[fliggy_intl_calendar:Timeout]，
    期望 map[fliggy_intl_calendar:ChannelUnavailable]
```

## 4. 已跑的验证命令（照抄即可复现）

```
cd /Users/liyang129/code/flight-mcp
go build ./...                                  # 无输出
go test -count=1 ./...                          # 九个包全绿（apperr/channel/coverage/geo/httpx/mcpserver/price/redact/suggest）
go test -count=1 -run '^TestL0_' -v ./...       # 44 PASS / 0 FAIL（只跑、不改文件、不动提交状态）
```

**L0 分布**：`internal/price/ac2_l0_test.go` 9 + `internal/suggest/ac8_thresholds_l0_test.go` 6（先前已跑，随 `eaa2a15` 入库）+ `internal/suggest/ac7_pending_l0_test.go` 6 + `ac8_pending_l0_test.go` 21 + `ac10_pending_l0_test.go` 2（研发解 tag 后本轮新跑）= **44**。

**失败分类**：L0 是纯函数批次、不触网，**没有「被渠道风控拦了」这一类**；44 条无红。

## 5. 剩余 4 件待办

1. **整体超时用例 → 等第三批聚合层**：`Timeout` 的唯一产出点 = 聚合层。边界（李阳给、已写进用例集）：已有渠道结果 → 整体 `ok == true` + 未完成渠道按**渠道级**失败进 `channelsFailed`（`ChannelUnavailable`，cause = 整体预算耗尽）；一个结果都没有 → `ok == false` + `Timeout` + **四集合全空**。
2. **L1 渠道适配器用例 → 等研发 Step 2 第二批；L3 → 等 Step 4 工具 schema 定稿**（现在取快照会过期）。渠道级兜底预算 = **15s**（研发 `f53e035` 改 `httpx.DefaultTotalTimeout`）。
3. **等研发发 `go doc -all ./internal/suggest` 的导出符号清单** → 作 L1 断言基准；`internal/mcpserver` 的清单要等第三批聚合层才有最终形状。他提交 Step 2 第一批后，**我们在他 commit 上再复跑一次 L0 44 条**。
4. **两处小缺口**（都不改口径）：**PRD §4.1 第 614 行**的 `channelsSkipped.reason` 枚举仍只列三个（`no_credential` / `disabled_by_user` / `not_applicable`），§4.0/§7.1 已用 `malformed_credential` ⇒ **产品已接，只许加第四个枚举**；**`apperr.ErrorTypeAllChannelsUnavailable` 常量缺失** ⇒ 研发侧缺口。

**另**：worker `ctx_a1ce5d60a5a1` 仍挂账号级 429（idle）；**配额没恢复前不要硬跑**，恢复后直接续跑、不用重做决策。**PM 后续只发一行指针，不再重发长信。**

## 6. 纪律（照做，别重犯）

- **提交**：测试侧 **6 个未跟踪文件**（`internal/apperr/apperr_l1_test.go`、`internal/apperr/apperr_l1l2_pending_test.go`、`internal/channel/channel_l1_test.go`、`internal/coverage/coverage_l2_test.go`、`internal/mcpserver/mcpserver_l2_test.go`、`internal/price/price_l1_test.go`）**不 `git add`、不提交** —— 提交由李阳统一安排。**本文件 `docs/handoff-test-l1l2.md` 同样未提交**，留给李阳。
- **研发在途文件不碰**：`internal/suggest/*`（`candidates.go` / `judge.go` / `measure.go` / `price.go` / `window.go` / `types.go` 等）是研发的，测试侧只读。
- **命名**：测试侧 = 外包 `package X_test` + `TestL0_` / `TestL1_` / `TestL2_` 前缀 + `*_l1_test.go` / `*_l2_test.go`；研发侧 = 内包 + `TestStep1_` 前缀 + `*_step1_test.go`。两边并存、标识符不冲突。
- **离线铁律**：L0–L3 任何用例都**不触网**；假上游注入点 = `internal/httpx` 的 `Options.Transport http.RoundTripper`（留空即默认）+ `Options.Sleep`（假时钟）。
- **凭证零容忍**：测试 / 夹具 / 日志一律**假值**；`flight-mcp-archive/fzcap-2026-12-05/` **至今未读取**，不拷任何片段；真实 cookie / JSESSIONID / 手机号绝不写进夹具或日志。
- **失败必须分类**：「代码坏了」与「被渠道风控拦了」分开报，风控拦截单独成态并留脱敏证据。
- **代码实现交给 worker**，测试侧只做测试与评审。
