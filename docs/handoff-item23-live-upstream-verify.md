# 派工信：真实上游验证（item 23 done-means ③④ + item 22 done-means ⑤ 的真机部分）

> 本文是**派工信**，不是结论。所有事实以代码为准；本文给的引文是 PM 已核过的，worker 第一步要复核、不一致以代码为准并报回。

## 0. 硬前置（没全部满足，本轮不启动；缺哪条就停在哪条并报 PM）

| # | 前置 | 现状（PM 已核） | 谁做 |
|---|---|---|---|
| P1 | owner 本人完成一次 CDP 登录（skill 引导 → 拉起 Chrome → 登录去哪儿 → 抓 cookie 存**仓库外** 0600 文件，目录 0700） | **未做**（等 owner） | owner 本人，PM 陪跑 |
| P2 | sidecar 运行时就绪 | `scripts/qunar-bella-sidecar/node_modules` **不存在**、`playwright` **未安装**；`node` v24.14.0 / `npm` 在 `/usr/local/bin`、`/Applications/Google Chrome.app` **已就位** | 本轮任务 A |
| P3 | 活开关 | `FLIGHT_MCP_LIVE`（`internal/config/config.go:33`）；`internal/channelset/channelset.go:25` 注释写明「真实触网需要显式开启：FLIGHT_MCP_LIVE=1」⇒ **默认离线模式返回空注册表**，`qunar_list` 会落到 `internal/mcpserver/aggregate.go:347` 兜底分支，**不是**走适配器 | 任务 C 之前必须置上 |

**P1 未做之前不要跑任何触网任务**（与 PM 既有纪律一致）。

## 1. 授权边界（照 item 15 真实上游冒烟的既有边界，不放宽）

1. 每渠道**最多 2 次尝试**（首次 + 换一次日期）；不得第三次。
2. 遇**风控 / 登录态失效 / ChallengeRequired 立即停**：不绕验证码、不换 IP、不重试风控。
3. **真实响应正文不入库、不进夹具、不进日志、不进报告**；只记**派生观察**：字段有无、数值样本、大小关系、我们自己错误文案的 `errorType` / `Op`。
4. 触网双闸门沿用既有形态：`FLIGHT_MCP_LIVE_AUTHORIZED=1` + 跑批脚本的 `--authorize` / `--authorize-live`（`scripts/smoke-live.sh:47,89`）。**worker 第一件事是核 `scripts/mcp-batch.sh` 里 `--authorize-live` 到底设了哪些环境变量**，以代码为准，不要照抄本文。
5. 本轮**不改**任何对外契约（见 §4）。

## 2. 任务清单

### 任务 A：机器前置（无上游调用，可先做）

- 在 `scripts/qunar-bella-sidecar/` 执行依赖安装与浏览器准备（`package.json` 里 `playwright` 版本以文件为准；装完跑一次 `node main.js` 的 `ping` 自检）。
- **`node_modules` 不入库**：确认 `.gitignore` 覆盖；工作树最终 `git status --porcelain` 必须干净。
- 核 sidecar 的 stdout/stderr **无 cookie / Bella / pre 明文**（沿用第 1 期复核已查过的口径，但本轮要重新核一次，因为这次是真环境）。
- 结论回 PM：**Playwright 装好了没有、用了哪个浏览器、ping 是否 ok**。

### 任务 B：登录（owner 配合，PM 陪跑）

- 走**既有的 skill 引导链路**（`SKILL.md` §7.2 / SP-15，**不改**）：拉起本地 Chrome → owner 在弹出页面登录去哪儿 → 服务抓 cookie 存仓库外 0600 文件（目录 0700、含 JSESSIONID）。
- 登录后核对（只查路径与权限，**不打印明文**）：
  - 凭证文件权限 = 600、目录 = 700；
  - `git status --porcelain` 干净、凭证路径**不在任何 git 仓库内**；
  - 返回体只回显**指纹与过期时间**，不接受 cookie 参数。
- 失败分支若出现，按 `internal/apperr` 的既有分类对应 `browser_unavailable` / `login_abandoned` / `login_state_missing` / `credential_store_unwritable`，**文案逐字比对 PRD §3.7.3**（PRD **v1.11**，§3.7.3 是四类失败文案的唯一权威）。

### 任务 C：`qunar_list` 出真实报价并进比价（**本轮核心**）

