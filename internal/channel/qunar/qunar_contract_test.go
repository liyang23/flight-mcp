package qunar

import (
	"context"
	"encoding/json"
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
	"flight-mcp/internal/geo"
	"flight-mcp/internal/httpx"
	"flight-mcp/internal/price"
)

// 本文件是去哪儿适配器的**离线契约测试**：只打本地假上游（httpx.Options.Transport 注入
// RoundTripper），绝不出网。断言两件事：
//
//  1. 请求 URL / query / 关键参数与参考实现（reference/python/qunar_flight/qunar_client.py）
//     逐项一致；
//  2. 解析出的报价与 testdata/ 下的夹具逐条一致。
//
// 铁律：全程只用假值，不构造、不读取、不断言任何真实凭证。

// qunarFakeTransport 是可注入的假上游。
type qunarFakeTransport struct {
	mu sync.Mutex
	// requests 是已发出的请求（按顺序）。
	requests []*http.Request
	// bodies 是每个请求的请求体原文（GET 为空串）。
	bodies []string
	// handler 按「本次是第几次请求（从 1 开始）」造响应；body 是该请求的请求体原文。
	handler func(count int, req *http.Request, body string) (*http.Response, error)
}

// RoundTrip 实现 http.RoundTripper：记录请求并交给 handler 造响应。
func (t *qunarFakeTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	var raw []byte
	if req.Body != nil {
		got, err := io.ReadAll(req.Body)
		if err != nil {
			return nil, err
		}
		_ = req.Body.Close()
		raw = got
	}
	t.mu.Lock()
	t.requests = append(t.requests, req)
	t.bodies = append(t.bodies, string(raw))
	count := len(t.requests)
	body := string(raw)
	t.mu.Unlock()
	if t.handler == nil {
		return qunarResponse(http.StatusNotFound, "no handler", nil), nil
	}
	return t.handler(count, req, body)
}

// count 返回已发出的请求数。
func (t *qunarFakeTransport) count() int {
	t.mu.Lock()
	defer t.mu.Unlock()
	return len(t.requests)
}

// request 返回第 i 个请求（从 0 开始）。
func (t *qunarFakeTransport) request(i int) *http.Request {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.requests[i]
}

// body 返回第 i 个请求的请求体原文。
func (t *qunarFakeTransport) body(i int) string {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.bodies[i]
}

