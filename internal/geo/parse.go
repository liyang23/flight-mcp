package geo

import (
	"bytes"
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	"flight-mcp/internal/apperr"
)

// 非机场条目的名称特征：码头、邮轮、水上客运、汽车站、口岸。
//
// 去哪儿会把这类条目混在 type=7 里一起返回（深圳的 FYG 码头 / ZYK 蛇口邮轮、
// 上海的 WJB 金山水上），低价库不收录它们，枚举时要保留但不能拿去查价。
var nonAirportMarkers = []string{
	"码头", "邮轮", "轮渡", "渡轮", "水上", "汽车站", "客运站", "口岸",
}

// ParseQunarSuggest 解析去哪儿 /touch/api/suggest 的响应，返回 places[] 里的城市/机场条目。
//
// 结构（reference/channel-facts.yaml）：
//
//	data.suggestData.places[] -> {code, type, typeName, cityName, airportName, suggestSearch}
//
// type 语义：1=城市聚合码、2/7=单个机场、其它=other。
// 响应可能是纯 JSON，也可能是 JSONP（cb({...})），两种都兼容。
//
// 解析失败（结构对不上）返回 apperr.ErrUpstreamChanged，**绝不静默返回空**；
// 结构对但 places 为空数组属于「查不到」，返回空切片且无错误。
func ParseQunarSuggest(data []byte) ([]Airport, error) {
	const op = "geo.ParseQunarSuggest"

	payload, ok := unwrapJSONP(data)
	if !ok {
		return nil, upstreamChanged(op, "响应既不是 JSON 也不是 JSONP", nil)
	}
	dataRaw, ok, err := objectField(payload, "data")
	if err != nil {
		return nil, upstreamChanged(op, "data 字段不是对象", err)
	}
	if !ok {
		return nil, upstreamChanged(op, "缺少 data 字段", nil)
	}
	suggestRaw, ok, err := objectField(dataRaw, "suggestData")
	if err != nil {
		return nil, upstreamChanged(op, "data.suggestData 字段不是对象", err)
	}
	if !ok {
		return nil, upstreamChanged(op, "缺少 data.suggestData 字段", nil)
	}
	placesRaw, ok, err := objectField(suggestRaw, "places")
	if err != nil {
		return nil, upstreamChanged(op, "data.suggestData.places 字段不是对象", err)
	}
	if !ok {
		return nil, upstreamChanged(op, "缺少 data.suggestData.places 字段", nil)
	}
	if isJSONNull(placesRaw) {
		// 字段在但为 null：按「查不到」处理，不是结构变化。
		return []Airport{}, nil
	}
	var places []qunarPlace
	if err := json.Unmarshal(placesRaw, &places); err != nil {
		return nil, upstreamChanged(op, "data.suggestData.places 不是数组", err)
	}

	out := make([]Airport, 0, len(places))
	seen := make(map[string]bool, len(places))
	for _, p := range places {
		code := strings.TrimSpace(p.Code)
		if code == "" {
			// 没有码的条目不可用，跳过（结构本身没问题）。
			continue
		}
		kind := placeTypeOf(p)
		name := displayName(p, kind, code)
		key := code + "\x00" + string(kind) + "\x00" + name
		if seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, Airport{
			Code:      code,
			Name:      name,
			PlaceType: kind,
			City:      cityNameOf(p),
		})
	}
	return out, nil
}

// ParseFliggyCities 解析飞猪 city_search.do 的响应，返回 result[] 里的城市码条目。
//
// 结构（reference/channel-facts.yaml）：
//
//	result[] -> {cityCode, cityName, py, hasAirport, isProvince}
//
// 飞猪的城市码不是 IATA（西安=SIA / IATA=XIY），因此这里保持渠道自有码，
// 全部按 PlaceCity 归类（该接口只给城市级码，不区分机场）。
// 响应是 JSONP（cb({...})）包裹，兼容纯 JSON。
//
// 解析失败（结构对不上）返回 apperr.ErrUpstreamChanged，**绝不静默返回空**。
func ParseFliggyCities(data []byte) ([]Airport, error) {
	const op = "geo.ParseFliggyCities"

	payload, ok := unwrapJSONP(data)
	if !ok {
		return nil, upstreamChanged(op, "响应既不是 JSON 也不是 JSONP", nil)
	}
	resultRaw, ok, err := objectField(payload, "result")
	if err != nil {
		return nil, upstreamChanged(op, "result 字段不是对象", err)
	}
	if !ok {
		return nil, upstreamChanged(op, "缺少 result 字段", nil)
	}
	if isJSONNull(resultRaw) {
		return []Airport{}, nil
	}
	var cities []fliggyCity
	if err := json.Unmarshal(resultRaw, &cities); err != nil {
		return nil, upstreamChanged(op, "result 不是数组", err)
	}

	out := make([]Airport, 0, len(cities))
	seen := make(map[string]bool, len(cities))
	for _, c := range cities {
		code := strings.TrimSpace(c.CityCode)
		if code == "" {
			continue
		}
		name := strings.TrimSpace(c.CityName)
		if name == "" {
			name = code
		}
		key := code + "\x00" + name
		if seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, Airport{
			Code:      code,
			Name:      name,
			PlaceType: PlaceCity,
			City:      name,
		})
	}
	return out, nil
}

// Primary 取主条目：优先城市聚合码（PlaceCity），否则取第一条。
//
// 返回的指针指向一份拷贝，调用方改它不会影响传入的切片。
// 入参为空时返回 nil。
func Primary(airports []Airport) *Airport {
	if len(airports) == 0 {
		return nil
	}
	for i := range airports {
		if airports[i].PlaceType == PlaceCity {
			primary := airports[i]
			return &primary
		}
	}
	primary := airports[0]
	return &primary
}

