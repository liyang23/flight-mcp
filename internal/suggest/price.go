package suggest

import "flight-mcp/internal/price"

// PriceModeSumOfLegLowest 是取价模式：各段最低价之和（PRD §4.5）。
//
// 它是**参考价**，不是一张联程票的到手价；对外输出必须带上这个标记。
const PriceModeSumOfLegLowest = "sum_of_leg_lowest"

// NewPriceIndex 用价格条目构造价格索引。
//
// 索引是建议层唯一的取价来源（不变式 I-1）：查不到就丢弃，绝不自造价格。
// 构造时复制一份条目，调用方后续改不动索引内部。
func NewPriceIndex(entries []IndexEntry) PriceIndex {
	out := make([]IndexEntry, len(entries))
	copy(out, entries)
	return PriceIndex{entries: out}
}

// Entries 返回索引里的全部条目（副本，顺序与构造时一致）。
func (p PriceIndex) Entries() []IndexEntry {
	out := make([]IndexEntry, len(p.entries))
	copy(out, p.entries)
	return out
}

// PriceOption 给一个候选方案取价。
//
// 取价模式恒为 sum_of_leg_lowest：每一段取「同一段、同一日期」在索引里
// 的最低价，累加得总价。某段在索引里查不到价时：
//
//   - 该段下标进 LegsWithoutPrice；
//   - Price.TotalCents 只累加查得到的段（**不是**完整总价）；
//   - Price.Comparable 为 false（调用方据此把该方案当缺价处理，不得对外宣称总价）。
//
// 取价同时回填各段时长与总时长，并推导 DurationKnown（PRD §4.5）：
// 时长只有在**每一段**都命中了带真实时长的索引条目时才算已知。
//
// Comparable 恒按 PRD §3.2 的公式判定：comparable = (kind == flight_detail && priceBasis != tax_unknown)
// （PRD v1.18：第二条件由「必须含税」改为「口径已确证」）。
// 口径取自渠道常量表（internal/price），本包不另写一份。
//
// ⚠️ **同口径约束**（PRD §3.4 前提 2）：本方案的各段可能取自不同渠道，
// 而不同渠道可能是不同税口径 ⇒ **混口径的段拼在一起 ⇒ 总价不可比**（见 priceLegs）。
func PriceOption(idx PriceIndex, opt Option) PricedOption {
	out := PricedOption{
		Option: opt,
		Price:  OptionPrice{PriceMode: PriceModeSumOfLegLowest},
	}
	if len(opt.Legs) == 0 {
		out.Price.Comparable = false
		return out
	}
	// 复制一份航段：取价要回填时长，不能改到调用方的切片里。
	out.Legs = make([]Leg, len(opt.Legs))
	copy(out.Legs, opt.Legs)

	p := priceLegs(idx, out.Legs)
	out.Price.TotalCents = p.TotalCents
	out.Price.Comparable = len(p.Missing) == 0 && p.Comparable
	out.LegsWithoutPrice = p.Missing
	out.DurationMin = p.DurationMin
	out.DurationKnown = p.DurationKnown
	return out
}

// legPricing 是一组航段的取价结果。
type legPricing struct {
	// TotalCents 是查得到的段的总价（分）。
	TotalCents int64
	// DurationMin 是查得到的段的总时长（分钟）。
	DurationMin int
	// Comparable 表示查得到的每一段都可比（PRD §3.2 的公式），
	// **且各段的税口径一致**（PRD §3.4 前提 2 的同口径约束）。
	Comparable bool
	// DurationKnown 表示时长可核验：每一段都命中了带真实时长的条目，
	// 且中转段的停留时长算得出来（PRD §4.5 / §5.5）。
	DurationKnown bool
	// Missing 是查不到价的段下标（从 0 开始）。
	Missing []int
}

// priceLegs 逐段取价：回填各段时长、累加总价与总时长。
//
// 查不到价的段进 Missing（PriceOption 据此把该方案当缺价处理），
// 时长不可核验时 DurationKnown=false——本层不拿 0 顶替未知（PRD §7.6）：
// 索引条目没有真实时长（DurationMin ≤ 0）时，该段的时长是**未知**（nil），
// 不是「0 分钟」，更不许把 0 原样带进出参层。
func priceLegs(idx PriceIndex, legs []Leg) legPricing {
	p := legPricing{Comparable: true, DurationKnown: true}
	// basis 是本方案各段的价格口径（PRD §3.4 前提 2 的**同口径**约束）。
	// 各段可能取自**不同渠道**（索引里有多个渠道的条目），而不同渠道可能是不同税口径
	// ⇒ 混口径的段拼在一起会得出一个「混合总价」⇒ 不可比。
	basis := price.PriceBasis("")
	for i := range legs {
		entry, ok := idx.lowestForLeg(legs[i].Dep, legs[i].Arr, legs[i].Date, i)
		if !ok {
			p.Missing = append(p.Missing, i)
			p.Comparable = false
			p.DurationKnown = false
			continue
		}
		p.TotalCents += entry.TotalCents
		if !entryComparable(entry) {
			p.Comparable = false
		} else if b, ok := entryBasis(entry); ok {
			if basis == "" {
				basis = b
			} else if b != basis {
				// ⚠️ 两段的口径不同 ⇒ 总价是「混合口径」的 ⇒ 不得对外宣称该总价可比。
				p.Comparable = false
			}
		}
		if entry.DurationMin <= 0 {
			// 这条报价没有真实时长 ⇒ 该段时长未知（nil），不是「0 分钟」。
			legs[i].DurationMin = nil
			p.DurationKnown = false
			continue
		}
		d := entry.DurationMin
		legs[i].DurationMin = &d
		p.DurationMin += d
	}
	if !fillTransferLayovers(idx, legs) {
		p.DurationKnown = false
	}
	if !p.DurationKnown {
		// 总时长不可核验时不给「半个数」：0 = 无时长信息（不进对外出参）。
		p.DurationMin = 0
	}
	return p
}

