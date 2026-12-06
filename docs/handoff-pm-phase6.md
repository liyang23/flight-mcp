# PM 阶段交接（第六批，2026-12-06 20:xx）—— token 减负 + item 15 收口

> 换会话后**从这份起步**。上一份：`docs/handoff-pm-phase5.md`（已过时）。

## 一、当前基线

- repo HEAD：`faa2976`（修复后真实上游冒烟第二次实测回填）；`582b5b3` = skill 规格 v1.6（10 项 L4 裁定落地）；`fc7a448` = 阶段交接更新；`2b36907` = PRD v1.9 澄清的 PM 独立复核（台账 §6.17）。
- **在途未提交文件（共享工作树，处置权归 worker ctx_78028d92a7fd）**：
  - `skills/flight-price-planner/SKILL.md`（12-06 18:17，10 裁定落地）
  - `internal/mcpserver/envelope_guard_l0_test.go`（12-06 17:53，测试侧 701 行外部包络层守门用例）
  - `docs/handoff-l4-rerun-v16.md`（本轮派工 spec，worker 会一并提交）
- **禁止 `git add -A`**：同工作树有两个执行者（研发 + worker），提交一律显式路径。

## 二、已做

1. **item 15 收口（Done）**。真实上游冒烟第二次成功：飞猪 57 条有价航班（解析修复 `6a0b601` 生效，**排除 H5/HTML 壳路径**）；V1 已做、**倾向含税**（57/57 `price > buildPrice`，差值 190~1980 元）；**V2 未授权 ⇒ 不下终局判断** ⇒ 对外 `priceBasis` 维持 `tax_unknown`、`comparable` 维持 `false`、常量表与「## 结论」段一行未改。**U8 转「已确证」；U1/U2/U5/U9 仍未销账**（V2 未授权 / 语义判不出 / 映射未覆盖 / 文案未穷举）。
2. **item 2 阻塞解除**：产品 10 项 L4 裁定已落规格 **v1.6**（`582b5b3`）⇒ 上一轮 L4 报告（基准=v1.5）作废，本轮基准换 v1.6。
3. **token 减负（本日实测，见 `memory/token-cost.md` §六）**：本地零点起四方原始 **315M / 折算 55M**，95% 是 cache_read；根因＝四个长会话每次唤醒全量重放 90–115k。
   - 已给 **研发 / 测试** 发换会话令（`orca bot new-chat`，三方 bot 无需 owner 授权）；**测试已切新会话**并确认 `envelope_guard_l0_test.go` 归属 worker（老大-测试 item 3 已记）。
   - 本轮起 **默认派 worker（每次新会话）而不是唤醒三方长会话**；派工 spec 写死预算。

## 三、未做 / 待办

| # | 事项 | 谁做 | 等什么 |
|---|---|---|---|
| 1 | ~~L4 golden 复跑（基准=规格 v1.6）~~ | **已完成**（`ctx_78028d92a7fd`）：一致 35 / 不一致 0 / 未找到 1；输出层零差异；落库 `56b78c6`/`97fe788`/`77e34ad` | — |
| 2 | **L0/L1/L2 独立复跑**（基线 `77e34ad`；用例集 **v4.22** / PRD v1.9 / 规格 v1.6） | 测试侧（`msg_89eec278e461`） | item 2「skill 可用」的运行层最后一关 |
| 3 | **item 1 ③ 清理 resource-share 旧物料与旧分支** ＋ **PRD 两处异文统一**（U8/U10①，PM 已裁定，**不动版本号**） | 待派（研发在出只读待删清单） | **L4 已过 ⇒ 闸门已开**；清单到位即派，两件事合一个 worker 省一次会话 |
| 4 | V2（航司官网票面价+税费两段对照） | **owner** | owner 已明确 **暂不授权**；⇒ U1/U2/U5/U9 保持未销账，不反复问 |
| 5 | skill 侧最终验收（L1/L2） | 测试侧 | 等 #1 |

## 四、下一步命令

```sh
cd /Users/liyang129/code/flight-mcp
git log --oneline -3
git status --short                 # 在途未提交清单
go test ./internal/mcpserver/... ./internal/price/... ./internal/coverage/... 2>&1 | tail -20
```

## 五、口径指针

- PRD **v1.9**（`66f61f4` + `a1b7013`/`d9a5d48`）= 唯一权威；skill 规格 **v1.6**（`582b5b3`）= skill 侧唯一权威（逐字话术 + 职责边界）。
- 台账 `docs/progress-log.md`：**§6.17**（PRD 复核）、**§8.5**（token 精细化方案）、§8（10 条纪律权威版）。
- 判定纪律：`docs/fliggy-price-basis.md`（V1/V2 判据）、`docs/unverified-items.md`（U 清单）、`reference/channel-facts.yaml`。
- 符号清单 `docs/step1-symbol-inventory.md`；用例集 v4.19；派工模板 `docs/handoff-template.md`。
- item：**#15 已 Done**；**#2 In progress**（worker `ctx_78028d92a7fd`）；**#1 Waiting**（等 #1 复跑通过）。
