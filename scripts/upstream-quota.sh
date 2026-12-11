#!/usr/bin/env bash
#
# 上游请求配额门禁。
#
# # 为什么有这个脚本
#
# 2026-12-11 的 F3 取证批次里，owner 授权 2 次上游请求，实际发出约 12 次
# （见 docs/upstream-quota.json 的 overruns 与台账「四十五」第 6 点）。
# 根因不是「忘了额度」，而是**没有一道可执行的核对**：
# 改一版采集代码 → 重跑一次 → 再改一版 → 再重跑 …… 每一步都只花 2 条请求，
# 单步看都「不超」，累计超了 6 倍。
#
# ⇒ 这个脚本把「发请求前先核对额度」从口头纪律变成**可执行的门禁**：
#
#   check   —— 发请求**之前**核对额度够不够；不够就**非零退出**。
#   record  —— 发完**立即**登记实际消耗（含超出部分，如实登记不淡化）。
#   status  —— 查看各渠道的授权 / 消耗 / 剩余。
#
# # 口径
#
#   - 配额单位是「尝试（attempt）」，不是「HTTP 条数」。
#   - 1 次尝试 = 页面侧 1 条 + Go 侧 1 条 = 2 条 HTTP 请求。
#   - 授权与消耗都按渠道分别计。
#
# # 用法
#
#   scripts/upstream-quota.sh check  --channel qunar_list --count 1
#   scripts/upstream-quota.sh record --channel qunar_list --count 1 --note "第 N 轮真机"
#   scripts/upstream-quota.sh status
#
# 退出码：
#   0 —— 通过 / 登记成功。
#   1 —— 额度不足（check）或登记失败（record）。
#   2 —— 参数或账本有错。
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
LEDGER="$ROOT/docs/upstream-quota.json"

usage() {
  cat >&2 <<'EOF'
用法：
  upstream-quota.sh check  --channel <渠道> --count <尝试次数>
  upstream-quota.sh record --channel <渠道> --count <实际次数> [--note <说明>]
  upstream-quota.sh status

命令：
  check   发请求前核对额度；不够则非零退出（须先要 owner 重新授权）。
  record  发完立即登记实际消耗（超出部分照样登记）。
  status  打印各渠道的授权 / 已用 / 剩余。
EOF
  exit 2
}

[ $# -ge 1 ] || usage
CMD="$1"; shift

CHANNEL=""
COUNT=""
NOTE=""
while [ $# -gt 0 ]; do
  case "$1" in
    --channel) CHANNEL="${2:-}"; shift 2 ;;
    --count)   COUNT="${2:-}"; shift 2 ;;
    --note)    NOTE="${2:-}"; shift 2 ;;
    *) printf '未知参数：%s\n' "$1" >&2; usage ;;
  esac
done

[ -f "$LEDGER" ] || { printf '账本不存在：%s\n' "$LEDGER" >&2; exit 2; }
command -v python3 >/dev/null 2>&1 || { printf '需要 python3\n' >&2; exit 2; }

case "$CMD" in
  check)
    [ -n "$CHANNEL" ] && [ -n "$COUNT" ] || usage
    python3 -I - "$LEDGER" "$CHANNEL" "$COUNT" <<'PY'
import json, sys

ledger_path, channel, count_raw = sys.argv[1:4]
try:
    count = int(count_raw)
except ValueError:
    sys.stderr.write("count 必须是整数：%s\n" % count_raw)
    sys.exit(2)
if count <= 0:
    sys.stderr.write("count 必须为正整数\n")
    sys.exit(2)

with open(ledger_path, encoding="utf-8") as fh:
    ledger = json.load(fh)

entry = (ledger.get("channels") or {}).get(channel)
if entry is None:
    sys.stderr.write(
        "账本里没有渠道 %s 的记录 ⇒ 该渠道**没有任何授权**。\n"
        "请先要 owner 授权，再把授权写进 docs/upstream-quota.json。\n" % channel)
    sys.exit(1)

