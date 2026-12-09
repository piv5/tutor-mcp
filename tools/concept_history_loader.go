package tools

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"tutor-mcp/algorithms"
	assessmentrules "tutor-mcp/assessment"
	"tutor-mcp/models"
	"tutor-mcp/store"
)

const conceptReplayPageSize = 500

// replaySnapshotEvidence is the subset of immutable runtime audit fields
// required to replay a cognitive observation with its recorded parameters.
type replaySnapshotEvidence struct {
	Params        *models.BKTParams `json:"bkt_effective_params"`
	ObservedAt    time.Time         `json:"fsrs_observation_at"`
	EventProtocol string            `json:"learning_event_protocol"`
	Success       *bool             `json:"success"`
	Hints         *int              `json:"hints_requested"`
}

// loadConceptReplayEvents must run in a caller-authorized tenant read
// transaction. It reads all pages and rejects incomplete histories.
func loadConceptReplayEvents(ctx context.Context, s store.Store, scope models.TenantScope, domainID, concept string) ([]conceptReplayEvent, error) {
	learnerID := scope.LearnerID
	if learnerID == "" || domainID == "" || concept == "" {
		return nil, fmt.Errorf("explicit learner, domain and concept required")
	}
	reader, ok := s.(store.ReplayHistoryReader)
	if !ok {
		return nil, fmt.Errorf("store does not support paginated replay history")
	}
	var selected []*models.Interaction
	var afterTime time.Time
	var afterID int64
	for {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		rows, err := reader.ListReplayInteractions(ctx, scope, domainID, concept, afterTime, afterID, conceptReplayPageSize)
		if err != nil {
			return nil, err
		}
		if len(rows) > conceptReplayPageSize {
			return nil, fmt.Errorf("oversized interaction page")
		}
		for _, row := range rows {
			if row == nil || row.LearnerID != learnerID || row.DomainID != domainID || row.Concept != concept {
				return nil, fmt.Errorf("interaction scope mismatch")
			}
			if !replayCursorAdvances(afterTime, afterID, row.CreatedAt, row.ID) {
				return nil, fmt.Errorf("interaction cursor did not advance")
			}
			afterTime, afterID = row.CreatedAt, row.ID
			if isCognitiveEvidenceActivity(row.ActivityType) {
				selected = append(selected, row)
			}
		}
		if len(rows) < conceptReplayPageSize {
			break
		}
	}

	byID := make(map[int64]*models.PedagogicalSnapshot)
	afterTime, afterID = time.Time{}, 0
	for {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		snapshots, err := reader.ListReplaySnapshots(ctx, scope, domainID, concept, afterTime, afterID, conceptReplayPageSize)
		if err != nil {
			return nil, err
		}
		if len(snapshots) > conceptReplayPageSize {
			return nil, fmt.Errorf("oversized snapshot page")
		}
		for _, snapshot := range snapshots {
			if snapshot == nil || snapshot.LearnerID != learnerID || snapshot.DomainID != domainID || snapshot.Concept != concept {
				return nil, fmt.Errorf("snapshot scope mismatch")
			}
			if !replayCursorAdvances(afterTime, afterID, snapshot.CreatedAt, snapshot.ID) {
				return nil, fmt.Errorf("snapshot cursor did not advance")
			}
			afterTime, afterID = snapshot.CreatedAt, snapshot.ID
			if snapshot.CurriculumInvalidatedVersion < 0 {
				return nil, fmt.Errorf("orphaned pedagogical snapshot %d", snapshot.ID)
			}
			if byID[snapshot.InteractionID] != nil {
				return nil, fmt.Errorf("duplicate historical snapshot")
			}
			byID[snapshot.InteractionID] = snapshot
		}
		if len(snapshots) < conceptReplayPageSize {
			break
		}
	}
	events := make([]conceptReplayEvent, 0, len(selected))
	for _, row := range selected {
		snapshot := byID[row.ID]
		if snapshot == nil || snapshot.ActivityType != row.ActivityType {
			return nil, fmt.Errorf("interaction %d: missing matching snapshot", row.ID)
		}
		delete(byID, row.ID)
		event, err := loadConceptReplayEvent(ctx, s, row, snapshot)
		if err != nil {
			return nil, fmt.Errorf("interaction %d: %w", row.ID, err)
		}
		events = append(events, event)
	}
	if len(byID) != 0 {
		return nil, fmt.Errorf("unmatched current snapshots; adjudicated or incomplete history requires explicit handling")
	}
	return events, nil
}

