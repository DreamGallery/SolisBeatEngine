package engine

import (
	"math"
	"path/filepath"
	"testing"
)

func TestWorkedSyntheticExampleScoringModel(t *testing.T) {
	// Verifies the exact worked synthetic example in docs/scoring-model.md:
	// activation 75%, crit 3%, crit multiplier 1.65x, Beat 15,917 (Card 1 = 3,317,
	// Cards 2..5 = 3,150), A-skill 116,651, stamina fee 300, total 132,568.
	m := testSoloMasterBase()
	m.QuestPressures = map[string]Integer{"syn-qp": 1200}
	m.ComboAdvantages = []skillScoreAdvantage{
		{ID: "combo-syn", ComboCount: 0, AdvantagePermille: 1000},
		{ID: "combo-syn", ComboCount: 1, AdvantagePermille: 1020},
	}
	m.AudienceAdv = []skillScoreAdvantage{
		{ID: "aud-syn", AudienceAmount: 0, AdvantagePermille: 1000},
		{ID: "aud-syn", AudienceAmount: 200, AdvantagePermille: 1050},
	}
	m.Musics = map[string]skillScoreMusic{
		"syn-music": {ID: "syn-music", ComboAdvantageID: "combo-syn"},
	}
	m.MusicCharts = map[string][]TransitionMusicChart{
		"syn-chart-001": {
			{ID: "syn-chart-001", Number: 1, Type: 1, Position: 0},
			{ID: "syn-chart-001", Number: 2, Type: 2, Position: 1},
		},
	}
	m.Quests = map[string]SoloQuest{
		"syn-quest": {
			ID:                          "syn-quest",
			MusicID:                     "syn-music",
			MusicChartPatternID:         "syn-chart-001",
			Position1AttributeType:      2,
			Position2AttributeType:      2,
			Position3AttributeType:      2,
			Position4AttributeType:      2,
			Position5AttributeType:      2,
			BeatDanceWeightPermil:       1000,
			BeatVocalWeightPermil:       1000,
			BeatVisualWeightPermil:      1000,
			ActiveSkillWeightPermil:     1200,
			SpecialSkillWeightPermil:    1000,
			SkillStaminaWeightPermil:    1500,
			StaminaRecoveryWeightPermil: 1000,
			MaxCapacity:                 1000,
			ClearScore:                  10000,
			MentalThreshold:             2000,
			QuestPressureID:             "syn-qp",
			AudienceAdvantageID:         "aud-syn",
		},
	}
	m.Efficacies["ef-score_get-5000"] = openingEfficacy{
		ID: "ef-score_get-5000", Type: 1, SkillTargetID: "target-self",
	}
	m.Skills["syn-a-1"] = TransitionSkill{
		ID: "syn-a-1", CategoryType: 2,
		Levels: []TransitionSkillLevel{{
			Level: 1, CoolTime: 10, Stamina: 200, ProbabilityPermille: 1000,
			Details: []TransitionSkillDetail{{EfficacyID: "ef-score_get-5000"}},
		}},
	}

	var cards [5]SoloCardInput
	for i := 0; i < 5; i++ {
		cards[i] = SoloCardInput{
			CardIndex: int32(i + 1), CardID: "syn-c", CharacterID: "syn-ch",
			RoleType: 1, Dance: 10000, Vocal: 10000, Visual: 10000,
			Stamina: 5000, MaxStamina: 5000, Mental: 1800, Technique: 1200,
		}
	}
	cards[0].StaticBeatBonus = 50
	cards[0].StaticABonus = 100
	cards[0].StaticCritBonus = 150
	cards[0].StaticFlatBeatAdd = 10
	cards[0].StaticFlatAAdd = 20
	cards[0].Skills = []ProvidedInitialLiveSkill{{
		SkillID: "syn-a-1", SkillLevel: 1, Status: OpeningSkillStatus{SkillIndex: 2},
	}}

	// 1. Client skill-rate preview must be exactly 0.75.
	est, err := EstimateClientSkillRate(1800, 2000, 1200, 1000, 1000)
	if err != nil || est.OccupationRate != 1.0 || est.SkillSuccessRate != 0.75 {
		t.Fatalf("EstimateClientSkillRate = (%+v, %v), want occ=1.0 rate=0.75", est, err)
	}

	// 2. Runtime activation probability (75%) and critical probability (3%) empirical check.
	st, err := newSoloLiveState(m, m.Quests["syn-quest"], 0, cards[:], false, 2026)
	if err != nil {
		t.Fatal(err)
	}
	const trials = 10000
	actHits, critHits := 0, 0
	for i := 0; i < trials; i++ {
		if st.checkMainSkillProbability(0, 1000, 1000, nil) {
			actHits++
		}
		if st.checkCritical(0, nil) {
			critHits++
		}
	}
	if actHits < 7200 || actHits > 7800 {
		t.Fatalf("activation hits=%d/%d outside expected 75%% band", actHits, trials)
	}
	if critHits < 220 || critHits > 380 {
		t.Fatalf("critical hits=%d/%d outside expected 3%% band", critHits, trials)
	}

	// 3. Controlled Solo execution must match exact worked numbers.
	tr := true
	beats := make([]SoloBeatDecision, 5)
	for i := 0; i < 5; i++ {
		beats[i] = SoloBeatDecision{CardIndex: int32(i + 1), Critical: false, DrawPermil: 1000}
	}
	in := SoloLiveInput{
		QuestID: "syn-quest", Cards: cards, TotalAudience: 1000, BeatRatePermille: 100,
		Decisions: map[int64]SoloChartDecision{
			1: {ChartNumber: 1, Beats: beats},
			2: {ChartNumber: 2, Main: &SoloSkillDecision{Fired: &tr, Critical: &tr, DrawPermil: 1000}},
		},
	}
	res, err := EvaluateSoloLive(in, m)
	if err != nil {
		t.Fatal(err)
	}
	if res.Charts[0].Beats[0].Score != 3317 {
		t.Fatalf("Card 1 Beat score = %d, want 3317", res.Charts[0].Beats[0].Score)
	}
	for i := 1; i < 5; i++ {
		if res.Charts[0].Beats[i].Score != 3150 {
			t.Fatalf("Card %d Beat score = %d, want 3150", i+1, res.Charts[0].Beats[i].Score)
		}
	}
	if res.Charts[0].TotalScore != 15917 {
		t.Fatalf("Chart 1 Beat subtotal = %d, want 15917", res.Charts[0].TotalScore)
	}
	if res.Charts[1].MainSkill == nil || res.Charts[1].MainSkill.Score != 116651 || res.Charts[1].MainSkill.StaminaFee != 300 {
		t.Fatalf("Chart 2 A-skill = %+v, want score=116651 fee=300", res.Charts[1].MainSkill)
	}
	if res.TotalScore != 132568 || !res.Cleared || res.Charts[1].Cards[0].Stamina != 4700 {
		t.Fatalf("Final Solo result: total=%d cleared=%v stamina=%d, want 132568/true/4700",
			res.TotalScore, res.Cleared, res.Charts[1].Cards[0].Stamina)
	}

	// 4. Worked Battle Clash variant from Section 6 of docs/scoring-model.md:
	// Same Chart #2, Card 1 Vocal=10000 vs Card 6 Vocal=8000, full stamina (b=20 -> 1000‰), Status 13=0.
	// clashPwr(Card 1) = 10,000,000 > clashPwr(Card 6) = 8,000,000; Card 1 wins and Card 6 records OpponentActivation (6).
	var battleCards [10]SoloCardInput
	copy(battleCards[:5], cards[:])
	for i := 5; i < 10; i++ {
		battleCards[i] = SoloCardInput{
			CardIndex: int32(i + 1), CardID: "syn-opp", CharacterID: "syn-opp-ch",
			RoleType: 1, Dance: 8000, Vocal: 8000, Visual: 8000,
			Stamina: 5000, MaxStamina: 5000, Mental: 1800, Technique: 1200,
		}
	}
	battleCards[5].Skills = []ProvidedInitialLiveSkill{{
		SkillID: "syn-a-1", SkillLevel: 1, Status: OpeningSkillStatus{SkillIndex: 2},
	}}
	// Do NOT set ClashWinnerCardIndex so resolveBattleClash computes clashPwr directly.
	battleIn := BattleLiveInput{
		QuestID:          "syn-quest",
		Cards:            battleCards,
		TotalAudience:    1000,
		BeatRatePermille: 100,
		RNGSeed:          2026,
		Decisions: map[int64]BattleChartDecision{
			2: {
				SoloChartDecision: SoloChartDecision{
					ChartNumber: 2,
					Main:        &SoloSkillDecision{Fired: &tr, Critical: &tr, DrawPermil: 1000},
				},
			},
		},
	}
	bRes, err := SimulateBattleLive(battleIn, m)
	if err != nil {
		t.Fatalf("Worked Battle clash failed: %v", err)
	}
	ch2 := bRes.Charts[1]
	if ch2.MainSkill == nil || ch2.MainSkill.CardIndex != 1 || !ch2.MainSkill.Activated {
		t.Fatalf("Battle clash Chart #2 winner: got %+v, want CardIndex=1 Activated=true", ch2.MainSkill)
	}
	if len(ch2.Failures) != 1 || ch2.Failures[0].CardIndex != 6 || ch2.Failures[0].Type != BattleFailureOpponentActivation {
		t.Fatalf("Battle clash Chart #2 loser failure: got %+v, want CardIndex=6 Type=%d", ch2.Failures, BattleFailureOpponentActivation)
	}
}

