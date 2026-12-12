#!/usr/bin/env bash
# scripts/mcp-batch.sh —— flight-mcp 跑批命令（Go 版 MCP 服务）。
#
# 作用：按「固定航线 + 日期」查询多渠道价格，按 totalPrice 升序打印。
# 驱动方式：stdio JSON-RPC → cmd/flightmcp（Go 版服务）。
#           与 reference/python 下的 Python 参考实现**无关**（那份只读参考、不参与运行）。
#
# 模式（互斥，默认 --dry-run）：
#   --dry-run         只打印将要发出的 JSON-RPC 帧；不启动服务进程、**零出网**
#   --offline         启动 cmd/flightmcp（FLIGHT_MCP_LIVE=0）跑完整流程；
#                     注册表为空 ⇒ 不发起任何上游请求（零出网）
#   --authorize-live  允许真实触网（FLIGHT_MCP_LIVE=1）。
#                     双闸门：命令行 --authorize-live **且** 环境变量 FLIGHT_MCP_LIVE_AUTHORIZED=1；
#                     只在 owner 授权（台账 item 15）后使用。
#
# 硬约束：
#   - 真实响应正文只打到 stdout：不落盘、不入库、不进夹具；
#   - 凭证只来自仓库外的文件；脚本只看路径，不读、不打印凭证明文；
#   - 本脚本是外部驱动，不改 Go 业务代码。

set -euo pipefail

SCRIPT_DIR=$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd)
REPO_ROOT=$(cd -- "$SCRIPT_DIR/.." && pwd)

# MCP 协议版本（go-sdk v1.9.0 支持 2024-11-05 / 2025-03-26 / 2025-06-18 / 2025-11-25 / 2026-07-28）。
PROTO_VERSION="2025-06-18"
CLIENT_NAME="mcp-batch"
CLIENT_VERSION="1.0.0"

DEFAULT_DEP="北京"
DEFAULT_ARR="杭州"
DEFAULT_DATE_OFFSET_DAYS=30
DEFAULT_LIMIT="30"
DEFAULT_ADULT="1"
DEFAULT_TRIP_TYPE="oneway"
DEFAULT_TIMEOUT="30"
DEFAULT_TOOL_TIMEOUT="300"

usage() {
  cat <<'USAGE'
用法：
  scripts/mcp-batch.sh [选项]

模式（互斥，默认 --dry-run）：
  --dry-run            只打印将要发出的 JSON-RPC 帧；不启动服务进程、零出网
  --offline            启动 cmd/flightmcp（FLIGHT_MCP_LIVE=0）跑完整流程；不发起任何上游请求
  --authorize-live     允许真实触网（FLIGHT_MCP_LIVE=1）。双闸门：命令行 --authorize-live
                       且环境变量 FLIGHT_MCP_LIVE_AUTHORIZED=1；只在 owner 授权后使用

查询参数：
  --dep CITY           出发城市名或三字码（默认 北京）
  --arr CITY           到达城市名或三字码（默认 杭州）
  --date YYYY-MM-DD    出发日期（默认 今天+30 天；要复现就显式钉死）
  --route dep:arr:date 跑批路由，可重复；给了就覆盖 --dep/--arr/--date
  --channels LIST      参与比价的渠道子集，逗号分隔（默认交给服务端默认集合）
  --tool NAME          search_flights_multi_source（默认）/ search_airports /
                       check_channel_health / reauth_channel
  --limit N            返回条数上限（默认 30）
  --max-price YUAN     价格上限（元）
  --cabin NAME         期望舱位，如「经济舱」
  --trip-type TYPE     行程类型，首批只支持 oneway
  --adult N            成人数量（默认 1）
  --all-airports BOOL  是否展开同城多机场（true/false）。**不传就用服务端默认（true）**。
                       展开会让每个渠道按「同城机场数 × 航线数」各发一轮请求 ——
                       配额账本的口径是「1 次尝试 = 页面侧 1 条 + Go 侧 1 条 = 2 条 HTTP」，
                       展开后实际请求量会成倍涨（2026-12-11 F3 批次超支 6 倍就是这么来的）
                       ⇒ **取样轮请显式给 false，把请求量钉死**。
  --timeout SEC        服务进程超时秒数（默认 30）
  --tool-timeout SEC   工具自己的等待秒数（默认 300；只对 reauth_channel 有意义 ——
                       它要等人在弹出的浏览器里完成登录）

其它：
  --json               逐路由输出原始响应包络 JSON（供其它脚本消费）
  --bin PATH           指定 flightmcp 可执行文件（默认按需 go build 到 ~/.cache/flight-mcp/）
  --rebuild            强制重新编译
  -h, --help           显示本帮助

示例：
  scripts/mcp-batch.sh --dry-run --dep 北京 --arr 杭州 --date 2026-12-21
  scripts/mcp-batch.sh --offline --route 北京:杭州:2026-12-21 --route 上海:首尔:2026-12-21
  FLIGHT_MCP_LIVE_AUTHORIZED=1 scripts/mcp-batch.sh --authorize-live --dep 北京 --arr 杭州
  scripts/mcp-batch.sh --authorize-live --tool reauth_channel --tool-timeout 300
USAGE
}

