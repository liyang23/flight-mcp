#!/usr/bin/env python3
"""从本机 Chrome 导出淘宝/飞猪登录 cookie，供国际机票接口使用。

国际机票接口走淘宝系风控，必须携带完整登录态 cookie（sgcookie / t / cookie2 /
unb / tracknick 等），否则会被判定为未登录并返回人机验证页。

用法：
    python3 scripts/chrome_cookie_dump.py                     # 输出到 .cache/cookies.json
    python3 scripts/chrome_cookie_dump.py -o /tmp/my.json
    python3 scripts/chrome_cookie_dump.py --profile "Profile 1"

说明：
    Chrome 自 128 起使用 App-Bound 加密，cookie 的前 32 字节是固定前缀，
    解密后需跳过。macOS 的密钥保存在 Keychain 的 "Chrome Safe Storage"，
    读取时会弹出一次系统授权弹窗。
"""
import argparse
import base64
import hashlib
import json
import os
import shutil
import sqlite3
import subprocess
import sys
import tempfile

CHROME_DIR = os.path.expanduser("~/Library/Application Support/Google/Chrome")
HOST_FILTERS = ("fliggy.com", "taobao.com", "tmall.com", "tmall.hk")


def keychain_password():
    """读取 Chrome 的加密密钥（会触发一次 Keychain 授权）"""
    r = subprocess.run(
        ["security", "find-generic-password", "-w", "-s", "Chrome Safe Storage"],
        capture_output=True, text=True)
    if r.returncode != 0 or not r.stdout.strip():
        raise RuntimeError(
            "无法读取 Chrome Safe Storage（Keychain）。\n"
            "请在「系统设置 → 钥匙串」中允许访问，或手动导出 cookie。")
    return r.stdout.strip()


def derive_key(password: str) -> bytes:
    return hashlib.pbkdf2_hmac('sha1', password.encode('utf-8'),
                               b'saltysalt', 1003, 16)


def aes_decrypt(key: bytes, blob: bytes) -> bytes:
    """用 openssl 解 AES-128-CBC（避免引入 cryptography 依赖）"""
    r = subprocess.run(
        ['openssl', 'enc', '-d', '-aes-128-cbc',
         '-K', key.hex(), '-iv', (' ' * 16).encode().hex()],
        input=blob, capture_output=True)
    if r.returncode != 0:
        return b''
    out = r.stdout
    pad = out[-1]
    if 0 < pad <= 16:
        out = out[:-pad]
    return out


def find_cookie_db(profile: str):
    for rel in ("Network/Cookies", "Cookies"):
        p = os.path.join(CHROME_DIR, profile, rel)
        if os.path.exists(p):
            return p
    return None


def dump(profile: str, out_path: str):
    db_path = find_cookie_db(profile)
    if not db_path:
        raise RuntimeError(f"找不到 cookie 数据库，profile={profile}")

    # 复制一份，避免与运行中的 Chrome 冲突
    tmp = os.path.join(tempfile.mkdtemp(), 'Cookies')
    shutil.copy2(db_path, tmp)
    conn = sqlite3.connect(tmp)
    try:
        rows = conn.execute(
            "select host_key, name, encrypted_value from cookies "
            "where host_key like '%taobao%' or host_key like '%fliggy%' "
            "or host_key like '%tmall%'").fetchall()
    finally:
        conn.close()
        shutil.rmtree(os.path.dirname(tmp), ignore_errors=True)

    if not rows:
        raise RuntimeError("Chrome 中没有淘宝/飞猪 cookie，请先在浏览器登录一次")

    password = keychain_password()
    key = derive_key(password)

    result = {}
    for host, name, enc in rows:
        if not enc:
            continue
        raw = base64.b64decode(enc) if isinstance(enc, str) else enc
        if raw[:3] in (b'v10', b'v11'):
            plain = aes_decrypt(key, raw[3:])
            if not plain:
                continue
            # Chrome 128+ 在明文前加了 32 字节固定前缀
            val = plain[32:].decode('utf-8', 'replace')
        else:
            val = raw.decode('utf-8', 'replace')
        if val:
            result.setdefault(host, {})[name] = val

    os.makedirs(os.path.dirname(os.path.abspath(out_path)) or '.', exist_ok=True)
    with open(out_path, 'w', encoding='utf-8') as f:
        json.dump(result, f, ensure_ascii=False, indent=1)

    total = sum(len(v) for v in result.values())
    print(f"[OK] 已导出 {total} 个 cookie 到 {out_path}")
    print(f"     域名: {', '.join(sorted(result.keys()))}")
    has_login = 'sgcookie' in result.get('.fliggy.com', {})
    print(f"     登录态(sgcookie): {'有' if has_login else '无 —— 请先登录淘宝/飞猪'}")
    if not has_login:
        return 1
    return 0


def main():
    ap = argparse.ArgumentParser(description="导出 Chrome 淘宝/飞猪 cookie")
    ap.add_argument("-o", "--out", default=None, help="输出文件（默认 .cache/cookies.json）")
    ap.add_argument("--profile", default="Default", help="Chrome profile 名（默认 Default）")
    args = ap.parse_args()

    out = args.out or os.path.join(os.path.dirname(os.path.dirname(
        os.path.abspath(__file__))), '.cache', 'cookies.json')
    try:
        return dump(args.profile, out)
    except Exception as e:
        print(f"[FAIL] {e}", file=sys.stderr)
        return 2


if __name__ == "__main__":
    sys.exit(main())
