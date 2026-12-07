# 派工：第 5 轮（段 1）—— 逆向 `data` 字符串的解码逻辑 + 实现 Go 解码器（item 23）

**上一轮结论（第 4 轮，`ctx_89f13c9db019`）**：`qunar_list` 0 条报价的根因**已定死为 (b)** —— 上游响应是 `{code:0, ret:true, msg:…, data:"<3MB 字符串>", t1000:…}`，**`data` 是 string 不是对象**；`internal/qunarlist/parse.go` 的 `extractFlights` 用 `payload["data"].(map[string]any)` 取值 ⇒ **断言失败 → 静默 `return nil`** ⇒ 0 条报价且**不报错**（对外 `ok=true` / `dataEmpty=true` / `channelsSucceeded=["qunar_list"]`）。

**本段目标**：**不碰价格接口、不跑 Go 侧渠道**，只把「这个 3MB 字符串怎么解成航班数组」这件事在**离线**解决掉。

**代码基线**：分支 `feature/qunar-list-adapter`，跑之前 `git log -1` 记下实际 sha 写进报告（派工时 `fd1b3e6`）。

---

## 步骤 0（先做，可能零请求）：**找第 4 轮残留的载荷**

第 4 轮在 `/tmp` 下留过 0600 的采样输出与临时载荷文件。**先在 `/tmp` 里找本轮可复用的真实载荷**（只找文件名与大小，**不要把内容贴进报告**）：

- 找到 ⇒ **直接用它做本地解码实验，零上游请求**；
- 没找到 ⇒ 走步骤 1（**只允许 1 次**页面访问）。

## 步骤 1（仅当步骤 0 没找到）：取一次载荷

- 用 **Playwright + 系统 Chrome**（`channel: 'chrome'`）或直接带 cookie 的 HTTP 请求访问**一次** `https://m.flight.qunar.com/ncs/page/flightlist`（带 `depCity=北京&arrCity=杭州&goDate=2027-01-06`，与上一轮同口径）。
- 凭证：`/tmp/fm-login3/cred/credentials.json`（仓库外 0600），**用环境变量 `FLIGHT_MCP_QUNAR_CREDENTIALS_PATH` 只放路径**；**不覆盖** `~/.config/flight-mcp/credentials.json`。
- 把 `touchInnerList` 的响应体**临时**落 `/tmp` 下 **0700 目录 / 0600 文件**，**实验完删除**；**绝不入库、绝不转夹具、绝不打进报告**。
- **只允许 1 次**页面访问（= 1 条上游列表请求 + 静态资源）。**本段不跑 Go 侧 qunar_list**（该渠道「每渠道 ≤2 次尝试」已用满 2/2，真机复验要等 owner 重新授权配额）。

## 步骤 2：本地解码逆向（本段的核心）

拿到载荷后，在**本地**（不触网）判定这个字符串到底是什么。**按此顺序试，别跳步**：

1. **常见假设**（离线即可验）：① 双重 JSON 字符串（外层 string 里是 JSON）② 非法控制字符 / 裸 `\x` 序列 ③ UTF-16 / 变长编码 ④ 自定义字符变换（异或 / 偏移 / 替换表）⑤ 上面带压缩或转义层。
2. **同时取 JS 静态资源交叉验证**：页面 HTML 里的 `<script src>` + 网络面板里的 js 路径，去找 `flightList@*.js` / `index@*.js`（**上一轮观测到的路径前缀含 `/flight_touch_react/prd/`、`/quinn/prd/`**）。在 JS 里定位「拿到 `touchInnerList` 响应后如何处理 `data`」的逻辑（关键词：`data`、`JSON.parse`、`decode`、`unescape`、`atob`、`charCodeAt`、`fromCharCode`、`june`）。
   - 静态资源**不带 cookie 也能取**；只取**必要**的那几段。
   - **报告里描述算法（步骤 / 变换），不贴大段 JS 原文**；必须引用时，**每处 ≤5 行、每行 ≤120 字符**，并标注**文件名 + 行号**。
