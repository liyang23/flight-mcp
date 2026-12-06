package suggest

import (
	"encoding/json"
	"strings"
	"testing"

	"flight-mcp/internal/channelid"
	"flight-mcp/internal/price"
)

// 本文件是研发侧（Step 2 第一批）对 internal/suggest 新增符号的自测。
//
// 命名与包约定（与测试侧的 L0 用例并存）：研发侧用内包 package suggest、
// TestStep1_ 前缀、文件名 *_step1_test.go；测试侧用外部包 package suggest_test、
// TestL0_ 前缀、文件名 *_l0_test.go。两边标识符互不冲突。

// step1IntPtr 给出一个 int 的指针：Leg.DurationMin 是 *int，nil 表示未知
// （PRD §4.5 / §7.6：拿不到真实时刻不许用 0 顶替）。
func step1IntPtr(v int) *int {
	out := v
	return &out
}

// step1BaselineB 是 owner 示例②的基准方案：上海-首尔-釜山-上海，4200 元。
func step1BaselineB() Option {
	return Option{
		Label:         "原方案",
		Legs:          []Leg{{Dep: "上海", Arr: "首尔", Date: "2026-12-20", DurationMin: step1IntPtr(600)}, {Dep: "首尔", Arr: "釜山", Date: "2026-12-23", DurationMin: step1IntPtr(480)}, {Dep: "釜山", Arr: "上海", Date: "2026-12-26", DurationMin: step1IntPtr(360)}},
		TotalCents:    420000,
		DurationMin:   1440,
		DurationKnown: true,
		Countries:     []string{"CN", "KR"},
	}
}

// step1CandidateB 是 owner 示例②的候选：上海-釜山-首尔-上海，省 100 元。
func step1CandidateB(totalCents int64) Option {
	return Option{
		Label:         "方案B",
		Legs:          []Leg{{Dep: "上海", Arr: "釜山", Date: "2026-12-20", DurationMin: step1IntPtr(600)}, {Dep: "釜山", Arr: "首尔", Date: "2026-12-23", DurationMin: step1IntPtr(480)}, {Dep: "首尔", Arr: "上海", Date: "2026-12-26", DurationMin: step1IntPtr(360)}},
		TotalCents:    totalCents,
		DurationMin:   1440,
		DurationKnown: true,
		Countries:     []string{"CN", "KR"},
	}
}

// step1BaselineA 是 owner 示例①的基准方案：1800 元 / 600 分。
func step1BaselineA() Option {
	return Option{
		Label:         "原方案",
		Legs:          []Leg{{Dep: "北京", Arr: "上海", Date: "2026-12-20", DurationMin: step1IntPtr(600)}},
		TotalCents:    180000,
		DurationMin:   600,
		DurationKnown: true,
		Countries:     []string{"CN"},
	}
}

// step1CandidateA 是 owner 示例①的候选：1300 元 / 780 分、中转 180 分。
func step1CandidateA() Option {
	return Option{
		Label: "加中转站",
		Legs: []Leg{
			{Dep: "北京", Arr: "广州", Date: "2026-12-20", DurationMin: step1IntPtr(400), LayoverMin: 180, TransferCities: []string{"广州"}},
			{Dep: "广州", Arr: "上海", Date: "2026-12-20", DurationMin: step1IntPtr(380)},
		},
		TotalCents:    130000,
		DurationMin:   780,
		DurationKnown: true,
		Countries:     []string{"CN"},
	}
}

// step1IndexOwnerA 是 owner 示例①的价格索引：直飞北京→上海 1800 元 / 600 分，
// 拆成北京→广州 600 元 / 400 分 + 广州→上海 700 元 / 380 分。
//
// 条目带 Dep/Arr ⇒ 按「航线」寻址（PRD §4.6 候选生成规则 ①）：加中转站候选
// 拆出来的两段没有自己的段号，只能靠航线命中。
//
// 只给「广州」这一条中转航线配了价，其余中转城市查不到价 ⇒ 会被取价淘汰。
func step1IndexOwnerA() PriceIndex {
	return NewPriceIndex([]IndexEntry{
		{Channel: channelid.FliggyIntlDetail, Kind: price.KindFlightDetail, Date: "2026-12-20", TotalCents: 180000, LegIndex: 0, DurationMin: 600, Dep: "北京", Arr: "上海"},
		{Channel: channelid.FliggyIntlDetail, Kind: price.KindFlightDetail, Date: "2026-12-20", TotalCents: 60000, LegIndex: 1, DurationMin: 400, Dep: "北京", Arr: "广州"},
		{Channel: channelid.FliggyIntlDetail, Kind: price.KindFlightDetail, Date: "2026-12-20", TotalCents: 70000, LegIndex: 2, DurationMin: 380, Dep: "广州", Arr: "上海"},
	})
}

