package qunarlist

// 本文件是 qunar_list 适配器的离线用例：**不触网、不开浏览器**。
//
// 覆盖：
//   - 无凭证分支（AC-5.6：安静缺席，不是失败）；
//   - 凭证格式非法 / 权限过宽分支（本地判定，不触网）；
//   - 正常路径：请求构造 → 注入 cookie 与签名头 → 解析 → 归一化明细级 Quote；
//   - 上游码 → errorType 映射（**风控优先**；-1 是签名失败，不是「无数据」）；
//   - sidecar 未就绪 → ChannelUnavailable；
//   - 错误文案里**不含**凭证明文。

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"flight-mcp/internal/apperr"
	"flight-mcp/internal/channelid"
	"flight-mcp/internal/credential"
	"flight-mcp/internal/price"
	"flight-mcp/internal/sidecar"
)

// fakeSidecar 是 sidecar 的假实现（不 spawn 进程、不碰浏览器）。
type fakeSidecar struct {
	// signOutput 是 sign 方法要写出的签名载荷。
	signOutput signOutput
	// searchOutput 是 search 方法要写出的响应载荷。
	searchOutput searchOutput
	// err 非空时两个方法都失败（模拟 sidecar 未就绪 / 超时）。
	err error
	// signCalls / searchCalls 记录调用次数。
	signCalls   int
	searchCalls int
	// lastInput 是最近一次读到的输入载荷。
	lastInput signInput
}

// Sign 模拟 sidecar 的 sign 方法。
func (f *fakeSidecar) Sign(_ context.Context, inputPath, outputPath string) (sidecar.Result, error) {
	f.signCalls++
	if err := sidecar.ReadFile(inputPath, &f.lastInput); err != nil {
		return sidecar.Result{}, err
	}
	if f.err != nil {
		return sidecar.Result{}, f.err
	}
	if err := sidecar.WriteFile(outputPath, f.signOutput); err != nil {
		return sidecar.Result{}, err
	}
	return sidecar.Result{OK: true, Fingerprint: "deadbeef"}, nil
}

// Search 模拟 sidecar 的 search 方法。
func (f *fakeSidecar) Search(_ context.Context, inputPath, outputPath string) (sidecar.Result, error) {
	f.searchCalls++
	if err := sidecar.ReadFile(inputPath, &f.lastInput); err != nil {
		return sidecar.Result{}, err
	}
	if f.err != nil {
		return sidecar.Result{}, f.err
	}
	if err := sidecar.WriteFile(outputPath, f.searchOutput); err != nil {
		return sidecar.Result{}, err
	}
	return sidecar.Result{OK: true, Fingerprint: "deadbeef"}, nil
}

// secureTempDir 造一个 0700 的临时目录。
//
// 凭证加载器会校验**目录**权限（C-11：宽于 0700 一律拒绝加载）⇒ 测试目录必须是 0700。
func secureTempDir(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.Chmod(dir, 0o700); err != nil {
		t.Fatalf("设置临时目录权限失败：%v", err)
	}
	return dir
}

// writeCredential 落一份假凭证（**假值**：不是任何真实会话）。
func writeCredential(t *testing.T, dir string, cookies []credential.CookiePair) string {
	t.Helper()
	path := filepath.Join(dir, "credentials.json")
	cred := &credential.Credential{
		Channel:   channelid.QunarList.String(),
		Cookies:   cookies,
		ExpiresAt: time.Now().Add(time.Hour),
	}
	if err := credential.Save(path, cred); err != nil {
		t.Fatalf("写假凭证失败：%v", err)
	}
	return path
}

// sessionCookies 是假会话 cookie（**假值**）。
func sessionCookies() []credential.CookiePair {
	return []credential.CookiePair{
		{Name: "JSESSIONID", Value: "FAKE-JSESSIONID-VALUE", Domain: ".qunar.com", Path: "/"},
		{Name: "QN1", Value: "FAKE-QN1-VALUE", Domain: ".qunar.com", Path: "/"},
	}
}

