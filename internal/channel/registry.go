// Package channel 是渠道注册表：权威渠道常量、能力描述与适配器登记处。
//
// 标识本身由 internal/channelid 定义（叶子包），本包在其上提供三件事：
//
//  1. 五个权威渠道常量（ChannelQunarLowprice 等），取值与 internal/channelid 对齐；
//  2. 渠道能力描述（鉴权类别、是否实验渠道、报价粒度与含税口径）；
//  3. 适配器的注册与查询骨架（Step 1 尚无任何真实实现）。
//
// 本包不重复定义价格口径：kind / priceBasis / note / 渠道标签一律取自
// internal/price 的唯一常量表（PRD §3.2：口径只写一处，不得各算一遍）。
//
// # fliggy_intl_detail：常量在，但没有直连实现
//
// 该渠道（二期、C 类人机验证渠道）**保留**渠道常量：yaml 的 go_id 逐条对齐契约测试、
// PRD §3.2 的固定值表、以及夹具目录 ID 都依赖它。本包**不**提供它的适配器类型、
// 适配器实现或直连 HTTP 通路——它的直连实现受 x5 人机验证阻断，属二期 sidecar 范围。
// 表达方式是「常量在、注册表里没有直连适配器」，不是「该渠道不存在」。
//
// # coverage 的 skipped / failed 分界（Step 2+ 引用，PRD §4.1）
//
//   - no_credential：压根没有凭证（凭证文件不存在、尚未 CDP 登录过）
//     → coverage.channelsSkipped[]，reason=no_credential，
//     诊断 errorType=CredentialRequired；
//     **不进** channelsFailed，**不触发** AllChannelsUnavailable。
//   - 本地有凭证但会话失效（上游 code=8 或返回登录页 HTML）
//     → coverage.channelsFailed[]，errorType=CredentialExpired
//     （PRD §4.0 的枚举里没有 auth_required 这个值）；
//     **不重试**，其余渠道的结果照常返回。
//     两种失效形态（失效 / 过期 / 未登录）映射到同一个 errorType，不细分。
//   - ok 不写死：
//     部分渠道 failed → ok=true，并在 channelsFailed[] 里逐条列出；
//     全部渠道失败 → ok=false + AllChannelsUnavailable；
//     全部无价或全部 skipped → ok=true + dataEmpty=true 且 channelsFailed=[]（无数据不是错误）。
//
// errorType 的映射沿用 internal/apperr（ErrNoCredential → CredentialRequired，
// ErrAuthRequired → CredentialExpired），本包不另起一套映射。
package channel

import (
	"context"
	"sync"

	"flight-mcp/internal/apperr"
	"flight-mcp/internal/channelid"
	"flight-mcp/internal/geo"
	"flight-mcp/internal/price"
)

// 五个权威渠道常量（与 internal/channelid 的常量逐条对齐）。
//
// 注意：常量只声明渠道身份，不代表有直连实现；有没有直连适配器看注册表。
const (
	// ChannelQunarLowprice 去哪儿免签名低价库（航线级聚合价）。
	ChannelQunarLowprice channelid.ID = channelid.QunarLowprice
	// ChannelQunarList 去哪儿登录态列表接口（B 类鉴权渠道）。
	ChannelQunarList channelid.ID = channelid.QunarList
	// ChannelFliggyDomestic 飞猪国内列表（免签名、免登录）。
	ChannelFliggyDomestic channelid.ID = channelid.FliggyDomestic
	// ChannelFliggyIntlCalendar 飞猪国际低价日历（延后，不在首批；免签名，强限流）。
	ChannelFliggyIntlCalendar channelid.ID = channelid.FliggyIntlCalendar
	// ChannelFliggyIntlDetail 飞猪国际明细 poller（二期 experimental；无常量以外的直连实现）。
	ChannelFliggyIntlDetail channelid.ID = channelid.FliggyIntlDetail
)

// AuthClass 是渠道的鉴权类别（PRD §3.1 的准入判据）。
type AuthClass string

