package suggest

import (
	"fmt"
	"sort"
	"strconv"
	"strings"
)

// hoursPerNight 是「1 夜」折合多少小时：R-5 的门槛是小时口径，
// 本层判不了小时口径（拿不到起降时刻，PRD §7.6），按夜数口径折算时用这个单位常量。
const hoursPerNight = 24

// Judge 判定一个候选方案相对基准方案是否满足全部采纳规则（PRD §5.2 阈值表）。
//
// 返回值：
//   - Suggestion：判定结果（meetsConstraints / violations / savingCents /
//     durationDeltaMin / needsUserConfirm / costs / origin / changeSummary / delta）。
//   - Delta：候选相对基准的变化（总天数、是否改变城市顺序、每城停留夜数、时长差）。
//
// 时长口径（PRD §5.5 / §7.6）：
//   - 候选或基准任一拿不到真实起降时刻 ⇒ 时长一律按**未知**处理：
//     不算时长差、不产出 duration_added 代价、R-2 按不通过处理（保守）；
//   - 未知不拿 0 顶替：Suggestion.DurationMin / DurationDeltaMin 出 nil，
//     Delta.DurationMin 出 nil；出参层也不许出现「差 0 分钟 / 与基准持平」
//     这类把未知说成已知的表述（PRD §7.6 / §4.5 / AC-9.7）。
//   - **已知 0 是合法值**：时长差为 0（「调顺序不增加总时长」，PRD §4.5 示例
//     "delta": {"durationMin": 0}）必须原样保持 0，不得塌成 nil——
//     判「未知」只认 durationKnown，不认「值是不是 0」（PRD §7.6）。
//   - 价格差与时长无关，照算（省了多少钱不需要知道时刻）。
//
// 阈值只从 cfg 读：cfg 的未设置项（负值）用默认阈值（见 Config 的说明），
// 判定代码里不另写一份常量。规则编号用包级 Rule* 常量（R-1..R-10）。
//
// 本函数是纯函数：不读时钟、不遍历 map 输出，同一输入两次调用输出逐字节相同。
func Judge(cfg Config, baseline, candidate Option) (Suggestion, Delta) {
	c := cfg.withDefaults()

	baseMetrics := MeasureLegs(baseline.Legs)
	candMetrics := MeasureLegs(candidate.Legs)

	saving := baseline.TotalCents - candidate.TotalCents
	shiftDays := dateShiftDays(baseline.Legs, candidate.Legs)
	signedShift := signedShiftDays(baseline.Legs, candidate.Legs)

	// 时长核验：候选与基准都得有真实时刻，才谈得上「多花了多久」。
	//
	// durationKnown 是「有没有真实时刻」的唯一依据（PRD §5.5 档位判定的唯一依据）；
	// 另外要求两边的总时长都是正数——「说拿到了时刻、但总时长是 0」是自相矛盾的输入，
	// 按未知处理，不拿 0 顶替（PRD §7.6）。这里是**输入侧的一致性检查**，
	// 不是「用值是不是 0 反推未知」：内部层用 0 编码「无时长信息」
	// （见 types.go 的 Option.DurationMin），已知 0 的合法场景是**时长差**，
	// 由 durationDeltaPtr 原样保留。
	durationKnown := candidate.DurationKnown && baseline.DurationKnown &&
		candidate.DurationMin > 0 && baseline.DurationMin > 0
	// 时长差：已知时原样保留差值，**包括 0**（已知 0 是合法值，PRD §4.5 / §7.6）。
	var durationDelta *int
	if durationKnown {
		durationDelta = durationDeltaPtr(true, candidate.DurationMin-baseline.DurationMin)
	}

	delta := Delta{
		TotalDays:     candMetrics.TotalDays,
		OrderChanged:  orderChanged(baseline.Legs, candidate.Legs),
		NightsPerCity: candMetrics.NightsPerCity,
		DurationMin:   durationDelta,
	}

	violations := []Violation{}

	// R-1 省够钱：saving >= minSavingCents（等于阈值通过）。
	if saving < c.MinSavingCents {
		violations = append(violations, Violation{
			Rule: RuleMinSaving,
			Detail: fmt.Sprintf("saving=%s元（%d分） < 阈值 %s元（%d分）",
				formatYuan(saving), saving, formatYuan(c.MinSavingCents), c.MinSavingCents),
		})
	}

	// R-2 换得起时间：extraDurationMin <= maxDurationDeltaMin（等于上限通过）。
	//
	// 时长未知时按**不通过**处理（保守）：没有真实时刻就没有「多花了多久」可核对，
	// 不拿 0 冒充 0 分钟（PRD §5.5 / §7.6）。
	if !durationKnown {
		violations = append(violations, Violation{
			Rule:   RuleMaxDurationDelta,
			Detail: "时长未知，无法核对 R-2（候选或基准拿不到真实起降时刻）",
		})
	} else if *durationDelta > c.MaxDurationDeltaMin {
		violations = append(violations, Violation{
			Rule:   RuleMaxDurationDelta,
			Detail: fmt.Sprintf("extraDurationMin=%d > 上限 %d", *durationDelta, c.MaxDurationDeltaMin),
		})
	}

	// R-3 / R-4 中转时长区间。LayoverMin 为 0 表示直飞或未给出中转时长，不参与本判定。
	for _, leg := range candidate.Legs {
		if leg.LayoverMin <= 0 {
			continue
		}
		if leg.LayoverMin < c.MinLayoverMin {
			violations = append(violations, Violation{
				Rule:   RuleMinLayover,
				Detail: fmt.Sprintf("中转 %d 分钟 < 下限 %d 分钟", leg.LayoverMin, c.MinLayoverMin),
			})
		}
		if leg.LayoverMin > c.MaxLayoverMin {
			violations = append(violations, Violation{
				Rule:   RuleMaxLayover,
				Detail: fmt.Sprintf("中转 %d 分钟 > 上限 %d 分钟", leg.LayoverMin, c.MaxLayoverMin),
			})
		}
	}

	// R-5 停留不缩水：每城停留夜数不得少于基准（PRD §5.2）。
	//
	// 口径说明：本包只有日期粒度、拿不到起降时刻（PRD §7.6），小时口径判不了，
	// 所以 R-5 一律按**夜数**口径判定（门槛由 MinStayHours 折算成夜数），
	// 不混用两套口径。顺序调整（PRD §5.3）进一步要求逐项相等。
	minNights := c.minStayNights()
	for _, city := range sortedUnion(baseMetrics.NightsPerCity, candMetrics.NightsPerCity) {
		baseNights := baseMetrics.NightsPerCity[city]
		candNights := candMetrics.NightsPerCity[city]
		if candNights == 0 && baseNights == 0 {
			// 过境不过夜：R-5 不适用（PRD §5.2 括注）。
			continue
		}
		if candNights == 0 {
			violations = append(violations, Violation{
				Rule:   RuleMinStay,
				Detail: fmt.Sprintf("城市 %q 的停留夜数 0 夜 < 基准 %d 夜", city, baseNights),
			})
			continue
		}
		if candidate.Origin == originReorder {
			// PRD §5.3：顺序调整时每座城市的停留夜数必须逐一不变。
			if candNights != baseNights {
				violations = append(violations, Violation{
					Rule: RuleMinStay,
					Detail: fmt.Sprintf("城市 %q 的停留夜数 %d 夜 != 基准 %d 夜（顺序调整要求逐项不变）",
						city, candNights, baseNights),
				})
			}
			continue
		}
		if candNights < baseNights {
			violations = append(violations, Violation{
				Rule:   RuleMinStay,
				Detail: fmt.Sprintf("城市 %q 的停留夜数 %d 夜 < 基准 %d 夜", city, candNights, baseNights),
			})
			continue
		}
		if candNights < minNights {
			violations = append(violations, Violation{
				Rule: RuleMinStay,
				Detail: fmt.Sprintf("城市 %q 的停留 %d 夜不足 %d 小时（折 %d 夜）的门槛",
					city, candNights, c.MinStayHours, minNights),
			})
		}
	}

	// R-6 总天数不减：option.totalDays >= baseline.totalDays。
	if candMetrics.TotalDays < baseMetrics.TotalDays {
		violations = append(violations, Violation{
			Rule:   RuleNoFewerDays,
			Detail: fmt.Sprintf("totalDays=%d < 基准 %d", candMetrics.TotalDays, baseMetrics.TotalDays),
		})
	}

	// R-7 国家集合不变：不得引入 / 删除国家。
	//
	// 国家集合为空 = **未知**（这一程经过哪些国家没查出来），不是「没经过任何国家」：
	// 未知就判不了「变了」⇒ 不误报。只有**两边都已知**且不同才判违规
	// （候选没带国家集合时，比价工具不该打出「国家集合变了：CN → 」这种空集合违规）。
	if flagOrDefault(c.RequireSameCountrySet, true) &&
		knownCountrySet(baseline.Countries) && knownCountrySet(candidate.Countries) &&
		!sameCountrySet(baseline.Countries, candidate.Countries) {
		violations = append(violations, Violation{
			Rule: RuleSameCountrySet,
			Detail: fmt.Sprintf("国家集合变了：%s → %s",
				strings.Join(sortedUnique(baseline.Countries), ","),
				strings.Join(sortedUnique(candidate.Countries), ",")),
		})
	}

	// R-8 首末城市固定：起点与终点不变。
	baseFirst, baseLast := firstLastCity(baseline.Legs)
	candFirst, candLast := firstLastCity(candidate.Legs)
	if flagOrDefault(c.KeepFirstLastCity, true) && (baseFirst != candFirst || baseLast != candLast) {
		violations = append(violations, Violation{
			Rule:   RuleKeepFirstLastCity,
			Detail: fmt.Sprintf("起点/终点城市变了：%s→%s 变为 %s→%s", baseFirst, baseLast, candFirst, candLast),
		})
	}

	// R-9 日期平移上限：平移天数在范围内（常规上限与绝对上限都要过）。
	if shiftDays > c.MaxDateShiftDays || shiftDays > c.AbsoluteMaxDateShiftDays {
		violations = append(violations, Violation{
			Rule: RuleDateShift,
			Detail: fmt.Sprintf("日期平移 %d 天 > 上限 %d 天（绝对上限 %d 天）",
				shiftDays, c.MaxDateShiftDays, c.AbsoluteMaxDateShiftDays),
		})
	}

	// R-10 时长代价可核验：拿不到真实时刻就不自动采纳，转「待你确认」。
	needsConfirm := false
	switch {
	case !candidate.DurationKnown:
		needsConfirm = true
		violations = append(violations, Violation{
			Rule:   RuleNoAutoAdopt,
			Detail: "拿不到真实起降时刻（durationKnown=false），时长代价无法核验，不自动采纳",
		})
	case !baseline.DurationKnown:
		needsConfirm = true
		violations = append(violations, Violation{
			Rule:   RuleNoAutoAdopt,
			Detail: "基准方案拿不到真实起降时刻（durationKnown=false），时长代价无法核验，不自动采纳",
		})
	}
	// 需要新增签证 / 过境许可同样不自动采纳（PRD §5.3 / §5.4）。
	if candidate.NeedsVisa {
		needsConfirm = true
		violations = append(violations, Violation{
			Rule:   RuleNoAutoAdopt,
			Detail: "需要新增签证 / 过境许可，不自动采纳",
		})
	}

	// 总时长的「已知」以 candidate.DurationKnown 为准绳（PRD §7.6：判「未知」只认
	// durationKnown）。这里额外要求总时长为正，是**输入侧的一致性检查**：内部层用 0
	// 编码「无时长信息」（见 types.go 的 Option.DurationMin），「说拿到了时刻、但总
	// 时长是 0」是自相矛盾的输入，按未知处理，不让「0 分钟」流进出参层；
	// 已知 0 的合法场景是**时长差**（durationDeltaPtr 原样保留 0）。
	totalDurationKnown := candidate.DurationKnown && candidate.DurationMin > 0

	sugg := Suggestion{
		Label:                 candidate.Label,
		Legs:                  candidate.Legs,
		TotalCents:            candidate.TotalCents,
		DurationMin:           durationPtr(totalDurationKnown, candidate.DurationMin),
		DurationKnown:         candidate.DurationKnown,
		SavingCents:           saving,
		DurationDeltaMin:      durationDelta,
		MeetsConstraints:      len(violations) == 0,
		Violations:            violations,
		NeedsUserConfirmation: needsConfirm,
		Costs:                 buildCosts(saving, durationDelta, signedShift, delta.OrderChanged),
		Origin:                candidate.Origin,
		ChangeSummary:         candidate.ChangeSummary,
		Delta:                 delta,
	}
	return sugg, delta
}

