package qunarlist

// 本文件是「采集会话 = 发请求会话」这条约束的离线用例：**不触网、不开真浏览器**。
//
// 覆盖：
//   - 注入集合的域作用域判定（cookies.go：域沿用凭证面记录的 Domain）；
//   - signInput.Cookies 确实来自凭证面（同一个凭证面，不是另起一套）；
//   - 凭证里没有可用于列表页的 cookie ⇒ **如实失败**（不造匿名会话硬跑）；
//   - **cookie 注入发生在打开列表页之前**（用假 playwright 桩件驱动真实的 sidecar 脚本）。
//
// 桩件纪律：桩件只记 cookie **名字与域**，**不记 cookie 值** ⇒ 桩件里不含明文；
// 用例里的 cookie 值全是**假值**。

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"flight-mcp/internal/apperr"
	"flight-mcp/internal/credential"
	"flight-mcp/internal/price"
	"flight-mcp/internal/sidecar"
)

// stubPlaywright 是给 sidecar 用的**假 playwright**（桩件）。
//
// 桩件只记调用顺序与 cookie **名字/域**，**不记 cookie 值** ⇒ 桩件里不含明文。
const stubPlaywright = `'use strict';
const fs = require('fs');

function record(event) {
  fs.appendFileSync(process.env.SIDECAR_STUB_EVENTS, JSON.stringify(event) + '\n');
}

class FakePage {
  constructor() { this.handlers = []; }
  on(event, handler) { if (event === 'request') this.handlers.push(handler); }
  removeListener(event, handler) {
    this.handlers = this.handlers.filter((h) => h !== handler);
  }
  async goto(url) {
    record({ op: 'goto', url: String(url) });
    // 页面自己发出的列表请求（探针实测：参数名对就会自动发，6/6 命中）。
    const request = {
      url: () => 'https://m.flight.qunar.com/flight/api/touchInnerList',
      allHeaders: () => Promise.resolve({
        pre: 'FAKE-PRE-VALUE',
        csht: '',
        wps: '21',
        '971383': 'FAKE-TOKEN-VALUE',
      }),
    };
    for (const handler of this.handlers.slice()) handler(request);
  }
  async waitForFunction() {}
  async waitForTimeout() {}
  async evaluate() {
    record({ op: 'evaluate' });
    return 'FAKE-BELLA-VALUE';
  }
}

class FakeContext {
  constructor() { this.page = new FakePage(); }
  async addCookies(list) {
    record({
      op: 'addCookies',
      cookies: (list || []).map((c) => ({ name: c.name, domain: c.domain || '', path: c.path || '' })),
    });
  }
  async newPage() { return this.page; }
}

const fakeBrowser = {
  async newContext() { return new FakeContext(); },
  async close() {},
};

module.exports = { chromium: { launch: async () => fakeBrowser } };
`

// copyFile 复制一个文件（测试夹具准备）。
func copyFile(t *testing.T, src, dst string) {
	t.Helper()
	raw, err := os.ReadFile(src)
	if err != nil {
		t.Fatalf("读源文件失败（%s）：%v", src, err)
	}
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		t.Fatalf("建目录失败：%v", err)
	}
	if err := os.WriteFile(dst, raw, 0o600); err != nil {
		t.Fatalf("写文件失败（%s）：%v", dst, err)
	}
}

// readEvents 读桩件事件日志（每行一个 JSON 对象）。
func readEvents(t *testing.T, path string) []map[string]any {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("读桩件事件失败：%v", err)
	}
	var out []map[string]any
	for _, line := range strings.Split(strings.TrimSpace(string(raw)), "\n") {
		if strings.TrimSpace(line) == "" {
			continue
		}
		var ev map[string]any
		if err := json.Unmarshal([]byte(line), &ev); err != nil {
			t.Fatalf("桩件事件不是合法 JSON：%v", err)
		}
		out = append(out, ev)
	}
	return out
}

