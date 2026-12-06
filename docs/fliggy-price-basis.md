# 飞猪国内（fliggy_domestic）含税口径实测结论文档

> **落点**：PRD §11 Q10 / §3.2 / §3.3 / AC-2.9 / AC-2.13。
>
> **本文件是 `internal/price` 里飞猪国内 `priceBasis` 常量的唯一回填判据。**
> `price.ExpectedFliggyDomesticPriceBasis()` 直接读本文件，按**第一个**形如「结论」+ 冒号 + 取值的行推导：
> 取值为「含税」「不含税」「未知」「无法确证」四种，前两种分别推出 `tax_included` / `tax_excluded`，
> 后两种推出 `tax_unknown`。机器可判定的正则见 `internal/price/basis.go` 的 `priceBasisConclusionRe`。
>
> **改本文件 = 改对外口径**：常量表（`internal/price/basis.go` 的 `bases`）必须与本文件同步改，
> 契约测试（`internal/price/basis_fliggy_step3_test.go` + `internal/price/basis_step1_test.go`）
> 会比对「文档推导值 ↔ 常量表」，两边不一致即失败。

## 结论

- 结论：未知（未实测确证）
- **对外 `priceBasis` 取值：`tax_unknown`**（渠道 `fliggy_domestic`）。
- **判定依据**：截至 2026-12-05，飞猪国内上游响应里**没有独立的税费字段**，
  数据本身无法判定该价是否含税；PRD §3.3 脚注 ① 同样记「飞猪国内含税口径至今没有实测结论」；
  `reference/channel-facts.yaml` 的 `fliggy_domestic.tax_included_verified` 也是 `false`。
  三处口径一致：**未确证**。
- **判定依据（2026-12-06 第二次真实上游实测补记）**：**V1 已做**（同航班 `price` 与 `buildPrice` 对照）
  —— 2026-12-21 北京→杭州 **57 条**航班**全部** `price > buildPrice`（0 条相等、0 条 `price < buildPrice`），
  单条差值区间 **190~1980 元**，落在国内航线燃油附加费量级（800 / 1500 元）内 ⇒ **V1 倾向「含税」**。
  但 **V2（航司官网 / 下单页明细的「票面价 + 税费」两段对照）本轮未授权**
  （owner item 15 只再授权一次上游冒烟，未授权 V2），
  而本文件的判据是「**V1 与 V2 两条都成立才下判断**」⇒ **本轮不下终局判断**：
  结论行取值逐字不改（仍为「未知（未实测确证）」）、对外 `priceBasis` 维持 `tax_unknown`、
  `comparable` 维持 `false`、固定文案不变、`internal/price/basis.go` 常量表**一行不改**
  （契约测试 `go test ./internal/price/...` 仍绿）。
  上游响应里**仍然没有独立的税费字段**（`tax_included_verified` 仍是 `false`）这一条不变；
  变的只是：现在多了 `buildPrice` 这个可比字段，**V1 这一步可做了**。
- **推论**（由唯一公式自动得出，适配器不参与判定）：
  `comparable = (kind == flight_detail && priceBasis == tax_included)`
  ⇒ 飞猪国内当前 `kind = flight_detail`、`priceBasis = tax_unknown` ⇒ **`comparable = false`**，
  飞猪的报价**不参与跨渠道 cheapest 结论**。
- **对外固定文案（逐字，不得改写）**：「飞猪价格含税口径待实测确证，跨渠道报价不得宣称语义等价」
  —— 写在 `internal/price` 的常量表里，由 `price.Stamp` 盖到每一条飞猪报价上。
- **对外总价的来源**：只有 `cabin.price` / `cabin.ticketPrice` **两级**
  （PRD §3.3 + AC-2.3；PM 裁定 2026-12-06）。**`buildPrice` 不作对外总价**，
  只作独立字段透出，不参与排序、不可用于跨渠道比价（详见下一节）。

## 三个价格字段的关系

飞猪国内 `searchow` 的 `data.flight[].cabin` 里可能出现三个价格字段：

