# 补 `tax_excluded` 收口批次的 P2 两处 + PM 裁定要补的 P3 —— 修复报告

- 执行者：worker `ctx_5c4b26a3fa50` 派工（task `task_5c62e2e4d1e3`）
- 工作树：`/Users/liyang129/orca/workspaces/flight-mcp/sandperch`｜分支 `feature/qunar-list-adapter`
- 复核报告（本轮依据）：`/tmp/fm-item23-taxexcluded-review/report.md`
- **模式**：只改注释 / 文档文字 / 夹具说明文字。**零 Go 逻辑改动、零 commit、零 stash / checkout / reset、零 HTTP、零登录、零读凭证目录。**

---

## 0. 基线核对（开工第一件事）

| 项 | 派工信给的基线 | 实测 | 结论 |
|---|---|---|---|
| `git rev-parse HEAD` | `f1ca34cbf7e50e13be005f0def8826a0ec38f4ae` | `f1ca34cbf7e50e13be005f0def8826a0ec38f4ae` | ✅ 一致 |
| `git status --porcelain \| md5` | `6f08d52d4fbfcc433b6d199c63bb1671` | `6f08d52d4fbfcc433b6d199c63bb1671` | ✅ 一致 |
| 改动文件数 | 15 | 15 | ✅ 一致 |

**收尾自证**：HEAD 仍是 `f1ca34c`（**未 commit**）；改动文件数由 15 → **18**（新增 `internal/qunarlist/parse.go` + 两份 `golden_merged_sorted.json`，均因本轮任务新增）；**无未跟踪文件**。

**改动隔离自证**：开工时把工作树整份复制到 `/tmp/fm-item23-mut-49371/`（**改动前快照**，不含 `.git`）。收尾对两棵树做全仓递归 diff：

```
Files /tmp/fm-item23-mut-49371/docs/qunar-list-price-basis.md and ./docs/qunar-list-price-basis.md differ
Files /tmp/fm-item23-mut-49371/internal/price/testdata/golden_merged_sorted.json and ./internal/price/testdata/golden_merged_sorted.json differ
Files /tmp/fm-item23-mut-49371/internal/qunarlist/parse.go and ./internal/qunarlist/parse.go differ
Files /tmp/fm-item23-mut-49371/testdata/golden/golden_merged_sorted.json and ./testdata/golden/golden_merged_sorted.json differ
```

⇒ **本轮只动了这 4 个文件**，无夹带。

**禁碰文件逐个核过（与我改动前的快照逐字节相同 ⇒ 我没碰）**：

| 文件 | 结果 |
|---|---|
| `docs/spec/skill-flight-price-planner.md`（规格） | ✅ 未改 |
| `skills/flight-price-planner/SKILL.md` | ✅ 未改 |
| `docs/spec/prd-flight-mcp.md`（PRD） | ✅ 未改 |
| `docs/progress-log.md`（台账） | ✅ 未改 |
| `internal/price/basis.go`（常量表与 note） | ✅ 未改 |

⇒ 另一个 worker 正在做的「规格 vs SKILL.md 逐字比对」**未受影响**（本轮只在 `docs/qunar-list-price-basis.md` 与两份 golden 夹具里写文字；golden 夹具不参与 L4 五节基准）。

---

## ① 逐条对照 2.1 – 2.6

### 2.1【P2-1】`internal/qunarlist/parse.go` 注释与新口径矛盾 —— ✅ 已改（3 处，**只改注释**）

| # | 位置 | 改前 | 改后 |
|---|---|---|---|
| 1 | `internal/qunarlist/parse.go:358` | `两个价格键（**151/151** 条上两者取值完全相同、纯数字串）` | `两个价格键（**153/153** 条上两者取值完全相同、纯数字串）` |
| 2 | `internal/qunarlist/parse.go:363-366` | `只在解码形态上取 totalPrice ⇒ priceBasis **仍恒为 tax_unknown**。` | `只在解码形态上取 totalPrice ⇒ priceBasis **恒为 tax_excluded**<br>（口径已于 2026-12-07 V2′ 实测确证为「不含税」：列表价 == 同航班同 vendor 的票面价，<br>上游下单页明细明示「以下价格不含机建燃油」；结论文档见 docs/qunar-list-price-basis.md）。<br>对外取值与 note 一律由 internal/price 的常量表盖章，本包不另写一套。` |
| 3 | `internal/qunarlist/parse.go:437-438` | `去哪儿列表的含税口径**未实测确证** ⇒ PriceBasis 恒为 **tax_unknown**（常量表已定）。` | `去哪儿列表的含税口径**已实测确证为「不含税」**（V2′ 实测，2026-12-07）<br>⇒ PriceBasis 恒为 **tax_excluded**（常量表已定；结论文档见 docs/qunar-list-price-basis.md）。` |

