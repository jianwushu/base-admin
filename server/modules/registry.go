package modules

import (
	"base-admin/modules/core"
	"base-admin/modules/mcp"
	"base-admin/modules/platform"
	"base-admin/modules/scheduler"
	"base-admin/modules/tenant"
	"base-admin/pkg/appkit/boot"
)

// All 是唯一的模块装配清单：注册即启用，不存在 enabled 开关配置。
// 新增或移除模块只需在此增删一行并重新编译。
// platform 统一承载通用附件（file）、消息通知与推送（message）、导入导出引擎（impexp）；
// 通知公告（notice）已并入 core。
func All() []boot.Module {
	coreMod := core.New()
	return []boot.Module{
		coreMod,
		platform.New(coreMod.API()),
		mcp.New(coreMod.API()),
		tenant.New(coreMod.API()),
		scheduler.New(coreMod.API()),
		// 后续可选模块：
		// workflow.New(),
		// monitor.New(),
	}
}
