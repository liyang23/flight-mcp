package qunarlist

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"
	"time"

	"flight-mcp/internal/apperr"
	"flight-mcp/internal/channelid"
)

// maxResponseBytes 是上游响应体上限（防止异常上游把内存打满）。
const maxResponseBytes = 8 << 20

// buildBody 构造上游请求体（字段与上游 schema 逐条对齐）。
//
// `r` / `st` 是毫秒时间戳；`__m__`（32 位 hex）实测不是服务端必需 ⇒ 不带。
// Bella 由 sidecar 在签名阶段补上（不在这里放）。
//
// **与上游前端源码的逐字段核实**（2026-12-11，源码事实见 body_fields_test.go 头注）：
//
// 上游 m 站列表页前端构造请求体的原文是：
//
//	Object.assign(e, {
//	  startNum: 0,
//	  sort: n,
//	  r: u,          // u = (new Date).getTime()
//	  _v: 2,
//	  underageOption: "",
//	  st: GodEye.getST()
//	})
//
// 其中 `e` 是 `location.query` 带上 `firstRequest=true` 的 queryData
// ⇒ **页面自发的字段集 = URL query + 那 6 个固定字段**。
//
// 本函数与之**一处已知差异**（**上游不校验**，且 Go 写法有实跑证据：
// `docs/handoff-item23-live-verify-round4-report.md` 记录 ModeSignThenPost 真机
// 拿到 `code=0` 与完整 flights）：
//
//  1. `from`：页面首屏**不带**（URL 里没有 from 就没有）；Go 侧硬编码
//     "touch_index_search"（yaml 的 body.schema 也把它登记为固定值）。
//
// **`st` 不在差异之列**（2026-12-11 订正）：页面发的 `st` = `GodEye.getST()`，
// 而 `getST()` 所在模块里 `var l = ""` 只是**初值** —— 该模块开头的
// `function c(e){ …; if(e.r==="pageview"){ l=e.at } … }` 会在**列表页首屏**
// （`GodEye.getEye("pageview").log()`）把 `l` 赋成 `u()`（单调递增的毫秒时间戳）
// ⇒ **页面侧发的就是毫秒时间戳**，与本函数一致。
// ⇒ 与 12-04 实测抓包样例互证（`docs/qunar-flight-feasibility.md`：
// `"st":1796396237637` 与 `"r":1796396237638` 相差 1 毫秒）。
//
// 其余字段（depCity / arrCity / goDate / firstRequest / startNum / sort / r /
// st / _v / underageOption）**逐字段同语义**。
func buildBody(dep, arr, date string, now time.Time) map[string]any {
	millis := now.UnixMilli()
	return map[string]any{
		"depCity":        dep,
		"arrCity":        arr,
		"from":           "touch_index_search",
		"goDate":         date,
		"firstRequest":   true,
		"startNum":       0,
		"sort":           5,
		"r":              millis,
		"_v":             2,
		"underageOption": "",
		"st":             millis,
	}
}

