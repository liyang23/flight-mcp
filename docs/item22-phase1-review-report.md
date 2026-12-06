# item 22 第 1 期独立复核报告（凭证层 + reauth_channel）

- 被复核交付：commit `ac6038b`（`feat(reauth): 第 1 期 —— 凭证层 + reauth_channel 落地（CDP 登录取凭证）`）
- 分支：`liyang_wangwu/feature-qunar-list-cdp`；工作树 `/Users/liyang129/orca/workspaces/flight-mcp/sandperch`
- 复核者：独立复核 worker（**不是**原实施 worker）；复核方式：只读，不改被复核代码
- 干净检出：`git archive ac6038b | tar -x -C /tmp/item22rev.w1rkPu`（不含工作树残留），全部构建/测试/比对都在该目录内做
- 复核日期：2026-12-06
- 预算：模型调用 <= 60（实际见文末）

## 结论

**PASS-with-issues**

核心实现（凭证层 + CDP 流程 + 四类失败分支 + 失败体形状 + 权限与指纹口径）**逐条符合 PRD 口径**，构建/测试全绿（0 FAIL），四类文案与 PRD §3.7.3 / §7.1 **字符级全等**，C-11 / C-12 / C-2 / C-9 / C-10 均有代码证据与单测覆盖。

但有 **2 个 P1**：本批把 PRD §7.1 的四行文案改成与 §3.7.3 逐字一致后，**skill 侧两份文档（SKILL.md 与 skill 规格）没有跟着回写**，导致同一失败在工具侧与 skill 侧是**两句话**；另外 PRD §4.0 / §3.7.3 两处正文仍写「reauth_channel 失败体不带 data / ok 仍为 true」，与 PM 裁定 ① 及实现相反。两处都**不是**实现缺陷，是**文档回写缺口**，建议 PM 追加一次三方/两处同步回写。

另有 2 个 P2（golden 快照双份维护的漂移面；`login_state_missing` 的判定依赖「观测到过登录页」存在误分类路径）、2 个 P3。

## 逐项结果表

