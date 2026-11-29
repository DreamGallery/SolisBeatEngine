package engine

import (
	"slices"
	"testing"
)

func testBattleMasterBase() SoloMasterTables {
	m := testSoloMasterBase()
	m.StrengthSt[24] = true
	m.StrengthSt[26] = true
	m.WeaknessDownSt = map[int32]bool{1001: true, 1002: true, 1003: true}
	m.WeaknessOtherSt = map[int32]bool{1004: true, 1005: true, 1007: true, 1008: true, 1009: true}
	m.WeaknessSt = map[int32]bool{
		1001: true, 1002: true, 1003: true,
		1004: true, 1005: true, 1007: true, 1008: true, 1009: true,
	}
	m.Targets["target-self"] = openingTarget{ID: "target-self", Type: 1}
	m.Targets["target-all"] = openingTarget{ID: "target-all", Type: 2}
	m.Targets["target-center"] = openingTarget{ID: "target-center", Type: 3}
	m.Targets["target-opponent_center"] = openingTarget{ID: "target-opponent_center", Type: 22, IsOpponent: true}
	m.Targets["target-opponent_character_type-1-2"] = openingTarget{ID: "target-opponent_character_type-1-2", Type: 23, IsOpponent: true}
	m.Targets["target-opponent_all"] = openingTarget{ID: "target-opponent_all", Type: 24, IsOpponent: true}
	m.Targets["target-opponent_same_position"] = openingTarget{ID: "target-opponent_same_position", Type: 25, IsOpponent: true}
	m.Targets["target-opponent_vocal-1"] = openingTarget{ID: "target-opponent_vocal-1", Type: 26, IsOpponent: true}
	m.Targets["target-opponent_dance-1"] = openingTarget{ID: "target-opponent_dance-1", Type: 27, IsOpponent: true}
	m.Targets["target-opponent_visual-1"] = openingTarget{ID: "target-opponent_visual-1", Type: 28, IsOpponent: true}
	m.Targets["target-opponent_position_attribute_dance-2"] = openingTarget{ID: "target-opponent_position_attribute_dance-2", Type: 31, IsOpponent: true}
	m.Targets["target-opponent_stamina_less_than_equal-2-50"] = openingTarget{ID: "target-opponent_stamina_less_than_equal-2-50", Type: 38, IsOpponent: true}
	m.Targets["target-trigger"] = openingTarget{ID: "target-trigger", Type: 13}

	m.Triggers["tg-before_special_skill_by_someone"] = PlainSkillDetailTrigger{ID: "tg-before_special_skill_by_someone", Type: 6}
	m.Triggers["tg-after_active_skill_by_opponent_someone"] = PlainSkillDetailTrigger{ID: "tg-after_active_skill_by_opponent_someone", Type: 43}
	m.Triggers["tg-someone_status-score_up"] = PlainSkillDetailTrigger{ID: "tg-someone_status-score_up", Type: 11}
	return m
}

func testBattleCard(idx int32, charID string, role Integer, innate int, stat Integer, st Integer) SoloCardInput {
	return SoloCardInput{
		CardIndex:       idx,
		CardID:          "syn-card-" + charID,
		CharacterID:     charID,
		RoleType:        role,
		InnateAttribute: innate,
		Vocal:           stat,
		Dance:           stat,
		Visual:          stat,
		Stamina:         st,
		MaxStamina:      st,
		Mental:          1000,
		Technique:       500,
	}
}

func addBattleSkill(m *SoloMasterTables, id string, cat Integer, prob Integer, dets ...openingEfficacy) {
	addSoloSkill(m, id, cat, prob, dets...)
	sk := m.Skills[id]
	sk.Levels[0].LimitCount = 0
	m.Skills[id] = sk
}

func testBattleBaseInput(m *SoloMasterTables, charts []TransitionMusicChart) BattleLiveInput {
	m.MusicCharts["chart-battle"] = charts
	q := m.Quests["q-test"]
	q.MusicChartPatternID = "chart-battle"
	q.BeatVocalWeightPermil = 1000
	q.ActiveSkillWeightPermil = 1000
	q.SpecialSkillWeightPermil = 1000
	q.SkillStaminaWeightPermil = 1000
	q.MaxCapacity = 200
	m.Quests["q-test"] = q

	var cards [10]SoloCardInput
	for i := 0; i < 10; i++ {
		char := "char-a" + string(rune('0'+i))
		cards[i] = testBattleCard(int32(i+1), char, Integer((i%3)+1), i%3, 10000, 10000)
	}
	return BattleLiveInput{
		QuestID:          "q-test",
		TotalAudience:    200,
		BeatRatePermille: 50,
		RNGSeed:          1,
		Cards:            cards,
		Decisions:        make(map[int64]BattleChartDecision),
	}
}

func TestBattleRejectsNegativeTotalAudience(t *testing.T) {
	m := testBattleMasterBase()
	in := testBattleBaseInput(&m, []TransitionMusicChart{{ID: "chart-battle", Number: 1, Type: 1}})
	in.TotalAudience = -1
	if _, err := SimulateBattleLive(in, m); !IsInvalidInput(err) {
		t.Fatalf("TotalAudience=-1: got %v, want InvalidInput", err)
	}
}

func TestBattleClashWinnerLoserAndBeatRateDefaults(t *testing.T) {
	m := testBattleMasterBase()
	// 8 Beat charts -> pre-start DerivePrestartBeatRatePermille = (16000 + 8 + 1) / (2 * 9) = 889 permille,
	// plus 1 A clash at pos 1 and 1 double-fail at pos 2.
	var charts []TransitionMusicChart
	for i := Integer(1); i <= 8; i++ {
		charts = append(charts, TransitionMusicChart{ID: "chart-battle", Number: i, Type: 1})
	}
	charts = append(charts,
		TransitionMusicChart{ID: "chart-battle", Number: 9, Type: 2, Position: 1},
		TransitionMusicChart{ID: "chart-battle", Number: 10, Type: 2, Position: 2},
	)
	in := testBattleBaseInput(&m, charts)
	in.BeatRatePermille = 0 // Verify DerivePrestartBeatRatePermille = 889 permille
	in.Cards[0].Vocal = 20000
	in.Cards[5].Vocal = 10000
	addBattleSkill(&m, "sk-win-a", 2, 1000, openingEfficacy{ID: "ef-score_get-1000-chart_dependence", Type: 1})
	in.Cards[0].Skills = []ProvidedInitialLiveSkill{{SkillID: "sk-win-a", SkillLevel: 1, Status: OpeningSkillStatus{SkillIndex: 1}}}
	in.Cards[5].Skills = []ProvidedInitialLiveSkill{{SkillID: "sk-win-a", SkillLevel: 1, Status: OpeningSkillStatus{SkillIndex: 1}}}
	f := false
	for n := int64(1); n <= 8; n++ {
		var bs []SoloBeatDecision
		for idx := int32(1); idx <= 10; idx++ {
			bs = append(bs, SoloBeatDecision{CardIndex: idx, Critical: false, DrawPermil: 1000})
		}
		in.Decisions[n] = BattleChartDecision{SoloChartDecision: SoloChartDecision{ChartNumber: n, Beats: bs}}
	}
	in.Decisions[9] = BattleChartDecision{SoloChartDecision: SoloChartDecision{
		ChartNumber: 9,
		Main:        &SoloSkillDecision{Critical: &f, DrawPermil: 1000},
	}}

	res, err := SimulateBattleLive(in, m)
	if err != nil {
		t.Fatalf("SimulateBattleLive failed: %v", err)
	}
	if res.BeatRatePermille != 889 {
		t.Fatalf("default battle BeatRatePermille mismatch: got %d, want 889", res.BeatRatePermille)
	}
	// Card 1 beat: vocal 20000 * 889 / 1000 * 1002 (QAA(200/10=20)) / 1000 = 17815.
	if got := res.Charts[0].Beats[0].Score; got != 17815 {
		t.Fatalf("default battle beat rate score mismatch: got %d, want 17815", got)
	}
	// Chart 9 autonomous clash on pos 1: card 1 (20000) beats card 6 (10000) cleanly; team 2 gets combo=0 and OpponentActivation failure.
	c9 := res.Charts[8]
	if c9.MainSkill == nil || c9.MainSkill.CardIndex != 1 {
		t.Fatalf("expected card 1 to win clash, got %+v", c9.MainSkill)
	}
	if len(c9.Failures) != 1 || c9.Failures[0].CardIndex != 6 || c9.Failures[0].Type != BattleFailureOpponentActivation || len(c9.Failures[0].EachFailureTypes) != 0 {
		t.Fatalf("expected OpponentActivation failure for card 6, got %+v", c9.Failures)
	}
	if c9.Combos != [2]Integer{9, 8} {
		t.Fatalf("chart 9 combos mismatch: got %v, want [9 8]", c9.Combos)
	}
	// Chart 10 double fail (neither card 2 nor card 7 has A skill): both teams reset combo unless protected.
	if c10 := res.Charts[9]; c10.Combos != [2]Integer{0, 0} || len(c10.Failures) != 2 {
		t.Fatalf("chart 10 double fail mismatch: combos=%v failures=%+v", c10.Combos, c10.Failures)
	}
}

