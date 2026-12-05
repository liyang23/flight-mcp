package fliggy

import (
	"context"
	"net/url"
	"strings"

	"flight-mcp/internal/apperr"
	"flight-mcp/internal/channelid"
	"flight-mcp/internal/geo"
	"flight-mcp/internal/httpx"
)

// City 是飞猪的城市码。
//
// 关键点：**飞猪城市码不是 IATA**（西安 = SIA，IATA 是 XIY；东京 TYO、首尔 SEL）。
// 把 IATA 码直接传进 searchow，上游会回「出发城市三字码或到达城市三字码查不到城市信息」。
type City struct {
	// Code 是飞猪城市码。
	Code string
	// Name 是中文城市名：searchow 的 depCityName / arrCityName 必须传它（yaml 的 notes）。
	Name string
}

// CitySearch 解析城市名，返回飞猪的城市码条目。
//
// 上游是 city_search.do，响应是 **JSONP 包裹**（callback=cb），也可能直接给纯 JSON，
// 两种都兼容：解析交给 internal/geo 的唯一实现（ParseFliggyCities）。
//
// 查不到（result 为空数组）返回空切片且无错误——那是「查不到」不是「失败」。
// 入参为空返回 apperr.ErrInvalidInput。
func (a *Adapter) CitySearch(ctx context.Context, keyword string) ([]geo.Airport, error) {
	key := strings.TrimSpace(keyword)
	if key == "" {
		return nil, apperr.New(apperr.ErrInvalidInput, apperr.ClassInvalidInput,
			string(channelid.FliggyDomestic), opCitySearch, "城市名或三字码为空")
	}
	req := httpx.Request{
		Method: httpMethodGet,
		URL:    CitySearchURL,
		Query: url.Values{
			"lines":          []string{"10"},
			"_input_charset": []string{"utf-8"},
			"needProvince":   []string{"true"},
			"q":              []string{key},
			"callback":       []string{"cb"},
		},
		Headers: citySearchHeaders(),
	}
	body, err := a.doGet(ctx, req)
	if err != nil {
		return nil, err
	}
	airports, err := geo.ParseFliggyCities(body)
	if err != nil {
		return nil, withChannel(err, channelid.FliggyDomestic)
	}
	return airports, nil
}

// ResolveCity 把城市名或三字码解析成飞猪城市码 + 中文名。
//
// 规则（对齐参考实现 reference/python/qunar_flight/fliggy_client.py 的 resolve_city）：
//
//   - 入参为空 → apperr.ErrInvalidInput；
//   - 纯三字母大写 ASCII：仍走 city_search.do 反查中文名；**查不到就采信这个码**
//     （码当名字用），随后 searchow 若认不出这个码，上游会回「查不到城市信息」，
//     本包如实映射成 apperr.ErrNotFound；
//   - 中文名：优先**名称精确匹配**的那一条；都没有就取第一条；
//   - 一条都查不到 → apperr.ErrNotFound（PRD §4.0：城市/机场解析不到）。
//
// 上游本身失败（5xx / 结构变更）时**如实报错**，不吞掉（与参考实现的差异已记在交付说明里）。
func (a *Adapter) ResolveCity(ctx context.Context, keyword string) (City, error) {
	key := strings.TrimSpace(keyword)
	if key == "" {
		return City{}, apperr.New(apperr.ErrInvalidInput, apperr.ClassInvalidInput,
			string(channelid.FliggyDomestic), opResolveCity, "城市名或三字码为空")
	}
	if cached, ok := a.cache.Get(key); ok {
		return cached, nil
	}
	if isThreeLetterCode(key) {
		items, err := a.CitySearch(ctx, key)
		if err != nil {
			return City{}, err
		}
		for _, item := range items {
			if strings.EqualFold(item.Code, key) {
				city := City{Code: key, Name: item.Name}
				a.cache.Put(key, city)
				return city, nil
			}
		}
		// 查不到就采信这个码（参考实现的兜底）。
		city := City{Code: key, Name: key}
		a.cache.Put(key, city)
		return city, nil
	}
	items, err := a.CitySearch(ctx, key)
	if err != nil {
		return City{}, err
	}
	if len(items) == 0 {
		return City{}, apperr.New(apperr.ErrNotFound, apperr.ClassNotFound,
			string(channelid.FliggyDomestic), opResolveCity, "查不到城市："+key)
	}
	// 优先名称精确匹配。
	for _, item := range items {
		if item.Name == key {
			city := City{Code: item.Code, Name: item.Name}
			a.cache.Put(key, city)
			return city, nil
		}
	}
	city := City{Code: items[0].Code, Name: items[0].Name}
	a.cache.Put(key, city)
	return city, nil
}

// isThreeLetterCode 判断入参是不是「纯三字母大写 ASCII」。
func isThreeLetterCode(key string) bool {
	if len(key) != 3 {
		return false
	}
	for i := 0; i < len(key); i++ {
		c := key[i]
		if c < 'A' || c > 'Z' {
			return false
		}
	}
	return true
}
