<script setup lang="ts">
import { computed, nextTick, ref, watch, type Component } from 'vue'
import { useI18n } from 'vue-i18n'
import { Handle, MarkerType, Position, VueFlow, useVueFlow, type Connection, type Edge, type Node } from '@vue-flow/core'
import { Background } from '@vue-flow/background'
import { Controls } from '@vue-flow/controls'
import { MiniMap } from '@vue-flow/minimap'
import { Connection as ConnectionIcon, Flag, Promotion, Share, Switch, User, VideoPlay } from '@element-plus/icons-vue'
import '@vue-flow/core/dist/style.css'
import '@vue-flow/core/dist/theme-default.css'
import '@vue-flow/controls/dist/style.css'
import '@vue-flow/minimap/dist/style.css'
import type { DeptOption, GraphNode, GraphNodeType, RoleOption, UserOption, WorkflowGraph } from '../api'
import { NODE_ACCENT, autoLayoutGraph, countConditions, createEdge, nodeSize, nodeBrief } from '../utils/graph'

const props = withDefaults(defineProps<{
  modelValue: WorkflowGraph
  readonly?: boolean
  selectedNodeId?: string
  selectedEdgeId?: string
  errorNodeKeys?: string[]
  errorEdgeKeys?: string[]
  matchedNodeIds?: string[]
  matchedEdges?: string[]
  users?: UserOption[]
  roles?: RoleOption[]
  depts?: DeptOption[]
  height?: string
}>(), {
  readonly: false,
  selectedNodeId: '',
  selectedEdgeId: '',
  errorNodeKeys: () => [],
  errorEdgeKeys: () => [],
  matchedNodeIds: () => [],
  matchedEdges: () => [],
  users: () => [],
  roles: () => [],
  depts: () => [],
  height: '100%',
})

const emit = defineEmits<{
  (e: 'update:modelValue', v: WorkflowGraph): void
  (e: 'select-node', id: string): void
  (e: 'select-edge', id: string): void
  (e: 'clear-select'): void
  (e: 'add-node', type: GraphNodeType, pos: { x: number; y: number }): void
}>()

const { t } = useI18n()
const { fitView, screenToFlowCoordinate } = useVueFlow()

const showMinimap = ref(true)

const nodes = computed<Node[]>(() => {
  return (props.modelValue.nodes || []).map((n) => ({
    id: n.id,
    type: 'wf',
    position: { x: Number(n.x ?? 0), y: Number(n.y ?? 0) },
    draggable: !props.readonly,
    connectable: !props.readonly,
    selected: n.id === props.selectedNodeId,
    data: { node: n },
    class: nodeClass(n),
  }))
})

const edges = computed<Edge[]>(() => {
  return (props.modelValue.edges || []).map((e) => ({
    id: e.id,
    source: e.from,
    target: e.to,
    type: 'smoothstep',
    label: edgeLabel(e.label, e.isDefault, e.condition),
    animated: false,
    selectable: true,
    selected: e.id === props.selectedEdgeId,
    markerEnd: MarkerType.ArrowClosed,
    style: {
      stroke: props.matchedEdges.includes(e.id) ? '#16a34a' : props.errorEdgeKeys.includes(e.id) ? '#dc2626' : '#94a3b8',
      strokeWidth: props.matchedEdges.includes(e.id) ? 2.5 : 1.6,
    },
    labelStyle: { fill: '#475569', fontSize: '11px' },
    labelBgStyle: { fill: '#ffffff', stroke: '#e2e8f0' },
    labelBgPadding: [6, 3] as [number, number],
    labelBgBorderRadius: 4,
    class: e.id === props.selectedEdgeId ? 'wf-edge-selected' : '',
  }))
})

function edgeLabel(label?: string, isDefault?: boolean, condition?: any): string {
  if (label) return label
  if (isDefault) return t('workflow.design.defaultBranch')
  if (countConditions(condition) > 0) return t('workflow.design.condition')
  return ''
}

function nodeClass(n: GraphNode): string {
  const cls = ['wf-node']
  if (n.id === props.selectedNodeId) cls.push('is-selected')
  if (props.errorNodeKeys.includes(n.id)) cls.push('is-error')
  if (props.matchedNodeIds.includes(n.id)) cls.push('is-matched')
  return cls.join(' ')
}

function nodeStyle(n: GraphNode): Record<string, string> {
  const size = nodeSize(n.type)
  return { width: `${size.width}px`, height: `${size.height}px` }
}

