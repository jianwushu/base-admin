package handler

import (
	"bytes"
	"encoding/csv"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"base-admin/modules/workflow/internal/service"
	"base-admin/pkg/appkit/httpx"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

func (h *Handler) ListApplyCatalog(c *gin.Context) {
	ident, ok := currentIdentity(c)
	if !ok {
		return
	}
	list, err := h.svc.ListApplyCatalog(c.Request.Context(), ident)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, list)
}

func (h *Handler) SaveDraft(c *gin.Context) {
	ident, ok := currentIdentity(c)
	if !ok {
		return
	}
	var req service.SaveDraftReq
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Fail(c, httpx.BadRequestKey("appkit.invalid_params"))
		return
	}
	inst, err := h.svc.SaveDraft(c.Request.Context(), ident, req)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, inst)
}

func (h *Handler) DeleteDraft(c *gin.Context) {
	ident, ok := currentIdentity(c)
	if !ok {
		return
	}
	id, ok := parseIDParam(c, "id")
	if !ok {
		return
	}
	if err := h.svc.DeleteDraft(c.Request.Context(), ident, id); err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, nil)
}

func (h *Handler) StartApply(c *gin.Context) {
	ident, ok := currentIdentity(c)
	if !ok {
		return
	}
	var req service.StartApplyReq
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Fail(c, httpx.BadRequestKey("appkit.invalid_params"))
		return
	}
	inst, err := h.svc.StartApply(c.Request.Context(), ident, req)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, inst)
}

func bindInstanceQuery(c *gin.Context) service.InstanceQuery {
	var q service.InstanceQuery
	_ = c.ShouldBindQuery(&q)
	q.Keyword = c.Query("keyword")
	q.DefKey = c.Query("defKey")
	q.Category = c.Query("category")
	q.Status = c.Query("status")
	q.InitiatorName = c.Query("initiatorName")
	q.StartDate = c.Query("startDate")
	q.EndDate = c.Query("endDate")
	return q
}

func (h *Handler) ListInstances(c *gin.Context) {
	ident, ok := currentIdentity(c)
	if !ok {
		return
	}
	res, err := h.svc.ListInstances(c.Request.Context(), ident, bindInstanceQuery(c))
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, res)
}

func (h *Handler) ExportInstances(c *gin.Context) {
	ident, ok := currentIdentity(c)
	if !ok {
		return
	}
	list, err := h.svc.ExportInstances(c.Request.Context(), ident, bindInstanceQuery(c))
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	var buf bytes.Buffer
	buf.WriteString("\xEF\xBB\xBF")
	w := csv.NewWriter(&buf)
	_ = w.Write([]string{"流程单号", "流程名称", "标题", "摘要", "发起人", "状态", "当前节点", "创建时间", "结束时间"})
	for _, inst := range list {
		_ = w.Write([]string{
			inst.InstNo, inst.DefName, inst.Title, inst.Summary, inst.InitiatorName,
			inst.Status, inst.CurrentNodeNames, formatTime(inst.CreatedAt), formatTimePtr(inst.FinishedAt),
		})
	}
	w.Flush()
	filename := url.QueryEscape(fmt.Sprintf("workflow_instances_%s.csv", time.Now().Format("20060102150405")))
	c.Header("Content-Type", "text/csv; charset=utf-8")
	c.Header("Content-Disposition", "attachment; filename*=UTF-8''"+filename)
	c.Data(http.StatusOK, "text/csv; charset=utf-8", buf.Bytes())
}

func formatTime(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return t.Format("2006-01-02 15:04:05")
}

func formatTimePtr(t *time.Time) string {
	if t == nil || t.IsZero() {
		return ""
	}
	return t.Format("2006-01-02 15:04:05")
}

func (h *Handler) ListMyInstances(c *gin.Context) {
	ident, ok := currentIdentity(c)
	if !ok {
		return
	}
	res, err := h.svc.ListMyInstances(c.Request.Context(), ident.UserID, bindInstanceQuery(c))
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, res)
}

func (h *Handler) GetMyStats(c *gin.Context) {
	ident, ok := currentIdentity(c)
	if !ok {
		return
	}
	res, err := h.svc.GetMyStats(c.Request.Context(), ident.UserID)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, res)
}

func (h *Handler) GetInstanceDetail(c *gin.Context) {
	ident, ok := currentIdentity(c)
	if !ok {
		return
	}
	id, ok := parseIDParam(c, "id")
	if !ok {
		return
	}
	res, err := h.svc.GetInstanceDetail(c.Request.Context(), ident, id)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, res)
}

func (h *Handler) WithdrawInstance(c *gin.Context) {
	ident, ok := currentIdentity(c)
	if !ok {
		return
	}
	id, ok := parseIDParam(c, "id")
	if !ok {
		return
	}
	var req struct {
		Comment string `json:"comment" binding:"max=1000"`
	}
	_ = c.ShouldBindJSON(&req)
	if err := h.svc.Withdraw(c.Request.Context(), ident, id, req.Comment); err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, nil)
}

func (h *Handler) RemindInstance(c *gin.Context) {
	ident, ok := currentIdentity(c)
	if !ok {
		return
	}
	id, ok := parseIDParam(c, "id")
	if !ok {
		return
	}
	var req struct {
		Comment string `json:"comment" binding:"max=500"`
	}
	_ = c.ShouldBindJSON(&req)
	if err := h.svc.Remind(c.Request.Context(), ident, id, req.Comment); err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, nil)
}

func (h *Handler) TerminateInstance(c *gin.Context) {
	ident, ok := currentIdentity(c)
	if !ok {
		return
	}
	id, ok := parseIDParam(c, "id")
	if !ok {
		return
	}
	var req struct {
		Comment string `json:"comment" binding:"required,max=1000"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Fail(c, httpx.BadRequestKey("appkit.invalid_params"))
		return
	}
	if err := h.svc.Terminate(c.Request.Context(), ident, id, req.Comment); err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, nil)
}

func (h *Handler) DeleteMyInstance(c *gin.Context) {
	ident, ok := currentIdentity(c)
	if !ok {
		return
	}
	id, ok := parseIDParam(c, "id")
	if !ok {
		return
	}
	physical, err := h.svc.DeleteMyInstance(c.Request.Context(), ident, id)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, gin.H{"physical": physical})
}

func (h *Handler) AdminRemoveInstance(c *gin.Context) {
	id, ok := parseIDParam(c, "id")
	if !ok {
		return
	}
	if err := h.svc.AdminRemove(c.Request.Context(), id); err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, nil)
}

func (h *Handler) AdminBatchRemoveInstances(c *gin.Context) {
	var req struct {
		IDs []uuid.UUID `json:"ids" binding:"required,min=1,max=500"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Fail(c, httpx.BadRequestKey("appkit.invalid_params"))
		return
	}
	cnt, err := h.svc.AdminBatchRemove(c.Request.Context(), req.IDs)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, gin.H{"removed": cnt})
}

func (h *Handler) AdminPurgeInstances(c *gin.Context) {
	var req service.PurgeReq
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Fail(c, httpx.BadRequestKey("appkit.invalid_params"))
		return
	}
	res, err := h.svc.AdminPurge(c.Request.Context(), req)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, res)
}

// parseBoolQuery 解析布尔查询参数。
func parseBoolQuery(raw string) *bool {
	s := strings.TrimSpace(raw)
	if s == "" {
		return nil
	}
	if b, err := strconv.ParseBool(s); err == nil {
		return &b
	}
	return nil
}
