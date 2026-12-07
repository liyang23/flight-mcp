# 独立复核报告：`qunar_list` 含税口径改 `tax_excluded` 的收口批次（只读复核）

- 复核对象：工作树 `/Users/liyang129/orca/workspaces/flight-mcp/sandperch`，分支 `feature/qunar-list-adapter`
- 基线核对：`git rev-parse HEAD` = `f1ca34cbf7e50e13be005f0def8826a0ec38f4ae` ✅ 与派工信一致
- 工作树指纹：`git status --porcelain | md5` = `6f08d52d4fbfcc433b6d199c63bb1671` ✅ 与派工信一致；未跟踪文件 **0** 个 ✅
- 复核结束时的指纹与开始时**完全相同**（`6f08d52d…` / HEAD `f1ca34c`）⇒ **本次复核未改动仓库任何文件**
- 改动清单核对：`git diff --name-only` = **15 个文件**，与派工信清单**逐一吻合**；`git diff --stat` = `15 files changed, 281 insertions(+), 125 deletions(-)` ✅ **逐字吻合**
- 复核模式：**只读**。零文件改动、零 commit、零 checkout/stash/reset、零 HTTP、零登录、零读凭证目录。

---

## ① 一页结论

### 结论：**有条件通过**

| 维度 | 结论 |
|---|---|
| 改动自洽性 | ✅ 通过。15 个文件内部互洽，逐字文案 6 处**字节级完全一致**，三处版本指针全部到位 |
| `comparable` 仍为 false | ✅ 通过。`EvaluateComparable` / `BasisComparable` **函数体逐字节未变**，无任何 qunar_list 专属分支 |
| 对外契约面 | ✅ **零变化**。`PriceBasisTaxExcluded` 是**既有**枚举值（不是新增）；`Quote` 导出字段集零变化；`internal/mcpserver` 出参 schema 零变化 |
| 编译 / 测试 | ✅ 通过。`gofmt -l .` 零输出、`go build ./...` 零输出、`go vet ./...` 零输出、`go test ./... -count=1` **0 FAIL**（15 个有测试的包 / 421 顶层用例 / 206 子用例） |
| 夹带检查 | ✅ 通过。生产代码**只动了 `internal/price/basis.go` 一个文件**；判定阈值 R-1..R-10、四类失败文案、字段集、工具契约、首批渠道范围、其它 4 个渠道的 `priceBasis`/`comparable`/`note` **一个都没被动** |
| 敏感信息 | ✅ 通过。全批 281 行新增内容按 6 类模式扫描**零命中**；结论文档**只有纪律声明**里出现 cookie 名，无任何 cookie 值 / 头值 / 签名 / 真实响应体 |
| **遗留缺陷** | ⚠️ **2 个 P2 + 4 个 P3**（见 §③）。全部是**文档 / 注释层的陈述与新事实不符**，**无行为缺陷、无测试失败、无契约破坏** |

**一句话**：这批改动**可以交给 PM 拍板**，但拍板前建议先让研发补掉 P2-1 / P2-2 两处（生产代码注释里的旧口径 + 两个悬空文档引用）——这两处会让后续读者按旧口径误判。

**未验证项（明确声明）**：本轮**没有**跑 L4 golden 复跑（派工信要求 PM 另派 worker）。我只做了 §3.7 要求的「受影响条目定位 + 逐字对平」，**没有**下 L4 判定结论。

---

## ② 八项逐项结论

### 3.1 逐字一致性（六处同一句）—— ✅ 通过，**7 处全部字节级相同**

目标文案（35 字符 / **105 字节 UTF-8**）：

> 来自登录态渠道，票面价不含机建与燃油；与航线级聚合价口径不同，可能更低

**sha256 = `5aa9c888fba9be920615d951c18180328089e3ea12d7c37b159889aea0f023c2`（7 处完全一致）**

| # | 位置 | 文件:行号 | 提取方式 | bytes | sha256 前 16 位 | == 目标 |
|---|---|---|---|---|---|---|
| 1 | PRD §3.2 表 `qunar_list` 行 `note` 列 | `docs/spec/prd-flight-mcp.md:314` | 剥掉 `「…」` | 105 | `5aa9c888fba9be92` | ✅ |
| 2 | 规格 §3.3 表 `qunar_list` 行 `note` 列 | `docs/spec/skill-flight-price-planner.md:171` | 剥掉 `「…」` | 105 | `5aa9c888fba9be92` | ✅ |
| 3 | `SKILL.md` §3.3 表 `qunar_list` 行 `note` 列 | `skills/flight-price-planner/SKILL.md:161` | 剥掉 `「…」` | 105 | `5aa9c888fba9be92` | ✅ |
| 4 | `channel-facts.yaml` 的 `qunar_list` 段 | `reference/channel-facts.yaml:919` | YAML 双引号 | 105 | `5aa9c888fba9be92` | ✅ |
| 5 | `channel-facts.md`（yaml 镜像）① 固定文案表 | `reference/channel-facts.md:1052` | 剥掉 `「…」` | 105 | `5aa9c888fba9be92` | ✅ |
| 5b | `channel-facts.md`（yaml 镜像）② §7.1 固定注记段 | `reference/channel-facts.md:1086` | 剥掉 `「…」` | 105 | `5aa9c888fba9be92` | ✅ |
| 6 | `internal/price/basis.go` 常量表 `bases` 的 `Note` | `internal/price/basis.go:58` | Go 字符串字面量 | 105 | `5aa9c888fba9be92` | ✅ |

- 派工信说 6 处，实测 **7 处命中**（md 镜像有 2 处）——**全部一致，无遗漏、无多字少字**。
- **旧文案残留全仓扫描**：`口径待实测确证；与航线级聚合价口径不同，可能更低` 只剩 3 个非活跃位置（见 §③ P3-6 / P3-7），**活跃载体零残留**。

### 3.2 指针同步（两个新版本号）—— ✅ 通过（3/3 处到位）

