#!/usr/bin/env bash
# scripts/smoke-live.sh —— flight-mcp 触网冒烟（Go 版 MCP 服务）。
#
# 用途：在 owner 明确授权（台账 item 15）后，逐渠道验证 Go 版服务能否真的打通上游、
#       能否返回可用的报价。**本轮只交付脚本，不执行**。
#
# 授权前提（三条同时满足才跑）：
#   1. owner 在台账 item 15 明确授权真实触网；
#   2. 命令行带 --authorize；
#   3. 环境变量 FLIGHT_MCP_LIVE_AUTHORIZED=1。
#
# 冒烟步骤（逐渠道隔离：一个渠道挂掉不影响其它渠道的结论）：
#   1. search_airports —— 去哪儿机场码枚举（免签名免登录），验证城市码链路；
#   2. search_flights_multi_source --channels fliggy_domestic —— 飞猪国内列表（免签名）；
#   3. search_flights_multi_source --channels qunar_lowprice  —— 去哪儿低价库（免签名）。
#
# 硬约束：
#   - 真实响应正文只打到 stdout：**不落盘、不入库、不进夹具**；
#   - 凭证只来自仓库外的文件；脚本只检查路径与权限，不读、不打印凭证明文；
#   - 首批两个直连渠道都免签名免登录，凭证缺失不是本冒烟的失败条件（只提示）。

set -euo pipefail

SCRIPT_DIR=$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd)
BATCH="$SCRIPT_DIR/mcp-batch.sh"

DEFAULT_DEP="北京"
DEFAULT_ARR="杭州"
DEFAULT_CHANNELS="fliggy_domestic,qunar_lowprice"
DEFAULT_TIMEOUT="30"

usage() {
  cat <<'USAGE'
用法：
  scripts/smoke-live.sh --authorize [选项]

参数：
  --authorize           确认本次运行已获 owner 授权（缺省拒绝执行）
  --dep CITY            出发城市名或三字码（默认 北京）
  --arr CITY            到达城市名或三字码（默认 杭州）
  --date YYYY-MM-DD     出发日期（默认 今天+30 天；要复现就显式钉死）
  --channels LIST       逐个冒烟的渠道子集（默认 fliggy_domestic,qunar_lowprice）
  --timeout SEC         单步超时秒数（默认 30）
  --bin PATH            指定 flightmcp 可执行文件
  -h, --help            显示本帮助

前置：环境变量 FLIGHT_MCP_LIVE_AUTHORIZED=1。

示例：
  FLIGHT_MCP_LIVE_AUTHORIZED=1 scripts/smoke-live.sh --authorize --date 2026-12-21
USAGE
}

die() {
  printf 'smoke-live: %s\n' "$*" >&2
  exit 2
}

AUTHORIZED=0
DEP="$DEFAULT_DEP"
ARR="$DEFAULT_ARR"
DATE=""
CHANNELS="$DEFAULT_CHANNELS"
TIMEOUT="$DEFAULT_TIMEOUT"
BIN=""

while [ $# -gt 0 ]; do
  case "$1" in
    --authorize) AUTHORIZED=1; shift ;;
    --dep) DEP="${2:-}"; shift 2 ;;
    --arr) ARR="${2:-}"; shift 2 ;;
    --date) DATE="${2:-}"; shift 2 ;;
    --channels) CHANNELS="${2:-}"; shift 2 ;;
    --timeout) TIMEOUT="${2:-}"; shift 2 ;;
    --bin) BIN="${2:-}"; shift 2 ;;
    -h|--help) usage; exit 0 ;;
    *) usage >&2; die "未知参数：$1" ;;
  esac
done

if [ "$AUTHORIZED" -ne 1 ]; then
  printf '%s\n' \
    "smoke-live: 拒绝执行 —— 真实触网冒烟需要明确授权。" \
    "  1. owner 在台账 item 15 授权真实触网；" \
    "  2. 命令行带 --authorize；" \
    "  3. 环境变量 FLIGHT_MCP_LIVE_AUTHORIZED=1。" >&2
  exit 3
fi
if [ "${FLIGHT_MCP_LIVE_AUTHORIZED:-}" != "1" ]; then
  printf '%s\n' \
    "smoke-live: 拒绝执行 —— 缺少环境变量 FLIGHT_MCP_LIVE_AUTHORIZED=1。" \
    "  三个授权前提必须同时满足。" >&2
  exit 3
fi
[ -x "$BATCH" ] || die "找不到可执行的跑批脚本：$BATCH（先 chmod +x scripts/mcp-batch.sh）"

DATE_ARG=()
[ -n "$DATE" ] && DATE_ARG=(--date "$DATE")
BIN_ARG=()
[ -n "$BIN" ] && BIN_ARG=(--bin "$BIN")

