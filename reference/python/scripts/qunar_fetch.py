#!/usr/bin/env python3
"""去哪儿国内机票最低价查询（免签名路径）

数据来源：
  1. 城市/机场码解析  GET  /touch/api/suggest?queryWord=<城市名>
  2. 航线最低价查询    POST /lowFlightInterface/api/getAsyncPrice

特点：无需登录态、无需任何签名、纯标准库实现。
注意：flightCode 必须是【机场三字码】，城市聚合码（BJS/SHA 城市义）查不到；
      低价库只覆盖主流机场，北京大兴(PKX)/上海浦东(PVG)/成都天府(TFU) 无数据，
      因此查出的价格可能高于该航线真实最低价。

用法：
    python3 scripts/qunar_fetch.py --from 北京 --to 杭州 --date 2026-12-20
    python3 scripts/qunar_fetch.py --from 杭州 --to 北京 --date 2026-12-20 --json out.json
    python3 scripts/qunar_fetch.py --from 北京 --to 杭州 --dates 2026-12-20,2026-12-21
"""
import argparse
import json
import sys
import urllib.parse
import urllib.request

SUGGEST_URL = "https://m.flight.qunar.com/touch/api/suggest"
PRICE_URL = "https://m.flight.qunar.com/lowFlightInterface/api/getAsyncPrice"

UA = ("Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 "
      "(KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36")

HEADERS = {
    "User-Agent": UA,
    "Accept": "application/json, text/javascript, */*; q=0.01",
    "Referer": "https://m.flight.qunar.com/",
}

# 一次批量查询的条数上限，超过会被服务端丢弃
BATCH_LIMIT = 25


class QunarError(RuntimeError):
    pass


def _get_json(url: str, timeout: int = 20) -> dict:
    req = urllib.request.Request(url, headers=HEADERS)
    with urllib.request.urlopen(req, timeout=timeout) as resp:
        raw = resp.read().decode("utf-8", errors="replace").strip()
    if raw.startswith("{"):
        return json.loads(raw)
    start, end = raw.find("("), raw.rfind(")")
    if start == -1 or end == -1:
        raise QunarError(f"无法解析响应，前 300 字符: {raw[:300]}")
    return json.loads(raw[start + 1:end])


def _post_json(url: str, payload: dict, timeout: int = 25) -> dict:
    data = json.dumps(payload, ensure_ascii=False).encode("utf-8")
    headers = dict(HEADERS)
    headers["Content-Type"] = "application/json"
    req = urllib.request.Request(url, data=data, headers=headers)
    with urllib.request.urlopen(req, timeout=timeout) as resp:
        return json.loads(resp.read().decode("utf-8", errors="replace"))


def resolve_airport(name_or_code: str, timeout: int = 20) -> tuple:
    """把城市名或三字码解析为 (airport_code, display_name)

    去哪儿对机场的编码就是 IATA 三字码（北京=PEK 首都，上海=SHA 虹桥，
    成都=CTU 双流）。纯大写三字母视为已给码，但仍通过接口校验并取回标准名称。
    """
    key = (name_or_code or "").strip()
    if not key:
        raise QunarError("城市名或三字码为空")

    url = SUGGEST_URL + "?" + urllib.parse.urlencode({"queryWord": key})
    payload = _get_json(url, timeout=timeout)
    places = ((payload.get("data") or {}).get("suggestData") or {}).get("places") or []

    # 城市聚合码：去哪儿约定等于主机场码，低价库只认这种形态
    for p in places:
        if p.get("type") == 1 and not (p.get("suggestSearch") or {}).get("isInter"):
            return p["code"], p.get("cityName") or key

    # 直接给三字码
    if len(key) == 3 and key.isupper() and key.isascii():
        for p in places:
            if p.get("code") == key:
                return key, p.get("cityName") or p.get("airportName") or key
        return key, key

    if places:
        p = places[0]
        return p.get("code"), p.get("cityName") or p.get("airportName") or key
    raise QunarError(f"查不到城市或机场: {key}")


