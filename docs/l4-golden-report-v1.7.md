# L4 golden 比对报告 v1.7：flight-price-planner SKILL.md vs 实现规格

- 报告日期：2026-12-06
- 复跑对象：`bc60916`（代码面 = `c945c8e` 首批口径收敛 + `bc60916` check_channel_health 补改）
- 实现物（被比对）：`skills/flight-price-planner/SKILL.md`（539 行）
- 基准（规格）：`docs/spec/skill-flight-price-planner.md`（**v1.7**，515 行，commit `c945c8e`）
- 第二来源（仅三方对正时启用）：`docs/spec/prd-flight-mcp.md`（PRD **v1.10**，1540 行，commit `c945c8e`）
- 比对范围：**仅 §3.1 / §3.3 / §6 / §7.1 / §8** 五节；规格其余章节不参与判定
- 上一轮：`docs/l4-golden-report-v1.6.md`（基准 = 规格 v1.6）⇒ 一致 35 / 不一致 0 / 未找到 1

## 方法与判定口径（与 v1.6 完全一致，未改）

1. **逐字比对**：两文件对应章节整段抽出做**字节级 diff**（非语义等价判断）。中文标点、空格、数字、占位符、`**` 加粗、`§` 出处标注、句末句号一律计入。
2. **三方对正**：仅当规格那五节**直接引用 PRD 逐字文案**时，才把 PRD v1.10 当第二来源核对三方；偏差记入「说明」列与未决项，**不改变判定值**。
3. **判定三值**：`一致` / `不一致` / `未在 SKILL.md 找到对应`。
4. **分层口径**：`用户可见输出层`（§3.3 `note` 列、§6 话术正文、§7.1 行为表、§8 两个 golden 块）与 `出处标注/注解/标题层` **分开计**，不混算。
5. 本轮**只验证不改口径**；实现代码、PRD、规格、用例集、台账**一行未改**，本轮唯一新增文件即本报告。

---

## 一、全量复跑（干净检出）

方法（不动共享工作树）：

```sh
git archive bc60916 | tar -x -C /tmp/fm-item21
cd /tmp/fm-item21 && go build ./... ; go vet ./... ; gofmt -l . ; go test ./... -count=1
```

| 项 | 结果 |
|---|---|
| `go build ./...` | **零输出** |
| `go vet ./...` | **零输出** |
| `gofmt -l .` | **零输出** |
| `go test ./... -count=1` | **exit 0** |
| 包数 | **11 个包 ok / 0 FAIL**（另 5 个包无测试文件：`cmd/flightmcp`、`internal/channelid`、`internal/channelset`、`internal/config`、`internal/credential`） |
| 顶层 PASS | **311**（FAIL 0 / SKIP 0） |
| 子用例 PASS | **154**（FAIL 0） |

**与 `bc60916` 提交说明的预期（顶层 311 / 子用例 154）完全一致**，无差异。

**失败分类（四类）**：代码坏了 / 渠道风控拦了 / 疑似渠道改版（parse）/ 实现未就绪 —— **一条都不适用**。全离线不触网；`scripts/smoke-live.sh` 未跑；未读真实凭证；未引 `flight-mcp-archive/`。

---

## 二、首批口径回归（人工核对，逐条行号证据）

### 2.1 `check_channel_health` 的 `supportedChannels` / `deferredChannels` —— ✅ 通过

- `internal/mcpserver/tools.go:1045-1049` `firstBatch` = `channelid.QunarLowprice` / `channelid.QunarList` / `channelid.FliggyDomestic` —— **三个，无第四个**。
- `internal/mcpserver/tools.go:1050-1059` `deferred` = **两条，各带原因**：`fliggy_intl_calendar`（L1052-1054，原因「国际线，owner 2026-12-06 拍板首批只做国内线，本期不实现」）、`fliggy_intl_detail`（L1055-1058，原因「需人机验证（x5），与 cookie 无关，走 sidecar，二期」）。
- 出参：`tools.go:1115` `SupportedChannels: channelNames(supported)`；`tools.go:1116` `DeferredChannels: deferred`。
- **显式点名延后渠道 ⇒ 取「点名的 ∩ 首批」**：`tools.go:1065-1072`（`supported = intersectChannelIDs(firstBatch, ids)`）→ `tools.go:1180-1191` `intersectChannelIDs` 按 `firstBatch` 顺序取交集。延后渠道即便被点名也只留在 `deferredChannels`，同一工具不出现两套标准。
- 守门位：`internal/mcpserver/channel_health_scope_test.go`（140 行，新增）+ `internal/mcpserver/default_channels_test.go`（56 行，新增）。

