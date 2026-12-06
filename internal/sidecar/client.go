// Package sidecar 是 Node/Playwright sidecar 的 stdio JSON-RPC 客户端。
//
// 协议：一行一个 JSON 对象（NDJSON），请求与响应都是 JSON-RPC 2.0 的形状。
//
//	请求：{"jsonrpc":"2.0","id":1,"method":"sign","params":{"inputPath":"…","outputPath":"…"}}
//	成功：{"jsonrpc":"2.0","id":1,"result":{"ok":true,"fingerprint":"ab12cd34"}}
//	失败：{"jsonrpc":"2.0","id":1,"error":{"code":-32000,"message":"…"}}
//
// # 密钥面纪律（C-3 / C-4）
//
// JSON-RPC 通道上**只走控制数据**：方法名、ok、指纹、错误分类。
// Bella / pre / Cookie / 请求体 / 响应体这些载荷一律走 **0600 文件**（仓库外的临时目录），
// 由本包的调用方（internal/qunarlist）负责创建与销毁。
// sidecar 自己的 stdout / stderr 也不得出现明文 —— 客户端只把 stderr 记成
// 「末几行 + 长度」用于诊断，且**不**把它拼进对外错误文案。
//
// # 生命周期
//
// 进程**懒启动**：New 只登记参数，第一次 Call 才 spawn；Close 负责收掉进程。
package sidecar

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"
)

const (
	// DefaultTimeout 是单次调用的默认超时（缺口报告 §4 第 2 期：sidecar 超时 20s）。
	DefaultTimeout = 20 * time.Second

	// DefaultScriptRelPath 是 sidecar 入口脚本相对仓库根的路径。
	DefaultScriptRelPath = "scripts/qunar-bella-sidecar/main.js"

	// maxLineBytes 是单行 JSON 的长度上限（协议通道只走控制数据，不会有大载荷）。
	maxLineBytes = 1 << 20

	// maxStderrLines 是保留的 stderr 行数（诊断用）。
	maxStderrLines = 20

	// maxStderrLineLen 是单行 stderr 的长度上限。
	maxStderrLineLen = 200
)

// 失败原因（调用方用 errors.Is 判定）。
var (
	// ErrNotReady 表示 sidecar 进程没起来、或者已经退出（管道关闭）。
	ErrNotReady = errors.New("sidecar 未就绪")
	// ErrTimeout 表示本次调用超过预算。
	ErrTimeout = errors.New("sidecar 调用超时")
	// ErrRemote 表示 sidecar 返回了 JSON-RPC 错误对象。
	ErrRemote = errors.New("sidecar 返回错误")
	// ErrClosed 表示客户端已被关闭。
	ErrClosed = errors.New("sidecar 客户端已关闭")
)

// Result 是 sidecar 成功响应的 result 体。
//
// 这里只有控制数据：指纹可以进日志与响应，其余字段一律不是载荷。
type Result struct {
	// OK 是 sidecar 的成功标志。
	OK bool `json:"ok"`
	// Fingerprint 是 sha256 前 8 位指纹（可进日志）。
	Fingerprint string `json:"fingerprint,omitempty"`
	// Name / Version / Protocol 只在 ping 的响应里出现。
	Name     string `json:"name,omitempty"`
	Version  string `json:"version,omitempty"`
	Protocol string `json:"protocol,omitempty"`
}

// rpcResponse 是 JSON-RPC 响应体。
type rpcResponse struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Result  json.RawMessage `json:"result"`
	Error   *rpcError       `json:"error"`
}

// rpcError 是 JSON-RPC 错误对象。
type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

// Options 是客户端参数。
type Options struct {
	// ScriptPath 是 sidecar 入口脚本路径；空表示用 DefaultScriptPath()。
	ScriptPath string
	// NodePath 是 node 可执行文件路径；空表示用 PATH 里的 node。
	NodePath string
	// WorkDir 是 sidecar 进程的工作目录；空表示用脚本所在目录。
	WorkDir string
	// Timeout 是单次调用超时；零表示 DefaultTimeout。
	Timeout time.Duration
}

// Client 是 sidecar 的 stdio JSON-RPC 客户端（零值不可用，用 New 创建）。
type Client struct {
	opts Options

	mu      sync.Mutex
	started bool
	closed  bool
	cmd     *exec.Cmd
	stdin   io.WriteCloser
	stdout  *bufio.Reader
	writeMu sync.Mutex

	pendingMu sync.Mutex
	pending   map[int64]chan *rpcResponse
	nextID    int64

	stderrMu sync.Mutex
	stderr   []string
}

// New 造一个客户端：**不启动进程**（第一次 Call 时懒启动）。
func New(opts Options) *Client {
	if opts.Timeout <= 0 {
		opts.Timeout = DefaultTimeout
	}
	return &Client{opts: opts, pending: map[int64]chan *rpcResponse{}}
}

