// Copyright (c) 2026 Arnaud Guiovanna
// SPDX-License-Identifier: MIT

package tools

import (
	"testing"

	"tutor-mcp/models"
)

func TestCompleteAssessmentTurnRollbackAndReplay(t *testing.T) {
	s, deps, ctx, actor, domain, _ := pedagogicalTurnFixture(t)
	call := func(name string, args map[string]any) map[string]any {
		t.Helper()
		res := callTool(t, deps, RegisterTools, actor.LearnerID, name, args)
		if res.IsError {
			t.Fatalf("%s: %s", name, resultText(res))
		}
		return decodeResult(t, res)
	}
	out := callNextActivity(t, deps, actor.LearnerID, map[string]any{"domain_id": domain.ID})
	if out.IsError {
		t.Fatal(resultText(out))
	}
	id := decisionIDOf(decodeResult(t, out))
	decision, err := s.GetPedagogicalDecision(ctx, actor.TenantScope(), id)
	if err != nil {
		t.Fatal(err)
	}
	attemptID := call("prepare_assessment_attempt", map[string]any{
		"decision_id": id, "session_id": decision.SessionID, "domain_id": domain.ID,
		"activity_type": decision.Contract.RecommendedActivityType, "concept": decision.Contract.TargetConcept,
		"observable": "Explain the result", "task_text": "Explain why the result follows",
		"rubric": map[string]any{"criteria": []map[string]any{
			{"id": "result", "description": "Explains the result", "max_score": 1},
		}, "passing_score": 1},
	})["attempt_id"].(string)
	in := map[string]any{
		"attempt_id": attemptID, "learner_response": "The result follows from the premise", "evaluator_id": "test-host",
		"prepare_next": true, "idempotency_key": "assessment-completion", "rubric_score": map[string]any{},
	}
	if res := callTool(t, deps, RegisterTools, actor.LearnerID, completeAssessmentTurnTool, in); !res.IsError {
		t.Fatal("invalid evaluation was accepted")
	}
	attempt, err := s.GetAssessmentAttempt(ctx, actor.LearnerID, attemptID)
	if err != nil || attempt.Status != models.AssessmentAttemptPrepared {
		t.Fatalf("submission survived rollback: attempt=%+v err=%v", attempt, err)
	}
	in["rubric_score"] = map[string]any{"criteria_scores": []map[string]any{
		{"id": "result", "score": 1, "evidence": "Explains the result from the premise"},
	}}
	first := call(completeAssessmentTurnTool, in)
	evaluation := first["evaluation"].(map[string]any)
	if evaluation["derived_success"] != true || evaluation["evaluation_trusted"] != false {
		t.Fatalf("unexpected evaluation: %v", evaluation)
	}
	nextID := decisionIDOf(first["next_turn"].(map[string]any)["decision"].(map[string]any))
	if nextID == "" || nextID == id {
		t.Fatalf("missing new decision: %v", first)
	}
	second := call(completeAssessmentTurnTool, in)
	if replayID := decisionIDOf(second["next_turn"].(map[string]any)["decision"].(map[string]any)); replayID != nextID {
		t.Fatalf("retry selected a different decision: %s != %s", replayID, nextID)
	}
	var events int
	if err := s.RawDB().QueryRow("SELECT COUNT(*) FROM learning_events WHERE kind = 'response'").Scan(&events); err != nil || events != 1 {
		t.Fatalf("response event count=%d, err=%v", events, err)
	}
}

func TestUnboundConversationContextOffersExistingTraining(t *testing.T) {
	_, deps, _, actor, domain, _ := pedagogicalTurnFixture(t)
	res := callTool(t, deps, RegisterTools, actor.LearnerID, "get_conversation_context", map[string]any{})
	if res.IsError {
		t.Fatal(resultText(res))
	}
	out := decodeResult(t, res)
	if out["domain_id"] != "" || out["needs_selection"] != true || out["selection_reason"] != "conversation_unbound" {
		t.Fatalf("unexpected unbound context: %v", out)
	}
	for _, item := range out["training_choices"].([]any) {
		if item.(map[string]any)["domain_id"] == domain.ID {
			return
		}
	}
	t.Fatalf("existing training absent: %v", out)
}

func TestCompleteAssessmentTurnFinalizesSavedItems(t *testing.T) {
	s, deps, ctx, actor, domain, _ := pedagogicalTurnFixture(t)
	call := func(name string, args map[string]any) map[string]any {
		t.Helper()
		res := callTool(t, deps, RegisterTools, actor.LearnerID, name, args)
		if res.IsError {
			t.Fatalf("%s: %s", name, resultText(res))
		}
		return decodeResult(t, res)
	}
	out := callNextActivity(t, deps, actor.LearnerID, map[string]any{"domain_id": domain.ID})
	if out.IsError {
		t.Fatal(resultText(out))
	}
	id := decisionIDOf(decodeResult(t, out))
	decision, err := s.GetPedagogicalDecision(ctx, actor.TenantScope(), id)
	if err != nil {
		t.Fatal(err)
	}
	attemptID := call("prepare_assessment_attempt", map[string]any{
		"decision_id": id, "session_id": decision.SessionID, "domain_id": domain.ID,
		"activity_type": decision.Contract.RecommendedActivityType, "concept": decision.Contract.TargetConcept,
		"item_ids": []string{"first", "second"}, "observable": "Explain both steps", "task_text": "Give the premise, then the result.",
		"rubric": map[string]any{"criteria": []map[string]any{
			{"id": "result", "description": "Explains the result", "max_score": 1},
		}, "passing_score": 1},
	})["attempt_id"].(string)
	in := map[string]any{
		"attempt_id": attemptID, "finalize_items": true, "evaluator_id": "test-host", "idempotency_key": "finalize-saved-items",
		"rubric_score": map[string]any{"criteria_scores": []map[string]any{
			{"id": "result", "score": 1, "evidence": "Explains the result from the premise"},
		}},
	}
	call("submit_assessment_attempt", map[string]any{"attempt_id": attemptID, "item_id": "first", "learner_response": "Premise"})
	if res := callTool(t, deps, RegisterTools, actor.LearnerID, completeAssessmentTurnTool, in); !res.IsError {
		t.Fatal("incomplete attempt was finalized")
	}
	call("submit_assessment_attempt", map[string]any{"attempt_id": attemptID, "item_id": "second", "learner_response": "Result follows from premise"})
	outcome := call(completeAssessmentTurnTool, in)
	if outcome["evaluation"].(map[string]any)["derived_success"] != true {
		t.Fatalf("unexpected result: %v", outcome)
	}
}