### 2.2 默认渠道集不含 `fliggy_intl_calendar`，常量与注册表条目仍在 —— ✅ 通过

- **默认渠道集**：`internal/mcpserver/aggregate.go:68-72` `defaultChannels` = `QunarLowprice` / `QunarList` / `FliggyDomestic` —— **不含** `fliggy_intl_calendar`。
- **常量仍在**：`internal/channelid/channelid.go:25` `FliggyIntlCalendar ID = "fliggy_intl_calendar"`（L42 仍在渠道清单内）。改动**仅注释**（L18-25 加「延后，不在首批」）。
- **注册表条目仍在**：`internal/channel/registry.go:60` `ChannelFliggyIntlCalendar`；鉴权表 `registry.go:100` `AuthClassNone`；`registry.go:106` experimental 列表。
- 装配层：`internal/channelset/channelset.go:55-72` 只登记飞猪国内 + 去哪儿；`fliggy_intl_calendar` 首批无直连实现 ⇒ 聚合层如实放 `channelsSkipped`（注释 L51-54 已同步）。
- ⚠️ **口径提示**：派工文字写「`internal/channelset` 的 `defaultChannels`」，但该包**不持有** `defaultChannels`；默认渠道集实际定义在 `internal/mcpserver/aggregate.go:68`。**核对对象按实现事实认定**，非缺陷。

### 2.3 `internal/price/basis.go` 的 `fliggy_intl_calendar` 四个固定值一字未改 —— ✅ 通过

`git diff 7906d68..HEAD -- internal/price/basis.go` = **仅 +3 行注释**（L72-74），**取值与文案一字未改**：

| 字段 | 行号 | 现值 |
|---|---|---|
| `Kind` | `basis.go:77` | `KindRouteMin` |
| `PriceBasis` | `basis.go:78` | `PriceBasisTaxIncluded` |
| `comparable` | 由唯一公式 `comparable = (kind == flight_detail && priceBasis == tax_included)` 推出 | `false`（`route_min` 恒不可比，与 PRD `prd-flight-mcp.md:263` 同形） |
| `Note` | `basis.go:79` | 「日期粒度最低价，无起降时刻，仅供国际线日期级比价」 |

### 2.4 固定文案 / `priceBasis` / `comparable` 全局未变 —— ✅ 通过

- `git diff 7906d68..HEAD -- internal/price/ docs/fliggy-price-basis.md` 输出**仅** `basis.go` 的 3 行注释；**`docs/fliggy-price-basis.md` 零改动**（`git diff --stat` 为空）⇒ 「## 结论」段（`docs/fliggy-price-basis.md:14-36`）**一行未动**。
- 结论段所称「对外 `priceBasis` 维持 `tax_unknown`、`comparable` 维持 `false`」指 **`fliggy_domestic`**：`internal/price/basis.go:66` `PriceBasis: PriceBasisTaxUnknown`、`:68` `TaxConfirmed: false` —— 该条目**字节未改**（diff 只在 `fliggy_intl_calendar` 条目前加了注释）。
- **PRD §3.2 固定文案表**：`docs/spec/prd-flight-mcp.md:263` 的 `fliggy_intl_calendar` 行**只在渠道名后加「（延后（不在首批））」**，`kind` / `priceBasis` / `comparable` / `note` **四格一字未动**；§3.3 同渠道行（`:286`）同样只加标注。

### 2.5 对外文档不再声称首批支持国际日期级比价 —— ⚠️ 1 处残留措辞，其余全部通过

对外文档（`docs/spec/**`、`skills/flight-price-planner/SKILL.md`、`README.md`、`reference/**`）中 `fliggy_intl_calendar` 的**全部**出现按语境分类如下（行号逐处列出）：

