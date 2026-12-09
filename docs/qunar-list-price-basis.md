# 去哪儿列表（qunar_list）含税口径实测结论文档

> **落点**：PRD §11 Q10 / §3.2 / §3.3（含脚注 ②）/ §3.4 / §7.1 / AC-2.9 / AC-2.13。
>
> **本文件是 `internal/price` 里去哪儿列表 `priceBasis` 常量的唯一回填判据。**
> `price.ExpectedQunarListPriceBasis()` 直接读本文件，按**第一个**形如「结论」+ 冒号 + 取值的行推导：
> 取值为「含税」「不含税」「未知」「无法确证」四种，前两种分别推出 `tax_included` / `tax_excluded`，
> 后两种推出 `tax_unknown`。机器可判定的正则见 `internal/price/basis.go` 的 `priceBasisConclusionRe`。
>
> **改本文件 = 改对外口径**：常量表（`internal/price/basis.go` 的 `bases`）必须与本文件同步改，
> 契约测试（`internal/price/basis_qunarlist_step3_test.go`）会比对「文档推导值 ↔ 常量表」，
> 两边不一致即失败。
>
> **本文件不存放任何真实上游响应载荷**：只记**键名 / 类型 / 条数 / 布尔 / 量级**，
> 真实载荷、真实金额不进任何文档或夹具（仓库纪律）。

## 结论

- 结论：不含税
- **对外 `priceBasis` 取值：`tax_excluded`**（渠道 `qunar_list`）。
- **判定依据**（2026-12-07 V2′ 实测，owner 授权；结构采样见 `docs/handoff-item23-r5-decode-report.md` §5.2 / §5.3，
  本轮 V2′ 实测结果见**本文件「记录」段的 2026-12-07 条目**与台账 `docs/progress-log.md` §6.29「三十二」）：
  **V2′（票面价 / 税费 两段对照）已做成**，命中判别式的「≈ 票面价」分支：
  1. **上游自己的口径声明**：去哪儿**下单页明细**（`touchInnerOta` 详情接口 + 页面 DOM）在该航班的
     **航班标题正下方、全部报价之上**给出声明「**以下价格不含机建燃油**」；
     同一接口的该键名是 **`fuelTax`**（值即这句声明，**不是金额**），
     同级的 `constructionFee` 键**存在但为空**（上游不提供机建费金额）。
  2. **同源两段数值**：该详情响应的每个 vendor 报价块里，**票面价段**（`barePrice`）与
     **报价段**（`price`）**逐条相等**（10/10 个报价块），**附加费段**
     （`fjj` / `fjjPrice`）**逐条为 0**（10/10）⇒ 报价里**没有**税费段。
  3. **与列表页对齐**（同一天、同一条航班）：列表页 `totalPrice` 与详情页**同一条航班**的
     **某一个 vendor 报价**的 `barePrice` / `price` **完全相等（差值 0）**
     ⇒ **列表价 ≈ 票面价** ⇒ 按 V2′ 判别式落在「**不含税**」分支。
  4. **列表侧无税费信息**：解码后的**列表**载荷全树按「机建 / 燃油 / 税」扫（**键 + 值**）
     **零命中** ⇒ 列表层既无税费拆分字段、也无税费措辞 ⇒ 「列表价就是票面价」这一判断
     **只能由详情页的同源两段 + 上游声明给出**，列表页自身给不出。
- **对照（V1′ 已取样并被证伪）**：F5（`bizVendorPrice.totalPrice`）实测**不是**票面价对照物 ——
  它与条目 `extparams.businessClassMinPrice` **逐条相等**，是**公务舱价块**；
  条目 `totalPrice` 与它的差值按航司分布在**舱位级差**的量级（不是附加费量级）
  ⇒ **本渠道不存在 V1 式同航班双字段对照物**（与下文「为什么本渠道没有 V1 那条路」一致）。
- **判定纪律的落地（口径裁定）**：本文件的纪律是「**V2′ 与 V1′（若 F5 取到样本）两条都成立才下判断**」。
  本轮 **F5 已取到样本且被证伪** ⇒ **V1′ 在本渠道结构性不存在**（不是「未做」）⇒
  该纪律退化为「**V2′ 成立即可下判断**」；这与本文件「**本渠道只剩一条可判路径：V2′**」的既有结构一致。
  另：V2′ 的判别结果与**上游自己的明示声明**（第 1 条）**相互独立地互证**，不是单边推断。
  ⇒ **本轮下判断为「不含税」**（owner 2026-12-07 授权 V2′；口径裁定依据见上）。