// withDefaults 把未设置（负值）的阈值补成默认阈值。
//
// 负值 = 未设置、0 = 显式设成 0：这样 minSavingYuan=0（接受任何降价）、
// maxDateShiftDays=0（禁止平移）这类约束才配得出来（PRD §4.6 constraints）。
func (c Config) withDefaults() Config {
	if c.MinSavingCents < 0 {
		c.MinSavingCents = DefaultMinSavingCents
	}
	if c.MaxDurationDeltaMin < 0 {
		c.MaxDurationDeltaMin = DefaultMaxDurationDeltaMin
	}
	if c.MinLayoverMin < 0 {
		c.MinLayoverMin = DefaultMinLayoverMin
	}
	if c.MaxLayoverMin < 0 {
		c.MaxLayoverMin = DefaultMaxLayoverMin
	}
	if c.MinStayHours < 0 {
		c.MinStayHours = DefaultMinStayHours
	}
	if c.MaxDateShiftDays < 0 {
		c.MaxDateShiftDays = DefaultMaxDateShiftDays
	}
	if c.AbsoluteMaxDateShiftDays < 0 {
		c.AbsoluteMaxDateShiftDays = DefaultAbsoluteMaxDateShiftDays
	}
	if c.MaxCandidates < 0 {
		c.MaxCandidates = DefaultMaxCandidates
	}
	return c
}

