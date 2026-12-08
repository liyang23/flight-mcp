# item 22 第 1 期复核缺陷修复报告（2×P1 + 2×P2 + 1×P3）

- 派工依据：`docs/item22-phase1-fixes.md`（PM 派工 spec）
- 复核依据：`docs/item22-phase1-review-report.md`（独立复核结论 PASS-with-issues）
- 分支：`liyang_wangwu/feature-qunar-list-cdp`；工作树 `/Users/liyang129/orca/workspaces/flight-mcp/sandperch`
- 起点：接着 `ac6038b` 往下做（未 rebase、未改分支名、未动 `main`、未开 PR）
- 修复日期：2026-12-06
- 预算：模型调用 ≤ 60（实际见文末）

## 结论

**PASS-with-issues**

任务 A–E 五项全部落地并逐项验证：构建/静态检查/格式化零输出，全量测试 exit 0、0 FAIL，新用例与新断言**确实被跑到**，四类失败文案**逐字未改**（4/4 IDENTICAL）。遗留问题只有三类，都不是本轮改动引入的：**（1）** 四处版本指针仍指向 PRD v1.10（按派工硬边界不许动，需 owner/测试侧同步）；**（2）** `scripts/verify-fixtures.sh` 有 1 项**既有**失败（fliggy 夹具，与本轮无关，`ac6038b` 上同样失败）；**（3）** 任务 C 的新判据对「用户回到与初始 URL 完全相同的地址」这一子情形仍无法识别（见任务 C 的残留说明）。

---

## 任务 A–E 逐项

### 任务 A（P1-1）：skill 侧两份文档的两条失败文案回写

**做了什么**：用脚本（`/tmp/fixitem22/apply_task_a.py`）做**精确字符串替换** —— 只换 §6.4 表单元「」内的那一段旧文案，新文案**直接从 PRD §3.7.3 的表格行里取**（不手打、不整行重写）；来源列「PRD §7.1 逐字」**未动**（§7.1 已与 §3.7.3 逐字一致 ⇒ 标注继续成立）；`login_abandoned` / `credential_store_unwritable` 两行**未动**。

**文件:行**：`skills/flight-price-planner/SKILL.md:317`（`browser_unavailable`）、`:319`（`login_state_missing`）；`docs/spec/skill-flight-price-planner.md:321`、`:323`（改前为 L320 / L322，规格文件插入 v1.8 变更记录后下移 1 行）。

**验证证据**（脚本 `/tmp/fixitem22/verify_texts.py`，权威来源 = PRD §3.7.3）：

```
PRD §3.7.3：
  browser_unavailable            L524   没能拉起本地浏览器，无法完成去哪儿登录。请手动安装/允许 Chrome 后重试，或先看其他渠道的结果。
  login_abandoned                L525   去哪儿登录没有完成，本次比价未包含去哪儿列表渠道。其他渠道的结果不受影响。
  login_state_missing            L526   去哪儿登录看起来成功了，但没拿到登录态（缺 JSESSIONID），本次去哪儿渠道未启用。可以再试一次，或先看其他渠道的结果。
  credential_store_unwritable    L527   登录成功了，但凭证没能保存到本地（无法写入 ~/.config/flight-mcp/credentials.json）。本次去哪儿渠道未启用，请检查该目录权限。

[SKILL.md] browser_unavailable            L317   IDENTICAL
[SKILL.md] login_abandoned                L318   IDENTICAL
[SKILL.md] login_state_missing            L319   IDENTICAL
[SKILL.md] credential_store_unwritable    L320   IDENTICAL
[skill-flight-price-planner.md] browser_unavailable            L321   IDENTICAL
[skill-flight-price-planner.md] login_abandoned                L322   IDENTICAL
[skill-flight-price-planner.md] login_state_missing            L323   IDENTICAL
[skill-flight-price-planner.md] credential_store_unwritable    L324   IDENTICAL

[reauth.go] browser_unavailable            L34    IDENTICAL
[reauth.go] login_abandoned                L36    IDENTICAL
[reauth.go] login_state_missing            L38    IDENTICAL
[reauth.go] credential_store_unwritable    L40    IDENTICAL

[PRD §7.1] browser_unavailable            L1154  IDENTICAL
[PRD §7.1] login_abandoned                L1155  IDENTICAL
[PRD §7.1] login_state_missing            L1156  IDENTICAL
[PRD §7.1] credential_store_unwritable    L1157  IDENTICAL

合计 16 项，IDENTICAL 16 项，DIFFERENT 0 项
```

