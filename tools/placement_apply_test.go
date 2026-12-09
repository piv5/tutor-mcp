// Copyright (c) 2026 Arnaud Guiovanna <https://www.aguiovanna.fr>
// SPDX-License-Identifier: MIT

package tools

import (
	"context"
	"encoding/json"
	"testing"
	"tutor-mcp/models"
)

// A successful attempt-linked diagnostic on a dependent concept propagates its
// placement estimate to the prerequisite through record_interaction, writing
// only P(L): the prerequisite never receives an FSRS card.
func TestDiagnosticPlacementPropagatesToPrerequisitesWithoutFSRSCard(t *testing.T) {
	store, deps := setupToolsTest(t)
	ctx := context.Background()
	created := callTool(t, deps, registerInitDomain, "L_owner", "init_domain", map[string]any{
		"name":          "placement",
		"concepts":      []string{"base", "advanced"},
		"prerequisites": map[string][]string{"advanced": {"base"}},
	})
	if created.IsError {
		t.Fatalf("init_domain: %s", resultText(created))
	}
	domainID := decodeResult(t, created)["domain_id"].(string)
	before, err := store.GetConceptStatesByDomain(ctx, "L_owner", domainID)
	if err != nil {
		t.Fatal(err)
	}
	priorBase := -1.0
	for _, cs := range before {
		if cs.Concept == "base" {
			priorBase = cs.PMastery
		}
	}

	prepared := callTool(t, deps, registerPrepareAssessmentAttempt, "L_owner", "prepare_assessment_attempt", map[string]any{
		"domain_id":     domainID,
		"concept":       "advanced",
		"activity_type": "DIAGNOSTIC_ASSESSMENT",
		"observable":    "Cold response without hints",
		"task_text":     "Solve the advanced item independently.",
		"rubric":        json.RawMessage(`{"criteria":[{"id":"correctness","description":"Correct solution","max_score":1}],"passing_score":0.6}`),
	})
	if prepared.IsError {
		t.Fatalf("prepare: %s", resultText(prepared))
	}
	attempt := decodeResult(t, prepared)
	attemptID, _ := attempt["attempt_id"].(string)
	sessionID, _ := attempt["session_id"].(string)
	if submitted := callTool(t, deps, registerSubmitAssessmentAttempt, "L_owner", "submit_assessment_attempt", map[string]any{
		"attempt_id": attemptID, "learner_response": "Independent correct response.",
	}); submitted.IsError {
		t.Fatalf("submit: %s", resultText(submitted))
	}
	recorded := callTool(t, deps, registerRecordInteraction, "L_owner", "record_interaction", map[string]any{
		"domain_id": domainID, "concept": "advanced", "activity_type": "DIAGNOSTIC_ASSESSMENT",
		"success": true, "response_time_seconds": 4.0, "confidence": 0.9,
		"session_id": sessionID, "attempt_id": attemptID,
		"evaluator_id": "host-test-v1", "evaluation_method": "host_llm",
		"rubric_score": json.RawMessage(`{"criteria_scores":[{"id":"correctness","score":1,"evidence":"Independent correct response."}]}`),
	})
	if recorded.IsError {
		t.Fatalf("record_interaction: %s", resultText(recorded))
	}

	for range 2 {
		res := callTool(t, deps, registerGetDecisionReplaySummary, "L_owner", "get_decision_replay_summary", map[string]any{"domain_id": domainID, "preview_course": true})
		if res.IsError {
			t.Fatalf("preview: %s", resultText(res))
		}
		got := decodeResult(t, res)
		if got["observations"] != float64(1) || len(got["changes"].(map[string]any)) != 0 {
			t.Fatalf("runtime/replay mismatch: %#v", got)
		}
	}

	after, err := store.GetConceptStatesByDomain(ctx, "L_owner", domainID)
	if err != nil {
		t.Fatal(err)
	}
	for _, cs := range after {
		if cs.Concept != "base" {
			continue
		}
		if cs.PMastery <= priorBase {
			t.Fatalf("prerequisite estimate was not raised by the successful diagnostic: before=%v after=%v", priorBase, cs.PMastery)
		}
		if cs.CardState != "new" || cs.LastReview != nil || cs.Reps != 0 {
			t.Fatalf("placement created or scheduled an FSRS card on the prerequisite: %+v", cs)
		}
		return
	}
	t.Fatal("prerequisite state missing")
}

func TestCourseReplayMaintenance(t *testing.T) {
	s, deps := setupToolsTest(t)
	ctx := t.Context()
	const learner = "L_owner"
	scope := models.LegacyPrincipal(learner).TenantScope()
	created := callTool(t, deps, registerInitDomain, learner, "init_domain", map[string]any{"name": "maintenance", "prerequisites": map[string][]string{}, "concepts": []string{"a", "b"}})
	if created.IsError {
		t.Fatal(resultText(created))
	}
	domain := decodeResult(t, created)["domain_id"].(string)
	for _, key := range []string{"a", "b"} {
		cs, err := s.GetConceptStateInDomain(ctx, learner, domain, key)
		if err != nil {
			t.Fatal(err)
		}
		cs.PMastery = .42
		if err := s.UpsertConceptState(ctx, cs); err != nil {
			t.Fatal(err)
		}
	}
	preview := func() *coursePreview {
		t.Helper()
		plan, err := previewCourse(ctx, s, scope, domain)
		if err != nil {
			t.Fatal(err)
		}
		return plan
	}
	plan := preview()
	if len(plan.Changes) != 2 {
		t.Fatal(plan)
	}
	apply := func(action string) error { return MaintainCourseModel(ctx, s, scope, domain, action, plan.PlanDigest) }
	if err := MaintainCourseModel(ctx, s, scope, domain, "apply", "stale"); err == nil {
		t.Fatal("accepted stale plan")
	}
	if _, err := s.RawDB().Exec(`CREATE TRIGGER reject_second_replay BEFORE UPDATE ON concept_states WHEN NEW.concept='b' BEGIN SELECT RAISE(ABORT,'injected error'); END`); err != nil {
		t.Fatal(err)
	}
	if err := apply("apply"); err == nil || preview().PlanDigest != plan.PlanDigest {
		t.Fatal("partial transaction after error", err)
	}
	if _, err := s.RawDB().Exec(`DROP TRIGGER reject_second_replay`); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if err := apply("apply"); err != nil {
			t.Fatal(err)
		}
	}
	if len(preview().Changes) != 0 {
		t.Fatal("apply did not converge")
	}
	if err := apply("rollback"); err != nil {
		t.Fatal(err)
	}
	if preview().PlanDigest != plan.PlanDigest {
		t.Fatal("rollback did not restore model")
	}
	if _, err := previewCourse(ctx, s, models.LegacyPrincipal("other").TenantScope(), domain); err == nil {
		t.Fatal("cross-learner preview succeeded")
	}
}