- **推论**（由唯一公式自动得出，适配器不参与判定）：
  `comparable = (kind == flight_detail && priceBasis == tax_included)`
  ⇒ 去哪儿列表当前 `kind = flight_detail`、`priceBasis = tax_excluded` ⇒ **`comparable = false`**，
  该渠道报价**仍不参与跨渠道 cheapest 结论**（**公式只认 `tax_included`，不许绕过**）。
- **对外固定文案（逐字，不得改写）**：「来自登录态渠道，票面价不含机建与燃油；与航线级聚合价口径不同，可能更低」
  —— 写在 `internal/price` 的常量表里，由 `price.Stamp` 盖到每一条该渠道报价上。
- **对外总价的来源**：**解码后** `data.flights[].totalPrice`（回退 `minPrice`）——
  ⚠️ 上游 `data` 是**去哪儿编码串**，须先按 `internal/qunarlist/decode.go` 的规则解码。
  两者取哪个都**不改变**本文件的含税口径判定（口径问的是「这个总价含不含税」，不是「取自哪个键」）。
- **对外总价与税的拆分**：上游**不给**机建/燃油金额 ⇒ 仍按既有约定
  `fare = total`、`tax = 0`、`priceBreakdownKnown = false`（与飞猪侧同一处理）。

## 与低价库的关系（别混成一件事）

去哪儿**低价库**（`qunar_lowprice`）是**航线级聚合价**（`kind = route_min`），
其含税口径**已核实**（`priceBasis = tax_included`，见 PRD §3.2 表），
但**按公式 `route_min` 恒不可比** ⇒ 它与本文件讲的「明细级列表价」**不是同一口径的两件事**：
一个是「某航线当日最低含税价」（无航班号），一个是「某条航班的票面价」。

⇒ **不能拿低价库的价格去反推列表价的含税口径**（粒度不同、口径未确证）。

> ⚠️ **新登记的口径张力（F6，开放项）**：本轮实测出**登录态列表的价不含机建与燃油**，
> 而**低价库的「含税」核实依据**是「广州→西安 329 与**真实列表页**一致」
> （`docs/qunar-flight-feasibility.md` §3，2026-12-05）——**那次比对指的是哪个列表页（桌面页 / m 站）没有写明**。
> 若那次指的是桌面页 ⇒ 两个去哪儿渠道口径确实不同（列表不含税、低价库含税）；
> 若指的是 m 站 ⇒ **低价库的「含税」判定需重验**。
> **本轮不改低价库的任何口径**（超出本轮授权与证据范围），此项**留给 owner 复核**。

## 为什么本渠道没有「V1 同航班双字段对照」这条路

飞猪国内能走 V1（`price` 与 `buildPrice` 同航班对照 ⇒ 差值落在燃油附加费量级 ⇒ 倾向含税），
是因为它**有第二个价格字段**（`buildPrice` = 不含附加费的航司舱位基准价）。

**去哪儿列表没有可对照的基准价字段** —— 条目级只有 `totalPrice` / `minPrice` 两个**等价**的单值键，
`binfo` 里无价格键 ⇒ **V1 在本渠道没有对照物**。

本轮把唯一可能的候选（**F5** = `bizVendorPrice.totalPrice`）**取样并证伪**了：
它与 `extparams.businessClassMinPrice` 逐条相等 ⇒ 是**公务舱价块**，差值是**舱位级差**而非附加费量级。

⇒ 本渠道**只有一条可判路径：V2′（票面价 / 税费 两段对照）**，本轮**已做成**（owner 授权）。

## 未确证清单

