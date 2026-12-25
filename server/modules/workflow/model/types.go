package model

import (
	"database/sql/driver"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	wfapi "base-admin/modules/workflow/api"
)

// ConditionRule 条件规则（结构化条件组叶子节点）。
type ConditionRule struct {
	Field    string `json:"field"`
	Operator string `json:"operator"` // eq | ne | gt | gte | lt | lte | in | contains
	Value    any    `json:"value"`
}

// ConditionGroup 嵌套条件组（logic: and(默认) | or）。
type ConditionGroup struct {
	Logic  string           `json:"logic,omitempty"`
	Rules  []ConditionRule  `json:"rules,omitempty"`
	Groups []ConditionGroup `json:"groups,omitempty"`
}

// GraphNode 流程图节点定义。
type GraphNode struct {
	ID              string            `json:"id"`
	Type            string            `json:"type"` // start | approve | cc | exclusive_gw | parallel_fork | parallel_join | end
	Name            string            `json:"name"`
	X               float64           `json:"x,omitempty"`
	Y               float64           `json:"y,omitempty"`
	ApproverType    string            `json:"approverType,omitempty"`   // user | role | dept_leader | multi_dept_leader | form_field | custom_resolver | initiator_self
	ApproverIDs     []string          `json:"approverIds,omitempty"`    // 用户 / 角色 / 部门 ID
	ApproverField   string            `json:"approverField,omitempty"`  // form_field 时的表单字段键
	LeaderLevel     int               `json:"leaderLevel,omitempty"`    // dept_leader 指定层级；multi_dept_leader 起始层级（默认 1）
	ResolverKey     string            `json:"resolverKey,omitempty"`    // custom_resolver 时的解析器标识
	MultiMode       string            `json:"multiMode,omitempty"`      // any | all | percent | sequential
	PassThreshold   int               `json:"passThreshold,omitempty"`  // percent 通过百分比 1~100
	EmptyAction     string            `json:"emptyAction,omitempty"`    // auto_pass | reject | assign_admin
	RejectStrategy  string            `json:"rejectStrategy,omitempty"` // to_start | to_prev | to_any | end_reject
	TimeoutHours    int               `json:"timeoutHours,omitempty"`   // 超时小时数（0 不限）
	TimeoutAction   string            `json:"timeoutAction,omitempty"`  // remind | auto_pass | auto_reject
	DedupeInitiator bool              `json:"dedupeInitiator,omitempty"`
	DedupeAdjacent  bool              `json:"dedupeAdjacent,omitempty"`
	FieldPerms      map[string]string `json:"fieldPerms,omitempty"` // 审批时可编辑字段权限：edit | read | hide
}

// GraphEdge 流程图有向边与条件路由。
type GraphEdge struct {
	ID        string          `json:"id"`
	From      string          `json:"from"`
	To        string          `json:"to"`
	Label     string          `json:"label,omitempty"`
	Priority  int             `json:"priority,omitempty"`
	IsDefault bool            `json:"isDefault,omitempty"`
	Condition *ConditionGroup `json:"condition,omitempty"`
}

// WorkflowGraph 流程图结构（映射 PostgreSQL jsonb 列）。
type WorkflowGraph struct {
	Nodes []GraphNode `json:"nodes"`
	Edges []GraphEdge `json:"edges"`
}

func (g WorkflowGraph) Value() (driver.Value, error) {
	if len(g.Nodes) == 0 && len(g.Edges) == 0 {
		return "{}", nil
	}
	b, err := json.Marshal(g)
	return string(b), err
}

func (g *WorkflowGraph) Scan(src any) error {
	if src == nil {
		*g = WorkflowGraph{}
		return nil
	}
	b, err := asBytes(src, "WorkflowGraph")
	if err != nil {
		return err
	}
	if len(b) == 0 || string(b) == "null" || string(b) == "{}" {
		*g = WorkflowGraph{}
		return nil
	}
	var out WorkflowGraph
	if err := json.Unmarshal(b, &out); err != nil {
		return err
	}
	*g = out
	return nil
}

