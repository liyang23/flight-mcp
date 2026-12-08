# 第 6 轮真机验证报告（item 23 · qunar_list 侧）

- 报告人：Orca worker `orca_session_id:fbd4c6c3-6893-4a07-b612-97531cac7828`
- 派工：`task_a50366d2f522` / `ctx_b7f6ec425bf1`（item 22 端到端 + item 23 第 6 轮，合并在一个 owner 协调窗口内）
- 仓库：`/Users/liyang129/code/flight-mcp`，基线 HEAD `3f1f0c8`（`git status --porcelain` 收尾为空）
- 本报告**不入库**（落 `/tmp/fm-item23-round6-report.md`）；台账 / 规格 / `SKILL.md` / 用例集**一字未改**（PM 归口）

---

## 0. 一句话结论

第 6 轮三次真机尝试**全部 `code=0` 直读通过**：A 拿到无截断的精确条数 264 与**真实价格上限 ¥2150**（seg2 被 `--limit 200` 截在 ¥619）、B 拿到 **TFU（天府）覆盖** 76 条带价、C 与 seg2 同输入对照下**未触发账号级 QPS 限流**（三次请求全部满量返回）；但 **item 22 的「仓库内 `reauth_channel` 端到端真跑通」未达成**（owner 两轮 10 分钟窗口内始终未登成 + 工具侧 `waitLogin` 路径 ② 误判自毁，详见 §7 / §8）。

---

## 1. 配额与纪律自证

| 项 | 实测 |
|---|---|
| 上游 `qunar_list` 尝试 | **3 / 3（用尽）**，未重试、未补跑 |
| 每次尝试的 HTTP | 页面侧 1 条（Bella 签名）+ Go 侧 1 条（`POST /flight/api/touchInnerList`）⇒ 合计 **6 条** |
| 上游业务码**直读** | **3/3 = `code=0`**（`{"code":0,"ret":true,"path":"/flight/api/touchInnerList","host":"m.flight.qunar.com"}`）；**未出现** `bstatus.code` ⇒ 无 10004 风控码、无 code=8 鉴权码、无 -1/1999 签名错误码 |
| 真实响应体 | **未入库、未转夹具、未贴报告**；只落派生量（条数 / 价格 / 字段取值分布 / 逐字文案 / 业务码） |
| 凭证 | 只经 `FLIGHT_MCP_QUNAR_CREDENTIALS_PATH` **放路径**：`$HOME/.config/flight-mcp-round6/credentials.json`（文件 0600 / 目录 0700） |
| 凭证回显 | 指纹 `b8c337a0`、35 条、8 标志全在 `.qunar.com`、`expiresAt 2026-12-08T11:09:35Z`（= 本地 19:09，**未过期、未续期**），实际使用时刻 10:18–10:21Z |
| 默认凭证文件 | `~/.config/flight-mcp/credentials.json` **零改动**：sha256[:8] `96e724b0`、4880 B、mtime `Dec 7 19:09:35`（跑前跑后一致） |
| 仓库写入 | **0**；`git status --porcelain` 收尾为空；只读探针与凭证工具全部在 `/tmp/fm-r6` + `go build -overlay`（仓库磁盘文件一字未动） |
| 报告 | 本文件，不入库 |

`qunar_lowprice` 与 `fliggy_domestic` 按 PM 指示与每次尝试同跑（**零额外配额**）。

---

## 2. 三次尝试一览

| # | 航线 / 日期 | 上游码 | qunar_list 条数（全带价） | 价格区间 | 升序断言 | 三渠道结果 | 用掉的尝试 |
|---|---|---|---|---|---|---|---|
| A | 北京 ⇄ 上海 / 2026-12-28 | `code=0` | **264** | **¥327 – ¥2150**（去重 88 价） | 0 违规（全三键 0） | **三渠道齐**（list + lowprice + fliggy） | 1 |
| B | 成都 ⇄ 北京 / 2026-12-28 | `code=0` | **250** | **¥348 – ¥2690**（去重 121 价） | 0 违规（全三键 0） | **三渠道齐**（list + lowprice + fliggy） | 1 |
| C | PKX ⇄ PVG / 2026-12-28 | `code=0` | **264** | **¥327 – ¥2150**（去重 89 价） | 0 违规（全三键 0） | 低价库 0 条 / **飞猪缺席**（IATA ⇒ ErrNotFound） | 1 |

