# flight-mcp 交接文档 · 第一批 → 第二批

> 写给**接手第二批的会话/实施者**。上下文交接用，**不是口径来源** —— 口径权威仍是 PRD v1.8（`docs/spec/prd-flight-mcp.md`）与 skill 规格 v1.5（`docs/spec/skill-flight-price-planner.md`）。
> PRD v1.8 = v1.7 + §4.1 的 `channelsSkipped.reason` 枚举补第四个值 `malformed_credential`（`2f23f2b`，产品补的，**只补列举、未改口径**）；除这一处外 v1.8 与 v1.7 一致。
> 仓库：`/Users/liyang129/code/flight-mcp`（共享工作区，四方共用 `main`）。写于 2026-12-05。

---

## 0. 一句话状态

第一批（`internal/suggest` 建议层 + L0 tag 解除 + `httpx.Options.Transport`）**代码已写完、测试全绿，但只读评审查出 3 个阻断项** ⇒ **暂不入库**，修复 worker 在跑；第二批（渠道适配器）已并行开工。

---

## 1. 已提交的 commit（第一批之前）

| commit | 内容 |
|---|---|
| `345f8df` | Step 0 骨架：`go.mod`（go 1.25.0 + toolchain）、`cmd/flightmcp/main.go`、10 个内部包、8 个工具壳 |
| `c0bcc93` | Step 1 六包 + 夹具（`apperr` / `coverage` / `price` / `httpx` / `channel` / `geo` / `redact` / `suggest` 骨架 / `credential`） |
| `420999b` | 契约对齐：对外 `needsUserConfirm`（Go 字段名保留 `NeedsUserConfirmation`）、`durationKnown`、`Suggestion.Costs` / `Cost` |
| `1076a5b` / `b0d1df0` | skill 定稿（`b0d1df0` = §10 第 2 条补回产品要求的半句，逐字 byte-identical） |
| `cdcbd69` | D17 首段：`classifyTransport` 把**渠道级单次请求超时**判成 `ErrChannelUnavailable`（对外 `ChannelUnavailable`） |
| `f53e035` | D17 补段：`contextError`（该渠道连同重试与退避超过自身预算）→ `ErrChannelUnavailable`；**`httpx` 自此不再产出 `ErrTimeout`**；`internal/coverage` 新增 `ReasonMalformedCredential`（凭证格式非法 → `channelsSkipped`，诊断 `CredentialExpired`）+ `Skipped.ErrorType` 注释 |
| `7d449b0` | D18 注释更正：渠道级兜底预算**不得低于**工具级 15 秒（相等即可），取值 15s 不变 |
| `f3e4c44` | `SKILL.md` §0 指针：PRD v1.7 / 规格 v1.5（只改两行） |
| `2e785e2` | 补 `apperr.ErrorTypeAllChannelsUnavailable = "AllChannelsUnavailable"`（整体级判定，由聚合层翻译，不由 `KindCode` 产生） |

> `f53e035` 连带带入了实施 worker 在同一文件（`internal/httpx/client.go`）上的 `Options.Transport` 改动 —— 前向提交、没改历史，已报 PM 并被认可。

---

## 2. 第一批：19 个导出符号（`internal/suggest`）

**状态：实现完成、未入库**（工作区里有实现，评审有阻断项，见第 3 节）。

| 类别 | 符号（签名） |
|---|---|
| 类型 | `Option`、`Delta`、`LegMetrics`、`OptionPrice`、`PricedOption`、`DayQuote`、`DateWindowResult`（`Cost` / `Suggestion.Costs` 已由 `420999b` 落地） |
| 函数 | `MeasureLegs(legs []Leg) LegMetrics`、`PriceOption(idx PriceIndex, opt Option) PricedOption`、`Judge(cfg Config, baseline, candidate Option) (Suggestion, Delta)`、`GenerateCandidates(cfg Config, baseline Option, idx PriceIndex) []Suggestion`、`NewPriceIndex(entries []IndexEntry) PriceIndex`、`WindowDates(startDate string, days int) ([]string, error)`、`PickCheapestDates(days []DayQuote) DateWindowResult`、`AnchorWindow(anchor time.Time) []string` |
| 常量 | `PriceModeSumOfLegLowest = "sum_of_leg_lowest"`、`DayStatusCovered = "covered"`、`DayStatusNotCovered = "not_covered"` |
| 访问器 | `func (p PriceIndex) Entries() []IndexEntry` |

