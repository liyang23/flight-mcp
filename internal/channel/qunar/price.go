package qunar

import (
	"bytes"
	"context"
	"encoding/json"
	"strconv"
	"strings"
	"time"

	"flight-mcp/internal/apperr"
	"flight-mcp/internal/channelid"
	"flight-mcp/internal/geo"
	"flight-mcp/internal/httpx"
	"flight-mcp/internal/price"
)

// dateLayout 是出行日期格式（PRD §4.1：YYYY-MM-DD）。
const dateLayout = "2006-01-02"

// opQueryPrices 是组合查询（解析机场码 + 查价）的操作名。
const opQueryPrices = "qunar_lowprice.query_prices"

// LowPrice 是一条航线级最低价（去哪儿低价库的归一化结果，金额一律整数分）。
//
// 它是**航线级聚合价**：没有航班号、没有时刻，也不对应某一条具体航班
// （yaml 的 granularity：「当日该机场组合的最低价」）。
type LowPrice struct {
	// FlightCode 是这条价对应的 flightCode（<出发>_<到达>_<日期>）。
	FlightCode string
	// DepAirport 是出发机场三字码。
	DepAirport string
	// ArrAirport 是到达机场三字码。
	ArrAirport string
	// Date 是出行日期 YYYY-MM-DD。
	Date string
	// TotalCents 是成人 1 人单程总价（分）。
	TotalCents int64
	// HasPrice 表示是否真的查到了价。
	//
	// false = 该条无价（低价库没这条航线，或该条 price 字段转不成整数）。
	// **不是错误**：低价库不覆盖新机场与冷门航线，无价是常态。
	HasPrice bool
}

// Quote 把这条最低价盖成归一化报价（internal/price 的口径常量表是唯一口径源）。
//
// kind / priceBasis / note / 渠道标签都取自 internal/price，本包不另写一套；
// comparable 由 price.QuoteComparable 按公式推导，本包不参与判定。
//
// 低价库给的是**含税的航线级聚合价**，但拿不到票面/税的拆分，
// 所以 fare = total、tax = 0、priceBreakdownKnown = false（PRD §3.2 的约定）。
//
// **无价条目不是报价**（PM 裁定 2026-12-06，对齐飞猪侧 Flight.Quote）：
// HasPrice=false 时返回 apperr.ErrNoData，**绝不**盖出 totalPrice=0 的报价。
// PRD §3.2 第 211 行：任何渠道都必须能给出 totalPrice；无价时该条目不出现、
// 不留 null 占位。ErrNoData 是**已有**的 kind，不新增分类、不新增对外 errorType。
func (p LowPrice) Quote(observedAt time.Time) (price.Quote, error) {
	if !p.HasPrice {
		return price.Quote{}, apperr.New(apperr.ErrNoData, apperr.ClassNoData,
			string(channelid.QunarLowprice), opGetAsyncPrice,
			"该航线当日没有低价："+p.FlightCode)
	}
	q := price.Quote{
		TotalCents:          p.TotalCents,
		FareCents:           p.TotalCents,
		TaxCents:            0,
		PriceBreakdownKnown: false,
		Currency:            price.CurrencyCNY,
		Passenger:           price.Passenger{Adult: 1},
		Date:                p.Date,
		Route: price.Route{
			DepAirport: p.DepAirport,
			ArrAirport: p.ArrAirport,
		},
		ObservedAt: observedAt,
		// 低价库给的是当前报价，不保证可出票（PRD §3.2：首批全部 bookable=false）。
		Bookable: false,
	}
	return price.Stamp(q, channelid.QunarLowprice)
}

// QueryResult 是一次低价查询的结果。
type QueryResult struct {
	// Prices 是按日期升序的最低价列表；某日全部无价时该条的 HasPrice 为 false。
	Prices []LowPrice
	// FlightCodesQueried 是本次实际发给上游的 flightCode（用于回显「查了哪些机场组合」）。
	FlightCodesQueried []string
	// DepAirports / ArrAirports 是本次实际查过的机场码。
	DepAirports []string
	ArrAirports []string
	// Truncated 表示触发了 MaxFlightCodes 上限，部分机场组合没查。
	//
	// 为 true 时必须把这件事透出（coverage.partial + note），不得静默截断。
	Truncated bool
	// DroppedCombinations 是被上限截掉的机场组合数。
	DroppedCombinations int
}

