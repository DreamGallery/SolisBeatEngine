package engine

import (
	"encoding/json"
	"math"
	"reflect"
	"testing"
)

func companyLevels() []CompanyEnjoyCharacterLevel {
	return []CompanyEnjoyCharacterLevel{
		{LevelKey: 1, RequiredPoint: 0},
		{LevelKey: 2, RequiredPoint: 10, ParameterType: 1, UpPermille: 100},
		{LevelKey: 3, RequiredPoint: 11, ParameterType: 1, UpPermille: 20},
		{LevelKey: 4, RequiredPoint: 12, ParameterType: 2, UpPermille: 40},
	}
}

func companyResolver(t *testing.T, points ...Integer) companyBonusResolver {
	t.Helper()
	master := MasterTables{CompanyEnjoyCharacterLevels: companyLevels()}
	characters := []UserCharacter{{CharacterID: "special", CompanyEnjoyPoint: math.MaxInt64}}
	master.Characters = append(master.Characters, CharacterDefinition{ID: "special", Type: 3})
	for i, point := range points {
		id := string(rune('a' + i))
		characters = append(characters, UserCharacter{CharacterID: id, CompanyEnjoyPoint: point})
		master.Characters = append(master.Characters, CharacterDefinition{ID: id, Type: 1})
	}
	index, err := newMasterIndex(master)
	if err != nil {
		t.Fatal(err)
	}
	return companyBonusResolver{characters: characters, master: index}
}

func TestCompanyAverageFloorAndCumulativeThresholds(t *testing.T) {
	for _, c := range []struct {
		name   string
		points []Integer
		want   [6]Integer
	}{
		{"zero sentinel", []Integer{0, 0}, [6]Integer{}},
		{"below threshold", []Integer{9, 10}, [6]Integer{}},
		{"at threshold", []Integer{9, 11}, [6]Integer{100}},
		{"floor before threshold", []Integer{10, 11}, [6]Integer{100}},
		{"cumulative same parameter", []Integer{11, 11}, [6]Integer{120}},
		{"next parameter threshold", []Integer{12, 12}, [6]Integer{120, 40}},
	} {
		t.Run(c.name, func(t *testing.T) {
			r := companyResolver(t, c.points...)
			bonuses, err := r.forCharacter(r.characters[0])
			if err != nil {
				t.Fatal(err)
			}
			var values [6]Integer
			for _, bonus := range bonuses {
				values[bonus.ParameterType-1] = bonus.UpPermille
			}
			if values != c.want {
				t.Fatalf("got %v, want manually fixed %v", values, c.want)
			}
		})
	}
}

func TestCompanyThresholdOrderAndOriginalArrayOrder(t *testing.T) {
	r := companyResolver(t, 12)
	levels := r.master.master.CompanyEnjoyCharacterLevels
	r.master.master.CompanyEnjoyCharacterLevels = []CompanyEnjoyCharacterLevel{levels[2], levels[0], levels[3], levels[1]}
	before, _ := json.Marshal(r.master.master)
	bonuses, err := r.forCharacter(r.characters[0])
	if err != nil || bonuses[0].UpPermille != 120 || bonuses[1].UpPermille != 40 {
		t.Fatalf("array order changed threshold selection: %v, %v", bonuses, err)
	}
	after, _ := json.Marshal(r.master.master)
	if string(before) != string(after) {
		t.Fatal("threshold validation reordered the caller's master array")
	}
	for _, c := range []struct {
		name  string
		point Integer
	}{
		{"decreasing threshold", 9},
		{"equal thresholds", 10},
	} {
		t.Run(c.name, func(t *testing.T) {
			r := companyResolver(t, 0)
			r.master.master.CompanyEnjoyCharacterLevels[2].RequiredPoint = c.point
			if _, err := r.forCharacter(r.characters[0]); !IsUnsupportedRule(err) {
				t.Fatalf("ambiguous level table was accepted: %v", err)
			}
		})
	}
}

func TestCompanyAverageUsesClientBinary64Conversion(t *testing.T) {
	// The checked int64 sum is 9007199254740995. Its binary64 conversion
	// rounds to 9007199254740996 before division by two. Integer division
	// would instead produce 4503599627370497, changing this threshold.
	r := companyResolver(t, 9007199254740994, 1)
	point, err := r.normalAveragePoint()
	if err != nil || point != 4503599627370498 {
		t.Fatalf("got point %d, %v", point, err)
	}
	r.master.master.CompanyEnjoyCharacterLevels = []CompanyEnjoyCharacterLevel{{LevelKey: 1, RequiredPoint: 4503599627370498, ParameterType: 1, UpPermille: 75}}
	bonuses, err := r.forCharacter(r.characters[0])
	if err != nil || bonuses[0].UpPermille != 75 {
		t.Fatalf("binary64 threshold was not reached: %v, %v", bonuses, err)
	}
}

