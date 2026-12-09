package algorithms

import (
	"math"
	"testing"
)

func TestBKTObservePartialReference(t *testing.T) {
	state := BKTState{PMastery: 5.0 / 12, PSlip: .1, PGuess: .2, PLearn: .15, PForget: .05}
	want := []float64{.08196721311475413, .15456847301793747, .2723947813626076, .4339378847624705, .6108535219438754, .7627118644067797}
	for k, expected := range want {
		got, ok := BKTObservePartial(state, float64(k)/5, 1)
		if !ok || math.Abs(got.PMastery-expected) > 1e-12 {
			t.Fatalf("score %d/5: got %v, %v; want %v", k, got.PMastery, ok, expected)
		}
		if got.PLearn != state.PLearn || got.PForget != state.PForget || got.PSlip != state.PSlip || got.PGuess != state.PGuess {
			t.Fatal("observation changed parameters")
		}
	}
	for _, correct := range []bool{false, true} {
		score := 0.0
		if correct {
			score = 1
		}
		got, ok := BKTObservePartial(state, score, 1)
		if !ok || got != BKTObserve(state, correct) {
			t.Fatal("binary endpoint differs")
		}
	}
}

func TestBKTObservePartialInvalid(t *testing.T) {
	state := BKTState{PMastery: .4, PSlip: .1, PGuess: .2}
	for _, pair := range [][2]float64{{-1, 1}, {2, 1}, {math.NaN(), 1}, {.8, 0}, {.8, -1}, {.8, math.Inf(1)}, {.8, math.NaN()}} {
		got, ok := BKTObservePartial(state, pair[0], pair[1])
		if ok || got != state {
			t.Fatalf("invalid input accepted: %v", pair)
		}
	}
}
