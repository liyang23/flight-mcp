"""实时冒烟测试：访问真实去哪儿 / 飞猪接口。

默认跳过，用 ``-m live`` 显式启用：

    .venv/bin/python -m pytest tests/ -m live -v

这些测试会真实触网，可能被对方限流；不建议进 CI。
"""
from __future__ import annotations

import pytest

from qunar_flight.fliggy_client import FliggyClient
from qunar_flight.qunar_client import QunarClient

pytestmark = pytest.mark.live


def test_qunar_resolve_live():
    client = QunarClient()

    airports = client.resolve("北京")

    codes = [a.code for a in airports]
    assert "PEK" in codes
    assert "PKX" in codes


def test_qunar_price_live():
    client = QunarClient()

    quotes = client.query_prices("北京", "杭州", ["2026-12-21"])

    assert len(quotes) == 1
    assert quotes[0].flight_code == "PEK_HGH_2026-12-21"
    # 该航线通常有价；若因低价库覆盖变化而 MISS，只断言结构正确
    assert quotes[0].price is None or quotes[0].price > 0


def test_fliggy_search_live():
    client = FliggyClient()

    flights = client.search_flights("北京", "杭州", "2026-12-21")

    assert len(flights) > 0
    assert flights[0].flight_no
    assert flights[0].dep_time
