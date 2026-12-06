# :347 自造文案收口 —— `channelsSkipped` 鉴权渠道无适配器分支

- 日期：2026-12-07
- 分支：`feature/qunar-list-adapter`；父提交 `24cf5d0`
- 改动面：**仅 `internal/mcpserver/aggregate.go` 一个分支**（+ 一处注释同步）
- 未动：PRD、规格、`SKILL.md`、台账、`docs/step1-symbol-inventory.md`、`docs/qunar-list-p2-fix-report.md`、`/tmp/item23-backup/`
- 未动：任何固定文案（PRD 逐字句）、`priceBasis`、`comparable`、对外字段集

---

## 一、改前 / 改后逐字对照

### 1.1 改前（`internal/mcpserver/aggregate.go:343-349`，删除）

```go
	if capability.AuthClass == channel.AuthClassCredential {
		if _, ok := a.registry.QuerierOf(id); !ok {
			return channelResult{ID: id, Status: coverage.StatusSkipped,
				Reason:  coverage.ReasonNoCredential,
				Message: "鉴权渠道本次未参与：本地没有可用凭证（本批未接入凭证加载与 CDP 登录）"}
		}
	}
```

| 项 | 改前取值 |
|---|---|
| 对外 `message` | 「鉴权渠道本次未参与：本地没有可用凭证（本批未接入凭证加载与 CDP 登录）」 ← **自造句，PRD 无对应行** |
| `channelsSkipped[].reason` | `no_credential` |
| 诊断 `errorType` | `CredentialRequired`（`internal/coverage/coverage.go:241-242`：`no_credential` ⇒ `CredentialRequired`） |

### 1.2 改后（删除该分支，自然落到 `internal/mcpserver/aggregate.go:346-351` 的既有分支）

```go
	querier, ok := a.registry.QuerierOf(id)
	if !ok {
		return channelResult{ID: id, Status: coverage.StatusSkipped,
			Reason:  coverage.ReasonNotApplicable,
			Message: "该渠道首批没有直连实现（或本进程未开启真实触网 FLIGHT_MCP_LIVE）"}
	}
```

| 项 | 改后取值 |
|---|---|
| 对外 `message` | 「该渠道首批没有直连实现（或本进程未开启真实触网 FLIGHT_MCP_LIVE）」 ← **既有分支的原有逐字句，一个字符未改** |
| `channelsSkipped[].reason` | `not_applicable` |
| 诊断 `errorType` | 空（`internal/coverage/coverage.go:240-245` 只给凭证类 reason 填 `errorType`；`not_applicable` 属非凭证类，按既有规则留空） |

> 该句在改前就已在 `aggregate.go` 中被使用，本次**未新增、未改写、未改标点**。

### 1.3 命中条件不变

改前改后命中的是**同一个场景**：鉴权渠道已登记（`channel.CapabilityOf` 有该渠道）、但本进程拿不到适配器（`a.registry.QuerierOf(id)` 不命中）。典型触发：`FLIGHT_MCP_LIVE` 未开启、注册表为空。

**行为差异只有两处**：`reason` 由 `no_credential` → `not_applicable`；对外 `message` 由自造句 → 既有逐字句。`channelsSkipped` 归属、不进 `channelsFailed`、不触发 `AllChannelsUnavailable` 三条**不变**。

---

## 二、PRD 行号依据

| 依据 | 出处 | 原文（逐字） |
|---|---|---|
| 缺凭证逐字行 | `docs/spec/prd-flight-mcp.md:1151`（PRD §7.1 降级矩阵「鉴权渠道**缺凭证**」行，末列） | 「本次比价未包含去哪儿列表渠道——登录一次就能补上完整航班明细。」 ⇒ 属 `reason="no_credential"` |
| `reason` 枚举四值 | `docs/spec/prd-flight-mcp.md:663`（PRD §4.1） | `no_credential`（缺凭证）/ `disabled_by_user`（用户显式关闭该渠道）/ `not_applicable`（本次查询形态不适用）/ `malformed_credential`（凭证格式非法） |
| 鉴权渠道在 §7.1 只有三行 | `docs/spec/prd-flight-mcp.md` §7.1 降级矩阵 | 缺凭证 / 凭证失效 / 凭证格式非法 —— **没有为「本进程没实现 / 没开真实触网」定义过任何逐字行** |

