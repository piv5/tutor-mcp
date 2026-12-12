package tools

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"strings"

	"tutor-mcp/auth"
	"tutor-mcp/models"
	storeport "tutor-mcp/store"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func markAssessmentFailure(ctx context.Context, code string) {
	if observation, ok := ctx.Value(toolCallObservationKey{}).(*toolCallObservation); ok {
		observation.failureCode = code
	}
}

func markAssessmentValidationFailure(ctx context.Context, err error) {
	var validation *storeport.ValidationError
	if errors.As(err, &validation) {
		switch validation.Code {
		case storeport.ValidationAssessmentItemOrder, storeport.ValidationAssessmentItemConflict, storeport.ValidationAssessmentItemsMissing:
			markAssessmentFailure(ctx, string(validation.Code))
		}
	}
}

type assessmentDiagnosticArgs struct {
	Mode           string `json:"mode"`
	ConversationID string `json:"conversation_id"`
	AttemptID      string `json:"attempt_id"`
	ItemID         string `json:"item_id"`
	FinalizeItems  bool   `json:"finalize_items"`
}

// The projection skips task text, responses, rubric, hashes and grades. Item
// and attempt identifiers are only used to derive counts and correlation.
type assessmentDiagnosticReceipt struct {
	AttemptID         string                         `json:"attempt_id"`
	Status            models.AssessmentAttemptStatus `json:"status"`
	AssessedAttemptID string                         `json:"assessment_attempt_id"`
	AssessmentStatus  models.AssessmentAttemptStatus `json:"assessment_status"`
	Updated           bool                           `json:"updated"`
	Items             []string                       `json:"item_ids"`
	ItemCommitted     bool                           `json:"item_committed"`
	ItemNumber        int                            `json:"item_number"`
	NextItemNumber    int                            `json:"next_item_number"`
	AlreadyCommitted  bool                           `json:"item_already_committed"`
	ReadyToFinalize   bool                           `json:"ready_to_finalize"`
	Attempt           *struct {
		ID     string                         `json:"id"`
		Status models.AssessmentAttemptStatus `json:"status"`
		Items  *struct {
			IDs        []string   `json:"item_ids"`
			Responses  []struct{} `json:"responses"`
			NextItemID string     `json:"next_item_id"`
		} `json:"item_progress"`
	} `json:"attempt"`
}

func appendAssessmentDiagnostics(attrs []any, ctx context.Context, name, outcome string, request mcp.Request, result *mcp.CallToolResult, failure string) []any {
	switch name {
	case "prepare_pedagogical_turn", "get_conversation_context", "prepare_assessment_attempt",
		"submit_assessment_attempt", "cancel_assessment_attempt", "record_interaction":
	default:
		return attrs
	}
	const maxDiagnosticJSON = 128 * 1024
	var args assessmentDiagnosticArgs
	if call, ok := request.(*mcp.CallToolRequest); ok && call.Params != nil {
		_, hasMetadata := call.Params.GetMeta()[conversationMetaKey]
		attrs = append(attrs, "conversation_metadata_provided", hasMetadata, "conversation_transport_bound", storeport.ConversationID(ctx) != "")
		if len(call.Params.Arguments) == 0 || (len(call.Params.Arguments) <= maxDiagnosticJSON && json.Unmarshal(call.Params.Arguments, &args) == nil) {
			attrs = append(attrs, "conversation_id_provided", args.ConversationID != "", "attempt_id_provided", args.AttemptID != "")
			switch name {
			case "prepare_pedagogical_turn":
				mode, err := normalizePedagogicalTurnMode(args.Mode)
				if err != nil {
					mode = "invalid"
				}
				attrs = append(attrs, "turn_mode", mode)
			case "submit_assessment_attempt":
				attrs = append(attrs, "item_id_provided", args.ItemID != "", "finalize_items", args.FinalizeItems)
			}
		}
	}
	if outcome != "succeeded" {
		switch {
		case outcome == "denied":
			failure = "denied"
		case ctx.Err() != nil:
			failure = "request_cancelled"
		case failure == "":
			failure = "tool_failed"
		}
		return append(attrs, "failure_code", failure)
	}
	if name == "get_conversation_context" {
		return append(attrs, "assessment_action", "conversation_context_read")
	}
	var receipt assessmentDiagnosticReceipt
	raw := firstToolResultText(result)
	if len(raw) > maxDiagnosticJSON || json.Unmarshal([]byte(raw), &receipt) != nil {
		return attrs
	}
	attrs, action, attemptID, status := receipt.diagnostics(attrs, name, args.FinalizeItems)
	if action != "" {
		if structured, ok := result.StructuredContent.(map[string]any); ok && structured["idempotent_replay"] == true {
			attrs = append(attrs, "replayed_action", action)
			action = "idempotent_replay"
		}
		attrs = append(attrs, "assessment_action", action)
	}
	if ref := assessmentDiagnosticRef(ctx, attemptID); ref != "" {
		attrs = append(attrs, "assessment_ref", ref)
	}
	switch status {
	case models.AssessmentAttemptPrepared, models.AssessmentAttemptSubmitted, models.AssessmentAttemptEvaluated, models.AssessmentAttemptCancelled:
		attrs = append(attrs, "assessment_status", string(status))
	}
	return attrs
}

