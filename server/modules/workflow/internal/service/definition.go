package service

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	wfapi "base-admin/modules/workflow/api"
	"base-admin/modules/workflow/internal/engine"
	"base-admin/modules/workflow/model"
	"base-admin/pkg/appkit/auth"
	"base-admin/pkg/appkit/httpx"
	"base-admin/pkg/appkit/i18n"
	"base-admin/pkg/appkit/pgdb"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

const (
	ExportSchemaVersion = 1
	ExportKind          = "workflow.definition"
)

// DefinitionQuery 流程定义列表查询。
type DefinitionQuery struct {
	httpx.PageQuery
	Keyword  string
	Category string
	BizType  string
	Status   *int16
}

// SaveDefinitionReq 新建 / 编辑流程定义基础信息。
type SaveDefinitionReq struct {
	Code        string                  `json:"code" binding:"required,max=64"`
	Name        string                  `json:"name" binding:"required,max=128"`
	BizType     string                  `json:"bizType" binding:"max=64"`
	Category    string                  `json:"category" binding:"max=64"`
	Description string                  `json:"description" binding:"max=500"`
	Icon        string                  `json:"icon" binding:"max=64"`
	Sort        int                     `json:"sort"`
	StartScope  string                  `json:"startScope"`
	Settings    *model.WorkflowSettings `json:"settings"`
}

// SaveVersionReq 保存草稿版本画布与表单。
type SaveVersionReq struct {
	Graph      model.WorkflowGraph `json:"graph"`
	FormSchema []wfapi.FormField   `json:"formSchema"`
}

// DefinitionDTO 流程定义列表项（附带最新版本信息）。
type DefinitionDTO struct {
	model.WfDefinition
	LatestVersionID     *uuid.UUID `json:"latestVersionId,omitempty"`
	LatestVersion       int        `json:"latestVersion"`
	LatestVersionStatus string     `json:"latestVersionStatus,omitempty"`
}

// VersionGraphDTO 版本画布详情。
type VersionGraphDTO struct {
	Version    model.WfDefinitionVersion `json:"version"`
	Definition model.WfDefinition        `json:"definition"`
}

// ValidationItem 校验问题（已翻译文案）。
type ValidationItem struct {
	NodeKey string `json:"nodeKey,omitempty"`
	EdgeKey string `json:"edgeKey,omitempty"`
	Message string `json:"message"`
	Level   string `json:"level"`
}

// ValidationDTO 校验结果。
type ValidationDTO struct {
	Valid         bool             `json:"valid"`
	Issues        []ValidationItem `json:"issues"`
	ErrorNodeKeys []string         `json:"errorNodeKeys"`
	ErrorEdgeKeys []string         `json:"errorEdgeKeys"`
}

// SimulateReq 模拟试跑请求。
type SimulateReq struct {
	FormData    map[string]any `json:"formData"`
	InitiatorID *uuid.UUID     `json:"initiatorId"`
}

// SimulateStep 模拟试跑经过的节点。
type SimulateStep struct {
	NodeID      string     `json:"nodeId"`
	NodeName    string     `json:"nodeName"`
	NodeType    string     `json:"nodeType"`
	ApproveMode string     `json:"approveMode,omitempty"`
	Assignees   []Assignee `json:"assignees,omitempty"`
	Skipped     bool       `json:"skipped,omitempty"`
	SkipReason  string     `json:"skipReason,omitempty"`
}

// SimulateResult 模拟试跑结果。
type SimulateResult struct {
	Steps          []SimulateStep `json:"steps"`
	MatchedNodeIDs []string       `json:"matchedNodeIds"`
	MatchedEdges   []string       `json:"matchedEdges"`
	Warnings       []string       `json:"warnings"`
}

// ScopeRuleInput 权限规则输入。
type ScopeRuleInput struct {
	TargetType string `json:"targetType" binding:"required"`
	TargetID   string `json:"targetId" binding:"required"`
	IncludeSub *bool  `json:"includeSub"`
}

// SaveScopesReq 保存流程定义权限范围。
type SaveScopesReq struct {
	StartScope string           `json:"startScope" binding:"required"`
	StartRules []ScopeRuleInput `json:"startRules"`
	QueryRules []ScopeRuleInput `json:"queryRules"`
}

// ScopesDTO 流程定义权限范围。
type ScopesDTO struct {
	StartScope string                    `json:"startScope"`
	StartRules []model.WfDefinitionScope `json:"startRules"`
	QueryRules []model.WfDefinitionScope `json:"queryRules"`
}

// DefinitionExportBody 导出内容（不含 id/状态/审计字段）。
type DefinitionExportBody struct {
	Code        string                 `json:"code"`
	Name        string                 `json:"name"`
	Category    string                 `json:"category"`
	Description string                 `json:"description"`
	BizType     string                 `json:"bizType"`
	Settings    model.WorkflowSettings `json:"settings"`
	Graph       model.WorkflowGraph    `json:"graph"`
	FormSchema  []wfapi.FormField      `json:"formSchema"`
}

// DefinitionExportPayload 导出 JSON 信封。
type DefinitionExportPayload struct {
	SchemaVersion int                  `json:"schemaVersion"`
	Kind          string               `json:"kind"`
	ExportedAt    string               `json:"exportedAt"`
	Definition    DefinitionExportBody `json:"definition"`
}

func displayNameOf(ident *auth.Identity) string {
	if ident == nil {
		return ""
	}
	if strings.TrimSpace(ident.Nickname) != "" {
		return ident.Nickname
	}
	return ident.Username
}

