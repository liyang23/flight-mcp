package qunarlist

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"time"

	"flight-mcp/internal/apperr"
	"flight-mcp/internal/channelid"
	"flight-mcp/internal/credential"
	"flight-mcp/internal/price"
	"flight-mcp/internal/sidecar"
)

// Mode 决定列表请求由谁发出。
type Mode int

const (
	// ModeSignThenPost：Go 侧构造请求体与请求头，**自己**发列表请求（默认）。
	//
	// Cookie 来自第 1 期的凭证加载器（唯一的凭证面），签名头来自 sidecar。
	ModeSignThenPost Mode = iota
	// ModeSidecarSearch：sidecar 算签名并**自己**发列表请求（浏览器侧会话的路径）。
	//
	// 响应体同样走 0600 文件回传，Go 侧只负责解析与归一化。
	ModeSidecarSearch
)

// Sidecar 是 sidecar 能力的最小契约（测试注入假实现，不起浏览器、不触网）。
type Sidecar interface {
	// Sign 算签名：输入读 inputPath，签名载荷写 outputPath。
	Sign(ctx context.Context, inputPath, outputPath string) (sidecar.Result, error)
	// Search 算签名并发列表请求：响应载荷写 outputPath。
	Search(ctx context.Context, inputPath, outputPath string) (sidecar.Result, error)
}

// Options 是适配器参数。
type Options struct {
	// CredentialPath 是凭证文件路径（**只放路径**，绝不放明文）。
	CredentialPath string
	// Sidecar 是 sidecar 客户端。
	Sidecar Sidecar
	// HTTPClient 是发列表请求用的客户端；nil 表示用默认客户端（20s 超时）。
	HTTPClient *http.Client
	// Mode 决定由谁发列表请求。
	Mode Mode
	// Endpoint 是上游列表接口地址；空表示用 InnerListURL。
	//
	// **只给离线测试用**（把请求指到 httptest 服务器）；生产留空。
	Endpoint string
	// Now 供测试注入时钟；nil 表示 time.Now。
	Now func() time.Time
}

// Adapter 是 qunar_list（去哪儿登录态列表）的渠道适配器。
//
// 它同时满足 internal/channel 的 Adapter（ID）与 Querier（Query）契约，
// 由 internal/channelset 登记进注册表。
type Adapter struct {
	opts Options
	http *http.Client
	now  func() time.Time
}

// New 造一个 qunar_list 适配器。
func New(opts Options) *Adapter {
	// 生产只走硬编码上游地址（常量 ⇒ 没有「指到任意主机」的面）；
	// Options.Endpoint **只给离线测试用**，且只允许回环地址（httptest）。
	if opts.Endpoint != "" && !isLoopbackEndpoint(opts.Endpoint) {
		opts.Endpoint = ""
	}
	client := opts.HTTPClient
	if client == nil {
		client = &http.Client{Timeout: 20 * time.Second}
	}
	now := opts.Now
	if now == nil {
		now = time.Now
	}
	return &Adapter{opts: opts, http: client, now: now}
}

// ID 返回渠道标识。
func (a *Adapter) ID() channelid.ID { return channelid.QunarList }

// endpoint 返回上游列表接口地址。
func (a *Adapter) endpoint() string {
	if a.opts.Endpoint != "" {
		return a.opts.Endpoint
	}
	return InnerListURL
}

// isLoopbackEndpoint 判断给定地址是不是回环地址（离线测试用的 httptest 服务器）。
func isLoopbackEndpoint(raw string) bool {
	parsed, err := url.Parse(raw)
	if err != nil {
		return false
	}
	switch parsed.Hostname() {
	case "localhost", "127.0.0.1", "::1":
		return true
	default:
		return false
	}
}