| 字段 | 含义 | 是否含税 | 是否用作对外总价 |
| --- | --- | --- | --- |
| `price` | 本次查询上下文里上游展示给用户的价格（最接近「到手价」） | **未确证** | 是（首选） |
| `ticketPrice` | 票面价 / 成交价字段（部分航班只给这个） | **未确证** | 是（`price` 缺失时的次选） |
| `buildPrice` | 航司舱位基准价（**不含附加费**，PRD §3.3） | **未确证**；且它**不含附加费**，语义上不是「到手价」 | **否**（PM 裁定 2026-12-06）；只作独立字段透出、**不参与排序**、**不可用于跨渠道比价** |

- **回退顺序（对外口径）**：`price` → `ticketPrice`，**两级**
  （PRD §3.3「`cabin.price`（回退 `cabin.ticketPrice`）」+ AC-2.3「`totalPrice` 等于原始
  `cabin.price`」；PM 裁定 2026-12-06）。两个字段都拿不到 ⇒ **该条目无对外价**
  （PRD §3.2 的 `totalPrice` 行：无价时该条目不出现，不留 `null` 占位）。
  两个字段都可能是数字，也可能是数字字符串；解析失败一律按「这条没价」处理。
- **`buildPrice` 不作对外总价**（PM 裁定 2026-12-06）：它是航司舱位基准价、**不含附加费**，
  拿来当到手价会让用户看到的总价**低于真实到手价**。它只作为独立字段返回
  （`Flight.BuildPriceCents` / `Flight.HasBuildPrice`），**不参与排序**（AC-2.3），
  **不可用于跨渠道比价**。
  注：`reference/channel-facts.yaml` 的 `price_fallback_order` 写的是三级，那是**上游事实**
  （哪些字段可能出现），不是对外口径；对外口径以 PRD 为准。
- **票面 / 税的拆分拿不到** ⇒ 对外报价按 `fare = total`、`tax = 0`、
  `priceBreakdownKnown = false` 处理（`internal/price` 的既有约定）。

## 跨渠道比价规则

1. **当前**：飞猪国内 `comparable = false` ⇒
   - 不参与跨渠道 cheapest 结论（`price.Cheapest` 只在可比集里选）；
   - **不得对外宣称与其他渠道的价格语义等价**（不同渠道的税口径可能不同）；
   - 飞猪国内报价**只能**在飞猪国内内部比价（同一渠道内按 `totalPrice` 升序）。
   - **`buildPrice` 不可用于任何比价**：它是不含附加费的航司舱位基准价，与到手价不是同一口径
     （PM 裁定 2026-12-06）。
2. **对外文案**：固定用常量表里的那句「飞猪价格含税口径待实测确证，跨渠道报价不得宣称语义等价」，
   **不得自造措辞**（PRD §3.2 的四个固定值是逐字断言的）。
3. **若日后实测确证为含税**：改本文件的结论行为「含税」，同时把 `internal/price` 常量表里
   `fliggy_domestic` 的 `priceBasis` 改成 `tax_included`、`taxConfirmed` 改成 `true`、
   `note` 换成已确证口径的文案。**`comparable` 会由公式自动变成 `true`**，
   不需要（也不允许）在适配器里另写一份判定。

## 未确证清单

