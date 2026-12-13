package fliggy

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"os"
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

// 价格回退顺序：**PRD 两级**（PM 裁定 2026-12-06）。
//
// PRD §3.3 写「cabin.price（回退 cabin.ticketPrice）」，AC-2.3 写「totalPrice 等于原始
// cabin.price，buildPrice 作为独立字段返回、**不参与排序**」⇒ **buildPrice 不得当作对外
// totalPrice**：它是航司舱位基准价（不含附加费，PRD §3.3），当到手价会少算附加费。
//
// yaml 的 price_fallback_order 写的是三级，那是**上游事实**（哪些字段可能出现），
// 不是对外口径；对外口径以 PRD 为准。buildPrice 仍然解析、仍然作为独立字段返回。
const (
	priceSourcePrice       = "price"
	priceSourceTicketPrice = "ticketPrice"
)

// Flight 是一条归一化后的飞猪航班。
//
// 金额一律整数分（internal/price 的口径：内部用分）。
type Flight struct {
	// FlightNo 是航班号（如 "CZ8853"）。
	FlightNo string
	// Airline 是航司名（取自 data.aircodeNameMap，取不到时退回航司码）。
	Airline string
	// AirlineCode 是航司码。
	AirlineCode string
	// DepAirport / ArrAirport 是出发/到达机场三字码。
	DepAirport string
	// ArrAirport 是到达机场三字码。
	ArrAirport string
	// DepAirportName / ArrAirportName 是机场名（取自 data.airportMap，取不到时退回三字码）。
	DepAirportName string
	// ArrAirportName 是到达机场名。
	ArrAirportName string
	// DepTerminal / ArrTerminal 是航站楼（可能为空串或 "--"）。
	DepTerminal string
	// ArrTerminal 是到达航站楼。
	ArrTerminal string
	// DepTime / ArrTime 是原始起降时刻文本（"YYYY-MM-DD HH:MM:SS"）。
	DepTime string
	// ArrTime 是原始到达时刻文本。
	ArrTime string
	// Stops 是经停次数（0 = 直飞；取不到按 0 处理）。
	//
	// 来源是上游的**真实字段** data.flight[].stop（上游给的是数字）。
	//
	// 解析不出时保持零值 —— ⚠️ Stops 是**普通 int、没有「未知」表示位**，
	// 所以「解析不出」与「真的是 0（直飞）」对外**不可分辨**
	//（对外形态是 int，与 PRD §3.2 的样例一致；本条是既有行为，本次修复未改）。
	Stops int
	// FlightType 是机型。
	FlightType string
	// Cabin 是舱位名（cabin.specialType，如「经济舱」）。
	Cabin string
	// PriceCents 是对外总价（成人 1 人单程，分）。
	PriceCents int64
	// HasPrice 表示 PriceCents 是否有意义。
	//
	// false = 这条航班没给出可用价格（price / ticketPrice 两个字段都拿不到 / 不是数字）。
	//
	// 注意：**buildPrice 不参与判定**（PM 裁定 2026-12-06），只有它 ⇒ 仍然是 false。
	HasPrice bool
	// PriceSource 说明 PriceCents 取自哪个字段（price / ticketPrice 两级）。
	PriceSource string
	// BuildPriceCents 是航司舱位基准价（分）。
	//
	// **不参与排序**（AC-2.3），**不作对外总价**（PM 裁定 2026-12-06），
	// 也**不可用于跨渠道比价**：它是航司舱位基准价、**不含附加费**（PRD §3.3），
	// 与到手价不是一个口径。
	BuildPriceCents int64
	// HasBuildPrice 表示 BuildPriceCents 是否有意义。
	HasBuildPrice bool
	// Discount 是上游给的折扣原文（如 "8.5"）。
	//
	// **只保留原样**：PRD §3.3 说「折扣百分比（12 = 12% 折）」，
	// yaml 说「形如 8.5」，两种读法都能自圆其说，判不准就不给语义（未确证项）。
	Discount string
	// DurationMin 是飞行时长（分钟）；起降时刻缺失或异常时为 nil（表达「未知」）。
	DurationMin *int
	// IsTransfer 标记这条是**中转方案**（两段及以上）。
	IsTransfer bool
	// Segments 是**各航段**（中转方案 2 段；直飞/经停 1 段）。
	//
	// 每段有自己的航班号/机场/时刻/时长；`Stops` 是**总经停次数**（各段之和）。
	Segments []Segment
	// TransferCities 是**中转城市名**（中转方案非空；直飞为空）。
	TransferCities []string
}