// TestStep1_JudgeR1ThresholdComesFromConfig：R-1 的阈值只从 Config 读，
// 且说明里出现的是配置里的那个数字（不是硬编码常量）。
//
// 用省 100 元的候选 + 200 元阈值：省得不够 → R-1 不通过，说明里必须带 200。
func TestStep1_JudgeR1ThresholdComesFromConfig(t *testing.T) {
	cfg := DefaultConfig()
	cfg.MinSavingCents = 200 * 100

	sugg, _ := Judge(cfg, step1BaselineB(), step1CandidateB(410000))

	if sugg.MeetsConstraints {
		t.Errorf("meetsConstraints = true，期望 false（只省 100 元，低于阈值 200 元）")
	}
	detail := ""
	for _, v := range sugg.Violations {
		if v.Rule == RuleMinSaving {
			detail = v.Detail
		}
	}
	if detail == "" {
		t.Fatalf("violations = %+v，期望含 R-1", sugg.Violations)
	}
	if !strings.Contains(detail, "200") {
		t.Errorf("R-1 的说明 %q 必须带来自配置的阈值 200（不得硬编码常量）", detail)
	}
}

// TestStep1_JudgeR1SavingAboveThresholdPasses：省的钱够多时 R-1 通过。
//
// 这是 R-1 的另一半口径（PRD §5.2：saving >= minSavingYuan 即通过，
// 阈值等于省额时也算通过）。省 500 元、阈值 200 元 → 通过。
func TestStep1_JudgeR1SavingAboveThresholdPasses(t *testing.T) {
	cfg := DefaultConfig()
	cfg.MinSavingCents = 200 * 100

	sugg, _ := Judge(cfg, step1BaselineA(), step1CandidateA())

	if sugg.SavingCents != 50000 {
		t.Errorf("saving = %d 分，期望 50000（省 500 元）", sugg.SavingCents)
	}
	for _, v := range sugg.Violations {
		if v.Rule == RuleMinSaving {
			t.Errorf("省 500 元高于阈值 200 元时不该有 R-1；violations = %+v", sugg.Violations)
		}
	}
}

// TestStep1_JudgeUnknownDurationHasNoDurationDelta：时长未知时不得凭空断言时长差
// （评审阻断 3 / PRD §5.5 / skill 规格 SP-10）。
//
// 基准拿不到真实时刻 ⇒ durationDeltaMin 为 nil、不产出 duration_added 代价、
// R-2 按不通过处理（保守）、R-10 转「待你确认」。价格差照算。
func TestStep1_JudgeUnknownDurationHasNoDurationDelta(t *testing.T) {
	cfg := DefaultConfig()
	baseline := step1BaselineA()
	baseline.DurationKnown = false
	candidate := step1CandidateA()
	candidate.DurationKnown = false

	sugg, delta := Judge(cfg, baseline, candidate)

	if sugg.DurationDeltaMin != nil {
		t.Errorf("durationDeltaMin = %v，期望 nil（时长未知不得用 0 顶替）", *sugg.DurationDeltaMin)
	}
	if sugg.DurationMin != nil {
		t.Errorf("durationMin = %v，期望 nil", *sugg.DurationMin)
	}
	if delta.DurationMin != nil {
		t.Errorf("delta.durationMin = %v，期望 nil", *delta.DurationMin)
	}
	for _, c := range sugg.Costs {
		if c.Kind == "duration_added" {
			t.Errorf("时长未知时不得产出 duration_added 代价；costs = %+v", sugg.Costs)
		}
	}
	rules := map[string]bool{}
	for _, v := range sugg.Violations {
		rules[v.Rule] = true
	}
	if !rules[RuleMaxDurationDelta] {
		t.Errorf("时长未知时 R-2 必须按不通过处理；violations = %+v", sugg.Violations)
	}
	if !rules[RuleNoAutoAdopt] {
		t.Errorf("时长未知时 R-10 必须不通过；violations = %+v", sugg.Violations)
	}
	if !sugg.NeedsUserConfirmation {
		t.Errorf("needsUserConfirm = false，期望 true（时长未知不自动采纳）")
	}
	if sugg.SavingCents != 50000 {
		t.Errorf("saving = %d 分，期望 50000（价格差与时长无关，照算）", sugg.SavingCents)
	}
}