// ListDefinitions 分页查询流程定义。
func (s *Service) ListDefinitions(ctx context.Context, q DefinitionQuery) (httpx.PageResult[DefinitionDTO], error) {
	offset, limit := q.Normalize()
	db := pgdb.DB(ctx).Model(&model.WfDefinition{})
	if kw := strings.TrimSpace(q.Keyword); kw != "" {
		like := "%" + kw + "%"
		db = db.Where("code ILIKE ? OR name ILIKE ?", like, like)
	}
	if cat := strings.TrimSpace(q.Category); cat != "" {
		db = db.Where("category = ?", cat)
	}
	if bt := strings.TrimSpace(q.BizType); bt != "" {
		if bt == "__general__" {
			db = db.Where("biz_type = ''")
		} else {
			db = db.Where("biz_type = ?", bt)
		}
	}
	if q.Status != nil {
		db = db.Where("status = ?", *q.Status)
	}
	var total int64
	if err := db.Count(&total).Error; err != nil {
		return httpx.PageResult[DefinitionDTO]{}, err
	}
	var defs []model.WfDefinition
	if err := db.Order("sort ASC, created_at DESC").Offset(offset).Limit(limit).Find(&defs).Error; err != nil {
		return httpx.PageResult[DefinitionDTO]{}, err
	}
	items := make([]DefinitionDTO, 0, len(defs))
	for _, d := range defs {
		item := DefinitionDTO{WfDefinition: d}
		var latest model.WfDefinitionVersion
		if err := pgdb.DB(ctx).Where("def_id = ?", d.ID).Order("version DESC").First(&latest).Error; err == nil {
			id := latest.ID
			item.LatestVersionID = &id
			item.LatestVersion = latest.Version
			item.LatestVersionStatus = latest.Status
		}
		items = append(items, item)
	}
	return httpx.PageResult[DefinitionDTO]{List: items, Total: total}, nil
}

// GetDefinition 查询单个流程定义。
func (s *Service) GetDefinition(ctx context.Context, id uuid.UUID) (*DefinitionDTO, error) {
	var def model.WfDefinition
	if err := pgdb.DB(ctx).Where("id = ?", id).First(&def).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, httpx.NotFoundKey("workflow.definition_not_found")
		}
		return nil, err
	}
	item := DefinitionDTO{WfDefinition: def}
	var latest model.WfDefinitionVersion
	if err := pgdb.DB(ctx).Where("def_id = ?", def.ID).Order("version DESC").First(&latest).Error; err == nil {
		lid := latest.ID
		item.LatestVersionID = &lid
		item.LatestVersion = latest.Version
		item.LatestVersionStatus = latest.Status
	}
	return &item, nil
}