// Segment 是一个航段（中转方案的一段，或直飞的那一段）。
type Segment struct {
	FlightNo    string
	Airline     string
	AirlineCode string
	DepAirport  string
	DepTerminal string
	DepTime     string
	ArrAirport  string
	ArrTerminal string
	ArrTime     string
	DurationMin *int
	Aircraft    string
	Stops       int
	Cabin       string
	PriceCents  int64
	HasPrice    bool
}

// Quote 把这条航班盖成归一化报价（internal/price 的口径常量表是唯一口径源）。
//
// kind / priceBasis / note / 渠道标签都取自 internal/price，本包不另写一套；
// comparable 由 price.QuoteComparable 按公式推导，本包不参与判定。
//
// 飞猪国内**没有单独的税费字段**：对外总价就是上游给的那个到手价
// （只来自 cabin.price / cabin.ticketPrice 两级；**buildPrice 不作对外价**），
// 票面/税的拆分拿不到，所以 fare = total、tax = 0、priceBreakdownKnown = false。
//
// 没有价格的航班返回 apperr.ErrNoData（那是「没查到价」，不是失败）。
func (f Flight) Quote(date string, observedAt time.Time) (price.Quote, error) {
	if !f.HasPrice {
		return price.Quote{}, apperr.New(apperr.ErrNoData, apperr.ClassNoData,
			string(channelid.FliggyDomestic), opSearchOW,
			"该航班没有可用价格："+f.FlightNo)
	}
	q := price.Quote{
		TotalCents:          f.PriceCents,
		FareCents:           f.PriceCents,
		TaxCents:            0,
		PriceBreakdownKnown: false,
		Currency:            price.CurrencyCNY,
		Passenger:           price.Passenger{Adult: 1},
		Cabin:               f.Cabin,
		Date:                date,
		Stops:               f.Stops,
		TotalDurationMin:    f.DurationMin,
		FlightNo:            f.FlightNo,
		// 明细级报价：航段明细非空（PRD §3.2：仅 detailLevel=list 时非空）。
		// 航段时长拿不到真实起降时刻时是 nil，**不写 0**（PRD §7.6）。
		//
		// ⚠️ **v1.18**：中转方案有**多段**（主字段=第一段，transferFlight[]=后续段）
		// ⇒ 逐段填；直飞/经停仍是 1 段。
		Segments: f.priceSegments(),
		Route: price.Route{
			DepAirport: f.DepAirport,
			ArrAirport: f.ArrAirport,
		},
		// buildPrice 是**独立字段**：不作对外总价、不参与排序（AC-2.3）。
		BuildPriceCents: f.BuildPriceCents,
		HasBuildPrice:   f.HasBuildPrice,
		Discount:        f.Discount,
		ObservedAt:      observedAt,
		// 首批全部 bookable=false（PRD §3.2）。
		Bookable: false,
	}
	return price.Stamp(q, channelid.FliggyDomestic)
}

// priceSegments 把内部航段转成对外航段（中转多段；直飞 1 段）。
func (f Flight) priceSegments() []price.Segment {
	src := f.Segments
	if len(src) == 0 {
		// 直飞/经停：没有展开过 ⇒ 用主字段造 1 段。
		src = []Segment{{
			FlightNo: f.FlightNo, DepAirport: f.DepAirport, DepTerminal: f.DepTerminal,
			DepTime: f.DepTime, ArrAirport: f.ArrAirport, ArrTerminal: f.ArrTerminal,
			ArrTime: f.ArrTime, DurationMin: f.DurationMin, Aircraft: f.FlightType,
			Stops: f.Stops, Cabin: f.Cabin, PriceCents: f.PriceCents, HasPrice: f.HasPrice,
		}}
	}
	out := make([]price.Segment, 0, len(src))
	for _, sg := range src {
		out = append(out, price.Segment{
			FlightNo: sg.FlightNo, DepAirport: sg.DepAirport, DepTerminal: sg.DepTerminal,
			DepTime: sg.DepTime, ArrAirport: sg.ArrAirport, ArrTerminal: sg.ArrTerminal,
			ArrTime: sg.ArrTime, DurationMin: sg.DurationMin, Aircraft: sg.Aircraft,
			Stops: sg.Stops,
		})
	}
	return out
}

// SearchResult 是一次 searchow 查询的结果。
type SearchResult struct {
	// Flights 是归一化后的航班列表（按上游顺序）。
	Flights []Flight
	// DepCity / ArrCity 是本次实际用的飞猪城市码与中文名。
	DepCity City
	ArrCity City
	// Date 是出行日期 YYYY-MM-DD。
	Date string
	// RoundTrip 标记本次是否按往返查。
	RoundTrip bool
}

