package fliggy

import (
	"context"
	"errors"
	"io"
	"net/http"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"flight-mcp/internal/apperr"
	"flight-mcp/internal/channel"
	"flight-mcp/internal/channelid"
	"flight-mcp/internal/httpx"
	"flight-mcp/internal/price"
)

// 本文件是飞猪适配器的**离线契约测试**：只打本地假上游（httpx.Options.Transport 注入
// RoundTripper），绝不出网。断言两件事：
//
//  1. 请求 URL / query / 请求头与参考实现（reference/python/qunar_flight/fliggy_client.py）
//     逐项一致；
//  2. 解析出的航班与价格与 testdata/ 下的夹具逐条一致。
//
// 铁律：全程只用假值，不构造、不读取、不断言任何真实凭证。

// fliggyFakeTransport 是可注入的假上游。
type fliggyFakeTransport struct {
	mu sync.Mutex
	// requests 是已发出的请求（按顺序）。
	requests []*http.Request
	// handler 按「本次是第几次请求（从 1 开始）」造响应。
	handler func(count int, req *http.Request) (*http.Response, error)
}

// RoundTrip 实现 http.RoundTripper：记录请求并交给 handler 造响应。
func (t *fliggyFakeTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	t.mu.Lock()
	t.requests = append(t.requests, req)
	count := len(t.requests)
	t.mu.Unlock()
	if t.handler == nil {
		return fliggyResponse(http.StatusNotFound, "no handler", nil), nil
	}
	return t.handler(count, req)
}

// request 返回第 i 个请求（从 0 开始）。
func (t *fliggyFakeTransport) request(i int) *http.Request {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.requests[i]
}

// countPath 返回打到某个路径的请求数。
func (t *fliggyFakeTransport) countPath(path string) int {
	t.mu.Lock()
	defer t.mu.Unlock()
	n := 0
	for _, req := range t.requests {
		if req.URL.Path == path {
			n++
		}
	}
	return n
}

// fliggyResponse 造一个上游响应。
func fliggyResponse(status int, body string, headers map[string]string) *http.Response {
	h := http.Header{}
	for k, v := range headers {
		h.Set(k, v)
	}
	return &http.Response{
		StatusCode: status,
		Status:     http.StatusText(status),
		Header:     h,
		Body:       io.NopCloser(strings.NewReader(body)),
	}
}

// fliggyFixture 读夹具文件。
func fliggyFixture(t *testing.T, name string) string {
	t.Helper()
	raw, err := os.ReadFile("testdata/" + name)
	if err != nil {
		t.Fatalf("读取夹具 %s 失败：%v", name, err)
	}
	return string(raw)
}

// fliggyNewAdapter 用假上游造一个飞猪适配器（注入假时钟：不真睡、不出网）。
func fliggyNewAdapter(t *testing.T, transport *fliggyFakeTransport) *Adapter {
	t.Helper()
	opts := httpx.Options{
		Transport: transport,
		Sleep:     func(time.Duration) {},
	}
	return New(httpx.Config{}, opts)
}

// fliggyCityBody 是按城市名返回城市码的假上游响应（夹具里没有的城市用这个）。
func fliggyCityBody(name, code string) string {
	return `{"result":[{"cityCode":"` + code + `","cityName":"` + name + `","py":"x","hasAirport":true,"isProvince":false}]}`
}

// fliggyCityResponse 按 q 参数造城市解析的响应（夹具里没有的城市用这个）。
func fliggyCityResponse(cities map[string]string, req *http.Request) *http.Response {
	if req.URL.Path != "/city_search.do" {
		return fliggyResponse(http.StatusNotFound, "unexpected path "+req.URL.Path, nil)
	}
	q := req.URL.Query().Get("q")
	code, ok := cities[q]
	if !ok {
		return fliggyResponse(http.StatusOK, `{"result":[]}`, nil)
	}
	return fliggyResponse(http.StatusOK, fliggyCityBody(q, code), nil)
}

// fliggyCityHandler 造一个「按 q 参数返回城市码」的城市解析上游。
func fliggyCityHandler(cities map[string]string) func(int, *http.Request) (*http.Response, error) {
	return func(count int, req *http.Request) (*http.Response, error) {
		return fliggyCityResponse(cities, req), nil
	}
}

// TestContract_FliggyAdapterIDAndRegistration 断言适配器的渠道标识与注册表登记。
func TestContract_FliggyAdapterIDAndRegistration(t *testing.T) {
	a := fliggyNewAdapter(t, &fliggyFakeTransport{})
	if got := a.ID(); got != channelid.FliggyDomestic {
		t.Errorf("ID() = %q，期望 %q", got, channelid.FliggyDomestic)
	}
	reg := channel.NewRegistry()
	if err := reg.Register(a); err != nil {
		t.Fatalf("登记适配器失败：%v", err)
	}
	got, ok := reg.Lookup(channelid.FliggyDomestic)
	if !ok {
		t.Fatal("登记后查不到 fliggy_domestic")
	}
	if got.ID() != channelid.FliggyDomestic {
		t.Errorf("注册表里取到的 ID = %q，期望 %q", got.ID(), channelid.FliggyDomestic)
	}
}

// TestContract_FliggyCitySearchRequestAndJSONP 断言 city_search 的请求与 JSONP 解析。
func TestContract_FliggyCitySearchRequestAndJSONP(t *testing.T) {
	transport := &fliggyFakeTransport{handler: func(int, *http.Request) (*http.Response, error) {
		return fliggyResponse(http.StatusOK, fliggyFixture(t, "jsonp_city_search.txt"), nil), nil
	}}
	a := fliggyNewAdapter(t, transport)

	airports, err := a.CitySearch(context.Background(), "西安")
	if err != nil {
		t.Fatalf("CitySearch 报错：%v", err)
	}
	req := transport.request(0)
	if req.URL.Path != "/city_search.do" {
		t.Errorf("路径 = %q，期望 /city_search.do", req.URL.Path)
	}
	query := req.URL.Query()
	for key, want := range map[string]string{
		"lines":          "10",
		"_input_charset": "utf-8",
		"needProvince":   "true",
		"q":              "西安",
		"callback":       "cb",
	} {
		if got := query.Get(key); got != want {
			t.Errorf("query %s = %q，期望 %q", key, got, want)
		}
	}
	if got := req.Header.Get("Referer"); got != "https://sjipiao.fliggy.com/" {
		t.Errorf("Referer = %q，期望站点根", got)
	}
	if got := req.Header.Get("Accept"); got != "application/json, text/javascript, */*; q=0.01" {
		t.Errorf("Accept = %q，期望与参考实现一致", got)
	}

	// JSONP 包裹必须被剥掉（夹具里是 cb({...})）。
	if len(airports) != 2 {
		t.Fatalf("解析出 %d 条，期望 2 条", len(airports))
	}
	if airports[0].Code != "SIA" || airports[0].Name != "西安" {
		t.Errorf("第 1 条 = %q/%q，期望 SIA/西安", airports[0].Code, airports[0].Name)
	}
	if airports[1].Code != "XIAN" {
		t.Errorf("第 2 条 = %q，期望 XIAN", airports[1].Code)
	}
}

