import { request } from '@/kernel/http'
import type { PageResult } from '@/kernel/composables/useTable'

// ---------- 类型 ----------

export interface ConditionRule {
  field: string
  operator: 'eq' | 'ne' | 'gt' | 'gte' | 'lt' | 'lte' | 'in' | 'contains'
  value: any
}

export interface ConditionGroup {
  logic?: 'and' | 'or'
  rules?: ConditionRule[]
  groups?: ConditionGroup[]
}

export type GraphNodeType = 'start' | 'approve' | 'cc' | 'exclusive_gw' | 'parallel_fork' | 'parallel_join' | 'end'
export type ApproverType = 'user' | 'role' | 'dept_leader' | 'multi_dept_leader' | 'form_field' | 'custom_resolver' | 'initiator_self'
export type ApproveMode = 'any' | 'all' | 'percent' | 'sequential'
export type EmptyAction = 'auto_pass' | 'reject' | 'assign_admin'
export type RejectStrategy = 'to_start' | 'to_prev' | 'to_any' | 'end_reject'
export type TimeoutAction = 'remind' | 'auto_pass' | 'auto_reject'

export interface GraphNode {
  id: string
  type: GraphNodeType
  name: string
  x?: number
  y?: number
  approverType?: ApproverType
  approverIds?: string[]
  approverField?: string
  leaderLevel?: number
  resolverKey?: string
  multiMode?: ApproveMode
  passThreshold?: number
  emptyAction?: EmptyAction
  rejectStrategy?: RejectStrategy
  timeoutHours?: number
  timeoutAction?: TimeoutAction
  dedupeInitiator?: boolean
  dedupeAdjacent?: boolean
  fieldPerms?: Record<string, string>
}

export interface GraphEdge {
  id: string
  from: string
  to: string
  label?: string
  priority?: number
  isDefault?: boolean
  condition?: ConditionGroup
}

export interface WorkflowGraph {
  nodes: GraphNode[]
  edges: GraphEdge[]
}

export interface WorkflowSettings {
  allowWithdrawAfterFirstApprove?: boolean
}

export interface FormFieldOption {
  label: string
  value: string
}

export interface VisibleCondition {
  field: string
  operator: '==' | '!=' | '>' | '>=' | '<' | '<=' | 'in'
  value: string
}

export interface SubTableColumn {
  key: string
  label: string
  type: 'text' | 'number' | 'select' | 'date'
  required?: boolean
  precision?: number
  unit?: string
  options?: FormFieldOption[]
  width?: number
}

export type FormFieldType =
  | 'text'
  | 'textarea'
  | 'number'
  | 'money'
  | 'date'
  | 'datetime'
  | 'daterange'
  | 'select'
  | 'radio'
  | 'checkbox'
  | 'dict'
  | 'user'
  | 'dept'
  | 'switch'
  | 'subtable'

export interface FormField {
  key: string
  label: string
  type: FormFieldType
  required?: boolean
  placeholder?: string
  defaultValue?: any
  options?: FormFieldOption[]
  dictCode?: string
  unit?: string
  precision?: number
  min?: number
  max?: number
  group?: string
  span?: number
  format?: string
  readonly?: boolean
  sort?: number
  columns?: SubTableColumn[]
  sumField?: string
  sumFrom?: string
  visibleWhen?: VisibleCondition
}

export interface WfDefinition {
  id: string
  code: string
  name: string
  bizType: string
  category: string
  description: string
  icon: string
  sort: number
  status: number
  startScope: 'all' | 'custom'
  settings: WorkflowSettings
  activeVersionId?: string
  activeVersion: number
  version: number
  latestVersionId?: string
  latestVersion?: number
  latestVersionStatus?: string
  createdAt?: string
  updatedAt?: string
}

export interface WfDefinitionVersion {
  id: string
  defId: string
  version: number
  status: 'draft' | 'published' | 'archived'
  graph: WorkflowGraph
  formSchema: FormField[]
  publishNote: string
  publishedAt?: string
  createdAt?: string
  updatedAt?: string
}

export interface WfDefinitionScope {
  id?: string
  defId?: string
  scopeType: 'start' | 'query'
  targetType: 'user' | 'role' | 'dept'
  targetId: string
  includeSub: boolean
}

export interface ScopesDTO {
  startScope: 'all' | 'custom'
  startRules: WfDefinitionScope[]
  queryRules: WfDefinitionScope[]
}