def fetch_prices(dep: str, arr: str, dates: list, timeout: int = 25) -> list:
    """批量查询多条「航线+日期」的最低价

    返回 [{flightCode, dep, arr, date, price}, ...]，price 为 int 或 None
    """
    dep_code, dep_name = resolve_airport(dep, timeout=timeout)
    arr_code, arr_name = resolve_airport(arr, timeout=timeout)

    codes = [f"{dep_code}_{arr_code}_{d}" for d in dates]
    results = {}

    for i in range(0, len(codes), BATCH_LIMIT):
        chunk = codes[i:i + BATCH_LIMIT]
        payload = {
            "b": {
                "timeout": 10000,
                "simpleData": "yes",
                "t": "f_urInfo_superLow_async",
                "flightInfo": [
                    {"flightCode": c, "price": 0,
                     "jumpUrl": f"https://touch.qunar.com/lowFlight/flightList"
                                f"?dep={urllib.parse.quote(dep_name)}"
                                f"&arr={urllib.parse.quote(arr_name)}"
                                f"&startDate={c.rsplit('_', 1)[-1]}"}
                    for c in chunk
                ],
            },
            "c": {},
        }
        resp = _post_json(PRICE_URL, payload, timeout=timeout)
        amap = ((resp.get("data") or {}).get("asyncResultMap")) or {}
        for code in chunk:
            hit = amap.get(code)
            price = None
            if hit:
                try:
                    price = int(str(hit.get("price")).strip())
                except (TypeError, ValueError):
                    price = None
            results[code] = price

    out = []
    for code in codes:
        d = code.rsplit("_", 1)[-1]
        out.append({
            "flightCode": code,
            "dep": dep_name, "arr": arr_name,
            "depAirport": dep_code, "arrAirport": arr_code,
            "date": d, "price": results.get(code),
        })
    return out


def main():
    ap = argparse.ArgumentParser(description="去哪儿国内机票最低价查询")
    ap.add_argument("--from", dest="dep", required=True,
                    help="出发城市或机场（中文名 / 三字码，如 北京 / PEK）")
    ap.add_argument("--to", dest="arr", required=True,
                    help="到达城市或机场")
    ap.add_argument("--date", help="出发日期 YYYY-MM-DD")
    ap.add_argument("--dates", help="多个日期，逗号分隔（与 --date 二选一）")
    ap.add_argument("--json", dest="json_out", help="把结果写入 JSON 文件")
    ap.add_argument("--max-price", type=float, help="只保留价格 <= 该值的结果")
    ap.add_argument("--min-price", type=float, help="只保留价格 >= 该值的结果")
    args = ap.parse_args()

    if args.date:
        dates = [args.date.strip()]
    elif args.dates:
        dates = [d.strip() for d in args.dates.split(",") if d.strip()]
    else:
        ap.error("需要 --date 或 --dates")
    if not dates:
        ap.error("日期为空")

    try:
        rows = fetch_prices(args.dep, args.arr, dates)
    except QunarError as e:
        print(f"[FAIL] {e}", file=sys.stderr)
        return 2
    except Exception as e:
        print(f"[FAIL] 请求异常: {type(e).__name__}: {e}", file=sys.stderr)
        return 2

    if args.min_price is not None:
        rows = [r for r in rows
                if r["price"] is not None and r["price"] >= args.min_price]
    if args.max_price is not None:
        rows = [r for r in rows
                if r["price"] is not None and r["price"] <= args.max_price]

    if args.json_out:
        with open(args.json_out, "w", encoding="utf-8") as f:
            json.dump(rows, f, ensure_ascii=False, indent=1)

    print(f"{'日期':<12}{'航线':<14}{'最低价'}")
    print("-" * 42)
    for r in rows:
        route = f"{r['depAirport']}-{r['arrAirport']}"
        price = r["price"] if r["price"] is not None else "无数据"
        print(f"{r['date']:<12}{route:<14}{price}")

    hits = [r for r in rows if r["price"] is not None]
    if hits:
        lo = min(hits, key=lambda x: x["price"])
        print(f"\n共 {len(hits)}/{len(rows)} 个日期有价，"
              f"最低 {lo['price']}（{lo['date']}）")
    else:
        print(f"\n共 {len(rows)} 个日期，均无价格数据")
        print("提示：低价库只覆盖主流机场，"
              "北京大兴(PKX)/上海浦东(PVG)/成都天府(TFU) 等无数据")
    return 0 if hits else 1


if __name__ == "__main__":
    sys.exit(main())
