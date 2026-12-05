# —— 迁移自 /tmp/fzcap（2026-12-05）：原硬编码路径已改为环境变量驱动 ——
# 凭证文件（chrome_cookies.json）**不入库**，必须用 FZ_COOKIE_FILE 指向仓库外的本地文件。
import os as _os
OUT_DIR = _os.environ.get("FZ_OUT_DIR", "out")
COOKIE_FILE = _os.environ.get("FZ_COOKIE_FILE", "")
"""mitmproxy add-on: 请求阶段即记录，捕获 mtop / flight / search 类请求"""
import json
from mitmproxy import http

OUT = os.path.join(OUT_DIR, "flows.jsonl")

def _rec(flow, kind):
    try:
        data = flow.request.get_text(strict=False) or ""
    except Exception:
        data = ""
    rec = {
        "kind": kind,
        "url": flow.request.pretty_url,
        "method": flow.request.method,
        "query": dict(flow.request.query),
        "body": data[:6000],
        "headers": {k: v for k, v in flow.request.headers.items()
                    if k.lower() in ("cookie", "referer", "origin", "content-type", "user-agent")},
        "status": getattr(flow.response, "status_code", None) if flow.response else None,
    }
    with open(OUT, "a", encoding="utf-8") as f:
        f.write(json.dumps(rec, ensure_ascii=False) + "\n")

def request(flow: http.HTTPFlow):
    u = flow.request.pretty_url.lower()
    if "mtop" in u or "flight" in u or "search" in u or "trip" in u:
        _rec(flow, "req")
        print("REQ:", flow.request.pretty_url[:180])

def response(flow: http.HTTPFlow):
    u = flow.request.pretty_url.lower()
    if "mtop" in u or "flight" in u or "search" in u or "trip" in u:
        try:
            body = flow.response.get_text(strict=False) or ""
        except Exception:
            body = ""
        rec = {
            "kind": "resp", "url": flow.request.pretty_url, "status": flow.response.status_code,
            "resp_head": body[:3000],
        }
        with open(OUT, "a", encoding="utf-8") as f:
            f.write(json.dumps(rec, ensure_ascii=False) + "\n")
        print("RESP:", flow.response.status_code, flow.request.pretty_url[:150])