**数字/口径来源（自己读出来的，不是照抄派工信）**：

- **153/153 的来源**：`docs/qunar-list-price-basis.md` F2 行（`:92`）「实测 153/153 条 `totalPrice == minPrice`」+ 同文件「记录」段（`:159-160`）「列表载荷解码后 **153 条**航班 … **153/153 两者相等**」+ 台账 `docs/progress-log.md:872`「`totalPrice == minPrice` 153/153」。
- **`tax_excluded` 的来源**：`internal/price/basis.go` 常量表 `bases` 的 `qunar_list` 条目 —— `PriceBasis: PriceBasisTaxExcluded`（`basis.go:57`）、`TaxConfirmed: true`（`basis.go:59`）。
- **「151」的旧出处（为什么它是漂移）**：151 = 第 5 轮段 1（R5）的结构基线，见 `docs/handoff-item23-r5-decode-report.md:87,99,104`（「`flights` array（**151**）」「实测 **151/151** 条上两者取值完全相同」）。本批把基线换到 V2′ 的 153 条，但注释没跟着换。

**未动逻辑的证明**：三处改动全部落在 `//` 注释行内；`var decodedPriceKeys = []string{"totalPrice", "minPrice"}` 与 `func (f flight) quote(...)` 的函数体**逐字节未变**（见 §③ `gofmt`/`build`/`vet`/`test` 全绿 + 全仓 diff 只有注释行）。

### 2.2【P2-2】结论文档引用了仓库里不存在的报告文件（断链） —— ✅ 已改（2 处，**改成真实存在的载体，未编造路径、未新建空文件**）

**先查再定（派工信要求）**：用 `git log --all --diff-filter=A --name-only --format='COMMIT:%H %s' | grep -iE "v2prime|l4-rerun-v2prime"` 全历史检索 ⇒ **零命中**。
⇒ 这两个文件**从未以任何路径 / 任何名字入库过**（不是「改过路径」，是根本不存在）。
再 `ls` 现状确认：

```
MISSING docs/handoff-item23-v2prime-price-basis-report.md
MISSING docs/handoff-item23-l4-rerun-v2prime-note.md
EXISTS  docs/handoff-item23-r5-decode-report.md
EXISTS  docs/handoff-item23-live-verify-round5-seg2-report.md
EXISTS  docs/handoff-item23-l4-rerun-v111.md
EXISTS  docs/progress-log.md
EXISTS  docs/qunar-flight-feasibility.md
```

⇒ 按派工信第 3 步「找不到 ⇒ 改成指向仓库里真实存在的载体」处置。

| # | 位置 | 改前（断链） | 改后（真实载体） |
|---|---|---|---|
| 1 | `docs/qunar-list-price-basis.md:21-22` | `本轮实测报告见 \`docs/handoff-item23-v2prime-price-basis-report.md\`）：` | `本轮 V2′ 实测结果见**本文件「记录」段的 2026-12-07 条目**与台账 \`docs/progress-log.md\` §6.29「三十二」）：` |
| 2 | `docs/qunar-list-price-basis.md:148` | `✅ 已做（复跑派工见 \`docs/handoff-item23-l4-rerun-v2prime-note.md\`）` | `✅ 已做（L4 golden **需换基准复跑**：基准 = 规格 **v1.12** 的 §3.1 / §3.3 / §6 / §7.1 / §8 五节；<br>复跑要求见台账 \`docs/progress-log.md\` §6.29「三十二」第 7 条 与符号清单 \`docs/step1-symbol-inventory.md\` §6.2 变更记录）` |

**改后引用的载体逐个核过「真实存在 + 内容对得上」**：