// post 发上游列表请求并取回响应正文。
//
// 请求头 = 固定头 + sidecar 采集的签名头（pre / csht / wps / 随机名 token 头）
// + Cookie（**按 host 收窄**后的集合，见下）。
//
// **Cookie 头按 host 收窄**：cookies 是「域覆盖请求 host（m.flight.qunar.com）」的那一批
// （fetch 传进来的就是 scopedSignCookies 的结果）⇒ 发请求的会话与注入浏览器的会话
// **同一个集合**；外域 cookie 与**空域** cookie 一条都不发（真实浏览器按域下发 cookie，
// 全量发等于把别的域的凭证交给上游）。
//
// 签名头**原样**写进 Header map（不做规范化）：随机名 token 头是 6 位 hex，
// 规范化会把它变成 "Ab12cd" 这种形状。
func (a *Adapter) post(ctx context.Context, body map[string]any, signed signOutput, cookies []signCookie) ([]byte, error) {
	payload := make(map[string]any, len(body)+1)
	for k, v := range body {
		payload[k] = v
	}
	payload["Bella"] = signed.Bella

	raw, err := json.Marshal(payload)
	if err != nil {
		return nil, apperr.New(apperr.ErrInvalidInput, apperr.ClassInvalidInput,
			channelid.QunarList.String(), opQuery, "序列化请求体失败").WithCause(err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, a.endpoint(), bytes.NewReader(raw))
	if err != nil {
		return nil, apperr.New(apperr.ErrChannelUnavailable, apperr.ClassNetwork,
			channelid.QunarList.String(), opQuery, "构造请求失败").WithCause(err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/javascript")
	req.Header.Set("Accept-Language", "zh-CN")
	req.Header.Set("Referer", ListPageURL)
	req.Header.Set("Origin", "https://m.flight.qunar.com")
	req.Header.Set("X-Requested-With", "XMLHttpRequest")
	req.Header.Set("User-Agent", UserAgent)

	secrets := []string{signed.Bella}
	for key, value := range signed.Headers {
		req.Header[key] = []string{value}
		secrets = append(secrets, value)
	}
	cookie := cookieHeader(cookies)
	if cookie != "" {
		req.Header.Set("Cookie", cookie)
		// 脱敏集合 ⊇ 实际发送集合：Cookie 头整串 + 每一条 cookie 的值都收进来。
		secrets = append(secrets, cookieSecrets(cookies)...)
	}

	resp, err := a.http.Do(req)
	if err != nil {
		return nil, apperr.New(apperr.ErrChannelUnavailable, apperr.ClassNetwork,
			channelid.QunarList.String(), opQuery,
			scrubSecrets("请求上游列表接口失败", secrets)).WithCause(errors.New(scrubSecrets(err.Error(), secrets)))
	}
	defer func() { _ = resp.Body.Close() }()

	data, readErr := io.ReadAll(io.LimitReader(resp.Body, maxResponseBytes))
	if readErr != nil {
		return nil, apperr.New(apperr.ErrChannelUnavailable, apperr.ClassNetwork,
			channelid.QunarList.String(), opQuery, "读取上游响应失败").
			WithCause(errors.New(scrubSecrets(readErr.Error(), secrets)))
	}
	if e := classifyStatus(resp.StatusCode); e != nil {
		return nil, e
	}
	return data, nil
}

// classifyStatus 把 HTTP 状态码翻译成渠道级分类。
//
// 5xx / 429 / 403 / 401 / 404 的归属与 internal/httpx 的判定表一致。
func classifyStatus(status int) *apperr.Error {
	switch {
	case status >= 500:
		return apperr.New(apperr.ErrChannelUnavailable, apperr.ClassHTTPStatus,
			channelid.QunarList.String(), opUpstre,
			"上游返回 5xx（HTTP "+strconv.Itoa(status)+"），渠道暂时不可用").
			WithAction(apperr.ActionRetryLater)
	case status == http.StatusTooManyRequests:
		return apperr.New(apperr.ErrRateLimited, apperr.ClassHTTPStatus,
			channelid.QunarList.String(), opUpstre, "上游限流（HTTP 429）").
			WithAction(apperr.ActionRetryLater)
	case status == http.StatusForbidden:
		return apperr.New(apperr.ErrRiskControl, apperr.ClassRiskControl,
			channelid.QunarList.String(), opUpstre, "上游风控拦截（HTTP 403）").
			WithAction(apperr.ActionManualVerify)
	case status == http.StatusUnauthorized:
		return apperr.New(apperr.ErrAuthRequired, apperr.ClassCredentialInvalid,
			channelid.QunarList.String(), opUpstre, "上游要求登录（HTTP 401）").
			WithAction(apperr.ActionReauth)
	case status == http.StatusNotFound:
		return apperr.New(apperr.ErrUpstreamChanged, apperr.ClassParse,
			channelid.QunarList.String(), opUpstre, "上游接口不存在，上游结构可能已变")
	default:
		return nil
	}
}