// Quotes 把有价的航班盖成归一化报价（无价的航班不出现，PRD §3.2：不留 null 占位）。
func (r SearchResult) Quotes(observedAt time.Time) ([]price.Quote, error) {
	out := make([]price.Quote, 0, len(r.Flights))
	for _, f := range r.Flights {
		if !f.HasPrice {
			continue
		}
		q, err := f.Quote(r.Date, observedAt)
		if err != nil {
			return nil, err
		}
		// 航线信息里的城市名与**飞猪城市码**由本次解析结果回填
		//（飞猪城市码 ≠ IATA：西安 = SIA / IATA = XIY，PRD §4.3 的硬要求）。
		q.Route.DepCity = r.DepCity.Name
		q.Route.DepCode = r.DepCity.Code
		q.Route.ArrCity = r.ArrCity.Name
		q.Route.ArrCode = r.ArrCity.Code
		out = append(out, q)
	}
	return out, nil
}

// SearchOW 查某条航线某天的完整航班列表。
//
// 参数 dep / arr 是**中文城市名或飞猪城市码**；本包会先经 city_search.do 解析成
// 飞猪城市码与中文名（searchow 的 depCityName / arrCityName 必须传中文名）。
//
// 返回值：
//   - 上游报「查不到城市信息」→ apperr.ErrNotFound（PRD §4.0：城市/机场解析不到）；
//   - 上游报「没有查询到满足您筛选条件的航班」或 data.flight 为空 → **空列表、无错误**
//     （那是「没查到价」，不是失败）；
//   - 响应结构对不上 → apperr.ErrUpstreamChanged（绝不静默返回空）。
func (a *Adapter) SearchOW(ctx context.Context, dep, arr, date string, roundTrip bool) (SearchResult, error) {
	trimmed := strings.TrimSpace(date)
	if _, err := time.Parse(dateLayout, trimmed); err != nil {
		return SearchResult{}, apperr.New(apperr.ErrInvalidInput, apperr.ClassInvalidInput,
			string(channelid.FliggyDomestic), opSearchOW,
			"日期格式非法（期望 YYYY-MM-DD）："+date)
	}
	depCity, err := a.ResolveCity(ctx, dep)
	if err != nil {
		return SearchResult{}, err
	}
	arrCity, err := a.ResolveCity(ctx, arr)
	if err != nil {
		return SearchResult{}, err
	}

	tripType := "0"
	if roundTrip {
		tripType = "1"
	}
	req := httpx.Request{
		Method: httpMethodGet,
		URL:    SearchURL,
		Query: url.Values{
			"tbpm":            []string{"3"},
			"tripType":        []string{tripType},
			"depCity":         []string{depCity.Code},
			"depCityName":     []string{depCity.Name},
			"arrCity":         []string{arrCity.Code},
			"arrCityName":     []string{arrCity.Name},
			"depDate":         []string{trimmed},
			"searchSource":    []string{"99"},
			"needMemberPrice": []string{"true"},
			"_input_charset":  []string{"utf-8"},
		},
		Headers: searchHeaders(resultPageReferer(tripType, depCity.Code, arrCity.Code, trimmed)),
	}
	body, err := a.doGet(ctx, req)
	if err != nil {
		return SearchResult{}, err
	}

	result := SearchResult{DepCity: depCity, ArrCity: arrCity, Date: trimmed, RoundTrip: roundTrip}
	top, err := decodeObject(body, opSearchOW)
	if err != nil {
		return SearchResult{}, err
	}
	if msg, ok := errorMsgOf(top); ok && strings.TrimSpace(msg) != "" {
		if err := mapErrorMsg(msg); err != nil {
			return SearchResult{}, err
		}
		// 「没有查询到满足您筛选条件的航班」= 无数据，不是错误。
		return result, nil
	}
	dataRaw, ok := top["data"]
	if !ok {
		return SearchResult{}, upstreamChanged(opSearchOW, "响应缺少 data 字段")
	}
	var data struct {
		AirlineNameMap map[string]string `json:"aircodeNameMap"`
		AirportMap     map[string]string `json:"airportMap"`
		Flight         []rawFlight       `json:"flight"`
	}
	if err := json.Unmarshal(dataRaw, &data); err != nil {
		return SearchResult{}, upstreamChanged(opSearchOW, "data 字段不是对象")
	}
	if data.Flight == nil {
		return SearchResult{}, upstreamChanged(opSearchOW, "响应缺少 data.flight 字段")
	}
	// ⚠️ **必须过滤外来航班**（真实 bug：2026-12-12 上海→南宁 2026-12-31 实测，
	// 上游 43 条里 14 条是 YCU/HFE/WNZ 等外来航班，不过滤会把「上海→运城 MU6731 2h20」
	// 当成「上海→南宁的最快直飞」对外给出）。判据见 filterForeignFlights 的说明。
	flights := filterForeignFlights(data.Flight, depCity, arrCity, data.AirportMap)
	// 诊断日志（FLIGHT_MCP_LOG=1 才开）：过滤前 vs 过滤后条数 ——
	// 「上游给少了」与「过滤误杀了」必须能一眼分开。
	logForeignFilter(depCity, arrCity, trimmed, len(data.Flight), len(flights))
	// 逐条记「机场码 + 判定结果」（不记航班号/金额）—— 定位误杀必须看到机场码。
	for _, f := range data.Flight {
		logForeignOne(f, depCity, arrCity, data.AirportMap)
	}
	result.Flights = normalizeFlights(flights, data.AirlineNameMap, data.AirportMap)
	return result, nil
}

