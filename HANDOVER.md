# HANDOVER —— flight-mcp Phase 1 交接

> 交接时间：2026-12-05
> 交接人：Phase 1 执行 worker（Orca task `task_76d4cfaf47cd`）
> 接收人：Phase 2（Go MCP 服务）/ Phase 3（skill）执行者
> 本阶段目标：**把「机票价格分析」的全部素材迁到 flight-mcp，并产出 Go 端口的接口契约。**
> 本阶段**没有**写 Go 业务代码，**没有**写 skill。

---

## 一、迁移背景

### 1.1 来源

| 项 | 值 |
|---|---|
| 源仓库 | `/Users/liyang129/code/resource-share`（**只读**，本阶段全程未改动它） |
| 源分支 | `feat/qunar-flight-mcp` |
| 源 HEAD | `aa4f37a` |
| 提交 1 | `a7a642e` —— `feat: 新增去哪儿/飞猪机票查询 MCP 服务`（26 文件，+4199） |
| 提交 2 | `aa4f37a` —— `docs: 补充去哪儿登录态方案的实现状态与验证结论`（1 文件，+38/-9） |
| 迁移时间 | 2026-12-05 |
| 目标仓库 | `/Users/liyang129/code/flight-mcp` |

**取内容的方式**：一律从 git **已提交状态**取（`git show <rev>:<path>` / `git archive`），
不直接 `cp` 工作区文件 —— 源仓库当时有别的 agent 在同时写入，
直接拷贝会抄到半截文件。

### 1.2 迁了什么（69 个内容文件）

| 目标位置 | 来源 | 数量 |
|---|---|---|
| `reference/python/qunar_flight/` | `qunar-flight/src/qunar_flight/`（扁平化，去掉 `src/`） | 6 |
| `reference/python/tests/` | `qunar-flight/tests/`（含 2 个 JSON 夹具） | 8 |
| `reference/python/scripts/qunar_fetch.py` | `qunar-flight/scripts/qunar_fetch.py` | 1 |
| `reference/python/scripts/fliggy_fetch.py` | `fliggy-flight/scripts/fliggy_fetch.py` | 1 |
| `reference/python/scripts/fliggy_intl_calendar.py` | `fliggy-flight/scripts/fliggy_intl_calendar.py` | 1 |
| `reference/python/{README.md,pyproject.toml,requirements.txt,requirements-dev.txt}` | `qunar-flight/` 同名文件 | 4 |
| `docs/fliggy-domestic-feasibility.md` | `fliggy-flight/README.md` | 1 |
| `docs/fliggy-international-feasibility.md` | `fliggy-flight/README-international.md` | 1 |
| `docs/qunar-flight-feasibility.md` | `qunar-flight/docs/qunar-flight-feasibility.md` | 1 |
| `docs/qunar-login-session.md` | `qunar-flight/docs/qunar-login-session.md` | 1 |
| `docs/screenshots/`（5 张） | 源仓库工作区归档 | 5 |
| `scripts/x5/`（35 个） | 源仓库工作区归档 `/tmp/fzcap` 一系 | 35 |
| `reference/channel-facts.{md,yaml}` | **本阶段新写**（核心产物） | 2 |
| `docs/fliggy-x5-experiment.md` | **本阶段新写** | 1 |

另有两个根级文件：`README.md`、`HANDOVER.md`（本文件）、`skills/README.md`（占位）、`.gitignore`。

> **两处有意偏离原定目录结构**：
> 1. 额外迁入 `reference/python/scripts/fliggy_fetch.py` 与 `fliggy_intl_calendar.py`
>    —— channel-facts 必须能引用它们的文件+行号作为「接口契约的可执行证据」。
> 2. 额外迁入 `reference/python/README.md` —— 原文里有需要修正的绝对路径，
>    直接改好迁进来比只在 HANDOVER 里「提一句」更有用。

### 1.3 迁移时做的三类处理