// CreateDefinition 新建流程定义并预置 v1 草稿版本（发起 → 部门主管审批 → 结束）。
func (s *Service) CreateDefinition(ctx context.Context, ident *auth.Identity, req SaveDefinitionReq) (*DefinitionDTO, error) {
	code := strings.TrimSpace(req.Code)
	name := strings.TrimSpace(req.Name)
	bizType := strings.TrimSpace(req.BizType)
	if bizType != "" && !s.validateBizType(bizType) {
		return nil, httpx.BadRequestKey("workflow.invalid_biz_type", bizType)
	}
	var dup int64
	if err := pgdb.DB(ctx).Model(&model.WfDefinition{}).Where("code = ?", code).Count(&dup).Error; err != nil {
		return nil, err
	}
	if dup > 0 {
		return nil, httpx.ConflictKey("workflow.definition_code_exists", code)
	}
	cat := strings.TrimSpace(req.Category)
	if cat == "" {
		cat = "general"
	}
	startScope := req.StartScope
	if startScope != model.ScopeAll && startScope != model.ScopeCustom {
		startScope = model.ScopeCustom
	}
	var settings model.WorkflowSettings
	if req.Settings != nil {
		settings = *req.Settings
	}
	def := &model.WfDefinition{
		Code:        code,
		Name:        name,
		BizType:     bizType,
		Category:    cat,
		Description: strings.TrimSpace(req.Description),
		Icon:        strings.TrimSpace(req.Icon),
		Sort:        req.Sort,
		Status:      0,
		StartScope:  startScope,
		Settings:    settings,
		Version:     1,
	}
	var ver model.WfDefinitionVersion
	err := s.k.Tx.InTx(ctx, func(txCtx context.Context) error {
		if err := pgdb.DB(txCtx).Create(def).Error; err != nil {
			return err
		}
		ver = model.WfDefinitionVersion{
			DefID:      def.ID,
			Version:    1,
			Status:     model.VersionDraft,
			Graph:      starterGraph(),
			FormSchema: model.FormFieldList{},
		}
		ver.CreatedBy = &ident.UserID
		ver.UpdatedBy = &ident.UserID
		if err := pgdb.DB(txCtx).Create(&ver).Error; err != nil {
			return err
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	lid := ver.ID
	item := DefinitionDTO{WfDefinition: *def, LatestVersionID: &lid, LatestVersion: ver.Version, LatestVersionStatus: ver.Status}
	return &item, nil
}

func starterGraph() model.WorkflowGraph {
	return model.WorkflowGraph{
		Nodes: []model.GraphNode{
			{ID: "start_1", Type: engine.NodeStart, Name: "发起", X: 300, Y: 40},
			{ID: "approve_1", Type: engine.NodeApprove, Name: "部门主管审批", X: 280, Y: 170, ApproverType: engine.ApproverDeptLeader, LeaderLevel: 1, MultiMode: engine.ModeAny, EmptyAction: engine.EmptyAutoPass, RejectStrategy: engine.RejectToStart, TimeoutAction: "remind"},
			{ID: "end_1", Type: engine.NodeEnd, Name: "结束", X: 300, Y: 320},
		},
		Edges: []model.GraphEdge{
			{ID: "edge_1", From: "start_1", To: "approve_1", Priority: 1},
			{ID: "edge_2", From: "approve_1", To: "end_1", Priority: 1},
		},
	}
}

// UpdateDefinition 更新流程定义基础信息（已发布版本与画布通过版本接口修改）。
func (s *Service) UpdateDefinition(ctx context.Context, id uuid.UUID, req SaveDefinitionReq) error {
	var existing model.WfDefinition
	if err := pgdb.DB(ctx).Where("id = ?", id).First(&existing).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return httpx.NotFoundKey("workflow.definition_not_found")
		}
		return err
	}
	code := strings.TrimSpace(req.Code)
	bizType := strings.TrimSpace(req.BizType)
	if bizType != "" && !s.validateBizType(bizType) {
		return httpx.BadRequestKey("workflow.invalid_biz_type", bizType)
	}
	if code != existing.Code {
		var instCount int64
		if err := pgdb.DB(ctx).Model(&model.WfInstance{}).Where("def_id = ?", id).Count(&instCount).Error; err != nil {
			return err
		}
		if instCount > 0 {
			return httpx.ConflictKey("workflow.code_change_forbidden")
		}
		var dup int64
		if err := pgdb.DB(ctx).Model(&model.WfDefinition{}).Where("code = ? AND id <> ?", code, id).Count(&dup).Error; err != nil {
			return err
		}
		if dup > 0 {
			return httpx.ConflictKey("workflow.definition_code_exists", code)
		}
	}
	if existing.Status == 1 && bizType != "" && bizType != existing.BizType {
		var active int64
		if err := pgdb.DB(ctx).Model(&model.WfDefinition{}).
			Where("biz_type = ? AND status = 1 AND id <> ?", bizType, id).Count(&active).Error; err != nil {
			return err
		}
		if active > 0 {
			return httpx.ConflictKey("workflow.biz_type_active_exists", bizType)
		}
	}
	fields := map[string]any{
		"code":        code,
		"name":        strings.TrimSpace(req.Name),
		"biz_type":    bizType,
		"category":    strings.TrimSpace(req.Category),
		"description": strings.TrimSpace(req.Description),
		"icon":        strings.TrimSpace(req.Icon),
		"sort":        req.Sort,
	}
	if req.StartScope == model.ScopeAll || req.StartScope == model.ScopeCustom {
		fields["start_scope"] = req.StartScope
	}
	if req.Settings != nil {
		fields["settings"] = *req.Settings
	}
	return pgdb.DB(ctx).Model(&model.WfDefinition{}).Where("id = ?", id).Updates(fields).Error
}

// SetDefinitionStatus 启停切换：启用时要求存在已发布版本，并在同事务内停用同业务对象的其他启用流程。
func (s *Service) SetDefinitionStatus(ctx context.Context, id uuid.UUID, status int16) (*model.WfDefinition, error) {
	if status != 0 && status != 1 {
		return nil, httpx.BadRequestKey("workflow.invalid_status")
	}
	var def model.WfDefinition
	if err := pgdb.DB(ctx).Where("id = ?", id).First(&def).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, httpx.NotFoundKey("workflow.definition_not_found")
		}
		return nil, err
	}
	if status == 1 && def.ActiveVersionID == nil {
		return nil, httpx.BadRequestKey("workflow.publish_required")
	}
	err := s.k.Tx.InTx(ctx, func(txCtx context.Context) error {
		if status == 1 && def.BizType != "" {
			if err := pgdb.DB(txCtx).Model(&model.WfDefinition{}).
				Where("biz_type = ? AND id <> ? AND status = 1", def.BizType, id).
				Update("status", 0).Error; err != nil {
				return err
			}
		}
		return pgdb.DB(txCtx).Model(&model.WfDefinition{}).Where("id = ?", id).Update("status", status).Error
	})
	if err != nil {
		return nil, err
	}
	def.Status = status
	return &def, nil
}

// DeleteDefinition 删除流程定义：存在任何实例时禁止删除，仅允许停用。
func (s *Service) DeleteDefinition(ctx context.Context, id uuid.UUID) error {
	var def model.WfDefinition
	if err := pgdb.DB(ctx).Where("id = ?", id).First(&def).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return httpx.NotFoundKey("workflow.definition_not_found")
		}
		return err
	}
	var cnt int64
	if err := pgdb.DB(ctx).Model(&model.WfInstance{}).Where("def_id = ?", id).Count(&cnt).Error; err != nil {
		return err
	}
	if cnt > 0 {
		return httpx.ConflictKey("workflow.definition_has_instances")
	}
	return s.k.Tx.InTx(ctx, func(txCtx context.Context) error {
		if err := pgdb.DB(txCtx).Where("def_id = ?", id).Delete(&model.WfDefinitionScope{}).Error; err != nil {
			return err
		}
		if err := pgdb.DB(txCtx).Where("def_id = ?", id).Delete(&model.WfDefinitionVersion{}).Error; err != nil {
			return err
		}
		return pgdb.DB(txCtx).Where("id = ?", id).Delete(&model.WfDefinition{}).Error
	})
}

// ListVersions 查询流程定义的全部版本（按版本号倒序）。
func (s *Service) ListVersions(ctx context.Context, defID uuid.UUID) ([]model.WfDefinitionVersion, error) {
	var list []model.WfDefinitionVersion
	if err := pgdb.DB(ctx).Where("def_id = ?", defID).Order("version DESC").Find(&list).Error; err != nil {
		return nil, err
	}
	return list, nil
}

// GetVersionGraph 查询版本画布详情。
func (s *Service) GetVersionGraph(ctx context.Context, versionID uuid.UUID) (*VersionGraphDTO, error) {
	ver, err := s.loadVersion(ctx, versionID)
	if err != nil {
		return nil, err
	}
	var def model.WfDefinition
	if err := pgdb.DB(ctx).Where("id = ?", ver.DefID).First(&def).Error; err != nil {
		return nil, err
	}
	return &VersionGraphDTO{Version: *ver, Definition: def}, nil
}

