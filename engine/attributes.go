package engine

import (
	"math"
	"slices"
	"sort"
	"strconv"
)

var parameterNames = [6]string{"dance", "vocal", "visual", "stamina", "mental", "technique"}

type parameterKey struct {
	ID    string
	Level Integer
}

type staffKey struct{ ParameterType, Level Integer }

type masterIndex struct {
	master         MasterTables
	cards          map[string]CardDefinition
	parameters     map[parameterKey]CardParameter
	rarities       map[Integer]CardRarity
	abilities      map[string]LiveAbility
	staffs         map[staffKey]StaffLevel
	accessories    map[string]Accessory
	photoAbilities map[string]PhotoAbility
	photoTargets   map[string]PhotoAbilityTarget
	characters     map[string]CharacterDefinition
}

func indexRows[T any, K comparable](rows []T, name string, key func(T) (K, error)) (map[K]T, error) {
	result := make(map[K]T, len(rows))
	for _, row := range rows {
		k, err := key(row)
		if err != nil {
			return nil, err
		}
		if _, exists := result[k]; exists {
			return nil, invalid(name, "duplicate definition")
		}
		result[k] = row
	}
	return result, nil
}

func checkedID(fields fieldSet, name, value string) (string, error) {
	if err := requireFields(fields, name); err != nil {
		return "", err
	}
	if value == "" {
		return "", invalid(name, "identifier must not be empty")
	}
	return value, nil
}

func nonnegative(name string, values ...Integer) error {
	for _, v := range values {
		if v < 0 {
			return invalid(name, "must be nonnegative")
		}
	}
	return nil
}

func addBonus(a, b int64) (int64, error) {
	if a < 0 || b < 0 {
		return 0, invalid("bonus", "must be nonnegative")
	}
	if b > math.MaxInt64-a {
		return 0, unsupported("bonus", "int64 aggregation overflow")
	}
	return a + b, nil
}

func newMasterIndex(master MasterTables) (*masterIndex, error) {
	m := &masterIndex{master: master}
	var err error
	m.cards, err = indexRows(master.Cards, "Card", func(v CardDefinition) (string, error) { return checkedID(v.fields, "id", v.ID) })
	if err != nil {
		return nil, err
	}
	m.parameters, err = indexRows(master.CardParameters, "CardParameter", func(v CardParameter) (parameterKey, error) {
		if err := requireFields(v.fields, "id", "level"); err != nil {
			return parameterKey{}, err
		}
		if err := nonnegative("level", v.Level); err != nil {
			return parameterKey{}, err
		}
		return parameterKey{v.ID, v.Level}, nil
	})
	if err != nil {
		return nil, err
	}
	m.rarities, err = indexRows(master.CardRarities, "CardRarity", func(v CardRarity) (Integer, error) {
		if err := requireFields(v.fields, "rarity"); err != nil {
			return 0, err
		}
		return v.Rarity, nil
	})
	if err != nil {
		return nil, err
	}
	m.abilities, err = indexRows(master.LiveAbilities, "LiveAbility", func(v LiveAbility) (string, error) { return checkedID(v.fields, "id", v.ID) })
	if err != nil {
		return nil, err
	}
	m.staffs, err = indexRows(master.StaffLevels, "StaffLevel", func(v StaffLevel) (staffKey, error) {
		if err := requireFields(v.fields, "parameterType", "level"); err != nil {
			return staffKey{}, err
		}
		return staffKey{v.ParameterType, v.Level}, nil
	})
	if err != nil {
		return nil, err
	}
	m.accessories, err = indexRows(master.Accessories, "Accessory", func(v Accessory) (string, error) { return checkedID(v.fields, "id", v.ID) })
	if err != nil {
		return nil, err
	}
	m.photoAbilities, err = indexRows(master.PhotoAbilities, "PhotoAbility", func(v PhotoAbility) (string, error) { return checkedID(v.fields, "id", v.ID) })
	if err != nil {
		return nil, err
	}
	m.photoTargets, err = indexRows(master.PhotoTargets, "PhotoAbilityTarget", func(v PhotoAbilityTarget) (string, error) { return checkedID(v.fields, "id", v.ID) })
	if err != nil {
		return nil, err
	}
	m.characters, err = indexRows(master.Characters, "Character", func(v CharacterDefinition) (string, error) { return checkedID(v.fields, "id", v.ID) })
	if err != nil {
		return nil, err
	}
	return m, nil
}