// FlightCode 拼装低价库要求的 flightCode：<出发机场IATA>_<到达机场IATA>_<YYYY-MM-DD>。
//
// 必须是**机场三字码**：传城市聚合码（BJS）或城市义的 SHA 会全部 MISS。
func FlightCode(depAirport, arrAirport, date string) string {
	return depAirport + "_" + arrAirport + "_" + date
}

// ParseFlightCode 拆解 flightCode，返回出发机场码、到达机场码与日期。
//
// 形态不对时 ok=false。
func ParseFlightCode(code string) (depAirport, arrAirport, date string, ok bool) {
	first := strings.Index(code, "_")
	if first <= 0 {
		return "", "", "", false
	}
	last := strings.LastIndex(code, "_")
	if last <= first {
		return "", "", "", false
	}
	depAirport = code[:first]
	arrAirport = code[first+1 : last]
	date = code[last+1:]
	if depAirport == "" || arrAirport == "" || date == "" {
		return "", "", "", false
	}
	return depAirport, arrAirport, date, true
}

// GetAsyncPrice 按 flightCode 列表批量查最低价。
//
// 返回 flightCode → 总价（分）：
//   - **缺 key** 表示该条无价（低价库没有这条航线），不是失败；
//   - 有 key 但转不成整数（空串 / null / 非法串）也按无价处理，不 panic、不当成 0。
//
// 内部按 BatchLimit（25）切分逐批发：超限部分会被服务端**静默丢弃**（不报错、
// 表现为该条无价），所以切分是必须的行为。
func (a *Adapter) GetAsyncPrice(ctx context.Context, flightCodes []string) (map[string]int64, error) {
	codes := dedupeCodes(flightCodes)
	out := make(map[string]int64, len(codes))
	if len(codes) == 0 {
		return out, nil
	}
	for start := 0; start < len(codes); start += BatchLimit {
		end := start + BatchLimit
		if end > len(codes) {
			end = len(codes)
		}
		prices, err := a.postPriceChunk(ctx, codes[start:end])
		if err != nil {
			return nil, err
		}
		for code, cents := range prices {
			out[code] = cents
		}
	}
	return out, nil
}

// postPriceChunk 发一批 flightCode（条数 <= BatchLimit）并解析响应。
func (a *Adapter) postPriceChunk(ctx context.Context, codes []string) (map[string]int64, error) {
	flightInfo := make([]map[string]any, 0, len(codes))
	for _, code := range codes {
		flightInfo = append(flightInfo, map[string]any{
			"flightCode": code,
			"price":      0,
			"jumpUrl":    "x",
		})
	}
	// 请求体逐字照抄参考实现（reference/python/qunar_flight/qunar_client.py 的
	// _query_flight_codes）：timeout / simpleData / t 三个固定值 + flightInfo 列表。
	body := map[string]any{
		"b": map[string]any{
			"timeout":    10000,
			"simpleData": "yes",
			"t":          "f_urInfo_superLow_async",
			"flightInfo": flightInfo,
		},
		"c": map[string]any{},
	}
	req := httpx.Request{
		Method:  "POST",
		URL:     PriceURL,
		Body:    body,
		Headers: priceHeaders(),
	}
	var top map[string]json.RawMessage
	if err := a.client.PostJSON(ctx, req, &top); err != nil {
		return nil, withChannel(err, channelid.QunarLowprice)
	}
	return parseAsyncResult(top, codes)
}