| 位置 | 文件:行号 | 现值 |
|---|---|---|
| 规格「与 PRD 的分工」PRD 指针 | `docs/spec/skill-flight-price-planner.md:26` | `（v1.15）` ✅ |
| `SKILL.md` §0 指针表（PRD 行） | `skills/flight-price-planner/SKILL.md:14` | `PRD，当前 v1.15` ✅ |
| `SKILL.md` §0 指针表（规格行） | `skills/flight-price-planner/SKILL.md:15` | `规格，当前 v1.12` ✅ |
| 符号清单 §6.2 指针表（PRD 行） | `docs/step1-symbol-inventory.md:3949` | `PRD 版本号 | **v1.15**` ✅ |
| 符号清单 §6.2 指针表（规格行） | `docs/step1-symbol-inventory.md:3950` | `规格版本号 | **v1.12**` ✅ |
| （源头）PRD 头部版本 | `docs/spec/prd-flight-mcp.md:3` | `- 文档版本：**v1.15**` ✅ |
| （源头）规格头部版本 | `docs/spec/skill-flight-price-planner.md:3` | `- 文档版本：**v1.12**` ✅ |

**另报（台账，按派工信只报不改）**：

- 台账 `docs/progress-log.md:27`（§一「owner 审核入口」行）仍指 **PRD v1.14** / 规格 **v1.11**；`docs/progress-log.md:35`（Phase 3 skill 行）同样停在 **规格 v1.11 / PRD v1.14**。
- **台账全文 grep「v1.15」= 0 命中** ⇒ 台账**尚未出现** PRD v1.15 / 规格 v1.12 的字样（「v1.12」在台账里有 18 处命中，但**全部是历史 PRD v1.12 时代的叙述**，与「当前规格 v1.12」无关）。
- 台账**已经**含新文案与 `tax_excluded`（`docs/progress-log.md:869`），但那是**已入库的 `f1ca34c`（PM 裁定登记）**的内容，不属于本批未提交改动。
- ⇒ 台账指针**本轮不要求**改动（PM 自改），仅报备。

### 3.3 `comparable` 仍为 false —— ✅ 通过，**公式与判定函数逐字节未变**

| 检查 | 证据 | 结论 |
|---|---|---|
| `EvaluateComparable` 函数体 | `git show HEAD:internal/price/basis.go` vs 工作树，`sed -n '/^func EvaluateComparable/,/^}/p'` **diff 为空** | 仍是 `return kind == KindFlightDetail && priceBasis == PriceBasisTaxIncluded`（`internal/price/basis.go:127`）✅ |
| `BasisComparable` 函数体 | 同法 **diff 为空** | 仍是 `return EvaluateComparable(b.Kind, b.PriceBasis)`（`internal/price/basis.go:141`），**无 qunar_list 专属分支** ✅ |
| 全仓「只给 qunar_list 开可比」的分支 | `grep -rn "comparable" internal/price/*.go internal/channel/*.go internal/mcpserver/*.go`（排除测试）按 `qunar\|QunarList` 过滤 = **零命中** | 无此类分支 ✅ |
| `qunar_list` 走 `tax_excluded` ⇒ comparable 为 false | `internal/price/basis.go:57` = `PriceBasisTaxExcluded`；`basis.go:141` 走公式 ⇒ `flight_detail && tax_excluded` = **false** | ✅ |
| **实证（测试）** | `go test ./internal/price/ -run 'TestQunarListBasisCurrentStateIsTaxExcluded|TestComparablePerChannel' -v` → 两条 **PASS** | ✅ |

> `TestQunarListBasisCurrentStateIsTaxExcluded`（`internal/price/basis_qunarlist_step3_test.go:117`）显式断言 `BasisComparable(channelid.QunarList)` 为 false；`TestComparablePerChannel`（`internal/price/basis_step1_test.go:235`）的表里 `qunar_list` 仍是 `false`。

### 3.4 对外契约面 —— ✅ **零变化**

**3.4.1 `PriceBasisTaxExcluded` 是新增还是既有？**

> **答：既有（pre-existing），不是新增。**

- 定义在 `internal/price/types.go:41`：`PriceBasisTaxExcluded PriceBasis = "tax_excluded"`。
- `internal/price/types.go` **不在本批 15 个改动文件里**；`git show HEAD:internal/price/types.go | grep -n PriceBasis` 显示 **HEAD 上就有** `tax_excluded`。
- 该文件最后一次改动是提交 `58e38ea`（「第三批失败包络…出参 schema golden 快照」），早于本批。
- ⇒ **对外枚举值集合始终是 3 值（`tax_included` / `tax_excluded` / `tax_unknown`），没有从 2 变 3** ⇒ **不构成对外枚举值集合变化**。

**PRD 登记对齐核验**：`docs/spec/prd-flight-mcp.md:296`（§3.2 `priceBasis` 枚举说明）已把旧句「**本项目当前没有渠道落在这个值**」改为「**自 v1.15 起 `qunar_list` 落在这个值** —— 2026-12-07 V2′ 实测确证其票面价不含机建与燃油」⇒ **已对齐**。

**3.4.2 `internal/price.Quote` 导出字段集合**

- `internal/price/types.go` **未在本批 diff 内** ⇒ `Quote` 结构体逐字未动（字段：Channel / ChannelLabel / Kind / PriceBasis / Note / TotalCents / FareCents / TaxCents / PriceBreakdownKnown / Currency / Passenger / Cabin / DetailLevel / Date / Stops / TotalDurationMin / Segments / Route / FlightNo / BuildPriceCents / HasBuildPrice / Discount / ObservedAt / Stale / Bookable）。
- 另做**导出符号集合差分**：把 HEAD 与工作树的 `internal/price/*.go`（排除 `_test.go`）里所有 `func/type/const/var` 导出声明与结构体导出字段抽出、归一化后 `diff` ⇒ **输出为空 ⇒ 导出符号集合零变化**。
- ⇒ **零变化** ✅

**3.4.3 `internal/mcpserver` 出参 schema**

- `git diff --name-only -- internal/mcpserver/` = **0 个文件** ⇒ 零改动 ✅
- `internal/mcpserver/types.go:92`：`PriceBasis string \`json:"priceBasis"\`` —— **schema 里 priceBasis 是普通 string，没有枚举字面量** ⇒ 不需要、也不应该改。
- `internal/mcpserver/testdata/golden_tool_schemas.json` 与 `testdata/golden/golden_tool_schemas.json` **未在本批 diff 内** ⇒ golden 快照未变；`TestGoldenToolSchemas` / `TestGoldenToolSchemasTwoCopiesIdentical` 在 `go test ./...` 中 **PASS** ✅

