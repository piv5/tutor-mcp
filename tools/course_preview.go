package tools

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"reflect"
	"slices"
	"sort"
	"time"
	"tutor-mcp/algorithms"
	"tutor-mcp/engine"
	"tutor-mcp/models"
	"tutor-mcp/store"
)

type replayChange struct {
	Before conceptReplayState `json:"before"`
	After  conceptReplayState `json:"after"`
}

type coursePreview struct {
	ModelVersion  string                  `json:"model_version"`
	HistoryDigest string                  `json:"history_digest"`
	PlanDigest    string                  `json:"plan_digest"`
	Policy        string                  `json:"partial_bkt_policy"`
	GraphVersion  int                     `json:"graph_version"`
	Observations  int                     `json:"observations"`
	Changes       map[string]replayChange `json:"changes"`
}

func storedReplayState(cs *models.ConceptState) conceptReplayState {
	state := conceptReplayState{BKT: algorithms.BKTState{PMastery: cs.PMastery, PLearn: cs.PLearn, PForget: cs.PForget, PSlip: cs.PSlip, PGuess: cs.PGuess}, Memory: algorithms.FSRSCard{State: algorithms.CardState(cs.CardState), Stability: cs.Stability, Difficulty: cs.Difficulty, ElapsedDays: cs.ElapsedDays, ScheduledDays: cs.ScheduledDays, Reps: cs.Reps, Lapses: cs.Lapses}}
	if cs.NextReview != nil {
		state.NextReview = cs.NextReview.UTC()
	}
	if cs.LastReview != nil {
		state.Memory.LastReview = cs.LastReview.UTC()
	}
	return state
}

