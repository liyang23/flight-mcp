package suggest

import (
	"fmt"
	"sort"
	"strings"
)

// 候选来源（PRD §4.6 候选生成规则）。
const (
	// originAddTransfer 是「加中转站」候选。
	originAddTransfer = "add_transfer"
	// originReorder 是「调整城市顺序」候选。
	originReorder = "reorder"
	// originDateShift 是「整体平移日期」候选。
	originDateShift = "date_shift"
)

// maxPermutationCities 是「调整城市顺序」时可参与全排列的中间城市数量上限。
//
// PRD §4.6 候选生成规则 ②：「对中间城市做全排列（cities.length ≤ 6 时排列数 ≤ 120，
// 服务端按「与原顺序差异最小」排序后取前 N 个候选），首末城市固定」。
//
// 读法（与 PRD 字面一致）：`cities` 是入参名（PRD §4.6 错误语义同用 `cities`）⇒
// `cities.length ≤ 6` 指的是**整条行程的城市序列长度**；首末固定 ⇒ 中间城市 ≤ 4。
// 这也是唯一与 PRD 括注「排列数 ≤ 120」不矛盾的读法：整条 6 城 ⇒ 4! = 24 ≤ 120；
// 若把 `cities.length` 读成中间城市数（≤ 6），排列数 6! = 720 > 120，与 PRD 括注矛盾。
// 读法待产品（PRD owner）确认；若确认为「中间城市 ≤ 6」，本常量改回 6 即可（唯一改动点）。
//
// 排列不逐个出候选：按「与原顺序差异最小」排序后取前 N 个（N = Config.MaxCandidates，
// 默认 6），再由候选数上限在输出侧裁断。
const maxPermutationCities = 4

// transferCityWhitelist 是「加中转站」候选的候选中转城市白名单（PRD §4.6 候选生成规则 ②）。
//
// 来源与理由（首批用内置白名单，PRD §4.6 明确允许）：
//
//   - 全部是中国大陆的干线中转枢纽（可承接绝大多数航线的经停）；
//   - 全部在中国境内，落在「与航段两端同国家」的要求内（白名单只用于国内线）；
//   - 名单按固定顺序书写，候选生成顺序稳定（同输入两次调用输出一致）。
//
// 国际线的中转城市必须来自渠道返回的 transferCity 列表（首批国际线只有日期级数据，
// 拿不到该列表），因此国际线不产生「加中转站」候选。
var transferCityWhitelist = []string{
	"北京", "上海", "广州", "深圳", "成都", "重庆", "西安", "昆明", "郑州", "武汉",
}

// GenerateCandidates 生成候选行程并逐个判定（PRD §4.6）。
//
// 三类候选：
//
//  1. add_transfer：在相邻两段之间插入一个中转城市；
//  2. reorder：对中间城市做全排列（首末城市固定）；
//  3. date_shift：整条行程整体前后平移（每城停留夜数保持不变）。
//
// 候选的每个航段都必须能在价格索引里查到真实价格，查不到的候选直接淘汰
// （PRD §5.3：调整后无可用航班 → 该候选直接淘汰，不作为「缺价」候选展示）。
//
// 返回的候选按 PRD §4.6 排序：meetsConstraints=true 的排在前面，组内按 saving 降序；
// 再按候选数上限（Config.MaxCandidates）截断。
//
// 候选的 durationKnown **不由候选类型决定**，而是由取价结果决定：
// 每一段都在价格索引里命中了带真实时长的条目才算已知（见 priceCandidate）。
func GenerateCandidates(cfg Config, baseline Option, idx PriceIndex) []Suggestion {
	c := cfg.withDefaults()

	options := []Option{}
	if flagOrDefault(c.AllowOrderChange, true) {
		options = append(options, reorderCandidates(c, baseline)...)
	}
	options = append(options, dateShiftCandidates(c, baseline)...)
	if flagOrDefault(c.AllowExtraStopCity, true) {
		options = append(options, addTransferCandidates(baseline)...)
	}

	suggestions := make([]Suggestion, 0, len(options))
	for _, opt := range options {
		priced, ok := priceCandidate(idx, opt)
		if !ok {
			continue
		}
		sugg, delta := Judge(c, baseline, priced)
		// 工具层要拿得到 delta（PRD §4.5 / §4.6 的 delta 字段）。
		sugg.Delta = delta
		suggestions = append(suggestions, sugg)
	}
	sortSuggestions(suggestions)
	return truncateCandidates(suggestions, c.MaxCandidates)
}

