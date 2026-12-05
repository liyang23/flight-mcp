package suggest_test

import (
	"testing"

	"flight-mcp/internal/suggest"
)

// 本文件是 AC-8 建议规则「阈值 / 规则常量」层的 L0 纯函数用例（第一批，可直接跑）。
//
// # 覆盖用例
//
//	TC-AC8-22（L0 部分）：阈值数字逐字相等——默认组与改过阈值组各跑一遍，
//	                      阈值数字必须逐字取自配置，不得在判定代码里硬编码。
//	TC-AC8-20（L0 部分）：第二组阈值参数（minSavingYuan=500、maxExtraDurationMin=60），
//	                      其余阈值仍同默认。
//
// # 命名与包约定（与研发同目录并存，函数名互不冲突）
//
//   - 本文件用外部测试包 package suggest_test；研发的内包测试 package suggest 同目录并存，
//     两边的 Test 函数名与包级标识符互不冲突，研发不用改任何东西。
//   - L0 一律用 TestL0_ 前缀，文件名 *_l0_test.go；研发侧用 TestStep1_ / *_step1_test.go。
//
// # 依赖关系
//
// 判定循环（哪些候选 meetsConstraints == true）还没实现，见同目录
// ac8_pending_l0_test.go（//go:build l0_pending）。本文件只守「阈值从哪来」这一层：
// 常量值 == PRD §5.2 阈值表、覆盖后其余项不被带着变、两次调用互不影响、
// 规则编号 R-1..R-10 的字面量固定（TC-AC8-2/4/5/6/7/8/9/19 断言 violations 里
// 规则编号时依赖这些字面量）。
//
// 本文件不触网、不读时钟、不用随机源。

// l0PRDThresholdTable 是 PRD §5.2 阈值表（§5.2「采纳规则（阈值表）」R-1..R-9）。
//
// 键是 Config 的字段名，值是 PRD 里的数字；单位换算在这里做一次（全批只此一处）：
// PRD 用「元 / 分钟」，Config 内部用「分 / 分钟」。
var l0PRDThresholdTable = map[string]int64{
	// R-1 省够钱：minSavingYuan = 100 元。
	"MinSavingCents": 100 * 100,
	// R-2 换得起时间：maxExtraDurationMin = 180 分钟。
	"MaxDurationDeltaMin": 180,
	// R-3 中转不能太赶：minTransferMin = 90 分钟。
	"MinLayoverMin": 90,
	// R-4 中转不能太久：maxTransferMin = 300 分钟。
	"MaxLayoverMin": 300,
	// R-5 停留不缩水：minStayHours = 12 小时。
	"MinStayHours": 12,
	// R-9 日期平移上限：maxDateShiftDays = 3（绝对上限 7）。
	"MaxDateShiftDays": 3,
	// R-9 绝对上限：7 天。
	"AbsoluteMaxDateShiftDays": 7,
}

// l0ConfigValues 把一份 Config 摊平成「字段名 → 数值」，便于逐项比对阈值表。
func l0ConfigValues(c suggest.Config) map[string]int64 {
	return map[string]int64{
		"MinSavingCents":           c.MinSavingCents,
		"MaxDurationDeltaMin":      int64(c.MaxDurationDeltaMin),
		"MinLayoverMin":            int64(c.MinLayoverMin),
		"MaxLayoverMin":            int64(c.MaxLayoverMin),
		"MinStayHours":             int64(c.MinStayHours),
		"MaxDateShiftDays":         int64(c.MaxDateShiftDays),
		"AbsoluteMaxDateShiftDays": int64(c.AbsoluteMaxDateShiftDays),
	}
}

// TestL0_TCAC8_22_DefaultConfigThresholdTableMatchesPRD 守 TC-AC8-22 的「默认组」。
//
// 断言：DefaultConfig() 返回的七个阈值逐项等于 PRD §5.2 阈值表。
// 默认组是所有阈值用例的基准（TC-AC8-1/3 的边界判定、TC-AC8-20 的「其余同默认」
// 都以此为参照），默认值错了整批判定就全错。
func TestL0_TCAC8_22_DefaultConfigThresholdTableMatchesPRD(t *testing.T) {
	got := l0ConfigValues(suggest.DefaultConfig())

	for field, want := range l0PRDThresholdTable {
		v, ok := got[field]
		if !ok {
			t.Errorf("DefaultConfig() 缺字段 %s", field)
			continue
		}
		if v != want {
			t.Errorf("DefaultConfig().%s = %d，期望 %d（PRD §5.2 阈值表）", field, v, want)
		}
	}
	if len(got) != len(l0PRDThresholdTable) {
		t.Errorf("DefaultConfig() 有 %d 个阈值字段，期望 %d（阈值表项数）",
			len(got), len(l0PRDThresholdTable))
	}
}

