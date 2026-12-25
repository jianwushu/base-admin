<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { onBeforeRouteLeave, useRoute, useRouter } from 'vue-router'
import { ElMessage, ElMessageBox } from 'element-plus'
import { ArrowLeft, CircleCheck, MagicStick, RefreshLeft, View } from '@element-plus/icons-vue'
import { useI18n } from 'vue-i18n'
import {
  createDraftVersion,
  getDefinition,
  getVersionGraph,
  listDeptOptions,
  listRoleOptions,
  listUserOptions,
  listVersions,
  publishVersion,
  rollbackVersion,
  saveVersionGraph,
  validateVersion,
  type DeptOption,
  type FormField,
  type GraphEdge,
  type GraphNode,
  type GraphNodeType,
  type RoleOption,
  type SimulateResult,
  type UserOption,
  type ValidationDTO,
  type WfDefinition,
  type WfDefinitionVersion,
  type WorkflowGraph,
} from '../api'
import ConditionEditor from '../components/ConditionEditor.vue'
import FlowCanvas from '../components/FlowCanvas.vue'
import FormDesigner from '../components/FormDesigner.vue'
import FormPreviewDialog from '../components/FormPreviewDialog.vue'
import NodePropertyPanel from '../components/NodePropertyPanel.vue'
import { createNode, findEdge, findNode, graphStats, nextNodeID, NODE_ACCENT } from '../utils/graph'
import { validateFormSchema } from '../utils/form'

const { t } = useI18n()
const route = useRoute()
const router = useRouter()

const defId = ref(String(route.query.id || ''))
const versionId = ref(String(route.query.versionId || ''))
const definition = ref<WfDefinition | null>(null)
const versions = ref<WfDefinitionVersion[]>([])
const currentVersion = ref<WfDefinitionVersion | null>(null)
const graph = ref<WorkflowGraph>({ nodes: [], edges: [] })
const formSchema = ref<FormField[]>([])
const activeTab = ref<'flow' | 'form'>('flow')

const loading = ref(false)
const saving = ref(false)
const publishing = ref(false)
const validating = ref(false)
const dirty = ref(false)

const selectedNodeId = ref('')
const selectedEdgeId = ref('')

const users = ref<UserOption[]>([])
const roles = ref<RoleOption[]>([])
const depts = ref<DeptOption[]>([])

const validation = ref<ValidationDTO | null>(null)
const validationOpen = ref(false)
const previewVisible = ref(false)
const simulateMatchedNodes = ref<string[]>([])
const simulateMatchedEdges = ref<string[]>([])

const publishVisible = ref(false)
const publishNote = ref('')

const canvasRef = ref<InstanceType<typeof FlowCanvas> | null>(null)

const PALETTE_GROUPS: { key: string; types: GraphNodeType[] }[] = [
  { key: 'approval', types: ['approve', 'cc'] },
  { key: 'gateway', types: ['exclusive_gw', 'parallel_fork', 'parallel_join'] },
]
const NODE_PREFIX: Record<string, string> = {
  approve: 'approve',
  cc: 'cc',
  exclusive_gw: 'gw',
  parallel_fork: 'fork',
  parallel_join: 'join',
}

const readonly = computed(() => !currentVersion.value || currentVersion.value.status === 'archived')
const isPublished = computed(() => currentVersion.value?.status === 'published')
const selectedNode = computed<GraphNode | null>(() => (selectedNodeId.value ? findNode(graph.value, selectedNodeId.value) || null : null))
const selectedEdge = computed<GraphEdge | null>(() => (selectedEdgeId.value ? findEdge(graph.value, selectedEdgeId.value) || null : null))
const issueCount = computed(() => validation.value?.issues?.length || 0)
const stats = computed(() => graphStats(graph.value, formSchema.value))
const versionTagType = computed(() => {
  const s = currentVersion.value?.status
  if (s === 'published') return 'success'
  if (s === 'archived') return 'info'
  return 'warning'
})
const edgeFromName = computed(() => (selectedEdge.value ? nodeName(selectedEdge.value.from) : ''))
const edgeToName = computed(() => (selectedEdge.value ? nodeName(selectedEdge.value.to) : ''))