// CreateDraftVersion 基于指定版本（通常为当前发布版本）派生新的草稿版本。
func (s *Service) CreateDraftVersion(ctx context.Context, ident *auth.Identity, defID uuid.UUID) (*model.WfDefinitionVersion, error) {
	var def model.WfDefinition
	if err := pgdb.DB(ctx).Where("id = ?", defID).First(&def).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, httpx.NotFoundKey("workflow.definition_not_found")
		}
		return nil, err
	}
	var base model.WfDefinitionVersion
	if err := pgdb.DB(ctx).Where("def_id = ?", defID).Order("version DESC").First(&base).Error; err != nil {
		return nil, err
	}
	var maxVer int
	if err := pgdb.DB(ctx).Model(&model.WfDefinitionVersion{}).Where("def_id = ?", defID).
		Select("COALESCE(MAX(version), 0)").Scan(&maxVer).Error; err != nil {
		return nil, err
	}
	ver := &model.WfDefinitionVersion{
		DefID:      defID,
		Version:    maxVer + 1,
		Status:     model.VersionDraft,
		Graph:      base.Graph,
		FormSchema: base.FormSchema,
	}
	ver.CreatedBy = &ident.UserID
	ver.UpdatedBy = &ident.UserID
	if err := pgdb.DB(ctx).Create(ver).Error; err != nil {
		return nil, err
	}
	return ver, nil
}

// SaveVersionGraph 保存版本画布与表单（草稿版本可编辑；已发布版本允许原地编辑，
// 但要求该版本下没有审批中的实例且保存前通过完整校验；归档版本只读）。
func (s *Service) SaveVersionGraph(ctx context.Context, versionID uuid.UUID, req SaveVersionReq) (*VersionGraphDTO, error) {
	ver, err := s.loadVersion(ctx, versionID)
	if err != nil {
		return nil, err
	}
	if ver.Status != model.VersionDraft && ver.Status != model.VersionPublished {
		return nil, httpx.BadRequestKey("workflow.version_readonly")
	}
	if err := model.ValidateFormSchema(req.FormSchema); err != nil {
		return nil, httpx.BadRequestKey("workflow.invalid_form_schema", err.Error())
	}
	graph := engine.NormalizeGraph(req.Graph)
	if len(graph.Nodes) == 0 {
		return nil, httpx.BadRequestKey("workflow.graph_nodes_required")
	}
	// 保存草稿阶段做基础结构检查（节点 ID 唯一、边引用存在、无自环）
	if err := checkGraphStructure(graph); err != nil {
		return nil, err
	}
	if ver.Status == model.VersionPublished {
		var running int64
		if err := pgdb.DB(ctx).Model(&model.WfInstance{}).
			Where("version_id = ? AND status = ?", versionID, wfapi.StatusRunning).
			Count(&running).Error; err != nil {
			return nil, err
		}
		if running > 0 {
			return nil, httpx.ConflictKey("workflow.version_in_use")
		}
		validation := s.buildValidation(ctx, graph)
		if !validation.Valid {
			msgs := make([]string, 0, len(validation.Issues))
			for _, it := range validation.Issues {
				msgs = append(msgs, it.Message)
			}
			return nil, httpx.BadRequestKey("workflow.version_invalid", strings.Join(msgs, "；"))
		}
	}
	if err := pgdb.DB(ctx).Model(&model.WfDefinitionVersion{}).Where("id = ?", versionID).Updates(map[string]any{
		"graph":       graph,
		"form_schema": model.FormFieldList(req.FormSchema),
	}).Error; err != nil {
		return nil, err
	}
	return s.GetVersionGraph(ctx, versionID)
}

func checkGraphStructure(g model.WorkflowGraph) error {
	ids := make(map[string]bool, len(g.Nodes))
	for _, n := range g.Nodes {
		if n.ID == "" {
			return httpx.BadRequestKey("workflow.graph_node_id_required")
		}
		if ids[n.ID] {
			return httpx.BadRequestKey("workflow.duplicate_node_key", n.ID)
		}
		ids[n.ID] = true
	}
	edgeIDs := make(map[string]bool, len(g.Edges))
	for _, e := range g.Edges {
		if edgeIDs[e.ID] {
			return httpx.BadRequestKey("workflow.duplicate_edge_id", e.ID)
		}
		edgeIDs[e.ID] = true
		if !ids[e.From] || !ids[e.To] {
			return httpx.BadRequestKey("workflow.invalid_edge_ref", e.ID)
		}
		if e.From == e.To {
			return httpx.BadRequestKey("workflow.graph_self_loop")
		}
		if err := engine.ValidateConditionGroup(e.ID, e.Condition); err != nil {
			return httpx.BadRequestKey("workflow.invalid_condition", e.ID)
		}
	}
	return nil
}

// ValidateVersion 校验版本拓扑与节点配置（发布前必须通过）。
func (s *Service) ValidateVersion(ctx context.Context, versionID uuid.UUID) (*ValidationDTO, error) {
	ver, err := s.loadVersion(ctx, versionID)
	if err != nil {
		return nil, err
	}
	return s.buildValidation(ctx, ver.Graph), nil
}

func (s *Service) buildValidation(ctx context.Context, g model.WorkflowGraph) *ValidationDTO {
	raw := engine.ValidateGraph(g)
	dto := &ValidationDTO{
		Valid:         raw.Valid,
		Issues:        make([]ValidationItem, 0, len(raw.Issues)),
		ErrorNodeKeys: raw.ErrorNodeKeys,
		ErrorEdgeKeys: raw.ErrorEdgeKeys,
	}
	if dto.ErrorNodeKeys == nil {
		dto.ErrorNodeKeys = []string{}
	}
	if dto.ErrorEdgeKeys == nil {
		dto.ErrorEdgeKeys = []string{}
	}
	for _, it := range raw.Issues {
		msg := i18n.T(ctx, "workflow."+it.Key, it.Args...)
		if msg == "workflow."+it.Key {
			msg = it.Key
		}
		dto.Issues = append(dto.Issues, ValidationItem{NodeKey: it.NodeKey, EdgeKey: it.EdgeKey, Message: msg, Level: it.Level})
	}
	return dto
}

