package mcpserver

// 本文件是**聚合层**：多渠道并发查询 → 汇总报价 → 排序 → 填覆盖集合 → 翻译错误。
//
// 口径纪律：
//
//   - 价格口径（kind / priceBasis / comparable / note）一律取 internal/price 的
//     唯一常量表，本层不重写（PRD §3.2）；
//   - 渠道集合与「是否全部失败」一律走 internal/coverage，本层不自己拼集合
//     （PRD §4.1 的三条不变式由 coverage.Validate 保证）；
//   - 错误分类一律走 internal/apperr（KindCode 决定对外 errorType，
//     ClassOf 只进诊断字段 class）。
//
// 整体超时（工具级 15 秒墙钟耗尽）是**聚合层唯一的产出点**
// （边界清单第 26 行 + 实现约束 3）：判定只看聚合层自己的 ctx 状态
// （context.DeadlineExceeded），**不从渠道错误反推**；构造时必须显式带
// apperr.ClassTimeout（误写成 ClassNetwork 会让内部 kind 与渠道级同值）。
//
// 超时判据（PRD §7.1 矩阵行 + 李阳 2026-12-06 裁定，见台账 §6.8 第 5 条）：
//
//	① Timeout 只在「15 秒墙钟耗尽 **且未取得任何渠道结论**」时出现
//	   （既无成功、也无失败结论）⇒ ok=false、四集合全空；
//	② 已取得渠道结论但没有成功渠道 ⇒ AllChannelsUnavailable（**不是** Timeout）；
//	③ 已有成功渠道 ⇒ ok=true 返回部分结果，**不得**用 Timeout 覆盖已有结果。
//
// 「渠道结论」= 渠道**完成**了并给出了结果（成功，或失败但不是被整体预算掐断）。
// 被整体预算掐断的渠道是「**未完成**」：它没给出结论（不算成功也不算失败结论），
// 但仍按渠道级失败进 coverage.channelsFailed（边界清单第 26 行注：
// 「未完成渠道按渠道级失败进 channelsFailed，cause=整体预算耗尽」）。

import (
	"context"
	"errors"
	"strings"
	"sync"
	"time"

	"flight-mcp/internal/apperr"
	"flight-mcp/internal/channel"
	"flight-mcp/internal/channelid"
	"flight-mcp/internal/coverage"
	"flight-mcp/internal/credential"
	"flight-mcp/internal/price"
)

const (
	// toolBudget 是工具级墙钟预算（PRD §7.2：任一工具的整体墙钟不超过 15 秒）。
	toolBudget = 15 * time.Second

	// maxParallelRoutes 是同时在查的航线条数上限。
	//
	// 航线之间并发、渠道之间并发；同一渠道内部的请求仍由 httpx 的并发闸门限流
	// （单渠道并发恒为 1，PRD §7.3），所以这里放大航线并发**不会**放大上游压力。
	maxParallelRoutes = 4

	// fixedNote 是所有响应固定带的那条诚实性说明（PRD §7.5）。
	fixedNote = "价格为查询时刻报价，不保证可出票"

	// qunarPartialNote 是去哪儿低价库的固定说明（PRD §7.5 第一条）。
	//
	// 逐字以 PRD §3.4 / §4.1 为准（PRD v1.13 收口）：机场写法统一成
	// 「大兴/浦东/天府」，不再写「新机场」。
	qunarPartialNote = "去哪儿低价库不覆盖大兴/浦东/天府，该渠道价格可能偏高"
)

// defaultChannels 是默认参与比价的渠道（PRD §3.1 / §4.1：首批只做国内线 ——
// 去哪儿低价 + 去哪儿列表 + 飞猪国内）。
//
// fliggy_intl_calendar（国际线，延后不在首批）与 fliggy_intl_detail
// （二期、C 类人机验证）都不在默认集合里。
var defaultChannels = []channelid.ID{
	channelid.QunarLowprice,
	channelid.QunarList,
	channelid.FliggyDomestic,
}

