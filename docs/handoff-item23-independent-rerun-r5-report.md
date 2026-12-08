# 独立复跑报告（第 5 轮段 2 之后 · 零触网 · 实现基线自证 + 对外契约未变）

> 派工：PM（李阳-项目经理）｜item 23
> 实现基线 commit：**`b181d6a`**（= 第 5 轮段 2 真机跑的同一个实现基线）
> 复跑执行：独立 worker（零触网 / 零登录 / 零上游请求）
> 报告路径：`/tmp/fm-item23-independent-rerun-r5-report.md`（PM 入库）

---

## 零、结论速览

| 项 | 结论 |
| --- | --- |
| **工具链零输出** | ✅ `gofmt -l .` 空 / `go build ./...` 0 / `go vet ./...` 0 |
| **全量测试** | ✅ `go test ./... -count=1` **0 FAIL**（顶层 421 + 子用例 206 = 627 PASS；15 包 ok） |
| **对外契约未变** | ✅ **字段集/类型/嵌套结构零变化**（由 `TestGoldenToolSchemas` 逐字节 golden 断言锁死）；**固定文案有 2 处按 PRD 收口改动**（详见 §4.2，逐处给依据） |
| **四类失败逐字文案** | ✅ 与 PRD §3.7.3 **字节级一致**（PRD / 规格 §6.4 / SKILL.md §6.4 / 代码 `reauth.go` **五处全等**） |
| **口径自证** | ✅ **可执行**证明：首批三渠道全部不可比 ⇒ `price.Cheapest` **结构性恒 `null`**、`cheapestAny` 与逐渠道升序列表照常出 |
| **L4 基准是否受影响** | ⚠️ **已触及**（规格 §6.2/§6.4/§7.1 + `SKILL.md` 同步），**但 L4 换基准复跑已在 `784077e` 完成且基准物自 `90c184d` 起未再变 ⇒ 本轮不需要重跑** |
| **硬边界遵守** | ✅ 零触网（`GOPROXY=off`）/ 零登录 / 零上游请求 / **未读任何凭证文件** / **共享工作树零写入** |

**实际用量：模型调用 ≈ 14 次 / 工具调用 ≈ 21 次**（预算 ≤40 模型调用 / ≤60 工具调用，均未超）。

---

## 一、执行环境与方法

### 1.1 干净检出（仓库外）

```sh
git -C /Users/liyang129/orca/workspaces/flight-mcp/sandperch archive b181d6a | tar -x -C /tmp/fm-item23-r5-check
```

- 检出目录：**`/tmp/fm-item23-r5-check`**（仓库外临时目录）
- 共享工作树**只读**用于 `git archive` / `git diff`，**零写入**
- 本轮所有命令在该临时目录内执行

### 1.2 基线一致性前置核对

| 核对项 | 结果 |
| --- | --- |
| `git diff --name-only b181d6a 784077e -- '*.go' '*.js' '*.json' '*.yaml' '*.sh'` | **空** ⇒ 派工信所述「其后为纯 docs 提交」**成立** |
| `git diff --name-only 759ba9a HEAD -- '*.go' '*.js' '*.json' '*.yaml' '*.sh'` | **空** ⇒ PM 在本轮期间前移的 4 个提交（`bf0f9b4` / `dc607c2` / `451a9a9` / `1f34f11`）**均为纯 docs** |
| `git diff --name-only b181d6a HEAD -- '*.go' '*.js' '*.json' '*.yaml' '*.sh'` | **空** ⇒ **`b181d6a` 至今实现代码零改动** ⇒ 干净检出 `b181d6a` **仍代表当前实现基线**（不需 rebase / 回退 / stash） |

### 1.3 工具链（零触网）

本机 `go` 为 1.24.3，`go.mod` 要求 `go >= 1.25.0` ⇒ 需 toolchain。`golang.org/toolchain@v0.0.1-go1.25.0.darwin-arm64` **已在本地 module cache**（`/Users/liyang129/go/pkg/mod/`），**直接调用其自带 `go` 二进制**，全程 `GOPROXY=off`（禁止任何模块代理访问）⇒ **零触网**。

```sh
TC=/Users/liyang129/go/pkg/mod/golang.org/toolchain@v0.0.1-go1.25.0.darwin-arm64/bin/go
export GOTOOLCHAIN=local GOFLAGS=-mod=mod GOPROXY=off
```

