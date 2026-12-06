package sidecar

// 本文件是 sidecar 客户端的离线用例：**不 spawn 真 node、不起浏览器**。
//
// 假 sidecar 用**测试二进制自己**扮演（TestMain 里按环境变量分流），
// 于是用例不依赖本机是否装了 node / playwright。

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"
)

// fakeEnv 是让测试二进制扮演假 sidecar 的开关。
const fakeEnv = "FLIGHT_MCP_TEST_FAKE_SIDECAR"

// TestMain 分流：被当成 sidecar 启动时跑假协议，否则跑正常用例。
func TestMain(m *testing.M) {
	if os.Getenv(fakeEnv) == "1" {
		runFakeSidecar()
		return
	}
	os.Exit(m.Run())
}

// runFakeSidecar 是一个最小的 JSON-RPC 服务端（stdio）。
func runFakeSidecar() {
	scanner := bufio.NewScanner(os.Stdin)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		var req map[string]any
		if err := json.Unmarshal([]byte(line), &req); err != nil {
			continue
		}
		id := req["id"]
		method, _ := req["method"].(string)
		switch method {
		case "ping":
			emit(map[string]any{"jsonrpc": "2.0", "id": id, "result": map[string]any{
				"ok": true, "name": "fake-sidecar", "version": "0.0.1",
				"protocol": "jsonrpc-2.0-ndjson",
			}})
		case "boom":
			emit(map[string]any{"jsonrpc": "2.0", "id": id, "error": map[string]any{
				"code": -32000, "message": "假错误",
			}})
		case "slow":
			time.Sleep(3 * time.Second)
			emit(map[string]any{"jsonrpc": "2.0", "id": id, "result": map[string]any{"ok": true}})
		default:
			emit(map[string]any{"jsonrpc": "2.0", "id": id, "result": map[string]any{"ok": true}})
		}
	}
}

// emit 写一行 JSON-RPC 响应。
func emit(value map[string]any) {
	raw, err := json.Marshal(value)
	if err != nil {
		return
	}
	fmt.Println(string(raw))
}

// newFakeClient 造一个连到假 sidecar 的客户端。
func newFakeClient(t *testing.T, timeout time.Duration) *Client {
	t.Helper()
	t.Setenv(fakeEnv, "1")
	return New(Options{
		// 用测试二进制自己当 node；脚本参数只是个占位（假 sidecar 不看它）。
		NodePath:   os.Args[0],
		ScriptPath: "fake-sidecar.js",
		Timeout:    timeout,
	})
}

// TestClient_Ping：握手往返。
func TestClient_Ping(t *testing.T) {
	client := newFakeClient(t, 5*time.Second)
	defer func() { _ = client.Close() }()

	res, err := client.Ping(context.Background())
	if err != nil {
		t.Fatalf("ping 失败：%v", err)
	}
	if !res.OK {
		t.Error("ping 应当返回 ok=true")
	}
	if res.Name != "fake-sidecar" {
		t.Errorf("name = %q，期望 fake-sidecar", res.Name)
	}
	if res.Protocol != "jsonrpc-2.0-ndjson" {
		t.Errorf("protocol = %q，期望 jsonrpc-2.0-ndjson", res.Protocol)
	}
}

// TestClient_RemoteError：sidecar 回错误对象 ⇒ ErrRemote。
func TestClient_RemoteError(t *testing.T) {
	client := newFakeClient(t, 5*time.Second)
	defer func() { _ = client.Close() }()

	var res Result
	err := client.Call(context.Background(), "boom", nil, &res)
	if err == nil {
		t.Fatal("远端错误应当返回错误")
	}
	if !errors.Is(err, ErrRemote) {
		t.Errorf("错误应是 ErrRemote，实际：%v", err)
	}
	if !strings.Contains(err.Error(), "假错误") {
		t.Errorf("错误文案应带上远端消息，实际：%v", err)
	}
}

// TestClient_Timeout：sidecar 不回 ⇒ 超时（ErrTimeout）。
func TestClient_Timeout(t *testing.T) {
	client := newFakeClient(t, 300*time.Millisecond)
	defer func() { _ = client.Close() }()

	var res Result
	err := client.Call(context.Background(), "slow", nil, &res)
	if err == nil {
		t.Fatal("超时应返回错误")
	}
	if !errors.Is(err, ErrTimeout) {
		t.Errorf("错误应是 ErrTimeout，实际：%v", err)
	}
}

// TestClient_NotReady：进程起不来 ⇒ ErrNotReady。
func TestClient_NotReady(t *testing.T) {
	client := New(Options{
		NodePath:   "/nonexistent/node-binary",
		ScriptPath: "fake-sidecar.js",
		Timeout:    2 * time.Second,
	})
	defer func() { _ = client.Close() }()

	_, err := client.Ping(context.Background())
	if err == nil {
		t.Fatal("进程起不来时应当返回错误")
	}
	if !errors.Is(err, ErrNotReady) {
		t.Errorf("错误应是 ErrNotReady，实际：%v", err)
	}
}

// TestClient_Closed：关闭后再调用 ⇒ ErrClosed。
func TestClient_Closed(t *testing.T) {
	client := newFakeClient(t, 5*time.Second)
	if err := client.Close(); err != nil {
		t.Fatalf("关闭失败：%v", err)
	}
	if _, err := client.Ping(context.Background()); !errors.Is(err, ErrClosed) {
		t.Errorf("错误应是 ErrClosed，实际：%v", err)
	}
}

// TestDefaultScriptPath：默认脚本路径指向仓库里的 sidecar 入口。
func TestDefaultScriptPath(t *testing.T) {
	path := DefaultScriptPath()
	if path == "" {
		t.Skip("当前构建取不到仓库根（-trimpath 之类），跳过")
	}
	if !strings.HasSuffix(path, DefaultScriptRelPath) {
		t.Errorf("默认脚本路径 = %q，期望以 %q 结尾", path, DefaultScriptRelPath)
	}
}

// TestWriteReadFile：载荷文件的权限必须是 0600。
func TestWriteReadFile(t *testing.T) {
	dir := t.TempDir()
	path := dir + "/payload.json"
	if err := WriteFile(path, map[string]any{"a": 1}); err != nil {
		t.Fatalf("写载荷失败：%v", err)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatalf("读载荷信息失败：%v", err)
	}
	if perm := info.Mode().Perm(); perm != FileMode {
		t.Errorf("载荷文件权限 = %04o，期望 %04o", perm, FileMode)
	}
	var out map[string]any
	if err := ReadFile(path, &out); err != nil {
		t.Fatalf("读载荷失败：%v", err)
	}
	if out["a"] != float64(1) {
		t.Errorf("载荷内容 = %v，期望 a=1", out)
	}
}