func (m *masterIndex) setting() (Setting, error) {
	if err := requireFields(m.master.fields, "Setting"); err != nil {
		return Setting{}, err
	}
	if len(m.master.Settings) != 1 {
		return Setting{}, invalid("Setting", "must contain exactly one definition")
	}
	return m.master.Settings[0], nil
}

func (m *masterIndex) card(id string) (CardDefinition, error) {
	if err := requireFields(m.master.fields, "Card"); err != nil {
		return CardDefinition{}, err
	}
	v, ok := m.cards[id]
	if !ok {
		return CardDefinition{}, invalid("Card", "missing definition")
	}
	return v, nil
}

// BuildCardParameters recomputes the card's raw parameters and checks observed
// User.Get fields. baseLevel selects baseLevel/base*; false uses effective level.
func BuildCardParameters(card UserCard, master MasterTables, baseLevel bool) (ParameterValues, error) {
	m, err := newMasterIndex(master)
	if err != nil {
		return ParameterValues{}, err
	}
	return buildCardParameters(card, m, baseLevel)
}

func buildCardParameters(card UserCard, m *masterIndex, baseLevel bool) (ParameterValues, error) {
	fields := []string{"cardId", "rarity", "level", "dance", "vocal", "visual", "stamina", "mental", "technique"}
	level := card.Level
	observed := [6]Integer{card.Dance, card.Vocal, card.Visual, card.Stamina, card.Mental, card.Technique}
	if baseLevel {
		fields = []string{"cardId", "rarity", "baseLevel", "baseDance", "baseVocal", "baseVisual", "baseStamina"}
		level = card.BaseLevel
		observed = [6]Integer{card.BaseDance, card.BaseVocal, card.BaseVisual, card.BaseStamina}
	}
	if err := requireFields(card.fields, fields...); err != nil {
		return ParameterValues{}, err
	}
	if err := nonnegative("UserCard", level, card.Rarity); err != nil {
		return ParameterValues{}, err
	}
	definition, err := m.card(card.CardID)
	if err != nil {
		return ParameterValues{}, err
	}
	if err := requireFields(definition.fields, "cardParameterId", "danceRatioPermil", "vocalRatioPermil", "visualRatioPermil", "staminaRatioPermil"); err != nil {
		return ParameterValues{}, err
	}
	if err := requireFields(m.master.fields, "CardParameter", "CardRarity"); err != nil {
		return ParameterValues{}, err
	}
	parameter, ok := m.parameters[parameterKey{definition.CardParameterID, level}]
	if !ok {
		return ParameterValues{}, invalid("CardParameter", "missing definition")
	}
	rarity, ok := m.rarities[card.Rarity]
	if !ok {
		return ParameterValues{}, invalid("CardRarity", "missing definition")
	}
	if err := requireFields(parameter.fields, "value", "staminaValue"); err != nil {
		return ParameterValues{}, err
	}
	if err := requireFields(rarity.fields, "parameterBonusPermil"); err != nil {
		return ParameterValues{}, err
	}
	ratios := [4]Integer{definition.DanceRatioPermille, definition.VocalRatioPermille, definition.VisualRatioPermille, definition.StaminaRatioPermille}
	var result [6]int64
	for i, ratio := range ratios {
		value := parameter.Value
		if i == 3 {
			value = parameter.StaminaValue
		}
		result[i], err = ComputeCardParameter(int64(value), int64(ratio), int64(rarity.ParameterBonusPermille))
		if err != nil {
			return ParameterValues{}, err
		}
	}
	setting, err := m.setting()
	if err != nil {
		return ParameterValues{}, err
	}
	if err := requireFields(setting.fields, "cardDefaultMental", "cardDefaultTechnique"); err != nil {
		return ParameterValues{}, err
	}
	if err := nonnegative("Setting", setting.CardDefaultMental, setting.CardDefaultTechnique); err != nil {
		return ParameterValues{}, err
	}
	result[4], result[5] = int64(setting.CardDefaultMental), int64(setting.CardDefaultTechnique)
	count := 6
	if baseLevel {
		count = 4
	}
	for i := 0; i < count; i++ {
		if int64(observed[i]) != result[i] {
			return ParameterValues{}, invalid("UserCard "+parameterNames[i], "observed value disagrees with P001")
		}
	}
	return parameterValues(result), nil
}