> 注：首次试跑时 `GOPROXY=off` + `GOSUMDB=off` 组合导致 toolchain 自动下载校验失败，报 `verifying module: checksum database disabled by GOSUMDB=off` —— 这是**环境配置问题，不是代码问题**；改用 cache 内已有工具链后消除。

---

## 二、工具链零输出（第 2 项）

在 `/tmp/fm-item23-r5-check` 内执行：

| 命令 | 输出 | 退出码 |
| --- | --- | --- |
| `gofmt -l .` | **空**（无任何文件需格式化） | 0 |
| `go build ./...` | **空** | 0 |
| `go vet ./...` | **空** | 0 |

✅ **三项零输出全部达成。**

---

## 三、全量测试（第 3 项）

```sh
"$TC" test ./... -count=1 -v > /tmp/fm-r5-test-v.txt 2>&1   # 退出码 0
```

### 3.1 本轮实数与历史口径对比

派工信引用的「第 3 轮 = 顶层 391 / 子 567」**不是仓库文档里的原始口径**。仓库内第 3 轮报告（`docs/handoff-item22-item23-independent-rerun-report.md:32-33`）的原始口径是：

| 口径 | 原始定义 | 第 3 轮（`784d7fb`） | **本轮（`b181d6a`）** | 差额 |
| --- | --- | --- | --- | --- |
| **顶层用例数** | `--- PASS`（0 缩进） | **391** | **421** | **+30** |
| **子用例数** | `    --- PASS`（4 缩进） | **176** | **206** | **+30** |
| **合计 PASS** | 顶层 + 子用例 | 567 | **627** | **+60** |
| **FAIL** | `--- FAIL` | 0 | **0** | — |
| **SKIP** | `--- SKIP` | 0 | **0** | — |
| **包数（ok）** | `^ok  ` 行 | **15** | **15** | 0 |

> **口径澄清（重要）**：派工信写的「顶层 391 / **子 567**」中，**567 是「顶层+子」的合计**（391 + 176），**不是**子用例数。子用例数是 **176**。本轮已按**同一口径**在 `784d7fb` 上实跑复核，**逐位复现**了 391 / 176 / 567 / 15 四个数（见 §7 证据）⇒ 两侧口径同源，**+30 / +30 / +60 的差额可比**。

### 3.2 差额来源（+60 PASS 的归属）

`784d7fb..b181d6a` 之间新增的测试文件（全部为新渠道能力与登录判据的配套测试）：

| 新增测试文件 | 行数 | 归属 |
| --- | --- | --- |
| `internal/qunarlist/decode_test.go` | 424 | 去哪儿列表 `data` 编码串解码器 |
| `internal/price/basis_qunarlist_step3_test.go` | 212 | 去哪儿列表含税口径回填判据 |
| `internal/qunarlist/decode_safety_test.go` | 169 | 解码器安全护栏（尾块/对合性） |
| `internal/qunarlist/parse_price_test.go` | 165 | 取价字段两级回退 + 嵌套兜底 |
| `internal/credential/loginstate_test.go` | 103 | 登录态标志家族判据 |
| `scripts/qunar-bella-sidecar/test/selftest.js` | 40 | 侧车反自动化断言（浏览器侧） |

另有 3 个既有测试文件被**改写**（`internal/cdp/cdp_test.go`、`internal/cdp/domain_session_test.go`、`internal/coverage/coverage_l2_test.go`、`internal/mcpserver/reauth_internal_test.go`），改写后用例数亦随之变化。

**判定：+60 PASS 全部来自新增/改写的测试用例本身，无一条是新增的失败或跳过。**

### 3.3 15 个包清单（全部 `ok`）

```
flight-mcp/internal/apperr            flight-mcp/internal/mcpserver
flight-mcp/internal/cdp               flight-mcp/internal/price
flight-mcp/internal/channel           flight-mcp/internal/qunarlist
flight-mcp/internal/channel/fliggy    flight-mcp/internal/redact
flight-mcp/internal/channel/qunar     flight-mcp/internal/sidecar
flight-mcp/internal/coverage          flight-mcp/internal/suggest
flight-mcp/internal/credential        flight-mcp/internal/geo
flight-mcp/internal/httpx
```

✅ **`go test ./... -count=1` 0 FAIL。**

---

## 四、对外契约未变（逐条 + 行号）（第 4 项）

比对基准：**`784d7fb`（第 3 轮基线）→ `b181d6a`（本轮）**。

### 4.1 `internal/mcpserver` 出参结构 / 字段集 —— ✅ **未变（机器断言锁死）**