// priceCandidate 用价格索引给候选方案定价：填各段时长、累加总价。
//
// 任一段查不到真实价格就返回 false（该候选淘汰，绝不自造价格）。
//
// durationKnown 由**取价结果**推导，不沿用调用方传进来的 flag：
// 每一段都命中了带真实时长的条目（entry.DurationMin > 0）、且中转段的停留
// 时长算得出来，才算时长已知（PRD §5.5 / §7.6）。
func priceCandidate(idx PriceIndex, opt Option) (Option, bool) {
	if len(opt.Legs) == 0 {
		return Option{}, false
	}
	// 走同一条取价路径（PriceOption）：候选与对外取价不允许各算一遍。
	po := PriceOption(idx, opt)
	if len(po.LegsWithoutPrice) > 0 {
		return Option{}, false
	}
	out := po.Option
	out.TotalCents = po.Price.TotalCents
	out.DurationMin = po.DurationMin
	out.DurationKnown = po.DurationKnown
	return out, true
}

// truncateCandidates 按候选数上限截断（PRD §4.6 的 maxCandidates）。
//
// 截断在排序之后做：满足约束的排前面、组内按省额降序，
// 所以被截掉的是「最不划算」的那几个。上限为 0 时不限个数。
func truncateCandidates(list []Suggestion, max int) []Suggestion {
	if max <= 0 || len(list) <= max {
		return list
	}
	return list[:max]
}

// sortSuggestions 按 PRD §4.6 排序：满足约束的排前面，组内按 saving 降序。
//
// 排序键全序（含 origin / changeSummary），保证同输入两次调用输出逐字节相同。
func sortSuggestions(list []Suggestion) {
	sort.SliceStable(list, func(i, j int) bool {
		a, b := list[i], list[j]
		if a.MeetsConstraints != b.MeetsConstraints {
			return a.MeetsConstraints
		}
		if a.SavingCents != b.SavingCents {
			return a.SavingCents > b.SavingCents
		}
		if a.Origin != b.Origin {
			return a.Origin < b.Origin
		}
		return a.ChangeSummary < b.ChangeSummary
	})
}

// reorderCandidates 生成「调整城市顺序」候选（首末城市固定）。
func reorderCandidates(c Config, baseline Option) []Option {
	stops := cityStops(baseline.Legs)
	if len(stops) < 3 {
		return nil
	}
	middle := stops[1 : len(stops)-1]
	if len(middle) > maxPermutationCities {
		return nil
	}
	perms := permutations(middle)
	// PRD §4.6：按「与原顺序差异最小」排序。
	sort.SliceStable(perms, func(i, j int) bool {
		di := changedPositions(perms[i], middle)
		dj := changedPositions(perms[j], middle)
		if di != dj {
			return di < dj
		}
		return strings.Join(perms[i], "→") < strings.Join(perms[j], "→")
	})

	out := []Option{}
	for _, perm := range perms {
		if sameOrder(perm, middle) {
			continue
		}
		// PRD §4.6：按差异最小排序后取前 N 个候选（N = 候选数上限）。
		if c.MaxCandidates > 0 && len(out) >= c.MaxCandidates {
			break
		}
		newStops := make([]string, 0, len(stops))
		newStops = append(newStops, stops[0])
		newStops = append(newStops, perm...)
		newStops = append(newStops, stops[len(stops)-1])
		out = append(out, Option{
			Label:         "调整城市顺序",
			Legs:          legsFromStops(newStops, baseline.Legs),
			Countries:     cloneStrings(baseline.Countries),
			Origin:        originReorder,
			ChangeSummary: fmt.Sprintf("游玩顺序由「%s」改为「%s」", strings.Join(stops, "→"), strings.Join(newStops, "→")),
		})
	}
	return out
}

// dateShiftCandidates 生成「整体平移日期」候选（每城停留夜数保持不变）。
func dateShiftCandidates(c Config, baseline Option) []Option {
	if len(baseline.Legs) == 0 {
		return nil
	}
	out := []Option{}
	for d := -c.MaxDateShiftDays; d <= c.MaxDateShiftDays; d++ {
		if d == 0 {
			continue
		}
		legs := make([]Leg, len(baseline.Legs))
		ok := true
		for i, leg := range baseline.Legs {
			shifted, valid := shiftDate(leg.Date, d)
			if !valid {
				ok = false
				break
			}
			legs[i] = leg
			legs[i].Date = shifted
		}
		if !ok {
			continue
		}
		out = append(out, Option{
			Label:         fmt.Sprintf("日期平移 %+d 天", d),
			Legs:          legs,
			Countries:     cloneStrings(baseline.Countries),
			Origin:        originDateShift,
			ChangeSummary: fmt.Sprintf("出行日期整体平移 %+d 天（%s → %s）", d, baseline.Legs[0].Date, legs[0].Date),
		})
	}
	return out
}