func TestMainSkillProbabilityAndEff54Boundaries(t *testing.T) {
	m := testSoloMasterBase()
	m.QuestPressures = map[string]Integer{"qp-1": 1000}
	q := m.Quests["q-test"]
	q.MentalThreshold = 2000
	q.QuestPressureID = "qp-1"
	q.MaxCapacity = 1000
	m.Quests[q.ID] = q
	in := testSoloBaseInput(1000, 50)
	in.Cards[0].Mental = 1600 // basePpm = 800,000 (80%)

	st, err := newSoloLiveState(m, q, 0, in.Cards[:], false, 99)
	if err != nil {
		t.Fatal(err)
	}

	// 1. prob < 1000 multiplies totalPpm (80% * 500‰ = 40%); prob == 1000 does not multiply (stays 80%).
	const n = 6000
	hits500, hits1000 := 0, 0
	for i := 0; i < n; i++ {
		if st.checkMainSkillProbability(0, 500, 1000, nil) {
			hits500++
		}
		if st.checkMainSkillProbability(0, 1000, 1000, nil) {
			hits1000++
		}
	}
	if hits500 < 2150 || hits500 > 2650 {
		t.Fatalf("prob=500 expected ~40%% (%d/%d)", hits500, n)
	}
	if hits1000 < 4550 || hits1000 > 5050 {
		t.Fatalf("prob=1000 expected ~80%% (%d/%d)", hits1000, n)
	}

	// 2. totalAud == 0 skips occupation reduction in runtime (guard totalAud > 0),
	// whereas EstimateClientSkillRate returns 0.0.
	hitsZeroAud := 0
	for i := 0; i < n; i++ {
		if st.checkMainSkillProbability(0, 1000, 0, nil) {
			hitsZeroAud++
		}
	}
	if hitsZeroAud < 4550 || hitsZeroAud > 5050 {
		t.Fatalf("totalAud=0 runtime skips occupation reduction; expected ~80%%, got %d/%d", hitsZeroAud, n)
	}
	estZero, err := EstimateClientSkillRate(1600, 2000, 1000, 0, 1000)
	if err != nil || estZero.OccupationRate != 0 || estZero.SkillSuccessRate != 0 {
		t.Fatalf("EstimateClientSkillRate(totalAud=0) = (%+v, %v), want 0/0", estZero, err)
	}

	// 3. MentalThreshold <= 0 delegates to checkProbability(prob).
	qZero := q
	qZero.MentalThreshold = 0
	stZero, err := newSoloLiveState(m, qZero, 0, in.Cards[:], false, 101)
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 500; i++ {
		if !stZero.checkMainSkillProbability(0, 1000, 1000, nil) {
			t.Fatalf("MentalThreshold=0, prob=1000 must always activate")
		}
		if stZero.checkMainSkillProbability(0, 0, 1000, nil) {
			t.Fatalf("MentalThreshold=0, prob=0 must never activate")
		}
	}

	// 4. eff 54 with MentalThreshold <= 0:
	//    prob < 1000 -> baseSR = prob; prob >= 1000 -> baseSR = 2000; + Status 13 capped at 2000‰.
	pe54 := soloParsedEfficacy{
		category:     soloCatScore,
		efficacy:     openingEfficacy{ID: "ef-score_get_by_skill_success_rate_up-5000", Type: 54},
		ratePermille: 5000,
	}
	stZero.cards[0].Vocal = 1000
	stZero.cards[0].Dance = 1000
	stZero.cards[0].Visual = 1000
	stZero.master.AudienceAdv = nil
	ctx := SoloTriggerContext{ChartType: 2, ActorSlot: 0, Lanes: [5]Integer{2, 2, 2, 2, 2}}

	// prob=500, st13=0 -> sr=500 -> rate=5000*(25000+6000)/25000 = 6200 -> score = 6200
	scSub, err := stZero.computeSkillDetailScore(2, 0, TransitionSkillLevel{ProbabilityPermille: 500}, pe54, ctx, 0, false, 1000, 1000)
	if err != nil || scSub != 6200 {
		t.Fatalf("eff54 MentalThreshold=0 prob=500: got (%d, %v), want 6200", scSub, err)
	}
	// prob=1000, st13=0 -> baseSR promoted to 2000 -> rate=5000*(25000+24000)/25000 = 9800
	scFull, err := stZero.computeSkillDetailScore(2, 0, TransitionSkillLevel{ProbabilityPermille: 1000}, pe54, ctx, 0, false, 1000, 1000)
	if err != nil || scFull != 9800 {
		t.Fatalf("eff54 MentalThreshold=0 prob=1000: got (%d, %v), want 9800", scFull, err)
	}
	// Add Status 13 = 300‰ on prob=500 -> sr=800 -> rate=5000*(25000+9600)/25000 = 6920;
	// on prob=1000 -> capped at 2000 -> stays 9800.
	stZero.active[0] = []soloContribution{{effect: OpeningStatusEffect{StatusType: 13, Grade: 6, MaxGrade: 20, Value: 300, RemainingCharts: 5}, unit1: 50}}
	scSubBuff, err := stZero.computeSkillDetailScore(2, 0, TransitionSkillLevel{ProbabilityPermille: 500}, pe54, ctx, 0, false, 1000, 1000)
	if err != nil || scSubBuff != 6920 {
		t.Fatalf("eff54 MentalThreshold=0 prob=500+st13=300: got (%d, %v), want 6920", scSubBuff, err)
	}
	scCap, err := stZero.computeSkillDetailScore(2, 0, TransitionSkillLevel{ProbabilityPermille: 1000}, pe54, ctx, 0, false, 1000, 1000)
	if err != nil || scCap != 9800 {
		t.Fatalf("eff54 cap at 2000‰: got (%d, %v), want 9800", scCap, err)
	}
}

