# 派工 spec：resource-share 清理 **删除轮次**（item 1 done-means ③，清单已由 PM 过目）

> 清单：`docs/resource-share-cleanup-list.md`（36 条，本轮**只删清单里 PM 点名的项**）。
> **本轮允许删除**，但**凭证面一律不删**，**非机票物料一律不动**。

## 一、PM 裁定（照做，不要自行扩大范围）

**A. 先迁/先回写，再删（#14、#15、#16、#17）**

| # | 处置 | 动作 |
|---|---|---|
| #14 | **回写** | 两份飞猪 README 的**工作区未提交增量**（2026-12-05 国际线「淘宝 cookie + 真实浏览器双条件已跑通」结论 + `chrome_cookie_dump.py` / `fliggy_intl_flights.js` 用法）**回写进 flight-mcp**：落到 `docs/fliggy-international-feasibility.md`（对应 #2 的落点）末尾或就近合适位置，**标明来源是 resource-share 工作区未提交增量、日期 2026-12-05**。**回写内容要与原文一致，不改写结论、不加新结论。** |
| #15 | **迁入** | `fliggy-flight/scripts/fliggy_intl_flights.js` → flight-mcp 的**国际线二期**素材目录（与 `scripts/x5/` 那套 fzcap 抓包实验**不要混在一起**，另起一个能看懂的目录名） |
| #16 | **迁入** | `fliggy-flight/scripts/chrome_cookie_dump.py` → 同上目录 |
| #17 | **迁入** | `fliggy-flight/package.json` → 与 #15/#16 同目录（它是 #15 的 playwright 依赖清单），**依赖版本原样保留** |

- 迁移 = **复制**（原文件在 resource-share 侧随后删掉），**不是移动**。
- 迁入的三个文件**不改动内容**；在 flight-mcp 侧补一行说明：这些是国际线二期（Playwright/真实浏览器）素材，**当前首批不用**。
- flight-mcp 根 `.gitignore` **补一条 `.cache/`**（对应 #18 的规则，flight-mcp 原来没覆盖）。

**B. 直接删（#1–#12、#18、#19、#20、#21、#22）**

- #1 `fliggy-flight/README.md`（HEAD 版）、#2 `fliggy-flight/README-international.md`（HEAD 版）、#3 `fliggy-flight/scripts/fliggy_fetch.py`、#4 `fliggy-flight/scripts/fliggy_intl_calendar.py`。
- #5 `qunar-flight/README.md`、#6 `qunar-flight/pyproject.toml`、#7 `qunar-flight/requirements.txt`、#8 `qunar-flight/requirements-dev.txt`、#9 `qunar-flight/scripts/qunar_fetch.py`、#10 `qunar-flight/src/qunar_flight/`、#11 `qunar-flight/tests/`、#12 `qunar-flight/tests/fixtures/`。
- #18 `fliggy-flight/.gitignore`（规则已补进 flight-mcp 后删）、#19 `fliggy-flight/node_modules/`、#20 `qunar-flight/.venv/`、#21 `qunar-flight/.pytest_cache/`、#22 `qunar-flight/tests/__pycache__/`。

**C. 保留，不删（#23、#25、#26）—— 凭证 / 登录态 / 真实载荷面**

`fliggy-flight/.cache/cookies.json`、`qunar-flight/docs/qunar-login-session.md`、`qunar-flight/docs/qunar-flight-feasibility.md`。
**理由**：删凭证不是 PM 的权限，等 owner 明确。**这三个文件一个字都不许改**，只保留原样。

**D. 完全不动（#24、#27 两个整目录、#28–#36）**

`miniprogram/`、`xianyu/`、顶层 `scripts/`、`docs/brainstorms/`、`.claude/`、顶层 `node_modules/`、顶层 `README.md`/`CHANGELOG.md`/`CLAUDE.md`/`.gitignore`、顶层 `package.json`/`package-lock.json`/`project.config.json`、分支 `feat/timeshare-prototype`。

**E. 分支（#13）**

`feat/qunar-flight-mcp` —— **在 A 段回写完成并核对无误之后**再删：
1. 先看 resource-share 工作区当前在哪个分支、有哪些未提交改动，**如实回报**。
2. **除 #14 那两份 README 外，不许丢弃任何未提交改动**；#14 的改动只有在 A 段回写**已落库并核对过**之后，才允许 `git checkout -- <那两个文件>` 丢弃。
3. 切分支用 `git switch`，**不许 `git checkout -f` / `git reset --hard`**。
4. 删分支先试 `git branch -d feat/qunar-flight-mcp`；若因「未合并」被拒，**回报 PM**，由 PM 决定要不要 `-D`（**不要自行 -D**）。

## 二、纪律

- **resource-share 侧**：只删 B 段点名的路径（逐个绝对路径），**不许用通配符批量删**（`rm -rf` 只允许用在 B 段明确列出的目录上）；删完 `git status` 确认**没有多删**；提交时**只用显式路径**（`git add <具体路径>` / `git rm --cached` 视情况），**禁止 `git add -A` / `git add .`**；**不要提交任何原本就存在的未提交改动**（只提你这次删的/迁的）。
- **flight-mcp 侧**：只改 `docs/fliggy-international-feasibility.md`、新建的国际线素材目录、`.gitignore`；提交用显式路径，**禁止 `git add -A`**；**不改** PRD / skill 规格 / `skills/**` / `reference/**` / `internal/**` / 台账。
- **不读、不引**任何凭证内容（`cookies.json`、JSESSIONID、真实载荷正文）；文档里只写路径。
- **不碰** `/Users/liyang129/code/flight-mcp-archive/`（只可提路径）。
- 命令收窄：`ls` / `find -maxdepth` / `grep -n -m 20`；`Read` 带 `offset`/`limit`；**不跑** resource-share 的构建/测试。
- **【预算】≤40 次模型调用，输出 ≤1200 字**；上下文 >90k 或轮次 >40 ⇒ 停下来回报。

## 三、回报

一行结论：A 段回写/迁移落在哪些路径 + B 段实际删了几条 + 哪些没删成及原因 + resource-share 提交 sha + flight-mcp 提交 sha。
