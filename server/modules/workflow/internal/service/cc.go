package service

import (
	"context"
	"strings"
	"time"

	"base-admin/modules/workflow/model"
	"base-admin/pkg/appkit/httpx"
	"base-admin/pkg/appkit/pgdb"

	"github.com/google/uuid"
)

// CCQuery 抄送列表查询。
type CCQuery struct {
	httpx.PageQuery
	Keyword string
	IsRead  *bool
}

// CCItem 抄送列表项（附带实例信息）。
type CCItem struct {
	model.WfCC
	InstNo         string `json:"instNo"`
	DefKey         string `json:"defKey"`
	DefName        string `json:"defName"`
	Title          string `json:"title"`
	Summary        string `json:"summary"`
	InitiatorName  string `json:"initiatorName"`
	InstanceStatus string `json:"instanceStatus"`
}

// ListMyCC 查询抄送给当前用户的记录。
func (s *Service) ListMyCC(ctx context.Context, uid uuid.UUID, q CCQuery) (httpx.PageResult[CCItem], error) {
	offset, limit := q.Normalize()
	db := pgdb.DB(ctx).Model(&model.WfCC{}).Where("user_id = ?", uid)
	if q.IsRead != nil {
		db = db.Where("is_read = ?", *q.IsRead)
	}
	if kw := strings.TrimSpace(q.Keyword); kw != "" {
		ids, err := s.instanceIDsByKeyword(ctx, kw)
		if err != nil {
			return httpx.PageResult[CCItem]{}, err
		}
		if len(ids) == 0 {
			return httpx.PageResult[CCItem]{List: []CCItem{}, Total: 0}, nil
		}
		db = db.Where("instance_id IN ?", ids)
	}
	var total int64
	if err := db.Count(&total).Error; err != nil {
		return httpx.PageResult[CCItem]{}, err
	}
	var rows []model.WfCC
	if err := db.Order("created_at DESC").Offset(offset).Limit(limit).Find(&rows).Error; err != nil {
		return httpx.PageResult[CCItem]{}, err
	}
	instMap := map[uuid.UUID]model.WfInstance{}
	if len(rows) > 0 {
		ids := make([]uuid.UUID, 0, len(rows))
		seen := map[uuid.UUID]bool{}
		for _, r := range rows {
			if !seen[r.InstanceID] {
				seen[r.InstanceID] = true
				ids = append(ids, r.InstanceID)
			}
		}
		var insts []model.WfInstance
		if err := pgdb.DB(ctx).Where("id IN ?", ids).Find(&insts).Error; err != nil {
			return httpx.PageResult[CCItem]{}, err
		}
		for _, inst := range insts {
			instMap[inst.ID] = inst
		}
	}
	list := make([]CCItem, 0, len(rows))
	for _, r := range rows {
		item := CCItem{WfCC: r}
		if inst, ok := instMap[r.InstanceID]; ok {
			item.InstNo = inst.InstNo
			item.DefKey = inst.DefKey
			item.DefName = inst.DefName
			item.Title = inst.Title
			item.Summary = inst.Summary
			item.InitiatorName = inst.InitiatorName
			item.InstanceStatus = inst.Status
		}
		list = append(list, item)
	}
	return httpx.PageResult[CCItem]{List: list, Total: total}, nil
}

// MarkCCRead 标记单条抄送已读。
func (s *Service) MarkCCRead(ctx context.Context, uid, ccID uuid.UUID) error {
	res := pgdb.DB(ctx).Model(&model.WfCC{}).
		Where("id = ? AND user_id = ?", ccID, uid).
		Updates(map[string]any{"is_read": true, "read_at": time.Now()})
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return httpx.NotFoundKey("workflow.cc_not_found")
	}
	return nil
}

// MarkAllCCRead 标记当前用户全部抄送已读。
func (s *Service) MarkAllCCRead(ctx context.Context, uid uuid.UUID) (int64, error) {
	res := pgdb.DB(ctx).Model(&model.WfCC{}).
		Where("user_id = ? AND is_read = false", uid).
		Updates(map[string]any{"is_read": true, "read_at": time.Now()})
	return res.RowsAffected, res.Error
}