**结论先行：字段集、类型、嵌套结构、工具名、出参 schema 全部零变化。** 依据三层：

#### (1) 出参结构体文件逐个零 diff

```
internal/mcpserver/types.go       改动行数标记数 = 0   ← 所有 DTO 定义
internal/mcpserver/schema.go      改动行数标记数 = 0   ← 出参 schema 生成
internal/mcpserver/tools.go       改动行数标记数 = 0   ← 工具定义
internal/mcpserver/mapping.go     改动行数标记数 = 0   ← 报价 → DTO 映射
internal/mcpserver/itinerary.go   改动行数标记数 = 0
internal/mcpserver/server.go      改动行数标记数 = 0
```

`internal/mcpserver` 在该区间的**全部**改动只有 3 个文件：`aggregate.go`、`reauth.go`、`reauth_internal_test.go`（其中 2 个是 `.go` 实现、1 个是测试）。

关键结构体**逐字未变**（`internal/mcpserver/types.go`）：

```go
// internal/mcpserver/types.go:146-155
type Coverage struct {
    ChannelsQueried    []string         `json:"channelsQueried"`
    ChannelsSucceeded  []string         `json:"channelsSucceeded"`
    ChannelsSkipped    []ChannelSkipped `json:"channelsSkipped"`
    ChannelsFailed     []ChannelFailed  `json:"channelsFailed"`
    DepAirportsQueried []string         `json:"depAirportsQueried"`
    ArrAirportsQueried []string         `json:"arrAirportsQueried"`
    Partial            bool             `json:"partial"`
    Note               string           `json:"note"`     ← 类型仍是 string，未加字段未改类型
}
```

`Quote`（`types.go:87-115`，26 个字段，含 `priceBasis` / `comparable` / `note`）与 `MultiSourceData`（`types.go:171` 含 `cheapestAny`）**均零改动**。

#### (2) 八工具出参 schema 的逐字节 golden 断言（**决定性证据**）

`internal/mcpserver/testdata/golden_tool_schemas.json`（117,769 字节）是**八个工具出参 schema 的逐字节 golden 快照**（PRD §12 交付物 13），由 `internal/mcpserver/golden_tool_schemas_test.go` 的 `TestGoldenToolSchemas`（`:69`）断言：归一化后与 golden **逐字节比**，不一致就红。

- 该 golden 文件在 `784d7fb..b181d6a` 之间 **`git diff` 为空** ⇒ **逐字节未变**
- 本轮 `go test` 中 **`--- PASS: TestGoldenToolSchemas (0.01s)`** ✅
- 配套的 `--- PASS: TestGoldenToolSchemasTwoCopiesIdentical` ✅（仓库根 `testdata/golden/` 与包内两份副本一致）

⇒ **出参 schema 零变化由机器断言直接证明**，不依赖人工推断。

#### (3) `internal/mcpserver` 的两处 diff 逐处说明（**不只看文件名**）

派工信要求「不得只看『文件名变了』就下结论」。`aggregate.go` / `reauth.go` **确有 diff**，逐处判定如下：

| # | 文件:行 | 改动 | 是否触及对外字段 | 依据 |
| --- | --- | --- | --- | --- |
| 1 | `aggregate.go:60` | `qunarPartialNote` 逐字由「去哪儿低价库**不覆盖新机场**…」改为「去哪儿低价库**不覆盖大兴/浦东/天府**…」 | **是 —— 但改的是 `coverage.note` / `data.notes[]` 的**取值**，不是字段集 | PRD v1.13 变更记录 L118/L121/L350/L684/L1439（AC-5.11）明确要求逐字改为「大兴/浦东/天府」，并**明确「对外字段集/类型/嵌套结构一律未变」**（PRD L127）；该句在 `data.notes[]` 与 `coverage.note` 双写 |
| 2 | `aggregate.go:143`（新增内部字段）、`aggregate.go:296-302` | `aggResult` 内部结构体新增 `CoverageGap bool`，并据此置位 | **否** | `aggResult` 是**内部聚合中间态**，非 DTO；`Coverage` DTO 字段集未变（见 (1)） |
| 3 | `aggregate.go:626-641`（`CoverageNote()`） | 由「本次比价基于 N 个渠道，X 个渠道失败…」汇总串改为「有覆盖缺口 ⇒ 逐字承载 `qunarPartialNote`；无覆盖缺口 ⇒ 空字符串」 | **是 —— 改的是 `coverage.note` 的**取值规则**，不是字段集 | PRD v1.13 L121/L123 写死该取值规则，L1439（AC-5.11）④ 明确「`coverage.note` 的类型仍是 string、`data.notes` 的类型仍是数组（对外字段集与类型零变化）」；「本次比价基于 N 个渠道」按 PRD L123/L473/L1257 明确是 **skill 输出层话术、不是 MCP 字段取值**，skill 侧从 `coverage.channelsSucceeded` 自算 N |
| 4 | `reauth.go:38-43` | `msgLoginStateMissing` 括号内「缺 `JSESSIONID`」→「缺**登录态标志**」 | **是 —— 改的是失败文案取值** | PRD v1.14 变更记录 L111/L112（**五处逐字同步**：PRD §3.7.3 / §7.1 / 规格 §6.4 / `SKILL.md` §6.4 / `reauth.go`）；L114 明确「四类失败的 `errorType` **一字未动**（只有 `login_state_missing` 的**文案**随真实原因改）」⇒ **文案变、errorType 不变** |
| 5 | `reauth.go` 其余三个常量 | **零改动** | 否 | `msgBrowserUnavailable` / `msgLoginAbandoned` / `msgCredentialStoreUnwritable` 逐字未变 |