const errorNodeKeys = computed(() => validation.value?.errorNodeKeys || [])
const errorEdgeKeys = computed(() => validation.value?.errorEdgeKeys || [])

function nodeName(id: string): string {
  const n = findNode(graph.value, id)
  return n ? n.name || n.id : id
}

function cloneGraph(g: WorkflowGraph | undefined): WorkflowGraph {
  const nodes = (g?.nodes || []).map((n) => ({ ...n, approverIds: [...(n.approverIds || [])], fieldPerms: { ...(n.fieldPerms || {}) } }))
  const edges = (g?.edges || []).map((e) => ({ ...e, condition: e.condition ? JSON.parse(JSON.stringify(e.condition)) : undefined }))
  return { nodes, edges }
}

function setGraph(next: WorkflowGraph) {
  graph.value = cloneGraph(next)
  dirty.value = true
}

function onCanvasUpdate(next: WorkflowGraph) {
  if (readonly.value) return
  setGraph(next)
}

async function loadVersion(id: string) {
  const data = await getVersionGraph(id)
  definition.value = data.definition
  currentVersion.value = data.version
  versionId.value = data.version.id
  graph.value = cloneGraph(data.version.graph)
  formSchema.value = JSON.parse(JSON.stringify(data.version.formSchema || []))
  selectedNodeId.value = ''
  selectedEdgeId.value = ''
  validation.value = null
  validationOpen.value = false
  simulateMatchedNodes.value = []
  simulateMatchedEdges.value = []
  dirty.value = false
}

async function loadAll() {
  if (!defId.value) return
  loading.value = true
  try {
    definition.value = await getDefinition(defId.value)
    versions.value = await listVersions(defId.value)
    let target = versionId.value
    if (!target || !versions.value.some((v) => v.id === target)) {
      const latest = versions.value[0]
      target = latest?.id || ''
    }
    if (target) {
      await loadVersion(target)
    }
  } finally {
    loading.value = false
  }
}

async function save(silent = false): Promise<boolean> {
  if (!currentVersion.value || readonly.value) return false
  const schemaErr = validateFormSchema(formSchema.value)
  if (schemaErr) {
    activeTab.value = 'form'
    ElMessage.warning(t(`workflow.form.err_${schemaErr.code}`, { label: schemaErr.label || schemaErr.key }))
    return false
  }
  saving.value = true
  const wasPublished = currentVersion.value.status === 'published'
  try {
    const data = await saveVersionGraph(currentVersion.value.id, { graph: graph.value, formSchema: formSchema.value })
    currentVersion.value = data.version
    graph.value = cloneGraph(data.version.graph)
    formSchema.value = JSON.parse(JSON.stringify(data.version.formSchema || []))
    dirty.value = false
    versions.value = await listVersions(defId.value)
    if (!silent) ElMessage.success(wasPublished ? t('workflow.design.publishedSaved') : t('workflow.design.saved'))
    return true
  } finally {
    saving.value = false
  }
}

async function ensureSaved(): Promise<boolean> {
  if (!currentVersion.value || readonly.value) return !readonly.value
  if (!dirty.value) return true
  return save(true)
}

async function ensurePreviewVersion(): Promise<string | null> {
  if (!currentVersion.value) return null
  if (!readonly.value && dirty.value) {
    const ok = await save(true)
    if (!ok) return null
  }
  return currentVersion.value?.id || null
}

async function onValidate() {
  if (!currentVersion.value) return
  validating.value = true
  try {
    if (!(await ensureSaved())) {
      validationOpen.value = true
      return
    }
    validation.value = await validateVersion(currentVersion.value.id)
    validationOpen.value = true
    if (validation.value.valid) {
      ElMessage.success(t('workflow.design.validated'))
    } else {
      ElMessage.warning(t('workflow.design.validateFailed'))
    }
  } finally {
    validating.value = false
  }
}

