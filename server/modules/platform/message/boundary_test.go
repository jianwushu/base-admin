package message

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestNoDirectCoreTableAccess 守卫模块边界：message 子域不得直接查询 core 的 sys_ 表。
func TestNoDirectCoreTableAccess(t *testing.T) {
	entries, err := os.ReadDir(".")
	if err != nil {
		t.Fatalf("read dir failed: %v", err)
	}
	forbidden := []string{`Table("sys_`, `JOIN sys_`, `FROM sys_`, `JOIN "sys_`}
	for _, e := range entries {
		name := e.Name()
		if e.IsDir() || !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			continue
		}
		raw, err := os.ReadFile(filepath.Join(".", name))
		if err != nil {
			t.Fatalf("read %s failed: %v", name, err)
		}
		content := string(raw)
		for _, kw := range forbidden {
			if strings.Contains(content, kw) {
				t.Errorf("%s 直接访问了 core 表（命中 %q），请改为经 core/api.UserDirectory 查询", name, kw)
			}
		}
	}
}
