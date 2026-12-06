package suggest_test

import (
	"testing"

	"flight-mcp/internal/channelid"
	"flight-mcp/internal/price"
	"flight-mcp/internal/suggest"
)

// 本文件是测试侧（老大-测试）的**守门用例**：研发只读评审查出的三个阻断项
// ①②（`DurationKnown` 全包没有一处被置真、add_transfer 硬编码 `durationKnown=false`）
// 当时**并不在我们的守门位上** —— 我们原有的候选生成用例（TC-AC8-13/14/15/16，走
// `GenerateCandidates`）只断言「不编造价格日期 / 代价非空 / 两次运行逐字节一致 /
// origin+changeSummary」，**没有一条断言「生成的候选时长已知且可自动采纳」**
// → 阻断项正是从这条缝里漏过去的。本文件把这条缝补上。
//
// # 断言口径（已与研发对齐）
//
//   - 断言写成**语义**：价格索引里命中了**带真实时长**的条目 ⇒ 该候选
//     `durationKnown == true` 且 `meetsConstraints == true`（owner 示例①可自动采纳）。
//   - **不写死**「必须从哪个字段推导」⇒ 研发换实现方式不会误伤本文件。
//   - 底线写死：`durationKnown == false` ⇒ `durationDeltaMin` 必须是 **nil**
//     （**不得**是 0，也不得是 -1440 那种凭空断言；PRD §7.6 / §5.5）。
//
// # 断言基准：owner 示例①（PRD §5.6）
//
//	基准：北京 → 上海，1800 元 / 600 分
//	候选：加中转站（北京 → 广州 → 上海），1300 元 / 780 分、中转 180 分
//	⇒ 省 500 元、时长多 180 分 ⇒ 满足 R-1（≥100 元）与 R-2（≤180 分）⇒ 可自动采纳。
//
// 离线铁律：本文件是纯函数用例，不触网、不读时钟、不用随机源；
// 全程只用假值（城市名、金额、分钟数），不构造、不读取任何真实凭证。

// l0GuardBaseline 是 owner 示例①的基准方案：北京→上海，1800 元 / 600 分。
func l0GuardBaseline() suggest.Option {
	return suggest.Option{
		Label:         "原方案",
		Legs:          []suggest.Leg{{Dep: "北京", Arr: "上海", Date: "2026-12-20", DurationMin: l0IntPtr(600)}},
		TotalCents:    180000,
		DurationMin:   600,
		DurationKnown: true,
		Countries:     []string{"CN"},
	}
}

// l0GuardIndexWithDuration 是 owner 示例①的价格索引：直飞 北京→上海 1800 元 / 600 分，
// 拆成 北京→广州 600 元 / 400 分 + 广州→上海 700 元 / 380 分。
//
// 条目带 Dep/Arr ⇒ 按**航线**寻址（加中转站候选拆出来的两段在索引里没有自己的段号，
// 只能靠航线命中，PRD §4.6 候选生成规则 ①）。
func l0GuardIndexWithDuration() suggest.PriceIndex {
	return suggest.NewPriceIndex([]suggest.IndexEntry{
		{Channel: channelid.FliggyDomestic, Kind: price.KindFlightDetail, Date: "2026-12-20",
			TotalCents: 180000, LegIndex: 0, DurationMin: 600, Dep: "北京", Arr: "上海"},
		{Channel: channelid.FliggyDomestic, Kind: price.KindFlightDetail, Date: "2026-12-20",
			TotalCents: 60000, LegIndex: 1, DurationMin: 400, Dep: "北京", Arr: "广州"},
		{Channel: channelid.FliggyDomestic, Kind: price.KindFlightDetail, Date: "2026-12-20",
			TotalCents: 70000, LegIndex: 2, DurationMin: 380, Dep: "广州", Arr: "上海"},
	})
}

// l0GuardIndexWithoutDuration 是**同一组航线**、但**拿不到真实起降时刻**的索引：
// 价格有、真实时长没有（`IndexEntry.DurationMin = 0` = 该条报价没有真实时长，
// **不是**「0 分钟」）。
func l0GuardIndexWithoutDuration() suggest.PriceIndex {
	return suggest.NewPriceIndex([]suggest.IndexEntry{
		{Channel: channelid.FliggyDomestic, Kind: price.KindFlightDetail, Date: "2026-12-20",
			TotalCents: 180000, LegIndex: 0, DurationMin: 0, Dep: "北京", Arr: "上海"},
		{Channel: channelid.FliggyDomestic, Kind: price.KindFlightDetail, Date: "2026-12-20",
			TotalCents: 60000, LegIndex: 1, DurationMin: 0, Dep: "北京", Arr: "广州"},
		{Channel: channelid.FliggyDomestic, Kind: price.KindFlightDetail, Date: "2026-12-20",
			TotalCents: 70000, LegIndex: 2, DurationMin: 0, Dep: "广州", Arr: "上海"},
	})
}

// l0GuardFindOrigin 从候选列表里找出指定来源的那条（找不到返回 false）。
func l0GuardFindOrigin(sugs []suggest.Suggestion, origin string) (suggest.Suggestion, bool) {
	for _, s := range sugs {
		if s.Origin == origin {
			return s, true
		}
	}
	return suggest.Suggestion{}, false
}