// IATACodes 返回可用于查价的地点码：去重后按字典序排列。
//
// placeType=other 的非机场条目（码头、邮轮等）不计入——它们不是机场码，
// 低价库也不收录，混进去会污染 Aliases.IATA。
func IATACodes(airports []Airport) []string {
	seen := make(map[string]bool, len(airports))
	out := make([]string, 0, len(airports))
	for _, a := range airports {
		code := strings.TrimSpace(a.Code)
		if code == "" || a.PlaceType == PlaceOther || seen[code] {
			continue
		}
		seen[code] = true
		out = append(out, code)
	}
	sort.Strings(out)
	return out
}

// qunarPlace 是去哪儿 suggest 的单个 place 条目。
type qunarPlace struct {
	Code          string `json:"code"`
	Type          int    `json:"type"`
	TypeName      string `json:"typeName"`
	CityName      string `json:"cityName"`
	AirportName   string `json:"airportName"`
	SuggestSearch struct {
		SearchParam string `json:"searchParam"`
		DisplayName string `json:"displayName"`
		AirportCode string `json:"airportCode"`
		IsInter     bool   `json:"isInter"`
	} `json:"suggestSearch"`
}

// fliggyCity 是飞猪 city_search 的单条城市记录。
type fliggyCity struct {
	CityCode     string `json:"cityCode"`
	CityName     string `json:"cityName"`
	Py           string `json:"py"`
	HasAirport   bool   `json:"hasAirport"`
	IsProvince   bool   `json:"isProvince"`
	ProvinceName string `json:"provinceName"`
}

// placeTypeOf 把去哪儿的 type 映射成地点类型。
//
// 1=城市聚合码，2/7=单个机场，其余=other。
// type=2/7 的条目里混着码头、邮轮、水上客运这类非机场，按名称特征再降一级为 other。
func placeTypeOf(p qunarPlace) PlaceType {
	switch p.Type {
	case 1:
		return PlaceCity
	case 2, 7:
		if looksNonAirport(p) {
			return PlaceOther
		}
		return PlaceAirport
	default:
		return PlaceOther
	}
}

// looksNonAirport 判断条目是否是码头/邮轮/水上客运这类非机场。
func looksNonAirport(p qunarPlace) bool {
	haystack := p.AirportName + " " + p.CityName + " " + p.TypeName
	for _, marker := range nonAirportMarkers {
		if strings.Contains(haystack, marker) {
			return true
		}
	}
	return false
}

// displayName 取展示名：城市聚合码用 cityName（如「北京（不限机场）」），机场用 airportName。
func displayName(p qunarPlace, kind PlaceType, code string) string {
	candidates := make([]string, 0, 4)
	if kind == PlaceCity {
		candidates = append(candidates, p.CityName, p.AirportName)
	} else {
		candidates = append(candidates, p.AirportName, p.CityName)
	}
	candidates = append(candidates, p.SuggestSearch.DisplayName)
	for _, c := range candidates {
		if c = strings.TrimSpace(c); c != "" {
			return c
		}
	}
	return code
}

// cityNameOf 取所属城市名：优先 suggestSearch.searchParam，其次从 cityName 去掉「（不限机场）」。
func cityNameOf(p qunarPlace) string {
	if v := strings.TrimSpace(p.SuggestSearch.SearchParam); v != "" {
		return v
	}
	name := strings.TrimSpace(p.CityName)
	if name == "" {
		name = strings.TrimSpace(p.AirportName)
	}
	name = strings.TrimSuffix(name, "（不限机场）")
	name = strings.TrimSuffix(name, "(不限机场)")
	return strings.TrimSpace(name)
}

// unwrapJSONP 剥掉 JSONP 包裹：纯 JSON 原样返回；cb({...}) / null({...}) 取括号内的 JSON。
// 第二返回值表示能否识别出 JSON 载荷。
func unwrapJSONP(data []byte) ([]byte, bool) {
	trimmed := bytes.TrimSpace(data)
	if len(trimmed) == 0 {
		return nil, false
	}
	if trimmed[0] == '{' || trimmed[0] == '[' {
		return trimmed, true
	}
	open := bytes.IndexByte(trimmed, '(')
	closing := bytes.LastIndexByte(trimmed, ')')
	if open < 0 || closing <= open {
		return nil, false
	}
	inner := bytes.TrimSpace(trimmed[open+1 : closing])
	if len(inner) == 0 {
		return nil, false
	}
	return inner, true
}

// objectField 取对象里的某个字段；第二个返回值表示字段是否存在。
func objectField(raw []byte, key string) (json.RawMessage, bool, error) {
	var obj map[string]json.RawMessage
	if err := json.Unmarshal(raw, &obj); err != nil {
		return nil, false, err
	}
	value, ok := obj[key]
	return value, ok, nil
}

// isJSONNull 判断一个字段是不是字面量 null。
func isJSONNull(raw json.RawMessage) bool {
	return string(bytes.TrimSpace(raw)) == "null"
}

// upstreamChanged 构造「上游响应结构变了」错误。
func upstreamChanged(op, detail string, cause error) error {
	err := apperr.New(apperr.ErrUpstreamChanged, apperr.ClassParse, "", op,
		fmt.Sprintf("上游响应结构与预期不符：%s", detail))
	if cause != nil {
		err = err.WithCause(cause)
	}
	return err
}
