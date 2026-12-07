# 派工：修 `qunar_list` 价格取值缺口（顶层两级回退 + 嵌套兜底）—— 为第 4 轮真机「一次跑批同时出答案」铺路

**背景（事实链，不猜）**

1. 第 3 轮真机验证（报告 `docs/handoff-item23-live-verify-round3-report.md`）：`qunar_list` 渠道 **succeeded**、上游 **`code=0`**、`channelsFailed=[]`，但 **0 条报价** ⇒ 登录态与签名两道卡点已越过，卡在**解析**。
2. 离线只读调查（`ctx_3ee6a6cd65d0`，报告 `/tmp/fm-item23-parse-probe/report.md`，554 行，**不入库**）：候选 **(b) 结构不符** 与 **(c) 价格字段名不是 `price`** **离线都不能判定**，但 **(c) 权重最高** —— 同体系飞猪真实载荷里价格在**嵌套 `cabin.price`**，且仓库内已有实证表明台账会写错层级（`docs/fliggy-parse-offline-analysis.md:135`）；**(b) 与 (c) 对外完全同形**（`ok=true` / 无 `errorType` / `quotes=[]` / `dataEmpty=true`）⇒ 只能靠**结构采样**区分；**(a) 上游无航班** 有较强反证（同批次同日期同航线，`qunar_lowprice` 出 1 条、`fliggy_domestic` 出 29 条）。
3. 离线调查同时确证了一条**与 (b)/(c) 判定无关的确定缺陷**（本轮任务）：
   - 本仓 `internal/qunarlist/parse.go:118` 价格只取 `item["price"]` **单字段名、零回退、零嵌套兜底**，且 `jsonNumber` 的第二返回值被丢弃（分不清「缺键」与「非数字」）；
   - 同体系兄弟渠道 `internal/channel/fliggy/search.go:344-349` 是 `fallbackPrice(raw.Cabin)` = **两级回退 + 嵌套兜底**；
   - ⇒ **这条无论下一轮判定是 (b) 还是 (c) 都成立，且可离线确证** ⇒ 独立立项。
4. 官方参考实现（`reference/python/qunar_flight/qunar_session.py:320` / `:442`）与本仓**键名零差异**（它也只认 `data.flights` / `price`），且**它自身也从未在登录态下拿到过完整 flights** ⇒ 它的键名**没有实测背书**，不能当权威源。

**本轮任务（单件事）**：把 `qunar_list` 的价格取值补成与飞猪同形的**两级回退 + 嵌套兜底**，并让**价格来源可观测**，以便第 4 轮真机**一次跑批**同时得到「修复效果」与「12 项结构采样」（三候选互斥判定）。

**硬边界**

- **零触网、零登录、零上游请求**；**不读** `/tmp/fm-login3/**`、`~/.config/flight-mcp/**` 任何凭证文件；不启动浏览器。
- **不改**：对外字段集 / 固定文案 / `priceBasis` / `comparable` / PRD / 规格 / `SKILL.md` / 用例集 / 符号清单 / 台账 / **任何版本号**。
- **不改** `extractFlights` 的键名集合（仍只认 `data.flights` / `data.flight`）—— 真实键名由第 4 轮采样给出，**本轮不猜**。
- **不改**「价格缺失/非正 ⇒ 该条按 `ErrNoData` 丢弃」的既有行为（价格取不到仍等于「这一程没报价」）。
- 只改 `internal/qunarlist/` 下的文件（`internal/channel/fliggy/` **只读参考，不改**）；**提交必须用显式路径 `git add` + `git commit -- <path>`，禁止 `git add -A`**。
- 报告落 **`/tmp/fm-item23-price-fallback/report.md`（不入库）**，由 PM 决定是否入库。
- 开工先 `git log -1` **对齐当前父提交**（期间可能有并发 worker 推进 HEAD；**不要 rebase、不要回退**）。

## 具体改法（已定，不要自行发散）

1. **顶层两级回退**：条目顶层 `price` → 顶层 `ticketPrice`（**与飞猪同序**，取第一个能解析成数字的）。
2. **嵌套兜底**：当顶层两个键都取不到时，在条目**一级子键里所有「对象型」子键**中精确匹配 `price` / `ticketPrice`；**候选块顺序固定**：`cabin` → `priceInfo` → `priceDetail` → 其余对象型子键按**字典序**。
3. **只精确匹配这两个键名**：`buildPrice` / `totalPrice` / `lowestPrice` / `salePrice` **一律不得**取（避免把建造价或含税/其它价误当对外价；飞猪侧 `buildPrice` 是独立字段、不参与排序）。
4. **价格来源必须可观测（内部结构，不新增对外字段）**：来源取值形如 `top.price` / `top.ticketPrice` / `nested.<block>.price` / `nested.<block>.ticketPrice` / `missing`。
   - **自查**：这个来源字段**不得**出现在任何对外 JSON 出参里（出参字段集一字不变）—— 用 `git diff` + 对外出参结构自查证明。
   - 报告里**只写来源路径与「数值是否 > 0」**，不写价格数字本身（真机轮的价格会进对外报价，那是另一层的口径；**本轮零触网，没有任何真实价格**）。
5. **缺失与非法要分得开**：现在 `jsonNumber` 的失败被丢弃 ⇒ 改成能区分「键不存在」与「键存在但非数字」，来源分别记 `missing` 与 `invalid`（**新增一个来源取值不违反边界**，仍是对外不可见的内部量）。

## 测试要求

- 新增单测**至少覆盖 5 种情形**：① 顶层 `price` 命中；② 顶层无 `price` 但有 `ticketPrice` 命中；③ 顶层无、嵌套 `cabin.price` 命中；④ 嵌套里只有 `buildPrice`（**不得**被取 ⇒ 仍按无价丢弃）；⑤ 顶层与嵌套都无 ⇒ 按既有「无价丢弃」行为。
- **既有断言一条未删、未改**（只允许新增）。
- `gofmt -l .` / `go build ./...` / `go vet ./...` **零输出**；`go test ./... -count=1` **0 FAIL**，并报出**顶层用例数 + 子用例数**（与基线对比：顶层 391 / 子用例 567）。
- 若新增用例需要**本地夹具**：用**手写的最小 JSON 字面量**（**不得**用真实上游响应体、不得从任何真实抓包文件复制）。

## 做完回我一条

① 改了哪些文件与行（逐字 diff 摘要 + `git diff --stat`）；② 5 种情形的单测结论；③ 四条命令的输出；④ **「对外字段集 / 文案 / 版本号零改动」的证据**（怎么自查的）；⑤ **实测调用数**（模型 / 工具）；⑥ 偏离登记与未确证项。
