# item 25 修复报告：飞猪 `search_two_flights` 夹具校验失败

**复现**：干净检出 `f4ed5a5` ⇒ `FAIL 2) …/search_two_flights.json 与源用例 search_two_flights 内容不一致`；唯一差异：两条航班 `stop` —— 源用例是字符串 `"0"`、拆分夹具是数字 `0`。

**根因**：`6a0b601` 改了 Go 拆分夹具的 `stop`，未同步源用例 `reference/python/tests/fixtures/fliggy.json` 及其逐字节副本 `testdata/fixtures/fliggy.json` ⇒ 脚本第 2 项红。派工信「缺陷早于这批改动」不成立：`6a0b601` 是 `ac6038b` 祖先，`c0bcc93` 时三份仍一致。

**修法**：源用例与副本两处 `"stop": "0"`（行 22、39）改 `0`。依据 `reference/channel-facts.yaml:387`、`docs/fliggy-parse-offline-analysis.md:275-281`、`internal/channel/fliggy/search.go:362-382`、`internal/channel/fliggy/fliggy_contract_test.go:417-479`。未放宽断言、未改脚本、未动 PRD/规格/SKILL.md/对外字段。

**验收**：脚本 28 过 0 失败（干净检出同绿）；`go test ./... -count=1` 0 FAIL；`pytest test_fliggy_client.py` 6 passed。

**剩余风险**：参考实现 `fliggy_client.py:55,293` 的 `stops: str | None` 与新夹具（int）不符（仍绿），不在本 item 范围。

**回填**：模型 28 次 / 工具 35 次（截至提交）。