func TestStageLiveBonusVsCardPassiveSemantics(t *testing.T) {
	// Stage LiveBonus ignores ProbabilityPermille (fires even at 0‰), always uses crit=false,
	// and replay ignores Activated/Critical while honoring DrawPermil.
	// Card/Photo passives check ProbabilityPermille, never crit autonomously, and honor replay Activated/Critical.
	m := testSoloMasterBase()
	m.AudienceAdv = nil
	m.Efficacies["ef-score_get-2000"] = openingEfficacy{ID: "ef-score_get-2000", Type: 1, SkillTargetID: "target-self"}
	m.Efficacies["ef-vocal_up-2-target-all-5"] = openingEfficacy{ID: "ef-vocal_up-2-target-all-5", Type: 11, Grade: 2, MaxGrade: 10, SkillTargetID: "target-all"}
	m.Skills["sk-lb-zero-prob"] = TransitionSkill{
		ID: "sk-lb-zero-prob", CategoryType: 3,
		Levels: []TransitionSkillLevel{{
			Level: 1, CoolTime: 10, ProbabilityPermille: 0, LimitCount: 1,
			Details: []TransitionSkillDetail{{EfficacyID: "ef-vocal_up-2-target-all-5"}},
		}},
	}
	m.Skills["sk-card-p-zero-prob"] = TransitionSkill{
		ID: "sk-card-p-zero-prob", CategoryType: 3,
		Levels: []TransitionSkillLevel{{
			Level: 1, CoolTime: 10, ProbabilityPermille: 0, LimitCount: 1,
			Details: []TransitionSkillDetail{{EfficacyID: "ef-score_get-2000"}},
		}},
	}
	m.MusicCharts = map[string][]TransitionMusicChart{
		"chart-test": {{ID: "chart-test", Number: 1, Type: 1, Position: 0}},
	}

	// Autonomous mode: LiveBonus with 0‰ probability still fires (crit=false); card passive with 0‰ does not fire.
	in := testSoloBaseInput(1000, 100)
	in.LiveBonusSkills = []ProvidedInitialLiveSkill{{
		SkillID: "sk-lb-zero-prob", SkillLevel: 1,
		Status: OpeningSkillStatus{SkillIndex: 3001, RemainCount: 1},
	}}
	in.Cards[0].Skills = []ProvidedInitialLiveSkill{{
		SkillID: "sk-card-p-zero-prob", SkillLevel: 1,
		Status: OpeningSkillStatus{SkillIndex: 3, RemainCount: 1},
	}}
	resAuto, err := EvaluateSoloLive(in, m)
	if err != nil {
		t.Fatal(err)
	}
	if len(resAuto.Charts[0].Passives) != 1 || resAuto.Charts[0].Passives[0].CardIndex != 999 || !resAuto.Charts[0].Passives[0].Activated || resAuto.Charts[0].Passives[0].Critical {
		t.Fatalf("expected only LiveBonus (0‰ prob, crit=false) to fire autonomously, got %+v", resAuto.Charts[0].Passives)
	}

	// Replay mode: LiveBonus ignores Activated=false & Critical=true; card passive honors Activated=true & Critical=true.
	fl, tr := false, true
	inReplay := in
	inReplay.Decisions = map[int64]SoloChartDecision{
		1: {
			ChartNumber: 1,
			Passives: []SoloPassiveDecision{
				{CardIndex: 999, SkillIndex: 3001, Phase: "pre_main", Activated: &fl, Critical: &tr, DrawPermil: 1000},
				{CardIndex: 1, SkillIndex: 3, Phase: "pre_main", Activated: &tr, Critical: &tr, DrawPermil: 1000},
			},
		},
	}
	resReplay, err := EvaluateSoloLive(inReplay, m)
	if err != nil {
		t.Fatal(err)
	}
	var sawLB, sawCardP bool
	for _, p := range resReplay.Charts[0].Passives {
		if p.CardIndex == 999 && p.SkillIndex == 3001 {
			sawLB = true
			if !p.Activated || p.Critical {
				t.Fatalf("LiveBonus must ignore replay Activated/Critical overrides: %+v", p)
			}
		}
		if p.CardIndex == 1 && p.SkillIndex == 3 {
			sawCardP = true
			if !p.Activated || !p.Critical {
				t.Fatalf("Card passive must honor replay Activated=true, Critical=true: %+v", p)
			}
		}
	}
	if !sawLB || !sawCardP {
		t.Fatalf("expected both LiveBonus and replay-forced Card passive, got %+v", resReplay.Charts[0].Passives)
	}
}