function nodeAccent(n: GraphNode): string {
  return NODE_ACCENT[n.type] || '#64748b'
}

function nodeIcon(type: GraphNodeType): Component {
  switch (type) {
    case 'start':
      return VideoPlay
    case 'end':
      return Flag
    case 'cc':
      return Promotion
    case 'exclusive_gw':
      return Switch
    case 'parallel_fork':
      return Share
    case 'parallel_join':
      return ConnectionIcon
    default:
      return User
  }
}

function isPill(type: GraphNodeType): boolean {
  return type === 'start' || type === 'end'
}

function isCompact(type: GraphNodeType): boolean {
  return type === 'exclusive_gw' || type === 'parallel_fork' || type === 'parallel_join'
}

function approverNames(n: GraphNode): string[] {
  const ids = n.approverIds || []
  if (!ids.length) return []
  const pool = n.approverType === 'role'
    ? props.roles.map((r) => ({ id: r.id, name: r.name }))
    : n.approverType === 'dept_leader' || n.approverType === 'multi_dept_leader'
      ? props.depts.map((d) => ({ id: d.id, name: d.name }))
      : props.users.map((u) => ({ id: u.id, name: u.nickname || u.username }))
  return ids.map((id) => pool.find((p) => p.id === id)?.name || id)
}

function approverText(n: GraphNode): string {
  const type = n.approverType || 'user'
  const names = approverNames(n)
  if (names.length > 0) {
    const shown = names.slice(0, 2).join('、')
    return names.length > 2 ? `${shown} +${names.length - 2}` : shown
  }
  if (type === 'form_field' && n.approverField) return n.approverField
  if (type === 'custom_resolver' && n.resolverKey) return n.resolverKey
  const base = t(`workflow.approverType.${type}`)
  if ((type === 'dept_leader' || type === 'multi_dept_leader') && (n.leaderLevel ?? 1) > 1) {
    return `${base} L${n.leaderLevel}`
  }
  return base
}

function nodeSubtitle(n: GraphNode): string {
  if (n.type === 'approve' || n.type === 'cc') {
    const parts: string[] = [approverText(n)]
    if (n.type === 'approve' && n.multiMode) parts.push(t(`workflow.mode.${n.multiMode}`))
    return parts.filter(Boolean).join(' · ') || nodeBrief(n)
  }
  if (n.type === 'exclusive_gw') {
    const count = (props.modelValue.edges || []).filter((e) => e.from === n.id).length
    return count > 0 ? t('workflow.design.branchCount', { count }) : ''
  }
  return ''
}

function onConnect(conn: Connection) {
  if (props.readonly) return
  if (!conn.source || !conn.target || conn.source === conn.target) return
  const g = props.modelValue
  const exists = (g.edges || []).some((e) => e.from === conn.source && e.to === conn.target)
  if (exists) return
  const edge = createEdge(g, conn.source, conn.target)
  emit('update:modelValue', { nodes: g.nodes, edges: [...(g.edges || []), edge] })
}

function onNodeDragStop(payload: any) {
  if (props.readonly) return
  const node = payload?.node ?? payload
  if (!node?.id) return
  const g = props.modelValue
  const nextNodes = (g.nodes || []).map((n) =>
    n.id === node.id
      ? { ...n, x: Math.round(node.position?.x ?? n.x ?? 0), y: Math.round(node.position?.y ?? n.y ?? 0) }
      : n,
  )
  emit('update:modelValue', { nodes: nextNodes, edges: g.edges || [] })
}

function onNodeClick(payload: any) {
  const id = payload?.node?.id
  if (id) emit('select-node', id)
}

function onEdgeClick(payload: any) {
  const id = payload?.edge?.id
  if (id) emit('select-edge', id)
}

function onPaneClick() {
  emit('clear-select')
}

function autoLayout() {
  const laid = autoLayoutGraph(props.modelValue)
  emit('update:modelValue', laid)
  refit(0.2)
}

function refit(padding = 0.2) {
  nextTick(() => {
    setTimeout(() => {
      try {
        fitView({ padding, duration: 250 })
      } catch {
        // 画布尚未就绪时忽略
      }
    }, 80)
  })
}

function focusNode(id: string) {
  try {
    fitView({ nodes: [id], padding: 0.6, duration: 300, maxZoom: 1.25 })
  } catch {
    // 节点不存在或画布未就绪时忽略
  }
}

