package qunarlist

// 本文件覆盖「空注入集合（无列表页作用域的 cookie）时，两个 Mode 的行为差异」。
//
// # 背景（2026-12-11 修）
//
// `internal/qunarlist/adapter.go` 与 `scripts/qunar-bella-sidecar/lib/browser.js`
// 都有一条「没有可用 cookie 就拒绝」的约束。它的**理由**是：
// 「采集会话必须与发请求会话同源」。
//
// 这条理由**只对 ModeSignThenPost 成立**：
//
//   - ModeSignThenPost：采集在**浏览器会话**里、发请求在 **Go 侧**（Go 带 cookie 发），
//     两者不同源 ⇒ 空 cookie 时采到的签名头与发请求的会话对不上 ⇒ 必须拒绝。
//   - ModeSidecarSearch：**sidecar 采、sidecar 发**，采集与发请求在**同一个浏览器
//     会话**里 ⇒ 同源自洽 ⇒ 空 cookie 时「匿名采集 + 匿名发请求」（Cookie 头也为空，
//     两边一致）是一条完整链路 ⇒ **可以**不拒绝。
//
// # 影响面
//
// ModeSidecarSearch **仓库内只有测试在用**（生产装配 internal/channelset 走默认的
// ModeSignThenPost）⇒ 本次改动**不改变对外行为**，只修掉一个「约束的理由与它保护的
// 范围不匹配」的内部缺陷。

import (
	"context"
	"errors"
	"testing"

	"flight-mcp/internal/apperr"
	"flight-mcp/internal/credential"
	"flight-mcp/internal/price"
)

// outerDomainCookies 是**域不覆盖列表页**的 cookie（假值）。
//
// 造出「凭证里有会话标识（HasSession 为真）但注入集合为空」这个状态。
//
// ⚠️ 这里刻意用 `user.qunar.com` 域而不是外域：
//
//   - `credential.HasSession()` 要求 JSESSIONID 的域在**去哪儿根域**（.qunar.com）下
//     ⇒ `user.qunar.com` 算会话标识；
//   - `scopedSignCookies` 要求域覆盖 **m.flight.qunar.com** ⇒ `user.qunar.com`
//     **不覆盖** ⇒ 一条都不收。
//
// ⇒ 这是「空注入集合」的**真实可达路径**（用外域 cookie 的话，HasSession 先拦住了，
// 根本走不到 fetch）。
func outerDomainCookies() []credential.CookiePair {
	return []credential.CookiePair{
		{Name: "JSESSIONID", Value: "FAKE-USER-DOMAIN-JSESSIONID-VALUE", Domain: "user.qunar.com", Path: "/"},
		{Name: "QN1", Value: "FAKE-USER-DOMAIN-QN1-VALUE", Domain: "user.qunar.com", Path: "/"},
	}
}

// TestQunarList_SidecarSearchMode_空注入集合不被拒 覆盖 ModeSidecarSearch 的匿名链路：
// 注入集合为空时**不**报 ErrNoCredential，sidecar 的 Search 被调用一次，
// 且**传给 sidecar 的 cookies 确实为空**（采与发都匿名 ⇒ 同源）。
func TestQunarList_SidecarSearchMode_空注入集合不被拒(t *testing.T) {
	dir := secureTempDir(t)
	fake := &fakeSidecar{
		searchOutput: searchOutput{Status: 200, BodyText: fixtureBody(t)},
	}
	adapter := New(Options{
		CredentialPath: writeCredential(t, dir, outerDomainCookies()),
		Sidecar:        fake,
		Mode:           ModeSidecarSearch,
	})
	_, err := adapter.Query(context.Background(), priceQueryRequest())
	if err != nil {
		t.Fatalf("ModeSidecarSearch + 空注入集合应当照常走 sidecar：%v", err)
	}
	if fake.searchCalls != 1 {
		t.Fatalf("sidecar.Search 调用次数 = %d，期望 1", fake.searchCalls)
	}
	if len(fake.lastInput.Cookies) != 0 {
		t.Fatalf("传给 sidecar 的 cookie 数 = %d，期望 0（采与发都匿名）", len(fake.lastInput.Cookies))
	}
}

// TestQunarList_SignThenPostMode_空注入集合仍被拒 覆盖另一半：
// ModeSignThenPost 的行为**一字不变** —— 空注入集合仍然报 ErrNoCredential，
// 且**不调用 sidecar**（不发任何请求）。
func TestQunarList_SignThenPostMode_空注入集合仍被拒(t *testing.T) {
	dir := secureTempDir(t)
	fake := &fakeSidecar{signOutput: signOutput{Bella: "FAKE-BELLA"}}
	adapter := New(Options{
		CredentialPath: writeCredential(t, dir, outerDomainCookies()),
		Sidecar:        fake,
		Mode:           ModeSignThenPost,
	})
	_, err := adapter.Query(context.Background(), priceQueryRequest())
	if !errors.Is(err, apperr.ErrNoCredential) {
		t.Fatalf("应当是 ErrNoCredential，实际 = %v", err)
	}
	if fake.signCalls != 0 || fake.searchCalls != 0 {
		t.Fatalf("空注入集合时不应调用 sidecar，signCalls = %d，searchCalls = %d",
			fake.signCalls, fake.searchCalls)
	}
}

// TestQunarList_SidecarSearchMode_有注入集合时照常注入 回归保护：
// ModeSidecarSearch 在**有**列表页作用域 cookie 时，注入集合照常传给 sidecar
// （本次改动不得影响正常路径）。
func TestQunarList_SidecarSearchMode_有注入集合时照常注入(t *testing.T) {
	dir := secureTempDir(t)
	fake := &fakeSidecar{
		searchOutput: searchOutput{Status: 200, BodyText: fixtureBody(t)},
	}
	adapter := New(Options{
		CredentialPath: writeCredential(t, dir, sessionCookies()),
		Sidecar:        fake,
		Mode:           ModeSidecarSearch,
	})
	_, err := adapter.Query(context.Background(), priceQueryRequest())
	if err != nil {
		t.Fatalf("ModeSidecarSearch 正常路径应当成功：%v", err)
	}
	if len(fake.lastInput.Cookies) == 0 {
		t.Fatalf("有列表页作用域 cookie 时注入集合不应为空")
	}
	for _, c := range fake.lastInput.Cookies {
		if c.Name == "" {
			t.Fatalf("注入集合里有空名 cookie")
		}
	}
}

// priceQueryRequest 造一个最小查询请求。
func priceQueryRequest() price.QueryRequest {
	return price.QueryRequest{
		Dep:   "北京",
		Arr:   "上海",
		Dates: []string{"2026-12-20"},
	}
}