func TestCriticalThresholdPriorityThroughPublicEntries(t *testing.T) {
	// Verifies critical threshold priority (explicit input > quest supplement > default min(MentalThreshold, 3150))
	// strictly through public EvaluateSoloLive and SimulateBattleLive autonomous entry points,
	// without mutating internal state or supplying replay Critical overrides.
	//
	// Technique = 10,000, MentalThreshold = 5,000 ->
	//   default T_crit    = min(5000, 3150) = 3150  -> p = 10000 / 63000  ≈ 15.87%
	//   supplement T_crit = 1000                    -> p = min(0.5, 0.5)  = 50.00%
	//   explicit T_crit   = 20000                   -> p = 10000 / 400000 =  2.50%
	makeMaster := func(withSupplement bool) SoloMasterTables {
		m := testSoloMasterBase()
		m.AudienceAdv = nil
		charts := make([]TransitionMusicChart, 20)
		for i := 0; i < 20; i++ {
			charts[i] = TransitionMusicChart{ID: "chart-crit", Number: Integer(i + 1), Type: 1, Position: 0}
		}
		m.MusicCharts = map[string][]TransitionMusicChart{"chart-crit": charts}
		q := m.Quests["q-test"]
		q.MusicChartPatternID = "chart-crit"
		q.MentalThreshold = 5000
		m.Quests[q.ID] = q
		if withSupplement {
			m.QuestCriticalThresholds = map[string]Integer{"q-test": 1000}
		}
		return m
	}

	const seeds = 40 // Solo: 40*20*5 = 4,000 Beat rolls; Battle: 40*20*10 = 8,000 Beat rolls

	runSoloRate := func(withSupplement bool, explicitCrit Integer) float64 {
		m := makeMaster(withSupplement)
		base := testSoloBaseInput(1000, 100)
		base.CriticalThreshold = explicitCrit
		for i := range base.Cards {
			base.Cards[i].Technique = 10000
		}
		crits, total := 0, 0
		for seed := int64(1); seed <= seeds; seed++ {
			in := base
			in.RNGSeed = seed
			res, err := EvaluateSoloLive(in, m)
			if err != nil {
				t.Fatalf("EvaluateSoloLive failed: %v", err)
			}
			for _, ch := range res.Charts {
				for _, b := range ch.Beats {
					total++
					if b.Critical {
						crits++
					}
				}
			}
		}
		return float64(crits) / float64(total)
	}

	runBattleRate := func(withSupplement bool, explicitCrit Integer) float64 {
		m := makeMaster(withSupplement)
		soloBase := testSoloBaseInput(1000, 100)
		var cards [10]SoloCardInput
		for i := 0; i < 10; i++ {
			c := soloBase.Cards[i%5]
			c.CardIndex = int32(i + 1)
			c.Technique = 10000
			cards[i] = c
		}
		crits, total := 0, 0
		for seed := int64(1); seed <= seeds; seed++ {
			res, err := SimulateBattleLive(BattleLiveInput{
				QuestID:           "q-test",
				Cards:             cards,
				TotalAudience:     1000,
				BeatRatePermille:  100,
				CriticalThreshold: explicitCrit,
				RNGSeed:           seed,
			}, m)
			if err != nil {
				t.Fatalf("SimulateBattleLive failed: %v", err)
			}
			for _, ch := range res.Charts {
				for _, b := range ch.Beats {
					total++
					if b.Critical {
						crits++
					}
				}
			}
		}
		return float64(crits) / float64(total)
	}

	for _, mode := range []struct {
		name string
		fn   func(bool, Integer) float64
	}{
		{"Solo", runSoloRate},
		{"Battle", runBattleRate},
	} {
		rDefault := mode.fn(false, 0)
		rSupp := mode.fn(true, 0)
		rExplicit := mode.fn(true, 20000)
		if rDefault < 0.12 || rDefault > 0.20 {
			t.Fatalf("%s default T_crit=3150 rate=%.4f outside [0.12, 0.20]", mode.name, rDefault)
		}
		if rSupp < 0.45 || rSupp > 0.55 {
			t.Fatalf("%s supplement T_crit=1000 rate=%.4f outside [0.45, 0.55]", mode.name, rSupp)
		}
		if rExplicit < 0.01 || rExplicit > 0.045 {
			t.Fatalf("%s explicit T_crit=20000 over supplement rate=%.4f outside [0.01, 0.045]", mode.name, rExplicit)
		}
		if !(rExplicit < rDefault && rDefault < rSupp) {
			t.Fatalf("%s priority separation failed: explicit=%.4f default=%.4f supp=%.4f", mode.name, rExplicit, rDefault, rSupp)
		}
	}

	// Extreme T_crit where 20000 * T_crit overflows int64 switches cleanly to 1e9 ppb fallback via public EvaluateSoloLive.
	hugeTCrit := Integer(math.MaxInt64 / 10000)
	mHuge := makeMaster(false)
	inHuge := testSoloBaseInput(1000, 100)
	inHuge.CriticalThreshold = hugeTCrit
	for i := range inHuge.Cards {
		inHuge.Cards[i].Technique = hugeTCrit * 4 // base = 4 / 20 = 20%
	}
	hugeCrits, hugeTotal := 0, 0
	for seed := int64(1); seed <= seeds; seed++ {
		in := inHuge
		in.RNGSeed = seed
		res, err := EvaluateSoloLive(in, mHuge)
		if err != nil {
			t.Fatalf("EvaluateSoloLive extreme T_crit failed: %v", err)
		}
		for _, ch := range res.Charts {
			for _, b := range ch.Beats {
				hugeTotal++
				if b.Critical {
					hugeCrits++
				}
			}
		}
	}
	hugeRate := float64(hugeCrits) / float64(hugeTotal)
	if hugeRate < 0.16 || hugeRate > 0.24 {
		t.Fatalf("extreme-denominator ppb fallback rate=%.4f outside [0.16, 0.24]", hugeRate)
	}
}

