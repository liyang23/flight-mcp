# flight-mcp 交接文档 · 第一批 → 第二批 → 第三批

> 写给**接手的会话/实施者**。上下文交接用，**不是口径来源** —— 口径权威仍是 PRD v1.8（`docs/spec/prd-flight-mcp.md`）与 skill 规格 v1.5（`docs/spec/skill-flight-price-planner.md`）。
> PRD v1.8 = v1.7 + §4.1 的 `channelsSkipped.reason` 枚举补第四个值 `malformed_credential`（`2f23f2b`，产品补的，**只补列举、未改口径**）；除这一处外 v1.8 与 v1.7 一致。
> 仓库：`/Users/liyang129/code/flight-mcp`（共享工作区，四方共用 `main`）。写于 2026-12-05，**2026-12-06 更新**（第一批已入库收口）。

---

## 0. 一句话状态（2026-12-06）

**第一批（`internal/suggest` 建议层 + L0 tag 解除）已入库并收口**（`7e499ef`；守门位两个文件由李阳另提 `c500ec7`）⇒ 干净 clone 实测 `internal/suggest` 59 PASS、`internal/mcpserver` 6 PASS，`go build` / `go vet` 全 ok。
**第二批**去哪儿 `763cdef`、飞猪 `c5bbc79` 已入库；飞猪的 **buildPrice 回退改两级**在途（PM 已裁定）。
**第三批**（聚合层 + `internal/mcpserver` 出参填充）等 **PM 给出参映射 spec** 再开工（spec 要含 `needsUserConfirm` / `durationKnown` 两个对外字段、`segments[].durationMin` 出 null、option 的 leg 不带时长）。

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

**状态：已入库（`7e499ef`）** —— 评审的 3 个阻断 + 应改项已全部修完（收口结果见 3.4 节）；导出符号清单见 item 5。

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

### 3.4 收口结果（2026-12-06，已入库 `7e499ef`）

| # | 评审项 | 收口做法 |
|---|---|---|
| 阻断① | 候选 100% `meetsConstraints=false` | `candidates.go` 的 `priceCandidate` 改走 `PriceOption` 这条取价路径，**`DurationKnown` 由取价结果推导**（每一段都在价格索引里命中带真实时长的条目才算已知）；不再沿用调用方 flag，也不按候选类型分叉。基准自己的 flag 只用于基准 |
| 阻断② | add_transfer 硬编码 `DurationKnown=false` | 候选不再自带该 flag；**中转停留 = 拆分两段时长之和 − 直飞那一段时长**（直飞那条按 `dep/arr/date` 寻址）；算不出来（直飞条目缺失 / 段数不成对 / 时长为 0）才是推导出来的未知。owner 示例①现 `meetsConstraints=true`、saving 500、extraDurationMin 180、violations 空 |
| 阻断③ | 时长未知仍算时长差（曾输出 `-1440`） | 候选或基准任一拿不到真实时刻 ⇒ `durationDeltaMin` 与 `Delta.DurationMin` **出 `nil`**、不产出 `duration_added` 代价、R-2 按不通过、R-10 不自动采纳；**价格差照算**（省多少钱不需要知道时刻） |
| 应改 4 | 加中转站候选恒被淘汰 | 索引寻址改为按 `(dep, arr, date)`，候选携带「段 → 条目」映射 |
| 应改 5 | `PriceOption` 不回填时长/不推导 `DurationKnown` | 已回填；**闸门顺序先闸门后塞指针**（`price.go`：`entry.DurationMin <= 0` ⇒ 该段 `nil` + `DurationKnown=false`，再 `d := …; legs[i].DurationMin = &d`；末尾 `!DurationKnown ⇒ DurationMin = 0`），**顺序不许改回去** |
| 应改 6 | R-5 分支不可达 | `Leg.StayHours` 已删；R-5 按**停留夜数**折算（PRD 未写死公式，已发产品确认是否补半句） |
| 应改 7 | 三个时长字段用 `int` | `Suggestion.DurationMin` / `Leg.DurationMin` / **`Suggestion.DurationDeltaMin`** 三个都改 `*int`（第三个是测试侧纠正我的漏列）。**`Option.DurationMin` / `IndexEntry.DurationMin` 保持 `int`**（0 = 没有真实时长的哨兵，只作内部取价输入、不对外序列化） |
| 应改 8 | 丢弃 `Judge` 返回的 `Delta` | 已回填（`Suggestion.Delta`） |
| 可选 9 | `maxPermutationCities = 5` 放行到 7 个停靠点 | 收成 **4**（读法见 4 节「cities.length」行）：`cities.length` 指**整条城市序列**（入参名）⇒ 中间城市 ≤ 4，是唯一不违反 PRD 括注「排列数 ≤ 120」的读法（整条 6 城 ⇒ 4! = 24；读成中间城市 ≤ 6 ⇒ 720 > 120）。**待产品确认** |
| 可选 10–13 | 候选数上限 / `Config` 开关 / `withDefaults` / R-5 判定 | 已实现：`Config.MaxCandidates`（默认 6）/ `RequireSameCountrySet` / `KeepFirstLastCity` / `AllowOrderChange` / `AllowExtraStopCity` / `DefaultMaxCandidates` |