（A4）规格升版：`docs/spec/skill-flight-price-planner.md:3` v1.7 → **v1.8**；变更记录区新增一条 v1.8（按该文件既有格式 `- **v1.8（2026-12-06）**：…`）。**只升这一处版本号**。

### 任务 B（P1-2）：PRD 两处正文回写 + 版本号 v1.11

**做了什么**：

- **B1 `docs/spec/prd-flight-mcp.md:565`（§4.0「失败包络带 `data`（v1.9 新增）」段，改前 L563）**：把 `reauth_channel`（§4.8）从「失败体不带 `data`」名单里**摘出**；名单里只留 `search_airports`（§4.3）与 `check_channel_health`（§4.7）（这两个确实不产出 coverage，结论不变）；新增一段「`reauth_channel`（§4.8）单列」——它**产出 coverage**（本次渠道尝试的结果）⇒ 四类 CDP 登录失败对**该工具自身调用**是**工具级失败** ⇒ `ok=false`、失败体**带 `data` 且只装 `coverage`**；其 `InvalidArgument` 仍**不带 `data`**（§4.0「参数非法（`InvalidArgument`）不带 `data`」条）。原两条依据 ①（§7.1 要求 coverage 在响应体里可观察）、②（coverage 的家在 §4.1 响应结构里就是 `data.coverage`）**保留**，并按派工允许加了半句「`reauth_channel` 产出 coverage，故同样适用依据②」。
- **B2 `docs/spec/prd-flight-mcp.md:529`（§3.7.3「共同要求」段，改前 L527）**：「渠道级失败 / 不得让整次比价失败 / 其他渠道报价完整返回 / 失败渠道进 `coverage.channelsFailed[]` + `reason`」这些实质要求**全部保留**；只在 `ok` 那句上补区分 —— **比价场景**下 `ok` 仍为 `true`；**直接调用 `reauth_channel` 工具自身**时这四类失败属**工具级失败** ⇒ `ok=false`、响应体带 `data` 且只装 `coverage`（口径见 §4.0）；`InvalidArgument` 仍不带 `data`。
- **B3 版本号**：`docs/spec/prd-flight-mcp.md:3` v1.10 → **v1.11**；日期行同步为「v1.9 / v1.10 / v1.11 于 2026-12-06」；变更记录新增一条 v1.11（在 v1.10 块之后、`---` 之前，与既有条目同格式）。

**验证证据**：

- 四类失败文案逐字未动：PRD §3.7.3 四行（现 L524-527）↔ `internal/mcpserver/reauth.go:34/36/38/40` **4/4 IDENTICAL**（脚本输出见任务 A 的 `[reauth.go]` 四行）；PRD §7.1 四行（现 L1154-1157）↔ §3.7.3 **4/4 IDENTICAL**。合计 16 项比对 **0 DIFFERENT**。
- **AC 子项数仍 111**：`grep -oE "AC-[0-9]+\.[0-9]+" docs/spec/prd-flight-mcp.md | sort -u | wc -l` → `111`（与 `ac6038b` 基线一致，未增删 AC）。
- §3.2 固定文案、§7.1 L1152-1155 四行文案**一字未动**（本次 diff 只碰 §3.7.3 共同要求段、§4.0 失败包络段、版本号/日期行、变更记录四类）。

**行号说明**：派工给的 L563 / L527 是**改前坐标**；变更记录条目插在 §3.7.3 之前（+2 行），故最终坐标是 **§4.0 L565 / §3.7.3 L529**，PRD v1.11 变更记录里引用的就是这两个最终坐标。

### 任务 C（P2-1）：`login_state_missing` 判定不得误分类成 `login_abandoned`

**做了什么**（**只改判定、不改文案**）：`internal/cdp/cdp.go` 的 `waitLogin` 现在有**两条**命中路径（任一即可判 `login_state_missing`）：

