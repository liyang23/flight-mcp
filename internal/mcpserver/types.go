// Package mcpserver 是 MCP 传输层：工具注册、入参解析、响应包络。
//
// 响应包络与字段名逐字对齐 PRD v1.2：
//   - 包络：{"ok": true, "data": {...}} / {"ok": false, "error": "...", "errorType": "..."}
//   - 报价数组字段名是 quotes（不是 offers），元素类型是 Quote
//   - Quote 级四个口径字段：kind / priceBasis / comparable / note
//   - coverage 四个渠道集合：channelsQueried / channelsSucceeded / channelsFailed / channelsSkipped
//
// 本包只做「协议 ↔ 领域模型」的搬运，不含价格口径判定（那是 internal/price 的唯一职责）。
package mcpserver

import (
	"encoding/json"
	"strconv"
	"strings"
)

// Money 是以「元」为单位的金额，序列化固定两位小数。
//
// 内部一律用整数分存储与运算，出协议时换算成元（PRD §3.2）。
type Money float64

// MarshalJSON 输出固定两位小数的数字（不是字符串）。
func (m Money) MarshalJSON() ([]byte, error) {
	return []byte(strconv.FormatFloat(float64(m), 'f', 2, 64)), nil
}

// UnmarshalJSON 接受数字或数字字符串。
func (m *Money) UnmarshalJSON(data []byte) error {
	s := strings.Trim(string(data), `"`)
	if s == "" || s == "null" {
		*m = 0
		return nil
	}
	f, err := strconv.ParseFloat(s, 64)
	if err != nil {
		return err
	}
	*m = Money(f)
	return nil
}

// Envelope 是所有工具的统一响应包络（PRD §4.0）。
type Envelope[T any] struct {
	// OK 表示整体是否成功。部分渠道失败不影响整体成功。
	OK bool `json:"ok"`
	// Data 是成功时的数据体。
	Data *T `json:"data,omitempty"`
	// Error 是失败时的人类可读原因。
	Error string `json:"error,omitempty"`
	// ErrorType 是失败时的错误分类（PRD §4.0 的枚举）。
	ErrorType string `json:"errorType,omitempty"`
}

// Passenger 是乘客构成。
type Passenger struct {
	Adult  int `json:"adult"`
	Child  int `json:"child"`
	Infant int `json:"infant"`
}

// Route 是报价的航线信息。
type Route struct {
	DepCity    string `json:"depCity"`
	DepCode    string `json:"depCode"`
	DepAirport string `json:"depAirport"`
	ArrCity    string `json:"arrCity"`
	ArrCode    string `json:"arrCode"`
	ArrAirport string `json:"arrAirport"`
}

// Segment 是航段明细。
type Segment struct {
	FlightNo    string `json:"flightNo"`
	DepAirport  string `json:"depAirport"`
	DepTerminal string `json:"depTerminal"`
	DepTime     string `json:"depTime"`
	ArrAirport  string `json:"arrAirport"`
	ArrTerminal string `json:"arrTerminal"`
	ArrTime     string `json:"arrTime"`
	DurationMin *int   `json:"durationMin"`
	Aircraft    string `json:"aircraft"`
	Stops       int    `json:"stops"`
}

// Quote 是归一化后的单条报价（PRD §3.2 字段名逐字对齐）。
type Quote struct {
	Channel             string    `json:"channel"`
	ChannelLabel        string    `json:"channelLabel"`
	Kind                string    `json:"kind"`
	DetailLevel         string    `json:"detailLevel"`
	PriceBasis          string    `json:"priceBasis"`
	Comparable          bool      `json:"comparable"`
	Note                string    `json:"note"`
	Route               Route     `json:"route"`
	Date                string    `json:"date"`
	TotalPrice          Money     `json:"totalPrice"`
	Price               Money     `json:"price"`
	Tax                 Money     `json:"tax"`
	PriceBreakdownKnown bool      `json:"priceBreakdownKnown"`
	Currency            string    `json:"currency"`
	Passenger           Passenger `json:"passenger"`
	Cabin               *string   `json:"cabin"`
	FlightNo            string    `json:"flightNo"`
	Segments            []Segment `json:"segments"`
	Stops               int       `json:"stops"`
	TotalDurationMin    *int      `json:"totalDurationMin"`
	TransferCities      []string  `json:"transferCities"`
	BuildPrice          *Money    `json:"buildPrice"`
	Discount            *float64  `json:"discount"`
	Bookable            bool      `json:"bookable"`
	Stale               bool      `json:"stale"`
	ObservedAt          string    `json:"observedAt"`
	Raw                 any       `json:"raw,omitempty"`
}