// WorkflowSettings 流程定义高级配置。
type WorkflowSettings struct {
	AllowWithdrawAfterFirstApprove bool `json:"allowWithdrawAfterFirstApprove,omitempty"` // 首个审批通过后是否仍允许发起人撤回
}

func (s WorkflowSettings) Value() (driver.Value, error) {
	b, err := json.Marshal(s)
	return string(b), err
}

func (s *WorkflowSettings) Scan(src any) error {
	if src == nil {
		*s = WorkflowSettings{}
		return nil
	}
	b, err := asBytes(src, "WorkflowSettings")
	if err != nil {
		return err
	}
	if len(b) == 0 || string(b) == "null" {
		*s = WorkflowSettings{}
		return nil
	}
	var out WorkflowSettings
	if err := json.Unmarshal(b, &out); err != nil {
		return err
	}
	*s = out
	return nil
}

// StringList 映射 PostgreSQL jsonb 字符串数组列。
type StringList []string

func (s StringList) Value() (driver.Value, error) {
	if len(s) == 0 {
		return "[]", nil
	}
	b, err := json.Marshal([]string(s))
	return string(b), err
}

func (s *StringList) Scan(src any) error {
	if src == nil {
		*s = StringList{}
		return nil
	}
	b, err := asBytes(src, "StringList")
	if err != nil {
		return err
	}
	var out []string
	if err := json.Unmarshal(b, &out); err != nil {
		return err
	}
	*s = StringList(out)
	return nil
}

// FormFieldList 映射 PostgreSQL jsonb 列（FormField 数组）。
type FormFieldList []wfapi.FormField

func (f FormFieldList) Value() (driver.Value, error) {
	if len(f) == 0 {
		return "[]", nil
	}
	b, err := json.Marshal(f)
	return string(b), err
}

func (f *FormFieldList) Scan(src any) error {
	if src == nil {
		*f = FormFieldList{}
		return nil
	}
	b, err := asBytes(src, "FormFieldList")
	if err != nil {
		return err
	}
	var out []wfapi.FormField
	if err := json.Unmarshal(b, &out); err != nil {
		return err
	}
	*f = FormFieldList(out)
	return nil
}

// JSONMap 映射 PostgreSQL jsonb 对象列。
type JSONMap map[string]any

func (j JSONMap) Value() (driver.Value, error) {
	if len(j) == 0 {
		return "{}", nil
	}
	b, err := json.Marshal(j)
	return string(b), err
}

func (j *JSONMap) Scan(src any) error {
	if src == nil {
		*j = JSONMap{}
		return nil
	}
	b, err := asBytes(src, "JSONMap")
	if err != nil {
		return err
	}
	var out map[string]any
	if err := json.Unmarshal(b, &out); err != nil {
		return err
	}
	if out == nil {
		out = map[string]any{}
	}
	*j = out
	return nil
}

func asBytes(src any, name string) ([]byte, error) {
	switch v := src.(type) {
	case []byte:
		return v, nil
	case string:
		return []byte(v), nil
	default:
		return nil, fmt.Errorf("unsupported %s type: %T", name, src)
	}
}

// 表单字段类型与操作符白名单。
var (
	validFormFieldTypes = map[string]bool{
		"text": true, "textarea": true, "number": true, "money": true,
		"date": true, "datetime": true, "daterange": true,
		"select": true, "radio": true, "checkbox": true, "dict": true,
		"user": true, "dept": true, "switch": true, "subtable": true,
	}
	validSubColumnTypes = map[string]bool{"text": true, "number": true, "select": true, "date": true}
	validVisibleOps     = map[string]bool{"==": true, "!=": true, ">": true, ">=": true, "<": true, "<=": true, "in": true}
)