func TestBattleAllOpponentEfficaciesTriggersAndTargets(t *testing.T) {
	m := testBattleMasterBase()
	charts := []TransitionMusicChart{
		{ID: "chart-battle", Number: 1, Type: 2, Position: 1},
		{ID: "chart-battle", Number: 2, Type: 2, Position: 1},
		{ID: "chart-battle", Number: 3, Type: 1},
	}
	in := testBattleBaseInput(&m, charts)
	q := m.Quests["q-test"]
	q.SkillStaminaWeightPermil = 1500
	q.Position1AttributeType = 1
	q.Position2AttributeType = 1
	m.Quests["q-test"] = q
	// Give card 1 opponent debuffs: eff 29(1004), 30(1001), 31(1002), 32(1003), 33(1005), 49(consume 1000), 50(CT+3), 63(1007 G2), 71(1008 G5), 74(1009), 105(1010 G2)
	addBattleSkill(&m, "sk-opp-debuffs", 2, 1000,
		openingEfficacy{ID: "ef-active_impossible-target-opponent_center-5", Type: 29, MaxGrade: 0, SkillTargetID: "target-opponent_center"},
		openingEfficacy{ID: "ef-dance_down-2-target-opponent_character_type-1-2-5", Type: 30, Grade: 2, MaxGrade: 20, SkillTargetID: "target-opponent_character_type-1-2"},
		openingEfficacy{ID: "ef-vocal_down-2-target-opponent_same_position-5", Type: 31, Grade: 2, MaxGrade: 20, SkillTargetID: "target-opponent_same_position"},
		openingEfficacy{ID: "ef-visual_down-2-target-opponent_vocal-1-5", Type: 32, Grade: 2, MaxGrade: 20, SkillTargetID: "target-opponent_vocal-1"},
		openingEfficacy{ID: "ef-stamina_consumption_increase-2-target-opponent_dance-1-5", Type: 33, Grade: 2, MaxGrade: 20, SkillTargetID: "target-opponent_dance-1"},
		openingEfficacy{ID: "ef-stamina_consumption-1000-target-opponent_visual-1", Type: 49, SkillTargetID: "target-opponent_visual-1"},
		openingEfficacy{ID: "ef-cool_time_increase-3-target-opponent_position_attribute_dance-2", Type: 50, SkillTargetID: "target-opponent_position_attribute_dance-2"},
		openingEfficacy{ID: "ef-stamina_continuous_consumption-2-target-opponent_same_position-5", Type: 63, Grade: 2, MaxGrade: 20, SkillTargetID: "target-opponent_same_position"},
		openingEfficacy{ID: "ef-applied_strength_effect_cap-5-target-opponent_center-5", Type: 71, Grade: 5, MaxGrade: 20, SkillTargetID: "target-opponent_center"},
		openingEfficacy{ID: "ef-passive_skill_impossible-target-opponent_center-5", Type: 74, MaxGrade: 0, SkillTargetID: "target-opponent_center"},
		openingEfficacy{ID: "ef-weakness_effect_value_increase-dance_down-2-target-opponent_center-5", Type: 105, Grade: 2, MaxGrade: 20, SkillTargetID: "target-opponent_center"},
	)
	// Opponent card 6: eff 51(erase dance_up), 65(erase all), 72(change vocal_down -> visual_boost), 111(decrease grade 1 on team 1), eff 75(cover weakness on team 2) via trigger 43
	addBattleSkill(&m, "sk-a-score", 2, 1000, openingEfficacy{ID: "ef-score_get-1000-chart_dependence", Type: 1})
	addBattleSkill(&m, "sk-opp-react", 3, 1000,
		openingEfficacy{ID: "ef-strength_effect_erasing-dance_up-target-opponent_center", Type: 51, SkillTargetID: "target-opponent_center"},
		openingEfficacy{ID: "ef-strength_effect_value_decrease-1-target-opponent_all", Type: 111, SkillTargetID: "target-opponent_all"},
		openingEfficacy{ID: "ef-weakness_cover-target-all-5", Type: 75, SkillTargetID: "target-all"},
		openingEfficacy{ID: "ef-status_effect_change-target-opponent_center-vocal_down-visual_boost", Type: 72, SkillTargetID: "target-opponent_center"},
	)
	sk := m.Skills["sk-opp-react"]
	sk.Levels[0].TriggerID = "tg-after_active_skill_by_opponent_someone"
	m.Skills["sk-opp-react"] = sk

	// Pre-populate card 1 with dance_up G4 + combo_continuation (grade=0, must survive eff 111) and card 6 on CD for eff 50.
	addBattleSkill(&m, "sk-self-buffs", 3, 1000,
		openingEfficacy{ID: "ef-dance_up-4-target-self-10", Type: 13, Grade: 4, MaxGrade: 20, SkillTargetID: "target-self"},
		openingEfficacy{ID: "ef-combo_continuation-target-self-10", Type: 12, SkillTargetID: "target-self"},
		openingEfficacy{ID: "ef-vocal_down-2-target-self-10", Type: 31, Grade: 2, MaxGrade: 20, SkillTargetID: "target-self"},
	)
	in.Cards[0].Skills = []ProvidedInitialLiveSkill{
		{SkillID: "sk-opp-debuffs", SkillLevel: 1, Status: OpeningSkillStatus{SkillIndex: 1}},
		{SkillID: "sk-self-buffs", SkillLevel: 1, Status: OpeningSkillStatus{SkillIndex: 3}},
	}
	in.Cards[5].Skills = []ProvidedInitialLiveSkill{
		{SkillID: "sk-a-score", SkillLevel: 1, Status: OpeningSkillStatus{SkillIndex: 1, CoolTime: 10}},
		{SkillID: "sk-self-buffs", SkillLevel: 1, Status: OpeningSkillStatus{SkillIndex: 3, CoolTime: 1}},
	}
	// Put trigger-43 reactor on card 7 so card 6's status 1009 doesn't suppress it.
	in.Cards[6].Skills = []ProvidedInitialLiveSkill{
		{SkillID: "sk-opp-react", SkillLevel: 1, Status: OpeningSkillStatus{SkillIndex: 3}},
	}
	tr, f := true, false
	w1 := int32(1)
	in.Decisions[1] = BattleChartDecision{
		ClashWinnerCardIndex: &w1,
		SoloChartDecision:    SoloChartDecision{ChartNumber: 1, Main: &SoloSkillDecision{Fired: &tr, Critical: &f, DrawPermil: 1000}},
	}
	// Give LiveBonus type 53 test on team 1
	addBattleSkill(&m, "sk-lb-ct", 3, 1000, openingEfficacy{ID: "ef-live_ability_cool_time_reduction-15", Type: 53})
	in.LiveBonusSkills[0] = []ProvidedInitialLiveSkill{{
		SkillID: "sk-lb-ct", SkillLevel: 1, Status: OpeningSkillStatus{SkillIndex: 3001, CoolTime: 20},
	}}

	res, err := SimulateBattleLive(in, m)
	if err != nil {
		t.Fatalf("SimulateBattleLive failed: %v", err)
	}
	c1 := res.Charts[0]
	// Check trigger 43 fired in after_opp_active for card 7
	found43 := false
	for _, p := range c1.Passives {
		if p.CardIndex == 7 && p.SkillIndex == 3 && p.Phase == "after_opp_active" {
			found43 = true
		}
	}
	if !found43 {
		t.Fatalf("expected card 7 sk3 (trigger 43) to fire in after_opp_active, passives=%+v", c1.Passives)
	}
	// Card 1 had dance_up erased by eff 51 and combo_continuation preserved across eff 111
	var c1Statuses []int32
	for _, e := range c1.Cards[0].Effects {
		c1Statuses = append(c1Statuses, e.StatusType)
	}
	if slices.Contains(c1Statuses, 1) {
		t.Fatalf("expected eff 51 to erase dance_up (status 1) from card 1, effects=%+v", c1.Cards[0].Effects)
	}
	if !slices.Contains(c1Statuses, 10) {
		t.Fatalf("expected combo_continuation (status 10, grade 0) to survive eff 111, effects=%+v", c1.Cards[0].Effects)
	}
	if !slices.Contains(c1Statuses, 20) {
		t.Fatalf("expected eff 72 to convert vocal_down (1002) -> visual_boost (status 20), effects=%+v", c1.Cards[0].Effects)
	}
	// Card 6 received CT+3 from eff 50 on its CT=10 skill, then -1 tick = 12, AND 1007 drain 30*1500/1000 = 45 -> stamina = 9955.
	if got := c1.Cards[5].SkillStatuses[0].CoolTime; got != 12 {
		t.Fatalf("expected eff 50 (+3 CT) + tick (-1) on card 6 sk1 (start 10 -> 12), got %d", got)
	}
	// Card 6 (Visual innate 2) received eff 49 (1000*1500/1000=1500) AND 1007 continuous drain (30*1500/1000=45) -> 10000 - 1545 = 8455.
	if got := c1.Cards[5].Stamina; got != 8455 {
		t.Fatalf("expected eff 49 (1500) + 1007 drain (45) on card 6, got stamina=%d", got)
	}
	// Card 9 (Visual innate 2, i=8%3=2) was NOT first visual match; verify first match card 6 took eff 49 and card 8 did not.
	if got := c1.Cards[7].Stamina; got != 10000 {
		t.Fatalf("expected card 8 (Vocal innate 1) untouched by eff 49 visual target, got stamina=%d", got)
	}
	// Card 6 received status 1009 (eff 74) from card 1 at chart 1 -> passive sk3 on card 6 must NOT fire at chart 2.
	for _, p := range res.Charts[1].Passives {
		if p.CardIndex == 6 {
			t.Fatalf("expected status 1009 to prevent card 6 passives at chart 2, got %+v", p)
		}
	}
}