function onDragOver(e: DragEvent) {
  if (props.readonly) return
  e.preventDefault()
  if (e.dataTransfer) e.dataTransfer.dropEffect = 'copy'
}

function onDrop(e: DragEvent) {
  if (props.readonly) return
  e.preventDefault()
  const type = e.dataTransfer?.getData('application/wf-node') as GraphNodeType | ''
  if (!type) return
  let pos = { x: 160, y: 160 }
  try {
    const p = screenToFlowCoordinate({ x: e.clientX, y: e.clientY })
    const size = nodeSize(type)
    pos = { x: Math.round(p.x - size.width / 2), y: Math.round(p.y - size.height / 2) }
  } catch {
    // 坐标转换失败时使用默认位置
  }
  emit('add-node', type, pos)
}

function minimapColor(n: any): string {
  const type = (n?.data?.node?.type || 'approve') as GraphNodeType
  return NODE_ACCENT[type] || '#94a3b8'
}

defineExpose({ autoLayout, focusNode, refit })

watch(
  () => (props.modelValue.nodes || []).map((n) => n.id).join(','),
  () => {
    refit(0.2)
  },
)
</script>

<template>
  <div class="wf-canvas-wrap" :style="{ height }" @dragover="onDragOver" @drop="onDrop">
    <VueFlow
      :nodes="nodes"
      :edges="edges"
      :nodes-draggable="!readonly"
      :nodes-connectable="!readonly"
      :elements-selectable="true"
      :fit-view-on-init="true"
      :min-zoom="0.3"
      :max-zoom="1.8"
      :default-edge-options="{ type: 'smoothstep' }"
      @connect="onConnect"
      @node-drag-stop="onNodeDragStop"
      @node-click="onNodeClick"
      @edge-click="onEdgeClick"
      @pane-click="onPaneClick"
    >
      <template #node-wf="nodeProps">
        <div
          v-if="nodeProps.data?.node"
          class="wf-node-card"
          :class="[nodeClass(nodeProps.data.node), { 'is-pill': isPill(nodeProps.data.node.type), 'is-compact': isCompact(nodeProps.data.node.type) }]"
          :style="nodeStyle(nodeProps.data.node)"
        >
          <Handle v-if="nodeProps.data.node.type !== 'start'" type="target" :position="Position.Left" class="wf-handle" />
          <template v-if="isPill(nodeProps.data.node.type)">
            <el-icon class="wf-pill-icon" :style="{ color: nodeAccent(nodeProps.data.node) }">
              <component :is="nodeIcon(nodeProps.data.node.type)" />
            </el-icon>
            <span class="wf-pill-name">{{ nodeProps.data.node.name || t(`workflow.nodeType.${nodeProps.data.node.type}`) }}</span>
          </template>
          <template v-else-if="isCompact(nodeProps.data.node.type)">
            <span class="wf-mini-icon" :style="{ background: nodeAccent(nodeProps.data.node) + '1a', color: nodeAccent(nodeProps.data.node) }">
              <el-icon><component :is="nodeIcon(nodeProps.data.node.type)" /></el-icon>
            </span>
            <div class="wf-mini-body">
              <span class="wf-mini-type">{{ t(`workflow.nodeType.${nodeProps.data.node.type}`) }}</span>
              <span class="wf-mini-name">{{ nodeProps.data.node.name || nodeProps.data.node.id }}</span>
            </div>
          </template>
          <template v-else>
            <div class="wf-card-head">
              <span class="wf-card-icon" :style="{ background: nodeAccent(nodeProps.data.node) + '1a', color: nodeAccent(nodeProps.data.node) }">
                <el-icon><component :is="nodeIcon(nodeProps.data.node.type)" /></el-icon>
              </span>
              <span class="wf-card-badge" :style="{ color: nodeAccent(nodeProps.data.node) }">{{ t(`workflow.nodeType.${nodeProps.data.node.type}`) }}</span>
              <span class="wf-card-name">{{ nodeProps.data.node.name || nodeProps.data.node.id }}</span>
            </div>
            <div v-if="nodeSubtitle(nodeProps.data.node)" class="wf-card-sub">{{ nodeSubtitle(nodeProps.data.node) }}</div>
          </template>
          <Handle v-if="nodeProps.data.node.type !== 'end'" type="source" :position="Position.Right" class="wf-handle" />
        </div>
      </template>

      <Background pattern-color="#e2e8f0" :gap="18" />
      <Controls :show-interactive="false" />
      <MiniMap v-if="showMinimap" pannable zoomable :width="160" :height="100" :node-color="minimapColor" />
    </VueFlow>

    <div v-if="(modelValue.nodes || []).length === 0" class="wf-canvas-empty">
      <div class="wf-canvas-empty-title">{{ t('workflow.design.emptyCanvasTitle') }}</div>
      <div class="wf-canvas-empty-sub">{{ t('workflow.design.emptyCanvasSub') }}</div>
    </div>

    <el-button class="wf-minimap-toggle" size="small" text @click="showMinimap = !showMinimap">
      {{ showMinimap ? t('workflow.design.hideMinimap') : t('workflow.design.showMinimap') }}
    </el-button>
  </div>
