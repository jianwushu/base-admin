package model

import (
	"time"

	"base-admin/pkg/appkit/pgdb"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// WfInstance 流程运行实例表（含草稿）。
type WfInstance struct {
	pgdb.BaseModel
	InstNo            string     `gorm:"size:64;not null" json:"instNo"`
	DefID             uuid.UUID  `gorm:"type:uuid;not null" json:"defId"`
	DefKey            string     `gorm:"size:64;not null" json:"defKey"`
	DefName           string     `gorm:"size:128;not null;default:''" json:"defName"`
	VersionID         uuid.UUID  `gorm:"type:uuid;not null" json:"versionId"`
	Version           int        `gorm:"not null;default:1" json:"version"`
	BizType           string     `gorm:"size:64;not null;default:''" json:"bizType"`
	BizID             *uuid.UUID `gorm:"type:uuid" json:"bizId,omitempty"`
	Title             string     `gorm:"size:200;not null;default:''" json:"title"`
	Summary           string     `gorm:"size:500;not null;default:''" json:"summary"`
	FormData          JSONMap    `gorm:"type:jsonb;not null;default:'{}'" json:"formData"`
	SelfAssignees     JSONMap    `gorm:"type:jsonb;not null;default:'{}'" json:"selfAssignees"`
	InitiatorID       uuid.UUID  `gorm:"type:uuid;not null" json:"initiatorId"`
	InitiatorName     string     `gorm:"size:64;not null;default:''" json:"initiatorName"`
	InitiatorDeptID   *uuid.UUID `gorm:"type:uuid" json:"initiatorDeptId,omitempty"`
	InitiatorDeptName string     `gorm:"size:64;not null;default:''" json:"initiatorDeptName"`
	Status            string     `gorm:"size:16;not null;default:'running'" json:"status"`
	CurrentNodeNames  string     `gorm:"size:512;not null;default:''" json:"currentNodeNames"`
	InitiatorDeleted  bool       `gorm:"not null;default:false" json:"initiatorDeleted"`
	StartedAt         *time.Time `json:"startedAt,omitempty"`
	FinishedAt        *time.Time `json:"finishedAt,omitempty"`
	DurationSec       int64      `gorm:"not null;default:0" json:"durationSec"`
	VersionNo         int        `gorm:"column:lock_version;not null;default:1" json:"-"`
}

func (WfInstance) TableName() string { return "wf_instance" }

// WfExecution 并行分支执行流（Token 模型）。
type WfExecution struct {
	ID             uuid.UUID  `gorm:"type:uuid;primaryKey" json:"id"`
	InstanceID     uuid.UUID  `gorm:"type:uuid;not null" json:"instanceId"`
	ParentExecID   *uuid.UUID `gorm:"type:uuid" json:"parentExecId,omitempty"`
	ForkNodeKey    string     `gorm:"size:64;not null;default:''" json:"forkNodeKey"`
	CurrentNodeKey string     `gorm:"size:64;not null" json:"currentNodeKey"`
	Status         string     `gorm:"size:16;not null;default:'active'" json:"status"`
	CreatedAt      time.Time  `gorm:"autoCreateTime" json:"createdAt"`
	UpdatedAt      time.Time  `gorm:"autoUpdateTime" json:"updatedAt"`
}

func (m *WfExecution) BeforeCreate(_ *gorm.DB) error {
	if m.ID == uuid.Nil {
		m.ID = pgdb.NewID()
	}
	return nil
}

func (WfExecution) TableName() string { return "wf_execution" }

// WfTask 审批任务表（待办 / 已办 / 加签子任务）。
type WfTask struct {
	ID                   uuid.UUID  `gorm:"type:uuid;primaryKey" json:"id"`
	InstanceID           uuid.UUID  `gorm:"type:uuid;not null" json:"instanceId"`
	ExecutionID          uuid.UUID  `gorm:"type:uuid;not null" json:"executionId"`
	NodeKey              string     `gorm:"size:64;not null" json:"nodeKey"`
	NodeName             string     `gorm:"size:128;not null" json:"nodeName"`
	TaskType             string     `gorm:"size:16;not null;default:'approve'" json:"taskType"`
	ApproveMode          string     `gorm:"size:16;not null;default:'any'" json:"approveMode"`
	ApprovePercent       int        `gorm:"not null;default:0" json:"approvePercent"`
	SeqOrder             int        `gorm:"not null;default:0" json:"seqOrder"`
	ParentTaskID         *uuid.UUID `gorm:"type:uuid" json:"parentTaskId,omitempty"`
	AddSignType          string     `gorm:"size:16;not null;default:''" json:"addSignType,omitempty"`
	AssigneeID           uuid.UUID  `gorm:"type:uuid;not null" json:"assigneeId"`
	AssigneeName         string     `gorm:"size:64;not null;default:''" json:"assigneeName"`
	OriginalAssigneeID   *uuid.UUID `gorm:"type:uuid" json:"originalAssigneeId,omitempty"`
	OriginalAssigneeName string     `gorm:"size:64;not null;default:''" json:"originalAssigneeName,omitempty"`
	Status               string     `gorm:"size:16;not null;default:'pending'" json:"status"`
	Comment              string     `gorm:"size:1000;not null;default:''" json:"comment"`
	DueAt                *time.Time `json:"dueAt,omitempty"`
	RemindCount          int        `gorm:"not null;default:0" json:"remindCount"`
	HandledAt            *time.Time `json:"handledAt,omitempty"`
	CreatedAt            time.Time  `gorm:"autoCreateTime" json:"createdAt"`
	UpdatedAt            time.Time  `gorm:"autoUpdateTime" json:"updatedAt"`
}

func (m *WfTask) BeforeCreate(_ *gorm.DB) error {
	if m.ID == uuid.Nil {
		m.ID = pgdb.NewID()
	}
	return nil
}

func (WfTask) TableName() string { return "wf_task" }

// WfHistory 审批流转记录表（只追加审计轨迹）。
type WfHistory struct {
	ID           uuid.UUID  `gorm:"type:uuid;primaryKey" json:"id"`
	InstanceID   uuid.UUID  `gorm:"type:uuid;not null" json:"instanceId"`
	TaskID       *uuid.UUID `gorm:"type:uuid" json:"taskId,omitempty"`
	NodeKey      string     `gorm:"size:64;not null;default:''" json:"nodeKey"`
	NodeName     string     `gorm:"size:128;not null;default:''" json:"nodeName"`
	Action       string     `gorm:"size:32;not null" json:"action"`
	OperatorID   *uuid.UUID `gorm:"type:uuid" json:"operatorId,omitempty"`
	OperatorName string     `gorm:"size:64;not null;default:''" json:"operatorName"`
	Comment      string     `gorm:"size:1000;not null;default:''" json:"comment"`
	TargetInfo   string     `gorm:"size:256;not null;default:''" json:"targetInfo"`
	Attachments  JSONMap    `gorm:"type:jsonb;not null;default:'{}'" json:"attachments"`
	DurationSec  int64      `gorm:"not null;default:0" json:"durationSec"`
	CreatedAt    time.Time  `gorm:"autoCreateTime" json:"createdAt"`
}

func (m *WfHistory) BeforeCreate(_ *gorm.DB) error {
	if m.ID == uuid.Nil {
		m.ID = pgdb.NewID()
	}
	return nil
}

func (WfHistory) TableName() string { return "wf_history" }

// WfCC 抄送记录表。
type WfCC struct {
	ID         uuid.UUID  `gorm:"type:uuid;primaryKey" json:"id"`
	InstanceID uuid.UUID  `gorm:"type:uuid;not null" json:"instanceId"`
	NodeKey    string     `gorm:"size:64;not null;default:''" json:"nodeKey"`
	NodeName   string     `gorm:"size:128;not null;default:''" json:"nodeName"`
	UserID     uuid.UUID  `gorm:"type:uuid;not null" json:"userId"`
	UserName   string     `gorm:"size:64;not null;default:''" json:"userName"`
	IsRead     bool       `gorm:"not null;default:false" json:"isRead"`
	ReadAt     *time.Time `json:"readAt,omitempty"`
	CreatedAt  time.Time  `gorm:"autoCreateTime" json:"createdAt"`
}

func (m *WfCC) BeforeCreate(_ *gorm.DB) error {
	if m.ID == uuid.Nil {
		m.ID = pgdb.NewID()
	}
	return nil
}

func (WfCC) TableName() string { return "wf_cc" }

// WfDelegate 审批代理规则表。
type WfDelegate struct {
	pgdb.BaseModel
	DelegatorID   uuid.UUID `gorm:"type:uuid;not null" json:"delegatorId"`
	DelegatorName string    `gorm:"size:64;not null;default:''" json:"delegatorName"`
	DelegateeID   uuid.UUID `gorm:"type:uuid;not null" json:"delegateeId"`
	DelegateeName string    `gorm:"size:64;not null;default:''" json:"delegateeName"`
	DefKey        string    `gorm:"size:64;not null;default:''" json:"defKey"`
	StartAt       time.Time `gorm:"not null" json:"startAt"`
	EndAt         time.Time `gorm:"not null" json:"endAt"`
	Status        int16     `gorm:"not null;default:1" json:"status"`
	Remark        string    `gorm:"size:500;not null;default:''" json:"remark"`
}

func (WfDelegate) TableName() string { return "wf_delegate" }
