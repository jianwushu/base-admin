package api

import (
	"context"
	"encoding/json"

	"base-admin/pkg/appkit/ext"
	"base-admin/pkg/appkit/openapi"
)

// ToolInfo 描述对当前调用者可见的 MCP 工具元数据。
type ToolInfo struct {
	Name        string         `json:"name"`
	Description string         `json:"description"`
	Perm        string         `json:"perm,omitempty"`
	Risk        ext.ToolRisk   `json:"risk"`
	InputSchema openapi.Schema `json:"inputSchema"`
}

// ResourceInfo 描述对当前调用者可见的只读资源元数据。
type ResourceInfo struct {
	URI         string `json:"uri"`
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
	MimeType    string `json:"mimeType,omitempty"`
}

// Executor 对内暴露的进程内 MCP 执行器契约（供未来内置 AI Agent 零网络开销直调）。
type Executor interface {
	ListTools(ctx context.Context) []ToolInfo
	CallTool(ctx context.Context, name string, rawArgs json.RawMessage) (any, error)
	ListResources(ctx context.Context) []ResourceInfo
	ReadResource(ctx context.Context, uri string) (string, string, error)
}
