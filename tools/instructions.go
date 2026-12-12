// Copyright (c) 2026 Arnaud Guiovanna
// SPDX-License-Identifier: MIT

package tools

// ServerInstructions is returned in the MCP initialize result. Hosts that do
// not load the tutor_mcp prompt still learn the core loop from it, so it stays
// short: tool schemas and descriptions carry the details.
const ServerInstructions = `Tutor MCP tracks mastery and chooses what to practise. Teach in the learner's language.

1. Context: use get_learner_state, or prepare_pedagogical_turn for a bound conversation. If needs_domain_setup=true, decompose the goal into concepts and call init_domain once. Reuse an existing domain_id.
2. Session: reuse the session_id returned by start_learning_session until it closes or expires.
3. Activity: call prepare_pedagogical_turn(mode="activity", domain_id, idempotency_key). Follow decision.pedagogical_contract. Keep audit_rationale internal and include interpretation_brief when requested.
4. Before showing a graded task, freeze it with prepare_assessment_attempt(decision_id).
5. After the learner commits an answer, call complete_assessment_turn with the answer and frozen-rubric scores. Request the next decision in the same call when continuing. For multiple items, save each with submit_assessment_attempt(item_id), then pass finalize_items=true. Use record_interaction for observations without an attempt. Record delivered feedback or instruction with record_learning_event after showing it.
6. Close: call record_affect and record_session_close.

Use a fresh idempotency_key for each mutation. Reuse it for an identical retry.
See the tutor_mcp prompt for the full protocol.`
