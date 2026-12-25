package service

import (
	"context"
	"strings"
	"time"

	coreapi "base-admin/modules/core/api"
	wfapi "base-admin/modules/workflow/api"
	"base-admin/modules/workflow/internal/engine"
	"base-admin/modules/workflow/model"
	"base-admin/pkg/appkit/pgdb"

	"github.com/google/uuid"
)

// Assignee 解析后的审批人 / 抄送人信息。
type Assignee struct {
	ID           uuid.UUID  `json:"id"`
	Username     string     `json:"username"`
	Nickname     string     `json:"nickname"`
	OriginalID   *uuid.UUID `json:"originalId,omitempty"`
	OriginalName string     `json:"originalName,omitempty"`
}

func (a Assignee) DisplayName() string {
	if strings.TrimSpace(a.Nickname) != "" {
		return a.Nickname
	}
	return a.Username
}

// resolveNodeAssignees 解析节点审批人 / 抄送人（含委托代理替换）。
// selfAssignees 为发起人 / 审批人在运行期自选的节点审批人（nodeKey -> userIds）。
func (s *Service) resolveNodeAssignees(
	ctx context.Context,
	node model.GraphNode,
	formData map[string]any,
	initiatorID uuid.UUID,
	initiatorDeptID *uuid.UUID,
	selfAssignees map[string][]uuid.UUID,
	defKey string,
	applyDelegate bool,
) ([]Assignee, error) {
	var ids []uuid.UUID
	switch node.ApproverType {
	case engine.ApproverUser:
		ids = parseUUIDs(node.ApproverIDs)

	case engine.ApproverRole:
		roleIDs := parseUUIDs(node.ApproverIDs)
		if len(roleIDs) > 0 && s.org != nil {
			uids, err := s.org.UserIDsByRoleIDs(ctx, roleIDs)
			if err != nil {
				return nil, err
			}
			ids = uids
		}

	case engine.ApproverDeptLeader:
		ids = s.resolveDeptLeaders(ctx, node, initiatorDeptID, false)

	case engine.ApproverMultiDeptLeader:
		ids = s.resolveDeptLeaders(ctx, node, initiatorDeptID, true)

	case engine.ApproverFormField:
		if formData != nil {
			if raw, ok := formData[strings.TrimSpace(node.ApproverField)]; ok && raw != nil {
				ids = extractUUIDsFromAny(raw)
			}
		}

	case engine.ApproverCustomResolver:
		if fn, ok := s.getApproverResolver(node.ResolverKey); ok {
			resolved, err := fn(ctx, formData, initiatorID)
			if err != nil {
				return nil, err
			}
			ids = dedupeUUIDs(resolved)
		}

	case engine.ApproverInitiatorSelf:
		if len(selfAssignees[node.ID]) > 0 {
			ids = selfAssignees[node.ID]
		} else if configured := parseUUIDs(node.ApproverIDs); len(configured) > 0 {
			ids = configured
		} else if initiatorID != uuid.Nil {
			ids = []uuid.UUID{initiatorID}
		}
	}

	ids = dedupeUUIDs(ids)
	if len(ids) == 0 || s.org == nil {
		return nil, nil
	}
	users, err := s.org.ActiveUsersByIDs(ctx, ids)
	if err != nil {
		return nil, err
	}
	if len(users) == 0 {
		return nil, nil
	}

	// 委托代理：为每个审批人查找生效中的代理规则
	finalIDs := make([]uuid.UUID, 0, len(users))
	originOf := make(map[uuid.UUID]uuid.UUID)
	if applyDelegate {
		now := time.Now()
		delegates, err := s.findActiveDelegates(ctx, ids, defKey, now)
		if err != nil {
			return nil, err
		}
		for _, u := range users {
			target := u.ID
			if d, ok := delegates[u.ID]; ok && d.DelegateeID != u.ID {
				originOf[d.DelegateeID] = u.ID
				target = d.DelegateeID
			}
			finalIDs = append(finalIDs, target)
		}
		finalIDs = dedupeUUIDs(finalIDs)
	} else {
		for _, u := range users {
			finalIDs = append(finalIDs, u.ID)
		}
	}

	allIDs := append([]uuid.UUID{}, finalIDs...)
	for _, orig := range originOf {
		allIDs = append(allIDs, orig)
	}
	briefs, err := s.org.ActiveUsersByIDs(ctx, dedupeUUIDs(allIDs))
	if err != nil {
		return nil, err
	}
	byID := make(map[uuid.UUID]coreapi.UserBrief, len(briefs))
	for _, b := range briefs {
		byID[b.ID] = b
	}
	out := make([]Assignee, 0, len(finalIDs))
	for _, id := range finalIDs {
		b, ok := byID[id]
		if !ok {
			continue
		}
		item := Assignee{ID: b.ID, Username: b.Username, Nickname: b.Nickname}
		if origID, ok := originOf[id]; ok {
			if ob, ok := byID[origID]; ok {
				oid := origID
				item.OriginalID = &oid
				item.OriginalName = displayName(ob)
			}
		}
		out = append(out, item)
	}
	return out, nil
}

