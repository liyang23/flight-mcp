# PM 阶段交接（第六批，2026-12-06 21:xx）—— item 2 收口 + 两处 note 修完 + ③ 清理删除轮次

> 换会话后**从这份起步**。上一份：`docs/handoff-pm-phase5.md`（已过时）。

## 一、当前基线

- repo HEAD：`4b43523`（两处对外 note 缺陷修复 + 回归用例）；`faa2976` = 真实上游冒烟第二次回填；`582b5b3` = skill 规格 v1.6；`eaf5105` = PRD U8/U10① 回写（版本号不动，仍 v1.9）。
- **在途**：删除轮次 worker `ctx_9b2bd647fbeb` 在跑（spec `docs/handoff-cleanup-delete-round.md`）；它会提交 `docs/fliggy-international-feasibility.md`、国际线二期素材目录、`.gitignore` 与 resource-share 侧的删除。
- **禁止 `git add -A`**：同工作树有两个执行者（PM + worker），提交一律显式路径。
- 本文件由 PM 直接改（**未提交**，worker 在跑时不与它争 index.lock；下轮空闲时再入库）。

## 二、已做

1. **item 15 收口（Done）**。真实上游冒烟第二次成功：飞猪 57 条有价航班（解析修复 `6a0b601` 生效，排除 H5/HTML 壳路径）；V1 已做、倾向含税（57/57 `price > buildPrice`，差 190~1980 元）；**V2 未授权 ⇒ 不下终局判断** ⇒ 对外 `priceBasis` 维持 `tax_unknown`、`comparable` 维持 `false`、常量表与「## 结论」段一行未改。**U8 转「已确证」；U1/U2/U5/U9 仍未销账**。
2. **item 2 已 Done**：skill 可用性被**真实跑通**证明 —— 端到端样例 worker `ctx_f8347a1e9b2a`（`docs/skill-e2e-sample.md`，`7f91f4d`）用离线夹具回放驱动真实 MCP 工具，三类建议各 1 条 + §5.5 十列 + §5.6 三段 + 日期试算 7 天；测试侧独立复跑 **0 红**（顶层 PASS 305 / 子用例 154），用例集 v4.23。
3. **item 20 已 Done**：`4b43523` —— 缺陷 1 改在生成处 `internal/suggest/judge.go`（两边国家集合都已知且不同才判 R-7，空集合=未知不误报，compare 与 suggest 同规则）；缺陷 2 改在 `internal/mcpserver/tools.go` 两处（固定说明由聚合层挂一次，调用方沿用 `res.Notes`，文案一字未改）。回归用例 `internal/suggest/note_r7_test.go`、`internal/mcpserver/note_once_test.go`。**PM 独立复核通过**：提交只含 4 个文件、diff 内无 priceBasis/comparable/固定文案改动、自跑两包全绿。
4. **token 减负四刀**（本日实测，见 `memory/token-cost.md` §六）：四方原始 315M / 折算 55M，95% 是 cache_read；根因＝四个长会话每次唤醒全量重放 90–115k。四刀：① 默认派 worker 而不是唤醒三方长会话；② 派工 spec 写死预算（≤60/≤40/≤30 次调用、输出 ≤1500/1200/800 字、ctx>90k 停、命令收窄）；③ 三方 bot 全部 `orca bot new-chat`（唤醒成本 110k → ~5k）；④ PM 自己换会话。**新纪律：能自己动手的收尾不派 worker**（PRD 四处措辞 + 台账 §6.18 都是 PM 自己改的）。

## 三、未做 / 待办

| # | 事项 | 谁做 | 等什么 |
|---|---|---|---|
| 1 | ~~L4 golden 复跑（基准=规格 v1.6）~~ | **已完成**（`ctx_78028d92a7fd`）：一致 35 / 不一致 0 / 未找到 1；输出层零差异 | — |
| 2 | ~~L0/L1/L2 独立复跑~~ | **已完成**：0 红（顶层 PASS 305 / 子用例 154），用例集 v4.23 | — |
| 3 | ~~端到端建议样例~~ | **已完成**（`ctx_f8347a1e9b2a`，`7f91f4d`）⇒ **item 2 已 Done** | — |
| 4 | ~~修两处对外 note 缺陷~~ | **已完成**（`ctx_ead0d2cc3b99`，`4b43523`）⇒ **item 20 已 Done** | — |
| 5 | ~~item 1 ③ 清理 resource-share 旧物料与旧分支~~ | **已完成**：删除轮次 `ctx_9b2bd647fbeb`（`d2acd75`）+ PM 复核后 `git branch -D feat/qunar-flight-mcp`（2026-12-06 22:xx） | — |
| 6 | ~~PRD U8/U10① 回写~~ | **已完成**：`eaf5105`（版本号不动，仍 v1.9） | — |
| 7 | V2（航司官网票面价+税费两段对照） | **owner** | owner 已明确**暂不授权**；⇒ U1/U2/U5/U9 保持未销账，**不反复问** |
| 8 | ~~凭证面三项（#23 cookies.json / #25 qunar-login-session.md / #26 qunar-flight-feasibility.md）~~ | **已完成**（owner 2026-12-06「按建议处理」）：整份挪进 `flight-mcp-archive/rs-credential-face-2026-12-06/`（逐文件 sha256 校验一致、目录 700 / 文件 600），原三处已从 resource-share 删除 | — |