另已有 `Config` / `DefaultConfig()` / `Default*` 阈值常量 / `Rule*`（R-1..R-10）/ `Leg` / `IndexEntry` / `PriceIndex` / `Violation` / `Suggestion` / `Engine`（遗留未用）。

**tag**：`internal/suggest/{ac7,ac8,ac10}_pending_l0_test.go` 的 `//go:build l0_pending` **已解除**（这三个文件是测试侧写的，**不要改它们的断言**，只可改文件头那段已过期的「为什么带 build tag」说明）。

---

## 3. 只读评审结论（对照 PRD §5.2 阈值表 / §4.4 / §4.5 / §3.2 comparable / 确定性 / 凭证零明文）

**逐项**：① 19 个符号齐全、签名与测试侧期望逐项一致 ✓；② R-1..R-10 取值与 PRD §5.2 全部一致、判定只读 `Config`、无自写魔法数 ✓（唯一偏差见可选 9）；③ comparable 走 `price.EvaluateComparable`（唯一公式源），未另写 ✓；④ 取价模式 `sum_of_leg_lowest` 与缺价处理（`LegsWithoutPrice` + `Comparable=false`，不整体失败）✓，但 `totalDurationMin` 的未知语义有问题（见阻断 3 / 应改 5 / 应改 7）；⑤ 确定性：全包**无** `time.Now()` / `rand`，map 遍历已排序，排序用 `SliceStable` + 全序 tie-break ✓；⑥ 无 `panic` / TODO / 空实现，但有死分支（应改 6）与不回填（应改 5）；⑦ 安全：全包无 cookie / JSESSIONID / 手机号 / 签名材料 ✓；⑧ 档位字段名（`needsUserConfirm` / `durationKnown` / `costs`）与 PRD §5.3 §5.5、AC-8.9 一致 ✓，但**取值来源**有问题。

### 3.1 阻断项（必须修完才能入库）

1. **`GenerateCandidates` 产出的候选 100% `meetsConstraints=false`**（`candidates.go:148-154,183-190`、`:95`）：reorder / date_shift 候选构造 `Option` 时**从未设置 `DurationKnown`**（默认 false），`priceCandidate` 原样透传 ⇒ 每个候选都撞 R-10。实测 4 个候选全带 R-10。依据 PRD §5.5 / AC-8.1 / AC-8.14（`durationKnown` 是档位判定的唯一依据；拿到真实时刻即可自动采纳）。**建议**：`DurationKnown` 由**取价结果**推导（各段索引条目是否都有真实时长），不沿用调用方 flag。
2. **add_transfer 候选把 `DurationKnown` 硬编码 false**（`candidates.go:222`、`price.go:38-64`），注释称「中转时长不可核验」⇒ owner 示例①（加中转站省 500 元）永远无法 `meetsConstraints=true`。实测 8 个加中转候选全 `meets=false`、violations 含 R-1+R-10。依据 PRD §5.6 示例①（`meetsConstraints=true, saving=500, extraDurationMin=180`）、§5.4。**建议**：中转时长从索引条目的 `DurationMin` 差值推出并回填 `DurationKnown`。
3. **`durationKnown=false` 时仍在算时长差并写进 `Costs`**（`judge.go:28,226-241` + `types.go:144`）：国际线形态实测输出 `durationDeltaMin:-1440`、文案「总时长较基准少 1440 分钟」—— **凭空断言时长差**。依据 PRD §5.5（首批国际线不得输出含时长代价的断言）、AC-9.7、skill 规格 SP-10 / §5（`totalDurationMin` 为 null → 写「未知」，不得填 0 或猜）。**建议**：`DurationKnown=false` 时不产出 `duration_added` 代价，`durationDeltaMin` 表达为「未知」（`*int`）。

### 3.2 应改

