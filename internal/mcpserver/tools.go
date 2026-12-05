package mcpserver

import (
	"context"
	"strings"
	"time"

	"flight-mcp/internal/channelid"
	"flight-mcp/internal/config"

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

// —— 入参 ——
//
// Step 0 的工具壳只声明**必填**入参：完整入参 schema 随各自 Step 落地，
// 这样任何默认值（例如鉴权渠道是否参与比价）都不会被写进 Step 0 的 schema 快照。

// MultiSourceInput 是 search_flights_multi_source 的入参。
type MultiSourceInput struct {
	Dep  string `json:"dep" jsonschema:"出发城市名或三字码"`
	Arr  string `json:"arr" jsonschema:"到达城市名或三字码"`
	Date string `json:"date" jsonschema:"出发日期，格式 YYYY-MM-DD"`
}

// FlightDetailsInput 是 search_flight_details 的入参。
type FlightDetailsInput struct {
	Dep  string `json:"dep" jsonschema:"出发城市名或三字码"`
	Arr  string `json:"arr" jsonschema:"到达城市名或三字码"`
	Date string `json:"date" jsonschema:"出发日期，格式 YYYY-MM-DD"`
}

// AirportsInput 是 search_airports 的入参。
type AirportsInput struct {
	Keyword string `json:"keyword" jsonschema:"城市名或三字码"`
}

// CheapestDatesInput 是 search_cheapest_dates 的入参。
type CheapestDatesInput struct {
	Dep       string `json:"dep" jsonschema:"出发城市名或三字码"`
	Arr       string `json:"arr" jsonschema:"到达城市名或三字码"`
	StartDate string `json:"startDate" jsonschema:"窗口起始日，格式 YYYY-MM-DD"`
}

// CompareInput 是 compare_itinerary_options 的入参。
type CompareInput struct {
	Options []ItineraryOption `json:"options" jsonschema:"待比价的行程方案"`
}

// SuggestInput 是 suggest_itinerary_variants 的入参。
type SuggestInput struct {
	Trip TripInput `json:"trip" jsonschema:"行程骨架：城市序列与日期序列"`
}

// HealthInput 是 check_channel_health 的入参（首批无必填项）。
type HealthInput struct{}

// ReauthInput 是 reauth_channel 的入参。
type ReauthInput struct {
	Channel string `json:"channel" jsonschema:"要刷新凭证的渠道，首批只支持 qunar_list"`
}

// registerTools 注册全部工具壳。
func registerTools(server *mcp.Server, cfg config.Config) {
	mcp.AddTool(server, &mcp.Tool{
		Name:        ToolSearchFlightsMultiSource,
		Description: "按航线查多渠道价格，按价格升序。返回的 quotes 里，只有 comparable=true 的报价才能被称为「最便宜」；cheapest 只在这些报价里选，cheapestAny 是列表里价格最低的一条（任何 kind）。",
	}, handleMultiSource(cfg))

	mcp.AddTool(server, &mcp.Tool{
		Name:        ToolSearchFlightDetails,
		Description: "查单个渠道的完整航班明细（有航班号、时刻、舱位）。",
	}, handleFlightDetails(cfg))

	mcp.AddTool(server, &mcp.Tool{
		Name:        ToolSearchAirports,
		Description: "查城市/机场码，同时给出 IATA 码与各平台自有码（飞猪城市码与 IATA 不一致）。",
	}, handleAirports(cfg))

	mcp.AddTool(server, &mcp.Tool{
		Name:        ToolSearchCheapestDates,
		Description: "在日期窗口里找更便宜的日期。没查到的日子也会显式出现在 results 里（totalPrice=null, status=not_covered）。",
	}, handleCheapestDates(cfg))

	mcp.AddTool(server, &mcp.Tool{
		Name:        ToolCompareItineraryOptions,
		Description: "多段/中转方案比价：把原方案与调整方案放在一起算总价、总时长、中转与代价。",
	}, handleCompareOptions(cfg))

	mcp.AddTool(server, &mcp.Tool{
		Name:        ToolSuggestItineraryVariants,
		Description: "生成候选行程变体（加中转站/调整城市顺序/平移日期）并比价。国际线与无真实时刻的候选只给建议，不会自动采纳。",
	}, handleSuggestVariants(cfg))

	mcp.AddTool(server, &mcp.Tool{
		Name:        ToolCheckChannelHealth,
		Description: "渠道健康自检：各渠道最近状态、冷却剩余时间与凭证状态（只回显指纹，不回显凭证明文）。",
	}, handleChannelHealth(cfg))

	mcp.AddTool(server, &mcp.Tool{
		Name:        ToolReauthChannel,
		Description: "引导用户在浏览器里登录，刷新指定渠道的凭证并落盘到仓库外的 0600 文件。只返回指纹与过期时间，不回显 cookie。",
	}, handleReauthChannel(cfg))
}

// emptyCoverage 是没有渠道参与时的空覆盖集合。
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

// handleMultiSource 是 search_flights_multi_source 的壳。
//
// Step 0 还没有任何渠道适配器，因此返回结构化空结果（quotes 为空、dataEmpty=true），
// 而不是崩溃或返回协议错误。
func handleMultiSource(cfg config.Config) func(context.Context, *mcp.CallToolRequest, MultiSourceInput) (*mcp.CallToolResult, Envelope[MultiSourceData], error) {
	return func(_ context.Context, _ *mcp.CallToolRequest, in MultiSourceInput) (*mcp.CallToolResult, Envelope[MultiSourceData], error) {
		if strings.TrimSpace(in.Dep) == "" || strings.TrimSpace(in.Arr) == "" {
			out := Envelope[MultiSourceData]{OK: false, Error: "dep 与 arr 都不能为空", ErrorType: "InvalidArgument"}
			return nil, out, nil
		}
		if !validDate(in.Date) {
			out := Envelope[MultiSourceData]{OK: false, Error: "date 必须是 YYYY-MM-DD", ErrorType: "InvalidArgument"}
			return nil, out, nil
		}
		data := MultiSourceData{
			Query: QueryEcho{
				Dep:        in.Dep,
				Arr:        in.Arr,
				Date:       in.Date,
				TripType:   "oneway",
				Passengers: Passenger{Adult: 1},
			},
			Quotes:      []Quote{},
			Cheapest:    nil,
			CheapestAny: nil,
			PriceRange:  PriceRange{},
			Coverage:    emptyCoverage(),
			Notes:       []string{"渠道适配器尚未接入（Step 2 起逐渠道落地），本次没有报价"},
			DataEmpty:   true,
		}
		out := Envelope[MultiSourceData]{OK: true, Data: &data}
		return nil, out, nil
	}
}

// handleFlightDetails 是 search_flight_details 的壳。
func handleFlightDetails(cfg config.Config) func(context.Context, *mcp.CallToolRequest, FlightDetailsInput) (*mcp.CallToolResult, Envelope[FlightDetailsData], error) {
	return func(_ context.Context, _ *mcp.CallToolRequest, in FlightDetailsInput) (*mcp.CallToolResult, Envelope[FlightDetailsData], error) {
		if strings.TrimSpace(in.Dep) == "" || strings.TrimSpace(in.Arr) == "" {
			out := Envelope[FlightDetailsData]{OK: false, Error: "dep 与 arr 都不能为空", ErrorType: "InvalidArgument"}
			return nil, out, nil
		}
		if !validDate(in.Date) {
			out := Envelope[FlightDetailsData]{OK: false, Error: "date 必须是 YYYY-MM-DD", ErrorType: "InvalidArgument"}
			return nil, out, nil
		}
		data := FlightDetailsData{
			Quotes:   []Quote{},
			Count:    0,
			Coverage: emptyCoverage(),
		}
		out := Envelope[FlightDetailsData]{OK: true, Data: &data}
		return nil, out, nil
	}
}

// handleAirports 是 search_airports 的壳。
func handleAirports(cfg config.Config) func(context.Context, *mcp.CallToolRequest, AirportsInput) (*mcp.CallToolResult, Envelope[AirportsData], error) {
	return func(_ context.Context, _ *mcp.CallToolRequest, in AirportsInput) (*mcp.CallToolResult, Envelope[AirportsData], error) {
		if strings.TrimSpace(in.Keyword) == "" {
			out := Envelope[AirportsData]{OK: false, Error: "keyword 不能为空", ErrorType: "InvalidArgument"}
			return nil, out, nil
		}
		data := AirportsData{
			Keyword:  in.Keyword,
			Primary:  nil,
			Airports: []AirportEntry{},
			Aliases:  AliasesData{IATA: []string{}, Qunar: []string{}, Fliggy: []string{}},
		}
		out := Envelope[AirportsData]{OK: true, Data: &data}
		return nil, out, nil
	}
}

// handleCheapestDates 是 search_cheapest_dates 的壳。
func handleCheapestDates(cfg config.Config) func(context.Context, *mcp.CallToolRequest, CheapestDatesInput) (*mcp.CallToolResult, Envelope[CheapestDatesData], error) {
	return func(_ context.Context, _ *mcp.CallToolRequest, in CheapestDatesInput) (*mcp.CallToolResult, Envelope[CheapestDatesData], error) {
		if strings.TrimSpace(in.Dep) == "" || strings.TrimSpace(in.Arr) == "" {
			out := Envelope[CheapestDatesData]{OK: false, Error: "dep 与 arr 都不能为空", ErrorType: "InvalidArgument"}
			return nil, out, nil
		}
		if !validDate(in.StartDate) {
			out := Envelope[CheapestDatesData]{OK: false, Error: "startDate 必须是 YYYY-MM-DD", ErrorType: "InvalidArgument"}
			return nil, out, nil
		}
		data := CheapestDatesData{
			StartDate: in.StartDate,
			Days:      0,
			Results:   []CheapestDateResult{},
			Coverage:  emptyCoverage(),
		}
		out := Envelope[CheapestDatesData]{OK: true, Data: &data}
		return nil, out, nil
	}
}

// handleCompareOptions 是 compare_itinerary_options 的壳。
func handleCompareOptions(cfg config.Config) func(context.Context, *mcp.CallToolRequest, CompareInput) (*mcp.CallToolResult, Envelope[CompareOptionsData], error) {
	return func(_ context.Context, _ *mcp.CallToolRequest, in CompareInput) (*mcp.CallToolResult, Envelope[CompareOptionsData], error) {
		if len(in.Options) == 0 {
			out := Envelope[CompareOptionsData]{OK: false, Error: "options 不能为空", ErrorType: "InvalidArgument"}
			return nil, out, nil
		}
		for _, opt := range in.Options {
			if len(opt.Legs) == 0 {
				out := Envelope[CompareOptionsData]{OK: false, Error: "每个方案的 legs 都不能为空", ErrorType: "InvalidArgument"}
				return nil, out, nil
			}
		}
		data := CompareOptionsData{
			BaselineLabel: "",
			Options:       []ComparedOption{},
		}
		out := Envelope[CompareOptionsData]{OK: true, Data: &data}
		return nil, out, nil
	}
}

// handleSuggestVariants 是 suggest_itinerary_variants 的壳。
func handleSuggestVariants(cfg config.Config) func(context.Context, *mcp.CallToolRequest, SuggestInput) (*mcp.CallToolResult, Envelope[SuggestVariantsData], error) {
	return func(_ context.Context, _ *mcp.CallToolRequest, in SuggestInput) (*mcp.CallToolResult, Envelope[SuggestVariantsData], error) {
		if len(in.Trip.Cities) < 2 {
			out := Envelope[SuggestVariantsData]{OK: false, Error: "cities 至少要有 2 个城市", ErrorType: "InvalidArgument"}
			return nil, out, nil
		}
		if len(in.Trip.Dates) != len(in.Trip.Cities) {
			out := Envelope[SuggestVariantsData]{OK: false, Error: "dates 的数量必须与 cities 一致", ErrorType: "InvalidArgument"}
			return nil, out, nil
		}
		data := SuggestVariantsData{Options: []SuggestedVariant{}}
		out := Envelope[SuggestVariantsData]{OK: true, Data: &data}
		return nil, out, nil
	}
}

// handleChannelHealth 是 check_channel_health 的壳。
func handleChannelHealth(cfg config.Config) func(context.Context, *mcp.CallToolRequest, HealthInput) (*mcp.CallToolResult, Envelope[ChannelHealthData], error) {
	return func(_ context.Context, _ *mcp.CallToolRequest, _ HealthInput) (*mcp.CallToolResult, Envelope[ChannelHealthData], error) {
		notReady := "渠道适配器尚未接入"
		channels := make([]ChannelHealth, 0, len(channelid.All()))
		for _, id := range channelid.All() {
			channels = append(channels, ChannelHealth{
				Channel:              id.String(),
				Status:               "unavailable",
				LastCheckedAt:        "",
				LastError:            &notReady,
				CooldownRemainingSec: 0,
				ConsecutiveFailures:  0,
			})
		}
		data := ChannelHealthData{
			Channels: channels,
			SupportedChannels: []string{
				channelid.FliggyDomestic.String(),
				channelid.QunarLowprice.String(),
				channelid.FliggyIntlCalendar.String(),
				channelid.QunarList.String(),
			},
			DeferredChannels: []DeferredChannel{
				{Channel: channelid.FliggyIntlDetail.String(), Reason: "需人机验证（x5），与 cookie 无关，走 sidecar，二期"},
			},
		}
		out := Envelope[ChannelHealthData]{OK: true, Data: &data}
		return nil, out, nil
	}
}

// handleReauthChannel 是 reauth_channel 的壳。
//
// Step 0 还没有 CDP 登录流程（Step 7 落地），这里只做入参校验并明确回报未实现。
func handleReauthChannel(cfg config.Config) func(context.Context, *mcp.CallToolRequest, ReauthInput) (*mcp.CallToolResult, Envelope[ReauthData], error) {
	return func(_ context.Context, _ *mcp.CallToolRequest, in ReauthInput) (*mcp.CallToolResult, Envelope[ReauthData], error) {
		if !reauthSupported[channelid.ID(in.Channel)] {
			out := Envelope[ReauthData]{
				OK:        false,
				Error:     "channel 不在首批支持列表（目前只支持 qunar_list）",
				ErrorType: "InvalidArgument",
			}
			return nil, out, nil
		}
		out := Envelope[ReauthData]{
			OK:        false,
			Error:     "reauth_channel 尚未实现：CDP 登录取凭证流程在 Step 7 落地",
			ErrorType: "Internal",
		}
		return nil, out, nil
	}
}