// minStayNights 是 R-5 的夜数口径下限。
//
// 门槛值是小时（PRD §5.2 的 minStayHours），本层判不了小时口径（拿不到起降时刻，
// PRD §7.6），按「1 夜 = hoursPerNight 小时」折算成夜数并向上取整。
// 门槛显式设成 0 时不设下限。
func (c Config) minStayNights() int {
	if c.MinStayHours <= 0 {
		return 0
	}
	return (c.MinStayHours + hoursPerNight - 1) / hoursPerNight
}

// flagOrDefault 读一个「未设置用默认」的三态开关（nil = 未设置）。
func flagOrDefault(v *bool, def bool) bool {
	if v == nil {
		return def
	}
	return *v
}

// durationPtr 给出时长的指针；未知时给 nil（nil = 未知，不是 0 分钟）。
//
// 「未知」只由 known 决定，**不用「值是不是 0」反推**（PRD §7.6）：
// 已知 0 是合法值，不得塌成 nil。调用方负责把「内部层用 0 编码的无时长信息」
// 先折算成 known=false 再传进来（Option.DurationMin / IndexEntry.DurationMin 的 0，
// 见 types.go 的说明）——那是「输入没给时长」，不是「时长是 0」。
func durationPtr(known bool, v int) *int {
	if !known {
		return nil
	}
	out := v
	return &out
}