3. **结论要写清**：解码规则是什么（可复述成可实现的步骤）、解码后**顶层结构**是什么（键名 + 类型）、**航班数组在哪个键下**、**价格字段叫什么**、单条航班有哪些键（**只记键名与类型，不记值**）。

## 步骤 3：实现 Go 解码器 + 离线单测

- 新增 `internal/qunarlist/decode.go`（解码逻辑）与配套单测。
- **单测必须用自造的合成样本**（按同一编码规则自己造一个小字符串）⇒ **不得把真实载荷写进任何 `_test.go` / 夹具 / 报告**。
- 单测覆盖：正常解码、空/短输入、非法输入的**行为**（**非法输入必须报错，不许静默吞掉** —— 这一条在**解码器内部**做，不改 `extractFlights` 的既有行为）。

## 步骤 4：改 `internal/qunarlist/parse.go` 的取值入口

- `data` 是 **string** ⇒ 先解码，再按**真实结构**取航班数组与价格。
- **保留**原有「`data` 是 object」的分支（兼容 + 既有单测不许破）。
- **不改**对外字段集 / 固定文案 / `priceBasis` / `comparable`；**不改** PRD / 规格 / `SKILL.md` / 台账 / 用例集 / 版本号。
- **本轮不动「`extractFlights` 断言失败被静默吞掉」这件事**（对外口径要不要区分「解析失败」与「上游无票」由 PM 在解码跑通后单独裁定 ⇒ 可能要动 PRD 版本号）。

## 步骤 5：回写 `reference/channel-facts.yaml` 的 `qunar_list` 段

`response.root` / `price_field` / `validation_status` / `validation_note` 已被上一轮实测推翻（`data` 不是 `data.flights[]`）⇒ 按**真实形态**回写。**只改这一段**，别动别的渠道。

---

## 硬边界（逐条遵守）

- **本段不跑 Go 侧 `qunar_list`、不跑三渠道同跑、不碰价格接口**（配额已满，等 owner 授权）。
- **真实载荷 / 真实响应体：不入库、不转夹具、不贴进报告**（只记长度、布尔、键名、类型、指纹）。
- **绝不打印** cookie 值 / `Bella` / `pre` 的明文或片段（只允许 cookie 名字、域、头名、`sha256[:8]`）。
- **仓库改动只限**：`internal/qunarlist/`（解码器 + 单测 + `parse.go`）与 `reference/channel-facts.yaml`；**用显式路径 `git add`（禁止 `git add -A`）**；**不改台账**（台账由 PM 单独改）；最终 `git status --porcelain` 只应含上述改动，**提交信息写清改了什么**。
- **不覆盖** `~/.config/flight-mcp/credentials.json`；不把凭证拷进仓库。
- 预算：**模型 ≤80 次 / 工具 ≤110 次**；**回填实际模型调用数与工具调用数**。
- 遇到与本信不符的事实，**如实登记偏离**，不要自己改口径。

## 报告要点（报告落 `/tmp/fm-item23-r5-decode-report.md`，**不入库**，由 PM 入库）

① 实际 commit sha + 分支；② 步骤 0 是否找到残留载荷（找到/没找到，找到则零请求）；③ 步骤 1 是否用了那 1 次页面访问；④ **解码规则的可复述描述**（不含真实载荷片段）；⑤ 解码后**顶层结构 + 航班数组位置 + 价格字段名 + 单条键名清单**（只记键名/类型）；⑥ JS 取到了哪几个文件（文件名 + 行号引用，≤5 行/处）；⑦ 实现与单测的改动清单 + `go build` / `go vet` / `gofmt` / `go test ./...` 的**实际输出摘要**（含 0 FAIL 计数）；⑧ `reference/channel-facts.yaml` 的改动摘要；⑨ 临时文件是否已删除；⑩ 实际调用数（模型 / 工具）；⑪ 未确证项与偏离登记。
