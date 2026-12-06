# item 23 第 1 期收尾：消除 `channelsSkipped` 的自造文案（`aggregate.go` 鉴权渠道无适配器分支）

## 背景（PM 已核，不要重挖）

- 分支 `feature/qunar-list-adapter`，HEAD `24cf5d0`（含 `9e08c91`）。当前基线：`go build` / `go vet` / `gofmt -l` 零输出；`go test ./... -count=1` exit 0、0 FAIL、顶层 PASS 364 / 子用例 PASS 172 / SKIP 0 / 15 包 ok。
- 本轮**只处理一处**：`internal/mcpserver/aggregate.go` 中「鉴权渠道已登记、但本进程拿不到适配器」的专门分支（当前文件里约第 347 行，`reason=coverage.ReasonNoCredential`，`message` 为自造句「鉴权渠道本次未参与：本地没有可用凭证（本批未接入凭证加载与 CDP 登录）」）。
- 为什么必须处理：① 这句是**自造文案**，PRD §7.1 没有对应行（PRD §7.1 关于鉴权渠道只有三行：缺凭证 / 凭证失效 / 凭证格式非法）；② 括号里的「本批未接入凭证加载与 CDP 登录」**已与事实不符**（item 22 第 1 期凭证层 + CDP 已落地）；③ 独立复核已确认该分支**可达**：`FLIGHT_MCP_LIVE` 未开启、注册表为空时命中。

## 必做

1. **只改 `internal/mcpserver/aggregate.go` 这一处分支**。不得改 PRD、规格、`SKILL.md`、台账、`docs/step1-symbol-inventory.md`；不得改任何固定文案、`priceBasis`、`comparable`、对外字段集。
2. 逐字来源（**不得自造、不得改标点**）：
   - PRD §7.1 鉴权渠道**缺凭证**行（`docs/spec/prd-flight-mcp.md:1151`）末列逐字：「本次比价未包含去哪儿列表渠道——登录一次就能补上完整航班明细。」⇒ 属 `reason="no_credential"`。
   - PRD §4.1（`docs/spec/prd-flight-mcp.md:663`）`channelsSkipped.reason` 枚举四值：`no_credential` / `disabled_by_user` / `not_applicable` / `malformed_credential`。
   - 紧邻其后的既有分支已用逐字句：「该渠道首批没有直连实现（或本进程未开启真实触网 FLIGHT_MCP_LIVE）」，`reason="not_applicable"`。
3. **PM 裁定的做法**：删掉这个专门分支（自造 `no_credential` 文案），让「鉴权渠道本进程拿不到适配器」自然落到紧随其后的既有分支 ⇒ `reason="not_applicable"` + 上面那句既有逐字。
   - 理由：这一场景是「本进程没实现 / 没开真实触网」，**不是**「用户没登录」。照抄 PRD §7.1 的缺凭证行会误导用户去登录一个根本没实现的渠道；PRD §7.1 也没有为它定义过逐字行。
   - 你若核 PRD 后发现别处对该场景另有逐字规定，以 PRD 逐字为准，并在报告里引出原文行号。
   - 若你认为改 `reason` 会与测试侧用例集/PRD 语义冲突：**不要自行改任何断言**，按第 4 条如实回报并给出两个候选做法。
4. 校验（必须跑，把摘要贴进报告）：
   - `go build ./...`、`go vet ./...`、`gofmt -l .` ⇒ 零输出。
   - `go test ./... -count=1` ⇒ exit 0、0 FAIL，顶层 PASS ≥ 364、子用例 PASS ≥ 172。若因 `reason` 变更导致既有断言变化，**如实报差异并给最小修法，不许放宽断言、不许删断言**。
   - L4 golden 核对：基准仍是**规格 v1.9**（`docs/spec/skill-flight-price-planner.md` 的 §3.1 / §3.3 / §6 / §7.1 / §8 五节）对 `SKILL.md` 同五节逐字比对。**以你的实际核对为准，不要假设**；若用户可见输出层受影响，必须报告并重跑基准。
5. 提交：首行写清「:347 自造文案收口」；用**显式路径** `git add`（禁止 `git add -A`）；提交在 `feature/qunar-list-adapter` 上，父提交 `24cf5d0`。
6. 报告写 `docs/p347-message-cleanup-report.md`：改前改后逐字对照、PRD 行号依据、测试摘要、是否影响 L4 结论、**实际模型调用次数与工具调用次数（必填）**。

## 预算与纪律

- 模型调用 **≤ 25 次**、工具调用 ≤ 40 次。只读本 spec 给出的引文与行号，**不要通读 PRD / 规格全文**。
- 不要动 `/tmp/item23-backup/` 下的备份；不要动 `docs/step1-symbol-inventory.md`（另有派工）；不要覆盖已入库的 `docs/qunar-list-p2-fix-report.md`。
- 本工作树**同一时间只允许一个写入者**；开工前先 `git log --oneline -1` 确认父提交是 `24cf5d0`，若已被别人推进，停下回报。
