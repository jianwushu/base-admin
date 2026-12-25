<script setup lang="ts">
import { computed, reactive, ref, watch } from 'vue'
import { ElMessage, ElMessageBox } from 'element-plus'
import { useI18n } from 'vue-i18n'
import { hasPerm } from '@/kernel/directives/perm'
import { useAuthStore } from '@/kernel/stores/auth'
import {
  addSignTask,
  approveTask,
  getInstanceDetail,
  listUserOptions,
  remindInstance,
  rejectTask,
  terminateInstance,
  transferTask,
  withdrawInstance,
  type InstanceDetail,
  type UserOption,
} from '../api'
import DynamicForm from './DynamicForm.vue'
import FlowCanvas from './FlowCanvas.vue'
import { pickEditableFields as pickEditable } from '../utils/form'

const props = defineProps<{
  modelValue: boolean
  instanceId: string
}>()

const emit = defineEmits<{
  (e: 'update:modelValue', v: boolean): void
  (e: 'refreshed'): void
}>()
const { t } = useI18n()
const auth = useAuthStore()

const loading = ref(false)
const detail = ref<InstanceDetail | null>(null)
const activeTab = ref('form')
const users = ref<UserOption[]>([])

const myPendingTask = computed(() => {
  const uid = auth.user?.id
  if (!uid || !detail.value) return null
  return detail.value.tasks.find((x) => x.status === 'pending' && x.assigneeId === uid) || null
})
const isInitiator = computed(() => !!detail.value && detail.value.instance.initiatorId === auth.user?.id)
const isRunning = computed(() => detail.value?.instance.status === 'running')
const currentNode = computed(() => {
  if (!detail.value || !myPendingTask.value) return null
  return detail.value.graph.nodes.find((n) => n.id === myPendingTask.value?.nodeKey) || null
})
const editableFields = computed(() => {
  const perms = currentNode.value?.fieldPerms || {}
  return (detail.value?.formSchema || []).filter((f) => perms[f.key] === 'edit')
})
const readonlyPerms = computed(() => {
  const out: Record<string, string> = {}
  for (const f of detail.value?.formSchema || []) out[f.key] = 'read'
  return out
})
const activeNodeKeys = computed(() => {
  const set = new Set<string>()
  for (const x of detail.value?.tasks || []) {
    if (x.status === 'pending') set.add(x.nodeKey)
  }
  return Array.from(set)
})

async function loadDetail() {
  if (!props.instanceId) return
  loading.value = true
  try {
    detail.value = await getInstanceDetail(props.instanceId)
  } finally {
    loading.value = false
  }
}

watch(
  () => [props.modelValue, props.instanceId],
  async ([open]) => {
    if (!open) return
    activeTab.value = 'form'
    await loadDetail()
  },
)

async function ensureUsers() {
  if (users.value.length > 0) return
  try {
    users.value = (await listUserOptions()) || []
  } catch {
    users.value = []
  }
}

function actionLabel(action: string): string {
  const map: Record<string, string> = {
    submit: 'workflow.apply.submit',
    resubmit: 'workflow.mine.resubmit',
    approve: 'workflow.todo.approve',
    reject: 'workflow.todo.reject',
    withdraw: 'workflow.mine.withdraw',
    terminate: 'workflow.instances.terminate',
    transfer: 'workflow.todo.transfer',
    add_sign: 'workflow.todo.addSign',
    cc: 'workflow.menu.cc',
    auto_pass: 'workflow.design.skipped',
    delegate: 'workflow.menu.delegates',
    remind: 'workflow.mine.remind',
  }
  return map[action] ? t(map[action]) : action
}

function actionType(action: string): 'primary' | 'success' | 'danger' | 'warning' | 'info' {
  if (action === 'approve') return 'success'
  if (action === 'reject') return 'danger'
  if (action === 'withdraw' || action === 'terminate') return 'warning'
  return 'primary'
}

// ---------- 审批同意 ----------
const approveVisible = ref(false)
const approveComment = ref('')
const editData = ref<Record<string, any>>({})