- `limit`：三次均 `--limit 1000` ⇒ **不再截断**（适配器 1:1 映射、无内部上限）。
- **升序断言是程序化逐对比较**（非目测）：对信封内**全部**报价序列（377 / 324 / 264 条）先比 `totalPrice` 非降，再比全三键（`totalPrice` → `totalDurationMin`（null 排最后）→ `channel`）非降 ⇒ 三次均为 **0 违规**。

---

## 3. 逐次派生观察

### 3.1 A · 北京 ⇄ 上海（老机场对照组）

- 信封：`ok=true`、`dataEmpty=false`、`quotes_total=377`（qunar_list 264 + fliggy 112 + lowprice 1）、`priceRange` 290 – 2150。
- `qunar_list`：**264 条全部带价**，¥327 – **¥2150**，去重 88 价；`stops ∈ {0:238, 1:26}`；`flightNo_empty=0`、`durationNull=0`、`buildPrice` 出现 **0** 条。
- **老机场子集**（本轮对照组的落点）：`首都→虹桥` **119 条带价 ¥450 – ¥2150**；`首都→浦东` 36 条 ¥460 – ¥927；`北京大兴→虹桥` 50 条 ¥390 – ¥1180；`北京大兴→浦东` 59 条 ¥327 – ¥2150。
  ⇒ **价格上限 ¥2150 出自老机场组合（首都⇄虹桥）**，不是新机场独有。
- `qunar_lowprice`：1 条航线级聚合价 **¥329**，航线 `PEK→SHA`（= 首都⇄虹桥，老机场对）。
- `fliggy_domestic`：**112 条全部带价** ¥290 – ¥2150（去重 51），`buildPrice` 出现 **112** 条，`stops ∈ {0:112}`。
- `cheapest=null`（结构如此：全部报价 `comparable=false`，跨渠道不可比 ⇒ 不产出 cheapest）、`cheapestAny` = **fliggy_domestic ¥290 CZ8889 PKX→PVG**（`tax_unknown`）。
- `channelsQueried = channelsSucceeded = ["qunar_lowprice","qunar_list","fliggy_domestic"]`、`channelsSkipped=[]`、`channelsFailed=[]`、`partial=true`、`coverage.note` 逐字 = 「去哪儿低价库不覆盖大兴/浦东/天府，该渠道价格可能偏高」。
- `data.notes[]` = `["价格为查询时刻报价，不保证可出票", "去哪儿低价库不覆盖大兴/浦东/天府，该渠道价格可能偏高"]`。
- `route.depCode`：qunar_list 回填**入参**「北京」（264 条）、fliggy 城市码「BJS」（112 条）、lowprice 空串；`route.depAirport`：qunar_list 用中文机场名（首都/北京大兴）、fliggy 用 IATA（PEK/PKX）。

### 3.2 B · 成都 ⇄ 北京（TFU 覆盖）

- 信封：`ok=true`、`quotes_total=324`（250 + 73 + 1）、`priceRange` 348 – 2690。
- `qunar_list`：250 条全部带价 ¥348 – ¥2690（去重 121 价），`stops ∈ {0:224, 1:26}`。
- **TFU（天府）覆盖 —— V-1 的第三个机场，带价条数与价格区间**：
  - qunar_list 的天府子集：**76 条带价 ¥348 – ¥1016**（`天府→北京大兴` 39 条 ¥348 – 990；`天府→首都` 37 条 ¥350 – 1016）；
  - fliggy 的 TFU 子集：**16 条带价 ¥350 – ¥870**（`TFU→PKX` 11、`TFU→PEK` 4、`TFU→KWE` 1）。
