package workflow

import "base-admin/pkg/appkit/authz"

var (
	// 流程定义
	PermDefList    = authz.Perm{Code: "workflow:definition:list", Name: "流程定义查询"}
	PermDefAdd     = authz.Perm{Code: "workflow:definition:add", Name: "流程定义新增"}
	PermDefEdit    = authz.Perm{Code: "workflow:definition:edit", Name: "流程定义修改"}
	PermDefRemove  = authz.Perm{Code: "workflow:definition:remove", Name: "流程定义删除"}
	PermDefPublish = authz.Perm{Code: "workflow:definition:publish", Name: "流程版本发布"}
	PermDefScope   = authz.Perm{Code: "workflow:definition:scope", Name: "流程权限范围配置"}
	PermDefExport  = authz.Perm{Code: "workflow:definition:export", Name: "流程定义导出"}
	PermDefImport  = authz.Perm{Code: "workflow:definition:import", Name: "流程定义导入"}

	// 任务
	PermTodoList   = authz.Perm{Code: "workflow:todo:list", Name: "我的待办查询"}
	PermDoneList   = authz.Perm{Code: "workflow:done:list", Name: "我的已办查询"}
	PermTaskHandle = authz.Perm{Code: "workflow:task:handle", Name: "审批任务处理"}

	// 实例
	PermInstanceMine      = authz.Perm{Code: "workflow:instance:mine", Name: "我的申请查询"}
	PermInstanceStart     = authz.Perm{Code: "workflow:instance:start", Name: "发起审批"}
	PermInstanceWithdraw  = authz.Perm{Code: "workflow:instance:withdraw", Name: "撤回审批"}
	PermInstanceRemind    = authz.Perm{Code: "workflow:instance:remind", Name: "催办审批"}
	PermInstanceList      = authz.Perm{Code: "workflow:instance:list", Name: "流程实例查询"}
	PermInstanceExport    = authz.Perm{Code: "workflow:instance:export", Name: "流程实例导出"}
	PermInstanceTerminate = authz.Perm{Code: "workflow:instance:terminate", Name: "流程实例终止"}
	PermInstanceRemove    = authz.Perm{Code: "workflow:instance:remove", Name: "流程实例清理"}

	// 抄送
	PermCCList = authz.Perm{Code: "workflow:cc:list", Name: "抄送我的查询"}
	PermCCRead = authz.Perm{Code: "workflow:cc:read", Name: "抄送标记已读"}

	// 代理
	PermDelegateManage = authz.Perm{Code: "workflow:delegate:manage", Name: "审批代理管理"}
)

func (m *Module) Perms() []authz.Perm {
	return []authz.Perm{
		PermDefList, PermDefAdd, PermDefEdit, PermDefRemove, PermDefPublish, PermDefScope, PermDefExport, PermDefImport,
		PermTodoList, PermDoneList, PermTaskHandle,
		PermInstanceMine, PermInstanceStart, PermInstanceWithdraw, PermInstanceRemind, PermInstanceList, PermInstanceExport, PermInstanceTerminate, PermInstanceRemove,
		PermCCList, PermCCRead,
		PermDelegateManage,
	}
}
