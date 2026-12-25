package engine

import (
	"testing"

	"base-admin/modules/workflow/model"
)

func strPtr(s string) *string { return &s }

func validGraph() model.WorkflowGraph {
	return model.WorkflowGraph{
		Nodes: []model.GraphNode{
			{ID: "start_1", Type: NodeStart, Name: "发起"},
			{ID: "approve_1", Type: NodeApprove, Name: "主管审批", ApproverType: ApproverDeptLeader, MultiMode: ModeAny, EmptyAction: EmptyAutoPass, RejectStrategy: RejectToStart},
			{ID: "gw_1", Type: NodeExclusiveGW, Name: "金额判断"},
			{ID: "approve_2", Type: NodeApprove, Name: "总经理审批", ApproverType: ApproverUser, ApproverIDs: []string{"01900000-0000-7000-8000-000000000010"}, MultiMode: ModeAll, EmptyAction: EmptyAutoPass, RejectStrategy: RejectToPrev},
			{ID: "end_1", Type: NodeEnd, Name: "结束"},
		},
		Edges: []model.GraphEdge{
			{ID: "e1", From: "start_1", To: "approve_1", Priority: 1},
			{ID: "e2", From: "approve_1", To: "gw_1", Priority: 1},
			{ID: "e3", From: "gw_1", To: "approve_2", Priority: 1, Condition: &model.ConditionGroup{
				Logic: "and",
				Rules: []model.ConditionRule{{Field: "amount", Operator: "gte", Value: 10000}},
			}},
			{ID: "e4", From: "gw_1", To: "end_1", Priority: 2, IsDefault: true},
			{ID: "e5", From: "approve_2", To: "end_1", Priority: 1},
		},
	}
}

func TestValidateGraphValid(t *testing.T) {
	res := ValidateGraph(validGraph())
	if !res.Valid {
		t.Fatalf("expected valid graph, got issues: %+v", res.Issues)
	}
}

func TestValidateGraphInvalid(t *testing.T) {
	cases := []struct {
		name string
		edit func(g *model.WorkflowGraph)
		key  string
	}{
		{
			name: "缺少结束节点",
			edit: func(g *model.WorkflowGraph) {
				g.Nodes = g.Nodes[:len(g.Nodes)-1]
				g.Edges = g.Edges[:len(g.Edges)-1]
			},
			key: "graph_end_required",
		},
		{
			name: "存在环路",
			edit: func(g *model.WorkflowGraph) {
				g.Edges = append(g.Edges, model.GraphEdge{ID: "e6", From: "approve_2", To: "approve_1"})
			},
			key: "graph_has_cycle",
		},
		{
			name: "条件分支缺少默认边",
			edit: func(g *model.WorkflowGraph) {
				for i := range g.Edges {
					if g.Edges[i].ID == "e4" {
						g.Edges[i].IsDefault = false
					}
				}
			},
			key: "graph_exclusive_default_required",
		},
		{
			name: "比例会签阈值非法",
			edit: func(g *model.WorkflowGraph) {
				g.Nodes[1].MultiMode = ModePercent
				g.Nodes[1].PassThreshold = 150
			},
			key: "invalid_approve_percent",
		},
		{
			name: "审批人配置缺失",
			edit: func(g *model.WorkflowGraph) {
				g.Nodes[3].ApproverIDs = nil
			},
			key: "node_approvers_required",
		},
		{
			name: "并行分叉缺少汇聚",
			edit: func(g *model.WorkflowGraph) {
				g.Nodes = append(g.Nodes, model.GraphNode{ID: "fork_1", Type: NodeParallelFork, Name: "并行"})
				g.Edges = append(g.Edges, model.GraphEdge{ID: "e7", From: "start_1", To: "fork_1"})
			},
			key: "graph_fork_join_unpaired",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			g := validGraph()
			tc.edit(&g)
			res := ValidateGraph(g)
			if res.Valid {
				t.Fatalf("expected invalid graph")
			}
			found := false
			for _, it := range res.Issues {
				if it.Key == tc.key {
					found = true
					break
				}
			}
			if !found {
				t.Fatalf("expected issue key %q, got %+v", tc.key, res.Issues)
			}
		})
	}
}

