package tools

import (
	"time"

	"tutor-mcp/algorithms"
)

// applyFSRSObservation is the pure memory update shared by live grading and
// history replay. The caller supplies the observation time and rating derived
// from validated evidence, never the current wall clock.
func applyFSRSObservation(card algorithms.FSRSCard, input interactionInput, maxTotal float64, rating algorithms.Rating, observedAt time.Time, eventProtocol string) (algorithms.FSRSCard, bool, string) {
	fsrsApplied := card.LastReview.IsZero() || observedAt.After(card.LastReview) || eventProtocol == "legacy_grading_time"
	fsrsSkipReason := ""
	if fsrsApplied && mixedAssessmentRecall(input, maxTotal) {
		// A concept-level aggregate does not establish a successful
		// recall or a lapse of a particular memory. Keep the existing
		// card and its due date; BKT still consumes the score.
		fsrsApplied = false
		fsrsSkipReason = "mixed_assessment_recall"
	}
	if fsrsApplied && failedColdDiagnostic(string(card.State), input) {
		// A cold diagnostic that fails measures prior knowledge; it does
		// not create a memory to schedule. Creating a card here made the
		// runtime schedule recall on a concept the learner never learned.
		fsrsApplied = false
		fsrsSkipReason = "failed_cold_diagnostic_creates_no_card"
	}
	if fsrsApplied && sameDaySuccessKeepsMemoryState(string(card.State), card.LastReview, observedAt, input.Success) {
		// FSRS-5's short-term branch multiplies S on every same-day pass
		// (x1.41 Good, x2.36 Easy) without a ceiling, so a session of
		// repeated successes inflated stability by an order of magnitude
		// and scheduled the first spaced review weeks away. Massed
		// repetition is not evidence of long-term memory: a same-day pass
		// on a reviewed card leaves S, D, the schedule and LastReview
		// unchanged. A same-day failure is still applied (lapse).
		fsrsApplied = false
		fsrsSkipReason = "same_day_success_keeps_memory_state"
	}
	if fsrsApplied {
		card = algorithms.ReviewCard(card, rating, observedAt)
	}
	return card, fsrsApplied, fsrsSkipReason
}