**③ 删除轮次的 PM 裁定**（worker 照做）：删 #1–#12、#18–#22；#14 先回写进 `docs/fliggy-international-feasibility.md` 再删；#15/#16/#17 复制迁入 flight-mcp 国际线二期素材目录再删；#23/#25/#26 不删；#24/#27 整目录与 #28–#36 不动；分支 #13 `feat/qunar-flight-mcp` 回写核对后才删、先试 `-d` 被拒回报；flight-mcp 根 `.gitignore` 补 `.cache/`。

**③ 收尾复核（PM 自查，2026-12-06 22:xx）**

- 删除轮次回信：B 段 20 条已删；A 段 `#14` 回写与 `#15/#16/#17` 迁入由 `d2acd75` 落库（核：`docs/fliggy-international-feasibility.md` 有「增补（2026-12-05）：国际线「淘宝 cookie + 真实浏览器」双条件已跑通」；`scripts/fliggy-intl-playwright/` 下 `fliggy_intl_flights.js`、`chrome_cookie_dump.py` 在位）。
- 分支 `#13`：核对通过后 PM 执行 `git branch -D feat/qunar-flight-mcp`（was `5629dfd`）⇒ resource-share 现只剩 `feat/timeshare-prototype` 一条分支，机票两个提交（`a7a642e`/`aa4f37a`）已随分支下线（reflog 尚可短期恢复）。
- resource-share 工作区曾只剩**三处未跟踪凭证面**：`fliggy-flight/.cache/cookies.json`（#23）、`qunar-flight/docs/qunar-login-session.md`（#25）、`qunar-flight/docs/qunar-flight-feasibility.md`（#26）。owner 2026-12-06 拍板「按建议处理」⇒ 已整份归档到 `flight-mcp-archive/rs-credential-face-2026-12-06/`（保留原路径结构，**逐文件 sha256 校验与原件一致**，目录 700 / 文件 600，归档目录自带 `README.md` 说明含明文凭证禁止入库），原三处及其空目录**已从 resource-share 删除**，`git status` 现为空、只剩 `feat/timeshare-prototype` 一条分支 ⇒ **③ 清理全部完成**。
- flight-mcp 侧 `.gitignore` 已覆盖 `.cache/`（第 49 行），无需再补。


## 四、下一步命令

```sh
cd /Users/liyang129/code/flight-mcp
git log --oneline -3
git status --short                 # 在途未提交清单
go test ./internal/mcpserver/... ./internal/price/... ./internal/coverage/... 2>&1 | tail -20
```

## 五、口径指针

- PRD **v1.9**（`66f61f4` + `a1b7013`/`d9a5d48`/`eaf5105`）= 唯一权威；skill 规格 **v1.6**（`582b5b3`）= skill 侧唯一权威（逐字话术 + 职责边界）。
- 台账 `docs/progress-log.md`：**§6.17**（PRD 复核）、**§6.18**（L4 复跑 + item 2 收口 + token 四刀）、§8（10 条纪律权威版）、§8.5（token 精细化方案）。
- 判定纪律：`docs/fliggy-price-basis.md`（V1/V2 判据）、`docs/unverified-items.md`（U 清单）、`reference/channel-facts.yaml`。
- 符号清单 `docs/step1-symbol-inventory.md`；用例集 **v4.23**；派工模板 `docs/handoff-template.md`；清理清单 `docs/resource-share-cleanup-list.md`。
- item：**#15 Done**、**#2 Done**、**#20 Done**、**#1 Done**（③ 清理全部完成：旧物料已删、旧分支已 `-D`、三处凭证面已归档后删除 ⇒ resource-share 只剩分时共享资源）。
- **PM 自查动作**：能自己动手的收尾**不派 worker**；worker 只派**需要独立跑验证**的活。
