package engine

// ConvergenceOutcome 多人审批节点收敛结果。
type ConvergenceOutcome int

const (
	ConvergencePending  ConvergenceOutcome = iota // 仍需等待其余审批人
	ConvergencePassed                             // 节点通过，可推进下游
	ConvergenceRejected                           // 节点驳回
)

// EvaluateConvergence 评估多人审批节点在当前任务状态下的收敛结果（纯函数）。
// mode: any(或签) | all(会签) | sequential(依次审批) | percent(比例会签)。
// total/approved/rejected/pending 仅统计普通审批任务（不含加签子任务、已转办/已取消任务）。
func EvaluateConvergence(mode string, passThreshold, total, approved, rejected, pending int) ConvergenceOutcome {
	if total <= 0 {
		return ConvergencePassed
	}
	switch mode {
	case ModeAll, ModeSequential:
		if rejected > 0 {
			return ConvergenceRejected
		}
		if approved >= total {
			return ConvergencePassed
		}
		return ConvergencePending

	case ModePercent:
		threshold := passThreshold
		if threshold < 1 {
			threshold = 1
		}
		if threshold > 100 {
			threshold = 100
		}
		if approved*100 >= total*threshold {
			return ConvergencePassed
		}
		// 即使剩余待办全部通过也无法达到阈值 → 提前判定驳回
		if (approved+pending)*100 < total*threshold {
			return ConvergenceRejected
		}
		return ConvergencePending

	default: // any 或签：任一通过即通过，任一驳回即驳回
		if approved >= 1 {
			return ConvergencePassed
		}
		if rejected > 0 {
			return ConvergenceRejected
		}
		return ConvergencePending
	}
}