// TestScopedSignCookies 覆盖注入集合的域作用域判定。
//
// 域沿用凭证面记录的 Domain：覆盖列表页 host 的才注入；**域为空的不注入**
// （「空域 ⇒ 按列表页 URL 兜底」的跨域入口已取消，见 cookies.go 的文件头注释）。
//
// （本用例的期望集合同步收窄：原「QN3（空域）」也在期望里，那是**空域兜底**
// 的旧行为；派工信 docs/handoff-item23-domain-scoped-session.md §3 要求
// 「域为空 ⇒ 不注入」，故 QN3 移出期望集合。覆盖关系与域覆盖判据未动。）
func TestScopedSignCookies(t *testing.T) {
	cookies := []credential.CookiePair{
		{Name: "JSESSIONID", Value: "FAKE-A", Domain: ".qunar.com", Path: "/"},
		{Name: "QN1", Value: "FAKE-B", Domain: "flight.qunar.com", Path: "/"},
		{Name: "QN2", Value: "FAKE-C", Domain: "m.flight.qunar.com", Path: "/"},
		{Name: "QN3", Value: "FAKE-D", Domain: ""},
		{Name: "PASS", Value: "FAKE-E", Domain: "passport.qunar.com"},
		{Name: "OTHER", Value: "FAKE-F", Domain: ".example.com"},
	}
	got := scopedSignCookies(cookies)
	names := make([]string, 0, len(got))
	for _, c := range got {
		names = append(names, c.Name)
	}
	want := []string{"JSESSIONID", "QN1", "QN2"}
	if strings.Join(names, ",") != strings.Join(want, ",") {
		t.Errorf("注入集合 = %v，期望 %v", names, want)
	}
	// 域原样带出（不规范化、不自造域）。
	if got[0].Domain != ".qunar.com" {
		t.Errorf("cookie 域 = %q，期望原样保留 .qunar.com", got[0].Domain)
	}
}

// TestQunarList_SignInputCookiesFromCredential：注入集合来自 signInput.Cookies，
// 而 signInput.Cookies 来自**凭证面**（第 1 期的凭证加载器），不是另起一套。
func TestQunarList_SignInputCookiesFromCredential(t *testing.T) {
	dir := secureTempDir(t)
	path := writeCredential(t, dir, sessionCookies())
	fake := &fakeSidecar{signOutput: signOutput{Bella: "FAKE-BELLA-VALUE"}}
	adapter := New(Options{CredentialPath: path, Sidecar: fake, Endpoint: "http://127.0.0.1:1"})
	// 端点指不到 ⇒ 会在签名之后失败，但**签名那一步已经拿到输入载荷**。
	_, _ = adapter.Query(context.Background(), price.QueryRequest{
		Dep: "北京", Arr: "上海", Dates: []string{"2026-12-20"},
	})
	if fake.signCalls != 1 {
		t.Fatalf("sidecar sign 调用次数 = %d，期望 1", fake.signCalls)
	}
	got := fake.lastInput.Cookies
	if len(got) != 2 {
		t.Fatalf("注入集合条数 = %d，期望 2", len(got))
	}
	if got[0].Name != "JSESSIONID" || got[1].Name != "QN1" {
		t.Errorf("注入集合 = %s / %s，期望 JSESSIONID / QN1", got[0].Name, got[1].Name)
	}
	if got[0].Domain != ".qunar.com" || got[0].Path != "/" {
		t.Errorf("cookie 的域/路径应原样带出，实际 %q / %q", got[0].Domain, got[0].Path)
	}
}

// TestQunarList_NoUsableCookieFailsHonestly：凭证里的会话 cookie 作用域覆盖不到列表页
// ⇒ 注入集合为空 ⇒ **如实失败**（安静缺席），不造一个匿名会话硬跑。
func TestQunarList_NoUsableCookieFailsHonestly(t *testing.T) {
	dir := secureTempDir(t)
	path := writeCredential(t, dir, []credential.CookiePair{
		{Name: "JSESSIONID", Value: "FAKE-JSESSIONID-VALUE", Domain: "passport.qunar.com", Path: "/"},
	})
	fake := &fakeSidecar{}
	adapter := New(Options{CredentialPath: path, Sidecar: fake})
	_, err := adapter.Query(context.Background(), price.QueryRequest{
		Dep: "北京", Arr: "上海", Dates: []string{"2026-12-20"},
	})
	if err == nil {
		t.Fatal("没有可用 cookie 时应当失败")
	}
	if !errors.Is(err, apperr.ErrNoCredential) {
		t.Fatalf("错误应是 apperr.ErrNoCredential，实际：%v", err)
	}
	if fake.signCalls != 0 {
		t.Errorf("没有可用 cookie 时不得调用 sidecar，实际 sign=%d", fake.signCalls)
	}
}

