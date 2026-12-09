package tools

import (
	"reflect"
	"testing"
	"time"

	"tutor-mcp/algorithms"
	"tutor-mcp/models"
)

func TestReplayConceptHistory(t *testing.T) {
	at := time.Date(2026, 12, 9, 0, 0, 0, 0, time.UTC)
	params := models.BKTReferenceParams()
	initial := conceptReplayState{
		BKT:    algorithms.BKTState{PMastery: 0.1},
		Memory: algorithms.FSRSCard{State: algorithms.New, Stability: 1, Difficulty: 0.3},
	}
	events := []conceptReplayEvent{
		{
			InteractionID: 1,
			RecordedAt:    at,
			ObservedAt:    at,
			EventProtocol: "legacy_grading_time",
			Input:         interactionInput{ActivityType: string(models.ActivityPractice), Success: true},
			Params:        params,
		},
		{
			InteractionID: 2,
			RecordedAt:    at.Add(24 * time.Hour),
			ObservedAt:    at.Add(24 * time.Hour),
			EventProtocol: "legacy_grading_time",
			Input:         interactionInput{ActivityType: string(models.ActivityDiagnosticAssessment), AssessmentAttemptID: "a", AssessmentScore: 4},
			MaxTotal:      5,
			PassingScore:  5,
			Params:        params,
		},
	}
	steps, err := replayConceptHistory(initial, events)
	if err != nil {
		t.Fatal(err)
	}
	if len(steps) != 2 || !steps[0].FSRSApplied || !steps[1].Partial || steps[1].FSRSApplied {
		t.Fatalf("unexpected replay steps: %+v", steps)
	}
	if steps[1].State.BKT.PMastery <= steps[0].State.BKT.PMastery {
		t.Fatal("four correct answers out of five should provide positive BKT evidence")
	}
	if steps[1].State.Memory != steps[0].State.Memory || !steps[1].State.NextReview.Equal(steps[0].State.NextReview) {
		t.Fatal("mixed evidence must preserve the memory card and review date")
	}
	again, err := replayConceptHistory(initial, events)
	if err != nil || !reflect.DeepEqual(steps, again) {
		t.Fatalf("replay not deterministic: %v", err)
	}
	bad := append([]conceptReplayEvent(nil), events...)
	bad[1].Input.Success = true
	if _, err := replayConceptHistory(initial, bad); err == nil {
		t.Fatal("contradictory assessment must be rejected")
	}
	bad = append([]conceptReplayEvent(nil), events...)
	bad[1].RecordedAt = at.Add(-time.Hour)
	bad[1].ObservedAt = bad[1].RecordedAt
	if _, err := replayConceptHistory(initial, bad); err == nil {
		t.Fatal("out-of-order history must be rejected")
	}
	bad = append([]conceptReplayEvent(nil), events...)
	bad[1].ObservedAt = bad[1].RecordedAt.Add(time.Hour)
	if _, err := replayConceptHistory(initial, bad); err == nil {
		t.Fatal("response recorded after grading must be rejected")
	}
}