die() {
  printf 'mcp-batch: %s\n' "$*" >&2
  exit 2
}

need_cmd() {
  command -v "$1" >/dev/null 2>&1 || die "缺少依赖命令：$1"
}

# 默认日期：今天 + N 天（macOS / GNU 两种 date 都兼容）。
default_date() {
  local offset="$1"
  if date -v+"${offset}"d +%F >/dev/null 2>&1; then
    date -v+"${offset}"d +%F
  elif date -d "+${offset} days" +%F >/dev/null 2>&1; then
    date -d "+${offset} days" +%F
  else
    die "无法计算默认日期，请显式传 --date YYYY-MM-DD"
  fi
}

# —— 参数解析 ——
MODE="dry-run"
JSON_OUT=0
REBUILD=0
TIMEOUT="$DEFAULT_TIMEOUT"
BIN="${FLIGHT_MCP_BIN:-}"
DEP=""
ARR=""
DATE=""
CHANNELS=""
LIMIT="$DEFAULT_LIMIT"
MAX_PRICE=""
CABIN=""
TRIP_TYPE="$DEFAULT_TRIP_TYPE"
ADULT="$DEFAULT_ADULT"
ALL_AIRPORTS=""
TOOL="search_flights_multi_source"
TOOL_TIMEOUT="$DEFAULT_TOOL_TIMEOUT"
ROUTES=()

while [ $# -gt 0 ]; do
  case "$1" in
    --dep) DEP="${2:-}"; shift 2 ;;
    --arr) ARR="${2:-}"; shift 2 ;;
    --date) DATE="${2:-}"; shift 2 ;;
    --route) ROUTES+=("${2:-}"); shift 2 ;;
    --channels) CHANNELS="${2:-}"; shift 2 ;;
    --tool) TOOL="${2:-}"; shift 2 ;;
    --limit) LIMIT="${2:-}"; shift 2 ;;
    --max-price) MAX_PRICE="${2:-}"; shift 2 ;;
    --cabin) CABIN="${2:-}"; shift 2 ;;
    --trip-type) TRIP_TYPE="${2:-}"; shift 2 ;;
    --adult) ADULT="${2:-}"; shift 2 ;;
    --all-airports) ALL_AIRPORTS="${2:-}"; shift 2 ;;
    --timeout) TIMEOUT="${2:-}"; shift 2 ;;
    --tool-timeout) TOOL_TIMEOUT="${2:-}"; shift 2 ;;
    --bin) BIN="${2:-}"; shift 2 ;;
    --json) JSON_OUT=1; shift ;;
    --rebuild) REBUILD=1; shift ;;
    --dry-run) MODE="dry-run"; shift ;;
    --offline) MODE="offline"; shift ;;
    --authorize-live) MODE="live"; shift ;;
    -h|--help) usage; exit 0 ;;
    *) usage >&2; die "未知参数：$1" ;;
  esac
