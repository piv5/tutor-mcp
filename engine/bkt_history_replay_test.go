package engine

import (
	"math"
	"reflect"
	"testing"

	"tutor-mcp/algorithms"
	"tutor-mcp/models"
)

func TestReplayBKTHistoryPartial(t *testing.T) {
	initial := algorithms.BKTState{PMastery: .1, PSlip: .1, PGuess: .2, PLearn: .15, PForget: .05}
	score := .8
	events := []BKTReplayEvent{
		{Activity: models.ActivityPractice, Success: true},
		{Activity: models.ActivityDiagnosticAssessment, ScoreRatio: &score},
	}
	binary, err := ReplayBKTHistory(initial, events, BinaryBKTPolicyVersion)
	if err != nil {
		t.Fatal(err)
	}
	partial, err := ReplayBKTHistory(initial, events, algorithms.PartialBKTPolicyVersion)
	if err != nil {
		t.Fatal(err)
	}
	if len(binary) != 2 || len(partial) != 2 || binary[0] != partial[0] {
		t.Fatalf("unexpected replay: %v / %v", binary, partial)
	}
	if math.Abs(binary[1].After-.08196721311475413) > 1e-12 ||
		math.Abs(partial[1].After-.6108535219438754) > 1e-12 {
		t.Fatalf("unexpected final estimates: %v / %v", binary, partial)
	}
	repeated, err := ReplayBKTHistory(initial, events, algorithms.PartialBKTPolicyVersion)
	if err != nil || !reflect.DeepEqual(repeated, partial) {
		t.Fatal("replay is not deterministic")
	}
	if initial.PMastery != .1 || score != .8 {
		t.Fatal("replay mutated its inputs")
	}
}

func TestReplayBKTHistoryRejectsInvalidInputs(t *testing.T) {
	initial := algorithms.BKTState{PMastery: .1, PSlip: .1, PGuess: .2}
	bad := math.NaN()
	if _, err := ReplayBKTHistory(initial, nil, "unknown"); err == nil {
		t.Fatal("unknown policy accepted")
	}
	if _, err := ReplayBKTHistory(initial, []BKTReplayEvent{{ScoreRatio: &bad}}, algorithms.PartialBKTPolicyVersion); err == nil {
		t.Fatal("invalid score accepted")
	}
}
