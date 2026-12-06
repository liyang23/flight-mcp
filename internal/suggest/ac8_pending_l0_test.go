// 本文件是 AC-8 行程建议判定的 L0 纯函数用例（第一批）。
//
// # tag 已解除
//
// 研发的 Step 2 第一批已实现建议引擎（判定 `Judge`、候选生成 `GenerateCandidates`、
// 行程度量 `MeasureLegs`、取价 `PriceOption` 等），本文件的用例已解除
// `//go:build l0_pending`，随 `go test ./internal/suggest/...` 直接跑。本文件
// **不实现任何生产逻辑**，只提供断言；期望签名见下（与实现一致）。
//
// # 覆盖用例
//
//	TC-AC8-01、TC-AC8-02、TC-AC8-03、TC-AC8-04、TC-AC8-05、TC-AC8-06、TC-AC8-07、
//	TC-AC8-08、TC-AC8-09、TC-AC8-10、TC-AC8-11、TC-AC8-12、TC-AC8-13、TC-AC8-14、
//	TC-AC8-15、TC-AC8-16、TC-AC8-18、TC-AC8-19、TC-AC8-20、TC-AC8-21、TC-AC8-23
//
// TC-AC8-17 的 L4 部分（skill 输出文案）与 TC-AC8-22 的 skill 层、TC-AC8-23 的
// changeSummary 文案属于 L4 层，不在本批次（本批次是 L0 纯函数，不含模型调用）。
//
// # 期望签名（internal/suggest 包；由研发实现，测试侧不写生产逻辑）
//
//	type Option struct {
//		Label         string
//		Legs          []Leg
//		TotalCents    int64
//		DurationMin   int
//		DurationKnown bool
//		Countries     []string
//		NeedsVisa     bool
//		Origin        string
//		ChangeSummary string
//	}
//
//	type Leg struct {
//		...
//		DurationMin *int // nil = 拿不到真实时长（PRD §4.5 / §7.6）
//	}
//
//	type Delta struct {
//		TotalDays     int
//		OrderChanged  bool
//		NightsPerCity map[string]int
//	}
//
//	type Cost struct {
//		Kind   string
//		Detail string
//	}
//
//	type LegMetrics struct {
//		NightsPerCity map[string]int
//		TotalDays     int
//	}
//
//	type OptionPrice struct {
//		PriceMode  string
//		TotalCents int64
//		Comparable bool
//	}
//
//	type PricedOption struct {
//		Option
//		Price            OptionPrice
//		LegsWithoutPrice []int
//	}
//
//	const PriceModeSumOfLegLowest = "sum_of_leg_lowest"
//
//	func MeasureLegs(legs []Leg) LegMetrics
//	func Judge(cfg Config, baseline, candidate Option) (Suggestion, Delta)
//	func PriceOption(idx PriceIndex, opt Option) PricedOption
//	func GenerateCandidates(cfg Config, baseline Option, idx PriceIndex) []Suggestion
//	func NewPriceIndex(entries []IndexEntry) PriceIndex
//	func (p PriceIndex) Entries() []IndexEntry
//
// 另外 Suggestion 需增补一个代价字段：Costs []Cost（PRD §5.5「代价说明」段的领域层表示）。
//
// # 2026-12-05 领域层指针化（研发 Step 2 第一批）
//
// 为根治「时长未知被当成 0 分钟」，研发把三个字段从 int 改成 *int（nil = 未知）：
//
//	Leg.DurationMin              *int
//	Suggestion.DurationMin       *int
//	Suggestion.DurationDeltaMin  *int
//
// 对外 JSON 契约**一个字没变**（对外出 null 由 DTO 层承担，见 internal/mcpserver/types.go）。
// 本文件随之把 Leg 的时长字面量改成指针（本地辅助 l0IntPtr，不要求研发导出任何东西），
// 断言的判定值（180 / 200 / 500 等）**一个数字都没动**。
//
// # 命名与包约定（与研发同目录并存，函数名互不冲突）
//
//   - 本文件用外部测试包 package suggest_test；研发的内包测试 package suggest 同目录并存，
//     两边的 Test 函数名与包级标识符互不冲突，研发不用改任何东西。
//   - L0 一律用 TestL0_ 前缀，文件名 *_l0_test.go；研发侧用 TestStep1_ / *_step1_test.go。
//   - 下面「期望签名」里的符号一律要求研发**导出**（外部测试包只能引用导出符号）。
package suggest_test

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"flight-mcp/internal/channelid"
	"flight-mcp/internal/suggest"
)

// 候选来源（PRD §4.6 / 用例集 TC-AC8-16）。
const (
	l0OriginAddTransfer = "add_transfer"
	l0OriginReorder     = "reorder"
	l0OriginDateShift   = "date_shift"
)

// l0IntPtr 把分钟数变成指针（Leg.DurationMin 等字段已从 int 改成 *int）。
//
// nil = 拿不到真实时长（PRD §4.5 / §7.6：不得用 0 顶替未知），
// 所以「有真实时长」必须显式给指针。本辅助是**测试侧本地**的，
// 不要求研发导出任何辅助函数（研发口径：*int 改造不导出任何辅助函数）。
func l0IntPtr(v int) *int { return &v }