// aggregator 是聚合层。
type aggregator struct {
	registry *channel.Registry
}

// newAggregator 构造聚合层；registry 为 nil 时按空注册表处理（所有渠道缺席）。
func newAggregator(reg *channel.Registry) *aggregator {
	if reg == nil {
		reg = channel.NewRegistry()
	}
	return &aggregator{registry: reg}
}

// routeQuery 是一次航线查询（聚合层的内部入参）。
type routeQuery struct {
	// Dep 是出发城市名或三字码。
	Dep string
	// Arr 是到达城市名或三字码。
	Arr string
	// Dates 是要查的日期列表。
	Dates []string
	// AllAirports 表示是否展开同城多机场的全部组合（默认必须 true）。
	AllAirports bool
}

// channelResult 是单个渠道在一次查询里的结局。
type channelResult struct {
	// ID 是渠道标识。
	ID channelid.ID
	// Status 是结局（succeeded / failed / skipped）。
	Status coverage.Status
	// Reason 是跳过原因（skipped 用；coverage 的四个取值之一）。
	Reason string
	// Message 是面向用户的中文说明（skipped 用；不含任何凭证明文）。
	Message string
	// Err 是失败原因（failed 用）。
	Err error
	// Unfinished 标记这个渠道是「**未完成**」：它被整体墙钟预算掐断，
	// 没有给出任何结论（既不是成功、也不是失败结论）。
	//
	// 它仍按渠道级失败进 coverage.channelsFailed（边界清单第 26 行注），
	// 但**不计入** aggResult.Conclusions ⇒ 整体超时的判据（「没有任何渠道
	// 结论」）不会把它算成一条结论。
	Unfinished bool
	// Quotes 是该渠道查到的**有价**报价。
	Quotes []price.Quote
	// DepAirports / ArrAirports 是本次实际查过的机场码。
	DepAirports []string
	ArrAirports []string
	// Truncated 表示触发了渠道自身的请求数上限，部分组合没查。
	Truncated bool
	// Dropped 是被上限截掉的机场组合数。
	Dropped int
}

// aggResult 是一次聚合的结论。
type aggResult struct {
	// Quotes 是汇总后的报价（已过滤无价、已按三键排序）。
	Quotes []price.Quote
	// Offers 是同一批报价的排序视图（price.SortOffers 的产物）。
	Offers []price.Offer
	// Coverage 是渠道覆盖（领域层）。
	Coverage coverage.Coverage
	// DepAirports / ArrAirports 是本次实际查过的机场码（合并去重、顺序稳定）。
	DepAirports []string
	ArrAirports []string
	// Partial 表示本次覆盖不完整（有渠道失败 / 被截断 / 用了不覆盖大兴/浦东/天府的低价库）。
	Partial bool
	// CoverageGap 表示本次存在**覆盖缺口**（去哪儿低价库参与了比价，且本次有成功渠道）。
	//
	// 它决定 `coverage.note` 的取值（PRD §3.4 / §4.1）：**有缺口** ⇒ 逐字承载
	// qunarPartialNote；**无缺口** ⇒ 空字符串。同一句在 `data.notes[]` 同步双写。
	CoverageGap bool
	// Notes 是面向用户的说明。
	Notes []string
	// NotFound 是因城市解析不到而未参与的渠道（不进任何集合，边界清单第 22 行）。
	NotFound []channelid.ID
	// Attempted 是实际尝试过的渠道数（不含 NotFound 与 skipped）。
	//
	// 「尝试过」≠「给出了结论」：被整体预算掐断的渠道**尝试过但没给出结论**
	// （见 channelResult.Unfinished），它计入 Attempted、不计入 Conclusions。
	Attempted int
	// Conclusions 是**给出了结论**的渠道数（成功，或失败但不是被整体预算掐断）。
	//
	// 整体超时的判据就是它（李阳 2026-12-06 裁定）：墙钟耗尽**且**没有任何渠道
	// 给出结论 ⇒ Timeout；已有失败结论 ⇒ AllChannelsUnavailable；已有成功结论
	// ⇒ ok=true 返回部分结果。
	Conclusions int
	// Groups 是**逐航线**的渠道结局（groups[i] 对应 routes[i]）。
	//
	// 行程类工具（compare / suggest）要按方案给「这个方案的渠道覆盖」，
	// 而整体覆盖是所有航线合并后的结果 ⇒ 必须保留逐航线的粒度。
	Groups [][]channelResult
}

