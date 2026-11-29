package engine

import (
	"slices"
	"testing"
)

func testSoloMasterBase() SoloMasterTables {
	m := SoloMasterTables{
		Quests: map[string]SoloQuest{
			"q-test": {
				ID:                       "q-test",
				MusicID:                  "m-test",
				MusicChartPatternID:      "chart-test",
				Position1AttributeType:   2,
				Position2AttributeType:   2,
				Position3AttributeType:   2,
				Position4AttributeType:   2,
				Position5AttributeType:   2,
				BeatVocalWeightPermil:    1000,
				ActiveSkillWeightPermil:  1000,
				SpecialSkillWeightPermil: 1000,
				SkillStaminaWeightPermil: 1000,
				StaminaRecoveryWeightPermil: 1000,
				MaxCapacity:              1000,
				AudienceAdvantageID:      "aud-1",
			},
		},
		Musics: map[string]skillScoreMusic{
			"m-test": {ID: "m-test", ComboAdvantageID: "cmb-1"},
		},
		MusicCharts: map[string][]TransitionMusicChart{
			"chart-test": {
				{ID: "chart-test", Number: 1, Type: 2, Position: 1},
				{ID: "chart-test", Number: 2, Type: 1},
				{ID: "chart-test", Number: 3, Type: 2, Position: 2},
			},
		},
		ComboAdvantages: []skillScoreAdvantage{
			{ID: "cmb-1", ComboCount: 0, AdvantagePermille: 1000},
			{ID: "cmb-1", ComboCount: 10, AdvantagePermille: 1100},
		},
		AudienceAdv: []skillScoreAdvantage{
			{ID: "aud-1", AudienceAmount: 10, AdvantagePermille: 1001},
			{ID: "aud-1", AudienceAmount: 20, AdvantagePermille: 1002},
			{ID: "aud-1", AudienceAmount: 40, AdvantagePermille: 1004},
			{ID: "aud-1", AudienceAmount: 50, AdvantagePermille: 1005},
			{ID: "aud-1", AudienceAmount: 100, AdvantagePermille: 1010},
			{ID: "aud-1", AudienceAmount: 200, AdvantagePermille: 1020},
		},
		Skills:          make(map[string]TransitionSkill),
		Efficacies:      make(map[string]openingEfficacy),
		Targets:         make(map[string]openingTarget),
		Triggers:        make(map[string]PlainSkillDetailTrigger),
		CharacterGroups: make(map[string]map[string]bool),
		StrengthSt: map[int32]bool{
			1: true, 2: true, 3: true, 4: true, 5: true, 6: true,
			7: true, 8: true, 9: true, 10: true, 11: true, 12: true,
			14: true, 17: true, 23: true, 26: true, 1006: true,
		},
		WeaknessDownSt:  map[int32]bool{1001: true, 1002: true, 1003: true},
		WeaknessOtherSt: map[int32]bool{1004: true, 1005: true, 1007: true},
		WeaknessSt:      map[int32]bool{1001: true, 1002: true, 1003: true, 1004: true, 1005: true, 1007: true},
	}
	m.Targets["target-self"] = openingTarget{ID: "target-self", Type: 1}
	m.Targets["target-all"] = openingTarget{ID: "target-all", Type: 2}
	m.Targets["target-center"] = openingTarget{ID: "target-center", Type: 3}
	m.Targets["target-visual_higher-1"] = openingTarget{ID: "target-visual_higher-1", Type: 8}
	m.Targets["target-opponent_all"] = openingTarget{ID: "target-opponent_all", Type: 22, IsOpponent: true}
	return m
}

func testSoloBaseInput(aud, beatRate Integer) SoloLiveInput {
	var in SoloLiveInput
	in.QuestID = "q-test"
	in.LiveType = 1
	in.TotalAudience = aud
	in.BeatRatePermille = beatRate
	for i := 0; i < 5; i++ {
		in.Cards[i] = SoloCardInput{
			CardIndex:   int32(i + 1),
			CardID:      "test-card",
			CharacterID: "test-char",
			RoleType:    1,
			Vocal:       100000,
			Dance:       100000,
			Visual:      100000,
			Stamina:     10000,
			MaxStamina:  10000,
		}
	}
	return in
}

