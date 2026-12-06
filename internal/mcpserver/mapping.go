package mcpserver

// 本文件是**出参映射层**：领域层对象 → 对外 DTO 的逐字段搬运。
//
// 口径纪律：
//
//   - 金额一律「内部整数分 → 对外元」（PRD §3.2）；
//   - 「未知」一律出 null，**不许塌成 0**（PRD §7.6 / AC-9.7）：
//     时长未知的字段是 null；**已知 0 是合法值**（delta.durationMin=0 表示
//     「调顺序不增加总时长」），必须原样保留，不得改写成 null；
//   - 逐段（option 的 leg）**不得**出现 durationMin（PRD §7.6）：
//     逐航段时长已由报价的 segments[].durationMin 表达；
//   - 价格口径（kind / priceBasis / comparable / note）由 internal/price 判定，
//     本层只搬运，不重算。

import (
	"strconv"
	"strings"
	"time"

	"flight-mcp/internal/price"
	"flight-mcp/internal/suggest"
)

// centsToMoney 把整数分换算成对外的「元」（固定两位小数）。
func centsToMoney(cents int64) Money {
	return Money(float64(cents) / 100)
}

// moneyPtr 取金额的指针（出参里「有值 / 无值」要能分开）。
func moneyPtr(m Money) *Money {
	return &m
}

// intPtr 取整数的指针。
func intPtr(v int) *int {
	return &v
}

// mapPassenger 把乘客构成映射成对外结构。
func mapPassenger(p price.Passenger) Passenger {
	return Passenger{Adult: p.Adult, Child: p.Child, Infant: p.Infant}
}

// mapRoute 把航线信息映射成对外结构。
func mapRoute(r price.Route) Route {
	return Route{
		DepCity:    r.DepCity,
		DepCode:    r.DepCode,
		DepAirport: r.DepAirport,
		ArrCity:    r.ArrCity,
		ArrCode:    r.ArrCode,
		ArrAirport: r.ArrAirport,
	}
}

// mapSegment 把航段明细映射成对外结构。
//
// DurationMin 直接照抄指针：拿不到该航段真实时刻就是 null，**不写 0**
// （PRD §3.2 / §7.6）；已知 0 是合法值，原样保留。
func mapSegment(s price.Segment) Segment {
	out := Segment{
		FlightNo:    s.FlightNo,
		DepAirport:  s.DepAirport,
		DepTerminal: s.DepTerminal,
		DepTime:     s.DepTime,
		ArrAirport:  s.ArrAirport,
		ArrTerminal: s.ArrTerminal,
		ArrTime:     s.ArrTime,
		Aircraft:    s.Aircraft,
		Stops:       s.Stops,
	}
	if s.DurationMin != nil {
		out.DurationMin = intPtr(*s.DurationMin)
	}
	return out
}

// mapQuote 把内部报价映射成对外 Quote。
//
// comparable 由 internal/price 的唯一公式判定（PRD §3.2），本层不重算。
func mapQuote(q price.Quote) Quote {
	out := Quote{
		Channel:             q.Channel.String(),
		ChannelLabel:        q.ChannelLabel,
		Kind:                string(q.Kind),
		DetailLevel:         string(q.DetailLevel),
		PriceBasis:          string(q.PriceBasis),
		Comparable:          price.QuoteComparable(q),
		Note:                q.Note,
		Route:               mapRoute(q.Route),
		Date:                q.Date,
		TotalPrice:          centsToMoney(q.TotalCents),
		Price:               centsToMoney(q.FareCents),
		Tax:                 centsToMoney(q.TaxCents),
		PriceBreakdownKnown: q.PriceBreakdownKnown,
		Currency:            q.Currency,
		Passenger:           mapPassenger(q.Passenger),
		FlightNo:            q.FlightNo,
		Stops:               q.Stops,
		TransferCities:      []string{},
		Segments:            []Segment{},
		Bookable:            q.Bookable,
		Stale:               q.Stale,
		ObservedAt:          q.ObservedAt.Format(time.RFC3339),
	}
	if q.Cabin != "" {
		cabin := q.Cabin
		out.Cabin = &cabin
	}
	// 航司舱位基准价：只作展示，不作对外 totalPrice、不参与排序（AC-2.3）。
	if q.HasBuildPrice {
		out.BuildPrice = moneyPtr(centsToMoney(q.BuildPriceCents))
	}
	// 折扣原文：上游口径判不准就不给语义，只在能转成数字时给出（PRD §3.3）。
	if q.Discount != "" {
		if v, err := strconv.ParseFloat(strings.TrimSpace(q.Discount), 64); err == nil {
			out.Discount = &v
		}
	}
	// 总时长：直接照抄报价里的总时长。
	//
	// 拿不到时刻 ⇒ nil ⇒ 序列化成 null（不许塌成 0，PRD §7.6）。
	// 口径说明：渠道层给的是「该航段 dep→arr 的时长」，多段行程的方案级总时长
	// 取领域层的 Option.DurationMin（当前是各段飞行时长之和）—— 与 PRD §5.1
	// 第 924 行的门到门口径的偏差属第四批范围（docs/handoff-batch4.md §2.1）。
	if q.TotalDurationMin != nil {
		out.TotalDurationMin = intPtr(*q.TotalDurationMin)
	}
	for _, s := range q.Segments {
		out.Segments = append(out.Segments, mapSegment(s))
	}
	return out
}