func TestBattleEraseAllAndLiveBonusPreMainAndPhotoCap(t *testing.T) {
	m := testBattleMasterBase()
	charts := []TransitionMusicChart{
		{ID: "chart-battle", Number: 1, Type: 3, Position: 1},
		{ID: "chart-battle", Number: 2, Type: 1},
	}
	in := testBattleBaseInput(&m, charts)
	addBattleSkill(&m, "sk-before-sp", 3, 1000, openingEfficacy{
		ID: "ef-stamina_consumption_reduction-10-target-trigger-10", Type: 11, Grade: 10, MaxGrade: 20, SkillTargetID: "target-trigger",
	})
	sb := m.Skills["sk-before-sp"]
	sb.Levels[0].TriggerID = "tg-before_special_skill_by_someone"
	m.Skills["sk-before-sp"] = sb

	addBattleSkill(&m, "sk-sp-cost", 1, 1000, openingEfficacy{ID: "ef-score_get-1000-chart_dependence", Type: 1})
	sp := m.Skills["sk-sp-cost"]
	sp.Levels[0].Stamina = 400
	sp.Levels[0].CoolTime = 30
	m.Skills["sk-sp-cost"] = sp

	addBattleSkill(&m, "sk-erase-all", 3, 1000, openingEfficacy{ID: "ef-strength_effect_erasing_all-target-opponent_center", Type: 65, SkillTargetID: "target-opponent_center"})
	in.Cards[0].Skills = []ProvidedInitialLiveSkill{{SkillID: "sk-sp-cost", SkillLevel: 1, Status: OpeningSkillStatus{SkillIndex: 1}}}
	in.Cards[0].SkillCoolTimeReduction[0] = 5
	in.Cards[1].Skills = []ProvidedInitialLiveSkill{{SkillID: "sk-before-sp", SkillLevel: 1, Status: OpeningSkillStatus{SkillIndex: 3}}}
	// Opponent card 6 erases all strength on chart 2 once CoolTime (0) -> give sk-erase-all CT=1 so it skips chart 1 pre_main and fires on chart 2!
	in.Cards[5].Skills = []ProvidedInitialLiveSkill{{SkillID: "sk-erase-all", SkillLevel: 1, Status: OpeningSkillStatus{SkillIndex: 3, CoolTime: 1}}}
	// Photo passives: only ONE >=1000 photo passive per card per chart may activate.
	addBattleSkill(&m, "sk-photo-noop", 3, 1000, openingEfficacy{ID: "ef-dance_up-1-target-self-10", Type: 13, Grade: 1, MaxGrade: 20, SkillTargetID: "target-self"})
	pSk := m.Skills["sk-photo-noop"]
	pSk.Levels[0].CoolTime = 40
	m.Skills["sk-photo-noop"] = pSk
	in.Cards[2].Skills = []ProvidedInitialLiveSkill{
		{SkillID: "sk-photo-noop", SkillLevel: 1, Status: OpeningSkillStatus{SkillIndex: 1001}},
		{SkillID: "sk-photo-noop", SkillLevel: 1, Status: OpeningSkillStatus{SkillIndex: 1002}},
	}
	// Empty-trigger LiveBonus runs in pre_main.
	in.LiveBonusSkills[0] = []ProvidedInitialLiveSkill{{SkillID: "sk-photo-noop", SkillLevel: 1, Status: OpeningSkillStatus{SkillIndex: 3001}}}

	tr, f := true, false
	w1 := int32(1)
	in.Decisions[1] = BattleChartDecision{
		ClashWinnerCardIndex: &w1,
		SoloChartDecision:    SoloChartDecision{ChartNumber: 1, Main: &SoloSkillDecision{Fired: &tr, Critical: &f, DrawPermil: 1000}},
	}
	res, err := SimulateBattleLive(in, m)
	if err != nil {
		t.Fatalf("SimulateBattleLive failed: %v", err)
	}
	c1 := res.Charts[0]
	// Stamina fee after sk-before-sp (-50%): 400 -> 200 (not 400).
	if got := c1.Cards[0].Stamina; got != 9800 {
		t.Fatalf("expected winFee recomputed after beforeCtx (-50%% -> 200 fee, 9800 stamina), got %d", got)
	}
	// CoolTime reduction 30 - 5 - 1 tick = 24.
	if got := c1.Cards[0].SkillStatuses[0].CoolTime; got != 24 {
		t.Fatalf("expected PhotoAbility CT cut (30-5-1=24), got %d", got)
	}
	// Card 3 photo passives: only 1001 ran on chart 1, 1002 remained CT=0.
	if c1.Cards[2].SkillStatuses[0].CoolTime != 39 || c1.Cards[2].SkillStatuses[1].CoolTime != 0 {
		t.Fatalf("expected at most 1 photo passive per card per chart, got %+v", c1.Cards[2].SkillStatuses)
	}
	// LiveBonus empty-trigger ran in pre_main (and ticked before chart end).
	foundLB := false
	for _, p := range c1.Passives {
		if p.CardIndex == 999 && p.Phase == "pre_main" {
			foundLB = true
		}
	}
	if !foundLB {
		t.Fatalf("expected empty-trigger LiveBonus to fire in pre_main, passives=%+v", c1.Passives)
	}
	// Opponent eff 65 erased card 1's status 9 on chart 2 once CT reached 0.
	for _, e := range res.Charts[1].Cards[0].Effects {
		if e.StatusType == 9 {
			t.Fatalf("expected eff 65 to erase status 9 from card 1, effects=%+v", c1.Cards[0].Effects)
		}
	}
}

