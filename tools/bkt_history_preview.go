package tools

import (
	"context"
	"fmt"
	"sort"
	"time"

	"tutor-mcp/algorithms"
	assessmentrules "tutor-mcp/assessment"
	"tutor-mcp/engine"
	"tutor-mcp/models"
	"tutor-mcp/store"
)

// previewBKTHistory reads one concept in the caller's authorized domain.
// It compares fixed-reference policies; this is not a migration or a
// reconstruction of graph propagation or historical collective parameters.
func previewBKTHistory(ctx context.Context, s store.Store, learnerID, domainID, concept string) (map[string]any, error) {
	if learnerID == "" || domainID == "" || concept == "" {
		return nil, fmt.Errorf("explicit learner, domain and concept required")
	}
	rows, err := s.GetInteractionsSinceInDomain(ctx, learnerID, domainID, time.Unix(0, 0).UTC())
	if err != nil {
		return nil, err
	}
	var selected []*models.Interaction
	for _, row := range rows {
		if row != nil && row.LearnerID == learnerID && row.DomainID == domainID && row.Concept == concept {
			selected = append(selected, row)
		}
	}
	sort.Slice(selected, func(i, j int) bool {
		if selected[i].CreatedAt.Equal(selected[j].CreatedAt) {
			return selected[i].ID < selected[j].ID
		}
		return selected[i].CreatedAt.Before(selected[j].CreatedAt)
	})
	events := make([]engine.BKTReplayEvent, 0, len(selected))
	missing := 0
	linked := 0
	ids := make([]int64, 0, len(selected))
	for _, row := range selected {
		if !isCognitiveEvidenceActivity(row.ActivityType) {
			continue
		}
		event := engine.BKTReplayEvent{Activity: models.ActivityType(row.ActivityType), Success: row.Success, HintsRequested: row.HintsRequested}
		if row.AssessmentAttemptID != "" {
			attempt, err := s.GetAssessmentAttempt(ctx, learnerID, row.AssessmentAttemptID)
			if err != nil {
				return nil, fmt.Errorf("load replay assessment: %w", err)
			}
			if attempt == nil || attempt.DomainID != domainID || attempt.ConceptID != concept ||
				attempt.ActivityType != row.ActivityType || attempt.Status != models.AssessmentAttemptEvaluated ||
				attempt.CurriculumInvalidatedVersion != 0 {
				return nil, fmt.Errorf("ineligible assessment in replay history")
			}
			linked++
			if rubric, err := assessmentrules.ParseRubric(attempt.RubricJSON); err == nil {
				maximum := 0.0
				for _, criterion := range rubric.Criteria {
					maximum += criterion.MaxScore
				}
				if maximum > 0 && attempt.Score >= 0 && attempt.Score <= maximum {
					ratio := attempt.Score / maximum
					event.ScoreRatio = &ratio
				}
			}
			if event.ScoreRatio == nil {
				missing++
			}
		}
		events = append(events, event)
		ids = append(ids, row.ID)
	}
	ref := models.BKTReferenceParams()
	initial := algorithms.BKTState{PMastery: .1, PLearn: ref.PLearn, PForget: ref.PForget, PSlip: ref.PSlip, PGuess: ref.PGuess}
	binary, err := engine.ReplayBKTHistory(initial, events, engine.BinaryBKTPolicyVersion)
	if err != nil {
		return nil, err
	}
	partial, err := engine.ReplayBKTHistory(initial, events, algorithms.PartialBKTPolicyVersion)
	if err != nil {
		return nil, err
	}
	return map[string]any{
		"mode":                       "read_only_fixed_reference_counterfactual",
		"interaction_ids":            ids,
		"linked_assessments":          linked,
		"linked_without_score_ratio": missing,
		"binary":                     binary,
		"partial":                    partial,
		"initial_mastery":            initial.PMastery,
		"migration_ready":            false,
	}, nil
}
