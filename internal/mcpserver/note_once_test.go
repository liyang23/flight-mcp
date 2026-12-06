package mcpserver_test

// 本文件是「对外 note 缺陷」的回归用例（docs/handoff-fix-two-notes.md）：
//
//	① 缺陷 1：compare_itinerary_options 给候选误打「R-7: 国家集合变了：CN → 」
//	   （候选的国家集合为空 = 未知 ⇒ 判不了「变了」；两个行程工具口径要一致）。
//	② 缺陷 2：行程类工具的 notes 里「价格为查询时刻报价」重复两次
//	   （固定说明由聚合层统一挂一次，调用方不再追加）。
//
// 铁律：不触网、不读真实凭证、不用随机源；桩渠道 + 假值。

import (
	"strings"
	"testing"

	"flight-mcp/internal/channelid"
	"flight-mcp/internal/price"
)

// noteFixedText 是 PRD §7.5 锁死的固定说明文案（原文引用，一字不改）。
const noteFixedText = "价格为查询时刻报价，不保证可出票"

// noteCount 数 notes 里含指定文案的条数。
func noteCount(notes []any, text string) int {
	n := 0
	for _, x := range notes {
		if s, ok := x.(string); ok && strings.Contains(s, text) {
			n++
		}
	}
	return n
}

// noteAssertNoR7 断言方案的 violations 里没有 R-7（国家集合为空不该判「变了」）。
func noteAssertNoR7(t *testing.T, data map[string]any, raw []byte) {
	t.Helper()
	for _, opt := range guardList(t, data["options"]) {
		obj := guardObj(t, opt)
		for _, v := range guardList(t, obj["violations"]) {
			s, _ := v.(string)
			if strings.HasPrefix(s, "R-7") || strings.Contains(s, "国家集合变了") {
				t.Errorf("方案 %v 不该带 R-7 违规（国家集合为空 = 未知）：%s", obj["label"], raw)
			}
		}
	}
}

// TestNote_ItineraryToolsFixedNoteOnceAndNoSpuriousR7 锁住两处 note 缺陷。
func TestNote_ItineraryToolsFixedNoteOnceAndNoSpuriousR7(t *testing.T) {
	ch := &guardChannel{id: channelid.FliggyDomestic}
	ch.pricing = func(dep, arr, date string) (price.Quote, bool) {
		return guardQuote(t, channelid.FliggyDomestic, dep, arr, date, 50000, guardIntPtr(120)), true
	}
	session := newGuardSession(t, ch)

	// —— compare_itinerary_options ——
	raw, env := guardCall(t, session, "compare_itinerary_options", map[string]any{
		"options": []any{
			map[string]any{
				"label": "基准方案",
				"legs":  []any{map[string]any{"dep": "北京", "arr": "上海", "date": "2026-12-20"}},
			},
			map[string]any{
				"label": "候选方案",
				"legs":  []any{map[string]any{"dep": "北京", "arr": "上海", "date": "2026-12-20"}},
			},
		},
		"baselineLabel": "基准方案",
		"channels":      []any{"fliggy_domestic"},
	})
	if ok, _ := env["ok"].(bool); !ok {
		t.Fatalf("compare_itinerary_options 的 ok 应为 true：%s", raw)
	}
	data := guardData(t, env)

	// 断言前提：两个方案都在（否则下面的 R-7 断言是空跑）。
	if opts := guardList(t, data["options"]); len(opts) != 2 {
		t.Fatalf("compare 应返回 2 个方案，实际 %d 个：%s", len(opts), raw)
	}

	// 缺陷 ①：候选不该被打上「R-7: 国家集合变了：CN → 」。
	noteAssertNoR7(t, data, raw)

	// 缺陷 ②：固定说明在同一个 notes 里只出现一次。
	if n := noteCount(guardList(t, data["notes"]), noteFixedText); n != 1 {
		t.Errorf("compare 的 notes 里固定说明应出现 1 次，实际 %d 次：%s", n, raw)
	}

	// —— suggest_itinerary_variants（同一口径：notes 只出现一次，也不带 R-7）——
	rawS, envS := guardCall(t, session, "suggest_itinerary_variants", map[string]any{
		"trip": map[string]any{
			"cities": []string{"北京", "上海"},
			"dates":  []string{"2026-12-20"},
		},
		"channels": []any{"fliggy_domestic"},
	})
	if ok, _ := envS["ok"].(bool); !ok {
		t.Fatalf("suggest_itinerary_variants 的 ok 应为 true：%s", rawS)
	}
	dataS := guardData(t, envS)
	if opts := guardList(t, dataS["options"]); len(opts) == 0 {
		t.Fatalf("suggest 应返回候选方案：%s", rawS)
	}
	noteAssertNoR7(t, dataS, rawS)
	if n := noteCount(guardList(t, dataS["notes"]), noteFixedText); n != 1 {
		t.Errorf("suggest 的 notes 里固定说明应出现 1 次，实际 %d 次：%s", n, rawS)
	}
}