**小结**：**字段集 / 类型 / 嵌套结构 / 工具名 / 出参 schema 零变化（机器断言 + 零 diff 双证）**；变的是 **2 处固定文案的取值**（`qunarPartialNote` 的机场写法、`login_state_missing` 的括号内容），**均由 PRD 先行收口并四处逐字同步**，PRD 自身也确认「对外字段集与类型零变化」。

#### (4) `errorType` 零变化

`internal/apperr/apperr.go` 在该区间**仅改注释**（L86-87：补「登录态标志」的解释），**`errors.New("login state missing")` 等错误哨兵的字符串一字未动** ⇒ 四类失败的 `errorType` 零变化，与 PRD L114 一致。

### 4.2 `internal/price/basis.go` 常量表与固定文案 —— ✅ **未变**

**该文件的全部 diff 是「新增」**（`git diff --numstat` 显示 **36 行新增、0 行删除**），**无一行删除或改写**。

| 项 | 判定 | 行号 |
| --- | --- | --- |
| `bases` 常量表（5 个渠道的 `kind`/`priceBasis`/`note`/`taxConfirmed`/`defaultDetailLevel`） | ✅ **逐字未变** | `internal/price/basis.go:43-92` |
| `ComparableFormula`（comparable 唯一公式串） | ✅ **未变** | `internal/price/basis.go:120` |
| `EvaluateComparable`（公式求值） | ✅ 未变 | `internal/price/basis.go:126-128` |
| `BasisComparable` / `QuoteComparable` | ✅ 未变 | `internal/price/basis.go:135-141` / `:152-161` |
| `FliggyPriceBasisDocPath` / `ExpectedFliggyDomesticPriceBasis` / `FliggyPriceBasisConfirmed` | ✅ 未变 | `internal/price/basis.go:194` / `:218` / `:254` |
| **新增**：`QunarListPriceBasisDocPath` / `ExpectedQunarListPriceBasis` / `QunarListPriceBasisConfirmed` | ➕ 新增（**新增块，不改既有行**） | `internal/price/basis.go:262` / `:281-287` / `:292` |

**新增函数的注释明确自证「不参与运行时判定」**（`basis.go:276`）：

> 「这个函数是『回填判据』，供契约测试与回填流程使用；**comparable 仍然由公式自动推出**，本函数不参与运行时判定。」

⇒ **常量表与既有固定文案零变化**；新增的只是去哪儿列表渠道的**回填判据钩子**（供契约测试与回填流程用），**不在运行时路径上**。

### 4.3 四类失败逐字文案 —— ✅ **与 PRD §3.7.3 字节级一致（五处全等）**

**脚本比较**：`/tmp/fm-r5-scripts/compare4.py`（`python3 -I` 隔离运行），比较 5 个来源的 `UTF-8` 字节：

| 失败类型 | PRD(b181d6a) §3.7.3 | PRD(HEAD) §3.7.3 | 规格 §6.4 | SKILL.md §6.4 | 代码 `reauth.go` | 字节相等 |
| --- | --- | --- | --- | --- | --- | --- |
| `browser_unavailable` | 135 B | 同 | 同 | 同 | 同 | ✅ |
| `login_abandoned` | 111 B | 同 | 同 | 同 | 同 | ✅ |
| `login_state_missing` | 171 B | 同 | 同 | 同 | 同 | ✅ |
| `credential_store_unwritable` | 167 B | 同 | 同 | 同 | 同 | ✅ |

