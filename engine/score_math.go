package engine

import (
	"math"
	"math/big"
)

const lowComboScoreLimit Integer = 150

// skillScoreRateFromCombo computes floor(rate * (110 + priorCombo) / 110).
func skillScoreRateFromCombo(rate, priorCombo int64) (int64, error) {
	multiplier := new(big.Int).Add(big.NewInt(110), big.NewInt(priorCombo))
	derived := new(big.Int).Mul(big.NewInt(rate), multiplier)
	derived.Quo(derived, big.NewInt(110))
	if !derived.IsInt64() {
		return 0, unsupported("skill score", "effective rate exceeds int64")
	}
	return derived.Int64(), nil
}

// floorPermilleProductWithFlat computes floor(base * prod(factors) / 1000^len(factors)) + flat
// for nonnegative base and factors using arbitrary-precision intermediate integers.
func floorPermilleProductWithFlat(rule string, base *big.Int, flat Integer, factors ...int64) (Integer, error) {
	numerator := new(big.Int).Set(base)
	for _, factor := range factors {
		numerator.Mul(numerator, big.NewInt(factor))
	}
	denominator := new(big.Int).Exp(big.NewInt(1000), big.NewInt(int64(len(factors))), nil)
	score := numerator.Quo(numerator, denominator)
	score.Add(score, big.NewInt(int64(flat)))
	if !score.IsInt64() {
		return 0, unsupported(rule, "score exceeds int64")
	}
	return Integer(score.Int64()), nil
}

// coreFanEffectiveRate computes nominal + floor(9 * nominal * num^2 / (5 * den^2)).
func coreFanEffectiveRate(nominal, numerator, denominator Integer) Integer {
	return nominal + 9*nominal*numerator*numerator/(5*denominator*denominator)
}

// lowComboEffectiveRate evaluates the low-combo score rate multiplier using
// non-FMA IEEE-754 binary64 arithmetic before integer truncation.
// Explicit float64() conversions suppress arm64 FMADD contraction.
func lowComboEffectiveRate(combo, nominal, limit Integer) Integer {
	if limit <= 0 || combo >= limit {
		return nominal
	}
	remRatio := 1.0 - float64(combo)/float64(limit)
	sq := float64(remRatio * remRatio)
	add := float64(2.0 * sq)
	return Integer(float64(nominal) * float64(1.0+add))
}

// remainingStaminaScoreRate computes floor(nominal * (5*max^2 + 4*rem^2) / (5*max^2)).
func remainingStaminaScoreRate(nominal, remaining, maximum Integer) (Integer, error) {
	if nominal <= 0 || maximum <= 0 || remaining < 0 || remaining > maximum {
		return 0, invalid("remaining stamina score", "expected a positive rate and remaining stamina between zero and the positive maximum")
	}
	denominator := big.NewInt(int64(maximum))
	denominator.Mul(denominator, denominator).Mul(denominator, big.NewInt(5))
	numerator := big.NewInt(int64(remaining))
	numerator.Mul(numerator, numerator).Mul(numerator, big.NewInt(4))
	numerator.Add(numerator, denominator).Mul(numerator, big.NewInt(int64(nominal)))
	rate := numerator.Quo(numerator, denominator)
	if !rate.IsInt64() {
		return 0, unsupported("remaining stamina score", "effective remaining-stamina rate exceeds int64")
	}
	return Integer(rate.Int64()), nil
}

// staminaScoreRate evaluates logarithmic scaling for paid stamina in [900, 9000].
func staminaScoreRate(nominal, paid Integer) Integer {
	switch {
	case paid <= 900:
		return nominal
	case paid >= 9000:
		return 2 * nominal
	default:
		return Integer(math.Floor(float64(nominal) * (1 + math.Log10(float64(paid)/900))))
	}
}

// cumulativeStaminaEffectiveRate evaluates non-FMA IEEE-754 binary64 scaling
// by cumulative stamina consumed before integer truncation.
func cumulativeStaminaEffectiveRate(nominal, paid Integer) Integer {
	add := float64(11*paid) / 100000.0
	return Integer(float64(nominal) * float64(1.0+add))
}

// successRateEffectiveRate scales nominal by skill success rate in permille.
func successRateEffectiveRate(nominal, successRate Integer) Integer {
	return nominal * (25000 + 12*successRate) / 25000
}

// activationCountEffectiveRate scales nominal by prior skill activations
// using IEEE-754 binary64 arithmetic before integer truncation.
func activationCountEffectiveRate(nominal, prior Integer) Integer {
	return Integer(float64(nominal) * (1.0 + float64(prior)*97.0/1000.0))
}

// comboScoreFactorWithUp applies Status 17 combo-score amplification.
func comboScoreFactorWithUp(factor, up Integer) Integer {
	return 1000 + (factor-1000)*(1000+up)/1000
}
