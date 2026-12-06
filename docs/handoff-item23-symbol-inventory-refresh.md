# 刷新 `docs/step1-symbol-inventory.md` 的 §1 符号清单（item 23 第 1 期收尾，小工）

## 背景（PM 已核，不要重挖）

- 仓库 `flight-mcp`，分支 `feature/qunar-list-adapter`，HEAD `109cd34`（父 `24cf5d0`）。
- `docs/step1-symbol-inventory.md` 的 **§1 符号清单**自 2026-12-06 起未刷新：**缺 `internal/sidecar`（Bella sidecar 客户端）与 `internal/qunarlist`（去哪儿列表渠道适配器）两个新包的全部符号**。该文 §6.3 规则 4 要求「符号清单与基准同步前移」。
- §6.2 指针表已随 `24cf5d0` 前移到 **PRD v1.11 / 规格 v1.9**（已正确，**不要动 §6.2**）。
- §6.2 里已注明「§1 相对当前 `internal/**` 已不完整 …… 但 L4 比对只取 §3.1 / §3.3 / §6 / §7.1 / §8 五节、不取 §1 ⇒ 不影响 L4 结论」——本单就是消除这句缺口。

## 必做（**只改一个文件**：`docs/step1-symbol-inventory.md`）

1. **只改 `docs/step1-symbol-inventory.md` 这一个文件**。不得改任何 Go 代码、PRD、规格、`SKILL.md`、台账、报告文件。
2. §1 符号清单按**该文既有格式与既有小节结构**补齐：
   - 新增 `internal/sidecar` 小节：按实际代码列出该包的导出符号（文件 `client.go` / `file.go`）—— 逐个核对签名，**不许凭印象写**。
   - 新增 `internal/qunarlist` 小节：按实际代码列出该包的导出符号（`adapter.go` / `envelope.go` / `request.go` / `parse.go` / `errors.go`）—— 逐个核对签名。
   - 若既有小节里有一处提到 `internal/**` 的清单范围（如「§1 覆盖以下包」），把这两个新包补进去。
   - 每个符号附上 `文件:行号` 位置（按该文既有写法），行号用 `grep -n` 实测，**不许估**。
3. **只补新包，不重排、不改写既有小节**（既有符号位置若因本次新增包而变动则不动；既有小节内容逐字保持）。
4. 完成后在该文 §6.2 的「基线 commit sha」说明里**只把「§1 相对当前 internal/** 已不完整」这句改为已补齐的事实描述**，其余表格、sha、变更记录**逐字不动**；并在该文变更记录里追加一行日期 `2026-12-07`，写明「§1 符号清单补齐 `internal/sidecar` / `internal/qunarlist`；§6.2 指针不变」。
5. 校验：
   - `go build ./...`、`go vet ./...`、`gofmt -l .` ⇒ 零输出（确认没碰代码）。
   - `go test ./... -count=1` ⇒ exit 0、0 FAIL（顶层 PASS ≥ 364 / 子用例 PASS ≥ 172；**不许改任何断言去凑数**）。
   - `git status --porcelain` ⇒ **只有 `docs/step1-symbol-inventory.md` 一个文件**（提交前确认）。
6. 提交：首行写清「docs: 符号清单补齐 internal/sidecar 与 internal/qunarlist」；用**显式路径** `git add docs/step1-symbol-inventory.md`（**禁止 `git add -A`**）；提交在 `feature/qunar-list-adapter` 上，父提交 `109cd34`。
7. 报告追加到 `docs/step1-symbol-inventory-refresh-report.md`（新文件，只讲本次补了什么、逐个符号的行号来源、测试摘要、**实际模型调用次数与工具调用次数**）。

## 预算与纪律

- 模型调用 **≤ 30 次**、工具调用 ≤ 45 次。只读 `internal/sidecar/` 与 `internal/qunarlist/` 两个目录的源码 + `docs/step1-symbol-inventory.md` 的 §1 既有写法，**不要通读 PRD / 规格 / 台账全文**。
- 开工前先 `git log --oneline -1` 确认 HEAD 是 `109cd34`；若已被别人推进，停下回报，不要自行 rebase。
- 本工作树**同一时间只允许一个写入者**；不要覆盖已入库的 `docs/qunar-list-p2-fix-report.md`、`docs/p347-message-cleanup-report.md`。