// PriceRange 是本次报价的价格区间。
type PriceRange struct {
	Min    Money `json:"min"`
	Max    Money `json:"max"`
	Spread Money `json:"spread"`
}

// ChannelSkipped 是被主动跳过的渠道（如鉴权渠道没有凭证）。
type ChannelSkipped struct {
	Channel   string `json:"channel"`
	Reason    string `json:"reason"`
	ErrorType string `json:"errorType,omitempty"`
	Message   string `json:"message,omitempty"`
}

// ChannelFailed 是查询失败的渠道。
type ChannelFailed struct {
	Channel   string `json:"channel"`
	ErrorType string `json:"errorType"`
	Class     string `json:"class,omitempty"`
	// Reason 是失败原因（PRD §3.7.3 末段：失败原因写在该条目的 reason 字段）。
	//
	// 只在有明确失败原因时给（reauth_channel 的四类失败）；其余场景留空（不出现该键）。
	Reason        string `json:"reason,omitempty"`
	Message       string `json:"message"`
	RetryAfterSec int    `json:"retryAfterSec,omitempty"`
}

// Coverage 是本次查询的渠道覆盖情况（PRD §4.1 的四个集合）。
type Coverage struct {
	ChannelsQueried    []string         `json:"channelsQueried"`
	ChannelsSucceeded  []string         `json:"channelsSucceeded"`
	ChannelsSkipped    []ChannelSkipped `json:"channelsSkipped"`
	ChannelsFailed     []ChannelFailed  `json:"channelsFailed"`
	DepAirportsQueried []string         `json:"depAirportsQueried"`
	ArrAirportsQueried []string         `json:"arrAirportsQueried"`
	Partial            bool             `json:"partial"`
	Note               string           `json:"note"`
}

// QueryEcho 是回显的查询条件。
type QueryEcho struct {
	Dep        string    `json:"dep"`
	Arr        string    `json:"arr"`
	Date       string    `json:"date"`
	TripType   string    `json:"tripType"`
	Passengers Passenger `json:"passengers"`
}

// MultiSourceData 是 search_flights_multi_source 的数据体。
type MultiSourceData struct {
	Query       QueryEcho  `json:"query"`
	Quotes      []Quote    `json:"quotes"`
	Cheapest    *Quote     `json:"cheapest"`
	CheapestAny *Quote     `json:"cheapestAny"`
	PriceRange  PriceRange `json:"priceRange"`
	Coverage    Coverage   `json:"coverage"`
	Notes       []string   `json:"notes"`
	DataEmpty   bool       `json:"dataEmpty"`

	// failedOnly 是**失败态标记**（未导出 ⇒ 不进 JSON，对外契约零新增）。
	//
	// 整体级失败（超时 / 解析不到 / 全部渠道失败）时，失败体里**只装 coverage**：
	// 报价等数据字段整体缺席（不是空数组、不是 null 占位）—— PRD v1.9 §4.0。
	failedOnly bool
}

// MarshalJSON 自定义序列化：失败态只输出 coverage 一个键。
//
// 解法 A（PM 裁定 2026-12-06）：成功态的字段类型与输出**一个都不改**
// （null 出现为 null、空数组出现为 []、0 出现为 0）；失败态靠这里裁掉非 coverage 字段。
//
// 类型别名避免递归调用（别的方法不会继承到 alias 上）。
func (d MultiSourceData) MarshalJSON() ([]byte, error) {
	type alias MultiSourceData
	if d.failedOnly {
		return json.Marshal(struct {
			Coverage Coverage `json:"coverage"`
		}{Coverage: d.Coverage})
	}
	return json.Marshal(alias(d))
}

// FlightDetailsData 是 search_flight_details 的数据体。
type FlightDetailsData struct {
	Quotes   []Quote  `json:"quotes"`
	Count    int      `json:"count"`
	MinPrice *Money   `json:"minPrice"`
	MaxPrice *Money   `json:"maxPrice"`
	Coverage Coverage `json:"coverage"`

	// failedOnly 是失败态标记（未导出 ⇒ 不进 JSON）。
	failedOnly bool
}

