package tools

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"time"

	"tutor-mcp/models"
	"tutor-mcp/store"
)

type CourseReplayStore interface {
	WithCourseReplay(context.Context, models.TenantScope, string, func(context.Context, store.Store, string) (string, error)) error
}

type replayCheckpoint struct {
	RolledBack bool
	Plan       coursePreview
	Written    map[string]time.Time
}

// MaintainCourseModel is an operator entry point. Apply binds the operation
// to the exact preview. Rollback binds it to the saved pre-apply image.
func MaintainCourseModel(ctx context.Context, db CourseReplayStore, scope models.TenantScope, domain, action, digest string) error {
	if domain == "" || digest == "" || (action != "apply" && action != "rollback") {
		return fmt.Errorf("explicit domain, action and plan digest required")
	}
	return db.WithCourseReplay(ctx, scope, domain, func(ctx context.Context, s store.Store, raw string) (string, error) {
		plan, err := previewCourse(ctx, s, scope, domain)
		if err != nil {
			return "", err
		}
		var checkpoint replayCheckpoint
		if raw != "" {
			if err := json.Unmarshal([]byte(raw), &checkpoint); err != nil {
				return "", err
			}
		}
		if action == "rollback" {
			if checkpoint.RolledBack && checkpoint.Plan.PlanDigest == digest && plan.PlanDigest == digest {
				return raw, nil
			}
			if checkpoint.Plan.PlanDigest != digest || checkpoint.Plan.HistoryDigest != plan.HistoryDigest || len(plan.Changes) != 0 {
				return "", fmt.Errorf("stale rollback checkpoint")
			}
			plan = &checkpoint.Plan
		} else {
			if len(plan.Changes) == 0 && (plan.PlanDigest == digest || (checkpoint.Plan.PlanDigest == digest && checkpoint.Plan.HistoryDigest == plan.HistoryDigest)) {
				return raw, nil
			}
			if plan.PlanDigest != digest {
				return "", fmt.Errorf("stale replay preview")
			}
			checkpoint = replayCheckpoint{Plan: *plan, Written: map[string]time.Time{}}
		}
		for _, c := range slices.Sorted(maps.Keys(plan.Changes)) {
			cs, err := s.GetConceptStateInDomain(ctx, scope.LearnerID, domain, c)
			if err != nil {
				return "", err
			}
			change := plan.Changes[c]
			from, to := change.Before, change.After
			if action == "rollback" {
				from, to = to, from
				if !cs.UpdatedAt.Equal(checkpoint.Written[c]) {
					return "", fmt.Errorf("state changed since replay")
				}
			}
			if storedReplayState(cs) != from {
				return "", fmt.Errorf("concurrent state change")
			}
			cs.PMastery, cs.PLearn, cs.PForget, cs.PSlip, cs.PGuess = to.BKT.PMastery, to.BKT.PLearn, to.BKT.PForget, to.BKT.PSlip, to.BKT.PGuess
			card := to.Memory
			cs.Stability, cs.Difficulty = card.Stability, card.Difficulty
			cs.ElapsedDays, cs.ScheduledDays, cs.Reps, cs.Lapses = card.ElapsedDays, card.ScheduledDays, card.Reps, card.Lapses
			cs.CardState = string(card.State)
			cs.LastReview, cs.NextReview = nil, nil
			if !card.LastReview.IsZero() {
				cs.LastReview = &card.LastReview
			}
			if !to.NextReview.IsZero() {
				cs.NextReview = &to.NextReview
			}
			if err := s.UpsertConceptState(ctx, cs); err != nil {
				return "", err
			}
			if action == "apply" {
				written, err := s.GetConceptStateInDomain(ctx, scope.LearnerID, domain, c)
				if err != nil {
					return "", err
				}
				checkpoint.Written[c] = written.UpdatedAt
			}
		}
		checkpoint.RolledBack = action == "rollback"
		encoded, err := json.Marshal(checkpoint)
		return string(encoded), err
	})
}
