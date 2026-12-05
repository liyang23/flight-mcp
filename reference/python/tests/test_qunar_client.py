"""去哪儿客户端单元测试（离线，用固定 JSON 夹具）。"""
from __future__ import annotations

import json

import pytest

from qunar_flight.qunar_client import QunarClient, QunarError


class FakeResponse:
    def __init__(self, payload: dict):
        self._payload = payload

    def read(self) -> bytes:
        return json.dumps(self._payload, ensure_ascii=False).encode("utf-8")

    def __enter__(self):
        return self

    def __exit__(self, *exc):
        return False


class FakeUrlopen:
    """替换 ``urllib.request.urlopen``，按 URL 关键词返回夹具。

    关键词值可以是 dict（固定响应）或 callable（按 request 计算响应）。
    """

    def __init__(self, mapping: dict):
        self.mapping = mapping
        self.calls: list[dict] = []

    def __call__(self, req, timeout=None):
        self.calls.append({
            "url": req.full_url,
            "method": req.get_method(),
            "data": req.data,
            "headers": dict(req.headers),
        })
        for keyword, payload in self.mapping.items():
            if keyword in req.full_url:
                if callable(payload):
                    return FakeResponse(payload(req))
                return FakeResponse(payload)
        raise AssertionError(f"未预期的请求: {req.full_url}")


@pytest.fixture
def fake_urlopen(monkeypatch):
    def _install(mapping: dict) -> FakeUrlopen:
        fake = FakeUrlopen(mapping)
        monkeypatch.setattr("urllib.request.urlopen", fake)
        return fake
    return _install


def suggest_router(beijing: dict, hangzhou: dict):
    """按 queryWord 返回对应城市的 suggest 响应（queryWord 在 URL 里是编码的）。"""
    import urllib.parse

    def _route(req):
        query = urllib.parse.parse_qs(
            urllib.parse.urlparse(req.full_url).query)
        word = (query.get("queryWord") or [""])[0]
        return hangzhou if word == "杭州" else beijing

    return _route


HANGZHOU = {
    "data": {
        "suggestData": {
            "places": [
                {"code": "HGH", "type": 1, "typeName": "城市",
                 "cityName": "杭州（不限机场）",
                 "suggestSearch": {"searchParam": "杭州", "isInter": False}},
                {"code": "HGH", "type": 7, "typeName": "包含",
                 "airportName": "萧山机场",
                 "suggestSearch": {"searchParam": "杭州", "airportCode": "HGH"}},
            ]
        }
    }
}


# ---------------------------------------------------------------------- #
# 城市 / 机场解析
# ---------------------------------------------------------------------- #

def test_resolve_returns_city_and_all_airports(fake_urlopen, qunar_fixtures):
    fake = fake_urlopen({"suggest": qunar_fixtures["suggest_beijing"]})
    client = QunarClient()

    airports = client.resolve("北京")

    assert [a.code for a in airports] == ["PEK", "PKX"]
    assert airports[0].kind == "city"
    assert airports[1].kind == "airport"
    assert airports[1].name == "大兴机场"
    assert fake.calls[0]["url"].startswith(
        "https://m.flight.qunar.com/touch/api/suggest?")


def test_resolve_primary_prefers_city_code(fake_urlopen, qunar_fixtures):
    fake_urlopen({"suggest": qunar_fixtures["suggest_beijing"]})
    client = QunarClient()

    primary = client.resolve_primary("北京")

    assert primary.code == "PEK"
    assert primary.kind == "city"


def test_resolve_shanghai_lists_pvg(fake_urlopen, qunar_fixtures):
    fake_urlopen({"suggest": qunar_fixtures["suggest_shanghai"]})
    client = QunarClient()

    codes = [a.code for a in client.resolve("上海")]

    assert codes == ["SHA", "PVG"]


def test_resolve_unknown_raises(fake_urlopen):
    fake_urlopen({"suggest": {"data": {"suggestData": {"places": []}}}})
    client = QunarClient()

    with pytest.raises(QunarError, match="查不到"):
        client.resolve("不存在的城市xyz")


def test_resolve_blank_input_raises():
    client = QunarClient()

    with pytest.raises(QunarError, match="为空"):
        client.resolve("  ")