// MarshalJSON 自定义序列化：失败态只输出 coverage 一个键（PRD v1.9 §4.0）。
func (d FlightDetailsData) MarshalJSON() ([]byte, error) {
	type alias FlightDetailsData
	if d.failedOnly {
		return json.Marshal(struct {
			Coverage Coverage `json:"coverage"`
		}{Coverage: d.Coverage})
	}
	return json.Marshal(alias(d))
}

// AirportEntry 是一个地点的解析结果（placeType 不是 kind）。
type AirportEntry struct {
	Code      string `json:"code"`
	Name      string `json:"name"`
	PlaceType string `json:"placeType"`
	City      string `json:"city,omitempty"`
}

// AliasesData 是同一地点在各平台的码。
type AliasesData struct {
	IATA       []string `json:"iata"`
	Qunar      []string `json:"qunar"`
	Fliggy     []string `json:"fliggy"`
	FliggyNote string   `json:"fliggyNote,omitempty"`
}

// AirportsData 是 search_airports 的数据体。
type AirportsData struct {
	Keyword  string         `json:"keyword"`
	Primary  *AirportEntry  `json:"primary"`
	Airports []AirportEntry `json:"airports"`
	Aliases  AliasesData    `json:"aliases"`
}

// CheapestDateResult 是窗口里某一天的结果。
type CheapestDateResult struct {
	Date       string `json:"date"`
	TotalPrice *Money `json:"totalPrice"`
	Channel    string `json:"channel"`
	Quote      *Quote `json:"quote"`
	Status     string `json:"status,omitempty"`
	Reason     string `json:"reason,omitempty"`
}

// CheapestDatesData 是 search_cheapest_dates 的数据体。
type CheapestDatesData struct {
	StartDate          string               `json:"startDate"`
	Days               int                  `json:"days"`
	Results            []CheapestDateResult `json:"results"`
	MinPrice           *Money               `json:"minPrice"`
	CheapestDate       string               `json:"cheapestDate"`
	SecondCheapestDate string               `json:"secondCheapestDate"`
	DeltaVsStartDate   *Money               `json:"deltaVsStartDate"`
	CoveredCount       int                  `json:"coveredCount"`
	TotalCount         int                  `json:"totalCount"`
	Coverage           Coverage             `json:"coverage"`
	// DataEmpty 表示窗口内一天价都没拿到（无数据不是错误，ok 仍为 true）。
	DataEmpty bool `json:"dataEmpty"`

	// failedOnly 是失败态标记（未导出 ⇒ 不进 JSON）。
	failedOnly bool
}

// MarshalJSON 自定义序列化：失败态只输出 coverage 一个键（PRD v1.9 §4.0）。
func (d CheapestDatesData) MarshalJSON() ([]byte, error) {
	type alias CheapestDatesData
	if d.failedOnly {
		return json.Marshal(struct {
			Coverage Coverage `json:"coverage"`
		}{Coverage: d.Coverage})
	}
	return json.Marshal(alias(d))
}

// ItineraryLeg 是行程的一段。
//
// 硬约束（PRD §7.6 / AC-9.7）：逐段**不得**出现 durationMin —— 逐航段时长已由
// 报价的 segments[].durationMin 表达；方案级只用 totalDurationMin /
// transferDurationMin / durationKnown。守门位见 mcpserver_l2_durationnull_test.go。
type ItineraryLeg struct {
	Dep  string `json:"dep"`
	Arr  string `json:"arr"`
	Date string `json:"date"`
	// TotalPrice 是该段的最低价（元）；该段查不到价时为 null（不许塌成 0）。
	TotalPrice *Money `json:"totalPrice"`
	// Priced 表示该段是否查到了价。
	Priced bool `json:"priced"`
	// Quote 是该段命中的报价明细；该段查不到价时为 null。
	Quote *Quote `json:"quote"`
}

// ItineraryOption 是一个待比价的行程方案。
type ItineraryOption struct {
	Label string         `json:"label"`
	Legs  []ItineraryLeg `json:"legs"`
}

// OptionCoverage 是单个方案的渠道覆盖与缺价段（PRD §4.5）。
type OptionCoverage struct {
	// ChannelsSucceeded 是本方案查成功的渠道。
	ChannelsSucceeded []string `json:"channelsSucceeded"`
	// ChannelsFailed 是本方案查失败的渠道。
	ChannelsFailed []string `json:"channelsFailed"`
	// LegsWithoutPrice 是查不到价的段下标（从 0 开始）。
	LegsWithoutPrice []int `json:"legsWithoutPrice"`
}

