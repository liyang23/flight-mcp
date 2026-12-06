package sidecar

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
)

// 载荷载体的权限：0600（明文载荷只允许落在内存与 0600 文件之间 —— C-3 / C-4）。
const (
	// FileMode 是载荷文件的权限。
	FileMode = 0o600
	// DirMode 是载荷目录的权限。
	DirMode = 0o700
)

// WriteFile 把载荷写成 JSON 文件（0600）。
//
// 目录不存在时按 0700 建；写完再显式 chmod 一次（umask 只会把权限改窄，
// 但这里要保证「**不宽于** 0600」这条硬约束）。
func WriteFile(path string, value any) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, DirMode); err != nil {
		return fmt.Errorf("创建载荷目录失败：%w", err)
	}
	if err := os.Chmod(dir, DirMode); err != nil {
		return fmt.Errorf("设置载荷目录权限失败：%w", err)
	}
	raw, err := json.Marshal(value)
	if err != nil {
		return fmt.Errorf("序列化载荷失败：%w", err)
	}
	if err := os.WriteFile(path, raw, FileMode); err != nil {
		return fmt.Errorf("写载荷文件失败：%w", err)
	}
	if err := os.Chmod(path, FileMode); err != nil {
		return fmt.Errorf("设置载荷文件权限失败：%w", err)
	}
	return nil
}

// ReadFile 读一个 JSON 载荷文件。
func ReadFile(path string, value any) error {
	raw, err := os.ReadFile(path)
	if err != nil {
		return fmt.Errorf("读载荷文件失败：%w", err)
	}
	if err := json.Unmarshal(raw, value); err != nil {
		return fmt.Errorf("解析载荷文件失败：%w", err)
	}
	return nil
}
