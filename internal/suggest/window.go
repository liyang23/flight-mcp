package suggest

import (
	"fmt"
	"sort"
	"time"

	"flight-mcp/internal/apperr"
	"flight-mcp/internal/channelid"
	"flight-mcp/internal/price"
)

// 逐日状态（PRD §4.4）。
const (
	// DayStatusCovered 是「当天拿到了价格」。
	DayStatusCovered = "covered"
	// DayStatusNotCovered 是「当天没拿到价格」（限流 / 无数据）。
	// 未覆盖的天必须显式出现在结果里，不得省略（否则用户会误以为那天没低价）。
	DayStatusNotCovered = "not_covered"
)

// 日期窗口的天数上限（PRD §4.4 / §6.1：days 取值 1..31）。
const maxWindowDays = 31

// 无日期试算窗口的参数（PRD §6.1：锚点 ±3 天，共 7 天）。
const (
	anchorWindowRadius = 3
	anchorWindowDays   = 7
)

// DayQuote 是日期窗口里某一天的结果。
type DayQuote struct {
	// Date 是该天的日期 YYYY-MM-DD。
	Date string
	// TotalCents 是该天的总价（分）；HasPrice 为 false 时无意义。
	TotalCents int64
	// HasPrice 表示该天是否拿到了价格。
	HasPrice bool
	// Status 是该天的状态：covered / not_covered。
	Status string
	// Reason 是未覆盖原因（如 RateLimited）；未覆盖时必须非空。
	Reason string
	// Channel 是当日最优报价的来源渠道。
	Channel channelid.ID
	// Quote 是当日最优报价明细；HasPrice 为 false 时必须是 nil。
	Quote *price.Quote
}

// DateWindowResult 是日期窗口的比价结论（PRD §4.4 的 results 聚合）。
type DateWindowResult struct {
	// Days 是窗口内的逐日结果（含未覆盖的天）。
	Days []DayQuote
	// CheapestDate 是最便宜的那天；全部无价时为 nil。
	CheapestDate *string
	// SecondCheapestDate 是次便宜的那天；不足两天有价时为 nil。
	SecondCheapestDate *string
	// MinCents 是窗口内的最低价（分）；全部无价时为 0。
	MinCents int64
	// DeltaVsStartCents 是最低价相对窗口首日价的差额（分，可为负）。
	DeltaVsStartCents int64
	// CoveredCount 是拿到价格的天数。
	CoveredCount int
	// TotalCount 是窗口内的总天数。
	TotalCount int
}

// WindowDates 构造日期窗口：startDate 起连续 days 天（YYYY-MM-DD）。
//
// days 的合法范围是 1..31（PRD §4.4 / §6.1），越界与日期格式非法都返回错误。
func WindowDates(startDate string, days int) ([]string, error) {
	if days < 1 || days > maxWindowDays {
		return nil, apperr.New(
			apperr.ErrInvalidInput,
			apperr.ClassInvalidInput,
			"",
			"suggest.WindowDates",
			fmt.Sprintf("days 必须在 1..%d 之间，收到 %d", maxWindowDays, days),
		)
	}
	start, err := time.Parse(dateLayout, startDate)
	if err != nil {
		return nil, apperr.New(
			apperr.ErrInvalidInput,
			apperr.ClassInvalidInput,
			"",
			"suggest.WindowDates",
			"日期格式必须是 YYYY-MM-DD："+startDate,
		).WithCause(err)
	}
	out := make([]string, 0, days)
	for i := 0; i < days; i++ {
		out = append(out, start.AddDate(0, 0, i).Format(dateLayout))
	}
	return out, nil
}

// PickCheapestDates 从逐日结果里挑出最便宜与次便宜的两天（PRD §4.4 / §6.2）。
//
// 口径：
//   - 只统计有价的天（HasPrice=true）；未覆盖的天仍然出现在 Days 里，不得省略；
//   - 最便宜 / 次便宜按价格升序取前两个，同价按窗口内先后取；
//   - DeltaVsStartCents = 最低价 − 窗口首日价；首日无价时为 0。
//
// 本函数是纯函数：不读时钟、不排序 map，同一输入两次调用结果一致。
func PickCheapestDates(days []DayQuote) DateWindowResult {
	result := DateWindowResult{
		Days:       make([]DayQuote, 0, len(days)),
		TotalCount: len(days),
	}
	result.Days = append(result.Days, days...)

	// pricedDay 是窗口里一个有价的天（order 保留窗口内先后，用于同价时稳定取序）。
	type pricedDay struct {
		date  string
		cents int64
		order int
	}
	priced := make([]pricedDay, 0, len(days))
	for i, d := range days {
		if !d.HasPrice {
			continue
		}
		result.CoveredCount++
		priced = append(priced, pricedDay{date: d.Date, cents: d.TotalCents, order: i})
	}
	sort.SliceStable(priced, func(i, j int) bool {
		if priced[i].cents != priced[j].cents {
			return priced[i].cents < priced[j].cents
		}
		return priced[i].order < priced[j].order
	})
	if len(priced) == 0 {
		return result
	}

	result.MinCents = priced[0].cents
	cheapest := priced[0].date
	result.CheapestDate = &cheapest
	if len(priced) > 1 {
		second := priced[1].date
		result.SecondCheapestDate = &second
	}
	if days[0].HasPrice {
		result.DeltaVsStartCents = result.MinCents - days[0].TotalCents
	}
	return result
}

// AnchorWindow 返回无明确日期时的试算窗口（锚点 ±3 天，共 7 天，PRD §6.1）。
//
// 锚点由调用方传入：建议层不读时钟，同一输入两次调用必须输出逐字节相同。
func AnchorWindow(anchor time.Time) []string {
	out := make([]string, 0, anchorWindowDays)
	for d := -anchorWindowRadius; d <= anchorWindowRadius; d++ {
		out = append(out, anchor.AddDate(0, 0, d).Format(dateLayout))
	}
	return out
}
