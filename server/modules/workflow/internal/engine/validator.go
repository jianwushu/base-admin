package engine

import (
	"strings"

	"base-admin/modules/workflow/model"

	"github.com/google/uuid"
)

// Issue 流程校验问题项（Key 为 i18n 词条后缀，由 service 层翻译为当前语言文案）。
type Issue struct {
	NodeKey string `json:"nodeKey,omitempty"`
	EdgeKey string `json:"edgeKey,omitempty"`
	Key     string `json:"key"`
	Args    []any  `json:"-"`
	Level   string `json:"level"`
}

// ValidationResult 流程图校验结果。
type ValidationResult struct {
	Valid         bool     `json:"valid"`
	Issues        []Issue  `json:"issues"`
	ErrorNodeKeys []string `json:"errorNodeKeys"`
	ErrorEdgeKeys []string `json:"errorEdgeKeys"`
}

// ValidateGraph 校验流程拓扑与节点配置的合法性。
func ValidateGraph(g model.WorkflowGraph) ValidationResult {
	res := ValidationResult{Valid: true, Issues: []Issue{}}
	seenNode := map[string]bool{}
	seenEdgeKey := map[string]bool{}

	add := func(nodeKey, edgeKey, key string, args ...any) {
		res.Valid = false
		res.Issues = append(res.Issues, Issue{NodeKey: nodeKey, EdgeKey: edgeKey, Key: key, Args: args, Level: "error"})
		if nodeKey != "" && !seenNode[nodeKey] {
			seenNode[nodeKey] = true
			res.ErrorNodeKeys = append(res.ErrorNodeKeys, nodeKey)
		}
		if edgeKey != "" && !seenEdgeKey[edgeKey] {
			seenEdgeKey[edgeKey] = true
			res.ErrorEdgeKeys = append(res.ErrorEdgeKeys, edgeKey)
		}
	}

	if len(g.Nodes) == 0 {
		add("", "", "graph_nodes_required")
		return res
	}

	nodeMap := make(map[string]model.GraphNode, len(g.Nodes))
	var startIDs, endIDs []string
	for _, n := range g.Nodes {
		id := strings.TrimSpace(n.ID)
		if id == "" {
			add("", "", "graph_node_id_required")
			continue
		}
		if _, dup := nodeMap[id]; dup {
			add(id, "", "duplicate_node_key", id)
			continue
		}
		nodeMap[id] = n
		switch n.Type {
		case NodeStart:
			startIDs = append(startIDs, id)
		case NodeEnd:
			endIDs = append(endIDs, id)
		case NodeApprove:
			if strings.TrimSpace(n.Name) == "" {
				add(id, "", "node_name_required", id)
			}
			if errKey, args := validateApproverConfig(n); errKey != "" {
				add(id, "", errKey, args...)
			}
			switch n.MultiMode {
			case ModeAny, ModeAll, ModeSequential:
			case ModePercent:
				if n.PassThreshold < 1 || n.PassThreshold > 100 {
					add(id, "", "invalid_approve_percent", n.Name)
				}
			default:
				add(id, "", "invalid_approve_mode", n.Name)
			}
			switch n.EmptyAction {
			case EmptyAutoPass, EmptyReject, EmptyAssignAdmin:
			default:
				add(id, "", "invalid_empty_strategy", n.Name)
			}
			switch n.RejectStrategy {
			case RejectToStart, RejectToPrev, RejectToAny, RejectEndReject:
			default:
				add(id, "", "invalid_reject_strategy", n.Name)
			}
			switch n.TimeoutAction {
			case "remind", "auto_pass", "auto_reject", "":
			default:
				add(id, "", "invalid_timeout_action", n.Name)
			}
			if n.TimeoutHours < 0 {
				add(id, "", "invalid_timeout_hours", n.Name)
			}
			for field, perm := range n.FieldPerms {
				if strings.TrimSpace(field) == "" || (perm != "edit" && perm != "read" && perm != "hide") {
					add(id, "", "invalid_field_perm", n.Name)
					break
				}
			}
		case NodeCC:
			if errKey, args := validateApproverConfig(n); errKey != "" {
				add(id, "", errKey, args...)
			}
		case NodeExclusiveGW, NodeParallelFork, NodeParallelJoin:
		default:
			add(id, "", "invalid_node_type", id)
		}
	}

	if len(startIDs) != 1 {
		add("", "", "graph_start_invalid")
	}
	if len(endIDs) == 0 {
		add("", "", "graph_end_required")
	}

	adj := make(map[string][]string, len(nodeMap))
	rev := make(map[string][]string, len(nodeMap))
	inDeg := make(map[string]int, len(nodeMap))
	outDeg := make(map[string]int, len(nodeMap))
	inCount := make(map[string]int, len(nodeMap))
	outCount := make(map[string]int, len(nodeMap))
	seenEdgeID := map[string]bool{}

	for i, e := range g.Edges {
		eid := strings.TrimSpace(e.ID)
		if eid == "" {
			eid = "edge_" + itoa(i+1)
		}
		if seenEdgeID[eid] {
			add("", eid, "duplicate_edge_id", eid)
			continue
		}
		seenEdgeID[eid] = true
		from, to := strings.TrimSpace(e.From), strings.TrimSpace(e.To)
		if _, ok := nodeMap[from]; !ok {
			add("", eid, "invalid_edge_ref", eid)
			continue
		}
		if _, ok := nodeMap[to]; !ok {
			add("", eid, "invalid_edge_ref", eid)
			continue
		}
		if from == to {
			add(from, eid, "graph_self_loop")
			continue
		}
		if err := ValidateConditionGroup(eid, e.Condition); err != nil {
			add("", eid, "invalid_condition", eid)
		}
		adj[from] = append(adj[from], to)
		rev[to] = append(rev[to], from)
		inDeg[to]++
		outDeg[from]++
		inCount[to]++
		outCount[from]++
	}

	for _, sid := range startIDs {
		if inCount[sid] > 0 || outCount[sid] == 0 {
			add(sid, "", "graph_start_invalid")
		}
	}
	for _, eid := range endIDs {
		if inCount[eid] == 0 || outCount[eid] > 0 {
			add(eid, "", "graph_end_invalid", eid)
		}
	}

	for id, n := range nodeMap {
		switch n.Type {
		case NodeExclusiveGW:
			if outCount[id] == 0 {
				add(id, "", "graph_gateway_edges_required", n.Name)
				continue
			}
			if outCount[id] > 1 {
				hasDefault := false
				for _, e := range g.Edges {
					if strings.TrimSpace(e.From) == id && e.IsDefault {
						hasDefault = true
						break
					}
				}
				if !hasDefault {
					add(id, "", "graph_exclusive_default_required", n.Name)
				}
			}
		case NodeParallelFork:
			if outCount[id] < 2 {
				add(id, "", "graph_fork_edges_required", n.Name)
			}
		case NodeParallelJoin:
			if inCount[id] < 2 {
				add(id, "", "graph_join_edges_required", n.Name)
			}
		}
	}

	// 环检测（Kahn）
	queue := make([]string, 0, len(nodeMap))
	for id := range nodeMap {
		if inDeg[id] == 0 {
			queue = append(queue, id)
		}
	}
	visited := 0
	for len(queue) > 0 {
		cur := queue[0]
		queue = queue[1:]
		visited++
		for _, nxt := range adj[cur] {
			inDeg[nxt]--
			if inDeg[nxt] == 0 {
				queue = append(queue, nxt)
			}
		}
	}
	if visited != len(nodeMap) {
		add("", "", "graph_has_cycle")
	}

	// 可达性：所有节点必须从开始节点可达
	if len(startIDs) == 1 {
		reachable := bfs(adj, startIDs)
		for id, n := range nodeMap {
			if !reachable[id] {
				add(id, "", "graph_unreachable_node", n.Name)
			}
		}
	}
	// 逆向可达性：所有节点必须能到达某个结束节点
	if len(endIDs) > 0 {
		canEnd := bfs(rev, endIDs)
		for id, n := range nodeMap {
			if !canEnd[id] {
				add(id, "", "graph_dead_end_node", n.Name)
			}
		}
	}

	// 并行网关配对：每个分叉至少能到达一个汇聚节点，每个汇聚节点至少被一个分叉到达
	var forks, joins []string
	for id, n := range nodeMap {
		if n.Type == NodeParallelFork {
			forks = append(forks, id)
		}
		if n.Type == NodeParallelJoin {
			joins = append(joins, id)
		}
	}
	if len(forks) != len(joins) {
		add("", "", "graph_parallel_pair_mismatch")
	}
	for _, f := range forks {
		found := false
		for _, j := range joins {
			if CanReach(g, f, j) {
				found = true
				break
			}
		}
		if !found {
			add(f, "", "graph_fork_join_unpaired", nodeMap[f].Name)
		}
	}
	for _, j := range joins {
		found := false
		for _, f := range forks {
			if CanReach(g, f, j) {
				found = true
				break
			}
		}
		if !found {
			add(j, "", "graph_join_fork_unpaired", nodeMap[j].Name)
		}
	}

	return res
}