// aggFailure 是**整体级**失败（翻译成 ok=false + errorType）。
type aggFailure struct {
	// ErrorType 是对外 errorType（PRD §4.0 的枚举）。
	ErrorType string
	// Error 是面向用户的中文说明。
	Error string
	// Coverage 是失败时的覆盖集合（NotFound 时四集合全空；整体超时时被整体预算
	// 掐断的渠道按渠道级失败进 channelsFailed —— PRD v1.9 澄清 ①）。
	Coverage Coverage
}

// toolContext 给一次工具调用套上整体墙钟预算。
func toolContext(ctx context.Context) (context.Context, context.CancelFunc) {
	return context.WithTimeout(ctx, toolBudget)
}

// resolveChannels 解析 channels 入参：空 ⇒ 默认集合；否则逐个校验渠道标识。
//
// 未知渠道标识是 InvalidArgument（不是「安静忽略」）。
func resolveChannels(list []string) ([]channelid.ID, error) {
	if len(list) == 0 {
		return append([]channelid.ID(nil), defaultChannels...), nil
	}
	out := make([]channelid.ID, 0, len(list))
	seen := make(map[channelid.ID]bool, len(list))
	for _, raw := range list {
		id := channelid.ID(strings.TrimSpace(raw))
		if !channelid.Valid(id) {
			return nil, apperr.New(apperr.ErrInvalidInput, apperr.ClassInvalidInput,
				"", "mcpserver.resolveChannels", "未知渠道标识："+raw)
		}
		if seen[id] {
			continue
		}
		seen[id] = true
		out = append(out, id)
	}
	return out, nil
}