done

need_cmd jq
case "$TIMEOUT" in (''|*[!0-9]*) die "--timeout 必须是正整数秒数" ;; esac
case "$LIMIT" in (''|*[!0-9]*) die "--limit 必须是正整数" ;; esac
case "$ADULT" in (''|*[!0-9]*) die "--adult 必须是正整数" ;; esac
case "$TOOL_TIMEOUT" in (''|*[!0-9]*) die "--tool-timeout 必须是正整数秒数" ;; esac
[ "$TOOL_TIMEOUT" -gt 0 ] || die "--tool-timeout 必须大于 0"
case "$DATE" in
  '') : ;;
  *-*-*) : ;;
  (*) die "--date 必须是 YYYY-MM-DD" ;;
esac

if [ "$MODE" = "live" ] && [ "${FLIGHT_MCP_LIVE_AUTHORIZED:-}" != "1" ]; then
  printf '%s\n' \
    "mcp-batch: 拒绝真实触网。" \
    "  真实触网是双闸门：命令行 --authorize-live **且** 环境变量 FLIGHT_MCP_LIVE_AUTHORIZED=1。" \
    "  且只在 owner 于台账 item 15 明确授权后才允许执行。" >&2
  exit 3
fi

# —— 路由解析 ——
if [ -n "$DATE" ]; then
  DEFAULT_DATE="$DATE"
else
  DEFAULT_DATE=$(default_date "$DEFAULT_DATE_OFFSET_DAYS")
fi

if [ "${#ROUTES[@]}" -eq 0 ]; then
  ROUTES+=("${DEP:-$DEFAULT_DEP}:${ARR:-$DEFAULT_ARR}:$DEFAULT_DATE")
fi

ROUTE_DEPS=()
ROUTE_ARRS=()
ROUTE_DATES=()
for r in "${ROUTES[@]}"; do
  IFS=':' read -r d a dt <<< "$r"
  ROUTE_DEPS+=("${d:-$DEFAULT_DEP}")
  ROUTE_ARRS+=("${a:-$DEFAULT_ARR}")
  ROUTE_DATES+=("${dt:-$DEFAULT_DATE}")
done

# reauth_channel 与航线无关（它要等人在弹出的浏览器里完成登录）：
# 强制只跑一次；整体进程超时必须盖住「等登录」的时长，否则会被总超时保险提前杀掉。
if [ "$TOOL" = "reauth_channel" ]; then
  ROUTE_DEPS=("reauth")
  ROUTE_ARRS=("reauth")
  ROUTE_DATES=("reauth")
  if [ "$TIMEOUT" -lt $((TOOL_TIMEOUT + 60)) ]; then
    TIMEOUT=$((TOOL_TIMEOUT + 60))
  fi
fi

# —— 组装入参与 JSON-RPC 帧 ——
build_args_json() {
  local tool="$1" dep="$2" arr="$3" date="$4"
  case "$tool" in
    search_flights_multi_source)
      jq -n \
        --arg dep "$dep" --arg arr "$arr" --arg date "$date" \
        --arg trip "$TRIP_TYPE" --arg cabin "$CABIN" \
        --arg maxprice "$MAX_PRICE" --arg channels "$CHANNELS" \
        --arg allairports "$ALL_AIRPORTS" \
        --argjson adult "$ADULT" --argjson limit "$LIMIT" \
        '{
           dep: $dep, arr: $arr, date: $date, tripType: $trip,
           passengers: {adult: $adult},
           limit: $limit
         }
         + (if $maxprice == "" then {} else {maxPrice: ($maxprice | tonumber)} end)
         + (if $cabin == "" then {} else {cabin: $cabin} end)
         + (if $allairports == "" then {} else {allAirports: ($allairports == "true")} end)
         + (if $channels == "" then {} else {channels: ($channels | split(",") | map(gsub("^\\s+|\\s+$"; "")) | map(select(length > 0)))} end)'
      ;;
    search_airports)
      jq -n --arg kw "$dep" '{keyword: $kw, includeAll: true}'
      ;;
    check_channel_health)
      jq -n --arg channels "$CHANNELS" \
        '{probe: false}
         + (if $channels == "" then {} else {channels: ($channels | split(",") | map(gsub("^\\s+|\\s+$"; "")) | map(select(length > 0)))} end)'
      ;;
    reauth_channel)
      # 首批只支持 qunar_list（与 internal/mcpserver 的 reauthSupported 一致）。
      # --channels 在这里被当成「渠道名」用，只取第一个（其余是比价渠道列表的语义）。
      # 入参里没有明文 cookie —— 出参也只给指纹与到期时间。
      jq -n --arg ch "${CHANNELS:-qunar_list}" --argjson t "$TOOL_TIMEOUT" \
        '{channel: ($ch | split(",")[0]), timeout_sec: $t}'
      ;;
    *) die "不支持的 --tool：$tool" ;;
  esac
}

