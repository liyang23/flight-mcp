# 派工 spec：首批口径收敛为「只做国内线」（item 21）

> 触发：owner 2026-12-06 拍板「收敛为只做国内线」。
> 权威链：**PRD（`docs/spec/prd-flight-mcp.md`）→ skill 规格（`docs/spec/skill-flight-price-planner.md`）→ `skills/flight-price-planner/SKILL.md`**。
> 固定文案的唯一权威仍是 **PRD §3.2**；本轮**固定文案取值一字不改**。

## 0. 一句话目标

把「首批渠道范围」从「去哪儿低价 + 去哪儿列表 + 飞猪国内 + **飞猪国际日历**」收敛为
**「去哪儿低价 + 去哪儿列表 + 飞猪国内」（国内线）**，并在 PRD / skill 规格 / SKILL.md /
`reference/channel-facts` / README / 代码默认渠道集上**口径一致**地写明：
**首批只做国内线，国际日历与国际明细均延后；对外不再声称首批支持国际日期级比价。**

## 1. PM 裁定（照做，不要自行发挥）

### 裁定 ①：首批渠道集合

| 渠道 | 首批？ | 裁定 |
|---|---|---|
| `qunar_lowprice`（A 类免凭证） | ✅ 首批 | 保留 |
| `qunar_list`（B 类鉴权） | ✅ 首批 | 保留（无凭证时 `no_credential` 缺席） |
| `fliggy_domestic`（A 类免凭证） | ✅ 首批 | 保留 |
| `fliggy_intl_calendar` | ❌ **延后** | **移出首批渠道表与默认渠道集**；保留常量与注册表条目，标注「延后（不在首批）」 |
| `fliggy_intl_detail` | ❌ 延后 | 维持现状（二期 experimental、C 类浏览器挑战），本轮**只补「与国际日历同属延后」的表述**，不动它 |

**首批只做国内线** ⇒ `fliggy_intl_calendar` 与 `fliggy_intl_detail` 都不在首批。

### 裁定 ②：代码改法（关键，别改成「删干净」）

**保留 `channelid.FliggyIntlCalendar` 常量与 `channel.ChannelFliggyIntlCalendar` 别名**，
理由是仓库既有先例：`internal/channel/registry.go` 的注释写明「**常量只声明渠道身份，不代表有直连实现；有没有直连适配器看注册表**」，
而 `fliggy_intl_detail` 同样**没有直连适配器**、同样保留着常量与注册表条目 —— 本轮让
`fliggy_intl_calendar` 与它**同构**，比「删常量」更自洽，也不必把 17 个 Go 文件里的
测试 fixture 全换一遍。

必须做的代码改动：

1. `internal/mcpserver/aggregate.go`：`defaultChannels` **移除 `channelid.FliggyIntlCalendar`**，
   只留 `qunar_lowprice` / `qunar_list` / `fliggy_domestic`；该 var 上方注释同步改口径
   （现在写「PRD §4.1：A 类三个全开 + B 类」—— 改成「首批只做国内线：去哪儿低价 + 去哪儿列表 + 飞猪国内」）。
2. `internal/channelid/channelid.go`：`FliggyIntlCalendar` 的注释改成
   「飞猪国际低价日历（**延后，不在首批**；无直连适配器）」；`All()` 的顺序注释若提到「国际渠道在后」保持即可，**顺序不动**。
3. `internal/channel/registry.go`：`ChannelFliggyIntlCalendar` 的注释同步加「延后（不在首批）」。
   **不要**新增 `experimentalChannels` 条目 —— 那会牵动 L1 断言与验收条目，收益不抵风险；
   「延后」在注释与文档层写清楚即可。
4. `internal/price/basis.go`：`fliggy_intl_calendar` 的 priceBasis 条目**保留**（文案与取值一字不改），
   注释补「延后（不在首批）」。**注意**：`comparable` 公式与常量表取值**一个字都不许改**
   （`comparable = kind == flight_detail && priceBasis == tax_included`）。