function openApprove() {
  approveComment.value = ''
  editData.value = { ...(detail.value?.instance.formData || {}) }
  approveVisible.value = true
}

async function submitApprove() {
  if (!myPendingTask.value) return
  await ElMessageBox.confirm(t('workflow.todo.approveConfirm'), t('common.tip'), { type: 'warning' })
  await approveTask(myPendingTask.value.id, {
    comment: approveComment.value,
    formData: pickEditable(detail.value?.formSchema || [], editData.value, currentNode.value?.fieldPerms || {}),
  })
  ElMessage.success(t('common.success'))
  approveVisible.value = false
  await loadDetail()
  emit('refreshed')
}

// ---------- 驳回 ----------
const rejectVisible = ref(false)
const rejectForm = reactive({ comment: '', targetNodeKey: '' })

function openReject() {
  rejectForm.comment = ''
  rejectForm.targetNodeKey = ''
  rejectVisible.value = true
}

async function submitReject() {
  if (!myPendingTask.value) return
  if (!rejectForm.comment.trim()) {
    ElMessage.warning(t('workflow.todo.commentRequired'))
    return
  }
  await rejectTask(myPendingTask.value.id, {
    comment: rejectForm.comment,
    targetNodeKey: rejectForm.targetNodeKey || undefined,
  })
  ElMessage.success(t('common.success'))
  rejectVisible.value = false
  await loadDetail()
  emit('refreshed')
}

// ---------- 转办 ----------
const transferVisible = ref(false)
const transferForm = reactive({ targetUserId: '', comment: '' })

async function openTransfer() {
  transferForm.targetUserId = ''
  transferForm.comment = ''
  await ensureUsers()
  transferVisible.value = true
}

async function submitTransfer() {
  if (!myPendingTask.value) return
  if (!transferForm.targetUserId) {
    ElMessage.warning(t('workflow.todo.transferUserRequired'))
    return
  }
  await transferTask(myPendingTask.value.id, { targetUserId: transferForm.targetUserId, comment: transferForm.comment })
  ElMessage.success(t('common.success'))
  transferVisible.value = false
  await loadDetail()
  emit('refreshed')
}

// ---------- 加签 ----------
const addSignVisible = ref(false)
const addSignForm = reactive({ mode: 'before' as 'before' | 'after', userIds: [] as string[], comment: '' })

async function openAddSign() {
  addSignForm.mode = 'before'
  addSignForm.userIds = []
  addSignForm.comment = ''
  await ensureUsers()
  addSignVisible.value = true
}

async function submitAddSign() {
  if (!myPendingTask.value) return
  if (addSignForm.userIds.length === 0) {
    ElMessage.warning(t('workflow.todo.addSignUsersRequired'))
    return
  }
  await addSignTask(myPendingTask.value.id, { mode: addSignForm.mode, userIds: addSignForm.userIds, comment: addSignForm.comment })
  ElMessage.success(t('common.success'))
  addSignVisible.value = false
  await loadDetail()
  emit('refreshed')
}

// ---------- 实例动作 ----------
async function onWithdraw() {
  await ElMessageBox.confirm(t('workflow.mine.withdrawConfirm'), t('common.tip'), { type: 'warning' })
  await withdrawInstance(props.instanceId, '')
  ElMessage.success(t('workflow.mine.withdrawnMsg'))
  await loadDetail()
  emit('refreshed')
}

async function onRemind() {
  await ElMessageBox.confirm(t('workflow.mine.remindConfirm'), t('common.tip'), { type: 'warning' })
  await remindInstance(props.instanceId, '')
  ElMessage.success(t('workflow.mine.reminded'))
}

async function onTerminate() {
  const res = await ElMessageBox.prompt(t('workflow.instances.terminateReason'), t('workflow.instances.terminate'), {
    inputValidator: (v: string) => (v && v.trim() ? true : t('workflow.instances.terminateReasonRequired')),
    type: 'warning',
  })
  await terminateInstance(props.instanceId, res.value)
  ElMessage.success(t('common.success'))
  await loadDetail()
  emit('refreshed')
}

