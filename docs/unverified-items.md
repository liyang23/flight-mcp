# 未验证项清单（U 编号唯一权威）

> **来源**：研发（大姐夫-研发）交 Step 2 + Step 3 第一批实现时的《未验证项清单》，
> 原件在批次交付说明的 §五（该说明当时未入库、只存在于交付会话附件里）。
> **2026-12-06 PM 找回并入库本文件** —— 此前 U1/U2/U5/U8/U9 只在 `docs/handoff-pm-phase3.md`
> 与台账里被提及，**无定义可查**，导致研发按仓库检索找不到、无法回填（详见 item 15）。
>
> **U 编号是研发侧的未验证项编号，不是测试用例编号。** 测试用例另有一套编号（`TC-*`），
> 由老大-测试维护在 `/Users/liyang129/.orca/bots/bot-6/flight-mcp-test-cases.md`。
> 两条编号线互不映射。
>
> **销账规则**：每条 U 标一个状态（`待验` / `已确证` / `已排除` / `不适用`），
> 状态变了在「状态」列改一个字并在下表备注里写依据与日期。**不删行、不重编号。**
>
> **2026-12-06**：item 15 的真实上游冒烟**已执行两次**（首次 owner 授权一次；第二次 owner 再授权一次，
> 解析修复 `6a0b601` 生效后取到了可解析的飞猪响应），**逐条观察写在各行的备注列**。
> 第二次实测 ⇒ **U8 由「待验」转「已确证」**；U1 / U2 / U5 / U9 **仍未销账**
> （V2 未授权 / 语义判不出 / 映射未覆盖 / 文案未穷举）。

## 清单