// TestL0_TCAC8_22_PackageThresholdConstantsMatchPRD 守 TC-AC8-22 的「默认组」。
//
// 断言：包级默认常量（DefaultMinSavingCents 等）逐项等于 PRD §5.2 阈值表。
// suggest.DefaultConfig() 的取值来源就是这些常量，两者必须一致，否则「默认值」有两个说法。
func TestL0_TCAC8_22_PackageThresholdConstantsMatchPRD(t *testing.T) {
	got := map[string]int64{
		"MinSavingCents":           suggest.DefaultMinSavingCents,
		"MaxDurationDeltaMin":      int64(suggest.DefaultMaxDurationDeltaMin),
		"MinLayoverMin":            int64(suggest.DefaultMinLayoverMin),
		"MaxLayoverMin":            int64(suggest.DefaultMaxLayoverMin),
		"MinStayHours":             int64(suggest.DefaultMinStayHours),
		"MaxDateShiftDays":         int64(suggest.DefaultMaxDateShiftDays),
		"AbsoluteMaxDateShiftDays": int64(suggest.DefaultAbsoluteMaxDateShiftDays),
	}

	for field, want := range l0PRDThresholdTable {
		if got[field] != want {
			t.Errorf("常量 %s = %d，期望 %d（PRD §5.2 阈值表）", field, got[field], want)
		}
	}
}

// TestL0_TCAC8_22_DefaultConfigReturnsIndependentCopy 守 TC-AC8-22 的「默认组」。
//
// 断言：两次调用 DefaultConfig() 得到互不影响的两份值——改掉其中一份的阈值，
// 另一份与后续调用都不受影响（防止哪天改成返回共享的全局变量 / 指针）。
func TestL0_TCAC8_22_DefaultConfigReturnsIndependentCopy(t *testing.T) {
	first := suggest.DefaultConfig()
	first.MinSavingCents = 1
	first.MinLayoverMin = 2
	first.MaxLayoverMin = 3

	second := l0ConfigValues(suggest.DefaultConfig())
	if second["MinSavingCents"] != l0PRDThresholdTable["MinSavingCents"] {
		t.Errorf("改动一份后重新调用，MinSavingCents = %d，期望 %d（默认值不得被共享状态污染）",
			second["MinSavingCents"], l0PRDThresholdTable["MinSavingCents"])
	}
	if second["MinLayoverMin"] != l0PRDThresholdTable["MinLayoverMin"] {
		t.Errorf("改动一份后重新调用，MinLayoverMin = %d，期望 %d",
			second["MinLayoverMin"], l0PRDThresholdTable["MinLayoverMin"])
	}
	if second["MaxLayoverMin"] != l0PRDThresholdTable["MaxLayoverMin"] {
		t.Errorf("改动一份后重新调用，MaxLayoverMin = %d，期望 %d",
			second["MaxLayoverMin"], l0PRDThresholdTable["MaxLayoverMin"])
	}
}