// l0BaselineA 是 owner 示例①的基准方案：1800 元 / 600 分。
func l0BaselineA() suggest.Option {
	return suggest.Option{
		Label:         "原方案",
		Legs:          []suggest.Leg{{Dep: "北京", Arr: "上海", Date: "2026-12-20", DurationMin: l0IntPtr(600)}},
		TotalCents:    180000,
		DurationMin:   600,
		DurationKnown: true,
		Countries:     []string{"CN"},
	}
}

// l0CandidateA 是 owner 示例①的候选：1300 元 / 780 分、中转 180 分。
func l0CandidateA(layoverMin int) suggest.Option {
	return suggest.Option{
		Label: "加中转站",
		Legs: []suggest.Leg{
			{Dep: "北京", Arr: "青岛", Date: "2026-12-20", DurationMin: l0IntPtr(400), LayoverMin: layoverMin, TransferCities: []string{"青岛"}},
			{Dep: "青岛", Arr: "上海", Date: "2026-12-20", DurationMin: l0IntPtr(380)},
		},
		TotalCents:    130000,
		DurationMin:   780,
		DurationKnown: true,
		Countries:     []string{"CN"},
	}
}

// l0BaselineB 是 owner 示例②的基准方案：上海-首尔-釜山-上海，4200 元。
func l0BaselineB() suggest.Option {
	return suggest.Option{
		Label: "原方案",
		Legs: []suggest.Leg{
			{Dep: "上海", Arr: "首尔", Date: "2026-12-20", DurationMin: l0IntPtr(600)},
			{Dep: "首尔", Arr: "釜山", Date: "2026-12-23", DurationMin: l0IntPtr(480)},
			{Dep: "釜山", Arr: "上海", Date: "2026-12-26", DurationMin: l0IntPtr(360)},
		},
		TotalCents:    420000,
		DurationMin:   1440,
		DurationKnown: true,
		Countries:     []string{"CN", "KR"},
	}
}

// l0CandidateB 是 owner 示例②的候选：上海-釜山-首尔-上海，4100 元（省 100 元）。
func l0CandidateB(totalCents int64) suggest.Option {
	return suggest.Option{
		Label: "方案B",
		Legs: []suggest.Leg{
			{Dep: "上海", Arr: "釜山", Date: "2026-12-20", DurationMin: l0IntPtr(600)},
			{Dep: "釜山", Arr: "首尔", Date: "2026-12-23", DurationMin: l0IntPtr(480)},
			{Dep: "首尔", Arr: "上海", Date: "2026-12-26", DurationMin: l0IntPtr(360)},
		},
		TotalCents:    totalCents,
		DurationMin:   1440,
		DurationKnown: true,
		Countries:     []string{"CN", "KR"},
	}
}

// l0HasRule 判断 violations 里是否含某条规则。
func l0HasRule(violations []suggest.Violation, rule string) bool {
	for _, v := range violations {
		if v.Rule == rule {
			return true
		}
	}
	return false
}

// l0ViolationDetail 返回某条规则的说明文本（找不到时返回空串）。
func l0ViolationDetail(violations []suggest.Violation, rule string) string {
	for _, v := range violations {
		if v.Rule == rule {
			return v.Detail
		}
	}
	return ""
}

// TestTCAC8_01_MaxExtraDurationBoundary 守 TC-AC8-01。
//
// owner 示例①：基准 1800 元 / 600 分，候选 1300 元 / 780 分、中转 180 分。
// 断言：meetsConstraints == true；saving == 500；extraDurationMin == 180；violations 为空。
//
// 这是 🔒 边界第 1 条的「通过侧」：R-2 是「≤ 180」不是「< 180」，
// 写成 <180 会让 owner 示例①被误杀（与 TC-AC8-02 成对）。
func TestL0_TCAC8_01_MaxExtraDurationBoundary(t *testing.T) {
	cfg := suggest.DefaultConfig()
	sugg, _ := suggest.Judge(cfg, l0BaselineA(), l0CandidateA(180))

	if !sugg.MeetsConstraints {
		t.Errorf("meetsConstraints = false，期望 true；violations = %+v", sugg.Violations)
	}
	if len(sugg.Violations) != 0 {
		t.Errorf("violations = %+v，期望为空", sugg.Violations)
	}
	if sugg.SavingCents != 50000 {
		t.Errorf("saving = %d 分，期望 50000（省 500 元）", sugg.SavingCents)
	}
	// DurationDeltaMin 现在是 *int（nil = 未知）：这里断言「已知且等于 180」，
	// 判定值 180 一个字没动，只是把「取值」改成「解引用取值」。
	if sugg.DurationDeltaMin == nil {
		t.Fatalf("extraDurationMin = nil，期望 180（基准 600 → 候选 780，时长已知时不得为 nil）")
	}
	if *sugg.DurationDeltaMin != 180 {
		t.Errorf("extraDurationMin = %d，期望 180（基准 600 → 候选 780）", *sugg.DurationDeltaMin)
	}
}