func deckPositions(account AccountSnapshot, number int64) ([]DeckPosition, error) {
	if number < 0 {
		return nil, invalid("deck number", "must be nonnegative")
	}
	if err := requireFields(account.fields, "cards", "deckPositions"); err != nil {
		return nil, err
	}
	result := make([]DeckPosition, 0, 5)
	seenPositions := map[int64]bool{}
	seenCards := map[string]bool{}
	for _, p := range account.DeckPositions {
		if err := requireFields(p.fields, "number"); err != nil {
			return nil, err
		}
		if int64(p.Number) != number {
			continue
		}
		if err := requireFields(p.fields, "position", "cardId"); err != nil {
			return nil, err
		}
		position := int64(p.Position)
		if position < 1 || position > 5 || seenPositions[position] || seenCards[p.CardID] {
			return nil, invalid("deck positions", "invalid or duplicate position/card")
		}
		seenPositions[position], seenCards[p.CardID] = true, true
		result = append(result, p)
	}
	if len(result) != 5 {
		return nil, invalid("deck positions", "a supported deck requires positions 1 through 5")
	}
	sort.Slice(result, func(i, j int) bool { return result[i].Position < result[j].Position })
	return result, nil
}

func parameterName(kind Integer) (string, error) {
	if kind < 1 || kind > 6 {
		return "", unsupported("parameter type", "unsupported type")
	}
	return parameterNames[kind-1], nil
}

func effectBonus(kind, sourceID string, effectType, value Integer, cardID string, position *int64) (BonusContribution, error) {
	if effectType < 1 || effectType > 12 {
		return BonusContribution{}, unsupported("parameter effect", "unsupported type")
	}
	if err := nonnegative("effect value", value); err != nil {
		return BonusContribution{}, err
	}
	b := BonusContribution{SourceKind: kind, SourceID: sourceID, Parameter: parameterNames[(effectType-1)/2], SourceCardID: cardID, SourcePosition: position}
	if effectType%2 == 0 {
		b.Permille = value
	} else {
		b.Flat = value
	}
	return b, nil
}

func globalYell(cards []UserCard, m *masterIndex) ([]BonusContribution, []NonParameterEffect, error) {
	bonuses := []BonusContribution{}
	other := []NonParameterEffect{}
	for _, card := range cards {
		if err := requireFields(card.fields, "cardId", "liveAbilityId"); err != nil {
			return nil, nil, err
		}
		definition, err := m.card(card.CardID)
		if err != nil {
			return nil, nil, err
		}
		if card.LiveAbilityID == "" {
			continue
		}
		if err := requireFields(definition.fields, "liveAbilityId"); err != nil {
			return nil, nil, err
		}
		if definition.LiveAbilityID != card.LiveAbilityID {
			return nil, nil, unsupported("global Yell", "owned ability differs from Card definition")
		}
		if err := requireFields(card.fields, "liveAbilityLevel"); err != nil {
			return nil, nil, err
		}
		if err := requireFields(m.master.fields, "LiveAbility"); err != nil {
			return nil, nil, err
		}
		ability, ok := m.abilities[card.LiveAbilityID]
		if !ok {
			return nil, nil, invalid("LiveAbility", "missing owned ability definition")
		}
		if err := requireFields(ability.fields, "levels"); err != nil {
			return nil, nil, err
		}
		var selected LiveAbilityLevel
		count := 0
		for _, level := range ability.Levels {
			if err := requireFields(level.fields, "level"); err != nil {
				return nil, nil, err
			}
			if level.Level == card.LiveAbilityLevel {
				selected = level
				count++
			}
		}
		if count != 1 || card.LiveAbilityLevel < 1 {
			return nil, nil, invalid("LiveAbility", "missing or duplicate owned ability level")
		}
		if err := requireFields(selected.fields, "type", "value"); err != nil {
			return nil, nil, err
		}
		if err := nonnegative("LiveAbility", selected.Type, selected.Value); err != nil {
			return nil, nil, err
		}
		if selected.Type >= 1 && selected.Type <= 12 {
			bonus, err := effectBonus("global_yell", card.LiveAbilityID, selected.Type, selected.Value, card.CardID, nil)
			if err != nil {
				return nil, nil, err
			}
			bonuses = append(bonuses, bonus)
		} else if selected.Type >= 13 && selected.Type <= 24 {
			if err := requireFields(selected.fields, "skillId", "moodType"); err != nil {
				return nil, nil, err
			}
			other = append(other, NonParameterEffect{SourceKind: "global_yell", SourceID: card.LiveAbilityID, EffectType: selected.Type, Value: selected.Value, SourceCardID: card.CardID, TargetPositions: []int64{1, 2, 3, 4, 5}, SkillID: selected.SkillID, MoodType: selected.MoodType, ConditionSatisfied: true})
		} else {
			return nil, nil, unsupported("global Yell", "unsupported attribute-affecting or unknown effect")
		}
	}
	return bonuses, other, nil
}

