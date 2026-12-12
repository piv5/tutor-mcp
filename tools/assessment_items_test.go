package tools

import (
	"bytes"
	"encoding/json"
	"log/slog"
	"reflect"
	"strings"
	"testing"

	"tutor-mcp/models"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func TestMultipartAssessmentResumesAtNextFrozenItem(t *testing.T) {
	s, deps, ctx, principal, domain, _ := pedagogicalTurnFixture(t)
	learner := principal.LearnerID
	var logs bytes.Buffer
	deps.Logger = slog.New(slog.NewJSONHandler(&logs, nil))
	call := func(actor, name string, args map[string]any, wantError bool) *mcp.CallToolResult {
		t.Helper()
		result := callTool(t, deps, RegisterTools, actor, name, args)
		if result.IsError != wantError {
			t.Fatalf("%s error=%v, want %v: %s", name, result.IsError, wantError, resultText(result))
		}
		return result
	}
	prepare := func(ids []string, wantError bool) *mcp.CallToolResult {
		t.Helper()
		return call(learner, "prepare_assessment_attempt", map[string]any{
			"domain_id": domain.ID, "concept": "premise", "activity_type": "DIAGNOSTIC_ASSESSMENT", "observable": "Identify premises",
			"task_text": "Identify the premise in each of the three examples.", "item_ids": ids,
			"rubric": json.RawMessage(`{"criteria":[{"id":"correct","description":"Correct premises","max_score":3}],"passing_score":3}`),
		}, wantError)
	}
	prepare([]string{"first", "first"}, true)
	frozen := []string{"first", "second", "third"}
	receipt := decodeResult(t, prepare(frozen, false))
	attemptID := receipt["attempt_id"].(string)
	before, err := s.GetConceptStateInDomain(ctx, learner, domain.ID, "premise")
	if err != nil {
		t.Fatal(err)
	}
	saveItem := func(actor, item, response string, wantError bool) *mcp.CallToolResult {
		t.Helper()
		return call(actor, "submit_assessment_attempt", map[string]any{
			"attempt_id": attemptID, "item_id": item, "learner_response": response,
		}, wantError)
	}
	finalize := func(wantError bool) *mcp.CallToolResult {
		t.Helper()
		return call(learner, "submit_assessment_attempt", map[string]any{
			"attempt_id": attemptID, "finalize_items": true,
		}, wantError)
	}
	saveItem("L_attacker", "first", "foreign answer", true)
	saveItem(learner, "second", "out of order", true)
	if result := decodeResult(t, saveItem(learner, "first", "Answer one", false)); result["next_item_id"] != "second" || result["item_committed"] != true ||
		result["item_number"] != float64(1) || result["next_item_number"] != float64(2) || result["item_already_committed"] != false {
		t.Fatalf("unexpected first receipt: %v", result)
	}
	saveItem(learner, "first", "different answer", true)
	if result := decodeResult(t, saveItem(learner, "first", "Answer one", false)); result["item_already_committed"] != true {
		t.Fatalf("expected a repeated item receipt: %v", result)
	}
	second := map[string]any{"attempt_id": attemptID, "item_id": "second", "learner_response": "Answer two", "idempotency_key": "private-retry-key"}
	call(learner, "submit_assessment_attempt", second, false)
	call(learner, "submit_assessment_attempt", second, false)
	finalize(true)
	call(learner, "submit_assessment_attempt", map[string]any{
		"attempt_id": attemptID, "learner_response": "replacement answer",
	}, true)

	// callTool uses a fresh MCP connection and sends no conversation or attempt ID.
	unbound := decodeResult(t, call(learner, "get_conversation_context", map[string]any{}, false))
	if unbound["selection_reason"] != "conversation_unbound" || unbound["domain_id"] != "" {
		t.Fatalf("unexpected unbound context: %v", unbound)
	}
	call(learner, "prepare_pedagogical_turn", map[string]any{"domain_id": domain.ID, "mode": "activity"}, true)
	recovered := call(learner, "prepare_pedagogical_turn", map[string]any{"domain_id": domain.ID}, false)
	var turn models.PedagogicalTurn
	if err := json.Unmarshal([]byte(resultText(recovered)), &turn); err != nil || turn.Attempt == nil || turn.Attempt.ID != attemptID || turn.Attempt.SubmittedAt != nil {
		t.Fatalf("prepared attempt was not recovered: %v", err)
	}
	progress := turn.Attempt.Items
	if progress == nil || !reflect.DeepEqual(progress.ItemIDs, frozen) || progress.NextItemID != "third" ||
		len(progress.Responses) != 2 || progress.Responses[0].ResponseText != "Answer one" || progress.Responses[1].ResponseText != "Answer two" {
		t.Fatalf("unexpected recovered progress: %#v", progress)
	}
	last := decodeResult(t, saveItem(learner, "third", "Answer three", false))
	if last["ready_to_finalize"] != true {
		t.Fatalf("expected complete items: %v", last)
	}
	finished := decodeResult(t, finalize(false))
	stored, err := s.GetAssessmentAttempt(ctx, learner, attemptID)
	if err != nil || stored.Status != models.AssessmentAttemptSubmitted || stored.SubmittedAt == nil || finished["response_content_hash"] != stored.ResponseContentHash {
		t.Fatalf("expected submitted original response: %v", err)
	}
	var responses []models.AssessmentItemResponse
	if err := json.Unmarshal([]byte(stored.ResponseText), &responses); err != nil || len(responses) != 3 || responses[2].ResponseText != "Answer three" {
		t.Fatalf("unexpected finalized answers: %v", err)
	}
	after, err := s.GetConceptStateInDomain(ctx, learner, domain.ID, "premise")
	if err != nil || !reflect.DeepEqual(before, after) {
		t.Fatalf("item capture or finalization changed mastery before grading: %v", err)
	}
	grading := map[string]any{
		"attempt_id": attemptID, "session_id": stored.SessionID, "domain_id": domain.ID, "concept": "premise",
		"activity_type": "DIAGNOSTIC_ASSESSMENT", "success": true, "response_time_seconds": 4.0, "confidence": 0.9,
		"evaluation_method": "host_llm", "evaluator_id": "test-evaluator",
		"rubric_score":    json.RawMessage(`{"criteria_scores":[{"id":"correct","score":3,"evidence":"All three premises identified."}]}`),
		"idempotency_key": "private-grading-key",
	}
	call(learner, "record_interaction", grading, false)
	call(learner, "record_interaction", grading, false)
	observations, err := s.GetRecentInteractionsByDomain(ctx, learner, domain.ID, 10)
	if err != nil || len(observations) != 1 || observations[0].AssessmentAttemptID != attemptID {
		t.Fatalf("expected one graded observation for the entire assessment: %v, %d rows", err, len(observations))
	}

	var events []map[string]any
	for _, line := range bytes.Split(bytes.TrimSpace(logs.Bytes()), []byte("\n")) {
		var event map[string]any
		if err := json.Unmarshal(line, &event); err != nil {
			t.Fatal(err)
		}
		if event["msg"] == "MCP tool completed" {
			events = append(events, event)
		}
	}
	ref := assessmentDiagnosticRef(ctx, attemptID)
	if ref == "" {
		t.Fatal("expected a stable reference for the generated attempt")
	}
	assertEvent := func(want map[string]any) {
		t.Helper()
		for _, event := range events {
			matches := true
			for key, expected := range want {
				matches = matches && event[key] == expected
			}
			if matches {
				return
			}
		}
		t.Errorf("missing event matching %v; logged %v", want, events)
	}
	for _, want := range []map[string]any{
		{"assessment_action": "attempt_prepared", "assessment_ref": ref, "item_count": float64(3)},
		{"assessment_action": "item_saved", "assessment_ref": ref, "item_number": float64(1), "next_item_number": float64(2), "item_id_provided": true},
		{"assessment_action": "item_already_committed", "assessment_ref": ref, "item_number": float64(1)},
		{"assessment_action": "idempotent_replay", "assessment_ref": ref, "replayed_action": "item_saved", "item_number": float64(2)},
		{"failure_code": "item_out_of_order", "assessment_ref": nil, "assessment_action": nil},
		{"failure_code": "item_already_committed", "assessment_ref": nil},
		{"failure_code": "items_missing", "assessment_ref": nil, "finalize_items": true},
		{"tool": "get_conversation_context", "outcome": "succeeded", "conversation_id_provided": false},
		{"failure_code": "pending_assessment", "turn_mode": "activity"},
		{"assessment_action": "attempt_recovered", "assessment_ref": ref, "turn_mode": "context", "attempt_id_provided": false, "next_item_number": float64(3), "saved_item_count": float64(2)},
		{"assessment_action": "item_saved", "assessment_ref": ref, "item_number": float64(3), "next_item_number": nil, "ready_to_finalize": true},
		{"assessment_action": "items_finalized", "assessment_ref": ref, "finalize_items": true},
		{"assessment_action": "attempt_evaluated", "assessment_ref": ref},
		{"assessment_action": "idempotent_replay", "assessment_ref": ref, "replayed_action": "attempt_evaluated"},
	} {
		assertEvent(want)
	}
	logged, err := json.Marshal(events)
	if err != nil {
		t.Fatal(err)
	}
	for _, secret := range []string{attemptID, "Answer one", "Answer two", "foreign answer", "Correct premises", "All three premises identified.", stored.ResponseContentHash, "private-retry-key", "private-grading-key", `"first"`, `"second"`, `"third"`} {
		if strings.Contains(string(logged), secret) {
			t.Errorf("completion logs included private assessment data")
		}
	}
}
