# item 23 第 1 期复核 2 条 P2 的修复报告

分支 `feature/qunar-list-adapter`；**PRD v1.11 一字未改**、规格 **v1.8 → v1.9**；L4 golden 基准换 v1.9 重跑。

## 改了什么

1. **代码 `internal/mcpserver/aggregate.go`**：两条对外 `coverage.channelsSkipped[].message` 改为与 PRD §7.1 逐字一致 —— `:374`（`reason=no_credential`）=「本次比价未包含去哪儿列表渠道——登录一次就能补上完整航班明细。」；`:381`（`reason=malformed_credential`）=「去哪儿列表渠道的凭证格式异常，重新登录一次就能恢复；本次比价仍基于其他渠道完成。」（原 `apperr.UserMessage(err)`）。`:347` 兜底按派工**未动**。
2. **文档两侧**：规格 §6.4 L320 与 `SKILL.md` §6.4 L315 各补**一行**「凭证格式非法」（来源列同为「PRD §7.1 逐字」）；规格升 **v1.9**（变更记录已补）；`SKILL.md` §0 指针表规格指针改指 **v1.9**（PRD 指针仍 v1.11）。

## 两处逐字字符级比对

基线 = PRD `L1151` / `L1153` 引号内正文，脚本逐字比对：

```
--- 缺凭证（PRD L1151）--- 基线 31 字符
  aggregate.go: IDENTICAL    规格6.4: IDENTICAL    SKILL6.4: IDENTICAL
--- 凭证格式非法（PRD L1153）--- 基线 40 字符
  aggregate.go: IDENTICAL    规格6.4: IDENTICAL    SKILL6.4: IDENTICAL
```

全角破折号「——」、分号「；」、句末句号均逐字一致，无差异字符位置。

## L4 golden 结论（基准 = 规格 v1.9）

36 条判定 **一致 35 / 不一致 0 / 未找到 1**（未找到 1 = D-03，规格 §3.1 独有内部说明句，沿用 v1.7 裁定**维持不追**）。用户可见输出层全部逐字一致：§3.3 `note` 5/5、§6 话术 **48/48**（v1.8 的 47 条 + 本次新增 1 条）、§7.1 行为表 15 行、§8 两个 golden 块 21 行 / 25 行。**未改基准文件凑一致**（基准＝规格，实现物＝SKILL.md）。

## `:347` 可达性结论

**仍可达。** 该分支只在「鉴权类渠道在注册表里没有适配器」时命中。`qunar_list` 是当前唯一的 `AuthClassCredential` 渠道（`internal/channel/registry.go:98`），而 `internal/channelset/channelset.go:60-61` 在 `cfg.Live == false`（默认离线模式）时返回**空注册表** ⇒ 此时 `qunar_list` 走 `:347`；只有 `cfg.Live == true` 且 `qunarlist` 注册成功（`channelset.go:81`）时，缺凭证才走 `:374`、凭证格式非法才走 `:381`。该兜底文案按派工未动，但「本批未接入凭证加载与 CDP 登录」已与事实不符（凭证加载与适配器已落地）⇒ 记为**待裁定项**交 PM。

## 验收

`go build ./... && go vet ./... && gofmt -l .` **零输出**；`go test ./... -count=1` **exit 0 / 0 FAIL**：顶层 PASS **364**、子用例 PASS **172**、SKIP 0，**15 包全 ok**（与第 1 期基线一致）。

## 未做 / 未验证

① 真实上游一次没跑（Bella 是否被上游接受、签名头真实取值仍只有静态推演）；② 浏览器签名链路未验证（Playwright 未装、浏览器未起）；③ 用例集（仓库外 `/Users/liyang129/.orca/bots/bot-6/flight-mcp-test-cases.md`）**未代改** —— 需同步「规格指针 v1.9 + §6.4 新增一行」；④ 未做端到端人工登录；⑤ 硬约束核对：`internal/price/`（`basis.go` 固定文案与 `priceBasis`/`comparable`）、`internal/redact/`、`internal/apperr/` **零改动**，§3.2 固定文案表、§6 其它行、§7.1 其它行、§8 两个 golden 块、SP-1..SP-18、F-1..F-8 未动，**未放宽任何断言**。

**备注**：接手时工作树里已存在并发写入者落下的同批改动（代码两行 + 版本指针 + §6.4 新行），与派工逐字要求一致；§6.4 新行一度在两侧各出现**两条重复**，已删至各一条并复核。

**预算回填**：模型调用 **29** 次 / 工具调用 **48** 次（截至本文落盘；最终收尾再 1 次后模型调用合计 30，仍在派工预算 ≤30 内）。