// fixtureBody 读合成夹具。
func fixtureBody(t *testing.T) string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("testdata", "touch_inner_list_ok.json"))
	if err != nil {
		t.Fatalf("读夹具失败：%v", err)
	}
	return string(raw)
}

// TestQunarList_NoCredential 覆盖 AC-5.6 的上游一侧：
// 本地没有凭证 ⇒ 返回 apperr.ErrNoCredential（对外 CredentialRequired），
// **不发起任何请求**（sidecar 一次都没被调用）。
func TestQunarList_NoCredential(t *testing.T) {
	dir := secureTempDir(t)
	fake := &fakeSidecar{}
	adapter := New(Options{
		CredentialPath: filepath.Join(dir, "missing.json"),
		Sidecar:        fake,
	})
	_, err := adapter.Query(context.Background(), price.QueryRequest{
		Dep: "北京", Arr: "上海", Dates: []string{"2026-12-20"},
	})
	if err == nil {
		t.Fatal("没有凭证时应当返回错误（安静缺席由聚合层翻译）")
	}
	if !errors.Is(err, apperr.ErrNoCredential) {
		t.Fatalf("错误应是 apperr.ErrNoCredential，实际：%v", err)
	}
	if got := apperr.KindCode(err); got != "CredentialRequired" {
		t.Errorf("errorType = %q，期望 CredentialRequired", got)
	}
	if fake.signCalls != 0 || fake.searchCalls != 0 {
		t.Errorf("没有凭证时不得调用 sidecar，实际 sign=%d search=%d", fake.signCalls, fake.searchCalls)
	}
}

// TestQunarList_CredentialWithoutSession：凭证文件在、但没有会话标识 ⇒ 同样安静缺席。
func TestQunarList_CredentialWithoutSession(t *testing.T) {
	dir := secureTempDir(t)
	path := writeCredential(t, dir, []credential.CookiePair{{Name: "QN1", Value: "FAKE"}})
	fake := &fakeSidecar{}
	adapter := New(Options{CredentialPath: path, Sidecar: fake})
	_, err := adapter.Query(context.Background(), price.QueryRequest{
		Dep: "北京", Arr: "上海", Dates: []string{"2026-12-20"},
	})
	if !errors.Is(err, apperr.ErrNoCredential) {
		t.Fatalf("错误应是 apperr.ErrNoCredential，实际：%v", err)
	}
	if fake.signCalls != 0 {
		t.Errorf("没有会话标识时不得调用 sidecar，实际 sign=%d", fake.signCalls)
	}
}

// TestQunarList_ExpiredCredential：本地判定凭证已过期 ⇒ 安静缺席（不触网）。
func TestQunarList_ExpiredCredential(t *testing.T) {
	dir := secureTempDir(t)
	path := filepath.Join(dir, "credentials.json")
	cred := &credential.Credential{
		Channel:   channelid.QunarList.String(),
		Cookies:   sessionCookies(),
		ExpiresAt: time.Now().Add(-time.Minute),
	}
	if err := credential.Save(path, cred); err != nil {
		t.Fatalf("写假凭证失败：%v", err)
	}
	fake := &fakeSidecar{}
	adapter := New(Options{CredentialPath: path, Sidecar: fake})
	_, err := adapter.Query(context.Background(), price.QueryRequest{
		Dep: "北京", Arr: "上海", Dates: []string{"2026-12-20"},
	})
	if !errors.Is(err, apperr.ErrNoCredential) {
		t.Fatalf("错误应是 apperr.ErrNoCredential，实际：%v", err)
	}
	if fake.signCalls != 0 {
		t.Errorf("凭证过期时不得调用 sidecar，实际 sign=%d", fake.signCalls)
	}
}