// PublishVersion 发布版本：校验通过后归档同定义旧发布版本并更新定义激活版本。
func (s *Service) PublishVersion(ctx context.Context, versionID uuid.UUID, publishNote string) (*model.WfDefinitionVersion, error) {
	ver, err := s.loadVersion(ctx, versionID)
	if err != nil {
		return nil, err
	}
	if ver.Status != model.VersionDraft {
		return nil, httpx.BadRequestKey("workflow.version_not_draft")
	}
	validation := s.buildValidation(ctx, ver.Graph)
	if !validation.Valid {
		msgs := make([]string, 0, len(validation.Issues))
		for _, it := range validation.Issues {
			msgs = append(msgs, it.Message)
		}
		return nil, httpx.BadRequestKey("workflow.version_invalid", strings.Join(msgs, "；"))
	}
	now := time.Now()
	err = s.k.Tx.InTx(ctx, func(txCtx context.Context) error {
		if err := pgdb.DB(txCtx).Model(&model.WfDefinitionVersion{}).
			Where("def_id = ? AND status = ? AND id <> ?", ver.DefID, model.VersionPublished, ver.ID).
			Updates(map[string]any{"status": model.VersionArchived}).Error; err != nil {
			return err
		}
		if err := pgdb.DB(txCtx).Model(&model.WfDefinitionVersion{}).Where("id = ?", ver.ID).Updates(map[string]any{
			"status":       model.VersionPublished,
			"publish_note": strings.TrimSpace(publishNote),
			"published_at": now,
		}).Error; err != nil {
			return err
		}
		return pgdb.DB(txCtx).Model(&model.WfDefinition{}).Where("id = ?", ver.DefID).Updates(map[string]any{
			"active_version_id": ver.ID,
			"active_version":    ver.Version,
		}).Error
	})
	if err != nil {
		return nil, err
	}
	return s.loadVersion(ctx, versionID)
}

// RollbackVersion 回退历史版本：将归档版本重新设为生效版本，原生效版本转为归档（不产生新版本）。
func (s *Service) RollbackVersion(ctx context.Context, versionID uuid.UUID) (*model.WfDefinitionVersion, error) {
	ver, err := s.loadVersion(ctx, versionID)
	if err != nil {
		return nil, err
	}
	if ver.Status == model.VersionPublished {
		return nil, httpx.BadRequestKey("workflow.version_already_published")
	}
	if ver.Status != model.VersionArchived {
		return nil, httpx.BadRequestKey("workflow.version_not_archived")
	}
	validation := s.buildValidation(ctx, ver.Graph)
	if !validation.Valid {
		msgs := make([]string, 0, len(validation.Issues))
		for _, it := range validation.Issues {
			msgs = append(msgs, it.Message)
		}
		return nil, httpx.BadRequestKey("workflow.version_invalid", strings.Join(msgs, "；"))
	}
	now := time.Now()
	err = s.k.Tx.InTx(ctx, func(txCtx context.Context) error {
		if err := pgdb.DB(txCtx).Model(&model.WfDefinitionVersion{}).
			Where("def_id = ? AND status = ? AND id <> ?", ver.DefID, model.VersionPublished, ver.ID).
			Update("status", model.VersionArchived).Error; err != nil {
			return err
		}
		updates := map[string]any{"status": model.VersionPublished}
		if ver.PublishedAt == nil {
			updates["published_at"] = now
		}
		if err := pgdb.DB(txCtx).Model(&model.WfDefinitionVersion{}).Where("id = ?", ver.ID).Updates(updates).Error; err != nil {
			return err
		}
		return pgdb.DB(txCtx).Model(&model.WfDefinition{}).Where("id = ?", ver.DefID).Updates(map[string]any{
			"active_version_id": ver.ID,
			"active_version":    ver.Version,
		}).Error
	})
	if err != nil {
		return nil, err
	}
	return s.loadVersion(ctx, versionID)
}