// query 并发查一批航线，汇总报价、排序、填覆盖集合。
//
// 口径：
//   - 渠道之间并发、同一渠道内部串行（PRD §7.3）；
//   - 无价条目不进对外报价（PRD §3.2 第 211 行 / §4.1 第 610 行）；
//   - 排序只走 price.SortOffers（三键：totalPrice → totalDurationMin（null 最后）→ channel）。
func (a *aggregator) query(ctx context.Context, ids []channelid.ID, routes []routeQuery) (aggResult, *aggFailure) {
	groups := make([][]channelResult, len(routes))
	var wg sync.WaitGroup
	sem := make(chan struct{}, maxParallelRoutes)
	for i, r := range routes {
		wg.Add(1)
		go func(i int, r routeQuery) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			groups[i] = a.queryRoute(ctx, ids, r)
		}(i, r)
	}
	wg.Wait()

	// —— 报价汇总 ——
	offers := make([]price.Offer, 0, 16)
	depAirports := []string{}
	arrAirports := []string{}
	partial := false
	truncated := false
	for _, group := range groups {
		for _, res := range group {
			for _, q := range res.Quotes {
				// 无价条目不进对外报价：宁可少一条，也不得出现 totalPrice=0 的报价。
				if q.TotalCents <= 0 {
					continue
				}
				offers = append(offers, price.Offer{Channel: q.Channel, Quote: q})
			}
			depAirports = append(depAirports, res.DepAirports...)
			arrAirports = append(arrAirports, res.ArrAirports...)
			if res.Truncated {
				truncated = true
			}
			if res.Status == coverage.StatusFailed {
				partial = true
			}
		}
	}
	sorted := price.SortOffers(offers)
	quotes := make([]price.Quote, 0, len(sorted))
	for _, o := range sorted {
		quotes = append(quotes, o.Quote)
	}

	// —— 覆盖集合 ——
	outcomes, notFound, attempted, conclusions := mergeOutcomes(ids, groups)
	cov, err := coverage.Build(outcomes)
	if err != nil {
		// coverage 构造失败是代码 bug（口径不可能出现），降级成整体失败而不是返回坏数据。
		return aggResult{}, &aggFailure{
			ErrorType: apperr.KindCode(apperr.ErrChannelUnavailable),
			Error:     "覆盖集合构造失败：" + err.Error(),
			Coverage:  emptyCoverage(),
		}
	}
	if truncated {
		partial = true
	}

	res := aggResult{
		Quotes:      quotes,
		Offers:      sorted,
		Coverage:    cov,
		DepAirports: dedupeStrings(depAirports),
		ArrAirports: dedupeStrings(arrAirports),
		Partial:     partial,
		Notes:       []string{fixedNote},
		NotFound:    notFound,
		Attempted:   attempted,
		Conclusions: conclusions,
		Groups:      groups,
	}
	if cov.AllFailed() {
		// 全部尝试的渠道都失败：整体结论由 verdict 给出。
		res.Partial = true
	}
	// 去哪儿低价库不覆盖大兴/浦东/天府 ⇒ 必须带上说明（PRD §7.5 第一条）。
	//
	// 同一句**双写**：进 `data.notes[]`（逐条列表），并由 CoverageGap 决定
	// `coverage.note`（单值摘要）的取值（PRD §3.4 / §4.1）。
	if containsChannel(ids, channelid.QunarLowprice) && len(cov.ChannelsSucceeded) > 0 {
		res.Partial = true
		res.CoverageGap = true
		res.Notes = append(res.Notes, qunarPartialNote)
	}
	if len(cov.ChannelsFailed) > 0 {
		res.Notes = append(res.Notes, "部分渠道本次失败，本次报价只基于实际成功的渠道")
	}
	if truncated {
		res.Notes = append(res.Notes, "部分机场组合因渠道自身上限未查完，价格可能偏高")
	}
	for _, id := range notFound {
		res.Notes = append(res.Notes, "渠道 "+id.String()+" 解析不到城市，本次未参与")
	}

	if failure := a.verdict(res, timedOut(ctx)); failure != nil {
		return res, failure
	}
	return res, nil
}

// queryRoute 查一条航线：渠道之间并发（同一渠道内部的请求由渠道自己串行）。
func (a *aggregator) queryRoute(ctx context.Context, ids []channelid.ID, r routeQuery) []channelResult {
	results := make([]channelResult, len(ids))
	var wg sync.WaitGroup
	for i, id := range ids {
		wg.Add(1)
		go func(i int, id channelid.ID) {
			defer wg.Done()
			results[i] = a.queryChannel(ctx, id, r)
		}(i, id)
	}
	wg.Wait()
	return results
}

