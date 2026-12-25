package handler

import (
	"base-admin/modules/workflow/internal/service"
	"base-admin/pkg/appkit/httpx"

	"github.com/gin-gonic/gin"
)

func (h *Handler) ListMyCC(c *gin.Context) {
	ident, ok := currentIdentity(c)
	if !ok {
		return
	}
	var q service.CCQuery
	_ = c.ShouldBindQuery(&q)
	q.Keyword = c.Query("keyword")
	q.IsRead = parseBoolQuery(c.Query("isRead"))
	res, err := h.svc.ListMyCC(c.Request.Context(), ident.UserID, q)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, res)
}

func (h *Handler) MarkCCRead(c *gin.Context) {
	ident, ok := currentIdentity(c)
	if !ok {
		return
	}
	id, ok := parseIDParam(c, "id")
	if !ok {
		return
	}
	if err := h.svc.MarkCCRead(c.Request.Context(), ident.UserID, id); err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, nil)
}

func (h *Handler) MarkAllCCRead(c *gin.Context) {
	ident, ok := currentIdentity(c)
	if !ok {
		return
	}
	cnt, err := h.svc.MarkAllCCRead(c.Request.Context(), ident.UserID)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, gin.H{"updated": cnt})
}

func (h *Handler) ListDelegates(c *gin.Context) {
	ident, ok := currentIdentity(c)
	if !ok {
		return
	}
	var q httpx.PageQuery
	_ = c.ShouldBindQuery(&q)
	res, err := h.svc.ListMyDelegates(c.Request.Context(), ident.UserID, q)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, res)
}

func (h *Handler) CreateDelegate(c *gin.Context) {
	ident, ok := currentIdentity(c)
	if !ok {
		return
	}
	var req service.SaveDelegateReq
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Fail(c, httpx.BadRequestKey("appkit.invalid_params"))
		return
	}
	rule, err := h.svc.CreateDelegate(c.Request.Context(), ident, req)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, rule)
}

func (h *Handler) UpdateDelegate(c *gin.Context) {
	ident, ok := currentIdentity(c)
	if !ok {
		return
	}
	id, ok := parseIDParam(c, "id")
	if !ok {
		return
	}
	var req service.SaveDelegateReq
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Fail(c, httpx.BadRequestKey("appkit.invalid_params"))
		return
	}
	if err := h.svc.UpdateDelegate(c.Request.Context(), ident, id, req); err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, nil)
}

func (h *Handler) DeleteDelegate(c *gin.Context) {
	ident, ok := currentIdentity(c)
	if !ok {
		return
	}
	id, ok := parseIDParam(c, "id")
	if !ok {
		return
	}
	if err := h.svc.DeleteDelegate(c.Request.Context(), ident, id); err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, nil)
}