// SimulateVersion 模拟试跑：按表单数据静态推演命中路径与审批人。
func (s *Service) SimulateVersion(ctx context.Context, ident *auth.Identity, versionID uuid.UUID, req SimulateReq) (*SimulateResult, error) {
	ver, err := s.loadVersion(ctx, versionID)
	if err != nil {
		return nil, err
	}
	var def model.WfDefinition
	_ = pgdb.DB(ctx).Where("id = ?", ver.DefID).First(&def).Error
	g := ver.Graph
	start, ok := engine.FindStartNode(g)
	if !ok {
		return nil, httpx.BadRequestKey("workflow.graph_start_invalid")
	}
	formData := req.FormData
	if formData == nil {
		formData = map[string]any{}
	}
	initiatorID := ident.UserID
	if req.InitiatorID != nil && *req.InitiatorID != uuid.Nil {
		initiatorID = *req.InitiatorID
	}
	var deptID *uuid.UUID
	if ident.DeptID != nil {
		d := *ident.DeptID
		deptID = &d
	}
	if s.org != nil && initiatorID != uuid.Nil {
		if brief, err := s.org.UserBriefByID(ctx, initiatorID); err == nil && brief != nil && brief.DeptID != nil {
			deptID = brief.DeptID
		}
	}
	if v, ok := formData["deptId"]; ok {
		if ids := extractUUIDsFromAny(v); len(ids) > 0 {
			deptID = &ids[0]
		}
	}

	res := &SimulateResult{Steps: []SimulateStep{}, MatchedNodeIDs: []string{}, MatchedEdges: []string{}, Warnings: []string{}}
	queue := []string{}
	for _, e := range engine.OutgoingEdges(g, start.ID) {
		queue = append(queue, e.To)
	}
	visited := map[string]bool{}
	guard := 0
	for len(queue) > 0 && guard < 500 {
		guard++
		nodeID := queue[0]
		queue = queue[1:]
		if visited[nodeID] {
			continue
		}
		visited[nodeID] = true
		node, ok := engine.FindNode(g, nodeID)
		if !ok {
			continue
		}
		res.MatchedNodeIDs = append(res.MatchedNodeIDs, node.ID)
		switch node.Type {
		case engine.NodeEnd:
			continue
		case engine.NodeExclusiveGW:
			edge, ok := engine.MatchExclusiveEdge(g, node.ID, formData)
			if !ok {
				res.Warnings = append(res.Warnings, fmt.Sprintf("条件分支「%s」未命中任何分支且无默认分支", node.Name))
				continue
			}
			res.MatchedEdges = append(res.MatchedEdges, edge.ID)
			queue = append(queue, edge.To)
		case engine.NodeParallelFork:
			for _, e := range engine.OutgoingEdges(g, node.ID) {
				queue = append(queue, e.To)
			}
		case engine.NodeApprove:
			step := SimulateStep{NodeID: node.ID, NodeName: node.Name, NodeType: node.Type, ApproveMode: node.MultiMode}
			assignees, err := s.resolveNodeAssignees(ctx, *node, formData, initiatorID, deptID, nil, def.Code, true)
			if err != nil {
				return nil, err
			}
			if node.DedupeInitiator {
				assignees = filterOutAssignee(assignees, initiatorID)
			}
			if len(assignees) == 0 {
				step.Skipped = true
				step.SkipReason = "auto_pass"
				switch node.EmptyAction {
				case engine.EmptyReject:
					step.SkipReason = "reject"
					res.Warnings = append(res.Warnings, fmt.Sprintf("节点「%s」未匹配到审批人，按策略将报错阻断", node.Name))
				case engine.EmptyAssignAdmin:
					if adminIDs, err := s.org.AdminUserIDs(ctx); err == nil {
						if admins, err := s.org.ActiveUsersByIDs(ctx, adminIDs); err == nil && len(admins) > 0 {
							for _, b := range admins {
								assignees = append(assignees, Assignee{ID: b.ID, Username: b.Username, Nickname: b.Nickname})
							}
							step.Skipped = false
							step.SkipReason = ""
						}
					}
				}
			}
			step.Assignees = assignees
			res.Steps = append(res.Steps, step)
			for _, e := range engine.OutgoingEdges(g, node.ID) {
				queue = append(queue, e.To)
			}
		case engine.NodeCC:
			assignees, err := s.resolveNodeAssignees(ctx, *node, formData, initiatorID, deptID, nil, "", false)
			if err != nil {
				return nil, err
			}
			res.Steps = append(res.Steps, SimulateStep{NodeID: node.ID, NodeName: node.Name, NodeType: node.Type, Assignees: assignees})
			for _, e := range engine.OutgoingEdges(g, node.ID) {
				queue = append(queue, e.To)
			}
		case engine.NodeParallelJoin:
			for _, e := range engine.OutgoingEdges(g, node.ID) {
				queue = append(queue, e.To)
			}
		}
	}
	return res, nil
}

// ExportDefinition 导出流程定义（优先当前发布版本，其次最新版本）。
func (s *Service) ExportDefinition(ctx context.Context, id uuid.UUID) (*DefinitionExportPayload, error) {
	var def model.WfDefinition
	if err := pgdb.DB(ctx).Where("id = ?", id).First(&def).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, httpx.NotFoundKey("workflow.definition_not_found")
		}
		return nil, err
	}
	var ver model.WfDefinitionVersion
	q := pgdb.DB(ctx).Where("def_id = ?", id)
	if def.ActiveVersionID != nil {
		q = q.Where("id = ?", *def.ActiveVersionID)
	} else {
		q = q.Order("version DESC")
	}
	if err := q.First(&ver).Error; err != nil {
		return nil, httpx.NotFoundKey("workflow.version_not_found")
	}
	return &DefinitionExportPayload{
		SchemaVersion: ExportSchemaVersion,
		Kind:          ExportKind,
		ExportedAt:    time.Now().Format(time.RFC3339),
		Definition: DefinitionExportBody{
			Code:        def.Code,
			Name:        def.Name,
			Category:    def.Category,
			Description: def.Description,
			BizType:     def.BizType,
			Settings:    def.Settings,
			Graph:       ver.Graph,
			FormSchema:  ver.FormSchema,
		},
	}, nil
}