function close() {
  emit('update:modelValue', false)
}
</script>

<template>
  <el-drawer
    :model-value="modelValue"
    size="760px"
    :title="detail ? `${t('workflow.drawer.title')} · ${detail.instance.instNo}` : t('workflow.drawer.title')"
    destroy-on-close
    @update:model-value="(v: boolean) => emit('update:modelValue', v)"
  >
    <div v-loading="loading" class="wf-drawer">
      <template v-if="detail">
        <div class="wf-drawer-head">
          <div class="flex items-center gap-2 flex-wrap">
            <span class="text-base font-semibold text-slate-800">{{ detail.instance.title || detail.instance.defName }}</span>
            <el-tag size="small" effect="plain">{{ detail.instance.defName }}</el-tag>
            <el-tag size="small" :type="detail.instance.status === 'approved' ? 'success' : detail.instance.status === 'rejected' ? 'danger' : detail.instance.status === 'running' ? 'primary' : 'info'">
              {{ t(`workflow.status.${detail.instance.status}`) }}
            </el-tag>
          </div>
          <div class="wf-drawer-meta">
            <span>{{ t('workflow.drawer.initiator') }}：{{ detail.instance.initiatorName || '-' }}</span>
            <span>{{ t('workflow.drawer.dept') }}：{{ detail.instance.initiatorDeptName || '-' }}</span>
            <span>{{ t('workflow.drawer.currentNode') }}：{{ detail.instance.currentNodeNames || '-' }}</span>
            <span>{{ t('workflow.drawer.startedAt') }}：{{ detail.instance.startedAt ? detail.instance.startedAt.replace('T', ' ').slice(0, 19) : '-' }}</span>
            <span v-if="detail.instance.finishedAt">{{ t('workflow.drawer.finishedAt') }}：{{ detail.instance.finishedAt.replace('T', ' ').slice(0, 19) }}</span>
            <span v-if="detail.instance.durationSec > 0">{{ t('workflow.drawer.duration') }}：{{ detail.instance.durationSec }}{{ t('workflow.drawer.seconds') }}</span>
          </div>
          <div v-if="detail.instance.summary" class="text-xs text-slate-500 mt-1">{{ detail.instance.summary }}</div>
        </div>

        <el-tabs v-model="activeTab">
          <el-tab-pane :label="t('workflow.drawer.form')" name="form">
            <DynamicForm
              v-if="detail.formSchema && detail.formSchema.length > 0"
              :model-value="detail.instance.formData || {}"
              :fields="detail.formSchema"
              :field-perms="readonlyPerms"
              approval-mode
            />
            <el-empty v-else :description="t('common.noData')" :image-size="50" />
          </el-tab-pane>

          <el-tab-pane :label="t('workflow.drawer.flow')" name="flow">
            <FlowCanvas
              :model-value="detail.graph"
              readonly
              height="460px"
              :matched-node-ids="activeNodeKeys"
            />
          </el-tab-pane>

          <el-tab-pane :label="t('workflow.drawer.timeline')" name="timeline">
            <el-empty v-if="detail.history.length === 0" :description="t('workflow.drawer.noHistory')" :image-size="50" />
            <el-timeline v-else class="pt-2">
              <el-timeline-item
                v-for="h in detail.history"
                :key="h.id"
                :type="actionType(h.action)"
                :timestamp="h.createdAt ? h.createdAt.replace('T', ' ').slice(0, 19) : ''"
              >
                <div class="flex items-center gap-2 flex-wrap">
                  <span class="font-medium text-slate-700">{{ actionLabel(h.action) }}</span>
                  <span v-if="h.nodeName" class="text-xs text-slate-500">{{ h.nodeName }}</span>
                  <span v-if="h.operatorName" class="text-xs text-slate-500">{{ h.operatorName }}</span>
                  <span v-if="h.targetInfo" class="text-xs text-slate-500">· {{ h.targetInfo }}</span>
                </div>
                <div v-if="h.comment" class="text-xs text-slate-600 mt-1 whitespace-pre-wrap">{{ h.comment }}</div>
              </el-timeline-item>
            </el-timeline>
          </el-tab-pane>

          <el-tab-pane :label="t('workflow.drawer.tasks')" name="tasks">
            <el-table :data="detail.tasks" size="small" border>
              <el-table-column :label="t('workflow.todo.nodeName')" prop="nodeName" min-width="120" />
              <el-table-column :label="t('workflow.todo.initiator')" prop="assigneeName" min-width="100" />
              <el-table-column :label="t('common.status')" width="100">
                <template #default="{ row }">
                  <el-tag size="small" :type="row.status === 'approved' ? 'success' : row.status === 'rejected' ? 'danger' : row.status === 'pending' ? 'warning' : 'info'">
                    {{ t(`workflow.status.${row.status}`) }}
                  </el-tag>
                </template>
              </el-table-column>
              <el-table-column :label="t('workflow.todo.comment')" prop="comment" min-width="140" show-overflow-tooltip />
              <el-table-column label="Time" min-width="150">
                <template #default="{ row }">{{ (row.handledAt || row.createdAt || '').replace('T', ' ').slice(0, 19) }}</template>
              </el-table-column>
            </el-table>
          </el-tab-pane>

          <el-tab-pane :label="t('workflow.drawer.ccs')" name="ccs">
            <el-empty v-if="detail.ccs.length === 0" :description="t('workflow.drawer.noCC')" :image-size="50" />
            <el-table v-else :data="detail.ccs" size="small" border>
              <el-table-column :label="t('workflow.todo.nodeName')" prop="nodeName" min-width="120" />
              <el-table-column label="User" prop="userName" min-width="100" />
              <el-table-column label="Time" min-width="150">
                <template #default="{ row }">{{ (row.createdAt || '').replace('T', ' ').slice(0, 19) }}</template>
              </el-table-column>
            </el-table>
          </el-tab-pane>

          <el-tab-pane v-if="detail.bizData" :label="t('workflow.drawer.bizData')" name="biz">
            <pre class="wf-biz-json">{{ JSON.stringify(detail.bizData, null, 2) }}</pre>
          </el-tab-pane>
        </el-tabs>
      </template>
    </div>

    <template #footer>
      <div v-if="detail" class="flex items-center justify-end gap-2 flex-wrap">
        <template v-if="myPendingTask">
          <el-button type="primary" @click="openApprove">{{ t('workflow.drawer.approve') }}</el-button>
          <el-button type="danger" plain @click="openReject">{{ t('workflow.drawer.reject') }}</el-button>
          <el-button @click="openTransfer">{{ t('workflow.drawer.transfer') }}</el-button>
          <el-button @click="openAddSign">{{ t('workflow.drawer.addSign') }}</el-button>
        </template>
        <template v-if="isInitiator && isRunning">
          <el-button v-if="hasPerm('workflow:instance:remind')" @click="onRemind">{{ t('workflow.drawer.remind') }}</el-button>
          <el-button v-if="hasPerm('workflow:instance:withdraw')" type="warning" plain @click="onWithdraw">{{ t('workflow.drawer.withdraw') }}</el-button>
        </template>
        <el-button v-if="isRunning && hasPerm('workflow:instance:terminate')" type="danger" @click="onTerminate">{{ t('workflow.drawer.terminate') }}</el-button>
        <el-button @click="close">{{ t('common.close') }}</el-button>
      </div>
    </template>

    <!-- 同意 -->
    <el-dialog v-model="approveVisible" :title="t('workflow.drawer.approve')" width="620px" append-to-body>
      <div v-if="editableFields.length > 0" class="mb-3">
        <div class="text-xs text-slate-500 mb-1">{{ t('workflow.drawer.editHint') }}</div>
        <DynamicForm
          v-model="editData"
          :fields="detail?.formSchema || []"
          :field-perms="currentNode?.fieldPerms || {}"
          approval-mode
        />
      </div>
      <el-form label-position="top">
        <el-form-item :label="t('workflow.todo.comment')">
          <el-input v-model="approveComment" type="textarea" :rows="3" :placeholder="t('workflow.todo.commentPlaceholder')" />
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="approveVisible = false">{{ t('common.cancel') }}</el-button>
        <el-button type="primary" @click="submitApprove">{{ t('common.confirm') }}</el-button>
      </template>
    </el-dialog>

    <!-- 驳回 -->
    <el-dialog v-model="rejectVisible" :title="t('workflow.drawer.reject')" width="520px" append-to-body>
      <el-form label-position="top">
        <el-form-item v-if="detail && detail.returnableNodes.length > 0" :label="t('workflow.todo.rejectTarget')">
          <el-select v-model="rejectForm.targetNodeKey" clearable class="w-full" :placeholder="t('workflow.todo.rejectTargetTip')">
            <el-option v-for="n in detail.returnableNodes" :key="n.nodeKey" :label="n.nodeName" :value="n.nodeKey" />
          </el-select>
        </el-form-item>
        <el-form-item :label="t('workflow.todo.comment')" required>
          <el-input v-model="rejectForm.comment" type="textarea" :rows="3" :placeholder="t('workflow.todo.rejectCommentPlaceholder')" />
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="rejectVisible = false">{{ t('common.cancel') }}</el-button>
        <el-button type="danger" @click="submitReject">{{ t('common.confirm') }}</el-button>
      </template>
    </el-dialog>

    <!-- 转办 -->
    <el-dialog v-model="transferVisible" :title="t('workflow.drawer.transfer')" width="480px" append-to-body>
      <el-form label-position="top">
        <el-form-item :label="t('workflow.todo.transferUser')" required>
          <el-select v-model="transferForm.targetUserId" filterable class="w-full">
            <el-option v-for="u in users" :key="u.id" :label="u.nickname || u.username" :value="u.id" />
          </el-select>
        </el-form-item>
        <el-form-item :label="t('workflow.todo.comment')">
          <el-input v-model="transferForm.comment" type="textarea" :rows="2" :placeholder="t('workflow.todo.commentPlaceholder')" />
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="transferVisible = false">{{ t('common.cancel') }}</el-button>
        <el-button type="primary" @click="submitTransfer">{{ t('common.confirm') }}</el-button>
      </template>
    </el-dialog>

    <!-- 加签 -->
    <el-dialog v-model="addSignVisible" :title="t('workflow.drawer.addSign')" width="520px" append-to-body>
      <el-form label-position="top">
        <el-form-item :label="t('workflow.todo.addSignMode')">
          <el-radio-group v-model="addSignForm.mode">
            <el-radio value="before">{{ t('workflow.todo.before') }}</el-radio>
            <el-radio value="after">{{ t('workflow.todo.after') }}</el-radio>
          </el-radio-group>
        </el-form-item>
        <el-form-item :label="t('workflow.todo.addSignUsers')" required>
          <el-select v-model="addSignForm.userIds" multiple filterable class="w-full">
            <el-option v-for="u in users" :key="u.id" :label="u.nickname || u.username" :value="u.id" />
          </el-select>
        </el-form-item>
        <el-form-item :label="t('workflow.todo.comment')">
          <el-input v-model="addSignForm.comment" type="textarea" :rows="2" :placeholder="t('workflow.todo.commentPlaceholder')" />
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="addSignVisible = false">{{ t('common.cancel') }}</el-button>
        <el-button type="primary" @click="submitAddSign">{{ t('common.confirm') }}</el-button>
      </template>
    </el-dialog>
  </el-drawer>
</template>

<style scoped>
.wf-drawer-head {
  border: 1px solid #e2e8f0;
  border-radius: 8px;
  background: #f8fafc;
  padding: 12px;
  margin-bottom: 10px;
}
.wf-drawer-meta {
  display: flex;
  flex-wrap: wrap;
  gap: 4px 16px;
  margin-top: 8px;
  font-size: 12px;
  color: #64748b;
}
.wf-biz-json {
  background: #0f172a;
  color: #e2e8f0;
  padding: 12px;
  border-radius: 8px;
  font-size: 12px;
  overflow: auto;
  max-height: 420px;
}
</style>
