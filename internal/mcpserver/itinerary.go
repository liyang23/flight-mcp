package mcpserver

// 本文件是**行程类工具的公共机械**（compare_itinerary_options 与
// suggest_itinerary_variants 共用同一套取价与判定口径）。
//
// 分工纪律：
//
//   - 取价口径（各段最低价之和 / comparable / 时长是否已知 / 约束判定 / 候选生成）
//     一律走领域层 internal/suggest（PriceOption / Judge / GenerateCandidates），
//     本文件**不另算一遍**；
//   - 本文件只做四件事：航线查询计划、逐段报价明细的取回、出参视图组装、
//     覆盖集合归集；
//   - 「未知」一律出 null，**不许塌成 0**（PRD §7.6 / AC-9.7）。

import (
	"strings"
	"time"

	"flight-mcp/internal/channelid"
	"flight-mcp/internal/coverage"
	"flight-mcp/internal/price"
	"flight-mcp/internal/suggest"
)

// maxSuggestRoutes 是 suggest 一次最多查多少条航线。
//
// 航线数 × 渠道数 = 上游请求数，受聚合层的并发闸门（最多 4 条航线并发）与
// 15 秒整体预算约束 ⇒ 设上限；超出的部分砍掉并在出参的 notes 里说明。
const maxSuggestRoutes = 24

// maxPermutationCitiesTool 是「中间城市」全排列的规模上限。
//
// **必须与领域层 internal/suggest/candidates.go 的 maxPermutationCities 同值**
// （PRD §4.6 候选生成规则②：整条行程的城市序列 ≤ 6 ⇒ 中间城市 ≤ 4）。
// 两处不同步 ⇒ 工具层会多查或少查航线 ⇒ 候选可能被误淘汰：
// 这份若被改成 3，5–6 城行程的改序航线不会被查、改序候选凭空消失。
//
// **第四批统一**：届时在领域层导出一个只读常量，工具层直接引用，本副本删除。
const maxPermutationCitiesTool = 4

// routePlan 是一次行程类查询的航线计划。
type routePlan struct {
	// routes 是要查的航线（顺序 = 查询顺序；基准航线排在前面）。
	routes []routeQuery
	// idxByKey 是 (dep, arr) → 航线下标。
	idxByKey map[string]int
	// truncated 表示因超过航线上限而砍掉了部分航线。
	truncated bool
}

// optionPlan 是一个待比价方案的取价计划。
type optionPlan struct {
	// Label 是方案标签。
	Label string
	// Legs 是方案的航段（原始入参）。
	Legs []ItineraryLegInput
	// RouteIdx 是本方案用到的航线下标（对应 routePlan.routes）。
	RouteIdx []int
}

// routeKeyOf 是航线的寻址键。
func routeKeyOf(dep, arr string) string { return dep + "\x00" + arr }

// containsStr 判断字符串切片里有没有某个值。
func containsStr(list []string, v string) bool {
	for _, item := range list {
		if item == v {
			return true
		}
	}
	return false
}

