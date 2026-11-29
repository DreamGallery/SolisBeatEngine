package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"solis-live-scoring/engine"
)

func TestSoloSimulateCLISyntheticLive(t *testing.T) {
	_, dir, _ := openingCLIInputs(t, func(fixture map[string]any) {
		master := fixture["master"].(map[string]any)
		master["QuestPressure"] = []any{}
		charts := master["MusicChartPattern"].([]any)
		// Chart 2: position 0 (A skill), Chart 3: position 1 (SP skill)
		// Ensure Quest.json also includes beat weights cleanly for SoloQuest decoding.
		quests := master["Quest"].([]any)
		q := quests[0].(map[string]any)
		q["beatDanceWeightPermil"] = 1000
		q["beatVocalWeightPermil"] = 1000
		q["beatVisualWeightPermil"] = 1000
		_ = charts
	})

	questID := "synthetic-quest"
	totalAud := engine.Integer(500)
	beatRate := engine.Integer(50)
	cardIdx := func(v int32) *int32 { return &v }
	skillList := func(s []engine.ProvidedInitialLiveSkill) *[]engine.ProvidedInitialLiveSkill { return &s }
	cardSkills := []soloCardSkillInput{
		{CardIndex: cardIdx(1), RoleType: 1, Skills: skillList([]engine.ProvidedInitialLiveSkill{
			{SkillID: "synthetic-sp", SkillLevel: 1, Status: engine.OpeningSkillStatus{SkillIndex: 1}},
			{SkillID: "synthetic-a", SkillLevel: 1, Status: engine.OpeningSkillStatus{SkillIndex: 2}},
		})},
		{CardIndex: cardIdx(2), RoleType: 1, Skills: skillList([]engine.ProvidedInitialLiveSkill{
			{SkillID: "synthetic-sp", SkillLevel: 1, Status: engine.OpeningSkillStatus{SkillIndex: 1}},
			{SkillID: "synthetic-a", SkillLevel: 1, Status: engine.OpeningSkillStatus{SkillIndex: 2}},
			{SkillID: "synthetic-open-visual", SkillLevel: 1, Status: engine.OpeningSkillStatus{SkillIndex: 3, RemainCount: 2}},
		})},
		{CardIndex: cardIdx(3), RoleType: 1, Skills: skillList([]engine.ProvidedInitialLiveSkill{
			{SkillID: "synthetic-sp", SkillLevel: 1, Status: engine.OpeningSkillStatus{SkillIndex: 1}},
			{SkillID: "synthetic-a", SkillLevel: 1, Status: engine.OpeningSkillStatus{SkillIndex: 2}},
		})},
		{CardIndex: cardIdx(4), RoleType: 1, Skills: skillList([]engine.ProvidedInitialLiveSkill{
			{SkillID: "synthetic-sp", SkillLevel: 1, Status: engine.OpeningSkillStatus{SkillIndex: 1}},
			{SkillID: "synthetic-a", SkillLevel: 1, Status: engine.OpeningSkillStatus{SkillIndex: 2}},
		})},
		{CardIndex: cardIdx(5), RoleType: 1, Skills: skillList([]engine.ProvidedInitialLiveSkill{
			{SkillID: "synthetic-sp", SkillLevel: 1, Status: engine.OpeningSkillStatus{SkillIndex: 1}},
			{SkillID: "synthetic-a", SkillLevel: 1, Status: engine.OpeningSkillStatus{SkillIndex: 2}},
		})},
	}
	simInput := soloSimulateInput{
		QuestID:          &questID,
		TotalAudience:    &totalAud,
		BeatRatePermille: &beatRate,
		RNGSeed:          7,
		CardSkills:       &cardSkills,
	}
	inBytes, err := json.Marshal(simInput)
	if err != nil {
		t.Fatal(err)
	}
	inPath := filepath.Join(dir, "input.json")
	if err := os.WriteFile(inPath, inBytes, 0600); err != nil {
		t.Fatal(err)
	}
	outPath := filepath.Join(dir, "solo-out.json")
	var out, errs bytes.Buffer
	code := run([]string{
		"solo-simulate",
		"--account", filepath.Join(dir, "account.json"),
		"--master-dir", dir,
		"--deck", "1",
		"--input", inPath,
		"--output", outPath,
	}, &out, &errs)
	if code != 0 || out.Len() != 0 {
		t.Fatalf("code=%d stdout=%s stderr=%s", code, &out, &errs)
	}
	rawOut, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatal(err)
	}
	var decoded struct {
		SchemaVersion int                   `json:"schema_version"`
		Result        engine.SoloLiveResult `json:"result"`
	}
	if err := json.Unmarshal(rawOut, &decoded); err != nil {
		t.Fatal(err)
	}
	if decoded.SchemaVersion != 1 || decoded.Result.QuestID != "synthetic-quest" {
		t.Fatalf("unexpected header: %+v", decoded)
	}
	if decoded.Result.TotalScore <= 0 || len(decoded.Result.Charts) != 2 {
		t.Fatalf("unexpected simulation result: total=%d charts=%d", decoded.Result.TotalScore, len(decoded.Result.Charts))
	}

	// Omitting beat_rate_permille on CLI requires --music-supplement even for ordinary formula-derived songs.
	autoIn := soloSimulateInput{
		QuestID:       &questID,
		TotalAudience: &totalAud,
		RNGSeed:       7,
		CardSkills:    &cardSkills,
	}
	autoBytes, _ := json.Marshal(autoIn)
	autoPath := filepath.Join(dir, "auto-in.json")
	_ = os.WriteFile(autoPath, autoBytes, 0o600)
	suppPath := filepath.Join(dir, "music_supp.json")
	_ = os.WriteFile(suppPath, []byte(`{"legacy_overrides":{"other-song":{"beat_rate_permille":50}}}`), 0o600)

	out.Reset()
	errs.Reset()
	if c := run([]string{"solo-simulate", "--account", filepath.Join(dir, "account.json"), "--master-dir", dir, "--deck", "1", "--input", autoPath}, &out, &errs); c != 1 {
		t.Fatalf("expected solo-simulate without beat_rate_permille or --music-supplement to fail with code 1, got %d", c)
	}
	out.Reset()
	errs.Reset()
	if c := run([]string{"solo-simulate", "--account", filepath.Join(dir, "account.json"), "--master-dir", dir, "--deck", "1", "--music-supplement", suppPath, "--input", autoPath}, &out, &errs); c != 0 {
		t.Fatalf("expected solo-simulate with --music-supplement to succeed, got code=%d stderr=%s", c, &errs)
	}
}

