package mcpserver

// 本文件是 reauth_channel 的实现（PRD §3.7 / §4.8）：
// CDP 登录取凭证 → 落盘（仓库外 0600 文件）→ **指纹化**回报。
//
// 口径（PM 裁定 ①）：四类失败都是**工具级**失败 ⇒ ok=false、失败体**带 data**，
// data 里**只装 coverage**；InvalidArgument 沿用 PRD §4.0 v1.9 ④（不带 data）。
// **比价场景**里同一批失败仍是**渠道级**失败（ok=true、进 coverage.channelsFailed[]）——
// 两条不要混。
//
// 硬约束：cookie 明文只在内存与 0600 文件之间流动；响应、日志、错误里**不得**出现
// 明文或片段（C-3 / C-4），只允许 sha256 前 8 位指纹。

import (
	"context"
	"strings"
	"time"

	"flight-mcp/internal/apperr"
	"flight-mcp/internal/cdp"
	"flight-mcp/internal/channel"
	"flight-mcp/internal/channelid"
	"flight-mcp/internal/config"
	"flight-mcp/internal/credential"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// 四类失败的**用户可见文案**：逐字照抄 PRD §3.7.3。
//
// （§7.1 降级矩阵那四行是摘要，与 §3.7.3 不一致时以 §3.7.3 为准；PRD 已按此对齐。）
const (
	// msgBrowserUnavailable 对应 PRD §3.7.3 的 browser_unavailable 行。
	msgBrowserUnavailable = "没能拉起本地浏览器，无法完成去哪儿登录。请手动安装/允许 Chrome 后重试，或先看其他渠道的结果。"
	// msgLoginAbandoned 对应 PRD §3.7.3 的 login_abandoned 行。
	msgLoginAbandoned = "去哪儿登录没有完成，本次比价未包含去哪儿列表渠道。其他渠道的结果不受影响。"
	// msgLoginStateMissing 对应 PRD §3.7.3 的 login_state_missing 行。
	//
	// ⚠️ 括号里说的是**登录态标志**（`.qunar.com` 上那 8 条 cookie），不是
	// `JSESSIONID` —— 成功判据锚在标志家族上（internal/credential/loginstate.go），
	// 失败时最常见的情形恰恰是「**有** `JSESSIONID`（passport 匿名访问带的）
	// 但**没有**标志」⇒ 写「缺 JSESSIONID」会与真实原因对不上。
	msgLoginStateMissing = "去哪儿登录看起来成功了，但没拿到登录态（缺登录态标志），本次去哪儿渠道未启用。可以再试一次，或先看其他渠道的结果。"
	// msgCredentialStoreUnwritable 对应 PRD §3.7.3 的 credential_store_unwritable 行。
	msgCredentialStoreUnwritable = "登录成功了，但凭证没能保存到本地（无法写入 ~/.config/flight-mcp/credentials.json）。本次去哪儿渠道未启用，请检查该目录权限。"
)

// reauthTimeoutDefault 是 timeout_sec 的默认值（PRD §4.8：300 秒）。
const reauthTimeoutDefault = 300 * time.Second

// reauthGrace 是登录超时之外的收尾余量（关浏览器、删临时 profile）。
const reauthGrace = 30 * time.Second

// reauthRunner 是 CDP 登录流程的执行器。
//
// 生产实现是 internal/cdp；测试注入假实现（**不启动真浏览器**、不触网）。
type reauthRunner interface {
	// Run 拉起浏览器、等用户人工登录，返回抓到的 cookie 明文。
	Run(ctx context.Context, ch channelid.ID) ([]credential.CookiePair, error)
}

// newReauthRunner 造 CDP 登录执行器（测试可替换成假实现）。
var newReauthRunner = func(cfg config.Config) reauthRunner { return cdp.NewRunner(cfg) }

// handleReauthChannel 是 reauth_channel。
//
// 入参：
//   - channel：首批只支持 qunar_list；其它值 ⇒ InvalidArgument（**不带 data**）。
//   - expires_at：ISO8601；不传按默认 +24 小时（PRD §4.8）。
//   - timeout_sec：等待用户完成登录的无活动超时秒数；不传按 300 秒。
//
// 返回：成功体严格是 PRD §4.8 的五个字段（只回显指纹与过期时间）。
func handleReauthChannel(cfg config.Config, reg *channel.Registry) func(context.Context, *mcp.CallToolRequest, ReauthInput) (*mcp.CallToolResult, Envelope[ReauthData], error) {
	runner := newReauthRunner(cfg)
	return func(ctx context.Context, _ *mcp.CallToolRequest, in ReauthInput) (*mcp.CallToolResult, Envelope[ReauthData], error) {
		ch := channelid.ID(strings.TrimSpace(in.Channel))
		if !reauthSupported[ch] {
			return nil, invalidEnvelope[ReauthData]("channel 不在首批支持列表（目前只支持 qunar_list）"), nil
		}
		expiresAt := credential.DefaultExpiresAt(time.Now())
		if raw := strings.TrimSpace(in.ExpiresAt); raw != "" {
			parsed, err := time.Parse(time.RFC3339, raw)
			if err != nil {
				return nil, invalidEnvelope[ReauthData]("expires_at 必须是 ISO8601 时间（如 2026-12-07T10:00:00Z）"), nil
			}
			expiresAt = parsed.UTC()
		}
		timeout := reauthTimeoutDefault
		if in.TimeoutSec != nil {
			if *in.TimeoutSec <= 0 {
				return nil, invalidEnvelope[ReauthData]("timeout_sec 必须为正整数"), nil
			}
			timeout = time.Duration(*in.TimeoutSec) * time.Second
		}

		// 登录要等人：不吃工具级 15 秒墙钟（PRD §7.2 的 15 秒只约束查询类工具）。
		loginCtx, cancel := context.WithTimeout(ctx, timeout+reauthGrace)
		defer cancel()
		cookies, err := runner.Run(loginCtx, ch)
		if err != nil {
			return nil, reauthFailureEnvelope(ch, err), nil
		}

		loggedInAt := time.Now().UTC()
		cred := &credential.Credential{
			Channel:     ch.String(),
			Cookies:     cookies,
			Fingerprint: credential.Fingerprint(cookies),
			ExpiresAt:   expiresAt,
			LoggedInAt:  loggedInAt,
		}
		// 落盘失败 ⇒ credential_store_unwritable；已有凭证不被覆盖（C-12，由落盘器保证）。
		if err := credential.Save(cfg.CredentialPathFor(ch), cred); err != nil {
			return nil, reauthFailureEnvelope(ch, apperr.New(apperr.ErrCredentialStoreUnwritable,
				apperr.ClassLoginRequired, ch.String(), "mcpserver.reauth", "凭证落盘失败")), nil
		}
		return nil, Envelope[ReauthData]{OK: true, Data: &ReauthData{
			Channel:               ch.String(),
			CredentialPresent:     true,
			CredentialFingerprint: cred.Fingerprint,
			CredentialExpiresAt:   expiresAt.Format(time.RFC3339),
			LoggedInAt:            loggedInAt.Format(time.RFC3339),
		}}, nil
	}
}

// reauthFailureEnvelope 造 reauth_channel 的**工具级**失败包络（PM 裁定 ①）。
//
// ok=false、失败体带 data，data 里**只装 coverage**；失败渠道进 channelsFailed[]，
// 原因写在该条目的 reason 字段（PRD §3.7.3 末段）。
func reauthFailureEnvelope(ch channelid.ID, err error) Envelope[ReauthData] {
	errorType := apperr.KindCode(err)
	text := reauthFailureText(errorType)
	cov := emptyCoverage()
	cov.ChannelsQueried = []string{ch.String()}
	cov.ChannelsFailed = []ChannelFailed{{
		Channel:   ch.String(),
		ErrorType: errorType,
		Reason:    text,
		Message:   text,
	}}
	return Envelope[ReauthData]{
		OK:        false,
		Error:     text,
		ErrorType: errorType,
		Data:      &ReauthData{failedOnly: true, failedCoverage: &cov},
	}
}

// reauthFailureText 取四类失败的用户可见文案（PRD §3.7.3 逐字）。
func reauthFailureText(errorType string) string {
	switch errorType {
	case "browser_unavailable":
		return msgBrowserUnavailable
	case "login_abandoned":
		return msgLoginAbandoned
	case "login_state_missing":
		return msgLoginStateMissing
	case "credential_store_unwritable":
		return msgCredentialStoreUnwritable
	default:
		// 兜底：只可能是执行器返回了预期外的分类，按「登录没完成」如实呈现。
		return msgLoginAbandoned
	}
}