| 载体 | 存在？ | 为什么它是对的落点 |
|---|---|---|
| `docs/qunar-list-price-basis.md` 本文件「记录」段（`:155-183`） | ✅ | V2′ 的实测证据本身就在这一段（153 条 / 153-153 / `price == barePrice` 10/10 / `fjj == fjjPrice == 0` 10/10 / `fuelTax` 文案 / F5 证伪 / 口径裁定）⇒ **结论文档自带证据**，自指不构成断链 |
| `docs/progress-log.md` §6.29「三十二」（`:866` 起） | ✅ | 该段第 5 条「证据强度（PM 已核）」逐字复述了 V2′ 依据（10/10、153/153、上游明示）；第 7 条逐字列了「L4 golden 换基准复跑」的收口清单 ⇒ **两处断链各自对应台账里的真实段落** |
| `docs/step1-symbol-inventory.md` §6.2 变更记录（`:3965`） | ✅ | 逐字写着「**L4 golden 基准换规格 v1.12 的五节**（§3.1 / §3.3 / §6 / §7.1 / §8）… 需复跑（PM 另派独立 worker）」⇒ 换基准复跑这件事的**真实登记处** |

**说明**：`docs/handoff-item23-live-verify-round5-seg2-report.md`（派工信举例提到）我**没有**用来替换 V2′ 报告引用 —— 核实后它是**第 5 轮段 2**的实机复验（解码出 **263** 条 / 200 条报价，`priceBasis=tax_unknown`），**与 V2′（153 条）不是同一轮**，挂它会造成新的口径错位。**刻意不用 ⇒ 宁可指台账与本文件，也不指错轮次的报告。**

### 2.3【P3】结论文档 F5 行与 153/153 基线不自洽 —— ✅ 已改（1 处）

| 位置 | 改前 | 改后 |
|---|---|---|
| `docs/qunar-list-price-basis.md:95`（F5 行） | `（实测 **74/151** 条有该键）` | `（实测 **74/153** 条有该键）` |

**依据（自己核的，不是照抄）**：

- **分母 151 ⇒ 153**：本文件自己的结构基线在「记录」段（`:159-160`）与 F2 行（`:92`）都已是 **153 条 / 153-153**；`git diff` 显示本批把 F2 从 151/151 改成 153/153、记录段从 151 改成 153，**唯独 F5 行的括号没跟着换** ⇒ 是一次不完整的文本替换留下的漂移。
- **分子 74 未动（无据不动）**：仓库里「有 `bizVendorPrice` 这个键的条目数 = **74**」的**唯一**记录是 `docs/handoff-item23-r5-decode-report.md:105`（「`bizVendorPrice`（**74 条**才有）」）与 `:115`（「`bizVendorPrice` | object（**74 条**有）」）；仓库里**没有** V2′ 批（153 条）重新计数的独立载体。**我没有把分子改成别的数，也没有编造计数** —— 只统一了分母到实际基线（派工信的口径）。
- 分子/分母的出处差异已登记给 PM（见 §⑤ 第 4 条）。

### 2.4【P3】golden 夹具里的旧口径说明文字 —— ✅ 已改（2 份，**逐字节一致**）

**先核「这个数组到底被不被断言」**（派工信要求，发现被断言就停下报）：

| 检查 | 证据 | 结论 |
|---|---|---|
| 谁读这个文件？ | 全仓 grep `golden_merged` ⇒ 只有 `internal/price/golden_step1_test.go:19`（`goldenPath = "testdata/golden_merged_sorted.json"`）。根目录那份**没有任何 Go 代码读** | 只有 1 处 |
| `notes[]` 有没有结构体字段？ | `golden_step1_test.go:60`：`Notes []string \`json:"notes"\`` | 有字段 |
| **这个字段有没有被断言？** | `TestGoldenSorted`（`:76-121`）只断言 `golden.Synthetic`（:92）、`golden.FixtureSha256`（:95）、`golden.Sorted`（:103-116）、`golden.Cheapest` / `golden.CheapestAny`（:119-120）；**全文没有任何 `golden.Notes` 引用**（grep 复核：`golden.Notes` 零命中） | ❌ **不被断言** |
| 改 `notes[]` 会不会触发 `fixtureSha256` 失配？ | `:81-82` 的 sha256 只对**夹具** `testdata/multi_channel.json` 求，**不对 golden 文件本身求** | 不会 |
| 有没有别的工具读 `notes`？ | `internal/mcpserver/note_once_test.go:85` / `envelope_guard_l0_test.go:474` / `batch3_failure_test.go:224` 里的 `"notes"` 全是 **MCP 工具响应包封**的 `notes` 字段，与本夹具**无关** | 无关 |