- 老机场子集：`双流→首都` 116 条 ¥395 – **¥2690**、`双流→北京大兴` 58 条 ¥375 – ¥857；fliggy `CTU→PEK` 29 条 ¥350 – 824、`CTU→PKX` 29 条 ¥388 – 870。
- `qunar_lowprice`：1 条 **¥350**，航线 `CTU→PEK`（= 双流⇄首都，老机场对）。
- `cheapest=null`；`cheapestAny` = **qunar_list ¥348 MU6654 天府→北京大兴**（`tax_excluded`）—— 本轮最便宜的是天府出发，不是老机场。
- 覆盖集合：`channelsQueried = channelsSucceeded = [lowprice, list, fliggy]`、`channelsSkipped=[]`、`channelsFailed=[]`、`partial=true`；`depAirportsQueried=["CTU","TFU","天府","双流"]`、`arrAirportsQueried=["PEK","PKX","北京大兴","首都"]`；`coverage.note` 逐字同上。
- **顺带发现（口径相关）**：中转航班的 `arrAirport` 是**首段**到达机场，不是终点城市 —— 出现 `TFU→KWE` 1 条（成都→贵阳→北京）；因此「机场子集」统计里混有中转条目，不能当纯直飞分组用。

### 3.3 C · PKX ⇄ PVG（seg2 控制组，同输入同日期）

- 信封：`ok=true`、`quotes_total=264`、`priceRange` 327 – 2150。
- `qunar_list`：**264 条全部带价 ¥327 – ¥2150**（去重 89 价），`stops ∈ {0:238, 1:26}`；`flightNo_empty=0`、`durationNull=0`、`buildPrice` 0 条。
- **与 seg2 的程序化对照**（seg2 = `--limit 200`）：

| 维度 | seg2（limit 200） | 本轮 C（limit 1000） |
|---|---|---|
| 上游/对外条数 | 上游解码 263（直飞 238 + 中转 25），对外只拿到 **200/263** | 对外 **264**（直飞 238 + 中转 26）⇒ **无截断** |
| 价格区间 | ¥339 – ¥619（**被截断后的上限，不是真上限**） | ¥327 – **¥2150** |
| 去重价位 | 54（正文自述；实际列出 53 个，见 §9.7） | 89（全量）／55（截到前 200 时） |
| 最便宜 | ¥339 MF8561 | ¥327 HO1254（北京大兴→浦东） |
| 直飞航班 | 238 | 238（**与本轮 A 完全同集合、同价**） |

  - seg2 的 17 个价位（345/394/395/409/421/432/485/512/540/565/568/582/591/598/609/611/615/619）在本轮前 200 里**已不存在**，本轮新增 20 个更低/更新的价位（327/329/348/358/415/457/460/469/498/517/519/528/529/535/548/552/559/584/592/595）⇒ **报价在上游是活的**。
  - 截断之外的部分：**59 条报价 > ¥619**，最高 ¥2150 ⇒ **¥2150 是 ¥619 的 3.47 倍**；seg2 的「价格上限 ¥619」纯属 `--limit 200` 的假象。
  - 直飞侧完全稳定：**A（城市级入参）与 C（机场码入参）的 238 条直飞，航班号集合完全相同、价格逐条完全一致**；两者去重价位 88 vs 89 的差异**只来自中转组合**（26 条里只有 19 条航班号组合重合，第二段航班不同）⇒ 不是价格漂移。
- `fliggy_domestic` **缺席**：`notes[]` 逐字「渠道 fliggy_domestic 解析不到城市，本次未参与」（IATA 入参 ⇒ `ErrNotFound`）⇒ `channelsQueried = channelsSucceeded = ["qunar_lowprice","qunar_list"]`，`channelsSkipped=[]`、`channelsFailed=[]`、`partial=true`。
- `qunar_lowprice`：**查询并成功，但 0 条报价**（低价库不覆盖大兴/浦东）⇒ C **缺**「lowprice vs list 同航线最低价」对照。
- `cheapest=null`；`cheapestAny` = **qunar_list ¥327 HO1254 北京大兴→浦东**（`tax_excluded`）。
- `coverage.note` 逐字 = 「去哪儿低价库不覆盖大兴/浦东/天府，该渠道价格可能偏高」；`data.notes[]` 三条（固定说明 + 低价库说明 + 飞猪未参与）。

---

