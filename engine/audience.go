package engine

import (
	"math"
)

// ComputeAudienceCandidate implements the archived client's weighted-fan
// candidate calculation. Each weighted group is divided separately, then the
// minimum is applied. It does not allocate a quest's capacity to cards.
func ComputeAudienceCandidate(lightFans, middleFans, heavyFans, lightWeightPermille, middleWeightPermille, heavyWeightPermille, minimum int64) (int64, error) {
	if minimum < 0 {
		return 0, invalid("minimum audience", "must be nonnegative")
	}
	if minimum > math.MaxInt32 {
		return 0, unsupported("audience candidate", "minimum exceeds int32")
	}
	groups := [3][2]int64{{lightFans, lightWeightPermille}, {middleFans, middleWeightPermille}, {heavyFans, heavyWeightPermille}}
	var candidate int64
	for _, group := range groups {
		fans, weight := group[0], group[1]
		if fans < 0 || weight < 0 {
			return 0, invalid("audience candidate", "fans and weights must be nonnegative")
		}
		if weight != 0 && fans > math.MaxInt64/weight {
			return 0, unsupported("audience candidate", "weighted fan product exceeds int64")
		}
		part := fans * weight / 1000
		if part > math.MaxInt32-candidate {
			return 0, unsupported("audience candidate", "result exceeds int32")
		}
		candidate += part
	}
	if candidate < minimum {
		candidate = minimum
	}
	return candidate, nil
}

func candidateFromFans(fans [3]int64, setting Setting) (int64, error) {
	if err := requireFields(setting.fields, "liveLightFanAmountWeightPermil", "liveMiddleFanAmountWeightPermil", "liveHeavyFanAmountWeightPermil", "liveMinimumGuaranteedAudienceAmount"); err != nil {
		return 0, err
	}
	return ComputeAudienceCandidate(fans[0], fans[1], fans[2], int64(setting.LiveLightFanAmountWeightPermille), int64(setting.LiveMiddleFanAmountWeightPermille), int64(setting.LiveHeavyFanAmountWeightPermille), int64(setting.LiveMinimumGuaranteedAudienceAmount))
}

// BuildAudienceCandidates validates raw UserCharacter candidates and exposes
// separately labelled client-only special-character substitutions. Server
// audience allocation remains explicitly unsupported in the returned value.
func BuildAudienceCandidates(account AccountSnapshot, master MasterTables, deckNumber int64) (AudienceCandidates, error) {
	if err := requireFields(account.fields, "cards", "deckPositions", "characters"); err != nil {
		return AudienceCandidates{}, err
	}
	m, err := newMasterIndex(master)
	if err != nil {
		return AudienceCandidates{}, err
	}
	setting, err := m.setting()
	if err != nil {
		return AudienceCandidates{}, err
	}
	if err := requireFields(m.master.fields, "Character"); err != nil {
		return AudienceCandidates{}, err
	}
	characters, err := indexRows(account.Characters, "UserCharacter", func(v UserCharacter) (string, error) { return checkedID(v.fields, "characterId", v.CharacterID) })
	if err != nil {
		return AudienceCandidates{}, err
	}
	raw := make(map[string]int64, len(characters))
	var normalFanSums [3]int64
	var normalCount int64
	for _, character := range account.Characters {
		if err := requireFields(character.fields, "lightFanAmount", "middleFanAmount", "heavyFanAmount", "audienceCandidateAmount"); err != nil {
			return AudienceCandidates{}, err
		}
		definition, ok := m.characters[character.CharacterID]
		if !ok {
			return AudienceCandidates{}, invalid("Character", "missing definition")
		}
		if err := requireFields(definition.fields, "type"); err != nil {
			return AudienceCandidates{}, err
		}
		fans := [3]int64{int64(character.LightFanAmount), int64(character.MiddleFanAmount), int64(character.HeavyFanAmount)}
		candidate, err := candidateFromFans(fans, setting)
		if err != nil {
			return AudienceCandidates{}, err
		}
		if candidate != int64(character.AudienceCandidateAmount) {
			return AudienceCandidates{}, invalid("UserCharacter", "audience candidate disagrees with fan arithmetic")
		}
		raw[character.CharacterID] = candidate
		if definition.Type == 1 {
			normalCount++
			for i, value := range fans {
				normalFanSums[i], err = addBonus(normalFanSums[i], value)
				if err != nil {
					return AudienceCandidates{}, err
				}
			}
		}
	}
	divisor := normalCount
	if divisor == 0 {
		divisor = 1
	}
	var means [3]int64
	for i, value := range normalFanSums {
		means[i] = value / divisor
	}
	averageCandidate, err := candidateFromFans(means, setting)
	if err != nil {
		return AudienceCandidates{}, err
	}
	cards, err := indexRows(account.Cards, "UserCard", func(v UserCard) (string, error) { return checkedID(v.fields, "cardId", v.CardID) })
	if err != nil {
		return AudienceCandidates{}, err
	}
	positions, err := deckPositions(account, deckNumber)
	if err != nil {
		return AudienceCandidates{}, err
	}
	result := AudienceCandidates{DeckNumber: deckNumber, Cards: []AudienceCardCandidate{}, NormalCharacterAverageCandidate: Integer(averageCandidate), ServerAllocationSupported: false}
	for _, p := range positions {
		if _, ok := cards[p.CardID]; !ok {
			return AudienceCandidates{}, invalid("UserCard", "deck card is missing")
		}
		definition, err := m.card(p.CardID)
		if err != nil {
			return AudienceCandidates{}, err
		}
		if err := requireFields(definition.fields, "characterId"); err != nil {
			return AudienceCandidates{}, err
		}
		if _, ok := characters[definition.CharacterID]; !ok {
			return AudienceCandidates{}, invalid("UserCharacter", "deck character is missing")
		}
		characterDefinition, ok := m.characters[definition.CharacterID]
		if !ok {
			return AudienceCandidates{}, invalid("Character", "missing definition")
		}
		typ := characterDefinition.Type
		if typ != 1 && typ != 3 && typ != 4 {
			return AudienceCandidates{}, unsupported("audience candidate", "unsupported character type")
		}
		modified := raw[definition.CharacterID]
		if typ != 1 {
			modified = averageCandidate
		}
		result.Cards = append(result.Cards, AudienceCardCandidate{Position: int64(p.Position), CardID: p.CardID, CharacterID: definition.CharacterID, RawCandidate: Integer(raw[definition.CharacterID]), ClientModifiedCandidate: Integer(modified), UsesNormalCharacterAverage: typ != 1})
	}
	return result, nil
}
