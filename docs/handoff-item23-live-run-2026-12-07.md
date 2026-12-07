# 派工信：真机登录 + 真实上游验证一轮（item 22 ⑤ 的真机部分 + item 23 ③④）

> **权威任务书 = `docs/handoff-item23-live-upstream-verify.md`**（任务 A–F、授权边界 §1、硬边界 §4、完成判定 §5）。
> 本信**只**补充两件事：① PM 已做完的机器前置现状（别重做）；② owner 2026-12-07 的授权范围与当轮现实条件。
> 其余一切以任务书为准；两者冲突以任务书为准，并报回 PM。

## 0. owner 授权（2026-12-07）

owner 原话：**「Chromium 之前就有，授权跑一次真机登录」**。

1. **owner 本人会在弹出的浏览器窗口里登录去哪儿**（账号密码由 owner 自己在浏览器里输入，**不要向 owner 索要账号密码，也不要在任何地方记录明文凭证**）。
2. 授权范围 = 任务 B（真机登录）+ 登录成功后的同一轮任务 C / D / E / F。
3. **授权边界照任务书 §1，一步不放宽**：每渠道**最多 2 次尝试**；遇**风控 / 登录态失效 / ChallengeRequired 立即停**（不绕验证码、不换 IP、不重试风控）；**真实响应正文不入库、不进夹具、不进日志、不进报告**，只记派生观察。

## 1. PM 已做完的机器前置（**不要重做**）

| 项 | 现状 |
|---|---|
| `scripts/qunar-bella-sidecar/node_modules` | **已安装**（`npm install` ⇒ `playwright` 就位，2 个包） |
| `npm run selftest` | **11 项全过**（含 stdio JSON-RPC ping 往返；该自检离线、不起浏览器） |
| 浏览器 | **Chromium 之前就有**：`~/Library/Caches/ms-playwright/b/browser@<hash>`（2026-12-03 已装）；本机 `/Applications/Google Chrome.app` 已就位 |
| `lib/browser.js:30` | **优先用系统 Chrome**（`channel: 'chrome'`），失败才回落自带 Chromium ⇒ **本轮不需要再跑 `playwright install`**（PM 已把那个冗余下载终止） |

⇒ 任务 A 只剩**「浏览器真起一次」**：让 sidecar 真跑一次签名链路（哪怕不触网），确认 launch 成功、stdout/stderr 无 cookie / Bella / `pre` 明文。

## 2. 本轮现实条件（开工前先核这几条，以代码为准）

1. **登录等待时限**：`internal/cdp/cdp.go:40` `DefaultTimeout = 5 分钟`（等待人工登录的**无活动**超时）、`:45` `DefaultEndpointTimeout = 20 秒`（等 CDP 端点就绪）。**owner 登录要在这 5 分钟内完成**，否则落 `login_abandoned`。
2. **活开关（任务 C/D 的硬前置 P3）**：`FLIGHT_MCP_LIVE=1`（`internal/config/config.go:33`；`internal/channelset/channelset.go:25` 注明默认离线返回空注册表）⇒ 不置上，`qunar_list` 会落到 `internal/mcpserver/aggregate.go:347` 兜底分支，**结果没有意义**。另有既有形态 `FLIGHT_MCP_LIVE_AUTHORIZED=1` + 跑批脚本 `--authorize` / `--authorize-live`（`scripts/smoke-live.sh:47,89`）—— **以 `scripts/mcp-batch.sh` 代码为准，不照抄本文**。
3. **`:347` 兜底可达性**（台账 §6.22 第 5 条已记）：只有 `cfg.Live == true` 且适配器注册成功时才走 `:374`（缺凭证）/ `:381`（凭证格式非法）。
4. **20 秒 sidecar 预算 vs 工具级 15 秒**边界**未实测**（台账 §6.21 第 5 条）⇒ 若撞 `Timeout`，**如实记超时发生的位置**，**不许调预算硬扛**（调预算 = 改对外行为，须 PM 授权）。
5. **上游响应可能推翻实现**：`internal/qunarlist/testdata/touch_inner_list_ok.json` 是**合成**夹具 ⇒ 真实响应可能与字段名 / 归一化 fallback 顺序不一致。**触网后若字段名 / 映射 / 解析与实现不一致：只报不改，交回 PM 裁定**（不许顺手改 `internal/qunarlist`）。

## 3. 执行顺序