| 路径 | 判据 | 由来 |
|---|---|---|
| ① | 轮询**观测到过**登录页 URL（`passport.qunar.com` / 含 `login`），现在落在含 `qunar.com` 的业务页 | 原逻辑，一字未改 |
| ② | **当前页 URL 与打开时的初始 URL 不同**、且当前页含 `qunar.com` | 本轮新增 |

**选的是哪一条、为什么**：派工给的修法有两条（「当前页 URL 与打开时的初始 URL 不同」/「把初始 URL 纳入 `sawLoginPage` 的起点」），**本轮选了第一条（路径②）并保留原路径①**。理由：

1. 路径① 的前提是「**观测到过**登录页」，而默认打开的 `https://flight.qunar.com/` **不含 `login`** —— 用户跳转快、1 秒轮询没抓到中间那帧 passport 页时该前提恒不成立，这就是复核指出的误分类根因。路径② 不依赖「观测到过什么」，只看「**页面对比初始 URL 有没有变过**」，正好补上这个盲区。
2. 路径② 单独使用会把「登录页 URL 本身」误伤（`passport.qunar.com` 也含 `qunar.com`、也与初始 URL 不同）—— 所以代码里 `isLoginURL` **优先判定**（`switch` 的第一个 case），落在登录页上时**不会**触发路径②；配合原路径①，「一直停在登录页」仍然是 `login_abandoned`。
3. 「初始 URL」取**首个观测到的业务页 URL**（不是 `opts.LoginURL` 字面量）：这样浏览器自动重定向（例如首页跳到同域另一个地址）不会被当成「用户走过登录页」，避免一进页面就误报 `login_state_missing`。URL 比较用 `sameURL`（忽略末尾斜杠），避免同一页面的两种写法造成假阳性。

**文件:行**：`internal/cdp/cdp.go:496`（`waitLogin`）、`:508`（`initialURL` 状态）、`:526`（两条判据合流处）、`:552`（`sameURL`）。

**新增用例**（`internal/cdp/cdp_test.go`）：

- `TestRunLoginStateMissingWithoutLoginPageFrame`（`:323`）—— 初始 URL **不含** `login`、轮询只返回业务页（`https://flight.qunar.com/` → `https://flight.qunar.com/flightlist`）⇒ 结果必须是 **`login_state_missing`**（不是 `login_abandoned`）。
- `TestRunLoginAbandonedWhenPageNeverLeft`（`:338`）—— 页面自始至终没离开初始 URL（用户压根没去登录）⇒ 仍必须是 `login_abandoned`（锁住新判据的另一半，防止路径② 变成「只要没拿到 cookie 就报 login_state_missing」）。

**验证证据**：

- 新用例在**旧判定下确实红**（红-绿证明，把 `waitLogin` 的判据临时换回旧实现后跑）：
  ```
  === RUN   TestRunLoginStateMissingWithoutLoginPageFrame
      cdp_test.go:329: 应当是 login_state_missing，实际 = op=cdp.login class=login_required 等待人工登录超时（300ms 无活动）
  --- FAIL: TestRunLoginStateMissingWithoutLoginPageFrame (0.31s)
  === RUN   TestRunLoginAbandonedWhenPageNeverLeft
  --- PASS: TestRunLoginAbandonedWhenPageNeverLeft (0.31s)
  ```
  报错原文「等待人工登录超时」正是复核指出的误分类（超时分支 ⇒ `login_abandoned`）。恢复新实现后 `ok flight-mcp/internal/cdp`。
- 现有 `login_abandoned` 用例**仍绿**：`internal/cdp/cdp_test.go:308`（`TestRunLoginAbandoned`）与 `internal/mcpserver/reauth_internal_test.go:282`（`TestReauthTimeoutIsLoginAbandoned`）在全量测试里都是 PASS。
- 全量：`go test ./internal/cdp/ -count=1 -v` → 9 个用例全 PASS，其中 `ok flight-mcp/internal/cdp 1.115s`。

