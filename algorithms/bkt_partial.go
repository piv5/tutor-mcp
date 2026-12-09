package algorithms

import "math"

// PartialBKTPolicyVersion identifies the experimental score-aware observation
// policy. It is not yet a calibrated production policy.
const PartialBKTPolicyVersion = "partial-bkt-v1"

// BKTObservePartial treats a normalized score as one effective observation.
// effectiveWeight controls evidence strength, not learning transitions.
// Invalid or degenerate inputs leave state unchanged and return false.
// Binary endpoints at weight one preserve the legacy observation policy.
func BKTObservePartial(state BKTState, score, effectiveWeight float64) (BKTState, bool) {
	valid := func(v float64) bool { return !math.IsNaN(v) && !math.IsInf(v, 0) && v >= 0 && v <= 1 }
	if !valid(score) || !valid(state.PMastery) || !valid(state.PSlip) || !valid(state.PGuess) ||
		math.IsNaN(effectiveWeight) || math.IsInf(effectiveWeight, 0) || effectiveWeight <= 0 {
		return state, false
	}
	if effectiveWeight == 1 && (score == 0 || score == 1) {
		return BKTObserve(state, score == 1), true
	}
	// Avoid undefined likelihoods for degenerate probability parameters.
	if state.PSlip == 0 || state.PSlip == 1 || state.PGuess == 0 || state.PGuess == 1 {
		return state, false
	}
	if state.PMastery == 0 || state.PMastery == 1 {
		return state, true
	}
	logOdds := math.Log(state.PMastery) - math.Log1p(-state.PMastery)
	evidence := score*(math.Log1p(-state.PSlip)-math.Log(state.PGuess)) +
		(1-score)*(math.Log(state.PSlip)-math.Log1p(-state.PGuess))
	logOdds += effectiveWeight * evidence
	if logOdds >= 0 {
		state.PMastery = 1 / (1 + math.Exp(-logOdds))
	} else {
		e := math.Exp(logOdds)
		state.PMastery = e / (1 + e)
	}
	return state, true
}