const (
	// AuthClassNone 免凭证渠道：免签名、免登录，默认全开。
	AuthClassNone AuthClass = "none"
	// AuthClassCredential 需要用户凭证（B 类）：凭证就绪即启用，
	// 未就绪则安静缺席（属正常状态，不是故障）→ coverage.channelsSkipped[]，reason=no_credential。
	AuthClassCredential AuthClass = "credential"
	// AuthClassBrowserChallenge 浏览器人机验证渠道（C 类）：给 cookie 也没用，
	// 走二期 sidecar（fliggy_intl_detail）。
	AuthClassBrowserChallenge AuthClass = "browser_challenge"
)

// Capability 描述一个渠道的能力与准入属性。
type Capability struct {
	// ID 是渠道标识。
	ID channelid.ID
	// Label 是渠道中文标签（取自 price 包的唯一常量表）。
	Label string
	// AuthClass 是鉴权类别。
	AuthClass AuthClass
	// Experimental 标记二期 / 实验渠道：不进自动化验收，也不参与 cheapest 结论。
	Experimental bool
	// Kind 是报价粒度（取自 price 包的唯一常量表）。
	Kind price.Kind
	// PriceBasis 是含税口径（取自 price 包的唯一常量表）。
	PriceBasis price.PriceBasis
}

// authClasses 是各渠道的鉴权类别（渠道域数据，不属于价格口径）。
var authClasses = map[channelid.ID]AuthClass{
	ChannelQunarLowprice:      AuthClassNone,
	ChannelQunarList:          AuthClassCredential,
	ChannelFliggyDomestic:     AuthClassNone,
	ChannelFliggyIntlCalendar: AuthClassNone,
	ChannelFliggyIntlDetail:   AuthClassBrowserChallenge,
}

// experimentalChannels 标记二期 / 实验渠道。
var experimentalChannels = map[channelid.ID]bool{
	ChannelFliggyIntlDetail: true,
}

// capabilities 是渠道能力表；标签、粒度与含税口径一律取自 price 包的唯一常量表。
var capabilities = buildCapabilities()

// buildCapabilities 从 price 包的唯一常量表派生渠道能力表。
func buildCapabilities() map[channelid.ID]Capability {
	bases := price.AllBases()
	out := make(map[channelid.ID]Capability, len(bases))
	for _, b := range bases {
		out[b.Channel] = Capability{
			ID:           b.Channel,
			Label:        b.Label,
			Kind:         b.Kind,
			PriceBasis:   b.PriceBasis,
			AuthClass:    authClasses[b.Channel],
			Experimental: experimentalChannels[b.Channel],
		}
	}
	return out
}

// All 返回全部比价渠道标识，顺序稳定（与 internal/channelid.All() 一致）。
func All() []channelid.ID {
	return channelid.All()
}

// Capabilities 返回全部渠道的能力描述，顺序稳定。
func Capabilities() []Capability {
	out := make([]Capability, 0, len(capabilities))
	for _, id := range All() {
		if c, ok := capabilities[id]; ok {
			out = append(out, c)
		}
	}
	return out
}

// CapabilityOf 按渠道标识取能力描述。
func CapabilityOf(id channelid.ID) (Capability, bool) {
	c, ok := capabilities[id]
	return c, ok
}

// LabelOf 按渠道标识取渠道中文标签。
func LabelOf(id channelid.ID) (string, bool) {
	c, ok := capabilities[id]
	if !ok {
		return "", false
	}
	return c.Label, true
}

// Adapter 是渠道适配器的最小契约。
//
// Step 1 尚无任何实现：本包只给出注册与查询的骨架，不写任何假的渠道实现。
// 报价查询方法等各渠道的 HTTP 与解析实现到位后再补（Step 2+）。
type Adapter interface {
	// ID 返回该适配器负责的渠道标识。
	ID() channelid.ID
}