// TestQunarList_MalformedCredential：凭证文件权限宽于 0600 ⇒ 本地拒绝加载，
// 错误同时带 credential.ErrPermissionTooWide 与 apperr.ErrAuthRequired
// （聚合层据此进 channelsSkipped / malformed_credential）。
func TestQunarList_MalformedCredential(t *testing.T) {
	dir := secureTempDir(t)
	path := filepath.Join(dir, "credentials.json")
	if err := os.WriteFile(path, []byte(`{"version":1,"channels":{}}`), 0o644); err != nil {
		t.Fatalf("写假凭证失败：%v", err)
	}
	if err := os.Chmod(dir, 0o700); err != nil {
		t.Fatalf("设置目录权限失败：%v", err)
	}
	fake := &fakeSidecar{}
	adapter := New(Options{CredentialPath: path, Sidecar: fake})
	_, err := adapter.Query(context.Background(), price.QueryRequest{
		Dep: "北京", Arr: "上海", Dates: []string{"2026-12-20"},
	})
	if err == nil {
		t.Fatal("权限过宽时应当报错")
	}
	if !errors.Is(err, credential.ErrPermissionTooWide) {
		t.Errorf("错误应带 credential.ErrPermissionTooWide，实际：%v", err)
	}
	if !errors.Is(err, apperr.ErrAuthRequired) {
		t.Errorf("错误应带 apperr.ErrAuthRequired，实际：%v", err)
	}
	if got := apperr.KindCode(err); got != "CredentialExpired" {
		t.Errorf("errorType = %q，期望 CredentialExpired", got)
	}
	if !strings.Contains(err.Error(), "chmod") {
		t.Errorf("错误提示应含 chmod，实际：%v", err)
	}
	if fake.signCalls != 0 {
		t.Errorf("凭证不可用时不得调用 sidecar，实际 sign=%d", fake.signCalls)
	}
}