REQ_INIT=$(jq -nc --arg v "$PROTO_VERSION" --arg n "$CLIENT_NAME" --arg ver "$CLIENT_VERSION" \
  '{jsonrpc:"2.0",id:1,method:"initialize",params:{protocolVersion:$v,capabilities:{},clientInfo:{name:$n,version:$ver}}}')
REQ_INITED='{"jsonrpc":"2.0","method":"notifications/initialized"}'

CALL_FRAMES=()
ARGS_JSONS=()
id=2
i=0
while [ "$i" -lt "${#ROUTE_DEPS[@]}" ]; do
  args_json=$(build_args_json "$TOOL" "${ROUTE_DEPS[$i]}" "${ROUTE_ARRS[$i]}" "${ROUTE_DATES[$i]}")
  ARGS_JSONS+=("$args_json")
  CALL_FRAMES+=("$(jq -nc --argjson id "$id" --arg name "$TOOL" --argjson args "$args_json" \
    '{jsonrpc:"2.0",id:$id,method:"tools/call",params:{name:$name,arguments:$args}}')")
  id=$((id + 1))
  i=$((i + 1))
done

# —— dry-run：只打印，不启动服务、零出网 ——
if [ "$MODE" = "dry-run" ]; then
  printf '=== 将要写入 cmd/flightmcp（stdio）的 JSON-RPC 帧（逐行）===\n'
  printf '%s\n' "$REQ_INIT"
  printf '%s\n' "$REQ_INITED"
  for f in ${CALL_FRAMES[@]+"${CALL_FRAMES[@]}"}; do
    printf '%s\n' "$f"
  done
  printf '\n=== 每个路由的 tools/call 入参（%s）===\n' "$TOOL"
  i=0
  while [ "$i" -lt "${#ROUTE_DEPS[@]}" ]; do
    if [ "$TOOL" = "reauth_channel" ]; then
      printf '[%s] reauth_channel（与航线无关）\n' "$((i + 1))"
    else
      printf '[%s] %s -> %s  %s\n' "$((i + 1))" "${ROUTE_DEPS[$i]}" "${ROUTE_ARRS[$i]}" "${ROUTE_DATES[$i]}"
    fi
    printf '%s\n' "${ARGS_JSONS[$i]}"
    i=$((i + 1))
  done
  printf '\n=== --dry-run 结束：未启动服务进程，未发出任何网络请求 ===\n'
  exit 0
fi

# —— 准备可执行文件 ——
if [ -z "$BIN" ]; then
  BIN="${FLIGHT_MCP_BIN:-${XDG_CACHE_HOME:-$HOME/.cache}/flight-mcp/flightmcp}"
fi
if [ ! -x "$BIN" ] || [ "$REBUILD" -eq 1 ]; then
  mkdir -p "$(dirname "$BIN")"
  ( cd "$REPO_ROOT" && GOPROXY=off go build -o "$BIN" ./cmd/flightmcp )
elif [ -z "$(find "$REPO_ROOT/cmd" "$REPO_ROOT/internal" -name '*.go' -newer "$BIN" -print -quit 2>/dev/null || true)" ]; then
  : # 已是最新，直接用