⇒ 确认属**纯说明文字漂移**（P3 而非行为变更），可以改。

**改动**（两份文件**同一行、同一个字**）：

| 位置 | 改前 | 改后 |
|---|---|---|
| `testdata/golden/golden_merged_sorted.json:22` | `本批三条渠道的 comparable 均为 false（qunar_lowprice 是 route_min 恒不可比；**qunar_list 与 fliggy_domestic 的 priceBasis 是 tax_unknown 口径未确证**），因此 cheapest 为 null（PRD §3.2 第 2 条 / AC-1.6）。` | `本批三条渠道的 comparable 均为 false（qunar_lowprice 是 route_min 恒不可比；**qunar_list 的 priceBasis 是 tax_excluded（口径已实测确证为不含税，但公式只认 tax_included，仍不可比）；fliggy_domestic 的 priceBasis 是 tax_unknown 口径未确证**），因此 cheapest 为 null（PRD §3.2 第 2 条 / AC-1.6）。` |
| `internal/price/testdata/golden_merged_sorted.json:22` | 同上 | 同上 |

**新文字与事实逐条对齐**（不是把旧句换个词）：

- `qunar_lowprice`：`kind = route_min` ⇒ 按公式恒不可比 ✅（且它 `priceBasis = tax_included`，旧句把它排除在「tax_unknown」分组外是对的，保留）；
- `qunar_list`：`priceBasis = tax_excluded`、`taxConfirmed = true`、`comparable = false`（公式只认 `tax_included`）✅；
- `fliggy_domestic`：`priceBasis = tax_unknown`、口径未确证、`comparable = false` ✅；
- `cheapest = null` ✅（三条渠道全不可比）。

**两份必须逐字节一致 —— 已核 + 已被仓库脚本强制**：`scripts/verify-fixtures.sh:194` 有 `compare_sha_pair testdata/golden/golden_merged_sorted.json internal/price/testdata/golden_merged_sorted.json`（比 sha256）⇒ 只改一份会让该脚本红。实测两份现在 sha256 同为 `82a97e01ecd8c381d77021d2b08f1d82aebe05f900d841e4eed850812c4a0bfa`，`cmp` 逐字节一致 ✅，脚本第 4 项 PASS ✅。

### 2.5【P3】文档里的计数错误「改五处」 —— ✅ 已改（1 处，含补齐漏列的载体）

**自己数了一遍**（派工信要求）：那句 note（35 字符 / 105 字节 UTF-8，`sha256 = 5aa9c888fba9be920615d951c18180328089e3ea12d7c37b159889aea0f023c2`）在仓库里的**文档类载体**分布实测：

| 载体文件 | 出现次数 |
|---|---|
| `internal/price/basis.go`（常量表 = 源） | 1 |
| `docs/spec/prd-flight-mcp.md`（PRD） | 6 |
| `docs/spec/skill-flight-price-planner.md`（规格） | 2 |
| `skills/flight-price-planner/SKILL.md` | 1 |
| `reference/channel-facts.yaml` | 1 |
| `reference/channel-facts.md`（yaml 镜像） | **2**（固定文案表 + §7.1 固定注记段） |
| `docs/step1-symbol-inventory.md`（符号清单 §3 对照表） | 1 |

⇒ **载体文件数 = 6**（basis.go + PRD + 规格 + SKILL.md + yaml + **md 镜像**）；镜像内同一句出现 **2 次** ⇒ 落点 7 个。
**原清单只列了 5 个，漏的正是 yaml 镜像** ⇒ 与派工信「实际是 6 处」一致。

| 位置 | 改前 | 改后 |
|---|---|---|
| `docs/qunar-list-price-basis.md:143-146` | `4. **逐字文案联动**（\`note\` 是逐字断言，改它要改**五处**）：<br>\`internal/price/basis.go\` 的常量表 → PRD §3.2 → 规格 §3.3 的 \`note\` 列 →<br>\`skills/flight-price-planner/SKILL.md\` §3.3 的 \`note\` 列 → \`reference/channel-facts.yaml\`；` | `4. **逐字文案联动**（\`note\` 是逐字断言，改它要改**六处**）：<br>\`internal/price/basis.go\` 的常量表 → PRD §3.2 → 规格 §3.3 的 \`note\` 列 →<br>\`skills/flight-price-planner/SKILL.md\` §3.3 的 \`note\` 列 → \`reference/channel-facts.yaml\`<br>→ **yaml 镜像 \`reference/channel-facts.md\`**（镜像里同一句出现 **2 次**：固定文案表 与 §7.1 固定注记段）；` |