// TestContract_FliggyResolveCity 断言城市码解析的三种情形。
func TestContract_FliggyResolveCity(t *testing.T) {
	transport := &fliggyFakeTransport{handler: fliggyCityHandler(map[string]string{"西安": "SIA"})}
	a := fliggyNewAdapter(t, transport)

	// 中文名 → 精确匹配的那条。
	city, err := a.ResolveCity(context.Background(), "西安")
	if err != nil {
		t.Fatalf("ResolveCity 报错：%v", err)
	}
	if city.Code != "SIA" || city.Name != "西安" {
		t.Errorf("解析结果 = %q/%q，期望 SIA/西安", city.Code, city.Name)
	}

	// 三字码：查不到就采信这个码（参考实现的兜底）。
	city, err = a.ResolveCity(context.Background(), "PEK")
	if err != nil {
		t.Fatalf("ResolveCity(三字码) 报错：%v", err)
	}
	if city.Code != "PEK" || city.Name != "PEK" {
		t.Errorf("三字码解析结果 = %q/%q，期望 PEK/PEK", city.Code, city.Name)
	}

	// 查不到城市 → NotFound。
	if _, err := a.ResolveCity(context.Background(), "火星"); !errors.Is(err, apperr.ErrNotFound) {
		t.Errorf("查不到城市的错误 = %v，期望 ErrNotFound", err)
	}
	// 入参为空 → InvalidArgument。
	if _, err := a.ResolveCity(context.Background(), "  "); !errors.Is(err, apperr.ErrInvalidInput) {
		t.Errorf("空入参的错误 = %v，期望 ErrInvalidInput", err)
	}
}

// TestContract_FliggySearchOWRequest 断言 searchow 的 query 与动态 Referer。
func TestContract_FliggySearchOWRequest(t *testing.T) {
	transport := &fliggyFakeTransport{handler: func(count int, req *http.Request) (*http.Response, error) {
		if req.URL.Path == "/city_search.do" {
			return fliggyCityResponse(map[string]string{"北京": "BJS", "杭州": "HGH"}, req), nil
		}
		return fliggyResponse(http.StatusOK, fliggyFixture(t, "search_two_flights.json"), nil), nil
	}}
	a := fliggyNewAdapter(t, transport)

	// ⚠️ 夹具 search_two_flights.json 的航班是 **PKX→HGH**（北京→杭州），
	// 所以查「北京→杭州」—— 查询城市必须与夹具航线一致，
	// 否则会被 filterForeignFlights 当成外来航班过滤掉（这正是它该做的事）。
	result, err := a.SearchOW(context.Background(), "北京", "杭州", "2026-12-21", false)
	if err != nil {
		t.Fatalf("SearchOW 报错：%v", err)
	}
	if len(result.Flights) != 2 {
		t.Fatalf("航班数 = %d，期望 2", len(result.Flights))
	}

	var searchReq *http.Request
	for i := range 4 {
		req := transport.request(i)
		if req.URL.Path == "/searchow/search.htm" {
			searchReq = req
			break
		}
	}
	if searchReq == nil {
		t.Fatal("没发出 searchow 请求")
	}
	query := searchReq.URL.Query()
	for key, want := range map[string]string{
		"tbpm":            "3",
		"tripType":        "0",
		"depCity":         "BJS",
		"depCityName":     "北京",
		"arrCity":         "HGH",
		"arrCityName":     "杭州",
		"depDate":         "2026-12-21",
		"searchSource":    "99",
		"needMemberPrice": "true",
		"_input_charset":  "utf-8",
	} {
		if got := query.Get(key); got != want {
			t.Errorf("query %s = %q，期望 %q", key, got, want)
		}
	}

	// Referer 必须是动态结果页 URL（带 tripType/depCity/arrCity/depDate）。
	wantReferer := "https://sjipiao.fliggy.com/homeow/trip_flight_search.htm" +
		"?tripType=0&depCity=BJS&arrCity=HGH&depDate=2026-12-21"
	if got := searchReq.Header.Get("Referer"); got != wantReferer {
		t.Errorf("Referer = %q，期望 %q", got, wantReferer)
	}
}

