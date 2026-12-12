package price

import (
	"sort"
	"strings"

	"flight-mcp/internal/channelid"
)

// Offer 是一条带渠道标识的报价。
//
// Step 1 在 price 包内自建这个结构，**不** import internal/channel：
// internal/channel 依赖 internal/price（渠道标签与口径取自本包的唯一常量表），
// 反向 import 会形成循环依赖。
type Offer struct {
	// Channel 是报价来源渠道；为空时回退到 Quote.Channel。
	Channel channelid.ID
	// Quote 是归一化后的报价（金额为整数分）。
	Quote Quote
}

// channelOf 返回报价的渠道标识：优先 Offer.Channel，缺省回退到 Quote.Channel。
func (o Offer) channelOf() channelid.ID {
	if o.Channel != "" {
		return o.Channel
	}
	return o.Quote.Channel
}

// CompareOffer 实现 PRD §4.1 的三键排序：
//
//	totalPrice 升序 → totalDurationMin 升序（nil 排最后）→ channel 字典序
//
// 第三键保证结果稳定可测（AC-1.2）：同一份输入永远得到同一个顺序。
func CompareOffer(a, b Offer) int {
	if a.Quote.TotalCents != b.Quote.TotalCents {
		if a.Quote.TotalCents < b.Quote.TotalCents {
			return -1
		}
		return 1
	}
	ad, bd := a.Quote.TotalDurationMin, b.Quote.TotalDurationMin
	switch {
	case ad == nil && bd == nil:
		// 两边都没有时长：交给第三键。
	case ad == nil:
		// 时长缺失排最后。
		return 1
	case bd == nil:
		return -1
	case *ad != *bd:
		if *ad < *bd {
			return -1
		}
		return 1
	}
	return strings.Compare(a.channelOf().String(), b.channelOf().String())
}

// SortOffers 按三键排序并返回新切片（不改动入参）。
//
// 排序是稳定的：三个键全都相同时保持原有相对顺序。
func SortOffers(offers []Offer) []Offer {
	out := make([]Offer, len(offers))
	copy(out, offers)
	sort.SliceStable(out, func(i, j int) bool {
		return CompareOffer(out[i], out[j]) < 0
	})
	return out
}

// Cheapest 只在 comparable == true 的报价里选 totalPrice 最小者。
//
// 可比子集为空时返回 nil（PRD §3.2 第 2 条：不可比的报价不参与 cheapest 结论）。
// 由于 comparable 的公式要求 kind == flight_detail，可比集内部天然同 kind，
// 不会出现 route_min 与 flight_detail 混进同一个「最便宜」结论（AC-2.10）。
//
// ⚠️ **同口径分组**（PRD v1.18 / §3.4 前提 2，owner 2026-12-12 裁「方案 B」）：
// comparable 的公式第二条件是「**口径已确证**」（`priceBasis != tax_unknown`），
// 它**不再保证**可比集内部的税口径一致 ⇒ **只在同一 `priceBasis` 的报价子集内选**，
// 不同税口径的报价**不得放进同一个「最便宜」结论**。
//
// 一次查询里出现多个口径组时（首批不会：三条国内渠道全是 `tax_excluded`；
// 二期国际两渠道是 `tax_included`）⇒ 取**条数最多**的那一组，
// **并列时取 `priceBasis` 字典序小的那一组**（保证结果确定、可测）。
// 其余组的报价**照常出现在列表里**（不藏起来），只是不进 cheapest。
func Cheapest(offers []Offer) *Offer {
	basis, ok := dominantBasis(offers)
	if !ok {
		return nil
	}
	return selectBest(offers, true, basis)
}

// CheapestAny 取列表里价格最低的一条（任何 kind 都算）。
//
// 用途是显式暴露「更低但口径/粒度不可比」的价：不可比不等于可以藏起来
// （PRD §3.2 第 4 条 / AC-1.7）。最低价相同时按同样的三键定序。
//
// ⚠️ **它不分组**：它的用途就是「把更低的那个价显式摆出来」⇒ 取的是**整个列表**的最低价
// （含不可比的），并由 `kind` 与 `note` 说明它的口径。
func CheapestAny(offers []Offer) *Offer {
	return selectBest(offers, false, "")
}

// dominantBasis 选出本次比较所用的**主导口径组**：comparable 报价里
// `priceBasis` 相同、条数最多的那一组。
//
// 条数相同时取 `priceBasis` 字典序小的（确定性 —— map 迭代顺序随机，不能靠它定序）。
// 没有可比报价时返回 ("", false)。
func dominantBasis(offers []Offer) (PriceBasis, bool) {
	counts := make(map[PriceBasis]int)
	for i := range offers {
		o := offers[i]
		if !QuoteComparable(o.Quote) {
			continue
		}
		counts[o.Quote.PriceBasis]++
	}
	best := PriceBasis("")
	bestN := 0
	for basis, n := range counts {
		if n > bestN || (n == bestN && (best == "" || basis < best)) {
			best, bestN = basis, n
		}
	}
	return best, bestN > 0
}

// selectBest 是 Cheapest 与 CheapestAny 唯一的实现：
//
//   - 同一份报价数据（同一个 offers 切片）；
//   - 同一套 comparability 规则（QuoteComparable，与 BasisComparable 共用 Comparable 公式）；
//   - 同一套排序键（CompareOffer 的三键）。
//
// 两者不允许各算一遍（PRD §3.2 / AC-1.7）。
//
// basisFilter 非空时，只在 `priceBasis == basisFilter` 的报价里选
// —— 这是 Cheapest 的**同口径分组**（PRD §3.4 前提 2）；CheapestAny 传空串（不分组）。
func selectBest(offers []Offer, requireComparable bool, basisFilter PriceBasis) *Offer {
	var best *Offer
	for i := range offers {
		o := offers[i]
		if requireComparable && !QuoteComparable(o.Quote) {
			continue
		}
		if basisFilter != "" && o.Quote.PriceBasis != basisFilter {
			continue
		}
		if best == nil || CompareOffer(o, *best) < 0 {
			picked := o
			best = &picked
		}
	}
	return best
}