func loadConceptReplayEvent(ctx context.Context, s store.Store, row *models.Interaction, snapshot *models.PedagogicalSnapshot) (conceptReplayEvent, error) {
	var evidence replaySnapshotEvidence
	if err := json.Unmarshal([]byte(snapshot.ObservationJSON), &evidence); err != nil {
		return conceptReplayEvent{}, err
	}
	if evidence.Params == nil || evidence.Success == nil || evidence.Hints == nil || *evidence.Success != row.Success || *evidence.Hints != row.HintsRequested {
		return conceptReplayEvent{}, fmt.Errorf("missing or contradictory snapshot evidence")
	}
	if row.BKTSlip == nil || row.BKTGuess == nil || *row.BKTSlip != evidence.Params.PSlip || *row.BKTGuess != evidence.Params.PGuess {
		return conceptReplayEvent{}, fmt.Errorf("missing or contradictory effective BKT parameters")
	}
	event := conceptReplayEvent{
		InteractionID:      row.ID,
		InvalidatedVersion: snapshot.CurriculumInvalidatedVersion,
		RecordedAt:         row.CreatedAt,
		ObservedAt:         evidence.ObservedAt,
		EventProtocol:      evidence.EventProtocol,
		Input: interactionInput{
			ActivityType:        row.ActivityType,
			Success:             row.Success,
			HintsRequested:      row.HintsRequested,
			AssessmentAttemptID: row.AssessmentAttemptID,
		},
		Params: *evidence.Params,
	}
	// PostgreSQL retains microseconds in the interaction row while the
	// immutable JSON may retain the original nanoseconds.
	if event.EventProtocol == "legacy_grading_time" && event.ObservedAt.Truncate(time.Microsecond).Equal(row.CreatedAt) {
		event.ObservedAt = row.CreatedAt.UTC()
	}
	if row.AssessmentAttemptID != "" {
		attempt, err := s.GetAssessmentAttempt(ctx, row.LearnerID, row.AssessmentAttemptID)
		if err != nil {
			return conceptReplayEvent{}, err
		}
		if attempt == nil || attempt.LearnerID != row.LearnerID || attempt.DomainID != row.DomainID || attempt.ConceptID != row.Concept || attempt.ActivityType != row.ActivityType || attempt.Status != models.AssessmentAttemptEvaluated || attempt.CurriculumInvalidatedVersion != snapshot.CurriculumInvalidatedVersion || attempt.SubmittedAt == nil || attempt.EvaluatedAt == nil {
			return conceptReplayEvent{}, fmt.Errorf("ineligible assessment")
		}
		rubric, err := assessmentrules.ParseRubric(attempt.RubricJSON)
		if err != nil {
			return conceptReplayEvent{}, err
		}
		score, err := assessmentrules.EvaluateJSON(rubric, row.RubricScoreJSON)
		if err != nil {
			return conceptReplayEvent{}, err
		}
		// Current interactions may project accepted reviews. Do not mix a
		// revised assessment with the original snapshot or raw host score.
		if score.Total != attempt.Score || score.Passed != attempt.Passed || score.Passed != row.Success || row.RubricScoreJSON != attempt.RubricScoreJSON {
			return conceptReplayEvent{}, fmt.Errorf("adjudicated or contradictory assessment")
		}
		maximum, ok := score.Score["max_total"].(float64)
		if !ok {
			return conceptReplayEvent{}, fmt.Errorf("missing canonical rubric maximum")
		}
		event.MaxTotal = maximum
		event.PassingScore = rubric.PassingScore
		event.Input.AssessmentScore = score.Total
		if event.EventProtocol == models.LearningEventProtocol && !event.ObservedAt.Equal(*attempt.SubmittedAt) {
			return conceptReplayEvent{}, fmt.Errorf("response timestamp differs from frozen assessment")
		}
	}
	if row.Success && row.CalibrationID != "" {
		calibration, err := s.GetCalibrationRecord(ctx, row.CalibrationID, row.LearnerID)
		if err != nil {
			return conceptReplayEvent{}, err
		}
		if calibration == nil || calibration.LearnerID != row.LearnerID || calibration.ConceptID != row.Concept || calibration.DomainID != row.DomainID || calibration.CreatedAt.After(row.CreatedAt) {
			return conceptReplayEvent{}, fmt.Errorf("missing or invalid calibration")
		}
		event.Calibration = calibration
	}
	return event, nil
}

// initialConceptReplayState uses the same canonical bootstrap as live state.
func initialConceptReplayState(learnerID, domainID, concept string) conceptReplayState {
	cs := models.NewConceptStateInDomain(learnerID, domainID, concept)
	return conceptReplayState{
		BKT:    algorithms.BKTState{PMastery: cs.PMastery, PLearn: cs.PLearn, PForget: cs.PForget, PSlip: cs.PSlip, PGuess: cs.PGuess},
		Memory: algorithms.FSRSCard{State: algorithms.CardState(cs.CardState), Stability: cs.Stability, Difficulty: cs.Difficulty},
	}
}

// replayCursorAdvances validates the exclusive lexicographic cursor.
func replayCursorAdvances(previousTime time.Time, previousID int64, nextTime time.Time, nextID int64) bool {
	return nextID > 0 && !nextTime.IsZero() && (nextTime.After(previousTime) || (nextTime.Equal(previousTime) && nextID > previousID))
}
