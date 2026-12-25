package engine

import (
	"sort"
	"strings"

	"base-admin/modules/workflow/model"
)

// 节点类型常量。
const (
	NodeStart        = "start"
	NodeApprove      = "approve"
	NodeCC           = "cc"
	NodeExclusiveGW  = "exclusive_gw"
	NodeParallelFork = "parallel_fork"
	NodeParallelJoin = "parallel_join"
	NodeEnd          = "end"
)

// FindNode 按 ID 查找节点。
func FindNode(g model.WorkflowGraph, nodeID string) (*model.GraphNode, bool) {
	for i := range g.Nodes {
		if g.Nodes[i].ID == nodeID {
			cp := g.Nodes[i]
			return &cp, true
		}
	}
	return nil, false
}

// FindStartNode 查找图中唯一的开始节点。
func FindStartNode(g model.WorkflowGraph) (*model.GraphNode, bool) {
	for i := range g.Nodes {
		if g.Nodes[i].Type == NodeStart {
			cp := g.Nodes[i]
			return &cp, true
		}
	}
	return nil, false
}

// IncomingEdges 返回指向 nodeID 的所有入边。
func IncomingEdges(g model.WorkflowGraph, nodeID string) []model.GraphEdge {
	var out []model.GraphEdge
	for _, e := range g.Edges {
		if e.To == nodeID {
			out = append(out, e)
		}
	}
	return out
}

// OutgoingEdges 返回从 nodeID 出发的所有出边（按 priority 升序）。
func OutgoingEdges(g model.WorkflowGraph, nodeID string) []model.GraphEdge {
	var out []model.GraphEdge
	for _, e := range g.Edges {
		if e.From == nodeID {
			out = append(out, e)
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		return out[i].Priority < out[j].Priority
	})
	return out
}

// CanReach 判断 fromID 是否存在有向路径到达 toID（包含 fromID == toID）。
func CanReach(g model.WorkflowGraph, fromID, toID string) bool {
	if fromID == toID {
		return true
	}
	visited := map[string]bool{fromID: true}
	queue := []string{fromID}
	for len(queue) > 0 {
		cur := queue[0]
		queue = queue[1:]
		for _, e := range g.Edges {
			if e.From != cur {
				continue
			}
			if e.To == toID {
				return true
			}
			if !visited[e.To] {
				visited[e.To] = true
				queue = append(queue, e.To)
			}
		}
	}
	return false
}

// IsInParallelBranch 判断节点是否位于并行分支内部（存在上游 parallel_fork 与下游 parallel_join）。
func IsInParallelBranch(g model.WorkflowGraph, nodeID string) bool {
	hasForkAncestor := false
	hasJoinDescendant := false
	for _, n := range g.Nodes {
		if n.Type == NodeParallelFork && CanReach(g, n.ID, nodeID) {
			hasForkAncestor = true
		}
		if n.Type == NodeParallelJoin && CanReach(g, nodeID, n.ID) {
			hasJoinDescendant = true
		}
	}
	return hasForkAncestor && hasJoinDescendant
}

// MatchExclusiveEdge 为排他网关选择首条命中的出边（priority 升序），未命中走默认边。
func MatchExclusiveEdge(g model.WorkflowGraph, gatewayID string, formData map[string]any) (*model.GraphEdge, bool) {
	outgoing := OutgoingEdges(g, gatewayID)
	var defaultEdge *model.GraphEdge
	candidates := make([]model.GraphEdge, 0, len(outgoing))
	for _, e := range outgoing {
		if e.IsDefault {
			if defaultEdge == nil {
				cp := e
				defaultEdge = &cp
			}
			continue
		}
		candidates = append(candidates, e)
	}
	sort.SliceStable(candidates, func(i, j int) bool {
		return candidates[i].Priority < candidates[j].Priority
	})
	for i := range candidates {
		if EvalConditionGroup(candidates[i].Condition, formData) {
			cp := candidates[i]
			return &cp, true
		}
	}
	if defaultEdge != nil {
		return defaultEdge, true
	}
	return nil, false
}

// NormalizeGraph 保存前做纯结构归一化（去空白、补默认值），不做业务合法性判断。
func NormalizeGraph(g model.WorkflowGraph) model.WorkflowGraph {
	out := model.WorkflowGraph{
		Nodes: make([]model.GraphNode, 0, len(g.Nodes)),
		Edges: make([]model.GraphEdge, 0, len(g.Edges)),
	}
	for i, n := range g.Nodes {
		n.ID = strings.TrimSpace(n.ID)
		n.Type = strings.TrimSpace(n.Type)
		n.Name = strings.TrimSpace(n.Name)
		if n.ID == "" {
			n.ID = "node_" + itoa(i+1)
		}
		switch n.Type {
		case NodeStart:
			if n.Name == "" {
				n.Name = "发起"
			}
		case NodeEnd:
			if n.Name == "" {
				n.Name = "结束"
			}
		case NodeExclusiveGW:
			if n.Name == "" {
				n.Name = "条件分支"
			}
		case NodeParallelFork:
			if n.Name == "" {
				n.Name = "并行分叉"
			}
		case NodeParallelJoin:
			if n.Name == "" {
				n.Name = "并行汇聚"
			}
		case NodeCC:
			if n.Name == "" {
				n.Name = "抄送"
			}
			if n.ApproverType == "" {
				n.ApproverType = "user"
			}
		case NodeApprove:
			if n.MultiMode == "" {
				n.MultiMode = "any"
			}
			if n.EmptyAction == "" {
				n.EmptyAction = "auto_pass"
			}
			if n.RejectStrategy == "" {
				n.RejectStrategy = "to_start"
			}
			if n.TimeoutAction == "" {
				n.TimeoutAction = "remind"
			}
			if n.MultiMode == "percent" && n.PassThreshold == 0 {
				n.PassThreshold = 100
			}
		}
		n.ApproverIDs = trimList(n.ApproverIDs)
		out.Nodes = append(out.Nodes, n)
	}
	for i, e := range g.Edges {
		e.ID = strings.TrimSpace(e.ID)
		if e.ID == "" {
			e.ID = "edge_" + itoa(i+1)
		}
		e.From = strings.TrimSpace(e.From)
		e.To = strings.TrimSpace(e.To)
		e.Label = strings.TrimSpace(e.Label)
		out.Edges = append(out.Edges, e)
	}
	return out
}

func trimList(list []string) []string {
	out := make([]string, 0, len(list))
	for _, s := range list {
		if v := strings.TrimSpace(s); v != "" {
			out = append(out, v)
		}
	}
	return out
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	neg := n < 0
	if neg {
		n = -n
	}
	var buf [20]byte
	i := len(buf)
	for n > 0 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}
	if neg {
		i--
		buf[i] = '-'
	}
	return string(buf[i:])
}