| 处理 | 内容 |
|---|---|
| **路径修正** | `src/qunar_flight/` → `qunar_flight/`；同步改 `pyproject.toml` 的 `packages.find.where` 与 pytest 的 `pythonpath`；README 里的绝对路径改成仓库内相对路径 |
| **凭证脱敏** | 文档里的 `JSESSIONID` / `piccolo` / `shirley` / `__m__` 实时值 → `<REDACTED>` 或格式占位；抓包记录里 cookie 只保留**名字**、值一律 `<REDACTED>`；URL 敏感参数只保留**参数名**。**接口结构、参数名、字段名、类型全部保留** |
| **路径环境变量化** | `scripts/x5/` 里写死的 `/tmp/fzcap/...` 改成 `FZ_COOKIE_FILE` / `FZ_PROFILE_DIR` / `FZ_OUT_DIR`；`require('/tmp/fzcap/node_modules/playwright')` → `require('playwright')` |

### 1.4 明确**没迁**什么及原因

| 没迁的东西 | 原因 |
|---|---|
| `cookie.txt`、`chrome_cookies.json`、`ck_raw.json`、`ck.db` | **凭证**。真实 cookie 值 / cookie 存储库，绝不入库 |
| `chrome_prof/`、任意 `qn_profile*` 目录 | 浏览器持久化 profile，**内含 cookie / localStorage / IndexedDB 等会话凭证**，且体积大 |
| `node_modules/` | 依赖产物，`npm install` 重建 |
| 一次性 `*.json` 中间产物 | 抓包过程的临时落盘文件，部分含真实 cookie；已被 `poller_*.jsonl` 汇总替代 |
| `*.html` 页面快照 | 体积大且含会话内容；关键信息由 `scripts/x5/punish.js` 保留 |
| `qunar-flight/.venv/`、`.pytest_cache/`、`__pycache__/`、`*.egg-info/` | 构建/运行产物 |
| 源仓库的 `.gitignore` 6 行 | 不是内容，语义已合并进目标仓库 `.gitignore` |

目标仓库 `.gitignore` 已**显式**排除上述全部凭证模式（见 `README.md` 第七节）。

---

## 二、两条探索线的当前状态

> **渠道 ID 口径**：下述两条线对应的渠道 ID 一律用**下划线版**（PRD 口径）：
> `qunar_airport_suggest` / `qunar_lowprice` / `fliggy_domestic` /
> `fliggy_intl_calendar` / `qunar_list` / `fliggy_intl_poller`。
> 连字符版仅作历史别名，映射表见 `reference/channel-facts.yaml` 的 `meta.channel_id_aliases`。
>
> **Go 侧另用 `go_id`**（Go 常量 / JSON 输出字段 / 夹具目录名），
> 映射见 `reference/channel-facts.yaml` 的 `meta.go_id_map`：
> 5 条比价渠道的 go_id 与 name 相同，唯一例外是
> `fliggy_intl_poller` → **`fliggy_intl_detail`**；
> `qunar_airport_suggest` 不是比价渠道（落在 `internal/geo` 与 `search_airports`），
> **不设 go_id**，不进 `channelsOk` / `channelsSkipped` / `channelsFailed`。

### 2.1 飞猪线 —— x5 路线**基本不可行**

**要解决的问题**：飞猪国际线的完整航班明细挂在 `sijipiao.fliggy.com/ie/flight_search_result_poller.do`，
该接口被阿里 **x5** 反爬风控拦截，需要滑块人机验证。

**结论：没绕过成。** 8 种绕过方式全部失败（裸调 / 4 种 header 组合 / 完整参数模板 /
无头浏览器 / 有头去 `webdriver` 标记 / 持久化 profile 复用 cookie /
页面上下文内 `fetch` / 页面上下文内 `XHR`）。
完整归档见 `docs/fliggy-x5-experiment.md`。

**可复用的东西**（不要重新踩坑）：

1. **「在浏览器上下文内发请求」这个思路本身成立** —— 浏览器天然带真实 cookie 与 x5 凭据。
   抓包证据：2026-12-05 08:30~08:36 期间，**页面自己发起**的 poller 请求返回了
   6 条 HTTP 200、223~255KB 的真实航班数据（`scripts/x5/poller_resps.jsonl`）。