// Query 查一次去哪儿列表报价。
//
// 失败语义（PRD §7.1 + 缺口报告 §2.5）：
//
//   - 本地没有凭证 / 凭证里没有会话标识 / 凭证已过期 ⇒ apperr.ErrNoCredential
//     （聚合层据此进 coverage.channelsSkipped，reason=no_credential，**不算错误**）；
//   - 凭证文件存在但内容非法（malformed）或权限过宽 ⇒ 聚合层据此进
//     coverage.channelsSkipped，reason=malformed_credential；
//   - 上游 code=7 / bstatus.code=10004 ⇒ apperr.ErrRiskControl（风控优先）；
//   - 上游 code=8 / 登录页 HTML ⇒ apperr.ErrAuthRequired；
//   - 上游 code=-1 / bstatus.code=1999 ⇒ apperr.ErrSignatureFailed（**不是**无数据）；
//   - sidecar 未就绪 / 超时 ⇒ apperr.ErrChannelUnavailable。
func (a *Adapter) Query(ctx context.Context, req price.QueryRequest) (price.QueryResult, error) {
	cred, err := a.loadCredential()
	if err != nil {
		return price.QueryResult{}, err
	}

	var quotes []price.Quote
	depAirports := []string{}
	arrAirports := []string{}

	for _, date := range req.Dates {
		body := buildBody(req.Dep, req.Arr, date, a.now())
		raw, err := a.fetch(ctx, body, cred)
		if err != nil {
			return price.QueryResult{}, err
		}
		flights, err := parseResponse(raw)
		if err != nil {
			return price.QueryResult{}, err
		}
		for _, f := range flights {
			q, err := f.quote(date, req.Dep, req.Arr, a.now())
			if err != nil {
				// 无价条目不出现（PRD §3.2）；其它错误不吞。
				if errors.Is(err, apperr.ErrNoData) {
					continue
				}
				return price.QueryResult{}, err
			}
			quotes = append(quotes, q)
			depAirports = appendUnique(depAirports, q.Route.DepAirport)
			arrAirports = appendUnique(arrAirports, q.Route.ArrAirport)
		}
	}

	return price.QueryResult{
		Quotes:      quotes,
		DepAirports: depAirports,
		ArrAirports: arrAirports,
	}, nil
}

// loadCredential 读本地凭证（唯一的凭证面）。
//
// 缺凭证不是错误：返回 apperr.ErrNoCredential（聚合层据此安静跳过该渠道）。
func (a *Adapter) loadCredential() (*credential.Credential, error) {
	path := a.opts.CredentialPath
	if path == "" {
		return nil, apperr.New(apperr.ErrNoCredential, apperr.ClassAuthRequired,
			channelid.QunarList.String(), opQuery, "本地没有去哪儿登录凭证")
	}
	cred, err := credential.Load(path, channelid.QunarList.String())
	if err != nil {
		switch {
		case errors.Is(err, credential.ErrNotFound):
			return nil, apperr.New(apperr.ErrNoCredential, apperr.ClassAuthRequired,
				channelid.QunarList.String(), opQuery, "本地没有去哪儿登录凭证")
		case errors.Is(err, credential.ErrMalformed), errors.Is(err, credential.ErrPermissionTooWide):
			// 凭证文件在、但本地判定不可用 ⇒ 不触网、不算「上游失败」。
			// 保留底层原因（含 chmod 提示）与 credential 的哨兵。
			return nil, apperr.New(apperr.ErrAuthRequired, apperr.ClassCredentialInvalid,
				channelid.QunarList.String(), opQuery,
				"本地凭证不可用").WithCause(err)
		default:
			return nil, apperr.New(apperr.ErrChannelUnavailable, apperr.ClassNetwork,
				channelid.QunarList.String(), opQuery, "读取本地凭证失败").
				WithCause(err)
		}
	}
	if !cred.HasSession() {
		return nil, apperr.New(apperr.ErrNoCredential, apperr.ClassAuthRequired,
			channelid.QunarList.String(), opQuery, "本地凭证里没有会话标识")
	}
	if cred.Expired(a.now()) {
		return nil, apperr.New(apperr.ErrNoCredential, apperr.ClassAuthRequired,
			channelid.QunarList.String(), opQuery, "本地凭证已过期")
	}
	return cred, nil
}