// TestL0_TCAC8_01_GenerateCandidatesOwnerExampleAutoAdopt 守 TC-AC8-01（🔒）的
// **候选生成路径**：owner 示例① 经 `GenerateCandidates` 之后，加中转站候选必须
// 「时长已知」且「可自动采纳」。
//
// 这条正是我们原先漏掉的守门位（阻断项①② 从这条缝漏过去）：
// 断言语义化 —— 索引里命中了带真实时长的条目 ⇒ 候选 `durationKnown == true`、
// `meetsConstraints == true`；**不**断言「实现必须从哪个字段推导」。
func TestL0_TCAC8_01_GenerateCandidatesOwnerExampleAutoAdopt(t *testing.T) {
	sugs := suggest.GenerateCandidates(suggest.DefaultConfig(), l0GuardBaseline(), l0GuardIndexWithDuration())

	cand, ok := l0GuardFindOrigin(sugs, l0OriginAddTransfer)
	if !ok {
		t.Fatalf("没有产出 origin=%q 的候选；候选 = %+v（owner 示例①必须有加中转站候选）",
			l0OriginAddTransfer, sugs)
	}

	if !cand.DurationKnown {
		t.Errorf("durationKnown = false，期望 true（价格索引里每一段都命中了带真实时长的条目 ⇒ 时长已知）")
	}
	if !cand.MeetsConstraints {
		t.Errorf("meetsConstraints = false，期望 true（owner 示例①：省 500 元 ≥ 100 元、时长多 180 分 ≤ 180 分）；violations = %+v",
			cand.Violations)
	}
	if len(cand.Violations) != 0 {
		t.Errorf("violations = %+v，期望为空", cand.Violations)
	}
	if cand.SavingCents != 50000 {
		t.Errorf("saving = %d 分，期望 50000（省 500 元）", cand.SavingCents)
	}
	if cand.DurationDeltaMin == nil {
		t.Fatalf("durationDeltaMin = nil，期望 180（基准 600 → 候选 780，两边都拿得到真实时刻）")
	}
	if *cand.DurationDeltaMin != 180 {
		t.Errorf("durationDeltaMin = %d，期望 180", *cand.DurationDeltaMin)
	}
	if cand.DurationMin == nil {
		t.Fatalf("durationMin = nil，期望 780（候选拿得到真实时刻）")
	}
	if *cand.DurationMin != 780 {
		t.Errorf("durationMin = %d，期望 780", *cand.DurationMin)
	}
}

// TestL0_TCAC8_13_GenerateCandidatesUnknownDurationNoFabricatedDelta 守 PRD §7.6 / §5.5
// 的**底线**：拿不到真实起降时刻时，候选**不得**产出时长断言。
//
// 这一条守的是研发评审的阻断项③（时长未知仍算 durationDelta → 国际线输出
// `durationDeltaMin: -1440` 的凭空断言）。判据是语义：
//
//	索引里的条目没有真实时长 ⇒ 候选 durationKnown == false
//	⇒ durationDeltaMin 必须是 nil（不是 0、不是 -1440、不是任何编出来的数字）
//	⇒ durationMin 也必须是 nil（不许拿 0 顶替未知）
//	⇒ 价格差照算（saving 仍成立），但不得产出「duration_added」这类时长代价。
//
// 断言里**不**写死 -1440 这个具体数字（那是实现曾经编出来的值，不是契约），
// 只写死「必须是 nil」。
func TestL0_TCAC8_13_GenerateCandidatesUnknownDurationNoFabricatedDelta(t *testing.T) {
	sugs := suggest.GenerateCandidates(suggest.DefaultConfig(), l0GuardBaseline(), l0GuardIndexWithoutDuration())

	cand, ok := l0GuardFindOrigin(sugs, l0OriginAddTransfer)
	if !ok {
		t.Fatalf("没有产出 origin=%q 的候选；候选 = %+v（价格有就必须出候选，缺价才淘汰）",
			l0OriginAddTransfer, sugs)
	}

	if cand.DurationKnown {
		t.Errorf("durationKnown = true，期望 false（索引条目没有真实时长 ⇒ 时长未知）")
	}
	if cand.DurationDeltaMin != nil {
		t.Errorf("durationDeltaMin = %v，期望 nil（时长未知时不得产出任何时长断言，PRD §7.6：出 null 不是 0）",
			*cand.DurationDeltaMin)
	}
	if cand.DurationMin != nil {
		t.Errorf("durationMin = %v，期望 nil（时长未知时不得拿 0 顶替）", *cand.DurationMin)
	}
	for _, c := range cand.Costs {
		if c.Kind == "duration_added" {
			t.Errorf("不得产出 duration_added 代价（时长未知）；costs = %+v", cand.Costs)
		}
	}
	// 价格差照算：省 500 元这件事与时长无关。
	if cand.SavingCents != 50000 {
		t.Errorf("saving = %d 分，期望 50000（价格差照算，与时长未知无关）", cand.SavingCents)
	}
	// 时长未知 ⇒ 不可自动采纳（PRD §5.5：R-10 不通过、needsUserConfirm=true）。
	if cand.MeetsConstraints {
		t.Errorf("meetsConstraints = true，期望 false（时长未知时 R-10 不通过，不得自动采纳）")
	}
	if !l0HasRule(cand.Violations, suggest.RuleNoAutoAdopt) {
		t.Errorf("violations = %+v，期望含 %s（时长未知 ⇒ 不自动采纳）", cand.Violations, suggest.RuleNoAutoAdopt)
	}
}