export interface VersionGraphDTO {
  version: WfDefinitionVersion
  definition: WfDefinition
}

export interface ValidationItem {
  nodeKey?: string
  edgeKey?: string
  message: string
  level: string
}

export interface ValidationDTO {
  valid: boolean
  issues: ValidationItem[]
  errorNodeKeys: string[]
  errorEdgeKeys: string[]
}

export interface Assignee {
  id: string
  username: string
  nickname: string
  originalId?: string
  originalName?: string
}

export interface SimulateStep {
  nodeId: string
  nodeName: string
  nodeType: string
  approveMode?: string
  assignees?: Assignee[]
  skipped?: boolean
  skipReason?: string
}

export interface SimulateResult {
  steps: SimulateStep[]
  matchedNodeIds: string[]
  matchedEdges: string[]
  warnings: string[]
}

export interface WfInstance {
  id: string
  instNo: string
  defId: string
  defKey: string
  defName: string
  versionId: string
  version: number
  bizType: string
  bizId?: string
  title: string
  summary: string
  formData: Record<string, any>
  selfAssignees: Record<string, string[]>
  initiatorId: string
  initiatorName: string
  initiatorDeptId?: string
  initiatorDeptName: string
  status: 'draft' | 'running' | 'approved' | 'rejected' | 'withdrawn' | 'terminated'
  currentNodeNames: string
  startedAt?: string
  finishedAt?: string
  durationSec: number
  createdAt?: string
}

export interface WfTask {
  id: string
  instanceId: string
  executionId: string
  nodeKey: string
  nodeName: string
  taskType: 'approve' | 'add_sign'
  approveMode: string
  approvePercent: number
  seqOrder: number
  parentTaskId?: string
  addSignType?: string
  assigneeId: string
  assigneeName: string
  originalAssigneeId?: string
  originalAssigneeName?: string
  status: 'pending' | 'approved' | 'rejected' | 'cancelled' | 'transferred' | 'waiting'
  comment: string
  dueAt?: string
  remindCount: number
  handledAt?: string
  createdAt?: string
}

export interface WfHistory {
  id: string
  instanceId: string
  taskId?: string
  nodeKey: string
  nodeName: string
  action: string
  operatorId?: string
  operatorName: string
  comment: string
  targetInfo: string
  durationSec: number
  createdAt?: string
}

export interface WfCC {
  id: string
  instanceId: string
  nodeKey: string
  nodeName: string
  userId: string
  userName: string
  isRead: boolean
  readAt?: string
  createdAt?: string
}

export interface WfDelegate {
  id: string
  delegatorId: string
  delegatorName: string
  delegateeId: string
  delegateeName: string
  defKey: string
  startAt: string
  endAt: string
  status: number
  remark: string
  createdAt?: string
}

export interface TaskItem extends WfTask {
  instNo: string
  defKey: string
  defName: string
  title: string
  summary: string
  bizType: string
  initiatorId: string
  initiatorName: string
  instanceStatus: string
}

export interface CCItem extends WfCC {
  instNo: string
  defKey: string
  defName: string
  title: string
  summary: string
  initiatorName: string
  instanceStatus: string
}

export interface ReturnableNode {
  nodeKey: string
  nodeName: string
}

export interface InstanceDetail {
  instance: WfInstance
  graph: WorkflowGraph
  formSchema: FormField[]
  tasks: WfTask[]
  history: WfHistory[]
  ccs: WfCC[]
  bizData?: any
  returnableNodes: ReturnableNode[]
}

export interface SelfAssigneeNode {
  nodeKey: string
  nodeName: string
}

export interface ApplyCatalogItem {
  defId: string
  defKey: string
  defName: string
  category: string
  description: string
  icon: string
  versionId: string
  version: number
  formSchema: FormField[]
  selfAssigneeNodes: SelfAssigneeNode[]
}

export interface MyStats {
  draft: number
  running: number
  approved: number
  rejected: number
  withdrawn: number
}

export interface UserOption {
  id: string
  username: string
  nickname: string
  deptId?: string
}

export interface RoleOption {
  id: string
  code: string
  name: string
}

export interface DeptOption {
  id: string
  parentId?: string
  name: string
  leaderUserId?: string
}

export interface BizObjectOption {
  code: string
  name: string
  module?: string
  formSchema?: FormField[]
}

