# item 23 第 1 期：Bella 签名 sidecar（Node/Playwright）+ `qunar_list` 适配器

【指针，先读，别重挖】
- 缺口盘点（PM 已核过关键证据）：`docs/qunar-list-cdp-gap.md` —— §2.3 上游接口/头部、§2.5 上游码→errorType 映射表、§3 凭证面边界、§4「第 2 期」段（sidecar stdio JSON-RPC 设计）、§5 owner 动作清单。
- 契约：`docs/spec/prd-flight-mcp.md`（**v1.11**）—— §3.7 凭证、§4 工具契约、§7.1 降级矩阵、AC-5.6（无凭证 ⇒ 进 `coverage.channelsSkipped`，不得报 AllChannelsUnavailable）。
- 规格：`docs/spec/skill-flight-price-planner.md`（v1.8）。
- 第 1 期已落地（同一分支）：`internal/cdp/`、`internal/credential/`、`internal/mcpserver/reauth.go`、`internal/mcpserver/tools.go` 的 `reauth_channel`。
- 参考实现（**只读借鉴，不移植 Python**）：`reference/python/qunar_flight/qunar_session.py`；PRD `yaml:710-711` 已判定**纯 Go 复现 Bella 无成功先例** ⇒ 必须引 sidecar。

【形态】Node/Playwright sidecar（PM 已裁，owner 待追认）：仓库已有先例 `scripts/fliggy-intl-playwright/`（`package.json`: playwright ^1.49.0 + `fliggy_intl_flights.js`），本机 `/usr/local/bin/node`、`npm` 已装。**不要**移植 Python 参考实现。

【做什么】
1. **sidecar**（`scripts/qunar-bella-sidecar/`，Node + Playwright，stdio JSON-RPC）：算 Bella / pre / wps / csht 等签名与头（`envHash` 依赖浏览器环境 ⇒ 不能纯 node crypto）；会话 cookie 走第 1 期凭证加载器或浏览器采集，**不得另起一套凭证面**；发列表请求 `POST https://m.flight.qunar.com/flight/api/touchInnerList`；**绝不打印 `Cookie`/`Bella`/`pre` 全文**。
2. **Go 侧**：`internal/sidecar/`（调用 sidecar 的客户端）+ `internal/qunarlist/`（适配器：请求构造 → 注入 cookie 与 token 头 → 解析 → 归一化明细级 `Quote`）+ 上游码→`errorType` 映射（照缺口报告 §2.5：**风控优先**，`code=7`/10004 不得落到 `CredentialExpired`；`-1` 是签名失败，**不得**当「无数据」）+ `internal/channelset/channelset.go` 登记 `qunar_list`。
3. **测试**：单测覆盖解析、映射、无凭证分支（AC-5.6）；sidecar 离线自检脚本（不触网，打印 ok）。

【硬约束】
- 凭证明文只在内存与 0600 文件之间流动；sidecar 的 stdout/stderr 与 Go 日志不得出现明文或片段（C-3/C-4，只允许 `sha256[:8]`）。
- **对外字段集 / 固定文案 / `priceBasis` / `comparable` 一字不改**（`internal/price/basis.go` 常量表不得动）。
- **PRD 版本号不动**（仍 v1.11）；`SKILL.md` 不动；发现必须动的对外面 ⇒ 先报 PM，别自己改。
- **本轮不触网**：不发真实上游请求、不开真浏览器、不做人工登录、不读真实凭证文件。真实报价验证留给 owner 登录后（item 22 ⑤）。
- 提交落在**新分支** `feature/qunar-list-adapter`（从 `197fc6d` 切出）：先 `git switch -c feature/qunar-list-adapter 197fc6d`，**不要动 feature 分支 HEAD**（另一 worker 的复跑基准钉在 `197fc6d`）。提交用显式路径，禁止 `git add -A`。

【验收命令】（你跑，原样贴回）
```
go build ./... && go vet ./... && gofmt -l .   # 期望零输出
go test ./... -count=1                          # 期望 0 FAIL；顶层 PASS 数 / 子用例数原样贴
```
另：sidecar 离线自检跑一次。

【交付物】代码 + 单测 + `docs/qunar-list-phase1-report.md`（≤400 字：实现了什么、映射表对照、离线验证结果、**仍未验证**的部分）+ `docs/progress-log.md` 追加一条（下一个空号，**只追加、不改旧条**）。

【预算】≤60 次模型调用，输出 ≤1500 字；超了先停下来回报，不要自行扩范围。报告里**回填实际模型调用数 / 工具调用数**（台账 §8.8 第五刀第 3 条）。
