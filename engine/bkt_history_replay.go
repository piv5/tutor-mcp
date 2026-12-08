package engine

import (
	"fmt"
	"math"

	"tutor-mcp/algorithms"
	"tutor-mcp/models"
)

const BinaryBKTPolicyVersion = "binary-v1"

// BKTReplayEvent represents one already validated observation, in chronological
// order for a single learner/domain/concept. ScoreRatio must be derived from
// the frozen rubric, never from an unverified caller's self-assessment.
type BKTReplayEvent struct {
	Activity       models.ActivityType
	Success        bool
	HintsRequested int
	ScoreRatio     *float64
}

// BKTReplayStep preserves the intermediate posterior and transition separately.
type BKTReplayStep struct {
	Before         float64
	Posterior      float64
	After          float64
	PartialApplied bool
}

// ReplayBKTHistory is a pure counterfactual for one concept with fixed BKT
// parameters. It does not write state, simulate graph propagation, FSRS,
// parameter changes, or certify mastery. The caller supplies ordered evidence.
func ReplayBKTHistory(initial algorithms.BKTState, events []BKTReplayEvent, policy string) ([]BKTReplayStep, error) {
	if policy != BinaryBKTPolicyVersion && policy != algorithms.PartialBKTPolicyVersion {
		return nil, fmt.Errorf("unknown BKT replay policy %q", policy)
	}
	for _, p := range []float64{initial.PMastery, initial.PSlip, initial.PGuess, initial.PLearn, initial.PForget} {
		if math.IsNaN(p) || math.IsInf(p, 0) || p < 0 || p > 1 {
			return nil, fmt.Errorf("invalid initial BKT probability")
		}
	}
	state := initial
	steps := make([]BKTReplayStep, 0, len(events))
	for i, event := range events {
		if event.HintsRequested < 0 {
			return nil, fmt.Errorf("event %d: invalid hint count", i)
		}
		if event.ScoreRatio != nil {
			score := *event.ScoreRatio
			if math.IsNaN(score) || math.IsInf(score, 0) || score < 0 || score > 1 {
				return nil, fmt.Errorf("event %d: invalid score ratio", i)
			}
		}
		step := BKTReplayStep{Before: state.PMastery}
		if policy == algorithms.PartialBKTPolicyVersion && event.ScoreRatio != nil && event.HintsRequested == 0 {
			state, step.PartialApplied = algorithms.BKTObservePartial(state, *event.ScoreRatio, 1)
		}
		if !step.PartialApplied && (!event.Success || event.HintsRequested == 0) {
			state = algorithms.BKTObserve(state, event.Success)
		}
		step.Posterior = state.PMastery
		if BKTUpdateModeForActivity(event.Activity) == models.BKTLearningOpportunity {
			state = algorithms.BKTTransition(state)
		}
		step.After = state.PMastery
		steps = append(steps, step)
	}
	return steps, nil
}
