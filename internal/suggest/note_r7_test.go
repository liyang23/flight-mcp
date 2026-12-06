package suggest_test

// 本文件是「对外 note 缺陷①」的回归用例：国家集合为空时不该打 R-7。
//
// 缺陷来源：docs/handoff-fix-two-notes.md 缺陷 1 —— compare_itinerary_options
// 给候选打「R-7: 国家集合变了：CN → 」（箭头后是**空**的国家集合）。
//
// 口径：**空集合 = 未知**（这一程经过哪些国家没查出来）⇒ 判不了「变了」，
// 不误报；两个行程工具（compare / suggest）走同一条领域层规则，口径一致。
// R-7「国家集合变了」的语义不变：两边都已知且不同 ⇒ 仍然判违规。
//
// 铁律：纯函数，不触网、不读时钟、不用随机源，只用假值。

import (
	"testing"

	"flight-mcp/internal/suggest"
)

// noteIntPtr 取整数的指针。
func noteIntPtr(v int) *int { return &v }

// TestNote_R7SkipsUnknownCountrySet 锁住 R-7 的空集合口径。
func TestNote_R7SkipsUnknownCountrySet(t *testing.T) {
	cfg := suggest.DefaultConfig()

	baseline := suggest.Option{
		Label:         "原方案",
		Legs:          []suggest.Leg{{Dep: "北京", Arr: "上海", Date: "2026-12-20", DurationMin: noteIntPtr(600)}},
		TotalCents:    180000,
		DurationMin:   600,
		DurationKnown: true,
		Countries:     []string{"CN"},
	}
	// 候选没带国家集合（未知）⇒ 不该判「国家集合变了」。
	candidate := suggest.Option{
		Label:         "候选方案",
		Legs:          []suggest.Leg{{Dep: "北京", Arr: "上海", Date: "2026-12-20", DurationMin: noteIntPtr(600)}},
		TotalCents:    130000,
		DurationMin:   600,
		DurationKnown: true,
	}

	sugg, _ := suggest.Judge(cfg, baseline, candidate)
	for _, v := range sugg.Violations {
		if v.Rule == suggest.RuleSameCountrySet {
			t.Errorf("候选国家集合为空（未知）时不该触发 R-7；violations = %+v", sugg.Violations)
		}
	}

	// 反向：两边都已知且不同 ⇒ R-7 仍要判（口径语义不变）。
	known := candidate
	known.Countries = []string{"CN", "JP"}
	suggKnown, _ := suggest.Judge(cfg, baseline, known)
	found := false
	for _, v := range suggKnown.Violations {
		if v.Rule == suggest.RuleSameCountrySet {
			found = true
		}
	}
	if !found {
		t.Errorf("两边国家集合都已知且不同时必须触发 R-7；violations = %+v", suggKnown.Violations)
	}
}