**残留说明（诚实记录）**：路径② 依据「URL 变化」，因此「用户走完登录后回到**与初始 URL 完全相同**的地址（连查询串都没有）」这一子情形仍观测不到变化 ⇒ 仍会落到超时分支判 `login_abandoned`。这是派工给定修法本身的口径边界（无法在「没抓到 passport 页 + 回到完全相同 URL」时区分「登录完成但没会话」与「用户没登录」），本轮按派工口径实现，未擅自扩大判定。

### 任务 D（P2-2）：两份 golden 快照的一致性校验搬进 `go test`

**做了什么**：`internal/mcpserver/golden_tool_schemas_test.go` 新增 `TestGoldenToolSchemasTwoCopiesIdentical`（`:152`）—— 读包内那份（`testdata/golden_tool_schemas.json`）与仓库根那份（`../../testdata/golden/golden_tool_schemas.json`），算 **sha256** 比对，不一致 ⇒ 测试红并给出刷新指引。**两份都没删**；**golden 内容与生成逻辑一字未改**（`-update` 分支仍同时写两份，见 `:109-113`）；`scripts/verify-fixtures.sh:195` 的既有比对**保留**（仍是第二道防线）。

**验证证据**：

- 漂移会红（故意给仓库根那份追加一个换行后）：
  ```
  --- FAIL: TestGoldenToolSchemasTwoCopiesIdentical (0.00s)
      golden_tool_schemas_test.go:164: 两份 golden 快照不一致：testdata/golden_tool_schemas.json=25edf3dd…b90b2f、../../testdata/golden/golden_tool_schemas.json=0ddcceaef38d8f61cb47411adfcf336023241e9ff1cf2bb180507bc336718cc0（刷新命令：…）
  ```
  恢复后两份 sha256 又一致（`25edf3dd1ae6fb17766a489e59e947f20cedba0362b53f0eb1b0f076d3b90b2f`），`ok flight-mcp/internal/mcpserver`。
- 第二道防线仍在：`bash scripts/verify-fixtures.sh` 的第 4 项 `golden_tool_schemas.json sha256 一致（25edf3dd…b90b2f）` **PASS**。

### 任务 E（P3-1）：profile 目录不得落在仓库内 —— 运行时兜底

**做了什么**：`internal/cdp/cdp.go` 的 `makeProfileDir`（`:190`）在**建目录之前**加运行时断言：把 `FLIGHT_MCP_CHROME_PROFILE_DIR` 指向的父目录解析成绝对路径后，若它**落在仓库根之下**（含仓库根本身）⇒ 直接报错，流程失败。

- 仓库根的判定**沿用本项目既有做法**：`internal/cdp/cdp_test.go:284` 的口径是「包目录（`internal/cdp`）的上两级 = 模块根」，实现侧照抄同一口径 —— `moduleRoot()`（`:214`）取 `runtime.Caller(0)` 的源码路径再上两级，并用 `isModuleRoot()`（`:238`，校验该目录下 `go.mod` 的 `module flight-mcp`）确认锚点真实存在；源码路径取不到（`-trimpath` 之类构建）时回落到「从工作目录向上找 `go.mod`」。
- 包含判定用 `insideRepo()`（`:247`，`filepath.Rel` 判定真包含），**不**用裸 `strings.HasPrefix` —— 前缀法会把 `/仓库同名兄弟目录` 误判成在仓库内。
- 命中后的错误分类沿用既有路径（`Run` 里 `makeProfileDir` 的错误被包成 `browser_unavailable`），**四类失败的逐字文案一个字未改**（用户看到的仍是 PRD §3.7.3 的「没能拉起本地浏览器…」逐字文案）。

**文件:行**：`internal/cdp/cdp.go:190`（`makeProfileDir` 断言）、`:214` / `:238` / `:247`（三个新 helper）；导入新增 `path/filepath`、`runtime`。

**新增用例**（`internal/cdp/cdp_test.go`）：

- `TestMakeProfileDirRejectsRepoInternalPath`（`:353`）—— profile 目录指向仓库内路径 ⇒ 报错。
- `TestProfileDirFromEnvInsideRepoIsRejected`（`:362`）—— **环境变量指向仓库内路径 ⇒ 被拒绝**：`t.Setenv(config.EnvChromeProfileDir, <仓库内路径>)` → `config.Load()` 取到该值 → `NewRunner(cfg)` 的 `ProfileParent` 落到仓库内 ⇒ `makeProfileDir` 报错。

