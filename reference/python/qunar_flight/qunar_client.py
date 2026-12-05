"""去哪儿机票数据客户端。

覆盖两类能力：

* **免签名低价查询**（始终可用）
  - ``/touch/api/suggest``               城市名 → 机场码（含城市下全部机场）
  - ``/lowFlightInterface/api/getAsyncPrice``  航线 + 日期 → 当日最低价

* **登录态完整列表**（需要人工登录一次，见 ``docs/qunar-login-session.md``）
  - ``/flight/api/touchInnerList``       完整航班明细

只依赖标准库，便于在任何 MCP 宿主中直接运行。
"""
from __future__ import annotations

import json
import socket
import time
import urllib.error
import urllib.parse
import urllib.request
from dataclasses import dataclass, field
from typing import Any, Iterable

SUGGEST_URL = "https://m.flight.qunar.com/touch/api/suggest"
PRICE_URL = "https://m.flight.qunar.com/lowFlightInterface/api/getAsyncPrice"

# 单次批量查询的条数上限，超过会被服务端静默丢弃
BATCH_LIMIT = 25

DEFAULT_UA = (
    "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 "
    "(KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36"
)


class QunarError(RuntimeError):
    """去哪儿接口调用失败。"""


class QunarHTTPError(QunarError):
    """HTTP 层失败。"""


class QunarBizError(QunarError):
    """服务端返回了业务错误码。"""

    def __init__(self, code: Any, message: str):
        super().__init__(f"[{code}] {message}")
        self.code = code
        self.message = message


@dataclass(frozen=True)
class Airport:
    """一个机场（三字码）。

    ``kind`` 取值：``city`` 城市聚合码 / ``airport`` 单个机场 / ``other`` 其他。
    """

    code: str
    name: str
    kind: str
    city: str | None = None


@dataclass
class PriceQuote:
    """一条航线的当日最低价。"""

    flight_code: str
    dep: str
    arr: str
    dep_airport: str
    arr_airport: str
    date: str
    price: int | None = None

    def as_dict(self) -> dict:
        return {
            "flightCode": self.flight_code,
            "dep": self.dep,
            "arr": self.arr,
            "depAirport": self.dep_airport,
            "arrAirport": self.arr_airport,
            "date": self.date,
            "price": self.price,
        }


@dataclass
class FlightDetail:
    """完整航班明细中的一条航班（去哪儿列表接口字段，已归一化）。"""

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


def _normalize_header_value(value: Any) -> str:
    if value is None:
        return ""
    return str(value)