对照：PRD v1.15 变更记录 `docs/spec/prd-flight-mcp.md:145` 本来就写对了（含「与镜像 `reference/channel-facts.md`」）⇒ 本次是把结论文档向 PRD 的正确写法对齐。

**符号清单那 1 处我按「快照表、另计」处理，未计入「六处」** —— 理由与待裁口径登记在 §⑤ 第 3 条，请 PM 裁定。

### 2.6【只读核实】被删的兜底断言是否真被更强判据取代 —— ✅ **核实通过：覆盖完整，未改动**

**（1）那个兜底断言确实被删了 —— 给 diff 行号。**

`git diff -- internal/price/ac2_l0_test.go` 里唯一的整行删除的既有断言，在 **HEAD 的 `internal/price/ac2_l0_test.go:627-632`**：

```go
627	// 当前没有任何渠道落在 tax_excluded。
628	for _, b := range price.AllBases() {
629		if b.PriceBasis == price.PriceBasisTaxExcluded {
630			t.Errorf("%s：priceBasis == tax_excluded；tax_excluded 不得作为默认猜测，当前没有渠道落这个值", b.Channel)
631		}
632	}
```

（旧文件行号取自 `git show HEAD:internal/price/ac2_l0_test.go | grep -n "当前没有任何渠道落在 tax_excluded"` ⇒ `:627`；所在 hunk 头 `@@ -621,16 +630,48 @@`。）

**（2）现存判据（给测试名 + 行号 + 断言了什么）。**

**测试名**：`TestL0_TCAC2_09_PriceBasisEnumAndPerChannelConstant`（`internal/price/ac2_l0_test.go:554`）。

| 新判据 | 行号 | 断言了什么 |
|---|---|---|
| ① 文档推导值 ↔ 常量表 | `:641-645` | `ql.PriceBasis == price.ExpectedQunarListPriceBasis()`（后者真读 `docs/qunar-list-price-basis.md` 的结论行，见 `basis.go:279-286` + `:237-250`） |
| ② `taxConfirmed` ↔ 推导态一致 | `:646-649` | `ql.TaxConfirmed == (qlWant != tax_unknown)` |
| ③ 文档不存在 ⇒ 必须退回 `tax_unknown` | `:650-654` | `os.Stat(price.QunarListPriceBasisDocPath)` 不存在时 `ql.PriceBasis` 必须为 `tax_unknown` |
| ④ **全表兜底（替代旧断言的那一条）** | `:656-673` | 遍历 `price.AllBases()`：**任何**落 `tax_excluded` 的渠道，必须有**可读的实测结论文档**；`docPath` 为空（`:665-667`）或文档不可读（`:669-671`）⇒ 报错 |

**（3）覆盖是否完整 —— 我不采信复核的自报，改用变异测试（mutation test）实证。**

方法：把工作树整份复制到 `/tmp/fm-item23-mut-49371/`（**不含 `.git`、不碰真实工作树**），在副本里逐个注入回归，看测试会不会红。每次注入后跑 `go test ./internal/price/ -count=1`。

| # | 注入的回归 | 结果 | 命中哪条 |
|---|---|---|---|
| MUT-1 | `fliggy_domestic` 的 `PriceBasis` 改成 `tax_excluded`（**无证据落 tax_excluded**） | 🔴 **FAIL** | `ac2_l0_test.go:595`（yaml 不符）+ `:627`（文档推导值不符）+ **`:666`（④ 全表兜底：「该渠道没有实测结论文档 ⇒ 不得落到 tax_excluded」）** |
| MUT-2 | 结论文档结论行改成「未知」 | 🔴 **FAIL** | 4 个测试红，含 `TestL0_TCAC2_09`（①） |
| MUT-3 | 结论文档被删 | 🔴 **FAIL** | 5 个测试红，含 ③ + ④ |
| MUT-4 | 结论文档结论行改成「含税」 | 🔴 **FAIL** | 4 个测试红，含 ① |
| MUT-5 | 结论文档删掉结论行（文档可读但推导不出） | 🔴 **FAIL** | 4 个测试红，含 ①（推导值退化为 `tax_unknown` ⇒ 与常量表 `tax_excluded` 不符） |
| MUT-6 | `qunar_list` 的 `TaxConfirmed` 改成 `false` | 🔴 **FAIL** | 4 个测试红，含 `TestL0_TCAC2_09`（②） |
| 还原 | — | 🟢 ok | — |