// sameOrderOf 判断两个字符串序列是否逐项相同。
func sameOrderOf(a, b []string) bool {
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

// permutationsOf 返回全部排列（顺序固定 ⇒ 同输入两次调用一致）。
//
// 只用于**航线查询计划**（把「调整城市顺序」候选需要的航线先查出来），
// 候选生成本身仍在领域层（internal/suggest 的 GenerateCandidates）。
func permutationsOf(items []string) [][]string {
	if len(items) == 0 {
		return [][]string{{}}
	}
	res := [][]string{}
	for i := range items {
		rest := make([]string, 0, len(items)-1)
		rest = append(rest, items[:i]...)
		rest = append(rest, items[i+1:]...)
		for _, p := range permutationsOf(rest) {
			res = append(res, append([]string{items[i]}, p...))
		}
	}
	return res
}

// shiftDateOf 把 YYYY-MM-DD 日期平移若干天；日期非法时返回 false。
//
// 领域层的 shiftDate 是未导出的（internal/suggest/measure.go），本文件自己算一份
// —— 只用于**查哪些日期**，不参与任何价格或判定口径。
func shiftDateOf(date string, days int) (string, bool) {
	t, err := time.Parse(dateLayout, date)
	if err != nil {
		return "", false
	}
	return t.AddDate(0, 0, days).Format(dateLayout), true
}

// buildComparePlan 把入参方案摊成航线查询计划。
//
// 同一 (dep, arr) 的多个日期合并到一条航线里 ⇒ 请求数更少，
// 且出参的「逐方案覆盖」仍能按航线下标归集。
func buildComparePlan(options []ItineraryOptionInput) (routePlan, []optionPlan) {
	rp := routePlan{idxByKey: map[string]int{}}
	ops := make([]optionPlan, 0, len(options))
	for _, opt := range options {
		op := optionPlan{Label: opt.Label, Legs: opt.Legs}
		for _, leg := range opt.Legs {
			dep := strings.TrimSpace(leg.Dep)
			arr := strings.TrimSpace(leg.Arr)
			idx := rp.add(dep, arr, leg.Date)
			op.RouteIdx = append(op.RouteIdx, idx)
		}
		ops = append(ops, op)
	}
	return rp, ops
}

// transferCityCandidates 是「加中转站」候选的候选中转城市白名单（工具层副本）。
//
// **必须与领域层 internal/suggest/candidates.go 的 transferCityWhitelist 保持一致**：
// 领域层用它生成候选，本文件用它**规划要查哪些航线**（拆段后的 dep→中转城、
// 中转城→arr）。两处不同步 ⇒ 工具层少查航线 ⇒ 对应的加中转站候选会因查不到
// 真实价格被领域层淘汰（PRD §5.3「查不到就淘汰」），表现为该类候选变少。
var transferCityCandidates = []string{
	"北京", "上海", "广州", "深圳", "成都", "重庆", "西安", "昆明", "郑州", "武汉",
}

// buildSuggestPlan 摊出 suggest 的航线查询计划。
//
// 覆盖三类候选需要的航线：
//
//   - 基准行程的航段；
//   - 日期平移（每段日期 ±maxShiftDays）；
//   - 调整城市顺序（中间城市全排列后相邻两城之间的航线）；
//   - 加中转站（把某一段拆成 dep→中转城、中转城→arr，沿用原段日期：过境不过夜）。
//
// 前三类一定在计划里；第四类排在最后 —— 航线预算（maxSuggestRoutes）不够时，
// 先被砍掉的是靠后城市的拆分航线（基准与改序航线不会被砍）。
func buildSuggestPlan(cities, dates []string, maxShift int) routePlan {
	rp := routePlan{idxByKey: map[string]int{}}
	for i := 0; i+1 < len(cities); i++ {
		rp.add(cities[i], cities[i+1], dates[i])
		for d := -maxShift; d <= maxShift; d++ {
			if d == 0 {
				continue
			}
			shifted, ok := shiftDateOf(dates[i], d)
			if !ok {
				continue
			}
			rp.add(cities[i], cities[i+1], shifted)
		}
	}
	middle := cities[1 : len(cities)-1]
	if len(middle) <= maxPermutationCitiesTool {
		for _, perm := range permutationsOf(middle) {
			if sameOrderOf(perm, middle) {
				continue
			}
			stops := make([]string, 0, len(cities))
			stops = append(stops, cities[0])
			stops = append(stops, perm...)
			stops = append(stops, cities[len(cities)-1])
			for i := 0; i+1 < len(stops); i++ {
				date := ""
				if i < len(dates) {
					date = dates[i]
				}
				rp.add(stops[i], stops[i+1], date)
			}
		}
	}
	// 「加中转站」候选需要的拆分航线。
	//
	// 分配顺序「城市优先、航段轮转」：航线预算不够时砍掉靠后城市的拆分航线，
	// 但每个航段都能分到靠前城市的候选（不会只便宜第一段）。
	//
	// 白名单里的城市若已在行程中，领域层不会用它生成候选 ⇒ 不必查。
	inTrip := map[string]bool{}
	for _, c := range cities {
		inTrip[c] = true
	}
	for _, city := range transferCityCandidates {
		if inTrip[city] {
			continue
		}
		for i := 0; i+1 < len(cities); i++ {
			if city == cities[i] || city == cities[i+1] {
				continue
			}
			rp.add(cities[i], city, dates[i])
			rp.add(city, cities[i+1], dates[i])
		}
	}
	if len(rp.routes) > maxSuggestRoutes {
		// 砍掉超出上限的航线（基准航线排在前面，不会被砍）。
		rp.routes = rp.routes[:maxSuggestRoutes]
		rp.truncated = true
		rp.idxByKey = map[string]int{}
		for i, r := range rp.routes {
			rp.idxByKey[routeKeyOf(r.Dep, r.Arr)] = i
		}
	}
	return rp
}

// add 把一条航线（dep, arr）与一个日期并进查询计划，返回航线下标。
func (rp *routePlan) add(dep, arr, date string) int {
	key := routeKeyOf(dep, arr)
	idx, ok := rp.idxByKey[key]
	if !ok {
		idx = len(rp.routes)
		rp.idxByKey[key] = idx
		rp.routes = append(rp.routes, routeQuery{Dep: dep, Arr: arr, AllAirports: true})
	}
	if date != "" && !containsStr(rp.routes[idx].Dates, date) {
		rp.routes[idx].Dates = append(rp.routes[idx].Dates, date)
	}
	return idx
}

// indexBundle 是本次查询的取价索引。
type indexBundle struct {
	// Idx 是领域层价格索引（PriceOption / Judge 的唯一取价来源）。
	Idx suggest.PriceIndex
	// Entries 与 Quotes 逐项对应（与 Idx 的条目同序）。
	Entries []suggest.IndexEntry
	// Quotes 是逐条对应的报价明细（出参的 legs[].quote 用）。
	Quotes []price.Quote
}

// buildIndex 从聚合结果里建价格索引。
//
// 条目按「航线下标 → 渠道 → 报价」的顺序落库 ⇒ 领域层 lowestWhere 的
// 「同价取先出现的那条」与出参侧取到的报价明细是**同一条**，不会出现两套口径。
//
// 条目的 Dep/Arr 用**本次查询用的原始城市串**（不是渠道解析后的城市码）：
// 方案的航段也用原始串寻址 ⇒ 两边必须一致。
func buildIndex(res aggResult, routes []routeQuery) indexBundle {
	entries := make([]suggest.IndexEntry, 0, 32)
	quotes := make([]price.Quote, 0, 32)
	for i, group := range res.Groups {
		if i >= len(routes) {
			break
		}
		route := routes[i]
		for _, cr := range group {
			for _, q := range cr.Quotes {
				e := suggest.IndexEntry{
					Channel:    q.Channel,
					Kind:       q.Kind,
					Date:       q.Date,
					TotalCents: q.TotalCents,
					LegIndex:   0,
					Dep:        route.Dep,
					Arr:        route.Arr,
				}
				if q.TotalDurationMin != nil {
					e.DurationMin = *q.TotalDurationMin
				}
				entries = append(entries, e)
				quotes = append(quotes, q)
			}
		}
	}
	return indexBundle{Idx: suggest.NewPriceIndex(entries), Entries: entries, Quotes: quotes}
}

// lowestOf 取某条航段（dep, arr, date）的最低价报价明细。
//
// 规则与领域层 lowestForLeg 一致：先按航线（dep/arr）匹配，同价取先出现的那条。
func (b indexBundle) lowestOf(dep, arr, date string) (price.Quote, bool) {
	best := -1
	for i := range b.Entries {
		e := b.Entries[i]
		if e.Dep != dep || e.Arr != arr || e.Date != date {
			continue
		}
		if best < 0 || e.TotalCents < b.Entries[best].TotalCents {
			best = i
		}
	}
	if best < 0 {
		return price.Quote{}, false
	}
	return b.Quotes[best], true
}

// pricedOption 是一个方案的取价结果。
type pricedOption struct {
	// Po 是领域层的取价结论（口径以此为准）。
	Po suggest.PricedOption
	// LegQuotes 是逐段命中的报价明细（未命中为 nil）。
	LegQuotes []*price.Quote
	// LegCents 是逐段最低价（分）。
	LegCents []int64
	// LegPriced 是逐段是否命中价格。
	LegPriced []bool
}

// priceOption 给一个方案取价。
//
// 总价 / comparable / 时长是否已知 / 缺价段**一律取领域层 PriceOption 的结论**；
// 本函数只额外取回逐段报价明细（领域层的价格索引里没有明细）。
func priceOption(b indexBundle, opt suggest.Option) pricedOption {
	po := suggest.PriceOption(b.Idx, opt)
	out := pricedOption{
		Po:        po,
		LegQuotes: make([]*price.Quote, len(opt.Legs)),
		LegCents:  make([]int64, len(opt.Legs)),
		LegPriced: make([]bool, len(opt.Legs)),
	}
	for i, leg := range opt.Legs {
		q, ok := b.lowestOf(leg.Dep, leg.Arr, leg.Date)
		if !ok {
			continue
		}
		out.LegQuotes[i] = &q
		out.LegCents[i] = q.TotalCents
		out.LegPriced[i] = true
	}
	return out
}

// optionOf 把领域层的取价结论写回方案（与领域层 priceCandidate 同一写法）。
//
// PriceOption 把总价放在 Price 里、时长放在 Option 里 ⇒ 判定前要把总价搬回
// Option.TotalCents，否则 Judge 算出来的 saving 恒为 0。
func optionOf(po suggest.PricedOption) suggest.Option {
	opt := po.Option
	opt.TotalCents = po.Price.TotalCents
	opt.DurationMin = po.DurationMin
	opt.DurationKnown = po.DurationKnown
	return opt
}

// optionFacts 是一个方案的出参事实（从取价结果归集）。
type optionFacts struct {
	// Label 是方案标签。
	Label string
	// Legs 是取价后的航段（带各段真实时长；未知为 nil）。
	Legs []suggest.Leg
	// TotalCents 是总价（分）。
	TotalCents int64
	// HasPrice 表示总价是否完整（没有缺价段）。
	HasPrice bool
	// Comparable 表示总价能否参与跨渠道比价结论。
	Comparable bool
	// DurationMin 是方案的总时长（分钟）。
	//
	// 取领域层的 Option.DurationMin（当前是「各段飞行时长之和」）：与 PRD §5.1
	// 第 924 行的**门到门**口径不符，属第四批范围（docs/handoff-batch4.md §2.1），
	// 本批照原 spec 收口，不改算法、也不改取值来源。
	DurationMin int
	// DurationKnown 表示时长是否可核验（拿不到真实时刻时为 false）。
	DurationKnown bool
	// TransferDurationMin 是中转时长（分钟）。
	TransferDurationMin int
	// HasTransferDuration 表示中转时长可核验。
	HasTransferDuration bool
	// StopCount 是中转次数（段数 − 1）。
	StopCount int
	// TransferCities 是中转城市。
	TransferCities []string
	// NightsPerCity 是每城停留夜数。
	NightsPerCity map[string]int
	// TotalDays 是行程总天数。
	TotalDays int
	// LegQuotes 是逐段命中的报价明细。
	LegQuotes []*price.Quote
	// LegCents 是逐段最低价（分）。
	LegCents []int64
	// LegPriced 是逐段是否命中价格。
	LegPriced []bool
	// LegsWithoutPrice 是查不到价的段下标。
	LegsWithoutPrice []int
	// PriceStrictCents 是同一渠道覆盖全部段时的总价（分）。
	PriceStrictCents int64
	// HasPriceStrict 表示 PriceStrict 是否可用。
	HasPriceStrict bool
}

// factsOf 从取价结果归集出一个方案的出参事实。
func factsOf(b indexBundle, po pricedOption) optionFacts {
	legs := po.Po.Option.Legs
	metrics := suggest.MeasureLegs(legs)
	f := optionFacts{
		Label:            po.Po.Option.Label,
		Legs:             legs,
		TotalCents:       po.Po.Price.TotalCents,
		HasPrice:         len(po.Po.LegsWithoutPrice) == 0,
		Comparable:       po.Po.Price.Comparable,
		DurationMin:      po.Po.DurationMin,
		DurationKnown:    po.Po.DurationKnown,
		StopCount:        len(legs) - 1,
		TransferCities:   []string{},
		NightsPerCity:    metrics.NightsPerCity,
		TotalDays:        metrics.TotalDays,
		LegQuotes:        po.LegQuotes,
		LegCents:         po.LegCents,
		LegPriced:        po.LegPriced,
		LegsWithoutPrice: po.Po.LegsWithoutPrice,
	}
	if f.NightsPerCity == nil {
		f.NightsPerCity = map[string]int{}
	}
	for _, q := range po.LegQuotes {
		if q == nil {
			continue
		}
		// 报价里的经停城市：首批渠道不提供（飞猪国内响应只给经停次数）⇒ 恒为空数组。
		// 通道级（航段内）中转城市需要渠道暴露 transit 列表后才有值（见交付报告的遗留项）。
		_ = q
	}
	if d, ok := transferDurationOf(po.LegQuotes); ok {
		f.TransferDurationMin = d
		f.HasTransferDuration = true
	}
	if c, ok := strictPriceOf(b, legs); ok {
		f.PriceStrictCents = c
		f.HasPriceStrict = true
	}
	return f
}

// transferDurationOf 算一个方案的中转时长（分钟）。
//
// 口径：报价里的「上一航段落 → 下一航段起飞」之间的停留（PRD §4.5 的
// transferDurationMin）；**多段行程之间的过夜停留不是中转**，不算。
//
// 算不出来时返回 false ⇒ 出参出 null（不许塌成 0，PRD §7.6）：
//   - 该段查不到价；
//   - 报价是航线级聚合价（没有航段明细 ⇒ 不知道有没有中转）；
//   - 报价是单航段但有经停（经停时长上游没给）。
func transferDurationOf(legQuotes []*price.Quote) (int, bool) {
	total := 0
	for _, q := range legQuotes {
		if q == nil {
			return 0, false
		}
		if len(q.Segments) == 0 {
			return 0, false
		}
		if len(q.Segments) == 1 {
			if q.Stops > 0 {
				// 有经停但上游没给经停时长 ⇒ 未知。
				return 0, false
			}
			continue
		}
		for i := 0; i+1 < len(q.Segments); i++ {
			d, ok := minutesBetween(q.Segments[i].ArrTime, q.Segments[i+1].DepTime)
			if !ok || d < 0 {
				return 0, false
			}
			total += d
		}
	}
	return total, true
}

// minutesBetween 算两个起降时刻文本之间的分钟数。
//
// 上游给的是完整时刻（"YYYY-MM-DD HH:MM:SS"）⇒ 直接相减；
// 解析不出来（或格式只有时分、跨天）时返回 false ⇒ 时长按未知处理。
func minutesBetween(from, to string) (int, bool) {
	f, ok := parseFlightMoment(from)
	if !ok {
		return 0, false
	}
	t, ok := parseFlightMoment(to)
	if !ok {
		return 0, false
	}
	return int(t.Sub(f).Minutes()), true
}

// flightMomentLayouts 是上游起降时刻的候选格式。
var flightMomentLayouts = []string{"2006-01-02 15:04:05", "2006-01-02 15:04"}

// parseFlightMoment 解析上游的起降时刻文本。
func parseFlightMoment(raw string) (time.Time, bool) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return time.Time{}, false
	}
	for _, layout := range flightMomentLayouts {
		if t, err := time.Parse(layout, trimmed); err == nil {
			return t, true
		}
	}
	return time.Time{}, false
}