func staffBonuses(staffs []UserStaff, m *masterIndex) ([]BonusContribution, error) {
	result := []BonusContribution{}
	for _, staff := range staffs {
		if err := requireFields(staff.fields, "parameterType", "level"); err != nil {
			return nil, err
		}
		if err := requireFields(m.master.fields, "StaffLevel"); err != nil {
			return nil, err
		}
		level, ok := m.staffs[staffKey{staff.ParameterType, staff.Level}]
		if !ok {
			return nil, invalid("StaffLevel", "missing definition")
		}
		if err := requireFields(level.fields, "advantage"); err != nil {
			return nil, err
		}
		if err := nonnegative("staff advantage", level.Advantage); err != nil {
			return nil, err
		}
		name, err := parameterName(staff.ParameterType)
		if err != nil {
			return nil, err
		}
		result = append(result, BonusContribution{SourceKind: "staff", SourceID: strconv.FormatInt(int64(staff.ParameterType), 10) + ":" + strconv.FormatInt(int64(staff.Level), 10), Parameter: name, Flat: level.Advantage})
	}
	return result, nil
}

func accessoryBonuses(p DeckPosition, cardID string, m *masterIndex) ([]BonusContribution, error) {
	if err := requireFields(p.fields, "part1AccessoryId", "part2AccessoryId"); err != nil {
		return nil, err
	}
	result := []BonusContribution{}
	position := int64(p.Position)
	for _, id := range []string{p.Part1AccessoryID, p.Part2AccessoryID} {
		if id == "" {
			continue
		}
		if err := requireFields(m.master.fields, "Accessory"); err != nil {
			return nil, err
		}
		a, ok := m.accessories[id]
		if !ok {
			return nil, invalid("Accessory", "missing definition")
		}
		if err := requireFields(a.fields, "characterId", "characterGroupId", "param1Type", "param1Value", "param1Permil", "param2Type", "param2Value", "param2Permil"); err != nil {
			return nil, err
		}
		if a.CharacterGroupID != "" {
			return nil, unsupported("Accessory", "character-group-restricted accessories are not implemented")
		}
		if a.CharacterID != "" {
			cardDef, err := m.card(cardID)
			if err != nil {
				return nil, err
			}
			if err := requireFields(cardDef.fields, "characterId"); err != nil {
				return nil, err
			}
			if cardDef.CharacterID != a.CharacterID {
				return nil, invalid("Accessory", "character-restricted accessory equipped on mismatched character")
			}
		}
		for _, values := range [][3]Integer{{a.Param1Type, a.Param1Permille, a.Param1Value}, {a.Param2Type, a.Param2Permille, a.Param2Value}} {
			if err := nonnegative("Accessory", values[:]...); err != nil {
				return nil, err
			}
			if values[0] == 0 {
				if values[1] != 0 || values[2] != 0 {
					return nil, invalid("Accessory", "unknown parameter has a nonzero bonus")
				}
				continue
			}
			name, err := parameterName(values[0])
			if err != nil {
				return nil, err
			}
			result = append(result, BonusContribution{SourceKind: "accessory", SourceID: id, Parameter: name, Permille: values[1], Flat: values[2], SourceCardID: cardID, SourcePosition: &position})
		}
	}
	return result, nil
}