// TestContract_FliggyPriceFallback 断言价格**两级**回退与夹具一致
// （PM 裁定 2026-12-06：buildPrice 不作对外 totalPrice）。
func TestContract_FliggyPriceFallback(t *testing.T) {
	// ⚠️ 夹具 price_fallback.json 里的航班是 **SHA→PEK**（上海→北京），
	// 所以这里查「上海→北京」—— 查询城市必须与夹具航线一致，
	// 否则会被 filterForeignFlights 当成外来航班过滤掉（这正是它该做的事）。
	transport := &fliggyFakeTransport{handler: func(count int, req *http.Request) (*http.Response, error) {
		if req.URL.Path == "/city_search.do" {
			return fliggyCityResponse(map[string]string{"上海": "SHA", "北京": "PEK"}, req), nil
		}
		return fliggyResponse(http.StatusOK, fliggyFixture(t, "price_fallback.json"), nil), nil
	}}
	a := fliggyNewAdapter(t, transport)

	result, err := a.SearchOW(context.Background(), "上海", "北京", "2026-12-21", false)
	if err != nil {
		t.Fatalf("SearchOW 报错：%v", err)
	}
	if len(result.Flights) != 2 {
		t.Fatalf("航班数 = %d，期望 2", len(result.Flights))
	}

	// 第 1 条只有 buildPrice（450 元）⇒ **没有对外价格**：
	// buildPrice 是航司舱位基准价（不含附加费），当总价会让用户看到的价低于真实到手价。
	// 但它仍作为独立字段透出（AC-2.3）。
	first := result.Flights[0]
	if first.HasPrice {
		t.Errorf("第 1 条只有 buildPrice，却给出了对外价 %d 分（来源 %q）：期望无价",
			first.PriceCents, first.PriceSource)
	}
	if first.PriceCents != 0 {
		t.Errorf("第 1 条对外价 = %d 分，期望 0（无价）", first.PriceCents)
	}
	if first.PriceSource != "" {
		t.Errorf("第 1 条价格来源 = %q，期望空串（无价）", first.PriceSource)
	}
	if !first.HasBuildPrice || first.BuildPriceCents != 45000 {
		t.Errorf("第 1 条 buildPrice = %d 分（has=%v），期望 45000", first.BuildPriceCents, first.HasBuildPrice)
	}

	// 第 2 条只有 ticketPrice → 取 ticketPrice（400 元）。
	second := result.Flights[1]
	if !second.HasPrice || second.PriceCents != 40000 {
		t.Errorf("第 2 条价格 = %d 分（has=%v），期望 40000", second.PriceCents, second.HasPrice)
	}
	if second.PriceSource != priceSourceTicketPrice {
		t.Errorf("第 2 条价格来源 = %q，期望 %q", second.PriceSource, priceSourceTicketPrice)
	}
	if second.HasBuildPrice {
		t.Error("第 2 条没有 buildPrice，HasBuildPrice 必须是 false")
	}

	// 无价条目**不出现**在报价列表里（PRD §3.2 的 totalPrice 行：无价时该条目不出现、
	// 不留 null 占位）。
	quotes, qerr := result.Quotes(time.Unix(0, 0).UTC())
	if qerr != nil {
		t.Fatalf("Quotes 报错：%v", qerr)
	}
	if len(quotes) != 1 {
		t.Fatalf("报价数 = %d，期望 1（只有 buildPrice 的条目无价，不得出现）", len(quotes))
	}
	if quotes[0].TotalCents != 40000 {
		t.Errorf("报价总价 = %d 分，期望 40000（ticketPrice）", quotes[0].TotalCents)
	}
}

// TestContract_FliggyBuildPriceNeverBecomesTotalPrice 单独锁住 PM 裁定：
// 只有 buildPrice 的航班，Quote 必须报「无数据」，绝不拿舱位基准价充当总价。
func TestContract_FliggyBuildPriceNeverBecomesTotalPrice(t *testing.T) {
	f := Flight{
		FlightNo:        "MU5101",
		PriceCents:      0,
		HasPrice:        false,
		PriceSource:     "",
		BuildPriceCents: 45000,
		HasBuildPrice:   true,
	}
	if _, err := f.Quote("2026-12-21", time.Unix(0, 0).UTC()); !errors.Is(err, apperr.ErrNoData) {
		t.Errorf("只有 buildPrice 的航班报价错误 = %v，期望 ErrNoData（不得拿舱位基准价当总价）", err)
	}
}

// TestContract_FliggyPricePreferredOverFallback 断言 cabin.price 存在时优先取它。
func TestContract_FliggyPricePreferredOverFallback(t *testing.T) {
	transport := &fliggyFakeTransport{handler: func(count int, req *http.Request) (*http.Response, error) {
		if req.URL.Path == "/city_search.do" {
			return fliggyCityResponse(map[string]string{"北京": "BJS", "杭州": "HGH"}, req), nil
		}
		return fliggyResponse(http.StatusOK, fliggyFixture(t, "search_two_flights.json"), nil), nil
	}}
	a := fliggyNewAdapter(t, transport)

	// ⚠️ 夹具 search_two_flights.json 的航班是 **PKX→HGH**（北京→杭州），
	// 所以查「北京→杭州」—— 查询城市必须与夹具航线一致，
	// 否则会被 filterForeignFlights 当成外来航班过滤掉（这正是它该做的事）。
	result, err := a.SearchOW(context.Background(), "北京", "杭州", "2026-12-21", false)
	if err != nil {
		t.Fatalf("SearchOW 报错：%v", err)
	}
	first := result.Flights[0]
	if first.PriceCents != 33000 {
		t.Errorf("价格 = %d 分，期望 33000（cabin.price = 330）", first.PriceCents)
	}
	if first.PriceSource != priceSourcePrice {
		t.Errorf("价格来源 = %q，期望 %q", first.PriceSource, priceSourcePrice)
	}
	second := result.Flights[1]
	if second.PriceCents != 40000 {
		t.Errorf("第 2 条价格 = %d 分，期望 40000（cabin.ticketPrice = 400）", second.PriceCents)
	}
	if second.PriceSource != priceSourceTicketPrice {
		t.Errorf("第 2 条价格来源 = %q，期望 %q", second.PriceSource, priceSourceTicketPrice)
	}
	// 航司名 / 机场名走 aircodeNameMap / airportMap。
	if first.Airline != "南方航空" {
		t.Errorf("航司名 = %q，期望 %q", first.Airline, "南方航空")
	}
	if first.DepAirportName != "北京大兴" || first.ArrAirportName != "杭州萧山" {
		t.Errorf("机场名 = %q/%q，期望 北京大兴/杭州萧山", first.DepAirportName, first.ArrAirportName)
	}
	if first.Cabin != "经济舱" {
		t.Errorf("舱位 = %q，期望 %q", first.Cabin, "经济舱")
	}
	if first.Discount != "8.5" {
		t.Errorf("折扣原文 = %q，期望 %q", first.Discount, "8.5")
	}
	// 时刻与时长（PRD §7.6：只有飞猪国内有时刻）。
	if first.DurationMin == nil {
		t.Fatal("时长不该为 nil")
	}
	if got := *first.DurationMin; got != 125 {
		t.Errorf("时长 = %d 分钟，期望 125（21:30 → 23:35）", got)
	}
	if first.Stops != 0 {
		t.Errorf("经停 = %d，期望 0", first.Stops)
	}
}

