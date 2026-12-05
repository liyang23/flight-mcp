package redact_test

import (
	"fmt"
	"net/http"
	"strings"
	"testing"

	"flight-mcp/internal/redact"
)

// newRedactor 返回默认配置的脱敏器。
func newRedactor() *redact.Redactor {
	return redact.New(redact.DefaultOptions())
}

// TestHeaderWholeRedacted Cookie / Set-Cookie / Authorization 整体替换成 <redacted>。
func TestHeaderWholeRedacted(t *testing.T) {
	r := newRedactor()
	for _, key := range []string{"Cookie", "cookie", "Set-Cookie", "set-cookie", "Authorization", "authorization"} {
		got := r.Header(key, "JSESSIONID=0123456789ABCDEF; QN1=abcdef")
		if got != "<redacted>" {
			t.Errorf("%s 头应整体替换，得到 %q", key, got)
		}
		if strings.Contains(got, "JSESSIONID") || strings.Contains(got, "0123456789") {
			t.Errorf("%s 头仍有明文：%q", key, got)
		}
	}
}

// TestHeaderKeepsOrdinary 普通头原样返回。
func TestHeaderKeepsOrdinary(t *testing.T) {
	r := newRedactor()
	got := r.Header("User-Agent", "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7)")
	if !strings.HasPrefix(got, "Mozilla/5.0") {
		t.Errorf("普通头不应被改动，得到 %q", got)
	}
}

// TestHeadersMap 整组头脱敏。
func TestHeadersMap(t *testing.T) {
	r := newRedactor()
	h := http.Header{}
	h.Set("Cookie", "JSESSIONID=SENTINEL_FAKE_JSESSIONID_VALUE")
	h.Set("Authorization", "Bearer SENTINEL_FAKE_BEARER_TOKEN")
	h.Set("Bella", "9f2a1c88deadbeef")
	h.Set("User-Agent", "Mozilla/5.0")

	got := r.Headers(h)
	if got["Cookie"] != "<redacted>" {
		t.Errorf("Cookie 应整体替换，得到 %q", got["Cookie"])
	}
	if got["Authorization"] != "<redacted>" {
		t.Errorf("Authorization 应整体替换，得到 %q", got["Authorization"])
	}
	if strings.Contains(got["Bella"], "deadbeef") {
		t.Errorf("Bella 头应被截断，得到 %q", got["Bella"])
	}
	if !strings.Contains(got["Bella"], "(len=16)") {
		t.Errorf("Bella 头应带长度，得到 %q", got["Bella"])
	}
	if got["User-Agent"] != "Mozilla/5.0" {
		t.Errorf("普通头不应被改动，得到 %q", got["User-Agent"])
	}
}

// TestCookieValue cookie 值只留名字、长度与 8 位指纹，不含明文。
func TestCookieValue(t *testing.T) {
	r := newRedactor()
	const secret = "0123456789ABCDEF0123456789ABCDEF"
	got := r.CookieValue("JSESSIONID", secret)

	if strings.Contains(got, secret) {
		t.Fatalf("cookie 值不应含明文：%q", got)
	}
	if !strings.HasPrefix(got, "JSESSIONID(") {
		t.Errorf("应保留 cookie 名：%q", got)
	}
	if !strings.Contains(got, "len=32") {
		t.Errorf("应给出长度：%q", got)
	}
	if !strings.Contains(got, "fp="+redact.Fingerprint(secret)) {
		t.Errorf("应给出指纹：%q", got)
	}
	if !strings.Contains(got, "fp=ab12cd34") && redact.Fingerprint(secret) != "ab12cd34" {
		t.Logf("指纹为 %s（非固定值，正常）", redact.Fingerprint(secret))
	}
}

