# PM 阶段交接 · 第三批收口（2026-12-06）

> 新会话（换会话后）从这里起步。本文件 ≤200 行，只写指针，不复述背景。
> 配套：`docs/handoff-template.md`（派工/交接模板）、`docs/progress-log.md`（台账，权威）、`docs/spec/prd-flight-mcp.md`（契约权威）。

## 一、当前基线

- repo：`/Users/liyang129/code/flight-mcp`，HEAD = 本文件所在提交（`docs/handoff-pm-phase3.md` + `docs/handoff-template.md` 那一笔）。
- 契约权威：**PRD v1.9**（`66f61f4` + 路径笔误更正 `8889ac7`，版本号仍 v1.9）。
- 台账：`docs/progress-log.md` —— §6.7（失败包络四条）、**§6.8（本轮七条裁定）**、**§8.5（token 精细化方案）**。
- 用例集：老大-测试 **v4.19**（166 条 / 🔒47 / 111-111 不变，C42/C43 已关闭）。
- 技能规格 v1.5；符号清单 `422a8a3`；边界清单 v3（26 行）；`docs/step1-symbol-inventory.md`。

## 二、已做

1. **第三批对外口径七条已裁定并回信**（台账 §6.8）：schema 清空 `data.required` + compare/suggest 的 `patternProperties ^coverage$`（不改 PRD）；`search_airports`/`reauth_channel`/`check_channel_health` 失败体不带 `data`；`AllChannelsUnavailable` 保留（请老四在 §4.3 补列举）；NotFound 时 `coverage.partial` 不出现；**超时口径以 §7.1 矩阵行为准**（`Timeout` 只在「15 秒耗尽且未取得任何渠道结论」时）；C43 取「键都在、值诚实」（`priceRange` 保持值类型 struct）；解法 A 点头，形态 = **数据体自定义 `MarshalJSON` + 未导出 `failedOnly`** ⇒ 台账 §6.7 第 5/7 条作废、第 8 条保留。
2. **PM 侧实测**：工作区在途代码 build/vet 通过，`go test ./internal/mcpserver/... -count=1` 全绿（15.9s）；研发自建 `batch3_failure_test.go` 覆盖失败体只含 coverage、成功态键齐全、部分 NotFound 保留报价、InvalidArgument 无 data。
3. **token 精细化方案落地**：台账 §8.5（`efdf0a4`）；`memory/token_guard.py` + `UserPromptSubmit`/`SessionStart` hook 已挂（备份 `~/.claude/settings.json.bak-20261206-token-guard`）；派工/交接模板 `docs/handoff-template.md`。
4. **owner 已授权**（2026-12-06「确认实施」）：PM 可主动 `orca bot new-chat`；三方 bot 换会话不需要 owner 授权。
5. **item 15 真实上游冒烟已授权**（2026-12-06）：owner 授权**一次**（飞猪国内 + 去哪儿低价库各一次、免登录免签名只读）；授权已下发研发（`msg_25ac0d870044`），台账已刷（`020e05a`）。
6. **U1–U10 未验证项清单已入库**（`d58ac91`）：新增 `docs/unverified-items.md`（10 条全文 + 每条「回填落点」列 + 状态列）。**此前该清单只在研发交付会话附件里、从未入库**，导致研发按仓库检索查不到 U1/U2/U5/U8/U9、无法回填 —— 根因已修，指路已发（`msg_169012049d73` / `msg_e05a27297b80` / 回复 `msg_859ce8bd5320`）。
7. **第三批收尾 worker 曾被 429 打停 5 小时**（告警 `msg_rest_25e5cd78cd05aa67aa91b467`，unhandled）：PM 核对工作区确认产物都在，但 `aggregate.go` 两处待修未落（NotFound 判定 bug、`verdict` 超时判据）。已发续跑指令（`msg_f67b928ca5af`），worker 恢复 working。

## 三、未做 / 在等谁