function onIssueClick(nodeKey?: string, edgeKey?: string) {
  activeTab.value = 'flow'
  validationOpen.value = false
  if (nodeKey) {
    selectedEdgeId.value = ''
    selectedNodeId.value = nodeKey
    nextTick(() => canvasRef.value?.focusNode(nodeKey))
  } else if (edgeKey) {
    selectedNodeId.value = ''
    selectedEdgeId.value = edgeKey
  }
}

async function onPublishClick() {
  if (!currentVersion.value) return
  if (!(await ensureSaved())) return
  validation.value = await validateVersion(currentVersion.value.id)
  if (!validation.value.valid) {
    validationOpen.value = true
    ElMessage.warning(t('workflow.design.validateFailed'))
    return
  }
  publishNote.value = ''
  publishVisible.value = true
}

async function submitPublish() {
  if (!currentVersion.value) return
  publishing.value = true
  try {
    await publishVersion(currentVersion.value.id, publishNote.value)
    ElMessage.success(t('workflow.design.publishedMsg'))
    publishVisible.value = false
    await loadAll()
  } finally {
    publishing.value = false
  }
}

async function onNewDraft() {
  if (!defId.value) return
  const ver = await createDraftVersion(defId.value)
  ElMessage.success(t('workflow.design.draftCreated'))
  versions.value = await listVersions(defId.value)
  await loadVersion(ver.id)
  router.replace({ path: '/workflow/definitions/design', query: { id: defId.value, versionId: ver.id } })
}

async function onRollback() {
  if (!currentVersion.value || currentVersion.value.status !== 'archived') return
  try {
    await ElMessageBox.confirm(t('workflow.design.rollbackConfirm'), t('common.tip'), { type: 'warning' })
  } catch {
    return
  }
  const targetId = currentVersion.value.id
  await rollbackVersion(targetId)
  ElMessage.success(t('workflow.design.rolledBack'))
  await loadAll()
}

function addNode(type: GraphNodeType, pos?: { x: number; y: number }) {
  if (readonly.value) return
  const id = nextNodeID(graph.value, NODE_PREFIX[type] || type)
  const count = graph.value.nodes.length
  const x = pos?.x ?? 120 + (count % 5) * 40
  const y = pos?.y ?? 120 + (count % 7) * 46
  const node = createNode(type, id, x, y)
  node.name = t(`workflow.nodeType.${type}`)
  graph.value = { nodes: [...graph.value.nodes, node], edges: [...graph.value.edges] }
  dirty.value = true
  selectedNodeId.value = id
  selectedEdgeId.value = ''
}

function onCanvasAddNode(type: GraphNodeType, pos: { x: number; y: number }) {
  addNode(type, pos)
}

function onPaletteDrag(e: DragEvent, type: GraphNodeType) {
  if (readonly.value) return
  if (e.dataTransfer) {
    e.dataTransfer.effectAllowed = 'copy'
    e.dataTransfer.setData('application/wf-node', type)
    e.dataTransfer.setData('text/plain', type)
  }
}

function patchSelectedNode(node: GraphNode) {
  if (readonly.value) return
  graph.value = { nodes: graph.value.nodes.map((n) => (n.id === node.id ? node : n)), edges: graph.value.edges }
  dirty.value = true
}

function deleteSelectedNode() {
  if (!selectedNode.value || readonly.value) return
  const id = selectedNode.value.id
  graph.value = {
    nodes: graph.value.nodes.filter((n) => n.id !== id),
    edges: graph.value.edges.filter((e) => e.from !== id && e.to !== id),
  }
  selectedNodeId.value = ''
  dirty.value = true
}

function patchSelectedEdge(p: Partial<GraphEdge>) {
  if (!selectedEdge.value || readonly.value) return
  const id = selectedEdge.value.id
  graph.value = { nodes: graph.value.nodes, edges: graph.value.edges.map((e) => (e.id === id ? { ...e, ...p } : e)) }
  dirty.value = true
}