// TestQunarList_CookieInjectionBeforeListPage 是本轮的核心顺序用例：
// 用**假 playwright 桩件**驱动真实的 sidecar 脚本（main.js + lib/browser.js），
// 断言 ① cookie 注入发生在打开列表页之前；② 注入集合来自 signInput.Cookies；
// ③ 列表页 URL 的参数名是 depCity / arrCity / goDate / from；
// ④ 空值头 csht 被保留。全程离线：不触网、不开真浏览器。
func TestQunarList_CookieInjectionBeforeListPage(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("环境里没有 node，跳过 sidecar 采集顺序用例")
	}
	script := sidecar.DefaultScriptPath()
	if script == "" {
		t.Skip("找不到 sidecar 入口脚本，跳过")
	}
	srcDir := filepath.Dir(script)
	work := t.TempDir()

	// 复制 sidecar 源码（**不复制 node_modules**）：require('playwright') 从脚本所在
	// 目录逐级向上找 ⇒ 临时目录里的桩件优先于仓库里真的 playwright。
	copyFile(t, filepath.Join(srcDir, "main.js"), filepath.Join(work, "main.js"))
	copyFile(t, filepath.Join(srcDir, "lib", "qunar.js"), filepath.Join(work, "lib", "qunar.js"))
	copyFile(t, filepath.Join(srcDir, "lib", "browser.js"), filepath.Join(work, "lib", "browser.js"))
	stubDir := filepath.Join(work, "node_modules", "playwright")
	if err := os.MkdirAll(stubDir, 0o755); err != nil {
		t.Fatalf("建桩件目录失败：%v", err)
	}
	stubPkg := `{"name":"playwright","version":"0.0.0-stub","main":"index.js"}`
	if err := os.WriteFile(filepath.Join(stubDir, "package.json"), []byte(stubPkg), 0o600); err != nil {
		t.Fatalf("写桩件 package.json 失败：%v", err)
	}
	if err := os.WriteFile(filepath.Join(stubDir, "index.js"), []byte(stubPlaywright), 0o600); err != nil {
		t.Fatalf("写桩件失败：%v", err)
	}

	// 输入载荷（**内部协议**：body + cookies，值全是假值）。
	inputPath := filepath.Join(work, "input.json")
	outputPath := filepath.Join(work, "output.json")
	rawInput, err := json.Marshal(map[string]any{
		"body": map[string]any{
			"depCity": "北京",
			"arrCity": "杭州",
			"goDate":  "2026-12-20",
			"from":    "touch_index_search",
		},
		"cookies": []map[string]any{
			{"name": "JSESSIONID", "value": "FAKE-JSESSIONID-VALUE", "domain": ".qunar.com", "path": "/"},
			{"name": "QN1", "value": "FAKE-QN1-VALUE", "domain": ".qunar.com", "path": "/"},
		},
	})
	if err != nil {
		t.Fatalf("序列化输入载荷失败：%v", err)
	}
	if err := os.WriteFile(inputPath, rawInput, 0o600); err != nil {
		t.Fatalf("写输入载荷失败：%v", err)
	}

	eventsPath := filepath.Join(work, "events.jsonl")
	reqRaw, err := json.Marshal(map[string]any{
		"jsonrpc": "2.0",
		"id":      1,
		"method":  "sign",
		"params":  map[string]any{"inputPath": inputPath, "outputPath": outputPath},
	})
	if err != nil {
		t.Fatalf("序列化 JSON-RPC 请求失败：%v", err)
	}

	cmd := exec.Command(node, filepath.Join(work, "main.js"))
	cmd.Env = append(os.Environ(), "SIDECAR_STUB_EVENTS="+eventsPath)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	stdin, err := cmd.StdinPipe()
	if err != nil {
		t.Fatalf("取 stdin 失败：%v", err)
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatalf("取 stdout 失败：%v", err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatalf("启动 sidecar 失败：%v", err)
	}
	if _, err := stdin.Write(append(reqRaw, '\n')); err != nil {
		t.Fatalf("写 JSON-RPC 请求失败：%v", err)
	}
	// **先读完响应再关 stdin**：否则整段响应会被丢掉。
	reader := bufio.NewReader(stdout)
	respLine, err := reader.ReadString('\n')
	if err != nil {
		t.Fatalf("读 sidecar 响应失败：%v（stderr：%s）", err, stderr.String())
	}
	_ = stdin.Close()
	if err := cmd.Wait(); err != nil {
		t.Fatalf("sidecar 退出码异常：%v（stderr：%s）", err, stderr.String())
	}

	var reply struct {
		Result struct {
			OK bool `json:"ok"`
		} `json:"result"`
		Error *struct {
			Message string `json:"message"`
		} `json:"error"`
	}
	if err := json.Unmarshal([]byte(strings.TrimSpace(respLine)), &reply); err != nil {
		t.Fatalf("sidecar 响应不是合法 JSON：%v（原文：%s）", err, respLine)
	}
	if reply.Error != nil {
		t.Fatalf("sidecar 报错：%s", reply.Error.Message)
	}
	if !reply.Result.OK {
		t.Fatal("sidecar 没有返回 ok")
	}

	// —— 桩件事件：注入顺序 ——
	events := readEvents(t, eventsPath)
	addIdx, gotoIdx := -1, -1
	for i, ev := range events {
		switch ev["op"] {
		case "addCookies":
			addIdx = i
		case "goto":
			gotoIdx = i
		}
	}
	if addIdx < 0 {
		t.Fatal("桩件没记到 addCookies：cookie 没有被注入浏览器上下文")
	}
	if gotoIdx < 0 {
		t.Fatal("桩件没记到 goto：列表页没被打开")
	}
	if addIdx > gotoIdx {
		t.Errorf("cookie 注入必须发生在打开列表页之前（addCookies@%d，goto@%d）", addIdx, gotoIdx)
	}

	// —— 注入集合来自 signInput.Cookies ——
	injected, _ := events[addIdx]["cookies"].([]any)
	names := make([]string, 0, len(injected))
	for _, item := range injected {
		m, _ := item.(map[string]any)
		name, _ := m["name"].(string)
		names = append(names, name)
	}
	if strings.Join(names, ",") != "JSESSIONID,QN1" {
		t.Errorf("注入的 cookie = %v，期望 [JSESSIONID QN1]（来自 signInput.Cookies）", names)
	}

	// —— 列表页 URL 的参数名 ——
	rawURL, _ := events[gotoIdx]["url"].(string)
	parsed, err := url.Parse(rawURL)
	if err != nil {
		t.Fatalf("解析列表页 URL 失败：%v", err)
	}
	query := parsed.Query()
	for key, want := range map[string]string{
		"depCity": "北京",
		"arrCity": "杭州",
		"goDate":  "2026-12-20",
		"from":    "touch_index_search",
	} {
		if got := query.Get(key); got != want {
			t.Errorf("列表页 URL 的 %s = %q，期望 %q", key, got, want)
		}
	}
	keys := make([]string, 0, len(query))
	for key := range query {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	if strings.Join(keys, ",") != "arrCity,depCity,from,goDate" {
		t.Errorf("列表页 URL 的参数名集合 = %v，期望 [arrCity depCity from goDate]", keys)
	}

	// —— 签名载荷：空值头 csht 必须保留 ——
	rawOut, err := os.ReadFile(outputPath)
	if err != nil {
		t.Fatalf("读签名载荷失败：%v", err)
	}
	var out struct {
		Bella   string            `json:"bella"`
		Headers map[string]string `json:"headers"`
	}
	if err := json.Unmarshal(rawOut, &out); err != nil {
		t.Fatalf("解析签名载荷失败：%v", err)
	}
	if out.Bella != "FAKE-BELLA-VALUE" {
		t.Errorf("Bella = %q，期望 FAKE-BELLA-VALUE", out.Bella)
	}
	if out.Headers["pre"] != "FAKE-PRE-VALUE" {
		t.Errorf("pre 头 = %q，期望 FAKE-PRE-VALUE", out.Headers["pre"])
	}
	if value, ok := out.Headers["csht"]; !ok || value != "" {
		t.Errorf("空值头 csht 必须保留（存在=%v，值=%q）", ok, value)
	}
	if out.Headers["wps"] != "21" {
		t.Errorf("wps 头 = %q，期望 21", out.Headers["wps"])
	}
	if out.Headers["971383"] != "FAKE-TOKEN-VALUE" {
		t.Errorf("随机名 token 头 = %q，期望 FAKE-TOKEN-VALUE", out.Headers["971383"])
	}

	// —— 明文纪律：cookie 值不得出现在 stdout / 桩件事件里 ——
	if strings.Contains(respLine, "FAKE-JSESSIONID-VALUE") {
		t.Error("sidecar 的 stdout 出现了 cookie 明文")
	}
	rawEvents, err := os.ReadFile(eventsPath)
	if err != nil {
		t.Fatalf("读桩件事件失败：%v", err)
	}
	if strings.Contains(string(rawEvents), "FAKE-JSESSIONID-VALUE") {
		t.Error("桩件事件里出现了 cookie 明文")
	}
}