// TestQunarList_HappyPath 覆盖正常路径：请求构造 → 注入 cookie 与签名头 → 解析 → 归一化。
func TestQunarList_HappyPath(t *testing.T) {
	dir := secureTempDir(t)
	path := writeCredential(t, dir, sessionCookies())

	var gotCookie, gotPre, gotToken, gotBella string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotCookie = r.Header.Get("Cookie")
		gotPre = r.Header.Get("pre")
		gotToken = r.Header.Get("09c061")
		buf := make([]byte, 4096)
		n, _ := r.Body.Read(buf)
		gotBella = string(buf[:n])
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(fixtureBody(t)))
	}))
	defer srv.Close()

	fake := &fakeSidecar{signOutput: signOutput{
		Bella: "FAKE-BELLA-VALUE",
		Headers: map[string]string{
			"pre":    "FAKE-PRE-VALUE",
			"csht":   "FAKE-CSHT-VALUE",
			"wps":    "6",
			"09c061": "FAKE-TOKEN-VALUE",
		},
	}}
	adapter := New(Options{
		CredentialPath: path,
		Sidecar:        fake,
		Endpoint:       srv.URL,
	})
	res, err := adapter.Query(context.Background(), price.QueryRequest{
		Dep: "北京", Arr: "上海", Dates: []string{"2026-12-20"},
	})
	if err != nil {
		t.Fatalf("正常路径不应报错：%v", err)
	}

	// —— 请求侧断言：cookie 与签名头都注入了 ——
	if !strings.Contains(gotCookie, "JSESSIONID=FAKE-JSESSIONID-VALUE") {
		t.Errorf("Cookie 头应含会话标识，实际：%q", gotCookie)
	}
	if gotPre != "FAKE-PRE-VALUE" {
		t.Errorf("pre 头 = %q，期望 FAKE-PRE-VALUE", gotPre)
	}
	if gotToken != "FAKE-TOKEN-VALUE" {
		t.Errorf("随机名 token 头 = %q，期望 FAKE-TOKEN-VALUE", gotToken)
	}
	if !strings.Contains(gotBella, "FAKE-BELLA-VALUE") {
		t.Errorf("请求体应含 Bella，实际：%q", gotBella)
	}
	// 请求体里带上了出发地 / 目的地 / 日期。
	for _, want := range []string{"\"depCity\":\"北京\"", "\"arrCity\":\"上海\"", "\"goDate\":\"2026-12-20\""} {
		if !strings.Contains(gotBella, want) {
			t.Errorf("请求体应含 %s，实际：%q", want, gotBella)
		}
	}

	// —— 报价侧断言 ——
	if len(res.Quotes) != 2 {
		t.Fatalf("报价条数 = %d，期望 2", len(res.Quotes))
	}
	first := res.Quotes[0]
	if first.Channel != channelid.QunarList {
		t.Errorf("渠道 = %q，期望 qunar_list", first.Channel)
	}
	if first.ChannelLabel != "去哪儿列表" {
		t.Errorf("渠道标签 = %q，期望「去哪儿列表」", first.ChannelLabel)
	}
	if first.Kind != price.KindFlightDetail {
		t.Errorf("粒度 = %q，期望 flight_detail", first.Kind)
	}
	if first.PriceBasis != price.PriceBasisTaxExcluded {
		t.Errorf("含税口径 = %q，期望 tax_excluded（V2′ 实测确证为不含税）", first.PriceBasis)
	}
	if first.Note != "来自登录态渠道，票面价不含机建与燃油；与航线级聚合价口径不同，可能更低" {
		t.Errorf("固定口径提示文案被改动了：%q", first.Note)
	}
	// ⚠️ **v1.18**：公式第二条件改成「口径已确证」⇒ qunar_list（明细级 + tax_excluded）现在可比。
	if !price.QuoteComparable(first) {
		t.Error("qunar_list 的 comparable 必须为 true（明细级 + 口径已确证为不含税）")
	}
	if first.TotalCents != 78000 {
		t.Errorf("总价 = %d 分，期望 78000", first.TotalCents)
	}
	if first.FareCents != 78000 || first.TaxCents != 0 || first.PriceBreakdownKnown {
		t.Errorf("票面 / 税费拆分应未知：fare=%d tax=%d known=%v", first.FareCents, first.TaxCents, first.PriceBreakdownKnown)
	}
	if first.Currency != price.CurrencyCNY {
		t.Errorf("币种 = %q，期望 CNY", first.Currency)
	}
	if first.FlightNo != "MU5101" {
		t.Errorf("航班号 = %q，期望 MU5101", first.FlightNo)
	}
	if first.DetailLevel != price.DetailLevelList {
		t.Errorf("粒度层级 = %q，期望 list", first.DetailLevel)
	}
	if first.Date != "2026-12-20" {
		t.Errorf("出行日期 = %q，期望 2026-12-20", first.Date)
	}
	if len(first.Segments) != 1 {
		t.Fatalf("明细级报价应有航段明细，实际 %d 段", len(first.Segments))
	}
	if first.Segments[0].Aircraft != "波音737-800" {
		t.Errorf("机型 = %q，期望 波音737-800", first.Segments[0].Aircraft)
	}
	if first.Segments[0].DepTerminal != "T2" || first.Segments[0].ArrTerminal != "T1" {
		t.Errorf("航站楼 = %q / %q，期望 T2 / T1", first.Segments[0].DepTerminal, first.Segments[0].ArrTerminal)
	}
	if first.TotalDurationMin == nil || *first.TotalDurationMin != 140 {
		t.Errorf("总时长 = %v，期望 140 分钟", first.TotalDurationMin)
	}
	if first.Stops != 0 {
		t.Errorf("经停 = %d，期望 0", first.Stops)
	}
	if first.Route.DepCity != "北京" || first.Route.ArrCity != "上海" {
		t.Errorf("航线城市 = %q → %q，期望 北京 → 上海", first.Route.DepCity, first.Route.ArrCity)
	}
	if first.Route.DepAirport != "北京首都" || first.Route.ArrAirport != "上海虹桥" {
		t.Errorf("航线机场 = %q → %q，期望 北京首都 → 上海虹桥", first.Route.DepAirport, first.Route.ArrAirport)
	}
	if first.Bookable {
		t.Error("首批全部 bookable=false")
	}

	// 第二条走 fallback 字段名。
	second := res.Quotes[1]
	if second.FlightNo != "CA1501" {
		t.Errorf("fallback 航班号 = %q，期望 CA1501", second.FlightNo)
	}
	if second.TotalCents != 64000 {
		t.Errorf("fallback 总价 = %d 分，期望 64000", second.TotalCents)
	}
	if second.TotalDurationMin == nil || *second.TotalDurationMin != 150 {
		t.Errorf("fallback 总时长 = %v，期望 150 分钟", second.TotalDurationMin)
	}
	if second.Stops != 1 {
		t.Errorf("fallback 经停 = %d，期望 1", second.Stops)
	}
	if second.Segments[0].Aircraft != "空客A320" {
		t.Errorf("fallback 机型 = %q，期望 空客A320", second.Segments[0].Aircraft)
	}

	// 覆盖集合里的机场码来自上游。
	if len(res.DepAirports) != 2 || len(res.ArrAirports) != 2 {
		t.Errorf("机场集合 = %v / %v，期望各 2 条", res.DepAirports, res.ArrAirports)
	}
}