**3.4.4 其它渠道有没有被动？—— 一个都没被动**

| 渠道 | `priceBasis` | `comparable` | `note` | 证据 |
|---|---|---|---|---|
| `fliggy_domestic` | `tax_unknown`（不变） | `false`（不变） | 不变 | `internal/price/basis.go:66-67`；yaml `cross_channel` 行未出现在 diff 中 |
| `qunar_lowprice` | `tax_included`（不变） | `false`（不变） | 不变 | `internal/price/basis.go:48-49`；yaml 行未变 |
| `fliggy_intl_calendar` | `tax_included`（不变） | `false`（不变） | 不变 | `internal/price/basis.go:78-79`；yaml 行未变 |
| `fliggy_intl_detail` | `tax_included`（不变） | `true`（不变） | 不变 | `internal/price/basis.go:87-88`；yaml 行未变 |

- yaml 侧实证：`git diff -U0 -- reference/channel-facts.yaml` 按渠道过滤 `channel: (fliggy_domestic|qunar_lowprice|fliggy_intl_calendar|fliggy_intl_poller)` ⇒ **零命中**；两处 hunk（`@@ -668,14 +668,19 @@` 的 `channels:` 段、`@@ -908,13 +913,13 @@` 的 `cross_channel:` 段）**都只落 qunar_list**。
- md 镜像侧：只有 qunar_list 的 2 行被改（`reference/channel-facts.md:1016` / `:1052` / `:1086` 区间内），其它渠道行未动。
- ⇒ **零变化** ✅

### 3.5 结论文档 ↔ 常量表契约 —— ✅ 通过

**① 函数确实读那个文档（不是硬编码）**：

- `internal/price/basis.go:263`：`const QunarListPriceBasisDocPath = "../../docs/qunar-list-price-basis.md"`
- `internal/price/basis.go:279-286`：`ExpectedQunarListPriceBasis()` → `os.ReadFile(QunarListPriceBasisDocPath)` → `parsePriceBasisConclusion(raw)`（`basis.go:237-250`，正则 `basis.go:205`）⇒ **真读文档，无硬编码** ✅
- 该函数与 `ExpectedFliggyDomesticPriceBasis()` **同形**，判据逻辑未被本批改写。

**② 文档推导值 == 常量表实际值 == `tax_excluded`**：

| 环节 | 值 | 证据 |
|---|---|---|
| 文档结论行 | `- 结论：不含税` | `docs/qunar-list-price-basis.md:19` |
| 正则命中 | 第一个「结论+冒号+取值」行 = 第 19 行（`## 结论`（L17）不含冒号 ⇒ 不命中） | `internal/price/basis.go:205` |
| 推导值 | `tax_excluded` | `parsePriceBasisConclusion` 的 `case "不含税"`（`basis.go:245`） |
| 常量表实际值 | `PriceBasisTaxExcluded` | `internal/price/basis.go:57` |
| `TaxConfirmed` | `true` | `internal/price/basis.go:59` |
| 三者相等 | ✅ | 由契约测试实测，见下 |

**③ 契约测试存在且通过**（`go test ./internal/price/ -count=1 -v`）：

| 测试名 | 结果 | 断言内容 |
|---|---|---|
| **`TestQunarListBasisDocIsTheBackfillTarget`**（`internal/price/basis_qunarlist_step3_test.go:36`） | **PASS** | 读文档 → `parsePriceBasisConclusion` 推导值 **== 常量表**（L46-50）、**== `ExpectedQunarListPriceBasis()`**（L51-54）、`QunarListPriceBasisConfirmed()` **== `derived != tax_unknown`**（L55-59） |
| `TestQunarListBasisDocDeclaresEverything` | PASS | 文档必须含 `totalPrice` / `minPrice` / `tax_excluded` / `未确证` / `验证方法` / `comparable` / `ComparableFormula` 逐字 |
| `TestQunarListBasisConclusionIsExplicit` | PASS | 结论行取值 ∈ 四种允许值 **且** 必须 == `不含税` |
| `TestQunarListBasisCurrentStateIsTaxExcluded` | PASS | 常量表 `priceBasis == tax_excluded`、`taxConfirmed == true`、`note` 逐字、`kind == flight_detail`、`comparable == false` |
| `TestBasisTableVerbatim` | PASS | 整张常量表逐字 |
| `TestComparablePerChannel` | PASS | 逐渠道 comparable 推导值 |
| `TestL0_TCAC2_09_PriceBasisEnumAndPerChannelConstant` | PASS | 枚举集合 + 每渠道常量 + tax_excluded 必须有结论文档支撑 |
| `TestL0_TCAC2_11_NoteVerbatimAndReasonCategory` | PASS | `note` 逐字 + 理由类别 |
| `TestL0_TCAC2_13_ReasonAndFieldsAreSelfConsistent` | PASS | 理由与字段自洽 |

### 3.6 编译 / 测试 / 断言未被削弱 —— ✅ 通过

| 检查 | 命令 | 结果 |
|---|---|---|
| 格式 | `gofmt -l .` | **零输出** ✅ |
| 编译 | `go build ./...` | **零输出** ✅ |
| 静态检查 | `go vet ./...` | **零输出** ✅ |
| 全量测试 | `go test ./... -count=1 -v` | **exit=0，0 FAIL，0 SKIP** ✅ |

**测试规模（实测）**：

- **包数**：`go list ./...` = **19 个包**；其中**有测试的包 15 个**（`cmd/flightmcp`、`internal/channelid`、`internal/channelset`、`internal/config` 无测试文件），15 个包**全部 `ok`**。
- **顶层用例数**：**421**（`--- PASS: Test…` 无缩进行计数）
- **子用例数**：**206**（带缩进的 `--- PASS:` 计数）
- 合计 `=== RUN` 行 **627** = 421 + 206 ✅ 自洽
- 单包最慢：`internal/mcpserver` 34.4s；全量无超时、无 panic、无 FAIL。

**断言是否被删或被放宽？—— 三问逐条回答：**

**问 1：有没有整行删除的既有断言？**