四类的**实际逐字内容**（全部五处相同）：

```
browser_unavailable:
  没能拉起本地浏览器，无法完成去哪儿登录。请手动安装/允许 Chrome 后重试，或先看其他渠道的结果。
login_abandoned:
  去哪儿登录没有完成，本次比价未包含去哪儿列表渠道。其他渠道的结果不受影响。
login_state_missing:
  去哪儿登录看起来成功了，但没拿到登录态（缺登录态标志），本次去哪儿渠道未启用。可以再试一次，或先看其他渠道的结果。
credential_store_unwritable:
  登录成功了，但凭证没能保存到本地（无法写入 ~/.config/flight-mcp/credentials.json）。本次去哪儿渠道未启用，请检查该目录权限。
```

**脚本判定输出**：`总判定：四类文案在四处逐字一致（字节级）`，且逐类 `eq_bytes=True`（PRD 与 code 的 `encode()` 结果 `==`）。

> **对照口径说明**：`login_state_missing` 这一条在 `784d7fb` 时是「缺 JSESSIONID」，本轮是「缺**登录态标志**」—— **文案确实变了**，但**同一批次内 PRD / 规格 / SKILL.md / 实现四处同步改到位**（PRD v1.14 变更记录 L111 要求的「五处逐字同步」），故**与 PRD §3.7.3 逐字一致这一验收条件成立**。这与「三方共享逐字话术不可单侧改」的既有约束**方向一致**（不是单侧改）。

---

## 五、口径自证（第 5 项）

### 5.1 `comparable` 公式只由 `priceBasis` + `kind` 推出

| 环节 | 位置 | 内容 |
| --- | --- | --- |
| 公式唯一串 | `internal/price/basis.go:120` | `comparable = (kind == flight_detail && priceBasis == tax_included)` |
| 公式求值（**唯一实现**） | `internal/price/basis.go:126-128` | `EvaluateComparable(kind, priceBasis) = kind == KindFlightDetail && priceBasis == PriceBasisTaxIncluded` |
| 按渠道查表 | `internal/price/basis.go:135-141` | `BasisComparable(id)` → `EvaluateComparable(b.Kind, b.PriceBasis)` |
| 按报价判定 | `internal/price/basis.go:152-161` | `QuoteComparable(q)` → 同公式 + 附加条件「只能让 comparable 更容易为 false，不得更容易为 true」 |
| 出参盖章 | `internal/mcpserver/mapping.go:89` | `Comparable: price.QuoteComparable(q)` |

`basis.go:168` 的注释明确：「**comparable 不在这里赋值：它由 `QuoteComparable` 从盖好的 kind 与 priceBasis 推导**」⇒ **无手改 comparable 的第二处口径**。

### 5.2 首批三渠道的 `kind` / `priceBasis` 判定（逐条）

首批参与比价的渠道（`internal/mcpserver/aggregate.go:71-75`）：`qunar_lowprice` / `qunar_list` / `fliggy_domestic`。

| 渠道 | `kind` | `priceBasis` | `comparable` | 依据 |
| --- | --- | --- | --- | --- |
| `qunar_lowprice`（去哪儿低价库） | `route_min` | `tax_included` | **false**（`kind != flight_detail` ⇒ **恒 false**） | `basis.go:45-51` |
| `qunar_list`（去哪儿列表） | `flight_detail` | `tax_unknown` | **false**（`priceBasis != tax_included`） | `basis.go:54-60` |
| `fliggy_domestic`（飞猪国内） | `flight_detail` | `tax_unknown` | **false**（同上） | `basis.go:63-69` |

⇒ **首批三渠道全部不可比**。

### 5.3 `price.Cheapest` 结构性恒 `null` —— ✅ **可执行证明**

**代码路径**：