// logForeignFilter 记一行过滤前后的条数（stderr，默认关闭）。
//
// **不记**金额 / 航班号 / 机场码明细，只记条数与城市码（诊断「为什么条数不对」用）。
func logForeignFilter(depCity, arrCity City, date string, raw, kept int) {
	v := strings.TrimSpace(os.Getenv("FLIGHT_MCP_LOG"))
	if v != "1" && !strings.EqualFold(v, "true") {
		return
	}
	fmt.Fprintf(os.Stderr,
		"[flightmcp] fliggy foreign-filter route=%s(%s)->%s(%s)@%s rawFlights=%d keptFlights=%d dropped=%d\n",
		depCity.Name, depCity.Code, arrCity.Name, arrCity.Code, date, raw, kept, raw-kept)

}

// logForeignOne 记一条航班的机场码与判定（stderr，默认关闭）。
//
// **不记**航班号 / 金额；只记机场码、城市码、airportMap 里查到的机场名、判定结果。
func logForeignOne(f rawFlight, depCity, arrCity City, airportMap map[string]string) {
	v := strings.TrimSpace(os.Getenv("FLIGHT_MCP_LOG"))
	if v != "1" && !strings.EqualFold(v, "true") {
		return
	}
	dep, arr := strings.TrimSpace(f.DepAirport), strings.TrimSpace(f.ArrAirport)
	depName, depOK := airportMap[dep]
	arrName, arrOK := airportMap[arr]
	fmt.Fprintf(os.Stderr,
		"[flightmcp]   fliggy one dep=%s(%s,map=%v) arr=%s(%s,map=%v) depCity=%s(%s) arrCity=%s(%s) => depBelongs=%v arrBelongs=%v\n",
		dep, depName, depOK, arr, arrName, arrOK,
		depCity.Name, depCity.Code, arrCity.Name, arrCity.Code,
		belongsToCity(dep, depCity, airportMap), belongsToCity(arr, arrCity, airportMap))
}

// filterForeignFlights 丢弃「出发或到达机场不属于查询城市」的航班。
//
// # 为什么需要它
//
// 上游 `searchow` 的响应里**混有其它城市的航班**（实测：上海→南宁 43 条里 14 条是
// 运城/合肥/温州/宁波/武汉/重庆/郑州/南京/广州）。适配器若不过滤，会把这些航班
// 当成查询航线的报价 ⇒ 对外给出「最快直飞 MU6731（PVG→YCU，2h20）」这种错误结论。
//
// **两端都要过滤**：到达侧是实测暴露的那一半，出发侧是同一根因的另一半
// （查询上海→南宁却返回「北京→南宁」同样是错的）。
//
// # 判据（两条，任一成立即该端属于查询城市）
//
//  1. `机场码 == 城市码` —— 飞猪的城市码与机场码同形时（如 NNG=南宁吴圩）；
//  2. `airportMap[机场码]` 含城市名 —— 机场名含城市名时（如「上海浦东」含「上海」）。
//
// # 边界（fail open）
//
// `airportMap` 缺失 / 城市码与城市名都为空 / 机场码取不到 ⇒ **保留该航班**。
// 理由：宁可放过（保持既有行为），也不能因为映射缺失把**全部**航班误杀成「无数据」。
func filterForeignFlights(flights []rawFlight, depCity, arrCity City, airportMap map[string]string) []rawFlight {
	if !belongsToCity("", depCity, airportMap) && !belongsToCity("", arrCity, airportMap) {
		// 两个城市都无从判断（码与名都空）⇒ 不过滤。
		return flights
	}
	out := make([]rawFlight, 0, len(flights))
	for _, f := range flights {
		// 到达端：**中转方案看最后一段的到达机场**（主字段是第一段，中途落在中转站）。
		arr := f.ArrAirport
		if f.IsTransfer && len(f.TransferFlight) > 0 {
			arr = f.TransferFlight[len(f.TransferFlight)-1].ArrAirport
		}
		if belongsToCity(f.DepAirport, depCity, airportMap) &&
			belongsToCity(arr, arrCity, airportMap) {
			out = append(out, f)
		}
		// 出发端或最终到达端不属于查询城市 ⇒ 外来航班，丢弃。
	}
	return out
}

