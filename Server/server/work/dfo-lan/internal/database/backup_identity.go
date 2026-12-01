package database

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// ExistingSQLitePath resolves an already selected file without opening or
// creating a database. An expected path must identify that same file, including
// through directory junctions or hard links; equal contents are not identity.
func ExistingSQLitePath(actual, expected string) (string, error) {
	if strings.TrimSpace(actual) == "" {
		return "", fmt.Errorf("未指定现有SQLite文件")
	}
	abs, err := filepath.Abs(actual)
	if err != nil {
		return "", err
	}
	info, err := os.Stat(abs)
	if err != nil || !info.Mode().IsRegular() {
		return "", fmt.Errorf("找不到现有SQLite文件 %s；不会创建空库", abs)
	}
	if strings.TrimSpace(expected) != "" {
		want, err := filepath.Abs(expected)
		if err != nil {
			return "", err
		}
		other, err := os.Stat(want)
		if err != nil || !other.Mode().IsRegular() || !os.SameFile(info, other) {
			return "", fmt.Errorf("数据库身份不符：活动配置 %s，预期 %s", abs, want)
		}
	}
	return filepath.Clean(abs), nil
}