function deleteSelectedEdge() {
  if (!selectedEdge.value || readonly.value) return
  const id = selectedEdge.value.id
  graph.value = { nodes: graph.value.nodes, edges: graph.value.edges.filter((e) => e.id !== id) }
  selectedEdgeId.value = ''
  dirty.value = true
}

function onNodeSelect(id: string) {
  selectedEdgeId.value = ''
  selectedNodeId.value = id
}

function onEdgeSelect(id: string) {
  selectedNodeId.value = ''
  selectedEdgeId.value = id
}

function clearSelect() {
  selectedNodeId.value = ''
  selectedEdgeId.value = ''
}

function autoLayout() {
  if (readonly.value) return
  canvasRef.value?.autoLayout()
}

function onSimulateResult(res: SimulateResult | null) {
  simulateMatchedNodes.value = res?.matchedNodeIds || []
  simulateMatchedEdges.value = res?.matchedEdges || []
}

function openPreview() {
  previewVisible.value = true
}

function onPreviewFocusNode(nodeId: string) {
  previewVisible.value = false
  activeTab.value = 'flow'
  selectedEdgeId.value = ''
  selectedNodeId.value = nodeId
  nextTick(() => canvasRef.value?.focusNode(nodeId))
}

async function confirmDiscard(): Promise<boolean> {
  if (!dirty.value || readonly.value) return true
  try {
    await ElMessageBox.confirm(t('workflow.design.leaveConfirm'), t('common.tip'), { type: 'warning' })
    return true
  } catch {
    return false
  }
}

async function switchVersion(id: string) {
  if (!id || id === versionId.value) return
  if (!(await confirmDiscard())) return
  versionId.value = id
  router.replace({ path: '/workflow/definitions/design', query: { id: defId.value, versionId: id } })
  await loadVersion(id)
}

function backToList() {
  router.push('/workflow/definitions')
}

function onBeforeUnload(e: BeforeUnloadEvent) {
  if (dirty.value && !readonly.value) {
    e.preventDefault()
    e.returnValue = ''
  }
}

onBeforeRouteLeave(async () => {
  if (!dirty.value || readonly.value) return true
  try {
    await ElMessageBox.confirm(t('workflow.design.leaveConfirm'), t('common.tip'), { type: 'warning' })
    return true
  } catch {
    return false
  }
})

watch(
  () => route.query,
  (q) => {
    const qid = String(q.id || '')
    const qvid = String(q.versionId || '')
    if (qid && qid !== defId.value) {
      defId.value = qid
      versionId.value = qvid
      loadAll()
    } else if (qvid && qvid !== versionId.value) {
      switchVersion(qvid)
    }
  },
)

onMounted(async () => {
  window.addEventListener('beforeunload', onBeforeUnload)
  await loadAll()
  const [u, r, d] = await Promise.all([
    listUserOptions().catch(() => []),
    listRoleOptions().catch(() => []),
    listDeptOptions().catch(() => []),
  ])
  users.value = u || []
  roles.value = r || []
  depts.value = d || []
})

onBeforeUnmount(() => {
  window.removeEventListener('beforeunload', onBeforeUnload)
})
</script>