| 项 | 结论 | 证据（一句话，含 文件:行） |
|---|---|---|
| 2.1 构建与测试 | **通过** | 干净检出内 `go build ./...` exit 0、`go vet ./...` exit 0、`gofmt -l .` **零输出**；`go test ./... -count=1 -v` **exit 0、0 FAIL**；**13 个包 ok**（另 4 包无测试文件）、**顶层 PASS 331 / 子用例 PASS 158 / SKIP 0**（item 21 基线 311/154 -> 本批 +20/+4）；新增三处**确实被跑到**：`ok flight-mcp/internal/cdp 1.555s`、`ok flight-mcp/internal/credential 3.457s`、`ok flight-mcp/internal/mcpserver 35.178s` |
| 2.2 四类失败分支可区分 + 文案逐字 | **通过** | PRD §3.7.3 L522-525 ↔ `internal/mcpserver/reauth.go:34/36/38/40` **字符级全等（4/4 IDENTICAL）**；PRD §7.1 L1152-1155 ↔ §3.7.3 **全等（4/4 IDENTICAL）**（独立脚本逐条比对，未采信 commit message）；errorType 由 `internal/apperr/apperr.go:296-302` 映射到四个 snake_case 值 |
| 2.3 失败体口径 | **通过** | 工具级失败体 = `ok=false` + 带 `data` + `data` **只装 coverage**：`internal/mcpserver/reauth.go:137-142` + `internal/mcpserver/types.go:567-585`（`MarshalJSON` 失败态只输出 `{"coverage":...}`）；`InvalidArgument` **不带 data**：`internal/mcpserver/tools.go:274-280`；单测断言 `internal/mcpserver/reauth_internal_test.go:141-147`（data 的键集 == {coverage}）与 `:180-182`（InvalidArgument 的 `Data == nil`） |
| 2.4 旧凭证不被破坏（C-12） | **通过** | 前三类失败在 `internal/mcpserver/reauth.go:94-97` **直接 return**（`credential.Save` 根本没被调用）；第四类（落盘失败）走 `reauth.go:108-111`，落盘器 `internal/credential/credential.go:146-167` 用「同目录临时文件 + rename」，失败只 `os.Remove` 临时文件（`:152` defer），**原文件与 expiresAt 一字不动**；已有文件损坏时 `credential.go:174-187` 直接报错**不覆盖**；单测 `internal/mcpserver/reauth_internal_test.go:239-279` 断言旧内容（L270）与旧 expiresAt（L276-277）均不变 |
| 2.5 凭证面不入库 | **通过** | `.gitignore:37` 新增 `*.cookie`（C-2）；`git status --short` **空**；`ac6038b` 树内**无任何** `.cookie` / `credentials.json` / 凭证目录（`git ls-tree` 命中 0）；`JSESSIONID` 全仓命中逐条判定为**占位/示例**（`xxx` / `<redacted len=64>` / `...` / `FAKE-JSESSIONID-0001` / 文档里的 3 字节重复字符占位，见 `docs/qunar-list-cdp-gap.md:54`），**无真实凭证**；权限位：目录 `0700`（`credential.go:115` MkdirAll + `:119` Chmod，`RequiredDirMode=0o700` 见 `internal/credential/types.go:27`）、文件 `0600`（`credential.go:157` tmp.Chmod，`RequiredFileMode=0o600` 见 `types.go:25`）；C-11 拒绝加载并提示含 `chmod`（`credential.go:60-79`）；返回只回显指纹与过期时间：指纹 = sha256 前 8 位（`internal/redact/redact.go:83-85`，`FingerprintLength=8` 见 `internal/redact/types.go:23`），回报点 `reauth.go:112-118`、`internal/mcpserver/tools.go:1142-1144`；新代码**无 cookie 明文打印点**（`log./fmt.Print` + cookie 关键字交叉 grep 零命中） |
| 2.6 对外口径一字未改 | **通过（含 1 处说明）** | `git show --stat ac6038b` 的 14 个文件**不含** `internal/price/basis.go`；PRD diff 只有 2 个 hunk，**§3.2 固定文案一字未动**；两项授权变更核实通过：① `reauth_channel` 失败体放行 coverage —— `internal/mcpserver/tools.go:245` + `internal/mcpserver/schema.go:49-59`（`patternProperties ^coverage$`）；② coverage 失败条目新增**可选** `reason` —— `internal/mcpserver/types.go:140`（`omitempty`，`required` 仍是 `channel/errorType/message`）。**说明**：8 个工具里 `search_airports` / `check_channel_health` **逐字节未变**，其余 5 个只多了 `coverage.channelsFailed.items.properties.reason` 这**一个可选属性**（共享类型 `ChannelFailed` 的必然结果） |
| 2.7 PRD 回写合规 | **通过** | `git show ac6038b -- docs/spec/prd-flight-mcp.md` **只有 2 个 hunk**：§3.7.3 末段 L527（`coverage.notes[]` -> `channelsFailed[]` + `reason`）与 §7.1 L1152/L1154 两行文案；PRD **版本号仍 v1.10**（PRD:3）；**AC 子项数未变**：按 `AC-<数字>.<数字>` 去重计数，`ac6038b^` = **111**、`ac6038b` = **111**；diff 之外无别的 PRD 改动 |
| 2.8 skill 引导链路一致 | **不通过（1 个 P1 + 1 处说明）** | SKILL.md **在仓库内**（`skills/flight-price-planner/SKILL.md`，539 行），**未跳过**。步骤对得上：§7.2 L371-378（检测缺席 -> 先问用户 -> 调 `reauth_channel(channel="qunar_list")` 且不接受 cookie 参数 -> 成功重试一次并入 -> 失败照抄 §6.4 -> 不再打扰）；SP-15 L485 同样对得上；失败语义：§7.1 L363 列出 4 个 errorType，名称与实现一致。**但**：① §6.4 四行话术里 **2 行逐字已过期**（P1-1）；② §7.2 与 SP-15 **均未写**「服务拉起 CDP 浏览器 -> 用户在弹出页面登录 -> 抓 cookie 存仓库外」这三步（只在 §7.3 L386 顺带提「不在用户没同意的情况下拉起浏览器登录」） |
| 2.9 单测有效性（防自欺） | **通过** | 假 CDP 服务 = `internal/cdp/cdp_test.go:51-53`（`net.Listen` 绑 `127.0.0.1`）+ `:84`（`/json/version` 假应答）；假浏览器 = `cdp_test.go:219-231` 注入 `launcher`、`ChromePath="/fake/chrome"`（`:222`），**不会 exec 真 Chrome**；夹具全假 = `fakeCookie`（`:207`）+ `fakeCookie("JSESSIONID","FAKE-JSESSIONID-0001")`（`:260`）；**不触网**（只连 127.0.0.1）。「登录未完成 -> login_abandoned」：`cdp_test.go:307-317`（`TestRunLoginAbandoned`，断言 `errors.Is(ErrLoginAbandoned)` L311 + `KindCode=="login_abandoned"` L314）与 `reauth_internal_test.go:282-296`（`TestReauthTimeoutIsLoginAbandoned`，L290-291）。「旧凭证存在 + 新登录失败 -> 旧凭证仍完好」：`reauth_internal_test.go:239-279`（`TestReauthFailureKeepsExistingCredential`，L270 断言前后内容相同、L276-277 断言 expiresAt 不变） |

