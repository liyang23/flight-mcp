"""去哪儿登录态完整列表客户端（C 路线）。

去哪儿列表接口 ``/flight/api/touchInnerList`` 需要：
1. ``Bella`` 风控签名（依赖浏览器环境指纹 + 自研加密）
2. ``pre`` 请求头（来自 ``window._pt_``）
3. **有效登录态**（手机号 + 短信验证码 + 滑块验证，见
   ``docs/qunar-login-session.md``）

签名无法用纯 Python 复现（``enhanceBase`` / ``nonSecure`` / ``buildBParam``
是自研加密模块），因此本模块采用**浏览器作为签名 oracle**：
在 Playwright 页面上下文里调用 ``window.Bella(body)`` 拿签名，
再用标准库发请求。

依赖：``playwright``（可选，仅在启用去哪儿列表能力时需要）。

会话管理：
* ``user_data_dir`` 持久化浏览器 profile，登录一次即可长期复用
* 登录由用户在弹出的浏览器窗口手动完成（滑块 + 短信验证码）
* 首次使用需调用 :meth:`QunarSession.ensure_login` 打开登录窗口
"""
from __future__ import annotations

import json
import time
import urllib.error
import urllib.request
from dataclasses import dataclass, field
from pathlib import Path
from typing import Any

INNER_LIST_URL = "https://m.flight.qunar.com/flight/api/touchInnerList"
LIST_PAGE = (
    "https://m.flight.qunar.com/ncs/page/flightlist"
    "?depCity={dep}&arrCity={arr}&goDate={date}&from=touch_index_search"
)
LOGIN_PAGE = "https://user.qunar.com/mobile/login.jsp"

DEFAULT_UA = (
    "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 "
    "(KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36"
)


class SessionError(RuntimeError):
    """去哪儿登录态会话错误。"""


class LoginRequired(SessionError):
    """需要人工完成登录（滑块 + 短信验证码）。"""


@dataclass
class QunarFlight:
    """去哪儿列表接口返回的一条航班（已归一化）。"""

    flight_no: str | None = None
    airline: str | None = None
    dep_airport: str | None = None
    dep_terminal: str | None = None
    dep_time: str | None = None
    arr_airport: str | None = None
    arr_terminal: str | None = None
    arr_time: str | None = None
    duration: str | None = None
    stops: str | None = None
    aircraft: str | None = None
    price: int | None = None
    raw: dict = field(default_factory=dict)

    def as_dict(self) -> dict:
        return {
            "flightNo": self.flight_no,
            "airline": self.airline,
            "depAirport": self.dep_airport,
            "depTerminal": self.dep_terminal,
            "depTime": self.dep_time,
            "arrAirport": self.arr_airport,
            "arrTerminal": self.arr_terminal,
            "arrTime": self.arr_time,
            "duration": self.duration,
            "stops": self.stops,
            "aircraft": self.aircraft,
            "price": self.price,
        }


@dataclass
class QunarListResult:
    """一次列表查询的结果与诊断信息。"""

    code: int | None = None
    ret: bool = False
    msg: str | None = None
    flights: list[QunarFlight] = field(default_factory=list)

    @property
    def ok(self) -> bool:
        return self.code == 0 and self.ret


