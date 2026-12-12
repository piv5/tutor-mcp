package db

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"

	"tutor-mcp/assessment"
	"tutor-mcp/models"
	"tutor-mcp/store"
)

const assessmentItemsMigration = `
ALTER TABLE assessment_attempts ADD COLUMN item_ids_json TEXT NOT NULL DEFAULT '[]';
`

const sqliteAssessmentItemsMigration = assessmentItemsMigration + `
CREATE TRIGGER assessment_item_ids_immutable BEFORE UPDATE OF item_ids_json ON assessment_attempts
WHEN NEW.item_ids_json <> OLD.item_ids_json
BEGIN
    SELECT RAISE(ABORT, 'assessment item IDs are immutable');
END;
`

const postgresAssessmentItemsMigration = assessmentItemsMigration + `
CREATE FUNCTION tutor_assessment_item_ids_immutable() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    IF NEW.item_ids_json <> OLD.item_ids_json THEN
        RAISE EXCEPTION 'assessment item IDs are immutable';
    END IF;
    RETURN NEW;
END $$;
CREATE TRIGGER assessment_item_ids_immutable BEFORE UPDATE OF item_ids_json ON assessment_attempts
FOR EACH ROW EXECUTE FUNCTION tutor_assessment_item_ids_immutable();
`

func (s *Store) SaveAssessmentItem(ctx context.Context, scope models.TenantScope, attemptID string, item models.AssessmentItemResponse) (string, error) {
	if err := scope.Validate(); err != nil || scope.LearnerID == "" {
		return "", store.ErrInvalidPrincipal
	}
	digest, err := hex.DecodeString(item.ResponseHash)
	if err != nil || len(digest) != sha256.Size || hex.EncodeToString(digest) != item.ResponseHash {
		return "", store.Invalid("invalid item response hash")
	}
	if item.ResponseText != "" {
		sum := sha256.Sum256([]byte(item.ResponseText))
		if hex.EncodeToString(sum[:]) != item.ResponseHash {
			return "", store.Invalid("item response hash mismatch")
		}
	}
	var next string
	err = s.WithTenantTx(ctx, scope, func(ctx context.Context, scoped store.Store) error {
		tx := scoped.(*Store)
		var owned int
		if err := tx.queryRow(ctx, `SELECT 1 FROM assessment_attempts WHERE tenant_id = ? AND learner_id = ? AND id = ?`, scope.TenantID, scope.LearnerID, attemptID).Scan(&owned); err != nil {
			return err
		}
		a, err := tx.GetAssessmentAttemptForUpdate(ctx, scope.LearnerID, attemptID)
		if err != nil {
			return err
		}
		if a.Status != models.AssessmentAttemptPrepared || a.CurriculumInvalidatedVersion != 0 || len(a.ItemIDs) == 0 {
			return ErrAssessmentStateConflict
		}
		progress, err := assessment.AttemptItemProgress(a)
		if err != nil {
			return err
		}
		for _, saved := range progress.Responses {
			if saved.ItemID == item.ItemID {
				if saved != item {
					return store.Invalid("item answer is already committed with different content")
				}
				next = progress.NextItemID
				return nil
			}
		}
		if item.ItemID == "" || item.ItemID != progress.NextItemID {
			return store.Invalid("expected next item %q", progress.NextItemID)
		}
		responses := append(progress.Responses, item)
		raw, err := json.Marshal(responses)
		if err != nil {
			return err
		}
		// Leave room for hash-only answers to each remaining frozen item so
		// an early long answer cannot make the attempt impossible to finish.
		minimumFinalSize := len(raw)
		for _, id := range a.ItemIDs[len(responses):] {
			minimumFinalSize += 1 + len(`{"item_id":"","response_content_hash":""}`) + len(id) + sha256.Size*2
		}
		if minimumFinalSize > 16_384 {
			return store.Invalid("combined item responses exceed 16384 bytes; submit this item by content hash")
		}
		hash := sha256.Sum256(raw)
		result, err := tx.exec(ctx, `UPDATE assessment_attempts SET response_text = ?, response_content_hash = ?
			WHERE tenant_id = ? AND learner_id = ? AND id = ? AND status = 'prepared' AND curriculum_invalidated_version = 0`,
			string(raw), hex.EncodeToString(hash[:]), scope.TenantID, scope.LearnerID, attemptID)
		if err != nil {
			return err
		}
		if err := requireAssessmentTransition(result); err != nil {
			return err
		}
		if len(responses) < len(a.ItemIDs) {
			next = a.ItemIDs[len(responses)]
		}
		return nil
	})
	return next, err
}
