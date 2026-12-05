"""飞猪国内机票客户端。

飞猪提供**完整航班明细**（航班号、航司、起降时刻、航站楼、机型、舱位、价格），
与去哪儿低价接口互补：

* 去哪儿 ``getAsyncPrice``  → 跨渠道聚合最低价（可能低于任何单一渠道）
* 飞猪 ``search.htm``       → 单渠道完整航班列表

飞猪城市码是自有编码（西安 ``SIA`` 而非 IATA ``XIY``），必须走 ``city_search.do`` 解析。

接口均免签名、免登录。
"""
from __future__ import annotations

import json
import socket
import time
import urllib.error
import urllib.parse
import urllib.request
from dataclasses import dataclass, field
from typing import Any

SEARCH_URL = "https://sjipiao.fliggy.com/searchow/search.htm"
CITY_SEARCH_URL = "https://sjipiao.alitrip.com/city_search.do"

DEFAULT_UA = (
    "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 "
    "(KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36"
)


class FliggyError(RuntimeError):
    """飞猪接口调用失败。"""


class FliggyHTTPError(FliggyError):
    """HTTP 层失败。"""


@dataclass
class FliggyFlight:
    """飞猪返回的一条航班（已归一化）。"""

    flight_no: str | None = None
    airline: str | None = None
    dep_airport: str | None = None
    dep_airport_name: str | None = None
    dep_terminal: str | None = None
    dep_time: str | None = None
    arr_airport: str | None = None
    arr_airport_name: str | None = None
    arr_terminal: str | None = None
    arr_time: str | None = None
    stops: str | None = None
    flight_type: str | None = None
    cabin_type: str | None = None
    price: int | None = None
    discount: str | None = None
    raw: dict = field(default_factory=dict)

    def as_dict(self) -> dict:
        return {
            "flightNo": self.flight_no,
            "airline": self.airline,
            "depAirport": self.dep_airport,
            "depAirportName": self.dep_airport_name,
            "depTerminal": self.dep_terminal,
            "depTime": self.dep_time,
            "arrAirport": self.arr_airport,
            "arrAirportName": self.arr_airport_name,
            "arrTerminal": self.arr_terminal,
            "arrTime": self.arr_time,
            "stops": self.stops,
            "flightType": self.flight_type,
            "cabinType": self.cabin_type,
            "price": self.price,
            "discount": self.discount,
        }


@dataclass(frozen=True)
class FliggyCity:
    """飞猪城市码。"""

    code: str
    name: str