func addSoloSkill(m *SoloMasterTables, id string, cat Integer, prob Integer, effs ...openingEfficacy) {
	dets := make([]TransitionSkillDetail, 0, len(effs))
	for _, ef := range effs {
		m.Efficacies[ef.ID] = ef
		dets = append(dets, TransitionSkillDetail{EfficacyID: ef.ID})
	}
	m.Skills[id] = TransitionSkill{
		ID:           id,
		CategoryType: cat,
		Levels: []TransitionSkillLevel{{
			Level:              1,
			ProbabilityPermille: prob,
			LimitCount:         10,
			Details:            dets,
		}},
	}
}

func TestSoloEngineBeatAndTensionSeparation(t *testing.T) {
	m := testSoloMasterBase()
	m.MusicCharts["chart-test"] = []TransitionMusicChart{
		{ID: "chart-test", Number: 1, Type: 2, Position: 1},
		{ID: "chart-test", Number: 2, Type: 1},
		{ID: "chart-test", Number: 3, Type: 2, Position: 2},
	}
	// Slot 1 grants status 14 (tension_up, 400 permille), then chart 2 runs Beat, chart 3 runs A score.
	addSoloSkill(&m, "sk-tension", 2, 1000, openingEfficacy{
		ID: "ef-tension_up-8-target-all-20", Type: 38, Grade: 8, MaxGrade: 10, SkillTargetID: "target-all",
	})
	addSoloSkill(&m, "sk-score", 2, 1000, openingEfficacy{
		ID: "ef-score_get-1000-chart_dependence", Type: 1,
	})
	in := testSoloBaseInput(1000, 50)
	f, tr := false, true
	in.Decisions = map[int64]SoloChartDecision{
		1: {ChartNumber: 1, Main: &SoloSkillDecision{Fired: &tr, Critical: &f, DrawPermil: 1000}},
		2: {ChartNumber: 2, Beats: []SoloBeatDecision{{CardIndex: 1, Critical: false, DrawPermil: 1000}}},
		3: {ChartNumber: 3, Main: &SoloSkillDecision{Fired: &tr, Critical: &f, DrawPermil: 1000}},
	}
	in.Cards[0].Skills = []ProvidedInitialLiveSkill{{
		SkillID: "sk-tension", SkillLevel: 1, Status: OpeningSkillStatus{SkillIndex: 1, RemainCount: 5},
	}}
	in.Cards[1].Skills = []ProvidedInitialLiveSkill{{
		SkillID: "sk-score", SkillLevel: 1, Status: OpeningSkillStatus{SkillIndex: 1, RemainCount: 5},
	}}

	res, err := EvaluateSoloLive(in, m)
	if err != nil {
		t.Fatalf("EvaluateSoloLive failed: %v", err)
	}
	// Beat at chart 2 must NOT include tension_up (status 14 = +40%): 100000 * 0.05 * 1.020 = 5100.
	if got := res.Charts[1].Beats[0].Score; got != 5100 {
		t.Fatalf("beat score included tension_up or wrong aud: got %d, want 5100", got)
	}
	// A skill at chart 3 MUST include tension_up (+40%): 100000 * 1.00 * 1.020 * 1.400 = 142800.
	if got := res.Charts[2].MainSkill.Score; got != 142800 {
		t.Fatalf("active skill score missing tension_up: got %d, want 142800", got)
	}
}