5. `internal/channelset/channelset.go`：注释若提到国际日历「未注册直连」，同步为「延后」口径。

**显式点名该渠道时的行为（必须保持诚实缺席，不要改成报错）**：
`channels` 入参传 `fliggy_intl_calendar` 仍**合法**（`channelid.Valid` 仍为 true），
但它没有直连适配器 ⇒ 按既有 `not_applicable` 分支缺席，理由文案沿用既有那句
「该渠道首批没有直连实现（或本进程未开启真实触网 FLIGHT_MCP_LIVE）」——**不要新造文案**。

### 裁定 ③：文档改法与版本号

**PRD 版本号 v1.9 → v1.10**（本次是**首批支持范围收窄** = 对外承诺变化，按项目先例
「对外响应字段集/口径变更 ⇒ 版本号 +1」处理；与前几次「只把已实现口径写明确 ⇒ 不动版本号」不同）。

连带指针（**三处都要改，且必须互相对得上**）：
- PRD：`docs/spec/prd-flight-mcp.md` 文档头版本号 + 变更记录加一条；
- skill 规格：`docs/spec/skill-flight-price-planner.md` **v1.6 → v1.7**；
- 用例集：**v4.23 → v4.24**（指针切 PRD v1.10 / 规格 v1.7；**用例条数、🔒数、追溯矩阵不动**）；
- 台账 `docs/progress-log.md` 的口径指针同步。

PRD 正文必改位置（自己再 grep 一遍 `fliggy_intl_calendar` / `国际`，共 27 处，逐处判断）：

1. **§3.1 标题**「首批渠道（A 类 3 个 + B 类 1 个）」→「首批渠道（A 类 2 个 + B 类 1 个；**首批只做国内线**）」。
2. **§3.1 首批渠道表**：`fliggy_intl_calendar` 行从首批表移出，改列到表下方的
   「**延后（不在首批）**」一行（与 `fliggy_intl_detail` 的「❌ 二期」行同列表达）。
3. **§3.1 owner 拍板注**：原「国际线首批只做日期级比价」整段改为
   「**首批只做国内线**；国际线（含国际日历、国际明细）**延后**，本期不实现、不声称支持；
   拿到真实时刻后按同一条门槛判定这条**预置口径保留**（`durationKnown`、不查城市属国）—— 首批不触发」。
4. **§3.1 的 A 类准入段**：保留「技术上 A 类免凭证」的属性描述，但注明 `fliggy_intl_calendar`
   **不在首批**（A 类 ≠ 首批，别把属性判据和首批范围混成一件事）。
5. **§3.3 固定文案表**：`fliggy_intl_calendar` 行**保留**，口径列加「**延后（不在首批）**」标注；
   **文案取值与 `comparable` 取值一个字都不许改**。
6. **§4.1 / §4.6 的 JSON 示例与表格**：`channelsQueried` / `channelsFailed` 里出现的
   `fliggy_intl_calendar` 要换成**实际会出现的渠道组合**（首批只有 3 个渠道；
   `qunar_list` 无凭证时进 `channelsSkipped`），示例必须**自洽**（JSON 与表格一致）。
7. **§5.x / §7.6 / G-8 的国际线建议口径（R-10、`durationKnown` 档位）**：**保留**，
   但统一加一句限定「**本条为国际线延后时的预置口径，首批只做国内线、不触发**」。
   **不要因为首批不做国际线就删掉这些判定口径** —— 二期接通时要用。
8. **§10 非目标**：加一条「**国际线（含 `fliggy_intl_calendar` 国际日历、`fliggy_intl_detail` 国际明细）不在首批范围**」。
9. **变更记录**：加一条「**v1.10 变更**」，写明 owner 拍板、首批范围收窄、
   **对外字段集 / 类型 / 嵌套结构 / 判定语义 / 逐字话术取值一律未变**、三处指针牵动。