| 类 | 语境 | 出现位置 | 判定 |
|---|---|---|---|
| A | **明确标注「延后（不在首批）」** | PRD `:151` `:177` `:179` `:183` `:263` `:286` `:322` `:343` `:349` `:884` `:901` `:1046` `:1210` `:1231` `:1237` `:1308` `:1503`；规格 `:167` `:235` `:244`；SKILL.md `:162` `:230` `:239`；README `:101` `:105` `:142` `:193` `:200` `:204` `:210` `:221` `:225` `:247`；`reference/channel-facts.md` `:34` `:564` `:998` `:1015` `:1053`；`reference/channel-facts.yaml` `:60-68` `:463-464` `:818` `:822` `:852` | ✅ 通过 |
| B | **历史变更叙述**（每条自带「注：该渠道自 v1.10 起延后、不在首批」） | PRD `:24` `:25` `:34` `:86-94`；规格 `:13`；`reference/channel-facts.yaml` `:45` `:61` | ✅ 通过 |
| C | **接口事实表「验证状态」列** | README `:88`「**已验证可用（接口事实）**；**渠道延后（不在首批）**」、`reference/channel-facts.md` `:30` 同形 | ✅ 通过（是**上游接口事实**的声称，非「首批支持」声称；同行已带延后标注；该表列全部 6 条渠道，非首批表） |
| D | **渠道身份/别名/脚本引用** | `reference/channel-facts.md` `:57` `:626` `:665-670`；`reference/channel-facts.yaml` `:45` `:61` `:466` `:540-545`；README `:142` | ✅ 通过（渠道身份 ≠ 首批支持） |
| **E** | **残留措辞（唯一）** | **PRD `:1158`** —— §7.1 降级矩阵行「**国际线只有日期级数据**（首批）」 | ⚠️ **缺陷（措辞层）**，见下 |

**E 项说明（唯一残留）**：PRD `:1158` 所在小节 §7.1 降级矩阵（`:1138-1172`）的表下注（`:1165-1171`）只覆盖风控优先 / 超时口径 / 超时三条并列 / 403 一律判风控，**没有任何国际线限定语**；该行的「（首批）」是**首批口径下的国际线分支定义**，字面预设了「首批有国际线」。同口径的 PRD `:1206`（§7.5）、`:1210`/`:1212`（§7.6）**都已带上**「本条为国际线延后时的预置口径，首批只做国内线、不触发」，PRD 变更记录 `:90` 声明要给 §7.1/§7.5/§7.6 加限定，**§7.1 这一行漏了**。对照：`skills/flight-price-planner/SKILL.md` §7.1 行为表（`:353-367`，13 行）**根本没有国际线行**、规格 §7.1 同形 ⇒ **实现物侧无此声称**，缺口只在 PRD 的降级矩阵行。**本轮不自行改文案，报 PM 处置。**

**另记（非缺陷、不在本轮 §2.5 判定面）**：README `:96`「Go 侧首批只直连实现 `qunar_lowprice` / `fliggy_domestic` 两个」与 §2.1 的 `supportedChannels` 三个渠道**不矛盾** —— 前者讲**已登记的直连适配器**（`channelset.go:66-71` 只登记这两个），后者讲**首批受支持集合**（含 B 类 `qunar_list`，凭证就绪即启用）。

---

## 三、L4 golden 逐条判定（36 条，与上一轮同口径同粒度）