func validateApproverConfig(n model.GraphNode) (string, []any) {
	switch n.ApproverType {
	case ApproverUser, ApproverRole:
		if len(n.ApproverIDs) == 0 {
			return "node_approvers_required", []any{n.Name}
		}
		for _, s := range n.ApproverIDs {
			if _, err := uuid.Parse(strings.TrimSpace(s)); err != nil {
				return "invalid_approver_id", []any{n.Name}
			}
		}
	case ApproverDeptLeader, ApproverMultiDeptLeader:
		for _, s := range n.ApproverIDs {
			if _, err := uuid.Parse(strings.TrimSpace(s)); err != nil {
				return "invalid_approver_id", []any{n.Name}
			}
		}
		if n.LeaderLevel < 0 || n.LeaderLevel > 10 {
			return "invalid_leader_level", []any{n.Name}
		}
	case ApproverFormField:
		if strings.TrimSpace(n.ApproverField) == "" {
			return "node_approver_field_required", []any{n.Name}
		}
	case ApproverCustomResolver:
		if strings.TrimSpace(n.ResolverKey) == "" {
			return "node_resolver_key_required", []any{n.Name}
		}
	case ApproverInitiatorSelf:
		for _, s := range n.ApproverIDs {
			if _, err := uuid.Parse(strings.TrimSpace(s)); err != nil {
				return "invalid_approver_id", []any{n.Name}
			}
		}
	default:
		return "invalid_approver_type", []any{n.Name}
	}
	return "", nil
}