// fillTransferLayovers 补齐中转段的停留时长。
//
// 中转时长 = 拆分两段的时长之和 − 直飞那一段的时长，三者都来自价格索引：
// 直飞那条也是索引里的一条航线级条目（同一 dep/arr/date）。
// 算不出来（直飞条目缺失 / 段数不成对 / 时长为 0）时返回 false：
// 中转时长不可核验 ⇒ 时长代价不可核验（PRD §5.4 / §5.5）。
func fillTransferLayovers(idx PriceIndex, legs []Leg) bool {
	ok := true
	for i := range legs {
		if len(legs[i].TransferCities) == 0 {
			continue
		}
		if i+1 >= len(legs) {
			ok = false
			continue
		}
		layover, derivable := idx.transferLayover(legs[i], legs[i+1])
		if !derivable {
			ok = false
			continue
		}
		legs[i].LayoverMin = layover
	}
	return ok
}

// transferLayover 算一对拆分段的停留时长：两段之和 − 直飞那一段。
//
// 直飞那条按航线寻址（段号传 -1 ⇒ 只认写了 Dep/Arr 的航线级条目）。
func (p PriceIndex) transferLayover(first, second Leg) (int, bool) {
	direct, ok := p.lowestForLeg(first.Dep, second.Arr, first.Date, -1)
	if !ok || direct.DurationMin <= 0 {
		return 0, false
	}
	if first.DurationMin == nil || second.DurationMin == nil {
		return 0, false
	}
	if *first.DurationMin <= 0 || *second.DurationMin <= 0 {
		return 0, false
	}
	layover := *first.DurationMin + *second.DurationMin - direct.DurationMin
	if layover <= 0 {
		return 0, false
	}
	return layover, true
}

// lowestForLeg 取一条航段在索引里的最低价条目。
//
// 寻址分两路（PRD §4.6 候选生成规则 ① 的落地）：
//
//  1. 航线级条目（写了 Dep/Arr）按 (dep, arr, date) 匹配——加中转站候选把一段
//     拆成两段，拆出来的段在索引里没有自己的段号，只能靠航线定位；
//  2. 段级条目（没写 Dep/Arr）按 (LegIndex, date) 匹配。
//
// 航线级条目优先；两路都没命中才算查不到价。
// 同价时取先出现的那条（顺序即确定性），保证同输入两次调用结果一致。
func (p PriceIndex) lowestForLeg(dep, arr, date string, legIndex int) (IndexEntry, bool) {
	if e, ok := p.lowestWhere(func(x IndexEntry) bool {
		return x.Dep != "" && x.Arr != "" && x.Dep == dep && x.Arr == arr && x.Date == date
	}); ok {
		return e, true
	}
	return p.lowestWhere(func(x IndexEntry) bool {
		return x.Dep == "" && x.Arr == "" && x.LegIndex == legIndex && x.Date == date
	})
}

// lowestWhere 返回满足条件的最低价条目（同价取先出现的那条）。
func (p PriceIndex) lowestWhere(match func(IndexEntry) bool) (IndexEntry, bool) {
	var best IndexEntry
	found := false
	for _, e := range p.entries {
		if !match(e) {
			continue
		}
		if !found || e.TotalCents < best.TotalCents {
			best, found = e, true
		}
	}
	return best, found
}

// entryComparable 按 PRD §3.2 的公式判定一条价格条目是否可比。
//
// priceBasis 取自渠道常量表（每渠道一个常量）；未知渠道一律不可比。
func entryComparable(e IndexEntry) bool {
	basis, ok := entryBasis(e)
	if !ok {
		return false
	}
	return price.EvaluateComparable(e.Kind, basis)
}

// entryBasis 取该索引条目所属渠道的**价格口径**（口径来自 internal/price 的唯一常量表）。
//
// 渠道不在常量表里时返回 ("", false) —— 该条目**不可比**。
func entryBasis(e IndexEntry) (price.PriceBasis, bool) {
	b, ok := price.BasisOf(e.Channel)
	if !ok {
		return "", false
	}
	return b.PriceBasis, true
}