## 4. 三个结论段落

**(1) A 航线：精确条数 + 真实价格上限。** 北京⇄上海用中文城市名入参、`--limit 1000`，`qunar_list` 返回 **264 条全部带价**（适配器 1:1 映射、无内部上限、无价条目按 PRD §3.2 不出现 ⇒ 上游原始条数 ≥ 264），**不再有 seg2 那种「只拿到 200/263」的截断**；价格区间 **¥327 – ¥2150**，去重 88 价。老机场对照组落点 `首都⇄虹桥` 119 条带价 ¥450 – ¥2150 —— **¥2150 这个真实上限正出自老机场**，同时覆盖到大兴/浦东侧（`北京大兴→浦东` 59 条含 ¥327 与 ¥2150）。三渠道齐（去哪儿列表 264 + 飞猪 112 + 低价库 1），全序列升序断言 0 违规。

**(2) B 航线：TFU 覆盖达成。** 成都⇄北京下，**天府在去哪儿列表侧 76 条带价 ¥348 – ¥1016**（天府→北京大兴 39 条 ¥348–990；天府→首都 37 条 ¥350–1016），飞猪侧 **TFU 16 条带价 ¥350 – ¥870** ⇒ V-1 的第三个机场（Tianfu）**带价覆盖确认成立**，且本轮最便宜报价（¥348 MU6654 天府→北京大兴）就是天府出发。三渠道齐，上游 `code=0`。附带发现：中转航班的 `arrAirport` 记的是**首段**到达机场（B 里出现 `TFU→KWE` 1 条），机场子集统计不能当直飞分组用。

**(3) C 航线：账号级 QPS 未触发（边界已写清）。** 三次 `qunar_list` 上游请求落在 **10:18:45.76Z / 10:20:24.18Z / 10:20:51.33Z**（间隔 **98.4 s / 27.2 s**，跨度 2 分 5.6 s，同账号同凭证），**3/3 直读 `code=0`**、无风控码、无鉴权码、无签名错码，三次都拿到满量数据（264 / 250 / 264 条），全程无一次被限流或降级 ⇒ **在「同账号 2 分 6 秒内 3 次连续请求」这个窗口内，账号级 QPS 限流未触发**。同时 C 与 seg2 同输入同日期，直接对照出：seg2 的价格上限 ¥619 是 `--limit 200` 的截断假象，**真实上限 ¥2150**，且 59 条报价在 ¥619 之上。边界：本次只验证到 3 次 / 2 分 6 秒，**不能排除**更大窗口或更高频的限流。

---

## 5. 合并后对外口径实测（PRD v1.15 / 规格 v1.12）

| 渠道 | `priceBasis` | `comparable` | `kind` | `detailLevel` | `priceBreakdownKnown` | `tax` | `note`（逐字） |
|---|---|---|---|---|---|---|---|
| `qunar_list` | **`tax_excluded`** | `false` | `flight_detail` | `list` | `false` | `0.0` | 来自登录态渠道，票面价不含机建与燃油；与航线级聚合价口径不同，可能更低 |
| `qunar_lowprice` | **`tax_included`** | `false` | `route_min` | `lowest` | `false` | `0.0` | 去哪儿为航线级聚合参考价，新机场可能偏高 |
| `fliggy_domestic` | `tax_unknown` | `false` | `flight_detail` | `list` | `false` | `0.0` | 飞猪价格含税口径待实测确证，跨渠道报价不得宣称语义等价 |

- 合并后的 `qunar_list` 对外口径 **确实是 `tax_excluded`**（三次尝试 264/250/264 条全部一致），`comparable` 仍全为 `false`。
- `priceBreakdownKnown` 全渠道 `false`、`tax` 全为 `0.0` ⇒ **没有任何渠道给出可拆分的含税/不含税明细**；跨渠道价格不可比的口径不变。
- `cheapest` 三次均为 `null`（结构如此：`comparable=false` ⇒ 不产出跨渠道 cheapest），`cheapestAny` 分别为 fliggy ¥290（A）、qunar_list ¥348（B）、qunar_list ¥327（C）。

