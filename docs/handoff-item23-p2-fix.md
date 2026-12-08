# item 23 第 1 期复核 2 条 P2 的修复（代码两行 + 文档两侧各一行 + 基准换 v1.9）

【背景】独立复核 `ctx_2a5d7edd2e04` 判定**六项全过、可验收**，只留 2 条 P2。本轮**只修这两条**，不扩范围、不做别的重构。

【分支】`feature/qunar-list-adapter`（HEAD `1a74396`）。**不要动 `feature` 分支 HEAD**（另一 worker 的复跑基准钉在 `197fc6d`）。提交用显式路径，禁止 `git add -A`。

【PM 已核出的三段逐字引文（**直接用，不必通读 PRD/规格全文**）】
PRD `docs/spec/prd-flight-mcp.md`（**版本号不动，仍 v1.11**）§7.1 降级矩阵两行的「用户可见文案」列：
- 鉴权渠道**缺凭证**行（grep 复核行号，约 L1151）：「本次比价未包含去哪儿列表渠道——登录一次就能补上完整航班明细。」
- 鉴权渠道**凭证格式非法**行（约 L1153）：「去哪儿列表渠道的凭证格式异常，重新登录一次就能恢复；本次比价仍基于其他渠道完成。」

【修 1｜代码：`internal/mcpserver/aggregate.go`】
- `:374`（`reason=no_credential` 分支）：`Message` 由 `鉴权渠道本次未参与：本地没有可用凭证` 改为 **「本次比价未包含去哪儿列表渠道——登录一次就能补上完整航班明细。」**
- `:381`（`reason=malformed_credential` 分支）：`Message` 由 `apperr.UserMessage(err)` 改为 **「去哪儿列表渠道的凭证格式异常，重新登录一次就能恢复；本次比价仍基于其他渠道完成。」**
- `:347` 那条兜底（「本批未接入凭证加载与 CDP 登录」）**不动**（PRD 无对应行）；但要在报告里写清它现在**是否还可达**（`qunar_list` 已登记适配器 ⇒ 应走不到）。
- ⚠️ 这两条 `message` 会出现在**对外响应** `coverage.channelsSkipped[].message` ⇒ **逐字**：全角破折号「——」、分号「；」、句号都不能改错一个。改完用 `grep -F` 与 PRD 那一行做**字符级比对**，把比对结果贴进报告。

【修 2｜文档四处一起动（缺凭证那行已有，只补「凭证格式非法」一行）】
- 规格 `docs/spec/skill-flight-price-planner.md` §6.4 表：在「凭证失效」行紧邻补一行
  `| 凭证格式非法 | 「去哪儿列表渠道的凭证格式异常，重新登录一次就能恢复；本次比价仍基于其他渠道完成。」 | PRD §7.1 逐字 |`
- skill `skills/flight-price-planner/SKILL.md` §6.4 表：**同一行逐字**（含来源列文字一致）。
- 版本与指针：规格 **v1.8 → v1.9**（变更记录补一条：§6.4 补「凭证格式非法」一行、PRD 未改仍 v1.11、L4 golden 基准换 v1.9）；**PRD 不动**（仍 v1.11）；`SKILL.md` 无版本号，但 §0 指针表的「规格」指针改指 **v1.9**（PRD 指针仍 v1.11）。
- 台账 `docs/progress-log.md` **追加**一条（下一个空号，只追加、不改旧条）。

【修 3｜L4 golden 基准必须换 v1.9 并重跑一次】
规格 §6 话术集合变了（多一行）⇒ 基准仍停在 v1.8 就会漂移。按台账既有做法重跑一次（五节 36 条判定；用户可见输出层 §3.3 note / §6 话术 / §7.1 行为表 / §8 两个 golden 块**逐字一致**），结论写进报告。**不许改基准文件去凑一致**；方法与基准格式参考 `docs/l4-golden-report-v1.6.md` 与台账对应条目。

【用例集】测试侧文件在**仓库外**（`/Users/liyang129/.orca/bots/bot-6/flight-mcp-test-cases.md`）⇒ **不要代改**；在报告里写明「规格指针 v1.9 + §6.4 新增一行」，由 PM handoff 测试侧。

【硬约束】`internal/price/`（basis.go 固定文案与 `priceBasis`/`comparable`）、`internal/redact/`、`internal/apperr/` **零改动**；§3.2 固定文案常量表、§6 其它行、§7.1 其它行、§8 两个 golden 块、SP-1..SP-18、F-1..F-8 一律不动；**不得放宽断言换绿**。

【验收（你跑，原样贴回）】干净检出（`git archive <你的新 HEAD> | tar -x` 到 /tmp）上
```
go build ./... && go vet ./... && gofmt -l .   # 期望零输出
go test ./... -count=1                          # 期望 0 FAIL；顶层 PASS / 子用例数原样贴
```

【交付】1 个 commit 到 `feature/qunar-list-adapter` + `docs/qunar-list-p2-fix-report.md`（≤400 字：改了什么 + 两处逐字字符级比对结果 + L4 golden 结论 + `:347` 可达性结论 + 未做/未验证项）。

【预算】≤30 次模型调用，输出 ≤1200 字；超了先停下来回报，不要自行扩范围。**只读本 spec 的引文与要改的那几行**，不要通读 PRD / 规格全文。报告里**回填实际模型调用数 / 工具调用数**。
