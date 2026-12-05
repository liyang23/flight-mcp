"""去哪儿 + 飞猪机票查询 MCP 服务。

工具分层：

* **去哪儿（聚合低价）**
  - ``search_lowest_price``     指定航线 + 日期的最低价（免签名，始终可用）
  - ``search_price_calendar``   多日期扫描最低价（免签名，始终可用）
  - ``search_airports``         城市下的全部机场码
* **飞猪（完整航班明细）**
  - ``search_flights``           完整航班列表（航班号/时刻/航站楼/机型，免登录）
* **去哪儿（登录态完整列表，C 路线）**
  - ``search_qunar_flights``     去哪儿自己的完整列表（需人工登录一次）

启动：``python -m qunar_flight.server``（stdio）或通过 MCP 宿主配置。
"""
from __future__ import annotations

import os
import re
from typing import Any

from mcp.server.mcpserver import MCPServer

from .fliggy_client import FliggyClient, FliggyError
from .qunar_client import QunarClient, QunarError
from .qunar_session import LoginRequired, QunarSession, SessionError

DATE_RE = re.compile(r"^\d{4}-\d{2}-\d{2}$")

mcp = MCPServer(
    name="qunar-flight",
    title="去哪儿 / 飞猪机票查询",
    instructions=(
        "机票价格与航班查询服务。\n\n"
        "推荐用法：\n"
        "1. 先用 `search_airports` 确认城市下的机场码（如北京有 PEK/PKX）。\n"
        "2. 要**最低价**用 `search_lowest_price`（去哪儿聚合价，可低于单一渠道）。\n"
        "3. 要**完整航班明细**（航班号/时刻/航站楼/机型）用 `search_flights`（飞猪）。\n"
        "4. `search_qunar_flights` 是去哪儿自有列表，需先人工登录一次。\n\n"
        "注意：去哪儿低价库只覆盖主流机场（不含大兴/浦东/天府），"
        "且不含城际短途航线，可能查不到价。"
    ),
)


_qunar = QunarClient()
_fliggy = FliggyClient()
_session: QunarSession | None = None


def _get_session() -> QunarSession:
    """惰性创建去哪儿登录态会话（进程内复用）。"""
    global _session
    if _session is None:
        _session = QunarSession(
            user_data_dir=os.environ.get(
                "QUNAR_PROFILE_DIR", "~/.qunar-flight/profile"),
            headless=os.environ.get("QUNAR_HEADLESS", "0") == "1",
        )
    return _session


def _validate_dates(dates: list[str]) -> list[str]:
    cleaned = [d.strip() for d in dates if d and d.strip()]
    invalid = [d for d in cleaned if not DATE_RE.match(d)]
    if invalid:
        raise ValueError(f"日期格式必须是 YYYY-MM-DD，非法值: {invalid}")
    if not cleaned:
        raise ValueError("日期列表为空")
    return cleaned


def _err(exc: Exception) -> dict:
    return {"ok": False, "error": str(exc), "errorType": type(exc).__name__}


# ---------------------------------------------------------------------- #
# 去哪儿：城市 / 机场
# ---------------------------------------------------------------------- #

@mcp.tool(
    title="查询城市下的机场",
    description="把城市名解析为去哪儿机场三字码列表。"
                "返回 type=city 的城市聚合码（等于主机场码）和该城市下的全部机场。"
                "例如北京返回 PEK（首都）与 PKX（大兴）。",
)
def search_airports(city: str) -> dict:
    try:
        airports = _qunar.resolve(city)
    except QunarError as exc:
        return _err(exc)
    except Exception as exc:  # noqa: BLE001
        return _err(exc)

    return {
        "ok": True,
        "query": city,
        "primary": next((a.code for a in airports if a.kind == "city"),
                        airports[0].code if airports else None),
        "airports": [
            {"code": a.code, "name": a.name, "kind": a.kind, "city": a.city}
            for a in airports
        ],
    }


# ---------------------------------------------------------------------- #
# 去哪儿：最低价
# ---------------------------------------------------------------------- #

@mcp.tool(
    title="查询航线最低价",
    description="查询去哪儿聚合的指定「航线 + 日期」最低价（免签名，无需登录）。"
                "dep/arr 可用中文城市名或机场三字码。"
                "all_airports=true 时会把两个城市下所有机场组合都查一遍取最低。"
                "返回的 price 为含税最低价，无数据时 price 为 null。",
)
def search_lowest_price(
    dep: str,
    arr: str,
    date: str,
    all_airports: bool = False,
) -> dict:
    try:
        dates = _validate_dates([date])
        if all_airports:
            quotes = _qunar.query_prices_all_airports(dep, arr, dates)
        else:
            quotes = _qunar.query_prices(dep, arr, dates)
    except (QunarError, ValueError) as exc:
        return _err(exc)
    except Exception as exc:  # noqa: BLE001
        return _err(exc)

    priced = [q for q in quotes if q.price is not None]
    return {
        "ok": True,
        "dep": dep,
        "arr": arr,
        "date": dates[0],
        "price": priced[0].price if priced else None,
        "flightCode": priced[0].flight_code if priced else None,
        "quote": quotes[0].as_dict() if quotes else None,
        "hasPrice": bool(priced),
        "note": (
            "去哪儿低价库只覆盖主流机场，北京大兴(PKX)/上海浦东(PVG)/"
            "成都天府(TFU)及多数城际短途航线无数据；"
            "有价时为该机场组合的当日最低报价，不保证可出票。"
            if not priced else
            "最低价为去哪儿聚合的跨渠道报价，可能低于飞猪等单一渠道。"
        ),
    }


