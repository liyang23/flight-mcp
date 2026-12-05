package geo_test

import (
	"errors"
	"os"
	"testing"

	"flight-mcp/internal/apperr"
	"flight-mcp/internal/geo"
)

// readFixture 读取渠道夹具（相对 internal/geo 的路径）。
func readFixture(t *testing.T, path string) []byte {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("读取夹具失败 %s：%v", path, err)
	}
	return data
}

// TestParseQunarSuggestBeijing 北京：1 条城市聚合码 + 2 个机场。
func TestParseQunarSuggestBeijing(t *testing.T) {
	airports, err := geo.ParseQunarSuggest(readFixture(t, "../channel/qunar/testdata/suggest_beijing.json"))
	if err != nil {
		t.Fatalf("解析北京失败：%v", err)
	}
	want := []geo.Airport{
		{Code: "PEK", Name: "北京（不限机场）", PlaceType: geo.PlaceCity, City: "北京"},
		{Code: "PEK", Name: "首都机场", PlaceType: geo.PlaceAirport, City: "北京"},
		{Code: "PKX", Name: "大兴机场", PlaceType: geo.PlaceAirport, City: "北京"},
	}
	if len(airports) != len(want) {
		t.Fatalf("条目数不对：得到 %d 条 %+v，期望 %d 条", len(airports), airports, len(want))
	}
	for i := range want {
		if airports[i] != want[i] {
			t.Errorf("第 %d 条不对：得到 %+v，期望 %+v", i, airports[i], want[i])
		}
	}
}

// TestParseQunarSuggestShanghai 上海：城市聚合码 + 浦东 + 虹桥（虹桥与聚合码同为 SHA，不能被去重掉）。
func TestParseQunarSuggestShanghai(t *testing.T) {
	airports, err := geo.ParseQunarSuggest(readFixture(t, "../channel/qunar/testdata/suggest_shanghai.json"))
	if err != nil {
		t.Fatalf("解析上海失败：%v", err)
	}
	want := []geo.Airport{
		{Code: "SHA", Name: "上海（不限机场）", PlaceType: geo.PlaceCity, City: "上海"},
		{Code: "PVG", Name: "浦东机场", PlaceType: geo.PlaceAirport, City: "上海"},
		{Code: "SHA", Name: "虹桥机场", PlaceType: geo.PlaceAirport, City: "上海"},
	}
	if len(airports) != len(want) {
		t.Fatalf("条目数不对：得到 %d 条 %+v，期望 %d 条", len(airports), airports, len(want))
	}
	for i := range want {
		if airports[i] != want[i] {
			t.Errorf("第 %d 条不对：得到 %+v，期望 %+v", i, airports[i], want[i])
		}
	}
}

// TestParseQunarSuggestPorts 码头 / 邮轮是非机场条目，placeType 必须是 other。
func TestParseQunarSuggestPorts(t *testing.T) {
	airports, err := geo.ParseQunarSuggest(readFixture(t, "../channel/qunar/testdata/suggest_ports.json"))
	if err != nil {
		t.Fatalf("解析非机场条目失败：%v", err)
	}
	if len(airports) != 2 {
		t.Fatalf("条目数不对：得到 %d 条 %+v，期望 2 条", len(airports), airports)
	}
	for _, a := range airports {
		if a.PlaceType != geo.PlaceOther {
			t.Errorf("%s 的 placeType 应为 other，得到 %q", a.Code, a.PlaceType)
		}
	}
	if airports[0].Code != "FYG" || airports[1].Code != "ZYK" {
		t.Errorf("顺序不对：得到 %s、%s，期望 FYG、ZYK", airports[0].Code, airports[1].Code)
	}
}

// TestParseQunarSuggestEmpty places 为空数组是「查不到」，不是结构变化。
func TestParseQunarSuggestEmpty(t *testing.T) {
	airports, err := geo.ParseQunarSuggest(readFixture(t, "../channel/qunar/testdata/suggest_empty.json"))
	if err != nil {
		t.Fatalf("空结果不应报错：%v", err)
	}
	if len(airports) != 0 {
		t.Errorf("期望空结果，得到 %+v", airports)
	}
}

// TestParseQunarSuggestUpstreamChanged 结构对不上必须返回 apperr.ErrUpstreamChanged，绝不静默返回空。
func TestParseQunarSuggestUpstreamChanged(t *testing.T) {
	cases := map[string][]byte{
		"空响应":           []byte(""),
		"纯垃圾":           []byte("这不是 JSON"),
		"顶层是数组":         []byte("[]"),
		"缺 data":        []byte(`{"foo":1}`),
		"data 不是对象":     []byte(`{"data":"x"}`),
		"缺 suggestData": []byte(`{"data":{}}`),
		"缺 places":      []byte(`{"data":{"suggestData":{}}}`),
		"places 非数组":    []byte(`{"data":{"suggestData":{"places":{}}}}`),
		"places 元素类型错":  []byte(`{"data":{"suggestData":{"places":[{"code":123}]}}}`),
	}
	for name, payload := range cases {
		airports, err := geo.ParseQunarSuggest(payload)
		if !errors.Is(err, apperr.ErrUpstreamChanged) {
			t.Errorf("%s：期望 ErrUpstreamChanged，得到 err=%v", name, err)
		}
		if airports != nil {
			t.Errorf("%s：出错时必须返回 nil，得到 %+v", name, airports)
		}
	}
}

