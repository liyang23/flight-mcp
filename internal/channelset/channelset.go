// Package channelset 是**渠道装配层**：把具体的渠道适配器登记进
// internal/channel 的注册表。
//
// # 为什么单独一个包（而不是把装配写进 internal/channel）
//
// internal/channel **不能** import 自己的子包（internal/channel/fliggy、
// internal/channel/qunar）：那两个子包的契约测试 import internal/channel
// （要逐条比对渠道常量与口径常量表），反向 import 会形成**测试期循环依赖**，
// 编译不过。
//
// 于是分工落成三层：
//
//	internal/channel          渠道身份 + 能力表 + 注册表（Querier / PlaceQuerier 契约）
//	internal/channelset（本包） 装配：构造具体适配器并登记进注册表
//	internal/mcpserver         聚合层与出参层：只通过注册表认识渠道，**不 import 任何具体渠道包**
//
// 加一个渠道 = 1 个子包 + 本文件里 1 行登记。
//
// # 真实触网的总闸门
//
// config.Config.Live 的口径是「允许真实触网（默认只允许读夹具）」
// （internal/config 的字段说明）。本包据此在 **Live=false 时不登记任何直连适配器**：
// 注册表为空 ⇒ 聚合层把所有渠道当「本次不参与」跳过 ⇒ 进程默认**不发起任何上游请求**。
//
// 真实触网需要显式开启：FLIGHT_MCP_LIVE=1。
package channelset

import (
	"flight-mcp/internal/channel"
	"flight-mcp/internal/channel/fliggy"
	"flight-mcp/internal/channel/qunar"
	"flight-mcp/internal/channelid"
	"flight-mcp/internal/config"
	"flight-mcp/internal/httpx"
	"flight-mcp/internal/qunarlist"
	"flight-mcp/internal/sidecar"
)

// allowedHosts 是出站域名白名单（PRD C-8 / AC-13.9）。
//
// 精确到主机名（httpx 的白名单匹配：完全相等，或 `*.` 形式的子域后缀）。
var allowedHosts = []string{
	"sjipiao.alitrip.com", // 飞猪城市码解析（city_search.do）
	"sjipiao.fliggy.com",  // 飞猪国内航班列表（searchow）
	"m.flight.qunar.com",  // 去哪儿机场码枚举（suggest）与低价库（getAsyncPrice）
}

// New 按配置装配渠道注册表。
//
// cfg.Live 为 false（默认）时返回**空注册表**：本进程不发起任何上游请求，
// 所有渠道在聚合层按「本次不参与」跳过。cfg.Live 为 true 时登记已实现的
// 直连渠道：qunar_lowprice（去哪儿低价库）、fliggy_domestic（飞猪国内）、
// qunar_list（去哪儿登录态列表，B 类·鉴权类；缺凭证时安静缺席，见 AC-5.6）。
//
// 未登记的渠道（fliggy_intl_calendar 延后不在首批、fliggy_intl_detail 属二期
// C 类人机验证，二者首批都没有直连实现）**不是错误**：聚合层会把它们如实放进
// coverage 的 channelsSkipped，而不是 channelsFailed。
func New(cfg config.Config) *channel.Registry {
	registry := channel.NewRegistry()
	if !cfg.Live {
		return registry
	}

	httpCfg := httpx.DefaultConfig()
	opts := httpx.Options{AllowedHosts: allowedHosts}

	// 渠道内并发恒为 1、渠道间并发由聚合层保证（PRD §7.3）；
	// 城市码缓存按渠道 TTL（PRD §3.5）共享一份，避免 allAirports 场景把请求数放大。
	if err := registry.Register(fliggy.NewWithCache(httpCfg, opts, fliggy.NewCityCache(fliggy.CacheTTL))); err != nil {
		return registry
	}
	if err := registry.Register(qunar.NewWithCache(httpCfg, opts, qunar.NewCache(qunar.CacheTTL))); err != nil {
		return registry
	}
	// qunar_list（B 类·鉴权类）：凭证就绪即启用；没凭证就安静缺席
	//（coverage.channelsSkipped，reason=no_credential —— AC-5.6）。
	//
	// 签名（Bella）由 Node/Playwright sidecar 提供：sidecar.New **懒启动**，
	// 这里不 spawn 进程 ⇒ 本机没装 node / playwright 也不会拖垮其它渠道
	//（真到查询时才是渠道级失败 ChannelUnavailable）。
	if err := registry.Register(qunarlist.New(qunarlist.Options{
		CredentialPath: cfg.CredentialPathFor(channelid.QunarList),
		Sidecar:        sidecar.New(sidecar.Options{}),
	})); err != nil {
		return registry
	}
	return registry
}
