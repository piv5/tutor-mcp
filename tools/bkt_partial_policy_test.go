package tools

import (
	"math"
	"testing"

	"tutor-mcp/algorithms"
	"tutor-mcp/models"
)

func TestAssessmentScoreObservationPolicy(t *testing.T) {
	state := algorithms.BKTState{PMastery: 5.0 / 12, PSlip: .1, PGuess: .2, PLearn: .15, PForget: .05}
	score := .8
	got, applied := updateBKTWithAssessmentScore(state, models.BKTObservationOnly, false, 0, &score)
	if !applied || math.Abs(got.State.PMastery-.6108535219438754) > 1e-12 || got.TransitionApplied {
		t.Fatalf("unexpected partial diagnostic: %+v, %v", got, applied)
	}
	for _, hints := range []int{0, 1} {
		legacy := updateBKTWithFixedParameters(state, models.BKTObservationOnly, false, hints)
		var evidence *float64
		if hints > 0 {
			evidence = &score
		}
		actual, used := updateBKTWithAssessmentScore(state, models.BKTObservationOnly, false, hints, evidence)
		if used || actual != legacy {
			t.Fatalf("legacy/hinted policy changed: %+v", actual)
		}
	}
	got, applied = updateBKTWithAssessmentScore(state, models.BKTLearningOpportunity, false, 0, &score)
	if !applied || !got.TransitionApplied || math.Abs(got.State.PMastery-(.6108535219438754*.95+(1-.6108535219438754)*.15)) > 1e-12 {
		t.Fatalf("unexpected learning transition: %+v", got)
	}
}
