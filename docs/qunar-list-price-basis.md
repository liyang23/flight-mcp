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

- 结论：未知（未实测确证）
- **对外 `priceBasis` 取值：`tax_unknown`**（渠道 `qunar_list`）。
- **判定依据**（2026-12-07 登录态实测，结构采样见 `docs/handoff-item23-r5-decode-report.md` §5.2 / §5.3）：
  解码后的条目上**只有 `totalPrice` 与 `minPrice` 两个价格键**（纯数字字符串，实测 151/151 条两者相等），
  **没有** `price` / `ticketPrice` / `buildPrice` / `lowestPrice` / `salePrice`，
  `binfo` 里**也没有任何价格键** ⇒ 上游该渠道**只给单值总价、无税费拆分字段**
  ⇒ **结构上判不出来** ⇒ `tax_unknown`（PRD §3.3 脚注 ② 与此同结论）。
- **推论**（由唯一公式自动得出，适配器不参与判定）：
  `comparable = (kind == flight_detail && priceBasis == tax_included)`
  ⇒ 去哪儿列表当前 `kind = flight_detail`、`priceBasis = tax_unknown` ⇒ **`comparable = false`**，
  该渠道报价**不参与跨渠道 cheapest 结论**。
- **对外固定文案（逐字，不得改写）**：「来自登录态渠道，口径待实测确证；与航线级聚合价口径不同，可能更低」
  —— 写在 `internal/price` 的常量表里，由 `price.Stamp` 盖到每一条该渠道报价上。
- **对外总价的来源**：**解码后** `data.flights[].totalPrice`（回退 `minPrice`）——
  ⚠️ 上游 `data` 是**去哪儿编码串**，须先按 `internal/qunarlist/decode.go` 的规则解码。
  两者取哪个都**不改变**本文件的含税口径判定（口径问的是「这个总价含不含税」，不是「取自哪个键」）。

## 与低价库的关系（别混成一件事）

去哪儿**低价库**（`qunar_lowprice`）是**航线级聚合价**（`kind = route_min`），
其含税口径**已核实**（`priceBasis = tax_included`，见 PRD §3.2 表），
但**按公式 `route_min` 恒不可比** ⇒ 它与本文件讲的「明细级列表价」**不是同一口径的两件事**：
一个是「某航线当日最低含税价」（无航班号），一个是「某条航班的到手价」。

⇒ **不能拿低价库的价格去反推列表价的含税口径**（粒度不同、口径未确证）。

## 为什么本渠道没有「V1 同航班双字段对照」这条路

飞猪国内能走 V1（`price` 与 `buildPrice` 同航班对照 ⇒ 差值落在燃油附加费量级 ⇒ 倾向含税），
是因为它**有第二个价格字段**（`buildPrice` = 不含附加费的航司舱位基准价）。

**去哪儿列表没有可对照的基准价字段** —— 条目级只有 `totalPrice` / `minPrice` 两个**等价**的单值键
（实测 151/151 相等），`binfo` 里无价格键 ⇒ **V1 在本渠道没有对照物**。

⇒ 本渠道**只剩一条可判路径：V2′（票面价 / 税费 两段对照）**，而它需要人工查航司官网或下单页明细
⇒ **需要 owner 授权**（见下节）。

## 未确证清单

| 编号 | 未确证项 | 现状 | 验证方法 |
| --- | --- | --- | --- |
| F1 | `totalPrice` 是否含税 | 未确证（**结构上判不出来**：上游只给单值、无税费拆分字段，也无基准价字段可对照） | V2′ |
| F2 | `minPrice` 是否含税 | 未确证（实测 151/151 与 `totalPrice` 相等 ⇒ **同一条口径**，与 F1 同进同出） | V2′ |
| F3 | **登录态是否带账号级优惠**（登录价与匿名价是否一致） | 未确证（PRD §7.1 风险条已登记：「登录态渠道的价格口径未验证」）⇒ **注意：即使 V2′ 判为含税，本项仍未销账** | V3′ |
| F4 | `discountStr` / `extparams` / `listLabel` / `unifiedTip` 的语义 | 未确证（**只观察到键名与类型，未取到样本**） | V2′ 同批采样 |
| F5 | `bizVendorPrice.totalPrice`（实测 74/151 条有该键）与条目 `totalPrice` 的关系 | 未确证（该键属**供应商价块**，**同名不等于同义** ⇒ 不得直接当票面价用） | V2′ 同批采样 |