func TestMasterDBQuirkEfficaciesAndDecreaseGradePreservesGradelessStatus(t *testing.T) {
	m := testBattleMasterBase()
	charts := []TransitionMusicChart{
		{ID: "chart-battle", Number: 1, Type: 2, Position: 1},
		{ID: "chart-battle", Number: 2, Type: 2, Position: 2},
	}
	in := testBattleBaseInput(&m, charts)

	addBattleSkill(&m, "sk-less-combo-dot", 2, 1000, openingEfficacy{
		ID: "ef-score_get_by_less_combo_count-16100.-chart_dependence", Type: 67,
	})
	addBattleSkill(&m, "sk-vocal-up-hyphen", 2, 1000, openingEfficacy{
		ID: "ef-score_get_by_status_effect_type_grade-vocal-up-2800-chart_dependence", Type: 36,
	})
	addBattleSkill(&m, "sk-init-buffs", 3, 1000,
		openingEfficacy{ID: "ef-vocal_up-3-target-self-50", Type: 14, Grade: 3, MaxGrade: 20, SkillTargetID: "target-self"},
		openingEfficacy{ID: "ef-combo_continuation-target-self-50", Type: 12, SkillTargetID: "target-self"},
	)
	ib := m.Skills["sk-init-buffs"]
	ib.Levels[0].CoolTime = 50
	m.Skills["sk-init-buffs"] = ib
	addBattleSkill(&m, "sk-decrease-grade", 3, 1000, openingEfficacy{
		ID: "ef-strength_effect_value_decrease-2-target-opponent_center", Type: 111, Grade: 2, MaxGrade: 2, SkillTargetID: "target-opponent_center",
	})
	sg := m.Skills["sk-decrease-grade"]
	sg.Levels[0].LimitCount = 1
	m.Skills["sk-decrease-grade"] = sg
	in.Cards[0].Skills = []ProvidedInitialLiveSkill{
		{SkillID: "sk-less-combo-dot", SkillLevel: 1, Status: OpeningSkillStatus{SkillIndex: 1}},
		{SkillID: "sk-init-buffs", SkillLevel: 1, Status: OpeningSkillStatus{SkillIndex: 3}},
	}
	in.Cards[1].Skills = []ProvidedInitialLiveSkill{
		{SkillID: "sk-vocal-up-hyphen", SkillLevel: 1, Status: OpeningSkillStatus{SkillIndex: 1}},
		{SkillID: "sk-init-buffs", SkillLevel: 1, Status: OpeningSkillStatus{SkillIndex: 3}},
	}
	// Fire sk-decrease-grade once (LimitCount=1) after card 1 already received status 2 G3 & status 10.
	in.Cards[5].Skills = []ProvidedInitialLiveSkill{{SkillID: "sk-decrease-grade", SkillLevel: 1, Status: OpeningSkillStatus{SkillIndex: 3, CoolTime: 1, RemainCount: 1}}}

	tr, f := true, false
	w1, w2 := int32(1), int32(2)
	in.Decisions[1] = BattleChartDecision{
		ClashWinnerCardIndex: &w1,
		SoloChartDecision:    SoloChartDecision{ChartNumber: 1, Main: &SoloSkillDecision{Fired: &tr, Critical: &f, DrawPermil: 1000}},
	}
	in.Decisions[2] = BattleChartDecision{
		ClashWinnerCardIndex: &w2,
		SoloChartDecision:    SoloChartDecision{ChartNumber: 2, Main: &SoloSkillDecision{Fired: &tr, Critical: &f, DrawPermil: 1000}},
	}
	res, err := SimulateBattleLive(in, m)
	if err != nil {
		t.Fatalf("SimulateBattleLive failed: %v", err)
	}
	// Card 1 won chart 1 with sk-less-combo-dot (rate 16100 -> must score > 0, not 0).
	if res.Charts[0].MainSkill == nil || res.Charts[0].MainSkill.Score <= 0 {
		t.Fatalf("expected non-zero MainSkill.Score for trailing-dot efficacy ID, got %+v", res.Charts[0].MainSkill)
	}
	// Card 2 won chart 2 with sk-vocal-up-hyphen (vocal-up normalized -> must score > 0, not 0).
	if res.Charts[1].MainSkill == nil || res.Charts[1].MainSkill.Score <= 0 {
		t.Fatalf("expected non-zero MainSkill.Score for hyphenated vocal-up efficacy ID, got %+v", res.Charts[1].MainSkill)
	}
	// Eff 111 reduced card 1's grade-3 VocalUp to grade 1, while preserving gradeless status 10.
	var sawStatus10, sawStatus2Grade1 bool
	for _, e := range res.Charts[1].Cards[0].Effects {
		if e.StatusType == 10 && e.RemainingCharts > 0 {
			sawStatus10 = true
		}
		if e.StatusType == 2 && e.Grade == 1 {
			sawStatus2Grade1 = true
		}
	}
	if !sawStatus10 || !sawStatus2Grade1 {
		t.Fatalf("expected status 10 preserved and status 2 reduced 3->1, got %+v", res.Charts[1].Cards[0].Effects)
	}
}

func TestBattleCoverMultiTargetAndWeaknessPreventionOmission(t *testing.T) {
	m := testBattleMasterBase()
	charts := []TransitionMusicChart{
		{ID: "chart-battle", Number: 1, Type: 2, Position: 1},
	}
	in := testBattleBaseInput(&m, charts)
	// Opponent cards 6 & 7 are RoleType 1 (Scorer); card 8 is RoleType 2 with Cover (Status 26).
	in.Cards[5].RoleType = 1
	in.Cards[6].RoleType = 1
	in.Cards[7].RoleType = 2
	// Card 8 puts Cover (Status 26) on self in pre_main; Card 9 puts Status 15 (1000‰ weakness prevention) on card 10.
	addBattleSkill(&m, "sk-cover-self", 3, 1000, openingEfficacy{
		ID: "ef-cover_weakness_effect-target-self-10", Type: 75, SkillTargetID: "target-self",
	})
	addBattleSkill(&m, "sk-wp-all", 3, 1000, openingEfficacy{
		ID: "ef-weakness_effect_prevention-10-target-all-10", Type: 40, Grade: 10, MaxGrade: 10, SkillTargetID: "target-all",
	})
	// Card 1 main A skill applies 2-target DanceDown (G4) to opponent role-1 x2 AND AoE VocalDown (G3) to opponent_all.
	addBattleSkill(&m, "sk-debuff-both", 2, 1000,
		openingEfficacy{ID: "ef-dance_down-4-target-opponent_character_type-1-2-10", Type: 30, Grade: 4, MaxGrade: 20, SkillTargetID: "target-opponent_character_type-1-2"},
		openingEfficacy{ID: "ef-vocal_down-3-target-opponent_all-10", Type: 31, Grade: 3, MaxGrade: 20, SkillTargetID: "target-opponent_all"},
	)
	in.Cards[0].Skills = []ProvidedInitialLiveSkill{{SkillID: "sk-debuff-both", SkillLevel: 1, Status: OpeningSkillStatus{SkillIndex: 1}}}
	in.Cards[7].Skills = []ProvidedInitialLiveSkill{{SkillID: "sk-cover-self", SkillLevel: 1, Status: OpeningSkillStatus{SkillIndex: 3}}}
	w1 := int32(1)
	tr, f := true, false
	in.Decisions[1] = BattleChartDecision{
		ClashWinnerCardIndex: &w1,
		SoloChartDecision:    SoloChartDecision{ChartNumber: 1, Main: &SoloSkillDecision{Fired: &tr, Critical: &f, DrawPermil: 1000}},
	}
	res, err := SimulateBattleLive(in, m)
	if err != nil {
		t.Fatalf("SimulateBattleLive failed: %v", err)
	}
	ms := res.Charts[0].MainSkill
	if ms == nil || len(ms.Details) != 2 {
		t.Fatalf("unexpected main skill result: %+v", ms)
	}
	// Detail 0 (2-target role-1) redirected to Cover slot 8: TargetSlots deduplicated to [8], applied 2x -> Grade 8, 2 StatusReasons!
	if !slices.Equal(ms.Details[0].TargetSlots, []int32{8}) {
		t.Fatalf("expected Cover TargetSlots deduplicated to [8], got %v", ms.Details[0].TargetSlots)
	}
	var c8DanceDown *OpeningStatusEffect
	for i := range res.Charts[0].Cards[7].Effects {
		if res.Charts[0].Cards[7].Effects[i].StatusType == 1001 {
			c8DanceDown = &res.Charts[0].Cards[7].Effects[i]
		}
	}
	if c8DanceDown == nil || c8DanceDown.Grade != 8 || len(c8DanceDown.StatusReasons) != 2 {
		t.Fatalf("expected Cover slot 8 to receive 2x DanceDown (G8, 2 reasons), got %+v", c8DanceDown)
	}
	// Detail 1 (AoE target-opponent_all) bypasses Cover -> hits all 5 opponent slots [6..10].
	if !slices.Equal(ms.Details[1].TargetSlots, []int32{6, 7, 8, 9, 10}) {
		t.Fatalf("expected AoE to bypass Cover and hit [6..10], got %v", ms.Details[1].TargetSlots)
	}

	// Now verify Status 15 (Weakness Prevention 1000‰) omits prevented targets from TargetSlots cleanly.
	in.Cards[8].Skills = []ProvidedInitialLiveSkill{{SkillID: "sk-wp-all", SkillLevel: 1, Status: OpeningSkillStatus{SkillIndex: 3}}}
	res2, err := SimulateBattleLive(in, m)
	if err != nil {
		t.Fatalf("SimulateBattleLive with WP failed: %v", err)
	}
	if len(res2.Charts[0].MainSkill.Details[0].TargetSlots) != 0 || len(res2.Charts[0].MainSkill.Details[1].TargetSlots) != 0 {
		t.Fatalf("expected Status 15 (1000‰) to omit all prevented targets, got d0=%v d1=%v",
			res2.Charts[0].MainSkill.Details[0].TargetSlots, res2.Charts[0].MainSkill.Details[1].TargetSlots)
	}
}

