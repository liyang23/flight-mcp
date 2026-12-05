// Package coverage 实现 PRD §4.1 的 coverage 四集合口径与三条不变式。
//
// 口径（owner 拍板，2026-12-05）：
//
//  1. channelsQueried = 本次**实际发起请求**的渠道（不是「本次覆盖的渠道」）。
//  2. 不变式一：channelsQueried == channelsSucceeded ⊎ channelsFailed（并集相等、两两互斥）。
//  3. 不变式二：channelsSkipped ∩ channelsQueried == ∅——无凭证的鉴权渠道**只在**
//     channelsSkipped（reason="no_credential"，诊断 errorType="CredentialRequired"），
//     既不在 channelsQueried、也不在 channelsFailed（被跳过就是压根没发起过请求）。
//     同理，**凭证格式非法**（本地判定、不触网，reason="malformed_credential"，
//     诊断 errorType="CredentialExpired"）也只在 channelsSkipped：它压根没发起过请求，
//     按不变式一就不可能在 channelsFailed（凡在 failed 的必然在 queried）。
//  4. 不变式三：AllChannelsUnavailable **只在「实际尝试的渠道非空且全部失败」**时触发；
//     被跳过的渠道不参与这个判定。
//
// 错误分类口径（项目经理确认）：**压根没有凭证**（凭证文件不存在、尚未 CDP 登录过）→
// no_credential → channelsSkipped；**本地有凭证但上游会话失效**（上游 code=8 或返回登录页
// HTML）→ channelsFailed，errorType=CredentialExpired，不重试；
// **凭证格式非法**（凭证文件在，但内容/字段格式非法；本地判定、不触网）→
// malformed_credential → channelsSkipped，诊断 errorType=CredentialExpired
// （裁定：不新增对外 errorType；用户可见提示与「缺凭证 / 凭证失效 / 通道不可用」
// 四种情形互不相同，PRD AC-13.10）。三者用 internal/apperr 的
// 哨兵区分：apperr.ErrNoCredential → CredentialRequired（skipped 语义），
// apperr.ErrAuthRequired → CredentialExpired（failed 语义）。
//
// errorType 的**全部**映射由 internal/apperr 统一持有（KindCode / ClassOf / RetryAfterOf）：
// 本包不另写映射表，也不硬编码任何 errorType 字符串——改了 apperr 就等于改了本包的口径。
//
// 本包是**领域层**：不 import internal/mcpserver（那是响应 DTO），Step 4 聚合层负责把本包
// 的结果拷进 DTO（JSON 字段名已对齐）。本包只负责集合与「是否全部失败」的判定。
//
// dataEmpty 口径（PRD v1.4 + 裁定）：dataEmpty **只由 A 类渠道（免凭证渠道）决定**——
// 鉴权渠道的缺席（无论 channelsSkipped 还是 channelsFailed）**不得**置 dataEmpty=true；
// 只有「渠道正常但无报价」才置 dataEmpty=true（PRD §7.1「渠道正常但无报价」行）。
// dataEmpty 由上层按「A 类渠道的报价条数 + 渠道类别」决定，本包**不判定**它，
// 这里写明是为了避免 Step 4 聚合层写错：skipped/failed 的鉴权渠道缺席 ≠ 无数据。
package coverage

import (
	"fmt"
	"sort"
	"strings"

	"flight-mcp/internal/apperr"
	"flight-mcp/internal/channelid"
)

// Status 是单个渠道本次的结局。
type Status string

const (
	// StatusSucceeded 渠道查询成功返回（含成功但无价——无价不是错误）。
	StatusSucceeded Status = "succeeded"
	// StatusFailed 渠道查询失败。
	StatusFailed Status = "failed"
	// StatusSkipped 渠道被主动跳过（压根没发起请求）。
	StatusSkipped Status = "skipped"
)

// channelsSkipped 的 reason 取值（PRD §4.1）。
const (
	// ReasonNoCredential 是「压根没有凭证」的跳过原因。
	ReasonNoCredential = "no_credential"
	// ReasonDisabledByUser 是用户显式关闭该渠道的跳过原因。
	ReasonDisabledByUser = "disabled_by_user"
	// ReasonNotApplicable 是本次查询形态不适用该渠道的跳过原因。
	ReasonNotApplicable = "not_applicable"
	// ReasonMalformedCredential 是「凭证格式非法」的跳过原因：凭证文件在，但内容/字段
	// 格式非法，**本地判定、不触网**（请求从未发出）。它与「压根没有凭证」同族——
	// 都属「压根没法发起请求」，所以落 channelsSkipped、不算错误（PRD AC-5.9 不变式一：
	// 凡在 channelsFailed 的必然在 channelsQueried）。
	ReasonMalformedCredential = "malformed_credential"
)