**有 1 处，但它是本批的必然结果，且被更强的新断言取代：**

- `internal/price/ac2_l0_test.go`（旧 L627-631 区间）删除了一条**全表兜底断言**：
  ```go
  // 旧：当前没有任何渠道落在 tax_excluded。
  for _, b := range price.AllBases() {
      if b.PriceBasis == price.PriceBasisTaxExcluded {
          t.Errorf("%s：priceBasis == tax_excluded；tax_excluded 不得作为默认猜测，当前没有渠道落这个值", b.Channel)
      }
  }
  ```
  这条断言与本批的「qunar_list 就该落 tax_excluded」**直接矛盾**，必须改。替代它的新断言（`ac2_l0_test.go:661-679`）**不是简单放宽**，而是换成更强的判据：
  ① 逐渠道比对「常量表值 == 结论文档推导值」（`ac2_l0_test.go:641-649`）；
  ② `taxConfirmed` 必须与推导出的口径状态一致（L650-654）；
  ③ 文档不存在 ⇒ 必须退回 `tax_unknown`（L656-661）；
  ④ **任何**落 `tax_excluded` 的渠道都必须有**可读的**结论文档，否则报错（L663-679）。
  ⇒ **净效果：断言数量不减、覆盖面不减**，且新增了「文档推导值 ↔ 常量表」这一条本批特有的强约束。**其余 14 个文件的 `-` 行里没有整行删除的既有断言**（逐 hunk 核对：`basis_step1_test.go` / `price_l1_test.go` / `channel_l1_test.go` / `adapter_test.go` / `parse_price_test.go` 全是**期望值替换**，`basis_qunarlist_step3_test.go` 的删除全是**「结论行必须落在 {未知,无法确证}」这类旧的档位锁定**，被「必须落在 {不含税}」的更窄断言取代）。

**问 2：有没有把「断言等于」改成「断言非空」这类变弱的改法？—— 没有。**

逐条核对**全部**被改的断言方向：

| 文件:行号 | 旧断言 | 新断言 | 强弱 |
|---|---|---|---|
| `basis_qunarlist_step3_test.go:111-114` | `got != "未知" && got != "无法确证"` ⇒ 报错（允许 2 值） | `got != "不含税"` ⇒ 报错（只允许 1 值） | **变强**（收窄到单值） |
| `basis_qunarlist_step3_test.go:120-122` | `b.PriceBasis != PriceBasisTaxUnknown` ⇒ 报错 | `b.PriceBasis != PriceBasisTaxExcluded` ⇒ 报错 | 等强（都锁死单值） |
| `basis_qunarlist_step3_test.go:123-125` | `if b.TaxConfirmed { 报错 }` | `if !b.TaxConfirmed { 报错 }` | 等强（反向，锁死 true） |
| `basis_qunarlist_step3_test.go:129-131` | `b.Note != qunarListStep3UnconfirmedNote` | `b.Note != qunarListStep3Note` | 等强（逐字相等） |
| `basis_qunarlist_step3_test.go:141-144` | `if BasisComparable(...) { 报错 }` | 同（仅改错误文案） | 等强 |
| `basis_qunarlist_step3_test.go:55-59` | `Confirmed() == (derived == tax_included)` | `Confirmed() == (derived != tax_unknown)` | 等强（换判据，仍锁死） |
| `basis_qunarlist_step3_test.go:78` | 必须含 `"tax_unknown"` | 必须含 `"tax_excluded"` | 换标记，见下 |
| `ac2_l0_test.go:799` | 理由类别 `"C"` | `"A+D"` | **变强**（多一个类别 D 的必检） |
| `ac2_l0_test.go:835-842` | — | 新增 `"A+D"` 分支：必须命中 A **且** D | **变强**（新增断言） |
| `ac2_l0_test.go:940-951` | `case FliggyDomestic, QunarList: 必须命中 C` | 拆两支：FliggyDomestic 仍必须 C；QunarList **必须命中 D 且必须不命中 C** | **变强**（新增「不得落 C」的负向断言） |
| `ac2_l0_test.go:606` | `QunarList → tax_unknown` | `QunarList → tax_excluded` | 等强（枚举期望值替换） |
| `basis_step1_test.go:41-44` | `tax_unknown` / `taxConfirmed:false` / 旧 note | `tax_excluded` / `true` / 新 note | 等强 |
| `basis_step1_test.go:238` | 理由文字「口径未确证」 | 「口径已确证为不含税…」 | 仅说明文字 |
| `price_l1_test.go:67-71` | 同上 | 同上 | 等强 |
| `channel_l1_test.go:66-70` | 同上 | 同上 | 等强 |
| `adapter_test.go:300-304` | `PriceBasis != tax_unknown` / note 逐字 | `!= tax_excluded` / note 逐字 | 等强 |
| `parse_price_test.go:141-144` | `!= tax_unknown` | `!= tax_excluded` | 等强 |

**唯一可议的一处（判为可接受，列 P3-8）**：`basis_qunarlist_step3_test.go:78` 把「文档必须含 `tax_unknown`」换成「文档必须含 `tax_excluded`」。这是**换掉一个必含标记**，不是新增 —— 严格讲文档**不再被强制要求提到 `tax_unknown` 字样**。实测该文档**仍然**含 `tax_unknown`（`docs/qunar-list-price-basis.md:7` 的判据说明段），所以**事实上的约束没丢**，只是不再由这条测试钉住。

**问 3：有没有把 `expected` 值改掉但没同步到别的断言？—— 没有（已做全仓交叉核对）。**

- `qunar_list` 的期望值一共在 **11 处**被持有，全部已同步且无一处遗留 `tax_unknown`：
  常量表 `internal/price/basis.go:57`（源）→ 测试 `basis_step1_test.go:41` / `price_l1_test.go:67` / `channel_l1_test.go:66` / `ac2_l0_test.go:606` / `basis_qunarlist_step3_test.go:32,120` / `adapter_test.go:300` / `parse_price_test.go:141` → 事实源 `reference/channel-facts.yaml:919` → 镜像 `reference/channel-facts.md:1016,1052,1086` → 文档 `docs/spec/prd-flight-mcp.md:314` / `docs/spec/skill-flight-price-planner.md:171` / `skills/flight-price-planner/SKILL.md:161` / `docs/step1-symbol-inventory.md:3851`。