<template>
  <div class="wf-design-page" v-loading="loading">
    <div class="wf-design-head">
      <div class="wf-head-left">
        <el-tooltip :content="t('workflow.design.back')" placement="bottom">
          <el-button :icon="ArrowLeft" circle size="small" @click="backToList" />
        </el-tooltip>
        <span class="wf-head-title">{{ definition?.name || t('workflow.design.title') }}</span>
        <span v-if="definition" class="wf-head-code">{{ definition.code }}</span>
        <el-select
          v-if="versions.length > 0"
          :model-value="versionId"
          size="small"
          class="wf-version-select"
          @update:model-value="switchVersion"
        >
          <el-option
            v-for="v in versions"
            :key="v.id"
            :label="`v${v.version} · ${t(`workflow.definitions.${v.status}`)}`"
            :value="v.id"
          />
          <template v-if="currentVersion && currentVersion.status !== 'draft'" #footer>
            <el-button link type="primary" size="small" @click="onNewDraft">{{ t('workflow.design.publishNew') }}</el-button>
          </template>
        </el-select>
        <span v-if="dirty && !readonly" class="wf-dirty"><i class="wf-dirty-dot" />{{ t('workflow.design.unsaved') }}</span>
        <el-tooltip v-if="readonly" :content="t('workflow.design.readonlyTip')" placement="bottom">
          <el-tag size="small" type="info" effect="plain">{{ t('workflow.design.readonly') }}</el-tag>
        </el-tooltip>
        <el-tooltip v-else-if="isPublished" :content="t('workflow.design.publishedEditTip')" placement="bottom">
          <el-tag size="small" type="success" effect="plain">{{ t('workflow.design.publishedEditable') }}</el-tag>
        </el-tooltip>
      </div>
      <div class="wf-head-right">
        <el-button size="small" :icon="MagicStick" :disabled="readonly" @click="autoLayout">{{ t('workflow.design.autoLayout') }}</el-button>
        <el-popover v-model:visible="validationOpen" placement="bottom-end" :width="380" trigger="click">
          <template #reference>
            <el-button size="small" :icon="CircleCheck" :loading="validating" :disabled="!currentVersion" @click="onValidate">
              {{ t('workflow.design.validate') }}
              <span v-if="validation && !validation.valid" class="wf-issue-badge">{{ issueCount }}</span>
            </el-button>
          </template>
          <div class="wf-validate-panel">
            <div class="wf-validate-title">{{ t('workflow.design.validateResult') }}</div>
            <div v-if="!validation" class="wf-validate-empty">{{ t('workflow.design.notValidated') }}</div>
            <div v-else-if="validation.valid" class="wf-validate-ok">
              <el-icon><CircleCheck /></el-icon>{{ t('workflow.design.validated') }}
            </div>
            <template v-else>
              <div v-for="(it, idx) in validation.issues" :key="idx" class="wf-validate-item">
                <el-link type="danger" underline="never" @click="onIssueClick(it.nodeKey, it.edgeKey)">{{ it.message }}</el-link>
              </div>
            </template>
          </div>
        </el-popover>
        <el-button size="small" :icon="View" :disabled="!currentVersion" @click="openPreview">{{ t('workflow.design.preview') }}</el-button>
        <el-button v-if="!readonly" size="small" :loading="saving" :disabled="!dirty" @click="save()">
          {{ isPublished ? t('workflow.design.savePublished') : t('workflow.design.save') }}
        </el-button>
        <el-button v-if="!readonly && currentVersion?.status === 'draft'" size="small" type="primary" :loading="publishing" @click="onPublishClick">{{ t('workflow.design.publish') }}</el-button>
        <el-button
          v-if="currentVersion?.status === 'archived'"
          v-perm="'workflow:definition:publish'"
          size="small"
          type="primary"
          :icon="RefreshLeft"
          @click="onRollback"
        >
          {{ t('workflow.design.rollback') }}
        </el-button>
      </div>
    </div>

    <el-tabs v-model="activeTab" class="wf-design-tabs">
      <el-tab-pane :label="t('workflow.design.flow')" name="flow">
        <div class="wf-design-body">
          <aside class="wf-design-palette">
            <div class="wf-panel-title">{{ t('workflow.design.palette') }}</div>
            <template v-for="grp in PALETTE_GROUPS" :key="grp.key">
              <div class="wf-pal-group-title">{{ t(`workflow.design.palGroup_${grp.key}`) }}</div>
              <button
                v-for="nt in grp.types"
                :key="nt"
                type="button"
                class="wf-pal-item"
                :disabled="readonly"
                :draggable="!readonly"
                @dragstart="onPaletteDrag($event, nt)"
                @click="addNode(nt)"
              >
                <span class="wf-pal-dot" :style="{ background: NODE_ACCENT[nt] }" />
                <span class="wf-pal-name">{{ t(`workflow.nodeType.${nt}`) }}</span>
                <span class="wf-pal-plus">+</span>
              </button>
            </template>
            <div class="wf-pal-tip">{{ t('workflow.design.connectTip') }}</div>
          </aside>

          <div class="wf-design-canvas">
            <FlowCanvas
              ref="canvasRef"
              :model-value="graph"
              :readonly="readonly"
              :selected-node-id="selectedNodeId"
              :selected-edge-id="selectedEdgeId"
              :error-node-keys="errorNodeKeys"
              :error-edge-keys="errorEdgeKeys"
              :matched-node-ids="simulateMatchedNodes"
              :matched-edges="simulateMatchedEdges"
              :users="users"
              :roles="roles"
              :depts="depts"
              height="100%"
              @update:model-value="onCanvasUpdate"
              @select-node="onNodeSelect"
              @select-edge="onEdgeSelect"
              @clear-select="clearSelect"
              @add-node="onCanvasAddNode"
            />
          </div>

          <aside class="wf-design-prop">
            <NodePropertyPanel
              v-if="selectedNode"
              :node="selectedNode"
              :form-schema="formSchema"
              :users="users"
              :roles="roles"
              :depts="depts"
              :readonly="readonly"
              @update:node="patchSelectedNode"
              @delete="deleteSelectedNode"
            />
            <template v-else-if="selectedEdge">
              <div class="wf-panel-title">{{ t('workflow.design.selectEdge') }}</div>
              <div class="wf-edge-summary">
                <span class="wf-edge-node">{{ edgeFromName }}</span>
                <span class="wf-edge-arrow">→</span>
                <span class="wf-edge-node">{{ edgeToName }}</span>
              </div>
              <el-form label-position="top" size="small">
                <el-form-item :label="t('workflow.design.label')">
                  <el-input :model-value="selectedEdge.label || ''" :disabled="readonly" @update:model-value="(v: string) => patchSelectedEdge({ label: v })" />
                </el-form-item>
                <el-form-item :label="t('workflow.design.priority')">
                  <el-input-number :model-value="selectedEdge.priority ?? 1" :min="0" :max="999" :disabled="readonly" @update:model-value="(v: any) => patchSelectedEdge({ priority: Number(v) || 0 })" />
                </el-form-item>
                <el-form-item>
                  <el-checkbox :model-value="!!selectedEdge.isDefault" :disabled="readonly" @update:model-value="(v: any) => patchSelectedEdge({ isDefault: !!v })">
                    {{ t('workflow.design.defaultBranch') }}
                  </el-checkbox>
                </el-form-item>
                <el-form-item :label="t('workflow.design.condition')">
                  <ConditionEditor
                    :model-value="selectedEdge.condition"
                    :fields="formSchema"
                    @update:model-value="(v: any) => patchSelectedEdge({ condition: v })"
                  />
                </el-form-item>
                <el-button v-if="!readonly" type="danger" plain size="small" @click="deleteSelectedEdge">{{ t('workflow.design.deleteEdge') }}</el-button>
              </el-form>
            </template>
            <template v-else>
              <div class="wf-panel-title">{{ t('workflow.design.overview') }}</div>
              <div class="wf-stat-grid">
                <div class="wf-stat">
                  <div class="wf-stat-num">{{ stats.nodes }}</div>
                  <div class="wf-stat-label">{{ t('workflow.design.statNodes') }}</div>
                </div>
                <div class="wf-stat">
                  <div class="wf-stat-num">{{ stats.approves }}</div>
                  <div class="wf-stat-label">{{ t('workflow.design.statApproves') }}</div>
                </div>
                <div class="wf-stat">
                  <div class="wf-stat-num">{{ stats.branches }}</div>
                  <div class="wf-stat-label">{{ t('workflow.design.statBranches') }}</div>
                </div>
                <div class="wf-stat">
                  <div class="wf-stat-num">{{ stats.fields }}</div>
                  <div class="wf-stat-label">{{ t('workflow.design.statFields') }}</div>
                </div>
              </div>
              <div class="wf-overview-list">
                <div class="wf-overview-row">
                  <span>{{ t('workflow.design.versionStatus') }}</span>
                  <el-tag size="small" :type="versionTagType" effect="plain">
                    {{ currentVersion ? t(`workflow.definitions.${currentVersion.status}`) : '-' }}
                  </el-tag>
                </div>
                <div class="wf-overview-row">
                  <span>{{ t('workflow.design.validationStatus') }}</span>
                  <el-tag v-if="validation" size="small" :type="validation.valid ? 'success' : 'danger'" effect="plain">
                    {{ validation.valid ? t('workflow.design.validated') : t('workflow.design.issueCount', { count: issueCount }) }}
                  </el-tag>
                  <span v-else class="wf-overview-muted">{{ t('workflow.design.notValidated') }}</span>
                </div>
              </div>
              <div class="wf-overview-tip">{{ t('workflow.design.overviewTip') }}</div>
            </template>
          </aside>
        </div>
      </el-tab-pane>

      <el-tab-pane :label="t('workflow.design.formDesigner')" name="form">
        <div class="wf-design-form">
          <FormDesigner
            v-model="formSchema"
            :readonly="readonly"
            :nodes="graph.nodes"
            :users="users"
            :depts="depts"
            :title="definition?.name || ''"
            @update:model-value="dirty = true"
          />
        </div>
      </el-tab-pane>
    </el-tabs>

    <FormPreviewDialog
      v-model="previewVisible"
      :def-name="definition?.name || ''"
      :fields="formSchema"
      :nodes="graph.nodes"
      :users="users"
      :depts="depts"
      :version-id="versionId"
      :ensure-saved="ensurePreviewVersion"
      @result="onSimulateResult"
      @focus-node="onPreviewFocusNode"
    />

    <el-dialog v-model="publishVisible" :title="t('workflow.design.publishTitle')" width="480px">
      <el-form label-position="top">
        <el-form-item :label="t('workflow.design.publishNote')">
          <el-input v-model="publishNote" type="textarea" :rows="3" maxlength="256" :placeholder="t('workflow.design.publishNotePlaceholder')" />
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="publishVisible = false">{{ t('common.cancel') }}</el-button>
        <el-button type="primary" :loading="publishing" @click="submitPublish">{{ t('common.confirm') }}</el-button>
      </template>
    </el-dialog>
  </div>