// strictPriceOf 算「同一渠道覆盖全部段」时的总价。
//
// 口径（PRD §4.5）：priceStrict 要求**同一个渠道**能覆盖全部段；
// 没有单一渠道覆盖全部段时为 null（不是 0）。多个渠道都覆盖时取其中最低的
// （与「各段最低价之和」的比价口径一致：比价取最低）。
func strictPriceOf(b indexBundle, legs []suggest.Leg) (int64, bool) {
	if len(legs) == 0 {
		return 0, false
	}
	channels := map[channelid.ID]bool{}
	for _, e := range b.Entries {
		channels[e.Channel] = true
	}
	best := int64(0)
	found := false
	for ch := range channels {
		total := int64(0)
		ok := true
		for _, leg := range legs {
			lowest := int64(-1)
			for _, e := range b.Entries {
				if e.Channel != ch || e.Dep != leg.Dep || e.Arr != leg.Arr || e.Date != leg.Date {
					continue
				}
				if lowest < 0 || e.TotalCents < lowest {
					lowest = e.TotalCents
				}
			}
			if lowest < 0 {
				ok = false
				break
			}
			total += lowest
		}
		if !ok {
			continue
		}
		if !found || total < best {
			best = total
			found = true
		}
	}
	return best, found
}

// optionCoverageOf 归集一个方案的渠道覆盖与缺价段。
//
// 口径：
//
//   - channelsSucceeded：**每一段**都成功的渠道（只成功一段不算覆盖整程）；
//   - channelsFailed：至少有一段失败的渠道；
//   - legsWithoutPrice：查不到价的段下标。
func optionCoverageOf(res aggResult, routeIdx []int, legsWithoutPrice []int) OptionCoverage {
	type stat struct{ ok, failed int }
	stats := map[channelid.ID]*stat{}
	for _, idx := range routeIdx {
		if idx < 0 || idx >= len(res.Groups) {
			continue
		}
		seen := map[channelid.ID]bool{}
		for _, cr := range res.Groups[idx] {
			if seen[cr.ID] {
				continue
			}
			seen[cr.ID] = true
			st := stats[cr.ID]
			if st == nil {
				st = &stat{}
				stats[cr.ID] = st
			}
			switch cr.Status {
			case coverage.StatusSucceeded:
				st.ok++
			case coverage.StatusFailed:
				st.failed++
			}
		}
	}
	succeeded := []string{}
	failed := []string{}
	for id, st := range stats {
		if st.failed > 0 {
			failed = append(failed, id.String())
			continue
		}
		if st.ok == len(routeIdx) && len(routeIdx) > 0 {
			succeeded = append(succeeded, id.String())
		}
	}
	sortStrings(succeeded)
	sortStrings(failed)
	missing := make([]int, 0, len(legsWithoutPrice))
	missing = append(missing, legsWithoutPrice...)
	return OptionCoverage{
		ChannelsSucceeded: succeeded,
		ChannelsFailed:    failed,
		LegsWithoutPrice:  missing,
	}
}