// TestSignatureHeader 签名类头被截断：只留前缀 + 长度。
func TestSignatureHeader(t *testing.T) {
	r := newRedactor()
	for _, key := range []string{"Bella", "pre", "piccolo", "shirley"} {
		const secret = "9f2a1c88deadbeef0123456789abcdef"
		got := r.Header(key, secret)
		if strings.Contains(got, "deadbeef") {
			t.Errorf("%s 头不应含完整明文：%q", key, got)
		}
		if !strings.HasPrefix(got, "9f2a1c88") {
			t.Errorf("%s 头应保留前缀：%q", key, got)
		}
		if !strings.Contains(got, "(len=32)") {
			t.Errorf("%s 头应带长度：%q", key, got)
		}
	}
}

// TestSignatureInURLQuery 签名类参数出现在 URL query 时也要处理。
func TestSignatureInURLQuery(t *testing.T) {
	r := newRedactor()
	const secret = "9f2a1c88deadbeef0123456789abcdef"
	got := r.URL("https://m.flight.qunar.com/flight/api/touchInnerList?pre=" + secret + "&depCity=PEK")
	if strings.Contains(got, "deadbeef") {
		t.Errorf("URL 里的 pre 不应含完整明文：%q", got)
	}
	if !strings.Contains(got, "depCity=PEK") {
		t.Errorf("非敏感参数应保留：%q", got)
	}
}

// TestURLWholeRedactedKeys token / key / sig / cookie 整键替换。
func TestURLWholeRedactedKeys(t *testing.T) {
	r := newRedactor()
	raw := "https://m.flight.qunar.com/touch/api/suggest?queryWord=北京&token=SENTINEL_FAKE_TOKEN" +
		"&key=SENTINEL_FAKE_KEY&sig=SENTINEL_FAKE_SIG&cookie=SENTINEL_FAKE_COOKIE&depCity=PEK"
	got := r.URL(raw)

	if strings.Contains(got, "SENTINEL_FAKE") {
		t.Fatalf("URL 敏感参数仍有明文：%q", got)
	}
	for _, want := range []string{"token=<redacted>", "key=<redacted>", "sig=<redacted>", "cookie=<redacted>"} {
		if !strings.Contains(got, want) {
			t.Errorf("应含 %q：%q", want, got)
		}
	}
	if !strings.Contains(got, "queryWord=北京") || !strings.Contains(got, "depCity=PEK") {
		t.Errorf("非敏感参数应保留：%q", got)
	}
}

// TestURLBellaWholeRedacted Bella 在 URL query 里按敏感键整键替换。
func TestURLBellaWholeRedacted(t *testing.T) {
	r := newRedactor()
	got := r.URL("https://m.flight.qunar.com/x?Bella=9f2a1c88deadbeef&pre=7d1e0a93cafebabe")
	if strings.Contains(got, "deadbeef") || strings.Contains(got, "cafebabe") {
		t.Fatalf("URL 里的 Bella/pre 不应含明文：%q", got)
	}
	if !strings.Contains(got, "Bella=<redacted>") || !strings.Contains(got, "pre=<redacted>") {
		t.Errorf("Bella/pre 应整键替换：%q", got)
	}
}

// TestURLPiccoloShirleyTruncated piccolo / shirley 不在整键替换清单里，按签名规则截断。
func TestURLPiccoloShirleyTruncated(t *testing.T) {
	r := newRedactor()
	const secret = "3063##a1b2c3d4e5f6a1b2c3d4e5f6"
	got := r.URL("https://m.flight.qunar.com/x?piccolo=" + secret + "&shirley=9f2a1c88deadbeef")
	if strings.Contains(got, "deadbeef") || strings.Contains(got, "a1b2c3d4e5f6") {
		t.Fatalf("URL 里的 piccolo/shirley 不应含明文：%q", got)
	}
	if !strings.Contains(got, "(len=30)") || !strings.Contains(got, "(len=16)") {
		t.Errorf("piccolo/shirley 应按签名规则截断：%q", got)
	}
}