**新增自测**：`judge_step1_test.go` 22 条 `TestStep1_*`（含「已知 0 保持 0」「未知永不断言 0」「leg 时长指针逐字照抄」）。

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
| **飞猪 `buildPrice`** | **不作对外 `totalPrice`** —— 价格回退按 PRD **两级**（`price` → `ticketPrice`；两个都缺 ⇒ 该条目不出现，**§3.2 第 211 行 + §4.1 第 610 行**，不是 §4.3）；`buildPrice` 只作**独立字段**透出、**不参与排序**（AC-2.3 不变）、注明「不含附加费，不可用于跨渠道比价」。依据 AC-2.3 逐字（要当 `totalPrice` 就是口径变更 ⇒ 走 PRD v1.9） | PM 裁定 `msg_bdaa7a197254`，研发侧在途 |
| **对外时长字段** | **逐段**时长本来就有：`Quote.Segments[].Segment.DurationMin *int`（`internal/mcpserver/types.go:80`）；**option 的 leg（`ItineraryLeg`）不另加 `durationMin`** —— PRD §7.6 新增禁令「对外响应不得在 option 的 leg 上另加 `durationMin`」。**PRD 没写的对外字段 = 口径变更（版本号 +1），不许顺手加** | 老四更正 `msg_c8b72b4615eb` + PRD `d1a8193` |
| **「未知」的判据** | **只认 `durationKnown`，不认「数值是不是 0」**；0 既是合法真实时长（PRD 第 771 行示例 `delta.durationMin: 0` = 调顺序不增加总时长，**保持 0**），又被内部层当「无时长信息」 | PRD §7.6 + §3.2（`d1a8193` 补列举） |
| **`cities.length ≤ 6` 的读法** | 指**整条行程的城市序列长度**（`cities` 是入参名）⇒ 中间城市 ≤ 4 ⇒ `maxPermutationCities = 4`；唯一不违反 PRD 括注「排列数 ≤ 120」的读法。**待产品确认** | 研发裁定（依据 PRD 字面），已发老四 |
| **真实上游冒烟** | **授权不由 PM 批**，挂给 owner 点头（item 5 + 李阳另挂的 item）；未点头前**不打真实上游**，先按 PRD §11 Q10 把 `priceBasis` 常量契约测试写好 | PM `msg_bdaa7a197254` |
| **`*int` 改造的个数** | **三个**（`Suggestion.DurationMin` / `Leg.DurationMin` / `Suggestion.DurationDeltaMin`），不是我最初说的两个 —— 第三个是测试侧纠正的 | 测试侧 `msg_19f288fc1f17` |

---

## 5. 下一批要做的事

### 5.1 第一批收尾（**已完成**，2026-12-06）

1. ✅ 3 个阻断 + 5 条应改 + 5 条可选全部修完（做法见 3.4 节）。
2. ✅ 回归：`go build ./...` + `go vet ./...` + `go test ./... -count=1` 十三个包全 ok（`internal/suggest` 59 条：6 阈值 + 29 三个 `ac*` L0 + 2 测试侧守门位 + 22 研发 `TestStep1_*`）；`gofmt -l .` 为空。
3. ✅ 提交：**一个** commit `7e499ef`，10 个文件、**显式路径 add**；带上了测试侧 3 个已跟踪 `ac*_pending_l0_test.go`（解 tag + 适配 `*int`）以保 HEAD 绿，提交信息注明不算研发产出；**不含** `ac8_candidates_l0_test.go` 与 `internal/mcpserver/mcpserver_l2_durationnull_test.go`（测试侧文件，由李阳另提 `c500ec7`）。
4. ✅ `go doc -all ./internal/suggest` 导出符号清单已交李阳、老大-测试与 item 5。

