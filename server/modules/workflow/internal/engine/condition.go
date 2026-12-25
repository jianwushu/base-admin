package engine

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"base-admin/modules/workflow/model"
)

// validOperators 条件操作符白名单。
var validOperators = map[string]bool{
	"eq": true, "ne": true, "gt": true, "gte": true, "lt": true, "lte": true, "in": true, "contains": true,
}

// EvalConditionGroup 对条件组求值（nil 或空条件返回 true）。
func EvalConditionGroup(g *model.ConditionGroup, formData map[string]any) bool {
	if g == nil || (len(g.Rules) == 0 && len(g.Groups) == 0) {
		return true
	}
	logic := strings.ToLower(strings.TrimSpace(g.Logic))
	if logic == "or" {
		for _, r := range g.Rules {
			if evalRule(r, formData) {
				return true
			}
		}
		for _, sub := range g.Groups {
			if EvalConditionGroup(&sub, formData) {
				return true
			}
		}
		return false
	}
	for _, r := range g.Rules {
		if !evalRule(r, formData) {
			return false
		}
	}
	for _, sub := range g.Groups {
		if !EvalConditionGroup(&sub, formData) {
			return false
		}
	}
	return true
}

// ValidateConditionGroup 校验条件组结构（字段非空、操作符合法、嵌套 logic 合法）。
func ValidateConditionGroup(owner string, g *model.ConditionGroup) error {
	if g == nil {
		return nil
	}
	logic := strings.ToLower(strings.TrimSpace(g.Logic))
	if logic != "" && logic != "and" && logic != "or" {
		return fmt.Errorf("%s: 条件组逻辑只能为 and 或 or", owner)
	}
	for _, r := range g.Rules {
		if strings.TrimSpace(r.Field) == "" || !validOperators[strings.ToLower(strings.TrimSpace(r.Operator))] {
			return fmt.Errorf("%s: 条件规则字段不能为空且操作符必须合法", owner)
		}
	}
	for _, sub := range g.Groups {
		if err := ValidateConditionGroup(owner, &sub); err != nil {
			return err
		}
	}
	return nil
}

func evalRule(r model.ConditionRule, formData map[string]any) bool {
	actual, exists := formData[r.Field]
	op := strings.ToLower(strings.TrimSpace(r.Operator))
	if !exists || actual == nil {
		return op == "ne" && r.Value != nil && toString(r.Value) != ""
	}
	switch op {
	case "eq":
		return compareEqual(actual, r.Value)
	case "ne":
		return !compareEqual(actual, r.Value)
	case "gt":
		cmp, ok := compareNumber(actual, r.Value)
		return ok && cmp > 0
	case "gte":
		cmp, ok := compareNumber(actual, r.Value)
		return ok && cmp >= 0
	case "lt":
		cmp, ok := compareNumber(actual, r.Value)
		return ok && cmp < 0
	case "lte":
		cmp, ok := compareNumber(actual, r.Value)
		return ok && cmp <= 0
	case "in":
		return evalIn(actual, r.Value)
	case "contains":
		return evalContains(actual, r.Value)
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

func evalContains(actual, target any) bool {
	if list, ok := actual.([]any); ok {
		for _, item := range list {
			if compareEqual(item, target) {
				return true
			}
		}
		return false
	}
	if list, ok := actual.([]string); ok {
		for _, item := range list {
			if compareEqual(item, target) {
				return true
			}
		}
		return false
	}
	needle := strings.TrimSpace(toString(target))
	if needle == "" {
		return false
	}
	return strings.Contains(strings.ToLower(toString(actual)), strings.ToLower(needle))
}
