"""飞猪客户端单元测试（离线，用固定 JSON 夹具）。"""
from __future__ import annotations

import json

import pytest

from qunar_flight.fliggy_client import FliggyClient, FliggyError, normalize_flights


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
def fake_urlopen(monkeypatch):
    def _install(mapping: dict):
        calls: list[dict] = []

        def _urlopen(req, timeout=None):
            calls.append({"url": req.full_url, "headers": dict(req.headers)})
            for keyword, payload in mapping.items():
                if keyword in req.full_url:
                    return FakeResponse(payload)
            raise AssertionError(f"未预期的请求: {req.full_url}")

        monkeypatch.setattr("urllib.request.urlopen", _urlopen)
        return calls
    return _install


def test_resolve_city_uses_fliggy_code(fake_urlopen, fliggy_fixtures):
    fake_urlopen({"city_search": fliggy_fixtures["city_search_xian"]})
    client = FliggyClient()

    city = client.resolve_city("西安")

    # 飞猪城市码与 IATA 不同：西安 = SIA，而非 XIY
    assert city.code == "SIA"
    assert city.name == "西安"


def test_resolve_city_accepts_given_code(fake_urlopen, fliggy_fixtures):
    fake_urlopen({"city_search": fliggy_fixtures["city_search_xian"]})
    client = FliggyClient()

    city = client.resolve_city("SIA")

    assert city.code == "SIA"
    assert city.name == "西安"


def test_resolve_unknown_city_raises(fake_urlopen):
    fake_urlopen({"city_search": {"result": []}})
    client = FliggyClient()

    with pytest.raises(FliggyError, match="查不到城市"):
        client.resolve_city("不存在城市xyz")


def test_search_flights_normalizes_rows(fake_urlopen, fliggy_fixtures):
    fake_urlopen({
        "city_search": fliggy_fixtures["city_search_xian"],
        "search.htm": fliggy_fixtures["search_two_flights"],
    })
    client = FliggyClient()

    flights = client.search_flights("北京", "杭州", "2026-12-21")

    assert len(flights) == 2
    first = flights[0]
    assert first.flight_no == "CZ8853"
    assert first.airline == "南方航空"
    assert first.dep_airport == "PKX"
    assert first.dep_airport_name == "北京大兴"
    assert first.dep_terminal == "T4"
    assert first.arr_airport == "HGH"
    assert first.arr_terminal == "T4"
    assert first.price == 330
    assert first.cabin_type == "经济舱"

    # ticketPrice 回退
    assert flights[1].price == 400


def test_normalize_flights_handles_missing_price():
    payload = {
        "data": {
            "flight": [
                {"flightNo": "XX0001", "airlineCode": "XX", "cabin": {}},
            ]
        }
    }

    flights = normalize_flights(payload)

    assert len(flights) == 1
    assert flights[0].price is None
    assert flights[0].flight_no == "XX0001"


def test_search_flights_raises_on_error_message(fake_urlopen):
    fake_urlopen({
        "city_search": {"result": [{"cityCode": "BJS", "cityName": "北京"}]},
        "search.htm": {"errorMsg": "参数错误"},
    })
    client = FliggyClient()

    with pytest.raises(FliggyError, match="接口返回错误"):
        client.search_flights("北京", "杭州", "2026-12-21")