func TestSoloEngineScoreTypesAndStatusGradeSteps(t *testing.T) {
	m := testSoloMasterBase()
	m.MusicCharts["chart-test"] = []TransitionMusicChart{
		{ID: "chart-test", Number: 1, Type: 2, Position: 1},
		{ID: "chart-test", Number: 2, Type: 2, Position: 2},
		{ID: "chart-test", Number: 3, Type: 2, Position: 1},
		{ID: "chart-test", Number: 4, Type: 2, Position: 3},
	}
	// Chart 1: less_fan_amount (type 4) on 100-cap stage (seat=20 -> 1.35 * 80 / 100? 1000+350*80/100=1280) + aud (20->1002)
	addSoloSkill(&m, "sk-lessfan", 2, 1000, openingEfficacy{ID: "ef-score_get_less_fan_amount-1000", Type: 4})
	// Chart 2: grant active_skill_score_up G2 (status 6), critical_rate_up G2 (status 7), audience G5 (status 11) + st11 on slot 3
	addSoloSkill(&m, "sk-buffs", 2, 1000,
		openingEfficacy{ID: "ef-active_skill_score_up-2-target-all-20", Type: 18, Grade: 2, MaxGrade: 20, SkillTargetID: "target-all"},
		openingEfficacy{ID: "ef-critical_rate_up-2-target-all-20", Type: 19, Grade: 2, MaxGrade: 20, SkillTargetID: "target-all"},
		openingEfficacy{ID: "ef-audience_amount_increase-5-target-all-20", Type: 21, Grade: 5, MaxGrade: 10, SkillTargetID: "target-all"},
	)
	// Chart 3: type 36 checking status 11 (step=70 -> 1000+70*5=1350)
	addSoloSkill(&m, "sk-t36-aud", 2, 1000,
		openingEfficacy{ID: "ef-score_get_by_status_effect_type_grade-audience_amount_increase-1000-chart_dependence", Type: 36},
	)
	// Chart 4: type 70 (13% of center slot 1 score + StaticFlatAAdd=50000, no audF/comboF)
	addSoloSkill(&m, "sk-t70", 2, 1000,
		openingEfficacy{ID: "ef-score_get_by_score_ratio-130-target-center", Type: 70, SkillTargetID: "target-center"},
	)

	in := testSoloBaseInput(100, 0)
	f, tr := false, true
	in.Decisions = map[int64]SoloChartDecision{
		1: {ChartNumber: 1, Main: &SoloSkillDecision{Fired: &tr, Critical: &f, DrawPermil: 1000}},
		2: {ChartNumber: 2, Main: &SoloSkillDecision{Fired: &tr, Critical: &f, DrawPermil: 1000}},
		3: {ChartNumber: 3, Main: &SoloSkillDecision{Fired: &tr, Critical: &f, DrawPermil: 1000}},
		4: {ChartNumber: 4, Main: &SoloSkillDecision{Fired: &tr, Critical: &f, DrawPermil: 1000}},
	}
	in.Cards[0].Skills = []ProvidedInitialLiveSkill{
		{SkillID: "sk-lessfan", SkillLevel: 1, Status: OpeningSkillStatus{SkillIndex: 1, RemainCount: 1}},
		{SkillID: "sk-t36-aud", SkillLevel: 1, Status: OpeningSkillStatus{SkillIndex: 2, RemainCount: 5}},
	}
	in.Cards[1].Skills = []ProvidedInitialLiveSkill{
		{SkillID: "sk-buffs", SkillLevel: 1, Status: OpeningSkillStatus{SkillIndex: 1, RemainCount: 5}},
	}
	in.Cards[2].StaticFlatAAdd = 50000
	in.Cards[2].Skills = []ProvidedInitialLiveSkill{
		{SkillID: "sk-t70", SkillLevel: 1, Status: OpeningSkillStatus{SkillIndex: 1, RemainCount: 5}},
	}

	res, err := EvaluateSoloLive(in, m)
	if err != nil {
		t.Fatalf("EvaluateSoloLive failed: %v", err)
	}
	// type 4 (less_fan_amount quadratic): share=200‰ -> rem=800 -> rate=1288; 100000 * 1.288 * 1.002 = 129057
	if got := res.Charts[0].MainSkill.Score; got != 129057 {
		t.Fatalf("type 4 score = %d, want 129057", got)
	}
	// Chart 3 type 36 (status 11 G5, step 70 -> 1350 rate): runtimeBonus=100(st6)+... wait slot 1 has status 6 G2 (100) + status 11 G5 (Value=250, Value2=35 -> audF=1002+35=1037? wait raw=[25..25] sum=125>100 -> eff=20 -> 1002+35=1037).
	// score = 100000 * 1.350 * 1.037 * 1.100 = 153994
	c1Score := res.Charts[0].MainSkill.Score + res.Charts[2].MainSkill.Score
	if res.Charts[2].MainSkill.Score != 153994 {
		t.Fatalf("type 36 status 11 score = %d, want 153994", res.Charts[2].MainSkill.Score)
	}
	// Chart 4 type 70: targetScore=c1Score (282250), rate=130, bonus=1100 (st6=100) + StaticFlatAAdd=50000, NO audF/comboF
	want70 := (c1Score*130*1100)/1000000 + 50000
	if got := res.Charts[3].MainSkill.Score; got != want70 {
		t.Fatalf("type 70 score = %d, want %d (c1Score=%d)", got, want70, c1Score)
	}
}

