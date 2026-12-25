import dagre from '@dagrejs/dagre'
import type { FormField, GraphEdge, GraphNode, GraphNodeType, WorkflowGraph } from '../api'

export const NODE_WIDTH = 196
export const NODE_HEIGHT = 68

export const NODE_ACCENT: Record<GraphNodeType, string> = {
  start: '#16a34a',
  approve: '#2563eb',
  cc: '#7c3aed',
  exclusive_gw: '#d97706',
  parallel_fork: '#0891b2',
  parallel_join: '#0891b2',
  end: '#64748b',
}

export interface NodeSize {
  width: number
  height: number
}

/** 不同类型节点的展示尺寸（画布渲染与自动布局共用） */
export function nodeSize(type: GraphNodeType): NodeSize {
  switch (type) {
    case 'start':
    case 'end':
      return { width: 132, height: 44 }
    case 'exclusive_gw':
      return { width: 168, height: 56 }
    case 'parallel_fork':
    case 'parallel_join':
      return { width: 156, height: 44 }
    default:
      return { width: NODE_WIDTH, height: NODE_HEIGHT }
  }
}

export const NODE_TYPE_OPTIONS: GraphNodeType[] = [
  'approve',
  'cc',
  'exclusive_gw',
  'parallel_fork',
  'parallel_join',
]

export const APPROVER_TYPE_OPTIONS = [
  'user',
  'role',
  'dept_leader',
  'multi_dept_leader',
  'form_field',
  'custom_resolver',
  'initiator_self',
] as const

export const MULTI_MODE_OPTIONS = ['any', 'all', 'percent', 'sequential'] as const
export const EMPTY_ACTION_OPTIONS = ['auto_pass', 'reject', 'assign_admin'] as const
export const REJECT_STRATEGY_OPTIONS = ['to_start', 'to_prev', 'to_any', 'end_reject'] as const
export const TIMEOUT_ACTION_OPTIONS = ['remind', 'auto_pass', 'auto_reject'] as const

export function nextNodeID(g: WorkflowGraph, prefix: string): string {
  let max = 0
  const re = new RegExp(`^${prefix}_(\\d+)$`)
  for (const n of g.nodes || []) {
    const m = re.exec(n.id)
    if (m) max = Math.max(max, Number(m[1]))
  }
  return `${prefix}_${max + 1}`
}

export function nextEdgeID(g: WorkflowGraph): string {
  let max = 0
  const re = /^edge_(\d+)$/
  for (const e of g.edges || []) {
    const m = re.exec(e.id)
    if (m) max = Math.max(max, Number(m[1]))
  }
  return `edge_${max + 1}`
}

export function createNode(type: GraphNodeType, id: string, x: number, y: number): GraphNode {
  const base: GraphNode = { id, type, name: '', x, y }
  if (type === 'approve') {
    return {
      ...base,
      name: '',
      approverType: 'dept_leader',
      leaderLevel: 1,
      multiMode: 'any',
      emptyAction: 'auto_pass',
      rejectStrategy: 'to_start',
      timeoutHours: 0,
      timeoutAction: 'remind',
    }
  }
  if (type === 'cc') {
    return { ...base, approverType: 'user', approverIds: [] }
  }
  return base
}

export function createEdge(g: WorkflowGraph, from: string, to: string): GraphEdge {
  const sameFrom = (g.edges || []).filter((e) => e.from === from)
  const priority = sameFrom.reduce((max, e) => Math.max(max, e.priority || 0), 0) + 1
  return {
    id: nextEdgeID(g),
    from,
    to,
    priority,
    isDefault: false,
  }
}

export function autoLayoutGraph(graph: WorkflowGraph): WorkflowGraph {
  const g = new dagre.graphlib.Graph()
  g.setDefaultEdgeLabel(() => ({}))
  g.setGraph({ rankdir: 'LR', nodesep: 46, ranksep: 80, marginx: 30, marginy: 30 })
  const nodes = graph.nodes || []
  const edges = graph.edges || []
  for (const n of nodes) {
    const size = nodeSize(n.type)
    g.setNode(n.id, { width: size.width, height: size.height })
  }
  for (const e of edges) {
    if (n0Has(nodes, e.from) && n0Has(nodes, e.to)) {
      g.setEdge(e.from, e.to)
    }
  }
  dagre.layout(g)
  const out: GraphNode[] = nodes.map((n) => {
    const pos = g.node(n.id)
    if (!pos) return { ...n }
    const size = nodeSize(n.type)
    return {
      ...n,
      x: Math.round(pos.x - size.width / 2),
      y: Math.round(pos.y - size.height / 2),
    }
  })
  return { nodes: out, edges: edges.map((e) => ({ ...e })) }
}

function n0Has(nodes: GraphNode[], id: string): boolean {
  return nodes.some((n) => n.id === id)
}

/** 节点审批人配置摘要（用于画布卡片展示，返回结构化文本，由组件翻译） */
export function nodeBrief(node: GraphNode): string {
  if (node.type === 'approve' || node.type === 'cc') {
    const parts: string[] = []
    if (node.approverType) parts.push(node.approverType)
    if (node.multiMode && node.type === 'approve') parts.push(node.multiMode)
    return parts.join(' · ')
  }
  return ''
}

export interface GraphStats {
  nodes: number
  approves: number
  ccs: number
  gateways: number
  branches: number
  fields: number
}

export function graphStats(graph: WorkflowGraph, fields: FormField[]): GraphStats {
  const nodes = graph.nodes || []
  return {
    nodes: nodes.length,
    approves: nodes.filter((n) => n.type === 'approve').length,
    ccs: nodes.filter((n) => n.type === 'cc').length,
    gateways: nodes.filter((n) => n.type === 'exclusive_gw' || n.type === 'parallel_fork' || n.type === 'parallel_join').length,
    branches: (graph.edges || []).length,
    fields: fields.length,
  }
}

export function countConditions(group: any): number {
  if (!group) return 0
  let n = Array.isArray(group.rules) ? group.rules.length : 0
  for (const sub of group.groups || []) n += countConditions(sub)
  return n
}

export function findNode(graph: WorkflowGraph, id: string): GraphNode | undefined {
  return (graph.nodes || []).find((n) => n.id === id)
}

export function findEdge(graph: WorkflowGraph, id: string): GraphEdge | undefined {
  return (graph.edges || []).find((e) => e.id === id)
}