func TestBeatRateFallbacksStaminaWeightDefaultAndBattleInputBoundaries(t *testing.T) {
	// 1. Automatic beat_rate_permille fallback chain:
	//    - Standard -001 pattern (1 Beat) -> floor((16000 + 2) / 4) = 4000‰
	//    - Missing -001 pattern -> falls back to current pattern (10 Beats) -> floor((16000 + 11) / 22) = 727‰
	//    - Battle with empty musicId -> integer 8000 / 10 = 800‰
	makeChartMaster := func(musicID string, includeStd001 bool) SoloMasterTables {
		m := testSoloMasterBase()
		m.AudienceAdv = nil
		tenBeats := make([]TransitionMusicChart, 10)
		for i := 0; i < 10; i++ {
			tenBeats[i] = TransitionMusicChart{ID: "pat-custom", Number: Integer(i + 1), Type: 1, Position: 0}
		}
		m.MusicCharts = map[string][]TransitionMusicChart{"pat-custom": tenBeats}
		q := m.Quests["q-test"]
		q.MusicID = musicID
		q.MusicChartPatternID = "pat-custom"
		m.Quests[q.ID] = q
		if musicID != "" {
			m.Musics[musicID] = skillScoreMusic{ID: musicID, ComboAdvantageID: "combo-test"}
		}
		if includeStd001 {
			m.MusicCharts["pat-std-001"] = []TransitionMusicChart{{ID: "pat-std-001", Number: 1, Type: 1, Position: 0}}
			qStd := q
			qStd.ID = "q-std"
			qStd.MusicChartPatternID = "pat-std-001"
			m.Quests["q-std"] = qStd
		}
		return m
	}

	makeBattleCards := func() [10]SoloCardInput {
		solo := testSoloBaseInput(1000, 0)
		var cards [10]SoloCardInput
		for i := 0; i < 10; i++ {
			c := solo.Cards[i%5]
			c.CardIndex = int32(i + 1)
			cards[i] = c
		}
		return cards
	}

	// Standard -001 wins over current 10-beat pattern (4000‰)
	mStd := makeChartMaster("syn-m", true)
	resStd, err := SimulateBattleLive(BattleLiveInput{QuestID: "q-test", Cards: makeBattleCards(), TotalAudience: 1000, RNGSeed: 7}, mStd)
	if err != nil || resStd.BeatRatePermille != 4000 {
		t.Fatalf("standard -001 beat_rate_permille: got (%d, %v), want 4000", resStd.BeatRatePermille, err)
	}
	// Missing -001 falls back to current 10-beat pattern (727‰)
	mCur := makeChartMaster("syn-m", false)
	resCur, err := SimulateBattleLive(BattleLiveInput{QuestID: "q-test", Cards: makeBattleCards(), TotalAudience: 1000, RNGSeed: 7}, mCur)
	if err != nil || resCur.BeatRatePermille != 727 {
		t.Fatalf("current-pattern fallback beat_rate_permille: got (%d, %v), want 727", resCur.BeatRatePermille, err)
	}
	// Battle with empty musicId uses exact integer 8000 / 10 = 800‰
	mNoMusic := makeChartMaster("", false)
	resNoMusic, err := SimulateBattleLive(BattleLiveInput{QuestID: "q-test", Cards: makeBattleCards(), TotalAudience: 1000, RNGSeed: 7}, mNoMusic)
	if err != nil || resNoMusic.BeatRatePermille != 800 {
		t.Fatalf("empty-musicId Battle beat_rate_permille: got (%d, %v), want 800", resNoMusic.BeatRatePermille, err)
	}

	// 2. SkillStaminaWeightPermil missing/0/negative defaults to 1000‰ before fee calculation.
	for _, tc := range []struct {
		weight  Integer
		wantFee Integer
	}{
		{0, 200},
		{-500, 200},
		{1000, 200},
		{2000, 400},
	} {
		m := testSoloMasterBase()
		m.AudienceAdv = nil
		m.Efficacies["ef-score_get-2000"] = openingEfficacy{ID: "ef-score_get-2000", Type: 1, SkillTargetID: "target-self"}
		m.Skills["sk-fee"] = TransitionSkill{
			ID: "sk-fee", CategoryType: 2,
			Levels: []TransitionSkillLevel{{Level: 1, Stamina: 200, ProbabilityPermille: 1000, Details: []TransitionSkillDetail{{EfficacyID: "ef-score_get-2000"}}}},
		}
		m.MusicCharts = map[string][]TransitionMusicChart{"chart-test": {{ID: "chart-test", Number: 1, Type: 2, Position: 1}}}
		q := m.Quests["q-test"]
		q.SkillStaminaWeightPermil = tc.weight
		m.Quests[q.ID] = q

		tr, fl := true, false
		sIn := testSoloBaseInput(1000, 100)
		sIn.Cards[0].Skills = []ProvidedInitialLiveSkill{{SkillID: "sk-fee", SkillLevel: 1, Status: OpeningSkillStatus{SkillIndex: 2}}}
		sIn.Decisions = map[int64]SoloChartDecision{1: {ChartNumber: 1, Main: &SoloSkillDecision{Fired: &tr, Critical: &fl, DrawPermil: 1000}}}
		sRes, err := EvaluateSoloLive(sIn, m)
		if err != nil {
			t.Fatalf("Solo weight=%d: %v", tc.weight, err)
		}
		if len(sRes.Charts) != 1 || sRes.Charts[0].MainSkill == nil {
			t.Fatalf("Solo weight=%d: want one chart with a main skill, got %+v", tc.weight, sRes.Charts)
		}
		if got := sRes.Charts[0].MainSkill.StaminaFee; got != tc.wantFee {
			t.Errorf("Solo weight=%d: stamina fee=%d, want %d", tc.weight, got, tc.wantFee)
		}

		bCards := makeBattleCards()
		bCards[0].Skills = sIn.Cards[0].Skills
		bRes, err := SimulateBattleLive(BattleLiveInput{
			QuestID: "q-test", Cards: bCards, TotalAudience: 1000, BeatRatePermille: 100,
			Decisions: map[int64]BattleChartDecision{1: {SoloChartDecision: sIn.Decisions[1]}},
		}, m)
		if err != nil {
			t.Fatalf("Battle weight=%d: %v", tc.weight, err)
		}
		if len(bRes.Charts) != 1 || bRes.Charts[0].MainSkill == nil {
			t.Fatalf("Battle weight=%d: want one chart with a main skill, got %+v", tc.weight, bRes.Charts)
		}
		if got := bRes.Charts[0].MainSkill.StaminaFee; got != tc.wantFee {
			t.Errorf("Battle weight=%d: stamina fee=%d, want %d", tc.weight, got, tc.wantFee)
		}
	}

	// 3. Battle eff 5 fallback (all-zero card fans -> team fan_engage_permil -> 0‰) AND Battle TotalAudience=0 -> MaxCapacity.
	mB := testSoloMasterBase()
	mB.AudienceAdv = nil
	mB.Efficacies["ef-score_get_by_more_fan_engage-4000"] = openingEfficacy{
		ID: "ef-score_get_by_more_fan_engage-4000", Type: 5, SkillTargetID: "target-self",
	}
	mB.Skills["sk-eff5-b"] = TransitionSkill{
		ID: "sk-eff5-b", CategoryType: 2,
		Levels: []TransitionSkillLevel{{Level: 1, Stamina: 100, ProbabilityPermille: 1000, Details: []TransitionSkillDetail{{EfficacyID: "ef-score_get_by_more_fan_engage-4000"}}}},
	}
	mB.MusicCharts = map[string][]TransitionMusicChart{"chart-test": {{ID: "chart-test", Number: 1, Type: 2, Position: 1}}}
	qB := mB.Quests["q-test"]
	qB.MaxCapacity = 1000
	mB.Quests[qB.ID] = qB

	runEff5 := func(l, mid, h, teamPerm, totalAud Integer) BattleLiveResult {
		cards := makeBattleCards()
		cards[0].Skills = []ProvidedInitialLiveSkill{{SkillID: "sk-eff5-b", SkillLevel: 1, Status: OpeningSkillStatus{SkillIndex: 2}}}
		cards[0].LightFans, cards[0].MiddleFans, cards[0].HeavyFans = l, mid, h
		tr, fl := true, false
		res, err := SimulateBattleLive(BattleLiveInput{
			QuestID: "q-test", Cards: cards, TotalAudience: totalAud, BeatRatePermille: 100,
			FanEngagePermil: [2]Integer{teamPerm, 0},
			Decisions:       map[int64]BattleChartDecision{1: {SoloChartDecision: SoloChartDecision{ChartNumber: 1, Main: &SoloSkillDecision{Fired: &tr, Critical: &fl, DrawPermil: 1000}}}},
		}, mB)
		if err != nil {
			t.Fatalf("SimulateBattleLive eff5 failed: %v", err)
		}
		return res
	}

	rZero := runEff5(0, 0, 0, 0, 0)
	if rZero.TotalAudience != 1000 {
		t.Fatalf("SimulateBattleLive TotalAudience=0 must substitute MaxCapacity=1000, got %d", rZero.TotalAudience)
	}
	rTeam500 := runEff5(0, 0, 0, 500, 1000)
	rCard500 := runEff5(0, 1000, 0, 0, 1000) // (0,1000,0) -> 500‰
	if rTeam500.UserScores[0] != rCard500.UserScores[0] || rTeam500.UserScores[0] <= rZero.UserScores[0] {
		t.Fatalf("Battle eff 5 fallback mismatch: zero=%d team500=%d card500=%d",
			rZero.UserScores[0], rTeam500.UserScores[0], rCard500.UserScores[0])
	}
}

