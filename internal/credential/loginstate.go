// 本文件是「去哪儿**登录态标志** cookie」的唯一 owner。
//
// # 为什么要有这个概念
//
// 真机实测给出的三组 cookie 名单（**只记名字，不记值**）：
//
//	匿名态（docs/item23-live-verify-round2-report.md §5.3）
//	  = QN1 / QN300 / QN99（3 条，域 .qunar.com）—— **一条标志都没有**
//
//	真登录成功（docs/handoff-item23-live-verify-round4-report.md §5.1 / §5.2；
//	第三轮 docs/handoff-item23-live-verify-round3-report.md §226 同形）
//	  = .qunar.com 上 26 条，其中**标志 8 条齐备**：
//	    _s / _t / _v / _q / _i / _vi / csrfToken / fid
//
//	登录失败（上游回 code=8）的旧凭证
//	  （docs/item23-live-verify-round2-report.md §6.1）
//	  = 标志 8 条**一条都没有**（它只有 QN1/QN48/QN300/QN601/QN668/
//	    ctt_june/ctf_june/cs_june/quinn 等追踪类 cookie）
//
// ⇒ **这 8 条是「去哪儿真登录态」的唯一可靠标志**：真会话 8/8 齐备，
// 匿名态与失败态 0 条。⇒ 判「登录成功」必须锚在它们身上。
//
// # 为什么不能用 `_gc_usr_id_*` / `_gc_s_*`
//
// 那两个前缀是**外域华住**（`m.huazhu.com` / `mpassport.huazhu.com`）的
// 登录态标志（round2 §6.1 第 18/19 条明写域是 `m.huazhu.com`）——
// **真去哪儿会话里一条都没有** ⇒ 拿它当判据 ⇒ 真成功被判失败。
//
// # 为什么不能只看 `JSESSIONID`
//
// `JSESSIONID` 在真会话里落在 `user.qunar.com` / `passport.qunar.com` /
// `rmcsdf.qunar.com`（round4 §5.3）——**兄弟子域**，既不覆盖列表页 host，
// 也不是登录态本身；而**匿名**访问 passport.qunar.com 就会带一条**匿名**
// `JSESSIONID`（docs/item23-live-upstream-report.md §2.2）⇒ 只看它（或只看
// 「域落在去哪儿域区内」）会把匿名会话判成登录成功（**假成功**）。
//
// ⇒ 标志 cookie 必须**齐备**，且每条的域都**覆盖列表页 host**
// （`DomainCoversHost`）—— 与 internal/qunarlist 注入列表请求用的是**同一套**
// 域口径：盖不到列表页 host 的 cookie，上游根本收不到。
package credential

// QunarLoginStateCookieNames 是去哪儿**登录态标志** cookie 的名字家族（8 条）。
//
// 真登录会话里这 8 条**齐备**且都在 `.qunar.com`（真机实测 8/8，
// 见本文件头）。上游认的也是这批标志（round4 §5.3：只送这 8 条就能
// 让上游回 `code=0`；`JSESSIONID` 压根不出现在出站头里）。
//
// ⚠️ 这是一条**家族**判据（要齐备），不是「有其中一条就算」——
// 匿名态若偶然种上其中一条（例如通用的 `_q`），「齐备」仍能挡住。
var QunarLoginStateCookieNames = []string{
	"_s", "_t", "_v", "_q", "_i", "_vi", "csrfToken", "fid",
}

// HasQunarLoginState 判断 cookie 名单里有没有**去哪儿登录态**。
//
// 判据（两条**都要**满足）：
//
//  1. 标志家族 QunarLoginStateCookieNames **齐备**（每一条都在名单里）；
//  2. 每一条标志 cookie 的域都**覆盖 host**（`DomainCoversHost`）——
//     盖不到列表页 host 的标志，上游收不到，等于没有。
//
// host 传列表页 host（`m.flight.qunar.com`）⇒ 只认会**真被发往列表请求**的标志。
//
// ⚠️ **只看 cookie 名、不看域**是本判据曾经出错的两个方向之一（见本文件头）。
func HasQunarLoginState(cookies []CookiePair, host string) bool {
	if host == "" {
		return false
	}
	have := make(map[string]bool, len(QunarLoginStateCookieNames))
	for _, ck := range cookies {
		if !DomainCoversHost(ck.Domain, host) {
			continue
		}
		have[ck.Name] = true
	}
	for _, name := range QunarLoginStateCookieNames {
		if !have[name] {
			return false
		}
	}
	return true
}
