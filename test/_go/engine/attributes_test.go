package engine

import (
	"bytes"
	"encoding/json"
	"os"
	"reflect"
	"testing"
)

func syntheticDeck(t *testing.T) (AccountSnapshot, MasterTables, DeckAttributes) {
	t.Helper()
	data, err := os.ReadFile("../test/engine/vectors/synthetic_deck.json")
	if err != nil {
		t.Fatal(err)
	}
	var fixture struct {
		Origin string `json:"origin"`
		Inputs struct {
			Account json.RawMessage `json:"account_snapshot"`
			Master  json.RawMessage `json:"master_tables"`
		} `json:"inputs"`
		Expected DeckAttributes `json:"expected"`
	}
	if err := json.Unmarshal(data, &fixture); err != nil {
		t.Fatal(err)
	}
	if fixture.Origin != "synthetic" {
		t.Fatal("fixture must be synthetic")
	}
	account, err := DecodeAccountSnapshot(fixture.Inputs.Account)
	if err != nil {
		t.Fatal(err)
	}
	master, err := DecodeMasterTables(fixture.Inputs.Master)
	if err != nil {
		t.Fatal(err)
	}
	return account, master, fixture.Expected
}

func TestSyntheticDeckVectors(t *testing.T) {
	account, master, expected := syntheticDeck(t)
	beforeAccount, _ := json.Marshal(account)
	beforeMaster, _ := json.Marshal(master)
	actual, err := BuildDeckAttributes(account, master, 42, BuildOptions{LiveType: 1})
	if err != nil {
		t.Fatal(err)
	}
	if actual.ParameterBonusCap != expected.ParameterBonusCap || len(actual.Cards) != len(expected.Cards) {
		t.Fatal("unexpected deck size/cap")
	}
	for i, card := range actual.Cards {
		want := expected.Cards[i]
		if card.CardID != want.CardID || card.Position != want.Position || card.RawParameters != want.RawParameters || card.Parameters != want.Parameters || card.ScoreBonuses != want.ScoreBonuses {
			t.Fatalf("card %d disagrees with manually fixed vector: %+v", i, card)
		}
	}
	for _, card := range actual.Cards {
		foundBenchYell := false
		for _, bonus := range card.Bonuses {
			if bonus.SourceKind == "global_yell" && bonus.SourceCardID == "c6" {
				foundBenchYell = true
			}
		}
		if !foundBenchYell {
			t.Fatal("owned Yell outside the deck was not applied")
		}
	}
	if len(actual.NonParameterEffects) != 2 {
		t.Fatalf("unexpected static effects: %d", len(actual.NonParameterEffects))
	}
	afterAccount, _ := json.Marshal(account)
	afterMaster, _ := json.Marshal(master)
	if !bytes.Equal(beforeAccount, afterAccount) || !bytes.Equal(beforeMaster, afterMaster) {
		t.Fatal("builder mutated its inputs")
	}
}

func TestBuildCardEffectiveAndBaseLevels(t *testing.T) {
	account, master, _ := syntheticDeck(t)
	effective, err := BuildCardParameters(account.Cards[0], master, false)
	if err != nil {
		t.Fatal(err)
	}
	base, err := BuildCardParameters(account.Cards[0], master, true)
	if err != nil {
		t.Fatal(err)
	}
	if effective.Dance != 333 || base.Dance != 33 || effective.Mental != 7 || effective.Technique != 11 {
		t.Fatal("incorrect level or Setting default selection")
	}
}

func TestObservedParametersNeverBecomeFallbackInputs(t *testing.T) {
	for _, name := range []string{"baseDance", "dance", "mental", "technique"} {
		t.Run(name, func(t *testing.T) {
			account, master, _ := syntheticDeck(t)
			switch name {
			case "baseDance":
				account.Cards[0].BaseDance = 99999
			case "dance":
				account.Cards[0].Dance = 99999
			case "mental":
				account.Cards[0].Mental = 99999
			case "technique":
				account.Cards[0].Technique = 99999
			}
			if _, err := BuildDeckAttributes(account, master, 42, BuildOptions{LiveType: 1}); !IsInvalidInput(err) {
				t.Fatalf("expected InvalidInput, got %v", err)
			}
		})
	}
}

