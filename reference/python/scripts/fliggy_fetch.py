#!/usr/bin/env python3
"""飞猪国内机票列表查询（可行性验证版）

数据来源：
  1. 城市码解析  https://sjipiao.alitrip.com/city_search.do?q=<城市名>
  2. 机票列表    https://sjipiao.fliggy.com/searchow/search.htm?depCity=..&arrCity=..

特点：无需登录态、无需 mtop 签名、纯标准库实现。
注意：城市码是飞猪自有编码，与 IATA 不一致（西安 = SIA 而非 XIY），
      必须通过 city_search.do 解析，不能直接套 IATA 码。

用法：
    python3 scripts/fliggy_fetch.py --from 北京 --to 杭州 --date 2026-12-05
    python3 scripts/fliggy_fetch.py --from BJS --to HGH --date 2026-12-05 --json out.json
    python3 scripts/fliggy_fetch.py --from 北京 --to 西安 --date 2026-12-20 --min-price 300
"""
import argparse
import json
import sys
import urllib.parse
import urllib.request

SEARCH_URL = "https://sjipiao.fliggy.com/searchow/search.htm"
CITY_SEARCH_URL = "https://sjipiao.alitrip.com/city_search.do"

UA = ("Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 "
      "(KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36")

HEADERS = {
    "User-Agent": UA,
    "Accept": "application/json, text/javascript, */*; q=0.01",
    "Referer": "https://sjipiao.fliggy.com/",
}


class FliggyError(RuntimeError):
    pass


def _get_json(url: str, timeout: int = 25, referer: str = None) -> dict:
    """请求并解析 JSON / JSONP 响应"""
    headers = dict(HEADERS)
    if referer:
        headers["Referer"] = referer
    req = urllib.request.Request(url, headers=headers)
    with urllib.request.urlopen(req, timeout=timeout) as resp:
        raw = resp.read().decode("utf-8", errors="replace")
    raw = raw.strip()
    if raw.startswith("{"):
        return json.loads(raw)
    # JSONP: cb({...})
    start, end = raw.find("("), raw.rfind(")")
    if start == -1 or end == -1:
        raise FliggyError(f"无法解析响应，前 300 字符: {raw[:300]}")
    return json.loads(raw[start + 1:end])


def resolve_city(name_or_code: str, timeout: int = 20) -> tuple:
    """把城市名或三字码解析为 (cityCode, cityName)

    城市码是飞猪自有编码（如 西安=SIA），与 IATA 不同（IATA 为 XIY），
    因此中文名必须走 city_search.do 解析。
    """
    key = name_or_code.strip()
    if not key:
        raise FliggyError("城市名或三字码为空")

    # 纯大写三字母视为已给码，但仍用接口校验并取回标准名称
    if len(key) == 3 and key.isupper() and key.isascii():
        candidates = [key]
        try:
            # 用接口反查名称；查不到就按原样使用
            for r in _get_json(
                CITY_SEARCH_URL + "?" + urllib.parse.urlencode(
                    {"lines": "10", "_input_charset": "utf-8",
                     "needProvince": "true", "q": key, "callback": "cb"}),
                timeout=timeout).get("result") or []:
                if r.get("cityCode") == key:
                    return key, r.get("cityName") or key
        except Exception:
            pass
        return key, key

    payload = _get_json(
        CITY_SEARCH_URL + "?" + urllib.parse.urlencode(
            {"lines": "10", "_input_charset": "utf-8",
             "needProvince": "true", "q": key, "callback": "cb"}),
        timeout=timeout)
    results = payload.get("result") or []
    if not results:
        raise FliggyError(f"查不到城市: {key}")
    # 优先精确匹配名称
    for r in results:
        if r.get("cityName") == key:
            return r["cityCode"], r["cityName"]
    first = results[0]
    return first["cityCode"], first.get("cityName") or key


def build_params(dep_code: str, dep_name: str, arr_code: str, arr_name: str,
                 date: str, trip_type: int = 0) -> dict:
    return {
        "tbpm": "3",
        "tripType": str(trip_type),
        "depCity": dep_code,
        "depCityName": dep_name,
        "arrCity": arr_code,
        "arrCityName": arr_name,
        "depDate": date,
        "searchSource": "99",
        "needMemberPrice": "true",
        "_input_charset": "utf-8",
    }


def fetch(dep: str, arr: str, date: str, trip_type: int = 0,
          timeout: int = 25) -> dict:
    """查询机票列表，dep/arr 可为中文城市名或三字码"""
    dep_code, dep_name = resolve_city(dep, timeout=timeout)
    arr_code, arr_name = resolve_city(arr, timeout=timeout)

    params = build_params(dep_code, dep_name, arr_code, arr_name, date, trip_type)
    url = SEARCH_URL + "?" + urllib.parse.urlencode(params)
    payload = _get_json(
        url, timeout=timeout,
        referer=("https://sjipiao.fliggy.com/homeow/trip_flight_search.htm"
                 f"?tripType={trip_type}&depCity={dep_code}"
                 f"&arrCity={arr_code}&depDate={date}"))

    if payload.get("errorMsg"):
        raise FliggyError(f"接口返回错误: {payload.get('errorMsg')}")
    return payload