// OptionDelta 是候选方案相对基准的变化量（PRD §4.5 / §4.6）。
type OptionDelta struct {
	// Price 是总价差（元）：候选 − 基准（负数 = 更便宜）。
	Price *Money `json:"price"`
	// DurationMin 是时长差（分钟）：**已知的 0 必须保持 0**（「调顺序不增加总时长」
	// 就是 0），未知时才是 null（PRD §7.6 / AC-9.7）。
	DurationMin *int `json:"durationMin"`
	// NightsPerCity 是候选的每城停留夜数。
	NightsPerCity map[string]int `json:"nightsPerCity"`
	// TotalDays 是候选的总天数。
	TotalDays int `json:"totalDays"`
	// OrderChanged 表示城市访问顺序是否变化。
	OrderChanged bool `json:"orderChanged"`
}

// Recommendation 是推荐结论（PRD §4.5）。
type Recommendation struct {
	// Label 是被推荐的方案标签。
	Label string `json:"label"`
	// Saving 是相对基准省了多少（元）。
	Saving *Money `json:"saving"`
	// CostSummary 是代价说明（如「游玩顺序改变，需调整酒店与门票预订」）。
	CostSummary string `json:"costSummary"`
}

// ComparedOption 是比价后的一个方案。
type ComparedOption struct {
	Label string         `json:"label"`
	Legs  []ItineraryLeg `json:"legs"`
	// TotalPrice 是各段最低价之和（元）；有段查不到价时为 null。
	TotalPrice *Money `json:"totalPrice"`
	// PriceMode 是取价模式；首批恒为 sum_of_leg_lowest（各段最低价之和，
	// 是**参考价**，不是一张联程票的到手价）。
	PriceMode string `json:"priceMode"`
	// PriceStrict 是同一渠道覆盖全部段时的总价；没有单一渠道覆盖全部段时为 null。
	PriceStrict *Money `json:"priceStrict"`
	// TotalDurationMin 是门到门总时长（分钟）；拿不到真实时刻时为 null。
	TotalDurationMin *int `json:"totalDurationMin"`
	// DurationKnown 表示是否拿到了真实起降时刻：拿不到时 TotalDurationMin 为 null。
	// 它是档位判定的唯一依据（PRD §5.5 / AC-8.14），不查城市属国。
	DurationKnown bool `json:"durationKnown"`
	// TransferDurationMin 是中转时长（上一段落地 → 下一段起飞，分钟）；
	// 算不出来时为 null（不许塌成 0）。
	TransferDurationMin *int `json:"transferDurationMin"`
	// StopCount 是中转次数（段数 − 1）。
	StopCount int `json:"stopCount"`
	// TransferCities 是中转城市。
	TransferCities []string `json:"transferCities"`
	// NightsPerCity 是每城停留夜数（由段间日期差推出）。
	NightsPerCity map[string]int `json:"nightsPerCity"`
	// TotalDays 是行程总天数。
	TotalDays int `json:"totalDays"`
	// Coverage 是本方案的渠道覆盖与缺价段。
	Coverage OptionCoverage `json:"coverage"`
	// Comparable 表示该方案的总价能否参与跨渠道比价结论（PRD §3.2 的公式）。
	Comparable bool `json:"comparable"`
	// Saving 是相对基准省了多少（元）；基准自身为 null。
	Saving *Money `json:"saving"`
	// Delta 是相对基准的变化量；基准自身没有 delta（不出现该字段）。
	Delta *OptionDelta `json:"delta,omitempty"`
	// MeetsConstraints 表示是否满足全部硬约束。
	MeetsConstraints bool `json:"meetsConstraints"`
	// Violations 是未满足的规则（如 "R-2: extraDurationMin=240 > 180"）。
	Violations []string `json:"violations"`
	// Quotes 是本方案各段命中的报价明细。
	Quotes []Quote `json:"quotes"`
	// NeedsUserConfirmation 对外字段名按 PRD §5.3 / AC-8.9：needsUserConfirm。
	// Go 字段名保留 NeedsUserConfirmation，与 internal/suggest 的既有引用保持一致。
	NeedsUserConfirmation bool `json:"needsUserConfirm"`
}

