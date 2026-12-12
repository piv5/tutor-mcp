package db

import (
	"strings"
	"testing"

	"tutor-mcp/models"
)

func TestAssessmentItemOrderIsImmutable(t *testing.T) {
	s := setupTestDB(t)
	domain := mkDomain(t, s, []string{"a"})
	attempt := &models.AssessmentAttempt{
		ID: "multipart", LearnerID: domain.LearnerID, DomainID: domain.ID, ConceptID: "a",
		ActivityID: "multi", ActivityVersion: 1, ActivityType: string(models.ActivityDiagnosticAssessment),
		Observable: "Two answers", TaskText: "Two questions", RubricJSON: `{}`, PassingScore: 1, ItemIDs: []string{"one", "two"},
	}
	if err := s.CreateAssessmentAttempt(t.Context(), attempt); err != nil {
		t.Fatal(err)
	}
	_, err := s.exec(t.Context(), `UPDATE assessment_attempts SET item_ids_json = '["two","one"]' WHERE id = ?`, attempt.ID)
	if err == nil || !strings.Contains(err.Error(), "assessment item IDs are immutable") {
		t.Fatalf("frozen item order accepted a rewrite: %v", err)
	}
}