export interface DefinitionExportPayload {
  schemaVersion: number
  kind: string
  exportedAt?: string
  definition: {
    code: string
    name: string
    category: string
    description: string
    bizType: string
    settings: WorkflowSettings
    graph: WorkflowGraph
    formSchema: FormField[]
  }
}

// ---------- 选项 ----------

export const listUserOptions = (keyword = '') =>
  request<UserOption[]>({ url: '/workflow/options/users', method: 'GET', params: { keyword } })

export const listRoleOptions = () =>
  request<RoleOption[]>({ url: '/workflow/options/roles', method: 'GET' })

export const listDeptOptions = () =>
  request<DeptOption[]>({ url: '/workflow/options/depts', method: 'GET' })

export const listBizObjectOptions = () =>
  request<BizObjectOption[]>({ url: '/workflow/options/biz-objects', method: 'GET' })

export interface DefinitionOption {
  id: string
  code: string
  name: string
  bizType: string
}

export const listDefinitionOptions = () =>
  request<DefinitionOption[]>({ url: '/workflow/options/definitions', method: 'GET' })

// ---------- 流程定义与版本 ----------

export const listDefinitions = (params: Record<string, any>) =>
  request<PageResult<WfDefinition>>({ url: '/workflow/definitions', method: 'GET', params })

export const getDefinition = (id: string) =>
  request<WfDefinition>({ url: `/workflow/definitions/${id}`, method: 'GET' })

export const createDefinition = (data: Record<string, any>) =>
  request<WfDefinition>({ url: '/workflow/definitions', method: 'POST', data })

export const updateDefinition = (id: string, data: Record<string, any>) =>
  request({ url: `/workflow/definitions/${id}`, method: 'PUT', data })

export const setDefinitionStatus = (id: string, status: 0 | 1) =>
  request({ url: `/workflow/definitions/${id}/status`, method: 'PUT', data: { status } })

export const deleteDefinition = (id: string) =>
  request({ url: `/workflow/definitions/${id}`, method: 'DELETE' })

export const exportDefinition = (id: string) =>
  request<DefinitionExportPayload>({ url: `/workflow/definitions/${id}/export`, method: 'GET' })

export const importDefinition = (payload: DefinitionExportPayload) =>
  request<WfDefinition>({ url: '/workflow/definitions/import', method: 'POST', data: payload })

export const listVersions = (defId: string) =>
  request<WfDefinitionVersion[]>({ url: `/workflow/definitions/${defId}/versions`, method: 'GET' })

export const createDraftVersion = (defId: string) =>
  request<WfDefinitionVersion>({ url: `/workflow/definitions/${defId}/versions`, method: 'POST' })

export const getVersionGraph = (versionId: string) =>
  request<VersionGraphDTO>({ url: `/workflow/versions/${versionId}`, method: 'GET' })

export const saveVersionGraph = (versionId: string, data: { graph: WorkflowGraph; formSchema: FormField[] }) =>
  request<VersionGraphDTO>({ url: `/workflow/versions/${versionId}`, method: 'PUT', data })

export const validateVersion = (versionId: string) =>
  request<ValidationDTO>({ url: `/workflow/versions/${versionId}/validate`, method: 'POST' })

export const simulateVersion = (versionId: string, data: { formData: Record<string, any> }) =>
  request<SimulateResult>({ url: `/workflow/versions/${versionId}/simulate`, method: 'POST', data })

export const publishVersion = (versionId: string, publishNote = '') =>
  request<WfDefinitionVersion>({ url: `/workflow/versions/${versionId}/publish`, method: 'POST', data: { publishNote } })

export const rollbackVersion = (versionId: string) =>
  request<WfDefinitionVersion>({ url: `/workflow/versions/${versionId}/rollback`, method: 'POST' })

export const getScopes = (defId: string) =>
  request<ScopesDTO>({ url: `/workflow/definitions/${defId}/scopes`, method: 'GET' })

export const saveScopes = (defId: string, data: { startScope: string; startRules: any[]; queryRules: any[] }) =>
  request({ url: `/workflow/definitions/${defId}/scopes`, method: 'PUT', data })

// ---------- 申请 ----------

export const listApplyCatalog = () =>
  request<ApplyCatalogItem[]>({ url: '/workflow/apply/catalog', method: 'GET' })