func TestBattleStatus1008DynamicCapRecoveryAndInversion(t *testing.T) {
	m := testBattleMasterBase()
	charts := []TransitionMusicChart{
		{ID: "chart-battle", Number: 1, Type: 2, Position: 1},
		{ID: "chart-battle", Number: 2, Type: 2, Position: 1},
		{ID: "chart-battle", Number: 3, Type: 1},
	}
	in := testBattleBaseInput(&m, charts)
	// Chart 1: Opp card 6 applies Status 1008 G10 (500‰ limit -> maxGrade/2) + DanceDown G6 + ContinuousConsume G4 to card 1.
	addBattleSkill(&m, "sk-opp-1008", 2, 1000,
		openingEfficacy{ID: "ef-strength_effect_grade_limit-10-target-opponent_center-20", Type: 71, Grade: 10, MaxGrade: 10, SkillTargetID: "target-opponent_center"},
		openingEfficacy{ID: "ef-dance_down-6-target-opponent_center-20", Type: 30, Grade: 6, MaxGrade: 20, SkillTargetID: "target-opponent_center"},
		openingEfficacy{ID: "ef-stamina_continuous_consumption-4-target-opponent_center-20", Type: 63, Grade: 4, MaxGrade: 20, SkillTargetID: "target-opponent_center"},
	)
	// Chart 2: Card 1 applies DanceUp G15 (capped to G10 while 1008 active) & ScoreUp G12 (capped to G10 while 1008 active).
	addBattleSkill(&m, "sk-self-big-buffs", 2, 1000,
		openingEfficacy{ID: "ef-dance_up-15-target-self-20", Type: 13, Grade: 15, MaxGrade: 20, SkillTargetID: "target-self"},
		openingEfficacy{ID: "ef-score_up-12-target-self-20", Type: 16, Grade: 12, MaxGrade: 20, SkillTargetID: "target-self"},
	)
	// Chart 3 (CT=2): Card 2 runs WeaknessRecovery (test case A) or WeaknessInversion (test case B).
	addBattleSkill(&m, "sk-wrec", 3, 1000, openingEfficacy{
		ID: "ef-weakness_effect_recovery-target-center", Type: 24, SkillTargetID: "target-center",
	})
	addBattleSkill(&m, "sk-winv", 3, 1000, openingEfficacy{
		ID: "ef-weakness_effect_inversion-target-center", Type: 44, SkillTargetID: "target-center",
	})
	in.Cards[5].Skills = []ProvidedInitialLiveSkill{{SkillID: "sk-opp-1008", SkillLevel: 1, Status: OpeningSkillStatus{SkillIndex: 1}}}
	in.Cards[0].Skills = []ProvidedInitialLiveSkill{{SkillID: "sk-self-big-buffs", SkillLevel: 1, Status: OpeningSkillStatus{SkillIndex: 1}}}
	// CoolTime=3 ticks down on chart 1 (3->2) and chart 2 (2->1), then chart 3 pre_main -> wait: CT ticks at END of chart, so CT=2 hits 0 at chart 2 post_main; CT=3 hits 0 at chart 3 post_main!
	in.Cards[1].Skills = []ProvidedInitialLiveSkill{{SkillID: "sk-wrec", SkillLevel: 1, Status: OpeningSkillStatus{SkillIndex: 3, CoolTime: 3}}}
	w6, w1 := int32(6), int32(1)
	tr, f := true, false
	in.Decisions[1] = BattleChartDecision{ClashWinnerCardIndex: &w6, SoloChartDecision: SoloChartDecision{ChartNumber: 1, Main: &SoloSkillDecision{Fired: &tr, Critical: &f, DrawPermil: 1000}}}
	in.Decisions[2] = BattleChartDecision{ClashWinnerCardIndex: &w1, SoloChartDecision: SoloChartDecision{ChartNumber: 2, Main: &SoloSkillDecision{Fired: &tr, Critical: &f, DrawPermil: 1000}}}

	// Case A: WeaknessRecovery removes 1008 -> previously applied DanceUp G15 & ScoreUp G12 restore cleanly!
	resA, err := SimulateBattleLive(in, m)
	if err != nil {
		t.Fatalf("SimulateBattleLive Case A failed: %v", err)
	}
	getEff := func(effs []OpeningStatusEffect, st int32) *OpeningStatusEffect {
		for i := range effs {
			if effs[i].StatusType == st {
				return &effs[i]
			}
		}
		return nil
	}
	if e := getEff(resA.Charts[1].Cards[0].Effects, 1); e == nil || e.Grade != 10 {
		t.Fatalf("chart 2 expected DanceUp capped at G10 while 1008 active, got %+v", e)
	}
	if e := getEff(resA.Charts[2].Cards[0].Effects, 1); e == nil || e.Grade != 15 {
		t.Fatalf("chart 3 after 1008 removal expected DanceUp restored to G15, got %+v", e)
	}
	if e := getEff(resA.Charts[2].Cards[0].Effects, 4); e == nil || e.Grade != 12 {
		t.Fatalf("chart 3 after 1008 removal expected ScoreUp restored to G12, got %+v", e)
	}

	// Case B: WeaknessInversion removes 1008 (G10) -> inverts 1001->1, 1007->24, AND adds +10 grade to every active strength status!
	in.Cards[1].Skills = []ProvidedInitialLiveSkill{{SkillID: "sk-winv", SkillLevel: 1, Status: OpeningSkillStatus{SkillIndex: 3, CoolTime: 3}}}
	resB, err := SimulateBattleLive(in, m)
	if err != nil {
		t.Fatalf("SimulateBattleLive Case B failed: %v", err)
	}
	c1EffsB := resB.Charts[2].Cards[0].Effects
	if getEff(c1EffsB, 1008) != nil || getEff(c1EffsB, 1001) != nil || getEff(c1EffsB, 1007) != nil {
		t.Fatalf("expected all weaknesses inverted/removed, got %+v", c1EffsB)
	}
	// ScoreUp was G12 + G10 (from 1008 inversion) -> capped at MaxGrade 20 with reason (2, 3)!
	if e := getEff(c1EffsB, 4); e == nil || e.Grade != 20 || len(e.StatusReasons) != 2 || e.StatusReasons[1] != (OpeningStatusReason{CardIndex: 2, SkillIndex: 3}) {
		t.Fatalf("expected ScoreUp boosted 12+10->20 with reason (2,3), got %+v", e)
	}
	// Status 1007 (G4) inverted to Status 24 (G4) AND boosted +10 by 1008 -> G14!
	if e := getEff(c1EffsB, 24); e == nil || e.Grade != 14 {
		t.Fatalf("expected inverted Status 1007->24 (G4) + 1008(+10) = G14, got %+v", e)
	}
}