| 编号 | 规格位置（v1.7） | SKILL.md 位置 | 判定 | 说明 |
|---|---|---|---|---|
| D-01 | §3.1 四段结构代码块 L117–123 | L114–120 | 一致 | 四段标题、顺序、占位说明首行字符级相同 |
| D-02 | §3.1 【对比表】行 L120 | L117 | 一致 | 「`**再加…两列**——PRD §7.5 要求…`」两边同形 |
| D-03 | §3.1 与 PRD §5.5 结构一致的说明句 **L125** | — | **未在 SKILL.md 找到对应** | 唯一残留差异（详见 §四） |
| D-04 | §3.1 格式细则 L127–134 | L122–129 | 一致 | 表头 + 4 行规定字符级相同 |
| D-05 | §3.3 固定映射表 L162–168 | L157–163 | 一致 | 整表逐字相同（含 `channel` 键名的「（延后（不在首批））」标注，v1.7 两边同形） |
| D-06 | §3.3 `note` 列 5 条 L164–168 | L159–163 | 一致 | 5/5 逐字一致（字节级 diff 为空） |
| D-07 | §3.3 `note` 列三方对正（PRD §3.2 `prd-flight-mcp.md:263`） | 同上 | 一致 | PRD v1.10 → 规格 v1.7 → SKILL.md 三方字符级相同 |
| D-08 | §3.3 三条硬规则 L170 | L165 | 一致 | 全文一致（含 F-6） |
| D-09 | §6 使用规则前言 L273 | L270 | 一致 | 「逐字 / 自撰」分流规则一致 |
| D-10 | §6.1 表 L277–283 | L274–280 | 一致 | 5/5 话术正文一致 |
| D-11 | §6.1 `cheapestAny` 行来源列 L282 | L279 | 一致 | 两边同为不含 TC 用例号 |
| D-12 | §6.2 表 L287–296 | L284–293 | 一致 | 8/8 话术正文一致 |
| D-13 | §6.2 五项「PRD 逐字」三方对正 L289/291/292/293/296 | L286/288/289/290/293 | 一致 | PRD v1.10 → 规格 → SKILL.md 三方字符级相同 |
| D-14 | §6.2「用了缓存」L294 /「起飞时间提示」L295 /「日期未覆盖」L290 | L291 / L292 / L287 | 一致 | 逐字一致；标注为「PRD §6.3 + §5.5 合成」；**PRD 侧句号偏差本轮已闭合**（见 §六） |
| D-15 | §6.3 表 L300–305 | L297–302 | 一致 | 4/4 话术正文一致 |
| D-16 | §6.3 模板句行来源列 L305 | L302 | 一致 | 两边同为 `PRD §5.5 逐字` |
| D-17 | §6.3 模板句使用条件补注 L307 | L304 | 一致 | 两边逐字相同（v1.7 在其后各加 2 行「预置口径」限定，两边同形） |
| D-18 | §6.4 小节标题 L311 | L308 | 一致 | 「（§7.2 用）」两边同形 |
| D-19 | §6.4 表 L313–323 | L310–320 | 一致 | 9/9 话术正文一致 |
| D-20 | §6.4 缺凭证行来源列 L315 | L312 | 一致 | 两边同为「，PRD §7.1 只给缺席说明」 |
| D-21 | §6.5 表 L327–338 | L324–335 | 一致 | 10/10 话术正文一致 |
| D-22 | §6.5「触发风控」L331 | L328 | 一致 | 与 PRD §7.1 两行（`:1145` / `:1148`）现形同形，**PRD 异文本轮已统一** |
| D-23 | §6.6 表 L342–348 | L339–345 | 一致 | 5/5 话术正文一致 |
| D-24 | §6.6 顺序调整提醒（工具侧）L348 | L345 | 一致 | 话术列与来源列两边同形 |
| D-25 | §6.6「无推荐」L345 /「顺序调整提醒」L347 | L343 / L342 | 一致 | 标签「PRD §5.5 同义」；单位固定「分钟」；**PRD 句末句号偏差本轮已闭合** |
| D-26 | §7.1 行为表 L356–370 | L353–367 | 一致 | 13 行 × 4 列整行逐字一致 |
| D-27 | §7.1 `browser_unavailable` 行 L366 | L364 | 一致 | 「（PRD 逐字）」两边同形 |
| D-28 | §7.1 表下注 L372 | L369 | 一致 | 全文一致 |
| D-29 | §8 前言 L395–397 | L393–395 | 一致 | 示例编号口径三段逐字一致 |
| D-30 | §8.1 场景 L401 + 工具返回 L403 | L399 / L401 | 一致 | 两行逐字一致 |
| D-31 | §8.1 golden 块 L405–425 | L403–423 | 一致 | **主基准①**：字节级 diff 为空（21 行） |
| D-32 | §8.1 注解段 L427 | L425 | 一致 | 两边同形（跨文件锚点用标题） |
| D-33 | §8.1 刻意让 `cheapestAny` 更低 注解 L429 | L427 | 一致 | 全文一致 |
| D-34 | §8.2 场景 L433 + 工具返回 L435 | L431 / L433 | 一致 | 两行逐字一致（v1.7 两边同加「预置口径、不触发」尾注） |
| D-35 | §8.2 golden 块 L437–461 | L435–459 | 一致 | **主基准②**：字节级 diff 为空（25 行） |
| D-36 | §8.2 注解段 L463 | L461 | 一致 | 两边同形（含 `F-8 / §5.4` 关键依据） |