// durationDeltaPtr 给出时长差的指针；未知时给 nil。
//
// 已知时**原样保留这个差值，包括 0**：0 是合法的已知时长差
// （PRD §4.5 示例 "delta": {"durationMin": 0} =「调顺序不增加总时长」），
// 必须保持 0，不得改成 null（PRD §7.6：不得用「值是不是 0」反推未知）。
func durationDeltaPtr(known bool, d int) *int {
	if !known {
		return nil
	}
	out := d
	return &out
}

// buildCosts 列出这条建议的代价（PRD §5.5「代价说明」）。
//
// 每条建议至少给出一条可量化的代价（总价差），数字一律带上。
//
// 时长差只在**算得出来**时才产出：首批国际线拿不到真实时刻，
// 不得输出「多花 Y 分钟」这类含时长代价的断言（PRD §5.5 国际线硬性要求）。
// 已知的 0（不增加总时长）不产出代价：没有「多花了多少分钟」可说，
// 且不许出现「差 0 分钟 / 与基准持平」这种表述（PRD §7.6 / AC-9.7）。
func buildCosts(saving int64, durationDelta *int, shiftDays int, orderChanged bool) []Cost {
	costs := []Cost{}
	switch {
	case saving > 0:
		costs = append(costs, Cost{
			Kind:   "price_changed",
			Detail: fmt.Sprintf("总价较基准省 %s元（%d分）", formatYuan(saving), saving),
		})
	case saving < 0:
		costs = append(costs, Cost{
			Kind:   "price_changed",
			Detail: fmt.Sprintf("总价较基准多 %s元（%d分）", formatYuan(-saving), -saving),
		})
	default:
		costs = append(costs, Cost{
			Kind:   "price_changed",
			Detail: "总价与基准持平（差 0 元）",
		})
	}
	// 时长代价只在「已知、且确实多了/少了时间」时产出：
	//   - 未知（durationDelta == nil）⇒ 不产出，更不许写「差 0 分钟 / 与基准持平」
	//     这类把未知说成已知的表述（PRD §7.6 / §4.5 / AC-9.7）；
	//   - 已知的 0（调顺序不增加总时长，PRD §4.5 示例）⇒ 也没有「多花了多少分钟」
	//     可说，不产出；这个已知的 0 由 delta.durationMin 原样透出。
	if durationDelta != nil && *durationDelta != 0 {
		if *durationDelta > 0 {
			costs = append(costs, Cost{
				Kind:   "duration_added",
				Detail: fmt.Sprintf("总时长较基准多 %d 分钟", *durationDelta),
			})
		} else {
			costs = append(costs, Cost{
				Kind:   "duration_added",
				Detail: fmt.Sprintf("总时长较基准少 %d 分钟", -*durationDelta),
			})
		}
	}
	if orderChanged {
		costs = append(costs, Cost{
			Kind:   "order_changed",
			Detail: "游玩顺序改变，需调整酒店与门票预订",
		})
	}
	if shiftDays != 0 {
		costs = append(costs, Cost{
			Kind:   "date_shifted",
			Detail: fmt.Sprintf("出行日期整体平移 %+d 天", shiftDays),
		})
	}
	return costs
}