// TestParseFliggyCitiesXian 飞猪城市码不是 IATA：西安=SIA，西安咸阳=XIAN。
func TestParseFliggyCitiesXian(t *testing.T) {
	airports, err := geo.ParseFliggyCities(readFixture(t, "../channel/fliggy/testdata/city_search_xian.json"))
	if err != nil {
		t.Fatalf("解析西安失败：%v", err)
	}
	want := []geo.Airport{
		{Code: "SIA", Name: "西安", PlaceType: geo.PlaceCity, City: "西安"},
		{Code: "XIAN", Name: "西安咸阳", PlaceType: geo.PlaceCity, City: "西安咸阳"},
	}
	if len(airports) != len(want) {
		t.Fatalf("条目数不对：得到 %d 条 %+v，期望 %d 条", len(airports), airports, len(want))
	}
	for i := range want {
		if airports[i] != want[i] {
			t.Errorf("第 %d 条不对：得到 %+v，期望 %+v", i, airports[i], want[i])
		}
	}
}

// TestParseFliggyCitiesJSONP city_search.do 是 JSONP 包裹（cb({...})），必须能剥壳。
func TestParseFliggyCitiesJSONP(t *testing.T) {
	airports, err := geo.ParseFliggyCities(readFixture(t, "../channel/fliggy/testdata/jsonp_city_search.txt"))
	if err != nil {
		t.Fatalf("解析 JSONP 失败：%v", err)
	}
	if len(airports) != 2 {
		t.Fatalf("条目数不对：得到 %d 条 %+v，期望 2 条", len(airports), airports)
	}
	if airports[0].Code != "SIA" || airports[1].Code != "XIAN" {
		t.Errorf("城市码不对：得到 %+v", airports)
	}
}

// TestParseFliggyCitiesEmpty result 为空数组是「查不到」。
func TestParseFliggyCitiesEmpty(t *testing.T) {
	airports, err := geo.ParseFliggyCities(readFixture(t, "../channel/fliggy/testdata/city_empty.json"))
	if err != nil {
		t.Fatalf("空结果不应报错：%v", err)
	}
	if len(airports) != 0 {
		t.Errorf("期望空结果，得到 %+v", airports)
	}
}

// TestParseFliggyCitiesUpstreamChanged 结构对不上必须返回 apperr.ErrUpstreamChanged。
func TestParseFliggyCitiesUpstreamChanged(t *testing.T) {
	cases := map[string][]byte{
		"空响应":          []byte(""),
		"纯垃圾":          []byte("这不是 JSON"),
		"顶层是数组":        []byte("[]"),
		"缺 result":     []byte(`{"foo":1}`),
		"result 非数组":   []byte(`{"result":{}}`),
		"result 元素类型错": []byte(`{"result":[{"cityCode":123}]}`),
	}
	for name, payload := range cases {
		airports, err := geo.ParseFliggyCities(payload)
		if !errors.Is(err, apperr.ErrUpstreamChanged) {
			t.Errorf("%s：期望 ErrUpstreamChanged，得到 err=%v", name, err)
		}
		if airports != nil {
			t.Errorf("%s：出错时必须返回 nil，得到 %+v", name, airports)
		}
	}
}

// TestPrimaryPrefersCity 主条目优先城市聚合码。
func TestPrimaryPrefersCity(t *testing.T) {
	airports, err := geo.ParseQunarSuggest(readFixture(t, "../channel/qunar/testdata/suggest_beijing.json"))
	if err != nil {
		t.Fatalf("解析北京失败：%v", err)
	}
	primary := geo.Primary(airports)
	if primary == nil {
		t.Fatal("主条目不应为 nil")
	}
	if primary.Code != "PEK" || primary.PlaceType != geo.PlaceCity {
		t.Errorf("主条目不对：%+v", primary)
	}
}

// TestPrimaryFallsBackToFirst 没有城市聚合码时取第一条。
func TestPrimaryFallsBackToFirst(t *testing.T) {
	airports := []geo.Airport{
		{Code: "PKX", Name: "大兴机场", PlaceType: geo.PlaceAirport},
		{Code: "PEK", Name: "首都机场", PlaceType: geo.PlaceAirport},
	}
	primary := geo.Primary(airports)
	if primary == nil || primary.Code != "PKX" {
		t.Errorf("主条目不对：%+v", primary)
	}
	if geo.Primary(nil) != nil {
		t.Error("空切片的主条目应为 nil")
	}
}

// TestIATACodes 去重后按字典序。
func TestIATACodes(t *testing.T) {
	airports, err := geo.ParseQunarSuggest(readFixture(t, "../channel/qunar/testdata/suggest_shanghai.json"))
	if err != nil {
		t.Fatalf("解析上海失败：%v", err)
	}
	got := geo.IATACodes(airports)
	want := []string{"PVG", "SHA"}
	if len(got) != len(want) {
		t.Fatalf("码列表不对：得到 %v，期望 %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("第 %d 个码不对：得到 %v，期望 %v", i, got, want)
		}
	}
}

// TestIATACodesExcludesOther 码头 / 邮轮不是机场码，不进 IATACodes。
func TestIATACodesExcludesOther(t *testing.T) {
	airports, err := geo.ParseQunarSuggest(readFixture(t, "../channel/qunar/testdata/suggest_ports.json"))
	if err != nil {
		t.Fatalf("解析非机场条目失败：%v", err)
	}
	if got := geo.IATACodes(airports); len(got) != 0 {
		t.Errorf("非机场条目不应计入 IATACodes，得到 %v", got)
	}
}