2. **全部失败结论** —— 见上表。这些是「不要在 Go 侧或纯 HTTP 侧重试」的直接依据。
3. **抓包工具链** —— mitmproxy 12.2.3 + Playwright + **系统 Chrome**（`channel:'chrome'`）。
   add-on 已迁到 `scripts/x5/{addon,probe,probe2}.py`。
4. **国际线与国内线是两个独立服务** —— 国内线接口切不到国际数据源（已试 10+ 种参数组合）。
5. **国际低价日历是可以直连的** —— `r.fliggy.com/cheapestCalendar/pc` 不走 x5。
   代价是服务端令牌桶**强限流约 5 分钟 1 次**。

> ⚠️ **一处需要更正的口头结论**：早期说法是「poller 路线连首个请求都被拦 → 整条线不可用」。
> 准确说法见 `docs/fliggy-x5-experiment.md` 第五节：**「重放/合成请求」被拦，
> 「让页面自己发请求」曾成功**。但后者本质是浏览器自动化，稳定性不足以支撑批量查询。

**产出位置**：`scripts/x5/`（35 个文件）、`docs/fliggy-x5-experiment.md`、`docs/screenshots/`（5 张）。

### 2.2 去哪儿线 —— 路线 A 可用，路线 B/C 卡在登录态

| 路线 | 接口 | 免签名 | 状态 |
|---|---|---|---|
| **A. 低价接口** | `POST /lowFlightInterface/api/getAsyncPrice` | ✅ | **已验证可用**。返回该航线当日最低价（含税），纯 HTTP，**Phase 2 的主力渠道** |
| **B. 列表接口** | `POST /flight/api/touchInnerList` | ❌ | Bella 签名 + 登录态。**签名链路已完整逆向**，但服务端要求登录 |
| **C. 登录态获取** | 人工登录 + profile 持久化 | — | 手机号 + 短信 + **滑块（必须人工）** |

**路线 B/C 的准确状态**（逐环节实测）：

| 环节 | 结果 |
|---|---|
| `window.Bella` 签名 oracle | ✅ 可用 |
| `pre` + 随机名 token 头采集 | ✅ 可用 |
| cookie 采集 | ✅ 可用 |
| 纯 HTTP 重放 | ✅ **返回 `code=8`** → 说明**签名校验已通过**，只是缺登录会话 |
| 人工完成登录后拿到 `code=0` 与完整 `flights` | ❌ **从未完成** |

即：**签名已攻克，卡在登录态。** 历史上曾有一次 `code=0` 记录（cookie 含 `JSESSIONID`），但不可复现。

**⚠️ profile 路径不一致（未验证的复用前提）**：

- 代码里的默认路径是 `~/.qunar-flight/profile`
  （`qunar_session.py:115` 的 `user_data_dir` 默认值；`server.py:56-57` 的 `QUNAR_PROFILE_DIR` 环境变量默认值）
- **实验期实际使用的 profile 在 tmp 目录**（`qn_profile*` 一系），**代码里的默认路径从未真正被使用过**
- 因此「登录一次 → 长期复用」这条链路**从未在默认路径上端到端验证过**；
  `JSESSIONID` 的有效期、过期检测方式也都未验证

**Phase 2 的处理建议**：把「用户能提供 cookie」作为前置条件（见 `docs/qunar-auth-cookie-design.md`）；
**无凭证时该渠道标 `skipped(no_credential)`，不中断其余渠道的聚合**。

---

## 三、已知坑清单