// CompareOptionsData 是 compare_itinerary_options 的数据体。
type CompareOptionsData struct {
	BaselineLabel string           `json:"baselineLabel"`
	Options       []ComparedOption `json:"options"`
	// Recommendation 是推荐结论；没有满足硬约束的方案时为 null。
	Recommendation *Recommendation `json:"recommendation"`
	// Notes 是本次比价的诚实性说明（PRD §7.5：所有响应固定带说明）。
	Notes []string `json:"notes"`

	// failedCoverage 是**整体级失败**时失败体里要输出的覆盖集合（PRD v1.9 §4.0）。
	//
	// **未导出**（不进 JSON、不进出参 schema）：PRD §4.5 的顶层返回字段里没有
	// coverage（成功时每个方案自带 coverage，见 OptionCoverage）⇒ 成功态 data
	// 的顶层键是 baselineLabel / options / recommendation / notes；整体失败时
	// 由 MarshalJSON 单独输出 {"coverage": {...}}。
	failedCoverage *Coverage

	// failedOnly 是失败态标记（未导出 ⇒ 不进 JSON）。
	failedOnly bool
}

// MarshalJSON 自定义序列化：失败态只输出 coverage 一个键（PRD v1.9 §4.0）。
func (d CompareOptionsData) MarshalJSON() ([]byte, error) {
	type alias CompareOptionsData
	if d.failedOnly {
		cov := emptyCoverage()
		if d.failedCoverage != nil {
			cov = *d.failedCoverage
		}
		return json.Marshal(struct {
			Coverage Coverage `json:"coverage"`
		}{Coverage: cov})
	}
	return json.Marshal(alias(d))
}

// TripInput 是 suggest_itinerary_variants 的行程骨架。
//
// 入参字段一律带 omitempty：入参的**必填性由工具层校验**（缺字段 / 数量不匹配
// ⇒ InvalidArgument），不由 schema 拦（schema 拦会变成协议级工具错误，
// 而不是 PRD §4.6 要求的 errorType=InvalidArgument）。
type TripInput struct {
	Cities      []string `json:"cities,omitempty"`
	Dates       []string `json:"dates,omitempty"`
	AnchorLabel string   `json:"anchorLabel,omitempty"`
}

// SuggestedVariant 是一个候选行程变体。
//
// 字段口径与 ComparedOption 一致（PRD §4.6：结构同 §4.5 的 options[]），
// 额外给 origin（候选由哪条规则生成）与 changeSummary（人话描述）。
type SuggestedVariant struct {
	Label         string         `json:"label"`
	Origin        string         `json:"origin"`
	ChangeSummary string         `json:"changeSummary"`
	Legs          []ItineraryLeg `json:"legs"`
	// TotalPrice 是各段最低价之和（元）；有段查不到价时为 null。
	TotalPrice *Money `json:"totalPrice"`
	// PriceMode 是取价模式；首批恒为 sum_of_leg_lowest。
	PriceMode string `json:"priceMode"`
	// PriceStrict 是同一渠道覆盖全部段时的总价；没有单一渠道覆盖全部段时为 null。
	PriceStrict *Money `json:"priceStrict"`
	// TotalDurationMin 是门到门总时长（分钟）；拿不到真实时刻时为 null。
	TotalDurationMin *int `json:"totalDurationMin"`
	// DurationKnown 表示是否拿到了真实起降时刻：拿不到时 TotalDurationMin 为 null。
	// 它是档位判定的唯一依据（PRD §5.5 / AC-8.14），不查城市属国。
	DurationKnown bool `json:"durationKnown"`
	// TransferDurationMin 是中转时长（分钟）；算不出来时为 null。
	TransferDurationMin *int `json:"transferDurationMin"`
	// StopCount 是中转次数（段数 − 1）。
	StopCount int `json:"stopCount"`
	// TransferCities 是中转城市。
	TransferCities []string `json:"transferCities"`
	// NightsPerCity 是每城停留夜数。
	NightsPerCity map[string]int `json:"nightsPerCity"`
	// TotalDays 是行程总天数。
	TotalDays int `json:"totalDays"`
	// Coverage 是本候选的渠道覆盖与缺价段。
	Coverage OptionCoverage `json:"coverage"`
	// Comparable 表示该候选的总价能否参与跨渠道比价结论。
	Comparable bool `json:"comparable"`
	// Saving 是相对基准省了多少（元）。
	Saving *Money `json:"saving"`
	// Delta 是相对基准的变化量。
	Delta *OptionDelta `json:"delta,omitempty"`
	// MeetsConstraints 表示是否满足全部硬约束。
	MeetsConstraints bool `json:"meetsConstraints"`
	// Violations 是未满足的规则。
	Violations []string `json:"violations"`
	// NeedsUserConfirmation 对外字段名按 PRD §5.3 / AC-8.9：needsUserConfirm。
	// Go 字段名保留 NeedsUserConfirmation，与 internal/suggest 的既有引用保持一致。
	NeedsUserConfirmation bool `json:"needsUserConfirm"`
}