// sortStrings 排序字符串列表（覆盖集合的输出顺序必须稳定）。
func sortStrings(list []string) {
	for i := 1; i < len(list); i++ {
		for j := i; j > 0 && list[j] < list[j-1]; j-- {
			list[j], list[j-1] = list[j-1], list[j]
		}
	}
}

// domesticCountriesOf 推断行程的国家集合。
//
// 领域层（internal/suggest）用 Countries 判 R-7（国家集合不变）与
// 「加中转站」候选能不能生成（isDomestic 要求全为 CN）。
//
// **本仓库没有城市属国数据源** ⇒ 工具层不能凭空写 ["CN"]（那是编造数据）。
// 采用的推断：fliggy_domestic（飞猪国内航班列表）**只服务国内航线**，
// 所以「每一段都被飞猪国内渠道报价过」⇒ 这一程全在国内 ⇒ 国家集合 = ["CN"]；
// 任一段不是国内线（或国内渠道本次没查到价）⇒ 国家集合留空（未知）：
//
//   - R-7：两边都空 ⇒ 集合相同 ⇒ 通过（不误报）；
//   - 「加中转站」候选：isDomestic 为 false ⇒ 不生成 —— 与 PRD §4.6 候选生成规则①
//     一致（国际线的中转城市必须来自渠道返回的 transferCity 列表，首批拿不到）。
//
// 这是**实现层的输入映射**，不是口径改动（领域层没动）；口径若与产品理解不符，
// 已在交付报告里回 PM。
func domesticCountriesOf(legQuotes []*price.Quote) []string {
	if len(legQuotes) == 0 {
		return nil
	}
	for _, q := range legQuotes {
		if q == nil || q.Channel != channelid.FliggyDomestic {
			return nil
		}
	}
	return []string{"CN"}
}

