package httpx

import (
	"bytes"
	"encoding/json"
	"regexp"
)

// numericKeyPattern 匹配裸数字 key，例如 {"a":1,2:"b"} 里的 `,2:`。
var numericKeyPattern = regexp.MustCompile(`([{,])(\d+):`)

// ParseJSONP 从 JSONP 包裹里取出 JSON 正文。
//
// 容忍三种形态：
//   - 裸 JSON：{"a":1}
//   - 回调包裹：cb({...})、null({...})、jQuery123_456({...});
//   - 裸数字 key：{"a":1,2:"b"}（修成 {"a":1,"2":"b"}）
//
// 解析不出合法 JSON 一律返回 apperr.ErrUpstreamChanged（绝不静默返回空）。
func ParseJSONP(body []byte) ([]byte, error) {
	raw := bytes.TrimSpace(body)
	if len(raw) == 0 {
		return nil, upstreamChangedError(opJSONP, "上游响应体为空，解析不出结构", nil)
	}
	if json.Valid(raw) {
		return raw, nil
	}
	if inner, ok := extractJSONPayload(raw); ok {
		return inner, nil
	}
	return nil, upstreamChangedError(opJSONP, "上游响应既不是合法 JSON 也不是合法 JSONP", nil)
}

// extractJSONPayload 从回调包裹里切出 JSON 正文，顺带修裸数字 key。
func extractJSONPayload(raw []byte) ([]byte, bool) {
	start := bytes.IndexByte(raw, '(')
	if start < 0 {
		// 没有括号：整体修一次裸数字 key 再试。
		fixed := fixNumericKeys(raw)
		if json.Valid(fixed) {
			return fixed, true
		}
		return nil, false
	}
	// 从最后一个右括号往前试：正文里含括号时也能切对。
	for end := bytes.LastIndexByte(raw, ')'); end > start; end = bytes.LastIndexByte(raw[:end], ')') {
		inner := bytes.TrimSpace(raw[start+1 : end])
		if json.Valid(inner) {
			return inner, true
		}
		fixed := fixNumericKeys(inner)
		if json.Valid(fixed) {
			return fixed, true
		}
	}
	fixed := fixNumericKeys(raw)
	if json.Valid(fixed) {
		return fixed, true
	}
	return nil, false
}

// fixNumericKeys 把裸数字 key 补上引号：([{,])(\d+): → $1"$2":
func fixNumericKeys(raw []byte) []byte {
	return numericKeyPattern.ReplaceAll(raw, []byte(`${1}"${2}":`))
}