// parseAsyncResult 从响应里解析 asyncResultMap，返回 flightCode → 总价（分）。
//
// 结构判定：
//   - 缺 data → 上游结构变更；
//   - data 不是对象 → 上游结构变更；
//   - 缺 asyncResultMap（或为 null）→ 上游结构变更；
//   - asyncResultMap 为空对象 → **无价**（该批次全部没价），不是错误。
//
// 价转不成整数一律按无价处理（yaml：转 int 失败按无价处理，不要 panic）。
func parseAsyncResult(top map[string]json.RawMessage, codes []string) (map[string]int64, error) {
	dataRaw, ok := top["data"]
	if !ok {
		return nil, upstreamChanged("响应缺少 data 字段")
	}
	var dataObj map[string]json.RawMessage
	if err := json.Unmarshal(dataRaw, &dataObj); err != nil {
		return nil, upstreamChanged("data 字段不是对象")
	}
	mapRaw, ok := dataObj["asyncResultMap"]
	if !ok {
		return nil, upstreamChanged("响应缺少 data.asyncResultMap 字段")
	}
	if string(bytes.TrimSpace(mapRaw)) == "null" {
		return nil, upstreamChanged("data.asyncResultMap 字段是 null")
	}
	var entries map[string]priceEntry
	if err := json.Unmarshal(mapRaw, &entries); err != nil {
		return nil, upstreamChanged("data.asyncResultMap 不是对象")
	}

	out := make(map[string]int64, len(codes))
	for _, code := range codes {
		entry, hit := entries[code]
		if !hit {
			// 缺 key = 该条无价（低价库没有这条航线），不是失败。
			continue
		}
		text, ok := priceText(entry.Price)
		if !ok {
			continue
		}
		yuan, err := strconv.Atoi(strings.TrimSpace(text))
		if err != nil {
			// 转不成整数 → 按无价处理（不 panic、不当成 0）。
			continue
		}
		cents, err := price.YuanToCents(float64(yuan))
		if err != nil {
			continue
		}
		out[code] = cents
	}
	return out, nil
}

// priceEntry 是 asyncResultMap 里的一条结果。
type priceEntry struct {
	// FlightCode 是回显的 flightCode。
	FlightCode string `json:"flightCode"`
	// Price 是价格原始值：可能是字符串（"310"）、数字、null 或空串。
	Price json.RawMessage `json:"price"`
}

// priceText 把 price 字段的原始 JSON 值取成字符串形态。
//
// 第二个返回值表示这个值能不能当价格文本看（null / 缺失 → false）。
func priceText(raw json.RawMessage) (string, bool) {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 {
		return "", false
	}
	if trimmed[0] == '"' {
		var s string
		if err := json.Unmarshal(trimmed, &s); err != nil {
			return "", false
		}
		return s, true
	}
	if string(trimmed) == "null" {
		return "", false
	}
	return string(trimmed), true
}

// priceHeaders 是低价库接口的固定请求头（yaml 的 headers 段）。
func priceHeaders() map[string]string {
	return map[string]string{
		"Accept":          "application/json, text/javascript, */*; q=0.01",
		"Accept-Language": "zh-CN,zh;q=0.9",
		"Referer":         "https://m.flight.qunar.com/",
	}
}

