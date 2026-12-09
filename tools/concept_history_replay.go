package tools

import (
	"fmt"
	"math"
	"time"

	"tutor-mcp/algorithms"
	"tutor-mcp/engine"
	"tutor-mcp/models"
)

// conceptReplayEvent contains already validated evidence, not host claims.
// Input order is the original interaction order, not response timestamp order.
// Calibration is the recorded prediction available to the original grader.
type conceptReplayEvent struct {
	InvalidatedVersion int
	InteractionID      int64
	RecordedAt         time.Time
	ObservedAt         time.Time
	EventProtocol      string
	Input              interactionInput
	MaxTotal           float64
	PassingScore       float64
	Calibration        *models.CalibrationRecord
	Params             models.BKTParams
}

type conceptReplayState struct {
	BKT        algorithms.BKTState
	Memory     algorithms.FSRSCard
	NextReview time.Time
}

type conceptReplayStep struct {
	InteractionID int64
	State         conceptReplayState
	Partial       bool
	FSRSApplied   bool
	FSRSSkip      string
}

// replayConceptHistory applies the current policies to an ordered,
// single-concept history. It is intentionally pure and does not apply
// placement, curriculum migrations, or other graph-wide writes.
func replayConceptHistory(initial conceptReplayState, events []conceptReplayEvent) ([]conceptReplayStep, error) {
	state := initial
	steps := make([]conceptReplayStep, 0, len(events))
	var previous conceptReplayEvent
	for i, event := range events {
		if event.InteractionID <= 0 || event.RecordedAt.IsZero() || event.ObservedAt.IsZero() || event.ObservedAt.After(event.RecordedAt) {
			return nil, fmt.Errorf("event %d: invalid identity or timestamps", i)
		}
		if i > 0 && (event.RecordedAt.Before(previous.RecordedAt) || (event.RecordedAt.Equal(previous.RecordedAt) && event.InteractionID <= previous.InteractionID)) {
			return nil, fmt.Errorf("event %d: history not strictly ordered", i)
		}
		if !isCognitiveEvidenceActivity(event.Input.ActivityType) || event.Input.HintsRequested < 0 {
			return nil, fmt.Errorf("event %d: invalid activity or hints", i)
		}
		if event.EventProtocol != "legacy_grading_time" && event.EventProtocol != models.LearningEventProtocol {
			return nil, fmt.Errorf("event %d: unknown observation protocol", i)
		}
		if event.EventProtocol == "legacy_grading_time" && !event.ObservedAt.Equal(event.RecordedAt) {
			return nil, fmt.Errorf("event %d: inconsistent legacy timestamp", i)
		}
		for _, p := range []float64{state.BKT.PMastery, event.Params.PLearn, event.Params.PForget, event.Params.PSlip, event.Params.PGuess} {
			if math.IsNaN(p) || math.IsInf(p, 0) || p < 0 || p > 1 {
				return nil, fmt.Errorf("event %d: invalid BKT probability", i)
			}
		}
		var ratio *float64
		if event.Input.AssessmentAttemptID != "" {
			score := event.Input.AssessmentScore
			if math.IsNaN(score) || math.IsInf(score, 0) || !(event.MaxTotal > 0) || math.IsInf(event.MaxTotal, 0) || !(event.PassingScore > 0) || event.PassingScore > event.MaxTotal || score < 0 || score > event.MaxTotal || event.Input.Success != (score >= event.PassingScore) {
				return nil, fmt.Errorf("event %d: invalid frozen assessment evidence", i)
			}
			value := score / event.MaxTotal
			ratio = &value
		}
		state.BKT.PLearn = event.Params.PLearn
		state.BKT.PForget = event.Params.PForget
		state.BKT.PSlip = event.Params.PSlip
		state.BKT.PGuess = event.Params.PGuess
		result, partial := updateBKTWithAssessmentScore(state.BKT, engine.BKTUpdateModeForActivity(models.ActivityType(event.Input.ActivityType)), event.Input.Success, event.Input.HintsRequested, ratio)
		state.BKT = result.State
		rating := fsrsRatingForObservation(event.Input, event.PassingScore, event.MaxTotal, event.Calibration)
		card, applied, reason := applyFSRSObservation(state.Memory, event.Input, event.MaxTotal, rating, event.ObservedAt, event.EventProtocol)
		state.Memory = card
		if applied {
			state.NextReview = event.ObservedAt.Add(time.Duration(card.ScheduledDays) * 24 * time.Hour)
		}
		steps = append(steps, conceptReplayStep{InteractionID: event.InteractionID, State: state, Partial: partial, FSRSApplied: applied, FSRSSkip: reason})
		previous = event
	}
	return steps, nil
}