- 前置 P3 必须满足（`FLIGHT_MCP_LIVE=1` ⇒ 适配器注册成功 ⇒ 走 `internal/qunarlist`，不走 `:347` 兜底）。
- 入口用既有跑批脚本（形态见 `scripts/smoke-live.sh:173`）：`search_flights_multi_source --channels qunar_list`（`--dep` / `--arr` / `--date` / `--timeout` 参数以 `scripts/mcp-batch.sh` 的实际支持为准）。
- 要记的派生观察：
  - `ok` / `errorType`；
  - `data.quotes` 条数、是否**按价格升序**；
  - `coverage` 四集合实际内容（`channelsSucceeded` / `channelsFailed` / `channelsSkipped` / `allChannelsUnavailable`）；
  - **`priceBasis` 与 `comparable` 的实际取值**（**如实记，不预设**；V2 未授权 ⇒ 预期仍是 `tax_unknown` / `false`，但以实测为准）；
  - 上游码 → `errorType` 的实际映射（离线夹具是**合成**的，`internal/qunarlist/testdata/touch_inner_list_ok.json` 里已写明 synthetic ⇒ 真实响应可能推翻字段名与归一化 fallback 顺序）。
- **触网后若字段名 / 映射 / 解析与实现不一致：只报不改，交回 PM 裁定**（不许顺手改 `internal/qunarlist`）。

### 任务 D：首批三渠道同跑 + 账号级 QPS

- 一次跑 `qunar_lowprice` + `qunar_list` + `fliggy_domestic`（同航线同日期），记：
  - 三渠道各自是否出报价；
  - **账号级 QPS 限流是否触发**（触发了记错误类别与等待表现，**不要重试超过 2 次**）；
  - 合并后的比价结果排序是否稳定。

### 任务 E：失败分支真机触发 `credential_store_unwritable`

- 把凭证目录 `chmod` 成**不可写**，再跑一次 `reauth_channel` ⇒ 确认该错误类**真机可触发**；
- 核：文案与 PRD §3.7.3 **逐字一致**、失败体按 PRD §4.0 v1.11（**带 `data`、只装 `coverage`**）、**旧凭证未被清空/覆盖**（C-12）；
- 核完**恢复权限**（`chmod` 回 700 / 文件 600）。

### 任务 F：报告（落 `docs/`）

- 只写派生观察，不写真实载荷、不写 cookie、不写任何上游正文片段；
- 结论分三段：**已确证** / **仍未确证** / **需 PM 裁定**；
- **回填实际模型调用数与工具调用数**（派工预算 ≤60 模型调用 / ≤60 工具调用）。

## 3. 与代码现状的已知落差（worker 开工先核这几条，核完再跑）

1. **Playwright 未装**（本轮任务 A 要装）⇒ 第 1 期只测到纯函数层与假 sidecar，浏览器签名链路**从未真跑过**。
2. **`:347` 兜底可达性**（台账 §6.22 第 5 条已记）：`cfg.Live == false` 时注册表为空 ⇒ `qunar_list` 走 `:347` 兜底；只有 `cfg.Live == true` 且适配器注册成功时才走 `:374`（缺凭证）/`:381`（凭证格式非法）⇒ **P3 不满足时，任务 C 的结果没有意义**。
3. **20 秒 sidecar 预算 vs 工具级 15 秒**的边界**未实测**（台账 §6.21 第 5 条）⇒ 任务 C 若撞 `Timeout`，**如实记超时发生的位置**，不要调预算硬扛（调预算=改对外行为，须 PM 授权）。
4. **Playwright 下载的浏览器**与本机已装的 Chrome 是两套 —— 用哪套由 sidecar 代码决定（`scripts/qunar-bella-sidecar/lib/`），**以代码为准**，不要自行改配置。

## 4. 硬边界（一个字都不能动）

- 对外**字段集 / 固定文案 / `priceBasis` / `comparable`** 一字不改；
- **PRD 版本号不动**（仍 **v1.11**）；skill 规格不动（仍 **v1.9**）；`SKILL.md` 不动；
- 不改 `internal/price`、`internal/redact`、`internal/apperr`；
- 不改任何**逐字话术**（要改先报 PM）；
- 不新增对外 `reason` / `errorType` 取值（枚举在 PRD §4.1）；
- 真实载荷**不入库、不进夹具**；
- 仓库内**不加**真实响应样本（合成夹具必须标 synthetic）。

## 5. 完成判定

1. `qunar_list` **出真实报价并进比价**（价格升序）—— item 23 done-means ③；
2. 首批三渠道同跑通过、`priceBasis` / `comparable` **实际取值已记录** —— item 23 done-means ④；
3. `credential_store_unwritable` 真机触发确认 + 旧凭证未被覆盖 —— item 22 done-means ② 的真机补齐；
4. 报告只含派生观察，工作树干净（除本轮新增的 docs 报告）。

任一条未达成 ⇒ 如实报「未达成 + 卡在哪」，**不许用合成数据凑通过**。
