package tools

import (
	"testing"
	"time"

	"tutor-mcp/algorithms"
	"tutor-mcp/models"
)

func TestApplyFSRSObservation(t *testing.T) {
	at := time.Date(2026, 12, 9, 0, 0, 0, 0, time.UTC)
	initial := algorithms.FSRSCard{State: algorithms.New, Stability: 1, Difficulty: 0.3}
	success := interactionInput{ActivityType: string(models.ActivityPractice), Success: true}
	card, applied, reason := applyFSRSObservation(initial, success, 0, algorithms.Good, at, "legacy_grading_time")
	if !applied || reason != "" || card != algorithms.ReviewCard(initial, algorithms.Good, at) {
		t.Fatal("first successful observation must apply the canonical FSRS update")
	}

	tests := []struct {
		name     string
		card     algorithms.FSRSCard
		input    interactionInput
		maxTotal float64
		rating   algorithms.Rating
		at       time.Time
		protocol string
		reason   string
	}{
		{"mixed", card, interactionInput{AssessmentAttemptID: "a", AssessmentScore: 4}, 5, algorithms.Again, at.Add(48 * time.Hour), "legacy_grading_time", "mixed_assessment_recall"},
		{"cold failure", initial, interactionInput{ActivityType: string(models.ActivityDiagnosticAssessment)}, 0, algorithms.Again, at, "legacy_grading_time", "failed_cold_diagnostic_creates_no_card"},
		{"same day", card, success, 0, algorithms.Good, at.Add(time.Hour), "legacy_grading_time", "same_day_success_keeps_memory_state"},
		{"stale response", card, success, 0, algorithms.Good, at.Add(-time.Hour), "response-feedback-v1", ""},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, applied, reason := applyFSRSObservation(tc.card, tc.input, tc.maxTotal, tc.rating, tc.at, tc.protocol)
			if applied || reason != tc.reason || got != tc.card {
				t.Fatalf("unexpected memory update: applied=%v reason=%q card=%+v", applied, reason, got)
			}
		})
	}
	later := at.Add(48 * time.Hour)
	first, applied, _ := applyFSRSObservation(card, success, 0, algorithms.Good, later, "legacy_grading_time")
	second, _, _ := applyFSRSObservation(card, success, 0, algorithms.Good, later, "legacy_grading_time")
	if !applied || first != second || first != algorithms.ReviewCard(card, algorithms.Good, later) {
		t.Fatal("historical observation must be deterministic and use its recorded time")
	}
}