// Ping 做一次离线握手（sidecar 不起浏览器、不触网）。
func (c *Client) Ping(ctx context.Context) (Result, error) {
	var out Result
	err := c.Call(ctx, "ping", map[string]any{}, &out)
	return out, err
}

// Sign 让 sidecar 算签名：输入从 inputPath 读，签名载荷写到 outputPath（0600）。
//
// 两个路径都由调用方在**仓库外**的临时目录里创建。
func (c *Client) Sign(ctx context.Context, inputPath, outputPath string) (Result, error) {
	var out Result
	err := c.Call(ctx, "sign", map[string]any{
		"inputPath":  inputPath,
		"outputPath": outputPath,
	}, &out)
	return out, err
}

// Search 让 sidecar 算签名**并**发列表请求：响应写到 outputPath（0600）。
func (c *Client) Search(ctx context.Context, inputPath, outputPath string) (Result, error) {
	var out Result
	err := c.Call(ctx, "search", map[string]any{
		"inputPath":  inputPath,
		"outputPath": outputPath,
	}, &out)
	return out, err
}

// Close 收掉 sidecar 进程。
func (c *Client) Close() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.closed = true
	if c.stdin != nil {
		_ = c.stdin.Close()
	}
	if c.cmd != nil && c.cmd.Process != nil {
		_ = c.cmd.Process.Kill()
		_, _ = c.cmd.Process.Wait()
	}
	c.started = false
	return nil
}

// Call 发一次 JSON-RPC 调用，结果写进 out（out 可为 nil）。
func (c *Client) Call(ctx context.Context, method string, params map[string]any, out *Result) error {
	c.mu.Lock()
	if c.closed {
		c.mu.Unlock()
		return ErrClosed
	}
	if err := c.startLocked(); err != nil {
		c.mu.Unlock()
		return err
	}
	c.mu.Unlock()

	callCtx, cancel := context.WithTimeout(ctx, c.opts.Timeout)
	defer cancel()

	id := c.reserveID()
	ch := make(chan *rpcResponse, 1)
	c.addPending(id, ch)
	defer c.removePending(id)

	if params == nil {
		params = map[string]any{}
	}
	payload := map[string]any{
		"jsonrpc": "2.0",
		"id":      id,
		"method":  method,
		"params":  params,
	}
	raw, err := json.Marshal(payload)
	if err != nil {
		return fmt.Errorf("序列化 sidecar 请求失败：%w", err)
	}
	raw = append(raw, '\n')

	c.writeMu.Lock()
	_, writeErr := c.stdin.Write(raw)
	c.writeMu.Unlock()
	if writeErr != nil {
		return fmt.Errorf("%w：写 sidecar 请求失败：%v", ErrNotReady, writeErr)
	}

	select {
	case resp := <-ch:
		if resp == nil {
			return ErrNotReady
		}
		if resp.Error != nil {
			return fmt.Errorf("%w：%s", ErrRemote, sanitizeMessage(resp.Error.Message))
		}
		if out != nil && len(resp.Result) > 0 {
			if err := json.Unmarshal(resp.Result, out); err != nil {
				return fmt.Errorf("解析 sidecar 响应失败：%w", err)
			}
		}
		return nil
	case <-callCtx.Done():
		if errors.Is(callCtx.Err(), context.DeadlineExceeded) {
			return fmt.Errorf("%w：%s 超过 %s 预算", ErrTimeout, method, c.opts.Timeout)
		}
		return fmt.Errorf("%w：%s 被取消", ErrNotReady, method)
	}
}

// startLocked 启动 sidecar 进程（调用方必须持有 c.mu）。
func (c *Client) startLocked() error {
	if c.started {
		return nil
	}
	script := c.opts.ScriptPath
	if script == "" {
		script = DefaultScriptPath()
	}
	if script == "" {
		return fmt.Errorf("%w：找不到 sidecar 入口脚本", ErrNotReady)
	}
	node := c.opts.NodePath
	if node == "" {
		node = "node"
	}
	cmd := exec.Command(node, script)
	cmd.Dir = c.opts.WorkDir
	if cmd.Dir == "" {
		cmd.Dir = filepath.Dir(script)
	}
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return fmt.Errorf("%w：%v", ErrNotReady, err)
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return fmt.Errorf("%w：%v", ErrNotReady, err)
	}
	stderrPipe, err := cmd.StderrPipe()
	if err != nil {
		return fmt.Errorf("%w：%v", ErrNotReady, err)
	}
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("%w：启动 sidecar 失败：%v", ErrNotReady, err)
	}
	c.cmd = cmd
	c.stdin = stdin
	c.stdout = bufio.NewReaderSize(stdout, 64*1024)
	c.started = true

	go c.readLoop()
	go c.stderrLoop(stderrPipe)
	return nil
}