// ValidateFormSchema 校验表单字段配置合法性。
func ValidateFormSchema(fields []wfapi.FormField) error {
	seen := make(map[string]bool, len(fields))
	for i, f := range fields {
		key := strings.TrimSpace(f.Key)
		if key == "" {
			return fmt.Errorf("第 %d 个字段的键名不能为空", i+1)
		}
		if seen[key] {
			return fmt.Errorf("字段键名重复：%s", key)
		}
		seen[key] = true
		if strings.TrimSpace(f.Label) == "" {
			return fmt.Errorf("字段「%s」的标签不能为空", key)
		}
		t := strings.TrimSpace(f.Type)
		if t == "" {
			t = "text"
		}
		if !validFormFieldTypes[t] {
			return fmt.Errorf("字段「%s」的类型无效：%s", key, f.Type)
		}
		if (t == "select" || t == "radio" || t == "checkbox") && len(f.Options) == 0 {
			return fmt.Errorf("字段「%s」必须配置可选项", f.Label)
		}
		if t == "dict" && strings.TrimSpace(f.DictCode) == "" {
			return fmt.Errorf("字段「%s」必须配置字典编码", f.Label)
		}
		if f.VisibleWhen != nil {
			if strings.TrimSpace(f.VisibleWhen.Field) == "" || !validVisibleOps[f.VisibleWhen.Operator] {
				return fmt.Errorf("字段「%s」的显隐条件配置不完整或操作符无效", f.Label)
			}
		}
		if t == "subtable" {
			if len(f.Columns) == 0 {
				return fmt.Errorf("子表「%s」至少需要一列", f.Label)
			}
			colSeen := make(map[string]bool, len(f.Columns))
			for _, c := range f.Columns {
				ck := strings.TrimSpace(c.Key)
				if ck == "" || strings.TrimSpace(c.Label) == "" {
					return fmt.Errorf("子表「%s」的列键名与标签不能为空", f.Label)
				}
				if colSeen[ck] {
					return fmt.Errorf("子表「%s」列键名重复：%s", f.Label, ck)
				}
				colSeen[ck] = true
				if !validSubColumnTypes[c.Type] {
					return fmt.Errorf("子表「%s」列「%s」类型无效：%s", f.Label, c.Label, c.Type)
				}
			}
		}
	}
	return nil
}

// IsFieldVisible 计算字段在当前表单数据下是否可见（无显隐条件恒可见）。
func IsFieldVisible(f wfapi.FormField, data map[string]any) bool {
	if f.VisibleWhen == nil {
		return true
	}
	cond := f.VisibleWhen
	actual, ok := data[cond.Field]
	if !ok || actual == nil {
		return false
	}
	switch cond.Operator {
	case "==":
		return compareEqual(actual, cond.Value)
	case "!=":
		return !compareEqual(actual, cond.Value)
	case "in":
		return evalIn(actual, cond.Value)
	case ">", ">=", "<", "<=":
		cmp, ok := compareNumber(actual, cond.Value)
		if !ok {
			return false
		}
		switch cond.Operator {
		case ">":
			return cmp > 0
		case ">=":
			return cmp >= 0
		case "<":
			return cmp < 0
		default:
			return cmp <= 0
		}
	default:
		return false
	}
}