func TestBattleEndOfChartNetClampEff49FactorAndRawEff43CumStamina(t *testing.T) {
	m := testBattleMasterBase()
	charts := []TransitionMusicChart{
		{ID: "chart-battle", Number: 1, Type: 2, Position: 1},
		{ID: "chart-battle", Number: 2, Type: 2, Position: 1},
	}
	in := testBattleBaseInput(&m, charts)
	q := m.Quests["q-test"]
	q.SkillStaminaWeightPermil = 5000
	m.Quests["q-test"] = q
	// Card 6 starts at full stamina 10000:
	//   - Status 24 G4 (+60/beat) and Status 1007 G6 (val=90 -> 90*5 = 450/beat) -> net 10000 + 60 - 450 = 9610 (NOT 9550!).
	addBattleSkill(&m, "sk-rec24", 3, 1000, openingEfficacy{
		ID: "ef-stamina_continuous_recovery-4-target-self-10", Type: 62, Grade: 4, MaxGrade: 20, SkillTargetID: "target-self",
	})
	addBattleSkill(&m, "sk-apply-1007", 2, 1000, openingEfficacy{
		ID: "ef-stamina_continuous_consumption-6-target-opponent_center-10", Type: 63, Grade: 6, MaxGrade: 20, SkillTargetID: "target-opponent_center",
	})
	// Card 6 chart 2 A-skill: eff 43 (cumulative stamina paid).
	addBattleSkill(&m, "sk-eff43", 2, 1000, openingEfficacy{
		ID: "ef-score_get_by_more_stamina_use-4000-chart_dependence", Type: 43,
	})
	in.Cards[0].Skills = []ProvidedInitialLiveSkill{{SkillID: "sk-apply-1007", SkillLevel: 1, Status: OpeningSkillStatus{SkillIndex: 1}}}
	in.Cards[5].Skills = []ProvidedInitialLiveSkill{
		{SkillID: "sk-eff43", SkillLevel: 1, Status: OpeningSkillStatus{SkillIndex: 1}},
		{SkillID: "sk-rec24", SkillLevel: 1, Status: OpeningSkillStatus{SkillIndex: 3}},
	}
	w1, w6 := int32(1), int32(6)
	tr, f := true, false
	in.Decisions[1] = BattleChartDecision{ClashWinnerCardIndex: &w1, SoloChartDecision: SoloChartDecision{ChartNumber: 1, Main: &SoloSkillDecision{Fired: &tr, Critical: &f, DrawPermil: 1000}}}
	in.Decisions[2] = BattleChartDecision{ClashWinnerCardIndex: &w6, SoloChartDecision: SoloChartDecision{ChartNumber: 2, Main: &SoloSkillDecision{Fired: &tr, Critical: &f, DrawPermil: 1000}}}

	res, err := SimulateBattleLive(in, m)
	if err != nil {
		t.Fatalf("SimulateBattleLive failed: %v", err)
	}
	if got := res.Charts[0].Cards[5].Stamina; got != 9610 {
		t.Fatalf("expected net recovery+drain before clamp (10000+60-450=9610), got %d", got)
	}
	// Verify raw unclamped drain (when starting at stamina=100, drained 450 -> clamps to 0, yet cumStaminaPaid gets full 450!).
	inLow := in
	inLow.Cards[5].Stamina = 100
	resLow, err := SimulateBattleLive(inLow, m)
	if err != nil {
		t.Fatalf("SimulateBattleLive low-stamina failed: %v", err)
	}
	if got := resLow.Charts[0].Cards[5].Stamina; got != 0 {
		t.Fatalf("expected clamped stamina=0, got %d", got)
	}
	// Both res and resLow paid identical raw drain (450) -> identical eff 43 score on chart 2!
	if res.Charts[1].MainSkill.Score != resLow.Charts[1].MainSkill.Score {
		t.Fatalf("expected raw unclamped drain in cumStaminaPaid: full-st score=%d vs clamped-st score=%d",
			res.Charts[1].MainSkill.Score, resLow.Charts[1].MainSkill.Score)
	}
}