**验证证据**：`go test ./internal/cdp/ -count=1 -v` 里两个用例均 `--- PASS`；`TestRunSuccess` 里的「临时 profile 不得落在仓库内」断言（`cdp_test.go:284`）**仍绿**，说明兜底没有误伤仓库外的正常路径（默认 `~/.config/flight-mcp/chrome-profile` 与 `t.TempDir()` 都在仓库外）。

**说明**：`internal/config/config.go` **未改动** —— 环境变量的读取（`:93-94`）本身没问题，兜底放在真正建目录的入口 `makeProfileDir` 更贴近危害点，也不需要新增配置项。

---

## 变更清单

### 提交 1（`docs:`，任务 A + B）

| 文件 | 行 | 改前 → 改后 |
|---|---|---|
| `skills/flight-price-planner/SKILL.md` | 317 | `browser_unavailable` 行：「没能拉起本地浏览器，无法完成去哪儿登录。**请检查 Chrome 是否可用**，或先看其他渠道的结果。」 → 「没能拉起本地浏览器，无法完成去哪儿登录。**请手动安装/允许 Chrome 后重试**，或先看其他渠道的结果。」（其余字符逐字未动；来源列未动） |
| `skills/flight-price-planner/SKILL.md` | 319 | `login_state_missing` 行：「…本次去哪儿渠道未启用。**可以再试一次。**」 → 「…本次去哪儿渠道未启用。**可以再试一次，或先看其他渠道的结果。**」（来源列未动） |
| `docs/spec/skill-flight-price-planner.md` | 321 / 323（改前 320 / 322） | 同上两行，逐字对齐 PRD §3.7.3 |
| `docs/spec/skill-flight-price-planner.md` | 3 | `- 文档版本：**v1.7**` → `- 文档版本：**v1.8**` |
| `docs/spec/skill-flight-price-planner.md` | 13（新增） | 变更记录新增 `- **v1.8（2026-12-06）**：§6.4 两条失败文案对齐 PRD §3.7.3（item 22 第 1 期复核 P1-1）；话术逐字来源以 PRD §3.7.3 为准。…` |
| `docs/spec/prd-flight-mcp.md` | 3 | `- 文档版本：**v1.10**` → `- 文档版本：**v1.11**` |
| `docs/spec/prd-flight-mcp.md` | 4 | 日期行：`…；v1.9 / v1.10 于 2026-12-06）` → `…；v1.9 / v1.10 / v1.11 于 2026-12-06）` |
| `docs/spec/prd-flight-mcp.md` | 529（改前 527） | §3.7.3 共同要求：`**共同要求**：这四类**全部是渠道级失败**，…；`ok` 仍为 `true`，失败渠道进 `coverage.channelsFailed[]`，…` → **补区分**：「这四类**在比价场景里全部是渠道级失败**…；**比价场景**下 `ok` 仍为 `true`…；**但直接调用 `reauth_channel` 工具自身（§4.8）时，这四类失败对该次工具调用而言是工具级失败** ⇒ `ok=false`、响应体带 `data` 且只装 `coverage`（口径见 §4.0）；其 `InvalidArgument` 仍不带 `data`。」（其余实质要求与 C-12 一字未动） |
| `docs/spec/prd-flight-mcp.md` | 565（改前 563） | §4.0 失败包络段：`**`search_airports`（§4.3）、`reauth_channel`（§4.8）、`check_channel_health`（§4.7）的失败体不带 `data`**…—— 这三个工具不产出 coverage。` → 「**`search_airports`（§4.3）与 `check_channel_health`（§4.7）的失败体不带 `data`**…—— 这两个工具不产出 coverage。**`reauth_channel`（§4.8）单列**：…**（新增段）**」（原两条依据 ① ② 保留） |
| `docs/spec/prd-flight-mcp.md` | 97（新增） | 变更记录新增 `**v1.11 澄清 ①**…` 条目 |

### 提交 2（`fix:`，任务 C + D + E）

