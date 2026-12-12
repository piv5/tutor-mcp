package tools

import (
	"encoding/json"
	"reflect"
	"testing"

	"tutor-mcp/models"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func TestMultipartAssessmentResumesAtNextFrozenItem(t *testing.T) {
	s, deps, ctx, principal, domain, _ := pedagogicalTurnFixture(t)
	learner := principal.LearnerID
	call := func(register func(*mcp.Server, *Deps), actor, name string, args map[string]any, wantError bool) *mcp.CallToolResult {
		t.Helper()
		result := callTool(t, deps, register, actor, name, args)
		if result.IsError != wantError {
			t.Fatalf("%s error=%v, want %v: %s", name, result.IsError, wantError, resultText(result))
		}
		return result
	}
	prepare := func(ids []string, wantError bool) *mcp.CallToolResult {
		t.Helper()
		return call(registerPrepareAssessmentAttempt, learner, "prepare_assessment_attempt", map[string]any{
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
		return call(registerSubmitAssessmentAttempt, actor, "submit_assessment_attempt", map[string]any{
			"attempt_id": attemptID, "item_id": item, "learner_response": response,
		}, wantError)
	}
	finalize := func(wantError bool) *mcp.CallToolResult {
		t.Helper()
		return call(registerSubmitAssessmentAttempt, learner, "submit_assessment_attempt", map[string]any{
			"attempt_id": attemptID, "finalize_items": true,
		}, wantError)
	}
	saveItem("L_attacker", "first", "foreign answer", true)
	saveItem(learner, "second", "out of order", true)
	if result := decodeResult(t, saveItem(learner, "first", "Answer one", false)); result["next_item_id"] != "second" || result["item_committed"] != true {
		t.Fatalf("unexpected first receipt: %v", result)
	}
	saveItem(learner, "first", "different answer", true)
	saveItem(learner, "first", "Answer one", false)
	saveItem(learner, "second", "Answer two", false)
	finalize(true)
	call(registerSubmitAssessmentAttempt, learner, "submit_assessment_attempt", map[string]any{
		"attempt_id": attemptID, "learner_response": "replacement answer",
	}, true)

	// callTool uses a fresh MCP connection and sends no conversation or attempt ID.
	recovered := call(registerPreparePedagogicalTurn, learner, "prepare_pedagogical_turn", map[string]any{"domain_id": domain.ID}, false)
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
	call(registerRecordInteraction, learner, "record_interaction", map[string]any{
		"attempt_id": attemptID, "session_id": stored.SessionID, "domain_id": domain.ID, "concept": "premise",
		"activity_type": "DIAGNOSTIC_ASSESSMENT", "success": true, "response_time_seconds": 4.0, "confidence": 0.9,
		"evaluation_method": "host_llm", "evaluator_id": "test-evaluator",
		"rubric_score": json.RawMessage(`{"criteria_scores":[{"id":"correct","score":3,"evidence":"All three premises identified."}]}`),
	}, false)
	observations, err := s.GetRecentInteractionsByDomain(ctx, learner, domain.ID, 10)
	if err != nil || len(observations) != 1 || observations[0].AssessmentAttemptID != attemptID {
		t.Fatalf("expected one graded observation for the entire assessment: %v, %d rows", err, len(observations))
	}
}