func TestBattleClashFirstPriorityOrderTransferMultiTargetAndScoreDetailOrder(t *testing.T) {
	m := testBattleMasterBase()
	m.Targets["target-dance-2"] = openingTarget{ID: "target-dance-2", Type: 17}
	charts := []TransitionMusicChart{
		{ID: "chart-battle", Number: 1, Type: 2, Position: 1},
		{ID: "chart-battle", Number: 2, Type: 2, Position: 2},
	}
	in := testBattleBaseInput(&m, charts)
	// Make cards 1 & 2 innate Dance (0) for multi-target transfer [1, 2] from card 1.
	in.Cards[0].InnateAttribute = 0
	in.Cards[1].InnateAttribute = 0
	// Card 1: passive adds DanceUp G5; A-skill has [non-score detail 1 (AudienceUp), score detail 2 (ScoreGet)] + detail 3 (Transfer DanceUp to dance-2 = [1, 2]).
	addBattleSkill(&m, "sk-p-du", 3, 1000, openingEfficacy{
		ID: "ef-dance_up-5-target-self-20", Type: 13, Grade: 5, MaxGrade: 20, SkillTargetID: "target-self",
	})
	addBattleSkill(&m, "sk-order-and-xfer", 2, 1000,
		openingEfficacy{ID: "ef-audience_amount_increase-4-target-self-20", Type: 21, Grade: 4, MaxGrade: 10, SkillTargetID: "target-self"},
		openingEfficacy{ID: "ef-score_get-1000-chart_dependence", Type: 1},
		openingEfficacy{ID: "ef-strength_effect_assignment-dance_up-target-dance-2", Type: 52, SkillTargetID: "target-dance-2"},
	)
	// Card 6 has A-skill ON COOLDOWN (CT=10): when ClashFirstCardIndex=1, card 6 gets OpponentActivation(6); when ClashFirstCardIndex=6, card 6 gets Other(0) and card 1 wins!
	addBattleSkill(&m, "sk-cd-a", 2, 1000, openingEfficacy{ID: "ef-score_get-1000-chart_dependence", Type: 1})
	in.Cards[0].Skills = []ProvidedInitialLiveSkill{
		{SkillID: "sk-order-and-xfer", SkillLevel: 1, Status: OpeningSkillStatus{SkillIndex: 1}},
		{SkillID: "sk-p-du", SkillLevel: 1, Status: OpeningSkillStatus{SkillIndex: 3}},
	}
	in.Cards[5].Skills = []ProvidedInitialLiveSkill{
		{SkillID: "sk-cd-a", SkillLevel: 1, Status: OpeningSkillStatus{SkillIndex: 1, CoolTime: 10}},
	}
	// Card 2 has Status 10 (ComboContinuation) on chart 2 mutual-fail -> MainComboBreak must be false!
	addBattleSkill(&m, "sk-combo-prot", 3, 1000, openingEfficacy{
		ID: "ef-combo_continuation-target-self-20", Type: 12, SkillTargetID: "target-self",
	})
	in.Cards[1].Skills = []ProvidedInitialLiveSkill{{SkillID: "sk-combo-prot", SkillLevel: 1, Status: OpeningSkillStatus{SkillIndex: 3}}}

	tr, f := true, false
	first1, first6 := int32(1), int32(6)
	in.Decisions[1] = BattleChartDecision{
		ClashFirstCardIndex: &first1,
		SoloChartDecision:   SoloChartDecision{ChartNumber: 1, Main: &SoloSkillDecision{Fired: &tr, Critical: &f, DrawPermil: 1000}},
	}
	res1, err := SimulateBattleLive(in, m)
	if err != nil {
		t.Fatalf("SimulateBattleLive first=1 failed: %v", err)
	}
	// 1. ClashFirstCardIndex=1 -> card 6 gets OpponentActivation(6) even though on CT=10!
	if len(res1.Charts[0].Failures) != 1 || res1.Charts[0].Failures[0].Type != BattleFailureOpponentActivation {
		t.Fatalf("expected OpponentActivation(6) for card 6 when card 1 goes first, got %+v", res1.Charts[0].Failures)
	}
	// 2. Score detail (index 2) executed BEFORE non-score details (index 1, 3)!
	gotOrder := []int32{
		res1.Charts[0].MainSkill.Details[0].EfficacyIndex,
		res1.Charts[0].MainSkill.Details[1].EfficacyIndex,
		res1.Charts[0].MainSkill.Details[2].EfficacyIndex,
	}
	if !slices.Equal(gotOrder, []int32{2, 1, 3}) {
		t.Fatalf("expected score-first detail order [2 1 3], got %v", gotOrder)
	}
	// 3. Multi-target transfer [1, 2] assigned DanceUp G5 to BOTH card 2 AND re-sourced card 1!
	var c1DU, c2DU bool
	for _, e := range res1.Charts[0].Cards[0].Effects {
		if e.StatusType == 1 && e.Grade == 5 && len(e.StatusReasons) == 1 && e.StatusReasons[0] == (OpeningStatusReason{CardIndex: 1, SkillIndex: 1}) {
			c1DU = true
		}
	}
	for _, e := range res1.Charts[0].Cards[1].Effects {
		if e.StatusType == 1 && e.Grade == 5 && len(e.StatusReasons) == 1 && e.StatusReasons[0] == (OpeningStatusReason{CardIndex: 1, SkillIndex: 1}) {
			c2DU = true
		}
	}
	if !c1DU || !c2DU {
		t.Fatalf("expected multi-target transfer to assign DanceUp G5 to both c1 and c2: c1=%v c2=%v", c1DU, c2DU)
	}
	// 4. Chart 2 mutual-fail with Status 10 on Team 1 lane slot 2 -> MainComboBreak == false!
	if res1.Charts[1].MainComboBreak {
		t.Fatalf("expected MainComboBreak=false when Team 1 lane slot has Status 10")
	}

	// 5. ClashFirstCardIndex=6 -> card 6 tries first, fails with Other(0) (InCoolTime), falls back to card 1!
	in.Decisions[1] = BattleChartDecision{
		ClashFirstCardIndex: &first6,
		SoloChartDecision:   SoloChartDecision{ChartNumber: 1, Main: &SoloSkillDecision{Fired: &tr, Critical: &f, DrawPermil: 1000}},
	}
	res6, err := SimulateBattleLive(in, m)
	if err != nil {
		t.Fatalf("SimulateBattleLive first=6 failed: %v", err)
	}
	if res6.Charts[0].MainSkill == nil || res6.Charts[0].MainSkill.CardIndex != 1 {
		t.Fatalf("expected fallback winner card 1 when card 6 fails first, got %+v", res6.Charts[0].MainSkill)
	}
	if len(res6.Charts[0].Failures) != 1 || res6.Charts[0].Failures[0].CardIndex != 6 || res6.Charts[0].Failures[0].Type != BattleFailureOther {
		t.Fatalf("expected Other(0) failure for card 6 trying first on CT, got %+v", res6.Charts[0].Failures)
	}
}

func TestBattleExactClashPowerPreMainTimingAndStage1Disqualifiers(t *testing.T) {
	// 1. Verify exact 5%-stepped piecewise battleClashStaminaPermil breakpoints [300..1000].
	cases := [][3]Integer{
		{0, 1000, 300},
		{1, 1000, 300},     // b=1 -> 300
		{50, 1000, 300},    // 5% -> b=1 -> 300
		{51, 1000, 350},    // >5% -> b=2 -> 350
		{250, 1000, 500},   // 25% -> b=5 -> 500
		{450, 1000, 700},   // 45% -> b=9 -> 700
		{451, 1000, 750},   // >45% -> b=10 -> 750
		{500, 1000, 750},   // 50% -> b=10 -> 750
		{501, 1000, 775},   // >50% -> b=11 -> 775
		{950, 1000, 975},   // 95% -> b=19 -> 975
		{951, 1000, 1000},  // >95% -> b=20 -> 1000
		{1000, 1000, 1000}, // 100% -> b=20 -> 1000
	}
	for _, tc := range cases {
		if got := battleClashStaminaPermil(tc[0], tc[1]); got != tc[2] {
			t.Fatalf("battleClashStaminaPermil(%d, %d) = %d, want %d", tc[0], tc[1], got, tc[2])
		}
	}

	// 2. Verify clash power is snapshotted AFTER wakeHeldForChart and BEFORE pre_main passives,
	//    and uses Status 13 Value2 (floor(37.5 * g)).
	m := testBattleMasterBase()
	charts := []TransitionMusicChart{
		{ID: "chart-battle", Number: 1, Type: 2, Position: 1},
		{ID: "chart-battle", Number: 2, Type: 2, Position: 2},
	}
	in := testBattleBaseInput(&m, charts)
	// Card 1 starts with Vocal 10000 (st=100% -> 1000 -> pwr=10_000_000).
	// Card 6 starts with Vocal 9000 (st=100% -> 1000 -> pwr=9_000_000), AND has a pre_main passive adding VocalUp G10 (+50% -> 13500)!
	// Because clash power is snapshotted BEFORE pre_main passives, Card 1 MUST still win clash autonomously!
	in.Cards[0].Vocal = 10000
	in.Cards[5].Vocal = 9000
	addBattleSkill(&m, "sk-a", 2, 1000, openingEfficacy{ID: "ef-score_get-1000-chart_dependence", Type: 1})
	addBattleSkill(&m, "sk-pre-vup", 3, 1000, openingEfficacy{
		ID: "ef-vocal_up-10-target-self-10", Type: 14, Grade: 10, MaxGrade: 20, SkillTargetID: "target-self",
	})
	in.Cards[0].Skills = []ProvidedInitialLiveSkill{{SkillID: "sk-a", SkillLevel: 1, Status: OpeningSkillStatus{SkillIndex: 1}}}
	in.Cards[5].Skills = []ProvidedInitialLiveSkill{
		{SkillID: "sk-a", SkillLevel: 1, Status: OpeningSkillStatus{SkillIndex: 1}},
		{SkillID: "sk-pre-vup", SkillLevel: 1, Status: OpeningSkillStatus{SkillIndex: 3}},
	}
	// Chart 2 (pos 2): Card 2 has A-skill ON COOLDOWN (type=0) with HIGHER stat 20000; Card 7 has NO A-skill (NotHaveSkill=4) with LOWER stat 10000.
	// Stage 1 hard disqualifiers (4/5) MUST precede type=0 in Failures!
	in.Cards[1].Vocal = 20000
	in.Cards[6].Vocal = 10000
	in.Cards[1].Skills = []ProvidedInitialLiveSkill{{SkillID: "sk-a", SkillLevel: 1, Status: OpeningSkillStatus{SkillIndex: 1, CoolTime: 10}}}
	in.Cards[6].Skills = nil

	res, err := SimulateBattleLive(in, m)
	if err != nil {
		t.Fatalf("SimulateBattleLive failed: %v", err)
	}
	if res.Charts[0].MainSkill == nil || res.Charts[0].MainSkill.CardIndex != 1 {
		t.Fatalf("expected Card 1 to win clash via pre-pre_main snapshot (10M > 9M before card 6 pre_main buff), got %+v", res.Charts[0].MainSkill)
	}
	if len(res.Charts[1].Failures) != 2 || res.Charts[1].Failures[0].CardIndex != 7 || res.Charts[1].Failures[0].Type != BattleFailureNotHaveSkill || res.Charts[1].Failures[1].CardIndex != 2 || res.Charts[1].Failures[1].Type != BattleFailureOther {
		t.Fatalf("expected Stage-1 NotHaveSkill(4) for card 7 before Other(0) for card 2, got %+v", res.Charts[1].Failures)
	}
}

