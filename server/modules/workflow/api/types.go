package api

import (
	"github.com/google/uuid"
)

// 流程实例状态。
const (
	StatusDraft      = "draft"      // 草稿（仅发起人可见）
	StatusRunning    = "running"    // 审批中
	StatusApproved   = "approved"   // 已通过（终态）
	StatusRejected   = "rejected"   // 已驳回（终态）
	StatusWithdrawn  = "withdrawn"  // 已撤回（终态）
	StatusTerminated = "terminated" // 已终止（终态）
)

// 任务状态。
const (
	TaskPending     = "pending"     // 待处理
	TaskApproved    = "approved"    // 已同意
	TaskRejected    = "rejected"    // 已驳回
	TaskCancelled   = "cancelled"   // 已取消
	TaskTransferred = "transferred" // 已转办
	TaskWaiting     = "waiting"     // 等待激活（依次审批 / 后加签）
)

// 任务类型。
const (
	TaskTypeApprove = "approve"
	TaskTypeAddSign = "add_sign"
)

// 审批流转动作（写入 wf_history）。
const (
	ActionSubmit    = "submit"
	ActionResubmit  = "resubmit"
	ActionApprove   = "approve"
	ActionReject    = "reject"
	ActionWithdraw  = "withdraw"
	ActionTerminate = "terminate"
	ActionTransfer  = "transfer"
	ActionAddSign   = "add_sign"
	ActionCC        = "cc"
	ActionAutoPass  = "auto_pass"
	ActionDelegate  = "delegate"
	ActionRemind    = "remind"
)

// 加签模式。
const (
	AddSignBefore = "before" // 前加签：加签人先审批，全部通过后恢复原审批人待办
	AddSignAfter  = "after"  // 后加签：原审批人通过后由加签人继续审批
)

// 审批人类型。
const (
	ApproverUser            = "user"
	ApproverRole            = "role"
	ApproverDeptLeader      = "dept_leader"
	ApproverMultiDeptLeader = "multi_dept_leader"
	ApproverFormField       = "form_field"
	ApproverCustomResolver  = "custom_resolver"
	ApproverInitiatorSelf   = "initiator_self"
)

// 审批模式。
const (
	ModeAny        = "any"
	ModeAll        = "all"
	ModePercent    = "percent"
	ModeSequential = "sequential"
)

// 空审批人策略。
const (
	EmptyAutoPass    = "auto_pass"
	EmptyReject      = "reject"
	EmptyAssignAdmin = "assign_admin"
)

// 驳回策略。
const (
	RejectToStart   = "to_start"
	RejectToPrev    = "to_prev"
	RejectToAny     = "to_any"
	RejectEndReject = "end_reject"
)

// CompletedEvent 审批实例到达终态时的回调载荷（在同事务内同步传递给 BizHandler）。
type CompletedEvent struct {
	InstanceID   uuid.UUID      `json:"instanceId"`
	DefKey       string         `json:"defKey"`
	BizType      string         `json:"bizType"`
	BizID        *uuid.UUID     `json:"bizId,omitempty"`
	Status       string         `json:"status"` // approved | rejected | withdrawn | terminated
	Comment      string         `json:"comment,omitempty"`
	OperatorID   uuid.UUID      `json:"operatorId"`
	OperatorName string         `json:"operatorName,omitempty"`
	FormData     map[string]any `json:"formData,omitempty"`
}

// FormFieldOption 表单下拉选项。
type FormFieldOption struct {
	Label string `json:"label"`
	Value string `json:"value"`
}

// VisibleCondition 表单字段显隐联动条件（满足时显示，否则隐藏并跳过必填校验）。
type VisibleCondition struct {
	Field    string `json:"field"`
	Operator string `json:"operator"` // == | != | > | >= | < | <= | in
	Value    string `json:"value"`
}

// SubTableColumn 子表列配置。
type SubTableColumn struct {
	Key       string            `json:"key"`
	Label     string            `json:"label"`
	Type      string            `json:"type"` // text | number | select | date
	Required  bool              `json:"required,omitempty"`
	Precision *int              `json:"precision,omitempty"`
	Unit      string            `json:"unit,omitempty"`
	Options   []FormFieldOption `json:"options,omitempty"`
	Width     int               `json:"width,omitempty"`
}

// FormField 通用表单字段定义（发起表单、实例展示快照与业务对象默认展示字段）。
type FormField struct {
	Key          string            `json:"key"`
	Label        string            `json:"label"`
	Type         string            `json:"type"` // text | textarea | number | money | date | datetime | daterange | select | radio | checkbox | dict | user | dept | switch | subtable
	Required     bool              `json:"required,omitempty"`
	Placeholder  string            `json:"placeholder,omitempty"`
	DefaultValue any               `json:"defaultValue,omitempty"`
	Options      []FormFieldOption `json:"options,omitempty"`
	DictCode     string            `json:"dictCode,omitempty"`
	Unit         string            `json:"unit,omitempty"`
	Precision    *int              `json:"precision,omitempty"`
	Min          *float64          `json:"min,omitempty"`
	Max          *float64          `json:"max,omitempty"`
	Group        string            `json:"group,omitempty"`
	Span         int               `json:"span,omitempty"` // 1 | 2 | 3（占列数，默认 1）
	Format       string            `json:"format,omitempty"`
	Readonly     bool              `json:"readonly,omitempty"`
	Sort         int               `json:"sort,omitempty"`
	Columns      []SubTableColumn  `json:"columns,omitempty"`
	SumField     string            `json:"sumField,omitempty"`
	SumFrom      string            `json:"sumFrom,omitempty"`
	VisibleWhen  *VisibleCondition `json:"visibleWhen,omitempty"`
}

// BizObjectOption 业务对象选项（由业务模块注册，workflow 本身不硬编码任何业务类型）。
type BizObjectOption struct {
	Code       string      `json:"code"`
	Name       string      `json:"name"`
	Module     string      `json:"module,omitempty"`
	FormSchema []FormField `json:"formSchema,omitempty"`
}
