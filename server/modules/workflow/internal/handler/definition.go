package handler

import (
	"strconv"
	"strings"

	"base-admin/modules/workflow/internal/service"

	"base-admin/pkg/appkit/httpx"
	"github.com/gin-gonic/gin"
)

func (h *Handler) ListDefinitions(c *gin.Context) {
	var q service.DefinitionQuery
	_ = c.ShouldBindQuery(&q)
	q.Keyword = c.Query("keyword")
	q.Category = c.Query("category")
	q.BizType = c.Query("bizType")
	if raw := strings.TrimSpace(c.Query("status")); raw != "" {
		if v, err := strconv.Atoi(raw); err == nil {
			st := int16(v)
			q.Status = &st
		}
	}
	res, err := h.svc.ListDefinitions(c.Request.Context(), q)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, res)
}

func (h *Handler) GetDefinition(c *gin.Context) {
	id, ok := parseIDParam(c, "id")
	if !ok {
		return
	}
	def, err := h.svc.GetDefinition(c.Request.Context(), id)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, def)
}

func (h *Handler) CreateDefinition(c *gin.Context) {
	ident, ok := currentIdentity(c)
	if !ok {
		return
	}
	var req service.SaveDefinitionReq
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Fail(c, httpx.BadRequestKey("appkit.invalid_params"))
		return
	}
	def, err := h.svc.CreateDefinition(c.Request.Context(), ident, req)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, def)
}

func (h *Handler) UpdateDefinition(c *gin.Context) {
	id, ok := parseIDParam(c, "id")
	if !ok {
		return
	}
	var req service.SaveDefinitionReq
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Fail(c, httpx.BadRequestKey("appkit.invalid_params"))
		return
	}
	if err := h.svc.UpdateDefinition(c.Request.Context(), id, req); err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, nil)
}

func (h *Handler) SetDefinitionStatus(c *gin.Context) {
	id, ok := parseIDParam(c, "id")
	if !ok {
		return
	}
	var req struct {
		Status int16 `json:"status"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Fail(c, httpx.BadRequestKey("appkit.invalid_params"))
		return
	}
	def, err := h.svc.SetDefinitionStatus(c.Request.Context(), id, req.Status)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, def)
}

func (h *Handler) DeleteDefinition(c *gin.Context) {
	id, ok := parseIDParam(c, "id")
	if !ok {
		return
	}
	if err := h.svc.DeleteDefinition(c.Request.Context(), id); err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, nil)
}

func (h *Handler) ListVersions(c *gin.Context) {
	defID, ok := parseIDParam(c, "id")
	if !ok {
		return
	}
	list, err := h.svc.ListVersions(c.Request.Context(), defID)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, list)
}

func (h *Handler) GetVersionGraph(c *gin.Context) {
	versionID, ok := parseIDParam(c, "versionId")
	if !ok {
		return
	}
	res, err := h.svc.GetVersionGraph(c.Request.Context(), versionID)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, res)
}

func (h *Handler) CreateDraftVersion(c *gin.Context) {
	ident, ok := currentIdentity(c)
	if !ok {
		return
	}
	defID, ok := parseIDParam(c, "id")
	if !ok {
		return
	}
	ver, err := h.svc.CreateDraftVersion(c.Request.Context(), ident, defID)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, ver)
}

func (h *Handler) SaveVersionGraph(c *gin.Context) {
	versionID, ok := parseIDParam(c, "versionId")
	if !ok {
		return
	}
	var req service.SaveVersionReq
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Fail(c, httpx.BadRequestKey("appkit.invalid_params"))
		return
	}
	res, err := h.svc.SaveVersionGraph(c.Request.Context(), versionID, req)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, res)
}

func (h *Handler) ValidateVersion(c *gin.Context) {
	versionID, ok := parseIDParam(c, "versionId")
	if !ok {
		return
	}
	res, err := h.svc.ValidateVersion(c.Request.Context(), versionID)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, res)
}

func (h *Handler) PublishVersion(c *gin.Context) {
	versionID, ok := parseIDParam(c, "versionId")
	if !ok {
		return
	}
	var req struct {
		PublishNote string `json:"publishNote" binding:"max=256"`
	}
	_ = c.ShouldBindJSON(&req)
	ver, err := h.svc.PublishVersion(c.Request.Context(), versionID, req.PublishNote)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, ver)
}

func (h *Handler) RollbackVersion(c *gin.Context) {
	versionID, ok := parseIDParam(c, "versionId")
	if !ok {
		return
	}
	ver, err := h.svc.RollbackVersion(c.Request.Context(), versionID)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, ver)
}

func (h *Handler) SimulateVersion(c *gin.Context) {
	ident, ok := currentIdentity(c)
	if !ok {
		return
	}
	versionID, ok := parseIDParam(c, "versionId")
	if !ok {
		return
	}
	var req service.SimulateReq
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Fail(c, httpx.BadRequestKey("appkit.invalid_params"))
		return
	}
	res, err := h.svc.SimulateVersion(c.Request.Context(), ident, versionID, req)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, res)
}

func (h *Handler) ExportDefinition(c *gin.Context) {
	id, ok := parseIDParam(c, "id")
	if !ok {
		return
	}
	payload, err := h.svc.ExportDefinition(c.Request.Context(), id)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, payload)
}

func (h *Handler) ImportDefinition(c *gin.Context) {
	ident, ok := currentIdentity(c)
	if !ok {
		return
	}
	var payload service.DefinitionExportPayload
	if err := c.ShouldBindJSON(&payload); err != nil {
		httpx.Fail(c, httpx.BadRequestKey("workflow.import_invalid_format"))
		return
	}
	def, err := h.svc.ImportDefinition(c.Request.Context(), ident, payload)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, def)
}

func (h *Handler) GetScopes(c *gin.Context) {
	defID, ok := parseIDParam(c, "id")
	if !ok {
		return
	}
	res, err := h.svc.GetScopes(c.Request.Context(), defID)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, res)
}

func (h *Handler) SaveScopes(c *gin.Context) {
	defID, ok := parseIDParam(c, "id")
	if !ok {
		return
	}
	var req service.SaveScopesReq
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Fail(c, httpx.BadRequestKey("appkit.invalid_params"))
		return
	}
	if err := h.svc.SaveScopes(c.Request.Context(), defID, req); err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, nil)
}
