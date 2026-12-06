package fliggy

import (
	"context"
	"time"

	"flight-mcp/internal/apperr"
	"flight-mcp/internal/channelid"
	"flight-mcp/internal/geo"
	"flight-mcp/internal/price"
)

// 本文件给飞猪适配器补上「查询能力」与「地点解析能力」两个接口
// （internal/channel 的 Querier / PlaceQuerier）。
//
// 聚合层只通过 internal/channel 的注册表认识这两个能力，不 import 本包；
// 本包是**唯一**知道飞猪上游协议的地方（searchow / city_search.do）。

// Query 查一条航线的报价（实现 internal/channel.Querier）。
//
// 飞猪国内是**按日**接口（searchow 一次一天），所以多日期请求在这里**串行**地
// 逐日查（PRD §7.3：同一渠道的请求必须串行；渠道内并发恒为 1）。
//
// 返回值语义：
//   - Quotes 非空：查到了有价的航班；
//   - Quotes 为空且 err 为 nil：渠道正常但这天没航班（不是错误）；
//   - err 非 nil：渠道级失败，分类一律走 internal/apperr。
func (a *Adapter) Query(ctx context.Context, req price.QueryRequest) (price.QueryResult, error) {
	if len(req.Dates) == 0 {
		return price.QueryResult{}, apperr.New(apperr.ErrInvalidInput, apperr.ClassInvalidInput,
			string(channelid.FliggyDomestic), opSearchOW, "日期列表为空")
	}
	out := price.QueryResult{Quotes: []price.Quote{}}
	observedAt := time.Now()
	for _, date := range req.Dates {
		result, err := a.SearchOW(ctx, req.Dep, req.Arr, date, req.RoundTrip)
		if err != nil {
			return price.QueryResult{}, err
		}
		quotes, err := result.Quotes(observedAt)
		if err != nil {
			return price.QueryResult{}, err
		}
		out.Quotes = append(out.Quotes, quotes...)
	}
	return out, nil
}

// Places 解析城市名或三字码，返回飞猪侧的码条目（实现 internal/channel.PlaceQuerier）。
//
// 飞猪的城市码**不是 IATA**（西安 = SIA，IATA 是 XIY），调用方要用它去查价时
// 必须用这里给出的码（PRD §4.3 的硬要求）。
func (a *Adapter) Places(ctx context.Context, keyword string) ([]geo.Airport, error) {
	return a.CitySearch(ctx, keyword)
}
