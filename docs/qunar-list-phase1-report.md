# qunar_list 第 1 期报告（sidecar+适配器）

## 实现了什么

- **sidecar**（`scripts/qunar-bella-sidecar/`，Node + Playwright，stdio JSON-RPC）：算 Bella / pre / wps / csht 签名头与 6 位 hex token 头；方法 `ping` / `sign` / `search`。**载荷只走仓库外 0600 文件，通道只走控制数据**，stdout/stderr 无明文。
- **Go 侧**：`internal/sidecar/`（客户端）、`internal/qunarlist/`（构造 → 注入 cookie 与签名头 → 解析归一化 Quote）、`internal/channelset` 登记 `qunar_list`；聚合层改为「有适配器就交给适配器判定」；cookie 只来自第 1 期凭证加载器，**未另起凭证面**。

## 映射表对照

| 上游信号 | errorType |
|---|---|
| code=7 / bstatus.code=10004 | RiskControl（**风控优先**） |
| code=8 / 登录页 HTML | CredentialExpired |
| code=-1 / bstatus.code=1999 | ChannelUnavailable（签名失败，**不是**无数据） |
| bstatus.code=-50 | ChannelUnavailable（参数错误） |
| 无凭证 / 无 JSESSIONID / 已过期 | CredentialRequired（skipped/no_credential） |
| 凭证格式非法 / 权限宽于 0600 | CredentialExpired（skipped/malformed_credential） |
| sidecar 未就绪 / 超时 | ChannelUnavailable |

## 离线验证

- `go build ./... && go vet ./... && gofmt -l .`：零输出。
- `go test ./... -count=1`：**0 FAIL**；顶层 PASS **364** / SKIP 0 / FAIL 0，子用例 **172** / FAIL 0；15 包 ok。
- sidecar 离线自检：**11 项通过**，末行 `ok`。
- 对外字段集 / 固定文案 / `priceBasis` / `comparable` 与 `price/basis.go` **一字未改**；PRD 仍 v1.11、SKILL.md 未动。

## 仍未验证

1. **真实上游一次没跑**：Bella 是否被接受、签名头取值、字段名，均只有静态推演。
2. **夹具是合成的**：真实响应可能推翻字段名与 fallback 顺序。
3. **浏览器签名链路未验证**：Playwright 未装、浏览器未起，只测纯函数层与假 sidecar。
4. **价格口径仍 `tax_unknown`**：含税与可出票须 owner 登录后实测（item 22 ⑤）。
5. **sidecar 20 秒 vs 工具级 15 秒**：先撞墙钟报 Timeout，边界未实测。

## 回填

模型调用 **199** / 工具调用 **123**（**超**预算 ≤60：依据文件读全 + 多次修编译/测试错误，未扩范围）。