---

## 四、差异清单（仅 1 条）

| 编号 | SKILL.md 行号 | 规格行号 | 差异摘要 | 层级 |
|---|---|---|---|---|
| D-03 | —（无对应；§3.1 止于 L129 格式细则表） | **L125**（+ L126 空行） | 规格 §3.1 独有说明句：「与 PRD §5.5 的结构一致（测试侧 TC-AC9-1 / TC-AC12-5 按这四段断言；TC-AC9-1 只要求 ≥ 方案/总价/差价/总时长/中转 5 列，本规格是它的超集）。」SKILL.md 未抄 | **说明性文字层**（非用户可见输出、非出处标注、非判定语义） |

**整节字节级 diff 结果（复核命令见 §八）**：§3.1 = 仅规格多 2 行（D-03）；**§3.3 / §6 / §7.1 / §8 四节 diff 全为空**。

---

## 五、汇总与分层

| 判定 | 条数 | 编号 |
|---|---|---|
| 一致 | **35** | 除 D-03 外的其余 35 条 |
| 不一致 | **0** | — |
| 未在 SKILL.md 找到对应 | **1** | D-03 |
| **表格合计** | **36** | 与上一轮同口径 |

**分层结果**

| 层级 | 结果 |
|---|---|
| **用户可见输出层**（§3.3 `note` 列 / §6 话术正文 / §7.1 行为表 / §8 两个 golden 块） | **逐字一致，0 差异**（D-06/D-07/D-10/D-12/D-15/D-19/D-21/D-23/D-26/D-31/D-35 逐条字节级 diff 为空） |
| 出处标注 / 注解 / 标题层 | **0 差异**（v1.7 两边同加 §5 / §6.3 / §8.2 的「预置口径、不触发」限定，逐字同形） |
| 规格有、SKILL.md 无 | 1 条（D-03，说明性文字层，不影响用户可见输出与判定语义） |

**对比上一轮**：一致 35 → **35**；不一致 0 → **0**；未找到 1 → **1**（同一 D-03）。**v1.7 的口径收窄（首批只做国内线）没有在实现物与基准之间造成任何新增差异。**

---

## 六、三方对正（PRD v1.10）：v1.6 的 4 项未决项**全部关闭**

v1.6 报告 §五 列的 4 项 PRD 侧未决（U10① / U8① / U8② / U8③），本轮核查 PRD **v1.10** 现状：

| 编号 | PRD 现状（v1.10） | 规格 / SKILL.md 现状 | 状态 |
|---|---|---|---|
| U10① | `:1145` HTTP 403 行与 `:1148` 人机验证行**现均为**「XX 渠道触发风控，本次未取到」（无「了」，异文已统一） | 规格 `:331` / SKILL `:328` 同形 | ✅ **已关闭** |
| U8① | `:1196`「XX 渠道用的是 X 分钟前的缓存价。」句号**在引号内** | 规格 / SKILL 同形 | ✅ **已关闭** |
| U8② | `:1130`「…价格大概率上涨。」句号**在引号内** | 规格 / SKILL 同形 | ✅ **已关闭** |
| U8③ | `:1099`「游玩顺序改变，需调整酒店与门票预订。」句号**在引号内** | 规格 / SKILL 同形 | ✅ **已关闭** |

落地依据：PRD v1.9 澄清 ⑥（`prd-flight-mcp.md:80`）已回写，v1.10 继承。**这 4 项本轮只落在 PRD ↔ 规格 ↔ SKILL.md 的三方对正上，不改变本报告任何判定值**（v1.6 报告把它们记为未决项，本轮起不再是未决项）。

---

## 七、指针三处核对（PRD v1.10 / 规格 v1.7 / 用例集 v4.24）

