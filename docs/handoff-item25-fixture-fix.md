# item 25：`scripts/verify-fixtures.sh` 飞猪 `search_two_flights` 夹具校验失败（既有缺陷）

【指针】
- 脚本：`scripts/verify-fixtures.sh`；飞猪夹具与解析期望：`internal/channels/fliggy/`（或 `internal/mcpserver/testdata/` 下对应 yaml）——先读脚本，弄清它校验什么、期望从哪来。
- 相关历史：item 19 取数修复（`6a0b601` + `910dc7d`）：`stop` 类型容错（number/string）、`buildPrice` 改回**航班顶层**（原先从 cabin 读 ⇒ 静默丢字段）。本缺陷**早于**这批改动（`ac6038b` 干净导出上同样失败），不是这批引入的。

【做什么】
1. 在**干净检出**上复现失败（原样贴失败行、期望 vs 实际差异）。
2. 定位根因：夹具内容与解析期望不一致？（例如 `stop` 类型、`buildPrice` 位置、字段名对不上）——给出**文件:行号**级别的依据。
3. 修掉，或明确作废该条并写明理由（作废要有依据，不能靠放宽校验掩盖）。
4. `scripts/verify-fixtures.sh` 全绿，且 `go test ./... -count=1` 仍 0 FAIL。

【硬约束】
- 不动对外字段集 / 固定文案 / `priceBasis` / `comparable`；不改 PRD / 规格 / `SKILL.md`；版本号不动。
- 夹具若要改，必须与**解析期望**一致并写明依据行号；不得靠放宽断言让脚本变绿。
- 提交用显式路径，禁止 `git add -A`；工作树 `/Users/liyang129/code/flight-mcp`（当前分支 main）。

【交付物】代码/夹具改动 + `docs/verify-fixtures-fix-report.md`（≤300 字：复现、根因、修法、剩余风险）+ `docs/progress-log.md` 追加一条（下一个空号，只追加）。

【预算】≤30 次模型调用，输出 ≤1000 字；超了先停下来回报。报告里**回填实际模型调用数 / 工具调用数**。