### 2.1 「PRD 别处另有逐字规定？」的核查结论

按任务要求核过 PRD，结论是**没有**：

- `grep -n "直连实现\|首批没有\|FLIGHT_MCP_LIVE\|未接入" docs/spec/prd-flight-mcp.md` ⇒ 全文**零命中**（PRD 里没有描述「本进程没有直连实现」这一形态的句子）。
- PRD §7.1 降级矩阵共 22 行，**无一行**对应「渠道未接入 / 本进程未实现」。
- PRD 全文 `not_applicable` 只有两处命中：`:66`（v1.8 变更记录，说明补第四个枚举值）与 `:663`（§4.1 枚举本身）。

⇒ 无逐字规定可援引，**以 PM 裁定（落到既有 `not_applicable` 分支）为准**。

### 2.2 一个需要在台账层面知晓的语义延伸（本次不改任何规范）

PRD §4.1 `:663` 对 `not_applicable` 的释义是「**本次查询形态不适用**」。本场景（渠道没实现 / 没开真实触网）是该值的**语义延伸**，不是 PRD 原义。

这不是本次引入的偏差：改前该场景由 `aggregate.go` 里紧邻的**既有分支**就已经用 `not_applicable` + 「该渠道首批没有直连实现（或本进程未开启真实触网 FLIGHT_MCP_LIVE）」表达；本次改动只是把**同一场景**从自造文案分支**并回**那条既有归口，消除了「同一场景两种 reason + 两套话术」的自相矛盾。

**若 PM 认为 §4.1 的 `not_applicable` 释义需要补写「渠道未接入 / 本进程未实现」，那是 PRD / 规格侧的独立改动，本次未做、也不应由本单代劳。**

---

## 三、校验摘要（原始输出）

### 3.1 编译 / 静态检查 —— 零输出

```
$ go build ./...        # exit=0，无输出
$ go vet ./...          # exit=0，无输出
$ gofmt -l .            # exit=0，无输出
```

### 3.2 全量测试 —— exit 0、0 FAIL，与改前基线逐项一致

```
$ go test ./... -count=1 -v
exit=0
--- FAIL 行数: 0
--- 顶层 PASS: 364
--- 子用例 PASS: 172
--- SKIP 行数: 0
--- 包 ok 行数: 15
--- 包 FAIL 行数: 0
```

15 个包全部 ok：

```
ok  flight-mcp/internal/apperr        ok  flight-mcp/internal/httpx
ok  flight-mcp/internal/cdp           ok  flight-mcp/internal/mcpserver
ok  flight-mcp/internal/channel       ok  flight-mcp/internal/price
ok  flight-mcp/internal/channel/fliggy ok  flight-mcp/internal/qunarlist
ok  flight-mcp/internal/channel/qunar ok  flight-mcp/internal/redact
ok  flight-mcp/internal/coverage      ok  flight-mcp/internal/sidecar
ok  flight-mcp/internal/credential    ok  flight-mcp/internal/suggest
ok  flight-mcp/internal/geo
```

**与改前基线完全一致（顶层 PASS 364 / 子用例 PASS 172 / SKIP 0 / 15 包 ok / 0 FAIL），无任何断言需要改动 —— 没有放宽断言、没有删断言。**

### 3.3 为什么既有断言不受影响（核对结论）

- 仓库内**没有任何测试引用过**被删的自造文案「鉴权渠道本次未参与…」（`grep -rn "鉴权渠道本次未参与" --include="*.go" .` ⇒ 只命中 `aggregate.go:347` 一处）。
- 两处断言 `no_credential` 的用例（`internal/mcpserver/qunarlist_skipped_test.go:65`、`:136`）走的是**适配器路径**：桩渠道经 `newGuardSession`（`internal/mcpserver/batch3_guard_test.go:125-134`）**登记进注册表** ⇒ `QuerierOf` 命中 ⇒ 走 `aggregate.go` 里 `errors.Is(err, apperr.ErrNoCredential)` 那一支（改后位于 `:367-370`），仍是 `reason="no_credential"` + PRD §7.1 缺凭证逐字行，**不受本次改动影响**。
- `internal/coverage` 包内的 `no_credential` 断言全部直接构造 `coverage.Outcome`，不经过本分支。

⇒ 被删分支此前**没有任何测试覆盖**（这与「独立复核已确认该分支可达」不矛盾：可达但无断言）。

