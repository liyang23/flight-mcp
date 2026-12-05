// Package qunar 是去哪儿渠道适配器：免签名、免登录的机场码解析与航线级最低价查询。
//
// 渠道标识是 qunar_lowprice（internal/channelid 的权威常量）。
//
// # 覆盖的两个上游接口（reference/channel-facts.yaml）
//
//	/touch/api/suggest                   城市名 → 机场码（type=1 城市聚合码 / type=7 单个机场）
//	/lowFlightInterface/api/getAsyncPrice 航线 + 日期 → 当日航线级最低价
//
// # 口径要点（都是实测事实，不是设计选择）
//
//   - 低价库只认**机场三字码**组成的 flightCode（<出发IATA>_<到达IATA>_<日期>）。
//     传城市聚合码（BJS）或城市义的 SHA 会全部 MISS（yaml 的 flight_code_rules）。
//     所以本包的主入口先解析机场码，再拼 flightCode——不把城市码直接送进低价库。
//   - 单次请求最多 25 条 flightCode（BatchLimit）。超限部分被服务端**静默丢弃**
//     （不报错、不返回，表现为该条无价），所以本包自己按 25 切分，绝不一次发超量。
//   - price 字段是**字符串**（"310"），转不成整数一律按「无价」处理：不 panic、
//     不当成 0、不当成失败（yaml 的 errors 段 + price_garbage 夹具）。
//   - 响应缺 data / asyncResultMap 是**上游结构变更**，显式报 apperr.ErrUpstreamChanged，
//     绝不静默变成空结果（PRD §3.2 / httpx 的硬约束）。
//   - 低价库**不覆盖新机场**（PKX 大兴 / PVG 浦东 / TFU 天府），价格会系统性偏高；
//     该事实由 internal/price 的固定 note 文案承载，本包不另造文案。
//
// # 并发
//
// 渠道内串行（httpx 客户端的并发闸门 MaxConcurrency 恒为 1）、渠道间并发由聚合层保证
// （PRD §7.3：同一渠道的请求必须串行，不同渠道之间可并发）。
//
// # 错误分类
//
// 本包**不自己造分类**：HTTP 状态码、业务码（code=7/8/-1、bstatus.code=10004/1999/-50）、
// 风控页与登录页 HTML 全部由 internal/httpx 判定，本包只把渠道标识补到错误上。
package qunar

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"strings"
	"time"

	"flight-mcp/internal/apperr"
	"flight-mcp/internal/channelid"
	"flight-mcp/internal/geo"
	"flight-mcp/internal/httpx"
)

const (
	// SuggestURL 是去哪儿城市/机场码解析接口。
	SuggestURL = "https://m.flight.qunar.com/touch/api/suggest"
	// PriceURL 是去哪儿低价库（航线级聚合价）接口。
	PriceURL = "https://m.flight.qunar.com/lowFlightInterface/api/getAsyncPrice"
	// BatchLimit 是单次请求的 flightCode 条数上限。
	//
	// 取 25：参考实现的 BATCH_LIMIT=25，yaml 记录的实测上限是 30，按 25 保守切分。
	// 超限部分被服务端静默丢弃，所以切分是**必须**的，不是优化。
	BatchLimit = 25
	// MaxFlightCodes 是单次查询允许展开的 flightCode 总数上限。
	//
	// all_airports 会把请求数按「出发机场数 × 到达机场数 × 日期数」放大，
	// 必须设上限（yaml 的 implementation_notes）。100 条 = 4 批 × 25 条，
	// 按 0.3 秒最小间隔约 1.2 秒出站，给工具级 15 秒墙钟留足余量。
	//
	// 取值是实现侧的保守上限，PRD / yaml 未给该数字；超限会显式报告
	// （QueryResult.Truncated / DroppedCombinations），不静默截断。
	MaxFlightCodes = 100
	// CacheTTL 是机场码枚举缓存的存活时间。
	//
	// 对齐 PRD §3.5 的渠道 TTL（qunar_lowprice 15 分钟）。
	CacheTTL = 15 * time.Minute
)

// 操作名（apperr.Error.Op）。
const (
	opSuggest       = "qunar_lowprice.suggest"
	opGetAsyncPrice = "qunar_lowprice.get_async_price"
)

// Adapter 是去哪儿渠道适配器。
//
// 零值不可用，请用 New 构造。
type Adapter struct {
	client *httpx.Client
	cache  *Cache
}

// New 构造去哪儿适配器（**不带**机场码枚举缓存）。
//
// 硬约束（PRD §7.2 / §7.3）：
//   - Retries 固定为 2：只对 5xx / 网络错误 / 超时退避重试恰好 2 次；
//     4xx、限流、人机验证一律不重试（该判定在 internal/httpx 与 internal/apperr 里）。
//   - MinInterval 固定为 300ms（yaml 的 client_min_interval_seconds）。
//   - MaxConcurrency 固定为 1：渠道内串行。
//
// 传入 cfg 里 Retries / MinInterval 为 0（未设置）时按上述默认值补齐。
func New(cfg httpx.Config, opts httpx.Options) *Adapter {
	return NewWithCache(cfg, opts, nil)
}

// NewWithCache 构造带机场码枚举缓存的去哪儿适配器。
//
// cache 为 nil 时不缓存（每次解析都打上游）。聚合层用 NewCache 建一个共享缓存传进来，
// all_airports 场景才不会把请求数放大成平方级（yaml 的 implementation_notes）。
func NewWithCache(cfg httpx.Config, opts httpx.Options, cache *Cache) *Adapter {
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

// ID 返回渠道标识（qunar_lowprice）。
func (a *Adapter) ID() channelid.ID { return channelid.QunarLowprice }

// Suggest 解析城市名或机场三字码，返回该城市下的机场码列表。
//
// 上游是 /touch/api/suggest，可能返回纯 JSON 也可能返回 JSONP，两种都兼容；
// 解析交给 internal/geo 的唯一实现（ParseQunarSuggest）。
//
// 查不到（places 为空数组）返回空切片且无错误——那是「查不到」不是「失败」。
// 入参为空返回 apperr.ErrInvalidInput。
func (a *Adapter) Suggest(ctx context.Context, keyword string) ([]geo.Airport, error) {
	key := strings.TrimSpace(keyword)
	if key == "" {
		return nil, apperr.New(apperr.ErrInvalidInput, apperr.ClassInvalidInput,
			string(channelid.QunarLowprice), opSuggest, "城市名或机场码为空")
	}
	if cached, ok := a.cache.Get(key); ok {
		return cached, nil
	}
	req := httpx.Request{
		Method:  http.MethodGet,
		URL:     SuggestURL,
		Query:   url.Values{"queryWord": []string{key}},
		Headers: suggestHeaders(),
	}
	resp, err := a.client.Do(ctx, req)
	if err != nil {
		return nil, withChannel(err, channelid.QunarLowprice)
	}
	airports, err := geo.ParseQunarSuggest(resp.Body)
	if err != nil {
		return nil, withChannel(err, channelid.QunarLowprice)
	}
	a.cache.Put(key, airports)
	return airports, nil
}

// suggestHeaders 是 suggest 接口的固定请求头（yaml 的 headers 段）。
//
// User-Agent 由 httpx 统一带上（默认值与 yaml 一致：Chrome/131）。
func suggestHeaders() map[string]string {
	return map[string]string{
		"Accept":          "application/json, text/javascript, */*; q=0.01",
		"Accept-Language": "zh-CN,zh;q=0.9",
		"Referer":         "https://m.flight.qunar.com/",
	}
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