func photoTargets(definition PhotoAbility, position int64, m *masterIndex) ([]int64, error) {
	if definition.AbilityTargetID == "" {
		return []int64{position}, nil
	}
	if err := requireFields(m.master.fields, "PhotoAbilityTarget"); err != nil {
		return nil, err
	}
	target, ok := m.photoTargets[definition.AbilityTargetID]
	if !ok {
		return nil, invalid("PhotoAbilityTarget", "missing definition")
	}
	if err := requireFields(target.fields, "type"); err != nil {
		return nil, err
	}
	switch target.Type {
	case 1:
		return []int64{position}, nil
	case 2:
		return []int64{1, 2, 3, 4, 5}, nil
	case 3:
		return []int64{1}, nil
	case 4:
		adjacency := [5][]int64{{2, 3}, {1, 4}, {1, 5}, {2}, {3}}
		return append([]int64{}, adjacency[position-1]...), nil
	default:
		return nil, unsupported("PhotoAbilityTarget", "unsupported target type")
	}
}

func photoCondition(definition PhotoAbility, cardType Integer, liveType int64) (bool, error) {
	if definition.ConditionCardType < 0 || definition.ConditionCardType > 3 || definition.ConditionLiveType < 0 || definition.ConditionLiveType > 2 {
		return false, unsupported("PhotoAbility", "unsupported condition type")
	}
	if definition.ConditionCardType != 0 && definition.ConditionCardType != cardType {
		return false, nil
	}
	if definition.ConditionLiveType != 0 {
		if liveType == 0 {
			return false, unsupported("PhotoAbility", "condition requires an explicit Live type")
		}
		if int64(definition.ConditionLiveType) != liveType {
			return false, nil
		}
	}
	return true, nil
}

func photoBonuses(positions []DeckPosition, cards map[string]UserCard, photos map[string]UserPhoto, m *masterIndex, liveType int64) (map[int64][]BonusContribution, []NonParameterEffect, error) {
	bonuses := map[int64][]BonusContribution{}
	other := []NonParameterEffect{}
	for _, p := range positions {
		card := cards[p.CardID]
		position := int64(p.Position)
		if err := requireFields(card.fields, "photoEquipableCount"); err != nil {
			return nil, nil, err
		}
		if err := nonnegative("photoEquipableCount", card.PhotoEquipableCount); err != nil {
			return nil, nil, err
		}
		if err := requireFields(p.fields, "photoIds"); err != nil {
			return nil, nil, err
		}
		cardDefinition, err := m.card(p.CardID)
		if err != nil {
			return nil, nil, err
		}
		if err := requireFields(cardDefinition.fields, "characterId", "type"); err != nil {
			return nil, nil, err
		}
		for i, id := range p.PhotoIDs {
			if int64(i) >= int64(card.PhotoEquipableCount) {
				break
			}
			if id == "" {
				continue
			}
			photo, ok := photos[id]
			if !ok {
				return nil, nil, invalid("UserPhoto", "equipped photo is missing")
			}
			if len(photo.CharacterIDs) != 0 && !slices.Contains(photo.CharacterIDs, cardDefinition.CharacterID) {
				return nil, nil, invalid("UserPhoto", "character-restricted photo equipped on mismatched character")
			}
			if err := requireFields(photo.fields, "abilities"); err != nil {
				return nil, nil, err
			}
			for _, ability := range photo.Abilities {
				if err := requireFields(ability.fields, "isAvailable"); err != nil {
					return nil, nil, err
				}
				if !ability.IsAvailable {
					continue
				}
				if err := requireFields(ability.fields, "photoAbilityId", "effectValue"); err != nil {
					return nil, nil, err
				}
				if err := nonnegative("photo effect", ability.EffectValue); err != nil {
					return nil, nil, err
				}
				if err := requireFields(m.master.fields, "PhotoAbility"); err != nil {
					return nil, nil, err
				}
				definition, ok := m.photoAbilities[ability.PhotoAbilityID]
				if !ok {
					return nil, nil, invalid("PhotoAbility", "missing definition")
				}
				if err := requireFields(definition.fields, "abilityType", "abilityTargetId", "conditionCardType", "conditionLiveType"); err != nil {
					return nil, nil, err
				}
				eligible, err := photoCondition(definition, cardDefinition.Type, liveType)
				if err != nil {
					return nil, nil, err
				}
				targets := []int64{}
				if eligible {
					targets, err = photoTargets(definition, position, m)
					if err != nil {
						return nil, nil, err
					}
				}
				typ := definition.AbilityType
				if typ >= 13 && typ <= 24 || typ >= 27 && typ <= 33 {
					if err := requireFields(definition.fields, "skillId", "moodType", "statusEffectType"); err != nil {
						return nil, nil, err
					}
					other = append(other, NonParameterEffect{SourceKind: "photo", SourceID: ability.PhotoAbilityID, EffectType: typ, Value: ability.EffectValue, SourceCardID: p.CardID, SourcePosition: &position, TargetPositions: targets, PhotoID: id, SkillID: definition.SkillID, MoodType: definition.MoodType, StatusEffectType: definition.StatusEffectType, ConditionCardType: definition.ConditionCardType, ConditionLiveType: definition.ConditionLiveType, ConditionSatisfied: eligible})
					continue
				}
				if typ < 1 || typ > 12 {
					return nil, nil, unsupported("PhotoAbility", "unsupported effect type")
				}
				for _, target := range targets {
					bonus, err := effectBonus("photo", id+":"+ability.PhotoAbilityID, typ, ability.EffectValue, p.CardID, &position)
					if err != nil {
						return nil, nil, err
					}
					bonuses[target] = append(bonuses[target], bonus)
				}
			}
		}
	}
	return bonuses, other, nil
}

