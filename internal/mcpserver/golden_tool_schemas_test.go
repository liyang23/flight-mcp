package mcpserver_test

// 本文件是**八个工具出参 schema 的 golden 快照**（PRD §12 交付物 13）。
//
// 为什么要有这个快照：出参 schema 是**对外契约** —— 它决定 SDK 的出参校验
// （applySchema）会不会把一次**正常响应**判成协议级错误。本批为了让「失败体只装
// coverage」的包络能过校验，清空了八个工具 data 的必填集，并给 compare / suggest
// 加了 patternProperties ^coverage$ —— 这些都**改的是对外契约**，必须有快照钉住，
// 以后谁再动它都会红。
//
// 跑法：
//
//	go test ./internal/mcpserver/ -run TestGoldenToolSchemas           # 比对快照
//	go test ./internal/mcpserver/ -run TestGoldenToolSchemas -update   # 刷新快照
//
// 快照文件有两份（**逐字节一致**）：
//
//	testdata/golden/golden_tool_schemas.json               （仓库根）
//	internal/mcpserver/testdata/golden_tool_schemas.json    （本包）
//
// scripts/verify-fixtures.sh 的第 4 项会校验这两份的 sha256 一致。
//
// 比对前**先归一化**（对象键排序、数字归一）再逐字节比，避免序列化顺序造成的假红。
//
// 铁律：不触网、不读真实凭证、不用随机源；桩渠道 + 假值。

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"flag"
	"os"
	"path/filepath"
	"testing"

	"flight-mcp/internal/channelid"
	"flight-mcp/internal/mcpserver"
)

const (
	// toolSchemaGoldenPath 是本包侧的 golden 快照路径（相对本包目录）。
	toolSchemaGoldenPath = "testdata/golden_tool_schemas.json"
	// toolSchemaGoldenRootPath 是仓库根侧的同一份快照（相对本包目录）。
	toolSchemaGoldenRootPath = "../../testdata/golden/golden_tool_schemas.json"
)

// updateGolden 是刷新快照的开关。
//
//	go test ./internal/mcpserver/ -run TestGoldenToolSchemas -update
var updateGolden = flag.Bool("update", false,
	"刷新出参 schema 的 golden 快照（同时写仓库根与本包两份）")

// goldenToolNames 是必须出现在快照里的八个工具（PRD §4.1–§4.8，名称逐字不得改）。
var goldenToolNames = []string{
	mcpserver.ToolSearchFlightsMultiSource,
	mcpserver.ToolSearchFlightDetails,
	mcpserver.ToolSearchAirports,
	mcpserver.ToolSearchCheapestDates,
	mcpserver.ToolCompareItineraryOptions,
	mcpserver.ToolSuggestItineraryVariants,
	mcpserver.ToolCheckChannelHealth,
	mcpserver.ToolReauthChannel,
}