func (r assessmentDiagnosticReceipt) diagnostics(attrs []any, name string, finalize bool) ([]any, string, string, models.AssessmentAttemptStatus) {
	action, attemptID, status := "", r.AttemptID, r.Status
	switch name {
	case "prepare_assessment_attempt":
		if status == models.AssessmentAttemptPrepared {
			action = "attempt_prepared"
			if len(r.Items) > 0 {
				attrs = append(attrs, "item_count", len(r.Items), "next_item_number", 1)
			}
		}
	case "submit_assessment_attempt":
		switch {
		case r.ItemCommitted:
			action = "item_saved"
			if r.AlreadyCommitted {
				action = "item_already_committed"
			}
			attrs = append(attrs, "ready_to_finalize", r.ReadyToFinalize)
			if r.ItemNumber > 0 {
				attrs = append(attrs, "item_number", r.ItemNumber)
			}
			if r.NextItemNumber > 0 {
				attrs = append(attrs, "next_item_number", r.NextItemNumber)
			}
		case status == models.AssessmentAttemptSubmitted && finalize:
			action = "items_finalized"
		case status == models.AssessmentAttemptSubmitted:
			action = "answer_submitted"
		}
	case "cancel_assessment_attempt":
		if status == models.AssessmentAttemptCancelled {
			action = "attempt_cancelled"
		}
	case "record_interaction":
		attemptID, status = r.AssessedAttemptID, r.AssessmentStatus
		if r.Updated {
			if status == models.AssessmentAttemptEvaluated {
				action = "attempt_evaluated"
			} else {
				action = "unbound_observation_saved"
			}
		}
	case "prepare_pedagogical_turn":
		action = "turn_returned"
		if r.Attempt != nil {
			action, attemptID, status = "attempt_returned", r.Attempt.ID, r.Attempt.Status
			if status == models.AssessmentAttemptPrepared || status == models.AssessmentAttemptSubmitted {
				action = "attempt_recovered"
			}
			if items := r.Attempt.Items; items != nil {
				attrs = append(attrs, "item_count", len(items.IDs), "saved_item_count", len(items.Responses))
				if items.NextItemID != "" {
					// Committed responses are a contiguous prefix of the frozen items.
					attrs = append(attrs, "next_item_number", len(items.Responses)+1)
				}
			}
		}
	}
	return attrs, action, attemptID, status
}

// Only successful server receipts supply this ID. The 144-bit random value
// makes the tenant-scoped digest unsuitable for recovering the private ID.
func assessmentDiagnosticRef(ctx context.Context, attemptID string) string {
	principal, ok := auth.GetPrincipal(ctx)
	raw, found := strings.CutPrefix(attemptID, "att_")
	if !ok || !found || len(raw) != 24 {
		return ""
	}
	if _, err := base64.RawURLEncoding.DecodeString(raw); err != nil {
		return ""
	}
	sum := sha256.Sum256([]byte("tutor-mcp/assessment/v1\x00" + principal.TenantID + "\x00" + attemptID))
	return hex.EncodeToString(sum[:12])
}