class FliggyClient:
    """飞猪国内机票客户端（纯标准库）。"""

    def __init__(
        self,
        timeout: float = 25.0,
        retries: int = 2,
        retry_backoff: float = 1.5,
        user_agent: str = DEFAULT_UA,
        min_interval: float = 0.3,
    ):
        self.timeout = timeout
        self.retries = retries
        self.retry_backoff = retry_backoff
        self.user_agent = user_agent
        self.min_interval = min_interval
        self._last_request_at = 0.0
        self._city_cache: dict[str, FliggyCity] = {}

    # ------------------------------------------------------------------ #
    # 底层 HTTP
    # ------------------------------------------------------------------ #

    def _throttle(self) -> None:
        elapsed = time.monotonic() - self._last_request_at
        if elapsed < self.min_interval:
            time.sleep(self.min_interval - elapsed)

    def _get_json(self, url: str, referer: str | None = None) -> dict:
        headers = {
            "User-Agent": self.user_agent,
            "Accept": "application/json, text/javascript, */*; q=0.01",
            "Referer": referer or "https://sjipiao.fliggy.com/",
        }
        last_error: Exception | None = None

        for attempt in range(self.retries + 1):
            self._throttle()
            try:
                req = urllib.request.Request(url, headers=headers)
                with urllib.request.urlopen(req, timeout=self.timeout) as resp:
                    raw = resp.read().decode("utf-8", errors="replace")
                self._last_request_at = time.monotonic()
                break
            except urllib.error.HTTPError as exc:
                self._last_request_at = time.monotonic()
                body = exc.read().decode("utf-8", errors="replace")
                if exc.code < 500:
                    raise FliggyHTTPError(
                        f"HTTP {exc.code} {url}\n{body[:300]}") from exc
                last_error = exc
            except (urllib.error.URLError, socket.timeout, TimeoutError,
                    ConnectionError, OSError) as exc:
                self._last_request_at = time.monotonic()
                last_error = exc
        else:
            raise FliggyHTTPError(
                f"请求失败 {url}: {type(last_error).__name__}: {last_error}"
            ) from last_error

        raw = raw.strip()
        if not raw:
            raise FliggyError("响应为空")
        if raw.startswith("{"):
            return json.loads(raw)
        # JSONP: cb({...})
        start, end = raw.find("("), raw.rfind(")")
        if start == -1 or end == -1:
            raise FliggyError(f"无法解析响应，前 300 字符: {raw[:300]}")
        return json.loads(raw[start + 1:end])

    # ------------------------------------------------------------------ #
    # 城市码解析
    # ------------------------------------------------------------------ #

    def resolve_city(self, name_or_code: str) -> FliggyCity:
        """解析城市名或三字码为飞猪城市码。

        飞猪城市码与 IATA 不一致（西安 ``SIA`` / IATA ``XIY``），中文名必须走接口解析。
        """
        key = (name_or_code or "").strip()
        if not key:
            raise FliggyError("城市名或三字码为空")
        if key in self._city_cache:
            return self._city_cache[key]

        # 纯大写三字母视为已给码，仍用接口反查名称
        if len(key) == 3 and key.isupper() and key.isascii():
            try:
                for item in self._city_search(key):
                    if item.get("cityCode") == key:
                        city = FliggyCity(code=key,
                                           name=item.get("cityName") or key)
                        self._city_cache[key] = city
                        return city
            except FliggyError:
                pass
            city = FliggyCity(code=key, name=key)
            self._city_cache[key] = city
            return city

        results = self._city_search(key)
        if not results:
            raise FliggyError(f"查不到城市: {key}")
        # 优先精确匹配名称
        for item in results:
            if item.get("cityName") == key:
                city = FliggyCity(code=item["cityCode"],
                                   name=item.get("cityName") or key)
                self._city_cache[key] = city
                return city
        first = results[0]
        city = FliggyCity(code=first["cityCode"],
                           name=first.get("cityName") or key)
        self._city_cache[key] = city
        return city

    def _city_search(self, query: str) -> list[dict]:
        params = {
            "lines": "10",
            "_input_charset": "utf-8",
            "needProvince": "true",
            "q": query,
            "callback": "cb",
        }
        payload = self._get_json(
            f"{CITY_SEARCH_URL}?{urllib.parse.urlencode(params)}")
        return payload.get("result") or []

    # ------------------------------------------------------------------ #
    # 航班列表
    # ------------------------------------------------------------------ #

    def search_flights(self, dep: str, arr: str, date: str,
                       round_trip: bool = False) -> list[FliggyFlight]:
        """查询完整航班列表。

        :param dep: 出发城市名或飞猪城市码
        :param arr: 到达城市名或飞猪城市码
        :param date: 出发日期 ``YYYY-MM-DD``
        :param round_trip: 是否往返
        """
        dep_city = self.resolve_city(dep)
        arr_city = self.resolve_city(arr)

        params = {
            "tbpm": "3",
            "tripType": "1" if round_trip else "0",
            "depCity": dep_city.code,
            "depCityName": dep_city.name,
            "arrCity": arr_city.code,
            "arrCityName": arr_city.name,
            "depDate": date,
            "searchSource": "99",
            "needMemberPrice": "true",
            "_input_charset": "utf-8",
        }
        url = f"{SEARCH_URL}?{urllib.parse.urlencode(params)}"
        referer = (
            "https://sjipiao.fliggy.com/homeow/trip_flight_search.htm"
            f"?tripType={params['tripType']}&depCity={dep_city.code}"
            f"&arrCity={arr_city.code}&depDate={date}"
        )
        payload = self._get_json(url, referer=referer)
        if payload.get("errorMsg"):
            raise FliggyError(f"接口返回错误: {payload.get('errorMsg')}")
        return normalize_flights(payload)


def normalize_flights(payload: dict) -> list[FliggyFlight]:
    """把飞猪原始响应压成扁平结构。"""
    data = payload.get("data") or payload
    airline_map = data.get("aircodeNameMap") or {}
    airport_map = data.get("airportMap") or {}

    flights: list[FliggyFlight] = []
    for raw in data.get("flight") or []:
        cabin = raw.get("cabin") or {}
        price = cabin.get("price")
        if price is None:
            price = cabin.get("ticketPrice")
        if price is None:
            price = cabin.get("buildPrice")
        try:
            price = int(price) if price is not None else None
        except (TypeError, ValueError):
            price = None

        flights.append(
            FliggyFlight(
                flight_no=raw.get("flightNo"),
                airline=airline_map.get(raw.get("airlineCode"))
                or raw.get("airlineCode"),
                dep_airport=raw.get("depAirport"),
                dep_airport_name=airport_map.get(raw.get("depAirport"))
                or raw.get("depAirport"),
                dep_terminal=raw.get("depTerm"),
                dep_time=raw.get("depTime"),
                arr_airport=raw.get("arrAirport"),
                arr_airport_name=airport_map.get(raw.get("arrAirport"))
                or raw.get("arrAirport"),
                arr_terminal=raw.get("arrTerm"),
                arr_time=raw.get("arrTime"),
                stops=raw.get("stop"),
                flight_type=raw.get("flightType"),
                cabin_type=cabin.get("specialType"),
                price=price,
                discount=cabin.get("discount"),
                raw=raw,
            )
        )
    return flights