// mapViolations 把未满足的规则映射成对外字符串列表。
func mapViolations(list []suggest.Violation) []string {
	out := make([]string, 0, len(list))
	for _, v := range list {
		out = append(out, v.Rule+": "+v.Detail)
	}
	return out
}

// mapCostSummary 把代价说明拼成一句话。
func mapCostSummary(list []suggest.Cost) string {
	parts := make([]string, 0, len(list))
	for _, c := range list {
		parts = append(parts, c.Detail)
	}
	return strings.Join(parts, "；")
}

// mapDelta 把领域层的变化量映射成对外 delta。
//
// DurationMin 直接照抄指针：**已知的 0 必须保持 0**（「调顺序不增加总时长」），
// 只有未知才是 null（PRD §7.6 / AC-9.7）。
func mapDelta(d suggest.Delta, priceDeltaCents int64) *OptionDelta {
	out := &OptionDelta{
		Price:         moneyPtr(centsToMoney(priceDeltaCents)),
		DurationMin:   d.DurationMin,
		NightsPerCity: d.NightsPerCity,
		TotalDays:     d.TotalDays,
		OrderChanged:  d.OrderChanged,
	}
	if out.NightsPerCity == nil {
		out.NightsPerCity = map[string]int{}
	}
	return out
}

// legPrice 是某一段的取价结果（供出参回填用）。
type legPrice struct {
	// Quote 是命中的报价明细；查不到价时为 nil。
	Quote *price.Quote
	// Cents 是该段的最低价（分）；查不到价时无意义。
	Cents int64
	// Found 表示该段是否查到了价。
	Found bool
}

// mapLegs 把领域层的航段 + 该段报价映射成对外逐段出参。
//
// 硬约束：逐段**不得**出现 durationMin（PRD §7.6）—— 逐航段时长已由报价的
// segments[].durationMin 表达。
func mapLegs(legs []suggest.Leg, prices []legPrice) []ItineraryLeg {
	out := make([]ItineraryLeg, 0, len(legs))
	for i, leg := range legs {
		dto := ItineraryLeg{Dep: leg.Dep, Arr: leg.Arr, Date: leg.Date}
		if i < len(prices) && prices[i].Found && prices[i].Quote != nil {
			dto.Priced = true
			dto.TotalPrice = moneyPtr(centsToMoney(prices[i].Cents))
			q := mapQuote(*prices[i].Quote)
			dto.Quote = &q
		}
		out = append(out, dto)
	}
	return out
}

// optionView 是一个已取价方案的出参视图（compare 与 suggest 共用同一套口径）。
type optionView struct {
	// Label 是方案标签。
	Label string
	// Origin 是候选由哪条规则生成（add_transfer / reorder / date_shift）；
	// 基准方案是 "baseline"。
	Origin string
	// ChangeSummary 是人话描述。
	ChangeSummary string
	// Legs 是逐段出参。
	Legs []ItineraryLeg
	// TotalCents 是总价（分）。
	TotalCents int64
	// HasPrice 表示总价是否完整（有段查不到价时为 false）。
	HasPrice bool
	// PriceMode 是取价模式。
	PriceMode string
	// PriceStrictCents 是同一渠道覆盖全部段时的总价（分）。
	PriceStrictCents int64
	// HasPriceStrict 表示 PriceStrict 是否可用。
	HasPriceStrict bool
	// DurationMin 是方案的总时长（分钟）。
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
	// Coverage 是渠道覆盖与缺价段。
	Coverage OptionCoverage
	// Comparable 表示总价能否参与跨渠道比价结论。
	Comparable bool
	// SavingCents 是相对基准省了多少（分）。
	SavingCents int64
	// HasSaving 表示 Saving 是否可用。
	HasSaving bool
	// Delta 是相对基准的变化量；基准自身为 nil。
	Delta *OptionDelta
	// MeetsConstraints 表示是否满足全部硬约束。
	MeetsConstraints bool
	// Violations 是未满足的规则。
	Violations []string
	// NeedsUserConfirmation 表示需要用户确认才可采纳（R-10）。
	NeedsUserConfirmation bool
	// Quotes 是本方案各段命中的报价明细。
	Quotes []Quote
}