| # | 坑 | 表现 | 处理 |
|---|---|---|---|
| 1 | **接口限流** | `fliggy_intl_calendar` 服务端令牌桶，约 5 分钟放行一次；紧接着的第二次立即失败（`success=false`） | Go 侧**全局串行队列 + 300s 冷却**；**连续两次失败判定为「无数据」**并缓存，否则会拖垮整条查询链路 |
| 2 | **x5 风控** | 国际线 poller 的**重放/合成请求**被拦（页面自身发起的曾成功）；前端还有**客户端侧**风控会**直接不发请求** | 国际线以低价日历为主；poller 标 `unsupported` + `experimental`，**不进自动化验收**；Go 直连必被拦，只有 sidecar 的真实浏览器上下文才可能通 |
| 3 | **profile 路径不一致** | 代码默认 `~/.qunar-flight/profile`，实验期实际在 tmp；复用性未验证 | Phase 2 落地前**必须实测一次**默认路径下的登录→复用闭环，否则 `search_flights_multi_source` 的去哪儿列表来源不能对外承诺 |
| 4 | **Python README 的绝对路径已失效** | 原文写死 `/Users/liyang129/code/resource-share/qunar-flight/.venv/bin/python`、`PYTHONPATH=.../src`、`../fliggy-flight/scripts/fliggy_fetch.py` | **已在 `reference/python/README.md` 里改成仓库内相对路径**；注意目录扁平化后 `src/` 已不存在 |
| 5 | **`qunar_session.py` 是唯一碰凭证的模块** | 它同时持有 cookie 采集、Bella 签名、profile 路径 | **必须保持「绝不写明文 cookie 文件」的基线**。Go 侧移植时：凭证只在内存，profile 路径走环境变量，仓库内不落任何 cookie 文件。详见 `docs/qunar-auth-cookie-design.md` |
| 6 | **低价库覆盖缺口** | 去哪儿低价库只有主机场：北京 `PKX`、上海 `PVG`、成都 `TFU` **查不到**；城际短途（广↔深）**完全不收录** | `all_airports` 只是「尽量覆盖」，仍可能 MISS；这些缺口要靠 `fliggy_domestic` 的完整列表补 |
| 7 | **三套城市码** | 去哪儿 `PEK`（机场码）、飞猪 `SIA`（自有码）、IATA `XIY` | 适配层做码制转换；上层行程逻辑不许直接碰各家码 |
| 8 | **价格字段类型/口径不统一** | `qunar_lowprice` 是 **string**；`fliggy_domestic` 是 int 或 string 且**三级回退**；`fliggy_intl_calendar` 是 float 且**要自己加税**；`fliggy_intl_detail` 是 int（单位分，`adultPrice + adultTax`，experimental） | 统一 `toInt/toFloat` 辅助 + 统一「到手价 = 票面价 + 税费」。**可比性另算**：`comparable = (kind == flight_detail && priceBasis == tax_included)`，见 `reference/channel-facts.yaml` 的 `meta.comparable_formula` |
| 9 | **批量超限静默丢弃** | `qunar_lowprice` 一次超过 25 条，超出部分**不报错**、只是没数据 | 严格按 25 切分 |
| 10 | **「无数据」被误当「失败」** | 三个渠道都存在「请求成功但无价」 | 结果模型必须区分 `ok / no_data / blocked / error` |
| 11 | **价格时效性** | 接口给的是当前报价，不保证可出票；同一航线几分钟内可 310↔420 波动 | 对外说明清楚；查询频率控制在分钟级 |

---

## 四、后续阶段该做什么、依赖哪些文件

### 4.1 Phase 2：Go 版 MCP 服务

**要做的事**

1. 建 `cmd/`（stdio MCP 入口）+ `internal/{channel,aggregate,city,credential,ratelimit}`。
   渠道注册表落在 `internal/channel/registry.go`：**渠道 ID ↔ `go_id` ↔ 适配器的映射，
   以及对外暴露的 MCP 工具名，都以此为准**。
2. 逐个实现 6 条渠道的适配器。**契约以 `reference/channel-facts.md` 为准，不要照抄 Python 实现**
   （Python 的 MCP SDK 用法、目录结构、缓存策略都和 Go 目标不一样）。
   渠道在 Go 侧一律用 `go_id` 标识，不要用事实标识 name（唯一例外 `fliggy_intl_detail`）。