func previewCourse(ctx context.Context, s store.Store, scope models.TenantScope, domainID string) (*coursePreview, error) {
	learner := scope.LearnerID
	d, err := resolveDomain(ctx, s, learner, domainID)
	if err != nil || d == nil {
		return nil, fmt.Errorf("course not found")
	}
	reader, ok := s.(store.ReplayPhaseReader)
	if !ok {
		return nil, fmt.Errorf("phase history unavailable")
	}
	entries, err := reader.ListReplayPhases(ctx, scope, domainID)
	if err != nil {
		return nil, err
	}
	var revisions []*models.CurriculumSnapshot
	var resets []replayReset
	var allConcepts []string
	conceptSet := map[string]bool{}
	resetsByConcept := map[string][]replayReset{}
	for v := 1; v <= d.GraphVersion; v++ {
		rev, err := s.GetCurriculumSnapshot(ctx, learner, domainID, v)
		if err != nil {
			return nil, err
		}
		if rev == nil || rev.DomainID != domainID || rev.Version != v || rev.CreatedAt.IsZero() || (v > 1 && (rev.ParentVersion != v-1 || !replayTimelineTime(rev.CreatedAt).After(replayTimelineTime(revisions[v-2].CreatedAt)))) {
			return nil, fmt.Errorf("incomplete curriculum history at version %d", v)
		}
		for _, c := range rev.Graph.Concepts {
			if !conceptSet[c] {
				allConcepts = append(allConcepts, c)
				conceptSet[c] = true
			}
		}
		if rev.Reconciliation != nil {
			if rev.Reconciliation.PolicyVersion != "2026-09-curriculum-v1" {
				return nil, fmt.Errorf("unknown curriculum reconciliation policy")
			}
			keys := map[string]string{}
			for _, c := range rev.Concepts {
				keys[c.ID] = c.Key
			}
			for _, id := range rev.Reconciliation.InvalidatedConceptIDs {
				c, ok := keys[id]
				if !ok {
					return nil, fmt.Errorf("unknown invalidated concept %q", id)
				}
				reset := replayReset{At: replayTimelineTime(rev.CreatedAt), Concept: c, Version: v}
				resets = append(resets, reset)
				resetsByConcept[c] = append(resetsByConcept[c], reset)
			}
		}
		revisions = append(revisions, rev)
	}
	if len(revisions) == 0 || !reflect.DeepEqual(revisions[len(revisions)-1].Graph, d.Graph) {
		return nil, fmt.Errorf("current curriculum does not match stored graph")
	}
	revisionAt := func(at time.Time) int {
		return sort.Search(len(revisions), func(i int) bool { return replayTimelineTime(revisions[i].CreatedAt).After(replayTimelineTime(at)) })
	}
	var phases []replayPhaseBoundary
	for _, entry := range entries {
		if revisionAt(entry.At) != entry.GraphVersion {
			return nil, fmt.Errorf("phase history disagrees with curriculum timeline")
		}
		phases = append(phases, replayPhaseBoundary{At: entry.At, Phase: entry.Phase})
	}
	currentPhase, phaseSince := d.Phase, d.PhaseChangedAt
	if currentPhase == "" && phaseSince.IsZero() {
		currentPhase, phaseSince = models.PhaseInstruction, d.CreatedAt
	}
	if len(phases) == 0 || !phases[0].At.Equal(d.CreatedAt) || phases[len(phases)-1].Phase != currentPhase || !phases[len(phases)-1].At.Equal(phaseSince) {
		return nil, fmt.Errorf("incomplete phase history")
	}
	var events []domainReplayEvent
	for _, c := range allConcepts {
		rows, err := loadConceptReplayEvents(ctx, s, scope, domainID, c)
		if err != nil {
			return nil, err
		}
		for _, row := range rows {
			v := revisionAt(row.RecordedAt)
			if v == 0 || !slices.Contains(revisions[v-1].Graph.Concepts, c) {
				return nil, fmt.Errorf("observation %d has no matching curriculum", row.InteractionID)
			}
			history := resetsByConcept[c]
			n := sort.Search(len(history), func(i int) bool { return history[i].Version > v })
			invalidated := 0
			if n < len(history) {
				invalidated = history[n].Version
			}
			if row.InvalidatedVersion != invalidated {
				return nil, fmt.Errorf("observation %d disagrees with curriculum invalidation", row.InteractionID)
			}
			events = append(events, domainReplayEvent{Concept: c, Event: row, Graph: &revisions[v-1].Graph})
		}
	}
	count, err := reader.ReplayObservationCount(ctx, scope, domainID)
	if err != nil {
		return nil, err
	}
	if count != len(events) {
		return nil, fmt.Errorf("course contains observations outside supported history")
	}
	sort.Slice(events, func(i, j int) bool {
		a, b := events[i].Event, events[j].Event
		return replayCursorAdvances(a.RecordedAt, a.InteractionID, b.RecordedAt, b.InteractionID)
	})
	states, err := replayDomainHistory(models.KnowledgeSpace{Concepts: allConcepts}, phases, events, engine.DefaultDiagnosticItemBudget, resets...)
	if err != nil {
		return nil, err
	}
	stored, err := s.GetConceptStatesByDomain(ctx, learner, domainID)
	if err != nil {
		return nil, err
	}
	before := make(map[string]conceptReplayState)
	for _, cs := range stored {
		before[cs.Concept] = storedReplayState(cs)
	}
	digest := sha256.New()
	encoder := json.NewEncoder(digest)
	for _, value := range []any{learner, domainID, revisions, entries} {
		if err := encoder.Encode(value); err != nil {
			return nil, err
		}
	}
	for _, item := range events {
		if err := encoder.Encode(item.Concept); err != nil {
			return nil, err
		}
		if err := encoder.Encode(item.Event); err != nil {
			return nil, err
		}
	}
	result := &coursePreview{ModelVersion: "course-replay-v1", HistoryDigest: fmt.Sprintf("%x", digest.Sum(nil)), Policy: domainReplayBKTPolicy, GraphVersion: d.GraphVersion, Observations: len(events), Changes: map[string]replayChange{}}
	for c, after := range states {
		prior, ok := before[c]
		if !ok {
			prior = initialConceptReplayState(learner, domainID, c)
		}
		if prior != after {
			result.Changes[c] = replayChange{Before: prior, After: after}
		}
	}
	raw, err := json.Marshal(result)
	if err != nil {
		return nil, err
	}
	result.PlanDigest = fmt.Sprintf("%x", sha256.Sum256(raw))
	return result, nil
}

// PostgreSQL persists timestamps at microsecond precision, while curriculum
// JSON retains nanoseconds. Compare boundaries at a common precision.
func replayTimelineTime(at time.Time) time.Time {
	return at.UTC().Truncate(time.Microsecond)
}
