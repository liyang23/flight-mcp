# —— 迁移自 /tmp/fzcap（2026-12-05）：原硬编码路径已改为环境变量驱动 ——
# 凭证文件（chrome_cookies.json）**不入库**，必须用 FZ_COOKIE_FILE 指向仓库外的本地文件。
import os as _os
OUT_DIR = _os.environ.get("FZ_OUT_DIR", "out")
COOKIE_FILE = _os.environ.get("FZ_COOKIE_FILE", "")
"""捕获 poller.do 完整请求头与 cookie"""
import json
from mitmproxy import http
OUT = os.path.join(OUT_DIR, "poller.jsonl")
def request(flow: http.HTTPFlow):
    if "flight_search_result_poller" not in flow.request.pretty_url: return
    rec={"url":flow.request.pretty_url,
         "headers":{k:v for k,v in flow.request.headers.items()},
         "query":dict(flow.request.query)}
    with open(OUT,"a",encoding="utf-8") as f: f.write(json.dumps(rec,ensure_ascii=False)+"\n")
    print("POLLER:", flow.request.pretty_url[:150])