// qunarResponse 造一个上游响应。
func qunarResponse(status int, body string, headers map[string]string) *http.Response {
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

// qunarFixture 读夹具文件。
func qunarFixture(t *testing.T, name string) string {
	t.Helper()
	raw, err := os.ReadFile("testdata/" + name)
	if err != nil {
		t.Fatalf("读取夹具 %s 失败：%v", name, err)
	}
	return string(raw)
}

// qunarNewAdapter 用假上游造一个去哪儿适配器（注入假时钟：不真睡、不出网）。
func qunarNewAdapter(t *testing.T, transport *qunarFakeTransport) *Adapter {
	t.Helper()
	opts := httpx.Options{
		Transport: transport,
		Sleep:     func(time.Duration) {},
	}
	return New(httpx.Config{}, opts)
}

// qunarPriceHandler 造一个「按请求里的 flightCode 原样回价」的上游。
//
// priceOf 决定每个 flightCode 的价格文本；返回空串表示该条无价。
func qunarPriceHandler(priceOf func(code string) string) func(int, *http.Request, string) (*http.Response, error) {
	return func(count int, req *http.Request, body string) (*http.Response, error) {
		var payload struct {
			B struct {
				FlightInfo []struct {
					FlightCode string `json:"flightCode"`
				} `json:"flightInfo"`
			} `json:"b"`
		}
		if err := json.Unmarshal([]byte(body), &payload); err != nil {
			return qunarResponse(http.StatusBadRequest, "bad body", nil), nil
		}
		entries := map[string]any{}
		for _, item := range payload.B.FlightInfo {
			entries[item.FlightCode] = map[string]any{
				"flightCode": item.FlightCode,
				"price":      priceOf(item.FlightCode),
			}
		}
		resp, err := json.Marshal(map[string]any{
			"data": map[string]any{"asyncResultMap": entries},
		})
		if err != nil {
			return nil, err
		}
		return qunarResponse(http.StatusOK, string(resp), nil), nil
	}
}

// TestContract_QunarAdapterIDAndRegistration 断言适配器的渠道标识与注册表登记。
func TestContract_QunarAdapterIDAndRegistration(t *testing.T) {
	a := qunarNewAdapter(t, &qunarFakeTransport{})
	if got := a.ID(); got != channelid.QunarLowprice {
		t.Errorf("ID() = %q，期望 %q", got, channelid.QunarLowprice)
	}
	reg := channel.NewRegistry()
	if err := reg.Register(a); err != nil {
		t.Fatalf("登记适配器失败：%v", err)
	}
	got, ok := reg.Lookup(channelid.QunarLowprice)
	if !ok {
		t.Fatal("登记后查不到 qunar_lowprice")
	}
	if got.ID() != channelid.QunarLowprice {
		t.Errorf("注册表里取到的 ID = %q，期望 %q", got.ID(), channelid.QunarLowprice)
	}
}

// TestContract_QunarGetAsyncPriceRequestMatchesReference 断言请求与参考实现逐项一致。
func TestContract_QunarGetAsyncPriceRequestMatchesReference(t *testing.T) {
	transport := &qunarFakeTransport{handler: qunarPriceHandler(func(string) string { return "310" })}
	a := qunarNewAdapter(t, transport)

	prices, err := a.GetAsyncPrice(context.Background(), []string{"PEK_HGH_2026-12-21"})
	if err != nil {
		t.Fatalf("GetAsyncPrice 报错：%v", err)
	}
	if got := prices["PEK_HGH_2026-12-21"]; got != 31000 {
		t.Errorf("价格 = %d 分，期望 31000 分（夹具 price_two 的 310 元）", got)
	}

	req := transport.request(0)
	if req.Method != http.MethodPost {
		t.Errorf("方法 = %q，期望 POST", req.Method)
	}
	if req.URL.String() != PriceURL {
		t.Errorf("URL = %q，期望 %q", req.URL.String(), PriceURL)
	}
	if got := req.Header.Get("Referer"); got != "https://m.flight.qunar.com/" {
		t.Errorf("Referer = %q，期望参考实现的站点根", got)
	}
	if got := req.Header.Get("Content-Type"); got != "application/json" {
		t.Errorf("Content-Type = %q，期望 application/json", got)
	}
	if got := req.Header.Get("Accept"); got != "application/json, text/javascript, */*; q=0.01" {
		t.Errorf("Accept = %q，期望与参考实现一致", got)
	}
	if got := req.Header.Get("User-Agent"); !strings.Contains(got, "Chrome/131") {
		t.Errorf("User-Agent = %q，期望含 Chrome/131（yaml 的固定 UA）", got)
	}

	// 请求体逐字段对齐参考实现（reference/python 的 _query_flight_codes）。
	var payload struct {
		B struct {
			Timeout    int    `json:"timeout"`
			SimpleData string `json:"simpleData"`
			T          string `json:"t"`
			FlightInfo []struct {
				FlightCode string `json:"flightCode"`
				Price      int    `json:"price"`
				JumpURL    string `json:"jumpUrl"`
			} `json:"flightInfo"`
		} `json:"b"`
		C map[string]any `json:"c"`
	}
	if err := json.Unmarshal([]byte(transport.body(0)), &payload); err != nil {
		t.Fatalf("请求体不是 JSON：%v", err)
	}
	if payload.B.Timeout != 10000 {
		t.Errorf("b.timeout = %d，期望 10000", payload.B.Timeout)
	}
	if payload.B.SimpleData != "yes" {
		t.Errorf("b.simpleData = %q，期望 %q", payload.B.SimpleData, "yes")
	}
	if payload.B.T != "f_urInfo_superLow_async" {
		t.Errorf("b.t = %q，期望 %q", payload.B.T, "f_urInfo_superLow_async")
	}
	if payload.C == nil || len(payload.C) != 0 {
		t.Errorf("c = %v，期望空对象", payload.C)
	}
	if len(payload.B.FlightInfo) != 1 {
		t.Fatalf("b.flightInfo 条数 = %d，期望 1", len(payload.B.FlightInfo))
	}
	item := payload.B.FlightInfo[0]
	if item.FlightCode != "PEK_HGH_2026-12-21" {
		t.Errorf("flightCode = %q，期望 %q", item.FlightCode, "PEK_HGH_2026-12-21")
	}
	if item.Price != 0 {
		t.Errorf("price 占位值 = %d，期望 0", item.Price)
	}
	if item.JumpURL != "x" {
		t.Errorf("jumpUrl = %q，期望 %q", item.JumpURL, "x")
	}
}

// TestContract_QunarPriceFixtureParse 断言解析出的报价与夹具逐条一致。
func TestContract_QunarPriceFixtureParse(t *testing.T) {
	body := qunarFixture(t, "price_two.json")
	transport := &qunarFakeTransport{handler: func(int, *http.Request, string) (*http.Response, error) {
		return qunarResponse(http.StatusOK, body, nil), nil
	}}
	a := qunarNewAdapter(t, transport)

	prices, err := a.GetAsyncPrice(context.Background(),
		[]string{"PEK_HGH_2026-12-21", "SHA_CAN_2026-12-21"})
	if err != nil {
		t.Fatalf("GetAsyncPrice 报错：%v", err)
	}
	if got := prices["PEK_HGH_2026-12-21"]; got != 31000 {
		t.Errorf("PEK_HGH 价格 = %d 分，期望 31000", got)
	}
	if got := prices["SHA_CAN_2026-12-21"]; got != 36000 {
		t.Errorf("SHA_CAN 价格 = %d 分，期望 36000", got)
	}
}

// TestContract_QunarBatchLimitIs25 断言批量按 25 切分（超限会被服务端静默丢弃）。
func TestContract_QunarBatchLimitIs25(t *testing.T) {
	codes := make([]string, 0, 26)
	for i := 0; i < 26; i++ {
		codes = append(codes, "PEK_HGH_2026-12-"+twoDigits(i))
	}
	transport := &qunarFakeTransport{handler: qunarPriceHandler(func(string) string { return "310" })}
	a := qunarNewAdapter(t, transport)

	if _, err := a.GetAsyncPrice(context.Background(), codes); err != nil {
		t.Fatalf("GetAsyncPrice 报错：%v", err)
	}
	if got := transport.count(); got != 2 {
		t.Fatalf("请求数 = %d，期望 2（26 条按 25 切分）", got)
	}
	for i, want := range []int{25, 1} {
		var payload struct {
			B struct {
				FlightInfo []struct {
					FlightCode string `json:"flightCode"`
				} `json:"flightInfo"`
			} `json:"b"`
		}
		if err := json.Unmarshal([]byte(transport.body(i)), &payload); err != nil {
			t.Fatalf("第 %d 个请求体不是 JSON：%v", i+1, err)
		}
		if got := len(payload.B.FlightInfo); got != want {
			t.Errorf("第 %d 批条数 = %d，期望 %d", i+1, got, want)
		}
	}
}

// TestContract_QunarMissingKeyMeansNoPrice 断言缺 key 是「无价」而不是失败。
func TestContract_QunarMissingKeyMeansNoPrice(t *testing.T) {
	body := qunarFixture(t, "price_partial.json")
	transport := &qunarFakeTransport{handler: func(int, *http.Request, string) (*http.Response, error) {
		return qunarResponse(http.StatusOK, body, nil), nil
	}}
	a := qunarNewAdapter(t, transport)

	prices, err := a.GetAsyncPrice(context.Background(),
		[]string{"PEK_HGH_2026-12-21", "SHA_CAN_2026-12-21", "PKX_SZX_2026-12-21"})
	if err != nil {
		t.Fatalf("缺 key 不该是错误，却报错：%v", err)
	}
	if got := prices["PEK_HGH_2026-12-21"]; got != 31000 {
		t.Errorf("命中项价格 = %d 分，期望 31000", got)
	}
	if _, ok := prices["SHA_CAN_2026-12-21"]; ok {
		t.Error("未命中的 flightCode 不该出现在结果里")
	}
	if _, ok := prices["PKX_SZX_2026-12-21"]; ok {
		t.Error("未命中的 flightCode 不该出现在结果里")
	}
}

// TestContract_QunarGarbagePriceIsNoPrice 断言 price 转不成整数时按无价处理。
func TestContract_QunarGarbagePriceIsNoPrice(t *testing.T) {
	body := qunarFixture(t, "price_garbage.json")
	transport := &qunarFakeTransport{handler: func(int, *http.Request, string) (*http.Response, error) {
		return qunarResponse(http.StatusOK, body, nil), nil
	}}
	a := qunarNewAdapter(t, transport)

	prices, err := a.GetAsyncPrice(context.Background(),
		[]string{"PEK_HGH_2026-12-21", "SHA_CAN_2026-12-21", "PKX_SZX_2026-12-21"})
	if err != nil {
		t.Fatalf("price 字段非法不该是错误，却报错：%v", err)
	}
	if len(prices) != 0 {
		t.Errorf("结果里有 %d 条，期望 0 条（全部按无价处理）", len(prices))
	}
}

// TestContract_QunarEmptyResultMapIsNoData 断言空 asyncResultMap 是「无价」不是失败。
func TestContract_QunarEmptyResultMapIsNoData(t *testing.T) {
	body := qunarFixture(t, "price_empty.json")
	transport := &qunarFakeTransport{handler: func(int, *http.Request, string) (*http.Response, error) {
		return qunarResponse(http.StatusOK, body, nil), nil
	}}
	a := qunarNewAdapter(t, transport)

	prices, err := a.GetAsyncPrice(context.Background(), []string{"PEK_HGH_2026-12-21"})
	if err != nil {
		t.Fatalf("空 asyncResultMap 不该是错误，却报错：%v", err)
	}
	if len(prices) != 0 {
		t.Errorf("结果里有 %d 条，期望 0 条", len(prices))
	}
}

// TestContract_QunarMissingStructureIsUpstreamChanged 断言结构变更显式报出来。
func TestContract_QunarMissingStructureIsUpstreamChanged(t *testing.T) {
	cases := []struct {
		name string
		body string
	}{
		{"缺 data", `{}`},
		{"data 是空对象", `{"data":{}}`},
		{"asyncResultMap 是 null", `{"data":{"asyncResultMap":null}}`},
		{"响应不是 JSON", `not json at all`},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			transport := &qunarFakeTransport{handler: func(int, *http.Request, string) (*http.Response, error) {
				return qunarResponse(http.StatusOK, c.body, nil), nil
			}}
			a := qunarNewAdapter(t, transport)
			_, err := a.GetAsyncPrice(context.Background(), []string{"PEK_HGH_2026-12-21"})
			if err == nil {
				t.Fatal("结构变更必须显式报错，不得静默返回空")
			}
			if !errors.Is(err, apperr.ErrUpstreamChanged) {
				t.Errorf("错误 = %v，期望 ErrUpstreamChanged", err)
			}
			if got := apperr.KindCode(err); got != "ChannelUnavailable" {
				t.Errorf("对外 errorType = %q，期望 ChannelUnavailable", got)
			}
		})
	}
}