// TestContract_FliggyStopAcceptsNumberAndBuildPriceAtFlightTop 锁住两个真实上游形态：
//
//  1. data.flight[].stop 上游给的是**数字**（归档真实国内载荷 49/49 条为 JSON number）。
//     声明成 string 会让 Go 的 json.Unmarshal **整个 flight[] 数组失败** ⇒ 整包 parse 失败、
//     49 条航班一起归零（根因见 docs/fliggy-parse-offline-analysis.md §2 H1）。
//     数字与字符串两种形态都必须能解析。
//  2. buildPrice 在**航班顶层**（不在 cabin 里；归档真实载荷顶层 49/49、cabin 0/49）
//     ⇒ 只从 cabin 取会永远取不到（同文 §2 H3）。
func TestContract_FliggyStopAcceptsNumberAndBuildPriceAtFlightTop(t *testing.T) {
	transport := &fliggyFakeTransport{handler: func(count int, req *http.Request) (*http.Response, error) {
		if req.URL.Path == "/city_search.do" {
			return fliggyCityResponse(map[string]string{"广州": "CAN", "成都": "CTU"}, req), nil
		}
		return fliggyResponse(http.StatusOK, fliggyFixture(t, "search_stop_numeric.json"), nil), nil
	}}
	a := fliggyNewAdapter(t, transport)

	result, err := a.SearchOW(context.Background(), "广州", "成都", "2026-12-21", false)
	if err != nil {
		t.Fatalf("SearchOW 报错：%v", err)
	}
	if len(result.Flights) != 3 {
		t.Fatalf("航班数 = %d，期望 3", len(result.Flights))
	}

	// 第 1 条：stop 是**数字** 0（真实上游形态）。
	first := result.Flights[0]
	if first.Stops != 0 {
		t.Errorf("第 1 条经停 = %d，期望 0（stop 为数字 0）", first.Stops)
	}
	if !first.HasPrice || first.PriceCents != 25000 {
		t.Errorf("第 1 条对外价 = %d 分（has=%v），期望 25000", first.PriceCents, first.HasPrice)
	}
	// buildPrice 在**航班顶层**（190 元）⇒ 必须拿到。
	if !first.HasBuildPrice || first.BuildPriceCents != 19000 {
		t.Errorf("第 1 条 buildPrice = %d 分（has=%v），期望 19000（航班顶层）",
			first.BuildPriceCents, first.HasBuildPrice)
	}

	// 第 2 条：stop 是**字符串** "1"（历史形态）⇒ 字符串形态不能被改坏。
	second := result.Flights[1]
	if second.Stops != 1 {
		t.Errorf("第 2 条经停 = %d，期望 1（stop 为字符串 \"1\"）", second.Stops)
	}
	if !second.HasPrice || second.PriceCents != 48000 {
		t.Errorf("第 2 条对外价 = %d 分（has=%v），期望 48000（ticketPrice）", second.PriceCents, second.HasPrice)
	}
	// buildPrice 只在 cabin 里 ⇒ 顶层取不到时兜底到 cabin。
	if !second.HasBuildPrice || second.BuildPriceCents != 30000 {
		t.Errorf("第 2 条 buildPrice = %d 分（has=%v），期望 30000（cabin 兜底）",
			second.BuildPriceCents, second.HasBuildPrice)
	}

	// 第 3 条：stop 是 null ⇒ 解析不出就**保持零值**，不报错、也不把失败当成 0 语义。
	third := result.Flights[2]
	if third.Stops != 0 {
		t.Errorf("第 3 条经停 = %d，期望 0（stop 为 null，保持零值）", third.Stops)
	}
	if !third.HasPrice || third.PriceCents != 61000 {
		t.Errorf("第 3 条对外价 = %d 分（has=%v），期望 61000", third.PriceCents, third.HasPrice)
	}
	if third.HasBuildPrice {
		t.Errorf("第 3 条没有 buildPrice，HasBuildPrice 必须是 false（却拿到 %d 分）", third.BuildPriceCents)
	}
}

// TestContract_FliggyBuildPriceNotUsedForSorting 断言 buildPrice 不参与排序（AC-2.3）。
func TestContract_FliggyBuildPriceNotUsedForSorting(t *testing.T) {
	// 两条航班：A 的到手价 330、buildPrice 100；B 的到手价 400、buildPrice 50。
	// buildPrice 更低的那条**不能**因此排到前面。
	body := `{"data":{"aircodeNameMap":{},"airportMap":{},"flight":[
		{"flightNo":"A1","depTime":"2026-12-21 08:00:00","arrTime":"2026-12-21 10:00:00",
		 "depAirport":"SHA","arrAirport":"HGH","stop":"0","flightType":"A320",
		 "cabin":{"price":330,"buildPrice":100,"specialType":"经济舱","discount":"8.5"}},
		{"flightNo":"B1","depTime":"2026-12-21 09:00:00","arrTime":"2026-12-21 11:00:00",
		 "depAirport":"SHA","arrAirport":"HGH","stop":"0","flightType":"B737",
		 "cabin":{"price":400,"buildPrice":50,"specialType":"经济舱","discount":"8.0"}}]}}`
	transport := &fliggyFakeTransport{handler: func(count int, req *http.Request) (*http.Response, error) {
		if req.URL.Path == "/city_search.do" {
			return fliggyCityResponse(map[string]string{"上海": "SHA", "杭州": "HGH"}, req), nil
		}
		return fliggyResponse(http.StatusOK, body, nil), nil
	}}
	a := fliggyNewAdapter(t, transport)

	result, err := a.SearchOW(context.Background(), "上海", "杭州", "2026-12-21", false)
	if err != nil {
		t.Fatalf("SearchOW 报错：%v", err)
	}
	quotes, qerr := result.Quotes(time.Unix(0, 0).UTC())
	if qerr != nil {
		t.Fatalf("Quotes 报错：%v", qerr)
	}
	if len(quotes) != 2 {
		t.Fatalf("报价数 = %d，期望 2", len(quotes))
	}
	offers := []price.Offer{
		{Channel: channelid.FliggyDomestic, Quote: quotes[0]},
		{Channel: channelid.FliggyDomestic, Quote: quotes[1]},
	}
	sorted := price.SortOffers(offers)
	if sorted[0].Quote.TotalCents != 33000 {
		t.Errorf("排序第一位总价 = %d 分，期望 33000（按到手价排，不看 buildPrice）", sorted[0].Quote.TotalCents)
	}
	// buildPrice 仍是独立字段，不影响排序键。
	if quotes[0].TotalCents != 33000 {
		t.Errorf("第 1 条总价 = %d 分，期望 33000", quotes[0].TotalCents)
	}
}