### 逐项结果的补充证据

**2.1 明细**

- 包 ok 列表（13）：`internal/apperr`、`internal/cdp`、`internal/channel`、`internal/channel/fliggy`、`internal/channel/qunar`、`internal/coverage`、`internal/credential`、`internal/geo`、`internal/httpx`、`internal/mcpserver`、`internal/price`、`internal/redact`、`internal/suggest`
- 无测试文件的包（4）：`cmd/flightmcp`、`internal/channelid`、`internal/channelset`、`internal/config`
- 新增用例名（可见于输出）：`TestRunSuccess`、`TestRunLoginStateMissing`、`TestRunLoginAbandoned`、`TestRunBrowserUnavailableWhenLaunchFails`、`TestPickPortSkipsBusyPorts`（cdp）；`TestLoadRefusesWidePermission`、`TestLoadRefusesWideDirPermission`、`TestFingerprintStable`、`TestGitignoreCoversCookieSuffix`（credential）；`TestReauthFourFailureBranches`、`TestReauthInvalidArgumentHasNoData`、`TestReauthSuccessPersistsCredential`、`TestReauthFailureKeepsExistingCredential`、`TestReauthTimeoutIsLoginAbandoned`、`TestReauthInvalidExpiresAtAndTimeout`、`TestReauthFailureBodyPassesOutputSchema`、`TestChannelHealthReportsCredentialState`（mcpserver）

**2.2 字符级比对（独立脚本，未采信 commit message）**

| errorType | PRD §3.7.3 | Go 常量 | 结果 | PRD §7.1 | 结果 |
|---|---|---|---|---|---|
| `browser_unavailable` | L522 | `reauth.go:34` | IDENTICAL | L1152 | IDENTICAL |
| `login_abandoned` | L523 | `reauth.go:36` | IDENTICAL | L1153 | IDENTICAL |
| `login_state_missing` | L524 | `reauth.go:38` | IDENTICAL | L1154 | IDENTICAL |
| `credential_store_unwritable` | L525 | `reauth.go:40` | IDENTICAL | L1155 | IDENTICAL |

**2.6 golden 快照结构化比对（old vs new，8 个工具逐个展开）**

| 工具 | schema 是否变化 | 变化内容 |
|---|---|---|
| `reauth_channel` | 变 | 新增 `data.patternProperties["^coverage$"]`（整个 coverage schema 放行） |
| `search_flights_multi_source` | 变 | 仅新增 `data.properties.coverage.properties.channelsFailed.items.properties.reason`（可选） |
| `search_flight_details` | 变 | 同上（仅 `reason`） |
| `search_cheapest_dates` | 变 | 同上（仅 `reason`） |
| `compare_itinerary_options` | 变 | 同上（仅 `reason`） |
| `suggest_itinerary_variants` | 变 | 同上（仅 `reason`） |
| `search_airports` | **未变** | - |
| `check_channel_health` | **未变** | - |

快照顶层元数据（`note` / `source` / `synthetic`）old 与 new **逐字相同**；无字段被删、无字段被改类型、无必填集变化。

## 缺陷清单（按严重度）

### P1-1 skill 侧两份文档的失败文案有 2 条与 PRD / 实现漂移