// SuggestVariantsData 是 suggest_itinerary_variants 的数据体。
type SuggestVariantsData struct {
	Options []SuggestedVariant `json:"options"`
	// Recommendation 是推荐结论；没有满足硬约束的候选时为 null。
	Recommendation *Recommendation `json:"recommendation"`
	// Notes 是本次建议的诚实性说明（PRD §7.5：所有响应固定带说明）。
	Notes []string `json:"notes"`

	// failedCoverage 是**整体级失败**时失败体里要输出的覆盖集合（PRD v1.9 §4.0）。
	//
	// **未导出**（不进 JSON、不进出参 schema）：PRD §4.6 的顶层返回字段里没有
	// coverage（成功时每个候选自带 coverage，见 OptionCoverage）⇒ 成功态 data
	// 的顶层键是 options / recommendation / notes；整体失败时由 MarshalJSON
	// 单独输出 {"coverage": {...}}。
	failedCoverage *Coverage

	// failedOnly 是失败态标记（未导出 ⇒ 不进 JSON）。
	failedOnly bool
}

// MarshalJSON 自定义序列化：失败态只输出 coverage 一个键（PRD v1.9 §4.0）。
func (d SuggestVariantsData) MarshalJSON() ([]byte, error) {
	type alias SuggestVariantsData
	if d.failedOnly {
		cov := emptyCoverage()
		if d.failedCoverage != nil {
			cov = *d.failedCoverage
		}
		return json.Marshal(struct {
			Coverage Coverage `json:"coverage"`
		}{Coverage: cov})
	}
	return json.Marshal(alias(d))
}

// ChannelHealth 是单个渠道的健康状态。
type ChannelHealth struct {
	Channel               string  `json:"channel"`
	Status                string  `json:"status"`
	LastCheckedAt         string  `json:"lastCheckedAt"`
	LastError             *string `json:"lastError"`
	CooldownRemainingSec  int     `json:"cooldownRemainingSec"`
	ConsecutiveFailures   int     `json:"consecutiveFailures"`
	CredentialPresent     *bool   `json:"credentialPresent,omitempty"`
	CredentialFingerprint *string `json:"credentialFingerprint,omitempty"`
	CredentialExpiresAt   *string `json:"credentialExpiresAt,omitempty"`
}

// DeferredChannel 是暂不纳入首批的渠道及原因。
type DeferredChannel struct {
	Channel string `json:"channel"`
	Reason  string `json:"reason"`
}

// ChannelHealthData 是 check_channel_health 的数据体。
type ChannelHealthData struct {
	Channels          []ChannelHealth   `json:"channels"`
	SupportedChannels []string          `json:"supportedChannels"`
	DeferredChannels  []DeferredChannel `json:"deferredChannels"`
}

// ReauthData 是 reauth_channel 的数据体。
//
// 硬约束：只允许这五个字段，不得回显 cookie、cookie 片段、请求头原文或浏览器上下文内容。
type ReauthData struct {
	Channel               string `json:"channel"`
	CredentialPresent     bool   `json:"credentialPresent"`
	CredentialFingerprint string `json:"credentialFingerprint"`
	CredentialExpiresAt   string `json:"credentialExpiresAt"`
	LoggedInAt            string `json:"loggedInAt"`

	// failedCoverage 是**整体级失败**时失败体里要输出的覆盖集合（PM 裁定 ①）。
	//
	// **未导出**（不进 JSON、不进出参 schema）：成功态 data 是 PRD §4.8 的五个字段，
	// 失败态由 MarshalJSON 单独输出 {"coverage": {...}}。
	failedCoverage *Coverage

	// failedOnly 是失败态标记（未导出 ⇒ 不进 JSON）。
	failedOnly bool
}

// MarshalJSON 自定义序列化：失败态只输出 coverage 一个键（PM 裁定 ①）。
func (d ReauthData) MarshalJSON() ([]byte, error) {
	type alias ReauthData
	if d.failedOnly {
		cov := emptyCoverage()
		if d.failedCoverage != nil {
			cov = *d.failedCoverage
		}
		return json.Marshal(struct {
			Coverage Coverage `json:"coverage"`
		}{Coverage: cov})
	}
	return json.Marshal(alias(d))
}