// orderChanged 判断城市访问顺序是否变化。
//
// 比的是「游玩城市序列」：过境中转城市不算访问过的城市（它是航段内部的经停，
// 不改变城市访问顺序，PRD §5.6 示例①的代价里也没有「游玩顺序改变」）。
func orderChanged(baseLegs, candLegs []Leg) bool {
	base := visitStops(baseLegs)
	cand := visitStops(candLegs)
	if len(base) != len(cand) {
		return true
	}
	for i := range base {
		if base[i] != cand[i] {
			return true
		}
	}
	return false
}

// visitStops 返回行程「游玩城市」的序列（过境中转城市剔除）。
func visitStops(legs []Leg) []string {
	if len(legs) == 0 {
		return nil
	}
	stops := make([]string, 0, len(legs)+1)
	stops = append(stops, legs[0].Dep)
	for _, leg := range legs {
		if isTransitArrival(leg) {
			continue
		}
		stops = append(stops, leg.Arr)
	}
	return stops
}

// isTransitArrival 判断该段的到达城市是否只是过境中转。
func isTransitArrival(leg Leg) bool {
	for _, c := range leg.TransferCities {
		if c == leg.Arr {
			return true
		}
	}
	return false
}

// cityStops 返回行程经过的城市序列（起点 + 每一段的到达城市）。
func cityStops(legs []Leg) []string {
	if len(legs) == 0 {
		return nil
	}
	stops := make([]string, 0, len(legs)+1)
	stops = append(stops, legs[0].Dep)
	for _, leg := range legs {
		stops = append(stops, leg.Arr)
	}
	return stops
}