// compareOptions 把取价结果组装成比价结论（PRD §4.5）。
//
// 口径：
//
//   - 总价 = 各段最低价之和（priceMode=sum_of_leg_lowest，是参考价）；
//   - 某段无价 ⇒ 该方案 comparable=false 且列出缺价段，**不让整个调用失败**；
//   - 相对基准的判定（省额 / 时长代价 / 停留夜数 / 顺序变更）一律走领域层 Judge。
func compareOptions(res aggResult, rp routePlan, ops []optionPlan, cfg suggest.Config, baselineIdx int) CompareOptionsData {
	b := buildIndex(res, rp.routes)
	out := CompareOptionsData{
		Options:        []ComparedOption{},
		Recommendation: nil,
	}
	// —— 基准方案先取价（判定要用基准的总价与时长）——
	baselinePo := priceOption(b, suggest.Option{
		Label: ops[baselineIdx].Label,
		Legs:  legsOfInput(ops[baselineIdx].Legs),
	})
	baseline := optionOf(baselinePo.Po)
	baseline.Countries = domesticCountriesOf(baselinePo.LegQuotes)

	best := (*Recommendation)(nil)
	for i, op := range ops {
		label := op.Label
		if label == "" {
			label = defaultOptionLabel(i)
		}
		po := priceOption(b, suggest.Option{Label: label, Legs: legsOfInput(op.Legs)})
		facts := factsOf(b, po)

		extra := optionExtra{
			Origin:        "baseline",
			ChangeSummary: "",
			Coverage:      optionCoverageOf(res, op.RouteIdx, facts.LegsWithoutPrice),
		}
		if i == baselineIdx {
			extra.MeetsConstraints = true
			extra.Violations = []string{}
			out.BaselineLabel = label
		} else {
			sugg, delta := suggest.Judge(cfg, baseline, optionOf(po.Po))
			extra.SavingCents = sugg.SavingCents
			extra.HasSaving = true
			extra.MeetsConstraints = sugg.MeetsConstraints
			extra.Violations = mapViolations(sugg.Violations)
			extra.NeedsUserConfirmation = sugg.NeedsUserConfirmation
			extra.Delta = mapDelta(delta, -sugg.SavingCents)
			extra.CostSummary = mapCostSummary(sugg.Costs)
			if sugg.MeetsConstraints && sugg.SavingCents > 0 {
				cand := &Recommendation{
					Label:       label,
					Saving:      moneyPtr(centsToMoney(sugg.SavingCents)),
					CostSummary: extra.CostSummary,
				}
				if best == nil || sugg.SavingCents > savingCentsOf(best) {
					best = cand
				}
			}
		}
		out.Options = append(out.Options, mapComparedOption(viewOf(label, facts, extra)))
	}
	out.Recommendation = best
	return out
}