func TestSoloEnginePreDetailPassivePreSkillTargetsAndPoolSaturation(t *testing.T) {
	m := testSoloMasterBase()
	m.MusicCharts["chart-test"] = []TransitionMusicChart{
		{ID: "chart-test", Number: 1, Type: 2, Position: 4},
	}
	// Passive grants status 23 (passive_skill_score_add, eff 61 -> +200 permille) WITHOUT an explicit score detail.
	// Pre-detail snapshot must prevent the passive from self-scoring its own newly granted status 23!
	addSoloSkill(&m, "sk-p-self23", 3, 1000,
		openingEfficacy{ID: "ef-passive_skill_score_add-2-target-self-20", Type: 61, Grade: 2, MaxGrade: 20, SkillTargetID: "target-self"},
	)
	// Active skill (slot 4): Detail 1 gives self visual_up G3 (+15%), Detail 2 targets visual_higher-1.
	// Slot 4 starts at Visual 100000 (< Slot 5 Visual 110000), after Detail 1 becomes 115000 (> 110000).
	// Pre-skill snapshot MUST still make Detail 2 pick Slot 5!
	addSoloSkill(&m, "sk-pretarget", 2, 1000,
		openingEfficacy{ID: "ef-visual_up-3-target-self-20", Type: 15, Grade: 3, MaxGrade: 20, SkillTargetID: "target-self"},
		openingEfficacy{ID: "ef-visual_up-1-target-visual_higher-1-20", Type: 15, Grade: 1, MaxGrade: 20, SkillTargetID: "target-visual_higher-1"},
	)

	in := testSoloBaseInput(1000, 0)
	in.Cards[4].Visual = 110000
	in.Cards[3].Skills = []ProvidedInitialLiveSkill{
		{SkillID: "sk-pretarget", SkillLevel: 1, Status: OpeningSkillStatus{SkillIndex: 1, RemainCount: 5}},
		{SkillID: "sk-p-self23", SkillLevel: 1, Status: OpeningSkillStatus{SkillIndex: 2, RemainCount: 5}},
	}
	res, err := EvaluateSoloLive(in, m)
	if err != nil {
		t.Fatalf("EvaluateSoloLive failed: %v", err)
	}
	ch := res.Charts[0]
	if !slices.Equal(ch.MainSkill.Details[1].TargetSlots, []int32{5}) {
		t.Fatalf("expected pre-skill target [5], got %v", ch.MainSkill.Details[1].TargetSlots)
	}
	if len(ch.Passives) != 1 || ch.Passives[0].Score != 0 {
		t.Fatalf("passive self-scored newly granted status 23: passives=%+v", ch.Passives)
	}

	// Verify eff 28 (status 1006) Value2 follows 4*Grade - 3 for G=6/7/8
	for _, tc := range []struct{ g, v2 Integer }{{6, 21}, {7, 25}, {8, 29}} {
		ef := OpeningStatusEffect{SkillEfficacyType: 28, StatusType: 1006, Grade: tc.g}
		ComputeSoloStatusValue(&ef, 50)
		if ef.Value2 != tc.v2 || ef.Value != 50*tc.g {
			t.Fatalf("eff 28 G=%d got Value=%d Value2=%d, want %d / %d", tc.g, ef.Value, ef.Value2, 50*tc.g, tc.v2)
		}
	}
}