// belongsToCity 判断某个机场码是否属于给定城市。
//
// 判据两条，任一成立即属于：
//
//  1. `机场码 == 城市码`（如 NNG == NNG）；
//  2. `airportMap[机场码]` **查得到**且含城市名（如「上海浦东」含「上海」）。
//
// **三处 fail open（保留）** —— 无从判断时宁可放过，也不能误杀本航线航班：
//
//   - 城市码与城市名都为空；
//   - 机场码取不到；
//   - **`airportMap` 里查不到这个机场码**（⚠️ 2026-12-13 实测：上游 `airportMap`
//     **不完整** —— 有 YCU/HFE 等外来机场，但**没有 PVG**，导致 PVG 出发的 20 条
//     本航线航班被误杀，只剩 SHA 出发的 9 条）。
//
// 只有「`airportMap` 里有这个机场、且它的名字明确不含城市名」才判为外来航班。
func belongsToCity(airport string, city City, airportMap map[string]string) bool {
	code := strings.TrimSpace(city.Code)
	name := strings.TrimSpace(city.Name)
	if code == "" && name == "" {
		// 城市无从判断 ⇒ 保留。
		return true
	}
	arr := strings.TrimSpace(airport)
	if arr == "" {
		// 机场码取不到 ⇒ 无从判断 ⇒ 保留（交给上层按既有行为处理）。
		return true
	}
	if code != "" && strings.EqualFold(arr, code) {
		return true
	}
	// 判据 2：**城市 → 机场码集合**（PRD §4.3 的城市/机场模型）。
	//
	// ⚠️ 一个城市常有多个机场，而城市码只等于**其中一个**机场码
	// （上海：城市码 SHA，机场 PVG + SHA）⇒ 只靠判据 1 会误杀 PVG 出发的航班
	// （2026-12-13 实测：上海→南宁 43 条里 PVG 出发的 20 条被误杀）。
	if name != "" {
		if codes, ok := geo.AirportsOf(name); ok {
			for _, c := range codes {
				if strings.EqualFold(arr, c) {
					return true
				}
			}
			// 表里登记了该城市、但机场码不在其中 ⇒ 外来航班。
			return false
		}
	}
	// 判据 3：airportMap 里机场名含城市名（如「南宁吴圩」含「南宁」）。
	if name != "" {
		airportName, ok := airportMap[arr]
		if !ok {
			// airportMap 不完整 ⇒ 无从判断 ⇒ 保留（fail open）。
			//
			// ⚠️ 不能丢：上游 airportMap 缺某机场时，该机场出发的本航线航班会被误杀。
			return true
		}
		return strings.Contains(airportName, name)
	}
	return false
}

// rawFlight 是飞猪返回的一条航班（原始形态）。
type rawFlight struct {
	FlightNo    string `json:"flightNo"`
	AirlineCode string `json:"airlineCode"`
	DepAirport  string `json:"depAirport"`
	DepTerm     string `json:"depTerm"`
	DepTime     string `json:"depTime"`
	ArrAirport  string `json:"arrAirport"`
	ArrTerm     string `json:"arrTerm"`
	ArrTime     string `json:"arrTime"`
	// Stop 是经停次数。
	//
	// **上游给的是数字**（归档真实国内载荷 49/49 条为 JSON number），
	// 历史形态也可能是字符串 ⇒ 用 RawMessage 收两种形态。
	//
	// 为什么不用 `string` 或 `int`：Go 的 json.Unmarshal 对**数组**是全有全无语义 ——
	// flight[] 里任意一条的任意一个叶子字段类型不匹配，**整个 data 就解不出来**，
	// 49 条航班一起归零（根因见 docs/fliggy-parse-offline-analysis.md §2 H1）。
	Stop       json.RawMessage `json:"stop"`
	FlightType string          `json:"flightType"`
	// IsTransfer 标记这条是**中转方案**（true）还是直飞/经停（false）。
	//
	// 实测（2026-12-13 上海→南宁 43 条）：29 条 false、14 条 true。
	IsTransfer bool `json:"isTransfer"`
	// TransferFlight 是**中转段数组**（`isTransfer=true` 时非空）。
	//
	// 结构：**主字段（flightNo/depAirport/arrAirport/depTime/arrTime）= 第一段**，
	// `transferFlight[0]` = 第二段（实测 14 条中转**各 1 个中转段**）。
	// 每段结构与主字段同形（含自己的 cabin/buildPrice）。
	TransferFlight []rawFlight `json:"transferFlight"`
	// BuildPrice 是航司舱位基准价，**在航班顶层**（真实上游 49/49 条都在顶层，
	// cabin.buildPrice 反而 0/49 不存在）⇒ 只从 cabin 取会永远取不到（H3）。
	// 保留 cabin 侧兜底是为了兼容两种形态（顶层优先、cabin 兜底）。
	BuildPrice json.RawMessage `json:"buildPrice"`
	Cabin      rawCabin        `json:"cabin"`
}