// TestL0_TCAC8_20_OverrideThresholdSetKeepsOtherDefaults 守 TC-AC8-20 的 L0 部分。
//
// 断言：第二组阈值参数（minSavingYuan=500、maxExtraDurationMin=60）写进 Config 后，
// ① 这两项逐字等于传入值（不得被换算成别的单位 / 不得被截断）；② 其余五项仍等于默认。
// 「改过阈值组与默认组走同一套判定代码」的前提就是：只有被覆盖的项变了。
func TestL0_TCAC8_20_OverrideThresholdSetKeepsOtherDefaults(t *testing.T) {
	cfg := suggest.DefaultConfig()
	cfg.MinSavingCents = 500 * 100
	cfg.MaxDurationDeltaMin = 60

	got := l0ConfigValues(cfg)

	// ① 被覆盖的两项逐字等于传入值。
	if got["MinSavingCents"] != 500*100 {
		t.Errorf("覆盖后 MinSavingCents = %d，期望 %d（500 元 = 50000 分）",
			got["MinSavingCents"], 500*100)
	}
	if got["MaxDurationDeltaMin"] != 60 {
		t.Errorf("覆盖后 MaxDurationDeltaMin = %d，期望 60", got["MaxDurationDeltaMin"])
	}

	// ② 其余五项仍等于默认。
	for _, field := range []string{
		"MinLayoverMin",
		"MaxLayoverMin",
		"MinStayHours",
		"MaxDateShiftDays",
		"AbsoluteMaxDateShiftDays",
	} {
		if got[field] != l0PRDThresholdTable[field] {
			t.Errorf("覆盖后 %s = %d，期望 %d（未被覆盖的阈值应保持默认）",
				field, got[field], l0PRDThresholdTable[field])
		}
	}

	// ③ 覆盖组必须真的与默认组不同（否则这组参数没生效，TC-AC8-20 无意义）。
	def := l0ConfigValues(suggest.DefaultConfig())
	if def["MinSavingCents"] == got["MinSavingCents"] {
		t.Errorf("覆盖组与默认组的 MinSavingCents 相同（都是 %d），阈值未生效",
			got["MinSavingCents"])
	}
	if def["MaxDurationDeltaMin"] == got["MaxDurationDeltaMin"] {
		t.Errorf("覆盖组与默认组的 MaxDurationDeltaMin 相同（都是 %d），阈值未生效",
			got["MaxDurationDeltaMin"])
	}
}

// TestL0_TCAC8_02_RuleIDLiteralsMatchPRD 守「规则编号字面量」这一层。
//
// TC-AC8-2 / 4 / 5 / 6 / 7 / 8 / 9 / 19 的断言都要求 violations 里出现固定的规则编号
// （R-1 / R-2 / R-5 / R-6 / R-3 / R-4 / R-7 / R-8 / R-10 / R-9）。
// 这些字面量由包常量提供，判定循环（ac8_pending_l0_test.go）依赖它们。
//
// 断言：R-1..R-10 的常量值逐字等于 PRD §5.2 的规则编号，且两两不同。
func TestL0_TCAC8_02_RuleIDLiteralsMatchPRD(t *testing.T) {
	got := map[string]string{
		"R-1":  suggest.RuleMinSaving,
		"R-2":  suggest.RuleMaxDurationDelta,
		"R-3":  suggest.RuleMinLayover,
		"R-4":  suggest.RuleMaxLayover,
		"R-5":  suggest.RuleMinStay,
		"R-6":  suggest.RuleNoFewerDays,
		"R-7":  suggest.RuleSameCountrySet,
		"R-8":  suggest.RuleKeepFirstLastCity,
		"R-9":  suggest.RuleDateShift,
		"R-10": suggest.RuleNoAutoAdopt,
	}

	for id, value := range got {
		if value != id {
			t.Errorf("规则编号常量 = %q，期望 %q", value, id)
		}
	}

	seen := map[string]bool{}
	for _, value := range got {
		if seen[value] {
			t.Errorf("规则编号 %q 出现了两次，规则编号必须两两不同", value)
		}
		seen[value] = true
	}
	if len(seen) != 10 {
		t.Errorf("规则编号共 %d 个，期望 10（R-1..R-10）", len(seen))
	}
}

// TestL0_TCAC8_22_ThresholdOrderInvariants 守 PRD §5.2 阈值表内部的序关系。
//
// 这些序关系被 PRD §5.2 与 §7.6 依赖：小于阈值不通过、等于阈值通过（闭区间），
// 所以下限必须小于上限；日期平移的常规范围必须不超过绝对上限。
func TestL0_TCAC8_22_ThresholdOrderInvariants(t *testing.T) {
	c := suggest.DefaultConfig()

	if c.MinLayoverMin > c.MaxLayoverMin {
		t.Errorf("中转下限 %d > 中转上限 %d，阈值区间为空", c.MinLayoverMin, c.MaxLayoverMin)
	}
	if c.MaxDateShiftDays > c.AbsoluteMaxDateShiftDays {
		t.Errorf("常规日期平移上限 %d > 绝对上限 %d", c.MaxDateShiftDays, c.AbsoluteMaxDateShiftDays)
	}
	if c.MinSavingCents <= 0 {
		t.Errorf("省额门槛 %d 必须为正", c.MinSavingCents)
	}
	if c.MinStayHours <= 0 {
		t.Errorf("每城停留下限 %d 必须为正", c.MinStayHours)
	}
}