// QueryPrices 查一批日期的最低价（组合入口：先解析机场码，再查价）。
//
// allAirports 为 true 时展开两个城市下的**所有**机场组合（同城多机场必须展开，
// 否则低价库查不到新机场会系统性偏高，PRD §3.4 前提 3）；
// 为 false 时只查主机场码（城市聚合码优先）。
//
// 返回值里 Truncated / DroppedCombinations 如实报告被 MaxFlightCodes 上限截掉的组合，
// 不静默截断。查不到城市返回 apperr.ErrNotFound；日期非法返回 apperr.ErrInvalidInput。
func (a *Adapter) QueryPrices(ctx context.Context, dep, arr string, dates []string, allAirports bool) (QueryResult, error) {
	cleanDates, err := validateDates(dates)
	if err != nil {
		return QueryResult{}, err
	}

	depAirports, err := a.Suggest(ctx, dep)
	if err != nil {
		return QueryResult{}, err
	}
	arrAirports, err := a.Suggest(ctx, arr)
	if err != nil {
		return QueryResult{}, err
	}

	depCodes := geo.IATACodes(depAirports)
	arrCodes := geo.IATACodes(arrAirports)
	if len(depCodes) == 0 {
		return QueryResult{}, apperr.New(apperr.ErrNotFound, apperr.ClassNotFound,
			string(channelid.QunarLowprice), opQueryPrices, "查不到出发城市或机场："+dep)
	}
	if len(arrCodes) == 0 {
		return QueryResult{}, apperr.New(apperr.ErrNotFound, apperr.ClassNotFound,
			string(channelid.QunarLowprice), opQueryPrices, "查不到到达城市或机场："+arr)
	}

	// 组合：每个日期取 allow 个机场组合（超上限时按日期均摊，保证日期不丢）。
	perDate := 1
	if allAirports {
		perDate = len(depCodes) * len(arrCodes)
	}
	allow := perDate
	dropped := 0
	if perDate*len(cleanDates) > MaxFlightCodes {
		allow = MaxFlightCodes / len(cleanDates)
		if allow < 1 {
			allow = 1
		}
		dropped = perDate*len(cleanDates) - allow*len(cleanDates)
	}

	type combo struct {
		dep, arr, date string
	}
	var combos []combo
	for _, date := range cleanDates {
		picked := 0
		for _, depCode := range depCodes {
			for _, arrCode := range arrCodes {
				if picked >= allow {
					break
				}
				combos = append(combos, combo{dep: depCode, arr: arrCode, date: date})
				picked++
			}
			if picked >= allow {
				break
			}
		}
	}

	codes := make([]string, 0, len(combos))
	for _, c := range combos {
		codes = append(codes, FlightCode(c.dep, c.arr, c.date))
	}
	prices, err := a.GetAsyncPrice(ctx, codes)
	if err != nil {
		return QueryResult{}, err
	}

	result := QueryResult{
		FlightCodesQueried:  codes,
		DepAirports:         depCodes,
		ArrAirports:         arrCodes,
		Truncated:           dropped > 0,
		DroppedCombinations: dropped,
	}
	for _, date := range cleanDates {
		best := LowPrice{Date: date}
		bestFound := false
		for _, c := range combos {
			if c.date != date {
				continue
			}
			cents, hit := prices[FlightCode(c.dep, c.arr, c.date)]
			if !hit {
				continue
			}
			if !bestFound || cents < best.TotalCents {
				best = LowPrice{
					FlightCode: FlightCode(c.dep, c.arr, c.date),
					DepAirport: c.dep,
					ArrAirport: c.arr,
					Date:       date,
					TotalCents: cents,
					HasPrice:   true,
				}
				bestFound = true
			}
		}
		result.Prices = append(result.Prices, best)
	}
	return result, nil
}

// validateDates 校验并清洗日期列表。
func validateDates(dates []string) ([]string, error) {
	out := make([]string, 0, len(dates))
	for _, d := range dates {
		trimmed := strings.TrimSpace(d)
		if trimmed == "" {
			continue
		}
		if _, err := time.Parse(dateLayout, trimmed); err != nil {
			return nil, apperr.New(apperr.ErrInvalidInput, apperr.ClassInvalidInput,
				string(channelid.QunarLowprice), opQueryPrices,
				"日期格式非法（期望 YYYY-MM-DD）："+trimmed)
		}
		out = append(out, trimmed)
	}
	if len(out) == 0 {
		return nil, apperr.New(apperr.ErrInvalidInput, apperr.ClassInvalidInput,
			string(channelid.QunarLowprice), opQueryPrices, "日期列表为空")
	}
	return out, nil
}

// dedupeCodes 去重并保持原顺序。
func dedupeCodes(codes []string) []string {
	seen := make(map[string]bool, len(codes))
	out := make([]string, 0, len(codes))
	for _, c := range codes {
		trimmed := strings.TrimSpace(c)
		if trimmed == "" || seen[trimmed] {
			continue
		}
		seen[trimmed] = true
		out = append(out, trimmed)
	}
	return out
}

// upstreamChanged 构造「上游结构变了」错误：解析不出结构时绝不静默返回空。
func upstreamChanged(detail string) error {
	return apperr.New(apperr.ErrUpstreamChanged, apperr.ClassParse,
		string(channelid.QunarLowprice), opGetAsyncPrice,
		"上游响应结构与预期不符："+detail)
}