// rawCabin 是舱位价格块。
type rawCabin struct {
	Price       json.RawMessage `json:"price"`
	TicketPrice json.RawMessage `json:"ticketPrice"`
	BuildPrice  json.RawMessage `json:"buildPrice"`
	SpecialType string          `json:"specialType"`
	Discount    json.RawMessage `json:"discount"`
}

// normalizeFlights 把原始航班压成归一化结构。
func normalizeFlights(raws []rawFlight, airlineNames, airportNames map[string]string) []Flight {
	out := make([]Flight, 0, len(raws))
	for _, raw := range raws {
		f := Flight{
			FlightNo:       raw.FlightNo,
			AirlineCode:    raw.AirlineCode,
			DepAirport:     raw.DepAirport,
			ArrAirport:     raw.ArrAirport,
			DepTerminal:    raw.DepTerm,
			ArrTerminal:    raw.ArrTerm,
			DepTime:        raw.DepTime,
			ArrTime:        raw.ArrTime,
			FlightType:     raw.FlightType,
			Cabin:          raw.Cabin.SpecialType,
			DepAirportName: airportNames[raw.DepAirport],
			ArrAirportName: airportNames[raw.ArrAirport],
		}
		if text, ok := rawText(raw.Cabin.Discount); ok {
			f.Discount = text
		}
		if f.DepAirportName == "" {
			f.DepAirportName = raw.DepAirport
		}
		if f.ArrAirportName == "" {
			f.ArrAirportName = raw.ArrAirport
		}
		f.Airline = airlineNames[raw.AirlineCode]
		if f.Airline == "" {
			f.Airline = raw.AirlineCode
		}
		if stops, ok := stopsOf(raw.Stop); ok {
			f.Stops = stops
		}
		// 价格两级回退：price → ticketPrice（buildPrice 不作对外价）。
		if cents, source, ok := fallbackPrice(raw.Cabin); ok {
			f.PriceCents = cents
			f.PriceSource = source
			f.HasPrice = true
		}
		// buildPrice 另作独立字段返回（不参与排序，AC-2.3）。
		// 层级：航班顶层优先、cabin 兜底（真实上游在顶层）。
		if cents, ok := amountOf(buildPriceOf(raw)); ok {
			f.BuildPriceCents = cents
			f.HasBuildPrice = true
		}
		f.DurationMin = durationMinutes(raw.DepTime, raw.ArrTime)
		if raw.IsTransfer && len(raw.TransferFlight) > 0 {
			// 中转方案：主字段 = 第一段，transferFlight[] = 后续段。
			applyTransfer(&f, raw, airlineNames, airportNames)
		}
		out = append(out, f)
	}
	return out
}

// applyTransfer 把中转方案展开成多段（主字段=第一段，transferFlight[]=后续段）。
//
// 每段有自己的航班号/机场/时刻/时长；`Stops` 取各段之和；
// `TransferCities` 取各中转站的**城市名**（airportMap 查不到时用机场码）。
// 门到门时长 = 末段落地 − 首段起飞（两段时刻都拿得到时）。
func applyTransfer(f *Flight, raw rawFlight, airlineNames, airportNames map[string]string) {
	f.IsTransfer = true
	segs := []Segment{segmentOf(f, raw, airlineNames, airportNames, f.PriceCents, f.HasPrice)}
	for _, tf := range raw.TransferFlight {
		tfFlight := Flight{
			FlightNo: tf.FlightNo, AirlineCode: tf.AirlineCode,
			DepAirport: tf.DepAirport, ArrAirport: tf.ArrAirport,
			DepTerminal: tf.DepTerm, ArrTerminal: tf.ArrTerm,
			DepTime: tf.DepTime, ArrTime: tf.ArrTime,
			FlightType: tf.FlightType, Cabin: tf.Cabin.SpecialType,
			Airline: airlineNames[tf.AirlineCode], Stops: 0,
		}
		if tfFlight.Airline == "" {
			tfFlight.Airline = tf.AirlineCode
		}
		if n, ok := stopsOf(tf.Stop); ok {
			tfFlight.Stops = n
		}
		if cents, source, ok := fallbackPrice(tf.Cabin); ok {
			tfFlight.PriceCents, tfFlight.PriceSource, tfFlight.HasPrice = cents, source, true
		}
		tfFlight.DurationMin = durationMinutes(tf.DepTime, tf.ArrTime)
		segs = append(segs, segmentOf(&tfFlight, tf, airlineNames, airportNames,
			tfFlight.PriceCents, tfFlight.HasPrice))
	}
	f.Segments = segs
	// stops = 各段经停之和
	total := 0
	for _, sg := range segs {
		total += sg.Stops
	}
	f.Stops = total
	// 中转城市：各段之间的衔接点（上一段到达 = 下一段出发的城市）
	for i := 0; i+1 < len(segs); i++ {
		name := airportNames[segs[i].ArrAirport]
		if name == "" {
			name = segs[i].ArrAirport
		}
		f.TransferCities = append(f.TransferCities, name)
	}
	// 门到门时长：末段落地 − 首段起飞
	if len(segs) >= 2 {
		first, ok1 := parseFlightTime(segs[0].DepTime)
		last, ok2 := parseFlightTime(segs[len(segs)-1].ArrTime)
		if ok1 && ok2 {
			m := int(last.Sub(first).Minutes())
			if m >= 0 {
				f.DurationMin = &m
			}
		}
	}
}