else
  mkdir -p "$(dirname "$BIN")"
  ( cd "$REPO_ROOT" && GOPROXY=off go build -o "$BIN" ./cmd/flightmcp )
fi
[ -x "$BIN" ] || die "flightmcp 可执行文件不可用：$BIN"

# —— 启动服务并驱动 ——
LIVE=0
[ "$MODE" = "live" ] && LIVE=1

TMPD=$(mktemp -d "${TMPDIR:-/tmp}/flight-mcp-batch.XXXXXX")
FIFO="$TMPD/in.fifo"
OUT="$TMPD/out.jsonl"
ERR="$TMPD/err.log"
mkfifo "$FIFO"
cleanup() {
  rm -rf "$TMPD"
}
trap cleanup EXIT

# fd 3 以读写方式打开 FIFO（不会阻塞）；服务进程继承前先关掉它（3>&-），
# 这样我们关闭 fd 3 之后服务端能收到 EOF 并正常退出。
exec 3<>"$FIFO"
FLIGHT_MCP_LIVE="$LIVE" "$BIN" <"$FIFO" 3>&- >"$OUT" 2>"$ERR" &
SRV_PID=$!

# 总超时保险（比下面的响应等待多留 10 秒）
( sleep "$((TIMEOUT + 10))"; kill -9 "$SRV_PID" 2>/dev/null ) >/dev/null 2>&1 &
WD_PID=$!

{
  printf '%s\n' "$REQ_INIT"
  printf '%s\n' "$REQ_INITED"
  for f in ${CALL_FRAMES[@]+"${CALL_FRAMES[@]}"}; do
    printf '%s\n' "$f"
  done
} >&3