**逐条对照「旧断言原来能抓、现在还能不能抓」**：

| 旧断言能抓的回归 | 现在谁抓 | 结论 |
|---|---|---|
| 某个**非去哪儿列表**渠道无证据地落 `tax_excluded` | ④（`:665-667`） | ✅ 抓得到（MUT-1 实测） |
| `qunar_list` 落 `tax_excluded` 但**结论文档不支撑**（结论行改了 / 删了 / 文档没了 / 推导不出） | ① + ③（MUT-2/3/4/5 实测） | ✅ 抓得到 |
| `qunar_list` 落 `tax_excluded` 但 `taxConfirmed` 与口径状态不符 | ②（MUT-6 实测） | ✅ 抓得到 |

⇒ **覆盖完整**。旧断言的保护意图（「`tax_excluded` 不得作为默认猜测，必须有实测支撑」）**被完整保留且更强**：旧断言是「一律不许落」的否定式，新判据是「落它就必须有可读结论文档 ∧ 文档推导值必须与常量表一致 ∧ 口径状态必须一致」的证据链式断言。

**（4）结论：按派工信第 4 条「如果覆盖完整 ⇒ 不要动它」—— 本轮 `internal/price/ac2_l0_test.go` 一个字未改，未补断言。**

`git status` 里该文件仍是 **批次原有**的 `M`（来自本批此前的改动），我这一轮对它 **diff 为空**。

**一个已知的、**不影响结论**的小观察（不动、仅登记）**：④ 对 `qunar_list` 只验「文档**存在**」，不验「文档**结论**推出 tax_excluded」；后者由 ① 单独兜住。两者合起来是完备的，但若将来往 `docPath` 映射表里新增渠道，新增渠道只会拿到「存在性检查」而非「结论一致性检查」。这属于**未来扩展时的加固点**，不是当前缺口。

---

## ② 2.6 的独立核实结论（一句话）

> **核实通过：覆盖完整，未改动。** 旧的全表兜底断言（HEAD `internal/price/ac2_l0_test.go:627-632`）确已被删；替代它的判据在 `TestL0_TCAC2_09_PriceBasisEnumAndPerChannelConstant`（`internal/price/ac2_l0_test.go:554`）的 `:641-673`（① 文档推导值 ↔ 常量表、② `taxConfirmed` 一致、③ 文档缺失 ⇒ 退回 `tax_unknown`、④ 全表兜底「落 `tax_excluded` 必须有可读结论文档」）。**6 组变异测试（MUT-1..MUT-6）在隔离副本里逐个实证：每一类「无证据落 `tax_excluded`」的回归都会红**，其中 MUT-1 正是由新的 ④ 抓住。⇒ **未补断言、未改动该文件。**

---

## ③ 四条命令的实际输出摘要

| 命令 | 输出 | 判定 |
|---|---|---|
| `gofmt -l .` | **零输出**（exit=0） | ✅ |
| `go build ./...` | **零输出**（exit=0） | ✅ |
| `go vet ./...` | **零输出**（exit=0） | ✅ |
| `go test ./... -count=1` | **exit=0，0 FAIL** | ✅ |

**测试规模（实测，与派工信基线逐项吻合）**：

| 指标 | 派工信基线 | 改动前实测 | **改动后实测** | 变化 |
|---|---|---|---|---|
| 包总数（`go list ./...`） | 19 | 19 | **19** | 不变 |
| 有测试的包（`ok` 数） | 15 | 15 | **15** | 不变 |
| 顶层用例（`--- PASS` 无缩进） | 421 | 421 | **421** | 不变 |
| 子用例（`--- PASS` 有缩进） | 206 | 206 | **206** | 不变 |
| FAIL（顶层 / 子用例） | 0 | 0 | **0 / 0** | 不变 |
| SKIP | — | 0 | **0** | 不变 |