// TestBodyRedactsBeforeTruncating 响应体先脱敏再截断到 2048。
func TestBodyRedactsBeforeTruncating(t *testing.T) {
	r := newRedactor()
	body := []byte(`{"cookie":"JSESSIONID=SENTINEL_FAKE_SECRET_0123456789","data":"` + strings.Repeat("A", 5000) + `"}`)
	got := r.Body(body)

	if strings.Contains(got, "SENTINEL_FAKE_SECRET") {
		t.Fatalf("响应体仍有明文：%q", got[:min(len(got), 300)])
	}
	if len(got) > 2048 {
		t.Errorf("截断后长度应不超过 2048，得到 %d", len(got))
	}
	if !strings.Contains(got, "(truncated, total=") {
		t.Errorf("应带截断标记：%q", got[len(got)-40:])
	}
	if !strings.Contains(got, fmt.Sprintf("total=%dB", len(body))) {
		t.Errorf("截断标记应给出原始长度 %dB：%q", len(body), got[len(got)-40:])
	}
}

// TestBodyKeepsShortBody 短响应体脱敏后原样返回。
func TestBodyKeepsShortBody(t *testing.T) {
	r := newRedactor()
	body := []byte(`{"flightCode":"PEK_HGH_2026-12-21","price":"310"}`)
	got := r.Body(body)
	if got != string(body) {
		t.Errorf("不含敏感信息的响应体应原样返回，得到 %q", got)
	}
}

// TestHTMLOnlyHead HTML 登录页只留长度 + 前 200 字符。
func TestHTMLOnlyHead(t *testing.T) {
	r := newRedactor()
	html := []byte("<!DOCTYPE html><html><body>JSESSIONID=SENTINEL_FAKE_SECRET" + strings.Repeat("x", 800) + "TAILMARKER</body></html>")
	got := r.HTML(html)

	if !strings.HasPrefix(got, "login page html (") {
		t.Errorf("应输出长度前缀：%q", got[:min(len(got), 60)])
	}
	if !strings.Contains(got, fmt.Sprintf("(%dB)", len(html))) {
		t.Errorf("应给出原始长度：%q", got[:min(len(got), 60)])
	}
	if !strings.Contains(got, "<!DOCTYPE html>") {
		t.Errorf("应保留前 200 字符：%q", got)
	}
	if strings.Contains(got, "TAILMARKER") {
		t.Errorf("不应保留 200 字符之后的内容：%q", got)
	}
	if strings.Contains(got, "SENTINEL_FAKE_SECRET") {
		t.Errorf("HTML 里的凭证必须脱敏：%q", got)
	}
}

// TestOptionsHonored Options 里的上限生效；未设置的项回落默认值。
func TestOptionsHonored(t *testing.T) {
	r := redact.New(redact.Options{MaxBodyBytes: 64})
	got := r.Body([]byte(strings.Repeat("A", 500)))
	if len(got) > 64 {
		t.Errorf("自定义上限应生效，得到 %d 字节", len(got))
	}
	if !strings.Contains(got, "(truncated, total=500B)") {
		t.Errorf("应带截断标记：%q", got)
	}

	defaults := redact.New(redact.Options{})
	if got := defaults.Body([]byte(strings.Repeat("A", 5000))); len(got) > 2048 {
		t.Errorf("未设置上限时应回落默认 2048，得到 %d 字节", len(got))
	}
	html := defaults.HTML([]byte(strings.Repeat("B", 1000)))
	if !strings.Contains(html, "(1000B)") {
		t.Errorf("未设置上限时应回落默认 200 字符：%q", html)
	}
}

// TestFingerprint 指纹长度 8 且稳定。
func TestFingerprint(t *testing.T) {
	const secret = "0123456789ABCDEF0123456789ABCDEF"
	got := redact.Fingerprint(secret)
	if len(got) != redact.FingerprintLength {
		t.Errorf("指纹长度应为 %d，得到 %d（%q）", redact.FingerprintLength, len(got), got)
	}
	if got != redact.Fingerprint(secret) {
		t.Error("指纹必须稳定")
	}
	if got == redact.Fingerprint(secret+"X") {
		t.Error("不同原文的指纹应不同")
	}
	if strings.Contains(got, secret) {
		t.Errorf("指纹不应含明文：%q", got)
	}
}