// resolveDeptLeaders 解析部门主管。
// multi=false：取第 LeaderLevel 级部门（默认 1=直属部门）负责人，若该部门未设置则继续向上追溯；
// multi=true：从第 LeaderLevel 级开始逐级向上，收集每一级部门的负责人。
func (s *Service) resolveDeptLeaders(ctx context.Context, node model.GraphNode, initiatorDeptID *uuid.UUID, multi bool) []uuid.UUID {
	if s.org == nil {
		return nil
	}
	deptIDs := parseUUIDs(node.ApproverIDs)
	if len(deptIDs) == 0 && initiatorDeptID != nil && *initiatorDeptID != uuid.Nil {
		deptIDs = []uuid.UUID{*initiatorDeptID}
	}
	if len(deptIDs) == 0 {
		return nil
	}
	level := node.LeaderLevel
	if level <= 0 {
		level = 1
	}
	var out []uuid.UUID
	for _, deptID := range deptIDs {
		chain, err := s.org.DeptChain(ctx, deptID)
		if err != nil || len(chain) == 0 {
			continue
		}
		start := level - 1
		if start >= len(chain) {
			continue
		}
		if multi {
			for i := start; i < len(chain); i++ {
				if chain[i].LeaderUserID != nil {
					out = append(out, *chain[i].LeaderUserID)
				}
			}
			continue
		}
		for i := start; i < len(chain); i++ {
			if chain[i].LeaderUserID != nil {
				out = append(out, *chain[i].LeaderUserID)
				break
			}
		}
	}
	return dedupeUUIDs(out)
}

// findActiveDelegates 查询 delegator 当前生效的代理规则（defKey 为空表示全部流程）。
func (s *Service) findActiveDelegates(ctx context.Context, delegatorIDs []uuid.UUID, defKey string, now time.Time) (map[uuid.UUID]model.WfDelegate, error) {
	out := make(map[uuid.UUID]model.WfDelegate)
	if len(delegatorIDs) == 0 {
		return out, nil
	}
	var rules []model.WfDelegate
	err := pgdb.DB(ctx).
		Where("delegator_id IN ? AND status = 1 AND start_at <= ? AND end_at >= ? AND (def_key = '' OR def_key = ?)", delegatorIDs, now, now, defKey).
		Order("updated_at DESC").
		Find(&rules).Error
	if err != nil {
		return nil, err
	}
	for _, r := range rules {
		if _, exists := out[r.DelegatorID]; !exists {
			out[r.DelegatorID] = r
		}
	}
	return out, nil
}

func displayName(b coreapi.UserBrief) string {
	if strings.TrimSpace(b.Nickname) != "" {
		return b.Nickname
	}
	return b.Username
}

func parseUUIDs(raw []string) []uuid.UUID {
	seen := make(map[uuid.UUID]bool, len(raw))
	out := make([]uuid.UUID, 0, len(raw))
	for _, s := range raw {
		id, err := uuid.Parse(strings.TrimSpace(s))
		if err != nil || id == uuid.Nil || seen[id] {
			continue
		}
		seen[id] = true
		out = append(out, id)
	}
	return out
}

func dedupeUUIDs(raw []uuid.UUID) []uuid.UUID {
	seen := make(map[uuid.UUID]bool, len(raw))
	out := make([]uuid.UUID, 0, len(raw))
	for _, id := range raw {
		if id == uuid.Nil || seen[id] {
			continue
		}
		seen[id] = true
		out = append(out, id)
	}
	return out
}

func extractUUIDsFromAny(v any) []uuid.UUID {
	switch x := v.(type) {
	case uuid.UUID:
		if x == uuid.Nil {
			return nil
		}
		return []uuid.UUID{x}
	case string:
		return parseUUIDs(strings.Split(x, ","))
	case []string:
		return parseUUIDs(x)
	case []any:
		strs := make([]string, 0, len(x))
		for _, item := range x {
			if s, ok := item.(string); ok {
				strs = append(strs, s)
			}
		}
		return parseUUIDs(strs)
	default:
		return nil
	}
}

func parseSelfAssignees(raw model.JSONMap) map[string][]uuid.UUID {
	out := make(map[string][]uuid.UUID, len(raw))
	for nodeKey, val := range raw {
		if ids := extractUUIDsFromAny(val); len(ids) > 0 {
			out[nodeKey] = ids
		}
	}
	return out
}

// ListUserOptions 供流程设计器 / 转办弹窗使用的用户选项。
func (s *Service) ListUserOptions(ctx context.Context, keyword string) ([]coreapi.UserBrief, error) {
	if s.org == nil {
		return nil, nil
	}
	return s.org.ListUserOptions(ctx, keyword)
}

// ListRoleOptions 供流程设计器使用的角色选项。
func (s *Service) ListRoleOptions(ctx context.Context) ([]coreapi.RoleOption, error) {
	if s.org == nil {
		return nil, nil
	}
	return s.org.ListRoleOptions(ctx)
}

// ListDeptOptions 供流程设计器使用的部门选项。
func (s *Service) ListDeptOptions(ctx context.Context) ([]coreapi.DeptBrief, error) {
	if s.org == nil {
		return nil, nil
	}
	return s.org.ListDeptOptions(ctx)
}

// RegisterApproverResolverFunc 是 wfapi.ApproverResolverFunc 的别名导出，便于业务模块引用。
type ApproverResolverFunc = wfapi.ApproverResolverFunc