### 5.1 `qunar_lowprice` 与 `qunar_list` 的同航线最低价对照（PM 加项，零额外配额）

| 航线 | lowprice 报价 | lowprice 航线 | qunar_list **同航线**最低价 | 差额 | qunar_list 全局最低 |
|---|---|---|---|---|---|
| A 北京⇄上海 | **¥329**（`tax_included`） | `PEK→SHA`（首都⇄虹桥） | ¥450（`首都→虹桥` 119 条） | lowprice **低 ¥121** | ¥327（`北京大兴→浦东` HO1254） |
| B 成都⇄北京 | **¥350**（`tax_included`） | `CTU→PEK`（双流⇄首都） | ¥395（`双流→首都` 116 条） | lowprice **低 ¥45** | ¥348（`天府→北京大兴` MU6654） |
| C PKX⇄PVG | **0 条报价**（渠道查询成功、无价） | — | — | — | ¥327 |

- lowprice 的对外值已逐字记全：`priceBasis=tax_included`、`tax=0.0`、`priceBreakdownKnown=false`、`kind=route_min`、`detailLevel=lowest`、`note` = 「去哪儿为航线级聚合参考价，新机场可能偏高」。
- **口径提醒（不要当成结论）**：lowprice 是 `tax_included`、list 是 `tax_excluded`，`comparable=false` ⇒ 两个数**不可直接比大小**；上表只作**数值对照**。本轮实测聚合价反而**低于**明细票面价（低 ¥121 / ¥45），说明这两条是**不同价格宇宙**（航线级聚合价 vs 明细票面价），不是同一口径的「便宜/贵」。`coverage.note` 里「可能偏高」那句在这两条**老机场**航线上的方向与实测相反，**建议 PM 复核这句固定说明的措辞方向**（新机场不覆盖 ⇒ 聚合价覆盖不到、并不必然偏高）。
- lowprice 每次只给出**一个**机场组合（城市对的主机场对，且两次都是**老机场**对：PEK⇄SHA、CTU⇄PEK）⇒ 与「低价库不覆盖大兴/浦东/天府」一致。

---

## 6. 三渠道同跑是否达成

| 尝试 | 入参形态 | 结果 | 原因 |
|---|---|---|---|
| A | 中文城市名「北京」「上海」 | **达成（三渠道齐）** | 飞猪 `city_search` 能解析中文城市名 |
| B | 中文城市名「成都」「北京」 | **达成（三渠道齐）** | 同上 |
| C | IATA 码「PKX」「PVG」 | **未达成** | 飞猪对 IATA 三字码返 `ErrNotFound` ⇒ 该渠道不进任何覆盖集合（不是失败，是缺席）；`notes[]` 逐字「渠道 fliggy_domestic 解析不到城市，本次未参与」 |

⇒ **按 PM 指示只换入参形式、不改代码**这条要求成立：把出发/到达城市名换成中文城市名即可让飞猪参与；IATA 码形态下飞猪结构性缺席，本轮用 A/B 达成三渠道同跑。

---

## 7. item 22 端到端状态（凭证来源写清，不含糊）

**7.1 本轮第 6 轮实际使用的凭证来自哪里**

- **来源**：一份**在 PM 拉起 9333 窗口之前就已存在**的去哪儿登录态凭证 —— `~/.config/flight-mcp/credentials.json`（指纹 `b8c337a0`、35 条 cookie、`loggedInAt 2026-12-07T11:09:35Z`）。
- **取用方式**：用**仓库内** `credential.Load` / `credential.Save` 复制到独立文件 `$HOME/.config/flight-mcp-round6/credentials.json`（文件 0600 / 目录 0700，`ExpiresAt` **原样搬运不续期**），再经 `FLIGHT_MCP_QUNAR_CREDENTIALS_PATH` **只放路径**指过去。**默认凭证文件零改动**（sha256[:8] `96e724b0`、4880 B、mtime `Dec 7 19:09:35`，跑前跑后一致）。
- **它不是本轮 `reauth_channel` 的产物** —— 见 7.3。

**7.2 「PM 代拉的 9333 窗口 + 我的只读附着 + 仓库内 `credential` 保存逻辑」这条路：没有产出新凭证**

