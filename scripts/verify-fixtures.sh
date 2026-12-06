#!/usr/bin/env bash
#
# 夹具一致性校验。
#
# 四项检查：
#   1. root testdata/fixtures/{qunar,fliggy}.json 与 reference/python/tests/fixtures/ 下同名文件
#      的 sha256 完全一致（这两份是逐字节复制）。
#   2. internal/channel/{qunar,fliggy}/testdata/ 下的拆分夹具与源文件里对应命名用例内容一致
#      （用 python3 读 JSON 比对语义相等，不依赖 jq）。
#   3. 所有合成夹具都带 "synthetic": true 标记（纯文本夹具除外）。
#   4. root testdata/fixtures/multi_channel.json、testdata/golden/golden_merged_sorted.json、
#      testdata/golden/golden_tool_schemas.json 与 internal/price/testdata/、
#      internal/mcpserver/testdata/ 下同名文件的 sha256 一致；文件尚不存在时打印提示并跳过。
#
# 退出码：有失败项则 1，否则 0。
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT"

PASSED=0
SKIPPED=0
FAILED=0

pass() { PASSED=$((PASSED + 1)); printf 'PASS  %s\n' "$1"; }
skip() { SKIPPED=$((SKIPPED + 1)); printf 'SKIP  %s\n' "$1"; }
fail() { FAILED=$((FAILED + 1)); printf 'FAIL  %s\n' "$1"; }

# sha256_of 计算文件 sha256（兼容 macOS 的 shasum 与 Linux 的 sha256sum）。
sha256_of() {
  local file="$1"
  if [ ! -f "$file" ]; then
    printf 'missing'
    return 0
  fi
  if command -v sha256sum >/dev/null 2>&1; then
    sha256sum "$file" 2>/dev/null | awk '{print $1}' || true
  elif command -v shasum >/dev/null 2>&1; then
    shasum -a 256 "$file" 2>/dev/null | awk '{print $1}' || true
  else
    printf 'unavailable'
  fi
}

# —— 1. root 夹具与参考源逐字节一致 —— #
printf '== 1. root 夹具与参考源逐字节一致（sha256）==\n'
for name in qunar fliggy; do
  root_file="testdata/fixtures/${name}.json"
  ref_file="reference/python/tests/fixtures/${name}.json"
  if [ ! -f "$root_file" ] || [ ! -f "$ref_file" ]; then
    fail "1) ${name}.json：文件缺失（root=${root_file} ref=${ref_file}）"
    continue
  fi
  h_root="$(sha256_of "$root_file")"
  h_ref="$(sha256_of "$ref_file")"
  if [ "$h_root" = "$h_ref" ]; then
    pass "1) ${name}.json sha256 一致（${h_root}）"
  else
    fail "1) ${name}.json sha256 不一致：root=${h_root} ref=${h_ref}"
  fi
done

# —— 2. 拆分夹具与源用例内容一致 —— #
printf '== 2. 拆分夹具与源用例内容一致（python3 语义比对）==\n'
compare_case() {
  local src="$1" case_name="$2" split="$3"
  if [ ! -f "$src" ]; then
    fail "2) ${split}：源文件缺失 ${src}"
    return 0
  fi
  if [ ! -f "$split" ]; then
    fail "2) ${split}：文件缺失"
    return 0
  fi
  if python3 -I -c '
import json
import sys

src_path, case_name, split_path = sys.argv[1:4]
with open(src_path, encoding="utf-8") as fh:
    source = json.load(fh)
with open(split_path, encoding="utf-8") as fh:
    target = json.load(fh)
if case_name not in source:
    sys.stderr.write("源文件里没有用例 %s\n" % case_name)
    sys.exit(2)
sys.exit(0 if source[case_name] == target else 1)
' "$src" "$case_name" "$split"; then
    pass "2) ${split} 与源用例 ${case_name} 内容一致"
  else
    fail "2) ${split} 与源用例 ${case_name} 内容不一致"
  fi
}

compare_case reference/python/tests/fixtures/qunar.json suggest_beijing internal/channel/qunar/testdata/suggest_beijing.json
compare_case reference/python/tests/fixtures/qunar.json suggest_shanghai internal/channel/qunar/testdata/suggest_shanghai.json
compare_case reference/python/tests/fixtures/qunar.json price_two internal/channel/qunar/testdata/price_two.json
compare_case reference/python/tests/fixtures/qunar.json price_empty internal/channel/qunar/testdata/price_empty.json
compare_case reference/python/tests/fixtures/fliggy.json city_search_xian internal/channel/fliggy/testdata/city_search_xian.json
compare_case reference/python/tests/fixtures/fliggy.json search_two_flights internal/channel/fliggy/testdata/search_two_flights.json

