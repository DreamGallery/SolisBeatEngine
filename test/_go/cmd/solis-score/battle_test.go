package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestBattleSimulateCLIErrorsAndAccountPairing(t *testing.T) {
	tmp := t.TempDir()
	inPath := filepath.Join(tmp, "battle.json")
	if err := os.WriteFile(inPath, []byte(`{"quest_id":"q1","cards":[]}`), 0o600); err != nil {
		t.Fatal(err)
	}

	var out, errBuf bytes.Buffer
	if code := run([]string{"battle-simulate", "--master-dir", tmp, "--input", inPath, "--account", inPath}, &out, &errBuf); code != 2 {
		t.Fatalf("expected exit 2 when --account given without --deck, got %d (%s)", code, errBuf.String())
	}

	out.Reset()
	errBuf.Reset()
	if code := run([]string{"battle-simulate", "--master-dir", tmp, "--input", inPath, "--deck", "1"}, &out, &errBuf); code != 2 {
		t.Fatalf("expected exit 2 when --deck given without --account, got %d (%s)", code, errBuf.String())
	}

	out.Reset()
	errBuf.Reset()
	if code := run([]string{"battle-simulate"}, &out, &errBuf); code != 2 {
		t.Fatalf("expected usage exit 2 for missing args, got %d", code)
	}

	// Valid empty master fails cleanly with exit 1 on missing Master tables / card count
	out.Reset()
	errBuf.Reset()
	masterDir := tmp
	for _, f := range []string{"Quest.json", "Music.json", "MusicChartPattern.json", "ComboAdvantage.json", "QuestAudienceAdvantage.json", "CharacterGroup.json", "Skill.json", "SkillEfficacy.json", "SkillTarget.json", "SkillTrigger.json", "Setting.json", "Card.json"} {
		body := "[]"
		if f == "Setting.json" {
			body = "{}"
		}
		if err := os.WriteFile(filepath.Join(masterDir, f), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if code := run([]string{"battle-simulate", "--master-dir", masterDir, "--input", inPath}, &out, &errBuf); code != 1 {
		t.Fatalf("expected exit 1 for 0 cards in battle.json, got %d (%s)", code, errBuf.String())
	}
	_ = json.Valid(out.Bytes())
}

func TestBattleSimulateCLINoAccountBindsByCardIndexAndRejectsBadInputs(t *testing.T) {
	_, dir, _ := openingCLIInputs(t, func(fixture map[string]any) {
		master := fixture["master"].(map[string]any)
		master["QuestPressure"] = []any{}
		q := master["Quest"].([]any)[0].(map[string]any)
		q["beatDanceWeightPermil"] = 1000
		q["beatVocalWeightPermil"] = 1000
		q["beatVisualWeightPermil"] = 1000
	})

	cards := make([]map[string]any, 0, 10)
	for i := 1; i <= 10; i++ {
		sks := []map[string]any{
			{"skill_id": "synthetic-sp", "skill_level": 1, "status": map[string]any{"skillIndex": 1}},
			{"skill_id": "synthetic-a", "skill_level": 1, "status": map[string]any{"skillIndex": 2}},
		}
		if i == 2 {
			sks = append(sks, map[string]any{"skill_id": "synthetic-open-visual", "skill_level": 1, "status": map[string]any{"skillIndex": 3, "remainCount": 2}})
		}
		cards = append(cards, map[string]any{
			"card_index": i,
			"card_id":    "syn-card-1",
			"role_type":  1,
			"vocal":      5000 + i*100,
			"dance":      5000,
			"visual":     5000,
			"stamina":    5000,
			"max_stamina": 5000,
			"mental":     100,
			"technique":  100,
			"skills":     sks,
		})
	}
	baseObj := map[string]any{
		"quest_id":              "synthetic-quest",
		"total_audience_amount": 1000,
		"rng_seed":              7,
		"cards":                 cards,
	}
	baseBytes, _ := json.Marshal(baseObj)
	basePath := filepath.Join(dir, "base.json")
	_ = os.WriteFile(basePath, baseBytes, 0o600)

	suppPath := filepath.Join(dir, "music_supp.json")
	_ = os.WriteFile(suppPath, []byte(`{"legacy_overrides":{"legacy-song":{"beat_rate_permille":33}}}`), 0o600)

	// Omitting both beat_rate_permille and --music-supplement on a musicId-backed quest fails closed.
	var outFail, errFail bytes.Buffer
	if code := run([]string{"battle-simulate", "--master-dir", dir, "--input", basePath}, &outFail, &errFail); code != 1 {
		t.Fatalf("expected missing beat_rate_permille without --music-supplement to fail closed, got code=%d", code)
	}

	var outBase, errBuf bytes.Buffer
	if code := run([]string{"battle-simulate", "--master-dir", dir, "--music-supplement", suppPath, "--input", basePath}, &outBase, &errBuf); code != 0 {
		t.Fatalf("expected valid battle-simulate without --account, got code=%d stderr=%s", code, errBuf.String())
	}

	// Reversing cards by array order must keep identical output via card_index binding.
	revCards := make([]map[string]any, 10)
	for i := 0; i < 10; i++ {
		revCards[i] = cards[9-i]
	}
	revObj := map[string]any{
		"quest_id":              "synthetic-quest",
		"total_audience_amount": 1000,
		"rng_seed":              7,
		"cards":                 revCards,
	}
	revBytes, _ := json.Marshal(revObj)
	revPath := filepath.Join(dir, "rev.json")
	_ = os.WriteFile(revPath, revBytes, 0o600)

	var outRev bytes.Buffer
	errBuf.Reset()
	if code := run([]string{"battle-simulate", "--master-dir", dir, "--music-supplement", suppPath, "--input", revPath}, &outRev, &errBuf); code != 0 {
		t.Fatalf("expected reversed cards to succeed, got code=%d stderr=%s", code, errBuf.String())
	}
	if outBase.String() != outRev.String() {
		t.Fatalf("reordered cards changed output:\nbase=%s\nrev=%s", outBase.String(), outRev.String())
	}

	// Duplicate card_index and missing total_audience_amount must fail.
	dupCards := append([]map[string]any(nil), cards...)
	dupCards[1] = map[string]any{
		"card_index": 1, "card_id": "syn-card-1", "role_type": 1,
		"vocal": 5000, "dance": 5000, "visual": 5000, "stamina": 5000, "skills": []any{},
	}
	dupBytes, _ := json.Marshal(map[string]any{"quest_id": "synthetic-quest", "total_audience_amount": 1000, "cards": dupCards})
	dupPath := filepath.Join(dir, "dup.json")
	_ = os.WriteFile(dupPath, dupBytes, 0o600)
	outRev.Reset()
	errBuf.Reset()
	if code := run([]string{"battle-simulate", "--master-dir", dir, "--music-supplement", suppPath, "--input", dupPath}, &outRev, &errBuf); code != 1 {
		t.Fatalf("expected exit 1 on duplicate card_index in cards, got %d", code)
	}

	// Missing stat field and explicit "draw_permille": 0 via CLI JSON must fail closed.
	missingStatCards := append([]map[string]any(nil), cards...)
	c0 := map[string]any{}
	for k, v := range cards[0] {
		if k != "vocal" {
			c0[k] = v
		}
	}
	missingStatCards[0] = c0
	msBytes, _ := json.Marshal(map[string]any{"quest_id": "synthetic-quest", "total_audience_amount": 1000, "cards": missingStatCards})
	msPath := filepath.Join(dir, "missing_vocal.json")
	_ = os.WriteFile(msPath, msBytes, 0o600)
	outRev.Reset()
	errBuf.Reset()
	if code := run([]string{"battle-simulate", "--master-dir", dir, "--music-supplement", suppPath, "--input", msPath}, &outRev, &errBuf); code != 1 {
		t.Fatalf("expected exit 1 when card missing vocal, got %d", code)
	}

	zeroDrawBytes, _ := json.Marshal(map[string]any{
		"quest_id":              "synthetic-quest",
		"total_audience_amount": 1000,
		"cards":                 cards,
		"decisions":             map[string]any{"1": map[string]any{"chart_number": 1, "beats": []any{map[string]any{"card_index": 1, "critical": false, "draw_permille": 0}}}},
	})
	zdPath := filepath.Join(dir, "zero_draw.json")
	_ = os.WriteFile(zdPath, zeroDrawBytes, 0o600)
	outRev.Reset()
	errBuf.Reset()
	if code := run([]string{"battle-simulate", "--master-dir", dir, "--music-supplement", suppPath, "--input", zdPath}, &outRev, &errBuf); code != 1 {
		t.Fatalf("expected exit 1 on explicit draw_permille=0 in CLI JSON, got %d", code)
	}

	audiencePath := filepath.Join(dir, "audience.json")
	for _, audience := range []int{0, -1} {
		data, err := json.Marshal(map[string]any{
			"quest_id": "synthetic-quest", "total_audience_amount": audience, "cards": cards,
		})
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(audiencePath, data, 0o600); err != nil {
			t.Fatal(err)
		}
		for _, command := range []string{"battle-simulate", "battle-monte-carlo"} {
			var stdout, stderr bytes.Buffer
			code := run([]string{command, "--master-dir", dir, "--music-supplement", suppPath, "--input", audiencePath}, &stdout, &stderr)
			if code != 1 || !bytes.Contains(stderr.Bytes(), []byte("positive total_audience_amount")) {
				t.Errorf("%s audience=%d: exit %d, stderr=%q; want a positive-audience error", command, audience, code, stderr.String())
			}
		}
	}
}

func TestBattleSimulateBundled5v5Fixture(t *testing.T) {
	root := filepath.Join("..", "..")
	var out, errBuf bytes.Buffer
	code := run([]string{
		"battle-simulate",
		"--master-dir", filepath.Join(root, "test", "fixtures", "battle_5v5", "master"),
		"--input", filepath.Join(root, "test", "fixtures", "battle_5v5", "battle.json"),
		"--music-supplement", filepath.Join(root, "data", "supplements", "music_beat_rate_supplement.json"),
		"--quest-critical-supplement", filepath.Join(root, "data", "supplements", "quest_critical_threshold_supplement.json"),
	}, &out, &errBuf)
	if code != 0 {
		t.Fatalf("bundled 5v5 battle fixture failed: code=%d stderr=%s", code, errBuf.String())
	}
	var decoded struct {
		Result struct {
			QuestID          string   `json:"quest_id"`
			BeatRatePermille string   `json:"beat_rate_permille"`
			Cleared          bool     `json:"cleared"`
			UserScores       []string `json:"user_scores"`
			CardScores       []string `json:"card_scores"`
		} `json:"result"`
	}
	if err := json.Unmarshal(out.Bytes(), &decoded); err != nil {
		t.Fatalf("invalid JSON from bundled 5v5 battle fixture: %v", err)
	}
	if decoded.Result.QuestID != "syn-battle-q1" || decoded.Result.BeatRatePermille != "727" || !decoded.Result.Cleared || len(decoded.Result.UserScores) != 2 || len(decoded.Result.CardScores) != 10 {
		t.Fatalf("unexpected bundled 5v5 result: %+v", decoded.Result)
	}
	if decoded.Result.UserScores[0] != "1312226" || decoded.Result.UserScores[1] != "1167326" {
		t.Fatalf("unexpected bundled 5v5 scores: %+v", decoded.Result.UserScores)
	}
}