// TestContract_QunarSuggestRequestAndParse 断言 suggest 的请求与解析。
func TestContract_QunarSuggestRequestAndParse(t *testing.T) {
	transport := &qunarFakeTransport{handler: func(int, *http.Request, string) (*http.Response, error) {
		return qunarResponse(http.StatusOK, qunarFixture(t, "suggest_beijing.json"), nil), nil
	}}
	a := qunarNewAdapter(t, transport)

	airports, err := a.Suggest(context.Background(), "北京")
	if err != nil {
		t.Fatalf("Suggest 报错：%v", err)
	}
	req := transport.request(0)
	if req.URL.Path != "/touch/api/suggest" {
		t.Errorf("路径 = %q，期望 /touch/api/suggest", req.URL.Path)
	}
	if got := req.URL.Query().Get("queryWord"); got != "北京" {
		t.Errorf("queryWord = %q，期望 %q", got, "北京")
	}
	if got := req.Header.Get("Referer"); got != "https://m.flight.qunar.com/" {
		t.Errorf("Referer = %q，期望参考实现的站点根", got)
	}
	if got := req.Header.Get("Accept"); got != "application/json, text/javascript, */*; q=0.01" {
		t.Errorf("Accept = %q，期望与参考实现一致", got)
	}

	// 夹具：PEK(城市聚合码) + PEK(首都机场) + PKX(大兴机场)。
	if len(airports) != 3 {
		t.Fatalf("解析出 %d 条，期望 3 条", len(airports))
	}
	if airports[0].Code != "PEK" || airports[0].PlaceType != geo.PlaceCity {
		t.Errorf("第 1 条 = %q/%q，期望 PEK/city", airports[0].Code, airports[0].PlaceType)
	}
	if airports[2].Code != "PKX" || airports[2].PlaceType != geo.PlaceAirport {
		t.Errorf("第 3 条 = %q/%q，期望 PKX/airport", airports[2].Code, airports[2].PlaceType)
	}
	// 可用于查价的机场码：去重后 [PEK PKX]。
	codes := geo.IATACodes(airports)
	if len(codes) != 2 || codes[0] != "PEK" || codes[1] != "PKX" {
		t.Errorf("IATACodes = %v，期望 [PEK PKX]", codes)
	}
}