</template>

<style scoped>
.wf-design-page {
  height: 100%;
  display: flex;
  flex-direction: column;
  padding: 10px 14px;
  box-sizing: border-box;
  overflow: hidden;
}
.wf-design-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  flex-wrap: wrap;
  margin-bottom: 6px;
}
.wf-head-left,
.wf-head-right {
  display: flex;
  align-items: center;
  gap: 8px;
  flex-wrap: wrap;
}
.wf-head-title {
  font-size: 15px;
  font-weight: 600;
  color: #1e293b;
}
.wf-head-code {
  font-size: 11px;
  color: #64748b;
  background: #f1f5f9;
  border-radius: 4px;
  padding: 1px 6px;
  font-family: ui-monospace, SFMono-Regular, Menlo, monospace;
}
.wf-version-select {
  width: 170px;
}
.wf-dirty {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  font-size: 12px;
  color: #d97706;
}
.wf-dirty-dot {
  width: 6px;
  height: 6px;
  border-radius: 50%;
  background: #f59e0b;
}
.wf-issue-badge {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  min-width: 16px;
  height: 16px;
  padding: 0 4px;
  margin-left: 4px;
  border-radius: 8px;
  background: #dc2626;
  color: #fff;
  font-size: 11px;
  line-height: 1;
}
.wf-validate-panel {
  display: flex;
  flex-direction: column;
  gap: 6px;
}
.wf-validate-title {
  font-size: 13px;
  font-weight: 600;
  color: #334155;
}
.wf-validate-empty {
  font-size: 12px;
  color: #94a3b8;
}
.wf-validate-ok {
  display: flex;
  align-items: center;
  gap: 4px;
  font-size: 13px;
  color: #16a34a;
}
.wf-validate-item {
  font-size: 12px;
  line-height: 1.5;
}
.wf-design-tabs {
  flex: 1;
  min-height: 0;
  display: flex;
  flex-direction: column;
}
.wf-design-tabs :deep(.el-tabs__header) {
  margin-bottom: 8px;
}
.wf-design-tabs :deep(.el-tabs__content) {
  flex: 1;
  min-height: 0;
}
.wf-design-tabs :deep(.el-tab-pane) {
  height: 100%;
}
.wf-design-body {
  display: flex;
  gap: 10px;
  height: 100%;
  min-height: 0;
}
.wf-design-palette {
  width: 156px;
  flex-shrink: 0;
  border: 1px solid #e2e8f0;
  border-radius: 8px;
  background: #fff;
  padding: 10px;
  overflow-y: auto;
  overflow-x: hidden;
  display: flex;
  flex-direction: column;
  gap: 4px;
}
.wf-panel-title {
  font-size: 12px;
  font-weight: 600;
  color: #475569;
  margin-bottom: 2px;
}
.wf-pal-group-title {
  font-size: 11px;
  color: #94a3b8;
  margin-top: 4px;
}
.wf-pal-item {
  display: flex;
  align-items: center;
  gap: 6px;
  width: 100%;
  padding: 6px 8px;
  border: 1px solid #e2e8f0;
  border-radius: 6px;
  background: #fff;
  font-size: 12px;
  color: #334155;
  cursor: pointer;
  transition: border-color 0.15s, background 0.15s;
}
.wf-pal-item:hover:not(:disabled) {
  border-color: #93c5fd;
  background: #f8fafc;
}
.wf-pal-item:disabled {
  cursor: not-allowed;
  opacity: 0.55;
}
.wf-pal-dot {
  width: 8px;
  height: 8px;
  border-radius: 2px;
  flex-shrink: 0;
}
.wf-pal-name {
  flex: 1;
  text-align: left;
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}
.wf-pal-plus {
  color: #94a3b8;
  font-size: 13px;
  line-height: 1;
}
.wf-pal-tip {
  margin-top: 8px;
  padding-top: 8px;
  border-top: 1px dashed #e2e8f0;
  font-size: 11px;
  color: #94a3b8;
  line-height: 1.5;
}
.wf-design-canvas {
  flex: 1;
  min-width: 0;
  min-height: 0;
}
.wf-design-prop {
  width: 320px;
  flex-shrink: 0;
  border: 1px solid #e2e8f0;
  border-radius: 8px;
  background: #fff;
  padding: 10px;
  overflow: auto;
}
.wf-edge-summary {
  display: flex;
  align-items: center;
  gap: 6px;
  margin-bottom: 12px;
  padding: 8px;
  background: #f8fafc;
  border-radius: 6px;
  font-size: 12px;
  color: #334155;
}
.wf-edge-node {
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  font-weight: 500;
}
.wf-edge-arrow {
  color: #94a3b8;
  flex-shrink: 0;
}
.wf-stat-grid {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 8px;
  margin-top: 8px;
}
.wf-stat {
  background: #f8fafc;
  border-radius: 7px;
  padding: 10px;
}
.wf-stat-num {
  font-size: 20px;
  font-weight: 600;
  color: #1e293b;
  line-height: 1.2;
}
.wf-stat-label {
  font-size: 11px;
  color: #64748b;
  margin-top: 2px;
}
.wf-overview-list {
  margin-top: 12px;
  display: flex;
  flex-direction: column;
  gap: 8px;
}
.wf-overview-row {
  display: flex;
  align-items: center;
  justify-content: space-between;
  font-size: 12px;
  color: #475569;
}
.wf-overview-muted {
  color: #94a3b8;
}
.wf-overview-tip {
  margin-top: 14px;
  padding: 8px 10px;
  border-radius: 6px;
  background: #f8fafc;
  font-size: 12px;
  color: #64748b;
  line-height: 1.6;
}
.wf-design-form {
  height: 100%;
  min-height: 0;
  overflow: hidden;
}
</style>