// TestGoldenToolSchemas 是出参 schema 的回归快照。
//
// 流程：起一个**不触网**的会话 → tools/list 拿八个工具的 outputSchema →
// 归一化（键排序 / 数字归一）→ 与 golden 逐字节比 → 不一致就红并给出刷新指引。
func TestGoldenToolSchemas(t *testing.T) {
	// 桩渠道：只为让会话能起得来（tools/list 不查渠道，不会发起任何请求）。
	session := newGuardSession(t, &guardChannel{id: channelid.FliggyDomestic})

	list, err := session.ListTools(context.Background(), nil)
	if err != nil {
		t.Fatalf("tools/list 失败：%v", err)
	}

	tools := map[string]any{}
	for _, tool := range list.Tools {
		schema, ok := tool.OutputSchema.(map[string]any)
		if !ok {
			t.Fatalf("%s 的出参 schema 不是 JSON 对象（%T）", tool.Name, tool.OutputSchema)
		}
		tools[tool.Name] = normalizeJSON(t, schema)
	}

	for _, name := range goldenToolNames {
		if _, present := tools[name]; !present {
			t.Fatalf("tools/list 里没有 %s（八个工具的出参 schema 必须全部入快照）", name)
		}
	}
	if len(tools) != len(goldenToolNames) {
		t.Fatalf("工具数 = %d，期望 %d", len(tools), len(goldenToolNames))
	}

	snapshot := map[string]any{
		// 合成标记：这份快照是从代码生成的，不是真实抓包数据。
		"synthetic": true,
		"source":    "internal/mcpserver 的 tools/list outputSchema（八个工具）",
		"note": "出参 schema 是对外契约：改动会让 SDK 的出参校验行为变化，" +
			"须与 PRD 一并评审后再用 -update 刷新本快照。",
		"tools": tools,
	}
	raw, err := json.MarshalIndent(snapshot, "", "  ")
	if err != nil {
		t.Fatalf("序列化快照失败：%v", err)
	}
	raw = append(raw, '\n')

	if *updateGolden {
		writeGolden(t, toolSchemaGoldenPath, raw)
		writeGolden(t, toolSchemaGoldenRootPath, raw)
		t.Logf("已刷新出参 schema 快照：%s 与 %s", toolSchemaGoldenPath, toolSchemaGoldenRootPath)
		return
	}

	rawGolden, err := os.ReadFile(toolSchemaGoldenPath)
	if err != nil {
		t.Fatalf("读取 golden %s 失败：%v（若这是首次生成，跑 go test ./internal/mcpserver/ -run TestGoldenToolSchemas -update）",
			toolSchemaGoldenPath, err)
	}

	// 归一化后逐字节比：先各自解析成通用结构再重新序列化，
	// 这样对象键的顺序、缩进、数字写法都不会造成假红。
	var want any
	if err := json.Unmarshal(rawGolden, &want); err != nil {
		t.Fatalf("解析 golden %s 失败：%v", toolSchemaGoldenPath, err)
	}
	goldenNormalized, err := json.MarshalIndent(want, "", "  ")
	if err != nil {
		t.Fatalf("归一化 golden 失败：%v", err)
	}
	goldenNormalized = append(goldenNormalized, '\n')

	if string(goldenNormalized) != string(raw) {
		t.Errorf("出参 schema 与 golden 快照不一致（对外契约变了）：\n"+
			"若这是有意的对外契约变更（须与 PRD 同步评审），刷新命令：\n"+
			"  go test ./internal/mcpserver/ -run TestGoldenToolSchemas -update\n"+
			"（会同时刷新 %s 与 %s 两份快照；scripts/verify-fixtures.sh 会校验两份一致）\n"+
			"当前快照：\n%s", toolSchemaGoldenPath, toolSchemaGoldenRootPath, goldenNormalized)
	}
}

// TestGoldenToolSchemasTwoCopiesIdentical 锁住**两份** golden 快照逐字节一致
// （item 22 第 1 期复核 P2-2）。
//
// 为什么要有这一条：出参 schema 的快照有两份（包内一份 + 仓库根一份），
// 手工只改其中一份就会漂移；本用例把「两份必须一样」搬进 go test，
// 任一份被单独改动 ⇒ 测试红。**两份都不删**。
//
// 第二道防线是 scripts/verify-fixtures.sh 第 4 项的 sha256 比对（保留不动）。
func TestGoldenToolSchemasTwoCopiesIdentical(t *testing.T) {
	pkg, err := os.ReadFile(toolSchemaGoldenPath)
	if err != nil {
		t.Fatalf("读取 %s 失败：%v", toolSchemaGoldenPath, err)
	}
	root, err := os.ReadFile(toolSchemaGoldenRootPath)
	if err != nil {
		t.Fatalf("读取 %s 失败：%v", toolSchemaGoldenRootPath, err)
	}
	pkgSHA := sha256.Sum256(pkg)
	rootSHA := sha256.Sum256(root)
	if pkgSHA != rootSHA {
		t.Fatalf("两份 golden 快照不一致：%s=%x、%s=%x（刷新命令：\n"+
			"  go test ./internal/mcpserver/ -run TestGoldenToolSchemas -update\n"+
			"会同时刷新两份；scripts/verify-fixtures.sh 也会校验两份一致）",
			toolSchemaGoldenPath, pkgSHA, toolSchemaGoldenRootPath, rootSHA)
	}
}

// normalizeJSON 把任意值归一化成「键排序、数值归一」的通用结构。
//
// 归一化的原因：schema 是 map[string]any / 结构体混编，序列化顺序不保证；
// 不归一化就会因为键顺序变化而假红。
func normalizeJSON(t *testing.T, value any) any {
	t.Helper()
	raw, err := json.Marshal(value)
	if err != nil {
		t.Fatalf("归一化 JSON 失败：%v", err)
	}
	var out any
	if err := json.Unmarshal(raw, &out); err != nil {
		t.Fatalf("归一化 JSON 失败：%v", err)
	}
	return out
}

// writeGolden 写一份 golden 文件（父目录不存在就建）。
func writeGolden(t *testing.T, path string, content []byte) {
	t.Helper()
	if dir := filepath.Dir(path); dir != "" {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatalf("创建目录 %s 失败：%v", dir, err)
		}
	}
	if err := os.WriteFile(path, content, 0o644); err != nil {
		t.Fatalf("写入 %s 失败：%v", path, err)
	}
}