// TestContract_QunarSuggestEmptyIsNotError 断言 places 为空是「查不到」不是失败。
func TestContract_QunarSuggestEmptyIsNotError(t *testing.T) {
	transport := &qunarFakeTransport{handler: func(int, *http.Request, string) (*http.Response, error) {
		return qunarResponse(http.StatusOK, qunarFixture(t, "suggest_empty.json"), nil), nil
	}}
	a := qunarNewAdapter(t, transport)

	airports, err := a.Suggest(context.Background(), "不存在")
	if err != nil {
		t.Fatalf("places 为空不该是错误，却报错：%v", err)
	}
	if len(airports) != 0 {
		t.Errorf("解析出 %d 条，期望 0 条", len(airports))
	}
}

// TestContract_QunarAllAirportsExpandsCombinations 断言 all_airports 展开机场组合。
func TestContract_QunarAllAirportsExpandsCombinations(t *testing.T) {
	transport := &qunarFakeTransport{handler: func(count int, req *http.Request, body string) (*http.Response, error) {
		switch req.URL.Path {
		case "/touch/api/suggest":
			return qunarResponse(http.StatusOK, qunarFixture(t, "suggest_beijing.json"), nil), nil
		case "/lowFlightInterface/api/getAsyncPrice":
			return qunarResponse(http.StatusOK, qunarFixture(t, "price_two.json"), nil), nil
		}
		return qunarResponse(http.StatusNotFound, "unexpected path "+req.URL.Path, nil), nil
	}}
	a := qunarNewAdapter(t, transport)

	result, err := a.QueryPrices(context.Background(), "北京", "北京", []string{"2026-12-21"}, true)
	if err != nil {
		t.Fatalf("QueryPrices 报错：%v", err)
	}
	// 北京的机场码是 PEK 与 PKX，两两组合 → 4 条 flightCode。
	want := map[string]bool{
		"PEK_PEK_2026-12-21": true,
		"PEK_PKX_2026-12-21": true,
		"PKX_PEK_2026-12-21": true,
		"PKX_PKX_2026-12-21": true,
	}
	if got := len(result.FlightCodesQueried); got != 4 {
		t.Fatalf("查了 %d 个组合，期望 4 个（北京 PEK+PKX 两两组合）", got)
	}
	for _, code := range result.FlightCodesQueried {
		if !want[code] {
			t.Errorf("查了意料之外的组合 %q", code)
		}
	}
	if got := result.DepAirports; len(got) != 2 || got[0] != "PEK" || got[1] != "PKX" {
		t.Errorf("查过的出发机场码 = %v，期望 [PEK PKX]", got)
	}
	if got := result.ArrAirports; len(got) != 2 || got[0] != "PEK" || got[1] != "PKX" {
		t.Errorf("查过的到达机场码 = %v，期望 [PEK PKX]", got)
	}
	if result.Truncated {
		t.Error("4 个组合远没到上限，Truncated 不该为 true")
	}
	if len(result.Prices) != 1 {
		t.Fatalf("价格条数 = %d，期望 1（每个日期一条）", len(result.Prices))
	}
	// 夹具只命中 PEK_HGH 与 SHA_CAN；这 4 个组合都没价。
	if result.Prices[0].HasPrice {
		t.Errorf("期望该日无价（夹具没命中这些组合），却拿到 %d 分", result.Prices[0].TotalCents)
	}
}