func TestEvalConditionGroup(t *testing.T) {
	data := map[string]any{"amount": 20000, "days": 3, "dept": "supply", "urgent": true, "tags": []any{"a", "b"}}
	if !EvalConditionGroup(nil, data) {
		t.Fatal("nil condition should be true")
	}
	group := &model.ConditionGroup{
		Logic: "and",
		Rules: []model.ConditionRule{
			{Field: "amount", Operator: "gte", Value: 10000},
			{Field: "dept", Operator: "in", Value: "supply,finance"},
		},
		Groups: []model.ConditionGroup{{
			Logic: "or",
			Rules: []model.ConditionRule{
				{Field: "days", Operator: "gt", Value: 10},
				{Field: "urgent", Operator: "eq", Value: true},
			},
		}},
	}
	if !EvalConditionGroup(group, data) {
		t.Fatal("expected condition group true")
	}
	group.Rules[0].Value = 30000
	if EvalConditionGroup(group, data) {
		t.Fatal("expected condition group false")
	}
	if err := ValidateConditionGroup("e1", group); err != nil {
		t.Fatalf("unexpected validate error: %v", err)
	}
	bad := &model.ConditionGroup{Rules: []model.ConditionRule{{Field: "", Operator: "eq"}}}
	if err := ValidateConditionGroup("e1", bad); err == nil {
		t.Fatal("expected invalid condition error")
	}
}

func TestMatchExclusiveEdge(t *testing.T) {
	g := validGraph()
	edge, ok := MatchExclusiveEdge(g, "gw_1", map[string]any{"amount": 20000})
	if !ok || edge.ID != "e3" {
		t.Fatalf("expected e3, got %+v ok=%v", edge, ok)
	}
	edge, ok = MatchExclusiveEdge(g, "gw_1", map[string]any{"amount": 100})
	if !ok || edge.ID != "e4" {
		t.Fatalf("expected default e4, got %+v ok=%v", edge, ok)
	}
}

func TestEvaluateConvergence(t *testing.T) {
	cases := []struct {
		name                               string
		mode                               string
		threshold                          int
		total, approved, rejected, pending int
		want                               ConvergenceOutcome
	}{
		{"或签任一通过", ModeAny, 0, 3, 1, 0, 2, ConvergencePassed},
		{"或签任一驳回", ModeAny, 0, 3, 0, 1, 2, ConvergenceRejected},
		{"会签全部通过", ModeAll, 0, 3, 3, 0, 0, ConvergencePassed},
		{"会签等待", ModeAll, 0, 3, 2, 0, 1, ConvergencePending},
		{"依次审批通过", ModeSequential, 0, 2, 2, 0, 0, ConvergencePassed},
		{"比例会签达标", ModePercent, 60, 5, 3, 0, 2, ConvergencePassed},
		{"比例会签提前驳回", ModePercent, 80, 5, 0, 2, 3, ConvergenceRejected},
		{"比例会签等待", ModePercent, 60, 5, 1, 1, 3, ConvergencePending},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := EvaluateConvergence(tc.mode, tc.threshold, tc.total, tc.approved, tc.rejected, tc.pending); got != tc.want {
				t.Fatalf("got %v, want %v", got, tc.want)
			}
		})
	}
}

func TestNormalizeGraphFillsDefaults(t *testing.T) {
	g := model.WorkflowGraph{
		Nodes: []model.GraphNode{
			{ID: " s ", Type: NodeStart},
			{ID: "a", Type: NodeApprove, Name: "审批"},
			{ID: "e", Type: NodeEnd},
		},
		Edges: []model.GraphEdge{
			{From: "s", To: "a"},
			{From: "a", To: "e"},
		},
	}
	out := NormalizeGraph(g)
	if out.Nodes[0].ID != "s" || out.Nodes[0].Name != "发起" {
		t.Fatalf("unexpected start node: %+v", out.Nodes[0])
	}
	if out.Nodes[1].MultiMode != ModeAny || out.Nodes[1].EmptyAction != EmptyAutoPass || out.Nodes[1].RejectStrategy != RejectToStart {
		t.Fatalf("unexpected defaults: %+v", out.Nodes[1])
	}
	if out.Edges[0].ID == "" || out.Edges[1].ID == "" {
		t.Fatalf("expected generated edge ids: %+v", out.Edges)
	}
}