// queryChannel 查一个渠道。
func (a *aggregator) queryChannel(ctx context.Context, id channelid.ID, r routeQuery) (out channelResult) {
	// 诊断日志（FLIGHT_MCP_LOG=1 才开）：记渠道级结局与条数。
	// 不记金额 / 航班号 / 错误原文（见 log.go 的红线）。
	started := time.Now()
	date := ""
	if len(r.Dates) > 0 {
		date = r.Dates[0]
	}
	defer func() {
		reason := out.Reason
		if out.Err != nil && reason == "" {
			reason = ""
		}
		logChannel("", id, r.Dep, r.Arr, date, string(out.Status), reason,
			len(out.Quotes), out.Err, out.Truncated, out.Dropped, time.Since(started))
	}()

	capability, ok := channel.CapabilityOf(id)
	if !ok {
		return channelResult{ID: id, Status: coverage.StatusSkipped,
			Reason: coverage.ReasonNotApplicable, Message: "未知渠道标识"}
	}
	// C 类（人机验证）渠道首批不走直连：按「本次不参与」跳过，不是失败。
	if capability.AuthClass == channel.AuthClassBrowserChallenge {
		return channelResult{ID: id, Status: coverage.StatusSkipped,
			Reason: coverage.ReasonNotApplicable, Message: "人机验证渠道首批不接入直连（二期 sidecar）"}
	}
	// B 类（需凭证）渠道：没有可用凭证就安静缺席（不是故障）。
	//
	// **渠道已登记直连适配器时交给适配器判定**：适配器按本地凭证的真实状态返回
	// 「压根没有凭证」（⇒ skipped/no_credential，AC-5.6）或「凭证格式非法」
	// （⇒ skipped/malformed_credential）；本层不再提前跳过。
	// 没登记适配器（未开启真实触网 / 本批没有实现）⇒ 本层**不自造话术**，
	// 与其它渠道一样落到下面的统一分支：skipped/not_applicable。
	// 这一档是「本进程没实现 / 没开真实触网」，**不是**「用户没登录」，
	// 所以不套 PRD §7.1 的缺凭证逐字行（那会把用户引去登录一个根本没实现的渠道）。
	querier, ok := a.registry.QuerierOf(id)
	if !ok {
		return channelResult{ID: id, Status: coverage.StatusSkipped,
			Reason:  coverage.ReasonNotApplicable,
			Message: "该渠道首批没有直连实现（或本进程未开启真实触网 FLIGHT_MCP_LIVE）"}
	}

	res, err := querier.Query(ctx, price.QueryRequest{
		Dep:         r.Dep,
		Arr:         r.Arr,
		Dates:       r.Dates,
		AllAirports: r.AllAirports,
	})
	if err != nil {
		// 「渠道正常但确实无价」不是错误：算成功（边界清单第 20 行）。
		if errors.Is(err, apperr.ErrNoData) {
			return channelResult{ID: id, Status: coverage.StatusSucceeded}
		}
		// 「压根没有凭证」也不是错误：鉴权渠道安静缺席（PRD §4.1 / AC-5.6）——
		// 进 channelsSkipped（reason=no_credential，诊断 errorType=CredentialRequired），
		// **不进 channelsFailed**，**不触发** AllChannelsUnavailable。
		if errors.Is(err, apperr.ErrNoCredential) {
			return channelResult{ID: id, Status: coverage.StatusSkipped,
				Reason:  coverage.ReasonNoCredential,
				Message: "本次比价未包含去哪儿列表渠道——登录一次就能补上完整航班明细。"}
		}
		// 凭证文件在、但本地判定不可用（格式非法 / 权限宽于 0600）⇒ 同样不触网、
		// 不算失败：进 channelsSkipped（reason=malformed_credential）。
		if errors.Is(err, credential.ErrMalformed) || errors.Is(err, credential.ErrPermissionTooWide) {
			return channelResult{ID: id, Status: coverage.StatusSkipped,
				Reason:  coverage.ReasonMalformedCredential,
				Message: "去哪儿列表渠道的凭证格式异常，重新登录一次就能恢复；本次比价仍基于其他渠道完成。"}
		}
		// 被整体墙钟预算掐断 ⇒ 这个渠道**未完成**、没给出结论
		// （整体超时的判据是「没有任何渠道结论」）。
		//
		// 判据是「错误是 ctx 错误 **且** 整体 ctx 已耗尽」：渠道**自己**的请求
		// 预算耗尽（边界清单第 17 行）时整体 ctx 还活着 ⇒ 那是渠道级失败结论，
		// 不是「未完成」。
		unfinished := ctx.Err() != nil && isContextError(err)
		return channelResult{
			ID: id, Status: coverage.StatusFailed,
			Err: normalizeChannelError(id, err), Unfinished: unfinished,
		}
	}
	quotes := make([]price.Quote, 0, len(res.Quotes))
	for _, q := range res.Quotes {
		// 无价条目不进对外报价（PRD §3.2 第 211 行）。
		if q.TotalCents <= 0 {
			continue
		}
		quotes = append(quotes, q)
	}
	return channelResult{
		ID:          id,
		Status:      coverage.StatusSucceeded,
		Quotes:      quotes,
		DepAirports: res.DepAirports,
		ArrAirports: res.ArrAirports,
		Truncated:   res.Truncated,
		Dropped:     res.DroppedCombinations,
	}
}