func TestCompanyAverageInvalidAndOverflowInputs(t *testing.T) {
	for _, c := range []struct {
		name        string
		points      []Integer
		unsupported bool
	}{
		{"empty normal collection", nil, false},
		{"negative point", []Integer{-1}, false},
		{"checked sum overflow", []Integer{math.MaxInt64, 1}, true},
		{"binary64 conversion exceeds int64", []Integer{math.MaxInt64}, true},
	} {
		t.Run(c.name, func(t *testing.T) {
			r := companyResolver(t, c.points...)
			_, err := r.forCharacter(r.characters[0])
			if c.unsupported && !IsUnsupportedRule(err) || !c.unsupported && !IsInvalidInput(err) {
				t.Fatalf("wrong error class: %v", err)
			}
		})
	}
}

func TestCompanySpecialUsesAllPreNormalCharacters(t *testing.T) {
	// n4 has no owned card or deck position. It still participates in the
	// normal average: (9+9+9+21)/4 = 12. Both special caches are stale.
	account := AccountSnapshot{}
	master := MasterTables{
		Settings:                    []Setting{{CardDefaultMental: 10, CardDefaultTechnique: 10, LiveMaxParameterBonusPermille: 1000000}},
		CardParameters:              []CardParameter{{ID: "p", Level: 1, Value: 100, StaminaValue: 100}},
		CardRarities:                []CardRarity{{Rarity: 1, ParameterBonusPermille: 1000}},
		CompanyEnjoyCharacterLevels: companyLevels(),
	}
	ids := []string{"n1", "n2", "n3", "s3", "s4"}
	for i, id := range ids {
		typ := Integer(1)
		if i >= 3 {
			typ = Integer(i)
		}
		master.Characters = append(master.Characters, CharacterDefinition{ID: id, Type: typ})
		master.Cards = append(master.Cards, CardDefinition{ID: id, CharacterID: id, Type: 1, CardParameterID: "p", DanceRatioPermille: 1000, VocalRatioPermille: 1000, VisualRatioPermille: 1000, StaminaRatioPermille: 1000})
		account.Cards = append(account.Cards, UserCard{CardID: id, Level: 1, BaseLevel: 1, Rarity: 1, Dance: 100, Vocal: 100, Visual: 100, Stamina: 100, Mental: 10, Technique: 10, BaseDance: 100, BaseVocal: 100, BaseVisual: 100, BaseStamina: 100})
		account.DeckPositions = append(account.DeckPositions, DeckPosition{Number: 1, Position: Integer(i + 1), CardID: id})
		account.Characters = append(account.Characters, UserCharacter{CharacterID: id, CompanyEnjoyPoint: 9, CompanyBonusParameterInfos: []CompanyParameterBonus{{ParameterType: 1, UpPermille: 300}}})
	}
	account.Characters = append(account.Characters, UserCharacter{CharacterID: "n4", CompanyEnjoyPoint: 21})
	master.Characters = append(master.Characters, CharacterDefinition{ID: "n4", Type: 1})
	account.Characters[3].CompanyBonusParameterInfos = []CompanyParameterBonus{{ParameterType: 1, UpPermille: 9999}}
	account.Characters[4].CompanyBonusParameterInfos = nil
	beforeAccount, _ := json.Marshal(account)
	beforeMaster, _ := json.Marshal(master)
	got, err := BuildDeckAttributes(account, master, 1, BuildOptions{})
	if err != nil {
		t.Fatal(err)
	}
	for i, card := range got.Cards {
		want := ParameterValues{Dance: 130, Vocal: 100, Visual: 100, Stamina: 100, Mental: 10, Technique: 10}
		if i >= 3 {
			want.Dance, want.Vocal = 112, 104
		}
		if card.Parameters != want {
			t.Fatalf("card %s: got %+v, want %+v", card.CardID, card.Parameters, want)
		}
	}
	if !reflect.DeepEqual(got.Rules, []string{"P001", "P002", companyNormalAverageRule}) {
		t.Fatalf("company rule version absent or repeated: %v", got.Rules)
	}
	afterAccount, _ := json.Marshal(account)
	afterMaster, _ := json.Marshal(master)
	if string(beforeAccount) != string(afterAccount) || string(beforeMaster) != string(afterMaster) {
		t.Fatal("company derivation mutated pre-Live inputs")
	}
}

