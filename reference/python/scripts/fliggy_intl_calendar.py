#!/usr/bin/env python3
"""飞猪国际机票低价日历查询

接口：
    GET https://r.fliggy.com/cheapestCalendar/pc
        ?bizType=1&searchBy=&depCityCode=BJS&arrCityCode=TYO
        &leaveDate=2026-12-15&calendarType=0&tripType=0

与国内列表接口（fliggy_fetch.py）的关键差异：

1. **bizType=1** 表示国际，bizType=0 为国内。用错会返回 failure。
2. **强配额限制**：服务端是令牌桶，约 5 分钟只放行 1 次请求。
   连续请求时第 1 次成功、第 2 次起返回 success=false / result=null，
   需静默等待约 5 分钟（一次成功会重置窗口）。
   因此调用必须串行、失败后退避重试，不能并发。
3. 返回的是 **未来 7 天**的最低价日历（票面价 + 税费），不是航班明细。

用法：
    python3 scripts/fliggy_intl_calendar.py --from 北京 --to 东京 --date 2026-12-15
    python3 scripts/fliggy_intl_calendar.py --from BJS --to TYO --date 2026-12-15 --json out.json
"""
import argparse
import json
import sys
import time
import urllib.parse
import urllib.request

CALENDAR_URL = "https://r.fliggy.com/cheapestCalendar/pc"

UA = ("Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 "
      "(KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36")

HEADERS = {
    "User-Agent": UA,
    "Accept": "application/json, text/javascript, */*; q=0.01",
    "Referer": "https://sijipiao.fliggy.com/",
}

# 服务端令牌桶冷却约 5 分钟；保守留出余量
COOLDOWN_SECONDS = 300


class FliggyError(RuntimeError):
    pass


def _get_json(url: str, timeout: int = 20) -> dict:
    req = urllib.request.Request(url, headers=HEADERS)
    with urllib.request.urlopen(req, timeout=timeout) as resp:
        raw = resp.read().decode("utf-8", errors="replace").strip()
    if raw.startswith("{"):
        return json.loads(raw)
    start, end = raw.find("("), raw.rfind(")")
    if start == -1 or end == -1:
        raise FliggyError(f"无法解析响应，前 300 字符: {raw[:300]}")
    return json.loads(raw[start + 1:end])


def resolve_city(name_or_code: str, timeout: int = 20) -> tuple:
    """解析城市码（复用国内脚本的逻辑，飞猪城市码与 IATA 不同）"""
    key = name_or_code.strip()
    if not key:
        raise FliggyError("城市名或三字码为空")
    if len(key) == 3 and key.isupper() and key.isascii():
        return key, key
    url = "https://sjipiao.alitrip.com/city_search.do?" + urllib.parse.urlencode(
        {"lines": "10", "_input_charset": "utf-8",
         "needProvince": "true", "q": key, "callback": "cb"})
    payload = _get_json(url, timeout=timeout)
    results = payload.get("result") or []
    if not results:
        raise FliggyError(f"查不到城市: {key}")
    for r in results:
        if r.get("cityName") == key:
            return r["cityCode"], r.get("cityName") or key
    first = results[0]
    return first["cityCode"], first.get("cityName") or key


def fetch_calendar(dep: str, arr: str, leave_date: str,
                    back_date: str = None, trip_type: int = 0,
                    timeout: int = 20) -> list:
    """取国际低价日历。返回 [] 表示被限流或该日期段无数据。"""
    dep_code, _ = resolve_city(dep, timeout=timeout)
    arr_code, _ = resolve_city(arr, timeout=timeout)

    params = {
        "bizType": "1",
        "searchBy": "",
        "depCityCode": dep_code,
        "arrCityCode": arr_code,
        "leaveDate": leave_date,
        "calendarType": "0",
        "tripType": str(trip_type),
    }
    if back_date:
        params["backDate"] = back_date

    payload = _get_json(CALENDAR_URL + "?" + urllib.parse.urlencode(params),
                        timeout=timeout)
    return payload.get("result") or []