- **文件:行**：`skills/flight-price-planner/SKILL.md:317`（`browser_unavailable`）、`skills/flight-price-planner/SKILL.md:319`（`login_state_missing`）；同样两处在 `docs/spec/skill-flight-price-planner.md:320` 与 `docs/spec/skill-flight-price-planner.md:322`
- **现象**：本批把 PRD §7.1 的四行文案改成与 §3.7.3 逐字一致后，skill 侧两份文档**没跟着回写**，仍是旧文案：

  | errorType | skill 侧现有文案 | PRD §3.7.3 / 实现文案 | 首个差异位置 |
  |---|---|---|---|
  | `browser_unavailable` | 「没能拉起本地浏览器，无法完成去哪儿登录。**请检查 Chrome 是否可用**，或先看其他渠道的结果。」 | 「没能拉起本地浏览器，无法完成去哪儿登录。**请手动安装/允许 Chrome 后重试**，或先看其他渠道的结果。」 | 偏移 21 起 |
  | `login_state_missing` | 「…本次去哪儿渠道未启用。**可以再试一次。**」 | 「…本次去哪儿渠道未启用。**可以再试一次，或先看其他渠道的结果。**」 | 偏移 51 起 |

  其余两条（`login_abandoned`、`credential_store_unwritable`）skill 侧与 PRD **逐字一致**。旧文案全仓只残留在这 2 个文件；新文案在 PRD、`internal/mcpserver/reauth.go:34,38`、`internal/mcpserver/reauth_internal_test.go:101,113`。
- **为什么违反哪条口径**：违反仓库既定治理「PRD / 规格 / SKILL.md 三方共享逐字话术，**不可单侧改**」。且 SKILL.md §0 权威表（`SKILL.md:18`「冲突处理」）与规格 L21 都规定「逐字话术以规格为准」——于是 skill 会按旧话术说，而工具 `error` 字段按新话术返回，**同一次失败出现两句话**（工具话术已经是对外文案，skill 再自撰一份必然冲突）。
- **为什么不是「越权改动」**：本批派工 spec 的「不改」清单明确含 `SKILL.md` 与 `docs/spec/skill-flight-price-planner.md`（见 `docs/handoff-qunar-list-cdp-phase1.md` 硬约束节），所以这是**已知的未回写**，不是本批的越权。但结果是产物漂移，必须补。
- **建议改法（不改代码）**：PM 追加一次三方同步回写 —— `SKILL.md` §6.4 两行 + 规格 §6.4 两行改成与 PRD §3.7.3 **逐字一致**，并把规格升版（当前 v1.7，规格 L3）。SKILL.md 里那两行的来源标注「PRD §7.1 逐字」在回写后才重新成立。

### P1-2 PRD §4.0 与 §3.7.3 两处正文仍写「reauth_channel 失败体不带 data / ok 仍为 true」

- **文件:行**：`docs/spec/prd-flight-mcp.md:563`（§4.0 v1.9 失败包络带 `data` 一段）、`docs/spec/prd-flight-mcp.md:527`（§3.7.3 共同要求）
- **现象**：实现按 PM 裁定 ①（`docs/handoff-qunar-list-cdp-phase1.md:9`）做**工具级**失败（`ok=false`、失败体带 `data` 且只装 coverage）；但 PRD §4.0 L563 仍明写「`search_airports`（§4.3）、**`reauth_channel`（§4.8）**、`check_channel_health`（§4.7）的失败体**不带 `data`**」，§3.7.3 L527 仍明写「`ok` 仍为 `true`」。本批 PRD 回写范围只含 §3.7.3 **末段**（`reason` 字段）与 §7.1 四行文案，**这两处没被回写**。
- **为什么违反哪条口径**：PRD 与实现**正文互相矛盾**；且 PRD 自己的 §4.0 L563 与 §7.1 / §4.1 的 coverage 归属论述也不再自洽（§4.0 L563 自己给出的理由①就是「§7.1 的两行要求 coverage 在响应体里可观察」）。后续任何人按 PRD §4.0 读，会得出「reauth_channel 失败体不带 data」的错误结论，并据此把本次实现判成违规。
- **建议改法（不改代码）**：PM 追加 PRD 回写（可走 v1.10 澄清条目、版本号不动，与本批同风格）：① §4.0 L563 把 `reauth_channel` 从「不带 `data`」名单里摘出，并注明「四类 CDP 登录失败按 §3.7.3 为工具级失败 ⇒ `ok=false`、带 `data` 且只装 `coverage`；`InvalidArgument` 仍不带 `data`」；② §3.7.3 L527 补一句区分「**比价场景**同一批失败为渠道级失败（`ok=true`、进 `coverage.channelsFailed[]`）/ **`reauth_channel` 工具自身调用**为工具级失败（`ok=false`、带 `data`）」——实现侧已经把这条区分写进了 `internal/mcpserver/reauth.go:6-9` 的注释，PRD 侧还缺。