export const saveDraft = (data: Record<string, any>) =>
  request<WfInstance>({ url: '/workflow/apply/draft', method: 'POST', data })

export const deleteDraft = (id: string) =>
  request({ url: `/workflow/apply/draft/${id}`, method: 'DELETE' })

export const startApply = (data: Record<string, any>) =>
  request<WfInstance>({ url: '/workflow/apply/start', method: 'POST', data })

// ---------- 任务 ----------

export const listTodoTasks = (params: Record<string, any>) =>
  request<PageResult<TaskItem>>({ url: '/workflow/tasks/todo', method: 'GET', params })

export const listDoneTasks = (params: Record<string, any>) =>
  request<PageResult<TaskItem>>({ url: '/workflow/tasks/done', method: 'GET', params })

export const approveTask = (id: string, data: { comment?: string; formData?: Record<string, any>; nextAssignees?: Record<string, string[]> }) =>
  request({ url: `/workflow/tasks/${id}/approve`, method: 'POST', data })

export const rejectTask = (id: string, data: { comment: string; targetNodeKey?: string }) =>
  request({ url: `/workflow/tasks/${id}/reject`, method: 'POST', data })

export const transferTask = (id: string, data: { targetUserId: string; comment?: string }) =>
  request({ url: `/workflow/tasks/${id}/transfer`, method: 'POST', data })

export const addSignTask = (id: string, data: { mode: 'before' | 'after'; userIds: string[]; comment?: string }) =>
  request({ url: `/workflow/tasks/${id}/add-sign`, method: 'POST', data })

// ---------- 实例 ----------

export const listInstances = (params: Record<string, any>) =>
  request<PageResult<WfInstance>>({ url: '/workflow/instances', method: 'GET', params })

export const listMyInstances = (params: Record<string, any>) =>
  request<PageResult<WfInstance>>({ url: '/workflow/instances/mine', method: 'GET', params })

export const getMyStats = () =>
  request<MyStats>({ url: '/workflow/instances/mine/stats', method: 'GET' })

export const getInstanceDetail = (id: string) =>
  request<InstanceDetail>({ url: `/workflow/instances/${id}`, method: 'GET' })

export const withdrawInstance = (id: string, comment = '') =>
  request({ url: `/workflow/instances/${id}/withdraw`, method: 'POST', data: { comment } })

export const remindInstance = (id: string, comment = '') =>
  request({ url: `/workflow/instances/${id}/remind`, method: 'POST', data: { comment } })

export const terminateInstance = (id: string, comment: string) =>
  request({ url: `/workflow/instances/${id}/terminate`, method: 'POST', data: { comment } })

export const deleteMyInstance = (id: string) =>
  request<{ physical: boolean }>({ url: `/workflow/instances/${id}/my`, method: 'DELETE' })

export const adminRemoveInstance = (id: string) =>
  request({ url: `/workflow/instances/${id}`, method: 'DELETE' })

export const adminBatchRemoveInstances = (ids: string[]) =>
  request<{ removed: number }>({ url: '/workflow/instances/batch-remove', method: 'POST', data: { ids } })

export const adminPurgeInstances = (data: Record<string, any>) =>
  request<{ matched: number; removed: number; dryRun: boolean }>({ url: '/workflow/instances/purge', method: 'POST', data })

export const exportInstancesUrl = '/workflow/instances/export'

// ---------- 抄送 ----------

export const listMyCC = (params: Record<string, any>) =>
  request<PageResult<CCItem>>({ url: '/workflow/cc', method: 'GET', params })

export const markCCRead = (id: string) =>
  request({ url: `/workflow/cc/${id}/read`, method: 'POST' })

export const markAllCCRead = () =>
  request<{ updated: number }>({ url: '/workflow/cc/read-all', method: 'POST' })

// ---------- 代理 ----------

export const listDelegates = (params: Record<string, any>) =>
  request<PageResult<WfDelegate>>({ url: '/workflow/delegates', method: 'GET', params })

export const createDelegate = (data: Record<string, any>) =>
  request<WfDelegate>({ url: '/workflow/delegates', method: 'POST', data })

export const updateDelegate = (id: string, data: Record<string, any>) =>
  request({ url: `/workflow/delegates/${id}`, method: 'PUT', data })

export const deleteDelegate = (id: string) =>
  request({ url: `/workflow/delegates/${id}`, method: 'DELETE' })