// TestStep1_JudgeUnknownBaselineHasNoDurationDelta：基准时长未知 ⇒ 时长相关的一切未知，
// 价格差仍照算（PRD §5.5 / §7.6）。
func TestStep1_JudgeUnknownBaselineHasNoDurationDelta(t *testing.T) {
	cfg := DefaultConfig()
	baseline := step1BaselineA()
	baseline.DurationKnown = false

	sugg, _ := Judge(cfg, baseline, step1CandidateA())

	if sugg.DurationDeltaMin != nil {
		t.Errorf("durationDeltaMin = %v，期望 nil（基准时长未知 ⇒ 一切未知）", *sugg.DurationDeltaMin)
	}
	for _, c := range sugg.Costs {
		if c.Kind == "duration_added" {
			t.Errorf("基准时长未知时不得产出 duration_added 代价；costs = %+v", sugg.Costs)
		}
	}
	if sugg.SavingCents != 50000 {
		t.Errorf("saving = %d 分，期望 50000（价格差照算）", sugg.SavingCents)
	}
}

// TestStep1_PriceOptionBackfillsDuration：PriceOption 必须回填各段时长与总时长、
// 并推导 DurationKnown（评审应改 5 / PRD §4.5）。
func TestStep1_PriceOptionBackfillsDuration(t *testing.T) {
	po := PriceOption(step1IndexOwnerA(), step1CandidateA())

	if len(po.LegsWithoutPrice) != 0 {
		t.Fatalf("legsWithoutPrice = %v，期望空", po.LegsWithoutPrice)
	}
	if po.DurationMin != 780 {
		t.Errorf("durationMin = %d，期望 780（400 + 380）", po.DurationMin)
	}
	if !po.DurationKnown {
		t.Errorf("durationKnown = false，期望 true（两段都命中了带真实时长的条目）")
	}
	if po.Legs[0].DurationMin == nil || *po.Legs[0].DurationMin != 400 {
		t.Errorf("legs[0].durationMin = %v，期望 400", po.Legs[0].DurationMin)
	}
	if po.Legs[1].DurationMin == nil || *po.Legs[1].DurationMin != 380 {
		t.Errorf("legs[1].durationMin = %v，期望 380", po.Legs[1].DurationMin)
	}
	if po.Legs[0].LayoverMin != 180 {
		t.Errorf("layoverMin = %d，期望 180（400 + 380 − 600）", po.Legs[0].LayoverMin)
	}
}

// TestStep1_PriceOptionUnknownDuration：索引条目没有真实时长 ⇒ durationKnown=false，
// 不用 0 顶替（PRD §7.6）。
//
// 索引条目里的 0 不许原样流进 Leg.DurationMin（那会把「未知」变成「0 分钟」）。
func TestStep1_PriceOptionUnknownDuration(t *testing.T) {
	idx := NewPriceIndex([]IndexEntry{
		{Channel: channelid.FliggyIntlDetail, Kind: price.KindFlightDetail, Date: "2026-12-20", TotalCents: 180000, LegIndex: 0, DurationMin: 0, Dep: "北京", Arr: "上海"},
	})

	po := PriceOption(idx, step1BaselineA())

	if po.DurationKnown {
		t.Errorf("durationKnown = true，期望 false（索引条目没有真实时长）")
	}
	if po.DurationMin != 0 {
		t.Errorf("durationMin = %d，期望 0（内部 0 = 无时长信息）", po.DurationMin)
	}
	if po.Legs[0].DurationMin != nil {
		t.Errorf("legs[0].durationMin = %v，期望 nil（索引里的 0 不许流进出参层）", *po.Legs[0].DurationMin)
	}
}