// readLoop 读 stdout 的 JSON-RPC 响应行并派发给等待方。
func (c *Client) readLoop() {
	scanner := bufio.NewScanner(c.stdout)
	scanner.Buffer(make([]byte, 0, 64*1024), maxLineBytes)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		var resp rpcResponse
		if err := json.Unmarshal([]byte(line), &resp); err != nil {
			continue
		}
		id := parseID(resp.ID)
		if id == 0 {
			continue
		}
		c.pendingMu.Lock()
		ch, ok := c.pending[id]
		delete(c.pending, id)
		c.pendingMu.Unlock()
		if ok {
			ch <- &resp
		}
	}
	// stdout 关闭 ⇒ sidecar 进程退出：把还在等的调用全部判为未就绪。
	c.failPending(ErrNotReady)
}

// stderrLoop 收集 sidecar 的 stderr（**只留末几行、每行截断**，用于诊断）。
//
// sidecar 保证 stderr 不含凭证明文；即便如此，这里也不把它拼进对外错误文案。
func (c *Client) stderrLoop(r io.Reader) {
	scanner := bufio.NewScanner(r)
	scanner.Buffer(make([]byte, 0, 64*1024), maxLineBytes)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		if len(line) > maxStderrLineLen {
			line = line[:maxStderrLineLen] + "…"
		}
		c.stderrMu.Lock()
		c.stderr = append(c.stderr, line)
		if len(c.stderr) > maxStderrLines {
			c.stderr = c.stderr[len(c.stderr)-maxStderrLines:]
		}
		c.stderrMu.Unlock()
	}
}

// StderrTail 返回 sidecar 最近的 stderr 行（诊断用，可能为空）。
func (c *Client) StderrTail() []string {
	c.stderrMu.Lock()
	defer c.stderrMu.Unlock()
	out := make([]string, len(c.stderr))
	copy(out, c.stderr)
	return out
}

// reserveID 分配一个请求号。
func (c *Client) reserveID() int64 {
	c.pendingMu.Lock()
	defer c.pendingMu.Unlock()
	c.nextID++
	return c.nextID
}

// addPending 登记一个等待中的调用。
func (c *Client) addPending(id int64, ch chan *rpcResponse) {
	c.pendingMu.Lock()
	defer c.pendingMu.Unlock()
	c.pending[id] = ch
}

// removePending 注销一个等待中的调用。
func (c *Client) removePending(id int64) {
	c.pendingMu.Lock()
	defer c.pendingMu.Unlock()
	delete(c.pending, id)
}

// failPending 让所有等待中的调用失败（进程退出时用）。
func (c *Client) failPending(err error) {
	c.pendingMu.Lock()
	waiting := c.pending
	c.pending = map[int64]chan *rpcResponse{}
	c.pendingMu.Unlock()
	for _, ch := range waiting {
		ch <- nil
	}
}

// parseID 从 JSON-RPC 的 id 字段取出请求号（取不到返回 0）。
func parseID(raw json.RawMessage) int64 {
	if len(raw) == 0 {
		return 0
	}
	var id int64
	if err := json.Unmarshal(raw, &id); err != nil {
		return 0
	}
	return id
}

// sanitizeMessage 截短 sidecar 的错误文案（它本身已脱敏，这里只做长度兜底）。
func sanitizeMessage(msg string) string {
	msg = strings.TrimSpace(msg)
	if len(msg) > 200 {
		msg = msg[:200] + "…"
	}
	return msg
}

// DefaultScriptPath 返回 sidecar 入口脚本的默认路径（相对仓库根定位）。
//
// 取法与 internal/cdp 的 moduleRoot 同口径：源码路径取不到时（-trimpath 之类的构建）
// 回落到「从工作目录向上找 go.mod」。取不到时返回空串（调用方据此报「未就绪」）。
func DefaultScriptPath() string {
	root := moduleRoot()
	if root == "" {
		return ""
	}
	return filepath.Join(root, filepath.FromSlash(DefaultScriptRelPath))
}

// moduleRoot 返回仓库根（模块根）目录；取不到时返回空串。
func moduleRoot() string {
	if _, file, _, ok := runtime.Caller(0); ok {
		root := filepath.Clean(filepath.Join(filepath.Dir(file), "..", ".."))
		if isModuleRoot(root) {
			return root
		}
	}
	wd, err := os.Getwd()
	if err != nil {
		return ""
	}
	for dir := wd; ; {
		if isModuleRoot(dir) {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return ""
		}
		dir = parent
	}
}

// isModuleRoot 判断 dir 是不是本模块的根（go.mod 里 module 名为 flight-mcp）。
func isModuleRoot(dir string) bool {
	raw, err := os.ReadFile(filepath.Join(dir, "go.mod"))
	if err != nil {
		return false
	}
	return strings.Contains(string(raw), "module flight-mcp")
}