// TestTCAC8_02_MaxExtraDurationBoundaryExceeded 守 TC-AC8-02。
//
// 同 TC-AC8-01，但候选总时长 800 分（+200 分）。
// 断言：meetsConstraints == false；violations 含 R-2，且说明里带实际值 200 与阈值 180。
//
// 这是 🔒 边界第 1 条的「不通过侧」：与 TC-AC8-01 成对，必须一起存在。
func TestL0_TCAC8_02_MaxExtraDurationBoundaryExceeded(t *testing.T) {
	cfg := suggest.DefaultConfig()
	candidate := l0CandidateA(180)
	candidate.DurationMin = 800

	sugg, _ := suggest.Judge(cfg, l0BaselineA(), candidate)

	if sugg.MeetsConstraints {
		t.Errorf("meetsConstraints = true，期望 false（+200 分超过 maxExtraDurationMin=180）")
	}
	if !l0HasRule(sugg.Violations, suggest.RuleMaxDurationDelta) {
		t.Fatalf("violations = %+v，期望含 R-2", sugg.Violations)
	}
	detail := l0ViolationDetail(sugg.Violations, suggest.RuleMaxDurationDelta)
	if !strings.Contains(detail, "200") {
		t.Errorf("R-2 的说明 %q 必须带实际值 200", detail)
	}
	if !strings.Contains(detail, "180") {
		t.Errorf("R-2 的说明 %q 必须带阈值 180", detail)
	}
	if sugg.DurationDeltaMin == nil {
		t.Fatalf("extraDurationMin = nil，期望 200（时长已知时不得为 nil）")
	}
	if *sugg.DurationDeltaMin != 200 {
		t.Errorf("extraDurationMin = %d，期望 200", *sugg.DurationDeltaMin)
	}
}

// TestTCAC8_03_MinSavingBoundary 守 TC-AC8-03。
//
// owner 示例②：上海-首尔-釜山-上海 4200 元；候选 上海-釜山-首尔-上海 4100 元。
// 断言：meetsConstraints == true；saving == 100；delta.orderChanged == true；
// delta.nightsPerCity 逐项无变化；totalDays 相等。
//
// 这是 🔒 边界第 2 条的「通过侧」：R-1 是「≥ 100」不是「> 100」
// （与 TC-AC8-04 成对）。
func TestL0_TCAC8_03_MinSavingBoundary(t *testing.T) {
	cfg := suggest.DefaultConfig()
	baseline := l0BaselineB()
	candidate := l0CandidateB(410000)

	sugg, delta := suggest.Judge(cfg, baseline, candidate)

	if !sugg.MeetsConstraints {
		t.Errorf("meetsConstraints = false，期望 true；violations = %+v", sugg.Violations)
	}
	if sugg.SavingCents != 10000 {
		t.Errorf("saving = %d 分，期望 10000（省 100 元，恰好等于 minSavingYuan=100）", sugg.SavingCents)
	}
	if !delta.OrderChanged {
		t.Errorf("delta.orderChanged = false，期望 true（城市访问顺序变了）")
	}
	// 逐城停留夜数必须与基准一致（首尔 3 / 釜山 3）。
	baseMetrics := suggest.MeasureLegs(baseline.Legs)
	if len(baseMetrics.NightsPerCity) != len(delta.NightsPerCity) {
		t.Fatalf("delta.nightsPerCity = %v，基准的每城夜数 = %v，条数必须一致",
			delta.NightsPerCity, baseMetrics.NightsPerCity)
	}
	for city, nights := range baseMetrics.NightsPerCity {
		got, ok := delta.NightsPerCity[city]
		if !ok {
			t.Errorf("delta.nightsPerCity 缺城市 %q（基准 = %v）", city, baseMetrics.NightsPerCity)
			continue
		}
		if got != nights {
			t.Errorf("城市 %q 的停留夜数 = %d，基准是 %d；顺序调整不得砍掉游玩时间", city, got, nights)
		}
	}
	if delta.TotalDays != baseMetrics.TotalDays {
		t.Errorf("totalDays = %d，基准是 %d；必须相等", delta.TotalDays, baseMetrics.TotalDays)
	}
}

// TestTCAC8_04_MinSavingBoundaryExceeded 守 TC-AC8-04。
//
// 同 TC-AC8-03，但候选总价 4101 元（只省 99 元）。
// 断言：meetsConstraints == false；violations 含 R-1。
//
// 这是 🔒 边界第 2 条的「不通过侧」：与 TC-AC8-03 成对，必须一起存在。
func TestL0_TCAC8_04_MinSavingBoundaryExceeded(t *testing.T) {
	cfg := suggest.DefaultConfig()
	sugg, _ := suggest.Judge(cfg, l0BaselineB(), l0CandidateB(410100))

	if sugg.MeetsConstraints {
		t.Errorf("meetsConstraints = true，期望 false（只省 99 元，低于 minSavingYuan=100）")
	}
	if !l0HasRule(sugg.Violations, suggest.RuleMinSaving) {
		t.Errorf("violations = %+v，期望含 R-1", sugg.Violations)
	}
}

