"""MCP 工具层测试（不触网）。"""
from __future__ import annotations

import json

import pytest

from qunar_flight import server


class FakeResponse:
    def __init__(self, payload: dict):
        self._payload = payload

    def read(self) -> bytes:
        return json.dumps(self._payload, ensure_ascii=False).encode("utf-8")

    def __enter__(self):
        return self

    def __exit__(self, *exc):
        return False


@pytest.fixture
def fake_backend(monkeypatch):
    """按 URL 关键词返回夹具，并记录调用。

    关键词值可以是 dict（固定响应）或 callable（按 request 计算响应）。
    """
    calls: list[dict] = []
    mapping: dict = {}

    def _urlopen(req, timeout=None):
        calls.append({"url": req.full_url, "data": req.data})
        for keyword, payload in mapping.items():
            if keyword in req.full_url:
                if callable(payload):
                    return FakeResponse(payload(req))
                return FakeResponse(payload)
        raise AssertionError(f"未预期的请求: {req.full_url}")

    monkeypatch.setattr("urllib.request.urlopen", _urlopen)

    def _set(**kw):
        mapping.clear()
        mapping.update(kw)

    return _set, calls


def _suggest_router(beijing: dict, hangzhou: dict):
    """按 queryWord 返回对应城市的 suggest 响应。

    queryWord 在 URL 里是百分号编码，需先解码再判断。
    """
    import urllib.parse

    def _route(req):
        query = urllib.parse.parse_qs(
            urllib.parse.urlparse(req.full_url).query)
        word = (query.get("queryWord") or [""])[0]
        return hangzhou if word == "杭州" else beijing

    return _route


SUGGEST = {
    "data": {
        "suggestData": {
            "places": [
                {"code": "PEK", "type": 1, "typeName": "城市",
                 "cityName": "北京（不限机场）",
                 "suggestSearch": {"searchParam": "北京", "isInter": False}},
                {"code": "PKX", "type": 7, "typeName": "包含",
                 "airportName": "大兴机场",
                 "suggestSearch": {"searchParam": "北京", "airportCode": "PKX"}},
            ]
        }
    }
}

SUGGEST_HANGZHOU = {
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

PRICE = {
    "data": {
        "asyncResultMap": {
            "PEK_HGH_2026-12-21": {"price": "310"},
        }
    }
}


def test_search_airports_tool(fake_backend):
    set_mapping, _ = fake_backend
    set_mapping(suggest=SUGGEST)

    result = server.search_airports("北京")

    assert result["ok"] is True
    assert result["primary"] == "PEK"
    assert [a["code"] for a in result["airports"]] == ["PEK", "PKX"]


def test_search_lowest_price_tool(fake_backend):
    set_mapping, _ = fake_backend
    set_mapping(suggest=_suggest_router(SUGGEST, SUGGEST_HANGZHOU),
                getAsyncPrice=PRICE)

    result = server.search_lowest_price("北京", "杭州", "2026-12-21")

    assert result["ok"] is True
    assert result["price"] == 310
    assert result["hasPrice"] is True
    assert result["flightCode"] == "PEK_HGH_2026-12-21"


def test_search_lowest_price_tool_no_data(fake_backend):
    set_mapping, _ = fake_backend
    set_mapping(suggest=_suggest_router(SUGGEST, SUGGEST_HANGZHOU),
                getAsyncPrice={"data": {"asyncResultMap": {}}})

    result = server.search_lowest_price("北京", "杭州", "2026-12-21")

    assert result["ok"] is True
    assert result["price"] is None
    assert result["hasPrice"] is False
    assert "大兴" in result["note"]


def test_search_lowest_price_rejects_bad_date(fake_backend):
    set_mapping, _ = fake_backend
    set_mapping(suggest=SUGGEST)

    result = server.search_lowest_price("北京", "杭州", "2026/12/21")

    assert result["ok"] is False
    assert "YYYY-MM-DD" in result["error"]


def test_search_price_calendar_tool(fake_backend):
    set_mapping, calls = fake_backend

    def make_price(payload):
        return {"data": {"asyncResultMap": payload}}

    # 价格随日期不同
    set_mapping(
        suggest=_suggest_router(SUGGEST, SUGGEST_HANGZHOU),
        getAsyncPrice=make_price({
            "PEK_HGH_2026-12-21": {"price": "310"},
            "PEK_HGH_2026-12-22": {"price": "280"},
        }),
    )

    result = server.search_price_calendar("北京", "杭州", "2026-12-21", days=2)

    assert result["ok"] is True
    assert result["minPrice"] == 280
    assert result["cheapestDate"] == "2026-12-22"
    assert result["pricedCount"] == 2
    assert result["totalCount"] == 2


def test_search_price_calendar_rejects_bad_days(fake_backend):
    set_mapping, _ = fake_backend
    set_mapping(suggest=SUGGEST)

    result = server.search_price_calendar("北京", "杭州", "2026-12-21", days=99)

    assert result["ok"] is False
    assert "days" in result["error"]


def test_search_flights_tool(fake_backend):
    set_mapping, _ = fake_backend
    set_mapping(
        city_search={"result": [{"cityCode": "BJS", "cityName": "北京"}]},
        **{"search.htm": {"data": {"flight": [
            {"flightNo": "CZ8853", "airlineCode": "CZ",
             "depAirport": "PKX", "arrAirport": "HGH",
             "depTime": "2026-12-21 21:30:00", "arrTime": "2026-12-21 23:35:00",
             "cabin": {"price": 330, "specialType": "经济舱"}},
            {"flightNo": "MU5193", "airlineCode": "MU",
             "depAirport": "PEK", "arrAirport": "HGH",
             "depTime": "2026-12-21 07:25:00", "arrTime": "2026-12-21 09:30:00",
             "cabin": {"price": 380, "specialType": "经济舱"}},
        ]}}},
    )

    result = server.search_flights("北京", "杭州", "2026-12-21")

    assert result["ok"] is True
    assert result["count"] == 2
    assert result["minPrice"] == 330
    # 按价格升序
    assert result["flights"][0]["flightNo"] == "CZ8853"
    assert result["flights"][0]["depTerminal"] is None


def test_search_flights_tool_max_price_filter(fake_backend):
    set_mapping, _ = fake_backend
    set_mapping(
        city_search={"result": [{"cityCode": "BJS", "cityName": "北京"}]},
        **{"search.htm": {"data": {"flight": [
            {"flightNo": "A1", "cabin": {"price": 330}},
            {"flightNo": "A2", "cabin": {"price": 380}},
        ]}}},
    )

    result = server.search_flights("北京", "杭州", "2026-12-21", max_price=350)

    assert result["count"] == 1
    assert result["flights"][0]["flightNo"] == "A1"


def test_tool_errors_are_structured(fake_backend):
    set_mapping, _ = fake_backend
    set_mapping(suggest={"data": {"suggestData": {"places": []}}})

    result = server.search_airports("不存在城市xyz")

    assert result["ok"] is False
    assert result["errorType"] == "QunarError"
