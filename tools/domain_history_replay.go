package tools

import (
	"fmt"
	"slices"
	"time"

	"tutor-mcp/algorithms"
	"tutor-mcp/engine"
	"tutor-mcp/models"
)

// replayPhaseBoundary is an explicitly established phase entry, not a phase
// inferred from the activity. The caller must validate the graph revision
// and completeness of the phase timeline before constructing replay input.
type replayPhaseBoundary struct {
	At    time.Time
	Phase models.Phase
}

type domainReplayEvent struct {
	Concept string
	Graph   *models.KnowledgeSpace
	Event   conceptReplayEvent
}

type replayReset struct {
	At      time.Time
	Concept string
	Version int
}

// Apply persisted curriculum resets in order, including revisions after the
// last response. Placement derived for other concepts survives the reset.
func replayDomainHistory(graph models.KnowledgeSpace, phases []replayPhaseBoundary, events []domainReplayEvent, budget int, resets ...replayReset) (map[string]conceptReplayState, error) {
	if len(phases) == 0 {
		return nil, fmt.Errorf("explicit phase history required")
	}
	for i, phase := range phases {
		if phase.At.IsZero() || (phase.Phase != models.PhaseDiagnostic && phase.Phase != models.PhaseInstruction && phase.Phase != models.PhaseMaintenance) || (i > 0 && !phase.At.After(phases[i-1].At)) {
			return nil, fmt.Errorf("invalid phase boundary %d", i)
		}
	}
	states := make(map[string]conceptReplayState, len(graph.Concepts))
	for _, concept := range graph.Concepts {
		if _, exists := states[concept]; concept == "" || exists {
			return nil, fmt.Errorf("invalid or duplicate graph concept")
		}
		states[concept] = initialConceptReplayState("", "", concept)
	}
	for concept, parents := range graph.Prerequisites {
		if _, ok := states[concept]; !ok {
			return nil, fmt.Errorf("unknown graph concept %q", concept)
		}
		for _, parent := range parents {
			if _, ok := states[parent]; !ok {
				return nil, fmt.Errorf("unknown prerequisite %q", parent)
			}
		}
	}
	phaseIndex := -1
	seen := make(map[string]bool)
	foreign := make(map[string]bool)
	var observations []models.DiagnosticObservation
	applyResets := func(until time.Time) {
		for len(resets) > 0 && (until.IsZero() || !resets[0].At.After(until)) {
			c := resets[0].Concept
			states[c] = initialConceptReplayState("", "", c)
			delete(seen, c)
			delete(foreign, c)
			observations = slices.DeleteFunc(observations, func(obs models.DiagnosticObservation) bool { return obs.Concept == c })
			resets = resets[1:]
		}
	}
	var previous conceptReplayEvent
	for i, item := range events {
		event := item.Event
		applyResets(event.RecordedAt)
		state, ok := states[item.Concept]
		if !ok {
			return nil, fmt.Errorf("event %d: concept not in replay graph", i)
		}
		if i > 0 && !replayCursorAdvances(previous.RecordedAt, previous.InteractionID, event.RecordedAt, event.InteractionID) {
			return nil, fmt.Errorf("event %d: domain history not strictly ordered", i)
		}
		for phaseIndex+1 < len(phases) && !phases[phaseIndex+1].At.After(event.RecordedAt) {
			phaseIndex++
			observations = nil
			foreign = make(map[string]bool, len(seen))
			for concept := range seen {
				foreign[concept] = true
			}
		}
		if phaseIndex < 0 {
			return nil, fmt.Errorf("event %d: no confirmed phase", i)
		}
		steps, err := replayConceptHistory(state, []conceptReplayEvent{event})
		if err != nil {
			return nil, fmt.Errorf("event %d: %w", i, err)
		}
		states[item.Concept] = steps[0].State
		seen[item.Concept] = true
		linkedDiagnostic := event.Input.ActivityType == string(models.ActivityDiagnosticAssessment) && event.Input.AssessmentAttemptID != ""
		qualified := linkedDiagnostic && event.Input.HintsRequested == 0 && phases[phaseIndex].Phase == models.PhaseDiagnostic
		if qualified {
			ratio := event.Input.AssessmentScore / event.MaxTotal
			observations = append(observations, models.DiagnosticObservation{Concept: item.Concept, Success: event.Input.Success, ScoreRatio: &ratio, ObservedAt: event.RecordedAt})
		} else {
			foreign[item.Concept] = true
		}
		if linkedDiagnostic && phases[phaseIndex].Phase == models.PhaseDiagnostic {
			placementStates := make(map[string]*models.ConceptState, len(states))
			for concept, current := range states {
				placementStates[concept] = &models.ConceptState{PMastery: current.BKT.PMastery, PSlip: current.BKT.PSlip, PGuess: current.BKT.PGuess}
			}
			activeGraph := graph
			if item.Graph != nil {
				activeGraph = *item.Graph
			}
			placement := engine.ReplayPlacement(activeGraph, placementStates, observations, budget)
			for concept, estimate := range placement.PersistableEstimates(foreign) {
				current := states[concept]
				current.BKT.PMastery = estimate
				states[concept] = current
			}
		}
		previous = event
	}
	applyResets(time.Time{})
	return states, nil
}

// Ensure the domain replay remains tied to the same current partial policy.
const domainReplayBKTPolicy = algorithms.PartialBKTPolicyVersion