- **全仓 `tax_unknown` 残留扫描**（排除 `.git` / 台账 / 历史 L4 报告）：命中的每一处都**不是** qunar_list 的期望值 —— 分别是飞猪侧（`internal/channel/fliggy/fliggy.go:25`、`internal/price/basis_step1_test.go:187,214`、`internal/price/basis.go` 注释）、枚举定义（`internal/price/types.go:43`）、通用错误文案（`internal/channel/channel_l1_test.go:290`、`internal/channel/fliggy/fliggy_contract_test.go:579`）、以及**两处漏改**（见 §③ P2-1 / P3-4）。
- 夹具侧：`testdata/fixtures/multi_channel.json` 与 `internal/price/testdata/*` **不含** qunar_list 的 `priceBasis` 期望值（grep 零命中）；`price.Stamp` 在盖章时覆盖 note ⇒ 夹具不会带着旧文案。
- `QunarListPriceBasisConfirmed()` / `ExpectedQunarListPriceBasis()` 的**调用点全仓只有测试**（grep 结果：定义处 + `basis_qunarlist_step3_test.go` 5 处 + `ac2_l0_test.go:641`）⇒ **语义变更（`== tax_included` → `!= tax_unknown`）无生产侧风险** ✅

### 3.7 L4 golden 基准受影响面 —— ⚠️ **必须换基准复跑**（v1.11 → v1.12）

**（a）`SKILL.md` §3.3 与规格 §3.3 现在逐字一致 —— ✅ 已实证**

我按 v1.11 报告的判定粒度做了字节级比对（§3.3 **不能越界采到 §3.4**）：

| 判定条目 | 规格 v1.12 位置 | `SKILL.md` 位置 | bytes | sha256（前 16 位） | 字节级相同 |
|---|---|---|---|---|---|
| §3.3 整节 | L165–L176 | L155–L166 | 1789 | `e621f3704f8240ea` | ✅ **True** |
| D-05 固定映射表（表头+分隔行+5 行） | L167–L173 | L157–L163 | 1175 | `42c184b02f429654` | ✅ **True** |
| D-06 `note` 列 5 条 | L169–L173 | L159–L163 | 1040 | `30afcf46f1c83b3e` | ✅ **True** |
| D-08 三条硬规则 | L175 | L165 | 520 | `8f72cb33b18df8af` | ✅ **True** |

**（b）五节整体现状（只做事实陈述，不下 L4 判定结论）**

| 节 | 规格 v1.12 | `SKILL.md` | 字节级相同 | 相对 v1.11 基准的变化 |
|---|---|---|---|---|
| §3.1 | L120–L140 | L112–L130 | ❌ 差 **1 行 + 1 空行** = 规格独有的 D-03 说明句 | **无变化**（与 v1.11 报告记录的差异完全相同） |
| §3.3 | L165–L176 | L155–L166 | ✅ | **内容变了**（qunar_list 行 note 列） |
| §6 | L276–L357 | L268–L349 | ✅ | 内容无变化 |
| §7.1 | L360–L381 | L352–L373 | ✅ | 内容无变化 |
| §8（到 §9 前） | L401–L474 | L394–L467 | ✅ | 内容无变化 |

**（c）哪些判定条目会受影响**（对照 `docs/l4-golden-report-v1.11.md` 的 36 条 D-01..D-36 逐条过）：

**内容受影响（3 条）**：

| 条目 | 位置 | 为什么受影响 | 新位置（规格 / SKILL.md） |
|---|---|---|---|
| **D-05** | §3.3 固定映射表整表 | 表内 qunar_list 行的 note 列**逐字换了** ⇒ 表字节变了 | 规格 L167–L173 / SKILL.md L157–L163（SKILL.md 侧行号**未动**） |
| **D-06** | §3.3 `note` 列 5 条 | 5 条里的 qunar_list 那条**逐字换了** ⇒ 5/5 逐字一致的判定物变了 | 规格 L169–L173 / SKILL.md L159–L163 |
| **D-07** | §3.3 `note` 列**三方对正**（PRD §3.2） | 三方里的 PRD §3.2 表**也换了**（PRD v1.14 → v1.15，qunar_list 行 note + priceBasis）⇒ 三方必须重新对正 | 规格 L169–L173 / SKILL.md L159–L163；**PRD §3.2 表**：v1.14 L298–L302 → **v1.15 L310–L314**（+12 行，来自 §1 的 v1.15 变更记录块） |

**仅行号受影响（内容不变，1 条 + 全部 36 条的规格侧行号）**：

- **D-08**（§3.3 三条硬规则）：内容一字未改，但规格侧行号 **L174 → L175**。
- **全部 36 条**：规格「变更记录」新增了 v1.12 一行（`docs/spec/skill-flight-price-planner.md:13`）⇒ **规格侧所有行号整体 +1**；`SKILL.md` 侧**行号一条未动**（§0 指针表 2 行、§3.3 表 1 行都是**等行替换**）。
  （对拍：v1.11 报告 §三 的位移表本身就是「规格侧 +1 / SKILL.md 侧 0」；本轮是**同样的位移再来一次**。）

**（d）结论**：**L4 golden 必须换基准复跑**（基准 = 规格 **v1.12** 的 §3.1 / §3.3 / §6 / §7.1 / §8 五节）。
- 本批**已在三处把这个事实登记好了**：规格变更记录（`docs/spec/skill-flight-price-planner.md:13`）、符号清单 §6.2 变更记录（`docs/step1-symbol-inventory.md:3965`）、结论文档回填动作第 4 条（`docs/qunar-list-price-basis.md:146-147`）。
- **我未跑复跑，也未下 L4 判定结论**（按派工信，PM 另派 worker）。

### 3.8 夹带检查 + 敏感信息扫描 —— ✅ 通过

**（a）逐文件过 diff，找「不该改却改了」的地方 —— 只找到真问题，没有凑数：**