3. 实现跨渠道聚合：并行请求 → **到手价统一** → 去重 → **按价格升序**。
   ⚠️ **可比性另算**，判据 `comparable = (kind == flight_detail && priceBasis == tax_included)`
   （权威定义见 `reference/channel-facts.yaml` 的 `meta.comparable_formula`）。
   按此判据，**当前进入比价的 4 条渠道全部 `comparable=false`**：
   `qunar_lowprice` / `fliggy_intl_calendar` 是航线级 / 日期级最低价（粒度不同 + 低价库覆盖缺口），
   `fliggy_domestic` / `qunar_list` 的含税口径未实测确证。
   第 5 条 `fliggy_intl_detail`（`experimental`、不进自动化验收）按公式 `comparable=true`，
   但那只是**口径声明**：**不得参与 cheapest 结论**、不得写进必过用例。
   `comparable=false` 的报价**仍出现在按价格升序的列表里**，只是**不进入 cheapest 结论**，
   不表示不可用或不可显示。详见 `reference/channel-facts.md` §7.1。
4. 实现渠道无关的城市/机场模型与缓存（Python 版每次调用都重解析城市码，Go 侧要缓存）。
5. 实现 `fliggy_intl_calendar` 的全局令牌桶（300s，强制串行）。
6. 移植凭证处理：`CredentialStore`（内存）+ `Redactor` + 5 类错误映射，
   **按 `docs/qunar-auth-cookie-design.md` 的落地清单执行**。
7. 需要浏览器能力的渠道接 sidecar（Node/Playwright），Go 侧只调本地 HTTP。
8. 把 `reference/python/tests/fixtures/{qunar,fliggy}.json` 转成 Go 夹具。

**依赖的文件**

| 依赖 | 用途 |
|---|---|
| `reference/channel-facts.md` | **主契约**：URL、参数、header、响应字段、限流、验证状态、参考实现行号 |
| `reference/channel-facts.yaml` | 同字段的机器可读版，可用于生成适配器骨架 / 夹具；**`meta.go_id_map` 是渠道 ID 映射的权威来源** |
| `reference/python/qunar_flight/qunar_client.py` | 去哪儿 suggest + lowest 的可执行规格 |
| `reference/python/qunar_flight/fliggy_client.py` | 飞猪国内 list + city_search 的可执行规格 |
| `reference/python/qunar_flight/qunar_session.py` | 去哪儿登录态流程规格（→ sidecar 行为规格） |
| `reference/python/scripts/fliggy_intl_calendar.py` | 国际日历的限流/退避/归一化规格 |
| `reference/python/tests/fixtures/*.json` | Go 测试夹具来源 |
| `reference/python/tests/test_*.py` | 用例与断言的参考 |
| `docs/qunar-auth-cookie-design.md` | 凭证生命周期、5 类错误、sidecar 契约（**Phase 2 输入**） |
| `docs/qunar-flight-feasibility.md` | Bella 签名细节、响应码语义、篡改实验 |
| `docs/qunar-login-session.md` | 登录流程、响应码判据、profile 复用边界 |
| `docs/fliggy-x5-experiment.md` | **为什么 Go 不复刻浏览器挑战** |
| `scripts/x5/` | sidecar 的可复用 Node 素材（`fliggy_intl_session.js` 等） |

**明确不做**：不复现 Bella 签名；不实现 x5 / 滑块；不下单。

### 4.2 Phase 3：`flight-price-planner` skill

**要做的事**

1. 落在 `skills/flight-price-planner/`（当前 `skills/README.md` 只是占位说明）。
2. 组合 Phase 2 的 MCP 工具，实现：
   - **固定日期** → `compare_itinerary_options` 给最便宜方案 + 候选航班；
   - **无固定日期** → `search_cheapest_dates` 扫日期窗口，找出便宜的那天；
   - **换中转站** → 用 `fliggy_domestic` 的经停字段做组合试算；
   - **经停顺序调优** → 例如「上海-首尔-釜山-上海」→「上海-釜山-首尔-上海」；
   - **周边更便宜目的地** → `r.fliggy.com/recommend/inter/nearby`（已验证可用，见 channel-facts 7.6）。
