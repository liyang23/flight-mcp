# 派工 spec：qunar_list 直连 + CDP 登录 —— 动手前缺口盘点（只读）

> 新 item 目标：owner 已拍板推进 —— 让**首批三个渠道真跑起来**。首批集合 = `qunar_lowprice` + `qunar_list` + `fliggy_domestic`；当前 `qunar_lowprice` / `fliggy_domestic` 已有直连并跑通，`qunar_list` **无直连**（去哪儿登录态列表接口属 B 类鉴权渠道），`reauth_channel` 目前**只做入参校验**（CDP 登录属 Step 7，本批未做）。
> **本轮 = 只读盘点，不写实现。** 目的是把「还差哪几块、缺什么、依赖 owner 做什么」一次说清，再据此写实施 spec。

## 一、盘点范围（三块）

1. **`reauth_channel`（PRD §4.8）**
   - 当前实现到哪一步（预期只有入参校验）—— 给**文件:行号**证据。
   - 逐条对照 PRD §4.8 的要求（入参、行为、返回结构、错误语义、skill 调用场景），列成 **已有 / 缺 / PRD 未覆盖** 三档清单。
   - 对照 PRD §3.7（凭证存放：仓库外、`0600`、不留明文入库）核对现状。
2. **`qunar_list` 适配器**
   - PRD / skill 规格里 qunar_list 的上游接口、鉴权方式、返回字段要求（去哪儿登录态列表接口）。
   - `internal/channel/qunar` 现状：是否已有任何 list 查询实现；缺什么（请求构造、cookie 注入、解析、错误映射 → `errorType`）。
   - 与 `qunar_lowprice` 的复用点（同一个 `http`/`cache`/限流设施？）—— 指出能复用与必须新写的分界。
3. **凭证面边界**
   - 凭证该落在哪：PRD §3.7 的口径 vs 仓库外归档目录 `/Users/liyang129/code/flight-mcp-archive/` 现状。
   - `.gitignore` 是否覆盖凭证面路径；`git status` 是否干净。
   - **不得读取或打印任何真实 cookie / session 明文**：只报**存在性、字节长度、sha256 前 8 位指纹**。

## 二、产出物（唯一一个新增文件）

`docs/qunar-list-cdp-gap.md`（**按显式路径提交**，只提交这一个文件），结构：

1. **一句话结论**：离「首批三渠道全跑通」还差哪几块。
2. **三块缺口清单**：每条给「现状证据（文件:行号）/ 缺什么 / 依赖 owner 的动作 / 风险」。
3. **实施分期建议**：2–3 期，每期一个可验收的小步，每期给**验收命令**与 **done-means 草案**（可直接抄进 item）。
4. **需要 owner 做的动作清单**：写成可执行步骤（浏览器在哪登录、CDP 端口怎么开、账号是否需要 owner 自己登等）。
5. 结尾明确写：**本轮未改动任何实现代码**。

## 三、纪律（硬要求）

- **不改**：`internal/**`、`docs/spec/**`、PRD、`docs/progress-log.md`、`README.md`、`reference/**` —— 只读；发现不一致**写进报告**，不自行改。
- 提交**只允许这一个新文件**，用显式路径（`git add docs/qunar-list-cdp-gap.md`）；**禁止 `git add -A` / `git add .`**。
- **不打印凭证明文**（不 `cat` / 不 `head` 任何 cookie、session、profile 文件）。
- **不触网**：不真请求去哪儿上游，不开浏览器，不跑 `scripts/smoke-live.sh`。
- `Read` 带 `offset`/`limit`；`grep -n -m 20`；看 diff 用 `git show --stat`；**不整篇读长文件进上下文**。
- **【预算】≤40 次模型调用，输出 ≤1200 字**；上下文 >90k 或轮次 >40 ⇒ **停下来回报**，不自行扩范围。
- **回一行结论即可**：三块缺口各几句 + 建议分几期 + 需要 owner 做什么。