// TestStep1_JudgeUnknownDurationNeverZero：时长未知时出参层不得出现「0 分钟」。
func TestStep1_JudgeUnknownDurationNeverZero(t *testing.T) {
	cfg := DefaultConfig()
	baseline := step1BaselineA()
	candidate := step1CandidateA()
	candidate.DurationKnown = false
	candidate.DurationMin = 0

	sugg, _ := Judge(cfg, baseline, candidate)

	if sugg.DurationMin != nil {
		t.Errorf("durationMin = %v，期望 nil（未知不得输出 0 分钟）", *sugg.DurationMin)
	}
	if sugg.DurationDeltaMin != nil {
		t.Errorf("durationDeltaMin = %v，期望 nil", *sugg.DurationDeltaMin)
	}
	for _, c := range sugg.Costs {
		if c.Kind == "duration_added" {
			t.Errorf("未知时不得产出 duration_added 代价；costs = %+v", sugg.Costs)
		}
	}
}

// TestStep1_GenerateCandidatesDerivesDurationKnown：候选的 durationKnown 由取价结果
// 推导，不沿用调用方传进来的 flag（评审阻断 1）。
//
// 调用方传进来的基准 flag 是 false，但索引里有真实时刻 ⇒ 候选自己仍判为「时长已知」。
// R-10 仍会触发，但触发原因是**基准**拿不到时刻，不是候选——这正是两条口径的分界。
func TestStep1_GenerateCandidatesDerivesDurationKnown(t *testing.T) {
	baseline := step1BaselineA()
	baseline.DurationKnown = false

	sugs := GenerateCandidates(DefaultConfig(), baseline, step1IndexOwnerA())

	if len(sugs) != 1 {
		t.Fatalf("候选数 = %d，期望 1（只有广州这一条中转航线在索引里有价）", len(sugs))
	}
	if !sugs[0].DurationKnown {
		t.Errorf("durationKnown = false，期望 true（各段都命中了带真实时长的索引条目）")
	}
	for _, v := range sugs[0].Violations {
		if v.Rule != RuleNoAutoAdopt {
			continue
		}
		if !strings.Contains(v.Detail, "基准") {
			t.Errorf("R-10 的说明 %q 必须指出是**基准**拿不到时刻（候选本身拿得到）", v.Detail)
		}
	}
}

// TestStep1_GenerateCandidatesUnknownDurationKeepsPrice：候选拿不到真实时刻时，
// 仍产出价格结论，但不产出时长差断言（评审阻断 3）。
func TestStep1_GenerateCandidatesUnknownDurationKeepsPrice(t *testing.T) {
	idx := NewPriceIndex([]IndexEntry{
		{Channel: channelid.FliggyIntlDetail, Kind: price.KindFlightDetail, Date: "2026-12-20", TotalCents: 180000, LegIndex: 0, DurationMin: 0, Dep: "北京", Arr: "上海"},
		{Channel: channelid.FliggyIntlDetail, Kind: price.KindFlightDetail, Date: "2026-12-20", TotalCents: 60000, LegIndex: 1, DurationMin: 0, Dep: "北京", Arr: "广州"},
		{Channel: channelid.FliggyIntlDetail, Kind: price.KindFlightDetail, Date: "2026-12-20", TotalCents: 70000, LegIndex: 2, DurationMin: 0, Dep: "广州", Arr: "上海"},
	})

	sugs := GenerateCandidates(DefaultConfig(), step1BaselineA(), idx)

	if len(sugs) != 1 {
		t.Fatalf("候选数 = %d，期望 1", len(sugs))
	}
	if sugs[0].DurationDeltaMin != nil {
		t.Errorf("durationDeltaMin = %v，期望 nil", *sugs[0].DurationDeltaMin)
	}
	if sugs[0].DurationMin != nil {
		t.Errorf("durationMin = %v，期望 nil", *sugs[0].DurationMin)
	}
	for _, c := range sugs[0].Costs {
		if c.Kind == "duration_added" {
			t.Errorf("不得产出 duration_added 代价；costs = %+v", sugs[0].Costs)
		}
	}
	if sugs[0].SavingCents != 50000 {
		t.Errorf("saving = %d 分，期望 50000（价格差照算）", sugs[0].SavingCents)
	}
}