def fetch_calendar_with_retry(dep: str, arr: str, leave_date: str,
                              back_date: str = None, trip_type: int = 0,
                              max_wait: int = 400, timeout: int = 20) -> list:
    """带退避重试的日历查询。

    被限流时（success=false）等待冷却后重试，直到 max_wait 秒。
    """
    deadline = time.time() + max_wait
    attempt = 0
    while True:
        attempt += 1
        rows = fetch_calendar(dep, arr, leave_date, back_date, trip_type, timeout)
        if rows:
            return rows
        if time.time() >= deadline:
            raise FliggyError(
                f"等待 {max_wait}s 后仍无数据（可能被限流，且该日期段确实无低价）")
        wait = min(COOLDOWN_SECONDS, max(30, deadline - time.time()))
        print(f"[重试 {attempt}] 无数据，可能是限流，等待 {int(wait)}s 后重试…",
              file=sys.stderr)
        time.sleep(wait)


def normalize(rows: list) -> list:
    out = []
    for r in rows:
        price = r.get("price")
        tax = r.get("tax")
        total = None
        if price is not None:
            total = price + (tax or 0)
        out.append({
            "leaveDate": r.get("leaveDate"),
            "backDate": r.get("backDate"),
            "depCityCode": r.get("depCityCode"),
            "arrCityCode": r.get("arrCityCode"),
            "price": price,
            "tax": tax,
            "totalPrice": total,
            "discount": r.get("discount"),
            "url": r.get("url"),
        })
    return out


def main():
    ap = argparse.ArgumentParser(description="飞猪国际机票低价日历")
    ap.add_argument("--from", dest="dep", required=True, help="出发城市（中文名或三字码）")
    ap.add_argument("--to", dest="arr", required=True, help="到达城市（中文名或三字码）")
    ap.add_argument("--date", required=True, help="出发日期 YYYY-MM-DD")
    ap.add_argument("--back-date", help="返程日期（往返时必填）")
    ap.add_argument("--max-wait", type=int, default=400,
                    help="被限流时最长等待秒数（默认 400）")
    ap.add_argument("--json", dest="json_out", help="把结果写入文件")
    args = ap.parse_args()

    trip_type = 1 if args.back_date else 0
    try:
        rows = fetch_calendar_with_retry(
            args.dep, args.arr, args.date, args.back_date,
            trip_type=trip_type, max_wait=args.max_wait)
    except FliggyError as e:
        print(f"[FAIL] {e}", file=sys.stderr)
        return 2
    except Exception as e:
        print(f"[FAIL] 请求异常: {type(e).__name__}: {e}", file=sys.stderr)
        return 2

    if not rows:
        print(f"[WARN] 无数据: {args.dep} -> {args.arr} @ {args.date}")
        return 1

    data = normalize(rows)
    if args.json_out:
        with open(args.json_out, "w", encoding="utf-8") as f:
            json.dump(data, f, ensure_ascii=False, indent=1)

    print(f"{'出发日期':<14}{'返程日期':<14}{'票面价':<10}{'税费':<10}{'合计'}")
    print("-" * 62)
    for r in data:
        print(f"{str(r['leaveDate']):<14}{str(r['backDate'] or '-'):<14}"
              f"{str(r['price']):<10}{str(r['tax']):<10}{r['totalPrice']}")
    totals = [r["totalPrice"] for r in data if r["totalPrice"] is not None]
    print(f"\n共 {len(data)} 天，最低价 {min(totals) if totals else 'N/A'}"
          f"，最高价 {max(totals) if totals else 'N/A'}")
    print("提示：该接口约 5 分钟仅放行 1 次请求，请勿高频轮询。")
    return 0


if __name__ == "__main__":
    sys.exit(main())
