package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

// openingCLIInputs builds a self-contained synthetic account + MasterDB directory
// inside t.TempDir() for CLI tests without relying on any external or private files.
func openingCLIInputs(t *testing.T, mutate func(map[string]any)) (string, string, map[string]any) {
	t.Helper()
	rawVec, err := os.ReadFile(filepath.Join("..", "..", "test", "engine", "vectors", "synthetic_deck.json"))
	if err != nil {
		t.Fatal(err)
	}
	var deckVec struct {
		Inputs struct {
			Account map[string]any `json:"account_snapshot"`
			Master  map[string]any `json:"master_tables"`
		} `json:"inputs"`
	}
	if err := json.Unmarshal(rawVec, &deckVec); err != nil {
		t.Fatal(err)
	}
	if dps, ok := deckVec.Inputs.Account["deckPositions"].([]any); ok {
		for _, item := range dps {
			if row, ok := item.(map[string]any); ok {
				row["number"] = 1
			}
		}
	}
	master := deckVec.Inputs.Master
	if cards, ok := master["Card"].([]any); ok {
		master["Card"] = append(cards, map[string]any{
			"id": "syn-card-1", "characterId": "ch1", "type": 1,
			"vocalRatioPermil": 600, "danceRatioPermil": 200, "visualRatioPermil": 200,
		})
	}
	if settings, ok := master["Setting"].([]any); ok && len(settings) > 0 {
		if s0, ok := settings[0].(map[string]any); ok {
			s0["statusEffectTypeStrengthList"] = []int{1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 13, 14, 15, 17, 18, 19, 20, 21, 22, 24, 25, 26}
			s0["statusEffectTypeWeaknessDownList"] = []int{1001, 1002, 1003, 1004, 1005, 1006, 1008}
			s0["statusEffectTypeWeaknessOtherList"] = []int{1007}
			s0["skillEfficacyTypeWeaknessDownList"] = []int{29, 30, 31, 32, 33, 63}
			s0["skillEfficacyTypeWeaknessOtherList"] = []int{49, 50, 65}
		}
	}
	master["Quest"] = []any{
		map[string]any{
			"id":                        "synthetic-quest",
			"musicId":                   "synthetic-music",
			"musicChartPatternId":       "synthetic-pattern",
			"position1AttributeType":    1,
			"position2AttributeType":    2,
			"position3AttributeType":    3,
			"position4AttributeType":    1,
			"position5AttributeType":    2,
			"beatDanceWeightPermil":     1000,
			"beatVocalWeightPermil":     1000,
			"beatVisualWeightPermil":    1000,
			"activeSkillWeightPermil":   1000,
			"specialSkillWeightPermil":  1000,
			"skillStaminaWeightPermil":  1000,
			"staminaRecoveryWeightPermil": 1000,
			"maxCapacity":               1000,
			"clearScore":                1,
			"mentalThreshold":           1000,
			"questPressureId":           "",
			"questAudienceAdvantageId":  "aud-syn",
			"questCharacterAdvantageId": "",
			"liveBonusGroupId":          "",
		},
	}
	master["QuestPressure"] = []any{}
	if _, ok := master["CompanyEnjoyCharacterLevel"]; !ok {
		master["CompanyEnjoyCharacterLevel"] = []any{}
	}
	master["Music"] = []any{map[string]any{"id": "synthetic-music", "comboAdvantageId": "combo-syn"}}
	master["MusicChartPattern"] = []any{
		map[string]any{"id": "synthetic-pattern", "number": 1, "type": 1, "position": 0},
		map[string]any{"id": "synthetic-pattern", "number": 2, "type": 2, "position": 1},
	}
	master["ComboAdvantage"] = []any{
		map[string]any{"id": "combo-syn", "comboCount": 0, "advantagePermil": 1000},
	}
	master["QuestAudienceAdvantage"] = []any{
		map[string]any{"id": "aud-syn", "audienceAmount": 0, "advantagePermil": 1000},
	}
	master["CharacterGroup"] = []any{}
	master["SkillTarget"] = []any{
		map[string]any{"id": "target-self", "type": 1, "isOpponent": false},
		map[string]any{"id": "target-all", "type": 2, "isOpponent": false},
	}
	master["SkillTrigger"] = []any{
		map[string]any{"id": "tg-before_active", "type": 2},
	}
	master["SkillEfficacy"] = []any{
		map[string]any{"id": "ef-score_get-2000", "type": 1, "name": "Score", "description": "2000", "grade": 0, "maxGrade": 0, "skillTargetId": "target-self"},
		map[string]any{"id": "ef-score_get-4000", "type": 1, "name": "SP Score", "description": "4000", "grade": 0, "maxGrade": 0, "skillTargetId": "target-self"},
		map[string]any{"id": "ef-visual_up-2-target-all-5", "type": 12, "name": "Visual Up", "description": "5", "grade": 2, "maxGrade": 10, "skillTargetId": "target-all"},
	}
	master["Skill"] = []any{
		map[string]any{
			"id": "synthetic-sp", "categoryType": 1,
			"levels": []any{map[string]any{"level": 1, "coolTime": 0, "stamina": 200, "staminaPermil": 0, "probabilityPermil": 1000, "limitCount": 0, "triggerId": "", "skillDetails": []any{map[string]any{"efficacyId": "ef-score_get-4000", "triggerId": ""}}}},
		},
		map[string]any{
			"id": "synthetic-a", "categoryType": 2,
			"levels": []any{map[string]any{"level": 1, "coolTime": 5, "stamina": 100, "staminaPermil": 0, "probabilityPermil": 1000, "limitCount": 0, "triggerId": "", "skillDetails": []any{map[string]any{"efficacyId": "ef-score_get-2000", "triggerId": ""}}}},
		},
		map[string]any{
			"id": "synthetic-open-visual", "categoryType": 3,
			"levels": []any{map[string]any{"level": 1, "coolTime": 10, "stamina": 50, "staminaPermil": 0, "probabilityPermil": 1000, "limitCount": 2, "triggerId": "tg-before_active", "skillDetails": []any{map[string]any{"efficacyId": "ef-visual_up-2-target-all-5", "triggerId": ""}}}},
		},
	}

	fixture := map[string]any{"account": deckVec.Inputs.Account, "master": master}
	if mutate != nil {
		mutate(fixture)
	}
	dir := t.TempDir()
	accPath := filepath.Join(dir, "account.json")
	accRaw, err := json.Marshal(fixture["account"])
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(accPath, accRaw, 0o600); err != nil {
		t.Fatal(err)
	}
	for name, val := range fixture["master"].(map[string]any) {
		raw, err := json.Marshal(val)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, name+".json"), raw, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return accPath, dir, fixture
}