// normalizeChannelError 把渠道级错误归一。
//
// 上下文类错误（整体预算耗尽 / 取消）统一按**渠道级**失败处理：
// errorType=ChannelUnavailable、class=network（边界清单第 16 / 17 行）。
// 整体超时（Timeout）是聚合层自己的判定，不由渠道错误反推（第 26 行）。
func normalizeChannelError(id channelid.ID, err error) error {
	if err == nil {
		return nil
	}
	if isContextError(err) {
		return apperr.New(apperr.ErrChannelUnavailable, apperr.ClassNetwork,
			string(id), "mcpserver.aggregate", "渠道查询未在整体时间预算内完成")
	}
	return err
}

// isContextError 判断错误是不是上下文类错误（整体预算耗尽 / 取消）。
func isContextError(err error) bool {
	return err != nil &&
		(errors.Is(err, context.DeadlineExceeded) || errors.Is(err, context.Canceled))
}

// mergeOutcomes 把多组渠道结局合并成一份 coverage 的输入。
//
// 返回：outcomes（每个渠道一条）、notFound（因城市解析不到而未参与的渠道）、
// attempted（实际尝试过的渠道数）、conclusions（**给出了结论**的渠道数）。
//
// attempted 与 conclusions 的区别（李阳 2026-12-06 裁定的判据基础）：
// 被整体预算掐断的渠道**尝试过但没给出结论** ⇒ 计入 attempted、不计入 conclusions。
func mergeOutcomes(ids []channelid.ID, groups [][]channelResult) ([]coverage.Outcome, []channelid.ID, int, int) {
	outcomes := make([]coverage.Outcome, 0, len(ids))
	notFound := make([]channelid.ID, 0)
	attempted := 0
	conclusions := 0
	for _, id := range ids {
		merged, found := channelResult{}, false
		for _, group := range groups {
			for _, r := range group {
				if r.ID != id {
					continue
				}
				if !found {
					merged, found = r, true
					continue
				}
				merged = mergeTwo(merged, r)
			}
		}
		if !found {
			continue
		}
		switch merged.Status {
		case coverage.StatusSucceeded:
			outcomes = append(outcomes, coverage.Outcome{Channel: id, Status: coverage.StatusSucceeded})
			attempted++
			conclusions++
		case coverage.StatusFailed:
			if isNotFoundError(merged.Err) {
				// 城市解析不到：不进任何渠道集合（边界清单第 22 行）。
				notFound = append(notFound, id)
				continue
			}
			outcomes = append(outcomes, coverage.Outcome{
				Channel: id, Status: coverage.StatusFailed, Err: merged.Err,
			})
			attempted++
			if !merged.Unfinished {
				// 失败的渠道也**给出了结论**（失败结论）；只有被整体预算掐断、
				// 没给出任何结论的渠道（未完成）不计入。
				conclusions++
			}
		case coverage.StatusSkipped:
			outcomes = append(outcomes, coverage.Outcome{
				Channel: id, Status: coverage.StatusSkipped, Reason: merged.Reason,
			})
		}
	}
	return outcomes, notFound, attempted, conclusions
}

