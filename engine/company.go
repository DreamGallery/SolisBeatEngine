package engine

import (
	"math"
	"sort"
)

const companyNormalAverageRule = "P003-company-normal-average-v1"

// companyBonusResolver keeps the pre-Live normal-character derivation local to
// one build. Cached UserCharacter bonuses are used only for normal characters.
type companyBonusResolver struct {
	characters      []UserCharacter
	master          *masterIndex
	averageComputed bool
	averagedBonuses []CompanyParameterBonus
}

func (r *companyBonusResolver) characterType(id string) (Integer, error) {
	if err := requireFields(r.master.master.fields, "Character"); err != nil {
		return 0, err
	}
	definition, ok := r.master.characters[id]
	if !ok {
		return 0, invalid("Character", "missing definition")
	}
	if err := requireFields(definition.fields, "type"); err != nil {
		return 0, err
	}
	if definition.Type < 1 || definition.Type > 4 {
		return 0, unsupported("company bonus", "unsupported character type")
	}
	return definition.Type, nil
}

func (r *companyBonusResolver) forCharacter(character UserCharacter) ([]CompanyParameterBonus, error) {
	typ, err := r.characterType(character.CharacterID)
	if err != nil {
		return nil, err
	}
	switch typ {
	case 1:
		if err := requireFields(character.fields, "companyBonusParameterInfos"); err != nil {
			return nil, err
		}
		return character.CompanyBonusParameterInfos, nil
	case 3, 4:
		if !r.averageComputed {
			point, err := r.normalAveragePoint()
			if err != nil {
				return nil, err
			}
			r.averagedBonuses, err = r.bonusesAtPoint(point)
			if err != nil {
				return nil, err
			}
			r.averageComputed = true
		}
		return r.averagedBonuses, nil
	default:
		return nil, unsupported("company bonus", "unsupported deck character type")
	}
}

func (r *companyBonusResolver) normalAveragePoint() (int64, error) {
	var sum, count int64
	for _, character := range r.characters {
		typ, err := r.characterType(character.CharacterID)
		if err != nil {
			return 0, err
		}
		if typ != 1 {
			continue
		}
		if err := requireFields(character.fields, "companyEnjoyPoint"); err != nil {
			return 0, err
		}
		if err := nonnegative("company enjoy point", character.CompanyEnjoyPoint); err != nil {
			return 0, err
		}
		sum, err = addBonus(sum, int64(character.CompanyEnjoyPoint))
		if err != nil {
			return 0, err
		}
		count++
	}
	if count == 0 {
		return 0, invalid("company enjoy point", "normal-character average requires a nonempty collection")
	}
	// CacheAverageCompanyEnjoyPoint uses LINQ Average on the stored int64
	// points, then floors its binary64 result. Preserve that conversion even
	// above 2^53; exact integer division can differ in this supported domain.
	average := math.Floor(float64(sum) / float64(count))
	if math.IsInf(average, 0) || math.IsNaN(average) || average >= 0x1p63 {
		return 0, unsupported("company enjoy point", "average conversion exceeds int64")
	}
	return int64(average), nil
}

func (r *companyBonusResolver) bonusesAtPoint(point int64) ([]CompanyParameterBonus, error) {
	if err := requireFields(r.master.master.fields, "CompanyEnjoyCharacterLevel"); err != nil {
		return nil, err
	}
	levels := r.master.master.CompanyEnjoyCharacterLevels
	if len(levels) == 0 {
		return nil, invalid("CompanyEnjoyCharacterLevel", "must contain definitions")
	}
	// The client selects the current level by point threshold, then includes
	// all level keys through that level. Per-row threshold accumulation is
	// equivalent only for strictly increasing thresholds by level key.
	// Sort a copy so the caller's master array order remains unchanged.
	levels = append([]CompanyEnjoyCharacterLevel(nil), levels...)
	sort.Slice(levels, func(i, j int) bool { return levels[i].LevelKey < levels[j].LevelKey })
	seen := make(map[Integer]bool, len(levels))
	var sums [6]int64
	for i, level := range levels {
		if err := requireFields(level.fields, "levelKey", "requiredPoint", "bonusParameterType", "bonusParameterUpPermil"); err != nil {
			return nil, err
		}
		if level.LevelKey <= 0 || seen[level.LevelKey] {
			return nil, invalid("CompanyEnjoyCharacterLevel", "invalid or duplicate level key")
		}
		if level.LevelKey > math.MaxInt32 || level.UpPermille > math.MaxInt32 {
			return nil, invalid("CompanyEnjoyCharacterLevel", "level key and bonus must fit source int32 fields")
		}
		seen[level.LevelKey] = true
		if err := nonnegative("CompanyEnjoyCharacterLevel", level.RequiredPoint, level.UpPermille); err != nil {
			return nil, err
		}
		if i > 0 && level.RequiredPoint <= levels[i-1].RequiredPoint {
			return nil, unsupported("CompanyEnjoyCharacterLevel", "point thresholds must strictly increase with level key")
		}
		// The initial level has ParameterType.None and zero bonus.
		if level.ParameterType == 0 && level.UpPermille == 0 {
			continue
		}
		if _, err := parameterName(level.ParameterType); err != nil {
			return nil, err
		}
		if int64(level.RequiredPoint) <= point {
			index := level.ParameterType - 1
			var err error
			sums[index], err = addBonus(sums[index], int64(level.UpPermille))
			if err != nil {
				return nil, err
			}
		}
	}
	bonuses := make([]CompanyParameterBonus, 6)
	for i, value := range sums {
		bonuses[i] = CompanyParameterBonus{ParameterType: Integer(i + 1), UpPermille: Integer(value)}
	}
	return bonuses, nil
}
