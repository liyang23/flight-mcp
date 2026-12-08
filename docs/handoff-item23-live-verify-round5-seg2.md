# 第 5 轮段 2：qunar_list 真机复验（出真实报价 + 首批三渠道同跑 + V-1 新机场覆盖）

> 派工：PM（李阳-项目经理）｜item 23 第 1 问已获 owner 授权（2026-12-07）
> 基线 commit：**`90c184d`**（分支 `feature/qunar-list-adapter`）｜工作树 `/Users/liyang129/orca/workspaces/flight-mcp/sandperch`
> 前序材料（第 4 轮真机报告 / 第 5 轮段 1 解码报告 / 台账 §6.29 二十一·二十二·二十三·二十四·二十五）**开工先读**，不要凭印象重推。

---

## 0. 授权与配额（硬边界，先读这一节）

- owner 已授权：**`qunar_list` 本轮 1 次上游尝试**。
- 口径：**1 次尝试 = 页面侧 1 条 + Go 侧 1 条 = 2 条 HTTP**。**不得重试、不得补跑、不得为了「再试一次也许就通了」而重发。**
- 步骤 0 的「同 profile 零成本复验登录态」**只开浏览器、不发上游请求**，不计入配额。
- `qunar_lowprice` / `fliggy_domestic` 沿用各自**既有**额度（每渠道 ≤2 次尝试），但**任一渠道失败一律不重试**；**不得为凑 V-1 比对而额外重跑**。
- 遇**风控 / 登录态失效 / 渲染进程崩溃（Target crashed、OOM）** ⇒ **立即停**，把失败形态如实写进报告，由 PM 决定下一轮。
- 一次尝试内没拿到真报价 ⇒ **如实报失败形态**（不要自己再试）。

---

## 1. 基线与前置自检（零触网）

1. **基线对齐**：开工先 `git log -1` 确认 HEAD。基线是 `90c184d`，含四个与本轮直接相关的提交：
   - `5eeddd2` **修上游 `data` 编码串解码的尾块处理**（段 1 解码器有尾块缺陷，已修）
   - `ade1c7b` + `e40253e` **登录成功判据换锚**（PRD **v1.14** / 规格 **v1.11**）
   - `35c68cd` + `bfd3c46` **含税口径落点建成**（对外口径零变化）
   - `90c184d` **侧车反自动化死循环两道护栏**
   若 HEAD 已被别人推进 ⇒ **以实际 HEAD 为准**，**不要 rebase / 回退**，并在报告里写明实际基线 commit。
2. **凭证**：`/tmp/fm-login3/cred/credentials.json`（仓库外，目录 0700 / 文件 0600，`sha256[:8]=aeaf7c12`，37 条 cookie，其中 29 条域覆盖 `m.flight.qunar.com`）。
   **只经环境变量 `FLIGHT_MCP_QUNAR_CREDENTIALS_PATH` 放路径**；**不覆盖** `~/.config/flight-mcp/credentials.json`；**不打印任何 cookie 值**（只允许指纹、cookie 名字、域）。
3. **步骤 0 = 同 profile 零成本复验登录态**（只开浏览器、不发上游请求）：
   判据（`internal/credential.HasQunarLoginState`）= `.qunar.com` 上 **8 条 `_s`/`_t`/`_v`/`_q`/`_i`/`_vi`/`csrfToken`/`fid` 齐备，且每条的域都覆盖 `m.flight.qunar.com`** ⇒ 通过。
   复验不过 ⇒ **不要替 owner 登录**，报「需 owner 配合」并停。
4. ⚠️ **侧车承重参数（本轮最容易踩的坑）**：启动参数**必须**含 `--disable-blink-features=AutomationControlled`（在 `scripts/qunar-bella-sidecar/lib/browser.js` 的 `LAUNCH_ARGS` 里，已被 selftest 断言钉住）。
   原因：上游在**响应里下发**一段解码 JS（`t1000`），页面拿到响应后自己 eval 它来解 `data`；那段源码**检测 `navigator.webdriver === true`** ⇒ 命中就进**死循环** ⇒ **渲染进程崩溃**（"Target crashed" / OOM）；且**上游算分块长度 N 时按「是否被判定为 webdriver」分叉**（非 webdriver ⇒ **N=541**；被判定为 ⇒ N=562）⇒ **该参数缺失会同时导致渲染崩溃和数据解不开**。
   跑批前确认它还在；**不得删**。若 sidecar 报 Target crashed / OOM ⇒ 这是首查项。

---

## 2. 跑批（唯一一次）