# ---------------------------------------------------------------------- #
# 最低价查询
# ---------------------------------------------------------------------- #

def test_query_prices_builds_flight_code_and_parses(fake_urlopen,
                                                     qunar_fixtures):
    fake = fake_urlopen({
        "suggest": suggest_router(qunar_fixtures["suggest_beijing"], HANGZHOU),
        "getAsyncPrice": qunar_fixtures["price_two"],
    })
    client = QunarClient()

    quotes = client.query_prices("北京", "杭州", ["2026-12-21"])

    assert len(quotes) == 1
    quote = quotes[0]
    assert quote.flight_code == "PEK_HGH_2026-12-21"
    assert quote.price == 310
    assert quote.dep_airport == "PEK"
    assert quote.arr_airport == "HGH"

    # 请求体必须符合去哪儿协议
    price_call = next(c for c in fake.calls if "getAsyncPrice" in c["url"])
    body = json.loads(price_call["data"].decode("utf-8"))
    assert body["b"]["t"] == "f_urInfo_superLow_async"
    assert body["b"]["simpleData"] == "yes"
    flight_info = body["b"]["flightInfo"]
    assert len(flight_info) == 1
    assert flight_info[0]["flightCode"] == "PEK_HGH_2026-12-21"
    assert flight_info[0]["price"] == 0
    assert "c" in body


def test_query_prices_missing_date_returns_none(fake_urlopen,
                                                 qunar_fixtures):
    fake_urlopen({
        "suggest": suggest_router(qunar_fixtures["suggest_beijing"], HANGZHOU),
        "getAsyncPrice": qunar_fixtures["price_empty"],
    })
    client = QunarClient()

    quotes = client.query_prices("北京", "杭州", ["2026-12-21"])

    assert quotes[0].price is None


def test_query_prices_rejects_empty_dates():
    client = QunarClient()

    with pytest.raises(QunarError, match="日期列表为空"):
        client.query_prices("北京", "杭州", [])


def test_query_prices_batches_at_limit(fake_urlopen, qunar_fixtures):
    fake = fake_urlopen({
        "suggest": qunar_fixtures["suggest_beijing"],
        "getAsyncPrice": qunar_fixtures["price_empty"],
    })
    client = QunarClient()

    client.query_prices("北京", "杭州", [f"2026-12-{d:02d}" for d in range(1, 31)])

    price_calls = [c for c in fake.calls if "getAsyncPrice" in c["url"]]
    assert len(price_calls) == 2  # 30 条 -> 25 + 5


def test_query_prices_all_airports_picks_cheapest(monkeypatch,
                                                    qunar_fixtures):
    """两个机场都有价时，取更便宜的那个。"""

    def responder(req, timeout=None):
        if "suggest" in req.full_url:
            return FakeResponse(suggest_router(
                qunar_fixtures["suggest_beijing"], HANGZHOU)(req))
        payload = {
            "data": {
                "asyncResultMap": {
                    "PEK_HGH_2026-12-21": {"price": "400"},
                    "PKX_HGH_2026-12-21": {"price": "330"},
                }
            }
        }
        return FakeResponse(payload)

    monkeypatch.setattr("urllib.request.urlopen", responder)
    client = QunarClient()

    quotes = client.query_prices_all_airports("北京", "杭州", ["2026-12-21"])

    assert len(quotes) == 1
    assert quotes[0].price == 330
    assert quotes[0].dep_airport == "PKX"


def test_query_prices_all_airports_falls_back_when_no_price(monkeypatch,
                                                            qunar_fixtures):
    """全部 MISS 时仍返回一条记录，price 为 None。"""

    def responder(req, timeout=None):
        if "suggest" in req.full_url:
            return FakeResponse(suggest_router(
                qunar_fixtures["suggest_beijing"], HANGZHOU)(req))
        return FakeResponse(qunar_fixtures["price_empty"])

    monkeypatch.setattr("urllib.request.urlopen", responder)
    client = QunarClient()

    quotes = client.query_prices_all_airports("北京", "杭州", ["2026-12-21"])

    assert len(quotes) == 1
    assert quotes[0].price is None