// defaultOptionLabel 给没标签的方案一个可区分的名字。
func defaultOptionLabel(i int) string {
	return "方案" + string(rune('A'+i))
}

// savingCentsOf 取推荐里的省额（分）。
func savingCentsOf(r *Recommendation) int64 {
	if r == nil || r.Saving == nil {
		return 0
	}
	return int64(float64(*r.Saving) * 100)
}

// legsOfInput 把入参航段转成领域层的航段。
func legsOfInput(legs []ItineraryLegInput) []suggest.Leg {
	out := make([]suggest.Leg, 0, len(legs))
	for _, l := range legs {
		out = append(out, suggest.Leg{
			Dep:  strings.TrimSpace(l.Dep),
			Arr:  strings.TrimSpace(l.Arr),
			Date: l.Date,
		})
	}
	return out
}

// optionExtra 是组装出参视图时需要的额外信息。
type optionExtra struct {
	// Origin 是候选由哪条规则生成（基准方案是 "baseline"）。
	Origin string
	// ChangeSummary 是人话描述。
	ChangeSummary string
	// CostSummary 是代价说明。
	CostSummary string
	// Coverage 是渠道覆盖与缺价段。
	Coverage OptionCoverage
	// SavingCents 是相对基准省了多少（分）。
	SavingCents int64
	// HasSaving 表示 Saving 是否可用。
	HasSaving bool
	// Delta 是相对基准的变化量（基准自身为 nil）。
	Delta *OptionDelta
	// MeetsConstraints 表示是否满足全部硬约束。
	MeetsConstraints bool
	// Violations 是未满足的规则。
	Violations []string
	// NeedsUserConfirmation 表示需要用户确认才可采纳（R-10）。
	NeedsUserConfirmation bool
}

