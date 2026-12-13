package mcpserver

// 本文件是**工具层**：8 个工具的入参校验 + 编排 + 出参组装。
//
// 口径纪律：
//
//   - 入参校验一律产出 InvalidArgument 包络（**不是**协议级错误）：
//     所以入参结构体的字段全部带 omitempty —— schema 不拦必填，
//     缺字段 / 格式错 / 越界都由这里判成 InvalidArgument（PRD §4.0 / §4.1）；
//   - 渠道查询、排序、覆盖集合、错误翻译一律交给聚合层（aggregate.go），
//     本文件不重写价格口径，也不自己拼 coverage；
//   - 「未知」一律出 null，**不许塌成 0**（PRD §7.6）：时长、缺价、总价
//     都按「拿不到就是拿不到」处理（映射细节见 mapping.go）。

import (
	"context"
	"errors"
	"strings"
	"time"

	"flight-mcp/internal/apperr"
	"flight-mcp/internal/channel"
	"flight-mcp/internal/channelid"
	"flight-mcp/internal/config"
	"flight-mcp/internal/credential"
	"flight-mcp/internal/geo"
	"flight-mcp/internal/price"
	"flight-mcp/internal/suggest"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// dateLayout 是入参日期格式（PRD §4.1：YYYY-MM-DD）。
const dateLayout = "2006-01-02"

// 工具名（PRD §4.1–4.8）。名称逐字不得改，测试侧按快照比对。
const (
	ToolSearchFlightsMultiSource = "search_flights_multi_source"
	ToolSearchFlightDetails      = "search_flight_details"
	ToolSearchAirports           = "search_airports"
	ToolSearchCheapestDates      = "search_cheapest_dates"
	ToolCompareItineraryOptions  = "compare_itinerary_options"
	ToolSuggestItineraryVariants = "suggest_itinerary_variants"
	ToolCheckChannelHealth       = "check_channel_health"
	ToolReauthChannel            = "reauth_channel"
)

// reauthSupported 是 reauth_channel 首批支持的渠道。
var reauthSupported = map[channelid.ID]bool{
	channelid.QunarList: true,
}

// 工具层的默认参数（PRD §4.1–§4.6 的默认值列）。
const (
	// defaultLimit 是比价类工具的默认返回条数。
	//
	// ⚠️ **v1.20 起由 30 改为 500**：30 会把真实报价截断 —— 实测上海→南宁单航线就有 43 条
	// （29 直飞 + 14 中转），默认 30 ⇒ 用户看不到完整报价、也看不到中转方案
	// （owner 2026-12-13 实测报障）。调用方仍可显式传更小的 `limit`。
	defaultLimit = 500
	// defaultWindowDays 是日期窗口的默认天数。
	defaultWindowDays = 7
	// maxWindowDays 是日期窗口的天数上限（PRD §4.4 / §6.1：days 取值 1..31）。
	maxWindowDays = 31
	// maxCompareOptions 是比价工具的方案数上限（PRD §4.5：超过 8 个即 InvalidArgument）。
	maxCompareOptions = 8
	// maxSuggestCandidates 是候选数的硬上限。
	//
	// PRD §4.6 只说「maxCandidates 超限 ⇒ InvalidArgument」，没给具体数字；
	// 这里取 50（交付报告里回 PM 确认这个数）。
	maxSuggestCandidates = 50
	// healthProbeKeyword 是健康自检探测用的城市名。
	healthProbeKeyword = "北京"
)

// —— 入参 ——
//
// 入参字段一律带 omitempty：**必填性由工具层校验**，不由 schema 拦。
// 原因是 schema 拦下来的入参错误会变成协议级工具错误（CallToolResult.IsError），
// 而 PRD §4.0 要求入参非法返回 `ok=false` + `errorType=InvalidArgument`。

// PassengerInput 是乘客构成。
//
// 首批只用 adult（PRD §4.1：其余字段进响应回显但不参与取价）。
type PassengerInput struct {
	Adult  *int `json:"adult,omitempty" jsonschema:"成人人数，默认 1"`
	Child  *int `json:"child,omitempty" jsonschema:"儿童人数（首批只回显，不参与取价）"`
	Infant *int `json:"infant,omitempty" jsonschema:"婴儿人数（首批只回显，不参与取价）"`
}

// ConstraintsInput 是行程建议的约束阈值（PRD §5.2 的阈值表 / §4.6 的 constraints）。
//
// 字段名与 PRD §4.6 的示例逐字一致；未传的项用领域层默认值
// （internal/suggest 的 DefaultConfig），传了就显式覆盖。
type ConstraintsInput struct {
	MinSavingYuan         *float64 `json:"minSavingYuan,omitempty" jsonschema:"R-1 至少省多少元，默认 100"`
	MaxExtraDurationMin   *int     `json:"maxExtraDurationMin,omitempty" jsonschema:"R-2 总时长最多增加多少分钟，默认 180"`
	MinTransferMin        *int     `json:"minTransferMin,omitempty" jsonschema:"R-3 中转至少多少分钟，默认 90"`
	MaxTransferMin        *int     `json:"maxTransferMin,omitempty" jsonschema:"R-4 中转至多多少分钟，默认 300"`
	MinStayHours          *int     `json:"minStayHours,omitempty" jsonschema:"R-5 每城至少停留多少小时，默认 12"`
	MaxDateShiftDays      *int     `json:"maxDateShiftDays,omitempty" jsonschema:"R-9 日期平移最多几天，默认 3"`
	AllowOrderChange      *bool    `json:"allowOrderChange,omitempty" jsonschema:"是否生成「调整城市顺序」候选，默认 true"`
	AllowExtraStopCity    *bool    `json:"allowExtraStopCity,omitempty" jsonschema:"是否生成「加中转站」候选，默认 true"`
	RequireSameCountrySet *bool    `json:"requireSameCountrySet,omitempty" jsonschema:"R-7 国家集合是否必须不变，默认 true"`
	KeepFirstLastCity     *bool    `json:"keepFirstLastCity,omitempty" jsonschema:"R-8 首末城市是否固定，默认 true"`
}

// MultiSourceInput 是 search_flights_multi_source 的入参。
type MultiSourceInput struct {
	Dep         string          `json:"dep,omitempty" jsonschema:"出发城市名或三字码"`
	Arr         string          `json:"arr,omitempty" jsonschema:"到达城市名或三字码"`
	Date        string          `json:"date,omitempty" jsonschema:"出发日期，格式 YYYY-MM-DD"`
	TripType    string          `json:"tripType,omitempty" jsonschema:"行程类型，首批只支持 oneway"`
	Passengers  *PassengerInput `json:"passengers,omitempty" jsonschema:"乘客构成"`
	Cabin       string          `json:"cabin,omitempty" jsonschema:"期望舱位（如「经济舱」）"`
	MaxPrice    *float64        `json:"maxPrice,omitempty" jsonschema:"价格上限（元），只影响返回条数"`
	Limit       *int            `json:"limit,omitempty" jsonschema:"返回条数上限，默认 500"`
	Channels    []string        `json:"channels,omitempty" jsonschema:"参与比价的渠道子集"`
	AllAirports *bool           `json:"allAirports,omitempty" jsonschema:"是否展开同城多机场，默认 true"`
	IncludeRaw  *bool           `json:"includeRaw,omitempty" jsonschema:"是否返回渠道原始报文（排障用）"`
}

// FlightDetailsInput 是 search_flight_details 的入参。
type FlightDetailsInput struct {
	Dep      string   `json:"dep,omitempty" jsonschema:"出发城市名或三字码"`
	Arr      string   `json:"arr,omitempty" jsonschema:"到达城市名或三字码"`
	Date     string   `json:"date,omitempty" jsonschema:"出发日期，格式 YYYY-MM-DD"`
	Channel  string   `json:"channel,omitempty" jsonschema:"渠道，首批只支持 fliggy_domestic"`
	MaxPrice *float64 `json:"maxPrice,omitempty" jsonschema:"价格上限（元），只影响返回条数"`
	Limit    *int     `json:"limit,omitempty" jsonschema:"返回条数上限，默认 500"`
	Cabin    string   `json:"cabin,omitempty" jsonschema:"期望舱位（如「经济舱」）"`
}

// AirportsInput 是 search_airports 的入参。
type AirportsInput struct {
	Keyword    string `json:"keyword,omitempty" jsonschema:"城市名或三字码"`
	IncludeAll *bool  `json:"includeAll,omitempty" jsonschema:"是否返回该城市下全部机场，默认 true"`
}

// CheapestDatesInput 是 search_cheapest_dates 的入参。
type CheapestDatesInput struct {
	Dep          string   `json:"dep,omitempty" jsonschema:"出发城市名或三字码"`
	Arr          string   `json:"arr,omitempty" jsonschema:"到达城市名或三字码"`
	StartDate    string   `json:"startDate,omitempty" jsonschema:"窗口起始日，格式 YYYY-MM-DD"`
	Days         *int     `json:"days,omitempty" jsonschema:"窗口天数，取值 1..31，默认 7"`
	Channels     []string `json:"channels,omitempty" jsonschema:"参与比价的渠道子集"`
	AllAirports  *bool    `json:"allAirports,omitempty" jsonschema:"是否展开同城多机场，默认 true"`
	ReturnQuotes *bool    `json:"returnQuotes,omitempty" jsonschema:"是否带上当日最优报价明细，默认 false"`
}

// ItineraryLegInput 是比价工具的**航段入参**：只到出发 / 到达 / 日期。
//
// 为什么不复用对外的 ItineraryLeg：对外 leg 还带 totalPrice / priced / quote
// 三个字段，而 PRD §4.5 的入参示例里航段只有 dep / arr / date —— 价格由服务端查，
// 不由调用方给。复用会让 schema 把这三个字段变成必填，PRD 的入参直接被拒。
type ItineraryLegInput struct {
	Dep  string `json:"dep,omitempty" jsonschema:"出发城市名或三字码"`
	Arr  string `json:"arr,omitempty" jsonschema:"到达城市名或三字码"`
	Date string `json:"date,omitempty" jsonschema:"出发日期，格式 YYYY-MM-DD"`
}

// ItineraryOptionInput 是比价工具的**方案入参**。
type ItineraryOptionInput struct {
	Label string              `json:"label,omitempty" jsonschema:"方案标签（如「原方案」）"`
	Legs  []ItineraryLegInput `json:"legs,omitempty" jsonschema:"方案的航段"`
}

// CompareInput 是 compare_itinerary_options 的入参。
type CompareInput struct {
	Options       []ItineraryOptionInput `json:"options,omitempty" jsonschema:"待比价的行程方案"`
	BaselineLabel string                 `json:"baselineLabel,omitempty" jsonschema:"基准方案的标签"`
	Passengers    *PassengerInput        `json:"passengers,omitempty" jsonschema:"乘客构成"`
	Channels      []string               `json:"channels,omitempty" jsonschema:"参与比价的渠道子集"`
	Constraints   *ConstraintsInput      `json:"constraints,omitempty" jsonschema:"采纳规则阈值"`
}

// SuggestInput 是 suggest_itinerary_variants 的入参。
type SuggestInput struct {
	Trip          TripInput         `json:"trip,omitempty" jsonschema:"行程骨架：城市序列与日期序列"`
	Constraints   *ConstraintsInput `json:"constraints,omitempty" jsonschema:"采纳规则阈值"`
	Channels      []string          `json:"channels,omitempty" jsonschema:"参与比价的渠道子集"`
	MaxCandidates *int              `json:"maxCandidates,omitempty" jsonschema:"候选数上限"`
}

// HealthInput 是 check_channel_health 的入参。
type HealthInput struct {
	Channels []string `json:"channels,omitempty" jsonschema:"要检查的渠道子集，默认全部"`
	Probe    *bool    `json:"probe,omitempty" jsonschema:"是否发真实探测请求，默认 false"`
}

// ReauthInput 是 reauth_channel 的入参。
type ReauthInput struct {
	Channel    string `json:"channel,omitempty" jsonschema:"要刷新凭证的渠道，首批只支持 qunar_list"`
	ExpiresAt  string `json:"expires_at,omitempty" jsonschema:"凭证过期时间（ISO8601），不传按默认 +24 小时"`
	TimeoutSec *int   `json:"timeout_sec,omitempty" jsonschema:"等待用户完成登录的最长时间秒数，默认 300"`
}

// registerTools 注册全部工具。
//
// 出参 schema 一律走 outputSchema（见 schema.go）：与 SDK 按类型推断的默认 schema
// 只差一处 —— **data 的必填集被清空**，好让整体级失败的失败体（data 里只有
// coverage）能通过 SDK 的出参校验，而不是变成协议级错误。
func registerTools(server *mcp.Server, cfg config.Config, reg *channel.Registry) {
	mcp.AddTool(server, &mcp.Tool{
		Name:         ToolSearchFlightsMultiSource,
		Description:  "按航线查多渠道价格，按价格升序。返回的 quotes 里，只有 comparable=true 的报价才能被称为「最便宜」；cheapest 只在这些报价里选，cheapestAny 是列表里价格最低的一条（任何 kind）。",
		OutputSchema: outputSchema[MultiSourceData](),
	}, handleMultiSource(cfg, reg))

	mcp.AddTool(server, &mcp.Tool{
		Name:         ToolSearchFlightDetails,
		Description:  "查单个渠道的完整航班明细（有航班号、时刻、舱位）。",
		OutputSchema: outputSchema[FlightDetailsData](),
	}, handleFlightDetails(cfg, reg))

	mcp.AddTool(server, &mcp.Tool{
		Name:         ToolSearchAirports,
		Description:  "查城市/机场码，同时给出 IATA 码与各平台自有码（飞猪城市码与 IATA 不一致）。",
		OutputSchema: outputSchema[AirportsData](),
	}, handleAirports(cfg, reg))

	mcp.AddTool(server, &mcp.Tool{
		Name:         ToolSearchCheapestDates,
		Description:  "在日期窗口里找更便宜的日期。没查到的日子也会显式出现在 results 里（totalPrice=null, status=not_covered）。",
		OutputSchema: outputSchema[CheapestDatesData](),
	}, handleCheapestDates(cfg, reg))

	mcp.AddTool(server, &mcp.Tool{
		Name:         ToolCompareItineraryOptions,
		Description:  "多段/中转方案比价：把原方案与调整方案放在一起算总价、总时长、中转与代价。",
		OutputSchema: outputSchemaWithFailureCoverage[CompareOptionsData](),
	}, handleCompareOptions(cfg, reg))

	mcp.AddTool(server, &mcp.Tool{
		Name:         ToolSuggestItineraryVariants,
		Description:  "生成候选行程变体（加中转站/调整城市顺序/平移日期）并比价。国际线与无真实时刻的候选只给建议，不会自动采纳。",
		OutputSchema: outputSchemaWithFailureCoverage[SuggestVariantsData](),
	}, handleSuggestVariants(cfg, reg))

	mcp.AddTool(server, &mcp.Tool{
		Name:         ToolCheckChannelHealth,
		Description:  "渠道健康自检：各渠道最近状态、冷却剩余时间与凭证状态（只回显指纹，不回显凭证明文）。",
		OutputSchema: outputSchema[ChannelHealthData](),
	}, handleChannelHealth(cfg, reg))

	mcp.AddTool(server, &mcp.Tool{
		Name:         ToolReauthChannel,
		Description:  "引导用户在浏览器里登录，刷新指定渠道的凭证并落盘到仓库外的 0600 文件。只返回指纹与过期时间，不回显 cookie。",
		OutputSchema: outputSchemaWithFailureCoverage[ReauthData](),
	}, handleReauthChannel(cfg, reg))
}

// emptyCoverage 是没有渠道参与时的空覆盖集合。
//
// 四个集合一律是**空数组**（不是 null）：测试侧按「集合存在且为空」断言
// （合并入库的 tools_test.go 明确要求四个集合都非 nil）。
func emptyCoverage() Coverage {
	return Coverage{
		ChannelsQueried:    []string{},
		ChannelsSucceeded:  []string{},
		ChannelsSkipped:    []ChannelSkipped{},
		ChannelsFailed:     []ChannelFailed{},
		DepAirportsQueried: []string{},
		ArrAirportsQueried: []string{},
	}
}

// validDate 校验日期格式。
func validDate(s string) bool {
	_, err := time.Parse(dateLayout, s)
	return err == nil
}

// invalidEnvelope 造一个 InvalidArgument 的失败包络。
//
// 内部 kind 由 apperr.KindCode 翻译成对外 errorType（这里恒为 InvalidArgument），
// 本文件不硬写字面量。
func invalidEnvelope[T any](msg string) Envelope[T] {
	return Envelope[T]{
		OK:        false,
		Error:     msg,
		ErrorType: apperr.KindCode(apperr.ErrInvalidInput),
	}
}

// failureEnvelope 造一个整体级失败（超时 / 解析不到 / 全部渠道失败）的包络。
//
// **失败时也带 data**，但 data 里**只装 coverage**（PRD v1.9 §4.0）：
// 报价/建议/日期/alias 等数据字段**整体缺席**（不是空数组、不是 null 占位）；
// coverage 的四个渠道集合必须存在且都是数组（没有条目时是 []）。
//
// data 必须是**已置失败标记的数据体指针**（failedOnly=true）：序列化时只输出 coverage。
//
// Data 非 nil 是硬要求：Envelope[T].Data 带 omitempty，给 nil 会让 data 整条消失。
func failureEnvelope[T any](f *aggFailure, data *T) Envelope[T] {
	return Envelope[T]{
		OK:        false,
		Error:     f.Error,
		ErrorType: f.ErrorType,
		Data:      data,
	}
}

// passengerOf 把入参的乘客构成归一（默认成人 1 人）。
//
// child / infant 首批**只回显不参与取价**（PRD §4.1），所以这里只做归一，不报错。
func passengerOf(in *PassengerInput) price.Passenger {
	p := price.Passenger{Adult: 1}
	if in == nil {
		return p
	}
	if in.Adult != nil {
		p.Adult = *in.Adult
	}
	if in.Child != nil {
		p.Child = *in.Child
	}
	if in.Infant != nil {
		p.Infant = *in.Infant
	}
	return p
}

// echoPassenger 把内部乘客构成映射成回显结构。
func echoPassenger(p price.Passenger) Passenger {
	return Passenger{Adult: p.Adult, Child: p.Child, Infant: p.Infant}
}

// quoteFilter 是出参前的报价筛选参数。
type quoteFilter struct {
	// cabin 是期望舱位；空 = 不筛。
	cabin string
	// maxCents 是价格上限（分）；nil = 不筛。
	maxCents *int64
	// limit 是返回条数上限；<= 0 = 不限。
	limit int
}

// filterOffers 按舱位 / 价格上限筛选报价，并按 limit 截断。
//
// 舱位口径（PRD §4.1）：**筛不到任何一条时不筛掉任何报价**，只在 notes 里提示。
// 价格上限只影响返回条数，不影响渠道查询。
func filterOffers(offers []price.Offer, f quoteFilter) (kept []price.Offer, cabinMatched bool) {
	kept = offers
	if f.cabin != "" {
		matched := make([]price.Offer, 0, len(offers))
		for _, o := range offers {
			if cabinMatches(o.Quote.Cabin, f.cabin) {
				matched = append(matched, o)
			}
		}
		if len(matched) > 0 {
			kept = matched
			cabinMatched = true
		}
	}
	if f.maxCents != nil {
		filtered := make([]price.Offer, 0, len(kept))
		for _, o := range kept {
			if o.Quote.TotalCents <= *f.maxCents {
				filtered = append(filtered, o)
			}
		}
		kept = filtered
	}
	if f.limit > 0 && len(kept) > f.limit {
		kept = kept[:f.limit]
	}
	return kept, cabinMatched
}

// cabinMatches 判断报价舱位是否匹配期望舱位。
//
// 匹配口径：包含关系（期望「经济舱」、上游给「经济舱 (Y)」也算匹配）。
func cabinMatches(quoteCabin, want string) bool {
	if quoteCabin == "" || want == "" {
		return false
	}
	return strings.Contains(quoteCabin, want) || strings.Contains(want, quoteCabin)
}

// priceRangeOf 算本次返回报价的价格区间。
//
// 空集合时给零值区间（没有报价就没有区间可言，不塌成别的口径）。
func priceRangeOf(offers []price.Offer) PriceRange {
	out := PriceRange{}
	if len(offers) == 0 {
		return out
	}
	minCents, maxCents := offers[0].Quote.TotalCents, offers[0].Quote.TotalCents
	for _, o := range offers {
		if o.Quote.TotalCents < minCents {
			minCents = o.Quote.TotalCents
		}
		if o.Quote.TotalCents > maxCents {
			maxCents = o.Quote.TotalCents
		}
	}
	out.Min = centsToMoney(minCents)
	out.Max = centsToMoney(maxCents)
	out.Spread = centsToMoney(maxCents - minCents)
	return out
}

// handleMultiSource 是 search_flights_multi_source。
//
// 口径（PRD §4.1）：
//   - 排序：totalPrice 升序 → totalDurationMin 升序（null 最后）→ channel 字典序
//     （由聚合层的 price.SortOffers 保证，AC-1.2）；
//   - cheapest 只在 comparable=true 的报价里选；cheapestAny 是任何 kind 的最低价；
//   - 无价不是错误：ok=true + dataEmpty=true + quotes=[]；
//   - 部分渠道失败仍是 ok=true，失败渠道进 coverage.channelsFailed。
func handleMultiSource(cfg config.Config, reg *channel.Registry) func(context.Context, *mcp.CallToolRequest, MultiSourceInput) (*mcp.CallToolResult, Envelope[MultiSourceData], error) {
	return func(ctx context.Context, _ *mcp.CallToolRequest, in MultiSourceInput) (*mcp.CallToolResult, Envelope[MultiSourceData], error) {
		dep := strings.TrimSpace(in.Dep)
		arr := strings.TrimSpace(in.Arr)
		if dep == "" || arr == "" {
			return nil, invalidEnvelope[MultiSourceData]("dep 与 arr 都不能为空"), nil
		}
		if !validDate(in.Date) {
			return nil, invalidEnvelope[MultiSourceData]("date 必须是 YYYY-MM-DD"), nil
		}
		tripType := strings.TrimSpace(in.TripType)
		if tripType == "" {
			tripType = "oneway"
		}
		if tripType != "oneway" {
			return nil, invalidEnvelope[MultiSourceData]("首批只实现单程：tripType 只能是 oneway"), nil
		}
		started := time.Now()
		limit := defaultLimit
		if in.Limit != nil {
			limit = *in.Limit
		}
		if limit <= 0 {
			return nil, invalidEnvelope[MultiSourceData]("limit 必须大于 0"), nil
		}
		var maxCents *int64
		if in.MaxPrice != nil {
			cents, err := price.YuanToCents(*in.MaxPrice)
			if err != nil {
				return nil, invalidEnvelope[MultiSourceData]("maxPrice 非法：" + err.Error()), nil
			}
			maxCents = &cents
		}
		ids, err := resolveChannels(in.Channels)
		if err != nil {
			return nil, invalidEnvelope[MultiSourceData](err.Error()), nil
		}
		passenger := passengerOf(in.Passengers)
		if passenger.Adult < 1 {
			return nil, invalidEnvelope[MultiSourceData]("passengers.adult 至少为 1"), nil
		}
		allAirports := true
		if in.AllAirports != nil {
			allAirports = *in.AllAirports
		}

		ctx, cancel := toolContext(ctx)
		defer cancel()

		res, failure := newAggregator(reg).query(ctx, ids, []routeQuery{{
			Dep: dep, Arr: arr, Dates: []string{in.Date}, AllAirports: allAirports,
		}})
		if failure != nil {
			return nil, failureEnvelope[MultiSourceData](failure, &MultiSourceData{
				failedOnly: true,
				Coverage:   failure.Coverage,
			}), nil
		}

		kept, cabinMatched := filterOffers(res.Offers, quoteFilter{
			cabin: strings.TrimSpace(in.Cabin), maxCents: maxCents, limit: limit,
		})
		// 诊断日志（FLIGHT_MCP_LOG=1 才开）：记筛选前后条数 —— 排查「为什么只查到 N 条」。
		logFiltered(ToolSearchFlightsMultiSource, dep, arr, in.Date,
			len(res.Offers), len(kept), limit, in.MaxPrice != nil,
			strings.TrimSpace(in.Cabin), allAirports, in.Channels, time.Since(started))
		quotes := make([]Quote, 0, len(kept))
		for _, o := range kept {
			quotes = append(quotes, mapQuote(o.Quote))
		}
		notes := append([]string{}, res.Notes...)
		if strings.TrimSpace(in.Cabin) != "" && !cabinMatched {
			notes = append(notes, "没有报价匹配期望舱位「"+strings.TrimSpace(in.Cabin)+"」，本次未按舱位筛选")
		}
		if in.MaxPrice != nil {
			notes = append(notes, "已按 maxPrice 过滤返回的报价（不影响渠道查询）")
		}
		if in.IncludeRaw != nil && *in.IncludeRaw {
			notes = append(notes, "本批渠道未保留原始报文，includeRaw 暂无内容可给")
		}

		data := MultiSourceData{
			Query: QueryEcho{
				Dep: dep, Arr: arr, Date: in.Date, TripType: tripType,
				Passengers: echoPassenger(passenger),
			},
			Quotes:      quotes,
			Cheapest:    nil,
			CheapestAny: nil,
			PriceRange:  priceRangeOf(kept),
			Coverage:    coverageDTO(res),
			Notes:       notes,
			DataEmpty:   len(quotes) == 0,
		}
		// cheapest 只在 comparable=true 的报价里选（AC-1.8 / PRD §3.2）；
		// cheapestAny 是列表里价格最低的一条（任何 kind 都算）。
		if best := price.Cheapest(kept); best != nil {
			q := mapQuote(best.Quote)
			data.Cheapest = &q
		}
		if best := price.CheapestAny(kept); best != nil {
			q := mapQuote(best.Quote)
			data.CheapestAny = &q
		}
		return nil, Envelope[MultiSourceData]{OK: true, Data: &data}, nil
	}
}

// handleFlightDetails 是 search_flight_details。
//
// 首批只允许 channel=fliggy_domestic（PRD §4.2：传了首批未支持的 channel ⇒
// InvalidArgument）；返回的报价只留 detailLevel=list 的明细级报价。
func handleFlightDetails(cfg config.Config, reg *channel.Registry) func(context.Context, *mcp.CallToolRequest, FlightDetailsInput) (*mcp.CallToolResult, Envelope[FlightDetailsData], error) {
	return func(ctx context.Context, _ *mcp.CallToolRequest, in FlightDetailsInput) (*mcp.CallToolResult, Envelope[FlightDetailsData], error) {
		dep := strings.TrimSpace(in.Dep)
		arr := strings.TrimSpace(in.Arr)
		if dep == "" || arr == "" {
			return nil, invalidEnvelope[FlightDetailsData]("dep 与 arr 都不能为空"), nil
		}
		if !validDate(in.Date) {
			return nil, invalidEnvelope[FlightDetailsData]("date 必须是 YYYY-MM-DD"), nil
		}
		channelID := channelid.ID(strings.TrimSpace(in.Channel))
		if channelID == "" {
			channelID = channelid.FliggyDomestic
		}
		if channelID != channelid.FliggyDomestic {
			return nil, invalidEnvelope[FlightDetailsData]("首批只支持 channel=fliggy_domestic"), nil
		}
		limit := defaultLimit
		if in.Limit != nil {
			limit = *in.Limit
		}
		if limit <= 0 {
			return nil, invalidEnvelope[FlightDetailsData]("limit 必须大于 0"), nil
		}
		var maxCents *int64
		if in.MaxPrice != nil {
			cents, err := price.YuanToCents(*in.MaxPrice)
			if err != nil {
				return nil, invalidEnvelope[FlightDetailsData]("maxPrice 非法：" + err.Error()), nil
			}
			maxCents = &cents
		}

		ctx, cancel := toolContext(ctx)
		defer cancel()

		res, failure := newAggregator(reg).query(ctx, []channelid.ID{channelID}, []routeQuery{{
			Dep: dep, Arr: arr, Dates: []string{in.Date}, AllAirports: true,
		}})
		if failure != nil {
			// 失败体只装 coverage（PRD v1.9 §4.0）：quotes / count / minPrice /
			// maxPrice 整体缺席，不是空数组、不是 null 占位。
			return nil, failureEnvelope[FlightDetailsData](failure, &FlightDetailsData{
				failedOnly: true,
				Coverage:   failure.Coverage,
			}), nil
		}

		// 只留明细级报价（PRD §4.2：quotes[] 是 detailLevel=list 的 Quote）。
		listOffers := make([]price.Offer, 0, len(res.Offers))
		for _, o := range res.Offers {
			if o.Quote.DetailLevel == price.DetailLevelList {
				listOffers = append(listOffers, o)
			}
		}
		kept, cabinMatched := filterOffers(listOffers, quoteFilter{
			cabin: strings.TrimSpace(in.Cabin), maxCents: maxCents, limit: limit,
		})
		quotes := make([]Quote, 0, len(kept))
		for _, o := range kept {
			quotes = append(quotes, mapQuote(o.Quote))
		}
		data := FlightDetailsData{
			Quotes:   quotes,
			Count:    len(quotes),
			MinPrice: nil,
			MaxPrice: nil,
			Coverage: coverageDTO(res),
		}
		if len(kept) > 0 {
			lo, hi := kept[0].Quote.TotalCents, kept[0].Quote.TotalCents
			for _, o := range kept {
				if o.Quote.TotalCents < lo {
					lo = o.Quote.TotalCents
				}
				if o.Quote.TotalCents > hi {
					hi = o.Quote.TotalCents
				}
			}
			data.MinPrice = moneyPtr(centsToMoney(lo))
			data.MaxPrice = moneyPtr(centsToMoney(hi))
		}
		if strings.TrimSpace(in.Cabin) != "" && !cabinMatched {
			// 舱位筛不到时不筛掉报价（PRD §4.1），本次没有 notes 字段可放，
			// 说明并入 coverage.note。
			data.Coverage.Note = appendNote(data.Coverage.Note,
				"没有报价匹配期望舱位「"+strings.TrimSpace(in.Cabin)+"」，本次未按舱位筛选")
		}
		return nil, Envelope[FlightDetailsData]{OK: true, Data: &data}, nil
	}
}

// appendNote 在一句说明后面追加一句（已有说明时用「；」连接）。
func appendNote(note, extra string) string {
	if note == "" {
		return extra
	}
	return note + "；" + extra
}

// handleAirports 是 search_airports。
//
// 口径（PRD §4.3）：必须同时给出 IATA 码与各平台自有码，否则调用方拿着飞猪码
// 去查飞猪之外的渠道会「查不到城市」。
func handleAirports(cfg config.Config, reg *channel.Registry) func(context.Context, *mcp.CallToolRequest, AirportsInput) (*mcp.CallToolResult, Envelope[AirportsData], error) {
	return func(ctx context.Context, _ *mcp.CallToolRequest, in AirportsInput) (*mcp.CallToolResult, Envelope[AirportsData], error) {
		keyword := strings.TrimSpace(in.Keyword)
		if keyword == "" {
			return nil, invalidEnvelope[AirportsData]("keyword 不能为空"), nil
		}

		ctx, cancel := toolContext(ctx)
		defer cancel()

		// 地点解析不是比价渠道：不进 coverage 四集合，只服务本工具。
		type source struct {
			id     channelid.ID
			places []geo.Airport
			err    error
		}
		var sources []source
		for _, id := range channelid.All() {
			placer, ok := reg.PlaceQuerierOf(id)
			if !ok {
				continue
			}
			places, err := placer.Places(ctx, keyword)
			sources = append(sources, source{id: id, places: places, err: err})
		}

		if len(sources) == 0 {
			// 本进程没有可解析地点的渠道（默认未开启真实触网）：不是错误，
			// 但也解析不到任何码，如实说明。
			return nil, Envelope[AirportsData]{OK: true, Data: &AirportsData{
				Keyword:  keyword,
				Primary:  nil,
				Airports: []AirportEntry{},
				Aliases:  AliasesData{IATA: []string{}, Qunar: []string{}, Fliggy: []string{}},
			}}, nil
		}

		airports := []AirportEntry{}
		qunarCodes := []string{}
		fliggyCodes := []string{}
		iataCodes := []string{}
		failed := 0
		for _, s := range sources {
			if s.err != nil {
				failed++
				continue
			}
			for _, p := range s.places {
				entry := AirportEntry{Code: p.Code, Name: p.Name, PlaceType: string(p.PlaceType), City: p.City}
				if !containsAirportEntry(airports, entry) {
					airports = append(airports, entry)
				}
				switch s.id {
				case channelid.QunarLowprice:
					qunarCodes = append(qunarCodes, p.Code)
					// 去哪儿约定城市聚合码等于主机场码（internal/geo 的说明），
					// 所以去哪儿侧的码就是 IATA 码。
					iataCodes = append(iataCodes, p.Code)
				case channelid.FliggyDomestic:
					fliggyCodes = append(fliggyCodes, p.Code)
				}
			}
		}
		qunarCodes = dedupeStrings(qunarCodes)
		fliggyCodes = dedupeStrings(fliggyCodes)
		iataCodes = dedupeStrings(iataCodes)

		if len(airports) == 0 && failed == len(sources) {
			// 所有渠道都失败 ⇒ 整体失败（对齐聚合层的口径）。
			return nil, Envelope[AirportsData]{
				OK:        false,
				Error:     "地点解析渠道本次全部失败",
				ErrorType: apperr.ErrorTypeAllChannelsUnavailable,
			}, nil
		}
		if len(airports) == 0 {
			// 渠道正常但解析不到 ⇒ NotFound（PRD §4.3）。
			return nil, Envelope[AirportsData]{
				OK:        false,
				Error:     "解析不到城市或机场：" + keyword,
				ErrorType: apperr.KindCode(apperr.ErrNotFound),
			}, nil
		}

		var primary *AirportEntry
		for i := range airports {
			if airports[i].PlaceType == string(geo.PlaceCity) {
				primary = &airports[i]
				break
			}
		}
		if primary == nil {
			primary = &airports[0]
		}

		aliases := AliasesData{IATA: iataCodes, Qunar: qunarCodes, Fliggy: fliggyCodes}
		if len(fliggyCodes) > 0 && !sameStringSet(fliggyCodes, iataCodes) {
			aliases.FliggyNote = "飞猪用自有城市码，与 IATA 不一致（西安=SIA / IATA=XIY）"
		}
		return nil, Envelope[AirportsData]{OK: true, Data: &AirportsData{
			Keyword:  keyword,
			Primary:  primary,
			Airports: airports,
			Aliases:  aliases,
		}}, nil
	}
}

// containsAirportEntry 判断同一个地点条目是否已出现。
func containsAirportEntry(list []AirportEntry, e AirportEntry) bool {
	for _, v := range list {
		if v.Code == e.Code && v.Name == e.Name && v.PlaceType == e.PlaceType {
			return true
		}
	}
	return false
}

// sameStringSet 判断两个字符串集合是否相同（与顺序无关）。
func sameStringSet(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	seen := make(map[string]bool, len(a))
	for _, v := range a {
		seen[v] = true
	}
	for _, v := range b {
		if !seen[v] {
			return false
		}
	}
	return true
}

// handleCheapestDates 是 search_cheapest_dates。
//
// 口径（PRD §4.4）：窗口里**每一天都要出现在 results 里**，没查到的那天显式给
// totalPrice=null + status=not_covered + reason，不得省略。
func handleCheapestDates(cfg config.Config, reg *channel.Registry) func(context.Context, *mcp.CallToolRequest, CheapestDatesInput) (*mcp.CallToolResult, Envelope[CheapestDatesData], error) {
	return func(ctx context.Context, _ *mcp.CallToolRequest, in CheapestDatesInput) (*mcp.CallToolResult, Envelope[CheapestDatesData], error) {
		dep := strings.TrimSpace(in.Dep)
		arr := strings.TrimSpace(in.Arr)
		if dep == "" || arr == "" {
			return nil, invalidEnvelope[CheapestDatesData]("dep 与 arr 都不能为空"), nil
		}
		if !validDate(in.StartDate) {
			return nil, invalidEnvelope[CheapestDatesData]("startDate 必须是 YYYY-MM-DD"), nil
		}
		days := defaultWindowDays
		if in.Days != nil {
			days = *in.Days
		}
		if days < 1 || days > maxWindowDays {
			return nil, invalidEnvelope[CheapestDatesData]("days 必须在 1..31 之间"), nil
		}
		dates, err := suggest.WindowDates(in.StartDate, days)
		if err != nil {
			return nil, invalidEnvelope[CheapestDatesData](err.Error()), nil
		}
		ids, err := resolveChannels(in.Channels)
		if err != nil {
			return nil, invalidEnvelope[CheapestDatesData](err.Error()), nil
		}
		allAirports := true
		if in.AllAirports != nil {
			allAirports = *in.AllAirports
		}
		returnQuotes := false
		if in.ReturnQuotes != nil {
			returnQuotes = *in.ReturnQuotes
		}

		ctx, cancel := toolContext(ctx)
		defer cancel()

		res, failure := newAggregator(reg).query(ctx, ids, []routeQuery{{
			Dep: dep, Arr: arr, Dates: dates, AllAirports: allAirports,
		}})
		if failure != nil {
			// 失败体只装 coverage（PRD v1.9 §4.0）：results / cheapestDate 等
			// 数据字段整体缺席，不是空数组、不是 null 占位。
			return nil, failureEnvelope[CheapestDatesData](failure, &CheapestDatesData{
				failedOnly: true,
				Coverage:   failure.Coverage,
			}), nil
		}

		// 每天取最低价的一条（任何 kind 都算；日期窗口只比价，不下“最便宜”结论）。
		dayBest := map[string]price.Offer{}
		for _, o := range res.Offers {
			if _, ok := dayBest[o.Quote.Date]; ok {
				continue
			}
			dayBest[o.Quote.Date] = o
		}
		notCoveredReason := notCoveredReasonOf(res)

		dayQuotes := make([]suggest.DayQuote, 0, len(dates))
		results := make([]CheapestDateResult, 0, len(dates))
		for _, d := range dates {
			offer, ok := dayBest[d]
			if !ok {
				dayQuotes = append(dayQuotes, suggest.DayQuote{
					Date: d, HasPrice: false, Status: suggest.DayStatusNotCovered,
					Reason: notCoveredReason,
				})
				results = append(results, CheapestDateResult{
					Date: d, TotalPrice: nil, Channel: "", Quote: nil,
					Status: suggest.DayStatusNotCovered, Reason: notCoveredReason,
				})
				continue
			}
			dayQuotes = append(dayQuotes, suggest.DayQuote{
				Date: d, TotalCents: offer.Quote.TotalCents, HasPrice: true,
				Status: suggest.DayStatusCovered, Channel: offer.Quote.Channel,
			})
			entry := CheapestDateResult{
				Date: d, TotalPrice: moneyPtr(centsToMoney(offer.Quote.TotalCents)),
				Channel: offer.Quote.Channel.String(), Quote: nil,
			}
			if returnQuotes {
				q := mapQuote(offer.Quote)
				entry.Quote = &q
			}
			results = append(results, entry)
		}

		picked := suggest.PickCheapestDates(dayQuotes)
		data := CheapestDatesData{
			StartDate:          in.StartDate,
			Days:               days,
			Results:            results,
			MinPrice:           nil,
			CheapestDate:       "",
			SecondCheapestDate: "",
			DeltaVsStartDate:   nil,
			CoveredCount:       picked.CoveredCount,
			TotalCount:         picked.TotalCount,
			Coverage:           coverageDTO(res),
			DataEmpty:          picked.CoveredCount == 0,
		}
		if picked.CheapestDate != nil {
			data.CheapestDate = *picked.CheapestDate
			data.MinPrice = moneyPtr(centsToMoney(picked.MinCents))
		}
		if picked.SecondCheapestDate != nil {
			data.SecondCheapestDate = *picked.SecondCheapestDate
		}
		if picked.CheapestDate != nil {
			data.DeltaVsStartDate = moneyPtr(centsToMoney(picked.DeltaVsStartCents))
		}
		return nil, Envelope[CheapestDatesData]{OK: true, Data: &data}, nil
	}
}

// notCoveredReasonOf 给「没查到价的那天」一个原因。
//
// 渠道失败 ⇒ 用该渠道的对外 errorType（PRD §4.4 的示例就是 RateLimited）；
// 渠道成功但当天没价 ⇒ 用 no_quote（**不用** NoData：PRD §4.0 明确 NoData
// 仅供内部诊断、不进响应体）。
func notCoveredReasonOf(res aggResult) string {
	for _, f := range res.Coverage.ChannelsFailed {
		if f.ErrorType != "" {
			return f.ErrorType
		}
	}
	return "no_quote"
}

// handleCompareOptions 是 compare_itinerary_options。
//
// 口径见 PRD §4.5：总价 = 各段最低价之和（priceMode=sum_of_leg_lowest，参考价），
// 某段无价 ⇒ 该方案 comparable=false 且列出缺价段，**不让整个调用失败**。
func handleCompareOptions(cfg config.Config, reg *channel.Registry) func(context.Context, *mcp.CallToolRequest, CompareInput) (*mcp.CallToolResult, Envelope[CompareOptionsData], error) {
	return func(ctx context.Context, _ *mcp.CallToolRequest, in CompareInput) (*mcp.CallToolResult, Envelope[CompareOptionsData], error) {
		if len(in.Options) == 0 {
			return nil, invalidEnvelope[CompareOptionsData]("options 不能为空"), nil
		}
		if len(in.Options) > maxCompareOptions {
			return nil, invalidEnvelope[CompareOptionsData]("方案数超限：最多 8 个"), nil
		}
		for i, opt := range in.Options {
			if len(opt.Legs) == 0 {
				return nil, invalidEnvelope[CompareOptionsData]("每个方案的 legs 都不能为空"), nil
			}
			for j, leg := range opt.Legs {
				if strings.TrimSpace(leg.Dep) == "" || strings.TrimSpace(leg.Arr) == "" {
					return nil, invalidEnvelope[CompareOptionsData]("每个航段的 dep 与 arr 都不能为空"), nil
				}
				if !validDate(leg.Date) {
					return nil, invalidEnvelope[CompareOptionsData]("航段日期必须是 YYYY-MM-DD"), nil
				}
				_ = i
				_ = j
			}
		}
		baselineIdx := 0
		if strings.TrimSpace(in.BaselineLabel) != "" {
			baselineIdx = -1
			for i, opt := range in.Options {
				if opt.Label == in.BaselineLabel {
					baselineIdx = i
					break
				}
			}
			if baselineIdx < 0 {
				return nil, invalidEnvelope[CompareOptionsData]("baselineLabel 找不到对应方案"), nil
			}
		}
		ids, err := resolveChannels(in.Channels)
		if err != nil {
			return nil, invalidEnvelope[CompareOptionsData](err.Error()), nil
		}
		scfg, err := suggestConfig(in.Constraints)
		if err != nil {
			return nil, invalidEnvelope[CompareOptionsData](err.Error()), nil
		}

		ctx, cancel := toolContext(ctx)
		defer cancel()

		rp, ops := buildComparePlan(in.Options)
		res, failure := newAggregator(reg).query(ctx, ids, rp.routes)
		if failure != nil {
			// 失败体只装 coverage（PRD v1.9 §4.0）：options / recommendation /
			// notes 整体缺席，不是空数组、不是 null 占位。
			return nil, failureEnvelope[CompareOptionsData](failure, &CompareOptionsData{
				failedOnly:     true,
				failedCoverage: &failure.Coverage,
			}), nil
		}

		result := compareOptions(res, rp, ops, scfg, baselineIdx)
		// 固定说明由聚合层统一挂在 res.Notes 首位（PRD §7.5）：这里直接沿用，
		// 不要再追加一遍（追加会把同一条文案放进同一个 notes 两次）。
		result.Notes = append([]string{}, res.Notes...)
		return nil, Envelope[CompareOptionsData]{OK: true, Data: &result}, nil
	}
}

// handleSuggestVariants 是 suggest_itinerary_variants。
//
// 口径见 PRD §4.6：候选生成与判定**一律走领域层**（internal/suggest），
// 本文件只负责把候选取价、映射成对外结构。
//
// cities.length > 6 **不是错误**（PRD §4.6 候选生成规则 ②）：只是不生成
// 「调整城市顺序」候选，另两类候选照常生成。
func handleSuggestVariants(cfg config.Config, reg *channel.Registry) func(context.Context, *mcp.CallToolRequest, SuggestInput) (*mcp.CallToolResult, Envelope[SuggestVariantsData], error) {
	return func(ctx context.Context, _ *mcp.CallToolRequest, in SuggestInput) (*mcp.CallToolResult, Envelope[SuggestVariantsData], error) {
		cities := make([]string, 0, len(in.Trip.Cities))
		for _, c := range in.Trip.Cities {
			cities = append(cities, strings.TrimSpace(c))
		}
		if len(cities) < 2 {
			return nil, invalidEnvelope[SuggestVariantsData]("cities 至少要有 2 个城市"), nil
		}
		for _, c := range cities {
			if c == "" {
				return nil, invalidEnvelope[SuggestVariantsData]("cities 里不能有空城市"), nil
			}
		}
		if len(in.Trip.Dates) != len(cities)-1 {
			return nil, invalidEnvelope[SuggestVariantsData]("dates 的数量必须等于 cities 的数量减 1"), nil
		}
		for _, d := range in.Trip.Dates {
			if !validDate(d) {
				return nil, invalidEnvelope[SuggestVariantsData]("dates 里的日期必须是 YYYY-MM-DD"), nil
			}
		}
		scfg, err := suggestConfig(in.Constraints)
		if err != nil {
			return nil, invalidEnvelope[SuggestVariantsData](err.Error()), nil
		}
		if in.MaxCandidates != nil {
			if *in.MaxCandidates < 0 {
				return nil, invalidEnvelope[SuggestVariantsData]("maxCandidates 不能为负"), nil
			}
			if *in.MaxCandidates > maxSuggestCandidates {
				return nil, invalidEnvelope[SuggestVariantsData]("maxCandidates 超限：最多 50"), nil
			}
			scfg.MaxCandidates = *in.MaxCandidates
		}
		ids, err := resolveChannels(in.Channels)
		if err != nil {
			return nil, invalidEnvelope[SuggestVariantsData](err.Error()), nil
		}

		ctx, cancel := toolContext(ctx)
		defer cancel()

		rp := buildSuggestPlan(cities, in.Trip.Dates, scfg.MaxDateShiftDays)
		res, failure := newAggregator(reg).query(ctx, ids, rp.routes)
		if failure != nil {
			// 失败体只装 coverage（PRD v1.9 §4.0）：options / recommendation /
			// notes 整体缺席，不是空数组、不是 null 占位。
			return nil, failureEnvelope[SuggestVariantsData](failure, &SuggestVariantsData{
				failedOnly:     true,
				failedCoverage: &failure.Coverage,
			}), nil
		}

		result := suggestVariants(res, rp, cities, in.Trip.Dates, scfg, in.Trip.AnchorLabel)
		// 同上：固定说明已在聚合层的 res.Notes 里，不重复追加。
		result.Notes = append([]string{}, res.Notes...)
		if rp.truncated {
			result.Notes = append(result.Notes,
				"本次查询的航线数超出上限，部分候选可能因查不到价被淘汰")
		}
		return nil, Envelope[SuggestVariantsData]{OK: true, Data: &result}, nil
	}
}

// handleChannelHealth 是 check_channel_health。
//
// 口径（PRD §4.7）：status 取值 ok / rate_limited / unavailable /
// login_required / credential_required / credential_expired / challenge_required /
// no_data；凭证字段只回显存在与否与指纹（B 类渠道按本地凭证文件的**真实**状态回填）。
//
// supportedChannels 只列**首批已实现直连**的渠道（首批只做国内线：去哪儿低价 /
// 去哪儿列表 / 飞猪国内）；延后与二期渠道一律进 deferredChannels 并带原因
// （fliggy_intl_calendar / fliggy_intl_detail）。
func handleChannelHealth(cfg config.Config, reg *channel.Registry) func(context.Context, *mcp.CallToolRequest, HealthInput) (*mcp.CallToolResult, Envelope[ChannelHealthData], error) {
	return func(ctx context.Context, _ *mcp.CallToolRequest, in HealthInput) (*mcp.CallToolResult, Envelope[ChannelHealthData], error) {
		// firstBatch 是首批已实现直连的渠道（PRD §4.7；owner 2026-12-06 拍板
		//「首批只做国内线」）。延后 / 二期渠道不在其中，一律进 deferred。
		firstBatch := []channelid.ID{
			channelid.QunarLowprice,
			channelid.QunarList,
			channelid.FliggyDomestic,
		}
		deferred := []DeferredChannel{
			{
				Channel: channelid.FliggyIntlCalendar.String(),
				Reason:  "国际线，owner 2026-12-06 拍板首批只做国内线，本期不实现",
			},
			{
				Channel: channelid.FliggyIntlDetail.String(),
				Reason:  "需人机验证（x5），与 cookie 无关，走 sidecar，二期",
			},
		}
		// checked 是本次要出健康条目的渠道：默认 = 首批全部，显式点名 = 点名的那些。
		checked := firstBatch
		// supportedChannels 只列首批渠道：延后渠道即使被显式点名，也**不在**
		// supportedChannels 里（对外不声称受支持），它仍在 deferredChannels 里。
		supported := firstBatch
		if len(in.Channels) > 0 {
			ids, err := resolveChannels(in.Channels)
			if err != nil {
				return nil, invalidEnvelope[ChannelHealthData](err.Error()), nil
			}
			checked = ids
			supported = intersectChannelIDs(firstBatch, ids)
		}
		probe := false
		if in.Probe != nil {
			probe = *in.Probe
		}

		ctx, cancel := toolContext(ctx)
		defer cancel()

		channels := make([]ChannelHealth, 0, len(checked))
		for _, id := range checked {
			entry := ChannelHealth{
				Channel:              id.String(),
				Status:               "unavailable",
				LastCheckedAt:        "",
				LastError:            nil,
				CooldownRemainingSec: 0,
				ConsecutiveFailures:  0,
			}
			capability, known := channel.CapabilityOf(id)
			registered := false
			if known {
				_, registered = reg.Lookup(id)
			}
			switch {
			case known && capability.AuthClass == channel.AuthClassCredential:
				// B 类渠道：如实回填凭证状态（PRD §4.7）—— 读本地凭证文件的真实状态。
				fillCredentialState(cfg, id, registered, &entry)
			case registered:
				entry.Status = "ok"
				if probe {
					probeChannel(ctx, reg, id, &entry)
				}
			default:
				msg := "本进程未登记该渠道（未开启真实触网 FLIGHT_MCP_LIVE）"
				entry.LastError = &msg
			}
			channels = append(channels, entry)
		}
		return nil, Envelope[ChannelHealthData]{OK: true, Data: &ChannelHealthData{
			Channels:          channels,
			SupportedChannels: channelNames(supported),
			DeferredChannels:  deferred,
		}}, nil
	}
}

// fillCredentialState 如实回填 B 类渠道的凭证状态（PRD §4.7）。
//
// 口径：只回显**存在与否 + 指纹 + 过期时间**，不得回显凭证明文或片段（C-3 / C-4）。
//
// status 取值：没有凭证 ⇒ credential_required；凭证已过期 ⇒ credential_expired；
// 凭证有效且渠道已登记 ⇒ ok；凭证有效但渠道未登记 ⇒ unavailable（附原因）。
// 凭证文件在但不可用（权限过宽 / 内容不合法）⇒ 仍是 credential_required，并把原因写进 lastError
// （**只写错误类别，不带凭证文件/目录的本机路径** —— 路径属本机环境信息，不进对外响应）。
func fillCredentialState(cfg config.Config, id channelid.ID, registered bool, entry *ChannelHealth) {
	present := false
	entry.CredentialPresent = &present
	cred, err := credential.Load(cfg.CredentialPathFor(id), id.String())
	if err != nil {
		if !errors.Is(err, credential.ErrNotFound) {
			msg := "凭证文件不可用：" + credentialErrorClass(err)
			entry.LastError = &msg
		}
		entry.Status = "credential_required"
		return
	}
	present = true
	entry.CredentialPresent = &present
	fingerprint := cred.Fingerprint
	entry.CredentialFingerprint = &fingerprint
	expiresAt := cred.ExpiresAt.Format(time.RFC3339)
	entry.CredentialExpiresAt = &expiresAt
	switch {
	case cred.Expired(time.Now().UTC()):
		entry.Status = "credential_expired"
	case registered:
		entry.Status = "ok"
	default:
		entry.Status = "unavailable"
		msg := "本进程未登记该渠道（未开启真实触网 FLIGHT_MCP_LIVE）"
		entry.LastError = &msg
	}
}

// credentialErrorClass 把凭证加载错误压成**不带本机路径**的错误类别文案。
//
// 为什么不带路径：credential 包的原始错误里带凭证文件/目录的绝对路径（chmod 提示要指明
// 改哪个文件），而这些错误会经 check_channel_health 的 lastError **进对外响应** ——
// 本机路径属环境信息，不该出现在给调用方看的响应里（C-3 的同一条底线：响应不得回显
// 凭证面的可定位信息）。这里只保留**错误类别 + 处置动作**，处置动作仍带 chmod（C-11）。
func credentialErrorClass(err error) string {
	switch {
	case errors.Is(err, credential.ErrPermissionTooWide):
		return "权限过宽（要求凭证文件 0600、凭证目录 0700），请对凭证文件执行 chmod 600、对凭证目录执行 chmod 700"
	case errors.Is(err, credential.ErrMalformed):
		return "内容不合法（凭证文件无法解析），请人工检查或删除该文件后重试"
	default:
		return "读取失败，请检查凭证目录与文件权限"
	}
}

// probeChannel 对已登记渠道发一次探测请求，并把结果写进健康条目。
//
// 探测走渠道的地点解析能力（不需要航线与日期），探的是「渠道通不通」；
// 凭证类渠道不探测（探测会带上账号态，等于替用户发请求）。
func probeChannel(ctx context.Context, reg *channel.Registry, id channelid.ID, entry *ChannelHealth) {
	entry.LastCheckedAt = time.Now().UTC().Format(time.RFC3339)
	placer, ok := reg.PlaceQuerierOf(id)
	if !ok {
		msg := "该渠道没有可探测的能力"
		entry.LastError = &msg
		entry.Status = "unavailable"
		return
	}
	places, err := placer.Places(ctx, healthProbeKeyword)
	if err != nil {
		msg := err.Error()
		entry.LastError = &msg
		entry.ConsecutiveFailures++
		entry.Status = probeStatusOf(err)
		return
	}
	if len(places) == 0 {
		entry.Status = "no_data"
		return
	}
	entry.Status = "ok"
}

// probeStatusOf 把探测错误映射成健康 status（PRD §4.7 的取值集合）。
func probeStatusOf(err error) string {
	switch {
	case errors.Is(err, apperr.ErrRateLimited):
		return "rate_limited"
	case errors.Is(err, apperr.ErrRiskControl):
		return "challenge_required"
	case errors.Is(err, apperr.ErrAuthRequired):
		return "credential_expired"
	case errors.Is(err, apperr.ErrNoCredential):
		return "credential_required"
	case errors.Is(err, apperr.ErrNoData):
		return "no_data"
	default:
		return "unavailable"
	}
}

// channelNames 把渠道列表转成字符串列表。
func channelNames(ids []channelid.ID) []string {
	out := make([]string, 0, len(ids))
	for _, id := range ids {
		out = append(out, id.String())
	}
	return out
}

// intersectChannelIDs 取 wanted 里属于 first 的渠道（按 first 的顺序）。
//
// 用于 supportedChannels：显式点名了延后渠道时，不把它算进「受支持」，
// 避免同一工具里出现「既在 supported 又在 deferred」两套标准（PRD §4.7）。
func intersectChannelIDs(first, wanted []channelid.ID) []channelid.ID {
	out := make([]channelid.ID, 0, len(first))
	for _, id := range first {
		for _, w := range wanted {
			if w == id {
				out = append(out, id)
				break
			}
		}
	}
	return out
}

// suggestConfig 把入参约束映射成领域层配置。
//
// 未传的项用领域层默认值（internal/suggest 的 DefaultConfig），传了就显式覆盖；
// 负值是「非法入参」（不是「未设置」）⇒ InvalidArgument。
func suggestConfig(in *ConstraintsInput) (suggest.Config, error) {
	cfg := suggest.DefaultConfig()
	if in == nil {
		return cfg, nil
	}
	if in.MinSavingYuan != nil {
		cents, err := price.YuanToCents(*in.MinSavingYuan)
		if err != nil {
			return cfg, err
		}
		cfg.MinSavingCents = cents
	}
	if in.MaxExtraDurationMin != nil {
		if *in.MaxExtraDurationMin < 0 {
			return cfg, apperr.New(apperr.ErrInvalidInput, apperr.ClassInvalidInput,
				"", "mcpserver.suggestConfig", "maxExtraDurationMin 不能为负")
		}
		cfg.MaxDurationDeltaMin = *in.MaxExtraDurationMin
	}
	if in.MinTransferMin != nil {
		if *in.MinTransferMin < 0 {
			return cfg, apperr.New(apperr.ErrInvalidInput, apperr.ClassInvalidInput,
				"", "mcpserver.suggestConfig", "minTransferMin 不能为负")
		}
		cfg.MinLayoverMin = *in.MinTransferMin
	}
	if in.MaxTransferMin != nil {
		if *in.MaxTransferMin < 0 {
			return cfg, apperr.New(apperr.ErrInvalidInput, apperr.ClassInvalidInput,
				"", "mcpserver.suggestConfig", "maxTransferMin 不能为负")
		}
		cfg.MaxLayoverMin = *in.MaxTransferMin
	}
	if in.MinStayHours != nil {
		if *in.MinStayHours < 0 {
			return cfg, apperr.New(apperr.ErrInvalidInput, apperr.ClassInvalidInput,
				"", "mcpserver.suggestConfig", "minStayHours 不能为负")
		}
		cfg.MinStayHours = *in.MinStayHours
	}
	if in.MaxDateShiftDays != nil {
		if *in.MaxDateShiftDays < 0 {
			return cfg, apperr.New(apperr.ErrInvalidInput, apperr.ClassInvalidInput,
				"", "mcpserver.suggestConfig", "maxDateShiftDays 不能为负")
		}
		if *in.MaxDateShiftDays > suggest.DefaultAbsoluteMaxDateShiftDays {
			// 绝对上限是硬规则（PRD §5.2 的 R-9：常规上限 3、绝对上限 7）。
			cfg.MaxDateShiftDays = suggest.DefaultAbsoluteMaxDateShiftDays
		} else {
			cfg.MaxDateShiftDays = *in.MaxDateShiftDays
		}
	}
	if in.AllowOrderChange != nil {
		cfg.AllowOrderChange = in.AllowOrderChange
	}
	if in.AllowExtraStopCity != nil {
		cfg.AllowExtraStopCity = in.AllowExtraStopCity
	}
	if in.RequireSameCountrySet != nil {
		cfg.RequireSameCountrySet = in.RequireSameCountrySet
	}
	if in.KeepFirstLastCity != nil {
		cfg.KeepFirstLastCity = in.KeepFirstLastCity
	}
	return cfg, nil
}
