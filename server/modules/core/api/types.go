package api

import (
	"context"

	"github.com/google/uuid"
)

// UserIdentity 用户的外部推送身份（来源于 sys_user.ext 与 email），供消息中心专人推送使用。
type UserIdentity struct {
	UserID       uuid.UUID `json:"userId"`
	Email        string    `json:"email"`
	WeComUserID  string    `json:"wecomUserId,omitempty"`
	FeishuOpenID string    `json:"feishuOpenId,omitempty"`
}

// UserDirectory 供其他模块只读查询用户/角色关系的契约（禁止跨模块直接访问 core 表）。
type UserDirectory interface {
	// ResolveRoleUsers 返回启用角色编码对应的去重用户 ID 列表。
	ResolveRoleUsers(ctx context.Context, roleCodes []string) ([]uuid.UUID, error)
	// UserIdentities 批量查询用户的外部推送身份。
	UserIdentities(ctx context.Context, userIDs []uuid.UUID) ([]UserIdentity, error)
	// UserNames 批量解析用户显示名（昵称优先，昵称为空时回退用户名），用于审计字段展示。
	UserNames(ctx context.Context, userIDs []uuid.UUID) (map[uuid.UUID]string, error)
}