// TestContract_FliggyQuoteStampsFixedBasis 断言报价盖的是 price 包的唯一口径常量。
func TestContract_FliggyQuoteStampsFixedBasis(t *testing.T) {
	f := Flight{
		FlightNo:    "MU5101",
		Airline:     "东方航空",
		DepAirport:  "SHA",
		ArrAirport:  "PEK",
		Cabin:       "经济舱",
		PriceCents:  25000,
		HasPrice:    true,
		PriceSource: priceSourcePrice,
	}
	duration := 140
	f.DurationMin = &duration

	q, err := f.Quote("2026-12-21", time.Unix(0, 0).UTC())
	if err != nil {
		t.Fatalf("Quote 报错：%v", err)
	}
	if q.Channel != channelid.FliggyDomestic {
		t.Errorf("Channel = %q，期望 %q", q.Channel, channelid.FliggyDomestic)
	}
	if q.Kind != price.KindFlightDetail {
		t.Errorf("Kind = %q，期望 %q", q.Kind, price.KindFlightDetail)
	}
	if q.PriceBasis != price.PriceBasisTaxExcluded {
		t.Errorf("PriceBasis = %q，期望 %q（2026-12-12 实测确证为不含税）", q.PriceBasis, price.PriceBasisTaxExcluded)
	}
	if q.Note != "飞猪为票面价口径，不含机建与燃油；与航线级聚合价粒度不同，不可直接相减" {
		t.Errorf("Note = %q，期望 PRD §3.2 原文", q.Note)
	}
	if q.DetailLevel != price.DetailLevelList {
		t.Errorf("DetailLevel = %q，期望 %q", q.DetailLevel, price.DetailLevelList)
	}
	if q.TotalCents != 25000 || q.FareCents != 25000 || q.TaxCents != 0 {
		t.Errorf("金额 = %d/%d/%d，期望 25000/25000/0", q.TotalCents, q.FareCents, q.TaxCents)
	}
	if q.PriceBreakdownKnown {
		t.Error("飞猪国内拿不到票面/税拆分，PriceBreakdownKnown 必须是 false")
	}
	if q.Cabin != "经济舱" {
		t.Errorf("Cabin = %q，期望 %q", q.Cabin, "经济舱")
	}
	if q.TotalDurationMin == nil || *q.TotalDurationMin != 140 {
		t.Errorf("TotalDurationMin = %v，期望 140", q.TotalDurationMin)
	}
	if q.Currency != price.CurrencyCNY {
		t.Errorf("Currency = %q，期望 CNY", q.Currency)
	}
	if q.Passenger.Adult != 1 {
		t.Errorf("Adult = %d，期望 1", q.Passenger.Adult)
	}
	// ⚠️ **v1.18**：公式第二条件由「必须含税」改成「口径已确证」⇒
	// 飞猪国内（明细级 + tax_excluded）**现在可比**（由公式得出，适配器不参与判定）。
	if !price.QuoteComparable(q) {
		t.Error("fliggy_domestic 的报价（明细级 + 口径已确证）必须可比")
	}
	if !price.BasisComparable(channelid.FliggyDomestic) {
		t.Error("fliggy_domestic 的渠道常量必须可比")
	}
	// 但「口径未确证」（tax_unknown）的报价**仍不可比** —— 公式的第二条件。
	unknown := q
	unknown.PriceBasis = price.PriceBasisTaxUnknown
	if price.QuoteComparable(unknown) {
		t.Error("tax_unknown 的报价不得可比")
	}
}

// TestContract_FliggyNoPriceFlightIsNoData 断言没价格的航班不是错误。
func TestContract_FliggyNoPriceFlightIsNoData(t *testing.T) {
	f := Flight{FlightNo: "X1"}
	if _, err := f.Quote("2026-12-21", time.Now()); !errors.Is(err, apperr.ErrNoData) {
		t.Errorf("无价航班的错误 = %v，期望 ErrNoData", err)
	}
}

// TestContract_FliggyErrorMsgMapping 断言上游 errorMsg 的三种映射。
func TestContract_FliggyErrorMsgMapping(t *testing.T) {
	cases := []struct {
		name    string
		body    string
		wantErr error
	}{
		{
			name:    "城市码查不到",
			body:    fliggyFixture(t, "search_error.json"),
			wantErr: apperr.ErrNotFound,
		},
		{
			name:    "没有满足条件的航班 = 无数据",
			body:    `{"errorMsg":"没有查询到满足您筛选条件的航班"}`,
			wantErr: nil,
		},
		{
			name:    "其他上游错误",
			body:    `{"errorMsg":"系统繁忙，请稍后重试"}`,
			wantErr: apperr.ErrUpstreamParamError,
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			transport := &fliggyFakeTransport{handler: func(count int, req *http.Request) (*http.Response, error) {
				if req.URL.Path == "/city_search.do" {
					return fliggyCityResponse(map[string]string{"西安": "SIA", "杭州": "HGH"}, req), nil
				}
				return fliggyResponse(http.StatusOK, c.body, nil), nil
			}}
			a := fliggyNewAdapter(t, transport)

			result, err := a.SearchOW(context.Background(), "西安", "杭州", "2026-12-21", false)
			if c.wantErr == nil {
				if err != nil {
					t.Fatalf("无数据不该是错误，却报错：%v", err)
				}
				if len(result.Flights) != 0 {
					t.Errorf("航班数 = %d，期望 0", len(result.Flights))
				}
				return
			}
			if !errors.Is(err, c.wantErr) {
				t.Errorf("错误 = %v，期望 %v", err, c.wantErr)
			}
			if c.wantErr == apperr.ErrNotFound {
				if got := apperr.KindCode(err); got != "NotFound" {
					t.Errorf("对外 errorType = %q，期望 NotFound", got)
				}
			}
		})
	}
}

