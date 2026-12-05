"""去哪儿登录态会话单元测试（不启动浏览器、不触网）。"""
from __future__ import annotations

import json

import pytest

from qunar_flight.qunar_session import (
    LoginRequired,
    QunarSession,
    SessionError,
    normalize_qunar_flights,
)


def test_normalize_qunar_flights_maps_fields():
    raw = [{
        "flightCode": "MF8561",
        "airlineName": "厦门航空",
        "depAirportName": "北京大兴",
        "depTerminal": "T4",
        "depTime": "08:00",
        "arrAirportName": "杭州萧山",
        "arrTerminal": "T2",
        "arrTime": "10:10",
        "duration": "2时10分",
        "stop": "0",
        "planeType": "737-800",
        "price": "330",
    }]

    flights = normalize_qunar_flights(raw)

    assert len(flights) == 1
    flight = flights[0]
    assert flight.flight_no == "MF8561"
    assert flight.airline == "厦门航空"
    assert flight.dep_airport == "北京大兴"
    assert flight.dep_terminal == "T4"
    assert flight.dep_time == "08:00"
    assert flight.arr_airport == "杭州萧山"
    assert flight.arr_terminal == "T2"
    assert flight.arr_time == "10:10"
    assert flight.duration == "2时10分"
    assert flight.stops == "0"
    assert flight.aircraft == "737-800"
    assert flight.price == 330


def test_normalize_qunar_flights_handles_missing_fields():
    flights = normalize_qunar_flights([{"flightNo": "XX123"}])

    assert len(flights) == 1
    assert flights[0].flight_no == "XX123"
    assert flights[0].price is None
    assert flights[0].airline is None


def test_normalize_qunar_flights_empty():
    assert normalize_qunar_flights([]) == []


class FakePage:
    """模拟 Playwright page。"""

    def __init__(self, bella_result=None, bella_missing=False):
        self._bella_result = bella_result
        self._bella_missing = bella_missing
        self.evaluated = []

    def wait_for_function(self, expression, timeout=None):
        if self._bella_missing:
            raise RuntimeError("timeout")

    def evaluate(self, expression, arg=None):
        self.evaluated.append((expression, arg))
        if "window.Bella" in expression and "typeof" in expression:
            return "undefined" if self._bella_missing else "function"
        if "window.Bella" in expression:
            if self._bella_missing:
                raise RuntimeError("Bella missing")
            body = dict(arg)
            body["Bella"] = self._bella_result or "1683616182042##sha1##env##nonce##keys"
            return body
        return ""

    def on(self, event, handler):
        pass

    def remove_listener(self, event, handler):
        pass


def test_build_body_adds_bella():
    session = QunarSession()
    page = FakePage()

    body = session._build_body(page, "北京", "杭州", "2026-12-21", 0, 5)

    assert body["Bella"]
    assert body["arrCity"] == "杭州"
    assert body["depCity"] == "北京"
    assert body["goDate"] == "2026-12-21"
    assert body["firstRequest"] is True
    assert body["from"] == "touch_index_search"


def test_build_body_raises_when_bella_unavailable():
    session = QunarSession()
    page = FakePage(bella_missing=True)

    with pytest.raises(SessionError, match="Bella"):
        session._build_body(page, "北京", "杭州", "2026-12-21", 0, 5)


def test_looks_logged_in_rejects_anonymous_page():
    session = QunarSession()

    class TextPage(FakePage):
        def evaluate(self, expression, arg=None):
            if "innerText" in expression:
                return ("北京杭州\n\n12-21\n\n周一\n\n￥310\n\n更多日期\n\n"
                        "【登录优惠活动】登录购票可享受更多优惠")
            return ""

    assert session._looks_logged_in(TextPage()) is False


def test_looks_logged_in_accepts_logged_page():
    session = QunarSession()

    class TextPage(FakePage):
        def evaluate(self, expression, arg=None):
            if "innerText" in expression:
                return "北京杭州\n\n08:00\n\n北京大兴\n\n330\n\n起飞"
            return ""

    assert session._looks_logged_in(TextPage()) is True


def test_search_flights_detects_login_page(monkeypatch):
    session = QunarSession()
    page = FakePage()
    session._page = page
    session._ensure_page = lambda: page  # type: ignore[assignment]
    session._collect_headers = lambda *a, **k: {}  # type: ignore[assignment]
    session._collect_cookies = lambda *a, **k: ""  # type: ignore[assignment]

    monkeypatch.setattr(
        session, "_post",
        lambda *a, **k: "<!DOCTYPE html><html><body>登录</body></html>")

    with pytest.raises(LoginRequired, match="登录态"):
        session.search_flights("北京", "杭州", "2026-12-21")


def test_search_flights_parses_success(monkeypatch):
    session = QunarSession()
    page = FakePage()
    session._page = page
    session._ensure_page = lambda: page  # type: ignore[assignment]
    session._collect_headers = lambda *a, **k: {}  # type: ignore[assignment]
    session._collect_cookies = lambda *a, **k: ""  # type: ignore[assignment]

    payload = {
        "code": 0,
        "ret": True,
        "msg": "查询成功!",
        "data": {
            "flights": [{
                "flightCode": "MF8561",
                "airlineName": "厦门航空",
                "price": "330",
            }]
        },
    }
    monkeypatch.setattr(session, "_post",
                        lambda *a, **k: json.dumps(payload, ensure_ascii=False))

    result = session.search_flights("北京", "杭州", "2026-12-21")

    assert result.ok is True
    assert result.code == 0
    assert len(result.flights) == 1
    assert result.flights[0].flight_no == "MF8561"


def test_search_flights_returns_code8_without_raising(monkeypatch):
    session = QunarSession()
    page = FakePage()
    session._page = page
    session._ensure_page = lambda: page  # type: ignore[assignment]
    session._collect_headers = lambda *a, **k: {}  # type: ignore[assignment]
    session._collect_cookies = lambda *a, **k: ""  # type: ignore[assignment]

    payload = {"code": 8, "ret": False, "msg": "成功", "data": None}
    monkeypatch.setattr(session, "_post",
                        lambda *a, **k: json.dumps(payload, ensure_ascii=False))

    result = session.search_flights("北京", "杭州", "2026-12-21")

    assert result.ok is False
    assert result.code == 8
    assert result.flights == []
