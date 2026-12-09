package engine

import (
	"math"
	"testing"

	"tutor-mcp/models"
)

func TestPlacementPartialEvidenceDoesNotPropagate(t *testing.T) {
	score := .8
	p := ReplayPlacement(chainGraph(3), nil, []models.DiagnosticObservation{
		{Concept: "b", Success: false, ScoreRatio: &score},
	}, 0)
	if p.Items != 1 || p.Concepts["b"].DirectItems != 1 || math.Abs(p.Concepts["b"].Estimate-.687285998) > .000001 {
		// Compare directly with the score-weighted likelihood from a .5 prior.
		odds := math.Pow(4.5, .8) * math.Pow(.125, .2)
		if p.Items != 1 || p.Concepts["b"].DirectItems != 1 || math.Abs(p.Concepts["b"].Estimate-odds/(1+odds)) > 1e-12 {
			t.Fatalf("unexpected placement: %+v", p.Concepts["b"])
		}
	}
	for _, key := range []string{"a", "c"} {
		if p.Concepts[key].Observed() || p.Concepts[key].Estimate != PlacementPrior {
			t.Fatalf("mixed evidence propagated to %s", key)
		}
	}
}
