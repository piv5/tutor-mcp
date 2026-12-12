package assessment

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"regexp"

	"tutor-mcp/models"
)

const MaxAttemptItems = 12

var attemptItemID = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_-]{0,63}$`)

// ValidateAttemptItemIDs validates the ordered manifest frozen at preparation.
func ValidateAttemptItemIDs(ids []string) error {
	if len(ids) == 1 || len(ids) > MaxAttemptItems {
		return fmt.Errorf("item_ids must contain between 2 and %d IDs when supplied", MaxAttemptItems)
	}
	seen := make(map[string]bool, len(ids))
	for _, id := range ids {
		if !attemptItemID.MatchString(id) || seen[id] {
			return fmt.Errorf("item_ids must be unique and use 1–64 ASCII letters, digits, underscores or hyphens, starting with a letter or digit")
		}
		seen[id] = true
	}
	return nil
}

// AttemptItemProgress uses the existing response fields for the ordered
// prefix of committed answers. Its hash follows the same retention rules as
// a single-response attempt. Only the submitted state can be graded.
func AttemptItemProgress(a *models.AssessmentAttempt) (*models.AssessmentItemProgress, error) {
	if len(a.ItemIDs) == 0 {
		return nil, nil
	}
	if err := ValidateAttemptItemIDs(a.ItemIDs); err != nil {
		return nil, err
	}
	progress := &models.AssessmentItemProgress{ItemIDs: a.ItemIDs}
	if a.ResponseText == "" && a.ResponseContentHash != "" {
		// Plaintext removed by retention. Never invite replacement answers.
		if a.Status == models.AssessmentAttemptPrepared {
			return nil, fmt.Errorf("saved assessment item responses are unavailable")
		}
		return progress, nil
	}
	if a.ResponseText != "" {
		if err := json.Unmarshal([]byte(a.ResponseText), &progress.Responses); err != nil {
			return nil, fmt.Errorf("invalid stored item responses: %w", err)
		}
		digest := sha256.Sum256([]byte(a.ResponseText))
		if a.ResponseContentHash != hex.EncodeToString(digest[:]) {
			return nil, fmt.Errorf("stored item response hash mismatch")
		}
	}
	if len(progress.Responses) > len(a.ItemIDs) {
		return nil, fmt.Errorf("too many stored item responses")
	}
	for i, response := range progress.Responses {
		if response.ItemID != a.ItemIDs[i] {
			return nil, fmt.Errorf("stored item order differs from frozen assessment")
		}
	}
	if a.Status == models.AssessmentAttemptPrepared && len(progress.Responses) < len(a.ItemIDs) {
		progress.NextItemID = a.ItemIDs[len(progress.Responses)]
	}
	return progress, nil
}