// TestContract_FliggyEmptyFlightListIsNoData 断言 data.flight 为空是无数据不是失败。
func TestContract_FliggyEmptyFlightListIsNoData(t *testing.T) {
	transport := &fliggyFakeTransport{handler: func(count int, req *http.Request) (*http.Response, error) {
		if req.URL.Path == "/city_search.do" {
			return fliggyCityResponse(map[string]string{"西安": "SIA", "杭州": "HGH"}, req), nil
		}
		return fliggyResponse(http.StatusOK, fliggyFixture(t, "search_empty.json"), nil), nil
	}}
	a := fliggyNewAdapter(t, transport)

	result, err := a.SearchOW(context.Background(), "西安", "杭州", "2026-12-21", false)
	if err != nil {
		t.Fatalf("data.flight 为空不该是错误，却报错：%v", err)
	}
	if len(result.Flights) != 0 {
		t.Errorf("航班数 = %d，期望 0", len(result.Flights))
	}
}

// TestContract_FliggyMissingStructureIsUpstreamChanged 断言结构变更显式报出来。
func TestContract_FliggyMissingStructureIsUpstreamChanged(t *testing.T) {
	cases := []struct {
		name string
		body string
	}{
		{"缺 data", `{}`},
		{"缺 data.flight", `{"data":{"aircodeNameMap":{}}}`},
		{"响应不是 JSON", `<html>not json</html>`},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			transport := &fliggyFakeTransport{handler: func(count int, req *http.Request) (*http.Response, error) {
				if req.URL.Path == "/city_search.do" {
					return fliggyCityResponse(map[string]string{"西安": "SIA", "杭州": "HGH"}, req), nil
				}
				return fliggyResponse(http.StatusOK, c.body, nil), nil
			}}
			a := fliggyNewAdapter(t, transport)

			_, err := a.SearchOW(context.Background(), "西安", "杭州", "2026-12-21", false)
			if err == nil {
				t.Fatal("结构变更必须显式报错，不得静默返回空")
			}
			if !errors.Is(err, apperr.ErrUpstreamChanged) {
				t.Errorf("错误 = %v，期望 ErrUpstreamChanged", err)
			}
		})
	}
}

// TestContract_FliggyX5IsChallenge 断言 x5 风控链路归 ChallengeRequired 且不重试。
func TestContract_FliggyX5IsChallenge(t *testing.T) {
	transport := &fliggyFakeTransport{handler: func(count int, req *http.Request) (*http.Response, error) {
		if req.URL.Path == "/city_search.do" {
			return fliggyCityResponse(map[string]string{"西安": "SIA", "杭州": "HGH"}, req), nil
		}
		return fliggyResponse(http.StatusOK, fliggyFixture(t, "x5_punish.json"), nil), nil
	}}
	a := fliggyNewAdapter(t, transport)

	_, err := a.SearchOW(context.Background(), "西安", "杭州", "2026-12-21", false)
	if err == nil {
		t.Fatal("x5 风控必须报错")
	}
	if !errors.Is(err, apperr.ErrRiskControl) {
		t.Errorf("错误 = %v，期望 ErrRiskControl", err)
	}
	if got := apperr.KindCode(err); got != "ChallengeRequired" {
		t.Errorf("对外 errorType = %q，期望 ChallengeRequired", got)
	}
	if got := transport.countPath("/searchow/search.htm"); got != 1 {
		t.Errorf("searchow 请求数 = %d，期望 1（人机验证不重试）", got)
	}
}

// TestContract_FliggyRetriesExactlyTwiceOn5xx 断言 5xx 退避重试恰好 2 次。
func TestContract_FliggyRetriesExactlyTwiceOn5xx(t *testing.T) {
	transport := &fliggyFakeTransport{handler: func(count int, req *http.Request) (*http.Response, error) {
		if req.URL.Path == "/city_search.do" {
			return fliggyCityResponse(map[string]string{"西安": "SIA", "杭州": "HGH"}, req), nil
		}
		return fliggyResponse(http.StatusInternalServerError, `{"data":{}}`, nil), nil
	}}
	a := fliggyNewAdapter(t, transport)

	_, err := a.SearchOW(context.Background(), "西安", "杭州", "2026-12-21", false)
	if err == nil {
		t.Fatal("5xx 必须报错")
	}
	if !errors.Is(err, apperr.ErrChannelUnavailable) {
		t.Errorf("错误 = %v，期望 ErrChannelUnavailable", err)
	}
	if got := transport.countPath("/searchow/search.htm"); got != 3 {
		t.Errorf("searchow 请求数 = %d，期望 3（首次 + 2 次退避重试）", got)
	}
}

// TestContract_FliggyDoesNotRetryOn4xx 断言 4xx 不重试。
func TestContract_FliggyDoesNotRetryOn4xx(t *testing.T) {
	transport := &fliggyFakeTransport{handler: func(count int, req *http.Request) (*http.Response, error) {
		if req.URL.Path == "/city_search.do" {
			return fliggyCityResponse(map[string]string{"西安": "SIA", "杭州": "HGH"}, req), nil
		}
		return fliggyResponse(http.StatusBadRequest, `{"data":{}}`, nil), nil
	}}
	a := fliggyNewAdapter(t, transport)

	_, err := a.SearchOW(context.Background(), "西安", "杭州", "2026-12-21", false)
	if err == nil {
		t.Fatal("4xx 必须报错")
	}
	if got := transport.countPath("/searchow/search.htm"); got != 1 {
		t.Errorf("searchow 请求数 = %d，期望 1（4xx 不重试）", got)
	}
}