class QunarClient:
    """去哪儿机票数据客户端。

    所有请求都走标准库 ``urllib``，不使用会话级 Cookie（去哪儿低价接口无需 Cookie）。
    """

    def __init__(
        self,
        timeout: float = 20.0,
        retries: int = 2,
        retry_backoff: float = 1.5,
        user_agent: str = DEFAULT_UA,
        min_interval: float = 0.3,
    ):
        """初始化客户端。

        :param timeout: 单次请求超时秒数
        :param retries: 失败重试次数（不含首次）
        :param retry_backoff: 重试退避基数秒
        :param user_agent: 请求 UA
        :param min_interval: 两次请求之间的最小间隔秒数，用于避免触发风控
        """
        self.timeout = timeout
        self.retries = retries
        self.retry_backoff = retry_backoff
        self.user_agent = user_agent
        self.min_interval = min_interval
        self._last_request_at = 0.0

    # ------------------------------------------------------------------ #
    # 底层 HTTP
    # ------------------------------------------------------------------ #

    def _throttle(self) -> None:
        elapsed = time.monotonic() - self._last_request_at
        if elapsed < self.min_interval:
            time.sleep(self.min_interval - elapsed)

    def _build_headers(self, extra: dict | None = None) -> dict:
        headers = {
            "User-Agent": self.user_agent,
            "Accept": "application/json, text/javascript, */*; q=0.01",
            "Accept-Language": "zh-CN,zh;q=0.9",
            "Referer": "https://m.flight.qunar.com/",
        }
        if extra:
            headers.update({k: _normalize_header_value(v) for k, v in extra.items()})
        return headers

    def _request(self, url: str, data: bytes | None = None,
                 extra_headers: dict | None = None) -> str:
        headers = self._build_headers(extra_headers)
        last_error: Exception | None = None

        for attempt in range(self.retries + 1):
            self._throttle()
            try:
                req = urllib.request.Request(url, data=data, headers=headers)
                with urllib.request.urlopen(req, timeout=self.timeout) as resp:
                    raw = resp.read().decode("utf-8", errors="replace")
                self._last_request_at = time.monotonic()
                return raw
            except urllib.error.HTTPError as exc:
                self._last_request_at = time.monotonic()
                body = exc.read().decode("utf-8", errors="replace")
                # 4xx 属于确定性错误，不重试
                if exc.code < 500:
                    raise QunarHTTPError(
                        f"HTTP {exc.code} {url}\n{body[:300]}") from exc
                last_error = exc
            except (urllib.error.URLError, socket.timeout, TimeoutError,
                    ConnectionError, OSError) as exc:
                self._last_request_at = time.monotonic()
                last_error = exc

            if attempt < self.retries:
                time.sleep(self.retry_backoff * (attempt + 1))

        raise QunarHTTPError(
            f"请求失败 {url}: {type(last_error).__name__}: {last_error}") from last_error

    def _get_json(self, url: str) -> dict:
        raw = self._request(url).strip()
        if not raw:
            raise QunarError("响应为空")
        if raw.startswith("{"):
            return json.loads(raw)
        # 兼容 JSONP
        start, end = raw.find("("), raw.rfind(")")
        if start != -1 and end > start:
            return json.loads(raw[start + 1:end])
        raise QunarError(f"无法解析响应，前 200 字符: {raw[:200]}")

    def _post_json(self, url: str, payload: dict) -> dict:
        body = json.dumps(payload, ensure_ascii=False).encode("utf-8")
        headers = {"Content-Type": "application/json"}
        raw = self._request(url, data=body, extra_headers=headers).strip()
        try:
            return json.loads(raw)
        except json.JSONDecodeError as exc:
            raise QunarError(
                f"无法解析响应，前 200 字符: {raw[:200]}") from exc

    # ------------------------------------------------------------------ #
    # 城市 / 机场解析
    # ------------------------------------------------------------------ #

    def resolve(self, name_or_code: str) -> list[Airport]:
        """解析城市名或三字码，返回该城市下**所有**机场。

        去哪儿 ``/touch/api/suggest`` 的返回结构：

        * ``type=1`` 城市聚合码（约定等于主机场码：北京→PEK、上海→SHA、成都→CTU）
        * ``type=7`` 该城市下的单个机场（可拿到大兴 PKX / 浦东 PVG / 天府 TFU）

        返回列表第一项是城市聚合码，其后是各机场。
        """
        key = (name_or_code or "").strip()
        if not key:
            raise QunarError("城市名或机场码为空")

        query = urllib.parse.urlencode({"queryWord": key})
        payload = self._get_json(f"{SUGGEST_URL}?{query}")
        places = (
            ((payload.get("data") or {}).get("suggestData") or {}).get("places") or []
        )

        result: list[Airport] = []
        seen: set[str] = set()

        for place in places:
            code = place.get("code")
            if not code or code in seen:
                continue
            search = place.get("suggestSearch") or {}
            kind = {
                1: "city",
                2: "airport",
                7: "airport",
            }.get(place.get("type"), "other")
            # type=7 的条目 name 在 airportName，type=1/2 在 cityName
            name = (place.get("cityName") or place.get("airportName")
                    or search.get("displayName") or code)
            city = search.get("searchParam") if kind == "airport" else None
            result.append(Airport(code=code, name=name, kind=kind, city=city))
            seen.add(code)

        if not result:
            # 纯三字码：直接采信
            if len(key) == 3 and key.isupper() and key.isascii():
                return [Airport(code=key, name=key, kind="airport")]
            raise QunarError(f"查不到城市或机场: {key}")
        return result

    def resolve_primary(self, name_or_code: str) -> Airport:
        """解析城市名或三字码，返回**主机场码**（低价库唯一可识别的形态）。"""
        airports = self.resolve(name_or_code)
        for airport in airports:
            if airport.kind == "city":
                return airport
        return airports[0]

    # ------------------------------------------------------------------ #
    # 最低价查询
    # ------------------------------------------------------------------ #

    def query_prices(self, dep: str, arr: str, dates: Iterable[str]) -> list[PriceQuote]:
        """查询多条「航线 + 日期」的当日最低价。

        ``flightCode`` 格式为 ``<出发机场IATA>_<到达机场IATA>_<YYYY-MM-DD>``，
        且**必须是机场三字码**：传城市聚合码（BJS / 城市义的 SHA）会全部 MISS。

        :param dep: 出发城市名或机场码
        :param arr: 到达城市名或机场码
        :param dates: 日期列表，格式 ``YYYY-MM-DD``
        :return: 每个日期一条结果，无价时 ``price`` 为 ``None``
        """
        dates = [d.strip() for d in dates if d and d.strip()]
        if not dates:
            raise QunarError("日期列表为空")

        dep_airport = self.resolve_primary(dep)
        arr_airport = self.resolve_primary(arr)

        codes = [f"{dep_airport.code}_{arr_airport.code}_{d}" for d in dates]
        prices = self._query_flight_codes(codes)

        return [
            PriceQuote(
                flight_code=code,
                dep=dep_airport.name,
                arr=arr_airport.name,
                dep_airport=dep_airport.code,
                arr_airport=arr_airport.code,
                date=code.rsplit("_", 1)[-1],
                price=prices.get(code),
            )
            for code in codes
        ]

    def query_prices_all_airports(self, dep: str, arr: str,
                                   dates: Iterable[str]) -> list[PriceQuote]:
        """查询「城市 × 城市」下**所有机场组合**的最低价。

        主机场码未必是低价最低的那个机场，因此把两个城市下的机场两两组合
        都查一遍，取每组的最低价。
        """
        dates = [d.strip() for d in dates if d and d.strip()]
        if not dates:
            raise QunarError("日期列表为空")

        dep_airports = [a for a in self.resolve(dep) if a.kind in ("city", "airport")]
        arr_airports = [a for a in self.resolve(arr) if a.kind in ("city", "airport")]

        # 低价库只收录主流机场，过滤掉明显的非机场（码头/汽车站/口岸）
        codes: list[str] = []
        owners: dict[str, tuple[Airport, Airport]] = {}
        for d_airport in dep_airports:
            for a_airport in arr_airports:
                for date in dates:
                    code = f"{d_airport.code}_{a_airport.code}_{date}"
                    if code not in owners:
                        codes.append(code)
                        owners[code] = (d_airport, a_airport)

        prices = self._query_flight_codes(codes)

        by_date: dict[str, list[PriceQuote]] = {}
        for code, price in prices.items():
            date = code.rsplit("_", 1)[-1]
            d_airport, a_airport = owners[code]
            by_date.setdefault(date, []).append(
                PriceQuote(
                    flight_code=code,
                    dep=d_airport.name,
                    arr=a_airport.name,
                    dep_airport=d_airport.code,
                    arr_airport=a_airport.code,
                    date=date,
                    price=price,
                )
            )

        out: list[PriceQuote] = []
        for date in dates:
            group = by_date.get(date, [])
            if not group:
                continue
            cheapest = min(
                (q for q in group if q.price is not None),
                key=lambda q: q.price,
                default=None,
            )
            out.append(cheapest if cheapest is not None else group[0])
        return out

    def _query_flight_codes(self, codes: list[str]) -> dict[str, int | None]:
        """批量查 ``flightCode`` → 最低价。返回 ``{flightCode: price|None}``。"""
        if not codes:
            return {}

        prices: dict[str, int | None] = {}
        for start in range(0, len(codes), BATCH_LIMIT):
            chunk = codes[start:start + BATCH_LIMIT]
            payload = {
                "b": {
                    "timeout": 10000,
                    "simpleData": "yes",
                    "t": "f_urInfo_superLow_async",
                    "flightInfo": [
                        {"flightCode": c, "price": 0, "jumpUrl": "x"} for c in chunk
                    ],
                },
                "c": {},
            }
            resp = self._post_json(PRICE_URL, payload)
            result_map = ((resp.get("data") or {}).get("asyncResultMap")) or {}
            for code in chunk:
                hit = result_map.get(code)
                price = None
                if hit:
                    try:
                        price = int(str(hit.get("price")).strip())
                    except (TypeError, ValueError):
                        price = None
                prices[code] = price
        return prices