**用例集合逐条比对**：把改动前后的 `go test -v` 输出里的全部 `--- PASS:` / `--- FAIL:` 行去掉耗时后 `sort` 再 `diff` ⇒ **输出为空 ⇒ 用例名与结果逐条完全一致**（无新增、无删除、无状态变化）。
> 唯一差异是耗时后缀（如 `--- PASS: TestRunLoginStateMissing (0.03s)` → `(0.02s)`），非实质差异。

**「因补断言而变多」？—— 没有。** 本轮**未补任何断言**（2.6 核实结论是覆盖完整 ⇒ 按派工信不补），故用例数**一条未增**。

**附：仓库自带的夹具一致性脚本（不在派工信四条里，但与 2.4 直接相关）**

```
$ bash scripts/verify-fixtures.sh
PASS  4) multi_channel.json sha256 一致（987628dee731203dc477ab93efd7bafd85b2277b97d84c55a2cf549bb4ee1c6c）
PASS  4) golden_merged_sorted.json sha256 一致（82a97e01ecd8c381d77021d2b08f1d82aebe05f900d841e4eed850812c4a0bfa）
PASS  4) golden_tool_schemas.json sha256 一致（25edf3dd1ae6fb17766a489e59e947f20cedba0362b53f0eb1b0f076d3b90b2f）
汇总：通过 27 项 / 跳过 0 项 / 失败 1 项
```

⚠️ **那 1 项失败是既有的、与本轮无关**：`FAIL 2) internal/channel/fliggy/testdata/search_two_flights.json 与源用例 search_two_flights 内容不一致`。
**证据**：在**改动前快照** `/tmp/fm-item23-mut-49371/` 里跑同一个脚本 ⇒ **同样失败、同样的 27/0/1** ⇒ 既存失败。且该文件**不在本批 15 个改动文件里、也不在我的 4 个改动文件里**（`git diff --name-only -- internal/channel/fliggy/` 为空）。**本轮未动它**（超出派工信范围，登记给 PM，见 §⑤ 第 2 条）。
⇒ 我改的 `golden_merged_sorted.json` 两份**sha256 一致 ✅**（这一项是 PASS）。

---

## ④ 实际模型调用数与工具调用数

| 项 | 数量 |
|---|---|
| **模型调用数** | **≈ 37 轮**（单一 agent 会话，每轮工具结果回传后一次生成；含最后写本报告这一轮） |
| **工具调用数** | **56 次** |

**工具调用构成**：`Bash` **39** 次（含 6 次变异测试、2 次全量 `go test -v`、1 次全仓递归 diff、1 次 `verify-fixtures.sh`、若干 grep/核验）、`Read` **8** 次（复核报告 + 结论文档 + `parse.go` + `golden_step1_test.go` + `ac2_l0_test.go` + `basis.go` + 两份 golden 各 1）、`Edit` **8** 次（`parse.go` 3 + 结论文档 3 + 两份 golden 各 1）、`Write` **1** 次（本报告）。合计 39 + 8 + 8 + 1 = **56**。

**写入位置**：只有本报告（`/tmp/fm-item23-taxexcluded-review/fix-report.md`）与 `/tmp/fm-item23-taxexcluded-review/testlog-{before,after}.txt`；另在 `/tmp/fm-item23-mut-49371/` 建了**改动前快照副本**（供 PM 复核 diff 用）。**仓库内零新增文件。**

---

## ⑤ 发现但**没有**动的问题（列给 PM，请裁定 / 派工）

