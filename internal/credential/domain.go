// 本文件是「cookie 的域判定」的唯一 owner。
//
// # 为什么必须按域判定
//
// 真机实测（docs/item23-live-verify-round2-report.md §1.3 / §6.1）：去哪儿登录
// 过程中，**外域 passport**（`mpassport.huazhu.com` / `m.huazhu.com` /
// `.huazhu.com`）也会带一条**同名**的 `JSESSIONID`；登录态标志 cookie
// （`_gc_usr_id_*` / `_gc_s_*`）同样落在外域。
//
// 只按 cookie **名**判定 ⇒ 外域的 `JSESSIONID` 一出现就把「登录成功」判掉
// （**假成功**），而凭证里其实**没有一条去哪儿域的会话 cookie** ⇒ 上游回
// `code=8`（要求登录或登录态已失效）。
//
// ⇒ 会话 cookie 与登录态标志 cookie **一律按域判定**：必须落在**去哪儿域区**
// （`qunar.com` 或其子域）内才算数。
//
// # 为什么放在这里
//
// `internal/credential` 是 `CookiePair.Domain` 的 owner，也是 `internal/cdp`
// （登录成功判据）与 `internal/qunarlist`（列表页注入集合）**双方都已经在
// 依赖**的包 ⇒ 域判定口径放这里，三处共用同一套函数，不各写一套。
package credential

import "strings"

// QunarRootDomain 是去哪儿域区的根域。
//
// 域区 = 该根域**本身 + 它的全部子域**（`.qunar.com` / `user.qunar.com` /
// `flight.qunar.com` / `m.flight.qunar.com` / `.log.flight.qunar.com` …）。
const QunarRootDomain = "qunar.com"

// DomainCoversHost 判断 cookie 的域是否覆盖 host（host 本身，或 host 的父域）。
//
// 前导点（".qunar.com"）按父域处理：cookie 域带不带点，浏览器都按父域下发。
// 方向是「cookie 的域 ⊇ host」—— cookie 能带上这个 host。
//
// 判据在等待窗口内**一直不满足**时，调用方必须**如实失败**，不得放宽成
// 「只看 cookie 名」（那正是外域 passport cookie 造成假成功的入口）。
func DomainCoversHost(domain, host string) bool {
	d := strings.ToLower(strings.TrimPrefix(strings.TrimSpace(domain), "."))
	h := strings.ToLower(strings.TrimSpace(host))
	if d == "" || h == "" {
		return false
	}
	return d == h || strings.HasSuffix(h, "."+d)
}

// DomainInScope 判断 cookie 的域是否落在 scope 域区内（scope 本身**或其子域**）。
//
// 方向与 DomainCoversHost **相反**：这里问「cookie 的域是不是 scope 域区的
// 一员」（`user.qunar.com` ∈ `qunar.com` 域区），而不是「cookie 的域能不能
// 带上 scope」。
//
// **域为空 ⇒ 不在任何一个域区**（域未知就是域未知，不能靠猜）。
func DomainInScope(domain, scope string) bool {
	d := strings.ToLower(strings.TrimPrefix(strings.TrimSpace(domain), "."))
	s := strings.ToLower(strings.TrimSpace(scope))
	if d == "" || s == "" {
		return false
	}
	return d == s || strings.HasSuffix(d, "."+s)
}
