package qunarlist

// 本文件是解码器的**安全护栏**用例：把「不得执行上游下发的代码」这条红线
// 变成机器可判的断言，而不是只写在注释里。
//
// 为什么需要它（2026-12-07 真机验证，见 docs/handoff-item23-r5-decode-report.md）：
//
//	上游响应里带一段解码 JS 源码，页面靠 `eval` 它来解 `data` 字段。
//	那段源码**检测 `navigator.webdriver === true`** ⇒ 命中就进**死循环**
//	⇒ 渲染进程崩溃（Playwright 报 "Target crashed" / 渲染进程 OOM）。
//
//	两条不可越界的边界：
//
//  1. **Go 侧不得 eval 上游下发的代码** —— 那是执行远端代码（等于把上游的
//     字节变成进程里的指令）。本包的做法是**复刻算法**（decode.go），
//     不解析、不 eval 上游下发的脚本；
//  2. **浏览器侧只让页面自己 eval** —— sidecar 只调 `window.Bella`，
//     页面自己的 `Judge.doom` 去 eval 那是上游页面自己的行为（见
//     scripts/qunar-bella-sidecar/test/selftest.js 里的对偶断言）。
//
// 本文件**不执行任何上游代码、不触网、不起浏览器**。

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// stripGoComments 剥掉注释后返回 Go 源码。
//
// 剥注释的原因与 JS 侧自检同一条理由：**注释里可以写这段说明**（"不得 eval 上游代码"），
// 但**代码里**出现就是红线。
func stripGoComments(src string) string {
	var out strings.Builder
	for _, line := range strings.Split(src, "\n") {
		if idx := strings.Index(line, "//"); idx >= 0 {
			// 粗判：// 前半段里有引号 ⇒ 当作字符串里的 //（如 URL），不剥。
			if !strings.Contains(line[:idx], `"`) {
				line = line[:idx]
			}
		}
		out.WriteString(line)
		out.WriteString("\n")
	}
	// 块注释 /* ... */（本仓库不用嵌套，按非贪婪匹配即可）。
	text := out.String()
	for {
		start := strings.Index(text, "/*")
		if start < 0 {
			break
		}
		end := strings.Index(text[start:], "*/")
		if end < 0 {
			text = text[:start]
			break
		}
		text = text[:start] + text[start+end+2:]
	}
	return text
}

// TestNoEvalOfUpstreamScript 断言：本包（Go 侧）**不 eval 上游下发的脚本**。
//
// 断言方式：静态扫描本包所有 .go 文件，代码里（剥掉注释后）不得出现
// `eval(` / `goja` / `otto.` / `v8go` / `quickjs` 这类「执行脚本」的东西。
//
// 本测试文件自身**排除在外**：它要写出这些字面量才能断言它们不存在。
func TestNoEvalOfUpstreamScript(t *testing.T) {
	entries, err := os.ReadDir(".")
	if err != nil {
		t.Fatalf("读包目录失败：%v", err)
	}
	const self = "decode_safety_test.go"
	redLines := []string{"eval(", "goja", "otto.", "v8go", "quickjs"}
	for _, e := range entries {
		name := e.Name()
		if e.IsDir() || !strings.HasSuffix(name, ".go") || name == self {
			continue
		}
		raw, err := os.ReadFile(filepath.Join(".", name))
		if err != nil {
			t.Fatalf("读 %s 失败：%v", name, err)
		}
		code := stripGoComments(string(raw))
		for _, red := range redLines {
			if strings.Contains(code, red) {
				t.Errorf("%s 的代码里出现了 %q —— Go 侧只复刻算法，不得执行上游下发的代码",
					name, red)
			}
		}
	}
}

// TestDecodeIgnoresUpstreamScriptField 断言：响应里**带着**上游下发的脚本字段时，
// 解码行为与不带它时**完全一致** —— 证明解码走的是复刻算法，不是脚本。
//
// 具体做法：
//
//  1. 同一份自造载荷，分别拼「带脚本字段」与「不带脚本字段」两份响应；
//  2. 两者解出的航班条数与关键字段必须一致；
//  3. 再把 `data` 换成解不开的串 —— 此时**即便**带着脚本字段，也必须**如实报错**，
//     不允许出现「有脚本就换个路子解」的旁路。
//
// 夹具**全部自造**（与 decode_test.go 同纪律）：脚本字段的值是 `FAKE-*` 假串，
// 真实上游载荷与真实脚本源码不进任何 _test.go。
func TestDecodeIgnoresUpstreamScriptField(t *testing.T) {
	const fakeScript = "FAKE-UPSTREAM-SCRIPT-SOURCE"

	plain := syntheticPayload()
	encoded := encodeSample(plain, decodeChunkSize, decodeBlockSize)

	withScript := marshalResponseWith(t, encoded, fakeScript)
	withoutScript := marshalResponseWith(t, encoded, "")

	flightsWith, err := parseResponse(withScript)
	if err != nil {
		t.Fatalf("带脚本字段时应当照常解出航班：%v", err)
	}
	flightsWithout, err := parseResponse(withoutScript)
	if err != nil {
		t.Fatalf("不带脚本字段时应当照常解出航班：%v", err)
	}

	if len(flightsWith) != len(flightsWithout) {
		t.Fatalf("带 / 不带脚本字段解出的条数不同：%d vs %d",
			len(flightsWith), len(flightsWithout))
	}
	if len(flightsWith) == 0 {
		t.Fatalf("自造载荷应当解出航班，实际 0 条")
	}
	for i := range flightsWith {
		if flightsWith[i] != flightsWithout[i] {
			t.Fatalf("第 %d 条在带 / 不带脚本字段时不一致：%+v vs %+v",
				i, flightsWith[i], flightsWithout[i])
		}
	}

	// 解不开时即便带着脚本字段，也必须如实报错（不得借脚本另开旁路）。
	broken := marshalResponseWith(t, "这不是编码串", fakeScript)
	flights, err := parseResponse(broken)
	if err == nil {
		t.Fatalf("解不开且带着脚本字段时应当报错，实际返回 %d 条", len(flights))
	}
	if flights != nil {
		t.Errorf("解不开时不应返回航班，实际返回 %d 条", len(flights))
	}
}

// marshalResponseWith 把 `data` 装进上游那种响应外壳；script 非空时额外带一个
// 上游下发脚本字段（字段名与上游一致：响应顶层的 t1000）。
func marshalResponseWith(t *testing.T, encoded, script string) []byte {
	t.Helper()
	payload := map[string]any{
		"code": 0,
		"ret":  true,
		"msg":  "OK",
		"data": encoded,
	}
	if script != "" {
		payload["t1000"] = script
	}
	raw, err := json.Marshal(payload)
	if err != nil {
		t.Fatalf("拼响应体失败：%v", err)
	}
	return raw
}