// mergeTwo 合并同一渠道在两条航线上的结局。
//
// 口径：任一次**真实失败结论** ⇒ 失败（整体失败优先报出来）；否则任一次成功 ⇒
// 成功；否则 NotFound ⇒ 解析不到（不进任何集合）；否则 ⇒ 跳过。
//
// 「真实失败结论」≠「未完成」：被整体预算掐断的渠道没有给出结论，它不能盖掉
// 另一条航线上真实发生的失败结论（李阳 2026-12-06 裁定的前提）。
func mergeTwo(a, b channelResult) channelResult {
	switch {
	case a.Status == coverage.StatusFailed && !isNotFoundError(a.Err) && !a.Unfinished:
		return a
	case b.Status == coverage.StatusFailed && !isNotFoundError(b.Err) && !b.Unfinished:
		return b
	case a.Status == coverage.StatusSucceeded:
		return a
	case b.Status == coverage.StatusSucceeded:
		return b
	case a.Status == coverage.StatusFailed:
		return a
	case b.Status == coverage.StatusFailed:
		return b
	default:
		return a
	}
}

// isNotFoundError 判断错误是不是「城市 / 机场解析不到」。
func isNotFoundError(err error) bool {
	return err != nil && errors.Is(err, apperr.ErrNotFound)
}

// timedOut 判断整体墙钟预算是否耗尽。
//
// 只看 ctx 状态，**不从渠道错误反推**（边界清单第 26 行）。
func timedOut(ctx context.Context) bool {
	return ctx.Err() != nil
}

// verdict 判定整体结论：nil = ok=true，否则是整体级失败。
//
// 三种整体级失败：
//
//   - 整体超时（工具级 15 秒耗尽、**未取得任何渠道结论**）⇒ Timeout；coverage
//     **不是**字面的「四集合全空」：被整体预算掐断的渠道进 channelsFailed
//     （PRD v1.9 澄清 ① / PRD §7.1「整体超时」行 + 表下注；边界清单第 26 行）；
//   - 实际尝试的渠道全部解析不到城市 ⇒ NotFound，四集合全空（第 22 行）；
//   - 实际尝试的渠道非空且全部失败 ⇒ AllChannelsUnavailable（第 23 行）。
//
// 整体超时的判据看的是**结论**而不是「尝试」：被整体预算掐断的渠道没给出任何结论
// （未完成），所以「所有渠道都被掐断」⇒ Conclusions==0 ⇒ Timeout；
// 而「有一个渠道已给出失败结论、另一个被掐断」⇒ Conclusions>0 ⇒ AllChannelsUnavailable
// （coverage 里如实列出失败渠道）；已有成功渠道 ⇒ ok=true 返回部分结果。
func (a *aggregator) verdict(res aggResult, isTimedOut bool) *aggFailure {
	if isTimedOut && res.Conclusions == 0 {
		// 构造时必须显式带 apperr.ClassTimeout：误写 ClassNetwork 会让内部 kind
		// 退回 network、与渠道级失败同值（边界清单实现约束 3）。
		timeoutErr := apperr.New(apperr.ErrTimeout, apperr.ClassTimeout,
			"", "mcpserver.aggregate", "整体时间预算（15 秒）耗尽，未取得任何渠道结果")
		return &aggFailure{
			ErrorType: apperr.KindCode(timeoutErr),
			Error:     "查询超出整体时间预算（15 秒），本次没有取得任何渠道结果",
			// coverage **不是**字面的「四集合全空」：被整体预算掐断的渠道属
			// 「未完成」（尝试过但没给出结论），仍按渠道级失败进 channelsFailed
			// （PRD v1.9 澄清 ① / PRD §7.1「整体超时」行 + 表下注）；
			// 不变式①仍成立：掐断的渠道同时在 channelsQueried 与 channelsFailed。
			Coverage: coverageDTO(res),
		}
	}
	if len(res.NotFound) > 0 && res.Attempted == 0 {
		// NotFound 的渠道**不进 attempted**（mergeOutcomes 里直接 continue）⇒
		// 「实际尝试的渠道全部解析不到城市」= **没有任何一次真正查过价**，
		// 且至少有一个渠道是因为城市解析不到而没参与的。
		//
		// 口径（PRD §4.1 + 边界清单第 22 行）：
		//   - 全部渠道 NotFound ⇒ NotFound，四集合全空；
		//   - 部分成功 + 部分 NotFound ⇒ ok=true，成功那条的报价照常给；
		//   - 有非 NotFound 的失败 ⇒ 走下面的 AllChannelsUnavailable。
		return &aggFailure{
			ErrorType: apperr.KindCode(apperr.ErrNotFound),
			Error:     "解析不到出发或到达城市",
			Coverage:  emptyCoverage(),
		}
	}
	if res.Coverage.AllFailed() {
		return &aggFailure{
			ErrorType: apperr.ErrorTypeAllChannelsUnavailable,
			Error:     "本次参与查询的渠道全部失败",
			Coverage:  coverageDTO(res),
		}
	}
	return nil
}