### P2-1 `login_state_missing` 的判定依赖「轮询观测到过登录页」，存在误分类为 `login_abandoned` 的路径

- **文件:行**：`internal/cdp/cdp.go:444-452`（`waitLogin` 里的 `sawLoginPage` 判定），默认登录页 `internal/cdp/cdp.go:45`
- **现象**：`waitLogin` 只有在轮询**观测到过** `isLoginURL` 的页面 URL（`passport.qunar.com` 或 URL 含 `login`，见 `cdp.go:465-468`）**之后**又落到含 `qunar.com` 的业务页时，才判 `login_state_missing`。但默认打开的是 `https://flight.qunar.com/`（**不含 `login`**），若用户完成登录的跳转很快、1 秒轮询没抓到中间那帧 passport 页，则 `sawLoginPage` 恒为 `false`，该场景会落到超时分支被判成 **`login_abandoned`**（`cdp.go:453-455`）。
- **为什么违反哪条口径**：PRD §3.7.3 要求四条分支「**必须可区分**」；误分类会让用户拿到「登录没有完成」的提示，而真实原因是「登录态没拿到」，两条文案（`reauth.go:36` vs `:38`）引导动作不同（前者暗示重做登录，后者提示重试一次）。
- **建议改法（不改代码）**：把「登录页走完」的判据从「观测到过登录页 URL」改成「当前页 URL 与**打开时的初始 URL** 不同且当前页含 `qunar.com`」，或把初始 URL 也纳入 `sawLoginPage` 的起点；并补一条用例：初始 URL 不含 `login`、轮询只返回业务页 -> 应为 `login_state_missing`。**注意文案不得改动**（逐字固定），只改判定。

### P2-2 两份 golden 快照内容重复，Go 测试只校验其中一份

- **文件:行**：`internal/mcpserver/testdata/golden_tool_schemas.json` 与 `testdata/golden/golden_tool_schemas.json`
- **现象**：本批两份**逐字节相同**（sha256 `25edf3dd1ae6fb17766a489e59e947f20cedba0362b53f0eb1b0f076d3b90b2f`，各 3735 行）；`ac6038b^` 时两者**也是同一个 blob**（`b6cefbf0`）—— 即重复维护是**既有结构**，本批只是同步更新了两份。
- **为什么值得报**：Go 侧只比包内那一份（`internal/mcpserver/golden_tool_schemas_test.go:116-120` 只读 `toolSchemaGoldenPath`；仓库根那份只在 `-update` 时被写，`:109-112`），**两份漂移不会让 `go test` 变红**；两份一致性只由 `scripts/verify-fixtures.sh:195` 的 sha256 比对保证，而该脚本**不在 `go test` 链路里**，仓库也没有 `.github/workflows/`（无 CI 兜底）—— 漂移要靠人手跑脚本才能发现。
- **建议改法（不删任何一份）**：把两份的一致性校验搬进 `go test`（例如在 `golden_tool_schemas_test.go` 里对两份做 sha256 比对，或让断言读两份），让漂移在常规测试入口立刻红；根因是「两份都必须手工同步」。`scripts/verify-fixtures.sh:195` 的现有比对可保留为第二道。

### P3-1 Chrome profile 父目录可被环境变量指向仓库内，运行时无拦截

- **文件:行**：`internal/config/config.go:93-94`（`FLIGHT_MCP_CHROME_PROFILE_DIR`）、`internal/cdp/cdp.go:183-194`（`makeProfileDir`）
- **现象**：默认值 `~/.config/flight-mcp/chrome-profile`（`config.go:73`）在仓库外 **OK**；但环境变量可覆盖为任意路径，`makeProfileDir` **不校验是否落在仓库内**。
- **为什么违反哪条口径**：C-10「profile **不得**落在仓库内」（PRD §3.7.4 L534）。当前只有单测断言默认路径不在仓库内（`internal/cdp/cdp_test.go:284-286`），**运行时无兜底**。
- **建议改法**：在 `makeProfileDir` 加一条「不得位于仓库根之下」的运行时断言（与 `cdp_test.go:284` 同口径）。

### P3-2 `pickPort` 探测端口与 Chrome 实际绑定之间存在 TOCTOU 窗口