def normalize(payload: dict) -> list:
    """把接口返回压成扁平、可读的机票行"""
    data = payload.get("data") or payload
    airline = data.get("aircodeNameMap") or {}
    airports = data.get("airportMap") or {}
    rows = []
    for f in data.get("flight") or []:
        cabin = f.get("cabin") or {}
        price = cabin.get("price")
        if price is None:
            price = cabin.get("ticketPrice")
        if price is None:
            price = cabin.get("buildPrice")
        rows.append({
            "flightNo": f.get("flightNo"),
            "airline": airline.get(f.get("airlineCode")) or f.get("airlineCode"),
            "depTime": f.get("depTime"),
            "arrTime": f.get("arrTime"),
            "depAirport": f.get("depAirport"),
            "depAirportName": airports.get(f.get("depAirport")) or f.get("depAirport"),
            "depTerm": f.get("depTerm"),
            "arrAirport": f.get("arrAirport"),
            "arrAirportName": airports.get(f.get("arrAirport")) or f.get("arrAirport"),
            "arrTerm": f.get("arrTerm"),
            "stop": f.get("stop"),
            "flightType": f.get("flightType"),
            "cabinType": cabin.get("specialType"),
            "price": price,
            "discount": cabin.get("discount"),
            "hasMemberPrice": cabin.get("hasMemberPrice"),
            "agentId": cabin.get("agentId"),
            "otaItemId": cabin.get("otaItemId"),
        })
    return rows


def main():
    ap = argparse.ArgumentParser(description="飞猪国内机票列表查询")
    ap.add_argument("--from", dest="dep", required=True,
                    help="出发城市（中文名或三字码，如 北京 / BJS）")
    ap.add_argument("--to", dest="arr", required=True,
                    help="到达城市（中文名或三字码）")
    ap.add_argument("--date", required=True, help="出发日期 YYYY-MM-DD")
    ap.add_argument("--round-trip", action="store_true", help="往返（tripType=1）")
    ap.add_argument("--min-price", type=float, help="只显示价格 <= 该值的航班")
    ap.add_argument("--max-price", type=float, help="只显示价格 >= 该值的航班")
    ap.add_argument("--json", dest="json_out", help="把原始响应写入文件")
    ap.add_argument("--rows-json", dest="rows_json", help="把规整后的结果写入文件")
    args = ap.parse_args()

    try:
        payload = fetch(args.dep, args.arr, args.date,
                         trip_type=1 if args.round_trip else 0)
    except FliggyError as e:
        print(f"[FAIL] {e}", file=sys.stderr)
        return 2
    except Exception as e:
        print(f"[FAIL] 请求异常: {type(e).__name__}: {e}", file=sys.stderr)
        return 2

    if args.json_out:
        with open(args.json_out, "w", encoding="utf-8") as f:
            json.dump(payload, f, ensure_ascii=False, indent=1)

    rows = normalize(payload)
    if args.rows_json:
        with open(args.rows_json, "w", encoding="utf-8") as f:
            json.dump(rows, f, ensure_ascii=False, indent=1)

    if args.min_price is not None:
        rows = [r for r in rows if r["price"] is not None and r["price"] >= args.min_price]
    if args.max_price is not None:
        rows = [r for r in rows if r["price"] is not None and r["price"] <= args.max_price]

    if not rows:
        print(f"[WARN] 无匹配航班: {args.dep} -> {args.arr} @ {args.date}")
        print("       可能原因：该日期无航班 / 城市名无法解析 / 价格区间过窄")
        return 1

    print(f"{'航班':<9}{'航司':<7}{'航线':<14}{'起飞':<8}{'到达':<8}"
          f"{'航站':<9}{'经停':<5}{'舱位':<10}{'价格'}")
    print("-" * 88)
    for r in sorted(rows, key=lambda x: (x["price"] is None, x["price"] or 0)):
        route = f"{r['depAirport']}-{r['arrAirport']}"
        term = f"{r['depTerm']}/{r['arrTerm']}"
        print(f"{str(r['flightNo']):<9}{str(r['airline']):<7}{route:<14}"
              f"{str(r['depTime'])[-5:]:<8}{str(r['arrTime'])[-5:]:<8}"
              f"{term:<9}{str(r['stop']):<5}{str(r['cabinType']):<10}{r['price']}")
    prices = [r["price"] for r in rows if r["price"] is not None]
    print(f"\n共 {len(rows)} 个航班，最低价 {min(prices) if prices else 'N/A'}"
          f"，最高价 {max(prices) if prices else 'N/A'}")
    return 0


if __name__ == "__main__":
    sys.exit(main())