### 5.2 第二批（方案 Step 2 + Step 3）

- **Step 2 去哪儿低价适配器**（`qunar_lowprice`）：**已入库 `763cdef`**（4 文件）。
- **Step 3 飞猪国内适配器**（`fliggy_domestic`）+ **钉死含税口径**：**已入库 `c5bbc79`**（7 文件：适配器 5 + `docs/fliggy-price-basis.md` + `internal/price/basis_fliggy_step3_test.go`）；`priceBasis = tax_unknown`（**未实测确证** ⇒ 结论写「未知」+ 验证方法 V1–V3 + 未确证清单 F1–F4）；对外固定文案逐字用 PRD §3.2 原文；「comparable 只由公式自动得出」（`price.EvaluateComparable`），`price.Quote` 上**不存在 comparable 字段**（反射断言锁住，防第二处赋值路径）。
- **在途**：buildPrice 回退改**两级**（PM 裁定，见 4 节）；同时核对 PRD **§3.2 第 211 行 + §4.1 第 610 行**「缺价即该条目不出现」在下游有没有落实。
- 共同硬要求：只对 5xx / 网络错误 / 超时退避重试**恰好 2 次**；4xx / 限流 / 人机验证**不重试**；渠道内并发 1、渠道间 ≥ 2；错误分类按 PRD §4.0（`code=8`/登录页 HTML → `CredentialExpired`；`code=7`/`10004`/滑块/x5 → `ChallengeRequired`；`code=-1`/`1999` → `ChannelUnavailable` 细分 `signature_failed`；`-50` → `ChannelUnavailable` 细分 `upstream_param_error`；**风控优先**；429 → `RateLimited` 带 `retryAfterSec`）；`ErrUpstreamChanged` 不许静默变空结果；**真实上游冒烟由人手动触发且需 owner 授权**，worker 只交命令。

### 5.3 第三批（**等 PM 给出参映射 spec** 再开工）

方案 Step 4–6：**聚合层 + `internal/mcpserver` 出参填充**（L4 golden 的前置，不留尾部）。必须实现方案 **§10.1** 的聚合层超时规则（`Timeout` 的唯一产出点，构造时**显式带 `apperr.ClassTimeout`**）。

**开工前要拿到的 spec / 已定的口径**：
- PM 的**出参映射 spec**：含 `needsUserConfirm` / `durationKnown` 两个对外字段、`segments[].durationMin` 出 `null`、option 的 leg 不带时长；
- 「未知」三条判定口径（方案 §10.1）：① 判未知只认 `durationKnown`；② per-leg 未知 → `null`（**照抄域层指针，不许用 `durationKnown==false` 反推 0**；**option 的 leg 不加字段**）；③ `Option.DurationMin` / `IndexEntry.DurationMin` 保持 `int`，**出参层碰到这类 `0` 必须翻译成 `null` + `durationKnown=false`**；
- 排序 `nil` 显式排末尾，不许用 `0` / `-1` 顶替；`durationKnown == false` 时不许出现任何「差 0 分钟 / 与基准持平」的表述。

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
- **通信纪律（李阳，因 token 实测）**：三方信件一律**「一行结论 + 指针」，正文 ≤200 字**，细节指到文件 / 行号 / sha，长报告进 item。理由：一封长信在三方链路上被计费 5–6 次（写一次、进对方上下文一次、之后每轮重放），本轮重放倍数 30–57x。
- **报数字要说清是「工作树」还是「干净检出」**：守门位入库前，干净检出是 57 条、工作树 59 条 —— 两者不是一回事。
- **⚠ 2026-12-06 的一次裹夹（已按纪律处理，未改历史）**：我提交交接文档 `docs/handoff-batch2.md` 时，飞猪 worker **自己 `git add` 过**、仍留在暂存区的 4 个文件（`internal/channel/fliggy/{search.go,fliggy.go,fliggy_contract_test.go}` + `docs/fliggy-price-basis.md`）被我一起提交进 `7ccb3e8` —— 那个 commit message 只写了交接文档。**内容完整、测试全绿**（`internal/channel/fliggy` ok）；按纪律**不 amend / 不 reset / 不 rebase**，在顶上追加修正 commit（本笔）留痕，并已报 PM。**教训**：共享工作区里**暂存区不是「我独占的」**；提交前 `git diff --cached --name-only` 的输出要**逐行核**（哪些是我 add 的、哪些是别人留下的），不能只看「有没有意外文件」。