// TestQunarList_UpstreamCodeMapping 覆盖上游码 → errorType 映射（缺口报告 §2.5）。
//
// 关键三条：① 风控优先（code=7 / 10004 ⇒ ChallengeRequired，**不得**是 CredentialExpired）；
// ② code=-1 是签名失败（ChannelUnavailable），**不得**当「无数据」；
// ③ code=8 ⇒ CredentialExpired。
func TestQunarList_UpstreamCodeMapping(t *testing.T) {
	dir := secureTempDir(t)
	path := writeCredential(t, dir, sessionCookies())

	cases := []struct {
		name      string
		payload   string
		wantType  string
		wantClass string
	}{
		{"风控：code=7", `{"code":7,"ret":false,"msg":"需要滑块"}`, "ChallengeRequired", "risk_control"},
		{"风控：bstatus.code=10004", `{"code":0,"bstatus":{"code":10004}}`, "ChallengeRequired", "risk_control"},
		{"风控优先：code=8 且 bstatus=10004", `{"code":8,"bstatus":{"code":10004}}`, "ChallengeRequired", "risk_control"},
		{"登录态失效：code=8", `{"code":8,"ret":false,"msg":"去登录"}`, "CredentialExpired", "credential_invalid"},
		{"签名失败：code=-1", `{"code":-1,"ret":false}`, "ChannelUnavailable", "upstream"},
		{"签名失败：bstatus.code=1999", `{"code":0,"bstatus":{"code":1999}}`, "ChannelUnavailable", "upstream"},
		{"网关参数错误：bstatus.code=-50", `{"code":0,"bstatus":{"code":-50}}`, "ChannelUnavailable", "upstream"},
		{"登录页 HTML", "<!DOCTYPE html><html><body>请登录</body></html>", "CredentialExpired", "credential_invalid"},
		{"结构变更：不是 JSON", "<not-json>", "ChannelUnavailable", "parse"},
		{"未预期的业务码", `{"code":42}`, "ChannelUnavailable", "upstream"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			fake := &fakeSidecar{searchOutput: searchOutput{Status: 200, BodyText: tc.payload}}
			adapter := New(Options{
				CredentialPath: path,
				Sidecar:        fake,
				Mode:           ModeSidecarSearch,
			})
			_, err := adapter.Query(context.Background(), price.QueryRequest{
				Dep: "北京", Arr: "上海", Dates: []string{"2026-12-20"},
			})
			if err == nil {
				t.Fatal("应当返回渠道级错误")
			}
			if errors.Is(err, apperr.ErrNoData) {
				t.Fatalf("上游错误码**不得**被当成「无数据」：%v", err)
			}
			if got := apperr.KindCode(err); got != tc.wantType {
				t.Errorf("errorType = %q，期望 %q（错误：%v）", got, tc.wantType, err)
			}
			if got := apperr.ClassOf(err); got != tc.wantClass {
				t.Errorf("class = %q，期望 %q", got, tc.wantClass)
			}
		})
	}
}

// TestQunarList_SidecarNotReady：sidecar 未就绪 / 超时 ⇒ ChannelUnavailable。
func TestQunarList_SidecarNotReady(t *testing.T) {
	dir := secureTempDir(t)
	path := writeCredential(t, dir, sessionCookies())
	fake := &fakeSidecar{err: errors.New("sidecar 未就绪：启动失败")}
	adapter := New(Options{CredentialPath: path, Sidecar: fake})
	_, err := adapter.Query(context.Background(), price.QueryRequest{
		Dep: "北京", Arr: "上海", Dates: []string{"2026-12-20"},
	})
	if err == nil {
		t.Fatal("sidecar 失败时应当返回渠道级错误")
	}
	if got := apperr.KindCode(err); got != "ChannelUnavailable" {
		t.Errorf("errorType = %q，期望 ChannelUnavailable", got)
	}
}

