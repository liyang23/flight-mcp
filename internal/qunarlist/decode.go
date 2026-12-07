package qunarlist

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
)

// 上游把列表数据放在响应的 `data` 字段里，而 `data` **不是对象，是一个被编码过的字符串**。
//
// 实测（2026-12-07 登录态列表，`POST /flight/api/touchInnerList`）：
//
//	上游响应 JSON：{code:0, ret:true, msg:…, data:"<3MB 的字符串>", t1000:"<JS 源码>"}
//
// 页面的解法在响应里**另带的 `t1000` 字段**里（那是一段 JS 源码，页面 `eval` 它，
// 拿到一个函数再作用在整份响应上）。本文件把同一套规则用 Go 复刻一遍：
// **不 eval 上游下发的代码**（那是执行远端代码），只把它的算法抄过来。
//
// # 算法（可复述）
//
// 设 N = 分块长度、B = 换位块基数：
//
//  1. 若 `data` 的长度 ≤ N ⇒ 不分块，整个串就是明文 JSON；
//  2. 否则按 N（**UTF-16 码元**，与浏览器 JS 的字符串切片语义一致）把 `data` 切成
//     **整块**；末尾不足 N 的**残段不进块数组**（上游用 `data.match(/[\w\W]{N}/g)`，
//     正则只吐整块），残段另由 `RegExp["$'"]` 取出；
//  3. k = N mod B；
//  4. 对每个 m（从 0 起）：若 m*(k+1)+k < 块数，则**交换**第 m*(k+1) 块与第 m*(k+1)+k 块
//     （**只换整块**，残段不参与换位）；
//  5. 整块数组顺序拼起来，**再把残段原样接回串尾** = 明文 JSON。
//
// 第 4 步是若干个**互不相交的两两交换** ⇒ 是**对合**变换（自己施加两次等于恒等）
// ⇒ **编码与解码是同一个变换**（上游怎么编码的，客户端就怎么解）。
//
// ⚠ 第 2/5 步的残段规则是**硬约束**：把残段也塞进块数组，它就会被第 4 步搬走，
// 还原出的不是原文（实测 3MB 载荷上必现）。
//
// # 参数
//
// N 与 B 由上游下发的 `t1000` 源码算出来（不是常量），实测值见
// decodeChunkSize / decodeBlockSize。本包不解析 `t1000`（那要执行 JS），
// 而是**用「解出来必须是合法 JSON」当判据反推参数**：先试实测值，
// 不中再按候选集扫（见 decodeData）。
const (
	// decodeChunkSize 是**候选**分块长度 N（实测样本值）。
	//
	// ⚠ N 由上游下发的 `t1000` 源码算出，**每次响应都可能不同**
	// （实测样本：541 与 578 各出现过）⇒ 它只是快路径，命中不了就靠 decodeData 扫。
	decodeChunkSize = 541
	// decodeBlockSize 是**候选**换位块基数 B。
	//
	// 上游按页面 `meta` 标记的 content 长度在 8 / 3 里二选一（content 长度为 6 ⇒ 8）。
	decodeBlockSize = 8
	// decodeChunkSizeMax 是分块长度 N 的上界（上游的算法给出 N < 1000）。
	decodeChunkSizeMax = 1000
)

// decodeBlockSizes 是候选块基数 B 的取值集合（上游二选一）。
var decodeBlockSizes = []int{decodeBlockSize, 3}

// decodeData 解开上游 `data` 字段里的编码串，返回**解码后的 JSON 文本**。
//
// 失败一律返回错误（**不静默吞掉**）：空输入、解不出合法 JSON 都算失败。
//
// 参数定位顺序：
//
//  1. 整串已经是合法 JSON 对象 / 数组 ⇒ 直接用（上游未编码 / 短输入的老形态）；
//  2. 按实测参数（N=541、B=8）解；
//  3. 仍不中 ⇒ 扫候选参数（用「解码后首字符必须是 { 或 [」当廉价筛子）。
func decodeData(encoded string) ([]byte, error) {
	trimmed := strings.TrimSpace(encoded)
	if trimmed == "" {
		return nil, errors.New("上游 data 字段是空串")
	}
	// ① 已经是明文 JSON。
	if isJSONContainer(trimmed) {
		return []byte(trimmed), nil
	}
	// ② 实测参数。
	if out, err := decodeDataWith(trimmed, decodeChunkSize, decodeBlockSize); err == nil {
		return out, nil
	}
	// ③ 参数变了 ⇒ 扫候选。
	//
	// 筛子：换位是**整块**为单位搬动 ⇒ 解码后第一个字符来自「第 k 块」，
	// 即编码串的第 k*N 个**码元**（k = N mod B）。明文 JSON 的首字符必是 { 或 [。
	//
	// ⚠️ 偏移按**码元**算（不是字节）：编码串里大量中文，按字节取会错位。
	// 候选偏移都落在前若干个码元内 ⇒ 只切前缀，不扫整串。
	units := codeUnits(trimmed, decodeChunkSizeMax*decodeBlockSize+1)
	for _, block := range decodeBlockSizes {
		for chunk := 1; chunk < decodeChunkSizeMax; chunk++ {
			offset := (chunk % block) * chunk
			if offset >= len(units) {
				continue
			}
			if head := units[offset]; head != '{' && head != '[' {
				continue
			}
			if out, err := decodeDataWith(trimmed, chunk, block); err == nil {
				return out, nil
			}
		}
	}
	return nil, fmt.Errorf("上游 data 字段解码失败：按已知参数与候选参数都解不出合法 JSON")
}