func TestBundledSupplementsAndUnverifiedMusicBehavior(t *testing.T) {
	suppDir := filepath.Join("..", "data", "supplements")
	m := testSoloMasterBase()
	if err := LoadMusicBeatRateSupplement(filepath.Join(suppDir, "music_beat_rate_supplement.json"), &m); err != nil {
		t.Fatalf("LoadMusicBeatRateSupplement failed: %v", err)
	}
	if err := LoadQuestCriticalThresholdSupplement(filepath.Join(suppDir, "quest_critical_threshold_supplement.json"), &m); err != nil {
		t.Fatalf("LoadQuestCriticalThresholdSupplement failed: %v", err)
	}
	if len(m.MusicBeatRateOverrides) != 13 || len(m.MusicBeatRateUnverified) != 1 || len(m.QuestCriticalThresholds) != 551 {
		t.Fatalf("unexpected bundled supplement counts: musicOverrides=%d unverified=%d questCrit=%d",
			len(m.MusicBeatRateOverrides), len(m.MusicBeatRateUnverified), len(m.QuestCriticalThresholds))
	}

	// Unverified music fails closed on automatic derivation, while explicit positive beat_rate_permille executes.
	m.Musics["music-hsm-007-gwhs-01"] = skillScoreMusic{ID: "music-hsm-007-gwhs-01", ComboAdvantageID: "combo-test"}
	m.MusicCharts["pat-unv-001"] = []TransitionMusicChart{{ID: "pat-unv-001", Number: 1, Type: 1, Position: 0}}
	qUnv := m.Quests["q-test"]
	qUnv.ID = "q-unv"
	qUnv.MusicID = "music-hsm-007-gwhs-01"
	qUnv.MusicChartPatternID = "pat-unv-001"
	m.Quests["q-unv"] = qUnv

	if _, _, err := DerivePrestartBeatRatePermille(qUnv, m); !IsUnsupportedRule(err) {
		t.Fatalf("expected automatic derivation for unverified music to fail closed with UnsupportedRule, got %v", err)
	}
	inAuto := testSoloBaseInput(1000, 0)
	inAuto.QuestID = "q-unv"
	if _, err := EvaluateSoloLive(inAuto, m); !IsUnsupportedRule(err) {
		t.Fatalf("expected EvaluateSoloLive without explicit beat_rate_permille to fail closed, got %v", err)
	}
	inExplicit := testSoloBaseInput(1000, 100)
	inExplicit.QuestID = "q-unv"
	res, err := EvaluateSoloLive(inExplicit, m)
	if err != nil || res.BeatRatePermille != 100 || res.TotalScore <= 0 {
		t.Fatalf("expected explicit positive beat_rate_permille=100 to execute, got res=%+v err=%v", res, err)
	}
}