// ImportDefinition 导入流程定义（以停用状态创建新定义 + v1 草稿版本）。
func (s *Service) ImportDefinition(ctx context.Context, ident *auth.Identity, payload DefinitionExportPayload) (*DefinitionDTO, error) {
	if payload.SchemaVersion != ExportSchemaVersion || payload.Kind != ExportKind {
		return nil, httpx.BadRequestKey("workflow.import_invalid_format")
	}
	body := payload.Definition
	if strings.TrimSpace(body.Code) == "" || strings.TrimSpace(body.Name) == "" {
		return nil, httpx.BadRequestKey("workflow.import_invalid_format")
	}
	if body.BizType != "" && !s.validateBizType(body.BizType) {
		return nil, httpx.BadRequestKey("workflow.invalid_biz_type", body.BizType)
	}
	if err := model.ValidateFormSchema(body.FormSchema); err != nil {
		return nil, httpx.BadRequestKey("workflow.invalid_form_schema", err.Error())
	}
	g := engine.NormalizeGraph(body.Graph)
	validation := s.buildValidation(ctx, g)
	if !validation.Valid {
		msgs := make([]string, 0, len(validation.Issues))
		for _, it := range validation.Issues {
			msgs = append(msgs, it.Message)
		}
		return nil, httpx.BadRequestKey("workflow.version_invalid", strings.Join(msgs, "；"))
	}
	var dup int64
	if err := pgdb.DB(ctx).Model(&model.WfDefinition{}).Where("code = ?", strings.TrimSpace(body.Code)).Count(&dup).Error; err != nil {
		return nil, err
	}
	if dup > 0 {
		return nil, httpx.ConflictKey("workflow.definition_code_exists", strings.TrimSpace(body.Code))
	}
	cat := strings.TrimSpace(body.Category)
	if cat == "" {
		cat = "general"
	}
	def := &model.WfDefinition{
		Code:        strings.TrimSpace(body.Code),
		Name:        strings.TrimSpace(body.Name),
		BizType:     strings.TrimSpace(body.BizType),
		Category:    cat,
		Description: strings.TrimSpace(body.Description),
		Status:      0,
		StartScope:  model.ScopeCustom,
		Settings:    body.Settings,
		Version:     1,
	}
	var ver model.WfDefinitionVersion
	err := s.k.Tx.InTx(ctx, func(txCtx context.Context) error {
		if err := pgdb.DB(txCtx).Create(def).Error; err != nil {
			return err
		}
		ver = model.WfDefinitionVersion{
			DefID:      def.ID,
			Version:    1,
			Status:     model.VersionDraft,
			Graph:      g,
			FormSchema: model.FormFieldList(body.FormSchema),
		}
		ver.CreatedBy = &ident.UserID
		ver.UpdatedBy = &ident.UserID
		return pgdb.DB(txCtx).Create(&ver).Error
	})
	if err != nil {
		return nil, err
	}
	lid := ver.ID
	return &DefinitionDTO{WfDefinition: *def, LatestVersionID: &lid, LatestVersion: ver.Version, LatestVersionStatus: ver.Status}, nil
}

func (s *Service) loadVersion(ctx context.Context, versionID uuid.UUID) (*model.WfDefinitionVersion, error) {
	var ver model.WfDefinitionVersion
	if err := pgdb.DB(ctx).Where("id = ?", versionID).First(&ver).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, httpx.NotFoundKey("workflow.version_not_found")
		}
		return nil, err
	}
	return &ver, nil
}

// GetScopes 查询流程定义权限范围。
func (s *Service) GetScopes(ctx context.Context, defID uuid.UUID) (*ScopesDTO, error) {
	var def model.WfDefinition
	if err := pgdb.DB(ctx).Where("id = ?", defID).First(&def).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, httpx.NotFoundKey("workflow.definition_not_found")
		}
		return nil, err
	}
	var rows []model.WfDefinitionScope
	if err := pgdb.DB(ctx).Where("def_id = ?", defID).Order("created_at ASC").Find(&rows).Error; err != nil {
		return nil, err
	}
	dto := &ScopesDTO{StartScope: def.StartScope, StartRules: []model.WfDefinitionScope{}, QueryRules: []model.WfDefinitionScope{}}
	for _, r := range rows {
		if r.ScopeType == model.ScopeQuery {
			dto.QueryRules = append(dto.QueryRules, r)
		} else {
			dto.StartRules = append(dto.StartRules, r)
		}
	}
	return dto, nil
}

// SaveScopes 保存流程定义权限范围（整体替换规则）。
func (s *Service) SaveScopes(ctx context.Context, defID uuid.UUID, req SaveScopesReq) error {
	if req.StartScope != model.ScopeAll && req.StartScope != model.ScopeCustom {
		return httpx.BadRequestKey("workflow.invalid_start_scope")
	}
	var def model.WfDefinition
	if err := pgdb.DB(ctx).Where("id = ?", defID).First(&def).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return httpx.NotFoundKey("workflow.definition_not_found")
		}
		return err
	}
	build := func(scopeType string, inputs []ScopeRuleInput) ([]model.WfDefinitionScope, error) {
		out := make([]model.WfDefinitionScope, 0, len(inputs))
		seen := map[string]bool{}
		for _, in := range inputs {
			tt := strings.TrimSpace(in.TargetType)
			if tt != model.TargetUser && tt != model.TargetRole && tt != model.TargetDept {
				return nil, httpx.BadRequestKey("workflow.invalid_scope_target")
			}
			tid, err := uuid.Parse(strings.TrimSpace(in.TargetID))
			if err != nil || tid == uuid.Nil {
				return nil, httpx.BadRequestKey("workflow.invalid_scope_target")
			}
			includeSub := true
			if in.IncludeSub != nil {
				includeSub = *in.IncludeSub
			}
			key := fmt.Sprintf("%s:%s:%v", tt, tid.String(), includeSub)
			if seen[key] {
				continue
			}
			seen[key] = true
			out = append(out, model.WfDefinitionScope{
				DefID:      defID,
				ScopeType:  scopeType,
				TargetType: tt,
				TargetID:   tid,
				IncludeSub: includeSub,
			})
		}
		return out, nil
	}
	startRules, err := build(model.ScopeStart, req.StartRules)
	if err != nil {
		return err
	}
	queryRules, err := build(model.ScopeQuery, req.QueryRules)
	if err != nil {
		return err
	}
	return s.k.Tx.InTx(ctx, func(txCtx context.Context) error {
		if err := pgdb.DB(txCtx).Where("def_id = ?", defID).Delete(&model.WfDefinitionScope{}).Error; err != nil {
			return err
		}
		all := append(startRules, queryRules...)
		if len(all) > 0 {
			if err := pgdb.DB(txCtx).Create(&all).Error; err != nil {
				return err
			}
		}
		return pgdb.DB(txCtx).Model(&model.WfDefinition{}).Where("id = ?", defID).
			Update("start_scope", req.StartScope).Error
	})
}