func TestCompanyRequiredFieldsAreConditional(t *testing.T) {
	account, master, _ := syntheticDeck(t)
	// These decoded normal characters contain neither companyEnjoyPoint nor
	// the global CompanyEnjoyCharacterLevel table and must remain supported.
	if _, err := BuildDeckAttributes(account, master, 42, BuildOptions{LiveType: 1}); err != nil {
		t.Fatal(err)
	}
	master.Characters[0].Type = 3
	if _, err := BuildDeckAttributes(account, master, 42, BuildOptions{LiveType: 1}); !IsInvalidInput(err) {
		t.Fatalf("missing normal points became zero: %v", err)
	}
	r := companyResolver(t, 10)
	var missing UserCharacter
	if err := json.Unmarshal([]byte(`{"characterId":"a"}`), &missing); err != nil {
		t.Fatal(err)
	}
	r.characters[1] = missing
	if _, err := r.forCharacter(r.characters[0]); !IsInvalidInput(err) {
		t.Fatalf("missing point accepted: %v", err)
	}
	var missingThreshold CompanyEnjoyCharacterLevel
	if err := json.Unmarshal([]byte(`{"levelKey":1,"bonusParameterType":1,"bonusParameterUpPermil":50}`), &missingThreshold); err != nil {
		t.Fatal(err)
	}
	r = companyResolver(t, 10)
	r.master.master.CompanyEnjoyCharacterLevels = []CompanyEnjoyCharacterLevel{missingThreshold}
	if _, err := r.forCharacter(r.characters[0]); !IsInvalidInput(err) {
		t.Fatalf("missing threshold accepted: %v", err)
	}
}

func TestCompanyUnknownClassificationAndMalformedLevelsFail(t *testing.T) {
	for _, c := range []struct {
		name        string
		mutate      func(*companyBonusResolver)
		unsupported bool
	}{
		{"unknown character type", func(r *companyBonusResolver) {
			r.master.characters["special"] = CharacterDefinition{ID: "special", Type: 99}
		}, true},
		{"unsupported deck type", func(r *companyBonusResolver) {
			r.master.characters["special"] = CharacterDefinition{ID: "special", Type: 2}
		}, true},
		{"missing Character definition", func(r *companyBonusResolver) { delete(r.master.characters, "special") }, false},
		{"missing global level table", func(r *companyBonusResolver) { r.master.master.CompanyEnjoyCharacterLevels = nil }, false},
		{"duplicate level", func(r *companyBonusResolver) {
			r.master.master.CompanyEnjoyCharacterLevels = append(r.master.master.CompanyEnjoyCharacterLevels, companyLevels()[0])
		}, false},
		{"unknown level effect", func(r *companyBonusResolver) { r.master.master.CompanyEnjoyCharacterLevels[1].ParameterType = 99 }, true},
		{"nonzero None effect", func(r *companyBonusResolver) { r.master.master.CompanyEnjoyCharacterLevels[0].UpPermille = 1 }, true},
		{"negative threshold", func(r *companyBonusResolver) { r.master.master.CompanyEnjoyCharacterLevels[1].RequiredPoint = -1 }, false},
		{"level key exceeds source int32", func(r *companyBonusResolver) {
			r.master.master.CompanyEnjoyCharacterLevels[1].LevelKey = math.MaxInt32 + 1
		}, false},
		{"bonus exceeds source int32", func(r *companyBonusResolver) {
			r.master.master.CompanyEnjoyCharacterLevels[1].UpPermille = math.MaxInt32 + 1
		}, false},
		{"int64 bonus exceeds source domain", func(r *companyBonusResolver) {
			r.master.master.CompanyEnjoyCharacterLevels[1].UpPermille = math.MaxInt64
		}, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			r := companyResolver(t, 11)
			c.mutate(&r)
			_, err := r.forCharacter(r.characters[0])
			if c.unsupported && !IsUnsupportedRule(err) || !c.unsupported && !IsInvalidInput(err) {
				t.Fatalf("wrong error class: %v", err)
			}
		})
	}
}