- **航线**：**必须含新机场** —— 主跑 **`PKX` ⇄ `PVG`**（北京大兴 ⇄ 上海浦东），必要时加 `TFU`（成都天府）。
- **日期**：取**近期**（今天 +14 ~ +30 天内）。**不要远期日期**（第 3 轮踩过「远期日期」这个坑，已订正）。
- **一次跑批同时产出**：`qunar_list` 报价 + 首批三渠道同跑 + 升序 + V-1 比对。
- **必须在一个连续窗口内跑完**（浏览器 + sidecar + Go 侧采样旁路同窗）。
  **不得**用「后台长跑 + 轮询等点」——12:59 harness 回收后台任务 `bfsarrdsp` ⇒ 轮询进程被杀 ⇒ Playwright 的 Chrome 一并退出（凭证与 profile 完好，浏览器没了）。
- 真实响应体：**只留派生观察**，不落盘原文。

---

## 3. 六项事实清单（要报的数；缺项写「未取得」+ 卡在哪一步）

| # | 事实 | 备注 |
|---|---|---|
| ① | `qunar_list` 报价**条数**与**价格区间**（min/max） | |
| ② | **价格升序是否成立** | **程序化断言**，不要人工目测 |
| ③ | `priceBasis` / `comparable` **实测值** | |
| ④ | 首批三渠道同跑：各渠道条数/价格区间 + `channelsSucceeded` / `channelsSkipped` / `channelsFailed` 逐项实际值 | |
| ⑤ | **V-1**：`PKX`/`PVG`/`TFU` 是否出现在 `qunar_list` 结果里；`qunar_lowprice` 在**同航线同日期**是否缺席或无价；`coverage.note` / `partial` 的**实际值** | V-1 关闭依赖它 |
| ⑥ | **形状比对**（= 测试侧 AC-13.2 的判定依据）：解码后**顶层 13 键** / **条目键并集 26 键**（单条直飞 17/18 键、中转 23/24 键） / 价格键**只有 `totalPrice`·`minPrice`** / **无税费拆分字段** —— 与自造样本的键名事实是否一致 | 一致 / 不一致 / 部分一致，逐项列 |

> ⚠️ **「条目 26 键」是并集口径，不是「每条 26 键」**：实测分布 **17 键 ×115 条 / 18 键 ×123 条 / 23 键 ×16 条 / 24 键 ×9 条**（共 4 种键集合变体，首条直飞 **18 键**）⇒ **实现只依赖 `data.flights[]` + `totalPrice`（回退 `minPrice`）且价格为纯数字串** ⇒ 夹具**不必**复刻 13 顶层键 / 26 条目键的全貌（口径澄清，见 `docs/handoff-item23-live-verify-round5-seg2-report.md` §4⑥ / D-5）。

### 两项已知基线 —— **不要误判为缺陷**

- **`cheapest` 在首批结构性恒为 `null`**：`qunar_list`（flight_detail + tax_unknown ⇒ comparable=false）、`qunar_lowprice`（route_min ⇒ **恒** false）、`fliggy_domestic`（flight_detail + tax_unknown ⇒ false）⇒ **首批三渠道全部不可比** ⇒ `cheapestAny` 与逐渠道升序列表照常出（PRD §3.4 第 4 条话术承载）。
- **`priceBasis=tax_unknown` / `comparable=false`** 是 **V2′ 未授权**下的既定口径，**不是缺陷**（`internal/price/basis.go` 一字不改）。

---

## 4. 硬边界（逐条遵守）

1. **绝不打印** cookie / `Bella` / `pre` 的明文或片段；只允许 `sha256[:8]` 指纹、cookie **名字**、**域**、头**名**、条数 / 区间 / 布尔。
2. **真实响应体不入库、不转夹具、不贴进报告**（包括解码后的 `data` 原文）。
3. **任何真实上游载荷 / 真实脚本源码 / 真实 cookie 值都不进任何 `_test.go` / 夹具 / 报告**。
4. 对外字段集 / 固定文案 / `priceBasis` / `comparable` **一字不改**。
5. **不改** PRD / 规格 / `SKILL.md` / 台账 / 用例集 / 任何版本号 —— **台账由 PM 单独改**。
6. **仓库零改动**（本段只跑批、不改代码）。发现必须修的缺陷：**只在报告里提出**，由 PM 裁定后再派工。
7. 报告落 **`/tmp/fm-item23-r5-seg2-report.md`**（PM 入库）。

---

## 5. 交付与预算

- 报告必须含：① 六项事实清单（每项给**取数方式**，让人能复核）② 失败形态判定（若失败，说明卡在哪一环：签名采集 / 会话送达 / 解码 / 归一化 / 价格取值）③ **实际用量：模型调用次数 + 工具调用次数**。
- 预算 **≤80 模型调用 / ≤120 工具调用**；超了就写进报告并停，不要硬撑。
- 拿到真报价后**立即停**，不要多跑。