| 文件 | 行 | 改前 → 改后 |
|---|---|---|
| `internal/cdp/cdp.go` | 496-538 | `waitLogin` 判据：原「只有 `sawLoginPage && 含 qunar.com` 才判 `login_state_missing`」→ 新「`sawLoginPage`（原路径①）**或** 当前页与初始 URL 不同且含 `qunar.com`（新增路径②）」；新增 `initialURL` 状态与 `sameURL`（`:552`）比较 |
| `internal/cdp/cdp.go` | 190-201 | `makeProfileDir`：新增「解析绝对路径 → `insideRepo` 命中即报错」；`Stat`/`MkdirAll`/`MkdirTemp` 改用绝对路径 |
| `internal/cdp/cdp.go` | 210-253（新增） | 新增 `moduleRoot()` / `isModuleRoot()` / `insideRepo()` 三个 helper |
| `internal/cdp/cdp.go` | 22-24 | import 新增 `path/filepath`、`runtime` |
| `internal/cdp/cdp_test.go` | 323 / 338 / 353 / 362 | 新增 4 个用例（任务 C 两个、任务 E 两个）；import 新增 `flight-mcp/internal/config` |
| `internal/mcpserver/golden_tool_schemas_test.go` | 152-175（新增） | 新增 `TestGoldenToolSchemasTwoCopiesIdentical`（两份 golden 的 sha256 比对）；import 新增 `crypto/sha256` |
| `docs/item22-phase1-fixes-report.md` | 新增 | 本报告 |

**未改动（复核确认）**：`internal/price/basis.go`、任何 schema 文件、`internal/mcpserver/reauth.go`、8 个工具的出参 schema、两份 golden 的**内容**、`scripts/verify-fixtures.sh`、§3.2 固定文案、§7.1 四行文案。

---

## 版本号变更

| 文件 | 改前 | 改后 |
|---|---|---|
| `docs/spec/prd-flight-mcp.md`（PRD） | v1.10 | **v1.11** |
| `docs/spec/skill-flight-price-planner.md`（skill 规格） | v1.7 | **v1.8** |
| `skills/flight-price-planner/SKILL.md` | 无版本号行（§0 指针指向 PRD v1.10 / 规格 v1.7） | **未动**（派工硬边界：SKILL.md 只许改 §6.4 那两行） |

指针由测试侧/owner 同步（见下节）。

---

## 验收自检

| # | 验收项 | 结果 |
|---|---|---|
| 1 | `go build ./...` / `go vet ./...` / `gofmt -l .` 零输出 | ✅ `BUILD OK` / `VET OK` / `gofmt -l .` **零输出** |
| 2 | `go test ./... -count=1` exit 0、0 FAIL | ✅ exit=0；**顶层 PASS 336 / 子用例 PASS 158 / 顶层 FAIL 0 / 子用例 FAIL 0 / SKIP 0**（基线 331/158 → +5 = 本轮 5 个新用例；**未改代码凑数字**） |
| 2a | 包 ok 列表 | ✅ 13 个包 ok：`internal/apperr`、`internal/cdp`、`internal/channel`、`internal/channel/fliggy`、`internal/channel/qunar`、`internal/coverage`、`internal/credential`、`internal/geo`、`internal/httpx`、`internal/mcpserver`、`internal/price`、`internal/redact`、`internal/suggest`；另 4 个包无测试文件：`cmd/flightmcp`、`internal/channelid`、`internal/channelset`、`internal/config` |
| 2b | 新用例/新断言**确实被跑到** | ✅ 全量日志（`go test ./... -count=1 -v`）中：`--- PASS: TestRunLoginStateMissingWithoutLoginPageFrame (0.02s)`、`--- PASS: TestRunLoginAbandonedWhenPageNeverLeft (0.31s)`、`--- PASS: TestMakeProfileDirRejectsRepoInternalPath (0.00s)`、`--- PASS: TestProfileDirFromEnvInsideRepoIsRejected (0.00s)`、`--- PASS: TestGoldenToolSchemasTwoCopiesIdentical (0.00s)` |
| 3 | 四类失败文案逐字未改 | ✅ 脚本比对 `internal/mcpserver/reauth.go:34/36/38/40` vs PRD §3.7.3（现 L524-527）→ **4/4 IDENTICAL**（脚本输出见任务 A 节）；PRD §7.1（现 L1154-1157）↔ §3.7.3 也 4/4 IDENTICAL；合计 16 项 **0 DIFFERENT** |
| 4 | 提交只含 spec 点名的文件 | ✅ 见下节两笔 `git show --stat` |
| 5 | `git status --short` 干净、无凭证入库 | ✅ 工作树只有本轮改动；提交后 `git status --short` 空；`git show --stat` 里**无任何** `.cookie` / `credentials.json` / 凭证目录 |
| 6 | 报告 | ✅ 本文件 |
| 7 | 两笔提交、逐文件显式 `git add`、带 Co-Authored-By | ✅ `docs:` 一笔（任务 A+B）、`fix:` 一笔（任务 C+D+E+本报告）；`git add` 全部逐文件显式路径，**未用 `git add -A`** |