// viewOf 把出参事实与附加信息组装成出参视图。
func viewOf(label string, f optionFacts, extra optionExtra) optionView {
	prices := make([]legPrice, 0, len(f.Legs))
	for i := range f.Legs {
		lp := legPrice{Cents: f.LegCents[i], Found: f.LegPriced[i]}
		if i < len(f.LegQuotes) {
			lp.Quote = f.LegQuotes[i]
		}
		prices = append(prices, lp)
	}
	quotes := make([]Quote, 0, len(f.LegQuotes))
	for _, q := range f.LegQuotes {
		if q == nil {
			continue
		}
		quotes = append(quotes, mapQuote(*q))
	}
	violations := extra.Violations
	if violations == nil {
		violations = []string{}
	}
	return optionView{
		Label:                 label,
		Origin:                extra.Origin,
		ChangeSummary:         extra.ChangeSummary,
		Legs:                  mapLegs(f.Legs, prices),
		TotalCents:            f.TotalCents,
		HasPrice:              f.HasPrice,
		PriceMode:             suggest.PriceModeSumOfLegLowest,
		PriceStrictCents:      f.PriceStrictCents,
		HasPriceStrict:        f.HasPriceStrict,
		DurationMin:           f.DurationMin,
		DurationKnown:         f.DurationKnown,
		TransferDurationMin:   f.TransferDurationMin,
		HasTransferDuration:   f.HasTransferDuration,
		StopCount:             f.StopCount,
		TransferCities:        f.TransferCities,
		NightsPerCity:         f.NightsPerCity,
		TotalDays:             f.TotalDays,
		Coverage:              extra.Coverage,
		Comparable:            f.Comparable,
		SavingCents:           extra.SavingCents,
		HasSaving:             extra.HasSaving,
		Delta:                 extra.Delta,
		MeetsConstraints:      extra.MeetsConstraints,
		Violations:            violations,
		NeedsUserConfirmation: extra.NeedsUserConfirmation,
		Quotes:                quotes,
	}
}