**skill 规格 v1.7 与 SKILL.md**：同步首批渠道口径与「首批只做国内线」表述。
**逐字话术、判定阈值（R-1..R-10）、十列表格、三段结构一个字符都不许改**；
本轮只改**渠道范围表述**。SKILL.md 是实现物，必须与规格 v1.7 一致。

**`reference/channel-facts.md` + `.yaml`**：首批渠道清单改成国内线口径；
`meta.go_id_map` 保留 `fliggy_intl_calendar`（常量仍在），但首批/默认相关字段标「延后（不在首批）」。

**`README.md`**：Phase 成果段与工具表里涉及首批渠道的表述同步（国际日历标延后）。
**历史文档不动**：`HANDOVER.md`、`reference/python/README.md`、`docs/flight-mcp-go-plan.md`、
`docs/fliggy-*.md` 等是**迁移期历史记录**，不改写；在台账里写一句「历史文档中的国际线表述是当时状态，现行口径见 PRD v1.10」。

### 裁定 ④：测试

- 现有用例里**断言「默认渠道集合含 `fliggy_intl_calendar`」**的地方必须改（自己 grep 找全：
  `internal/mcpserver/*`、`internal/price/ac2_l0_test.go`、`internal/coverage/*` 等）。
- **不得为了让测试变绿而删断言或放宽断言**；改法是把期望值改成新的首批集合，语义不变。
- **新增一条回归用例**：断言 `defaultChannels` **不含** `fliggy_intl_calendar`，
  且**含** `qunar_lowprice` / `qunar_list` / `fliggy_domestic`。
- 只用 `fliggy_intl_calendar` 当**通用 fixture 渠道名**（coverage 行覆盖、apperr 包装等）的用例**不必改**
  —— 常量仍在，语义不变。

### 裁定 ⑤：验收（数字由你给，别写「已验证」）

```sh
cd /Users/liyang129/code/flight-mcp
go build ./... && go vet ./... && gofmt -l .        # 三条都零输出
go test ./... -count=1                              # 顶层 FAIL 0、SKIP 0
grep -rn "fliggy_intl_calendar" docs/spec/ skills/ reference/channel-facts.yaml README.md
```

最后一条 grep 的结果里，**每一处都必须是「延后 / 不在首批 / 二期」语境**，
**不得**出现在「首批」「默认」「A 类全开」「已验证可用」这类声称语境里 —— 逐处说明。

**禁止 `git add -A`**：同工作树可能还有别人在动，提交一律显式路径。

## 2. 交付物

1. 代码 + 测试改动（裁定 ②④）。
2. PRD v1.10、skill 规格 v1.7、SKILL.md、`reference/channel-facts.md`/`.yaml`、README、用例集指针、台账指针（裁定 ③）。
3. 一份**改动清单**（入库为 `docs/intl-calendar-scope-change-list.md`）：
   每个文件 → 改了什么 → 为什么 → 引用了哪条裁定。
4. 报告（回信正文，≤1200 字）：**先给数字**（改了几个文件、几处口径、`go test` 顶层 PASS/FAIL/SKIP、
   子用例 PASS/FAIL、grep 残留处数），再列**三处你拿不准或做了取舍的地方**，最后列「未做/留给二期」的。

## 3. 预算与纪律

- **≤80 次工具调用**，回信 **≤1200 字**；上下文 >90k 就停下回报。
- **命令收窄**：只允许 `git status --short` / `git diff --stat` / `git diff --cached --name-only` /
  `git log --oneline -3` / `go build ./...` / `go vet ./...` / `gofmt -l .` / `go test ./... -count=1` /
  `grep -rn` / `ls`；**不许**跑 `git add -A`、不许联网、不许碰仓库外路径（**不要**改
  `flight-mcp-archive/`、`resource-share/`）。
- 只提自己的文件；提交信息用中文，格式对齐仓库既有风格。
- **不确定就回报，不要自行扩范围** —— 尤其不要动逐字话术、不要动 `priceBasis` / `comparable` 取值、
  不要动固定文案表的取值、不要给 `experimentalChannels` 加条目。