3. 把「便宜多少、代价是什么（如多 3 小时中转）」显式讲给用户——
   owner 举的例子是「加一个合理中转站省 ¥500，只多 3 小时中转」。

**依赖的文件**

| 依赖 | 用途 |
|---|---|
| Phase 2 的 MCP 工具（见下方「最终 7 个工具」表） | skill 的全部数据来源 |
| `reference/channel-facts.md` 第 7 节 | 价格口径统一规则（「到手价」怎么算） |
| `reference/channel-facts.md` 第 7.6 节 | 周边目的地 / 时区 / 出行提示三个辅助接口 |
| `docs/fliggy-international-feasibility.md` | 国际线的可查范围与限制（决定 skill 能承诺什么） |
| `reference/python/tests/fixtures/*.json` | skill 联调时的离线数据 |

**最终 7 个 MCP 工具**

| 工具 | 用途 |
|---|---|
| `search_flights_multi_source` | 多渠道航班聚合、到手价统一、按价升序 |
| `search_airports` | 城市名 → 城市码 + 全部机场码 |
| `compare_itinerary_options` | 行程方案对比（换日期 / 换中转站 / 经停顺序） |
| `suggest_itinerary_variants` | 行程变体建议（周边更便宜目的地、经停顺序调优） |
| `search_flight_details` | 单条航线的完整航班明细 |
| `search_cheapest_dates` | 每日最低价序列（国际线走此工具，内部标 experimental） |
| `check_channel_health` | 各渠道可用性 / 限流 / 凭证状态 |

> ⚠️ **工具名以 Go 注册表 `internal/channel/registry.go` 与 `docs/spec` 的规格为准。**
> 早期草稿里的 `compare_prices` / `search_price_calendar` / `search_flights` /
> `search_lowest_price` / `search_qunar_flights` **已作废**，不要实现，也不要在文档里再引用。
> 国际日历不单设工具，走 `search_cheapest_dates` 内部标 experimental。

### 4.3 一条贯穿两个阶段的架构结论

> **Go 不实现浏览器挑战。**
> 需要浏览器能力的渠道（去哪儿登录态列表、飞猪国际 poller）走 **sidecar**——
> 复用 `scripts/x5/` 里已有的 Node/Playwright 脚本，外面包一层本地 HTTP；
> **Go 侧只做编排与聚合**。
> 这条结论同时写在 `reference/channel-facts.md`（渠道 5 / 渠道 6）、
> `docs/fliggy-x5-experiment.md`（第六节）和本文件里。
>
> ⚠️ **飞猪国际 poller 的口径**（别简化为「已验证被拦」）：
> 被拦的是**重放 / 合成请求**；**让真实页面自己发起**曾成功。
> 但那只在 **sidecar 的真实浏览器上下文**里才可能出现，**Go 直连必被拦**——
> 所以该渠道标 **experimental、不进自动化验收**，国际线以 `fliggy_intl_calendar` 为主。

---

## 五、留给下一位的第一件事

**先补齐两个未验证的缺口，再动手写 Go 业务代码：**

1. **去哪儿登录态的端到端闭环**（坑 #3）：用 `~/.qunar-flight/profile` 这个**代码默认路径**
   人工完成一次登录（拖滑块 + 短信），确认下次调用能复用并拿到 `code=0` 与完整 `flights`。
   这是 `search_flights_multi_source` 的去哪儿列表来源能不能对外承诺的唯一前提。
2. **sidecar 契约的落地形态**（`docs/qunar-auth-cookie-design.md` 第八节）：
   Node sidecar 用 stdio JSON-RPC 还是本地 HTTP？`qunar.list` 方法的四步
   （注入 → 导航 → 签名 → 请求）如何在 Go 侧被可靠调用？
   这两个问题会直接影响 `internal/channel/sidecar` 的接口设计，**先定契约再写代码**。