JQ_PRELUDE='def money: (. * 100 | round) as $c | (($c/100)|floor|tostring) + "." + (if ($c % 100) < 10 then "0" else "" end) + (($c % 100)|tostring);
def dash: if . == null or . == "" then "-" else . end;
def comma: join(",");'

printf '=== flight-mcp 触网冒烟（真实上游）===\n'
printf '航线：%s -> %s  日期：%s\n' "$DEP" "$ARR" "${DATE:-（未指定，由跑批脚本按 今天+30 天 计算）}"
printf '渠道：%s\n' "$CHANNELS"
printf '\n--- 凭证目录检查（只看路径与权限，不读内容）---\n'
CRED_DIR="${FLIGHT_MCP_CREDENTIAL_DIR:-$HOME/.config/flight-mcp}"
if [ -d "$CRED_DIR" ]; then
  printf '凭证目录：%s（存在）\n' "$CRED_DIR"
else
  printf '凭证目录：%s（不存在；首批两个直连渠道免凭证，不影响本次冒烟）\n' "$CRED_DIR"
fi
CRED_FILE="${FLIGHT_MCP_CREDENTIAL_FILE:-$CRED_DIR/credentials.json}"
if [ -f "$CRED_FILE" ]; then
  PERM=$( (stat -f '%Lp' "$CRED_FILE" 2>/dev/null || stat -c '%a' "$CRED_FILE" 2>/dev/null) || echo "" )
  if [ -n "$PERM" ]; then
    printf '凭证文件：%s（权限 %s；应为 600）\n' "$CRED_FILE" "$PERM"
  else
    printf '凭证文件：%s（存在；权限读取失败）\n' "$CRED_FILE"
  fi
else
  printf '凭证文件：%s（不存在；首批两个直连渠道免凭证）\n' "$CRED_FILE"
fi

PASS=0
FAIL=0
STEP=0

run_step() {
  # $1 = 步骤标题，$2 = 工具名，$3 = 渠道（空表示不限定）
  STEP=$((STEP + 1))
  local title="$1" tool="$2" channel="$3"
  local out
  printf '\n--- [%s] %s ---\n' "$STEP" "$title"
  set +e
  if [ -n "$channel" ]; then
    out=$("$BATCH" --authorize-live --json --tool "$tool" --channels "$channel" \
      --dep "$DEP" --arr "$ARR" "${DATE_ARG[@]}" "${BIN_ARG[@]}" --timeout "$TIMEOUT" 2>/dev/null)
  else
    out=$("$BATCH" --authorize-live --json --tool "$tool" \
      --dep "$DEP" --arr "$ARR" "${DATE_ARG[@]}" "${BIN_ARG[@]}" --timeout "$TIMEOUT" 2>/dev/null)
  fi
  set -e
  if [ -z "$out" ]; then
    printf '  x 没有拿到响应（服务进程可能启动失败）\n'
    FAIL=$((FAIL + 1))
    return
  fi
  printf '%s\n' "$out" | jq -r "$JQ_PRELUDE
    [\"ok=\" + (.ok | tostring),
     \"errorType=\" + (.errorType | dash),
     \"报价=\" + (((.data.quotes // []) | length) | tostring) + \" 条\",
     (if .data.cheapest then (\"最便宜(comparable)=¥\" + (.data.cheapest.totalPrice | money) + \" 渠道=\" + .data.cheapest.channel) else \"最便宜(comparable)=-\" end),
     (if .error then (\"error=\" + .error) else \"\" end)]
    | map(select(length > 0)) | join(\"  \")"
  printf '%s\n' "$out" | jq -r "$JQ_PRELUDE
    (.data.coverage // empty)
    | [\"覆盖：succeeded=\" + (.channelsSucceeded | comma), (\"failed=\" + (.channelsFailed | map(.channel) | comma)), (\"skipped=\" + (.channelsSkipped | map(.channel) | comma))] | join(\"  \")"
  if printf '%s\n' "$out" | jq -e '.ok == true' >/dev/null 2>&1; then
    PASS=$((PASS + 1))
  else
    FAIL=$((FAIL + 1))
  fi
}

run_step "search_airports（去哪儿机场码枚举，免签名）" "search_airports" ""
for ch in $(printf '%s' "$CHANNELS" | tr ',' ' '); do
  ch=$(printf '%s' "$ch" | tr -d '[:space:]')
  [ -n "$ch" ] || continue
  run_step "search_flights_multi_source（渠道 $ch）" "search_flights_multi_source" "$ch"
done

printf '\n=== 冒烟结论：成功 %s 步，失败 %s 步 ===\n' "$PASS" "$FAIL"
printf '%s\n' \
  "  注意：真实响应正文只打在 stdout，本脚本**不落盘**。" \
  "  如需归档真实响应正文，必须走 owner 授权的归档流程，且不得入库、不得进夹具。"

if [ "$FAIL" -gt 0 ]; then
  exit 1
fi
exit 0