// TestContract_QunarTruncationIsReported 断言触上限时显式报告，不静默截断。
func TestContract_QunarTruncationIsReported(t *testing.T) {
	transport := &qunarFakeTransport{handler: func(count int, req *http.Request, body string) (*http.Response, error) {
		if req.URL.Path == "/touch/api/suggest" {
			return qunarResponse(http.StatusOK, qunarFixture(t, "suggest_beijing.json"), nil), nil
		}
		return qunarResponse(http.StatusOK, `{"data":{"asyncResultMap":{}}}`, nil), nil
	}}
	a := qunarNewAdapter(t, transport)

	// 31 个日期 × 4 个组合 = 124 > MaxFlightCodes(100)。
	dates := make([]string, 0, 31)
	for i := 1; i <= 31; i++ {
		dates = append(dates, "2026-12-"+twoDigits(i))
	}
	result, err := a.QueryPrices(context.Background(), "北京", "北京", dates, true)
	if err != nil {
		t.Fatalf("QueryPrices 报错：%v", err)
	}
	if !result.Truncated {
		t.Error("触上限时 Truncated 必须为 true")
	}
	if result.DroppedCombinations <= 0 {
		t.Errorf("DroppedCombinations = %d，期望 > 0", result.DroppedCombinations)
	}
	if len(result.Prices) != len(dates) {
		t.Errorf("价格条数 = %d，期望 %d（截断时也要保住每个日期）", len(result.Prices), len(dates))
	}
	if got := len(result.FlightCodesQueried); got > MaxFlightCodes {
		t.Errorf("实际发出 %d 个 flightCode，超过上限 %d", got, MaxFlightCodes)
	}
}

