# flight-mcp 进展台账（PM 维护）

> 维护人：李阳-项目经理｜最后更新：2026-12-05 晚
> 用途：三方（产品 / 研发 / 测试）协作口径与进度的**单一台账**。**权威口径不在本文**——口径以 `docs/spec/prd-flight-mcp.md`（PRD）与 `docs/spec/skill-flight-price-planner.md`（规格）为准；本文只记录**当前进度、已裁事项、谁在做什么、下一步**。

## 一、项目目标（owner 2026-12-05）

1. **flight-mcp**：Go 版 MCP 服务，支持查询多渠道指定航线价格，**价格低的排在前面**；由 `resource-share` 迁入飞猪 / 去哪儿机票物料，作为独立项目推进。
2. **flight-price-planner skill**：输入行程（城市序列、可选日期），结合票价给出可执行的航班建议（加中转站、改游玩顺序、微调出发日期），并说明省钱幅度与代价；**没有明确日期时主动试算更划算的日期组合**。

owner 已拍板的口径（不再逐条重复，详见 PRD 与条目）：
- 首批渠道 Tier-1 = 去哪儿低价 + 飞猪国内 + 飞猪国际日历（experimental）；去哪儿登录态为 Tier-1.5 鉴权档，**无凭证则该渠道 skipped、其余渠道照常比价**。
- 凭证由 skill 驱动 CDP 登录抓取、存本地（`~/.config/flight-mcp/credentials.json`，目录 0700 / 文件 0600）；**最终用户不手贴 cookie**；凭证不入库、不进日志、不进对话。
- **国际线首批只做日期级比价**（无起降时刻）→ 示例①那类「加中转站省 500 元」在国际线上**只给「待你确认」**，不自动采纳。
- **档位只看 `durationKnown`，绝不查城市属国**；拿到真实时刻后按同一条门槛判定、可自动采纳（无额外金额门槛）。
- 默认门槛：**省 ≥ 100 元、多花 ≤ 180 分钟**（可配置）。
- **先不建 GitHub 远端**：全部 commit 留本地，不开 PR、不依赖 CI；跑批命令写进 `scripts/` 与 README。
- 归档目录那批明文凭证已失效或用不上、**不轮换**，但**不得入库、不得作夹具或运行时来源**。

## 二、当前阶段

| 阶段 | 状态 |
|---|---|
| Phase 1 迁移与基座 | ✅ 已完成（物料 + `channel-facts.md` / `channel-facts.yaml` 已入库，固定文案以 PRD §3.2 为唯一权威） |
| Phase 2 Go 版 MCP 服务 | 🔄 Step 0/1 已入库；**Step 2 在途**（第一批 `internal/suggest` 19 个符号 + 解 `l0_pending` tag + 自跑通） |
| Phase 2 渠道适配器 | ⏳ 第二批，紧接第一批 |
| Phase 2 聚合层 | ⏳ 第三批（`internal/mcpserver` 聚合与出参填充，**L4 golden 的前置**），第二批一落地就起 |
| Phase 3 skill | 规格 v1.5 / PRD v1.7 已定稿；**SKILL.md 已定稿**；待 Step 2 与聚合层落地后做 **L4 golden 比对** |

**基准链（唯一权威）**：PRD v1.6 → **v1.7（`c328638`）**；skill 规格 v1.4 → **v1.5（`94ac67b`）**；`SKILL.md` = `1076a5b` + `b0d1df0`（§10 补半句，产品逐字复核通过，**已定稿**）。
**L4 golden 基准 = 规格 §3.1 / §3.3 / §6 / §7.1 / §8**；`SKILL.md` 是实现物、不是基准。

## 三、已裁事项（2026-12-05，全部只改措辞与补可抄的行，**无口径分叉**）

| # | 事项 | 裁定 |
|---|---|---|
| 1 | 渠道级超时 | 渠道级任何超时 → `ChannelUnavailable`（渠道级、其余渠道照常、整体 `ok=true`）；**`Timeout` 只用于整体级**——工具级 15 秒墙钟耗尽且未取得任何渠道结果 → `ok=false`、四集合全空 |
| 2 | 凭证格式非法（本地判定、不触网） | 内部 `credential_invalid`（细分 `malformed_credential`）、对外 `CredentialExpired`（诊断用）、coverage 进 `channelsSkipped`，**不进 `channelsFailed`**（不触网 ⇒ 不在 `channelsQueried`） |
| 3 | `NoData` 落点 | **保留枚举、不新增**；注明「仅内部诊断（内部 kind `no_data`）、**不进响应体的 `errorType`**」；无价由 `dataEmpty=true` + `quotes=[]` 表达 |
| 4 | HTTP 状态码映射 | `401/407 → CredentialExpired`；**`403 → ChallengeRequired`（状态码即判据、无条件）**；`429 → RateLimited`（并入既有「渠道被限流」行）；其余 `4xx`（含 `404`）→ `ChannelUnavailable`；`404` 归内部 `parse` |
| 5 | 超时产出点 | 改完后 `httpx` **不再产出 `ErrTimeout`** → 对外 `Timeout` 唯一产出点 = **聚合层**（工具级预算耗尽） |
| 6 | 预算不等号 | **渠道级兜底预算不得低于工具级 15 秒**（相等即可，聚合层 deadline 起算更早会先到）。**低于**它 → 每个渠道各自先报 `ChannelUnavailable` → 整体退化成 `AllChannelsUnavailable` → `Timeout` 成为永不出现的枚举值 |
| 7 | `Options.Transport` | **出站域名白名单（C-8 / AC-13.9）必须在注入的 transport 之前生效、不得被绕过**；**注入只在测试路径可用**（生产默认 nil → 默认 transport）；§7.2 的 15 秒总等待上限与退避（1s、3s）在注入场景同样成立 |
| 8 | `totalDurationMin` | 拿不到时刻出 **`null` 不是 `0`**（PRD **§7.6**，另见 §4.5；`internal/mcpserver/types.go` 的 `*int` nil → `null`）；排序规则「`null` 排最后」 |
| 9 | `costs` 字段 | 现在**不动规格**（`internal/mcpserver` 未暴露、对外契约没变）。**记在案：日后若接进 MCP 出参，规格 §2.3 / §3.2 必须补一行** |
| 10 | 出处标注类小出入 | **一律不补**；**SP↔TC 映射以规格 §9 为唯一权威**，`SKILL.md` 里不放第二份 |
| 11 | 章节编号错位 | SKILL.md 多一个 §0，**内部自洽，不改**；跨文档引用时对照 |