// Skipped 是被跳过的渠道条目。
//
// JSON 字段名与 mcpserver.ChannelSkipped 对齐（Step 4 聚合层直接拷进 DTO）。
type Skipped struct {
	// Channel 是渠道 go_id。
	Channel string `json:"channel"`
	// Reason 是跳过原因（见 Reason* 常量）。
	Reason string `json:"reason"`
	// ErrorType 是诊断用的 PRD §4.0 错误类型；**凭证类**跳过原因才填
	//（no_credential → CredentialRequired；malformed_credential → CredentialExpired），
	// 用户关闭 / 不适用等非凭证类跳过原因留空。
	ErrorType string `json:"errorType,omitempty"`
	// Message 是面向用户的中文说明（不得含任何凭证明文）；留空由上层填。
	Message string `json:"message,omitempty"`
}

// Failed 是失败的渠道条目。
//
// JSON 字段名与 mcpserver.ChannelFailed 对齐（Step 4 聚合层直接拷进 DTO）。
type Failed struct {
	// Channel 是渠道 go_id。
	Channel string `json:"channel"`
	// ErrorType 是 PRD §4.0 的错误类型（来自 apperr.KindCode）。
	ErrorType string `json:"errorType"`
	// Class 是错误分类（来自 apperr.ClassOf）。
	Class string `json:"class,omitempty"`
	// Message 是面向用户的中文说明（不得含任何凭证明文）。
	Message string `json:"message"`
	// RetryAfterSec 是建议等待秒数（来自 apperr.RetryAfterOf，零值表示不适用）。
	RetryAfterSec int `json:"retryAfterSec,omitempty"`
}

// Outcome 是聚合层交给本包的单渠道结果。
type Outcome struct {
	// Channel 是渠道标识。
	Channel channelid.ID
	// Status 是本次结局。
	Status Status
	// Reason 是跳过原因（仅 skipped 用）；为空时按 ReasonNoCredential 处理。
	Reason string
	// Err 是失败原因（仅 failed 用）：errorType / class / retryAfterSec 从它推导。
	// succeeded 时允许非空（例如 apperr.ErrNoData：渠道正常但确实无价），会被忽略。
	Err error
}

// Coverage 是四个渠道集合 + 整体判定。
//
// 四个集合的 JSON 字段名与 mcpserver.Coverage 对齐；AllChannelsUnavailable 是领域层判定，
// 由 Step 4 聚合层翻译成 DTO 里的 errorType="AllChannelsUnavailable"。
type Coverage struct {
	// ChannelsQueried 是本次实际发起请求的渠道。
	ChannelsQueried []string `json:"channelsQueried"`
	// ChannelsSucceeded 是查询成功返回的渠道（含成功但无价）。
	ChannelsSucceeded []string `json:"channelsSucceeded"`
	// ChannelsSkipped 是被主动跳过的渠道。
	ChannelsSkipped []Skipped `json:"channelsSkipped"`
	// ChannelsFailed 是查询失败的渠道。
	ChannelsFailed []Failed `json:"channelsFailed"`
	// AllChannelsUnavailable 表示「实际尝试的渠道非空且全部失败」。
	AllChannelsUnavailable bool `json:"allChannelsUnavailable"`
}

