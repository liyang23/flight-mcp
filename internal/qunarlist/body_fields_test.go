package qunarlist

import (
	"testing"
	"time"
)

// 本文件钉住「Go 侧 buildBody 与上游前端源码逐字段对齐」这个结论。
//
// ## 事实来源（上游前端源码，非推测）
//
// 上游 m 站列表页的前端 bundle（`q.qunarzz.com/flight_touch_react/prd/index_*.js`）
// 里，发起列表请求的代码原文是：
//
//	function S(e,t){
//	  var n = e.sort || 5;
//	  ...
//	  E = request({
//	    url: GET_FLIGHT_LIST_URL,                       // "/flight/api/touchInnerList"
//	    headers: {wps: ...},
//	    data: JSON.stringify(Object.assign(e, {
//	      startNum: 0,
//	      sort: n,
//	      r: u,                                          // u = (new Date).getTime()
//	      _v: 2,
//	      underageOption: ""+(e.child>0?"CHD":"")+(e.baby>0?",INF":""),
//	      st: GodEye.getST()
//	    })),
//	    type: "json", contentType: "application/json", method: "post"
//	  })
//
// 其中 `e` 是页面的 queryData：
//
//	var i = location.query || {};
//	var s = (i.depCity && i.arrCity) ? i : H();
//	s.firstRequest = true;
//
// ⇒ **页面自发 body 的字段集 = URL query 参数 + 上面那 6 个固定字段**。
//
// `GodEye.getST()` 的实现（同一 bundle 里的埋点模块）：
//
//	var a = o.getTime(), f = false, l = "";
//	t.getTime = o.getTime;
//	t.getST = function(){ return l };
//
// 该模块内 `l` 初始化为 `""` 且**没有任何后续赋值** ⇒ **getST() 恒返回空串**。
//
// ## 与 Go 侧的两处已知差异（上游都不校验）
//
//  1. `st`：页面发 `""`，Go 发毫秒时间戳。
//  2. `from`：页面首屏**不带**（URL 里没有 from 就没有），Go 硬编码 "touch_index_search"。
//     —— yaml（reference/channel-facts.yaml）把 from 登记为固定值，说明「带 from」的
//     请求是被验证过能工作的。
//
// ⇒ Go 侧写法的**上游接受性有实跑证据**：
// `docs/handoff-item23-live-verify-round4-report.md` 记录 ModeSignThenPost 真机
// 拿到 `code=0` 与完整 flights ⇒ 上述两个差异字段不影响上游判定。
//
// 本文件的作用是：**把这些事实钉成断言**，防止 buildBody 以后漂移。
// 它**不**断言 Go 的写法与页面逐字节相同（那不是事实），只断言「字段集与取值语义」对齐。

// TestBuildBody_字段集与上游前端源码对齐 断言 buildBody 的字段集与取值语义
// 与上游前端源码构造的请求体一致（依据见本文件头部的事实来源）。
func TestBuildBody_字段集与上游前端源码对齐(t *testing.T) {
	now := time.UnixMilli(1_700_000_000_123).UTC()
	body := buildBody("北京", "上海", "2026-12-20", now)

	// 页面自发的固定字段（源码 Object.assign 里那 6 个）+ queryData 带进来的字段。
	want := map[string]any{
		// —— queryData（来自 location.query）——
		"depCity": "北京",
		"arrCity": "上海",
		"goDate":  "2026-12-20",
		// firstRequest 由页面自己置 true（s.firstRequest = true）
		"firstRequest": true,
		// —— Object.assign 里的 6 个固定字段 ——
		"startNum":       0,
		"sort":           5, // 源码：var n = e.sort || 5
		"r":              now.UnixMilli(),
		"_v":             2,
		"underageOption": "", // 成人票：child/baby 均为 0 ⇒ "" + "" + ""
		// —— Go 侧按 yaml 登记额外带的字段（上游不校验，见本文件头）——
		"from": "touch_index_search",
		"st":   now.UnixMilli(),
	}

	if len(body) != len(want) {
		t.Fatalf("请求体字段数 = %d，期望 = %d；实际字段 = %v", len(body), len(want), keysOf(body))
	}
	for key, expected := range want {
		got, ok := body[key]
		if !ok {
			t.Fatalf("请求体缺字段 %q；实际字段 = %v", key, keysOf(body))
		}
		if got != expected {
			t.Fatalf("字段 %q = %#v，期望 %#v", key, got, expected)
		}
	}
}

// TestBuildBody_不含上游明确不需要的字段 断言 Go 侧**不**带 yaml 里标为
// 「实测不是服务端必需」的 __m__，也不带页面自发的任何 Bella（签名由 sidecar 在
// 签名阶段补，不在 buildBody 里）。
func TestBuildBody_不含上游明确不需要的字段(t *testing.T) {
	body := buildBody("北京", "上海", "2026-12-20", time.UnixMilli(1))

	if _, ok := body["__m__"]; ok {
		t.Fatalf("请求体不应带 __m__（yaml 登记：实测不是服务端必需）")
	}
	if _, ok := body["Bella"]; ok {
		t.Fatalf("请求体不应带 Bella（签名由 sidecar 在签名阶段补，不在 buildBody 里）")
	}
}

// TestBuildBody_时间戳字段同源 断言 r 与 st 用的是**同一个** now（上游源码里
// r = (new Date).getTime()，st = GodEye.getST()；Go 侧两者都取 now.UnixMilli()）。
//
// 注：上游的 st 恒为 ""，Go 侧是毫秒时间戳 —— 这个差异被
// TestBuildBody_字段集与上游前端源码对齐 的头注显式记录，**是已知且被接受的**。
func TestBuildBody_时间戳字段同源(t *testing.T) {
	now := time.UnixMilli(1_700_000_000_123).UTC()
	body := buildBody("北京", "上海", "2026-12-20", now)

	r, ok := body["r"].(int64)
	if !ok {
		t.Fatalf("r 的类型 = %T，期望 int64", body["r"])
	}
	st, ok := body["st"].(int64)
	if !ok {
		t.Fatalf("st 的类型 = %T，期望 int64", body["st"])
	}
	if r != st {
		t.Fatalf("r = %d，st = %d；两者应当同源（同一次 now）", r, st)
	}
	if r != now.UnixMilli() {
		t.Fatalf("r = %d，期望 = %d", r, now.UnixMilli())
	}
}

// keysOf 返回 map 的键（用于失败文案里展示实际字段集）。
func keysOf(m map[string]any) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	return out
}