4. **加中转站候选恒被淘汰**（`candidates.go:235-245` + `:85` 按段下标寻址）：`insertTransferLeg` 把一段拆两段后，新段在价格索引里没有对应 `LegIndex`（索引按段序号寻址）⇒ 实测 2 段基线 + 2 段索引 → 候选数 0。**建议**：索引寻址改为按 `(dep, arr, date)`，或让候选携带「段 → 条目」映射。
5. **`PriceOption` 不回填各段/总时长、不推导 `DurationKnown`**（`price.go:38-64`）：索引条目 `DurationMin=600`，返回的 `PricedOption` 仍是 `DurationMin=0 / DurationKnown=false`。依据 PRD §4.5。
6. **R-5 的「每城停留 ≥ 12 小时」分支不可达**（`judge.go:87-102`）：读 `Leg.StayHours`，但包内**没有任何代码写它**；且 `Leg.StayHours`（小时）与 `LegMetrics.NightsPerCity`（夜）两套口径混用。依据 PRD §5.2 R-5 `minStayHours=12`。**建议**：由候选生成写入 `StayHours`，或删掉该分支并注明 R-5 以夜数口径实现。
7. **`Suggestion.DurationMin` / `Leg.DurationMin` 用 `int`，序列出 `0` 而不是 `null`**（`types.go:144,89`，与同文件 143 行注释自相矛盾）。依据 PRD §4.5、skill 规格 §5。**建议**：改 `*int`（`mcpserver.SuggestedVariant.TotalDurationMin` 已是 `*int`，可直接对齐）。
8. **`GenerateCandidates` 丢弃了 `Judge` 返回的 `Delta`**（`candidates.go:65`，`sugg, _ :=`）：工具层拿不到 `delta.{orderChanged, nightsPerCity, totalDays}`。依据 PRD §4.5 §4.6、AC-8.3。

### 3.3 可选

9. `maxPermutationCities = 5`（`candidates.go:23`）放行到 7 个停靠点，PRD §4.6 写的是 `cities.length ≤ 6`（差 1）。
10. 无候选数上限（`candidates.go:51`），PRD §4.6 的 `maxCandidates` / 「取前 N 个」未实现（可留给工具层裁剪）。
11. `Config` 缺 `requireSameCountrySet` / `keepFirstLastCity` / `allowOrderChange` / `allowExtraStopCity` 开关（PRD §4.6 constraints 入参、§5.2「阈值可被 skill 按用户偏好覆盖」）。
12. `withDefaults` 把 0 当「用默认」（`judge.go:178-201`）⇒ `minSavingYuan=0`（接受任何降价）、`maxDateShiftDays=0`（禁止平移）配不出来。
13. R-5 只判「不减少」不判「不变」（`judge.go:76-86`，PRD §5.3 要求逐项相等），且只遍历基准城市、候选新增城市不检查。

---

## 4. 已裁口径速查（照此实现，别再讨论）

| 口径 | 结论 | 落地位置 |
|---|---|---|
| **D17 超时归属** | `Timeout` **只用于整体超时**（`ok=false`）；**渠道级**任何超时（单次请求超时、该渠道重试+退避超自身预算）→ `ChannelUnavailable`，进 `channelsFailed`，其余渠道照常、整体 `ok=true` | `cdcbd69` / `f53e035` |
| **D18 预算方向** | 渠道级兜底预算**不得低于**工具级 15 秒，**相等即可**（聚合层 deadline 起算更早、先到 ⇒ 整体 `Timeout` 可达；低于它 ⇒ 整体退化成 `AllChannelsUnavailable` ⇒ `Timeout` 成永不出现的枚举值） | `7d449b0`（取值 15s 不变） |
| **凭证格式非法** | 本地判定、**不触网** ⇒ 落 `channelsSkipped`（reason=`malformed_credential`），诊断 `errorType=CredentialExpired`，**不新增对外 errorType**（不触网 ⇒ 不在 queried ⇒ 按 AC-5.9 ① 不能进 failed） | `f53e035`（李阳已批准） |
| **整体超时的产出点** | `httpx` 不产出 `ErrTimeout` ⇒ 对外 `Timeout` 的**唯一**产出点是聚合层；判定用**聚合层自己的 ctx 状态**，不从渠道错误反推 | 方案 v7 §10.1（第三批实现） |
| **工具级耗尽的两种边界** | 已有渠道结果 → `ok=true`、未完成渠道按渠道级失败进 `channelsFailed`（`ChannelUnavailable`，cause=整体预算耗尽）；一个结果都没有 → `ok=false` + `Timeout` + 四集合全空 | 方案 v7 §10.1 |
| **不变式落点** | 「渠道级失败集合里不得出现 `Timeout`」落在**聚合层**，**不在 `coverage.Build` 加硬校验** | 与测试侧已对齐 |
| **可测断言边界清单** | **26 行 v3**（第 12/13/15/18/20 行按 PRD v1.8 修正 + 新增第 26 行「整体超时」），已交产品复核 | `docs/boundary-list.md` |
| **`totalDurationMin`** | 拿不到时刻出 **`null`** 不是 `0`；规则原文在 PRD **§7.6 与 §4.5**（不是 §7.5） | 方案 v7 |
| **PRD §4.1 reason 枚举** | 第四个值 `malformed_credential` **已由产品补上**（PRD v1.8，`2f23f2b`）—— 只补列举、未改口径 | `2f23f2b` |

