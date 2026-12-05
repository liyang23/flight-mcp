# —— 迁移自 /tmp/fzcap（2026-12-05）：原硬编码路径已改为环境变量驱动 ——
# 凭证文件（chrome_cookies.json）**不入库**，必须用 FZ_COOKIE_FILE 指向仓库外的本地文件。
import os as _os
OUT_DIR = _os.environ.get("FZ_OUT_DIR", "out")
COOKIE_FILE = _os.environ.get("FZ_COOKIE_FILE", "")
#!/usr/bin/env python3
"""用登录 cookie + 真实参数调国际 poller.do"""
import json, time, urllib.parse, urllib.request, sys

UA = ("Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 "
      "(KHTML, like Gecko) Chrome/157.0.0.0 Safari/537.36")

ck = json.load(open(COOKIE_FILE, encoding='utf-8'))
HOSTS = {'.fliggy.com', '.taobao.com', '.tmall.com', '.tmall.hk',
         'sjipiao.fliggy.com', 'sijipiao.fliggy.com',
         'login.taobao.com', '.login.taobao.com', 'pass.fliggy.com',
         'fcecore.fliggy.com', 'resource.fliggy.com'}
COOKIE = "; ".join(f"{n}={v}" for h, c in ck.items() if h in HOSTS for n, v in c.items())


def build_url(dep, arr, dep_date, arr_date=None, search_by="1281", count=None,
              ies_token=None, query_record_id=None):
    journey = [{
        "depCityCode": dep, "arrCityCode": arr,
        "depCityName": urllib.parse.quote(dep_city_name(dep)),
        "arrCityName": urllib.parse.quote(arr_city_name(arr)),
        "depDate": dep_date, "selectedFlights": []
    }]
    p = {
        "_ksTS": f"{int(time.time()*1000)}_{random.randint(100,9999)}",
        "callback": "jsonp1",
        "supportMultiTrip": "true",
        "searchBy": search_by,
        "childPassengerNum": "0",
        "infantPassengerNum": "0",
        "searchJourney": json.dumps(journey, ensure_ascii=False),
        "tripType": "1" if arr_date else "0",
        "searchCabinType": "0",
        "agentId": "-1",
        "controller": "1",
        "searchMode": "0",
        "b2g": "0",
        "formNo": "-1",
        "cardId": "",
        "needMemberPrice": "true",
    }
    if arr_date:
        journey[0]["arrDate"] = arr_date
    if count is not None: p["count"] = str(count)
    if ies_token: p["iesToken"] = ies_token
    if query_record_id: p["queryRecordId"] = query_record_id
    return "https://sijipiao.fliggy.com/ie/flight_search_result_poller.do?" + urllib.parse.urlencode(p)


import random
NAMES = {"BJS": "北京", "BKK": "曼谷", "TYO": "东京", "HKG": "中国香港",
         "SIN": "新加坡", "SEL": "首尔", "TPE": "中国台北", "SZX": "深圳",
         "SHA": "上海", "CAN": "广州", "NRT": "东京成田", "ICN": "首尔仁川",
         "DPS": "巴厘岛", "BJS ": "北京"}
def dep_city_name(c): return NAMES.get(c, c)
def arr_city_name(c): return NAMES.get(c, c)


def call(url, cookie=COOKIE):
    h = {
        "User-Agent": UA,
        "Accept": "*/*",
        "Referer": "https://sijipiao.fliggy.com/ie/flight_search_result.htm",
        "X-Requested-With": "XMLHttpRequest",
    }
    if cookie: h["Cookie"] = cookie
    req = urllib.request.Request(url, headers=h)
    with urllib.request.urlopen(req, timeout=30) as r:
        raw = r.read().decode('utf-8', 'replace')
    s = raw.find('(')
    return json.loads(raw[s+1:raw.rfind(')')]) if s != -1 else json.loads(raw)


if __name__ == '__main__':
    use_ck = '--no-cookie' not in sys.argv
    u = build_url("BJS", "BKK", "2026-12-20")
    print("带cookie" if use_ck else "无cookie")
    try:
        p = call(u, COOKIE if use_ck else None)
    except Exception as e:
        print("ERR", e); sys.exit(1)
    d = p.get('data') or {}
    fi = d.get('flightItems') or []
    print("ret:", p.get('ret'), "| flightItems:", len(fi), "| keys:", list(d.keys())[:12])
    if fi:
        print("\n样例:")
        print(json.dumps(fi[0], ensure_ascii=False)[:900])