> **F5 是本渠道唯一潜在的「V1 式对照物」**：若实测表明「条目 `totalPrice` − `bizVendorPrice.totalPrice`
> = 该航线的附加费量级」，那才构成 V1 式的证据。**在取到样本之前不得当结论用。**

## 验证方法（真实上游对照；需 owner 授权）

> 真实上游冒烟由 owner / 研发**手动**执行；本仓库的离线测试**只打本地假上游**，
> 仓库里**不存放任何真实 cookie / JSESSIONID / 签名材料 / 真实响应载荷**。

- **V2′ 票面 / 税费两段对照**（本渠道的主路径）：
  取同一天、同一条航班，在**能给出「票面价 + 税费」两段展示**的数据源（航司官网 / 下单页明细）
  与去哪儿列表的 `totalPrice` 对照：
  - 若列表价 ≈ 票面价 + 税费 ⇒ **含税**；
  - 若列表价 ≈ 票面价 ⇒ **不含税**（此时对外 `priceBasis` 应为 `tax_excluded`，
    但**按公式 `comparable` 仍为 `false`** —— 公式只认 `tax_included`）。
  - **V2′ 与 V1′（若 F5 取到样本）两条都成立才下判断**（与飞猪同一条纪律）。
- **V3′ 登录态 vs 匿名价对照**：
  同一天、同一条航班，用**登录态**与**匿名态**各取一次列表价 ⇒ 若两者不等 ⇒ 登录态带账号级优惠
  ⇒ 即便含税确证，**跨渠道比价的口径问题仍未闭合**（需 PM 另裁，见下）。
- **采样纪律**：只记**键名 / 类型 / 条数 / 布尔 / 量级**；**不记真实金额**；
  `qunar_list` 的上游尝试次数**已用满**（每渠道 ≤2 次尝试，见台账 §6.29 第二十一段）
  ⇒ **本轮任何真机复验都需 owner 重新授权配额**。

## 跨渠道比价规则

1. **当前**：去哪儿列表 `comparable = false` ⇒
   - 不参与跨渠道 cheapest 结论（`price.Cheapest` 只在可比集里选）；
   - **不得对外宣称与其他渠道的价格语义等价**；
   - 该渠道报价**只能**在渠道内部比价（同一渠道内按 `totalPrice` 升序）。
2. **对外文案**：固定用常量表里的那句「来自登录态渠道，口径待实测确证；与航线级聚合价口径不同，可能更低」，
   **不得自造措辞**（PRD §3.2 的四个固定值是逐字断言的）。
3. **若日后实测确证为含税**：改本文件的结论行为「含税」，同时把 `internal/price` 常量表里
   `qunar_list` 的 `priceBasis` 改成 `tax_included`、`taxConfirmed` 改成 `true`、
   `note` 换成已确证口径的文案。**`comparable` 会由公式自动变成 `true`**，
   不需要（也不允许）在适配器里另写一份判定。

## 判定为含税后的回填动作（一次性做完，缺一不可）

1. 本文件结论行改成「含税」；
2. `internal/price/basis.go` 的 `bases` 里 `qunar_list`：
   `priceBasis = tax_included`、`taxConfirmed = true`、`note` 换成已确证口径的文案；
3. **PRD §3.2 表 `qunar_list` 行 + §3.3 表 `qunar_list` 行 + §3.3 脚注 ② 同步**
   （`priceBasis` 取值 + 「是否含税」列 + 脚注）；
4. **逐字文案联动**（`note` 是逐字断言，改它要改五处）：
   `internal/price/basis.go` 的常量表 → PRD §3.2 → 规格 §3.3 的 `note` 列 →
   `skills/flight-price-planner/SKILL.md` §3.3 的 `note` 列 → `reference/channel-facts.yaml`；
   ⚠️ **规格 §3.3 与 `SKILL.md` §3.3 落在 L4 golden 基准五节内** ⇒ 改完要按规格 §6.3 规则 4 复跑；
5. **同步 `reference/channel-facts.yaml`** 的 `tax_included_verified` 与 `meta.comparable_formula` 相关事实；
6. 跑 `go test -count=1 ./internal/price/... ./internal/channel/...`：
   契约测试会比对「文档推导值 ↔ 常量表 ↔ comparable 公式推导值」，不一致即失败。

**判定为不含税后的回填动作**：同上，但 `priceBasis = tax_excluded`；
注意 `comparable` 公式要求 `priceBasis == tax_included`，所以**不含税时 `comparable` 仍为 `false`**
（公式不允许被绕过）。

## 记录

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