| 谁 | 等什么 | 唤醒方式 |
|---|---|---|
| 大姐夫-研发 | ① **第三批已改完待交 sha**：NotFound 判定 + `verdict` 判据（`res.Conclusions == 0`，PM 已核代码在位）+ 台账 §6.9（已写未提交，27 项未提交改动）⇒ 交**一笔** sha + `go test ./... -count=1` 原始输出；② **贴 item 15 冒烟的错误对象**（`errorType` + `Message` 里的 detail + `Op`）—— 零成本、不打上游，PM 用它定位飞猪取数失败原因 | agent 邮件 |
| 老四-产品 | PRD 补四条澄清（§4.0 data 适用范围 / §4.3 补列举 / §7.1 超时三条并列 / §4.1 无报价取值），**不动版本号**；U1 若确证含税 ⇒ PRD §3.2/§3.3 回填（由 PM 派工，研发不得自改 PRD） | agent 邮件 |
| 老大-测试 | 守门位**后于实现**再写；等 PM 交同一 sha 做独立全量复跑；U1 结论出来后再按结论改断言（PM 派工）。**注意**：首版若只剩去哪儿一个渠道，`cheapest` 为 nil、`cheapestAny` 仍有值 ⇒ 老大据实写用例预期，别把 nil 当 bug | PM 派工 |
| **owner** | ① **item 15 三问待拍**（2026-12-06，Needs you，各带推荐）：③ 是否补飞猪诊断 / ① 是否扩授权 V2 / ② 飞猪缺失如何处置；② PRD v1.9 审核 | item 15 / item 1 |

## 四、下一步命令（可直接跑）

```bash
# 1) 研发交 sha 后：干净 clone 复验（PM 只跑一次，不重复）
cd /Users/liyang129/code/flight-mcp && git archive <sha> | (mkdir -p /tmp/fm-<sha> && tar -x -C /tmp/fm-<sha>)
cd /tmp/fm-<sha> && go build ./... && go vet ./... && gofmt -l . && go test ./internal/mcpserver/... ./internal/suggest/... -count=1

# 2) 同一 sha 交测试侧独立全量复跑（由测试侧跑，输出原样贴回）
# 3) 收口后刷符号清单 + 开 L4 golden（item 2）
# 4) token 用量复算（每阶段一次即可）
python3 ~/.claude/projects/-Users-liyang129--orca-bots-bot-3/memory/token_delta.py --since=<ISO> ~/.claude/projects/-Users-liyang129--orca-bots-bot-{3,4,5,6} ~/.claude/projects/-Users-liyang129-code-flight-mcp
python3 ~/.claude/projects/-Users-liyang129--orca-bots-bot-3/memory/token_guard.py
```

## 五、口径指针（不贴长文）

- 失败包络四条（带 data / 只装 coverage / 四集合是数组 / 参数非法不带 data）⇒ PRD v1.9 §4.0
- 出参 schema 两处（清空 `data.required`、compare/suggest 的 `patternProperties ^coverage$`）⇒ 台账 §6.8 裁定 1
- 超时三条并列 ⇒ PRD v1.9 §7.1（矩阵行为准）+ 台账 §6.8 裁定 5
- C43 取值 ⇒ 台账 §6.8 裁定 6 + 用例集 v4.19 的 TC-AC1-8
- 守门十条 ⇒ `docs/handoff-batch3.md` §4.3
- 三方分工：产品 = 老四-产品、实施 = 大姐夫-研发、测试 = 老大-测试；**owner 只与 PM 对齐目标与验收**

## 六、PM 纪律（换会话后照旧，细则见台账 §8.4/§8.5）

每轮 ≤1 封出信且一次问完；回信 ≤200 字（一行结论 + 指针）；不跑全量测试、不重挖数字（数字由执行方给）；命令收窄（`grep -m`、`Read` 带区间、`inbox --limit 3`）；上下文 > 80k 或轮次 > 60 ⇒ 换会话（已授权）。

## 2026-12-06 更新（换会话后从这一节起步）

- **台账**：新增 §6.10（第四批派出 + PRD 澄清落库 + 第四角落裁定）—— 以 §6.10 为准；§6.9 及其以前的行一字未改。
- **最新 sha**：PRD 澄清 `a1b7013`（澄清五条、**不动版本号，仍 v1.9**）；第三批实现 `58e38ea`。
- **在跑的 worker**：第四批只读离线诊断 dispatch `ctx_2113904150fb`（挂 item 1），交付 `docs/fliggy-parse-offline-analysis.md`。
- **等 owner**：item 15 三个问题（飞猪诊断授权 / V2 授权 / 首版飞猪缺失处置）；owner 一答即唤醒。
- **等研发一句话**：那条 `NotFound` 是「渠道未参与」还是「渠道内失败结论」—— 决定要不要改判 `AllChannelsUnavailable`。
- **零成本线索**（勿重复排查）：归档 `/Users/liyang129/code/flight-mcp-archive/fzcap-2026-12-05/` 里有 6 条真实上游 HTTP 200 响应与 3 个现场页面，但属国际 poller 接口，国内 `searchow/search.htm` 无数据载荷样本。

## 2026-12-06 追加（第四角落已确认 / 守门第 3 步已交老大）

