package engine

import (
	"math"
)

const ClientSkillRateRuleVersion = "client-skill-success-rate-v1"

// ClientCoreFanRatePermille reproduces the integer arithmetic of the
// UserCharacter core-fan rate in the archived 6.1.0 client (RVA 0x47a3428).
// Its domain keeps both native 32-bit intermediate sums in range.
func ClientCoreFanRatePermille(light, middle, heavy Integer) (Integer, error) {
	if err := transitionInt32("core fan counts", light, middle, heavy); err != nil {
		return 0, err
	}
	total := light + middle + heavy
	if total > math.MaxInt32/2 {
		return 0, unsupported("client core fan rate", "doubled fan total exceeds the supported native int32 range")
	}
	if total == 0 {
		return 0, nil
	}
	return 1000 * (middle + 2*heavy) / (2 * total), nil
}

// ClientOccupationRate reproduces the archived LivePerformanceAudienceData
// constructor after audience allocation. It does not allocate fans to cards.
func ClientOccupationRate(audienceAmount, capacity Integer) (float32, error) {
	if err := transitionInt32("client audience", audienceAmount, capacity); err != nil {
		return 0, err
	}
	if capacity == 0 {
		return 0, nil
	}
	return min(float32(1), float32(audienceAmount)/float32(capacity)), nil
}

// ClientSkillSuccessRate reproduces LiveHelper.CalcSkillRate (archived 6.1.0,
// RVA 0x4666f3c) for nonnegative int32 Mental and positive threshold/pressure.
// The double division is rounded to single BEFORE multiplying the single
// occupation rate. This is a client pre-Live estimator, not a server RNG rule.
func ClientSkillSuccessRate(mental, threshold, pressurePermille Integer, occupation float32) (float32, error) {
	if err := transitionInt32("client skill rate", mental, threshold, pressurePermille); err != nil {
		return 0, err
	}
	if threshold == 0 || pressurePermille == 0 {
		return 0, invalid("client skill rate", "threshold and pressure must be positive")
	}
	if math.IsNaN(float64(occupation)) || math.IsInf(float64(occupation), 0) || occupation < 0 || occupation > 1 {
		return 0, invalid("client occupation", "must be finite and between zero and one")
	}
	pressure := float64(pressurePermille) / 1000.0
	denominator := float64(threshold) * pressure
	mentalRate := float32(float64(mental) / denominator)
	return min(float32(1), float32(occupation*mentalRate)), nil
}

type ClientSkillRateEstimate struct {
	RuleVersion               string  `json:"rule_version"`
	Scope                     string  `json:"scope"`
	OccupationRate            float32 `json:"occupation_rate"`
	SkillSuccessRate          float32 `json:"skill_success_rate"`
	ServerEquivalenceVerified bool    `json:"server_equivalence_verified"`
}

// EstimateClientSkillRate takes the already allocated audience total.
// Callers must establish its source; a candidate fan sum is not interchangeable.
func EstimateClientSkillRate(mental, threshold, pressurePermille, audienceAmount, capacity Integer) (ClientSkillRateEstimate, error) {
	occupation, err := ClientOccupationRate(audienceAmount, capacity)
	if err != nil {
		return ClientSkillRateEstimate{}, err
	}
	rate, err := ClientSkillSuccessRate(mental, threshold, pressurePermille, occupation)
	if err != nil {
		return ClientSkillRateEstimate{}, err
	}
	return ClientSkillRateEstimate{
		RuleVersion: ClientSkillRateRuleVersion, Scope: "client_pre_live_estimate",
		OccupationRate: occupation, SkillSuccessRate: rate,
	}, nil
}
