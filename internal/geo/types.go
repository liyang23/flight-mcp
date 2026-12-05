// Package geo 负责城市/机场码解析。
//
// 跨渠道码制不一致是可比性的前提问题：去哪儿用城市聚合码与机场三字码，
// 飞猪用自有城市码（西安 = SIA，而 IATA 是 XIY），IATA 又是第三套。
// 本包把这些差异收敛成渠道无关的模型。
package geo

// PlaceType 是地点类型（PRD §4.3，v1.2 由 kind 改名而来，
// 避免与报价粒度 kind 撞名；取值集合不变）。
type PlaceType string

const (
	// PlaceCity 城市聚合码（去哪儿约定等于主机场码）。
	PlaceCity PlaceType = "city"
	// PlaceAirport 单个机场。
	PlaceAirport PlaceType = "airport"
	// PlaceOther 其他（码头、邮轮等非机场条目）。
	PlaceOther PlaceType = "other"
)

// Airport 是一个城市/机场的解析结果。
type Airport struct {
	// Code 是该渠道可用的码（去哪儿给城市聚合码或机场三字码）。
	Code string `json:"code"`
	// Name 是展示名。
	Name string `json:"name"`
	// PlaceType 是地点类型。
	PlaceType PlaceType `json:"placeType"`
	// City 是所属城市名。
	City string `json:"city,omitempty"`
}

// Aliases 是同一地点在各平台的码（PRD §4.3）。
type Aliases struct {
	// IATA 是国际标准三字码。
	IATA []string `json:"iata"`
	// Qunar 是去哪儿侧可用码。
	Qunar []string `json:"qunar"`
	// Fliggy 是飞猪侧自有城市码。
	Fliggy []string `json:"fliggy"`
	// FliggyNote 说明飞猪码与 IATA 不一致的事实。
	FliggyNote string `json:"fliggyNote,omitempty"`
}
