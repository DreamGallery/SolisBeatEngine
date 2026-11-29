package engine

import (
	"math"
	"math/big"
)

// ComputeCardParameter implements P001 using two explicit binary64 operations
// and two separate floors, as in the archived client's CalcCardParameter.
func ComputeCardParameter(value, ratioPermille, rarityBonusPermille int64) (int64, error) {
	if value < 0 || ratioPermille < 0 || rarityBonusPermille < 0 {
		return 0, invalid("P001", "parameters must be nonnegative")
	}
	// These two fields are int32 in the official source schema.
	if ratioPermille > math.MaxInt32 || rarityBonusPermille > math.MaxInt32 {
		return 0, invalid("P001", "ratio and rarity bonus must fit source int32 fields")
	}
	if ratioPermille != 0 && value > math.MaxInt64/ratioPermille {
		return 0, unsupported("P001", "int64 multiplication overflow")
	}
	product := value * ratioPermille
	first := math.Floor(float64(product) / 1000.0)
	// Keep the two operations separate: combining the rational factors changes
	// both first-floor and binary64 boundary behavior.
	rarityFactor := float64(rarityBonusPermille) / 1000.0
	second := math.Floor(first * rarityFactor)
	// float64(MaxInt64) rounds to 2^63, so conversion must reject >= 2^63.
	if math.IsInf(second, 0) || math.IsNaN(second) || second >= 0x1p63 {
		return 0, unsupported("P001", "result exceeds int64")
	}
	return int64(second), nil
}

// ComputeDeckParameter implements P002's Decimal floor before flat addition.
// The intermediate numerator, not just the result, must fit Decimal's 96-bit
// coefficient. No binary64 conversion or Go int64 intermediate is used.
func ComputeDeckParameter(base, bonusPermille, bonusFlat, cap int64) (int64, error) {
	if base < 0 || bonusPermille < 0 || bonusFlat < 0 || cap < 0 {
		return 0, invalid("P002", "parameters must be nonnegative")
	}
	if bonusPermille > cap {
		bonusPermille = cap
	}
	factor := new(big.Int).Add(big.NewInt(bonusPermille), big.NewInt(1000))
	numerator := new(big.Int).Mul(big.NewInt(base), factor)
	decimalMax := new(big.Int).Sub(new(big.Int).Lsh(big.NewInt(1), 96), big.NewInt(1))
	if numerator.Cmp(decimalMax) > 0 {
		return 0, unsupported("P002", "intermediate multiplication exceeds Decimal coefficient")
	}
	result := new(big.Int).Quo(numerator, big.NewInt(1000))
	result.Add(result, big.NewInt(bonusFlat))
	if !result.IsInt64() {
		return 0, unsupported("P002", "result exceeds int64")
	}
	return result.Int64(), nil
}