granted = int(entry.get("attempts_granted", 0))
used = int(entry.get("attempts_used", 0))
remaining = granted - used

print("渠道 %s：授权 %d 次尝试，已用 %d 次，剩余 %d 次，本次需要 %d 次"
      % (channel, granted, used, remaining, count))
if remaining < count:
    sys.stderr.write(
        "额度不足：剩余 %d 次 < 需要 %d 次。\n"
        "⇒ **先要 owner 重新授权**，把 granted 写进账本后再跑 check。\n"
        "   （口径：1 次尝试 = 页面侧 1 条 + Go 侧 1 条 = 2 条 HTTP）\n"
        % (remaining, count))
    sys.exit(1)
print("额度充足 ⇒ 可以发这 %d 次。" % count)
PY
    ;;

  record)
    [ -n "$CHANNEL" ] && [ -n "$COUNT" ] || usage
    python3 -I - "$LEDGER" "$CHANNEL" "$COUNT" "$NOTE" <<'PY'
import datetime, json, os, sys

ledger_path, channel, count_raw, note = sys.argv[1:5]
try:
    count = int(count_raw)
except ValueError:
    sys.stderr.write("count 必须是整数：%s\n" % count_raw)
    sys.exit(2)
if count <= 0:
    sys.stderr.write("count 必须为正整数\n")
    sys.exit(2)

with open(ledger_path, encoding="utf-8") as fh:
    ledger = json.load(fh)

entry = (ledger.get("channels") or {}).get(channel)
if entry is None:
    sys.stderr.write("账本里没有渠道 %s 的记录 ⇒ 无法登记。\n" % channel)
    sys.exit(1)

granted = int(entry.get("attempts_granted", 0))
used_before = int(entry.get("attempts_used", 0))
used_after = used_before + count
today = datetime.date.today().isoformat()

entry["attempts_used"] = used_after
entry["attempts_used_at"] = today
history = entry.setdefault("history", [])
history.append({
    "date": today,
    "granted": granted,
    "used": used_after,
    "note": note or "",
})

if used_after > granted:
    overruns = ledger.setdefault("overruns", [])
    overruns.append({
        "date": today,
        "channel": channel,
        "granted": granted,
        "used": used_after,
        "note": (note or "") + "（超出授权 %d 次，已如实登记）" % (used_after - granted),
    })
    entry["note"] = (entry.get("note", "") +
                     " ｜ 2026-12-11 起有超出记录，见 docs/upstream-quota.json 的 overruns。"
                     ).strip(" ｜")
    print("⚠️ 超出授权：授权 %d 次，累计已用 %d 次（超出 %d 次）⇒ 已写入 overruns。"
          % (granted, used_after, used_after - granted))
else:
    print("已登记：%s 累计 %d/%d 次尝试。" % (channel, used_after, granted))

# 原子写回：先写临时文件再替换，避免半写状态。
tmp = ledger_path + ".tmp"
with open(tmp, "w", encoding="utf-8") as fh:
    json.dump(ledger, fh, ensure_ascii=False, indent=2)
    fh.write("\n")
os.replace(tmp, ledger_path)
PY
    ;;

  status)
    python3 -I - "$LEDGER" <<'PY'
import json, sys

with open(sys.argv[1], encoding="utf-8") as fh:
    ledger = json.load(fh)

print("== 上游请求配额账本 ==")
for channel, entry in sorted((ledger.get("channels") or {}).items()):
    granted = int(entry.get("attempts_granted", 0))
    used = int(entry.get("attempts_used", 0))
    print("  %-16s 授权 %3d / 已用 %3d / 剩余 %3d" % (channel, granted, used, granted - used))

overruns = ledger.get("overruns") or []
if overruns:
    print("\n== 超出记录（%d 条）==" % len(overruns))
    for o in overruns:
        print("  %s  %s：授权 %d，实际 %d" % (o.get("date"), o.get("channel"),
                                              o.get("granted", 0), o.get("used", 0)))
else:
    print("\n超出记录：无")
PY
    ;;

  *)
    usage
    ;;
esac
