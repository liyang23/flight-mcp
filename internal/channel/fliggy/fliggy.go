// Package fliggy 是飞猪渠道适配器（国内线）：免签名、免登录。
//
// 渠道标识是 fliggy_domestic（internal/channelid 的权威常量）。
//
// # 覆盖的两个上游接口（reference/channel-facts.yaml）
//
//	https://sjipiao.alitrip.com/city_search.do    城市名 → 飞猪城市码（JSONP 包裹）
//	https://sjipiao.fliggy.com/searchow/search.htm 城市 + 日期 → 完整航班列表
//
// # 口径要点（都是实测事实，不是设计选择）
//
//   - 飞猪城市码**不是 IATA**（西安 = SIA，IATA 是 XIY；东京 TYO、首尔 SEL）：
//     直接把 IATA 码传上去，上游会回「出发城市三字码或到达城市三字码查不到城市信息」。
//     所以本包的主入口先走 city_search.do 把中文名解析成飞猪城市码，再拼搜索参数。
//   - searchow 的 depCityName / arrCityName **必须传中文名**，传错会城市校验失败。
//   - Referer **必须动态拼**（带 tripType/depCity/arrCity/depDate 的结果页 URL），
//     用固定站点根会被拒（yaml 的 headers_note）。
//   - 价格按 **PRD 两级**回退：price → ticketPrice（两个字段都可能是数字，也可能是字符串）。
//     buildPrice 是**航司舱位基准价（不含附加费）**（PRD §3.3）：**不作对外总价**
//     （PM 裁定 2026-12-06，否则用户看到的总价会低于真实到手价），只作独立字段返回，
//     **不参与排序**（AC-2.3），也**不可用于跨渠道比价**。
//   - 飞猪国内**没有单独的税费字段**：对外总价就是上游给的那个到手价，
//     票面/税的拆分拿不到 ⇒ tax = 0、priceBreakdownKnown = false。
//   - **含税口径已于 2026-12-12 实测确证为「不含税」**（PRD §3.3 脚注 ①）：
//     对外总价是**票面价**（不含机建与燃油）；本包不宣称含税，
//     priceBasis 由 internal/price 的唯一常量表给出（当前 tax_excluded），
//     结论与验证方法见 docs/fliggy-price-basis.md
//     （一手证据：docs/handoff-fliggy-v2-price-basis-report.md）。
//
// # 并发
//
// 渠道内串行（httpx 客户端的并发闸门 MaxConcurrency 恒为 1）、渠道间并发由聚合层保证
// （PRD §7.3：同一渠道的请求必须串行，不同渠道之间可并发）。
//
// # 错误分类
//
// 本包**不自己造 HTTP 层分类**：5xx / 4xx / 429 / 403 / HTML 验证页全部由 internal/httpx
// 判定。本包只补两处上游特有的信号：
//
//   - x5 风控 punish 链路（JSON 体里的 _____tmd_____ / FAIL_SYS_USER_VALIDATE）：
//     → apperr.ErrRiskControl（对外 ChallengeRequired，不重试）；
//   - 上游 errorMsg 文案：城市解析不到 → NotFound；查不到航班 → 无数据（不是错误）；
//     其余 → 上游参数错误。
package fliggy

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"strings"
	"time"

	"flight-mcp/internal/apperr"
	"flight-mcp/internal/channelid"
	"flight-mcp/internal/httpx"
)

const (
	// CitySearchURL 是飞猪城市码解析接口。
	CitySearchURL = "https://sjipiao.alitrip.com/city_search.do"
	// SearchURL 是飞猪国内航班列表接口。
	SearchURL = "https://sjipiao.fliggy.com/searchow/search.htm"
	// ResultPageURL 是 searchow 的动态 Referer 的前缀（yaml 的 headers 段）。
	ResultPageURL = "https://sjipiao.fliggy.com/homeow/trip_flight_search.htm"
	// CacheTTL 是城市码缓存的存活时间。
	//
	// 对齐 PRD §3.5 的渠道 TTL（fliggy_domestic 5 分钟）。
	CacheTTL = 5 * time.Minute
)

// 操作名（apperr.Error.Op）。
const (
	opCitySearch  = "fliggy_domestic.city_search"
	opResolveCity = "fliggy_domestic.resolve_city"
	opSearchOW    = "fliggy_domestic.searchow"
)

// Adapter 是飞猪渠道适配器。
//
// 零值不可用，请用 New 构造。
type Adapter struct {
	client *httpx.Client
	cache  *CityCache
}

// New 构造飞猪适配器（**不带**城市码缓存）。
//
// 硬约束（PRD §7.2 / §7.3）：
//   - Retries 固定为 2：只对 5xx / 网络错误 / 超时退避重试恰好 2 次；
//     4xx、限流、人机验证一律不重试（判定在 internal/httpx 与 internal/apperr）。
//   - MinInterval 固定为 300ms（yaml 的 client_min_interval_seconds）。
//   - MaxConcurrency 固定为 1：渠道内串行。
//
// 传入 cfg 里 Retries / MinInterval 为 0（未设置）时按上述默认值补齐。
func New(cfg httpx.Config, opts httpx.Options) *Adapter {
	return NewWithCache(cfg, opts, nil)
}