// Build 从单渠道结果推导四个集合与整体判定。
//
// 调用方**不自己填 channelsQueried**：它由 outcomes 里「succeeded 或 failed」的渠道推导，
// 因此不变式一（queried == succeeded ⊎ failed）由构造保证，不变式二也由构造保证
// （skipped 的渠道压根不进 queried）。
//
// 顺序稳定：各集合按 outcomes 的输入顺序排列（上层按 channelid.All() 顺序传入）。
// 空集合一律是**空数组**（不是 nil），方便直接 JSON 化成 [] 而不是 null。
//
// 非法输入一律返回错误，不返回半成品：
//   - 渠道标识为空或未登记在 channelid.All()；
//   - 同一渠道出现两次且状态不同；
//   - failed 状态但没有错误信息（errorType 无从推导）；
//   - 状态值不是 succeeded / failed / skipped；
//   - 推导结果不满足三条不变式（内部自校验兜底）。
func Build(outcomes []Outcome) (Coverage, error) {
	c := Coverage{
		ChannelsQueried:   []string{},
		ChannelsSucceeded: []string{},
		ChannelsSkipped:   []Skipped{},
		ChannelsFailed:    []Failed{},
	}

	// seen 记录已处理过的渠道及其状态，用来发现「同一渠道出现两次且状态不同」。
	seen := make(map[channelid.ID]Status, len(outcomes))

	for i, o := range outcomes {
		ch := o.Channel
		if ch == "" {
			return Coverage{}, fmt.Errorf("coverage: 第 %d 条结果缺渠道标识", i+1)
		}
		if !channelid.Valid(ch) {
			return Coverage{}, fmt.Errorf("coverage: 渠道 %q 未登记在 channelid.All()，不能进 coverage 四集合", ch)
		}
		if prev, ok := seen[ch]; ok {
			if prev != o.Status {
				return Coverage{}, fmt.Errorf("coverage: 渠道 %q 出现两次且状态不同（%s / %s）", ch, prev, o.Status)
			}
			// 同一渠道同一状态重复：幂等处理，保留第一次出现的位置。
			continue
		}
		seen[ch] = o.Status

		switch o.Status {
		case StatusSucceeded:
			// 实际发起了请求 → 进 queried；成功返回 → 进 succeeded。
			c.ChannelsQueried = append(c.ChannelsQueried, ch.String())
			c.ChannelsSucceeded = append(c.ChannelsSucceeded, ch.String())
		case StatusFailed:
			f, err := failedEntry(ch, o.Err)
			if err != nil {
				return Coverage{}, err
			}
			// 实际发起了请求 → 进 queried；失败 → 进 failed。
			c.ChannelsQueried = append(c.ChannelsQueried, ch.String())
			c.ChannelsFailed = append(c.ChannelsFailed, f)
		case StatusSkipped:
			// 被跳过 = 压根没发起请求 → **不进 queried**，只进 skipped。
			c.ChannelsSkipped = append(c.ChannelsSkipped, skippedEntry(ch, o))
		default:
			return Coverage{}, fmt.Errorf("coverage: 渠道 %q 的状态 %q 非法（只能是 %s / %s / %s）",
				ch, o.Status, StatusSucceeded, StatusFailed, StatusSkipped)
		}
	}

	c.AllChannelsUnavailable = c.AllFailed()

	// 自校验：三条不变式任一不成立就是构造逻辑出了错，宁可报错也不返回坏数据。
	if err := Validate(c); err != nil {
		return Coverage{}, err
	}
	return c, nil
}

// failedEntry 由失败原因推导 failed 条目：errorType / class / retryAfterSec 全部来自
// internal/apperr，本包不另写一套映射。
func failedEntry(ch channelid.ID, err error) (Failed, error) {
	if err == nil {
		return Failed{}, fmt.Errorf("coverage: 渠道 %q 标记为失败但没有错误信息，无法推导 errorType", ch)
	}
	return Failed{
		Channel:   ch.String(),
		ErrorType: apperr.KindCode(err),
		Class:     apperr.ClassOf(err),
		// UserMessage 是 apperr 提供的面向用户文案口径（按 apperr 自己的约定不含凭证明文）。
		Message:       apperr.UserMessage(err),
		RetryAfterSec: int(apperr.RetryAfterOf(err).Seconds()),
	}, nil
}

// skippedEntry 由跳过结果推导 skipped 条目。
func skippedEntry(ch channelid.ID, o Outcome) Skipped {
	reason := o.Reason
	if reason == "" {
		reason = ReasonNoCredential
	}
	s := Skipped{
		Channel: ch.String(),
		Reason:  reason,
	}
	// 凭证类跳过原因才填诊断 errorType：「压根没有凭证」→ CredentialRequired；
	// 「凭证格式非法」→ CredentialExpired（对外仍 CredentialExpired，不新增枚举值）。
	// 用户显式关闭 / 本次不适用等非凭证类跳过原因，errorType 留空。
	switch reason {
	case ReasonNoCredential:
		s.ErrorType = apperr.KindCode(apperr.ErrNoCredential)
	case ReasonMalformedCredential:
		s.ErrorType = apperr.KindCode(apperr.ErrAuthRequired)
	}
	return s
}

// Validate 逐条检查三条不变式，任何一条被破坏都返回中文错误并指出是哪一条。
//
// 不变式一：channelsQueried == channelsSucceeded ⊎ channelsFailed，且两者互斥。
// 不变式二：channelsSkipped 与 channelsQueried 不相交。
// 不变式三：allChannelsUnavailable 与「实际尝试的渠道非空且全部失败」一致。
//
// 集合比较用**集合语义**（不看顺序、不看重复次数）。
func Validate(c Coverage) error {
	if err := validateQueriedEqualsUnion(c); err != nil {
		return err
	}
	if err := validateSkippedDisjoint(c); err != nil {
		return err
	}
	return validateUnavailableFlag(c)
}

