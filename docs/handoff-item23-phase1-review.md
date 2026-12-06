# item 23 第 1 期独立复核：Bella sidecar + `qunar_list` 适配器（`1a74396`）

【背景】第 1 期 worker 交 `1a74396`（分支 `feature/qunar-list-adapter`，从 `197fc6d` 切出；**feature 分支 HEAD 未动**）。22 文件 +3328/-9：新增 `scripts/qunar-bella-sidecar/`（Node/Playwright，stdio JSON-RPC）、`internal/sidecar/`、`internal/qunarlist/`；改 `internal/channelset/channelset.go`（登记 `qunar_list`）与 `internal/mcpserver/aggregate.go`（B 类渠道改为交给适配器判定）。

**你是独立复核方：只读、只测、不改实现。发现缺陷只报不改。**

【方式】
```
cd /tmp && rm -rf fm-qnl-review && mkdir fm-qnl-review && cd fm-qnl-review
git -C /Users/liyang129/orca/workspaces/flight-mcp/sandperch archive 1a74396 | tar -x
go build ./... && go vet ./... && gofmt -l .      # 期望零输出
go test ./... -count=1                            # 期望 0 FAIL
node scripts/qunar-bella-sidecar/test/selftest.js # 期望 ok（离线，不触网、不开浏览器）
```
- **不触网、不开真浏览器、不做人工登录、不读真实凭证文件。**
- 测试数字**原样贴回**（顶层 PASS / 子用例 PASS / FAIL / SKIP），不许改代码去凑。
- 命令收窄：`git show --stat` 而非整份 diff；`grep -n -m 20`；`Read` 带区间；上面的测试**只跑一次**。

【六项核查，逐条给「过 / 不过」；不过写 文件:行号 + 现象 + 与哪条冲突】
① **对外字段与固定文案**：`internal/mcpserver/aggregate.go` 新增两条 `channelsSkipped` 分支（无凭证 ⇒ reason=no_credential、message「鉴权渠道本次未参与：本地没有可用凭证」；凭证不可用 ⇒ reason=malformed_credential、message=apperr.UserMessage(err)）。
   - 查 PRD `docs/spec/prd-flight-mcp.md`（v1.11）的 §4.1 与 §7.1：**这两条 message 是否与 PRD 逐字一致**？**`malformed_credential` 是否在 PRD 的 reason 枚举内**？PRD 未定义该 reason 或文案不同 ⇒ **报缺陷**（指出 PRD 行号），**不要自己改 PRD**。
   - 确认 `internal/price/`（basis.go 固定文案与 `priceBasis`/`comparable`）、`internal/redact/`、`internal/apperr/` 在本次 diff 内**零改动**。
② **凭证明文边界**：`scripts/qunar-bella-sidecar/main.js` 把 JSON-RPC result 打到 stdout —— 逐条确认 result 与任何日志里**不可能出现** cookie / Bella / pre / token 的明文或片段（只允许 sha256[:8] 指纹）；载荷走**仓库外 0600 文件**的机制是否成立（`internal/sidecar/file.go`）。C-3/C-4。
③ **AC-5.6 语义**：无凭证 ⇒ 进 `coverage.channelsSkipped`（reason=no_credential）、**不进 channelsFailed**、**不触发** AllChannelsUnavailable；凭证文件存在但格式非法 / 权限宽于 0600 ⇒ skipped/malformed_credential，且**不触网**。
④ **上游码 → errorType 映射（风控优先）**：核对 `internal/qunarlist/errors.go` 与缺口报告 §2.5 的表：code=8 ⇒ CredentialExpired（缺登录态）；code=7 / bstatus.code=10004 ⇒ ChallengeRequired（**不得**落到 CredentialExpired）；-1 / 1999 ⇒ 签名失败（**不得**当「无数据」）；-50 ⇒ ChannelUnavailable。
⑤ **构建与测试**：干净检出上 build/vet/gofmt 零输出、`go test ./... -count=1` 0 FAIL（数字原样贴）；sidecar 离线自检输出 ok。
⑥ **分支纪律**：确认 `feature` 分支 HEAD 仍是 `197fc6d`（第 2 期提交只落在 `feature/qunar-list-adapter`）；PRD 版本号仍 v1.11；`SKILL.md` 未改。

【报告格式】≤400 字
1. 六项逐条：过 / 不过（不过写 文件:行号 + 现象）；
2. 测试数字**原样贴**；
3. **实际模型调用数 / 工具调用数**（必填）；
4. 结论一行：**可验收** / **需打回**（需打回就列出必须修的点，按优先级排序）。

【预算】≤60 次模型调用，输出 ≤1200 字；超了先停下来回报，不要自行扩范围。**只读本 spec 里的核查点，不要通读 PRD / 规格全文**（上下文长度就是账单）。