// fetch 取上游响应正文。
//
// 载荷（Bella / 签名头 / Cookie）只在内存与**仓库外的 0600 临时文件**之间流动；
// 临时目录用完即删。
func (a *Adapter) fetch(ctx context.Context, body map[string]any, cred *credential.Credential) ([]byte, error) {
	if a.opts.Sidecar == nil {
		return nil, apperr.New(apperr.ErrChannelUnavailable, apperr.ClassNetwork,
			channelid.QunarList.String(), opSign, "签名 sidecar 未配置")
	}
	dir, err := os.MkdirTemp("", "flight-mcp-qunarlist-")
	if err != nil {
		return nil, apperr.New(apperr.ErrChannelUnavailable, apperr.ClassNetwork,
			channelid.QunarList.String(), opSign, "创建临时载荷目录失败").WithCause(err)
	}
	defer func() { _ = os.RemoveAll(dir) }()

	inputPath := filepath.Join(dir, "input.json")
	outputPath := filepath.Join(dir, "output.json")

	// 注入集合 = 凭证面里**作用域覆盖列表页**的 cookie（域判定见 cookies.go）。
	//
	// **空 cookie 的处理按 Mode 分开**（2026-12-11 修，理由见下）：
	//
	//   - ModeSignThenPost：**必须**有 cookie。采集在浏览器会话里、发请求在 Go 侧，
	//     两者不同源 ⇒ 采到的签名头与发请求的会话对不上 ⇒ 空 cookie 时**如实失败**，
	//     不造一个匿名会话硬跑。
	//   - ModeSidecarSearch：**可以**没有 cookie。sidecar 采、sidecar 发，
	//     **采集与发请求在同一个浏览器会话里** ⇒ 同源自洽 ⇒ 匿名采集 + 匿名发请求
	//     是一条完整链路（Cookie 头也为空，两边一致）。
	//
	// 该 Mode 生产未启用（装配处走默认的 ModeSignThenPost）⇒ 这次改动**不改变对外行为**。
	input := signInput{Body: body, Cookies: scopedSignCookies(cred.Cookies)}
	if len(input.Cookies) == 0 && a.opts.Mode != ModeSidecarSearch {
		return nil, apperr.New(apperr.ErrNoCredential, apperr.ClassAuthRequired,
			channelid.QunarList.String(), opQuery, "本地凭证里没有可用于列表页的会话 cookie")
	}
	if err := sidecar.WriteFile(inputPath, input); err != nil {
		return nil, apperr.New(apperr.ErrChannelUnavailable, apperr.ClassNetwork,
			channelid.QunarList.String(), opSign, "写签名输入载荷失败").WithCause(err)
	}
	// 已知密文：会话 cookie（Cookie 头整串 + 每一条 cookie 的值）。
	// sidecar 侧失败时用它脱敏错误文案；这批 cookie 与**发请求时发的同一批**。
	secrets := cookieSecrets(input.Cookies)

	if a.opts.Mode == ModeSidecarSearch {
		if _, err := a.opts.Sidecar.Search(ctx, inputPath, outputPath); err != nil {
			return nil, sidecarError(err, secrets)
		}
		var out searchOutput
		if err := sidecar.ReadFile(outputPath, &out); err != nil {
			return nil, apperr.New(apperr.ErrChannelUnavailable, apperr.ClassNetwork,
				channelid.QunarList.String(), opSign, "读 sidecar 响应载荷失败").WithCause(err)
		}
		return []byte(out.BodyText), nil
	}

	if _, err := a.opts.Sidecar.Sign(ctx, inputPath, outputPath); err != nil {
		return nil, sidecarError(err, secrets)
	}
	var out signOutput
	if err := sidecar.ReadFile(outputPath, &out); err != nil {
		return nil, apperr.New(apperr.ErrChannelUnavailable, apperr.ClassNetwork,
			channelid.QunarList.String(), opSign, "读签名载荷失败").WithCause(err)
	}
	if out.Bella == "" {
		return nil, apperr.New(apperr.ErrSignatureFailed, apperr.ClassUpstream,
			channelid.QunarList.String(), opSign, "sidecar 没有产出签名")
	}
	// 发请求用的 Cookie 头与注入浏览器的集合**同一个**（input.Cookies 就是
	// scopedSignCookies 的结果）⇒ 不按域收窄的跨域 cookie 到不了上游。
	return a.post(ctx, body, out, input.Cookies)
}

// sidecarError 把 sidecar 的失败翻译成渠道级错误（ChannelUnavailable）。
//
// sidecar 未就绪 / 超时 / 远端报错 ⇒ 都是「渠道暂时不可用」，
// 归 apperr.ErrChannelUnavailable（class=network）。
//
// secrets 是已知的密文（会话 cookie）：sidecar 的错误文案里**不得**出现它们。
// （签名本身在这之前还没算出来，sidecar 也就无从泄露。）
func sidecarError(err error, secrets []string) error {
	if err == nil {
		return nil
	}
	return apperr.New(apperr.ErrChannelUnavailable, apperr.ClassNetwork,
		channelid.QunarList.String(), opSign, "签名 sidecar 调用失败").
		WithCause(errors.New(scrubSecrets(err.Error(), secrets)))
}

// appendUnique 往切片里追加一个不重复的值（空串跳过）。
func appendUnique(list []string, value string) []string {
	if value == "" {
		return list
	}
	for _, v := range list {
		if v == value {
			return list
		}
	}
	return append(list, value)
}