class QunarSession:
    """去哪儿登录态会话。

    典型用法::

        session = QunarSession()
        result = session.search_flights("北京", "杭州", "2026-12-20")
        if not result.ok:
            session.ensure_login()   # 弹出浏览器让用户登录
            result = session.search_flights("北京", "杭州", "2026-12-20")
    """

    def __init__(
        self,
        user_data_dir: str | Path = "~/.qunar-flight/profile",
        headless: bool = False,
        timeout: float = 30.0,
        user_agent: str = DEFAULT_UA,
        channel: str = "chrome",
    ):
        """
        :param user_data_dir: 浏览器 profile 持久化目录（存登录态 cookie）
        :param headless: 是否无头模式。登录必须 headed（需要人工拖滑块）
        :param timeout: HTTP 请求超时秒数
        :param user_agent: 请求 UA
        :param channel: Playwright 浏览器通道（默认用本机 Chrome）
        """
        self.user_data_dir = Path(user_data_dir).expanduser()
        self.headless = headless
        self.timeout = timeout
        self.user_agent = user_agent
        self.channel = channel
        self._playwright = None
        self._context = None
        self._page = None

    # ------------------------------------------------------------------ #
    # 浏览器生命周期
    # ------------------------------------------------------------------ #

    def _ensure_browser(self):
        """确保 Playwright 上下文可用，惰性创建。"""
        if self._context is not None:
            return self._context
        try:
            from playwright.sync_api import sync_playwright
        except ImportError as exc:
            raise SessionError(
                "启用去哪儿列表能力需要 playwright："
                "pip install playwright && playwright install chrome"
            ) from exc

        self.user_data_dir.mkdir(parents=True, exist_ok=True)
        self._playwright = sync_playwright().start()
        try:
            self._context = self._playwright.chromium.launch_persistent_context(
                str(self.user_data_dir),
                headless=self.headless,
                channel=self.channel,
                args=["--no-sandbox",
                      "--disable-blink-features=AutomationControlled"],
                user_agent=self.user_agent,
                viewport={"width": 1200, "height": 900},
                locale="zh-CN",
            )
        except Exception as exc:
            self._playwright.stop()
            self._playwright = None
            raise SessionError(f"启动浏览器失败: {exc}") from exc
        return self._context

    def close(self) -> None:
        """关闭浏览器，释放资源。"""
        if self._context is not None:
            try:
                self._context.close()
            finally:
                self._context = None
        if self._playwright is not None:
            try:
                self._playwright.stop()
            finally:
                self._playwright = None

    def __enter__(self) -> "QunarSession":
        return self

    def __exit__(self, *exc_info) -> None:
        self.close()

    def _ensure_page(self):
        context = self._ensure_browser()
        if self._page is None or self._page.is_closed():
            self._page = context.pages[0] if context.pages else context.new_page()
        return self._page

    # ------------------------------------------------------------------ #
    # 登录
    # ------------------------------------------------------------------ #

    def ensure_login(self, dep: str = "北京", arr: str = "杭州",
                     date: str = "2026-12-20", timeout: float = 300.0) -> bool:
        """打开浏览器引导用户完成登录。

        流程：列表页 → 点击「登录/注册」→ 手机号 → 拖滑块 → 填短信验证码 → 登录。
        登录态通过 ``user_data_dir`` 持久化，后续调用自动复用。

        :return: 是否检测到已登录状态
        """
        page = self._ensure_page()
        if self.headless:
            raise LoginRequired(
                "无头模式无法完成滑块验证，请以 headed 模式调用 ensure_login()")

        url = LIST_PAGE.format(dep=_urlquote(dep), arr=_urlquote(arr),
                               date=date)
        page.goto(url, wait_until="domcontentloaded", timeout=90000)
        page.wait_for_timeout(4000)

        if self.has_valid_session():
            print("[去哪儿登录] 已有有效登录态，跳过登录", flush=True)
            return True

        # 点击登录入口
        for selector in ("text=登录/注册", "text=登录"):
            try:
                element = page.locator(selector).first
                if element.count() and element.is_visible():
                    element.click(timeout=4000)
                    break
            except Exception:
                continue

        print(
            "\n[去哪儿登录] 请在弹出的浏览器窗口中完成：\n"
            "  1. 点击『获取验证码』并拖动滑块\n"
            "  2. 输入手机收到的短信验证码\n"
            "  3. 登录成功后本窗口会自动继续\n"
            f"  超时 {timeout:.0f}s\n",
            flush=True,
        )

        deadline = time.monotonic() + timeout
        while time.monotonic() < deadline:
            page.wait_for_timeout(3000)
            if self._looks_logged_in(page) or self.has_valid_session():
                print("[去哪儿登录] 登录成功", flush=True)
                return True
        raise LoginRequired(
            f"{timeout:.0f}s 内未检测到登录成功，请重试 ensure_login()")

    def _looks_logged_in(self, page) -> bool:
        """粗判是否已登录（仅用于登录流程中的快速反馈）。

        未登录时列表页仍会渲染价格日历，但会带上「登录/注册」入口与
        「登录优惠活动」字样，因此必须排除这些特征。
        """
        try:
            text = page.evaluate("() => document.body ? document.body.innerText : ''")
        except Exception:
            return False
        if not text:
            return False
        head = text[:400]
        if "登录/注册" in head or "获取验证码" in head:
            return False
        if "登录优惠活动" in text[:1500]:
            return False
        # 出现了航班列表或价格日历即视为已登录
        return ("￥" in text or "航班" in text or "起飞" in text
                or "最低价" in text)

    def has_valid_session(self) -> bool:
        """权威判据：列表接口是否返回 ``code=0``（服务端认可登录态）。

        页面渲染特征不可靠——未登录时也会渲染价格日历。
        """
        try:
            result = self.search_flights("北京", "杭州", "2026-12-21")
        except (LoginRequired, SessionError):
            return False
        return result.ok

    # ------------------------------------------------------------------ #
    # 列表查询
    # ------------------------------------------------------------------ #

    def search_flights(self, dep: str, arr: str, date: str,
                       start_num: int = 0, sort: int = 5) -> QunarListResult:
        """查询去哪儿完整航班列表。

        需要已登录。签名在浏览器上下文内计算，因此本方法**不依赖**外部 HTTP 库
        复现加密算法。

        :param dep: 出发城市名
        :param arr: 到达城市名
        :param date: 出发日期 ``YYYY-MM-DD``
        :param start_num: 分页起始位置
        :param sort: 排序方式（5 = 默认）
        """
        page = self._ensure_page()

        # 先导航到列表页：风控脚本（提供 window.Bella）与真实请求头都在此产生
        headers = self._collect_headers(page, dep, arr, date)
        cookies = self._collect_cookies(page)

        body = self._build_body(page, dep, arr, date, start_num, sort)

        raw = self._post(body, headers, cookies)
        try:
            payload = json.loads(raw)
        except json.JSONDecodeError:
            # 登录失效时服务端会返回登录页 HTML
            if "<html" in raw[:200].lower() or "<!doctype" in raw[:200].lower():
                raise LoginRequired("服务端返回登录页，登录态可能已失效")
            raise SessionError(f"无法解析响应，前 200 字符: {raw[:200]}")

        code = payload.get("code")
        data = payload.get("data") or {}
        flights = normalize_qunar_flights(data.get("flights") or [])
        return QunarListResult(
            code=code,
            ret=bool(payload.get("ret")),
            msg=payload.get("msg"),
            flights=flights,
        )

    def _build_body(self, page, dep: str, arr: str, date: str,
                    start_num: int, sort: int) -> dict:
        """在页面上下文内构造 body 并让 ``window.Bella`` 计算签名。"""
        body = {
            "arrCity": arr,
            "depCity": dep,
            "from": "touch_index_search",
            "goDate": date,
            "firstRequest": True,
            "startNum": start_num,
            "sort": sort,
            "r": int(time.time() * 1000),
            "_v": 2,
            "underageOption": "",
            "st": int(time.time() * 1000),
        }
        # 风控脚本是异步注入的，等待 window.Bella 就位
        try:
            page.wait_for_function("() => typeof window.Bella === 'function'",
                                    timeout=30000)
        except Exception as exc:
            raise SessionError(
                "页面未加载风控脚本（window.Bella 不可用）；"
                "可能是去哪儿前端改版或网络问题") from exc

        signed = page.evaluate(
            """(body) => {
                const b = Object.assign({}, body);
                b.Bella = window.Bella(b);
                return b;
            }""",
            body,
        )
        if not signed.get("Bella"):
            raise SessionError("无法计算 Bella 签名")
        return signed

    def _collect_headers(self, page, dep: str, arr: str, date: str) -> dict:
        """抓取真实列表请求的请求头（``pre`` 与随机 token 头）。"""
        captured: dict = {}
        url = LIST_PAGE.format(dep=_urlquote(dep), arr=_urlquote(arr), date=date)

        def on_request(request):
            if "InnerList" in request.url:
                captured["headers"] = dict(request.all_headers())

        page.on("request", on_request)
        try:
            page.goto(url, wait_until="domcontentloaded", timeout=90000)
            page.wait_for_timeout(12000)
        finally:
            page.remove_listener("request", on_request)

        headers = captured.get("headers") or {}
        keep = ("pre", "csht", "wps", "accept", "accept-language", "origin",
                "x-requested-with", "referer")
        result = {k: headers[k] for k in keep if k in headers}
        # 随机名 token 头（6 位 hex 键名）
        for key, value in headers.items():
            if len(key) == 6 and all(c in "0123456789abcdef" for c in key):
                result[key] = value
        return result

    def _collect_cookies(self, page) -> str:
        context = self._ensure_browser()
        return "; ".join(
            f"{ck['name']}={ck['value']}" for ck in context.cookies()
        )

    def _post(self, body: dict, headers: dict, cookies: str) -> str:
        """用标准库发请求（签名已在浏览器内算好）。"""
        payload = json.dumps(body, ensure_ascii=False).encode("utf-8")
        request_headers = {
            "User-Agent": self.user_agent,
            "Content-Type": "application/json",
            "Accept": "application/json, text/javascript",
            "Accept-Language": "zh-CN",
            "Referer": "https://m.flight.qunar.com/ncs/page/flightlist",
            "Origin": "https://m.flight.qunar.com",
            "X-Requested-With": "XMLHttpRequest",
            "Cookie": cookies,
        }
        request_headers.update(headers)
        request = urllib.request.Request(
            INNER_LIST_URL, data=payload, headers=request_headers)
        try:
            with urllib.request.urlopen(request, timeout=self.timeout) as resp:
                return resp.read().decode("utf-8", errors="replace")
        except urllib.error.HTTPError as exc:
            body_text = exc.read().decode("utf-8", errors="replace")
            raise SessionError(
                f"HTTP {exc.code} {INNER_LIST_URL}\n{body_text[:300]}") from exc
        except (urllib.error.URLError, TimeoutError, OSError) as exc:
            raise SessionError(f"请求失败: {type(exc).__name__}: {exc}") from exc


