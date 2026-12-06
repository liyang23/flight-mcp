package qunarlist

// 本文件是解析层的离线用例：响应形态判定、字段归一化、时长与经停的解析。

import (
	"errors"
	"testing"

	"flight-mcp/internal/apperr"
)

// TestParseResponse_HTMLLoginPage：登录态失效时上游下发登录页 HTML ⇒ 登录态失效。
func TestParseResponse_HTMLLoginPage(t *testing.T) {
	raw := []byte("<!DOCTYPE html><html><head><title>登录</title></head><body>请登录</body></html>")
	_, err := parseResponse(raw)
	if err == nil {
		t.Fatal("登录页 HTML 应当报错")
	}
	if !errors.Is(err, apperr.ErrAuthRequired) {
		t.Fatalf("错误应是 apperr.ErrAuthRequired，实际：%v", err)
	}
	if got := apperr.KindCode(err); got != "CredentialExpired" {
		t.Errorf("errorType = %q，期望 CredentialExpired", got)
	}
}

// TestParseResponse_BrokenJSON：不是 JSON ⇒ 上游结构变更（**不得**静默返回空）。
func TestParseResponse_BrokenJSON(t *testing.T) {
	_, err := parseResponse([]byte("<not-json>"))
	if err == nil {
		t.Fatal("非法 JSON 应当报错")
	}
	if !errors.Is(err, apperr.ErrUpstreamChanged) {
		t.Fatalf("错误应是 apperr.ErrUpstreamChanged，实际：%v", err)
	}
	if got := apperr.KindCode(err); got != "ChannelUnavailable" {
		t.Errorf("errorType = %q，期望 ChannelUnavailable", got)
	}
}

// TestParseResponse_EmptyBody：空响应 ⇒ 结构变更。
func TestParseResponse_EmptyBody(t *testing.T) {
	if _, err := parseResponse([]byte("   ")); err == nil {
		t.Fatal("空响应应当报错")
	}
}

// TestParseResponse_NoFlights：渠道正常但这一程没航班 ⇒ 空列表、**不是**错误。
func TestParseResponse_NoFlights(t *testing.T) {
	flights, err := parseResponse([]byte(`{"code":0,"ret":true,"data":{"flights":[]}}`))
	if err != nil {
		t.Fatalf("没有航班不是错误：%v", err)
	}
	if len(flights) != 0 {
		t.Errorf("航班数 = %d，期望 0", len(flights))
	}
}

// TestParseResponse_NormalizeFallback：字段名有多套时按 fallback 顺序取。
func TestParseResponse_NormalizeFallback(t *testing.T) {
	raw := []byte(`{"code":0,"ret":true,"data":{"flights":[
		{"flightCode":"MU1","depAirportName":"北京首都","planeType":"737","price":100},
		{"flightNo":"CA2","depAirport":"PEK","aircraft":"320","price":200}
	]}}`)
	flights, err := parseResponse(raw)
	if err != nil {
		t.Fatalf("不应报错：%v", err)
	}
	if len(flights) != 2 {
		t.Fatalf("航班数 = %d，期望 2", len(flights))
	}
	if flights[0].FlightNo != "MU1" || flights[0].DepAirport != "北京首都" || flights[0].Aircraft != "737" {
		t.Errorf("第一条归一化不对：%+v", flights[0])
	}
	if flights[1].FlightNo != "CA2" || flights[1].DepAirport != "PEK" || flights[1].Aircraft != "320" {
		t.Errorf("第二条（fallback 字段）归一化不对：%+v", flights[1])
	}
	if flights[0].Price != 100 || flights[1].Price != 200 {
		t.Errorf("价格归一化不对：%d / %d", flights[0].Price, flights[1].Price)
	}
}

// TestParseDurationMinutes：时长解析的各种写法。
func TestParseDurationMinutes(t *testing.T) {
	cases := []struct {
		in   string
		want *int
	}{
		{"2h20m", ptr(140)},
		{"2小时20分", ptr(140)},
		{"80分钟", ptr(80)},
		{"80", ptr(80)},
		{"1h", ptr(60)},
		{"", nil},
		{"未知", nil},
		{"0", nil},
	}
	for _, tc := range cases {
		got := parseDurationMinutes(tc.in)
		switch {
		case tc.want == nil && got != nil:
			t.Errorf("parseDurationMinutes(%q) = %d，期望 nil", tc.in, *got)
		case tc.want != nil && got == nil:
			t.Errorf("parseDurationMinutes(%q) = nil，期望 %d", tc.in, *tc.want)
		case tc.want != nil && got != nil && *got != *tc.want:
			t.Errorf("parseDurationMinutes(%q) = %d，期望 %d", tc.in, *got, *tc.want)
		}
	}
}

// TestParseStops：经停次数解析；解析不出按 0（该字段没有「未知」表示位）。
func TestParseStops(t *testing.T) {
	cases := map[string]int{"0": 0, "1": 1, " 2 ": 2, "": 0, "未知": 0, "-1": 0}
	for in, want := range cases {
		if got := parseStops(in); got != want {
			t.Errorf("parseStops(%q) = %d，期望 %d", in, got, want)
		}
	}
}

// ptr 造一个 int 指针（测试用）。
func ptr(v int) *int { return &v }