- 两轮各 10 分钟的只读附着窗口（`Storage.getCookies`，只读、**未关闭/未重启/未导航**那个浏览器），共 65 次轮询：`.qunar.com` / `m.flight.qunar.com` 域上始终是 **17 → 16 条匿名 cookie**，`_s/_t/_v/_q/_i/_vi/csrfToken/fid` **一条都没出现** ⇒ owner **未登成**。
- 匿名态里 `JSESSIONID` 只落在 `passport.qunar.com` / `user.qunar.com`（兄弟子域）⇒ 正是历史上「假成功」的锚点，`DomainCoversHost=false`，**不算成功**。

**7.3 判定**

- **item 22 的 done-means ①「仓库内 `reauth_channel` 端到端真跑通」⇒ 未达成。** 两条路都没成：① 仓库内工具自拉浏览器 ⇒ 两次在 owner 有机会之前自毁（11 s / 41 s 报 `login_state_missing`，根因见 §8）；② PM 代拉窗口 + 只读附着 ⇒ owner 未登成。
- **未用旧凭证顶替 item 22**：旧凭证只用于第 6 轮真机验证（PM 明确授权且要求独立文件），**没有**被当作 `reauth_channel` 端到端跑通的证据。

**7.4 C-12（失败登录不得清空/覆盖既有凭证）—— 已实证**

两次失败的 `reauth_channel` 之后，默认凭证文件**字节未变**（sha256[:8] `96e724b0`、4880 B、mtime `Dec 7 19:09:35`）⇒ 落盘器在失败路径上不动原文件（含 `expiresAt`）。

**7.5 四条失败话术 vs PRD §3.7.3 —— 只读比对，逐字一致，未改任何代码**

| PRD §3.7.3 行 | `internal/mcpserver/reauth.go` 常量（逐字） | 比对 |
|---|---|---|
| `browser_unavailable` | 没能拉起本地浏览器，无法完成去哪儿登录。请手动安装/允许 Chrome 后重试，或先看其他渠道的结果。 | **一致** |
| `login_abandoned` | 去哪儿登录没有完成，本次比价未包含去哪儿列表渠道。其他渠道的结果不受影响。 | **一致** |
| `login_state_missing` | 去哪儿登录看起来成功了，但没拿到登录态（缺登录态标志），本次去哪儿渠道未启用。可以再试一次，或先看其他渠道的结果。 | **一致**（且用的是「**缺登录态标志**」措辞，不是「缺 JSESSIONID」，符合 PRD v1.11 澄清 ①） |
| `credential_store_unwritable` | 登录成功了，但凭证没能保存到本地（无法写入 ~/.config/flight-mcp/credentials.json）。本次去哪儿渠道未启用，请检查该目录权限。 | **一致** |

**7.6 登录态判据实测**（`internal/credential`）

- 对默认凭证：`HasQunarLoginState` = **true**（8 条标志全部在 `.qunar.com`，域覆盖 `m.flight.qunar.com`）。
- 对 PM 窗口的匿名态：**false**（0/8）⇒ 判据在真实数据上把「有 JSESSIONID 但没标志」正确判成未登录。

---

## 8. 新发现的代码缺陷（本轮**未改任何源码**，只写清）

**缺陷：`internal/cdp/waitLogin` 的路径 ② 在 SPA 落地页上误判，导致 `reauth_channel` 提前自毁。**

- **复现条件**：`reauth_channel` 默认落地页 `https://flight.qunar.com/` ⇒ 302 到 `https://www.qunar.com/` ⇒ SPA 在约 10 s 内改一次 URL。路径 ② 的判据是「URL ≠ 基线 **且** 连续 2 次稳定」⇒ 在 owner 动手**之前**就成立 ⇒ 工具直接报 `login_state_missing` 并中止。
  - 实测两次：第一次 **11 s** 自毁（owner 完全没窗口）；第二次 **41 s** 自毁。