func bfs(adj map[string][]string, seeds []string) map[string]bool {
	visited := make(map[string]bool, len(seeds))
	queue := make([]string, 0, len(seeds))
	for _, s := range seeds {
		if !visited[s] {
			visited[s] = true
			queue = append(queue, s)
		}
	}
	for len(queue) > 0 {
		cur := queue[0]
		queue = queue[1:]
		for _, nxt := range adj[cur] {
			if !visited[nxt] {
				visited[nxt] = true
				queue = append(queue, nxt)
			}
		}
	}
	return visited
}

// 供校验与运行期共享的常量引用（避免拼写漂移）。
const (
	ModeAny        = "any"
	ModeAll        = "all"
	ModePercent    = "percent"
	ModeSequential = "sequential"

	EmptyAutoPass    = "auto_pass"
	EmptyReject      = "reject"
	EmptyAssignAdmin = "assign_admin"

	RejectToStart   = "to_start"
	RejectToPrev    = "to_prev"
	RejectToAny     = "to_any"
	RejectEndReject = "end_reject"

	ApproverUser            = "user"
	ApproverRole            = "role"
	ApproverDeptLeader      = "dept_leader"
	ApproverMultiDeptLeader = "multi_dept_leader"
	ApproverFormField       = "form_field"
	ApproverCustomResolver  = "custom_resolver"
	ApproverInitiatorSelf   = "initiator_self"
)