// TestStep1_GenerateCandidatesAddTransferMeetsConstraints：owner 示例①
// （PRD §5.6）：加中转站省 500 元、时长多 180 分钟 ⇒ meetsConstraints=true。
//
// 这条同时覆盖评审阻断 2（add_transfer 不许把 durationKnown 硬编码 false）
// 与应改 4（索引按航线寻址，拆出来的两段才命中得了价格索引）。
func TestStep1_GenerateCandidatesAddTransferMeetsConstraints(t *testing.T) {
	sugs := GenerateCandidates(DefaultConfig(), step1BaselineA(), step1IndexOwnerA())

	if len(sugs) != 1 {
		t.Fatalf("候选数 = %d，期望 1", len(sugs))
	}
	s := sugs[0]
	if !s.MeetsConstraints {
		t.Errorf("meetsConstraints = false，期望 true；violations = %+v", s.Violations)
	}
	if s.SavingCents != 50000 {
		t.Errorf("savingCents = %d，期望 50000（省 500 元）", s.SavingCents)
	}
	if s.DurationDeltaMin == nil || *s.DurationDeltaMin != 180 {
		t.Errorf("durationDeltaMin = %v，期望 180", s.DurationDeltaMin)
	}
	if s.DurationMin == nil || *s.DurationMin != 780 {
		t.Errorf("durationMin = %v，期望 780", s.DurationMin)
	}
	if s.Legs[0].LayoverMin != 180 {
		t.Errorf("layoverMin = %d，期望 180", s.Legs[0].LayoverMin)
	}
	found := false
	for _, c := range s.Costs {
		if c.Kind == "duration_added" && strings.Contains(c.Detail, "180") {
			found = true
		}
	}
	if !found {
		t.Errorf("costs 里应有「多 180 分钟」的时长代价；costs = %+v", s.Costs)
	}
}

// TestStep1_GenerateCandidatesPropagatesDelta：GenerateCandidates 必须把 Judge 的
// Delta 透出（评审应改 8 / PRD §4.5 / AC-8.3）。
func TestStep1_GenerateCandidatesPropagatesDelta(t *testing.T) {
	sugs := GenerateCandidates(DefaultConfig(), step1BaselineA(), step1IndexOwnerA())

	if len(sugs) != 1 {
		t.Fatalf("候选数 = %d，期望 1", len(sugs))
	}
	d := sugs[0].Delta
	if d.TotalDays != 1 {
		t.Errorf("delta.totalDays = %d，期望 1", d.TotalDays)
	}
	if d.OrderChanged {
		t.Errorf("delta.orderChanged = true，期望 false（加中转站不改城市顺序）")
	}
	if d.DurationMin == nil || *d.DurationMin != 180 {
		t.Errorf("delta.durationMin = %v，期望 180", d.DurationMin)
	}
	if len(d.NightsPerCity) != 1 {
		t.Errorf("delta.nightsPerCity = %v，期望含中转城 1 项", d.NightsPerCity)
	}
}

// TestStep1_GenerateCandidatesDeterministic：同一输入两次调用输出必须逐字节相同
// （不变式 I-3）。
func TestStep1_GenerateCandidatesDeterministic(t *testing.T) {
	cfg := DefaultConfig()
	baseline := step1BaselineA()
	idx := step1IndexOwnerA()

	first, err := json.Marshal(GenerateCandidates(cfg, baseline, idx))
	if err != nil {
		t.Fatalf("序列化失败：%v", err)
	}
	second, err := json.Marshal(GenerateCandidates(cfg, baseline, idx))
	if err != nil {
		t.Fatalf("序列化失败：%v", err)
	}
	if string(first) != string(second) {
		t.Errorf("两次调用输出不一致：\n%s\n%s", first, second)
	}
}

