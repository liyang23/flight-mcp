package mcpserver

// 本文件是**出参 schema**的生成：给每个工具一份声明式 schema。
//
// 与 SDK 按类型推断的默认 schema 只有一处差别：**data 的必填集被清空**。
//
// 为什么必须清空：整体级失败时失败体里只装 coverage（PRD v1.9 §4.0），
// 报价/建议/日期等数据字段**整体缺席** —— 若沿用默认 schema 的必填集，
// SDK 在出参校验（applySchema）时会把这次调用判成**协议级错误**，
// 而不是把 ok=false 的失败包络返回给调用方。
//
// 其余部分（字段名、类型、嵌套结构、必填的 ok）逐字保留，不另写一份 schema。

import (
	"github.com/google/jsonschema-go/jsonschema"
)

// outputSchema 生成一个工具的出参 schema。
//
// 推不出来就直接崩：schema 是编译期就能确定的事，推不出来说明类型本身有问题，
// 不返回一个「看起来正常、但出参校验会红」的 schema。
func outputSchema[T any]() *jsonschema.Schema {
	schema, err := jsonschema.For[Envelope[T]](nil)
	if err != nil {
		panic("推导出参 schema 失败：" + err.Error())
	}
	if data := schema.Properties["data"]; data != nil {
		// 失败体的 data 是成功体 data 的**子集**（只有 coverage）⇒ 必填集清空。
		data.Required = nil
	}
	return schema
}

// outputSchemaWithFailureCoverage 在 outputSchema 的基础上，为
// compare_itinerary_options / suggest_itinerary_variants 开口：这两个工具的
// **成功态顶层没有 coverage**（PRD §4.5 / §4.6），coverage 是未导出字段 ⇒
// 出参 schema 里**不能**出现名为 coverage 的属性（那会对外多出一个 PRD 没写的
// 字段）。
//
// 但失败体（data 只有 coverage）必须能通过 SDK 的出参校验，否则失败包络会变成
// **协议级错误**（调用方拿不到 ok=false 的包络，违反 PRD v1.9 §4.0）。
// jsonschema-go 对结构体一律设 additionalProperties=false ⇒ 名字没声明的键会被
// 判成「unexpected additional properties」。
//
// 解法：用 patternProperties 放行**唯一的** coverage 键（匹配到的属性不再受
// additionalProperties 约束），其余键仍然 additionalProperties=false 严查 ——
// 比「把 coverage 写成普通属性」（对外多一个 PRD 没写的属性）或「放开
// additionalProperties」（其余字段全放行）都严。
func outputSchemaWithFailureCoverage[T any]() *jsonschema.Schema {
	schema := outputSchema[T]()
	if data := schema.Properties["data"]; data != nil {
		cov, err := jsonschema.For[Coverage](nil)
		if err != nil {
			panic("推导出参 schema 失败：" + err.Error())
		}
		data.PatternProperties = map[string]*jsonschema.Schema{"^coverage$": cov}
	}
	return schema
}
