package service

import (
	"context"
	"errors"
	"strings"
	"time"

	"base-admin/modules/workflow/model"
	"base-admin/pkg/appkit/auth"
	"base-admin/pkg/appkit/httpx"
	"base-admin/pkg/appkit/pgdb"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// SaveDelegateReq 新建 / 编辑审批代理规则。
type SaveDelegateReq struct {
	DelegateeID uuid.UUID `json:"delegateeId" binding:"required"`
	DefKey      string    `json:"defKey" binding:"max=64"`
	StartAt     string    `json:"startAt" binding:"required"`
	EndAt       string    `json:"endAt" binding:"required"`
	Status      *int16    `json:"status"`
	Remark      string    `json:"remark" binding:"max=500"`
}

// ListMyDelegates 查询当前用户配置的代理规则。
func (s *Service) ListMyDelegates(ctx context.Context, uid uuid.UUID, q httpx.PageQuery) (httpx.PageResult[model.WfDelegate], error) {
	offset, limit := q.Normalize()
	db := pgdb.DB(ctx).Model(&model.WfDelegate{}).Where("delegator_id = ?", uid)
	var total int64
	if err := db.Count(&total).Error; err != nil {
		return httpx.PageResult[model.WfDelegate]{}, err
	}
	var list []model.WfDelegate
	if err := db.Order("created_at DESC").Offset(offset).Limit(limit).Find(&list).Error; err != nil {
		return httpx.PageResult[model.WfDelegate]{}, err
	}
	return httpx.PageResult[model.WfDelegate]{List: list, Total: total}, nil
}

func parseFlexTime(raw string) (time.Time, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return time.Time{}, errors.New("empty time")
	}
	layouts := []string{time.RFC3339, "2006-01-02 15:04:05", "2006-01-02T15:04:05", "2006-01-02"}
	for _, layout := range layouts {
		if layout == time.RFC3339 {
			if t, err := time.Parse(time.RFC3339, s); err == nil {
				return t, nil
			}
			continue
		}
		if t, err := time.ParseInLocation(layout, s, time.Local); err == nil {
			return t, nil
		}
	}
	return time.Time{}, errors.New("invalid time")
}

// CreateDelegate 新建审批代理规则。
func (s *Service) CreateDelegate(ctx context.Context, ident *auth.Identity, req SaveDelegateReq) (*model.WfDelegate, error) {
	if req.DelegateeID == ident.UserID {
		return nil, httpx.BadRequestKey("workflow.delegate_self_forbidden")
	}
	if s.org == nil {
		return nil, httpx.InternalKey("appkit.internal_error", nil)
	}
	target, err := s.org.UserBriefByID(ctx, req.DelegateeID)
	if err != nil {
		return nil, err
	}
	if target == nil {
		return nil, httpx.NotFoundKey("workflow.delegate_target_not_found")
	}
	startAt, err := parseFlexTime(req.StartAt)
	if err != nil {
		return nil, httpx.BadRequestKey("workflow.invalid_delegate_time")
	}
	endAt, err := parseFlexTime(req.EndAt)
	if err != nil {
		return nil, httpx.BadRequestKey("workflow.invalid_delegate_time")
	}
	if !endAt.After(startAt) {
		return nil, httpx.BadRequestKey("workflow.invalid_delegate_time")
	}
	status := int16(1)
	if req.Status != nil {
		status = *req.Status
	}
	rule := &model.WfDelegate{
		DelegatorID:   ident.UserID,
		DelegatorName: displayNameOf(ident),
		DelegateeID:   target.ID,
		DelegateeName: displayName(*target),
		DefKey:        strings.TrimSpace(req.DefKey),
		StartAt:       startAt,
		EndAt:         endAt,
		Status:        status,
		Remark:        strings.TrimSpace(req.Remark),
	}
	if err := pgdb.DB(ctx).Create(rule).Error; err != nil {
		return nil, err
	}
	return rule, nil
}

// UpdateDelegate 更新本人代理规则。
func (s *Service) UpdateDelegate(ctx context.Context, ident *auth.Identity, id uuid.UUID, req SaveDelegateReq) error {
	var rule model.WfDelegate
	if err := pgdb.DB(ctx).Where("id = ? AND delegator_id = ?", id, ident.UserID).First(&rule).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return httpx.NotFoundKey("workflow.delegate_not_found")
		}
		return err
	}
	if req.DelegateeID == ident.UserID {
		return httpx.BadRequestKey("workflow.delegate_self_forbidden")
	}
	if s.org == nil {
		return httpx.InternalKey("appkit.internal_error", nil)
	}
	target, err := s.org.UserBriefByID(ctx, req.DelegateeID)
	if err != nil {
		return err
	}
	if target == nil {
		return httpx.NotFoundKey("workflow.delegate_target_not_found")
	}
	startAt, err := parseFlexTime(req.StartAt)
	if err != nil {
		return httpx.BadRequestKey("workflow.invalid_delegate_time")
	}
	endAt, err := parseFlexTime(req.EndAt)
	if err != nil {
		return httpx.BadRequestKey("workflow.invalid_delegate_time")
	}
	if !endAt.After(startAt) {
		return httpx.BadRequestKey("workflow.invalid_delegate_time")
	}
	fields := map[string]any{
		"delegatee_id":   target.ID,
		"delegatee_name": displayName(*target),
		"def_key":        strings.TrimSpace(req.DefKey),
		"start_at":       startAt,
		"end_at":         endAt,
		"remark":         strings.TrimSpace(req.Remark),
	}
	if req.Status != nil {
		fields["status"] = *req.Status
	}
	return pgdb.DB(ctx).Model(&model.WfDelegate{}).Where("id = ?", id).Updates(fields).Error
}

// DeleteDelegate 删除本人代理规则。
func (s *Service) DeleteDelegate(ctx context.Context, ident *auth.Identity, id uuid.UUID) error {
	res := pgdb.DB(ctx).Where("id = ? AND delegator_id = ?", id, ident.UserID).Delete(&model.WfDelegate{})
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return httpx.NotFoundKey("workflow.delegate_not_found")
	}
	return nil
}