</template>

<style scoped>
.wf-canvas-wrap {
  width: 100%;
  border: 1px solid #e2e8f0;
  border-radius: 8px;
  overflow: hidden;
  background: #f8fafc;
  position: relative;
}
.wf-node-card {
  position: relative;
  display: flex;
  flex-direction: column;
  justify-content: center;
  gap: 4px;
  background: #fff;
  border: 1px solid #e2e8f0;
  border-left-width: 3px;
  border-radius: 8px;
  padding: 8px 10px;
  box-shadow: 0 1px 2px rgba(15, 23, 42, 0.06);
  box-sizing: border-box;
  transition: border-color 0.15s, box-shadow 0.15s;
}
.wf-node-card.is-pill,
.wf-node-card.is-compact {
  flex-direction: row;
  align-items: center;
  gap: 6px;
  padding: 0 12px;
  border-radius: 999px;
}
.wf-node-card.is-compact {
  border-radius: 8px;
  padding: 0 10px;
}
.wf-node-card.is-selected {
  border-color: #2563eb;
  box-shadow: 0 0 0 2px rgba(37, 99, 235, 0.2);
}
.wf-node-card.is-error {
  border-color: #dc2626;
  box-shadow: 0 0 0 2px rgba(220, 38, 38, 0.18);
}
.wf-node-card.is-matched {
  border-color: #16a34a;
  box-shadow: 0 0 0 2px rgba(22, 163, 74, 0.22);
}
.wf-card-head {
  display: flex;
  align-items: center;
  gap: 6px;
  min-width: 0;
}
.wf-card-icon,
.wf-mini-icon {
  width: 20px;
  height: 20px;
  border-radius: 5px;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  font-size: 12px;
  flex-shrink: 0;
}
.wf-card-badge {
  font-size: 11px;
  font-weight: 500;
  white-space: nowrap;
  flex-shrink: 0;
}
.wf-card-name {
  font-size: 13px;
  font-weight: 600;
  color: #1e293b;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.wf-card-sub {
  padding-left: 26px;
  font-size: 11px;
  color: #64748b;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.wf-pill-icon {
  font-size: 14px;
  flex-shrink: 0;
}
.wf-pill-name {
  font-size: 13px;
  font-weight: 600;
  color: #1e293b;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.wf-mini-body {
  display: flex;
  flex-direction: column;
  min-width: 0;
  line-height: 1.3;
}
.wf-mini-type {
  font-size: 10px;
  color: #94a3b8;
  white-space: nowrap;
}
.wf-mini-name {
  font-size: 12px;
  font-weight: 600;
  color: #1e293b;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
:deep(.wf-handle) {
  width: 7px;
  height: 7px;
  background: #94a3b8;
  border: 1px solid #fff;
}
:deep(.vue-flow__edge.selected .vue-flow__edge-path) {
  stroke: #2563eb !important;
  stroke-width: 2.4px !important;
}
:deep(.vue-flow__minimap) {
  border: 1px solid #e2e8f0;
  border-radius: 6px;
  overflow: hidden;
  background: #fff;
}
.wf-minimap-toggle {
  position: absolute;
  right: 12px;
  bottom: 112px;
  z-index: 5;
  height: 20px;
  padding: 0 6px;
  font-size: 11px;
  color: #64748b;
  background: rgba(255, 255, 255, 0.9);
  border: 1px solid #e2e8f0;
  border-radius: 4px;
}
.wf-canvas-empty {
  position: absolute;
  inset: 0;
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  gap: 6px;
  pointer-events: none;
  z-index: 1;
}
.wf-canvas-empty-title {
  font-size: 14px;
  font-weight: 500;
  color: #64748b;
}
.wf-canvas-empty-sub {
  font-size: 12px;
  color: #94a3b8;
}
</style>