// userScopeContext 解析用户角色集合与部门链集合（含自身部门，用于规则匹配）。
func (s *Service) userScopeContext(ctx context.Context, ident *auth.Identity) (map[uuid.UUID]bool, map[uuid.UUID]bool, uuid.UUID, error) {
	roleSet := map[uuid.UUID]bool{}
	deptSet := map[uuid.UUID]bool{}
	if ident == nil || s.org == nil {
		return roleSet, deptSet, uuid.Nil, nil
	}
	roleIDs, err := s.org.UserRoleIDs(ctx, ident.UserID)
	if err != nil {
		return nil, nil, uuid.Nil, err
	}
	for _, id := range roleIDs {
		roleSet[id] = true
	}
	deptID := uuid.Nil
	if ident.DeptID != nil {
		deptID = *ident.DeptID
	}
	if deptID == uuid.Nil {
		if brief, err := s.org.UserBriefByID(ctx, ident.UserID); err == nil && brief != nil && brief.DeptID != nil {
			deptID = *brief.DeptID
		}
	}
	if deptID != uuid.Nil {
		deptSet[deptID] = true
		if chain, err := s.org.DeptChain(ctx, deptID); err == nil {
			for _, d := range chain {
				deptSet[d.ID] = true
			}
		}
	}
	return roleSet, deptSet, deptID, nil
}

// canUserStartDefinition 判断用户是否可发起指定流程定义。
func (s *Service) canUserStartDefinition(ctx context.Context, ident *auth.Identity, def *model.WfDefinition) (bool, error) {
	if def.Status != 1 || def.ActiveVersionID == nil {
		return false, nil
	}
	if def.StartScope != model.ScopeCustom {
		return true, nil
	}
	if ident == nil {
		return false, nil
	}
	var rules []model.WfDefinitionScope
	if err := pgdb.DB(ctx).Where("def_id = ? AND scope_type = ?", def.ID, model.ScopeStart).Find(&rules).Error; err != nil {
		return false, err
	}
	roleSet, deptSet, _, err := s.userScopeContext(ctx, ident)
	if err != nil {
		return false, err
	}
	for _, r := range rules {
		switch r.TargetType {
		case model.TargetUser:
			if r.TargetID == ident.UserID {
				return true, nil
			}
		case model.TargetRole:
			if roleSet[r.TargetID] {
				return true, nil
			}
		case model.TargetDept:
			if deptSet[r.TargetID] {
				return true, nil
			}
		}
	}
	return false, nil
}

// SelfAssigneeNode 需要在发起 / 审批时由用户自选审批人的节点。
type SelfAssigneeNode struct {
	NodeKey  string `json:"nodeKey"`
	NodeName string `json:"nodeName"`
}

// ApplyCatalogItem 申请目录项（含表单 Schema 与自选审批人节点）。
type ApplyCatalogItem struct {
	DefID             uuid.UUID          `json:"defId"`
	DefKey            string             `json:"defKey"`
	DefName           string             `json:"defName"`
	Category          string             `json:"category"`
	Description       string             `json:"description"`
	Icon              string             `json:"icon"`
	VersionID         uuid.UUID          `json:"versionId"`
	Version           int                `json:"version"`
	FormSchema        []wfapi.FormField  `json:"formSchema"`
	SelfAssigneeNodes []SelfAssigneeNode `json:"selfAssigneeNodes"`
}

// ListApplyCatalog 查询当前用户可发起的通用流程目录（biz_type 为空的启用流程）。
func (s *Service) ListApplyCatalog(ctx context.Context, ident *auth.Identity) ([]ApplyCatalogItem, error) {
	var defs []model.WfDefinition
	if err := pgdb.DB(ctx).Where("status = 1 AND biz_type = '' AND active_version_id IS NOT NULL").
		Order("category ASC, sort ASC, created_at ASC").Find(&defs).Error; err != nil {
		return nil, err
	}
	out := make([]ApplyCatalogItem, 0, len(defs))
	for i := range defs {
		def := &defs[i]
		ok, err := s.canUserStartDefinition(ctx, ident, def)
		if err != nil {
			return nil, err
		}
		if !ok {
			continue
		}
		ver, err := s.loadVersion(ctx, *def.ActiveVersionID)
		if err != nil {
			continue
		}
		selfNodes := make([]SelfAssigneeNode, 0)
		for _, n := range ver.Graph.Nodes {
			if n.Type == engine.NodeApprove && n.ApproverType == engine.ApproverInitiatorSelf {
				selfNodes = append(selfNodes, SelfAssigneeNode{NodeKey: n.ID, NodeName: n.Name})
			}
		}
		formSchema := ver.FormSchema
		if formSchema == nil {
			formSchema = []wfapi.FormField{}
		}
		out = append(out, ApplyCatalogItem{
			DefID:             def.ID,
			DefKey:            def.Code,
			DefName:           def.Name,
			Category:          def.Category,
			Description:       def.Description,
			Icon:              def.Icon,
			VersionID:         ver.ID,
			Version:           ver.Version,
			FormSchema:        formSchema,
			SelfAssigneeNodes: selfNodes,
		})
	}
	return out, nil
}

// DefinitionOption 启用流程定义的轻量选项（供审批代理等下拉使用）。
type DefinitionOption struct {
	ID      uuid.UUID `json:"id"`
	Code    string    `json:"code"`
	Name    string    `json:"name"`
	BizType string    `json:"bizType"`
}

// ListDefinitionOptions 查询启用中的流程定义精简选项（不暴露画布与配置细节）。
func (s *Service) ListDefinitionOptions(ctx context.Context) ([]DefinitionOption, error) {
	var list []DefinitionOption
	err := pgdb.DB(ctx).Model(&model.WfDefinition{}).
		Select("id", "code", "name", "biz_type").
		Where("status = 1").
		Order("category ASC, sort ASC, created_at ASC").
		Find(&list).Error
	if err != nil {
		return nil, err
	}
	if list == nil {
		list = []DefinitionOption{}
	}
	return list, nil
}
