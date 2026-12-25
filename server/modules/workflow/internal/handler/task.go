package handler

import (
	"base-admin/modules/workflow/internal/service"
	"base-admin/pkg/appkit/httpx"

	"github.com/gin-gonic/gin"
)

func bindTaskQuery(c *gin.Context) service.TaskQuery {
	var q service.TaskQuery
	_ = c.ShouldBindQuery(&q)
	q.Keyword = c.Query("keyword")
	q.DefKey = c.Query("defKey")
	q.Status = c.Query("status")
	return q
}

func (h *Handler) ListTodoTasks(c *gin.Context) {
	ident, ok := currentIdentity(c)
	if !ok {
		return
	}
	res, err := h.svc.ListMyTasks(c.Request.Context(), ident.UserID, bindTaskQuery(c), true)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, res)
}

func (h *Handler) ListDoneTasks(c *gin.Context) {
	ident, ok := currentIdentity(c)
	if !ok {
		return
	}
	res, err := h.svc.ListMyTasks(c.Request.Context(), ident.UserID, bindTaskQuery(c), false)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, res)
}

func (h *Handler) ApproveTask(c *gin.Context) {
	ident, ok := currentIdentity(c)
	if !ok {
		return
	}
	id, ok := parseIDParam(c, "id")
	if !ok {
		return
	}
	var req service.ApproveReq
	_ = c.ShouldBindJSON(&req)
	if err := h.svc.ApproveTask(c.Request.Context(), ident, id, req); err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, nil)
}

func (h *Handler) RejectTask(c *gin.Context) {
	ident, ok := currentIdentity(c)
	if !ok {
		return
	}
	id, ok := parseIDParam(c, "id")
	if !ok {
		return
	}
	var req service.RejectReq
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Fail(c, httpx.BadRequestKey("appkit.invalid_params"))
		return
	}
	if err := h.svc.RejectTask(c.Request.Context(), ident, id, req); err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, nil)
}

func (h *Handler) TransferTask(c *gin.Context) {
	ident, ok := currentIdentity(c)
	if !ok {
		return
	}
	id, ok := parseIDParam(c, "id")
	if !ok {
		return
	}
	var req service.TransferReq
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Fail(c, httpx.BadRequestKey("appkit.invalid_params"))
		return
	}
	if err := h.svc.TransferTask(c.Request.Context(), ident, id, req); err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, nil)
}

func (h *Handler) AddSignTask(c *gin.Context) {
	ident, ok := currentIdentity(c)
	if !ok {
		return
	}
	id, ok := parseIDParam(c, "id")
	if !ok {
		return
	}
	var req service.AddSignReq
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Fail(c, httpx.BadRequestKey("appkit.invalid_params"))
		return
	}
	if err := h.svc.AddSignTask(c.Request.Context(), ident, id, req); err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, nil)
}