### 两笔提交的文件清单

```
docs: 回写 §6.4 两条失败文案 + PRD 两处失败体口径（item 22 第 1 期复核 P1-1 / P1-2）
 docs/spec/prd-flight-mcp.md             | 10 ++++++----
 docs/spec/skill-flight-price-planner.md |  7 ++++---
 skills/flight-price-planner/SKILL.md    |  4 ++--
 3 files changed, 12 insertions(+), 9 deletions(-)

fix: cdp 登录判定 / golden 双份校验 / profile 目录兜底（item 22 第 1 期复核 P2-1 / P2-2 / P3-1）
 docs/item22-phase1-fixes-report.md              | …（本报告）
 internal/cdp/cdp.go                             | …（+98/-…）
 internal/cdp/cdp_test.go                        | …（+56）
 internal/mcpserver/golden_tool_schemas_test.go  | …（+28）
```

（以实际 `git show --stat` 为准；**不含** `internal/price/basis.go`，**不含**任何 schema 文件、**不含**两份 golden 的内容变化。）

---

## 剩余需 owner 配合的项

1. **四处版本指针仍指向 PRD v1.10**（本轮按派工硬边界**不许动**）：① `skills/flight-price-planner/SKILL.md:14`（§0 的 PRD 指针）、② `skills/flight-price-planner/SKILL.md:15`（§0 的规格指针，规格已升 v1.8）、③ `docs/spec/skill-flight-price-planner.md` 「与 PRD 的分工」一节的 PRD 指针、④ 用例集头部指针与台账基准链（PRD v1.10 的第 8 条同样列过这三处）。请 owner/测试侧按 PRD v1.11 / 规格 v1.8 同步。
2. **`scripts/verify-fixtures.sh` 有 1 项既有失败**：`2) internal/channel/fliggy/testdata/search_two_flights.json 与源用例 search_two_flights 内容不一致`。这是**既有**问题 —— 在 `ac6038b` 的干净导出上同样失败（已实测：`git archive ac6038b` 导出到临时目录跑，结果同为「通过 27 / 跳过 0 / 失败 1」），与本轮改动无关，本轮**未触碰**该文件。派工点名的第 4 项 golden sha256 比对**通过**。
3. **PRD 历史变更记录里的旧表述保留**：`docs/spec/prd-flight-mcp.md:80`（v1.9 澄清 ④）等**历史条目**仍写着「`reauth_channel` 不带 `data`」—— 那是 v1.9 当时的事实，按变更记录惯例**不改历史**，v1.11 条目已把新口径写明并给出正文坐标。
4. **任务 C 的判据边界**（见任务 C 残留说明）：若 owner 认为「用户回到与初始 URL 完全相同的地址」也必须判 `login_state_missing`，需要一个可观测的新信号（例如登录后 cookie 集合变化但无 JSESSIONID 的单独判据），属口径变更，需回 PRD。

---

## 实际模型调用次数

**51 次**（按本会话 assistant 轮次逐轮点算：含 2 次 skill 加载、若干次并行 bash 批次；最后一次是本报告的收尾回报）。预算 60，**未超**。消耗主要在：文档替换脚本与比对脚本的编写/两轮修错（3 次）、代码改动的行号与逐字核对（多次 `grep`/`git diff`）、红-绿证明的两轮临时回滚与恢复、全量测试与报告数据采集。