// TestContract_FliggyRateLimitedNotRetried 断言 429 不重试且带 retryAfterSec。
func TestContract_FliggyRateLimitedNotRetried(t *testing.T) {
	transport := &fliggyFakeTransport{handler: func(count int, req *http.Request) (*http.Response, error) {
		if req.URL.Path == "/city_search.do" {
			return fliggyCityResponse(map[string]string{"西安": "SIA", "杭州": "HGH"}, req), nil
		}
		return fliggyResponse(http.StatusTooManyRequests, `{"data":{}}`,
			map[string]string{"Retry-After": "9"}), nil
	}}
	a := fliggyNewAdapter(t, transport)

	_, err := a.SearchOW(context.Background(), "西安", "杭州", "2026-12-21", false)
	if err == nil {
		t.Fatal("429 必须报错")
	}
	if !errors.Is(err, apperr.ErrRateLimited) {
		t.Errorf("错误 = %v，期望 ErrRateLimited", err)
	}
	if got := apperr.KindCode(err); got != "RateLimited" {
		t.Errorf("对外 errorType = %q，期望 RateLimited", got)
	}
	if got := apperr.RetryAfterOf(err); got != 9*time.Second {
		t.Errorf("retryAfter = %v，期望 9s", got)
	}
	if got := transport.countPath("/searchow/search.htm"); got != 1 {
		t.Errorf("searchow 请求数 = %d，期望 1（限流不重试）", got)
	}
}

// TestContract_FliggyInvalidDateRejected 断言日期格式非法返回 InvalidArgument。
func TestContract_FliggyInvalidDateRejected(t *testing.T) {
	a := fliggyNewAdapter(t, &fliggyFakeTransport{})
	_, err := a.SearchOW(context.Background(), "西安", "杭州", "2026/12/21", false)
	if !errors.Is(err, apperr.ErrInvalidInput) {
		t.Errorf("错误 = %v，期望 ErrInvalidInput", err)
	}
}

// TestContract_FliggyFiltersForeignCityFlights 守「适配器必须过滤掉非本航线航班」。
//
// 背景（真实 bug，2026-12-12 上海→南宁 2026-12-31 实测）：
// 上游 searchow 响应里**混入了其他城市的航班**（43 条里 14 条是 YCU/HFE/WNZ 等），
// 适配器不过滤 ⇒ 把「上海→运城 MU6731 2h20」当成「上海→南宁的最快直飞」对外给出。
//
// 判据：用响应自带的 `airportMap`（机场码→机场名）+ 到达城市名匹配：
//   - `arrAirport == arrCity.Code`（如 NNG == NNG）⇒ 本航线；
//   - `airportMap[arrAirport]` 含 `arrCity.Name`（如「南宁吴圩」含「南宁」）⇒ 本航线；
//   - 其余 ⇒ 外来航班，必须丢弃。
//
// 边界：`airportMap` 缺失 / 城市名为空 ⇒ **不过滤**（fail open，避免把全部航班误杀）。
func TestContract_FliggyFiltersForeignCityFlights(t *testing.T) {
	transport := &fliggyFakeTransport{handler: func(count int, req *http.Request) (*http.Response, error) {
		if req.URL.Path == "/city_search.do" {
			return fliggyCityResponse(map[string]string{"上海": "SHA", "南宁": "NNG"}, req), nil
		}
		return fliggyResponse(http.StatusOK,
			fliggyFixture(t, "search_foreign_city_mixed.json"), nil), nil
	}}
	a := fliggyNewAdapter(t, transport)

	result, err := a.SearchOW(context.Background(), "上海", "南宁", "2026-12-31", false)
	if err != nil {
		t.Fatalf("SearchOW 报错：%v", err)
	}

	// 4 条里只有 2 条到南宁（NNG）；MU6731（PVG→YCU）与 MU6581（PVG→HFE）必须被丢弃。
	if len(result.Flights) != 2 {
		t.Fatalf("航班数 = %d，期望 2（外来航班必须被过滤）", len(result.Flights))
	}
	for _, f := range result.Flights {
		if f.ArrAirport != "NNG" {
			t.Errorf("航班 %s 到达机场 = %q，期望 %q（外来航班未被过滤）",
				f.FlightNo, f.ArrAirport, "NNG")
		}
		if f.FlightNo == "MU6731" || f.FlightNo == "MU6581" {
			t.Errorf("外来航班 %s 未被过滤（它是 PVG→YCU/HFE，不是上海→南宁）", f.FlightNo)
		}
	}

	// 对外报价同样不得出现外来航班（route.arrAirport 必须是本航线机场）。
	quotes, qerr := result.Quotes(time.Unix(0, 0).UTC())
	if qerr != nil {
		t.Fatalf("Quotes 报错：%v", qerr)
	}
	if len(quotes) != 2 {
		t.Fatalf("报价数 = %d，期望 2", len(quotes))
	}
	for _, q := range quotes {
		if q.Route.ArrAirport != "NNG" {
			t.Errorf("报价 %s 的 route.arrAirport = %q，期望 %q", q.FlightNo, q.Route.ArrAirport, "NNG")
		}
	}
}

// TestContract_FliggyFiltersForeignDepartureCity 守**出发侧**也要过滤。
//
// 与 TestContract_FliggyFiltersForeignCityFlights 同一根因的另一半：
// 查询「上海→南宁」时，上游若混入「北京→南宁」的航班，同样必须丢弃
// （否则会把外地出发的航班当成查询航线的报价）。
func TestContract_FliggyFiltersForeignDepartureCity(t *testing.T) {
	transport := &fliggyFakeTransport{handler: func(count int, req *http.Request) (*http.Response, error) {
		if req.URL.Path == "/city_search.do" {
			return fliggyCityResponse(
				map[string]string{"上海": "SHA", "南宁": "NNG"}, req), nil
		}
		return fliggyResponse(http.StatusOK, fliggyFixture(t, "search_foreign_departure.json"), nil), nil
	}}
	a := fliggyNewAdapter(t, transport)

	result, err := a.SearchOW(context.Background(), "上海", "南宁", "2026-12-31", false)
	if err != nil {
		t.Fatalf("SearchOW 报错：%v", err)
	}
	// 夹具 3 条：PVG→NNG（本航线）、SHA→NNG（本航线）、PEK→NNG（外来出发地）。
	if len(result.Flights) != 2 {
		t.Fatalf("航班数 = %d，期望 2（外来出发航班必须被过滤）", len(result.Flights))
	}
	for _, f := range result.Flights {
		if f.DepAirport == "PEK" {
			t.Errorf("外来出发航班 %s（PEK→NNG）未被过滤", f.FlightNo)
		}
	}
}

