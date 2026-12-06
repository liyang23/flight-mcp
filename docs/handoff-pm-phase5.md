# PM 阶段交接 · 第五批收口（2026-12-06）

> 新会话（换会话后）从这里起步。本文件只写指针，不复述背景。
> 配套：`docs/handoff-pm-phase4.md`（第四批）、`docs/handoff-template.md`（派工/交接模板）、`docs/progress-log.md`（台账，权威）、`docs/spec/prd-flight-mcp.md`（PRD v1.9，契约权威）。

## 一、当前基线

- repo：`/Users/liyang129/code/flight-mcp`（**无远端**，commit 留本地、不开 PR、不依赖 CI —— owner 拍板第 ④ 条）。
- 台账最新节：**§6.14**（跑批脚本 PM 复核 + 两条尾巴派工）；契约权威 PRD v1.9；边界清单 v3.1；用例集 v4.21。
- HEAD 附近关键 sha：`519fd5a`（台账 §6.14）、`626d3f7`/`04eacb0`/`a71f06a`（三份派工 spec）、`ed40853`+`19432ae`+`2ff9aa7`（跑批与冒烟脚本）、`58e38ea`（第三批聚合层）、`6a0b601`（飞猪 stop/buildPrice 修复）。

## 二、本批已完成

1. **跑批与冒烟脚本 PM 独立复核通过**（台账 §6.14 第 1 条）：干净 clone 可独立运行；`--dry-run` 零出网；`--offline` 端到端出诚实空结果；**授权双闸门实测有效**（无 `FLIGHT_MCP_LIVE_AUTHORIZED=1` 直接拒绝）；归档禁令落到脚本与 README（正文只打 stdout、不落盘）；工具名与 `tools.go:37` 常量一致。对外口径未动。
2. **飞猪取数修复已完成并验收**（item 19 Done，`6a0b601`）：`stop` 类型容错 + `buildPrice` 回航班顶层，离线 49/49 条；PM 独立复核五项。守门第 3 步 `3114069` 全绿。
3. **第三批已落地**（`58e38ea`，在 `main` 上）⇒ item 2 的 L4 golden 前置满足。

## 三、进行中（两个 worker，同一工作区）

| dispatch | item | 任务 | spec |
|---|---|---|---|
| `ctx_4e90263a6249` | item 1 | 符号清单刷新到第三批基线 + 锁 L4 golden 基准 | `docs/handoff-symbol-inventory-refresh.md` |
| `ctx_7cb47f6e1632` | item 2 | L4 golden 逐字比对（出 `docs/l4-golden-report.md`，**不改 SKILL.md**） | `docs/handoff-l4-golden.md` |

两者同在 `/Users/liyang129/code/flight-mcp` ⇒ 提交一律**显式路径**、禁 `git add -A`；遇 `index.lock` 等 10 秒重试（≤3 次）。

## 四、卡在 owner（item 15，三问已挂）

1. 飞猪修复已验收通过，是否授权**再跑一次真实上游冒烟**（一次请求，同时验收 49 条解析 + 排除 HTML 壳路径）—— 建议**授权**。owner 之前那次授权在修复前已用掉。
2. 是否扩授权 **V2**（航司官网票面价+税费两段）—— 建议**暂不**（V1 要飞猪真实样本才做得成，V2 排最后）。
3. 首版飞猪报价大面积缺失怎么处置 —— 建议**首版照发**，coverage 如实上报。

未销账：**U1/U2/U5/U8/U9**（清单 `docs/unverified-items.md`，编号 ≠ 测试 TC-*）；`priceBasis` 维持 `tax_unknown`、`comparable` 维持 false ⇒ `cheapest` 返回 nil，只有 `cheapestAny` 有价。

## 五、硬边界（全程有效）

- 归档目录 `/Users/liyang129/code/flight-mcp-archive/` **含明文凭证 ⇒ 禁止入库**；夹具必须自造；归档真实响应正文不得入库、不得进夹具。
- **owner 授权前不打真实上游**。
- 未经 owner 明确要求：**不合并、不批准、不请求改动**。
- `internal/mcpserver/envelope_guard_l0_test.go` 是**测试侧（老大-测试）在途未提交**文件，PM 不提交、不动它。

## 六、下一会话起步动作

1. `orca bot work list` 看两个 worker；`orca bot item list` 看 item 状态。
2. 两个 worker 交回后 **PM 独立复核**（符号清单：基线 sha 是否 = 开工 HEAD、`go doc` 抽查；L4 报告：每条判定是否都能定位到行、汇总数与表格行数是否一致），再更新 item。
3. owner 答了 item 15 三问 ⇒ 给研发派「跑一次真实上游冒烟 + 回填 U 清单」的工（只跑一次、不批量、凭证不外传）。
4. 收口还差：真实冒烟销账 U → 聚合层出参落地 → L4 golden → **item 1 ③ 回 resource-share 删旧物料与旧分支**。