func TestBattleCoreFanIntegerPermilleAndFanEngageFallback(t *testing.T) {
	// Pin ClientCoreFanRatePermille truncation on synthetic fan counts:
	// (1500, 275, 125) -> floor((275 + 2*125)*500 / 1900) = 138‰.
	perm, err := ClientCoreFanRatePermille(1500, 275, 125)
	if err != nil || perm != 138 {
		t.Fatalf("ClientCoreFanRatePermille(1500,275,125) = (%d, %v), want (138, nil)", perm, err)
	}
	if got := coreFanEffectiveRate(4000, perm, 1000); got != 4137 {
		t.Fatalf("coreFanEffectiveRate(4000, 138, 1000) = %d, want 4137", got)
	}
	if got := coreFanEffectiveRate(5000, perm, 1000); got != 5171 {
		t.Fatalf("coreFanEffectiveRate(5000, 138, 1000) = %d, want 5171", got)
	}

	// Verify Battle eff 5 uses card fans when provided, falls back to FanEngagePermil[team] when 0 fans,
	// and stays nominal when both card fans and FanEngagePermil are 0.
	m := testBattleMasterBase()
	charts := []TransitionMusicChart{{ID: "chart-battle", Number: 1, Type: 2, Position: 1}}
	addBattleSkill(&m, "sk-eff5", 2, 1000, openingEfficacy{ID: "ef-score_get_by_more_fan_engage-4000-chart_dependence", Type: 5})

	runWith := func(l, mid, h, teamPerm Integer) Integer {
		in := testBattleBaseInput(&m, charts)
		in.Cards[5].Skills = []ProvidedInitialLiveSkill{{SkillID: "sk-eff5", SkillLevel: 1, Status: OpeningSkillStatus{SkillIndex: 1}}}
		in.Cards[5].LightFans, in.Cards[5].MiddleFans, in.Cards[5].HeavyFans = l, mid, h
		in.FanEngagePermil[1] = teamPerm
		w6 := int32(6)
		tr, f := true, false
		in.Decisions[1] = BattleChartDecision{ClashWinnerCardIndex: &w6, SoloChartDecision: SoloChartDecision{ChartNumber: 1, Main: &SoloSkillDecision{Fired: &tr, Critical: &f, DrawPermil: 1000}}}
		res, err := SimulateBattleLive(in, m)
		if err != nil {
			t.Fatalf("SimulateBattleLive failed: %v", err)
		}
		return res.Charts[0].MainSkill.Score
	}

	scNominal := runWith(0, 0, 0, 0)
	scFromFans := runWith(1500, 275, 125, 0)
	scFromTeamPerm := runWith(0, 0, 0, 138)
	if scFromFans != scFromTeamPerm {
		t.Fatalf("expected identical score from (1500,275,125) fans (%d) and FanEngagePermil=138 (%d)", scFromFans, scFromTeamPerm)
	}
	if scFromFans <= scNominal {
		t.Fatalf("expected 138‰ eff 5 score (%d) > nominal 0-fan score (%d)", scFromFans, scNominal)
	}
}

func TestBattleCoreFanScoreUsesOnlyTheActingCard(t *testing.T) {
	master := testBattleMasterBase()
	charts := []TransitionMusicChart{
		{ID: "chart-battle", Number: 1, Type: 2, Position: 1},
		{ID: "chart-battle", Number: 2, Type: 2, Position: 2},
	}
	addBattleSkill(&master, "sk-fan", 2, 1000, openingEfficacy{ID: "ef-score_get_by_more_fan_engage-4600-chart_dependence", Type: 5})
	score := func(heavyAt6, heavyAt7 Integer) [2]Integer {
		in := testBattleBaseInput(&master, charts)
		active, critical := true, false
		for i, heavy := range []Integer{heavyAt6, heavyAt7} {
			card := &in.Cards[5+i]
			card.LightFans, card.HeavyFans = 100-heavy, heavy
			card.Skills = []ProvidedInitialLiveSkill{{SkillID: "sk-fan", SkillLevel: 1, Status: OpeningSkillStatus{SkillIndex: 1}}}
			in.Decisions[int64(i+1)] = BattleChartDecision{ClashWinnerCardIndex: &card.CardIndex,
				SoloChartDecision: SoloChartDecision{Main: &SoloSkillDecision{Fired: &active, Critical: &critical, DrawPermil: 1000}}}
		}
		result, err := SimulateBattleLive(in, master)
		if err != nil {
			t.Fatal(err)
		}
		return [2]Integer{result.Charts[0].MainSkill.Score, result.Charts[1].MainSkill.Score}
	}
	base := score(0, 0)
	first := score(73, 0)
	second := score(0, 73)
	if first[0] <= base[0] || first[1] != base[1] || second[1] <= base[1] || second[0] != base[0] {
		t.Fatalf("altering one card's fans changed the wrong score: base %v, first %v, second %v", base, first, second)
	}
}

func TestD2_1Eff108And109FailClosedUnsupportedInSoloAndBattle(t *testing.T) {
	cases := []struct {
		name    string
		skillID string
		catType Integer
		eff     openingEfficacy
	}{
		{
			name:    "eff108_weakness_effect_reflection",
			skillID: "syn-sk-eff108",
			catType: 3,
			eff: openingEfficacy{
				ID:            "ef-weakness_effect_reflection-1-target-self-30",
				Type:          108,
				Grade:         1,
				MaxGrade:      1,
				SkillTargetID: "target-self",
				Description:   "自身に低下効果反射[30ビート]",
			},
		},
		{
			name:    "eff109_beat_boost",
			skillID: "syn-sk-eff109",
			catType: 2,
			eff: openingEfficacy{
				ID:            "ef-beat_boost-10-target-all-31",
				Type:          109,
				Grade:         10,
				MaxGrade:      20,
				SkillTargetID: "target-all",
				Description:   "全員に10段階ビートブースト効果[31ビート]",
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			m := testBattleMasterBase()
			charts := []TransitionMusicChart{{ID: "chart-battle", Number: 1, Type: 2, Position: 1}}
			addBattleSkill(&m, tc.skillID, tc.catType, 1000, tc.eff)
			sk := m.Skills[tc.skillID]
			sk.Levels[0].Level = 4
			m.Skills[tc.skillID] = sk

			// 1. EvaluateSoloLive must fail closed with IsUnsupportedRule(err) == true
			inB := testBattleBaseInput(&m, charts)
			var soloCards [5]SoloCardInput
			copy(soloCards[:], inB.Cards[:5])
			soloCards[0].Skills = []ProvidedInitialLiveSkill{{
				SkillID: tc.skillID, SkillLevel: 4, Status: OpeningSkillStatus{SkillIndex: 1},
			}}
			if _, err := EvaluateSoloLive(SoloLiveInput{
				QuestID: "q-test", TotalAudience: 10000, BeatRatePermille: 100, Cards: soloCards,
			}, m); err == nil || !IsUnsupportedRule(err) {
				t.Fatalf("EvaluateSoloLive(%s): got err=%v (IsUnsupportedRule=%v), want unsupported rule error", tc.skillID, err, IsUnsupportedRule(err))
			}

			// 2. SimulateBattleLive must fail closed with IsUnsupportedRule(err) == true
			inB.Cards[0].Skills = []ProvidedInitialLiveSkill{{
				SkillID: tc.skillID, SkillLevel: 4, Status: OpeningSkillStatus{SkillIndex: 1},
			}}
			if _, err := SimulateBattleLive(inB, m); err == nil || !IsUnsupportedRule(err) {
				t.Fatalf("SimulateBattleLive(%s): got err=%v (IsUnsupportedRule=%v), want unsupported rule error", tc.skillID, err, IsUnsupportedRule(err))
			}
		})
	}
}