// coverageDTO 把领域层的覆盖集合拷进出参 DTO。
func coverageDTO(res aggResult) Coverage {
	cov := res.Coverage
	out := Coverage{
		ChannelsQueried:    append([]string{}, cov.ChannelsQueried...),
		ChannelsSucceeded:  append([]string{}, cov.ChannelsSucceeded...),
		ChannelsSkipped:    make([]ChannelSkipped, 0, len(cov.ChannelsSkipped)),
		ChannelsFailed:     make([]ChannelFailed, 0, len(cov.ChannelsFailed)),
		DepAirportsQueried: append([]string{}, res.DepAirports...),
		ArrAirportsQueried: append([]string{}, res.ArrAirports...),
		Partial:            res.Partial,
		Note:               res.CoverageNote(),
	}
	for _, s := range cov.ChannelsSkipped {
		out.ChannelsSkipped = append(out.ChannelsSkipped, ChannelSkipped{
			Channel:   s.Channel,
			Reason:    s.Reason,
			ErrorType: s.ErrorType,
			Message:   s.Message,
		})
	}
	for _, f := range cov.ChannelsFailed {
		out.ChannelsFailed = append(out.ChannelsFailed, ChannelFailed{
			Channel:       f.Channel,
			ErrorType:     f.ErrorType,
			Class:         f.Class,
			Message:       f.Message,
			RetryAfterSec: f.RetryAfterSec,
		})
	}
	return out
}

// CoverageNote 承载本次覆盖缺口的说明（PRD §3.4 / §4.1）。
//
// **有覆盖缺口时**逐字承载「去哪儿低价库不覆盖大兴/浦东/天府，该渠道价格可能偏高」；
// **无覆盖缺口时为空字符串**。同一句在 `data.notes[]` 同步双写（PRD §4.1 追认）。
//
// 「本次比价基于 N 个渠道」**不进 MCP 字段** —— 它是 skill 输出层的逐字话术
// （PRD §7.5 / 规格 §6.2），skill 从 `coverage.channelsSucceeded` 自算 N。
func (r aggResult) CoverageNote() string {
	if !r.CoverageGap {
		return ""
	}
	return qunarPartialNote
}

// containsChannel 判断渠道集合里有没有某个渠道。
func containsChannel(ids []channelid.ID, id channelid.ID) bool {
	for _, v := range ids {
		if v == id {
			return true
		}
	}
	return false
}

// dedupeStrings 去重并保持首次出现的顺序。
func dedupeStrings(list []string) []string {
	seen := make(map[string]bool, len(list))
	out := make([]string, 0, len(list))
	for _, v := range list {
		if v == "" || seen[v] {
			continue
		}
		seen[v] = true
		out = append(out, v)
	}
	return out
}