// TestTCAC8_05_StayOrDaysShrunk 守 TC-AC8-05。
//
// 顺序调整导致某城停留由 2 晚变 1 晚。断言：violations 含 R-5 或 R-6。
func TestL0_TCAC8_05_StayOrDaysShrunk(t *testing.T) {
	cfg := suggest.DefaultConfig()
	baseline := suggest.Option{
		Label: "原方案",
		Legs: []suggest.Leg{
			{Dep: "上海", Arr: "首尔", Date: "2026-12-20"},
			{Dep: "首尔", Arr: "釜山", Date: "2026-12-22"},
			{Dep: "釜山", Arr: "上海", Date: "2026-12-24"},
		},
		TotalCents:    420000,
		DurationMin:   1440,
		DurationKnown: true,
		Countries:     []string{"CN", "KR"},
	}
	candidate := suggest.Option{
		Label: "方案B",
		Legs: []suggest.Leg{
			{Dep: "上海", Arr: "釜山", Date: "2026-12-20"},
			{Dep: "釜山", Arr: "首尔", Date: "2026-12-21"},
			{Dep: "首尔", Arr: "上海", Date: "2026-12-23"},
		},
		TotalCents:    410000,
		DurationMin:   1440,
		DurationKnown: true,
		Countries:     []string{"CN", "KR"},
	}

	sugg, _ := suggest.Judge(cfg, baseline, candidate)

	if sugg.MeetsConstraints {
		t.Errorf("meetsConstraints = true，期望 false（游玩时间被砍了）")
	}
	if !l0HasRule(sugg.Violations, suggest.RuleMinStay) && !l0HasRule(sugg.Violations, suggest.RuleNoFewerDays) {
		t.Errorf("violations = %+v，期望含 R-5 或 R-6", sugg.Violations)
	}
}

// TestTCAC8_06_LayoverBoundaries 守 TC-AC8-06。
//
// 中转时长 45 分钟 → violations 含 R-3；360 分钟 → 含 R-4；
// 300 分钟 → 通过（R-4 是「≤ 300」，300 通过、301 不通过）。
func TestL0_TCAC8_06_LayoverBoundaries(t *testing.T) {
	cfg := suggest.DefaultConfig()

	tooShort := l0CandidateA(45)
	sugg, _ := suggest.Judge(cfg, l0BaselineA(), tooShort)
	if sugg.MeetsConstraints {
		t.Errorf("中转 45 分钟时 meetsConstraints = true，期望 false")
	}
	if !l0HasRule(sugg.Violations, suggest.RuleMinLayover) {
		t.Errorf("中转 45 分钟时 violations = %+v，期望含 R-3", sugg.Violations)
	}

	tooLong := l0CandidateA(360)
	sugg, _ = suggest.Judge(cfg, l0BaselineA(), tooLong)
	if sugg.MeetsConstraints {
		t.Errorf("中转 360 分钟时 meetsConstraints = true，期望 false")
	}
	if !l0HasRule(sugg.Violations, suggest.RuleMaxLayover) {
		t.Errorf("中转 360 分钟时 violations = %+v，期望含 R-4", sugg.Violations)
	}

	// R-4 边界：300 分钟通过。
	edge := l0CandidateA(300)
	sugg, _ = suggest.Judge(cfg, l0BaselineA(), edge)
	if !sugg.MeetsConstraints {
		t.Errorf("中转 300 分钟时 meetsConstraints = false，期望 true（R-4 是 ≤300）；violations = %+v", sugg.Violations)
	}
	if l0HasRule(sugg.Violations, suggest.RuleMaxLayover) {
		t.Errorf("中转 300 分钟时 violations 里不该有 R-4；violations = %+v", sugg.Violations)
	}
}

// TestTCAC8_07_CountrySetChanged 守 TC-AC8-07。
//
// 新增中转城市改变国家集合 → violations 含 R-7。
func TestL0_TCAC8_07_CountrySetChanged(t *testing.T) {
	cfg := suggest.DefaultConfig()
	candidate := l0CandidateA(180)
	candidate.Countries = []string{"CN", "JP"}

	sugg, _ := suggest.Judge(cfg, l0BaselineA(), candidate)

	if sugg.MeetsConstraints {
		t.Errorf("meetsConstraints = true，期望 false（国家集合变了）")
	}
	if !l0HasRule(sugg.Violations, suggest.RuleSameCountrySet) {
		t.Errorf("violations = %+v，期望含 R-7", sugg.Violations)
	}
}

// TestTCAC8_08_FirstOrLastCityChanged 守 TC-AC8-08。
//
// 首站被改（起点城市变化）→ violations 含 R-8。
func TestL0_TCAC8_08_FirstOrLastCityChanged(t *testing.T) {
	cfg := suggest.DefaultConfig()
	candidate := l0CandidateA(180)
	candidate.Legs[0].Dep = "广州"

	sugg, _ := suggest.Judge(cfg, l0BaselineA(), candidate)

	if sugg.MeetsConstraints {
		t.Errorf("meetsConstraints = true，期望 false（起点城市变了）")
	}
	if !l0HasRule(sugg.Violations, suggest.RuleKeepFirstLastCity) {
		t.Errorf("violations = %+v，期望含 R-8", sugg.Violations)
	}
}