# —— 3. 合成夹具带 "synthetic": true 标记 —— #
printf '== 3. 合成夹具带 "synthetic": true 标记 ==\n'
check_synthetic_json() {
  local file="$1"
  if [ ! -f "$file" ]; then
    fail "3) ${file}：文件缺失"
    return 0
  fi
  if python3 -I -c '
import json
import sys

with open(sys.argv[1], encoding="utf-8") as fh:
    data = json.load(fh)
sys.exit(0 if isinstance(data, dict) and data.get("synthetic") is True else 1)
' "$file"; then
    pass "3) ${file} 带 synthetic 标记"
  else
    fail "3) ${file} 缺少 \"synthetic\": true 标记"
  fi
}

check_synthetic_jsonp() {
  local file="$1"
  if [ ! -f "$file" ]; then
    fail "3) ${file}：文件缺失"
    return 0
  fi
  if python3 -I -c '
import json
import re
import sys

raw = open(sys.argv[1], encoding="utf-8").read().strip()
matched = re.match(r"^[^(]*\((.*)\)[;\s]*$", raw, re.S)
payload = matched.group(1) if matched else raw
data = json.loads(payload)
sys.exit(0 if isinstance(data, dict) and data.get("synthetic") is True else 1)
' "$file"; then
    pass "3) ${file} 带 synthetic 标记（JSONP 载荷内）"
  else
    fail "3) ${file} 缺少 \"synthetic\": true 标记"
  fi
}

check_synthetic_json internal/channel/qunar/testdata/suggest_ports.json
check_synthetic_json internal/channel/qunar/testdata/suggest_empty.json
check_synthetic_json internal/channel/qunar/testdata/price_partial.json
check_synthetic_json internal/channel/qunar/testdata/price_garbage.json
check_synthetic_json internal/channel/qunar/testdata/price_batch25.json
check_synthetic_json internal/channel/fliggy/testdata/city_empty.json
check_synthetic_json internal/channel/fliggy/testdata/city_multi.json
check_synthetic_json internal/channel/fliggy/testdata/search_empty.json
check_synthetic_json internal/channel/fliggy/testdata/search_error.json
check_synthetic_json internal/channel/fliggy/testdata/price_fallback.json
check_synthetic_json internal/channel/fliggy/testdata/intl_calendar_ok.json
check_synthetic_json internal/channel/fliggy/testdata/intl_calendar_throttled.json
check_synthetic_json internal/channel/fliggy/testdata/intl_calendar_empty.json
check_synthetic_json internal/channel/fliggy/testdata/x5_punish.json
check_synthetic_jsonp internal/channel/fliggy/testdata/jsonp_city_search.txt

# 纯文本夹具：不是 JSON，无法带标记，只校验存在。
for text_file in internal/channel/qunar/testdata/http_403.txt internal/channel/qunar/testdata/html_challenge.html; do
  if [ -f "$text_file" ]; then
    pass "3) ${text_file} 存在（纯文本夹具，免 synthetic 标记）"
  else
    fail "3) ${text_file}：文件缺失"
  fi
done

# —— 4. 跨渠道夹具与 golden 逐字节一致 —— #
printf '== 4. 跨渠道夹具与 golden 逐字节一致（sha256）==\n'
compare_sha_pair() {
  local left="$1" right="$2" label="$3"
  if [ ! -f "$left" ]; then
    skip "4) ${label}：${left} 尚不存在，跳过"
    return 0
  fi
  if [ ! -f "$right" ]; then
    skip "4) ${label}：${right} 尚不存在，跳过"
    return 0
  fi
  h_left="$(sha256_of "$left")"
  h_right="$(sha256_of "$right")"
  if [ "$h_left" = "$h_right" ]; then
    pass "4) ${label} sha256 一致（${h_left}）"
  else
    fail "4) ${label} sha256 不一致：${left}=${h_left} ${right}=${h_right}"
  fi
}

compare_sha_pair testdata/fixtures/multi_channel.json internal/price/testdata/multi_channel.json multi_channel.json
compare_sha_pair testdata/golden/golden_merged_sorted.json internal/price/testdata/golden_merged_sorted.json golden_merged_sorted.json
compare_sha_pair testdata/golden/golden_tool_schemas.json internal/mcpserver/testdata/golden_tool_schemas.json golden_tool_schemas.json

# —— 汇总 —— #
printf '\n汇总：通过 %d 项 / 跳过 %d 项 / 失败 %d 项\n' "$PASSED" "$SKIPPED" "$FAILED"
if [ "$FAILED" -gt 0 ]; then
  printf '结果：失败\n'
  exit 1
fi
printf '结果：全部通过\n'