```
internal/price/sort.go:77   func Cheapest(offers []Offer) *Offer { return selectBest(offers, true) }   ← requireComparable=true
internal/price/sort.go:96-108  selectBest：if requireComparable && !QuoteComparable(o.Quote) { continue }
                                ⇒ 全部不可比 ⇒ 循环全部 continue ⇒ best 恒为 nil ⇒ 返回 nil
internal/price/sort.go:85   func CheapestAny(offers []Offer) *Offer { return selectBest(offers, false) }  ← 不要求可比
internal/price/sort.go:63   func SortOffers(offers []Offer) []Offer                                    ← 逐渠道升序，不看 comparable
internal/mcpserver/tools.go:491  Cheapest:    nil,          ← 初值 nil
internal/mcpserver/tools.go:500  if best := price.Cheapest(kept); best != nil { ... }   ← nil ⇒ 不赋值 ⇒ 出参保持 null
internal/mcpserver/tools.go:504  if best := price.CheapestAny(kept); best != nil { ... } ← 照常出
```

**实测**（在 `/tmp` 副本内加临时探针 `internal/price/zz_r5_probe_test.go`，**跑完即删**，不入库）：

```
BasisOf(qunar_lowprice  ) kind=route_min      priceBasis=tax_included   BasisComparable=false
BasisOf(qunar_list      ) kind=flight_detail  priceBasis=tax_unknown    BasisComparable=false
BasisOf(fliggy_domestic ) kind=flight_detail  priceBasis=tax_unknown    BasisComparable=false
offer[0] channel=qunar_lowprice   Stamp 后 kind=route_min      priceBasis=tax_included   QuoteComparable=false total=33000
offer[1] channel=qunar_list       Stamp 后 kind=flight_detail  priceBasis=tax_unknown    QuoteComparable=false total=38000
offer[2] channel=fliggy_domestic  Stamp 后 kind=flight_detail  priceBasis=tax_unknown    QuoteComparable=false total=43000
✅ Cheapest = nil（首批三渠道全部不可比 ⇒ price.Cheapest 结构性恒 null）
✅ CheapestAny = channel qunar_lowprice totalCents 33000（任何 kind 都算，照常出）
✅ 逐渠道升序列表 = [qunar_lowprice qunar_list fliggy_domestic]
--- PASS: TestR5Probe_FirstBatchAllIncomparable (0.00s)
```

> 补充：探针走的是 `NewQuote` → `Stamp` 的**真实盖章路径**（`basis.go:300-311`），即 `kind`/`priceBasis` 由常量表盖章后由 `QuoteComparable` 推导，**不是手工赋值** ⇒ 与运行时行为同源。

**与段 2 实测对得上**：段 2 真机跑（`qunar_list` 落 `flight_detail` + `tax_unknown`）⇒ `comparable=false`；`qunar_lowprice` 走 `route_min` ⇒ **恒 false** ⇒ 三渠道全不可比 ⇒ `price.Cheapest` 结构性 `null`，`cheapestAny` 与逐渠道升序列表照常出。✅ **口径与实测一致。**

---

## 六、L4 基准是否受影响（第 6 项）

### 6.1 `784d7fb..b181d6a` 改动的全部文件（**42 个**）

**代码 / 事实源（20 个）**：

```
internal/apperr/apperr.go                        M  （仅注释）
internal/cdp/cdp.go                             M
internal/cdp/cdp_test.go                        M
internal/cdp/domain_session_test.go             M
internal/coverage/coverage_l2_test.go           M
internal/credential/loginstate.go               A
internal/credential/loginstate_test.go          A
internal/mcpserver/aggregate.go                 M  ← 覆盖缺口落位（见 §4.1(3)）
internal/mcpserver/reauth.go                    M  ← login_state_missing 文案（见 §4.1(4)）
internal/mcpserver/reauth_internal_test.go      M
internal/price/basis.go                         M  ← 仅新增回填判据钩子
internal/price/basis_qunarlist_step3_test.go   A
internal/qunarlist/decode.go                    A
internal/qunarlist/decode_safety_test.go        A
internal/qunarlist/decode_test.go               A
internal/qunarlist/parse.go                     M
internal/qunarlist/parse_price_test.go          A
reference/channel-facts.yaml                    M  ← qunar_list 上游事实（解码后结构 / 取价字段）
scripts/qunar-bella-sidecar/lib/browser.js      M
scripts/qunar-bella-sidecar/test/selftest.js    A
```

**文档（22 个）**：`docs/handoff-*.md`（14）、`docs/progress-log.md`、`docs/l4-golden-report-v1.10.md`、`docs/qunar-list-price-basis.md`、`docs/step1-symbol-inventory.md`、`docs/spec/prd-flight-mcp.md`、`docs/spec/skill-flight-price-planner.md`、`skills/flight-price-planner/SKILL.md`。

### 6.2 判定：**已触及** L4 基准五节与 `SKILL.md`

