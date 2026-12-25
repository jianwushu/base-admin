package model

import (
	"time"

	"base-admin/pkg/appkit/pgdb"

	"github.com/google/uuid"
)

// 版本状态。
const (
	VersionDraft     = "draft"
	VersionPublished = "published"
	VersionArchived  = "archived"
)

// 权限范围类型与目标类型。
const (
	ScopeStart = "start"
	ScopeQuery = "query"

	ScopeAll    = "all"
	ScopeCustom = "custom"

	TargetUser = "user"
	TargetRole = "role"
	TargetDept = "dept"
)

// WfDefinition 流程定义主表。
type WfDefinition struct {
	pgdb.BaseModel
	Code            string           `gorm:"size:64;not null" json:"code"`
	Name            string           `gorm:"size:128;not null" json:"name"`
	BizType         string           `gorm:"size:64;not null;default:''" json:"bizType"`
	Category        string           `gorm:"size:64;not null;default:'general'" json:"category"`
	Description     string           `gorm:"size:500;not null;default:''" json:"description"`
	Icon            string           `gorm:"size:64;not null;default:''" json:"icon"`
	Sort            int              `gorm:"not null;default:0" json:"sort"`
	Status          int16            `gorm:"not null;default:0" json:"status"`
	StartScope      string           `gorm:"size:16;not null;default:'custom'" json:"startScope"`
	Settings        WorkflowSettings `gorm:"type:jsonb;not null;default:'{}'" json:"settings"`
	ActiveVersionID *uuid.UUID       `gorm:"type:uuid" json:"activeVersionId,omitempty"`
	ActiveVersion   int              `gorm:"not null;default:0" json:"activeVersion"`
	Version         int              `gorm:"not null;default:1" json:"version"`
}

func (WfDefinition) TableName() string { return "wf_definition" }

// WfDefinitionVersion 流程定义版本（画布与表单 Schema 单一数据源，归档版本不可修改）。
type WfDefinitionVersion struct {
	pgdb.BaseModel
	DefID       uuid.UUID     `gorm:"type:uuid;not null" json:"defId"`
	Version     int           `gorm:"not null" json:"version"`
	Status      string        `gorm:"size:16;not null;default:'draft'" json:"status"`
	Graph       WorkflowGraph `gorm:"type:jsonb;not null;default:'{}'" json:"graph"`
	FormSchema  FormFieldList `gorm:"type:jsonb;not null;default:'[]'" json:"formSchema"`
	PublishNote string        `gorm:"size:256;not null;default:''" json:"publishNote"`
	PublishedAt *time.Time    `json:"publishedAt,omitempty"`
}

func (WfDefinitionVersion) TableName() string { return "wf_definition_version" }

// WfDefinitionScope 流程定义权限范围（发起权限 / 查询共享权限）。
type WfDefinitionScope struct {
	pgdb.BaseModel
	DefID      uuid.UUID `gorm:"type:uuid;not null" json:"defId"`
	ScopeType  string    `gorm:"size:16;not null;default:'start'" json:"scopeType"`
	TargetType string    `gorm:"size:16;not null" json:"targetType"`
	TargetID   uuid.UUID `gorm:"type:uuid;not null" json:"targetId"`
	IncludeSub bool      `gorm:"not null;default:true" json:"includeSub"`
}

func (WfDefinitionScope) TableName() string { return "wf_definition_scope" }