// twoDigits 把 0..31 补成两位数。
func twoDigits(n int) string {
	if n < 10 {
		return "0" + string(rune('0'+n))
	}
	return string(rune('0'+n/10)) + string(rune('0'+n%10))
}

// TestContract_QunarRetriesExactlyTwiceOn5xx 断言 5xx 退避重试恰好 2 次。
func TestContract_QunarRetriesExactlyTwiceOn5xx(t *testing.T) {
	transport := &qunarFakeTransport{handler: func(int, *http.Request, string) (*http.Response, error) {
		return qunarResponse(http.StatusInternalServerError, `{"data":{}}`, nil), nil
	}}
	a := qunarNewAdapter(t, transport)

	_, err := a.GetAsyncPrice(context.Background(), []string{"PEK_HGH_2026-12-21"})
	if err == nil {
		t.Fatal("5xx 必须报错")
	}
	if !errors.Is(err, apperr.ErrChannelUnavailable) {
		t.Errorf("错误 = %v，期望 ErrChannelUnavailable", err)
	}
	if got := transport.count(); got != 3 {
		t.Errorf("请求数 = %d，期望 3（首次 + 2 次退避重试）", got)
	}
}

// TestContract_QunarDoesNotRetryOn4xx 断言 4xx 不重试。
func TestContract_QunarDoesNotRetryOn4xx(t *testing.T) {
	transport := &qunarFakeTransport{handler: func(int, *http.Request, string) (*http.Response, error) {
		return qunarResponse(http.StatusBadRequest, `{"data":{}}`, nil), nil
	}}
	a := qunarNewAdapter(t, transport)

	_, err := a.GetAsyncPrice(context.Background(), []string{"PEK_HGH_2026-12-21"})
	if err == nil {
		t.Fatal("4xx 必须报错")
	}
	if got := transport.count(); got != 1 {
		t.Errorf("请求数 = %d，期望 1（4xx 不重试）", got)
	}
}