// suggestVariants 把取价结果组装成候选建议（PRD §4.6）。
//
// 候选生成与判定**一律走领域层**（internal/suggest）：
// GenerateCandidates 负责生成三类候选、取价、判定与排序；
// 本函数只负责把候选取价、映射成对外结构。
func suggestVariants(res aggResult, rp routePlan, cities, dates []string, cfg suggest.Config, anchorLabel string) SuggestVariantsData {
	b := buildIndex(res, rp.routes)
	out := SuggestVariantsData{Options: []SuggestedVariant{}}

	baselineOpt := suggest.Option{
		Label: anchorLabel,
		Legs:  legsOfCities(cities, dates),
	}
	baselinePo := priceOption(b, baselineOpt)
	baseline := optionOf(baselinePo.Po)
	baseline.Countries = domesticCountriesOf(baselinePo.LegQuotes)

	suggestions := suggest.GenerateCandidates(cfg, baseline, b.Idx)

	best := (*Recommendation)(nil)
	for _, s := range suggestions {
		candOpt := suggest.Option{
			Label:         s.Label,
			Legs:          s.Legs,
			Countries:     baseline.Countries,
			Origin:        s.Origin,
			ChangeSummary: s.ChangeSummary,
		}
		po := priceOption(b, candOpt)
		facts := factsOf(b, po)
		extra := optionExtra{
			Origin:                s.Origin,
			ChangeSummary:         s.ChangeSummary,
			CostSummary:           mapCostSummary(s.Costs),
			Coverage:              optionCoverageOf(res, routeIdxOfLegs(rp, s.Legs), facts.LegsWithoutPrice),
			SavingCents:           s.SavingCents,
			HasSaving:             true,
			Delta:                 mapDelta(s.Delta, -s.SavingCents),
			MeetsConstraints:      s.MeetsConstraints,
			Violations:            mapViolations(s.Violations),
			NeedsUserConfirmation: s.NeedsUserConfirmation,
		}
		if s.MeetsConstraints && s.SavingCents > 0 {
			cand := &Recommendation{
				Label:       s.Label,
				Saving:      moneyPtr(centsToMoney(s.SavingCents)),
				CostSummary: extra.CostSummary,
			}
			if best == nil || s.SavingCents > savingCentsOf(best) {
				best = cand
			}
		}
		out.Options = append(out.Options, mapSuggestedVariant(viewOf(s.Label, facts, extra)))
	}
	out.Recommendation = best
	return out
}

// legsOfCities 按城市序列与日期序列拼出基准行程的航段。
func legsOfCities(cities, dates []string) []suggest.Leg {
	out := make([]suggest.Leg, 0, len(cities)-1)
	for i := 0; i+1 < len(cities); i++ {
		date := ""
		if i < len(dates) {
			date = dates[i]
		}
		out = append(out, suggest.Leg{Dep: cities[i], Arr: cities[i+1], Date: date})
	}
	return out
}

// routeIdxOfLegs 取一个方案的航段用到的航线下标（去重、保持顺序）。
func routeIdxOfLegs(rp routePlan, legs []suggest.Leg) []int {
	out := []int{}
	seen := map[int]bool{}
	for _, leg := range legs {
		idx, ok := rp.idxByKey[routeKeyOf(leg.Dep, leg.Arr)]
		if !ok || seen[idx] {
			continue
		}
		seen[idx] = true
		out = append(out, idx)
	}
	return out
}
