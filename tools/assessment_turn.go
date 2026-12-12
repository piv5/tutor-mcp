// Copyright (c) 2026 Arnaud Guiovanna
// SPDX-License-Identifier: MIT

package tools

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"tutor-mcp/auth"
	"tutor-mcp/models"
	storeport "tutor-mcp/store"
)

type CompleteAssessmentTurnParams struct {
	IdempotencyKey      string         `json:"idempotency_key" jsonschema:"fresh key for this completion; reuse the key and exact arguments on retry"`
	AttemptID           string         `json:"attempt_id" jsonschema:"ID returned by prepare_assessment_attempt"`
	LearnerResponse     string         `json:"learner_response,omitempty" jsonschema:"exact committed learner answer"`
	ResponseContentHash string         `json:"response_content_hash,omitempty" jsonschema:"SHA-256 of the committed response, usable instead of text for sensitive or external artifacts"`
	FinalizeItems       bool           `json:"finalize_items,omitempty" jsonschema:"finish a multi-item attempt whose individual answers were already saved; omit learner_response and response_content_hash"`
	EvaluatorID         string         `json:"evaluator_id" jsonschema:"identity or version of the host evaluator"`
	RubricScore         map[string]any `json:"rubric_score" jsonschema:"criteria_scores using each frozen criterion id, numeric score and concrete evidence from the committed answer"`
	ResponseTimeSeconds float64        `json:"response_time_seconds,omitempty"`
	Confidence          float64        `json:"confidence,omitempty"`
	HintsRequested      int            `json:"hints_requested,omitempty"`
	SelfInitiated       bool           `json:"self_initiated,omitempty"`
	ErrorType           string         `json:"error_type,omitempty"`
	CalibrationID       string         `json:"calibration_id,omitempty"`
	InterpretationBrief string         `json:"interpretation_brief,omitempty"`
	TransferDimension   string         `json:"transfer_dimension,omitempty"`
	TransferScore       *float64       `json:"transfer_score,omitempty"`
	PrepareNext         bool           `json:"prepare_next,omitempty" jsonschema:"set true when continuing in the same training to return the next canonical decision"`
}

const completeAssessmentTurnTool = "complete_assessment_turn"

func registerCompleteAssessmentTurn(server *mcp.Server, deps *Deps) {
	addTool(server, deps, &mcp.Tool{
		Name:        completeAssessmentTurnTool,
		Description: "After the learner commits an answer to a frozen assessment, save the response and its rubric-based evaluation in one transaction. Learner progress and any response event are saved together. Set prepare_next=true to also return the next teaching decision for this training. For a multi-item assessment, commit each answer with submit_assessment_attempt(item_id) and finalize the saved answers with finalize_items=true here. Freeze the next assessment before showing it. Record feedback or instruction separately after delivering it.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in CompleteAssessmentTurnParams) (*mcp.CallToolResult, any, error) {
		actor, ok := auth.GetPrincipal(ctx)
		if !ok || actor.LearnerID == "" {
			result, _ := errorResult("authentication required")
			return result, nil, nil
		}
		if !validIdempotencyKey.MatchString(in.IdempotencyKey) {
			result, _ := errorResult("idempotency_key is required (1..128 letters, digits, '.', '_', ':', or '-')")
			return result, nil, nil
		}
		rubricScore, err := json.Marshal(in.RubricScore)
		if err != nil {
			result, _ := errorResult("invalid rubric_score")
			return result, nil, nil
		}
		var result *mcp.CallToolResult
		err = deps.Store.WithTenantTx(ctx, actor.TenantScope(), func(ctx context.Context, tx storeport.Store) error {
			if err := tx.ValidatePrincipal(ctx, actor); err != nil {
				return err
			}
			scoped := *deps
			scoped.Store = tx
			attempt, err := tx.GetAssessmentAttempt(ctx, actor.LearnerID, in.AttemptID)
			if err != nil {
				result, _ = errorResult("assessment unavailable")
				return errToolApplicationFailure
			}
			if in.FinalizeItems != (len(attempt.ItemIDs) > 0) || (in.FinalizeItems && (in.LearnerResponse != "" || in.ResponseContentHash != "")) {
				result, _ = errorResult("use finalize_items with saved item responses, or supply the committed answer for a single-response attempt")
				return errToolApplicationFailure
			}
			// A client can resume an attempt whose response was already stored
			// through the separate submission tool. Require the exact answer.
			if attempt.Status == models.AssessmentAttemptSubmitted {
				hash, err := canonicalContentHash(in.LearnerResponse, in.ResponseContentHash)
				if !in.FinalizeItems && (err != nil || hash != attempt.ResponseContentHash) {
					result, _ = errorResult("answer does not match the previously submitted response")
					return errToolApplicationFailure
				}
			} else {
				result, _, err = submitAssessmentAttemptHandler(&scoped)(ctx, nil, SubmitAssessmentAttemptParams{
					AttemptID: in.AttemptID, FinalizeItems: in.FinalizeItems, LearnerResponse: in.LearnerResponse, ResponseContentHash: in.ResponseContentHash,
				})
				if err != nil {
					return err
				}
				if result.IsError {
					return errToolApplicationFailure
				}
			}
			result, _, err = recordInteractionHandler(&scoped)(ctx, nil, RecordInteractionParams{
				deriveSuccess:       true,
				AssessmentAttemptID: attempt.ID, DomainID: attempt.DomainID, SessionID: attempt.SessionID,
				Concept: attempt.ConceptID, ActivityType: attempt.ActivityType, EvaluatorID: in.EvaluatorID,
				EvaluationMethod: string(models.EvaluationMethodHostLLM), RubricScore: rubricScore,
				ResponseTimeSeconds: in.ResponseTimeSeconds, Confidence: in.Confidence, HintsRequested: in.HintsRequested,
				SelfInitiated: in.SelfInitiated, ErrorType: in.ErrorType, CalibrationID: in.CalibrationID,
				InterpretationBrief: in.InterpretationBrief, TransferDimension: in.TransferDimension, TransferScore: in.TransferScore,
			})
			if err != nil {
				return err
			}
			if result.IsError {
				return errToolApplicationFailure
			}
			payload := map[string]any{"evaluation": result.StructuredContent}
			if in.PrepareNext {
				turn, err := preparePedagogicalTurn(ctx, &scoped, PreparePedagogicalTurnParams{
					Mode: "activity", DomainID: attempt.DomainID,
				})
				if err != nil {
					return err
				}
				payload["next_turn"] = turn
			}
			result, err = jsonResult(payload)
			if result.IsError {
				return errToolApplicationFailure
			}
			return err
		})
		if errors.Is(err, errToolApplicationFailure) {
			return result, nil, nil
		}
		if err != nil {
			result, _ = safeErrorResult(deps.Logger, "assessment turn could not be completed", err)
			return result, nil, nil
		}
		return result, nil, nil
	})
}