// TestContract_QunarRateLimitedNotRetried 断言 429 不重试且带 retryAfterSec。
func TestContract_QunarRateLimitedNotRetried(t *testing.T) {
	transport := &qunarFakeTransport{handler: func(int, *http.Request, string) (*http.Response, error) {
		return qunarResponse(http.StatusTooManyRequests, `{"data":{}}`,
			map[string]string{"Retry-After": "7"}), nil
	}}
	a := qunarNewAdapter(t, transport)

	_, err := a.GetAsyncPrice(context.Background(), []string{"PEK_HGH_2026-12-21"})
	if err == nil {
		t.Fatal("429 必须报错")
	}
	if !errors.Is(err, apperr.ErrRateLimited) {
		t.Errorf("错误 = %v，期望 ErrRateLimited", err)
	}
	if got := apperr.KindCode(err); got != "RateLimited" {
		t.Errorf("对外 errorType = %q，期望 RateLimited", got)
	}
	if got := apperr.RetryAfterOf(err); got != 7*time.Second {
		t.Errorf("retryAfter = %v，期望 7s", got)
	}
	if got := transport.count(); got != 1 {
		t.Errorf("请求数 = %d，期望 1（限流不重试）", got)
	}
}

// TestContract_QunarRiskControlIsChallenge 断言风控页与 403 都归风控且不重试。
func TestContract_QunarRiskControlIsChallenge(t *testing.T) {
	cases := []struct {
		name   string
		status int
		body   string
	}{
		{"验证页 HTML", http.StatusOK, qunarFixture(t, "html_challenge.html")},
		{"HTTP 403", http.StatusForbidden, qunarFixture(t, "http_403.txt")},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			transport := &qunarFakeTransport{handler: func(int, *http.Request, string) (*http.Response, error) {
				return qunarResponse(c.status, c.body, nil), nil
			}}
			a := qunarNewAdapter(t, transport)

			_, err := a.GetAsyncPrice(context.Background(), []string{"PEK_HGH_2026-12-21"})
			if err == nil {
				t.Fatal("风控必须报错")
			}
			if !errors.Is(err, apperr.ErrRiskControl) {
				t.Errorf("错误 = %v，期望 ErrRiskControl（对外 ChallengeRequired）", err)
			}
			if got := apperr.KindCode(err); got != "ChallengeRequired" {
				t.Errorf("对外 errorType = %q，期望 ChallengeRequired", got)
			}
			if got := transport.count(); got != 1 {
				t.Errorf("请求数 = %d，期望 1（人机验证不重试）", got)
			}
		})
	}
}