// codeUnits 把字符串拆成 UTF-16 码元序列（最多取前 maxUnits 个码元）。
//
// 代理对（emoji 等）占 2 个码元：高位记原字符，低位记 0。
func codeUnits(s string, maxUnits int) []rune {
	out := make([]rune, 0, maxUnits)
	count := 0
	for _, r := range s {
		if count >= maxUnits {
			break
		}
		out = append(out, r)
		count++
		if r > 0xFFFF {
			out = append(out, 0)
			count++
		}
	}
	return out
}

// decodeDataWith 按给定的分块长度 N 与块基数 B 解码，返回解码后的 JSON 文本。
//
// 解出来**不是合法的 JSON 对象 / 数组** ⇒ 返回错误（这是「非法输入必须报错」的那道闸）。
func decodeDataWith(encoded string, chunk, block int) ([]byte, error) {
	if chunk <= 0 || block <= 0 {
		return nil, fmt.Errorf("分块参数非法：chunk=%d block=%d", chunk, block)
	}
	// 末尾残段不进块数组（上游 `match(/[\w\W]{N}/g)` 的行为），
	// 换位只作用于整块，残段最后**原样接回**。
	chunks, tail := splitChunks(encoded, chunk)
	unrotateChunks(chunks, chunk%block)
	out := strings.Join(chunks, "") + tail
	if !isJSONContainer(out) {
		return nil, errors.New("换位还原后不是合法的 JSON 对象 / 数组")
	}
	return []byte(out), nil
}

// isJSONContainer 判断文本是不是一个 JSON **对象或数组**。
//
// 上游 `data` 解开后是对象（实测）；顶层是纯标量（数字 / 字符串 / 布尔 / null）
// ⇒ 不是合法的 `data` ⇒ 判为非法输入（**报错**，不静默吞掉）。
func isJSONContainer(s string) bool {
	trimmed := strings.TrimSpace(s)
	if trimmed == "" {
		return false
	}
	if c := trimmed[0]; c != '{' && c != '[' {
		return false
	}
	return json.Valid([]byte(trimmed))
}

// splitChunks 按 UTF-16 码元把字符串切成**整块** + 末尾**残段**。
//
// 与上游 `data.match(/[\w\W]{N}/g)` **完全等价**：正则只返回**整块**，
// 末尾不足 N 的残段**不在块数组里**（上游另用 `RegExp["$'"]` 把它取出来）。
//
// 残段**不参与换位**，由调用方原样接回串尾（见 decodeDataWith）。
//
// **必须按码元而不是字节**：上游是在浏览器里切的（JS 字符串按 UTF-16 码元索引），
// 按字节切会在多字节字符上错位 ⇒ 还原出来的不是原文。
func splitChunks(s string, units int) (chunks []string, tail string) {
	if units <= 0 {
		return []string{s}, ""
	}
	chunks = make([]string, 0, len(s)/units+1)
	var buf strings.Builder
	count := 0
	flush := func() {
		chunks = append(chunks, buf.String())
		buf.Reset()
		count = 0
	}
	for _, r := range s {
		width := 1
		if r > 0xFFFF {
			width = 2
		}
		if buf.Len() > 0 && count+width > units {
			flush()
		}
		buf.WriteRune(r)
		count += width
	}
	if count == units {
		flush() // 刚好一整块 ⇒ 也是整块
		return chunks, ""
	}
	return chunks, buf.String() // 末尾残段（可能为空串）
}

// unrotateChunks 把块数组按上游的换位规则换回来。
//
// 交换的是第 m*(k+1) 块与第 m*(k+1)+k 块（m 从 0 起，直到越界）。
//
// 这是一组**互不相交的换位** ⇒ 对合 ⇒ 编码与解码共用这一个函数。
func unrotateChunks(chunks []string, k int) {
	if k <= 0 {
		return
	}
	block := k + 1
	for m := 0; ; m++ {
		i := m * block
		j := i + k
		if j >= len(chunks) {
			break
		}
		chunks[i], chunks[j] = chunks[j], chunks[i]
	}
}