// TestL0_TCAC8_09_DurationUnknown 守 TC-AC8-09。
//
// 候选 durationKnown == false（拿不到真实时刻；首批国际线就是这种形态）。
// 断言：meetsConstraints == false；violations 含 R-10；needsUserConfirm == true。
func TestL0_TCAC8_09_DurationUnknown(t *testing.T) {
	cfg := suggest.DefaultConfig()
	candidate := l0CandidateA(180)
	candidate.DurationKnown = false

	sugg, _ := suggest.Judge(cfg, l0BaselineA(), candidate)

	if sugg.MeetsConstraints {
		t.Errorf("meetsConstraints = true，期望 false（时长代价不可核验）")
	}
	if !l0HasRule(sugg.Violations, suggest.RuleNoAutoAdopt) {
		t.Errorf("violations = %+v，期望含 R-10", sugg.Violations)
	}
	if !sugg.NeedsUserConfirmation {
		t.Errorf("needsUserConfirm = false，期望 true")
	}
}

// TestTCAC8_10_ThresholdOverrideTakesEffect 守 TC-AC8-10。
//
// constraints.minSavingYuan = 500 → 喂 TC-AC8-03 的候选（省 100 元）→ meetsConstraints == false。
func TestL0_TCAC8_10_ThresholdOverrideTakesEffect(t *testing.T) {
	cfg := suggest.DefaultConfig()
	cfg.MinSavingCents = 500 * 100

	sugg, _ := suggest.Judge(cfg, l0BaselineB(), l0CandidateB(410000))

	if sugg.MeetsConstraints {
		t.Errorf("meetsConstraints = true，期望 false（阈值被抬到 500 元，候选只省 100 元）")
	}
	if !l0HasRule(sugg.Violations, suggest.RuleMinSaving) {
		t.Errorf("violations = %+v，期望含 R-1", sugg.Violations)
	}
}

// TestTCAC8_11_LegWithoutPrice 守 TC-AC8-11 的 L0 部分。
//
// 一段无价 → 该 option 的 totalPrice.priceMode == "sum_of_leg_lowest"；
// 该 option comparable == false；缺价的航段必须被列出来（legsWithoutPrice 非空）。
//
// 「整个调用仍 ok == true」属工具层（L2），不在本批次。
func TestL0_TCAC8_11_LegWithoutPrice(t *testing.T) {
	baseline := l0BaselineB()
	idx := suggest.NewPriceIndex([]suggest.IndexEntry{
		{Channel: channelid.FliggyDomestic, Kind: "flight_detail", Date: "2026-12-20", TotalCents: 150000, LegIndex: 0, DurationMin: 600},
		{Channel: channelid.FliggyDomestic, Kind: "flight_detail", Date: "2026-12-26", TotalCents: 150000, LegIndex: 2, DurationMin: 360},
	})

	priced := suggest.PriceOption(idx, baseline)

	if priced.Price.PriceMode != suggest.PriceModeSumOfLegLowest {
		t.Errorf("totalPrice.priceMode = %q，期望 %q", priced.Price.PriceMode, suggest.PriceModeSumOfLegLowest)
	}
	if priced.Price.Comparable {
		t.Errorf("有航段缺价时 comparable 必须是 false")
	}
	if len(priced.LegsWithoutPrice) == 0 {
		t.Errorf("缺价的航段必须被列出来（legsWithoutPrice 非空）")
	}
}

// TestTCAC8_12_NightsPerCityAndTotalDays 守 TC-AC8-12。
//
// legs 日期：12-20 → 12-23 → 12-26。
// 断言：nightsPerCity == {"首尔":3,"釜山":3}；totalDays == 7。
func TestL0_TCAC8_12_NightsPerCityAndTotalDays(t *testing.T) {
	legs := []suggest.Leg{
		{Dep: "上海", Arr: "首尔", Date: "2026-12-20"},
		{Dep: "首尔", Arr: "釜山", Date: "2026-12-23"},
		{Dep: "釜山", Arr: "上海", Date: "2026-12-26"},
	}

	metrics := suggest.MeasureLegs(legs)

	want := map[string]int{"首尔": 3, "釜山": 3}
	if len(metrics.NightsPerCity) != len(want) {
		t.Fatalf("nightsPerCity = %v，期望 %v", metrics.NightsPerCity, want)
	}
	for city, nights := range want {
		got, ok := metrics.NightsPerCity[city]
		if !ok {
			t.Errorf("nightsPerCity 缺城市 %q（实际 %v）", city, metrics.NightsPerCity)
			continue
		}
		if got != nights {
			t.Errorf("城市 %q 的停留夜数 = %d，期望 %d", city, got, nights)
		}
	}
	if metrics.TotalDays != 7 {
		t.Errorf("totalDays = %d，期望 7（12-20 到 12-26）", metrics.TotalDays)
	}
}

// l0PropertyIndex 造一份跨多天、多腿的价格索引（供三条不变式用）。
func l0PropertyIndex() suggest.PriceIndex {
	entries := []suggest.IndexEntry{}
	dates := []string{
		"2026-12-18", "2026-12-19", "2026-12-20", "2026-12-21", "2026-12-22",
		"2026-12-23", "2026-12-24", "2026-12-25", "2026-12-26", "2026-12-27",
	}
	for legIdx := 0; legIdx < 3; legIdx++ {
		for i, date := range dates {
			entries = append(entries, suggest.IndexEntry{
				Channel:     channelid.FliggyDomestic,
				Kind:        "flight_detail",
				Date:        date,
				TotalCents:  int64(100000 + legIdx*10000 + i*1000),
				LegIndex:    legIdx,
				DurationMin: 600 - legIdx*100,
			})
		}
	}
	return suggest.NewPriceIndex(entries)
}