// TestContract_FliggyKeepsFlightsWhenAirportMapIncomplete 守回归：
// **上游 `airportMap` 不完整时不得误杀本航线航班**。
//
// 背景（真实 bug，2026-12-13 上海→南宁 2026-12-31 实测）：
// 上游 `airportMap` 有 SHA/NNG/YCU 但**没有 PVG**（上海浦东）⇒
// 修复前的 `belongsToCity` 在 airportMap 查不到 PVG 时判为「外来」⇒
// **PVG 出发的 20 条本航线航班被误杀**，43 条只剩 9 条（只剩 SHA 出发的）。
//
// 修复后：airportMap **查不到**该机场码 ⇒ 无从判断 ⇒ **保留**（fail open）。
// 只有「airportMap 里有该机场、且名字明确不含城市名」才判为外来航班。
func TestContract_FliggyKeepsFlightsWhenAirportMapIncomplete(t *testing.T) {
	transport := &fliggyFakeTransport{handler: func(count int, req *http.Request) (*http.Response, error) {
		if req.URL.Path == "/city_search.do" {
			return fliggyCityResponse(
				map[string]string{"上海": "SHA", "南宁": "NNG"}, req), nil
		}
		return fliggyResponse(http.StatusOK,
			fliggyFixture(t, "search_incomplete_airportmap.json"), nil), nil
	}}
	a := fliggyNewAdapter(t, transport)

	result, err := a.SearchOW(context.Background(), "上海", "南宁", "2026-12-31", false)
	if err != nil {
		t.Fatalf("SearchOW 报错：%v", err)
	}

	// 夹具 3 条：PVG→NNG（airportMap 缺 PVG ⇒ 必须保留）、SHA→NNG（保留）、
	// PVG→YCU（airportMap 有 YCU「运城盐湖」不含「南宁」⇒ 必须丢）。
	if len(result.Flights) != 2 {
		t.Fatalf("航班数 = %d，期望 2（PVG 出发的本航线航班不得被误杀）", len(result.Flights))
	}
	var sawPVG bool
	for _, f := range result.Flights {
		if f.ArrAirport != "NNG" {
			t.Errorf("航班 %s 到达机场 = %q，期望 NNG（外来航班未被过滤）", f.FlightNo, f.ArrAirport)
		}
		if f.DepAirport == "PVG" {
			sawPVG = true
		}
	}
	if !sawPVG {
		t.Error("PVG 出发的本航线航班被误杀 —— airportMap 查不到 PVG 时必须 fail open 保留")
	}
}

// TestContract_FliggyParsesTransferFlight 守「中转方案必须解析为多段」。
//
// 背景（真实 bug，2026-12-13 上海→南宁 2026-12-31 实测）：
// 飞猪 searchow 对中转方案返回 `isTransfer=true` + `transferFlight[]`
// （主字段=第一段，transferFlight[0]=第二段）⇒ 43 条里 29 条直飞、14 条中转。
// 适配器原 `rawFlight` 缺这两个字段 ⇒ 中转方案被当成「第一段直飞」
// （MU6731 PVG→YCU 被当成「上海→南宁 2h20 直飞」），或被我加的过滤当外来航班丢弃。
//
// 期望：中转方案解析为 **2 段 segments**，`stops`=1，`transferCities` 含中转站，
// `totalDurationMin` = 末段落地 − 首段起飞（门到门）。
func TestContract_FliggyParsesTransferFlight(t *testing.T) {
	transport := &fliggyFakeTransport{handler: func(count int, req *http.Request) (*http.Response, error) {
		if req.URL.Path == "/city_search.do" {
			return fliggyCityResponse(
				map[string]string{"上海": "SHA", "南宁": "NNG"}, req), nil
		}
		return fliggyResponse(http.StatusOK,
			fliggyFixture(t, "search_transfer.json"), nil), nil
	}}
	a := fliggyNewAdapter(t, transport)

	result, err := a.SearchOW(context.Background(), "上海", "南宁", "2026-12-31", false)
	if err != nil {
		t.Fatalf("SearchOW 报错：%v", err)
	}
	// 3 条里：1 直飞 + 1 中转 保留，1 外来到达（HFE）丢弃。
	if len(result.Flights) != 2 {
		t.Fatalf("航班数 = %d，期望 2（直飞 + 中转；外来航班丢弃）", len(result.Flights))
	}

	quotes, qerr := result.Quotes(time.Unix(0, 0).UTC())
	if qerr != nil {
		t.Fatalf("Quotes 报错：%v", qerr)
	}
	var transfer *price.Quote
	for i := range quotes {
		if quotes[i].FlightNo == "MU6731" {
			transfer = &quotes[i]
		}
	}
	if transfer == nil {
		t.Fatal("中转航班 MU6731 未被解析出来")
	}
	// ⚠️ `stops` 是**经停次数**（同一航班号中途落地），中转（换乘）不是经停
	// ⇒ 中转方案各段都直飞时 stops=0，中转信息在 transferCities（出参层）。
	if transfer.Stops != 0 {
		t.Errorf("中转航班 stops = %d，期望 0（各段无经停；中转不是经停）", transfer.Stops)
	}
	if len(transfer.Segments) != 2 {
		t.Fatalf("中转航班 segments = %d 段，期望 2 段", len(transfer.Segments))
	}
	if transfer.Segments[0].FlightNo != "MU6731" || transfer.Segments[1].FlightNo != "ZH8173" {
		t.Errorf("航段航班号 = %s / %s，期望 MU6731 / ZH8173",
			transfer.Segments[0].FlightNo, transfer.Segments[1].FlightNo)
	}
	// 中转城市在 mcpserver 出参层由 segments 推导（price.Quote 不带该字段）⇒
	// 这里只断言内部层的两段航段，中转城市留给出参层用例覆盖。
	// 门到门：末段落地 14:30 − 首段起飞 06:40 = 470 分钟
	if transfer.TotalDurationMin == nil || *transfer.TotalDurationMin != 470 {
		t.Errorf("totalDurationMin = %v，期望 470（门到门）", transfer.TotalDurationMin)
	}
}