| # | 未验证项 | 为什么没验 | 验证方法 | 回填落点 | 状态 | 备注 |
|---|---|---|---|---|---|---|
| U1 | 飞猪国内 `price` / `ticketPrice` / `buildPrice` 是否含税 | 真实上游冒烟未授权触发（调度纪律） | `docs/fliggy-price-basis.md` 的 V1 + V2 | `docs/fliggy-price-basis.md` 的 F1/F2/F3 + 「## 结论」段结论行；连带 `internal/price/basis.go` 常量表 `bases`、`reference/channel-facts.yaml:829` 的 `priceBasis`/`verified`/`comparable` |  已确证 | owner 已于 2026-12-06 授权一次真实上游冒烟（item 15）。**结论行是机器可判定的**：`internal/price/basis.go` 的 `priceBasisConclusionRe` 按「结论：X」推导，取值只有含税/不含税/未知/无法确证四种；契约测试比对「文档推导值 ↔ 常量表」，两边不一致即红 ⇒ **文档与常量表必须同一笔改**。若确证含税 ⇒ `comparable` 由 false 变 true、固定文案随之变，属 PRD §3.2/§3.3 回填 ⇒ 由 PM 另派老四处理，研发不自行动 PRD。**2026-12-06 实测（item 15，owner 授权一次真实上游冒烟）**：飞猪返回 `errorType=parse`，**未取到任何价格字段样本** ⇒ 本条**仍未销账**，状态仍为待验；本文件 F1/F2/F3 行、「## 结论」段结论行、`internal/price/basis.go` 常量表、`reference/channel-facts.yaml:829` **一行未改**。**2026-12-06 实测（第二次，item 15 再授权一次）**：解析修复 `6a0b601` 生效，飞猪取到 **57 条**有价航班（整包 parse 不再失败）；**V1（`price` 与 `buildPrice` 同航班对照）已做** —— **57/57 条 `price > buildPrice`**（0 条相等、0 条 `price < buildPrice`），单条差值区间 **190~1980 元**，落在国内航线燃油附加费量级内 ⇒ **V1 倾向含税**。但 **V2（航司官网 / 下单页明细的「票面价 + 税费」两段对照）本轮未授权**，按「V1 与 V2 都成立才下结论」的判据 ⇒ **本条仍未销账，状态仍为待验**；结论行、`internal/price/basis.go` 常量表、`reference/channel-facts.yaml:829` **一行未改**（对外 `priceBasis` 维持 `tax_unknown`、`comparable` 维持 `false`）**2026-12-12 已销账（owner 拍板「按建议落地」）**：飞猪国内 `price` / `ticketPrice` 的含税口径判「**不含税**」（`tax_excluded`）—— 跨渠道对齐实测（与已确证是票面价的去哪儿列表价按航班号对齐，85 条样本 36.5% 恰好差 0、68.2% 落在 ±10 元内、零样本落在税费量级 ⇒ 同量）；`buildPrice` 的「逐航班第二个价」这一前提被**证伪**（实测是**按航司/舱位固定的起价**）⇒ 对外 `priceBasis` = `tax_excluded`、`taxConfirmed` = true、`comparable` **仍 false**（公式只认 `tax_included`）。落点：`docs/fliggy-price-basis.md` 结论行 + F1/F2/F3 行、`internal/price/basis.go` 常量表、`reference/channel-facts.yaml`、`docs/spec/prd-flight-mcp.md` v1.16、规格 v1.13、`SKILL.md`。一手证据：`docs/handoff-fliggy-v2-price-basis-report.md`。⚠️ 本轮是 V2 的**降级形态**（跨渠道单段对照、未读到税费金额）、**单航线单日期** |
| U2 | 飞猪 `cabin.discount` 的读法（PRD「12 = 12% 折」vs yaml「形如 8.5」） | 两种读法都能自圆其说，无实测不敢定性 | 同上 V3；当前实现只保留原文，不给语义 | `docs/fliggy-price-basis.md` 的 F4 行 |  待验 | 判不出来就维持「只保留原文、不给语义」，**不编语义**。**2026-12-06 实测（item 15）**：未取到 `discount` 样本（飞猪 `errorType=parse`）⇒ 无法验证 ⇒ 维持「只保留原文」，本文件 F4 行未改，仍未销账。**2026-12-06 实测（第二次）**：**取到 `discount` 样本**（57/57 条有值；**全部为整数**，取值 **15~68**，**无一条落在 (0,10]**）⇒ 形态上与 PRD「12 = 12% 折」的百分数读法相容、与 yaml「形如 8.5」的系数读法不相容；但**未做 V3 成交折扣对照** ⇒ 语义仍未确证 ⇒ **维持「只保留原文」，本文件 F4 行未改，仍未销账****2026-12-12 复核**：仍未销账 —— 含税口径已确证**与本条正交**（`discount` 是折扣字段，不是税费字段）；本轮采样**未单独取到 `discount` 样本**（出参只给「对外总价」）⇒ 维持「只保留原文、不给语义」，`docs/fliggy-price-basis.md` 的 F4 行未改 |
| U3 | 去哪儿低价库的真实覆盖范围（PKX / PVG / TFU 无数据） | 未打真实上游 | 冒烟比对 PEK/SHA/CTU 与 PKX/PVG/TFU | `docs/qunar-flight-feasibility.md` / `reference/channel-facts.yaml` 去哪儿段 | 待验 | 随 item 15 的一次冒烟顺带观察。**2026-12-06 实测（item 15）**：去哪儿低价库**链路通**，取到 1 条有价记录（`PEK_URC_2026-12-20`，金额不回填）；但本次**只覆盖 PEK→URC 一条航线**，**未覆盖** PKX / PVG / TFU ⇒ 本条**仍未销账**，状态仍为待验 |
| U4 | 去哪儿批量上限 25 的服务端真实行为（yaml 记「观察值 30、超限静默丢弃」） | 同上 | 用 >25 条 `flightCode` 冒烟，确认按 25 分批时上游不丢条 | `reference/channel-facts.yaml` 去哪儿段 | 待验 | 超出 item 15「一次请求」范围，**需另行授权** |
| U5 | 飞猪城市码与 IATA 的完整映射差异 | 离线只有夹具里的西安一例 | 对多个城市跑 `city_search` | `reference/channel-facts.yaml` 飞猪城市码事实段 + `internal/geo/parse.go` | 待验 | 官方例子：西安飞猪码 = SIA、IATA = XIY，两套码不同源。**2026-12-06 实测（item 15）**：飞猪城市解析未取得可用响应（`errorType=parse`；按纪律不回显响应正文，**无法区分失败发生在城市解析段还是查价段**）⇒ 映射差异本次未观察，`reference/channel-facts.yaml` 飞猪城市码事实段与 `internal/geo/parse.go` 均未改，仍未销账。**2026-12-06 实测（第二次）**：只观察到**一对**城市 —— 飞猪侧北京 = **BJS**、杭州 = **HGH**；IATA 侧北京 = **PEK / PKX**、杭州 = **HGH**；飞猪侧**未出现**「查不到城市信息」⇒ 飞猪用**城市聚合码**、与 IATA 机场码不同源这一点再次成立。但**完整映射差异仍未覆盖**（本批只观察本次用到的那一对，不做多城市映射实验，超出授权）⇒ **仍未销账**，`reference/channel-facts.yaml` 飞猪城市码事实段与 `internal/geo/parse.go` 均未改 |
| U6 | x5 风控 punish 链路的**真实**响应形态 | 夹具 `x5_punish.json` 是合成件；真实链路未打 | 真被风控时看 `ErrRiskControl`（对外 `ChallengeRequired`）是否正确触发 | `internal/channel/fliggy/` 的风控分支 + `docs/fliggy-x5-experiment.md` | 待验 | 冒烟若触发风控**即为有效观察**（授权里写了：遇风控即停并回报，不绕验证码） |
| U7 | 飞猪 `buildPrice` 的真实数值与「不含附加费」语义 | 同 U1 | V1 | `docs/fliggy-price-basis.md` 的 F3 行 |  已排除 | 与 U1 同一笔实测；F3 已注明「不影响对外总价」（PM 裁定 2026-12-06：`buildPrice` 不作对外总价）**2026-12-12 已销账（语义改判，不是含税判定）**：实测 `buildPrice` 是**按航司/舱位固定的起价**（同一航司的 11~17 条样本**逐条相等**）⇒ **它不是这条航班的价** ⇒ 「它的数值是多少」与「它是否含税」这两个问法对它都已失效 ⇒ 本条**不适用**（已排除）。连带：**PRD §3.3 对 `buildPrice` 的描述**由「航司舱位基准价（不含附加费）」改为「**按航司/舱位固定的舱位起价**」（PRD v1.16）；它**不参与对外价、不参与排序、不可用于任何同航班对照** |
| U8 | 飞猪真实响应里 `depTime` / `arrTime` 的格式稳定性（现按 `YYYY-MM-DD HH:MM:SS` 与 `HH:MM` 两种解析，异常一律 `nil`） | 未打真实上游 | 冒烟里看「经停」/「时长」是否稳定有值 | `internal/channel/fliggy/search.go` 的时间解析 | 已确证 | **只回填观察结论，不改解析行为**，除非实测证明要改且说明理由。**2026-12-06 实测（item 15）**：未取得可解析的飞猪响应 ⇒ 时刻格式本次未观察，解析行为未改，仍未销账。**2026-12-06 实测（第二次，item 15 再授权一次）**：**已确证** —— 2026-12-21 北京→杭州 **57 条**航班的 `depTime` / `arrTime` **全部有值**且**格式一致为 `YYYY-MM-DD HH:MM`**（`depTime` 57/57 匹配该形态、**0/57** 匹配 `HH:MM:SS`；`arrTime` 同）；`segments[0].durationMin` **57/57 有值** ⇒ 现有「两种 layout 都试」的解析**全部命中、无一条异常回退到 `nil`** ⇒ **解析行为不改**（只回填观察结论）。附带更正：`reference/channel-facts.yaml` 原记的 `format: YYYY-MM-DD HH:MM:SS` 与实测不符，已按实测改为 `YYYY-MM-DD HH:MM`。样本口径：单一航线、单一日期、57 条 |
| U9 | 飞猪 `errorMsg` 的完整文案枚举（现只认「查不到城市信息」「没有查询到满足您筛选条件的航班」，其余归上游参数错误） | 文案集合未穷举 | 真遇到别的文案时按 `ErrUpstreamParamError` 看是否需要细分 | `internal/channel/fliggy/search.go`（已知文案在 :191-192 附近） | 待验 | **没遇到就写「未穷举」，不编枚举**。**2026-12-06 实测（item 15）**：未取得可解析的飞猪响应 ⇒ 文案集合**仍未穷举**（已记入 `docs/fliggy-price-basis.md` 的「## 记录」段），`internal/channel/fliggy/search.go` 的已知文案枚举未改，仍未销账。**2026-12-06 实测（第二次）**：本次**未遇到任何 `errorMsg`**（飞猪解析成功、57 条航班正常返回）⇒ 文案集合**仍未穷举**（按约定「没遇到就写未穷举」，不编枚举）⇒ **仍未销账**，`internal/channel/fliggy/search.go` 的已知文案枚举未改 |
| U10 | 聚合层把两个渠道串起来后的端到端行为（`internal/mcpserver` 出参） | 不在本批范围 | 等聚合层接线后一起验 | `internal/mcpserver/` 出参 + L4 golden | 待验 | 第三批（`internal/mcpserver` 聚合层）收口后销账 |

## 关联

- 口径文档：`docs/fliggy-price-basis.md`（F1–F4 是**飞猪口径层**的未确证项，V1–V3 是验证方法；
  与本表的 U 编号是**两套并行编号**，U1 对应 F1/F2/F3、U2 对应 F4）。
- 台账：`docs/progress-log.md`（§6.8 记了第三批对外口径裁定；§七 记风险与阻塞）。
- 授权记录：item 15（owner 2026-12-06 授权一次真实上游冒烟）。