// validateQueriedEqualsUnion 检查不变式一。
func validateQueriedEqualsUnion(c Coverage) error {
	queried := toSet(c.ChannelsQueried)
	succeeded := toSet(c.ChannelsSucceeded)
	failed := failedSet(c)

	// 互斥：同一渠道不能既 succeeded 又 failed。
	var both []string
	for ch := range succeeded {
		if _, ok := failed[ch]; ok {
			both = append(both, ch)
		}
	}
	if len(both) > 0 {
		sort.Strings(both)
		return fmt.Errorf("coverage 不变式一被破坏：渠道 %s 同时出现在 channelsSucceeded 与 channelsFailed（两个集合必须互斥）",
			strings.Join(both, "、"))
	}

	// 相等：queried == succeeded ⊎ failed。
	union := make(map[string]struct{}, len(succeeded)+len(failed))
	for ch := range succeeded {
		union[ch] = struct{}{}
	}
	for ch := range failed {
		union[ch] = struct{}{}
	}
	onlyQueried := setDiff(queried, union)
	onlyUnion := setDiff(union, queried)
	if len(onlyQueried) > 0 || len(onlyUnion) > 0 {
		return fmt.Errorf("coverage 不变式一被破坏：channelsQueried 与 channelsSucceeded ⊎ channelsFailed 不相等"+
			"（只在 channelsQueried: %s；只在 channelsSucceeded/channelsFailed: %s）",
			joinOrNone(onlyQueried), joinOrNone(onlyUnion))
	}
	return nil
}

// validateSkippedDisjoint 检查不变式二。
//
// 被跳过 = 压根没发起请求，因此 skipped 的渠道既不能在 queried，也不能出现在
// succeeded / failed 里。
func validateSkippedDisjoint(c Coverage) error {
	queried := toSet(c.ChannelsQueried)
	succeeded := toSet(c.ChannelsSucceeded)
	failed := failedSet(c)

	var overlap []string
	for _, s := range c.ChannelsSkipped {
		switch {
		case has(queried, s.Channel):
			overlap = append(overlap, s.Channel)
		case has(succeeded, s.Channel):
			overlap = append(overlap, s.Channel)
		case has(failed, s.Channel):
			overlap = append(overlap, s.Channel)
		}
	}
	if len(overlap) > 0 {
		sort.Strings(overlap)
		return fmt.Errorf("coverage 不变式二被破坏：渠道 %s 出现在 channelsSkipped"+
			"（被跳过就是没发起过请求，不该同时出现在 channelsQueried / channelsSucceeded / channelsFailed）",
			strings.Join(overlap, "、"))
	}
	return nil
}

// validateUnavailableFlag 检查不变式三。
func validateUnavailableFlag(c Coverage) error {
	if c.AllChannelsUnavailable != c.AllFailed() {
		return fmt.Errorf("coverage 不变式三被破坏：allChannelsUnavailable=%v 与实际判定（queried 非空且 succeeded 为空 => %v）不一致",
			c.AllChannelsUnavailable, c.AllFailed())
	}
	return nil
}

// AllFailed 判断「实际尝试的渠道非空且全部失败」。
//
// 被跳过的渠道不参与判定：全部 skipped 时 queried 为空，返回 false。
func (c Coverage) AllFailed() bool {
	return len(c.ChannelsQueried) > 0 && len(c.ChannelsSucceeded) == 0
}

// OK 是整体 ok 判定：只有「实际尝试的渠道非空且全部失败」才是 ok=false；
// 部分失败、全 skipped、全无价都是 ok=true。
func (c Coverage) OK() bool {
	return !c.AllFailed()
}

// toSet 把渠道列表转成集合（去掉重复）。
func toSet(list []string) map[string]struct{} {
	set := make(map[string]struct{}, len(list))
	for _, ch := range list {
		set[ch] = struct{}{}
	}
	return set
}

// failedSet 把 failed 条目里的渠道名转成集合（去掉重复）。
func failedSet(c Coverage) map[string]struct{} {
	set := make(map[string]struct{}, len(c.ChannelsFailed))
	for _, f := range c.ChannelsFailed {
		set[f.Channel] = struct{}{}
	}
	return set
}

// has 判断集合里有没有这个渠道。
func has(set map[string]struct{}, ch string) bool {
	_, ok := set[ch]
	return ok
}

// setDiff 返回只在 a 里、不在 b 里的元素（排序后）。
func setDiff(a, b map[string]struct{}) []string {
	var out []string
	for ch := range a {
		if _, ok := b[ch]; !ok {
			out = append(out, ch)
		}
	}
	sort.Strings(out)
	return out
}

// joinOrNone 把渠道列表拼成中文可读文本，空列表返回「（无）」。
func joinOrNone(list []string) string {
	if len(list) == 0 {
		return "（无）"
	}
	return strings.Join(list, "、")
}