func TestMasterAbilityDoesNotUnlockAnUnownedYell(t *testing.T) {
	account, master, _ := syntheticDeck(t)
	account.Cards[5].LiveAbilityID = ""
	actual, err := BuildDeckAttributes(account, master, 42, BuildOptions{LiveType: 1})
	if err != nil {
		t.Fatal(err)
	}
	if actual.Cards[0].Parameters.Dance != 727 || actual.Cards[1].Parameters.Dance != 422 {
		t.Fatal("master-only Yell was applied")
	}
}

func TestUnknownConditionsAndAttributeSourcesFail(t *testing.T) {
	tests := []struct {
		name   string
		mutate func(*AccountSnapshot, *MasterTables)
	}{
		{"unknown Yell", func(a *AccountSnapshot, m *MasterTables) { m.LiveAbilities[0].Levels[0].Type = 99 }},
		{"accessory effect Yell", func(a *AccountSnapshot, m *MasterTables) { m.LiveAbilities[0].Levels[0].Type = 25 }},
		{"photo level Yell", func(a *AccountSnapshot, m *MasterTables) { m.LiveAbilities[0].Levels[0].Type = 26 }},
		{"character-group-restricted accessory", func(a *AccountSnapshot, m *MasterTables) { m.Accessories[0].CharacterGroupID = "grp1" }},
		{"unknown card condition", func(a *AccountSnapshot, m *MasterTables) { m.PhotoAbilities[0].ConditionCardType = 99 }},
		{"unknown Live condition", func(a *AccountSnapshot, m *MasterTables) { m.PhotoAbilities[0].ConditionLiveType = 99 }},
		{"unknown target", func(a *AccountSnapshot, m *MasterTables) { m.PhotoTargets[0].Type = 99 }},
		{"character target", func(a *AccountSnapshot, m *MasterTables) { m.PhotoTargets[0].Type = 5 }},
		{"group target", func(a *AccountSnapshot, m *MasterTables) { m.PhotoTargets[0].Type = 6 }},
	}
	for _, c := range tests {
		t.Run(c.name, func(t *testing.T) {
			account, master, _ := syntheticDeck(t)
			c.mutate(&account, &master)
			if _, err := BuildDeckAttributes(account, master, 42, BuildOptions{LiveType: 1}); !IsUnsupportedRule(err) {
				t.Fatalf("expected UnsupportedRule, got %v", err)
			}
		})
	}
}

func TestPhotoConditionsUseSourceCardAndExplicitLiveType(t *testing.T) {
	account, master, _ := syntheticDeck(t)
	if _, err := BuildDeckAttributes(account, master, 42, BuildOptions{}); !IsUnsupportedRule(err) {
		t.Fatalf("missing Live type must fail, got %v", err)
	}
	master.PhotoAbilities[2].ConditionCardType = 2
	actual, err := BuildDeckAttributes(account, master, 42, BuildOptions{LiveType: 1})
	if err != nil {
		t.Fatal(err)
	}
	for _, card := range actual.Cards {
		if card.ScoreBonuses.BeatMultiplyPermille != 100 {
			t.Fatal("photo condition incorrectly tested target card")
		}
	}
	effect := actual.NonParameterEffects[1]
	if effect.ConditionSatisfied || len(effect.TargetPositions) != 0 {
		t.Fatal("inapplicable effect must remain explicitly marked")
	}
}