// TestStep1_ConfigUnsetVersusExplicitZero：阈值的「未设置」与「显式设成 0」要分得开
// （评审可选 12 / PRD §4.6 constraints）。
//
// 负值 = 未设置（用默认阈值 100 元），0 = 显式设成 0（接受任何降价）。
func TestStep1_ConfigUnsetVersusExplicitZero(t *testing.T) {
	candidate := step1CandidateA()
	candidate.TotalCents = step1BaselineA().TotalCents // 省 0 元

	unset := DefaultConfig()
	unset.MinSavingCents = -1
	sugg, _ := Judge(unset, step1BaselineA(), candidate)
	if sugg.MeetsConstraints {
		t.Errorf("省 0 元、阈值用默认 100 元时不该满足全部约束；violations = %+v", sugg.Violations)
	}

	explicit := DefaultConfig()
	explicit.MinSavingCents = 0
	sugg, _ = Judge(explicit, step1BaselineA(), candidate)
	for _, v := range sugg.Violations {
		if v.Rule == RuleMinSaving {
			t.Errorf("阈值显式设成 0 时不该有 R-1；violations = %+v", sugg.Violations)
		}
	}
}

// TestStep1_JudgeR5ReorderRequiresEqualNights：顺序调整时每城停留夜数必须逐一不变
// （评审可选 13 / PRD §5.3）。
func TestStep1_JudgeR5ReorderRequiresEqualNights(t *testing.T) {
	cfg := DefaultConfig()
	baseline := Option{
		Label:         "原方案",
		Legs:          []Leg{{Dep: "上海", Arr: "甲", Date: "2026-12-20"}, {Dep: "甲", Arr: "乙", Date: "2026-12-22"}, {Dep: "乙", Arr: "丙", Date: "2026-12-25"}, {Dep: "丙", Arr: "上海", Date: "2026-12-28"}},
		TotalCents:    100000,
		DurationMin:   1000,
		DurationKnown: true,
		Countries:     []string{"CN"},
	}
	candidate := Option{
		Label:         "调整城市顺序",
		Legs:          []Leg{{Dep: "上海", Arr: "乙", Date: "2026-12-20"}, {Dep: "乙", Arr: "甲", Date: "2026-12-22"}, {Dep: "甲", Arr: "丙", Date: "2026-12-25"}, {Dep: "丙", Arr: "上海", Date: "2026-12-28"}},
		TotalCents:    90000,
		DurationMin:   1000,
		DurationKnown: true,
		Countries:     []string{"CN"},
		Origin:        originReorder,
	}

	sugg, _ := Judge(cfg, baseline, candidate)

	found := false
	for _, v := range sugg.Violations {
		if v.Rule == RuleMinStay {
			found = true
		}
	}
	if !found {
		t.Errorf("顺序调整导致每城夜数变化时必须有 R-5；violations = %+v", sugg.Violations)
	}
}

// TestStep1_JudgeR5SkipsTransitCity：候选新增的过境城市（0 夜）不触发 R-5
// （PRD §5.2 括注：过境不过夜不计入每城停留）。
func TestStep1_JudgeR5SkipsTransitCity(t *testing.T) {
	cfg := DefaultConfig()
	baseline := step1BaselineA()
	candidate := step1CandidateA()

	sugg, _ := Judge(cfg, baseline, candidate)

	for _, v := range sugg.Violations {
		if v.Rule == RuleMinStay {
			t.Errorf("过境城市（0 夜）不该触发 R-5；violations = %+v", sugg.Violations)
		}
	}
}

// TestStep1_JudgeOrderChangedIgnoresTransitCity：过境中转不算「城市访问顺序改变」。
//
// PRD §5.6 示例①（加中转站）的判定表里没有「游玩顺序改变」这条代价，
// 示例②（调整顺序）才要求输出「游玩顺序改变，需调整酒店与门票预订」。
func TestStep1_JudgeOrderChangedIgnoresTransitCity(t *testing.T) {
	cfg := DefaultConfig()

	_, delta := Judge(cfg, step1BaselineA(), step1CandidateA())
	if delta.OrderChanged {
		t.Errorf("加中转站不该算「城市访问顺序改变」；delta = %+v", delta)
	}

	reorder := Option{
		Label:         "调整城市顺序",
		Legs:          []Leg{{Dep: "上海", Arr: "釜山", Date: "2026-12-20"}, {Dep: "釜山", Arr: "首尔", Date: "2026-12-23"}, {Dep: "首尔", Arr: "上海", Date: "2026-12-26"}},
		TotalCents:    410000,
		DurationMin:   1440,
		DurationKnown: true,
		Countries:     []string{"CN", "KR"},
		Origin:        originReorder,
	}
	_, delta = Judge(cfg, step1BaselineB(), reorder)
	if !delta.OrderChanged {
		t.Errorf("调整城市顺序必须算「城市访问顺序改变」；delta = %+v", delta)
	}
}

