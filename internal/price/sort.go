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
func Cheapest(offers []Offer) *Offer {
	return selectBest(offers, true)
}

// CheapestAny 取列表里价格最低的一条（任何 kind 都算）。
//
// 用途是显式暴露「更低但口径/粒度不可比」的价：不可比不等于可以藏起来
// （PRD §3.2 第 4 条 / AC-1.7）。最低价相同时按同样的三键定序。
func CheapestAny(offers []Offer) *Offer {
	return selectBest(offers, false)
}

// selectBest 是 Cheapest 与 CheapestAny 唯一的实现：
//
//   - 同一份报价数据（同一个 offers 切片）；
//   - 同一套 comparability 规则（QuoteComparable，与 BasisComparable 共用 Comparable 公式）；
//   - 同一套排序键（CompareOffer 的三键）。
//
// 两者不允许各算一遍（PRD §3.2 / AC-1.7）。
func selectBest(offers []Offer, requireComparable bool) *Offer {
	var best *Offer
	for i := range offers {
		o := offers[i]
		if requireComparable && !QuoteComparable(o.Quote) {
			continue
		}
		if best == nil || CompareOffer(o, *best) < 0 {
			picked := o
			best = &picked
		}
	}
	return best
}