| 编号 | 未确证项 | 现状 | 验证方法 |
| --- | --- | --- | --- |
| F1 | `totalPrice` 是否含税 | **已确证：不含税**（V2′ 实测：列表价 == 同航班同 vendor 的票面价；上游明示「以下价格不含机建燃油」）⇒ `tax_excluded` | 已完成（V2′） |
| F2 | `minPrice` 是否含税 | **已确证：同一条口径**（实测 153/153 条 `totalPrice == minPrice` ⇒ 两者同进同出）⇒ `tax_excluded` | 已完成（V2′ 同批采样） |
| F3 | **登录态是否带账号级优惠**（登录价与匿名价是否一致） | **未确证**（PRD §7.1 风险条已登记：「登录态渠道的价格口径未验证」）⇒ **注意：V2′ 只测了税口径，F3 与税口径无关、本项仍未销账** | V3′（同一天同航班，登录态 vs 匿名态各取一次列表价） |
| F4 | `discountStr` / `extparams` / `listLabel` / `unifiedTip` 的语义 | **部分确证**：`extparams` 已取到键并集（36 键，含 `businessClassMinPrice` 等舱位/价格类键）；`discountStr` / `listLabel` / `unifiedTip` 仍只观察到键名与类型 | 后续采样 |
| F5 | `bizVendorPrice.totalPrice`（实测 74/153 条有该键）与条目 `totalPrice` 的关系 | **已确证：不是票面价** —— 它与 `extparams.businessClassMinPrice` 逐条相等 ⇒ **公务舱价块**；与条目 `totalPrice` 的差值是**舱位级差**量级，**不构成 V1 式证据** ⇒ 本渠道 V1 式对照物**不存在** | 已完成（V2′ 同批采样，证伪） |
| F6 | 去哪儿**低价库**的「含税」核实所比的「真实列表页」是哪个页（桌面页 / m 站） | **未确证**（本轮新登记）⇒ **2026-12-09 重验后更新**：**页面归属已定位 = m 站列表页**（`https://m.flight.qunar.com/ncs/page/flightlist`，见 `docs/qunar-flight-feasibility.md` §3 与 §7 的列表页 URL），但该次比对的隐含前提「m 站列表页展示的价格含税」**已被 2026-12-07 V2′ 推翻**；2026-12-09 一手重验**落在「无法确证」分支**（接口侧：响应全树只有 `flightCode` + `price` 两个键、税费措辞零命中 ⇒ **接口自身给不出税口径**；页面侧：低价库那个价**匿名读不到** —— 列表页渲染不出航班列表、低价机票面是另一套营销价且零税费措辞）⇒ **对外维持现值 `tax_included`**（owner 拍板：维持现状 + 登记缺口，**不降级为 `tax_unknown`**），**不销账** | 结论与依据见 `docs/qunar-lowprice-price-basis.md` 与 `docs/handoff-item23-f6-lowprice-tax-probe-report.md`；**解除前提三条**（登录态下读出页面展示形态 / 上游提供税费字段或声明 / 上游提供独立匿名展示入口）见 `docs/qunar-lowprice-price-basis.md` 的「未确证清单」 |

> **F3 不因 V2′ 而销账**：V2′ 回答的是「这个价含不含税」，F3 回答的是「登录态有没有账号级优惠」，
> 两者正交 ⇒ 即便税口径已确证，F3 仍是开放项（PRD §7.1 的风险条维持）。

## 验证方法（真实上游对照；需 owner 授权）

> 真实上游冒烟由 owner / 研发**手动**执行；本仓库的离线测试**只打本地假上游**，
> 仓库里**不存放任何真实 cookie / JSESSIONID / 签名材料 / 真实响应载荷**。

- **V2′ 票面 / 税费两段对照**（本渠道的主路径，**本轮已做成**）：
  取同一天、同一条航班，在**能给出「票面价 + 税费」两段展示**的数据源（航司官网 / 下单页明细）
  与去哪儿列表的 `totalPrice` 对照：
  - 若列表价 ≈ 票面价 + 税费 ⇒ **含税**；
  - 若列表价 ≈ 票面价 ⇒ **不含税**（此时对外 `priceBasis` 应为 `tax_excluded`，
    但**按公式 `comparable` 仍为 `false`** —— 公式只认 `tax_included`）。
  - **V2′ 与 V1′（若 F5 取到样本）两条都成立才下判断**（与飞猪同一条纪律）：
    **F5 已取样且被证伪 ⇒ V1′ 结构性不存在 ⇒ 纪律退化为「V2′ 成立即可下判断」**（裁定见「结论」段）。
  - **本轮实际走的是「下单页明细」这条路**（文档点名的两个数据源之一）：
    航司官网那条路**不可用** —— 去哪儿给的是**协议折扣价**（与官网舱位价不同源），
    官网的两段价无法与列表价对齐 ⇒ 只有同渠道同源的下单页明细能完成两段对照。