- **根因**：路径 ② 把「落地页 URL 与基线不同且不再变化」当成了「登录已完成」，但 SPA 落地页的 URL 变化发生在**登录之前**；路径 ①（sawLoginPage → 业务页）同样要求业务页出现，两者都等不到 owner 的动作。
- **临时规避（不是修复，且实测不充分）**：用 `FLIGHT_MCP_CHROME_PATH` 包一层，让浏览器直接落到 `passport.qunar.com/passport/login.jsp`（`isLoginURL` 为真 ⇒ 路径 ①/② 都不会触发）—— 实测**仍然 41 s 自毁**，规避未解决问题。
- **建议修复方向**（交 PM，本轮未实施）：
  1. **落地页可配置**：`reauth_channel` 入参或环境变量指定落到 passport 登录页（或至少允许配置为「不自动跳转」）。
  2. **路径 ② 的 URL 变化排除 SPA/hash-only 变化**：只认 path 段变化 + 已知登录后页面特征，不认 hash/query-only 变化。
  3. **成功判据收敛到标志家族**：URL 变化只作提示信号；「URL 变了但 8 条标志未齐」⇒ 不算成功，继续等（而不是直接判 `login_state_missing`）。
  4. **失败话术可分辨**：把「owner 未在窗口内完成登录」与「登录后标志缺失」区分开（当前两者都归 `login_state_missing`），否则 owner 侧无法判断该重试还是该换密码。

---

## 9. 未达成 / 未确认清单

1. **item 22 的「仓库内 `reauth_channel` 端到端真跑通」—— 未达成**（owner 两轮窗口未登成 + §8 路径 ② 误判）。
2. **上游原始条目数未直读**（上游 `data` 字段是编码串，直读需复用仓库内解码逻辑，本轮未做）⇒ A/C 的「精确条数 264」应读作**对外带价条目数**（适配器 1:1 映射、无内部上限、无价条目按 PRD §3.2 不出现）⇒ 上游原始条数 **≥ 264**；旁证：seg2 同航线直飞 238 与本轮 238 完全一致，中转 25 vs 26。
3. **C 的三渠道同跑未达成**（IATA 入参 ⇒ 飞猪 `ErrNotFound` 缺席）；A/B 用中文城市名达成。
4. **账号级 QPS 只验证到「同账号 2 分 6 秒内 3 次全部 `code=0`」**；更大窗口 / 更高频未验证。
5. **C 缺「lowprice vs list 同航线最低价」对照**（lowprice 在 C 上 0 条报价）。
6. **`priceBreakdownKnown=false` + `tax=0.0`** ⇒ 本轮没有任何渠道给出可拆分明细 ⇒ 跨渠道价格不可比（`comparable=false`）的口径未变，未实测任何含税/不含税可拆分证据。
7. **seg2 报告自身有 1 个计数出入**：正文写「去重后 **54** 个价位」，但它列出的价位只有 **53** 个（本轮按 53 个比对）。**PM 已核（2026-12-08）：实际 = 53 个价位** —— 逐个数该格枚举值 = **53** 个（339 / 340 / 345 / … / 600 / 609 / 611 / 615 / **619**）⇒ **原写「54」为笔误**，该报告那一格**已订正为 53**。**结论不影响任何断言**（去重价数不是断言基准）。
8. **`internal/cdp` 的失败路径未被真跑通到「owner 主动放弃」那一档**：`login_abandoned` 这条话术只有只读比对结论，没有真机触发记录。

---

## 10. 用量自述

- **模型调用 ≈ 246 次、工具调用 ≈ 133 次**（Bash 115 / Write 10 / Read 3 / Edit 3 / ToolSearch 2；含上下文压缩前的部分）——**超过派工信给的 ≤80 模型 / ≤110 工具预算**。
- 超出主要落在 step 0：两次 `reauth_channel` 尝试、两轮 10 分钟只读附着轮询，以及为满足「**不改仓库任何文件**」在仓库外自建只读上游码探针、凭证复制工具与三套跑批脚本（`go build -overlay` / `go run -overlay`）。第 6 轮三次尝试本身的工具开销很小（每次 1 次跑批 + 1 次抽取）。
- 上游配额严格控制在 **3 次尝试 / 6 条 HTTP**，未重试、未补跑、未为好看多试。
