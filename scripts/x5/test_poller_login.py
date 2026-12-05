# —— 迁移自 /tmp/fzcap（2026-12-05）：原硬编码路径已改为环境变量驱动 ——
# 凭证文件（chrome_cookies.json）**不入库**，必须用 FZ_COOKIE_FILE 指向仓库外的本地文件。
import os as _os
OUT_DIR = _os.environ.get("FZ_OUT_DIR", "out")
COOKIE_FILE = _os.environ.get("FZ_COOKIE_FILE", "")
#!/usr/bin/env python3
"""用 Chrome 真实登录 cookie 调国际 poller.do，验证登录态能否绕过人机验证"""
import json, urllib.parse, urllib.request, sys

UA = ("Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 "
      "(KHTML, like Gecko) Chrome/157.0.0.0 Safari/537.36")

ck = json.load(open(COOKIE_FILE, encoding='utf-8'))

def cookie_header(hosts):
    parts = []
    for h, cookies in ck.items():
        if h in hosts:
            for n, v in cookies.items():
                parts.append(f"{n}={v}")
    return "; ".join(parts)

HOSTS = {'.fliggy.com', '.taobao.com', '.tmall.com', '.tmall.hk',
         'sjipiao.fliggy.com', 'sijipiao.fliggy.com',
         'login.taobao.com', '.login.taobao.com', 'pass.fliggy.com'}

journey = [{
    "depCityCode": "BJS", "arrCityCode": "BKK",
    "depCityName": "北京", "arrCityName": "曼谷",
    "depDate": "2026-12-20", "selectedFlights": []
}]

params = {
    "supportMultiTrip": "true", "searchBy": "",
    "childPassengerNum": "0", "infantPassengerNum": "0",
    "searchJourney": json.dumps(journey, ensure_ascii=False),
    "tripType": "0", "searchCabinType": "", "searchMode": "0",
    "b2g": "0", "formNo": "", "cardId": "",
    "needMemberPrice": "true", "controller": "1",
}

url = "https://sijipiao.fliggy.com/ie/flight_search_result_poller.do?" + urllib.parse.urlencode(params)

headers = {
    "User-Agent": UA,
    "Accept": "application/json, text/javascript, */*; q=0.01",
    "Accept-Language": "zh-CN,zh;q=0.9",
    "Referer": "https://sijipiao.fliggy.com/ie/flight_search_result.htm",
    "X-Requested-With": "XMLHttpRequest",
    "Cookie": cookie_header(HOSTS),
}

print("Cookie 长度:", len(headers['Cookie']))
print("URL:", url[:160], "\n")

req = urllib.request.Request(url, headers=headers)
try:
    with urllib.request.urlopen(req, timeout=30) as resp:
        raw = resp.read().decode('utf-8', 'replace')
except urllib.error.HTTPError as e:
    raw = e.read().decode('utf-8', 'replace')
    print("HTTP", e.code)

print("响应长度:", len(raw))
try:
    s = raw.find('(')
    payload = json.loads(raw[s+1:raw.rfind(')')]) if s != -1 else json.loads(raw)
except Exception:
    payload = None
    print("原文:", raw[:600])
    sys.exit(0)

print("ret:", payload.get('ret'))
data = payload.get('data') or {}
print("data keys:", list(data.keys())[:20])
fl = data.get('flightList') or data.get('flights') or data.get('flight') or []
if isinstance(fl, dict): fl = fl.get('flight') or []
print("航班条数:", len(fl) if isinstance(fl, list) else 'n/a')
if isinstance(fl, list) and fl:
    print("首条样例:", json.dumps(fl[0], ensure_ascii=False)[:600])
else:
    print("data 片段:", json.dumps(data, ensure_ascii=False)[:800])