// TestTCAC8_13_NoFabricatedPrices 守 TC-AC8-13（不变式①）。
//
// 建议里出现的每个价格与日期，都能在输入的价格索引中找到（不得编造）。
func TestL0_TCAC8_13_NoFabricatedPrices(t *testing.T) {
	cfg := suggest.DefaultConfig()
	idx := l0PropertyIndex()
	candidates := suggest.GenerateCandidates(cfg, l0BaselineB(), idx)

	if len(candidates) == 0 {
		t.Fatalf("候选生成结果为空：本用例的前提不成立")
	}
	for i, c := range candidates {
		for j, leg := range c.Legs {
			if !l0IndexHasDate(idx, leg.Date) {
				t.Errorf("第 %d 条建议的第 %d 段日期 %q 在价格索引里找不到（不得编造日期）", i+1, j+1, leg.Date)
			}
		}
		if !l0TotalAchievable(idx, c) {
			t.Errorf("第 %d 条建议的总价 %d 分无法由价格索引里的条目凑出（不得编造价格）", i+1, c.TotalCents)
		}
	}
}

// TestTCAC8_14_EverySuggestionHasCost 守 TC-AC8-14（不变式②）。
//
// 每条建议的代价非空，且含至少一项可量化代价（总价差 / 时长差 / 换乘次数 / 需改签）。
func TestL0_TCAC8_14_EverySuggestionHasCost(t *testing.T) {
	cfg := suggest.DefaultConfig()
	idx := l0PropertyIndex()
	candidates := suggest.GenerateCandidates(cfg, l0BaselineB(), idx)

	if len(candidates) == 0 {
		t.Fatalf("候选生成结果为空：本用例的前提不成立")
	}
	for i, c := range candidates {
		if len(c.Costs) == 0 {
			t.Errorf("第 %d 条建议的代价为空：每条建议都必须说明它的代价", i+1)
			continue
		}
		quantifiable := false
		for _, cost := range c.Costs {
			if cost.Kind == "" {
				t.Errorf("第 %d 条建议的代价项缺少类别", i+1)
			}
			if cost.Detail == "" {
				t.Errorf("第 %d 条建议的代价项 %q 缺少说明", i+1, cost.Kind)
				continue
			}
			if l0HasDigit(cost.Detail) {
				quantifiable = true
			}
		}
		if !quantifiable {
			t.Errorf("第 %d 条建议的代价里没有任何可量化的数字（总价差 / 时长差 / 换乘次数 / 需改签）", i+1)
		}
	}
}

// TestTCAC8_15_DeterministicOutput 守 TC-AC8-15（不变式③）。
//
// 同输入两次运行输出逐字节一致（不得有 map 迭代顺序带来的随机性）。
func TestL0_TCAC8_15_DeterministicOutput(t *testing.T) {
	cfg := suggest.DefaultConfig()
	idx := l0PropertyIndex()

	first, err := json.Marshal(suggest.GenerateCandidates(cfg, l0BaselineB(), idx))
	if err != nil {
		t.Fatalf("序列化候选失败：%v", err)
	}
	second, err := json.Marshal(suggest.GenerateCandidates(cfg, l0BaselineB(), idx))
	if err != nil {
		t.Fatalf("序列化候选失败：%v", err)
	}
	if string(first) != string(second) {
		t.Errorf("同输入两次运行的输出不一致：\n第一次 = %s\n第二次 = %s", first, second)
	}
}

// TestTCAC8_16_CandidateOriginSummaryAndOrder 守 TC-AC8-16。
//
// 候选带 origin（add_transfer / reorder / date_shift）与非空 changeSummary；
// 候选按 saving 降序，meetsConstraints=true 的排在前面。
func TestL0_TCAC8_16_CandidateOriginSummaryAndOrder(t *testing.T) {
	cfg := suggest.DefaultConfig()
	idx := l0PropertyIndex()
	candidates := suggest.GenerateCandidates(cfg, l0BaselineB(), idx)

	if len(candidates) == 0 {
		t.Fatalf("候选生成结果为空：本用例的前提不成立")
	}
	origins := map[string]bool{l0OriginAddTransfer: true, l0OriginReorder: true, l0OriginDateShift: true}
	for i, c := range candidates {
		if !origins[c.Origin] {
			t.Errorf("第 %d 条建议的 origin = %q，期望 ∈ {add_transfer, reorder, date_shift}", i+1, c.Origin)
		}
		if strings.TrimSpace(c.ChangeSummary) == "" {
			t.Errorf("第 %d 条建议的 changeSummary 为空", i+1)
		}
	}

	// 排序：meetsConstraints=true 的排在前面；组内按 saving 降序。
	seenIncomparable := false
	lastSaving := int64(0)
	for i, c := range candidates {
		if !c.MeetsConstraints {
			seenIncomparable = true
			continue
		}
		if seenIncomparable {
			t.Errorf("第 %d 条建议 meetsConstraints=true，却排在不满足约束的候选之后", i+1)
		}
		if i == 0 || c.MeetsConstraints != candidates[i-1].MeetsConstraints {
			lastSaving = c.SavingCents
			continue
		}
		if c.SavingCents > lastSaving {
			t.Errorf("第 %d 条建议 saving = %d 分，大于前一条的 %d 分；组内必须按 saving 降序",
				i+1, c.SavingCents, lastSaving)
		}
		lastSaving = c.SavingCents
	}
}

