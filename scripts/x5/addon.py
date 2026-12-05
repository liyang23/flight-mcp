# —— 迁移自 /tmp/fzcap（2026-12-05）：原硬编码路径已改为环境变量驱动 ——
# 凭证文件（chrome_cookies.json）**不入库**，必须用 FZ_COOKIE_FILE 指向仓库外的本地文件。
import os as _os
OUT_DIR = _os.environ.get("FZ_OUT_DIR", "out")
COOKIE_FILE = _os.environ.get("FZ_COOKIE_FILE", "")
import json
REQ = []
def request(flow):
    u = flow.request.pretty_url
    if 'poller' in u or 'fareInfo' in u or 'itemDetail' in u:
        REQ.append({"url": u, "headers": dict(flow.request.headers),
                    "body": flow.request.get_text(strict=False)[:2000]})
        with open(os.path.join(OUT_DIR, 'poller_reqs.jsonl'),'a') as f:
            f.write(json.dumps(REQ[-1], ensure_ascii=False)+"\n")
def response(flow):
    if 'poller' in flow.request.pretty_url:
        try:
            body = flow.response.get_text(strict=False)
        except Exception:
            body = ''
        with open(os.path.join(OUT_DIR, 'poller_resps.jsonl'),'a') as f:
            f.write(json.dumps({"url": flow.request.pretty_url,
                                "status": flow.response.status_code,
                                "len": len(body), "head": body[:800]}, ensure_ascii=False)+"\n")