// Querier 是渠道的**报价查询**能力（聚合层通过注册表拿它，不认识任何具体渠道）。
//
// 它**单独于 Adapter 定义**：Adapter 只承诺渠道身份（最小契约，已入库的注册表
// 用例只实现了 ID()），Querier 由具备直连实现的渠道适配器**结构化**满足——
// 聚合层因此只认「能不能查价」这件事，不需要知道那个渠道是飞猪还是去哪儿、
// 也不需要 import 任何具体渠道子包。
//
// 实现方是 internal/channel/fliggy 与 internal/channel/qunar；装配（谁被登记）
// 由装配层负责，见 internal/channelset。
type Querier interface {
	// Query 查一次报价。入参出参契约见 internal/price 的 QueryRequest / QueryResult。
	//
	// 返回值语义：
	//   - Quotes 非空：该渠道查到了有价的报价；
	//   - Quotes 为空且 err 为 nil：渠道正常但这次没价（不是错误）；
	//   - err 非 nil：渠道级失败，分类一律走 internal/apperr。
	Query(ctx context.Context, req price.QueryRequest) (price.QueryResult, error)
}

// PlaceQuerier 是渠道的**地点（城市 / 机场码）解析**能力。
//
// 它服务 search_airports（PRD §4.3）：那里要给 IATA 码与各平台自有码，
// 不是比价渠道，因此不进 coverage 四集合。
type PlaceQuerier interface {
	// Places 解析城市名或三字码，返回该地点的码条目列表。
	// 查不到时返回空列表且没有错误（那是「查不到」不是「失败」）。
	Places(ctx context.Context, keyword string) ([]geo.Airport, error)
}

// Registry 是渠道注册表：登记适配器并按渠道标识查询。
//
// 零值不可用，请用 NewRegistry 创建。
type Registry struct {
	mu       sync.RWMutex
	adapters map[channelid.ID]Adapter
	queriers map[channelid.ID]Querier
	placers  map[channelid.ID]PlaceQuerier
}

// NewRegistry 返回一个空注册表。
func NewRegistry() *Registry {
	return &Registry{
		adapters: make(map[channelid.ID]Adapter),
		queriers: make(map[channelid.ID]Querier),
		placers:  make(map[channelid.ID]PlaceQuerier),
	}
}

// Register 登记一个适配器。
//
// 渠道标识未知、适配器为空、同一渠道重复登记都返回 apperr.ErrInvalidInput。
//
// 适配器**若**实现了 Querier / PlaceQuerier，登记时一并登记对应能力
// （结构化满足：不需要在 Adapter 接口上声明这两个方法，已入库的注册表用例
// 只实现 ID() 也照样能登记）。
func (r *Registry) Register(a Adapter) error {
	if a == nil {
		return apperr.New(apperr.ErrInvalidInput, apperr.ClassInvalidInput, "", "channel.Register", "适配器为空")
	}
	id := a.ID()
	if !channelid.Valid(id) {
		return apperr.New(apperr.ErrInvalidInput, apperr.ClassInvalidInput, string(id), "channel.Register", "未知渠道标识："+string(id))
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, dup := r.adapters[id]; dup {
		return apperr.New(apperr.ErrInvalidInput, apperr.ClassInvalidInput, string(id), "channel.Register", "渠道已登记："+string(id))
	}
	r.adapters[id] = a
	if q, ok := a.(Querier); ok {
		r.queriers[id] = q
	}
	if p, ok := a.(PlaceQuerier); ok {
		r.placers[id] = p
	}
	return nil
}

// QuerierOf 按渠道标识取报价查询能力；该渠道没有直连实现时返回 false。
func (r *Registry) QuerierOf(id channelid.ID) (Querier, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	q, ok := r.queriers[id]
	return q, ok
}

// PlaceQuerierOf 按渠道标识取地点解析能力；该渠道没有直连实现时返回 false。
func (r *Registry) PlaceQuerierOf(id channelid.ID) (PlaceQuerier, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	p, ok := r.placers[id]
	return p, ok
}

// Lookup 按渠道标识查适配器；没有登记直连适配器时返回 false。
//
// fliggy_intl_detail 恒查不到直连适配器：常量在，但直连实现属二期 sidecar 范围。
func (r *Registry) Lookup(id channelid.ID) (Adapter, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	a, ok := r.adapters[id]
	return a, ok
}

// Registered 返回已登记直连适配器的渠道标识，顺序稳定（按 All() 的顺序）。
func (r *Registry) Registered() []channelid.ID {
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := make([]channelid.ID, 0, len(r.adapters))
	for _, id := range All() {
		if _, ok := r.adapters[id]; ok {
			out = append(out, id)
		}
	}
	return out
}
