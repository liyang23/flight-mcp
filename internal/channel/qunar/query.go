package qunar

import (
	"context"
	"errors"
	"time"

	"flight-mcp/internal/apperr"
	"flight-mcp/internal/channelid"
	"flight-mcp/internal/geo"
	"flight-mcp/internal/price"
)

// 本文件给去哪儿适配器补上「查询能力」与「地点解析能力」两个接口
// （internal/channel 的 Querier / PlaceQuerier）。
//
// 聚合层只通过 internal/channel 的注册表认识这两个能力，不 import 本包；
// 本包是**唯一**知道去哪儿上游协议的地方（suggest / getAsyncPrice）。

// Query 查一条航线的报价（实现 internal/channel.Querier）。
//
// 去哪儿低价库是**按航线组合**接口：一次请求可带多个日期（flightCode 里带日期），
// 所以这里的日期列表是一次发出去的，不是逐日循环。
//
// 返回值语义：
//   - Quotes 非空：查到了有价的航线；
//   - Quotes 为空且 err 为 nil：渠道正常但这次没价（不是错误，不是失败）；
//   - err 非 nil：渠道级失败，分类一律走 internal/apperr。
func (a *Adapter) Query(ctx context.Context, req price.QueryRequest) (price.QueryResult, error) {
	result, err := a.QueryPrices(ctx, req.Dep, req.Arr, req.Dates, req.AllAirports)
	if err != nil {
		return price.QueryResult{}, err
	}
	out := price.QueryResult{
		Quotes:              []price.Quote{},
		DepAirports:         result.DepAirports,
		ArrAirports:         result.ArrAirports,
		Truncated:           result.Truncated,
		DroppedCombinations: result.DroppedCombinations,
	}
	observedAt := time.Now()
	for _, low := range result.Prices {
		q, err := low.Quote(observedAt)
		if err != nil {
			// 无价不是错误：跳过该条目，渠道本身算「查过了」（succeeded）。
			// （LowPrice.Quote 对 HasPrice=false 返回 apperr.ErrNoData，PM 裁定 2026-12-06。）
			if errors.Is(err, apperr.ErrNoData) {
				continue
			}
			return price.QueryResult{}, err
		}
		out.Quotes = append(out.Quotes, q)
	}
	return out, nil
}

// Places 解析城市名或机场三字码，返回去哪儿侧的码条目（实现 internal/channel.PlaceQuerier）。
//
// 去哪儿给的是城市聚合码与机场三字码（PRD §4.3：placeType 取 city / airport / other）。
func (a *Adapter) Places(ctx context.Context, keyword string) ([]geo.Airport, error) {
	airports, err := a.Suggest(ctx, keyword)
	if err != nil {
		return nil, withChannel(err, channelid.QunarLowprice)
	}
	return airports, nil
}
