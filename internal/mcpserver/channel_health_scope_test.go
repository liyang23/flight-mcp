package mcpserver_test

// 本文件是 item 21 复核补改的回归用例。
//
// 背景（PM 裁定）：owner 拍板的是「对外不再声称首批支持国际日期比价」，
// 而 check_channel_health 的 supportedChannels 是**对外响应字段** ——
// 把一个没有直连适配器、首批明确不实现的渠道列在里面就是在对外声称受支持。
// 因此 fliggy_intl_calendar 必须从 supportedChannels 移到 deferredChannels
// （与 fliggy_intl_detail 同一套标准）。
//
// 断言：
// ① 默认调用：supportedChannels 恰含三个首批国内线渠道
//    （qunar_lowprice / qunar_list / fliggy_domestic），不含 fliggy_intl_calendar；
// ② deferredChannels 含 fliggy_intl_calendar 与 fliggy_intl_detail，且各有原因文案；
// ③ 显式点名 fliggy_intl_calendar 仍然合法：channels 里如实报它的健康状态，
//    但它既不进 supportedChannels，也不从 deferredChannels 里消失
//    （同一工具里不出现「既声称受支持、又说延后」的两套标准）。

import (
	"reflect"
	"sort"
	"testing"
)

// scopeHealthCall 调一次 check_channel_health 并取回 data。
func scopeHealthCall(t *testing.T, args map[string]any) (map[string]any, []byte) {
	t.Helper()
	session := newGuardSession(t)
	raw, env := guardCall(t, session, "check_channel_health", args)
	if ok, _ := env["ok"].(bool); !ok {
		t.Fatalf("check_channel_health 的 ok 应为 true：%s", raw)
	}
	return guardData(t, env), raw
}

// scopeHealthStrings 取 data 里某个字符串数组字段。
func scopeHealthStrings(t *testing.T, data map[string]any, key string) []string {
	t.Helper()
	raw, ok := data[key].([]any)
	if !ok {
		t.Fatalf("data.%s 不是数组：%v", key, data[key])
	}
	out := make([]string, 0, len(raw))
	for _, v := range raw {
		s, ok := v.(string)
		if !ok {
			t.Fatalf("data.%s 里混进了非字符串元素：%v", key, v)
		}
		out = append(out, s)
	}
	return out
}

// scopeHealthDeferred 取 data.deferredChannels 的「渠道 → 原因」映射。
func scopeHealthDeferred(t *testing.T, data map[string]any) map[string]string {
	t.Helper()
	raw, ok := data["deferredChannels"].([]any)
	if !ok {
		t.Fatalf("data.deferredChannels 不是数组：%v", data["deferredChannels"])
	}
	out := map[string]string{}
	for _, v := range raw {
		m, ok := v.(map[string]any)
		if !ok {
			t.Fatalf("data.deferredChannels 的元素不是对象：%v", v)
		}
		ch, _ := m["channel"].(string)
		reason, _ := m["reason"].(string)
		out[ch] = reason
	}
	return out
}

// TestCheckChannelHealth_SupportedIsDomesticOnly 守「supportedChannels 只列首批渠道」。
func TestCheckChannelHealth_SupportedIsDomesticOnly(t *testing.T) {
	data, raw := scopeHealthCall(t, map[string]any{})

	got := scopeHealthStrings(t, data, "supportedChannels")
	sort.Strings(got)
	want := []string{"fliggy_domestic", "qunar_list", "qunar_lowprice"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("supportedChannels = %v，期望 %v（首批只做国内线三个）：%s", got, want, raw)
	}

	deferred := scopeHealthDeferred(t, data)
	for _, ch := range []string{"fliggy_intl_calendar", "fliggy_intl_detail"} {
		reason, ok := deferred[ch]
		if !ok {
			t.Errorf("deferredChannels 里没有 %s：%s", ch, raw)
			continue
		}
		if reason == "" {
			t.Errorf("deferredChannels 里 %s 的 reason 为空：%s", ch, raw)
		}
	}
	// 首批渠道不得被当成延后渠道。
	for _, ch := range want {
		if _, ok := deferred[ch]; ok {
			t.Errorf("首批渠道 %s 不该出现在 deferredChannels 里：%s", ch, raw)
		}
	}
}

// TestCheckChannelHealth_ExplicitIntlCalendarNotSupported 守「显式点名延后渠道时
// 仍是诚实缺席，不在 supportedChannels 里、也不从 deferredChannels 里消失」。
func TestCheckChannelHealth_ExplicitIntlCalendarNotSupported(t *testing.T) {
	data, raw := scopeHealthCall(t, map[string]any{
		"channels": []any{"fliggy_intl_calendar"},
	})

	for _, ch := range scopeHealthStrings(t, data, "supportedChannels") {
		if ch == "fliggy_intl_calendar" {
			t.Errorf("显式点名延后渠道时 supportedChannels 里不该有它：%s", raw)
		}
	}

	deferred := scopeHealthDeferred(t, data)
	if reason, ok := deferred["fliggy_intl_calendar"]; !ok || reason == "" {
		t.Errorf("显式点名延后渠道时 deferredChannels 里仍要有它并带原因：%v：%s", deferred, raw)
	}

	// 显式点名仍然合法：channels 里如实报它的健康状态。
	entries, ok := data["channels"].([]any)
	if !ok {
		t.Fatalf("data.channels 不是数组：%v", data["channels"])
	}
	found := false
	for _, v := range entries {
		m, ok := v.(map[string]any)
		if !ok {
			t.Fatalf("data.channels 的元素不是对象：%v", v)
		}
		if ch, _ := m["channel"].(string); ch == "fliggy_intl_calendar" {
			found = true
		}
	}
	if !found {
		t.Errorf("显式点名 fliggy_intl_calendar 时 channels 里应如实报它的健康状态：%s", raw)
	}
}