| 编号 | 未确证项 | 现状 | 验证方法（真实上游冒烟，见下节） |
| --- | --- | --- | --- |
| F1 | `cabin.price` 是否含税 | 未确证（**V1 已做、倾向含税**；**V2 未授权** ⇒ 维持未确证） | V1 + V2 |
| F2 | `cabin.ticketPrice` 是否含税 | 未确证（**本轮未取到独立的 `ticketPrice` 样本** —— 对外出参只给「对外总价」，不区分命中的是 `price` 还是 `ticketPrice`；V2 亦未授权） | V1 + V2 |
| F3 | `cabin.buildPrice` 是否含税 | 未确证（**但它已不参与对外价**，PM 裁定 2026-12-06 ⇒ 这条未确证不影响对外总价）；**V1 已做**：同航班 `price` 与 `buildPrice` 差值恒 > 0，与「不含附加费的舱位基准价」一致，但它自身是否含税仍需 V2 | V1（按 PRD §3.3，它是**不含附加费**的舱位基准价） |
| F4 | `cabin.discount` 的读法（PRD §3.3 说「折扣百分比（12 = 12% 折）」，yaml 说「形如 8.5」） | 未确证（**形态已观察到**：57/57 条取到样本、**全部为整数**、取值 **15~68**、**无一条落在 (0,10]**；**语义仍未确证** —— 未做 V3 成交折扣对照 ⇒ 维持「只保留原文」） | V3：抓同一条航班的 `discount` 与实际成交折扣对照；判不出来就只保留原文（当前实现如此） |

**截至 2026-12-06，没有任何一次实测**能把上述三个价格字段与「票面价 / 税费」对应起来
（V1 只比出了 `price` 与 `buildPrice` 的**差值**，**对不上「票面价 / 税费」这两个概念**；
能把两者对上的是 V2，本轮未授权）⇒ 全部记为未确证。

## 验证方法（真实上游冒烟）

> 真实上游冒烟由 owner / 研发**手动**执行；本仓库的离线测试**只打本地假上游**，
> 仓库里**不存放任何真实 cookie / JSESSIONID / 签名材料**。

- **V1 同航班双字段对照**：挑一条**带燃油附加费**的国内航线（国内航线燃油附加费 800 / 1500 元量级），
  取同一航司同一航班的 `price` 与 `buildPrice`：
  - 若 `price - buildPrice` 落在该航线附加费量级 ⇒ `price` 是含附加费的到手价 ⇒ 倾向**含税**；
  - 若两者相等或 `price < buildPrice` ⇒ 口径另有含义，继续核，**不得直接判含税**。
- **V2 票面 / 税费两段对照**：同一天、同航班，在能给出「票面价 + 税费」两段展示的数据源
  （航司官网 / 下单页明细）与飞猪 `price` 对照：
  - 若飞猪 `price` ≈ 票面价 + 税费 ⇒ **含税**（V1 与 V2 两条都成立才下结论）。
  - 若飞猪 `price` ≈ 票面价 ⇒ **不含税**（此时对外 `priceBasis` 应为 `tax_excluded`）。
- **V3 折扣读法**：抓同一条航班的 `discount` 原文与实际成交折扣对照，确认是「折后价系数」
  （8.5 折）还是「折扣百分比」（12 = 12% 折）。

**判定为含税后的回填动作（一次性做完，缺一不可）**：

1. 本文件结论行改成「含税」；
2. `internal/price/basis.go` 的 `bases` 里 `fliggy_domestic`：
   `priceBasis = tax_included`、`taxConfirmed = true`、`note` 换成已确证口径的文案；
3. 跑 `go test -count=1 ./internal/price/... ./internal/channel/...`：
   契约测试会比对「文档推导值 ↔ 常量表 ↔ comparable 公式推导值」，不一致即失败。

**判定为不含税后的回填动作**：同上，但 `priceBasis = tax_excluded`；
注意 `comparable` 公式要求 `priceBasis == tax_included`，所以**不含税时 `comparable` 仍为 false**
（公式不允许被绕过）。

## 记录

