package modules

import (
	"base-admin/modules/core"
	"base-admin/modules/mcp"
	"base-admin/modules/notice"
	"base-admin/pkg/appkit/boot"
)

// All 是唯一的模块装配清单：注册即启用，不存在 enabled 开关配置。
// 新增或移除模块只需在此增删一行并重新编译。
func All() []boot.Module {
	return []boot.Module{
		core.New(),
		notice.New(),
		mcp.New(),
		// 后续可选模块：
		// tenant.New(),
		// scheduler.New(),
		// workflow.New(),
		// monitor.New(),
	}
}