@mcp.tool(
    title="扫描多日期最低价",
    description="在给定日期区间（最多 31 天）内扫描去哪儿最低价，"
                "用于找出某条航线的低价日期。日期格式 YYYY-MM-DD。",
)
def search_price_calendar(
    dep: str,
    arr: str,
    start_date: str,
    days: int = 7,
    all_airports: bool = False,
) -> dict:
    try:
        start = _validate_dates([start_date])[0]
        if days < 1 or days > 31:
            raise ValueError("days 必须在 1..31 之间")
    except ValueError as exc:
        return _err(exc)

    import datetime as _dt
    base = _dt.date.fromisoformat(start)
    dates = [(base + _dt.timedelta(days=i)).isoformat() for i in range(days)]

    try:
        if all_airports:
            quotes = _qunar.query_prices_all_airports(dep, arr, dates)
        else:
            quotes = _qunar.query_prices(dep, arr, dates)
    except QunarError as exc:
        return _err(exc)
    except Exception as exc:  # noqa: BLE001
        return _err(exc)

    priced = [q for q in quotes if q.price is not None]
    return {
        "ok": True,
        "dep": dep,
        "arr": arr,
        "startDate": start,
        "days": days,
        "results": [q.as_dict() for q in quotes],
        "minPrice": min((q.price for q in priced), default=None),
        "cheapestDate": (
            min(priced, key=lambda q: q.price).date if priced else None
        ),
        "pricedCount": len(priced),
        "totalCount": len(quotes),
    }


# ---------------------------------------------------------------------- #
# 飞猪：完整航班列表
# ---------------------------------------------------------------------- #

@mcp.tool(
    title="查询完整航班明细",
    description="查询飞猪的完整航班列表（免登录）：航班号、航司、起降机场与航站楼、"
                "起降时刻、机型、经停、舱位、价格。"
                "dep/arr 可用中文城市名或飞猪城市码；飞猪城市码与 IATA 不同，"
                "中文名会自动解析。",
)
def search_flights(
    dep: str,
    arr: str,
    date: str,
    max_price: float | None = None,
    limit: int = 30,
) -> dict:
    try:
        dates = _validate_dates([date])
    except ValueError as exc:
        return _err(exc)

    try:
        flights = _fliggy.search_flights(dep, arr, dates[0])
    except FliggyError as exc:
        return _err(exc)
    except Exception as exc:  # noqa: BLE001
        return _err(exc)

    if max_price is not None:
        flights = [f for f in flights
                   if f.price is not None and f.price <= max_price]
    flights.sort(key=lambda f: (f.price is None, f.price or 0))
    if limit and limit > 0:
        flights = flights[:limit]

    priced = [f.price for f in flights if f.price is not None]
    return {
        "ok": True,
        "dep": dep,
        "arr": arr,
        "date": dates[0],
        "count": len(flights),
        "minPrice": min(priced) if priced else None,
        "maxPrice": max(priced) if priced else None,
        "flights": [f.as_dict() for f in flights],
    }


# ---------------------------------------------------------------------- #
# 去哪儿：登录态完整列表
# ---------------------------------------------------------------------- #

@mcp.tool(
    title="查询去哪儿完整航班列表",
    description="查询去哪儿自有的完整航班列表（需登录态）。"
                "首次使用会弹出浏览器窗口，需人工完成：拖动滑块 + 输入短信验证码。"
                "登录态会持久化，后续调用自动复用。"
                "如果返回 errorType=LoginRequired，请再次调用本工具完成登录。",
)
def search_qunar_flights(
    dep: str,
    arr: str,
    date: str,
    allow_login_prompt: bool = True,
) -> dict:
    try:
        dates = _validate_dates([date])
    except ValueError as exc:
        return _err(exc)

    session = _get_session()
    try:
        result = session.search_flights(dep, arr, dates[0])
    except LoginRequired as exc:
        if not allow_login_prompt:
            return _err(exc)
        try:
            session.ensure_login(dep, arr, dates[0])
            result = session.search_flights(dep, arr, dates[0])
        except (LoginRequired, SessionError) as login_exc:
            return _err(login_exc)
    except SessionError as exc:
        return _err(exc)
    except Exception as exc:  # noqa: BLE001
        return _err(exc)

    priced = [f.price for f in result.flights if f.price is not None]
    return {
        "ok": result.ok,
        "code": result.code,
        "msg": result.msg,
        "dep": dep,
        "arr": arr,
        "date": dates[0],
        "count": len(result.flights),
        "minPrice": min(priced) if priced else None,
        "flights": [f.as_dict() for f in result.flights],
    }


def main() -> None:
    """以 stdio 方式启动 MCP 服务。"""
    mcp.run()


if __name__ == "__main__":
    main()
