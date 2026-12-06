# PM 阶段交接 · 第五批收口（2026-12-06）

> 新会话（换会话后）从这里起步。本文件只写指针，不复述背景。
> 配套：`docs/handoff-pm-phase4.md`（第四批）、`docs/handoff-template.md`（派工/交接模板）、`docs/progress-log.md`（台账，权威）、`docs/spec/prd-flight-mcp.md`（PRD v1.9，契约权威）。

## 一、当前基线

- repo：`/Users/liyang129/code/flight-mcp`（**无远端**，commit 留本地、不开 PR、不依赖 CI —— owner 拍板第 ④ 条）。
- 台账最新节：**§6.17**（PRD v1.9 澄清入库的 PM 独立复核）；契约权威 PRD v1.9；边界清单 v3.1；用例集 v4.21。
- HEAD 附近关键 sha：`2b36907`（台账 §6.17）、`d9a5d48`+`a1b7013`（PRD v1.9 澄清）、`519fd5a`（台账 §6.14）、`626d3f7`/`04eacb0`/`a71f06a`（三份派工 spec）、`ed40853`+`19432ae`+`2ff9aa7`（跑批与冒烟脚本）、`58e38ea`（第三批聚合层）、`6a0b601`（飞猪 stop/buildPrice 修复）。

## 二、本批已完成

1. **跑批与冒烟脚本 PM 独立复核通过**（台账 §6.14 第 1 条）：干净 clone 可独立运行；`--dry-run` 零出网；`--offline` 端到端出诚实空结果；**授权双闸门实测有效**（无 `FLIGHT_MCP_LIVE_AUTHORIZED=1` 直接拒绝）；归档禁令落到脚本与 README（正文只打 stdout、不落盘）；工具名与 `tools.go:37` 常量一致。对外口径未动。
2. **飞猪取数修复已完成并验收**（item 19 Done，`6a0b601`）：`stop` 类型容错 + `buildPrice` 回航班顶层，离线 49/49 条；PM 独立复核五项。守门第 3 步 `3114069` 全绿。
3. **第三批已落地**（`58e38ea`，在 `main` 上）⇒ item 2 的 L4 golden 前置满足。

## 三、已交回（两个 worker 都完成，PM 复核过）

| dispatch | item | 交付 | commit |
|---|---|---|---|
| `ctx_4e90263a6249` | item 1 | 符号清单刷新（基线 `c500ec7`→`a71f06a`，15 包）+ 新增 §6 锁 L4 基准 | `281c89f` |
| `ctx_7cb47f6e1632` | item 2 | L4 golden 逐字比对报告 `docs/l4-golden-report.md` | `62faa8f` |

台账 §6.15 有完整复核明细。**条目现状（2026-12-06 更新）：item 1 = Waiting（等冒烟 worker `ctx_675ae47661c9` 回信 + 产品 10 项裁定回信，两者齐备后收 done-means ③）、item 2 = Waiting（等产品 10 项裁定）、item 15 = In progress（冒烟 worker 在跑）** —— 都不是「无事可做」，是有明确的外部唤醒条件。

## 四、owner 已拍板（item 15，2026-12-06）+ 第二次冒烟在跑

1. ✅ **授权再跑一次真实上游冒烟**（修复后）—— 飞猪国内 + 去哪儿低价库，一次请求。
2. ⛔ **暂不授权 V2**（航司官网票面价+税费两段对照）。
3. ✅ **首版飞猪报价若仍大面积缺失 ⇒ 照发**（coverage 如实上报）。

**由 2 推出的硬结论**（台账 §6.16）：price-basis 文档写明 V1+V2 都成立才下含税结论 ⇒ V2 未授权 ⇒
**本轮无论 V1 结果如何，对外 `priceBasis` 维持 `tax_unknown`、`comparable` 维持 false、固定文案不变**；
该文档「## 结论」段取值与 `internal/price/basis.go` 常量表**一行不改**（契约测试互锁，改一边必红）。
首版可发的是 `cheapestAny`，不是 `cheapest`（两个渠道 comparable 都 false ⇒ cheapest 返回 nil）。