| 检查项 | 期望 | 实测 | 结论 |
|---|---|---|---|
| 生产代码改动面 | 只碰 `internal/price/basis.go` | `git diff --name-only` 排除 docs/reference/skills/_test.go 后 = **只有 `internal/price/basis.go`** | ✅ |
| 判定阈值 R-1..R-10 | 不动 | PRD diff 的 10 个 hunk 全部落在：头部版本行、§1 变更记录块、§3.2 枚举说明行、§3.2 渠道表 + 表下注、§3.3 字段来源表行、§3.3 脚注 ②、§3.4 偏差表 2 行、§3.6.2 段、§7.1 一条**风险说明**、§9 的 AC-2.9 / AC-2.11 / AC-2.13 ⇒ **R-1..R-10 零触碰** | ✅ |
| 错误语义 + 四类失败文案 | 不动 | `internal/mcpserver/reauth.go` **未在本批 diff 内**；PRD §3.7.3 / §4.0 / §4.1 零 hunk ⇒ 四类 `errorType` 与逐字文案**一字未动** | ✅ |
| 对外字段集 / 类型 / 嵌套结构 | 不动 | `internal/mcpserver` 零改动；`internal/price/types.go` 零改动；导出符号集合 diff 为空 | ✅ |
| 工具契约（入参/出参） | 不动 | `internal/mcpserver` 零改动；`golden_tool_schemas.json` 零改动 | ✅ |
| 首批渠道范围 | 不动 | PRD §3.9 / 首批范围相关章节零 hunk；规格 §9 SP-10 首批限定未动（§8.1/§8.2 golden 块字节级相同） | ✅ |
| 其它渠道的固定文案 | 不动 | 见 §3.4.4，四个渠道的 `priceBasis`/`comparable`/`note` 全部零变动 | ✅ |
| 判定规则 / 公式 | 不动 | `ComparableFormula` 常量（`internal/price/basis.go:120`）逐字未动；`EvaluateComparable` 逐字节未动 | ✅ |
| 规格 §6 逐字话术 / §6.4 表 / §7.1 行为表 / §8 两个 golden 块 / SP-1..SP-18 / F-1..F-8 | 不动 | 规格 diff 只有 3 个 hunk（头部版本行、变更记录、与 PRD 的分工指针行、§3.3 表 1 行）；§6 / §7.1 / §8 **字节级相同** | ✅ |

**（b）敏感信息扫描 —— 零命中**

扫描范围 = **全批 281 行新增内容**（`git diff -U0` 的 `+` 行）+ 结论文档全文。

| 类别 | 模式 | 命中 |
|---|---|---|
| cookie / 会话 / token / 授权 | `cookie` / `jsessionid` / `_gc_` / `token` / `authorization` / `bearer` / `session` | **0** |
| `pre` / `csht` / `wps` 头值 | 词边界匹配 | **0** |
| Bella 签名 | `bella` / `sign` / `签名` | **0** |
| 凭证文件路径 | `.config/flight-mcp` / `credentials.json` / `.orca/bots` | **0** |
| 手机号 / 订单号 | 11 位连续数字 / `NNN-NNNN-NNNN` | **0** |
| 长 hex / base64 串 | ≥24 位连续十六进制 | **0** |

- 结论文档全文扫描：唯一命中是 `docs/qunar-list-price-basis.md:104` 的**纪律声明**「仓库里**不存放任何真实 cookie / JSESSIONID / 签名材料 / 真实响应载荷**」⇒ **只是 cookie 名字，没有值** ✅
- 文档里出现的 `fuelTax` / `barePrice` / `fjj` / `constructionFee` / `touchInnerOta` / `bizVendorPrice` / `extparams.businessClassMinPrice` / `rtGoodsInfo` / `TAX_ADD_*` **全部是键名**；`「以下价格不含机建燃油」` 是**上游页面文案**（不是金额）；`10/10`、`153/153`、`74/151`、`36 键`、`91 键`、`3 键` 是**条数/键数**（符合文档自述的「只记键名/类型/条数/布尔/量级」纪律）。
- 「广州→西安 329」是**引自既有文档** `docs/qunar-flight-feasibility.md` §3 的历史比对依据，且**PRD v1.14 上就已经有这句话**（PRD §3.2 `qunar_lowprice` 行「已核实：广州→西安 329 与真实列表页一致」）⇒ 本批只是把它**引用**到新行里，**不是新增金额**。**不判为敏感信息，但登记为 P3-9**（见下）。
- **报告本身**：本报告不含任何 cookie 值、Bella 源码、真实响应体明文。

---

## ③ 问题清单

> **P1（阻断性）：0 条。**
> **P2（合入前应修）：2 条。**
> **P3（建议修 / 可记录不修）：9 条**（其中 P3-6 / P3-7 判为「历史文档按纪律不改」，P3-8 / P3-9 判为「可接受 / 仅登记」⇒ **真正需要动手的是 P3-1..P3-5 中的 5 条**）。

### P2-1 ｜生产代码注释仍断言旧口径，与新常量表直接矛盾

- `internal/qunarlist/parse.go:363`：
  `// 只在解码形态上取 totalPrice ⇒ priceBasis 仍恒为 tax_unknown。`
- `internal/qunarlist/parse.go:434`：
  `// 去哪儿列表的含税口径**未实测确证** ⇒ PriceBasis 恒为 tax_unknown（常量表已定）。`
- 附带：`internal/qunarlist/parse.go:358` 仍写 `151/151 条上两者取值完全相同`，而结论文档的新结构基线是 **153/153**（`docs/qunar-list-price-basis.md:92` / `:159-160`）。
- **影响**：**纯注释，零行为影响**（`price.Stamp` 才是盖章源，`parse.go` 的注释与实际值已不符）。但 `parse.go:434` 这句是给后续维护者看的「口径纪律」说明，写着「常量表已定 tax_unknown」会让人按旧口径改回去 —— 正是本批最想防的回归。
- **建议**：研发把这三处注释改成「口径已实测确证为不含税（`tax_excluded`，见 `docs/qunar-list-price-basis.md`）；`priceBreakdownKnown` 仍为 false」，并把 151 改成 153。

### P2-2 ｜结论文档引用了两个**仓库里不存在**的文件

