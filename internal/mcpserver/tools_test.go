package mcpserver_test

import (
	"context"
	"encoding/json"
	"testing"

	"flight-mcp/internal/config"
	"flight-mcp/internal/mcpserver"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// wantTools 是契约权威的 8 个工具名（PRD §4.1–§4.8），顺序不敏感。
var wantTools = []string{
	"search_flights_multi_source",
	"search_flight_details",
	"search_airports",
	"search_cheapest_dates",
	"compare_itinerary_options",
	"suggest_itinerary_variants",
	"check_channel_health",
	"reauth_channel",
}

func newSession(t *testing.T) *mcp.ClientSession {
	t.Helper()
	ctx := context.Background()

	server := mcpserver.New(config.Default())
	clientTransport, serverTransport := mcp.NewInMemoryTransports()

	serverSession, err := server.Connect(ctx, serverTransport, nil)
	if err != nil {
		t.Fatalf("连接服务端失败：%v", err)
	}
	t.Cleanup(func() { _ = serverSession.Close() })

	client := mcp.NewClient(&mcp.Implementation{Name: "flight-mcp-test", Version: "0.0.1"}, nil)
	clientSession, err := client.Connect(ctx, clientTransport, nil)
	if err != nil {
		t.Fatalf("连接客户端失败：%v", err)
	}
	t.Cleanup(func() { _ = clientSession.Close() })
	return clientSession
}

// TestToolsList 锁住工具清单：8 个工具名逐个对上，且每个都带输入 schema。
func TestToolsList(t *testing.T) {
	session := newSession(t)
	result, err := session.ListTools(context.Background(), nil)
	if err != nil {
		t.Fatalf("tools/list 失败：%v", err)
	}

	got := make(map[string]bool, len(result.Tools))
	for _, tool := range result.Tools {
		got[tool.Name] = true
		if tool.Description == "" {
			t.Errorf("工具 %s 缺少描述", tool.Name)
		}
		if tool.InputSchema == nil {
			t.Errorf("工具 %s 缺少输入 schema", tool.Name)
		}
	}

	for _, name := range wantTools {
		if !got[name] {
			t.Errorf("tools/list 缺少工具 %s", name)
		}
	}
	if len(result.Tools) != len(wantTools) {
		t.Errorf("工具数量 = %d，期望 %d（实际：%v）", len(result.Tools), len(wantTools), got)
	}
}

// TestMultiSourceEmptyResult 锁住「没有适配器时返回结构化空结果，不崩溃」。
func TestMultiSourceEmptyResult(t *testing.T) {
	session := newSession(t)
	result, err := session.CallTool(context.Background(), &mcp.CallToolParams{
		Name: "search_flights_multi_source",
		Arguments: map[string]any{
			"dep":  "北京",
			"arr":  "杭州",
			"date": "2026-12-20",
		},
	})
	if err != nil {
		t.Fatalf("调用 search_flights_multi_source 失败：%v", err)
	}
	if result.IsError {
		t.Fatalf("无适配器时不应报协议错误：%v", result.Content)
	}

	var env struct {
		OK   bool `json:"ok"`
		Data struct {
			Quotes    []map[string]any `json:"quotes"`
			Cheapest  *map[string]any  `json:"cheapest"`
			DataEmpty bool             `json:"dataEmpty"`
			Coverage  struct {
				ChannelsQueried   []string `json:"channelsQueried"`
				ChannelsSucceeded []string `json:"channelsSucceeded"`
				ChannelsSkipped   []any    `json:"channelsSkipped"`
				ChannelsFailed    []any    `json:"channelsFailed"`
			} `json:"coverage"`
		} `json:"data"`
	}
	if result.StructuredContent == nil {
		t.Fatal("缺少结构化返回体")
	}
	raw, err := json.Marshal(result.StructuredContent)
	if err != nil {
		t.Fatalf("序列化结构化返回体失败：%v", err)
	}
	if err := json.Unmarshal(raw, &env); err != nil {
		t.Fatalf("解析结构化返回体失败：%v", err)
	}

	if !env.OK {
		t.Error("无适配器时 ok 应为 true")
	}
	if !env.Data.DataEmpty {
		t.Error("无报价时 dataEmpty 应为 true")
	}
	if env.Data.Quotes == nil || len(env.Data.Quotes) != 0 {
		t.Errorf("quotes 应为空数组，实际：%v", env.Data.Quotes)
	}
	if env.Data.Cheapest != nil {
		t.Error("没有报价时 cheapest 应为 null")
	}
	if env.Data.Coverage.ChannelsQueried == nil || env.Data.Coverage.ChannelsSucceeded == nil ||
		env.Data.Coverage.ChannelsSkipped == nil || env.Data.Coverage.ChannelsFailed == nil {
		t.Error("coverage 的四个渠道集合都必须存在（可以是空数组）")
	}
}

// TestInvalidArgument 锁住入参校验：日期格式不对时返回 InvalidArgument。
func TestInvalidArgument(t *testing.T) {
	session := newSession(t)
	result, err := session.CallTool(context.Background(), &mcp.CallToolParams{
		Name: "search_flights_multi_source",
		Arguments: map[string]any{
			"dep":  "北京",
			"arr":  "杭州",
			"date": "2026/12/20",
		},
	})
	if err != nil {
		t.Fatalf("调用 search_flights_multi_source 失败：%v", err)
	}
	if result.IsError {
		t.Fatalf("入参非法不应报协议错误：%v", result.Content)
	}

	raw, err := json.Marshal(result.StructuredContent)
	if err != nil {
		t.Fatalf("序列化结构化返回体失败：%v", err)
	}
	var env struct {
		OK        bool   `json:"ok"`
		Error     string `json:"error"`
		ErrorType string `json:"errorType"`
	}
	if err := json.Unmarshal(raw, &env); err != nil {
		t.Fatalf("解析结构化返回体失败：%v", err)
	}
	if env.OK {
		t.Error("入参非法时 ok 应为 false")
	}
	if env.ErrorType != "InvalidArgument" {
		t.Errorf("errorType = %q，期望 InvalidArgument", env.ErrorType)
	}
}