**第二次冒烟在跑**：dispatch `ctx_675ae47661c9`（item 15），spec `docs/handoff-live-smoke-retry.md`（`fd08854`）。
授权边界：每渠道最多 2 次尝试（首次+换一次日期）；只跑两个首批直连渠道不扩；遇风控/登录态失效立即停；
真实响应正文不入库不进夹具，只记派生观察。回填目标 = price-basis 文档（记录段/F1–F4/判定依据）+ U1/U2/U5/U8/U9 状态列。

未销账：**U1/U2/U5/U8/U9**（清单 `docs/unverified-items.md`，编号 ≠ 测试 TC-*）。

## 四之二、PRD v1.9 澄清已复核通过（台账 §6.17，`2b36907`）

产品 2026-12-06 handoff 报的两笔 `a1b7013`（5 条澄清）+ `d9a5d48`（2 处引用对齐），PM 已独立复核**通过**：

- 两笔都在 HEAD 上、**只改 PRD 一个文件** ⇒ 未牵动实现/用例集/SKILL.md。
- 七条逐条认可（§7.1 超时三态、§4.0 Timeout 行、§4.1 `priceRange` 零值区间、§4.0 `data` 适用范围、§4.3 `AllChannelsUnavailable`、§4.0 旧表述对齐、§4.1 `cheapest`/`cheapestAny`=null）。
- 实现侧四点核对全过：超时分支 `aggregate.go:535` 走 `coverageDTO(res)`（`:550` 的 `emptyCoverage()` 属 **NotFound** 分支）；`tools.go:37-42` 八工具常量齐全；`types.go:44-53` `Envelope.Data` 带 `omitempty` ⇒ 三个不带 `data` 的工具失败体确实无 `data` 键；`internal/price/sort.go` 在位 ⇒ §4.1 的 null 引用成立。
- ⇒ **对外字段集与类型未变**：版本号仍 v1.9，SKILL.md / 用例集 / 台账三处指针不牵动，**不需要 owner 再拍**。

**这批澄清不替代 item 2 的 10 项 L4 裁定**（清单 `docs/l4-golden-decisions-needed.md`）—— 改规格 §6.3 与 SKILL.md 的唯一前置仍是那 10 项。

## 五、硬边界（全程有效）

- 归档目录 `/Users/liyang129/code/flight-mcp-archive/` **含明文凭证 ⇒ 禁止入库**；夹具必须自造；归档真实响应正文不得入库、不得进夹具。
- **owner 授权前不打真实上游**。
- 未经 owner 明确要求：**不合并、不批准、不请求改动**。
- `internal/mcpserver/envelope_guard_l0_test.go` 是**测试侧（老大-测试）在途未提交**文件，PM 不提交、不动它。

## 六、下一会话起步动作

1. `orca bot work list` 看 worker（冒烟 worker `ctx_675ae47661c9` 交回时）；`orca bot item list` 看 item 状态。
2. ~~两个 worker 交回后 PM 独立复核~~ —— **已完成**（符号清单 `281c89f`、L4 报告 `62faa8f`，明细见台账 §6.15）；PRD 澄清复核也已完成（§6.17）。
3. 冒烟 worker 回信 ⇒ **PM 独立复核**（成功条数、字段有无、V1 差值、「结论」段与常量表是否真的一行未改、U 清单状态是否与实测一致），再更新 item 15 与台账。
4. 收口还差：真实冒烟销账 U1/U2/U5/U8/U9 → **产品裁定 10 项 → 改规格 §6.3 与 SKILL.md → 复跑 L4** → **item 1 ③ 回 resource-share 删旧物料与旧分支**（清理等真实冒烟 + L4 都过再动）。
5. **换会话时机**：owner 已授权 `orca bot new-chat`。本轮（2026-12-06）上下文已 166k+/轮次 246+/累计原始 23.2M，**token 守门连续超线** ⇒ 按台账 §8.7「阶段收口」标准，本文件落盘后即换一次会话（此刻正处在「等外部回信」窗口，无我方 worker 在跑 ⇒ 换会话成本最低）。换后从本文件起步。
