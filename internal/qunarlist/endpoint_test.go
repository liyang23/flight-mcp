package qunarlist

// 本文件是端点白名单的离线用例：Options.Endpoint 只允许回环地址（离线测试用），
// 指向别的域名会被忽略 ⇒ 生产永远只走硬编码上游常量（没有「指到任意主机」的面）。

import "testing"

// TestEndpointOnlyLoopback：非回环地址被忽略，回环地址保留。
func TestEndpointOnlyLoopback(t *testing.T) {
	cases := []struct {
		name string
		in   string
		want string
	}{
		{"空地址走硬编码上游", "", InnerListURL},
		{"回环地址保留", "http://127.0.0.1:38081/list", "http://127.0.0.1:38081/list"},
		{"localhost 保留", "http://localhost:38081/list", "http://localhost:38081/list"},
		{"非回环地址被忽略", "https://evil.example.com/list", InnerListURL},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			a := New(Options{Endpoint: tc.in})
			if got := a.endpoint(); got != tc.want {
				t.Errorf("endpoint = %q，期望 %q", got, tc.want)
			}
		})
	}
}
