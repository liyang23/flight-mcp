package httpx

import (
	"encoding/json"
	"errors"
	"testing"

	"flight-mcp/internal/apperr"
)

// TestParseJSONP：容忍 null({...}) 前缀、cb(...) 回调包裹与裸数字 key。
func TestParseJSONP(t *testing.T) {
	cases := []struct {
		name string
		body string
		want string
	}{
		{"裸 JSON", `{"a":1}`, `{"a":1}`},
		{"null 前缀", `null({"a":1})`, `{"a":1}`},
		{"cb 包裹", `cb({"a":1})`, `{"a":1}`},
		{"带分号的 cb 包裹", `cb({"a":1});`, `{"a":1}`},
		{"jQuery 包裹", `jQuery1234_5678({"a":1})`, `{"a":1}`},
		{"裸数字 key", `{"a":1,2:"b"}`, `{"a":1,"2":"b"}`},
		{"裸数字 key 在包裹里", `cb({"a":1,2:"b"})`, `{"a":1,"2":"b"}`},
		{"首个 key 是裸数字", `{2:"b","a":1}`, `{"2":"b","a":1}`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := ParseJSONP([]byte(tc.body))
			if err != nil {
				t.Fatalf("解析失败：%v", err)
			}
			if string(got) != tc.want {
				t.Fatalf("期望 %s，得到 %s", tc.want, string(got))
			}
			// 结果必须是合法 JSON。
			if !json.Valid(got) {
				t.Fatalf("结果不是合法 JSON：%s", string(got))
			}
		})
	}
}

// TestParseJSONPRejectsGarbage：解析不出合法 JSON → ErrUpstreamChanged。
func TestParseJSONPRejectsGarbage(t *testing.T) {
	for _, body := range []string{"", "   ", "这不是 JSON", `{"a":`, "cb({", "<html>验证页</html>"} {
		got, err := ParseJSONP([]byte(body))
		if err == nil {
			t.Fatalf("输入 %q 应当解析失败，却得到 %s", body, string(got))
		}
		if !errors.Is(err, apperr.ErrUpstreamChanged) {
			t.Fatalf("输入 %q 期望 ErrUpstreamChanged，得到 %v", body, err)
		}
		if got != nil {
			t.Fatalf("解析失败时不得返回半截结果：%s", string(got))
		}
	}
}

// TestParseJSONPKeepsStringContent：正文里的括号不能破坏解析。
func TestParseJSONPKeepsStringContent(t *testing.T) {
	got, err := ParseJSONP([]byte(`{"msg":"价格 (含税)"}`))
	if err != nil {
		t.Fatalf("解析失败：%v", err)
	}
	var out struct {
		Msg string `json:"msg"`
	}
	if err := json.Unmarshal(got, &out); err != nil {
		t.Fatalf("结果不是合法 JSON：%v", err)
	}
	if out.Msg != "价格 (含税)" {
		t.Fatalf("字符串内容被破坏：%q", out.Msg)
	}
}