// ValidateFormData 按表单 schema 校验表单数据的必填与基础类型。
func ValidateFormData(fields []wfapi.FormField, data map[string]any) error {
	for _, f := range fields {
		key := strings.TrimSpace(f.Key)
		if key == "" {
			continue
		}
		if !IsFieldVisible(f, data) {
			continue
		}
		val, exists := data[key]
		if f.Required && isEmptyValue(val, exists) {
			return fmt.Errorf("字段「%s」为必填项", f.Label)
		}
		if isEmptyValue(val, exists) {
			continue
		}
		switch strings.TrimSpace(f.Type) {
		case "number", "money":
			if !isNumericValue(val) {
				return fmt.Errorf("字段「%s」必须为数字", f.Label)
			}
		case "switch":
			if _, ok := val.(bool); !ok {
				return fmt.Errorf("字段「%s」必须为布尔值", f.Label)
			}
		case "subtable":
			rows, ok := val.([]any)
			if !ok {
				return fmt.Errorf("字段「%s」必须为行数组", f.Label)
			}
			for idx, row := range rows {
				m, ok := row.(map[string]any)
				if !ok {
					return fmt.Errorf("字段「%s」第 %d 行格式错误", f.Label, idx+1)
				}
				for _, col := range f.Columns {
					cv, cexists := m[col.Key]
					if col.Required && isEmptyValue(cv, cexists) {
						return fmt.Errorf("字段「%s」第 %d 行的「%s」为必填项", f.Label, idx+1, col.Label)
					}
					if isEmptyValue(cv, cexists) {
						continue
					}
					if col.Type == "number" && !isNumericValue(cv) {
						return fmt.Errorf("字段「%s」第 %d 行的「%s」必须为数字", f.Label, idx+1, col.Label)
					}
				}
			}
		}
	}
	return nil
}

func isEmptyValue(val any, exists bool) bool {
	if !exists || val == nil {
		return true
	}
	switch v := val.(type) {
	case string:
		return strings.TrimSpace(v) == ""
	case []any:
		return len(v) == 0
	}
	return false
}

func isNumericValue(v any) bool {
	switch x := v.(type) {
	case int, int8, int16, int32, int64, uint, uint8, uint16, uint32, uint64, float32, float64, json.Number:
		return true
	case string:
		_, err := strconv.ParseFloat(strings.TrimSpace(x), 64)
		return err == nil
	default:
		return false
	}
}

func compareEqual(a, b any) bool {
	if ba, okA := toBool(a); okA {
		if bb, okB := toBool(b); okB {
			return ba == bb
		}
	}
	if cmp, ok := compareNumber(a, b); ok {
		return cmp == 0
	}
	return strings.EqualFold(strings.TrimSpace(toString(a)), strings.TrimSpace(toString(b)))
}

func compareNumber(a, b any) (int, bool) {
	fa, okA := toFloat64(a)
	fb, okB := toFloat64(b)
	if !okA || !okB {
		return 0, false
	}
	switch {
	case fa < fb:
		return -1, true
	case fa > fb:
		return 1, true
	default:
		return 0, true
	}
}

func toFloat64(v any) (float64, bool) {
	switch x := v.(type) {
	case int:
		return float64(x), true
	case int32:
		return float64(x), true
	case int64:
		return float64(x), true
	case float32:
		return float64(x), true
	case float64:
		return x, true
	case json.Number:
		f, err := x.Float64()
		return f, err == nil
	case string:
		s := strings.TrimSpace(x)
		if s == "" {
			return 0, false
		}
		f, err := strconv.ParseFloat(s, 64)
		return f, err == nil
	default:
		return 0, false
	}
}

func toBool(v any) (bool, bool) {
	switch x := v.(type) {
	case bool:
		return x, true
	case string:
		s := strings.ToLower(strings.TrimSpace(x))
		if s == "true" {
			return true, true
		}
		if s == "false" {
			return false, true
		}
	}
	return false, false
}

func toString(v any) string {
	if v == nil {
		return ""
	}
	if s, ok := v.(string); ok {
		return s
	}
	return fmt.Sprintf("%v", v)
}

func evalIn(actual, target any) bool {
	switch list := target.(type) {
	case []any:
		for _, item := range list {
			if compareEqual(actual, item) {
				return true
			}
		}
	case []string:
		for _, item := range list {
			if compareEqual(actual, item) {
				return true
			}
		}
	case string:
		for _, part := range strings.Split(list, ",") {
			if compareEqual(actual, strings.TrimSpace(part)) {
				return true
			}
		}
	}
	return false
}