## 四、三方分工与当前状态

| 角色 | 负责 | 当前状态 |
|---|---|---|
| 老四-产品 | PRD / 规格 / 用例集口径、逐字复核 | ✅ PRD v1.7（`c328638`）、规格 v1.5（`94ac67b`）已入库；⏳ 研发改完 24 行清单后**再核一次**（只读、回结论） |
| 大姐夫-研发 | Go 实现 | 🔄 Step 2 第一批在途（worker `ctx_929b2c919b77`，**19 个符号**）；本轮已落 `cdcbd69`（渠道级单次超时）、`f53e035`（渠道级预算超时 + `ReasonMalformedCredential` + `Options.Transport` 白名单前置）；⏳ 交「已实现、tag 已解、自己跑通了」+ `go doc -all` 符号清单；⏳ 改 `SKILL.md` §0 指针一行（→ PRD v1.7 / 规格 v1.5） |
| 老大-测试 | L0/L1/L2 用例、验收 | 🔄 L1/L2 在写（工作区 6 个未跟踪测试文件）；⚠️ **本轮 429 配额中断**，待恢复；⏳ 修 3 条 fixture（`apperr.ErrTimeout` → `ErrChannelUnavailable`，**断言一个字不动**）；⏳ TC-AC4-11 把 `NoData` 标为例外；⏳ **TC-SUP-7 要拆分**（403→`ChallengeRequired`、429→`RateLimited`、503→`ChannelUnavailable`）；⏳ §7.1 逐行覆盖补到 **22 行** |

## 五、共享工作区纪律（三方都适用）

1. **绝不改写历史**（不 reset / checkout / stash / rebase / 回退他人 commit）；若某个 commit 裹进了别人的文件，**在上面追加一个纠正 commit 并立刻报 PM**。
2. 提交前跑 `git diff --cached --name-only` 自查；**禁止 `git add -A`、禁止目录级 add、禁止 `git commit -a`**。
3. 要取消暂存别人的文件只能用 `git restore --staged <file>`，**不许 checkout / 删除**。
4. 当前工作区常有两方未提交文件并存（研发的 `internal/suggest/*` 在途 + 测试的 `*_test.go` 未跟踪）——**各自只提自己的文件**。

## 六、下一步（按序）

1. 研发：Step 2 第一批 19 个符号落地 + 解 tag + 自跑通 → 回「已实现、tag 已解、自己跑通了」+ `internal/suggest` / `internal/mcpserver` 的 `go doc -all` 符号清单 → **PM 刷 `docs/step1-symbol-inventory.md` 并转测试侧**。
2. 研发：改 `SKILL.md` §0 指针一行（PRD v1.7 / 规格 v1.5）。
3. 研发：第二批渠道适配器 → **第三批 `mcpserver` 聚合层与出参填充**（L4 golden 前置，第二批一落地就起）。
4. 测试：修 3 条 fixture + TC-AC4-11 / TC-SUP-7 两处改法 + §7.1 逐行覆盖补到 22 行；**研发说「已实现、tag 已解、自己跑通了」之后**独立复核那 29 条 L0 待跑用例，交三样：**命令原文、逐条通过/失败、四类失败分类**。
5. 产品：研发改完 24 行清单后再核一次（只读、回结论）。
6. PM：`docs/step1-symbol-inventory.md` 在研发每次动 `internal/suggest` / `internal/mcpserver` 后重刷；L4 golden 开跑前把基准锁死。

## 七、风险与阻塞

| 风险 | 现状 | 处置 |
|---|---|---|
| **429 Token Plan 配额上限** | 老大-测试本轮**被 429 打断**（回信中断）；工作区产物未丢（6 个测试文件仍为未跟踪、内容完好） | **需 owner 提额或买积分**；配额恢复后**逐条重发指令**、先核对工作区未提交文件再决定收尾或换人；**不降规格** |
| 共享工作区并发提交 | 研发在途文件与测试未跟踪文件并存 | 纪律已传达；每次提交自查 `git diff --cached --name-only` |
| 国际 poller sidecar 20 秒 vs 工具级 15 秒 | 二期 sidecar 落地时要定边界：sidecar 启动/抓取超时应 ≤ 工具级预算，否则**整体先中止 → 整体 `Timeout`**，而不是渠道级 `ChannelUnavailable` | 记在案，sidecar 开工时定；**不写进 PRD** |
| `Timeout` 成为死枚举 | 只要**渠道级兜底预算不低于**工具级 15 秒即可避免（见第三节第 6 条） | 已写进研发实现约束 |