- 2026-12-06：**owner 授权的第二次真实上游实测已执行（item 15 再授权一次；飞猪、去哪儿各一次查价动作；
  日期钉死 `2026-12-21`，航线 北京→杭州）**。解析修复提交 `6a0b601`（`stop` 字段类型容错 +
  `buildPrice` 回到航班顶层）**已生效**。
  本文件的「## 结论」段结论行、`internal/price/basis.go` 的常量表、
  `reference/channel-facts.yaml` 的 `fliggy_domestic` 口径字段**一律不改**
  ⇒ 对外 `priceBasis` 维持 `tax_unknown`、`comparable` 维持 `false`、固定文案不变
  （契约测试 `go test -count=1 ./internal/price/...` 通过）。
  - **飞猪国内：整包 parse 不再失败**。解析出 **57 条**有价航班
    （本次 `limit=200` ⇒ 57 未被截断，即本次全部有价航班数）。
    这同时**排除了 H5 / HTML 壳路径** —— 响应是能解出结构化字段的 JSON，不是 HTML 壳
    （若仍是壳，响应非 JSON ⇒ 仍会 parse 失败）。
    **字段存在性（57 条逐条计）**：`buildPrice` **57/57 有**（在**航班顶层** ⇒ 修复的顶层取值生效）、
    `discount` **57/57 有**、`depTime` / `arrTime` **57/57 有**、`flightNo` / `cabin` **57/57 有**；
    `stops` 全为 0（本次全部直飞）；`segments[0].durationMin` **57/57 有值**（时刻解析全部命中，无异常回退）。
    - **时刻格式实测为 `YYYY-MM-DD HH:MM`**（`depTime` 57/57 匹配该形态、**0/57** 匹配 `HH:MM:SS`；
      `arrTime` 同）—— 与 `reference/channel-facts.yaml` 原记的 `YYYY-MM-DD HH:MM:SS` **不符**，
      该 yaml 已按实测更正；适配器两种 layout 都试 ⇒ **解析行为无需改动**。
    - **`price` 与 `ticketPrice` 的各自存在性本次未单独观察**：对外 DTO 只给「对外总价」
      （= 上游 `cabin.price`，缺失时回退 `cabin.ticketPrice`），二者不区分
      ⇒ 本轮**未取到独立的 `ticketPrice` 样本**（F2 维持未确证）。
    - **V1（已做）**：同一航司同一航班取 `price` 与 `buildPrice` 对照。取一条样本
      （经济舱、直飞、`2026-12-21` 北京→杭州）：`price=390`、`buildPrice=200` ⇒ **差值 190 元**；
      全量 **57/57 条 `price > buildPrice`**
      （0 条相等、0 条 `price < buildPrice`），单条差值区间 **190~1980 元**（37 个不同取值）。
      差值落在国内航线燃油附加费量级（800 / 1500 元）内 ⇒ **V1 倾向「含税」**。
    - **V2 未做**：owner 本次只授权再跑一次真实上游冒烟，**未授权 V2**
      （航司官网 / 下单页明细的「票面价 + 税费」两段对照）⇒ 按本文件
      「V1 与 V2 两条都成立才下判断」的判据，**不能下「含税」或「不含税」的判断**
      ⇒ 结论行取值不变、对外 `priceBasis` 不变。
  - **去哪儿低价库**：一次查价动作**链路通**，取到 1 条有价记录
    （`PEK`→`HGH`、`2026-12-21`；**金额不回填** —— 真实上游报价不落盘进仓库，沿用上轮写法）。
    对外出参 `totalPrice = price`、**`tax = 0` 且 `priceBreakdownKnown = false`**
    ⇒ **总价与税费仍未拆分**（与上轮一致）；低价库仍**无航班号、无时刻、无 `segments`**（`kind = route_min`）。
  - **U9（飞猪 `errorMsg` 的文案枚举）**：本次**未遇到任何 `errorMsg`**（解析成功）⇒ 文案集合**仍未穷举**
    （按约定「没遇到就写未穷举」，不编）。
  - **覆盖**：`channelsSucceeded = [fliggy_domestic, qunar_lowprice]`、`channelsFailed = []`、
    `channelsSkipped = []`；低价库本次实际查过的机场为 `dep = [PEK, PKX]`、`arr = [HGH]`
    （`PKX` 查过但**无价**，与既有结论「低价库不覆盖新机场」一致）。
  - **城市码（U5）**：本批只观察到**一对** —— 飞猪侧北京取 **BJS**（城市聚合码）、杭州取 **HGH**；
    IATA 侧北京是 **PEK / PKX**、杭州是 **HGH**；飞猪侧**未出现**「查不到城市信息」。
    ⇒ 飞猪用城市聚合码、与 IATA 机场码不同源这一点再次成立，
    但**完整映射差异仍未覆盖**（本批不做多城市映射实验，超出授权）⇒ U5 未销账。