// segmentOf 从一条（已归一化的）航班造一个航段。
func segmentOf(f *Flight, raw rawFlight, airlineNames, airportNames map[string]string,
	priceCents int64, hasPrice bool) Segment {
	return Segment{
		FlightNo: f.FlightNo, Airline: f.Airline, AirlineCode: f.AirlineCode,
		DepAirport: f.DepAirport, DepTerminal: f.DepTerminal, DepTime: f.DepTime,
		ArrAirport: f.ArrAirport, ArrTerminal: f.ArrTerminal, ArrTime: f.ArrTime,
		DurationMin: f.DurationMin, Aircraft: f.FlightType, Stops: f.Stops,
		Cabin: f.Cabin, PriceCents: priceCents, HasPrice: hasPrice,
	}
}

// stopsOf 把上游的 stop 字段解析成经停次数。
//
// **两种形态都认**：数字（真实上游形态，归档 49/49 条）与字符串（历史形态）。
// 走本包既有的 rawText 手法：数字 → 数字文本、字符串 → 字符串内容。
//
// 解析不出（null / 空 / 布尔 / 非法串 / 负数）⇒ 返回 false，
// 由调用方**保持零值**（f.Stops 留 0）。
//
// ⚠️ Stops 是普通 int、**没有「未知」表示位** ⇒ 「解析不出」与「真的是 0（直飞）」
// 对外不可分辨（既有行为，本次修复未改；对外形态是 int，与 PRD §3.2 的样例一致）。
func stopsOf(raw json.RawMessage) (int, bool) {
	text, ok := rawText(raw)
	if !ok {
		return 0, false
	}
	stops, err := strconv.Atoi(strings.TrimSpace(text))
	if err != nil || stops < 0 {
		return 0, false
	}
	return stops, true
}

// buildPriceOf 取 buildPrice 的原始值：**航班顶层优先、cabin 兜底**。
//
// 真实上游把 buildPrice 放在**航班顶层**（归档真实载荷 49/49 条在顶层、
// cabin.buildPrice 0/49 不存在）⇒ 只从 cabin 取会永远取不到。
// 顶层缺失 / null / 非数字时回落到 cabin，两种形态都兼容。
func buildPriceOf(raw rawFlight) json.RawMessage {
	if _, ok := amountOf(raw.BuildPrice); ok {
		return raw.BuildPrice
	}
	return raw.Cabin.BuildPrice
}

// fallbackPrice 按 price → ticketPrice 的顺序取第一个可用价格（分）。
//
// **只有两级**（PM 裁定 2026-12-06）：两级都拿不到 ⇒ 这条**没有对外价格**
// （返回 false），由上层按「无价即该条目不出现」处理（PRD §3.2 的 totalPrice 行：
// 任何渠道都必须能给出 totalPrice；无价时该条目不出现，不留 null 占位）。
//
// buildPrice 无论有没有都**不参与**对外价：它是航司舱位基准价（不含附加费），
// 只作独立字段透出。
func fallbackPrice(cabin rawCabin) (int64, string, bool) {
	for _, candidate := range []struct {
		name string
		raw  json.RawMessage
	}{
		{priceSourcePrice, cabin.Price},
		{priceSourceTicketPrice, cabin.TicketPrice},
	} {
		if cents, ok := amountOf(candidate.raw); ok {
			return cents, candidate.name, true
		}
	}
	return 0, "", false
}