// TestContract_QunarQuoteStampsFixedBasis 断言报价盖的是 price 包的唯一口径常量。
func TestContract_QunarQuoteStampsFixedBasis(t *testing.T) {
	low := LowPrice{
		FlightCode: "PEK_HGH_2026-12-21",
		DepAirport: "PEK",
		ArrAirport: "HGH",
		Date:       "2026-12-21",
		TotalCents: 31000,
		HasPrice:   true,
	}
	q, err := low.Quote(time.Unix(0, 0).UTC())
	if err != nil {
		t.Fatalf("Quote 报错：%v", err)
	}
	if q.Channel != channelid.QunarLowprice {
		t.Errorf("Channel = %q，期望 %q", q.Channel, channelid.QunarLowprice)
	}
	if q.Kind != price.KindRouteMin {
		t.Errorf("Kind = %q，期望 %q", q.Kind, price.KindRouteMin)
	}
	if q.PriceBasis != price.PriceBasisTaxExcluded {
		t.Errorf("PriceBasis = %q，期望 %q", q.PriceBasis, price.PriceBasisTaxExcluded)
	}
	if q.Note != "去哪儿为航线级聚合参考价，票面价不含机建与燃油；新机场可能偏高" {
		t.Errorf("Note = %q，期望 PRD §3.2 原文", q.Note)
	}
	if q.DetailLevel != price.DetailLevelLowest {
		t.Errorf("DetailLevel = %q，期望 %q", q.DetailLevel, price.DetailLevelLowest)
	}
	if q.TotalCents != 31000 {
		t.Errorf("TotalCents = %d，期望 31000", q.TotalCents)
	}
	if q.PriceBreakdownKnown {
		t.Error("低价库拿不到票面/税拆分，PriceBreakdownKnown 必须是 false")
	}
	if q.TotalDurationMin != nil {
		t.Error("低价库没有时刻，TotalDurationMin 必须是 nil")
	}
	if q.Currency != price.CurrencyCNY {
		t.Errorf("Currency = %q，期望 CNY", q.Currency)
	}
	if q.Passenger.Adult != 1 {
		t.Errorf("Adult = %d，期望 1", q.Passenger.Adult)
	}
	// comparable 由公式推出：route_min 恒不可比。
	if price.QuoteComparable(q) {
		t.Error("route_min 类渠道的报价不可比")
	}
}

// TestContract_QunarFlightCodeRoundTrip 断言 flightCode 的拼装与拆解。
func TestContract_QunarFlightCodeRoundTrip(t *testing.T) {
	code := FlightCode("PEK", "HGH", "2026-12-21")
	if code != "PEK_HGH_2026-12-21" {
		t.Errorf("FlightCode = %q，期望 %q", code, "PEK_HGH_2026-12-21")
	}
	dep, arr, date, ok := ParseFlightCode(code)
	if !ok {
		t.Fatal("ParseFlightCode 解析失败")
	}
	if dep != "PEK" || arr != "HGH" || date != "2026-12-21" {
		t.Errorf("拆解结果 = %q/%q/%q，期望 PEK/HGH/2026-12-21", dep, arr, date)
	}
	if _, _, _, ok := ParseFlightCode("PEK_HGH"); ok {
		t.Error("形态不对的 flightCode 必须解析失败")
	}
}

// TestContract_QunarInvalidInputRejected 断言入参非法返回 InvalidArgument。
func TestContract_QunarInvalidInputRejected(t *testing.T) {
	a := qunarNewAdapter(t, &qunarFakeTransport{})

	if _, err := a.Suggest(context.Background(), "  "); !errors.Is(err, apperr.ErrInvalidInput) {
		t.Errorf("空关键词的错误 = %v，期望 ErrInvalidInput", err)
	}
	_, err := a.QueryPrices(context.Background(), "北京", "北京", []string{"2026/12/21"}, false)
	if !errors.Is(err, apperr.ErrInvalidInput) {
		t.Errorf("非法日期的错误 = %v，期望 ErrInvalidInput", err)
	}
	_, err = a.QueryPrices(context.Background(), "北京", "北京", nil, false)
	if !errors.Is(err, apperr.ErrInvalidInput) {
		t.Errorf("空日期列表的错误 = %v，期望 ErrInvalidInput", err)
	}
}

// TestContract_QunarNotFoundWhenCityUnknown 断言查不到城市返回 NotFound。
func TestContract_QunarNotFoundWhenCityUnknown(t *testing.T) {
	transport := &qunarFakeTransport{handler: func(int, *http.Request, string) (*http.Response, error) {
		return qunarResponse(http.StatusOK, qunarFixture(t, "suggest_empty.json"), nil), nil
	}}
	a := qunarNewAdapter(t, transport)

	_, err := a.QueryPrices(context.Background(), "火星", "北京", []string{"2026-12-21"}, false)
	if !errors.Is(err, apperr.ErrNotFound) {
		t.Errorf("错误 = %v，期望 ErrNotFound（对外 NotFound）", err)
	}
}