- 2026-12-06：**owner 授权的首次真实上游实测已执行（item 15；飞猪、去哪儿各一次查价动作）**。
  本文件的「结论」段、`internal/price/basis.go` 的常量表、`reference/channel-facts.yaml`
  的 `fliggy_domestic` 事实**一律不改** ⇒ 对外 `priceBasis` 维持 `tax_unknown`、
  `comparable` 维持 `false`、固定文案不变（契约测试仍绿）。
  - **飞猪国内**：一次查价动作（内部上游请求：城市解析 2 次 + 查价 1 次）返回
    **`errorType=parse`**（内部 `ErrUpstreamChanged`：响应体为空 / 既不是 JSON 也不是 JSONP /
    结构与预期不符，三者之一）。按纪律**不回显响应正文**，故**未能区分是哪一种**，
    也未能确认失败发生在城市解析段还是查价段。
    ⇒ **没有取到 `price` / `ticketPrice` / `buildPrice` / `discount` 任何一个字段的样本**
    ⇒ **U1（F1 / F2 / F3）、U2（F4）、U5（飞猪城市码与 IATA 的映射差异）、
    U8（`depTime` / `arrTime` 格式稳定性）本次均无法回填**，四处落点
    （本文件的 F 行 / `reference/channel-facts.yaml` 城市码事实段 / `internal/geo/parse.go` /
    `internal/channel/fliggy/search.go` 的时间解析）**一行未动**。
  - **去哪儿低价库**：一次查价动作（内部上游请求：地点解析 2 次 + 取价 1 次）**链路通**，
    取到 1 条有价记录（`PEK_URC_2026-12-20`；**金额不回填** —— 真实上游报价不落盘进仓库）。
    低价库只给一个总价、**无税费拆分、无票面价对照** ⇒ 对 F1–F3 **不构成证据**。
  - **U9（飞猪 `errorMsg` 的文案枚举）**：本次未取得可解析的飞猪响应 ⇒ 文案集合**仍未穷举**
    （按约定「没遇到就写未穷举」，不编）。
  - **V2 仍未做**：V2 需要与**航司官网 / 下单页明细**的「票面价 + 税费」两段对照，
    超出 owner 本次授权范围（授权只含飞猪 / 去哪儿两个上游）⇒ 按本文件
    「V1 与 V2 两条都成立才下判断」的判据，**现在不能下「含税」或「不含税」的判断**。
  - **顺带的实现层事实（供第三批参考）**：飞猪直连 `searchow` 路径今天**取不到可用数据**，
    去哪儿直连**可用** ⇒ 首版上线时飞猪侧报价可能大面积缺失（这是实现层问题，不是口径问题）。
- 2026-12-06：PM 裁定**对外价格回退改回 PRD 两级**（`price` → `ticketPrice`）：
  `buildPrice` 不再作对外 `totalPrice`，只作独立字段透出、不参与排序、不可用于跨渠道比价；
  本文件的价格字段关系表、回退顺序、跨渠道比价规则同步改成两级。
  **含税口径本身不受影响**：结论仍是「未知（未实测确证）」，对外 `priceBasis` 仍是 `tax_unknown`。
- 2026-12-05：建立本文件。此时**未做任何真实上游实测**（按调度纪律，真实上游冒烟由 owner 手动触发），
  故结论为「未知（未实测确证）」，对外 `priceBasis = tax_unknown`。
- 离线可见的事实（仅来自 `reference/channel-facts.yaml` 与测试侧合成夹具，不构成实测）：
  上游可能给三个价格字段（`price` / `ticketPrice` / `buildPrice`，字段可能是数字也可能是字符串），
  `buildPrice` 是舱位基准价（PRD §3.3）；**对外口径只取前两级**（PM 裁定 2026-12-06）。