- **V3′ 登录态 vs 匿名价对照**（F3，仍未做）：
  同一天、同一条航班，用**登录态**与**匿名态**各取一次列表价 ⇒ 若两者不等 ⇒ 登录态带账号级优惠
  ⇒ 跨渠道比价的口径问题仍未闭合（需 PM 另裁）。
- **采样纪律**：只记**键名 / 类型 / 条数 / 布尔 / 量级**；**不记真实金额**；
  `qunar_list` 的上游尝试次数**已用满**（每渠道 ≤2 次尝试，见台账 §6.29 第二十一段）
  ⇒ **本轮任何真机复验都需 owner 重新授权配额**。

## 跨渠道比价规则

1. **当前**：去哪儿列表 `comparable = false` ⇒
   - 不参与跨渠道 cheapest 结论（`price.Cheapest` 只在可比集里选）；
   - **不得对外宣称与其他渠道的价格语义等价**；
   - 该渠道报价**只能**在渠道内部比价（同一渠道内按 `totalPrice` 升序）。
2. **对外文案**：固定用常量表里的那句「来自登录态渠道，票面价不含机建与燃油；与航线级聚合价口径不同，可能更低」，
   **不得自造措辞**（PRD §3.2 的四个固定值是逐字断言的）。
3. **口径已确证为不含税后的连带含义**：`priceBasis = tax_excluded`、`taxConfirmed = true`，
   但 **`comparable` 由公式自动保持 `false`**（公式只认 `tax_included`）
   ⇒ **该渠道仍不参与跨渠道 cheapest 结论**，且**不得对外宣称其价格与其他渠道语义等价**。

## 判定为不含税后的回填动作（一次性做完，缺一不可）

1. 本文件结论行改成「不含税」；✅ 已做
2. `internal/price/basis.go` 的 `bases` 里 `qunar_list`：
   `priceBasis = tax_excluded`、`taxConfirmed = true`、`note` 换成已确证口径的文案；✅ 已做
3. **PRD §3.2 表 `qunar_list` 行 + §3.3 表 `qunar_list` 行 + §3.3 脚注 ② 同步**
   （`priceBasis` 取值 + 「是否含税」列 + 脚注）；✅ 已做
4. **逐字文案联动**（`note` 是逐字断言，改它要改六处）：
   `internal/price/basis.go` 的常量表 → PRD §3.2 → 规格 §3.3 的 `note` 列 →
   `skills/flight-price-planner/SKILL.md` §3.3 的 `note` 列 → `reference/channel-facts.yaml`
   → **yaml 镜像 `reference/channel-facts.md`**（镜像里同一句出现 **2 次**：固定文案表 与 §7.1 固定注记段）；
   ⚠️ **规格 §3.3 与 `SKILL.md` §3.3 落在 L4 golden 基准五节内** ⇒ 改完要按规格 §6.3 规则 4 复跑；
   ✅ 已做（L4 golden **需换基准复跑**：基准 = 规格 **v1.12** 的 §3.1 / §3.3 / §6 / §7.1 / §8 五节；
   复跑要求见台账 `docs/progress-log.md` §6.29「三十二」第 7 条 与符号清单 `docs/step1-symbol-inventory.md` §6.2 变更记录）
5. **同步 `reference/channel-facts.yaml`** 的 `tax_included_verified` 与 `meta.comparable_formula` 相关事实；
   ✅ 已做（`priceBasis: tax_excluded` + `verified: true`；`comparable` 仍 `false`）
6. 跑 `go test -count=1 ./internal/price/... ./internal/channel/...`：
   契约测试会比对「文档推导值 ↔ 常量表 ↔ comparable 公式推导值」，不一致即失败。✅ 已做

## 记录