func TestPhotoEquipmentUsesCharacterIDs(t *testing.T) {
	account, master, _ := syntheticDeck(t)
	options := BuildOptions{LiveType: 1}
	baseline, err := BuildDeckAttributes(account, master, 42, options)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name    string
		allowed []string
		valid   bool
	}{
		{"legacy photo without a list", nil, true},
		{"unrestricted photo", []string{}, true},
		{"matching character", []string{"ch1"}, true},
		{"wearer is second in list", []string{"ch2", "ch1"}, true},
		{"other character in the deck", []string{"ch2"}, false},
		{"card ID instead of character ID", []string{"c1"}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			original := account.Photos[0]
			row := map[string]any{"photoId": original.PhotoID, "abilities": original.Abilities}
			if tc.allowed != nil {
				row["characterIds"] = tc.allowed
			}
			raw, err := json.Marshal(row)
			if err != nil {
				t.Fatal(err)
			}
			var photo UserPhoto
			if err := json.Unmarshal(raw, &photo); err != nil {
				t.Fatal(err)
			}
			input := account
			input.Photos = []UserPhoto{photo}
			got, err := BuildDeckAttributes(input, master, 42, options)
			if !tc.valid {
				if !IsInvalidInput(err) {
					t.Fatalf("expected InvalidInput for this wearer, got %v", err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(got, baseline) {
				t.Fatal("eligible photo changed deck attributes or bonuses")
			}
		})
	}
}

func TestPhotoTargetIndices(t *testing.T) {
	for _, c := range []struct {
		source, kind int64
		want         []int64
	}{{5, 3, []int64{1}}, {1, 4, []int64{2, 3}}, {2, 4, []int64{1, 4}}, {3, 4, []int64{1, 5}}, {4, 4, []int64{2}}, {5, 4, []int64{3}}, {2, 2, []int64{1, 2, 3, 4, 5}}, {3, 1, []int64{3}}} {
		_, master, _ := syntheticDeck(t)
		master.PhotoTargets[0].Type = Integer(c.kind)
		m, err := newMasterIndex(master)
		if err != nil {
			t.Fatal(err)
		}
		got, err := photoTargets(PhotoAbility{AbilityTargetID: "neighbor"}, c.source, m)
		if err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(got, c.want) {
			t.Fatalf("source %d kind %d: got %v, want %v", c.source, c.kind, got, c.want)
		}
	}
}

func TestMissingAndDuplicateDefinitionsFail(t *testing.T) {
	tests := []struct {
		name   string
		mutate func(*AccountSnapshot, *MasterTables)
	}{
		{"missing staff", func(a *AccountSnapshot, m *MasterTables) { m.StaffLevels = nil }},
		{"duplicate master card", func(a *AccountSnapshot, m *MasterTables) { m.Cards = append(m.Cards, m.Cards[0]) }},
		{"duplicate position", func(a *AccountSnapshot, m *MasterTables) { a.DeckPositions[0].Position = 2 }},
		{"missing owned deck card", func(a *AccountSnapshot, m *MasterTables) { a.Cards = a.Cards[1:] }},
		{"missing photo", func(a *AccountSnapshot, m *MasterTables) { a.Photos = nil }},
	}
	for _, c := range tests {
		t.Run(c.name, func(t *testing.T) {
			account, master, _ := syntheticDeck(t)
			c.mutate(&account, &master)
			if _, err := BuildDeckAttributes(account, master, 42, BuildOptions{LiveType: 1}); !IsInvalidInput(err) {
				t.Fatalf("expected InvalidInput, got %v", err)
			}
		})
	}
}

func TestCharacterRestrictedAccessoryMatchingAndMismatch(t *testing.T) {
	// Matching characterId applies identical param1/param2 permil+flat bonuses as unrestricted accessory.
	accountBase, masterBase, _ := syntheticDeck(t)
	baseRes, err := BuildDeckAttributes(accountBase, masterBase, 42, BuildOptions{LiveType: 1})
	if err != nil {
		t.Fatal(err)
	}

	accountMatch, masterMatch, _ := syntheticDeck(t)
	masterMatch.Accessories[0].CharacterID = "ch1"
	matchRes, err := BuildDeckAttributes(accountMatch, masterMatch, 42, BuildOptions{LiveType: 1})
	if err != nil {
		t.Fatalf("matching character-restricted accessory should succeed, got %v", err)
	}
	if matchRes.Cards[0].Parameters != baseRes.Cards[0].Parameters {
		t.Fatalf("matched personal accessory stats %+v != unrestricted %+v", matchRes.Cards[0].Parameters, baseRes.Cards[0].Parameters)
	}

	// Mismatched characterId fails closed with InvalidInput.
	accountBad, masterBad, _ := syntheticDeck(t)
	masterBad.Accessories[0].CharacterID = "ch2"
	if _, err := BuildDeckAttributes(accountBad, masterBad, 42, BuildOptions{LiveType: 1}); !IsInvalidInput(err) {
		t.Fatalf("mismatched character-restricted accessory must fail with InvalidInput, got %v", err)
	}
}