# 等最后一条响应落盘之后，再关写端。
# **注意**：go-sdk 的 stdio 传输一收到 stdin EOF 就结束会话，
# 若写完帧就关 fd 3，还没写出的响应会被直接丢掉（实测：只看到启动日志、零响应）。
LAST_ID=$(( 1 + ${#CALL_FRAMES[@]} ))
DEADLINE=$(( $(date +%s) + TIMEOUT ))
while [ "$(date +%s)" -lt "$DEADLINE" ]; do
  if grep -q "\"id\":${LAST_ID}" "$OUT" 2>/dev/null; then
    break
  fi
  sleep 0.2
done

# 关写端 → 服务端收到 EOF
exec 3>&-

# 会话收尾不保证立即结束：给它 2 秒，超时自己收掉。
# 响应此时已经落盘，收进程不影响结果；rc=137/143 是我们自己杀的，不算异常。
kill "$WD_PID" 2>/dev/null || true
wait "$WD_PID" 2>/dev/null || true
( sleep 2; kill -9 "$SRV_PID" 2>/dev/null ) >/dev/null 2>&1 &
SRV_RC=0
( wait "$SRV_PID" ) 2>/dev/null || SRV_RC=$?

if [ -s "$ERR" ]; then
  while IFS= read -r line; do
    printf '[flightmcp] %s\n' "$line" >&2
  done <"$ERR"
fi
# rc=137/143 是收尾时我们自己杀的；127 表示子 shell 等不到（无害）。
if [ "$SRV_RC" -ne 0 ] && [ "$SRV_RC" -ne 137 ] && [ "$SRV_RC" -ne 143 ] && [ "$SRV_RC" -ne 127 ]; then
  printf 'mcp-batch: 服务进程异常退出（rc=%s），见上方 stderr\n' "$SRV_RC" >&2
fi

# —— 解析响应 ——
# jq 前置定义：金额按两位小数输出、空值占位、逗号连接。
# （刻意不在字符串插值里嵌字符串字面量，避免 jq 词法歧义。）
JQ_PRELUDE='def money: (. * 100 | round) as $c | (($c/100)|floor|tostring) + "." + (if ($c % 100) < 10 then "0" else "" end) + (($c % 100)|tostring);
def dash: if . == null or . == "" then "-" else . end;
def comma: join(",");'

run_jq() {
  local payload="$1"
  shift
  printf '%s\n' "$payload" | jq -r "$@" 2>/dev/null || true
}

FAILED=0
i=0
while [ "$i" -lt "${#ROUTE_DEPS[@]}" ]; do
  rid=$((i + 2))
  resp=$(jq -c --argjson id "$rid" 'select(.id == $id)' "$OUT" 2>/dev/null | head -n 1 || true)
  payload=""
  if [ -n "$resp" ]; then
    payload=$(printf '%s\n' "$resp" | jq -c '
      if .result.structuredContent then .result.structuredContent
      elif (.result.content[0].text? // "") != "" then (.result.content[0].text | fromjson)
      else {} end' 2>/dev/null || true)
  fi

  if [ "$JSON_OUT" -eq 1 ]; then
    if [ -n "$payload" ]; then
      printf '%s\n' "$payload"
    else
      printf '%s\n' "$resp"
    fi
  else
    if [ "$TOOL" = "reauth_channel" ]; then
      printf '\n--- [%s] reauth_channel（与航线无关）---\n' "$((i + 1))"
    else
      printf '\n--- [%s] %s -> %s  %s ---\n' "$((i + 1))" "${ROUTE_DEPS[$i]}" "${ROUTE_ARRS[$i]}" "${ROUTE_DATES[$i]}"
    fi
    if [ -z "$payload" ]; then
      printf '  x 没有收到响应（服务进程可能启动失败，见 stderr）\n'
      FAILED=1
    elif [ "$TOOL" = "reauth_channel" ]; then
      # 出参只有指纹与到期时间 —— **没有 cookie 明文**（出参契约如此）。
      run_jq "$payload" "$JQ_PRELUDE
        if .ok != true then
          [\"x 登录失败：errorType=\" + (.errorType | dash), \"error=\" + (.error | dash)] | join(\"  \")
        else
          [\"v 登录成功：渠道=\" + (.data.channel | dash),
           \"凭证指纹=\" + (.data.credentialFingerprint | dash),
           \"到期=\" + (.data.credentialExpiresAt | dash),
           \"登录时刻=\" + (.data.loggedInAt | dash)] | join(\"  \")
        end"
    else
      run_jq "$payload" "$JQ_PRELUDE
        if .ok != true then
          [\"x 整体失败：errorType=\" + (.errorType | dash), \"error=\" + (.error | dash)] | join(\"  \")
        else
          [\"v 整体成功：报价 \" + (((.data.quotes // []) | length) | tostring) + \" 条\",
           \"区间 ¥\" + ((.data.priceRange.min // 0) | money) + \" ~ ¥\" + ((.data.priceRange.max // 0) | money)] | join(\"  \")
        end"
      run_jq "$payload" "$JQ_PRELUDE
        ((.data.quotes // []) | sort_by(.totalPrice) | to_entries[])
        | [(.key+1 | tostring), (.value.channel | dash), (\"¥\" + (.value.totalPrice | money)),
           (\"可比=\" + (.value.comparable | tostring)), (\"航班=\" + (.value.flightNo | dash)),
           ((.value.route.depCode | dash) + \"-\" + (.value.route.arrCode | dash)), (.value.kind | dash)]
        | join(\"  \")"
      run_jq "$payload" "$JQ_PRELUDE
        (.data.cheapest // empty)
        | [\"最便宜（仅 comparable=true）：¥\" + (.totalPrice | money), (\"渠道=\" + .channel), (\"航班=\" + (.flightNo | dash))] | join(\"  \")"
      run_jq "$payload" "$JQ_PRELUDE
        (.data.coverage // empty)
        | [\"覆盖：queried=\" + (.channelsQueried | comma), (\"succeeded=\" + (.channelsSucceeded | comma)),
           (\"failed=\" + (.channelsFailed | map(.channel) | comma)), (\"skipped=\" + (.channelsSkipped | map(.channel) | comma))] | join(\"  \")"
      if ! printf '%s' "$payload" | jq -e '.ok == true' >/dev/null 2>&1; then
        FAILED=1
      fi
    fi
  fi
  i=$((i + 1))
done

exit "$FAILED"