- **第四角落已确认**（研发逐字核过，依据见 item 18 评论）：那条 `NotFound` 是「渠道未参与」（`mergeOutcomes` 里直接 continue —— 不计 attempted、不计 Conclusions、不进 channelsFailed）⇒ 结论数 0 ⇒ **维持 `Timeout`、不出补丁**。台账 §6.10 第 4 条的裁定成立。
- **守门第 3 步已交测试侧**：`老大-测试` 收到 handoff —— 对代码基线 **sha `58e38ea`** 做**独立**全量复跑（其后的两笔 `a1b7013` PRD 澄清、`5b95320` 台账**只改文档**，不影响测试结论）；并核对用例集里「**整体超时**」行的 coverage 断言是否已按 PRD 澄清①（**被掐断的渠道进 `channelsFailed`**，不再是字面的「四集合全空」）。
- **PM 侧干净 clone 自验跳过**（省 token、不重复跑全量）：独立复跑以老大从同一 sha 的结果为准 —— 全绿即过闸，不绿由老大直接回研发与 PM。
- **在跑的 worker**：第四批只读离线诊断 `ctx_2113904150fb`（交付 `docs/fliggy-parse-offline-analysis.md`）。
- **等 owner**：item 15 的 ①V2 授权 / ③补一次诊断（item 18 是同一组问题，研发已声明以 item 15 的答复为准）。

## 2026-12-06 追加二（研发侧：整体超时的 coverage 补齐 ⇒ 守门第 3 步基线换成 `8620d4e`）

- **核出并已修**：第三批（`58e38ea`）的 `internal/mcpserver/aggregate.go` `verdict` 超时分支返回 `emptyCoverage()`（四集合全空），与 **PRD v1.9 澄清 ①**（§7.1「整体超时」行 + 表下「超时口径」注：「被整体预算掐断的渠道进 `channelsFailed`…**所以上表『整体超时』行的 coverage 不是字面的『四集合全空』**」）不一致 ⇒ 已按 PRD 补齐实现。**不是改口径**：PRD 是契约权威，澄清 ① 是 §6.10 第 3 条已落库（`a1b7013`）的既定裁定 ⇒ 这是把实现追平到已落库的权威口径，**不需要产品或 owner 再拍**。
- **新 sha（守门第 3 步的复跑基线）**：**`8620d4e`**（实现 + 两条守门用例 + 边界清单第 26 行回写）；台账 §6.11 在 `54ec6db`；`a1b7013` / `5b95320` / `13c0bcc` 三笔只改文档。**请以 `8620d4e` 为基线复跑** —— `58e38ea` 停在旧口径，按澄清 ① 核对会判红。该 sha 上 `go test ./... -count=1` 全量绿（14 包，mcpserver 34.3s）。
- **边界清单第 26 行已回写**（标 **v3.1 勘误**，**其余 25 行逐字不动**）：原写「四集合全空」与 PRD 冲突 ⇒ 改为「**被整体预算掐断的渠道进 `channelsFailed`**（未完成：尝试过但没给出结论，**且同时在 `channelsQueried`**）；本次压根没参与的渠道进 `channelsSkipped`；其余集合无条目时是 `[]`」。
- **给测试侧（老大）的断言口径**：「整体超时」行按 PRD 澄清 ① 写 —— 被掐断渠道在 `channelsQueried` + `channelsFailed`；`channelsSucceeded` 是空数组；`channelsSkipped` 只放本次没参与的渠道（不变式② `channelsSkipped ∩ channelsQueried == ∅`）；`NotFound` 渠道**不进任何集合**（边界清单第 22 行）。「超时三条并列」的判据是**结论数**不是尝试数。
- **第四角落不变**：「整体预算耗尽 + 一个 `NotFound` + 一个被掐断」⇒ 维持 `Timeout`、不出补丁（`NotFound` 属「渠道未参与」：不计 attempted、不计 `Conclusions`、不进 `channelsFailed` ⇒ 结论数 0）。
- **研发侧在跑**：第四批只读离线诊断 `ctx_2113904150fb`（交付 `docs/fliggy-parse-offline-analysis.md`）；交回后派「**飞猪直连取数修复**」worker（第三批收口后的第一优先修复项）。owner 拍板前不改 PRD / 边界清单 / 代码口径。
- **等 owner**：item 18 = item 15 的同一组问题（① 扩授权 V2 航司官网对照 / ③ 补一次飞猪诊断，只回显状态码 + 顶层键名）。② 首版飞猪缺失处置按「首版照发 + 飞猪取数第一优先」推进，**不必等 owner**；诊断先离线比对、V2 暂不授权。