// NewWithCache 构造带城市码缓存的飞猪适配器。
//
// cache 为 nil 时不缓存（每次都打上游）。聚合层用 NewCityCache 建一个共享缓存传进来。
func NewWithCache(cfg httpx.Config, opts httpx.Options, cache *CityCache) *Adapter {
	if cfg.Retries <= 0 {
		cfg.Retries = httpx.DefaultRetries
	}
	if cfg.MinInterval <= 0 {
		cfg.MinInterval = httpx.DefaultMinInterval
	}
	// 渠道内并发恒为 1（PRD §7.3）。
	cfg.MaxConcurrency = 1
	return &Adapter{client: httpx.NewWithOptions(cfg, opts), cache: cache}
}

// ID 返回渠道标识（fliggy_domestic）。
func (a *Adapter) ID() channelid.ID { return channelid.FliggyDomestic }

// citySearchHeaders 是 city_search.do 的固定请求头（yaml 的 headers 段）。
//
// User-Agent 由 httpx 统一带上（默认值与 yaml 一致：Chrome/131）。
func citySearchHeaders() map[string]string {
	return map[string]string{
		"Accept":  "application/json, text/javascript, */*; q=0.01",
		"Referer": "https://sjipiao.fliggy.com/",
	}
}

// searchHeaders 是 searchow 的固定请求头。
//
// Referer 由调用方动态拼（带 tripType/depCity/arrCity/depDate 的结果页 URL），
// 这里只放不随请求变化的部分。
func searchHeaders(referer string) map[string]string {
	return map[string]string{
		"Accept":  "application/json, text/javascript, */*; q=0.01",
		"Referer": referer,
	}
}

// resultPageReferer 拼 searchow 需要的动态 Referer。
//
// yaml 的 headers_note：Referer 必须是带 tripType/depCity/arrCity/depDate 的结果页 URL，
// 不能用固定的站点根。
func resultPageReferer(tripType, depCity, arrCity, date string) string {
	return ResultPageURL +
		"?tripType=" + url.QueryEscape(tripType) +
		"&depCity=" + url.QueryEscape(depCity) +
		"&arrCity=" + url.QueryEscape(arrCity) +
		"&depDate=" + url.QueryEscape(date)
}

// x5Signals 是 x5 风控 punish 链路的特征串。
//
// x5 的 punish 响应是 **JSON**（不是 HTML），httpx 的风控识别只看 HTML 正文，
// 所以这一处由本包自己认（yaml 的 risk_control_signals 之外的实测链路）。
var x5Signals = []string{
	"_____tmd_____",
	"x5secdata",
	"FAIL_SYS_USER_VALIDATE",
	"RGV587_ERROR",
}

// detectX5 判断响应体是不是 x5 风控 punish 链路。
func detectX5(body []byte) bool {
	if len(body) == 0 {
		return false
	}
	text := string(body)
	for _, signal := range x5Signals {
		if strings.Contains(text, signal) {
			return true
		}
	}
	return false
}

// withChannel 把渠道标识补到错误上（只补渠道，不改分类）。
//
// 分类仍然只有 internal/apperr 一处实现；httpx 不知道渠道，所以那一层的 Channel 是空的。
func withChannel(err error, id channelid.ID) error {
	var e *apperr.Error
	if errors.As(err, &e) && e.Channel == "" {
		e.Channel = string(id)
	}
	return err
}

// doGet 发一次 GET 并把响应体原样交给调用方。
//
// 统一在这里做两件事：补渠道标识、识别 x5 风控（HTml 之外的链路）。
func (a *Adapter) doGet(ctx context.Context, req httpx.Request) ([]byte, error) {
	resp, err := a.client.Do(ctx, req)
	if err != nil {
		return nil, withChannel(err, channelid.FliggyDomestic)
	}
	if detectX5(resp.Body) {
		return nil, withChannel(apperr.New(apperr.ErrRiskControl, apperr.ClassRiskControl,
			string(channelid.FliggyDomestic), reqOpOf(req),
			"上游返回 x5 风控拦截页（punish 链路），本次未取到数据").
			WithAction(apperr.ActionManualVerify), channelid.FliggyDomestic)
	}
	return resp.Body, nil
}

// reqOpOf 从请求里取操作名（httpx.Request 不带 op，这里按 URL 归类）。
func reqOpOf(req httpx.Request) string {
	if req.URL == SearchURL {
		return opSearchOW
	}
	return opCitySearch
}

// httpMethodGet 是 GET 的字面量（httpx.Request.Method 为空时按 GET 处理，这里显式写）。
const httpMethodGet = http.MethodGet