// amountOf 把一个价格字段解析成整数分（分）。
//
// 数字与数字字符串都支持；null、空串、非法串、非数字一律返回 false（按「拿不到价」处理）。
func amountOf(raw json.RawMessage) (int64, bool) {
	text, ok := rawText(raw)
	if !ok {
		return 0, false
	}
	f, err := strconv.ParseFloat(strings.TrimSpace(text), 64)
	if err != nil {
		return 0, false
	}
	cents, err := price.YuanToCents(f)
	if err != nil {
		return 0, false
	}
	return cents, true
}

// rawText 把 JSON 原始值取成文本形态。
//
// 数字 → 数字文本；字符串 → 字符串内容；null / 空 / 布尔 → false。
func rawText(raw json.RawMessage) (string, bool) {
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
	switch string(trimmed) {
	case "null", "true", "false":
		return "", false
	}
	return string(trimmed), true
}

// durationMinutes 由起降时刻算飞行时长（分钟）；时刻缺失或异常时返回 nil。
func durationMinutes(depTime, arrTime string) *int {
	dep, ok := parseFlightTime(depTime)
	if !ok {
		return nil
	}
	arr, ok := parseFlightTime(arrTime)
	if !ok {
		return nil
	}
	minutes := int(arr.Sub(dep).Minutes())
	if minutes < 0 {
		return nil
	}
	return &minutes
}

// parseFlightTime 解析飞猪的起降时刻（"YYYY-MM-DD HH:MM:SS"，也兼容不带秒的写法）。
func parseFlightTime(raw string) (time.Time, bool) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return time.Time{}, false
	}
	for _, layout := range []string{"2006-01-02 15:04:05", "2006-01-02 15:04"} {
		if t, err := time.Parse(layout, trimmed); err == nil {
			return t, true
		}
	}
	return time.Time{}, false
}

// 上游 errorMsg 的特征串（yaml 的 errors 段）。
const (
	// msgCityNotFound 是「城市码查不到」的信号：传了 IATA 码而非飞猪城市码，或没传中文名。
	msgCityNotFound = "查不到城市信息"
	// msgNoFlights 是「该筛选条件下没有航班」：无数据，不是错误。
	msgNoFlights = "没有查询到满足您筛选条件的航班"
)

// errorMsgOf 取响应里的 errorMsg。
func errorMsgOf(top map[string]json.RawMessage) (string, bool) {
	raw, ok := top["errorMsg"]
	if !ok {
		return "", false
	}
	text, ok := rawText(raw)
	if !ok {
		return "", false
	}
	return text, true
}

// mapErrorMsg 把上游 errorMsg 映射成本服务的错误分类。
//
//   - 「查不到城市信息」→ apperr.ErrNotFound（PRD §4.0：城市/机场解析不到）；
//   - 「没有查询到满足您筛选条件的航班」→ nil（无数据，不是错误）；
//   - 其余文案 → apperr.ErrUpstreamParamError（上游参数校验失败，不重试）。
func mapErrorMsg(msg string) error {
	switch {
	case strings.Contains(msg, msgCityNotFound):
		return apperr.New(apperr.ErrNotFound, apperr.ClassNotFound,
			string(channelid.FliggyDomestic), opSearchOW,
			"飞猪城市码解析不到（上游提示："+msg+"）")
	case strings.Contains(msg, msgNoFlights):
		return nil
	default:
		return apperr.New(apperr.ErrUpstreamParamError, apperr.ClassUpstream,
			string(channelid.FliggyDomestic), opSearchOW,
			"上游返回错误："+msg)
	}
}

// decodeObject 把响应体解成顶层对象。
//
// 不是 JSON（或 JSONP）时一律报上游结构变更，绝不静默返回空。
func decodeObject(body []byte, op string) (map[string]json.RawMessage, error) {
	trimmed := bytes.TrimSpace(body)
	if len(trimmed) == 0 {
		return nil, upstreamChanged(op, "上游响应体为空")
	}
	var top map[string]json.RawMessage
	if err := json.Unmarshal(trimmed, &top); err != nil {
		fixed, perr := httpx.ParseJSONP(trimmed)
		if perr != nil {
			return nil, upstreamChanged(op, "响应既不是 JSON 也不是 JSONP")
		}
		if err := json.Unmarshal(fixed, &top); err != nil {
			return nil, upstreamChanged(op, "上游响应结构与预期不符")
		}
	}
	return top, nil
}

// upstreamChanged 构造「上游结构变了」错误。
func upstreamChanged(op, detail string) error {
	return apperr.New(apperr.ErrUpstreamChanged, apperr.ClassParse,
		string(channelid.FliggyDomestic), op,
		"上游响应结构与预期不符："+detail)
}