// TestTCAC8_18_NewTransferNeedsVisaNeedsConfirm 守 TC-AC8-18 的 L0 部分。
//
// 新增中转城市候选需要新增签证 → needsUserConfirm == true（不自动采纳）。
//
// 「中转城市与航段两端同国家/同大区」与「不改变最终目的地」属候选生成策略，
// 研发实现 GenerateCandidates 时按 PRD §5.4 保证；本用例只守「需签证 → 待确认」。
func TestL0_TCAC8_18_NewTransferNeedsVisaNeedsConfirm(t *testing.T) {
	cfg := suggest.DefaultConfig()
	candidate := l0CandidateA(180)
	candidate.NeedsVisa = true
	candidate.Origin = l0OriginAddTransfer

	sugg, _ := suggest.Judge(cfg, l0BaselineA(), candidate)

	if !sugg.NeedsUserConfirmation {
		t.Errorf("需要新增签证时 needsUserConfirm 必须是 true")
	}
	if sugg.MeetsConstraints {
		t.Errorf("需要用户确认的候选不得被自动采纳（meetsConstraints 必须为 false）")
	}
}

// TestTCAC8_19_DateShiftBoundaries 守 TC-AC8-19。
//
// 日期平移：平移 3 天通过；平移 4 天（超过 maxDateShiftDays=3）→ violations 含 R-9；
// 平移 8 天（超过绝对上限 7）同样含 R-9。
// 另断言：平移后每城停留夜数保持不变。
func TestL0_TCAC8_19_DateShiftBoundaries(t *testing.T) {
	cfg := suggest.DefaultConfig()
	baseline := l0BaselineB()

	shift := func(days int) suggest.Option {
		candidate := l0CandidateB(410000)
		for i := range candidate.Legs {
			candidate.Legs[i].Date = l0ShiftDate(candidate.Legs[i].Date, days)
		}
		return candidate
	}

	within := shift(3)
	sugg, delta := suggest.Judge(cfg, baseline, within)
	if l0HasRule(sugg.Violations, suggest.RuleDateShift) {
		t.Errorf("平移 3 天（= maxDateShiftDays）不该有 R-9；violations = %+v", sugg.Violations)
	}
	baseMetrics := suggest.MeasureLegs(baseline.Legs)
	for city, nights := range baseMetrics.NightsPerCity {
		if delta.NightsPerCity[city] != nights {
			t.Errorf("平移后城市 %q 的停留夜数 = %d，期望 %d（平移不得改变每城停留）",
				city, delta.NightsPerCity[city], nights)
		}
	}

	over := shift(4)
	sugg, _ = suggest.Judge(cfg, baseline, over)
	if !l0HasRule(sugg.Violations, suggest.RuleDateShift) {
		t.Errorf("平移 4 天（> maxDateShiftDays=3）时 violations = %+v，期望含 R-9", sugg.Violations)
	}

	overAbs := shift(8)
	sugg, _ = suggest.Judge(cfg, baseline, overAbs)
	if !l0HasRule(sugg.Violations, suggest.RuleDateShift) {
		t.Errorf("平移 8 天（> 绝对上限 7）时 violations = %+v，期望含 R-9", sugg.Violations)
	}
}

// TestTCAC8_20_SecondThresholdSet 守 TC-AC8-20。
//
// 第二组阈值：minSavingYuan=500、maxExtraDurationMin=60，其余同默认。
// 喂与 TC-AC8-03 相同的候选（省 100 元、时长不变）。
// 断言：meetsConstraints == false；violations 含 R-1；同一候选在默认阈值下是 true
// （证明两组参数走同一套判定代码）。
func TestL0_TCAC8_20_SecondThresholdSet(t *testing.T) {
	cfg := suggest.DefaultConfig()
	cfg.MinSavingCents = 500 * 100
	cfg.MaxDurationDeltaMin = 60

	sugg, _ := suggest.Judge(cfg, l0BaselineB(), l0CandidateB(410000))
	if sugg.MeetsConstraints {
		t.Errorf("meetsConstraints = true，期望 false（省 100 < 500）")
	}
	if !l0HasRule(sugg.Violations, suggest.RuleMinSaving) {
		t.Errorf("violations = %+v，期望含 R-1", sugg.Violations)
	}

	// 同一候选在默认阈值下必须通过。
	def := suggest.DefaultConfig()
	sugg, _ = suggest.Judge(def, l0BaselineB(), l0CandidateB(410000))
	if !sugg.MeetsConstraints {
		t.Errorf("同一候选在默认阈值下 meetsConstraints = false，期望 true；violations = %+v", sugg.Violations)
	}
}

