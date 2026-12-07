# 派工：真机验证第 3 轮 —— 用**真登录凭证**验 `qunar_list` 能否出真实报价（item 23）

**前置（开跑前必须齐，缺一项就如实停下并报告）**：

1. **Cookie 头按 host 收窄的小修已落地**（分支 `feature/qunar-list-adapter`，commit 见本信末尾）—— 真机路径就是 Go 侧直发（`ModeSignThenPost` 是 `Mode` 零值），不收窄会把外域 cookie 也发给上游。
2. **凭证**：`/tmp/fm-login3/cred/credentials.json`（仓库外、0600；`qunar_list` 渠道 **37 条 cookie**，其中 **29 条域覆盖 `m.flight.qunar.com`**，`fingerprint 701e1b21`）。**用环境变量 `FLIGHT_MCP_QUNAR_CREDENTIALS_PATH` 指向它**（只放路径，不放内容）。
3. **owner 授权**（本轮会触上游价格接口，边界见下）。

**代码基线**：跑之前先 `git log -1` 记下**实际 commit sha**并写进报告（本轮在合并授权之前 ⇒ 分支 = `feature/qunar-list-adapter`）。

---

## 任务（每项都给我结论，不要只给「成功/失败」）

- **A（核心）**：`qunar_list` 单渠道跑一次，**能否出真实报价**。记录：**条数**、价格区间（min/max）、**按 `totalPrice` 升序是否成立**（自己核对顺序，不要照抄）、`priceBasis` / `comparable` 的实际取值（口径未授权 ⇒ 预期 `tax_unknown` / `false`，**若不是就立刻报我**）。
- **B**：首批三渠道同跑（`qunar_lowprice` + `qunar_list` + `fliggy_domestic`）⇒ 各自条数、比价结果（`cheapest` / `cheapestAny` / `partial`）、`coverage` 结构、是否触发账号级 QPS 限流。
- **C（上游码实测）**：失败时记录**上游码**与对外 `errorType` / class，并**逐字核对**是否与 PRD §7.1 对应行一致（上一轮出现过 `code=8` ⇒ `CredentialExpired` / class=credential_invalid；本轮要么不再出现，要么坐实）。
- **D（关键验证：登录态到底靠哪批 cookie）**：记录**实际出站请求的 Cookie 头里出现了哪些 cookie 名字**（**只记名字，不记值**）：
  - 必须**只含**域覆盖 `m.flight.qunar.com` 的 cookie（`.qunar.com` 与 `m.flight.qunar.com` 两批）；
  - **`user.qunar.com` / `passport.qunar.com` / `rmcsdf.qunar.com` / `zt.dujia.qunar.com` 的 cookie 不得出现**（兄弟子域，真实浏览器不会发）；
  - `.qunar.com` 上的登录态标志（`_s` / `_t` / `_v` / `_q` / `_i` / `_vi` / `csrfToken` / `fid`）**应当出现**。
- **E**：失败可诊断信息 —— 是否风控（验证码/滑块页）、上游码、是否「登录态失效」；若命中风控或登录态失效 ⇒ **立即停止本轮**，不要重试。
- **F**：sidecar 侧签名头（`pre` / `csht` / `wps` / 随机 token 头）是否仍能采到（只记**头名**与是否存在，不记值）—— 上一轮 D③/D④ 已确证，本轮看是否仍成立。

## 硬边界

- **每渠道 ≤2 次尝试**（同一渠道超 2 次即停）；**遇风控或登录态失效立即停**，不重试、不换账号。
- **真实响应体不入库、不转夹具**：报告里只写**派生观察**（条数、价格区间、升序结论、上游码、cookie 名字清单、头名清单）。
- **绝不打印** cookie 值 / `Bella` / `pre` 的明文或片段（只允许 cookie 名字、域、头名、文件 `sha256[:8]`）。
- **不改仓库任何实现文件**（本轮只写报告；报告落 `docs/handoff-item23-live-verify-round3-report.md`，入库）。
- **不改**对外字段集 / 固定文案 / `priceBasis` / `comparable`；不改 PRD / 规格 / `SKILL.md` 的版本号。
- **不覆盖** `~/.config/flight-mcp/credentials.json`；不把凭证拷进仓库（`git status` 必须干净）。
- 预算：**模型 ≤80 次 / 工具 ≤110 次**（台账 §6.28 第 5 条；超了如实报，不要硬撑）。
- **回填实际模型调用数与工具调用数**。

## 报告要点

① 实际 commit sha + 分支；② A/B 的结论与派生数据；③ C 的上游码与逐字核对结论；④ D 的 cookie 名字清单（哪些出现、哪些**没有**出现）；⑤ E 的可诊断信息；⑥ F 的头名清单；⑦ `git status` 干净与否；⑧ 实际调用数；⑨ 未确证项与偏离登记。