L4 golden 的**基准**＝规格 `docs/spec/skill-flight-price-planner.md` 的 **§3.1 / §3.3 / §6 / §7.1 / §8** 五节；**被比对物**＝`skills/flight-price-planner/SKILL.md`。

`784d7fb..b181d6a` 之间的两笔文档改动**明确落在基准范围内**：

| commit | 触及 | 落点 | 是否在基准五节内 |
| --- | --- | --- | --- |
| `5de9e46`（覆盖缺口说明落位对齐） | `docs/spec/skill-flight-price-planner.md` + `skills/flight-price-planner/SKILL.md` | **§6.2** 渠道覆盖缺口模板（「{渠道名} 不覆盖」→ 「{渠道名}不覆盖」去空格）、**§6.2 / §7.1 表下注** 补 `coverage` 取值口径 | ✅ **§6.2、§7.1 均在基准五节内** |
| `e40253e`（登录成功判据换锚口径同步） | 同上两份 + `docs/spec/prd-flight-mcp.md` | **§6.4** 表 `login_state_missing` 一行逐字（「缺 JSESSIONID」→「缺登录态标志」） | ✅ **§6.4 在基准五节内** |

⇒ **判定：触及**。**不能**按派工信「若未触及 ⇒ 不需要重跑 L4」的前提直接跳过。

### 6.3 但 L4 换基准复跑**已经完成**，且基准物此后未再变 ⇒ **本轮不需要重跑**

**理由（两条，均为实测）**：

1. **复跑已完成并入库**：`784077e` 提交了 `docs/l4-golden-report-v1.11.md`（446 行），结论为 **36 条 = 一致 35 / 不一致 0 / 未找到 1**（D-03 既有、已裁定不追），基准＝**规格 v1.11**（即 `e40253e` 之后的那一版）⇒ **§6.2 / §6.4 / §7.1 三处改动对应的换基准复跑已经做过**。

2. **基准物自复跑起未再变**：复跑报告记录的基线 commit 是 `90c184d`。实测：
   ```
   git diff --stat 90c184d 784077e -- docs/spec/skill-flight-price-planner.md skills/flight-price-planner/SKILL.md reference/channel-facts.yaml   → 空
   git diff --stat 90c184d 759ba9a -- docs/spec/skill-flight-price-planner.md skills/flight-price-planner/SKILL.md reference/channel-facts.yaml   → 空
   git diff --stat 90c184d 1f34f11 -- ... （HEAD）                                                                          → 空
   ```
   ⇒ **规格 v1.11 / `SKILL.md` / `channel-facts.yaml` 自 `90c184d` 至今逐字节未变** ⇒ `784077e` 的 36 条结论**对当前 HEAD 依然成立**。

**结论：本轮不需要重跑 L4**（不是「未触及所以不用跑」，而是「**触及了，但换基准复跑已完成且基准物未再变 ⇒ 现有结论仍然有效**」）。

---

## 七、硬边界遵守情况

| 边界 | 遵守情况 |
| --- | --- |
| **零触网** | ✅ 全程 `GOPROXY=off`；工具链来自**本地 module cache** 已解压的 `go1.25.0` 二进制；`go build` / `go vet` / `go test` 均在 `GOPROXY=off` 下完成。测试中出现的 `qunar.com` 等域名经 grep 复核**均为测试代码里的域名白名单字面量**（`internal/cdp/cdp_test.go` / `domain_session_test.go`），**非真实 HTTP 请求**；其余 HTTP 测试均用 `net/http/httptest` 本地回环。 |
| **零登录** | ✅ 未拉起任何浏览器、未做 CDP 连接、未做登录流程。 |
| **零上游请求** | ✅ 无任何对去哪儿 / 飞猪上游的请求。 |
| **不读凭证文件** | ✅ **未触碰** `/tmp/fm-login3/**` 与 `~/.config/flight-mcp/**`（未 `ls`、未 `cat`、未被任何被测代码路径读取）。 |
| **不改共享工作树** | ✅ 全部产出落在 `/tmp/fm-item23-r5-check`（检出副本）、`/tmp/fm-item23-r3-baseline`（基线副本）、`/tmp/fm-r5-scripts/`（脚本）、本报告。共享工作树**仅做只读**的 `git archive` / `git diff` / `git log`。 |
| **探针清理** | ✅ 临时探针 `internal/price/zz_r5_probe_test.go` **跑完即删**，`ls` 复核无残留 ⇒ 副本与基线一致。 |
| **报告落位** | ✅ `/tmp/fm-item23-independent-rerun-r5-report.md`（**由 PM 入库**，本 worker 不提交进仓库）。 |