// TestStep1_MeasureLegsSingleLeg：单段的行程没有中间城市停留夜数，总天数 1 天。
func TestStep1_MeasureLegsSingleLeg(t *testing.T) {
	m := MeasureLegs([]Leg{{Dep: "北京", Arr: "上海", Date: "2026-12-20"}})

	if len(m.NightsPerCity) != 0 {
		t.Errorf("nightsPerCity = %v，期望为空（单段行程没有中间城市）", m.NightsPerCity)
	}
	if m.TotalDays != 1 {
		t.Errorf("totalDays = %d，期望 1", m.TotalDays)
	}
}

// TestStep1_WindowDatesInvalidInput：窗口天数为 0 / 超上限 / 日期格式非法都返回错误。
func TestStep1_WindowDatesInvalidInput(t *testing.T) {
	if _, err := WindowDates("2026-12-20", 0); err == nil {
		t.Errorf("days=0 时期望报错")
	}
	if _, err := WindowDates("2026-12-20", 32); err == nil {
		t.Errorf("days=32 时期望报错（上限 31）")
	}
	if _, err := WindowDates("2026/12/20", 7); err == nil {
		t.Errorf("日期格式非法时期望报错")
	}
	dates, err := WindowDates("2026-12-30", 3)
	if err != nil {
		t.Fatalf("构造窗口失败：%v", err)
	}
	want := []string{"2026-12-30", "2026-12-31", "2027-01-01"}
	for i, d := range dates {
		if d != want[i] {
			t.Errorf("窗口第 %d 天 = %q，期望 %q（跨月跨年要正确进位）", i+1, d, want[i])
		}
	}
}

// TestStep1_PickCheapestDatesTieKeepsWindowOrder：同价时按窗口内先后取最便宜与次便宜。
func TestStep1_PickCheapestDatesTieKeepsWindowOrder(t *testing.T) {
	days := []DayQuote{
		{Date: "2026-12-20", HasPrice: true, TotalCents: 25000},
		{Date: "2026-12-21", HasPrice: true, TotalCents: 25000},
		{Date: "2026-12-22", HasPrice: true, TotalCents: 30000},
	}

	result := PickCheapestDates(days)

	if result.CheapestDate == nil || *result.CheapestDate != "2026-12-20" {
		t.Errorf("cheapestDate = %v，期望 2026-12-20（同价取窗口内靠前的）", result.CheapestDate)
	}
	if result.SecondCheapestDate == nil || *result.SecondCheapestDate != "2026-12-21" {
		t.Errorf("secondCheapestDate = %v，期望 2026-12-21", result.SecondCheapestDate)
	}
	if result.CoveredCount != 3 || result.TotalCount != 3 {
		t.Errorf("coveredCount = %d、totalCount = %d，期望 3、3", result.CoveredCount, result.TotalCount)
	}
}

// TestStep1_JudgeKnownZeroDeltaStaysZero：已知的 0 必须是 0，不得塌成 nil。
//
// 对应 PRD §4.5 的示例「顺序调整」："delta": {"durationMin": 0} =「调顺序不增加
// 总时长」——0 是**已知**的时长差，必须原样保持 0（PRD §7.6：判「未知」只认
// durationKnown，不认「值是不是 0」；已知 0 是合法值，不得改成 null）。
//
// 基准与候选总时长相同（都是 1440）⇒ 时长差 = 0。
func TestStep1_JudgeKnownZeroDeltaStaysZero(t *testing.T) {
	cfg := DefaultConfig()
	baseline := step1BaselineB()
	candidate := step1CandidateB(410000)

	sugg, delta := Judge(cfg, baseline, candidate)

	if delta.DurationMin == nil {
		t.Fatalf("delta.durationMin = nil，期望 0（已知的 0 必须保持 0，不得塌成 nil）")
	}
	if *delta.DurationMin != 0 {
		t.Errorf("delta.durationMin = %d，期望 0", *delta.DurationMin)
	}
	if sugg.DurationDeltaMin == nil {
		t.Fatalf("durationDeltaMin = nil，期望 0（已知的 0 必须保持 0）")
	}
	if *sugg.DurationDeltaMin != 0 {
		t.Errorf("durationDeltaMin = %d，期望 0", *sugg.DurationDeltaMin)
	}
	// R-2 判「多花了多久」：0 ≤ 上限 ⇒ 通过（不是未知）。
	for _, v := range sugg.Violations {
		if v.Rule == RuleMaxDurationDelta {
			t.Errorf("已知的 0 时长差不该有 R-2；violations = %+v", sugg.Violations)
		}
	}
	// 已知的 0 没有「多花了多少分钟」可说，且不许出现「差 0 分钟 / 与基准持平」。
	for _, c := range sugg.Costs {
		if strings.Contains(c.Detail, "0 分钟") || strings.Contains(c.Detail, "持平") {
			t.Errorf("costs 里不许出现「差 0 分钟 / 与基准持平」；costs = %+v", sugg.Costs)
		}
	}
}