// TestQunarList_NoPlaintextInErrors：错误文案里不得出现 cookie 的明文。
//
// 签名阶段失败时签名**还没算出来**（sidecar 无从泄露）⇒ 这一档只需挡住会话 cookie。
func TestQunarList_NoPlaintextInErrors(t *testing.T) {
	dir := secureTempDir(t)
	path := writeCredential(t, dir, sessionCookies())
	fake := &fakeSidecar{err: errors.New("sidecar 报错：上游返回了 FAKE-JSESSIONID-VALUE")}
	adapter := New(Options{CredentialPath: path, Sidecar: fake})
	_, err := adapter.Query(context.Background(), price.QueryRequest{
		Dep: "北京", Arr: "上海", Dates: []string{"2026-12-20"},
	})
	if err == nil {
		t.Fatal("应当返回错误")
	}
	text := err.Error()
	if strings.Contains(text, "FAKE-JSESSIONID-VALUE") {
		t.Errorf("错误文案里出现了凭证明文：%s", text)
	}
}

// TestQunarList_NoPlaintextInPostErrors：签名之后的失败（Bella / pre / token 已知）
// 同样不得带明文。
func TestQunarList_NoPlaintextInPostErrors(t *testing.T) {
	dir := secureTempDir(t)
	path := writeCredential(t, dir, sessionCookies())
	fake := &fakeSidecar{signOutput: signOutput{
		Bella:   "FAKE-BELLA-VALUE",
		Headers: map[string]string{"pre": "FAKE-PRE-VALUE"},
	}}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadGateway)
		_, _ = w.Write([]byte("upstream says: FAKE-BELLA-VALUE / FAKE-PRE-VALUE"))
	}))
	defer srv.Close()

	adapter := New(Options{
		CredentialPath: path,
		Sidecar:        fake,
		Endpoint:       srv.URL,
	})
	_, err := adapter.Query(context.Background(), price.QueryRequest{
		Dep: "北京", Arr: "上海", Dates: []string{"2026-12-20"},
	})
	if err == nil {
		t.Fatal("应当返回错误")
	}
	text := err.Error()
	for _, secret := range []string{"FAKE-BELLA-VALUE", "FAKE-PRE-VALUE"} {
		if strings.Contains(text, secret) {
			t.Errorf("错误文案里出现了签名明文 %q：%s", secret, text)
		}
	}
}

// TestQunarList_SidecarSearchMode：sidecar 自己发请求的路径（浏览器侧会话）也走同一套解析。
func TestQunarList_SidecarSearchMode(t *testing.T) {
	dir := secureTempDir(t)
	path := writeCredential(t, dir, sessionCookies())
	fake := &fakeSidecar{searchOutput: searchOutput{Status: 200, BodyText: fixtureBody(t)}}
	adapter := New(Options{
		CredentialPath: path,
		Sidecar:        fake,
		Mode:           ModeSidecarSearch,
	})
	res, err := adapter.Query(context.Background(), price.QueryRequest{
		Dep: "北京", Arr: "上海", Dates: []string{"2026-12-20"},
	})
	if err != nil {
		t.Fatalf("search 模式不应报错：%v", err)
	}
	if len(res.Quotes) != 2 {
		t.Fatalf("报价条数 = %d，期望 2", len(res.Quotes))
	}
	if fake.searchCalls != 1 || fake.signCalls != 0 {
		t.Errorf("search 模式应只调 search，实际 sign=%d search=%d", fake.signCalls, fake.searchCalls)
	}
	// 输入载荷里带上了 cookie（**同一个凭证面**：第 1 期的凭证加载器）。
	if len(fake.lastInput.Cookies) != 2 {
		t.Errorf("输入载荷应带 2 条 cookie，实际 %d", len(fake.lastInput.Cookies))
	}
}