- 2026-12-07：**V2′ 已授权并已做完 —— 结论由「未知」改为「不含税」**（owner 授权 V2′ 上游配额）。
  - **上游尝试次数**：列表查询 **2 次**（第 1 次采列表载荷；第 2 次为打开下单页），
    **详情查询 1 次**（`touchInnerOta`）；为省配额，打开下单页时用
    `context.route(...).fulfill()` **本地回填**已采到的列表响应（**不真出网**）。
  - **结构基线**：列表载荷解码后 **153 条**航班；条目级仍**只有** `totalPrice` / `minPrice`
    两个价格键，**153/153 两者相等**。
  - **列表层税费扫描**：全树按「机建 / 燃油 / 税」扫（**键 + 值**）**零命中**
    ⇒ 列表页**自己给不出**税费口径（此前只扫过「税」一个字、漏了「机建 / 燃油」，本轮补扫）。
  - **详情层（本轮新增结构）**：详情响应解码后顶层 3 键；`routes[0].fInfos[0].goInfos[0]`
    含 `fuelTax`（= 「以下价格不含机建燃油」，**文案不是金额**）与 `constructionFee`（**存在但为空**）；
    `routes[0].vendors[]` 共 **10 个** vendor 报价块，每块 `extInfo`（JSON 串）里的 `otaInfos[]`
    给出 **91 键**的价格族字段（含 `price` / `barePrice` / `basePrice` / `printPrice` /
    `originShowPrice` / `minSellPrice` / `maxSellPrice` / `fjj` / `fjjPrice` / `useFjj` / `taxAddPrice` 等）。
    - **`price == barePrice` 10/10**（票面价 == 挂牌价）、**`fjj == fjjPrice == 0` 10/10**（报价里无附加费段）。
    - **列表价 ↔ 详情报价**：列表 `totalPrice` 与详情**同航班**某一个 vendor 的 `price` / `barePrice`
      **完全相等（差值 0）**；该 vendor 的 `tag`（URL-encoded JSON）里另见
      `basePrice` / `brokerage`（**挂牌价 = 航司底价 + 佣金**）、`printPrice` / `showPrice` / `billingprice`
      （与挂牌价同值）、`rtGoodsInfo`（**加购项**，非税费）。
    - **`taxAddPrice` 只在 2/10 个 vendor 上出现**，且落在 `rtGoodsInfo` 的**加购项**串里
      （`TAX_ADD_*`），**不在**报价价内 ⇒ 不构成「税费段」。
  - **F5 证伪**：`bizVendorPrice.totalPrice` 与条目 `extparams.businessClassMinPrice` **逐条相等**
    ⇒ 公务舱价块；与条目 `totalPrice` 的差值是**舱位级差**量级 ⇒ **V1 式证据不成立**。
  - **口径裁定**：V1′ 结构性不存在 ⇒ 「两条都成立」退化为「V2′ 成立即可下判断」；
    且 V2′ 结论与上游明示声明互证 ⇒ **本轮下判断为「不含税」**。
  - **回填**：本文件结论行、`internal/price/basis.go` 常量表、PRD §3.2/§3.3/脚注②/§3.4/AC-2.11、
    规格 §3.3、`SKILL.md` §3.3、`reference/channel-facts.yaml`（+ 镜像）、符号清单、
    以及本仓全部逐字断言该文案的契约测试，**一次性同步改完**；
    `comparable` **仍为 `false`**（公式只认 `tax_included`）。
  - **未销账**：**F3**（登录态账号级优惠）仍开放；**F6**（低价库「含税」核实比对的是哪个列表页）新登记为开放项。
- 2026-12-07：**建立本文件**（与 PRD v1.13 澄清 ② 的实测结论同一批落地）。
  当时**只做了结构采样**（键名 / 类型 / 条数），**未做任何含税判定所需的对照** ⇒ 结论取「未知」。
  触发原因：本仓库存了飞猪同款的**回填判据机制**（`docs/fliggy-price-basis.md` +
  `internal/price` 的 `ExpectedFliggyDomesticPriceBasis()` + 一条契约测试），
  而**去哪儿列表这一侧当时完全没有落点** —— 即使日后含税被确证，也没有一处可以「写进去」，
  且 `bases` 是静态表、不会因文档变化而变 ⇒ **必须先把落点建好**。
  **本次建落点不改任何对外口径**：`priceBasis` 仍 `tax_unknown`、`comparable` 仍 `false`、
  `note` 一字未动、对外字段集零变化。
- 2026-12-07：**V2′ 未授权** —— `qunar_list` 的上游尝试次数已用满（每渠道 ≤2 次尝试），
  V2′ 还需要人工查航司官网/下单页明细 ⇒ **本轮不推进含税判定**，只把判据、验证方法、
  未确证清单与回填动作写齐，等授权。