func scoreBonuses(effects []NonParameterEffect, position int64) (ScoreBonusValues, error) {
	var sums [8]int64
	for _, effect := range effects {
		if effect.EffectType < 17 || effect.EffectType > 24 || !effect.ConditionSatisfied {
			continue
		}
		for _, target := range effect.TargetPositions {
			if target == position {
				index := effect.EffectType - 17
				value, err := addBonus(sums[index], int64(effect.Value))
				if err != nil {
					return ScoreBonusValues{}, err
				}
				sums[index] = value
				break
			}
		}
	}
	return ScoreBonusValues{Integer(sums[0]), Integer(sums[1]), Integer(sums[2]), Integer(sums[3]), Integer(sums[4]), Integer(sums[5]), Integer(sums[6]), Integer(sums[7])}, nil
}

// BuildDeckAttributes uses only User.Get and Master inputs. It does not accept
// a LiveResult and does not implement scoring, skill events, or RNG.
func BuildDeckAttributes(account AccountSnapshot, master MasterTables, deckNumber int64, options BuildOptions) (DeckAttributes, error) {
	if options.LiveType < 0 || options.LiveType > 2 {
		return DeckAttributes{}, unsupported("Live type", "supported values are unspecified=0, Score=1, Battle=2")
	}
	if err := requireFields(account.fields, "cards", "deckPositions", "characters", "staffs", "photos"); err != nil {
		return DeckAttributes{}, err
	}
	m, err := newMasterIndex(master)
	if err != nil {
		return DeckAttributes{}, err
	}
	positions, err := deckPositions(account, deckNumber)
	if err != nil {
		return DeckAttributes{}, err
	}
	cards, err := indexRows(account.Cards, "UserCard", func(v UserCard) (string, error) { return checkedID(v.fields, "cardId", v.CardID) })
	if err != nil {
		return DeckAttributes{}, err
	}
	characters, err := indexRows(account.Characters, "UserCharacter", func(v UserCharacter) (string, error) { return checkedID(v.fields, "characterId", v.CharacterID) })
	if err != nil {
		return DeckAttributes{}, err
	}
	photos, err := indexRows(account.Photos, "UserPhoto", func(v UserPhoto) (string, error) { return checkedID(v.fields, "photoId", v.PhotoID) })
	if err != nil {
		return DeckAttributes{}, err
	}
	for _, p := range positions {
		if _, ok := cards[p.CardID]; !ok {
			return DeckAttributes{}, invalid("UserCard", "deck card is missing")
		}
	}
	yell, other, err := globalYell(account.Cards, m)
	if err != nil {
		return DeckAttributes{}, err
	}
	staff, err := staffBonuses(account.Staffs, m)
	if err != nil {
		return DeckAttributes{}, err
	}
	photo, photoOther, err := photoBonuses(positions, cards, photos, m, options.LiveType)
	if err != nil {
		return DeckAttributes{}, err
	}
	other = append(other, photoOther...)
	setting, err := m.setting()
	if err != nil {
		return DeckAttributes{}, err
	}
	if err := requireFields(setting.fields, "liveMaxParameterBonusPermil"); err != nil {
		return DeckAttributes{}, err
	}
	if err := nonnegative("parameter bonus cap", setting.LiveMaxParameterBonusPermille); err != nil {
		return DeckAttributes{}, err
	}
	result := DeckAttributes{DeckNumber: deckNumber, Cards: []DeckCardAttributes{}, NonParameterEffects: other, ParameterBonusCap: setting.LiveMaxParameterBonusPermille, Rules: []string{"P001", "P002"}}
	company := companyBonusResolver{characters: account.Characters, master: m}
	for _, p := range positions {
		card := cards[p.CardID]
		definition, err := m.card(p.CardID)
		if err != nil {
			return DeckAttributes{}, err
		}
		if err := requireFields(definition.fields, "characterId", "type"); err != nil {
			return DeckAttributes{}, err
		}
		character, ok := characters[definition.CharacterID]
		if !ok {
			return DeckAttributes{}, invalid("UserCharacter", "deck character is missing")
		}
		if _, err := buildCardParameters(card, m, true); err != nil {
			return DeckAttributes{}, err
		}
		raw, err := buildCardParameters(card, m, false)
		if err != nil {
			return DeckAttributes{}, err
		}
		equipment, err := accessoryBonuses(p, p.CardID, m)
		if err != nil {
			return DeckAttributes{}, err
		}
		bonuses := make([]BonusContribution, 0, len(yell)+len(staff)+len(equipment)+len(photo[int64(p.Position)]))
		bonuses = append(bonuses, yell...)
		bonuses = append(bonuses, staff...)
		bonuses = append(bonuses, equipment...)
		bonuses = append(bonuses, photo[int64(p.Position)]...)
		companyBonuses, err := company.forCharacter(character)
		if err != nil {
			return DeckAttributes{}, err
		}
		for _, bonus := range companyBonuses {
			if err := requireFields(bonus.fields, "bonusParameterType", "bonusParameterUpPermil"); err != nil {
				return DeckAttributes{}, err
			}
			if err := nonnegative("Company bonus", bonus.UpPermille); err != nil {
				return DeckAttributes{}, err
			}
			name, err := parameterName(bonus.ParameterType)
			if err != nil {
				return DeckAttributes{}, err
			}
			bonuses = append(bonuses, BonusContribution{SourceKind: "company", SourceID: definition.CharacterID, Parameter: name, Permille: bonus.UpPermille, SourceCardID: p.CardID})
		}
		rawArray := raw.array()
		var values [6]int64
		for i, name := range parameterNames {
			var permille, flat int64
			for _, bonus := range bonuses {
				if bonus.Parameter == name {
					permille, err = addBonus(permille, int64(bonus.Permille))
					if err != nil {
						return DeckAttributes{}, err
					}
					flat, err = addBonus(flat, int64(bonus.Flat))
					if err != nil {
						return DeckAttributes{}, err
					}
				}
			}
			values[i], err = ComputeDeckParameter(rawArray[i], permille, flat, int64(setting.LiveMaxParameterBonusPermille))
			if err != nil {
				return DeckAttributes{}, err
			}
		}
		score, err := scoreBonuses(other, int64(p.Position))
		if err != nil {
			return DeckAttributes{}, err
		}
		result.Cards = append(result.Cards, DeckCardAttributes{Position: int64(p.Position), CardID: p.CardID, CharacterID: definition.CharacterID, CardType: definition.Type, Level: card.Level, RawParameters: raw, Parameters: parameterValues(values), Bonuses: bonuses, ScoreBonuses: score})
	}
	if company.averageComputed {
		result.Rules = append(result.Rules, companyNormalAverageRule)
	}
	return result, nil
}