// TestStep1_JudgeUnknownDurationNeverClaimsZero：时长未知时，全文都不许出现
// 「差 0 分钟 / 与基准持平」这类把未知说成已知的表述（PRD §7.6 / §4.5 / AC-9.7）。
//
// 时长未知 ⇒ 时长差是 nil（不是 0），也不产出任何时长代价。
func TestStep1_JudgeUnknownDurationNeverClaimsZero(t *testing.T) {
	cfg := DefaultConfig()
	baseline := step1BaselineB()
	baseline.DurationKnown = false
	candidate := step1CandidateB(410000)
	candidate.DurationKnown = false

	sugg, delta := Judge(cfg, baseline, candidate)

	if delta.DurationMin != nil {
		t.Errorf("delta.durationMin = %v，期望 nil（未知不得用 0 顶替）", *delta.DurationMin)
	}
	if sugg.DurationDeltaMin != nil {
		t.Errorf("durationDeltaMin = %v，期望 nil", *sugg.DurationDeltaMin)
	}
	for _, c := range sugg.Costs {
		if strings.Contains(c.Detail, "0 分钟") || strings.Contains(c.Detail, "持平") {
			t.Errorf("costs 里不许出现「差 0 分钟 / 与基准持平」；costs = %+v", sugg.Costs)
		}
		if c.Kind == "duration_added" {
			t.Errorf("时长未知时不得产出 duration_added 代价；costs = %+v", sugg.Costs)
		}
	}
	for _, v := range sugg.Violations {
		if strings.Contains(v.Detail, "0 分钟") || strings.Contains(v.Detail, "持平") {
			t.Errorf("violations 里不许出现「差 0 分钟 / 与基准持平」；violations = %+v", sugg.Violations)
		}
	}
}

// TestStep1_LegDurationPointerIsVerbatim：逐段时长由域层给指针，出参层照抄指针。
//
// 已知段 ⇒ 指向真实值的指针；未知段 ⇒ nil（第三批出参层直接照抄，不许用
// durationKnown==false 反推一个 0：PRD §7.6 / AC-9.7）。
func TestStep1_LegDurationPointerIsVerbatim(t *testing.T) {
	po := PriceOption(step1IndexOwnerA(), step1CandidateA())
	if len(po.Legs) != 2 {
		t.Fatalf("legs = %d，期望 2", len(po.Legs))
	}
	if po.Legs[0].DurationMin == nil || *po.Legs[0].DurationMin != 400 {
		t.Errorf("legs[0].durationMin = %v，期望指针 400（出参层照抄它）", po.Legs[0].DurationMin)
	}
	if po.Legs[1].DurationMin == nil || *po.Legs[1].DurationMin != 380 {
		t.Errorf("legs[1].durationMin = %v，期望指针 380", po.Legs[1].DurationMin)
	}

	// 索引条目没有真实时长 ⇒ 逐段给 nil（不是指针 0）。
	unknown := PriceOption(NewPriceIndex([]IndexEntry{
		{Channel: channelid.FliggyIntlDetail, Kind: price.KindFlightDetail, Date: "2026-12-20", TotalCents: 180000, LegIndex: 0, DurationMin: 0, Dep: "北京", Arr: "上海"},
	}), step1BaselineA())
	if unknown.Legs[0].DurationMin != nil {
		t.Errorf("legs[0].durationMin = %v，期望 nil（未知不许反推 0）", *unknown.Legs[0].DurationMin)
	}
}