### 共享工作树状态说明（**非本轮产物**）

复跑结束时共享工作树出现一个未跟踪文件：

```
?? internal/qunarlist/zz_tmp_v2probe_test.go   (mtime 2026-12-07 22:18:17)
```

**该文件不是本轮产生**：本轮的临时探针名为 `zz_r5_probe_test.go`、位于 `/tmp` 副本的 `internal/price/` 下、且已删除；该文件在 `internal/qunarlist/` 下、命名不同，且 grep 确认**不含本轮的 `R5Probe` / `zz_r5` 标识**。⇒ 属**同工作树并发写入者**的产物，对本轮结论无影响（本轮结论只依赖 `/tmp` 副本与只读 git 查询）。

---

## 八、遗留 / 建议 PM 关注

1. **派工信口径小订正**：历史「第 3 轮 = 顶层 391 / **子 567**」中的 **567 是「顶层 + 子」的合计**，子用例数是 **176**。已在 §3.1 给出同口径实跑复核（391 / 176 / 567 / 15 逐位复现）。**不影响验收结论**，但建议后续派工信统一写「顶层 X / 子 Y / 合计 Z」。
2. **对外固定文案本轮有 2 处按 PRD 收口改动**（`qunarPartialNote` 机场写法、`login_state_missing` 括号内容）—— 若 item 23 的验收条件原文是「固定文案**一字未改**」，则该条件应读作「**字段集/类型/`errorType` 未改；固定文案随 PRD 收口同步且四处逐字一致**」（PRD 自身 L114/L127 亦如此表述）。**建议 PM 明确该条验收条件的读法**，避免后续轮次重复争议。
3. **L4**：按 §6.3，现有 `784077e` 报告的 36 条结论对当前 HEAD 依然有效 ⇒ **无需重跑**；若后续规格/`SKILL.md` 再动，再按 §6.3 规则 4 重跑。
4. **`reference/channel-facts.yaml`** 的 qunar_list 段已按第 4/5 轮实测更新（`data` 是编码串、取价字段为解码后 `totalPrice`、`tax_included_verified: false`）。该文件**不在** L4 基准五节内，不影响 L4 判定。

---

## 九、复现命令清单

```sh
# 1) 干净检出（仓库外）
mkdir -p /tmp/fm-item23-r5-check
git -C /Users/liyang129/orca/workspaces/flight-mcp/sandperch archive b181d6a | tar -x -C /tmp/fm-item23-r5-check

# 2) 工具链（零触网：本地 cache 内 toolchain + GOPROXY=off）
TC=/Users/liyang129/go/pkg/mod/golang.org/toolchain@v0.0.1-go1.25.0.darwin-arm64/bin/go
cd /tmp/fm-item23-r5-check
export GOTOOLCHAIN=local GOFLAGS=-mod=mod GOPROXY=off
gofmt -l .          # 期望：空
"$TC" build ./...   # 期望：空
"$TC" vet ./...     # 期望：空

# 3) 全量测试
"$TC" test ./... -count=1 -v > /tmp/fm-r5-test-v.txt 2>&1   # 期望：退出码 0

# 4) 用例计数（顶层 / 子用例 / 包数）
awk '/^=== RUN   /{n=$3; if (n ~ /\//) c2++; else c1++} END{print c1, c2}' /tmp/fm-r5-test-v.txt
grep -cE '^ok  ' /tmp/fm-r5-test-v.txt

# 5) 四类文案字节级比对
python3 -I /tmp/fm-r5-scripts/compare4.py
```

---

## 十、实际用量

| 指标 | 实际 | 预算 | 是否超 |
| --- | --- | --- | --- |
| **模型调用次数** | **≈ 14** | ≤ 40 | ✅ 未超 |
| **工具调用次数** | **≈ 21**（Bash ×19 + Write ×1 + Skill ×1） | ≤ 60 | ✅ 未超 |

> 计数口径：模型调用按「一次助手回合 = 一次模型调用」计（本轮共 14 个回合，含并行工具批次）；工具调用按实际发起的工具请求数计（Bash 19 次 + Write 1 次 + Skill 1 次 = 21 次）。

---

**报告完。产出全部落在 `/tmp`，共享工作树零写入，本 worker 不提交进仓库（由 PM 入库）。**
