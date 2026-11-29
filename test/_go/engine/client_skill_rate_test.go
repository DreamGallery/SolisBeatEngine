package engine

import (
	"math"
	"testing"
)

func TestClientCoreFanRatePermille(t *testing.T) {
	for _, row := range []struct {
		light, middle, heavy Integer
		want                 Integer
	}{
		{0, 0, 0, 0},
		{4, 0, 0, 0},
		{0, 4, 0, 500},
		{0, 0, 4, 1000},
		{5, 2, 1, 250},
		{2, 1, 0, 166},
		{0, 0, math.MaxInt32 / 2, 1000},
	} {
		got, err := ClientCoreFanRatePermille(row.light, row.middle, row.heavy)
		if err != nil || got != row.want {
			t.Fatalf("core-fan rate for %+v = %d, %v", row, got, err)
		}
	}
	if _, err := ClientCoreFanRatePermille(-1, 0, 0); !IsInvalidInput(err) {
		t.Fatalf("negative count accepted: %v", err)
	}
	if _, err := ClientCoreFanRatePermille(math.MaxInt32/2, 1, 0); !IsUnsupportedRule(err) {
		t.Fatalf("out-of-domain total accepted: %v", err)
	}
}

func TestClientSkillRateAudienceAndMental(t *testing.T) {
	for _, row := range []struct {
		name                       string
		mental, audience, capacity Integer
		occupation, success        float32
	}{
		{"half full", 400, 500, 1000, .5, .2},
		{"full", 400, 1000, 1000, 1, .4},
		{"over capacity", 400, 2000, 1000, 1, .4},
		{"probability cap", 3000, 500, 1000, .5, 1},
		{"empty", 400, 0, 1000, 0, 0},
		{"zero capacity", 400, 500, 0, 0, 0},
		{"zero Mental", 0, 1000, 1000, 1, 0},
	} {
		t.Run(row.name, func(t *testing.T) {
			got, err := EstimateClientSkillRate(row.mental, 1000, 1000, row.audience, row.capacity)
			if err != nil || got.OccupationRate != row.occupation || got.SkillSuccessRate != row.success ||
				got.Scope != "client_pre_live_estimate" || got.RuleVersion != ClientSkillRateRuleVersion || got.ServerEquivalenceVerified {
				t.Fatalf("got %+v, err %v", got, err)
			}
		})
	}
}

func TestClientSkillRatePreservesNativePrecision(t *testing.T) {
	// Independent binary32 rounding oracle: the APK rounds the Mental ratio
	// before multiplying. A single double expression gives 0x3dff015d instead.
	rate, err := ClientSkillSuccessRate(52637, 338044, 1001, float32(0.8004523515701294))
	if err != nil || math.Float32bits(rate) != 0x3dff015e {
		t.Fatalf("unexpected probability bits: %08x, %v", math.Float32bits(rate), err)
	}
	// Both integers round to the same float32 before division.
	occupation, err := ClientOccupationRate(16777216, 16777217)
	if err != nil || occupation != 1 {
		t.Fatalf("occupation did not use native single precision: %v, %v", occupation, err)
	}
}

func TestClientSkillRateRejectsUnboundDomain(t *testing.T) {
	for _, values := range [][3]Integer{{-1, 1, 1}, {1, 0, 1}, {1, 1, 0}, {1, -1, 1}, {1, 1, -1}, {math.MaxInt32 + 1, 1, 1}} {
		if _, err := ClientSkillSuccessRate(values[0], values[1], values[2], 1); err == nil {
			t.Fatal("invalid integer domain accepted", values)
		}
	}
	for _, value := range []float32{-1, 1.1, float32(math.NaN()), float32(math.Inf(1)), float32(math.Inf(-1))} {
		if _, err := ClientSkillSuccessRate(1, 1, 1000, value); err == nil {
			t.Fatal("invalid occupation accepted", value)
		}
	}
	for _, pair := range [][2]Integer{{-1, 1}, {1, -1}, {math.MaxInt32 + 1, 1}, {1, math.MaxInt32 + 1}} {
		if _, err := ClientOccupationRate(pair[0], pair[1]); err == nil {
			t.Fatal("invalid audience accepted", pair)
		}
	}
}