- **文件:行**：`internal/cdp/cdp.go:172-177`
- **现象**：先 `net.Listen` 探空闲再 `Close`，Chrome 稍后才绑该端口；中间被抢占 -> `waitEndpoint` 超时 -> 归为 `browser_unavailable`。
- **口径判定**：**不违反** PRD §3.7.3（其触发条件本就含「或 CDP 端口起不来」），errorType 归类正确。仅作为诊断精度备注：此时给用户的提示是「没能拉起本地浏览器」，与真实原因（端口被抢占）不完全对应。**修法不得改文案**（逐字固定），只能改 `error` 内部文本或日志。

### 备注（不计入缺陷）

- `internal/mcpserver/reauth.go:156-158` 的兜底：四类之外的 errorType 一律按 `login_abandoned` 文案呈现。分类上属"如实呈现登录未完成"，可接受；若后续新增第 5 类失败，此兜底会掩盖它。建议后续若扩类时同步改兜底。
- 本批实现把 `check_channel_health` 对 B 类渠道的凭证状态从「恒为未登录」改为**按本地凭证文件真实回填**（`internal/mcpserver/tools.go:1127-1155`），属 PRD §4.7 的应有行为，且 `check_channel_health` 的出参 schema **逐字节未变**（字段本已存在，只是开始填值）。不构成对外 schema 变更。

## 未能判定 / 需 owner 配合的项

1. **端到端人工登录**（真 Chrome 弹窗 + 真实 JSESSIONID 抓取 + 真落盘 + 真重试比价）：本轮**无法判定**，派工明确不做（§4 不做端到端人工登录）。其中 **P2-1 的误分类路径只有在真实跳转节奏下才会暴露**，建议 owner 配合一轮真机登录时重点观察 `login_state_missing` 与 `login_abandoned` 的分界。
2. **`credential_store_unwritable` 的真机触发**（目录权限不足 / 磁盘满 / 路径被占用）：单测只覆盖了注入式 Save 失败路径（`internal/mcpserver/reauth_internal_test.go:116-119`），**真实文件系统故障下的行为未验证**。需 owner 配合一次「把凭证目录 chmod 成不可写再跑 reauth」的复跑。
3. **`check_channel_health` 在真实 `~/.config/flight-mcp/credentials.json` 存在时的回填**：单测用临时目录构造，真实路径下的行为（含 C-11 权限过宽时 `lastError` 的措辞）未真机验证。
4. **CDP 端口顺延上限 10 个 + 真实 Chrome 对 `--remote-debugging-address=127.0.0.1` 的支持度**（部分平台该 flag 不生效）：单测只覆盖假 CDP 服务与假 launcher，**真 Chrome 未启动过**，无法判定该 flag 在目标机器上是否真的把端口绑到回环（这是 C-9 的运行时根基，虽有 `--remote-debugging-address=127.0.0.1` 参数 + 单测断言 `cdp_test.go:276-278`）。
5. **归档目录 `flight-mcp-archive/` 未读取**（按归档目录凭证红线），故「归档内是否存在真实凭证」**不在本轮结论范围内**；本轮结论只覆盖仓库内。
6. **三方共享逐字话术的完整历史一致性**：本轮只核对了本批涉及的 4 条失败文案与 PRD §3.7.3 / §7.1；未对 SKILL.md / 规格全文与 PRD 做一次全量逐字比对（预算约束）。

## 复核过程与边界声明

- **只读复核**：未修改任何被复核代码，未合并、未改分支、未提交、未改版本号、未新增渠道。
- **未触网 / 未启动真浏览器 / 未做人工登录**：全部验证在 `git archive ac6038b` 的干净检出内完成；单测用假 CDP 服务（`internal/cdp/cdp_test.go:51`）与注入式 launcher。
- **本轮唯一的文件系统写入 = 本报告文件**（`docs/item22-phase1-review-report.md`）；`git status --short` 在写报告**之前**为空（写报告后只会多这一个未跟踪文件）。
- **未做**：`qunar_list` 适配器、Bella 签名 sidecar（第 2 期）、真实上游调用。

## 实际模型调用次数

**26 次**（预算 60，未超；含最后写入本报告的那一次调用；worker_done 消息发送另计 1 次 = 27）。

超出原因：无。本轮所有多步比对都收敛到 4 个一次性脚本（PRD/Go 文案逐字比对、golden 结构化 diff、SKILL.md 与规格文案比对、树级凭证关键字扫描），未因返工产生额外调用。
