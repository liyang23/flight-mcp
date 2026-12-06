// Package price 负责报价的归一化与口径语义。
//
// 口径语义（PM 与 owner 2026-12-05 定稿，四个字段都在 Quote 级）：
//
//	kind        报价粒度：flight_detail（明细级）/ route_min（航线级聚合价）/ unknown（出现即 bug）
//	priceBasis  含税口径：tax_included / tax_excluded / tax_unknown，每渠道一个常量
//	comparable  恒等于 (kind == flight_detail && priceBasis == tax_included)
//	note        口径提示文案；comparable=false 或 kind=route_min 时必须非空
//
// comparable 的判定与 per-channel priceBasis 常量表只在本包实现一处（basis.go），
// aggregate 包不得重写：price 出结论，aggregate 直接用。
//
// 金额一律用整数分存储与运算，对外输出（元）由传输层换算。
package price

import (
	"time"

	"flight-mcp/internal/channelid"
)

// Kind 是报价粒度。
type Kind string

const (
	// KindFlightDetail 明细级报价：有航班号、时刻、舱位。
	KindFlightDetail Kind = "flight_detail"
	// KindRouteMin 航线级聚合价：无航班号、无时刻。
	KindRouteMin Kind = "route_min"
	// KindUnknown 未归类，实现里出现即视为 bug。
	KindUnknown Kind = "unknown"
)

// PriceBasis 是含税口径。
type PriceBasis string

const (
	// PriceBasisTaxIncluded 渠道直接给一个已含税的价。
	PriceBasisTaxIncluded PriceBasis = "tax_included"
	// PriceBasisTaxExcluded 票面价与税分开给，totalPrice 按 price + tax 合成。
	PriceBasisTaxExcluded PriceBasis = "tax_excluded"
	// PriceBasisTaxUnknown 口径未实测确证。
	PriceBasisTaxUnknown PriceBasis = "tax_unknown"
)

// DetailLevel 是信息粒度。
type DetailLevel string

const (
	// DetailLevelList 有明细与时刻。
	DetailLevelList DetailLevel = "list"
	// DetailLevelLowest 仅价格。
	DetailLevelLowest DetailLevel = "lowest"
	// DetailLevelCalendar 仅日期粒度。
	DetailLevelCalendar DetailLevel = "calendar"
)

// CurrencyCNY 是唯一支持的币种。
const CurrencyCNY = "CNY"

// Passenger 是乘客构成。
type Passenger struct {
	Adult  int `json:"adult"`
	Child  int `json:"child"`
	Infant int `json:"infant"`
}

// Quote 是归一化后的单条报价（内部表示，金额一律整数分）。
type Quote struct {
	// Channel 是报价来源渠道。
	Channel channelid.ID
	// ChannelLabel 是渠道中文名。
	ChannelLabel string
	// Kind 是报价粒度。
	Kind Kind
	// PriceBasis 是含税口径。
	PriceBasis PriceBasis
	// Note 是口径提示文案。
	Note string
	// TotalCents 是成人 1 人单程总价（分），排序键。
	TotalCents int64
	// FareCents 是票面价（分）。
	FareCents int64
	// TaxCents 是税费（分）。
	TaxCents int64
	// PriceBreakdownKnown 表示是否知道票面/税费拆分。
	PriceBreakdownKnown bool
	// Currency 是币种。
	Currency string
	// Passenger 是乘客构成。
	Passenger Passenger
	// Cabin 是舱位名，拿不到时为空。
	Cabin string
	// DetailLevel 是信息粒度。
	DetailLevel DetailLevel
	// Date 是出行日期 YYYY-MM-DD。
	Date string
	// Stops 是经停次数。
	Stops int
	// TotalDurationMin 是总时长（分钟），拿不到时为 nil。
	TotalDurationMin *int
	// Segments 是航段明细；仅明细级报价（detailLevel=list）非空。
	Segments []Segment
	// Route 是航线信息（城市名 / 该渠道城市码 / 机场三字码）。
	Route Route
	// FlightNo 是航班号；仅明细级报价非空。
	FlightNo string
	// BuildPriceCents 是航司舱位基准价（分）。
	//
	// **不作对外 totalPrice、不参与排序**（AC-2.3 / PRD §3.3）：
	// 它是不含附加费的舱位基准价，当到手价会让用户看到的价低于真实到手价。
	// HasBuildPrice 为 false 时本字段无意义。
	BuildPriceCents int64
	// HasBuildPrice 表示 BuildPriceCents 是否有意义。
	HasBuildPrice bool
	// Discount 是上游给的折扣原文（如 "8.5"）。
	//
	// **只保留原样**：上游文案与 PRD §3.3 的读法不一致（12 = 12% 折 / 8.5 = 折后系数），
	// 判不准就不给语义；出参层能转成数字就转，转不了就不给该字段。
	Discount string
	// ObservedAt 是观测时刻。
	ObservedAt time.Time
	// Stale 表示是否来自缓存。
	Stale bool
	// Bookable 表示是否为可出票报价（首批全部为 false）。
	Bookable bool
}