// mapComparedOption 把出参视图映射成 compare 的方案结构。
func mapComparedOption(v optionView) ComparedOption {
	out := ComparedOption{
		Label:            v.Label,
		Legs:             v.Legs,
		PriceMode:        v.PriceMode,
		TotalDurationMin: nil,
		DurationKnown:    v.DurationKnown,
		StopCount:        v.StopCount,
		TransferCities:   v.TransferCities,
		NightsPerCity:    v.NightsPerCity,
		TotalDays:        v.TotalDays,
		Coverage:         v.Coverage,
		Comparable:       v.Comparable,
		Delta:            v.Delta,
		MeetsConstraints: v.MeetsConstraints,
		Violations:       v.Violations,
		Quotes:           v.Quotes,
		// NeedsUserConfirmation 对外字段名按 PRD §5.3 / AC-8.9：needsUserConfirm。
		NeedsUserConfirmation: v.NeedsUserConfirmation,
	}
	if out.TransferCities == nil {
		out.TransferCities = []string{}
	}
	if out.NightsPerCity == nil {
		out.NightsPerCity = map[string]int{}
	}
	if out.Violations == nil {
		out.Violations = []string{}
	}
	if out.Quotes == nil {
		out.Quotes = []Quote{}
	}
	// 总价：有段查不到价时不宣称总价（null），不塌成 0。
	if v.HasPrice {
		out.TotalPrice = moneyPtr(centsToMoney(v.TotalCents))
	}
	if v.HasPriceStrict {
		out.PriceStrict = moneyPtr(centsToMoney(v.PriceStrictCents))
	}
	// 时长：拿不到真实时刻就是 null（不许写 0，也不许用「值是不是 0」反推未知）。
	if v.DurationKnown {
		out.TotalDurationMin = intPtr(v.DurationMin)
	}
	if v.HasTransferDuration {
		out.TransferDurationMin = intPtr(v.TransferDurationMin)
	}
	if v.HasSaving {
		out.Saving = moneyPtr(centsToMoney(v.SavingCents))
	}
	return out
}

// mapSuggestedVariant 把出参视图映射成 suggest 的候选结构。
func mapSuggestedVariant(v optionView) SuggestedVariant {
	out := SuggestedVariant{
		Label:            v.Label,
		Origin:           v.Origin,
		ChangeSummary:    v.ChangeSummary,
		Legs:             v.Legs,
		PriceMode:        v.PriceMode,
		TotalDurationMin: nil,
		DurationKnown:    v.DurationKnown,
		StopCount:        v.StopCount,
		TransferCities:   v.TransferCities,
		NightsPerCity:    v.NightsPerCity,
		TotalDays:        v.TotalDays,
		Coverage:         v.Coverage,
		Comparable:       v.Comparable,
		Delta:            v.Delta,
		MeetsConstraints: v.MeetsConstraints,
		Violations:       v.Violations,
		// NeedsUserConfirmation 对外字段名按 PRD §5.3 / AC-8.9：needsUserConfirm。
		NeedsUserConfirmation: v.NeedsUserConfirmation,
	}
	if out.TransferCities == nil {
		out.TransferCities = []string{}
	}
	if out.NightsPerCity == nil {
		out.NightsPerCity = map[string]int{}
	}
	if out.Violations == nil {
		out.Violations = []string{}
	}
	if v.HasPrice {
		out.TotalPrice = moneyPtr(centsToMoney(v.TotalCents))
	}
	if v.HasPriceStrict {
		out.PriceStrict = moneyPtr(centsToMoney(v.PriceStrictCents))
	}
	if v.DurationKnown {
		out.TotalDurationMin = intPtr(v.DurationMin)
	}
	if v.HasTransferDuration {
		out.TransferDurationMin = intPtr(v.TransferDurationMin)
	}
	if v.HasSaving {
		out.Saving = moneyPtr(centsToMoney(v.SavingCents))
	}
	return out
}
