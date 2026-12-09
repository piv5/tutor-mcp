package tools

import "testing"

func TestMixedAssessmentRecall(t *testing.T) {
	tests := []struct {
		name  string
		input interactionInput
		max   float64
		want  bool
	}{
		{"failed mixed", interactionInput{AssessmentAttemptID: "a", AssessmentScore: 4}, 5, true},
		{"passed mixed", interactionInput{AssessmentAttemptID: "a", AssessmentScore: 4, Success: true}, 5, true},
		{"zero", interactionInput{AssessmentAttemptID: "a"}, 5, false},
		{"full", interactionInput{AssessmentAttemptID: "a", AssessmentScore: 5, Success: true}, 5, false},
		{"unlinked", interactionInput{AssessmentScore: 4}, 5, false},
		{"hinted", interactionInput{AssessmentAttemptID: "a", AssessmentScore: 4, HintsRequested: 1}, 5, false},
		{"missing rubric", interactionInput{AssessmentAttemptID: "a", AssessmentScore: 4}, 0, false},
		{"out of range", interactionInput{AssessmentAttemptID: "a", AssessmentScore: 6}, 5, false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := mixedAssessmentRecall(tc.input, tc.max); got != tc.want {
				t.Fatalf("mixed recall = %v; want %v", got, tc.want)
			}
		})
	}
}
