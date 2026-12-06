# resource-share 旧物料与旧分支 · 只读待删清单

> **本轮零删除**：未删任何文件/目录/分支，未改 resource-share 任何内容，未跑其构建/测试。
> 清单交 PM 过目后，下一轮才派删除。真实载荷与凭证（`flight-mcp-archive/`、`resource-share` 内登录态文件）本清单**只提路径，不引内容**。

## 复核方法

- 目录与文件：`git ls-files` + `git status --porcelain -uall`（627 个跟踪文件 + 5 个未跟踪项）逐项过一遍。
- 落点核对：与 flight-mcp 同名文件逐个 `diff`（20 份代码/夹具**逐字节相同**）；文档按 HEAD 版与工作区版**分别**比对。
- 凭证面判定：`resource-share` 侧只做**路径与文件名**层面的检查，未读取 `fliggy-flight/.cache/cookies.json` 内容。

## 清单

| # | resource-share 里的路径 / 分支名 | 类型 | 迁入 flight-mcp 的落点 | 判定 | 依据 |
|---|---|---|---|---|---|
| 1 | `fliggy-flight/README.md`（HEAD 版） | 文件 | `docs/fliggy-domestic-feasibility.md` | 已迁入 | 与 HEAD 版 diff 仅 9 行＝迁移说明头 + 路径改写 |
| 2 | `fliggy-flight/README-international.md`（HEAD 版） | 文件 | `docs/fliggy-international-feasibility.md` | 已迁入 | 与 HEAD 版 diff 仅 4 行＝迁移说明头 |
| 3 | `fliggy-flight/scripts/fliggy_fetch.py` | 文件 | `reference/python/scripts/fliggy_fetch.py` | 已迁入 | 逐字节相同 |
| 4 | `fliggy-flight/scripts/fliggy_intl_calendar.py` | 文件 | `reference/python/scripts/fliggy_intl_calendar.py` | 已迁入 | 逐字节相同 |
| 5 | `qunar-flight/README.md` | 文件 | `reference/python/README.md` | 已迁入 | 主体同；差 58 行＝迁移说明 + 绝对路径改写 + Go 工具名对照 |
| 6 | `qunar-flight/pyproject.toml` | 文件 | `reference/python/pyproject.toml` | 已迁入 | 差 6 行＝`src/` 扁平化后的路径 |
| 7 | `qunar-flight/requirements.txt` | 文件 | `reference/python/requirements.txt` | 已迁入 | 逐字节相同 |
| 8 | `qunar-flight/requirements-dev.txt` | 文件 | `reference/python/requirements-dev.txt` | 已迁入 | 逐字节相同 |
| 9 | `qunar-flight/scripts/qunar_fetch.py` | 文件 | `reference/python/scripts/qunar_fetch.py` | 已迁入 | 逐字节相同 |
| 10 | `qunar-flight/src/qunar_flight/`（`__init__`/`__main__`/`fliggy_client`/`qunar_client`/`qunar_session`/`server`.py） | 目录（6 文件） | `reference/python/qunar_flight/` 同名 6 文件 | 已迁入 | 逐字节相同；参考实现内无明文凭证痕迹 |
| 11 | `qunar-flight/tests/`（`conftest` + `test_fliggy_client`/`test_live`/`test_qunar_client`/`test_qunar_session`/`test_server_tools`.py） | 目录（6 文件） | `reference/python/tests/` 同名 6 文件 | 已迁入 | 逐字节相同 |
| 12 | `qunar-flight/tests/fixtures/`（`fliggy.json`/`qunar.json`） | 目录（2 文件） | `reference/python/tests/fixtures/` 同名 2 文件 | 已迁入 | 逐字节相同（脱敏夹具） |
| 13 | 分支 `feat/qunar-flight-mcp` | 分支 | 提交 `a7a642e`/`aa4f37a` 物料 → `reference/python/` 与 `docs/` | 已迁入 | 两个提交的机票物料已逐文件落点；⚠️ 该分支工作区仍有未提交改动（见 #14），删分支前须先处理工作区 |
| 14 | `fliggy-flight/README.md`、`README-international.md`（**工作区未提交增量**，git status `M`） | 文件（2） | 无 | 未迁入 | 工作区版含 2026-12-05 国际线「淘宝 cookie + 真实浏览器双条件已跑通」结论与 `chrome_cookie_dump.py`/`fliggy_intl_flights.js` 用法；flight-mcp 落点只含 HEAD 版 ⇒ **先回写再删** |
| 15 | `fliggy-flight/scripts/fliggy_intl_flights.js` | 文件 | 无 | 未迁入 | 国际线 Playwright 明细脚本；flight-mcp `scripts/x5/` 是 fzcap 抓包实验另一套，非同一文件 ⇒ 删除前需确认国际线脚本路线是否还要用 |
| 16 | `fliggy-flight/scripts/chrome_cookie_dump.py` | 文件 | 无 | 未迁入 | Chrome cookie 导出脚本，flight-mcp 无对应文件；⚠️ 它是 #23 `cookies.json` 的产出路径，删前须确认不再刷新登录态 |
| 17 | `fliggy-flight/package.json` | 文件 | 无（对照 `scripts/x5/package.json`） | 未迁入 | 声明 `playwright ^1.49.0`；flight-mcp `scripts/x5/package.json` 是 fzcap 自带清单（`^1.65.2`），非同一文件 |
| 18 | `fliggy-flight/.gitignore` | 文件 | 无 | 未迁入 | 仅 4 行忽略规则（`.cache/`、`node_modules/`、`__pycache__/`、`*.pyc`）；flight-mcp 根 `.gitignore` 已覆盖后三者、**未覆盖 `.cache/`** ⇒ 删除前确认是否要在 flight-mcp 侧补规则 |
| 19 | `fliggy-flight/node_modules/` | 目录 | 无 | 未迁入 | playwright 依赖目录，可重装 |
| 20 | `qunar-flight/.venv/` | 目录 | 无 | 未迁入 | 本地虚拟环境，可重建；删后本地跑不了 Python 参考实现 |
| 21 | `qunar-flight/.pytest_cache/` | 目录 | 无 | 未迁入 | 缓存产物，无落点 |
| 22 | `qunar-flight/tests/__pycache__/` | 目录 | 无 | 未迁入 | 字节码缓存，无落点 |
| 23 | `fliggy-flight/.cache/cookies.json` | 文件 | 无 | 不可删 | **明文淘宝/飞猪登录态 cookie（凭证面）**，flight-mcp 无副本 |
| 24 | `fliggy-flight/`（整目录） | 目录 | 见 #1–#4、#14–#19 | 不可删 | 内含 #23 凭证 ⇒ **不可整体删**，只能逐子项处理 |
| 25 | `qunar-flight/docs/qunar-login-session.md` | 文件 | `docs/qunar-login-session.md`（正文已落点，JSESSIONID 已脱敏） | 不可删 | 原文含**明文 JSESSIONID 登录态**；删除前须确认原始值另有归档（`flight-mcp-archive/` 存有 `qn_profile-2026-12-05/` 等登录态素材，是否含同一值**未核**） |
| 26 | `qunar-flight/docs/qunar-flight-feasibility.md` | 文件 | `docs/qunar-flight-feasibility.md`（正文已落点，piccolo/shirley 已脱敏） | 不可删 | 原文含**真实请求载荷与可复用会话取值**；原始抓包按迁移说明只在 `flight-mcp-archive/` |
| 27 | `qunar-flight/`（整目录） | 目录 | 见 #5–#12、#20–#22、#25–#26 | 不可删 | 内含 #25/#26 凭证面 ⇒ **不可整体删**，只能逐子项处理 |
| 28 | `miniprogram/` | 目录 | 无 | 不可删 | 分时共享小程序原型，非机票物料（别误伤共享资源） |
| 29 | `xianyu/` | 目录 | 无 | 不可删 | 闲鱼参考截图，非机票物料 |
| 30 | `scripts/`（顶层，含 `__pycache__/`） | 目录 | 无 | 不可删 | 小程序取色/节奏/扫描脚本，非机票物料 |
| 31 | `docs/brainstorms/2026-12-04-001-timeshare-space-marketplace-requirements.md` | 文件 | 无 | 不可删 | 分时共享需求 brainstorm，非机票物料 |
| 32 | `.claude/` | 目录 | 无 | 不可删 | 共享工作区配置/技能，非机票物料 |
| 33 | `node_modules/`（顶层） | 目录 | 无 | 不可删 | 小程序依赖，非机票物料 |
| 34 | `README.md`、`CHANGELOG.md`、`CLAUDE.md`、`.gitignore`（顶层） | 文件（4） | 无 | 不可删 | 顶层 0 处机票字样，属分时共享仓库本体 |
| 35 | `package.json`、`package-lock.json`、`project.config.json`（顶层） | 文件（3） | 无 | 不可删 | 小程序工程配置，非机票物料 |
| 36 | 分支 `feat/timeshare-prototype` | 分支 | 无 | 不可删 | 分时共享原型分支，非机票物料；`feat/qunar-flight-mcp` 即在它之上多 2 个机票提交 |

## 口径小结

- **已迁入 13 条**（#1–#13）：删除即无信息损失；#13 分支的**工作区未提交改动**须先落点（见 #14）。
- **未迁入 9 条**（#14–#22）：**#14 是真增量，先回写 flight-mcp 再删**；#15/#16 是国际线路线的唯一可用脚本与凭证产出路径，删前需 PM 确认；#17–#22 是依赖/缓存类。
- **不可删 14 条**（#23–#36）：#23、#25、#26 三条含凭证/登录态/真实载荷；#24、#27 两个整目录因内含凭证**不可整体删**；其余 9 条是非机票物料（分时共享本体）。
- 本清单不含凭证内容，引用 `flight-mcp-archive/` 仅到路径一级。
