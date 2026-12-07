// 本文件是「采集会话 = 发请求会话」这条约束在 Go 侧的落点：
// 凭证 cookie 的作用域判定与**注入集合**的挑选。
//
// # 域判定口径
//
// **沿用凭证面记录的 Domain**：internal/credential 把 cookie 连同它的域一起带出来
// （CookiePair.Domain），这里**不另立一套域清单**，只做「覆盖关系」判断 ——
// cookie 的域必须覆盖列表页 host（host 本身或其父域），才允许注入浏览器上下文。
//
// 判据与 internal/httpx 的 host 白名单同形（host 本身或其子域），方向相反：
// httpx 问「这个 host 能不能被访问」，这里问「这个 cookie 的域能不能带上这个 host」。
//
// # 明文纪律（C-3 / C-4）
//
// cookie 值只在内存与 0600 载荷文件之间流动；日志 / 错误文案 / 报告里只允许 cookie 名字。
package qunarlist

import (
	"strings"

	"flight-mcp/internal/credential"
)

// listPageHost 是列表页的 host（cookie 作用域的判据）。
//
// 与 ListPageURL 同源：列表页开在 m 站（PC 站已 302 首页、无签名 SDK）。
const listPageHost = "m.flight.qunar.com"

// scopedSignCookies 挑出**作用域覆盖列表页**的 cookie（用于注入浏览器上下文）。
//
// 判据：
//   - Domain 为空 ⇒ 域未知，按列表页 URL 兜底作用域（sidecar 侧负责）；
//   - Domain 非空 ⇒ 必须覆盖 listPageHost（本身或其父域），否则不注入
//     （免得把别的域的凭证带进列表页上下文）。
//
// 注入集合来自 signInput.Cookies 的**同一个凭证面**（第 1 期的凭证加载器）。
func scopedSignCookies(cookies []credential.CookiePair) []signCookie {
	out := make([]signCookie, 0, len(cookies))
	for _, c := range cookies {
		if c.Name == "" {
			continue
		}
		domain := strings.TrimSpace(c.Domain)
		if domain != "" && !domainCoversHost(domain, listPageHost) {
			continue
		}
		out = append(out, signCookie{
			Name:   c.Name,
			Value:  c.Value,
			Domain: domain,
			Path:   c.Path,
		})
	}
	return out
}

// domainCoversHost 判断 cookie 的域是否覆盖 host（host 本身，或 host 的父域）。
//
// 前导点（".qunar.com"）按父域处理：cookie 域带不带点，浏览器都按父域下发。
func domainCoversHost(domain, host string) bool {
	d := strings.ToLower(strings.TrimPrefix(strings.TrimSpace(domain), "."))
	h := strings.ToLower(strings.TrimSpace(host))
	if d == "" || h == "" {
		return false
	}
	return d == h || strings.HasSuffix(h, "."+d)
}