| 位置 | 期望 | 实际 | 判定 |
|---|---|---|---|
| PRD 头部 | v1.10 | `prd-flight-mcp.md:3` 「文档版本：**v1.10**」 | ✅ |
| 规格头部 | v1.7 | `skill-flight-price-planner.md:3` 「文档版本：**v1.7**」 | ✅ |
| SKILL.md §0 权威表 | PRD v1.10 / 规格 v1.7 | `SKILL.md:14` PRD「当前 v1.10」、`:15` 规格「当前 v1.7」 | ✅ |
| 规格 → PRD 指针 | PRD v1.10 | 规格 `:21`「`docs/spec/prd-flight-mcp.md`（v1.10）」 | ✅ |
| PRD → 规格指针 | 规格 v1.7 | PRD `:93`「skill 规格 **v1.6 → v1.7**…用例集头部指针（**v4.23 → v4.24**，指针切 PRD v1.10 / 规格 v1.7）」 | ✅ |
| 用例集头部版本 | v4.24 | `flight-mcp-test-cases.md:3` 「版本：**v4.24**」 | ✅ |
| 用例集 → PRD 指针 | PRD v1.10 | 「规格来源」行：「**PRD v1.10**，commit `c945c8e`」 | ✅ |
| 用例集 → 规格指针 | 规格 v1.7 | 「skill 规格来源」行：「**v1.7**，commit `c945c8e`」 | ✅ |

**结论：三处指针互相引用对得上。** 但用例集（**测试侧 bot-6 家目录、仓库外，只读核对、未代改**）有 **2 处过时指针**，写进报告不代改：

1. 状态行仍写「✅ PRD v1.9 已定稿（`66f61f4` + `8889ac7` 路径笔误更正，2026-12-06）—— **基准指针已切到 v1.9**」；字面与 PRD v1.10 现状不符（属历史叙述段）。
2. 「skill 规格来源」行末：「`skills/flight-price-planner/SKILL.md`（实现物、不是基准；**最新对齐 `56b78c6`**——10 项裁定与规格 v1.6 逐字同形）」；SKILL.md 的最新对齐 commit 实为 **`c945c8e`**（已与规格 v1.7 同形，见 `git log --oneline -1 -- skills/flight-price-planner/SKILL.md`）。

---

## 八、待 PM 处置项（本轮一行未改）

| 编号 | 事项 | 归属 |
|---|---|---|
| P1 | **PRD `:1158`（§7.1 降级矩阵）「国际线只有日期级数据」（首批）」缺「延后/预置口径、不触发」限定**（唯一残留措辞；同口径的 §7.5 `:1206`、§7.6 `:1210`/`:1212` 已带限定，PRD 变更记录 `:90` 亦声明要给 §7.1 加限定） | PRD 侧（产品） |
| P2 | 用例集（仓库外）状态行「基准指针已切到 v1.9」与「SKILL.md 最新对齐 `56b78c6`」两处过时指针 | 测试侧 |

---

## 九、复核方式（只读，原样可复现）

```sh
cd /tmp/fm-item21            # git archive bc60916 | tar -x -C /tmp/fm-item21
S=docs/spec/skill-flight-price-planner.md; K=skills/flight-price-planner/SKILL.md
diff <(sed -n '115,135p' $S) <(sed -n '112,130p' $K)   # §3.1（预期：仅规格多 2 行说明句 = D-03）
diff <(sed -n '160,171p' $S) <(sed -n '155,166p' $K)   # §3.3（预期：空）
diff <(sed -n '273,351p' $S) <(sed -n '270,348p' $K)   # §6（预期：空）
diff <(sed -n '354,373p' $S) <(sed -n '351,370p' $K)   # §7.1（预期：空）
diff <(sed -n '393,466p' $S) <(sed -n '391,464p' $K)   # §8（预期：空）
diff <(sed -n '405,425p' $S) <(sed -n '403,423p' $K)   # §8.1 golden 块（预期：空）
diff <(sed -n '437,461p' $S) <(sed -n '435,459p' $K)   # §8.2 golden 块（预期：空）
diff <(sed -n '164,168p' $S) <(sed -n '159,163p' $K)   # §3.3 note 列（预期：空）
```

本轮**未写任何文件**（除本报告）、**未改口径**、**未触网**、**未跑 `scripts/smoke-live.sh`**、**未读真实凭证**。
