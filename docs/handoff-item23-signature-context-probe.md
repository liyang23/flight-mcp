# 派工（只读调查）：`qunar_list` 的签名上下文到底从哪个请求来

**工作树**：`/Users/liyang129/orca/workspaces/flight-mcp/sandperch` —— **只读**。
**不要改任何仓库文件、不要提交**；临时脚本只写 `/tmp` 下。
**目标**：确证「带 `pre` / `csht` / `wps` 签名头的列表请求」在去哪儿 web 端**由哪个页面 / 哪个 URL / 哪组参数 / 什么交互**触发，给出可执行的采集方案建议。

---

## 背景（真机实测事实，不要重复踩）

- sidecar 现在打开 `qunar.LIST_PAGE`（m 站列表页）+ `?dep=&arr=&date=` ⇒ 实测 **`touchInnerList` 请求命中数 = 0**：页面既不发搜索，也不带 `pre` / `csht` / `wps`。
- 该页面落下的是 `ctt_june` / `ctf_june` / `cs_june` / `quinn` 这批 **june 风控 cookie** 家族。
- 另一条已确证缺陷：`lib/browser.js:63` 缺 `await` ⇒ 即使抓到请求，头也恒空（**由另一笔 worker 修，你不用管**；但你的结论要能说明「抓到请求后头确实带签名头」）。
- 上游据此判「上游签名校验失败（signature_failed）」⇒ `qunar_list` 出 0 条报价（item 23 done-means ③ 未达成）。

## 参照材料（读，不要改）

- `scripts/qunar-bella-sidecar/lib/qunar.js`（`LIST_PAGE` / `INNER_LIST_URL` / `pickHeaders` / `staticHeaders`）
- `scripts/qunar-bella-sidecar/lib/browser.js`（当前采集逻辑）
- `reference/python/qunar_flight/qunar_session.py`（Python 参考实现的行为规格）
- `internal/qunarlist/`（当前适配器怎么用 sidecar 的输出）

## 你要交付的结论

1. **候选清单**：逐个试，每个候选报告：是否发出列表类请求、请求 URL 与方法（**只记路径与参数名，不记参数值**）、请求头里**有没有** `pre` / `csht` / `wps`（只记「有 / 无」与头名）、观察到的 cookie **名前缀**（不记值）。
2. **哪个候选能稳定拿到带签名头的请求**，以及触发它所需的页面状态 / 交互（例如：必须先选出发地与目的地再点搜索？必须带某些参数？m 站 `/ncs/page/flightlist` 之外的哪个路径？PC 站是否可行？）。
3. **给 PM 的采集方案建议**（只写方案、不写代码）：sidecar 该打开哪个 URL、带哪些参数、要不要触发一次交互、等哪个请求、头从哪个请求取、`await` 之后怎么用。
4. 若**所有候选都拿不到**签名头 ⇒ 明确结论「web 端签名方案已变」，并列出**新证据**（请求头家族变化、june cookie 的作用、`window.Bella` 的调用点变成什么），供 PM 决定下一步（移植 Python 参考实现 / 找上游新方案 / 暂缓 `qunar_list`）。

## 允许与禁止

- **允许**：Playwright 打开去哪儿页面（**只 GET 页面，不 POST 价格接口**）、观察请求清单与头名；读仓库代码作参照。
- **禁止**：调用价格接口（**不 POST `touchInnerList`**、不跑 `internal/qunarlist` 适配器）；打印 cookie / Bella / `pre` 的明文或片段（只记 `sha256[:8]` 指纹与头名 / cookie 名前缀）；**改仓库任何文件**；提交。
- 每个候选页面最多试 1 次，**页面加载总计 ≤ 15 次**；撞上风控 / 验证码立刻停并如实报。
- 不跑真实上游比价（那是另一轮）。

## 报告

新文件 **`/tmp/item23-signature-context-probe.md`**（放 `/tmp`，**不入库**）。
**必须回填实际模型调用数与工具调用数**（预算 ≤40 模型调用 / ≤60 工具调用）。
