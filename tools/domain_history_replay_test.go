package tools

import (
	"reflect"
	"testing"
	"time"

	"tutor-mcp/algorithms"
	"tutor-mcp/models"
)

func TestReplayDomainHistoryPlacement(t *testing.T) {
	at := time.Date(2026, 12, 9, 0, 0, 0, 0, time.UTC)
	graph := models.KnowledgeSpace{
		Concepts:      []string{"base", "advanced", "unrelated"},
		Prerequisites: map[string][]string{"advanced": {"base"}},
	}
	phases := []replayPhaseBoundary{{At: at, Phase: models.PhaseDiagnostic}}
	diagnostic := func(id int64, score float64) domainReplayEvent {
		stamp := at.Add(time.Duration(id) * time.Minute)
		return domainReplayEvent{
			Concept: "advanced",
			Event: conceptReplayEvent{
				InteractionID: id,
				RecordedAt:    stamp,
				ObservedAt:    stamp,
				EventProtocol: "legacy_grading_time",
				Input:         interactionInput{ActivityType: string(models.ActivityDiagnosticAssessment), AssessmentAttemptID: "a", AssessmentScore: score, Success: score == 5},
				MaxTotal:      5,
				PassingScore:  5,
				Params:        models.BKTReferenceParams(),
			},
		}
	}

	mixed, err := replayDomainHistory(graph, phases, []domainReplayEvent{diagnostic(1, 4)}, 12)
	if err != nil {
		t.Fatal(err)
	}
	if mixed["advanced"].BKT.PMastery <= 0.5 || mixed["base"].BKT.PMastery != 0.1 || mixed["unrelated"].BKT.PMastery != 0.1 {
		t.Fatalf("mixed observation must affect only its tested concept: %+v", mixed)
	}
	if mixed["advanced"].Memory.State != algorithms.New {
		t.Fatal("mixed diagnostic must not create a memory card")
	}

	full, err := replayDomainHistory(graph, phases, []domainReplayEvent{diagnostic(1, 5)}, 12)
	if err != nil {
		t.Fatal(err)
	}
	if full["base"].BKT.PMastery <= 0.5 || full["unrelated"].BKT.PMastery != 0.1 || full["base"].Memory.State != algorithms.New {
		t.Fatalf("full success must propagate mastery without creating prerequisite cards: %+v", full)
	}
	practice := diagnostic(1, 5)
	practice.Concept = "base"
	practice.Event.Input = interactionInput{ActivityType: string(models.ActivityPractice), Success: true}
	alone, err := replayDomainHistory(graph, phases, []domainReplayEvent{practice}, 12)
	if err != nil {
		t.Fatal(err)
	}
	events := []domainReplayEvent{practice, diagnostic(2, 5)}
	combined, err := replayDomainHistory(graph, phases, events, 12)
	if err != nil {
		t.Fatal(err)
	}
	if combined["base"] != alone["base"] {
		t.Fatal("placement overwrote independently practiced concept")
	}
	again, err := replayDomainHistory(graph, phases, events, 12)
	if err != nil || !reflect.DeepEqual(combined, again) {
		t.Fatalf("domain replay must be deterministic: %v", err)
	}
	if _, err := replayDomainHistory(graph, nil, events, 12); err == nil {
		t.Fatal("missing phase history must be rejected")
	}
	if _, err := replayDomainHistory(graph, phases, []domainReplayEvent{events[1], events[0]}, 12); err == nil {
		t.Fatal("out-of-order domain history must be rejected")
	}
}

func TestCurriculumResetAfterLastObservation(t *testing.T) {
	at := time.Unix(100, 0).UTC()
	graph := models.KnowledgeSpace{Concepts: []string{"a", "b"}}
	diagnostic := domainReplayEvent{Concept: "b", Graph: &models.KnowledgeSpace{Concepts: graph.Concepts, Prerequisites: map[string][]string{"b": {"a"}}}, Event: conceptReplayEvent{InteractionID: 1, RecordedAt: at, ObservedAt: at, EventProtocol: "legacy_grading_time", Input: interactionInput{ActivityType: string(models.ActivityDiagnosticAssessment), AssessmentAttemptID: "frozen", AssessmentScore: 1, Success: true}, PassingScore: 1, MaxTotal: 1, Params: models.BKTReferenceParams()}}
	states, err := replayDomainHistory(graph, []replayPhaseBoundary{{At: at, Phase: models.PhaseDiagnostic}}, []domainReplayEvent{diagnostic}, 12, replayReset{At: at.Add(time.Second), Concept: "b", Version: 2})
	if err != nil || states["a"].BKT.PMastery <= .5 || states["b"] != initialConceptReplayState("", "", "b") {
		t.Fatal(states, err)
	}
}