- `docs/qunar-list-price-basis.md:22` → `docs/handoff-item23-v2prime-price-basis-report.md`（**V2′ 实测报告**，标为「本轮实测报告见…」）
- `docs/qunar-list-price-basis.md:147` → `docs/handoff-item23-l4-rerun-v2prime-note.md`（**L4 复跑派工**）
- 实测：两个路径在仓库里**均不存在**（`docs/handoff-item23-r5-decode-report.md` 存在，`docs/qunar-flight-feasibility.md` 存在）。
- **影响**：**悬空引用**。结论文档是 `price.ExpectedQunarListPriceBasis()` 的**唯一回填判据**，它的证据链指向一份读不到的报告；L4 复跑派工指向一份还没写的派工信。
- **建议**：要么把 V2′ 实测报告入库（若 PM 同意入库），要么把引用改成「报告待入库」；L4 复跑派工等 PM 另派 worker 时补齐。

### P3-1 ｜结论文档内部条数不自洽（151 vs 153）

- `docs/qunar-list-price-basis.md:95`（F5 行）仍写「实测 **74/151** 条有该键」，而同文档 L92（F2 行）已更新为「**153/153**」、L159-160 已更新为「**153** 条航班」⇒ 同一文档两个基线。
- **建议**：F5 行的 151 一并核成实际值（若 V2′ 那批确实是 153 条，应改 153）。

### P3-2 ｜golden 夹具 `notes[]` 说明文字仍写旧口径

- `testdata/golden/golden_merged_sorted.json:22` 与 `internal/price/testdata/golden_merged_sorted.json:22`（两份**逐字节相同**，已 `cmp` 核实）：
  `"本批三条渠道的 comparable 均为 false（…；qunar_list 与 fliggy_domestic 的 priceBasis 是 tax_unknown 口径未确证），因此 cheapest 为 null（…）。"`
- **为什么测试没红**：`internal/price/golden_step1_test.go:76`（`TestGoldenSorted`）只比对排序结果的 **`(channel, totalPrice, kind)` 三元组**（AC-2.6 的口径）与 `cheapest`/`cheapestAny`；夹具的 `notes[]` 数组**不被断言**（结构体里有 `Notes []string` 字段但测试未用）。
- **影响**：文字与事实相反（qunar_list 现在是 `tax_excluded`），但**不影响任何断言**。
- **建议**：改这两行说明文字（注意 `fixtureSha256` 只对**夹具**生效，golden 文件自身改 `notes[]` 不触发 sha 失配）。

### P3-3 ｜结论文档「逐字文案联动」清单写「五处」，实际是 6 处

- `docs/qunar-list-price-basis.md:143-145`：列了 `basis.go` → PRD §3.2 → 规格 §3.3 → `SKILL.md` §3.3 → `channel-facts.yaml` = 5 处，**未列 `reference/channel-facts.md` 镜像**（实为第 6 处，且镜像里有 2 处出现）。
- 该措辞是 HEAD 既有文本（**不是本批引入**），但本批**确实同时改了镜像** ⇒ 清单不完整。
- 对照：PRD v1.15 变更记录的落点清单 ③（`docs/spec/prd-flight-mcp.md:145`）**写对了**（含「**与镜像** `reference/channel-facts.md`」）。
- **建议**：把结论文档的「五处」改成「六处（含 yaml 镜像 `reference/channel-facts.md`）」。

### P3-4 ｜台账 §一 指针仍是旧版本（**本轮不要求改，仅报备**）

- `docs/progress-log.md:27`（§一 审核入口行）仍指 **PRD v1.14** / 规格 **v1.11**；`docs/progress-log.md:35`（Phase 3 skill 行）同。
- 台账**全文无「v1.15」** ⇒ 尚未出现 PRD v1.15 / 规格 v1.12 字样。
- 按派工信，本轮**不要求**台账改动（PM 会自己改）⇒ **只报备，不判问题**。

### P3-5 ｜`docs/qunar-list-price-basis.md:143` 之外还有一处口径纪律与实现不同步（信息项）

- 文档「回填动作」第 5 条（`docs/qunar-list-price-basis.md:148-149`）写「同步 `reference/channel-facts.yaml` 的 `tax_included_verified` 与 `meta.comparable_formula` 相关事实」。
- 实测：yaml 里 `meta.comparable_formula` **本批未改**（公式本身也没变，**不需要改**）；改的是 `channels.qunar_list.tax_included: true→false` 与 `tax_included_verified: false→true`（`reference/channel-facts.yaml:674-679`）。
- **提示**：字段名 `tax_included_verified: true` 与 `tax_included: false` 并列，字面容易被读成「已核实含税」。语义上它是「**含税与否已核实**」（核实结果 = 不含税），注释里写清了 ⇒ **判为信息项，不算缺陷**；但若下游有脚本按字段名直觉取用，值得在 yaml 里补一句说明。

### P3-6 ｜`docs/flight-mcp-go-plan.md` 仍写旧文案（**历史文档，按纪律不改**）

- `docs/flight-mcp-go-plan.md:818`（`qunar_list` 行的 `tax_unknown` + 旧 note）与 `:858`（旧 note）。
- **判定：不算问题** —— 台账 `docs/progress-log.md:423` 明确「**历史文档不改**：`HANDOVER.md`、`reference/python/README.md`、`docs/flight-mcp-go-plan.md`、`docs/fliggy-*.md` 等是迁移期历史记录」⇒ 本批遵守了纪律。
- **仅报备**：若 owner 审核时把方案文档当活文档读，需知道它停在旧口径。

### P3-7 ｜`docs/l4-golden-report.md`（旧基准报告）含旧文案（**历史报告，按纪律不改**）

- `docs/l4-golden-report.md:29`（D-06 行）含旧 note。
- **判定：不算问题** —— 当前基准报告是 `docs/l4-golden-report-v1.11.md`（2026-12-07 22:08）；`docs/l4-golden-report.md`（2026-12-06 21:40）与 `docs/l4-golden-report-v1.6.md` 是历史留档。**仅报备**。

### P3-8 ｜结论文档「必含 `tax_unknown`」的测试标记被换掉（**判为可接受**）

- `internal/price/basis_qunarlist_step3_test.go:78`：必含标记由 `"tax_unknown"` 换成 `"tax_excluded"` ⇒ 文档**不再被强制要求出现 `tax_unknown` 字样**（实测文档仍含，见 `docs/qunar-list-price-basis.md:7`）⇒ **事实约束未丢**，但少了一道测试钉。**不判为缺陷**。

