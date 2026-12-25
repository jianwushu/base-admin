package workflow

import (
	"os"
	"strings"
	"testing"

	wfapi "base-admin/modules/workflow/api"
	"base-admin/modules/workflow/locales"
	"base-admin/modules/workflow/model"
	"base-admin/pkg/appkit/i18n"
)

func TestSeedSQLConsistency(t *testing.T) {
	raw, err := os.ReadFile("sql/seed.sql")
	if err != nil {
		t.Fatalf("read seed.sql failed: %v", err)
	}
	content := string(raw)
	for _, p := range New(nil).Perms() {
		if !strings.Contains(content, "'"+p.Code+"'") {
			t.Errorf("seed.sql 缺少权限码: %s", p.Code)
		}
	}
}

func TestLocalesParity(t *testing.T) {
	if err := i18n.ValidateParity("workflow", locales.FS, []string{"zh-CN", "en-US"}); err != nil {
		t.Fatal(err)
	}
}

func TestValidateFormSchemaAndData(t *testing.T) {
	fields := []wfapi.FormField{
		{Key: "reason", Label: "申请理由", Type: "textarea", Required: true},
		{Key: "amount", Label: "金额", Type: "money"},
		{Key: "type", Label: "类型", Type: "select", Options: []wfapi.FormFieldOption{{Label: "A", Value: "a"}}},
		{Key: "urgent", Label: "加急", Type: "switch"},
		{Key: "items", Label: "明细", Type: "subtable", Columns: []wfapi.SubTableColumn{
			{Key: "name", Label: "名称", Type: "text", Required: true},
			{Key: "qty", Label: "数量", Type: "number"},
		}},
		{Key: "extra", Label: "补充说明", Type: "text", VisibleWhen: &wfapi.VisibleCondition{Field: "type", Operator: "==", Value: "a"}},
	}
	if err := model.ValidateFormSchema(fields); err != nil {
		t.Fatalf("unexpected schema error: %v", err)
	}
	valid := map[string]any{
		"reason": "采购办公用品",
		"amount": 1200.5,
		"type":   "a",
		"urgent": true,
		"items":  []any{map[string]any{"name": "笔记本", "qty": 10}},
	}
	if err := model.ValidateFormData(fields, valid); err != nil {
		t.Fatalf("unexpected data error: %v", err)
	}
	missing := map[string]any{"amount": 1}
	if err := model.ValidateFormData(fields, missing); err == nil {
		t.Fatal("expected required error for reason")
	}
	badAmount := map[string]any{"reason": "x", "amount": "abc"}
	if err := model.ValidateFormData(fields, badAmount); err == nil {
		t.Fatal("expected numeric error for amount")
	}
	// 隐藏字段不参与必填校验
	hidden := map[string]any{"reason": "x", "type": "b"}
	if err := model.ValidateFormData(fields, hidden); err != nil {
		t.Fatalf("hidden field should skip validation, got %v", err)
	}
	badSchema := []wfapi.FormField{{Key: "dup", Label: "A", Type: "text"}, {Key: "dup", Label: "B", Type: "text"}}
	if err := model.ValidateFormSchema(badSchema); err == nil {
		t.Fatal("expected duplicate key error")
	}
}