// TestTCAC8_21_ThresholdNumbersComeFromConfig 守 TC-AC8-21。
//
// 阈值改为 minSavingYuan=600 → 喂 TC-AC8-01 的候选（省 500、+180 分）。
// 断言：meetsConstraints == false；violations 含 R-1；
// violations 里给出的阈值数字来自配置（说明里必须出现 600），不是硬编码常量。
//
// 【2026-12-05 测试侧纠正】原用例写的是「阈值 200 + 省 500 的候选 → 期望违反 R-1」，
// 这与 R-1 的语义自相矛盾：PRD §5.2 定义 R-1 = `saving >= minSavingYuan` 即通过，
// 500 元 ≥ 200 元 → R-1 **应当通过**，任何正确实现都不可能满足原期望
// （研发自有的 judge_step1_test.go 也断言「省 500 + 阈值 200 → 无 R-1」）。
// 用例集 TC-AC8-21 的**意图**（阈值数字来自配置、不是硬编码常量）不变，
// 只把阈值抬到高于候选节省额的 600 元，使 R-1 真正被触发。
// 另一条等价写法是「阈值 200 + 换省 100 元的候选」，但那会与 TC-AC8-20 近乎重复。
func TestL0_TCAC8_21_ThresholdNumbersComeFromConfig(t *testing.T) {
	cfg := suggest.DefaultConfig()
	cfg.MinSavingCents = 600 * 100

	sugg, _ := suggest.Judge(cfg, l0BaselineA(), l0CandidateA(180))

	if sugg.MeetsConstraints {
		t.Errorf("meetsConstraints = true，期望 false（阈值被抬到 600 元）")
	}
	if !l0HasRule(sugg.Violations, suggest.RuleMinSaving) {
		t.Fatalf("violations = %+v，期望含 R-1", sugg.Violations)
	}
	detail := l0ViolationDetail(sugg.Violations, suggest.RuleMinSaving)
	if !strings.Contains(detail, "600") {
		t.Errorf("R-1 的说明 %q 必须带来自配置的阈值 600（不得硬编码常量）", detail)
	}
	if strings.Contains(detail, "100") && !strings.Contains(detail, "600") {
		t.Errorf("R-1 的说明 %q 里的阈值数字不是配置里的 600", detail)
	}
}

// TestL0_TCAC8_23_DurationUnknownNotAutoAdopted 守 TC-AC8-23 的 L0 部分。
//
// 候选拿不到真实时刻（durationKnown == false；首批国际线就是这种形态）。
// 断言：meetsConstraints == false；violations 含 R-10；needsUserConfirm == true；
// 该候选不自动采纳。
//
// 判据是 durationKnown（有没有拿到真实起降时刻），不是国籍：用例集 v4.5 明确
// 「不得自己查城市属国来分档」。拿到真实时刻的档位（durationKnown == true → 按门槛
// 判定、可自动采纳）属二期用例 TC-AC8-24【二期】，本批不实现、不执行。
//
// changeSummary 里「需用户确认的原因」的文案属 L4 层，不在本批次。
func TestL0_TCAC8_23_DurationUnknownNotAutoAdopted(t *testing.T) {
	cfg := suggest.DefaultConfig()
	candidate := l0CandidateA(180)
	candidate.DurationKnown = false
	candidate.Origin = l0OriginAddTransfer

	sugg, _ := suggest.Judge(cfg, l0BaselineA(), candidate)

	if sugg.MeetsConstraints {
		t.Errorf("meetsConstraints = true，期望 false（拿不到真实时刻，R-10 不通过）")
	}
	if !l0HasRule(sugg.Violations, suggest.RuleNoAutoAdopt) {
		t.Errorf("violations = %+v，期望含 R-10", sugg.Violations)
	}
	if !sugg.NeedsUserConfirmation {
		t.Errorf("needsUserConfirm = false，期望 true（拿不到真实时刻时只给「待你确认」）")
	}
}

// l0IndexHasDate 判断价格索引里是否有该日期的条目。
func l0IndexHasDate(idx suggest.PriceIndex, date string) bool {
	for _, e := range idx.Entries() {
		if e.Date == date {
			return true
		}
	}
	return false
}

// l0TotalAchievable 判断建议的总价能否由价格索引里的条目凑出（不得编造价格）。
//
// 每条腿挑一个同日期的索引条目，求和必须能等于建议的总价。
// 腿数少时直接枚举组合。
func l0TotalAchievable(idx suggest.PriceIndex, c suggest.Suggestion) bool {
	entries := idx.Entries()
	pick := make([][]suggest.IndexEntry, len(c.Legs))
	for i, leg := range c.Legs {
		for _, e := range entries {
			if e.Date == leg.Date {
				pick[i] = append(pick[i], e)
			}
		}
		if len(pick[i]) == 0 {
			return false
		}
	}
	var walk func(int, int64) bool
	walk = func(i int, sum int64) bool {
		if i == len(pick) {
			return sum == c.TotalCents
		}
		for _, e := range pick[i] {
			if walk(i+1, sum+e.TotalCents) {
				return true
			}
		}
		return false
	}
	return walk(0, 0)
}

// l0HasDigit 判断文本里有没有数字（可量化的代价必须带数字）。
func l0HasDigit(s string) bool {
	for _, r := range s {
		if r >= '0' && r <= '9' {
			return true
		}
	}
	return false
}

// l0ShiftDate 把 YYYY-MM-DD 平移若干天。
func l0ShiftDate(date string, days int) string {
	t, err := time.Parse("2006-01-02", date)
	if err != nil {
		return date
	}
	return t.AddDate(0, 0, days).Format("2006-01-02")
}