1. **任务 A**：浏览器真起一次 + stdout/stderr 明文核查（结论回 PM：用的哪个浏览器、launch 是否 ok）。
2. **任务 B（owner 配合）**：**先在 item 23 上留一条评论提醒 owner**（`orca bot item comment 23 --text "..."`，内容写明「Chrome 窗口即将弹出，请现在登录去哪儿，登录完等抓取」），**再**走**既有 skill 引导链路**（`SKILL.md` §7.2 / SP-15，**不改**）→ 拉起本地 Chrome → **owner 在弹出页面登录去哪儿** → 服务抓 cookie 存**仓库外** 0600 文件（目录 0700、含 JSESSIONID）。登录后只查**路径与权限**，**不打印明文**：文件 600 / 目录 700 / `git status --porcelain` 干净 / 凭证路径不在任何 git 仓库内 / 返回体只回显**指纹与过期时间**、不接受 cookie 参数。
   - 若出现失败分支：按 `internal/apperr` 既有分类对应 `browser_unavailable` / `login_abandoned` / `login_state_missing` / `credential_store_unwritable`，**文案逐字比对 PRD §3.7.3**（PRD **v1.11**，§3.7.3 是四类失败文案的唯一权威）。
3. **任务 C**：置 `FLIGHT_MCP_LIVE=1`，入口用既有跑批脚本（形态见 `scripts/smoke-live.sh:173`，参数以 `scripts/mcp-batch.sh` 实际支持为准）跑 `search_flights_multi_source --channels qunar_list`。记派生观察：`ok` / `errorType`、`data.quotes` 条数与**是否按价格升序**、`coverage` 四集合实际内容、**`priceBasis` 与 `comparable` 的实际取值（如实记，不预设；V2 未授权 ⇒ 预期仍 `tax_unknown` / `false`，以实测为准）**、上游码→`errorType` 的实际映射。
4. **任务 D**：一次跑 `qunar_lowprice` + `qunar_list` + `fliggy_domestic`（同航线同日期），记三渠道各自是否出报价、**账号级 QPS 限流是否触发**（不重试超过 2 次）、合并后比价排序是否稳定。
5. **任务 E**：把凭证目录 `chmod` 成**不可写**再跑一次 `reauth_channel` ⇒ 确认 `credential_store_unwritable` **真机可触发**；核**文案与 PRD §3.7.3 逐字一致**、失败体按 PRD §4.0 v1.11（**带 `data`、只装 `coverage`**）、**旧凭证未被清空/覆盖**（C-12）；**验完恢复权限**（目录 700 / 文件 600）。
6. **任务 F**：报告落 `docs/item23-live-upstream-report.md`，**只写派生观察**（不写真实载荷、不写 cookie、不写上游正文片段）；结论分三段：**已确证 / 仍未确证 / 需 PM 裁定**；**回填实际模型调用数与工具调用数**（预算 ≤60 模型调用 / ≤60 工具调用）。

## 4. 硬边界（一个字都不能动）

- 对外**字段集 / 固定文案 / `priceBasis` / `comparable`** 一字不改；
- **PRD 版本号不动**（仍 **v1.11**）；skill 规格不动（仍 **v1.9**）；`SKILL.md` 不动；
- 不改 `internal/price`、`internal/redact`、`internal/apperr`、**不改 `internal/qunarlist`**；
- 不改任何**逐字话术**（要改先报 PM）；
- 不新增对外 `reason` / `errorType` 取值（枚举在 PRD §4.1）；
- 真实载荷**不入库、不进夹具**；仓库内**不加**真实响应样本（合成夹具必须标 synthetic）；
- **`node_modules` 不入库**（`.gitignore` 已覆盖）；工作树最终 `git status --porcelain` 除本轮新增的 docs 报告外**必须干净**；
- **台账 `docs/progress-log.md` 由 PM 单独改，你不要碰**（避免同一工作树两个写入者）；
- 提交用**显式路径** `git add <file>`，**禁止 `git add -A`**。

## 5. 完成判定（照任务书 §5）

1. `qunar_list` **出真实报价并进比价**（价格升序）—— item 23 done-means ③；
2. 首批三渠道同跑通过、`priceBasis` / `comparable` **实际取值已记录** —— item 23 done-means ④；
3. `credential_store_unwritable` 真机触发确认 + 旧凭证未被覆盖 —— item 22 done-means ② 的真机补齐；
4. 报告只含派生观察，工作树干净（除本轮新增的 docs 报告）。

**任一条未达成 ⇒ 如实报「未达成 + 卡在哪」，不许用合成数据凑通过。**