// firstLastCity 返回行程的起点城市与终点城市。
func firstLastCity(legs []Leg) (string, string) {
	if len(legs) == 0 {
		return "", ""
	}
	return legs[0].Dep, legs[len(legs)-1].Arr
}

// dateShiftDays 返回候选相对基准的最大日期平移天数（绝对值）。
//
// 逐段比较日期偏移取最大值；段数不同（加中转站）时只看出发日。
func dateShiftDays(baseLegs, candLegs []Leg) int {
	if len(baseLegs) == 0 || len(candLegs) == 0 {
		return 0
	}
	n := len(baseLegs)
	if len(candLegs) < n {
		n = len(candLegs)
	}
	if len(baseLegs) != len(candLegs) {
		n = 1
	}
	max := 0
	for i := 0; i < n; i++ {
		d, ok := nightsBetween(baseLegs[i].Date, candLegs[i].Date)
		if !ok {
			continue
		}
		if d < 0 {
			d = -d
		}
		if d > max {
			max = d
		}
	}
	return max
}

// signedShiftDays 返回出发日的平移天数（带符号：正数后移、负数前移）。
func signedShiftDays(baseLegs, candLegs []Leg) int {
	if len(baseLegs) == 0 || len(candLegs) == 0 {
		return 0
	}
	d, ok := nightsBetween(baseLegs[0].Date, candLegs[0].Date)
	if !ok {
		return 0
	}
	return d
}

// sameCountrySet 判断两个国家集合是否相同（与顺序无关）。
func sameCountrySet(a, b []string) bool {
	x := sortedUnique(a)
	y := sortedUnique(b)
	if len(x) != len(y) {
		return false
	}
	for i := range x {
		if x[i] != y[i] {
			return false
		}
	}
	return true
}

// knownCountrySet 判断国家集合是否已知（非空）。
//
// 空集合 = 未知（工具层没拿到这一程的国家信息），不能拿来判「国家集合变了」。
func knownCountrySet(in []string) bool {
	return len(sortedUnique(in)) > 0
}

// sortedUnique 去重并排序（集合比较与输出都要稳定顺序）。
func sortedUnique(in []string) []string {
	seen := make(map[string]bool, len(in))
	out := make([]string, 0, len(in))
	for _, v := range in {
		if seen[v] {
			continue
		}
		seen[v] = true
		out = append(out, v)
	}
	sort.Strings(out)
	return out
}

// sortedUnion 返回两个 map 的键的并集（排序后）：输出前必须排，顺序才稳定。
func sortedUnion(a, b map[string]int) []string {
	out := make([]string, 0, len(a)+len(b))
	seen := make(map[string]bool, len(a)+len(b))
	for k := range a {
		if seen[k] {
			continue
		}
		seen[k] = true
		out = append(out, k)
	}
	for k := range b {
		if seen[k] {
			continue
		}
		seen[k] = true
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// formatYuan 把整数分换算成「元」的文本（用于代价说明；不带小数时省略小数部分）。
func formatYuan(cents int64) string {
	if cents%100 == 0 {
		return strconv.FormatInt(cents/100, 10)
	}
	return strconv.FormatFloat(float64(cents)/100, 'f', 2, 64)
}