---

## 5. 下一批要做的事

### 5.1 第一批收尾（先做这个）

1. 修完第 3.1 节的 3 个阻断项（第 3.2 节 4 条建议同批修掉；第 3.3 节可选）。
2. 回归：`go build ./...` + `go test -count=1 ./...` 全绿（**测试侧那 6 个未跟踪 `*_test.go` 不属于我们，不要 `git add`**）。
3. 提交：**一个** commit 带 `internal/suggest/*`（新文件 + `types.go` + 三处 tag 解除 + 文件头说明），**显式路径 add**，`git diff --cached --name-only` 自查；不要带测试侧文件、不要带别人的在途改动。
4. 把 `go doc -all ./internal/suggest` 的导出符号清单发给李阳-项目经理与老大-测试。

### 5.2 第二批（方案 Step 2 + Step 3，进行中）

- **Step 2 去哪儿低价适配器**（`qunar_lowprice`）：`suggest` + `getAsyncPrice` + **批量上限 25** + `all_airports`；事实源 `reference/channel-facts.yaml` + `reference/python/` + `docs/qunar-flight-feasibility.md`；离线契约测试用假上游（`httpx.Options.Transport`）。
- **Step 3 飞猪国内适配器**（`fliggy_domestic`）+ **钉死含税口径**：`docs/fliggy-price-basis.md` 写清 `price` / `ticketPrice` / `buildPrice` 的关系与含税结论（**未实测确证就写「未确证」+ 验证方法**）+ `internal/price` 单一常量 + 可切换契约测试。
- 共同硬要求：只对 5xx / 网络错误 / 超时退避重试**恰好 2 次**；4xx / 限流 / 人机验证**不重试**；渠道内并发 1、渠道间 ≥ 2；错误分类按 PRD §4.0（`code=8`/登录页 HTML → `CredentialExpired`；`code=7`/`10004`/滑块/x5 → `ChallengeRequired`；`code=-1`/`1999` → `ChannelUnavailable` 细分 `signature_failed`；`-50` → `ChannelUnavailable` 细分 `upstream_param_error`；**风控优先**；429 → `RateLimited` 带 `retryAfterSec`）；`ErrUpstreamChanged` 不许静默变空结果；**真实上游冒烟由人手动触发**，worker 只交命令。

### 5.3 第三批（第二批落地即起，不用等 PM 点头）

方案 Step 4–6：**聚合层 + `internal/mcpserver` 出参填充**（L4 golden 的前置，不留尾部）。必须实现方案 v7 **§10.1** 的聚合层超时规则（`Timeout` 的唯一产出点）。

---

## 6. 共享工作区纪律与踩过的坑（务必照做）

- **不许改历史**：不 `reset` / `checkout --` / `stash` / `rebase` / 回退任何已入库的提交；提交裹夹了只能在最上面追加一个修正 commit 并**立刻报 PM**。
- **提交**：显式路径 `git add`；**禁 `git add -A` / 整目录 add / `git commit -a`**；提交前 `git diff --cached --name-only` **和** `git status --porcelain` 各查一次（后者防把测试侧的未跟踪文件裹进去）。
- **同一个文件被两方同时改**（本轮 `internal/httpx/client.go` 就是）：处置原则 = **实现与它的断言必须同一个 commit 才自洽**，否则主干会红；连带带入要在提交信息里写明并报 PM。
- **口径拿不准就停手问**，不要自己定；任何一处改了定义（字段名 / 枚举 / 公式）先回写方案与 PRD，再动代码。
- **凭证零明文**：真实 cookie / JSESSIONID / 手机号 / 签名材料不入库、不进日志、不进夹具、不进错误文本；仓库里只有假值。
- **`go doc -all` 是导出符号清单的机器事实源**；`gofmt -l` 全仓有 6 个文件在 HEAD 就未格式化 —— **别为新增行去 `gofmt -w` 整文件**，按 `gofmt -d` 的建议手工对齐新增行即可。
- **`go doc` 包级摘要会折叠 const 块**（显示成 `const X = ... ...`），逐个符号查 `go doc <pkg> <Sym>` 才准。
- **测试侧的未跟踪文件不碰、不 add、不改**；`l0_pending` tag **由研发解**，解完自己先跑通再交。