// addTransferCandidates 生成「加中转站」候选。
//
// 只在国内线上生成：国际线的中转城市必须来自渠道返回的 transferCity 列表，
// 首批拿不到该列表（只有日期级数据），不在本包臆造。
//
// 中转方案的时长**可以**核验：拆分两段的时长与直飞那一段的时长都来自价格索引，
// 中转停留时长由它们相减推出（见 price.go 的 transferLayover），
// 所以这里不预设立场——候选的 durationKnown 一律由取价结果决定。
func addTransferCandidates(baseline Option) []Option {
	if len(baseline.Legs) < 1 {
		return nil
	}
	if !isDomestic(baseline.Countries) {
		return nil
	}
	stops := cityStops(baseline.Legs)
	out := []Option{}
	for i := range baseline.Legs {
		for _, city := range transferCityWhitelist {
			if city == baseline.Legs[i].Dep || city == baseline.Legs[i].Arr {
				continue
			}
			if containsString(stops, city) {
				continue
			}
			legs := insertTransferLeg(baseline.Legs, i, city)
			out = append(out, Option{
				Label:         "加中转站 " + city,
				Legs:          legs,
				Countries:     cloneStrings(baseline.Countries),
				Origin:        originAddTransfer,
				ChangeSummary: fmt.Sprintf("在 %s 增加中转站 %s", baseline.Legs[i].Arr, city),
			})
		}
	}
	return out
}

// insertTransferLeg 把第 i 段拆成「出发 → 中转城」与「中转城 → 到达」两段。
//
// 两段沿用原段日期与国家集合：过境不过夜，每城停留夜数与总天数都不变。
// 第一段挂上中转城市：中转停留时长由取价时从价格索引推出（见 price.go）。
func insertTransferLeg(legs []Leg, i int, city string) []Leg {
	out := make([]Leg, 0, len(legs)+1)
	out = append(out, legs[:i]...)
	mid := legs[i]
	out = append(out,
		Leg{Dep: mid.Dep, Arr: city, Date: mid.Date, Countries: cloneStrings(mid.Countries), TransferCities: []string{city}},
		Leg{Dep: city, Arr: mid.Arr, Date: mid.Date, Countries: cloneStrings(mid.Countries)},
	)
	out = append(out, legs[i+1:]...)
	return out
}

// legsFromStops 按新的城市序列重建航段（日期沿用原航段位置上的日期）。
func legsFromStops(stops []string, baselineLegs []Leg) []Leg {
	out := make([]Leg, 0, len(stops)-1)
	for i := 0; i+1 < len(stops); i++ {
		leg := Leg{Dep: stops[i], Arr: stops[i+1]}
		if i < len(baselineLegs) {
			leg.Date = baselineLegs[i].Date
		}
		out = append(out, leg)
	}
	return out
}

// permutations 返回全部排列（顺序固定，同输入两次调用一致）。
func permutations(items []string) [][]string {
	if len(items) == 0 {
		return [][]string{{}}
	}
	res := [][]string{}
	for i := range items {
		rest := make([]string, 0, len(items)-1)
		rest = append(rest, items[:i]...)
		rest = append(rest, items[i+1:]...)
		for _, p := range permutations(rest) {
			res = append(res, append([]string{items[i]}, p...))
		}
	}
	return res
}

// changedPositions 数一个排列与原顺序有几处不同。
func changedPositions(perm, origin []string) int {
	n := 0
	for i := range perm {
		if i < len(origin) && perm[i] != origin[i] {
			n++
		}
	}
	return n
}

// sameOrder 判断两个序列是否逐项相同。
func sameOrder(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// isDomestic 判断行程是否完全在国内（国家集合非空且只有 CN）。
//
// 国家集合为空 = 未知，按保守口径当作「不是国内线」处理（不生成加中转站候选）。
func isDomestic(countries []string) bool {
	if len(countries) == 0 {
		return false
	}
	for _, c := range countries {
		if c != "CN" {
			return false
		}
	}
	return true
}

// cloneStrings 复制字符串切片（候选不得与基准共享底层数组）。
func cloneStrings(in []string) []string {
	out := make([]string, len(in))
	copy(out, in)
	return out
}

// containsString 判断切片里是否含某个值。
func containsString(list []string, v string) bool {
	for _, item := range list {
		if item == v {
			return true
		}
	}
	return false
}
