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
// 覆盖关系由 **internal/credential 的 `DomainCoversHost`** 判定 —— 与
// internal/credential、internal/cdp **共用同一套域判定口径**，不各写一套。
//
// # 空域 cookie 不注入
//
// 「Domain 为空 ⇒ 按列表页 URL 兜底作用域」这条兜底**已取消**：域未知的 cookie
// 可能是**别的域**的会话（跨域 cookie 冒充去哪儿域会话的入口），按列表页 URL
// 兜底等于把它当成去哪儿域的 cookie 注入浏览器上下文。
// 真机实测：凭证里 25 条 cookie **全部带非空域**，但「空域 ⇒ 兜底」这条分支
// 在别的凭证上仍是实打实的跨域入口（docs/item23-live-verify-round2-report.md §6.1）。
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
//   - Domain 为空 ⇒ **不注入**（域未知就是域未知：可能是跨域 cookie，
//     兜底成列表页作用域就是让跨域 cookie 冒充去哪儿域会话）；
//   - Domain 非空 ⇒ 必须覆盖 listPageHost（本身或其父域），否则不注入
//     （免得把别的域的凭证带进列表页上下文）。
//
// 覆盖关系用 internal/credential.DomainCoversHost 判定 —— 与 internal/credential、
// internal/cdp **共用同一套域判定口径**。
//
// 注入集合来自 signInput.Cookies 的**同一个凭证面**（第 1 期的凭证加载器）。
func scopedSignCookies(cookies []credential.CookiePair) []signCookie {
	out := make([]signCookie, 0, len(cookies))
	for _, c := range cookies {
		if c.Name == "" {
			continue
		}
		domain := strings.TrimSpace(c.Domain)
		if domain == "" {
			// 域为空 ⇒ 不注入（空域兜底已取消，见文件头注释）。
			continue
		}
		if !credential.DomainCoversHost(domain, listPageHost) {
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