func TestSoloSimulateCLIRejectsMissingFlags(t *testing.T) {
	var out, errs bytes.Buffer
	if code := run([]string{"solo-simulate", "--deck", "1"}, &out, &errs); code != 2 {
		t.Fatalf("expected exit code 2, got %d", code)
	}
}

func TestSoloSimulateCLIKeepsExplicitZeroCardAudienceSeat(t *testing.T) {
	_, dir, _ := openingCLIInputs(t, func(fixture map[string]any) {
		master := fixture["master"].(map[string]any)
		master["QuestPressure"] = []any{}
		q := master["Quest"].([]any)[0].(map[string]any)
		q["questAudienceAdvantageId"] = "aud-1"
		q["beatDanceWeightPermil"] = 1000
		q["beatVocalWeightPermil"] = 1000
		q["beatVisualWeightPermil"] = 1000
		master["MusicChartPattern"] = []any{
			map[string]any{"id": "synthetic-pattern", "number": 1, "type": 1},
		}
		master["QuestAudienceAdvantage"] = []any{
			map[string]any{"id": "aud-1", "audienceAmount": 100, "advantagePermil": 2000},
		}
	})
	questID := "synthetic-quest"
	totalAud := engine.Integer(1000)
	beatRate := engine.Integer(100)
	cardIdx := func(v int32) *int32 { return &v }
	skillList := func(s []engine.ProvidedInitialLiveSkill) *[]engine.ProvidedInitialLiveSkill { return &s }
	skills := make([]soloCardSkillInput, 5)
	for i := 0; i < 5; i++ {
		skills[i] = soloCardSkillInput{
			CardIndex: cardIdx(int32(i + 1)), RoleType: 1,
			Skills: skillList([]engine.ProvidedInitialLiveSkill{{SkillID: "synthetic-a", SkillLevel: 1, Status: engine.OpeningSkillStatus{SkillIndex: 2}}}),
		}
	}
	runCLI := func(seats *[]engine.Integer, tag string) engine.SoloLiveResult {
		payload := map[string]any{
			"quest_id":              questID,
			"total_audience_amount": totalAud,
			"beat_rate_permille":    beatRate,
			"rng_seed":              1,
			"card_skills":           skills,
			"decisions": map[string]any{
				"1": map[string]any{"beats": []any{
					map[string]any{"card_index": 1, "critical": false, "draw_permille": 1000},
					map[string]any{"card_index": 2, "critical": false, "draw_permille": 1000},
					map[string]any{"card_index": 3, "critical": false, "draw_permille": 1000},
					map[string]any{"card_index": 4, "critical": false, "draw_permille": 1000},
					map[string]any{"card_index": 5, "critical": false, "draw_permille": 1000},
				}},
			},
		}
		if seats != nil {
			payload["card_audiences"] = *seats
		}
		raw, _ := json.Marshal(payload)
		inPath := filepath.Join(t.TempDir(), tag+"-in.json")
		outPath := filepath.Join(t.TempDir(), tag+"-out.json")
		os.WriteFile(inPath, raw, 0o600)
		var out, errs bytes.Buffer
		code := run([]string{"solo-simulate", "--account", filepath.Join(dir, "account.json"), "--master-dir", dir, "--deck", "1", "--input", inPath, "--output", outPath}, &out, &errs)
		if code != 0 {
			t.Fatalf("%s code=%d stderr=%s", tag, code, &errs)
		}
		rawOut, _ := os.ReadFile(outPath)
		var decoded struct {
			Result engine.SoloLiveResult `json:"result"`
		}
		if err := json.Unmarshal(rawOut, &decoded); err != nil {
			t.Fatal(err)
		}
		return decoded.Result
	}
	zero := []engine.Integer{0, 250, 250, 250, 250}
	allZero := []engine.Integer{0, 0, 0, 0, 0}
	resOmit := runCLI(nil, "omit")
	resZero := runCLI(&zero, "zero")
	resAllZero := runCLI(&allZero, "allzero")
	if !(resOmit.Charts[0].Beats[0].Score > resZero.Charts[0].Beats[0].Score) || resZero.Charts[0].Beats[0].Score != resAllZero.Charts[0].Beats[0].Score {
		t.Fatalf("CLI explicit zero seat failed: omit=%d zero=%d allZero=%d",
			resOmit.Charts[0].Beats[0].Score, resZero.Charts[0].Beats[0].Score, resAllZero.Charts[0].Beats[0].Score)
	}
}