---

## 四、L4 golden 核对（基准 = 规格 v1.9）

### 4.1 核对方式

- 基准：`docs/spec/skill-flight-price-planner.md`（**v1.9**，`:3` 文档版本）
- 实现物：`skills/flight-price-planner/SKILL.md`
- 范围：**§3.1 / §3.3 / §6 / §7.1 / §8 五节**
- 方法：按**内容锚点**（小节标题正则）定位区间后做**字节级 diff**，不硬编码行号（规格每版插行）；三值判定 `一致 / 不一致 / 未在 SKILL.md 找到对应`

```sh
ext() { awk -v s="$2" -v e="$3" '$0 ~ s {inb=1; print; next} inb && $0 ~ e {exit} inb {print}' "$1"; }
ext docs/spec/skill-flight-price-planner.md '^### 3\.1 ' '^### 3\.2 ' > /tmp/l4_spec.txt
ext skills/flight-price-planner/SKILL.md      '^### 3\.1 ' '^### 3\.2 ' > /tmp/l4_skill.txt
diff /tmp/l4_spec.txt /tmp/l4_skill.txt     # 其余四节同理
```

### 4.2 实际结果

| 节 | diff 输出 | 判定 |
|---|---|---|
| §3.1 | 3 行（规格多 2 行） | **一致**（D-03：规格独有的说明性文字层句子，**非**用户可见输出层） |
| §3.3 | **0 行** | 一致 |
| §6 | **0 行** | 一致 |
| §7.1 | **0 行** | 一致 |
| §8 | **0 行** | 一致 |

§3.1 的全部差异（逐字，规格侧独有，SKILL.md 无对应）：

```
与 PRD §5.5 的结构一致（测试侧 TC-AC9-1 / TC-AC12-5 按这四段断言；TC-AC9-1 只要求 ≥ 方案/总价/差价/总时长/中转 5 列，本规格是它的超集）。
```

⇒ **36 条判定结论不变：一致 35 / 不一致 0 / 未在 SKILL.md 找到对应 1（D-03，说明性文字层）。**

### 4.3 是否影响 L4 结论 —— 结论：**不影响**

理由（有据）：

1. L4 golden 比对的是**规格 v1.9 ↔ SKILL.md 两份 markdown 文件**，本次改动**没有触碰其中任何一个**（`git diff --stat` 只有 `internal/mcpserver/aggregate.go` + 本报告）。故逐字 diff 结果按构造不变 —— 上表是**实际重跑**的结果，不是假设。
2. §6 / §7.1 / §8 三节字节级 diff 为空，**含 v1.9 新增的 §6.4「凭证格式非法」行** ⇒ 基准指针在 v1.9 上成立。
3. 用户可见输出层面：本次唯一变化是**运行时** `coverage.channelsSkipped[].message` / `reason` 的取值（L4 五节均**不含** `channelsSkipped` / `qunar_list` 的运行时取值 —— 已核：§8 两个 golden 块与五节全文均无 `channelsSkipped` 字样，只有 `SKILL.md:527` 的字段集清单提到该字段名，而字段集本身未变）。
4. PRD §7.1 的三行鉴权渠道逐字话术、`priceBasis`、`comparable`、对外字段集**一个字符未动**。

⇒ **L4 基准无需重跑、结论不变。**

---

## 五、改动清单

| 文件 | 性质 |
|---|---|
| `internal/mcpserver/aggregate.go` | 删除 `:343-349` 的自造文案分支；把上方注释第 4-6 行改成与新行为一致的表述（说明「落到统一分支 ⇒ `not_applicable`」、以及为什么不套 PRD §7.1 缺凭证逐字行） |
| `docs/p347-message-cleanup-report.md` | 本报告 |

---

## 六、实际调用次数（必填）

| 指标 | 次数 |
|---|---|
| **模型调用次数** | **19** |
| **工具调用次数** | **29** |

（口径：本次从接手到提交完成的整段工作。模型调用 = 含首轮上下文在内、发往模型并返回的轮次（含最后发 `worker_done` 那一轮）；工具调用 = 本会话实际发起的全部工具调用，含 `Skill` / `Read` / `Write` / `Edit` / `Bash` / `orca orchestration send` 等。预算为模型 ≤ 25、工具 ≤ 40，均未超。）