func TestSoloEngineCoverTransferWeaknessAndOpponentEmpty(t *testing.T) {
	m := testSoloMasterBase()
	m.Triggers["tg-opp"] = PlainSkillDetailTrigger{ID: "tg-opp", Type: 43}
	m.MusicCharts["chart-test"] = []TransitionMusicChart{
		{ID: "chart-test", Number: 1, Type: 2, Position: 2},
		{ID: "chart-test", Number: 2, Type: 2, Position: 1},
	}
	// Slot 2 has eff 75 (cover -> status 26) + eff 66 (transfer all strength to center) + opponent noop target
	addSoloSkill(&m, "sk-support", 2, 1000,
		openingEfficacy{ID: "ef-cover_weakness_effect-1-target-self-20", Type: 75, Grade: 1, MaxGrade: 1, SkillTargetID: "target-self"},
		openingEfficacy{ID: "ef-score_up-2-target-self-20", Type: 16, Grade: 2, MaxGrade: 20, SkillTargetID: "target-self"},
		openingEfficacy{ID: "ef-strength_effect_assignment_all-target-center", Type: 66, SkillTargetID: "target-center"},
		openingEfficacy{ID: "ef-dance_down-1-target-opponent_all-20", Type: 30, Grade: 1, MaxGrade: 20, SkillTargetID: "target-opponent_all"},
	)
	// Slot 1 uses type 39 (activation_count * 1.15)
	addSoloSkill(&m, "sk-actcnt", 2, 1000,
		openingEfficacy{ID: "ef-score_get_by_activation_count-1000-chart_dependence", Type: 39},
	)
	in := testSoloBaseInput(1000, 0)
	f, tr := false, true
	in.Decisions = map[int64]SoloChartDecision{
		1: {ChartNumber: 1, Main: &SoloSkillDecision{Fired: &tr, Critical: &f, DrawPermil: 1000}},
		2: {ChartNumber: 2, Main: &SoloSkillDecision{Fired: &tr, Critical: &f, DrawPermil: 1000}},
	}
	in.Cards[1].Skills = []ProvidedInitialLiveSkill{{
		SkillID: "sk-support", SkillLevel: 1, Status: OpeningSkillStatus{SkillIndex: 1, RemainCount: 5},
	}}
	in.Cards[0].Skills = []ProvidedInitialLiveSkill{{
		SkillID: "sk-actcnt", SkillLevel: 1, Status: OpeningSkillStatus{SkillIndex: 1, RemainCount: 5},
	}}
	res, err := EvaluateSoloLive(in, m)
	if err != nil {
		t.Fatalf("EvaluateSoloLive failed: %v", err)
	}
	if len(res.Charts[0].MainSkill.Details[3].TargetSlots) != 0 {
		t.Fatalf("opponent target in Solo must be empty")
	}
	// Status 26 + status 4 transferred to center (slot 1): verify slot 1 has status 4 & 26 at chart 1 end!
	has4, has26 := false, false
	for _, ef := range res.Charts[0].Cards[0].Effects {
		if ef.StatusType == 4 {
			has4 = true
		}
		if ef.StatusType == 26 {
			has26 = true
		}
	}
	if !has4 || !has26 || len(res.Charts[0].Cards[1].Effects) != 0 {
		t.Fatalf("transfer to center failed: c1=%+v c2=%+v", res.Charts[0].Cards[0].Effects, res.Charts[0].Cards[1].Effects)
	}
}