| # | 位置 | 问题 | 我的处置 |
|---|---|---|---|
| **1** | `internal/qunarlist/parse.go:355` | 注释里「⚠️ 口径偏离（待 PM 追认，见**本轮报告** §偏离登记）」——「本轮报告」**没有具体路径**，悬空。该偏离登记 **D-1** 实际在 `docs/handoff-item23-r5-decode-report.md`（其 `:265` 写着「挂出 §偏离登记 D-1」） | **未动**（不在派工信 2.1–2.6 清单内，按「不要自己扩大范围」） |
| **2** | `scripts/verify-fixtures.sh` → `internal/channel/fliggy/testdata/search_two_flights.json` | **既有**夹具一致性失败（与源用例内容不一致）。改动前快照里同样失败 ⇒ 既存问题 | **未动**（不在清单；且属飞猪侧夹具，与本轮 `tax_excluded` 收口无关） |
| **3** | `docs/qunar-list-price-basis.md:143`（我改的那句） | `docs/step1-symbol-inventory.md:3851`（符号清单 §3「渠道 → kind / priceBasis / comparable 对照表」）**也逐字承载**那句 note。我按「六处」口径只补了 yaml 镜像（与派工信与复核 P3-3 的计数一致），**未把符号清单计入** —— 理由：符号清单是**快照表**（其 §1 由独立派工刷新、§6.2 已自登记「§1 符号清单本轮未刷新」），不是「逐字断言载体」 | **未动**（未改符号清单）。**若 PM 认为符号清单应算第 7 处**，请示下，我再把这句改成「七处」并补列 |
| **4** | `docs/qunar-list-price-basis.md:95`（F5 行，分子 74） | 分子 **74** 的唯一仓库出处是 `docs/handoff-item23-r5-decode-report.md:105,115`，那是 **R5 批（151 条）**的计数；仓库里**没有** V2′ 批（153 条）重新计数的载体。我只统一了分母（151→153），**分子保持 74 未动**（无据不改、不编造） | **未动分子**。若 PM 认为 F5 的「74/153」在事实上仍需 V2′ 载荷重核 ⇒ 需 owner 重授权真机配额（载荷不进仓库，本轮无法自证） |
| **5** | `internal/price/basis_qunarlist_step3_test.go:78` | 复核 P3-8：必含标记由 `"tax_unknown"` 换成 `"tax_excluded"` ⇒ 文档不再被强制要求出现 `tax_unknown` 字样（实测文档仍含，`docs/qunar-list-price-basis.md:7`）⇒ 事实约束未丢，但少一道测试钉 | **未动**（复核已判「可接受、不判缺陷」；不在本轮清单） |
| **6** | `reference/channel-facts.yaml:674-679` | 复核 P3-5：`tax_included_verified: true` 与 `tax_included: false` 并列，字面易被读成「已核实含税」（实际语义 = 「含税与否已核实，结果是不含税」） | **未动**（复核判为信息项；改 yaml 属事实载体、不在「说明文字」范围） |
| **7** | `docs/progress-log.md:27,35` | 台账指针仍指 PRD v1.14 / 规格 v1.11 | **未动**（派工信明令：台账由 PM 自改、且要等 owner 拍板后才动版本号指针） |
| **8** | `docs/flight-mcp-go-plan.md:818,858`；`docs/l4-golden-report.md:29` | 历史文档 / 历史报告仍含旧文案 | **未动**（台账 `docs/progress-log.md:423` 已定「历史文档不改」纪律） |
| **9** | `docs/spec/prd-flight-mcp.md:363,364` 与 `docs/qunar-list-price-basis.md:68` | 复核 P3-9：「广州→西安 329」金额与本文件「真实金额不进任何文档」的纪律有口径张力（该金额引自既有文档 `docs/qunar-flight-feasibility.md` §3，PRD v1.14 上已存在，非本批新增） | **未动**（复核判「不构成敏感信息、仅登记」；且属 PRD，禁碰） |

---

## ⑥ 收尾自证

| 项 | 值 |
|---|---|
| `git rev-parse HEAD` | `f1ca34cbf7e50e13be005f0def8826a0ec38f4ae`（**与开工一致 ⇒ 未 commit**） |
| `git status --porcelain` | 18 个 `M`，**0 个未跟踪文件** |
| 本轮我改动的文件 | `internal/qunarlist/parse.go`、`docs/qunar-list-price-basis.md`、`testdata/golden/golden_merged_sorted.json`、`internal/price/testdata/golden_merged_sorted.json` |
| Go 逻辑改动 | **0**（三处 `parse.go` 改动全在 `//` 注释行内；函数体与常量逐字节未变） |
| 禁碰文件（规格 / SKILL.md / PRD / 台账 / `basis.go`） | **5/5 未碰**（与改动前快照逐字节相同） |
| stash / checkout / reset / commit | **0** |
| 上游请求 / 触网 / 登录 / 读凭证文件 | **0**（变异测试全在 `/tmp` 副本里跑本地假上游测试） |