### P3-9 ｜PRD 新增行引用了一个金额「广州→西安 329」（**判为不构成敏感信息**）

- `docs/spec/prd-flight-mcp.md:364`（§3.4 新增行）与 `docs/qunar-list-price-basis.md:68` 都引用了「广州→西安 329 与真实列表页一致」。
- 该金额**引自既有文档** `docs/qunar-flight-feasibility.md` §3（2026-12-05），且**PRD v1.14 上已存在同一句**（§3.2 `qunar_lowprice` 行）⇒ **不是本批新增的金额**，也不是凭证/载荷。
- 与结论文档自述的「真实载荷、真实金额不进任何文档或夹具」（`docs/qunar-list-price-basis.md:14-15`）有**口径张力**：那句纪律针对的是**本渠道的 V2′ 实测载荷**（本批遵守了，只记键名/条数/量级）。**仅登记，不判问题**。

---

## ④ 风险扫描结果

| 风险面 | 扫描方法 | 结果 |
|---|---|---|
| 未知基线 / 别人推进工作树 | `git rev-parse HEAD` + `git status --porcelain | md5` 前后各一次 | 前后**完全一致**（`f1ca34c` / `6f08d52d…`），复核期间**无人推进** ✅ |
| 复核自身越权 | 全程只读；写入只在 `/tmp/fm-item23-taxexcluded-review/` | 仓库文件**零改动**（收尾指纹自证） ✅ |
| 触网 | 测试前先扫 `--include='*_test.go'` 的真实上游域名 / `exec.Command` / `credentials.json` 路径 | `internal/cdp` 测试走 `fakeCDP` 假 runner（`internal/cdp/cdp_test.go:242` `newTestRunner`），**不拉浏览器**；`internal/qunarlist` 测试用 `filepath.Join(dir, ...)` 临时目录 + 假上游；**无一条测试读 `~/.config/flight-mcp/credentials.json`** ⇒ 全量 `go test` 零出网 ✅ |
| 凭证泄露进仓库 | 全批 281 行新增 + 结论文档全文，6 类模式扫描 | **零命中** ✅ |
| `comparable` 被悄悄改成 true | `EvaluateComparable` / `BasisComparable` 函数体与 HEAD **逐字节 diff = 空**；全仓搜 qunar_list 专属可比分支 = 0 | **仍为 false** ✅ |
| 对外枚举值集合变化 | `PriceBasisTaxExcluded` 在 HEAD 的 `internal/price/types.go:41` **已存在** | **未变化**（不是 2→3） ✅ |
| 夹带改动 | 生产代码改动面 = **仅 `internal/price/basis.go`**；PRD 10 个 hunk 逐个归位 | **无夹带** ✅ |
| 断言被削弱 | 逐条比对 17 处被改断言的强弱方向 | **无「等于→非空」式变弱**；1 处全表兜底断言被更强的文档支撑型断言取代 ✅ |
| L4 基准失效 | §3.3 内容变 + 规格侧行号整体 +1 | **必须换基准 v1.11 → v1.12 复跑**（PM 另派 worker）⚠️ |
| 台账指针漂移 | 台账 §一 / Phase 3 行仍指 PRD v1.14 / 规格 v1.11 | **本轮不要求改**，PM 自改 ⚠️ |
| 并发写入者留半成品 | 收尾 `git status --porcelain | md5` 与开工值一致；无未跟踪文件 | **无半成品** ✅ |

**未做 / 未验证的事（明确声明）**：

1. **没有跑 L4 golden 复跑**，**没有下 L4 判定结论**（派工信要求 PM 另派 worker）。我只做了「受影响条目定位 + §3.3/§6/§7.1/§8 字节级对平」。
2. **没有验证 V2′ 实测证据本身**（上游真机那轮）。本轮只核对「文档陈述 ↔ 常量表 ↔ 契约测试」三者自洽，**不核对上游事实**。
3. **没有评估新文案「票面价不含机建与燃油」对用户的说服力 / 与低价库口径张力的处置** —— 那是 owner 裁 F6 的事（文档已登记为开放项）。

---

## ⑤ 实际用量

| 项 | 数量 |
|---|---|
| **模型调用数** | **≈ 46**（预算 ≤ 55 ✅） |
| **工具调用数** | **≈ 47**（预算 ≤ 90 ✅） |

工具调用构成：`Bash` 43 次（含 4 次输出超限落盘后 `Read` 回读）、`Read` 2 次、`Write` 3 次（1 个核对脚本 + 1 个核对脚本 + 本报告；**全部写在 `/tmp/fm-item23-taxexcluded-review/`**）。

---

## 附：可复核清单（本报告每条结论的复现命令）

```sh
cd /Users/liyang129/orca/workspaces/flight-mcp/sandperch
git rev-parse HEAD                                   # f1ca34c…
git status --porcelain | md5                         # 6f08d52d4fbfcc433b6d199c63bb1671
git diff --stat                                      # 15 files changed, 281 insertions(+), 125 deletions(-)
gofmt -l . ; go build ./... ; go vet ./...           # 三者均零输出
go test ./... -count=1 -v                           # exit=0，0 FAIL；15 包 / 421 顶层 / 206 子用例
go test ./internal/price/ -count=1 -v \
  -run 'TestQunarListBasis|TestComparablePerChannel|TestBasisTableVerbatim|TestL0_TCAC2_0[19]|TestL0_TCAC2_1[13]'
git show HEAD:internal/price/types.go | grep -n PriceBasis   # HEAD 上已有 tax_excluded
git diff --name-only -- internal/mcpserver/          # 0
git diff --name-only | grep -v '_test.go' | grep -vE '^(docs|reference|skills)/'   # 只有 internal/price/basis.go
```

逐字文案 sha256 核对脚本：`/tmp/fm-item23-taxexcluded-review/note_check.py`（7 处命中，sha256 全等 `5aa9c888…`）。
L4 五节字节级核对脚本：`/tmp/fm-item23-taxexcluded-review/golden_sections.py` / `golden_sections2.py` / `golden_sections3.py`。
全量测试日志：`/tmp/fm-item23-taxexcluded-review-testlog.txt`。