def normalize_qunar_flights(raw_flights: list[dict]) -> list[QunarFlight]:
    """把去哪儿原始航班结构压成扁平字段。"""
    result: list[QunarFlight] = []
    for raw in raw_flights:
        result.append(
            QunarFlight(
                flight_no=raw.get("flightCode") or raw.get("flightNo")
                or raw.get("flightNumber"),
                airline=raw.get("airlineName") or raw.get("airline"),
                dep_airport=raw.get("depAirportName") or raw.get("depAirport"),
                dep_terminal=raw.get("depTerminal") or raw.get("depTerm"),
                dep_time=raw.get("depTime"),
                arr_airport=raw.get("arrAirportName") or raw.get("arrAirport"),
                arr_terminal=raw.get("arrTerminal") or raw.get("arrTerm"),
                arr_time=raw.get("arrTime"),
                duration=raw.get("duration") or raw.get("flyTime"),
                stops=raw.get("stop") or raw.get("stops"),
                aircraft=raw.get("planeType") or raw.get("aircraft"),
                price=_to_int(raw.get("price")),
                raw=raw,
            )
        )
    return result


def _to_int(value: Any) -> int | None:
    try:
        return int(str(value).strip())
    except (TypeError, ValueError):
        return None


def _urlquote(value: str) -> str:
    import urllib.parse
    return urllib.parse.quote(value)
