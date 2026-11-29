package engine

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestRegressionSoloQuestLiveBonus(t *testing.T) {
	t.Run("beat_and_asp_pre_main_with_limit_and_ct", func(t *testing.T) {
		m := testSoloMasterBase()
		m.MusicCharts["chart-test"] = []TransitionMusicChart{
			{ID: "chart-test", Number: 1, Type: 1},
			{ID: "chart-test", Number: 2, Type: 2, Position: 1},
			{ID: "chart-test", Number: 3, Type: 1},
		}
		q := m.Quests["q-test"]
		q.LiveBonusGroupID = "lb-group-solo"
		m.Quests[q.ID] = q

		addSoloSkill(&m, "syn-a-score", 2, 1000, openingEfficacy{ID: "ef-score_get-1000-chart_dependence", Type: 1})
		addSoloSkill(&m, "syn-lb-open", 3, 1000, openingEfficacy{
			ID: "ef-vocal_up-2-target-all-20", Type: 14, Grade: 2, MaxGrade: 20, SkillTargetID: "target-all",
		})
		sk1 := m.Skills["syn-lb-open"]
		sk1.Levels[0].LimitCount = 0
		sk1.Levels[0].TriggerID = "tg-live_start"
		m.Skills[sk1.ID] = sk1
		m.Triggers["tg-live_start"] = PlainSkillDetailTrigger{ID: "tg-live_start", Type: 2}

		addSoloSkill(&m, "syn-lb-limited", 3, 1000, openingEfficacy{
			ID: "ef-dance_up-2-target-center-20", Type: 13, Grade: 2, MaxGrade: 20, SkillTargetID: "target-center",
		})
		sk2 := m.Skills["syn-lb-limited"]
		sk2.Levels[0].LimitCount = 1
		sk2.Levels[0].CoolTime = 1
		sk2.Levels[0].TriggerID = ""
		m.Skills[sk2.ID] = sk2

		m.LiveBonusGroups = map[string][]string{"lb-group-solo": {"lb-open", "lb-limited"}}
		m.LiveBonuses = map[string]LiveBonusRow{
			"lb-open":    {ID: "lb-open", LiveAbilityID: "lba-open", LiveAbilityLevel: 1},
			"lb-limited": {ID: "lb-limited", LiveAbilityID: "lba-limited", LiveAbilityLevel: 1},
		}
		m.LiveAbilities = map[string]LiveAbilityRow{
			"lba-open":    {ID: "lba-open", Levels: []LiveAbilityLevelRow{{Level: 1, Type: 13, SkillID: "syn-lb-open"}}},
			"lba-limited": {ID: "lba-limited", Levels: []LiveAbilityLevelRow{{Level: 1, Type: 13, SkillID: "syn-lb-limited"}}},
		}

		in := testSoloBaseInput(1000, 50)
		in.Cards[0].Skills = []ProvidedInitialLiveSkill{{SkillID: "syn-a-score", SkillLevel: 1, Status: OpeningSkillStatus{SkillIndex: 1}}}
		res, err := EvaluateSoloLive(in, m)
		if err != nil {
			t.Fatalf("EvaluateSoloLive failed: %v", err)
		}
		// Chart 1 (Beat): both LiveBonuses execute in pre_main with CardIndex=999, SkillIndex=3001/3002; Vocal boosted +10%.
		if len(res.Charts[0].Passives) != 2 {
			t.Fatalf("expected 2 LiveBonus passives on chart 1, got %+v", res.Charts[0].Passives)
		}
		for i, p := range res.Charts[0].Passives {
			if p.CardIndex != 999 || p.SkillIndex != int32(3001+i) || p.Phase != "pre_main" {
				t.Fatalf("unexpected LiveBonus event %d identity/phase: %+v", i, p)
			}
		}
		if res.Charts[0].Cards[0].Vocal != 110000 {
			t.Fatalf("expected VocalUp G2 from LiveBonus -> 110000, got %d", res.Charts[0].Cards[0].Vocal)
		}
		// syn-lb-limited had LimitCount=1 so it must NOT fire again on charts 2 or 3.
		for ci := 1; ci <= 2; ci++ {
			if len(res.Charts[ci].Passives) != 0 {
				t.Fatalf("expected exhausted LiveBonus not to re-fire on chart %d, got %+v", ci+1, res.Charts[ci].Passives)
			}
		}
	})

	t.Run("asp_first_chart_live_start", func(t *testing.T) {
		m := testSoloMasterBase()
		m.MusicCharts["chart-test"] = []TransitionMusicChart{
			{ID: "chart-test", Number: 1, Type: 2, Position: 1},
		}
		q := m.Quests["q-test"]
		q.LiveBonusGroupID = "lb-group-asp"
		m.Quests[q.ID] = q
		addSoloSkill(&m, "syn-a-score", 2, 1000, openingEfficacy{ID: "ef-score_get-1000-chart_dependence", Type: 1})
		addSoloSkill(&m, "syn-lb-open", 3, 1000, openingEfficacy{
			ID: "ef-vocal_up-2-target-all-20", Type: 14, Grade: 2, MaxGrade: 20, SkillTargetID: "target-all",
		})
		sk1 := m.Skills["syn-lb-open"]
		sk1.Levels[0].TriggerID = "tg-live_start"
		m.Skills[sk1.ID] = sk1
		m.Triggers["tg-live_start"] = PlainSkillDetailTrigger{ID: "tg-live_start", Type: 2}
		m.LiveBonusGroups = map[string][]string{"lb-group-asp": {"lb-open"}}
		m.LiveBonuses = map[string]LiveBonusRow{"lb-open": {ID: "lb-open", LiveAbilityID: "lba-open", LiveAbilityLevel: 1}}
		m.LiveAbilities = map[string]LiveAbilityRow{"lba-open": {ID: "lba-open", Levels: []LiveAbilityLevelRow{{Level: 1, Type: 13, SkillID: "syn-lb-open"}}}}

		in := testSoloBaseInput(1000, 50)
		in.Cards[0].Skills = []ProvidedInitialLiveSkill{{SkillID: "syn-a-score", SkillLevel: 1, Status: OpeningSkillStatus{SkillIndex: 1}}}
		res, err := EvaluateSoloLive(in, m)
		if err != nil {
			t.Fatalf("EvaluateSoloLive failed: %v", err)
		}
		if len(res.Charts[0].Passives) != 1 || res.Charts[0].Passives[0].CardIndex != 999 || res.Charts[0].Cards[0].Vocal != 110000 {
			t.Fatalf("expected LiveBonus tg-live_start on first A/SP chart, got passives=%+v vocal=%d", res.Charts[0].Passives, res.Charts[0].Cards[0].Vocal)
		}
	})

	t.Run("missing_live_bonus_group_fails_closed", func(t *testing.T) {
		m := testSoloMasterBase()
		q := m.Quests["q-test"]
		q.LiveBonusGroupID = "lb-missing"
		m.Quests[q.ID] = q
		if _, err := EvaluateSoloLive(testSoloBaseInput(1000, 50), m); err == nil {
			t.Fatal("expected error for missing LiveBonusGroup definition")
		}
	})

	t.Run("non_skill_live_bonus_fails_closed_unsupported", func(t *testing.T) {
		m := testSoloMasterBase()
		q := m.Quests["q-test"]
		q.LiveBonusGroupID = "lb-nonskill"
		m.Quests[q.ID] = q
		m.LiveBonusGroups = map[string][]string{"lb-nonskill": {"lb-acc"}}
		m.LiveBonuses = map[string]LiveBonusRow{"lb-acc": {ID: "lb-acc", LiveAbilityID: "lba-acc", LiveAbilityLevel: 1}}
		m.LiveAbilities = map[string]LiveAbilityRow{"lba-acc": {ID: "lba-acc", Levels: []LiveAbilityLevelRow{{Level: 1, Type: 25, Value: 60}}}}
		if _, err := EvaluateSoloLive(testSoloBaseInput(1000, 50), m); err == nil || !strings.Contains(strings.ToLower(err.Error()), "unsupported") {
			t.Fatalf("expected unsupported error for non-skill LiveAbility, got %v", err)
		}
	})
}

func TestRegressionPhotoAbility27To30PropagationAndBounds(t *testing.T) {
	t.Run("retained_in_BuildSoloCardInputs_and_applied_at_runtime", func(t *testing.T) {
		m := testSoloMasterBase()
		m.MusicCharts["chart-test"] = []TransitionMusicChart{
			{ID: "chart-test", Number: 1, Type: 1},
			{ID: "chart-test", Number: 2, Type: 1},
		}
		attrs := DeckAttributes{}
		for i := 1; i <= 5; i++ {
			attrs.Cards = append(attrs.Cards, DeckCardAttributes{
				Position: int64(i), CardID: "syn-card",
				Parameters: ParameterValues{Vocal: 100000, Dance: 100000, Visual: 100000, Stamina: 10000, Mental: 500, Technique: 500},
			})
		}
		defs := map[string]CardDefinition{"syn-card": {ID: "syn-card", CharacterID: "syn-char", Type: 1, VocalRatioPermille: 1000}}
		base, err := BuildSoloCardInputs(attrs, [5][]ProvidedInitialLiveSkill{}, m, defs, [5]Integer{})
		if err != nil {
			t.Fatal(err)
		}

		p1 := int64(1)
		p2 := int64(2)
		attrs.NonParameterEffects = []NonParameterEffect{
			// Card 2 (caster) has AffectGrade +2 (type 29) and AffectCount +4 (type 30) on VocalUp (status 2).
			{SourceKind: "photo", SourceID: "pab-aff-val", EffectType: 29, Value: 2, SourcePosition: &p2, TargetPositions: []int64{2}, StatusEffectType: 2, ConditionSatisfied: true},
			{SourceKind: "photo", SourceID: "pab-aff-cnt", EffectType: 30, Value: 4, SourcePosition: &p2, TargetPositions: []int64{2}, StatusEffectType: 2, ConditionSatisfied: true},
			// Card 1 (recipient) has ReceivedGrade +1 (type 27) and ReceivedCount +3 (type 28) on VocalUp (status 2).
			{SourceKind: "photo", SourceID: "pab-rec-val", EffectType: 27, Value: 1, SourcePosition: &p1, TargetPositions: []int64{1}, StatusEffectType: 2, ConditionSatisfied: true},
			{SourceKind: "photo", SourceID: "pab-rec-cnt", EffectType: 28, Value: 3, SourcePosition: &p1, TargetPositions: []int64{1}, StatusEffectType: 2, ConditionSatisfied: true},
			// Unsatisfied condition must be ignored without changing Card 1/2.
			{SourceKind: "photo", SourceID: "pab-unsat", EffectType: 27, Value: 5, SourcePosition: &p1, TargetPositions: []int64{1}, StatusEffectType: 1, ConditionSatisfied: false},
		}
		withMod, err := BuildSoloCardInputs(attrs, [5][]ProvidedInitialLiveSkill{}, m, defs, [5]Integer{})
		if err != nil {
			t.Fatalf("BuildSoloCardInputs failed for valid 27..30: %v", err)
		}
		if reflect.DeepEqual(base, withMod) {
			t.Fatal("PhotoAbility 27..30 dropped from SoloCardInput")
		}

		// Card 2 casts VocalUp G2 (len 10) on target-center (Card 1) + Card 3 also casts VocalUp G2 (len 10, no photo bonus).
		// Expect Card 1 contributions:
		// 1) From Card 2: grade 2 + 2(aff) + 1(rec) = 5, duration 10 + 4(aff) + 3(rec) = 17 (end ch1 -> 16)
		// 2) From Card 3: grade 2 + 0(aff) + 1(rec) = 3, duration 10 + 0(aff) + 3(rec) = 13 (end ch1 -> 12)
		// Aggregate Grade = 8 <= MaxGrade 20; if another buff pushes total >= 20, clamped cleanly at MaxGrade 20!
		addSoloSkill(&m, "syn-grant-vu", 3, 1000, openingEfficacy{
			ID: "ef-vocal_up-2-target-center-10", Type: 14, Description: "ボーカル上昇[10ビート]", Grade: 2, MaxGrade: 20, SkillTargetID: "target-center",
		})
		g := m.Skills["syn-grant-vu"]
		g.Levels[0].LimitCount = 1
		m.Skills[g.ID] = g
		withMod[1].Skills = []ProvidedInitialLiveSkill{{SkillID: "syn-grant-vu", SkillLevel: 1, Status: OpeningSkillStatus{SkillIndex: 3, RemainCount: 1}}}
		withMod[2].Skills = []ProvidedInitialLiveSkill{{SkillID: "syn-grant-vu", SkillLevel: 1, Status: OpeningSkillStatus{SkillIndex: 3, RemainCount: 1}}}

		in := testSoloBaseInput(1000, 50)
		in.Cards = withMod
		res, err := EvaluateSoloLive(in, m)
		if err != nil {
			t.Fatalf("EvaluateSoloLive failed: %v", err)
		}
		if len(res.Charts[0].Cards[0].Effects) != 1 {
			t.Fatalf("expected 1 aggregated VocalUp effect on card 1, got %+v", res.Charts[0].Cards[0].Effects)
		}
		eff := res.Charts[0].Cards[0].Effects[0]
		if eff.Grade != 8 || eff.RemainingCharts != 16 {
			t.Fatalf("expected stacked PhotoAbility 27..30 grade=8 remaining=16 (independent durations), got %+v", eff)
		}

		// Verify independent expiry & MaxGrade cap: after short 13-beat contribution expires at chart 14+,
		// only the 17-beat contribution remains cleanly; and pushing over MaxGrade clamps at 20.
		mCap := testSoloMasterBase()
		var ch20 []TransitionMusicChart
		for i := Integer(1); i <= 15; i++ {
			ch20 = append(ch20, TransitionMusicChart{ID: "chart-test", Number: i, Type: 1})
		}
		mCap.MusicCharts["chart-test"] = ch20
		addSoloSkill(&mCap, "syn-vu-short", 3, 1000, openingEfficacy{
			ID: "ef-vocal_up-18-target-center-2", Type: 14, Description: "ボーカル上昇[2ビート]", Grade: 18, MaxGrade: 20, SkillTargetID: "target-center",
		})
		addSoloSkill(&mCap, "syn-vu-long", 3, 1000, openingEfficacy{
			ID: "ef-vocal_up-5-target-center-5", Type: 14, Description: "ボーカル上昇[5ビート]", Grade: 5, MaxGrade: 20, SkillTargetID: "target-center",
		})
		for _, sid := range []string{"syn-vu-short", "syn-vu-long"} {
			s := mCap.Skills[sid]
			s.Levels[0].LimitCount = 1
			mCap.Skills[sid] = s
		}
		inCap := testSoloBaseInput(1000, 50)
		inCap.Cards[0].StrengthModifiers = []StrengthEffectModifier{
			{EffectType: 27, StatusEffectType: 2, Value: 1}, // rec grade +1 -> 18+1=19 + 5+1=6 = 25 -> clamp 20!
			{EffectType: 28, StatusEffectType: 2, Value: 1}, // rec count +1 -> short=3(ticked->2), long=6(ticked->5)
		}
		inCap.Cards[1].Skills = []ProvidedInitialLiveSkill{{SkillID: "syn-vu-short", SkillLevel: 1, Status: OpeningSkillStatus{SkillIndex: 3, RemainCount: 1}}}
		inCap.Cards[2].Skills = []ProvidedInitialLiveSkill{{SkillID: "syn-vu-long", SkillLevel: 1, Status: OpeningSkillStatus{SkillIndex: 3, RemainCount: 1}}}
		resCap, err := EvaluateSoloLive(inCap, mCap)
		if err != nil {
			t.Fatalf("EvaluateSoloLive cap test failed: %v", err)
		}
		if e0 := resCap.Charts[0].Cards[0].Effects[0]; e0.Grade != 20 || e0.RemainingCharts != 2 {
			t.Fatalf("expected MaxGrade cap=20 and first-entry remain=2 after ch1, got %+v", e0)
		}
		// After chart 3 ticks, short entry (3 charts) has expired, leaving ONLY long entry (grade=6, remaining=3)!
		if e3 := resCap.Charts[3].Cards[0].Effects[0]; e3.Grade != 6 || e3.RemainingCharts != 2 {
			t.Fatalf("expected independent expiry leaving grade=6 remain=2 at ch4, got %+v", e3)
		}
	})

	t.Run("unsupported_non_self_or_999_duration_fail_closed", func(t *testing.T) {
		m := testSoloMasterBase()
		attrs := DeckAttributes{}
		for i := 1; i <= 5; i++ {
			attrs.Cards = append(attrs.Cards, DeckCardAttributes{Position: int64(i), CardID: "syn-card", Parameters: ParameterValues{Vocal: 100000, Stamina: 10000}})
		}
		defs := map[string]CardDefinition{"syn-card": {ID: "syn-card", Type: 1, VocalRatioPermille: 1000}}
		p1 := int64(1)
		attrs.NonParameterEffects = []NonParameterEffect{
			{SourceKind: "photo", SourceID: "pab-cross", EffectType: 27, Value: 1, SourcePosition: &p1, TargetPositions: []int64{1, 2}, StatusEffectType: 2, ConditionSatisfied: true},
		}
		if _, err := BuildSoloCardInputs(attrs, [5][]ProvidedInitialLiveSkill{}, m, defs, [5]Integer{}); err == nil {
			t.Fatal("expected unsupported error for non-self PhotoAbility 27..30 target")
		}

		// Also fail closed on PhotoAbility 28/30 extending permanent/999-beat status effect.
		m3 := testSoloMasterBase()
		m3.MusicCharts["chart-test"] = []TransitionMusicChart{{ID: "chart-test", Number: 1, Type: 1}}
		addSoloSkill(&m3, "syn-perm-vu", 3, 1000, openingEfficacy{
			ID: "ef-vocal_up-2-target-self", Type: 14, Grade: 2, MaxGrade: 20, SkillTargetID: "target-self",
		})
		in3 := testSoloBaseInput(1000, 50)
		in3.Cards[0].Skills = []ProvidedInitialLiveSkill{{SkillID: "syn-perm-vu", SkillLevel: 1, Status: OpeningSkillStatus{SkillIndex: 3, RemainCount: 1}}}
		in3.Cards[0].StrengthModifiers = []StrengthEffectModifier{{EffectType: 28, StatusEffectType: 2, Value: 3}}
		if _, err := EvaluateSoloLive(in3, m3); err == nil || !strings.Contains(strings.ToLower(err.Error()), "unsupported") {
			t.Fatalf("expected unsupported error for PhotoAbility 28 on 999 duration, got %v", err)
		}

		// Also fail closed on battle status 1008 cap interaction with PhotoAbility 27/29.
		bm := testBattleMasterBase()
		bin := testBattleBaseInput(&bm, []TransitionMusicChart{{ID: "chart-battle", Number: 1, Type: 1}})
		addBattleSkill(&bm, "syn-cap1008", 3, 1000, openingEfficacy{
			ID: "ef-applied_strength_effect_cap-5-target-opponent_center-5", Type: 71, Description: "上限[5ビート]", Grade: 5, MaxGrade: 20, SkillTargetID: "target-opponent_center",
		})
		addBattleSkill(&bm, "syn-vu-self", 3, 1000, openingEfficacy{
			ID: "ef-vocal_up-2-target-self-5", Type: 14, Description: "上昇[5ビート]", Grade: 2, MaxGrade: 20, SkillTargetID: "target-self",
		})
		bin.Cards[5].Mental = 2000 // opponent applies 1008 first
		bin.Cards[5].Skills = []ProvidedInitialLiveSkill{{SkillID: "syn-cap1008", SkillLevel: 1, Status: OpeningSkillStatus{SkillIndex: 3}}}
		bin.Cards[0].Mental = 100
		bin.Cards[0].StrengthModifiers = []StrengthEffectModifier{{EffectType: 27, StatusEffectType: 2, Value: 1}}
		bin.Cards[0].Skills = []ProvidedInitialLiveSkill{{SkillID: "syn-vu-self", SkillLevel: 1, Status: OpeningSkillStatus{SkillIndex: 3}}}
		if _, err := SimulateBattleLive(bin, bm); err == nil || !strings.Contains(strings.ToLower(err.Error()), "unsupported") {
			t.Fatalf("expected unsupported error for PhotoAbility 27 with status 1008 cap, got %v", err)
		}

		// Also fail closed on AudienceAmountUp (effectType 24) in BuildSoloCardInputs.
		attrs24 := DeckAttributes{}
		for i := 1; i <= 5; i++ {
			attrs24.Cards = append(attrs24.Cards, DeckCardAttributes{Position: int64(i), CardID: "syn-card", Parameters: ParameterValues{Vocal: 100000, Stamina: 10000}})
		}
		attrs24.NonParameterEffects = []NonParameterEffect{{SourceKind: "photo", SourceID: "pab-aud24", EffectType: 24, Value: 100, TargetPositions: []int64{1}, ConditionSatisfied: true}}
		if _, err := BuildSoloCardInputs(attrs24, [5][]ProvidedInitialLiveSkill{}, m, defs, [5]Integer{}); err == nil || !strings.Contains(strings.ToLower(err.Error()), "unsupported") {
			t.Fatalf("expected unsupported error for effectType 24 AudienceAmountUp, got %v", err)
		}
	})
}

func TestRegressionAutonomousBeforeCriticalMatchesExplicitDecision(t *testing.T) {
	m := testSoloMasterBase()
	m.MusicCharts["chart-test"] = []TransitionMusicChart{
		{ID: "chart-test", Number: 1, Type: 2, Position: 1},
	}
	addSoloSkill(&m, "syn-score", 2, 1000, openingEfficacy{ID: "ef-score_get-1000-chart_dependence", Type: 1})
	addSoloSkill(&m, "syn-before-crit", 3, 1000, openingEfficacy{
		ID: "ef-vocal_up-2-target-self-20", Type: 14, Grade: 2, MaxGrade: 20, SkillTargetID: "target-self",
	})
	ps := m.Skills["syn-before-crit"]
	ps.Levels[0].TriggerID = "tg-before_critical"
	m.Skills[ps.ID] = ps
	m.Triggers["tg-before_critical"] = PlainSkillDetailTrigger{ID: "tg-before_critical", Type: 7}

	in := testSoloBaseInput(1000, 50)
	in.Cards[0].Technique = 100000
	in.Cards[0].Skills = []ProvidedInitialLiveSkill{
		{SkillID: "syn-score", SkillLevel: 1, Status: OpeningSkillStatus{SkillIndex: 1, RemainCount: 10}},
		{SkillID: "syn-before-crit", SkillLevel: 1, Status: OpeningSkillStatus{SkillIndex: 3, RemainCount: 10}},
	}
	var foundCrit bool
	for seed := int64(0); seed < 20; seed++ {
		in.RNGSeed = seed
		in.Decisions = nil
		autoRes, err := EvaluateSoloLive(in, m)
		if err != nil {
			t.Fatal(err)
		}
		if autoRes.Charts[0].MainSkill == nil || !autoRes.Charts[0].MainSkill.Critical {
			continue
		}
		foundCrit = true
		if len(autoRes.Charts[0].Passives) != 1 || autoRes.Charts[0].Passives[0].SkillID != "syn-before-crit" {
			t.Fatalf("seed=%d autonomous main critical failed to trigger before_critical passive: %+v", seed, autoRes.Charts[0].Passives)
		}
		tr := true
		in.Decisions = map[int64]SoloChartDecision{1: {Main: &SoloSkillDecision{Fired: &tr, Critical: &tr, DrawPermil: 1000}}}
		expRes, err := EvaluateSoloLive(in, m)
		if err != nil {
			t.Fatal(err)
		}
		if len(expRes.Charts[0].Passives) != len(autoRes.Charts[0].Passives) || !reflect.DeepEqual(expRes.Charts[0].Cards, autoRes.Charts[0].Cards) {
			t.Fatalf("autonomous vs explicit critical diverged: auto=%+v exp=%+v", autoRes.Charts[0].Cards[0], expRes.Charts[0].Cards[0])
		}
		break
	}
	if !foundCrit {
		t.Fatal("failed to draw critical across seeds")
	}
}

func TestRegressionMoodTriggersAndPropagation(t *testing.T) {
	moodIDs := map[Integer]string{
		1: "tg-mood_type-black_heart",
		2: "tg-mood_type-black_diamond",
		3: "tg-mood_type-black_spade",
		4: "tg-mood_type-black_club",
		5: "tg-mood_type-white_heart",
		6: "tg-mood_type-white_diamond",
		7: "tg-mood_type-white_spade",
		8: "tg-mood_type-white_club",
	}
	for mv, wantID := range moodIDs {
		matched := 0
		for _, id := range moodIDs {
			if evalMoodTrigger(id, mv) {
				matched++
				if id != wantID {
					t.Fatalf("mood %d matched wrong trigger %s", mv, id)
				}
			}
		}
		if matched != 1 {
			t.Fatalf("mood %d matched %d triggers; want 1", mv, matched)
		}
	}
	for _, id := range moodIDs {
		if evalMoodTrigger(id, 0) || evalMoodTrigger(id, 99) || evalMoodTrigger(id, -1) {
			t.Fatalf("invalid/zero mood must not match %s", id)
		}
	}

	// Verify Battle and Solo propagate MoodType cleanly, reject unknown MoodType, and don't fire on mismatch/0.
	m := testBattleMasterBase()
	in := testBattleBaseInput(&m, []TransitionMusicChart{{ID: "chart-battle", Number: 1, Type: 1}})
	addBattleSkill(&m, "syn-mood-club", 3, 1000, openingEfficacy{
		ID: "ef-vocal_up-2-target-self-20", Type: 14, Grade: 2, MaxGrade: 20, SkillTargetID: "target-self",
	})
	sk := m.Skills["syn-mood-club"]
	sk.Levels[0].TriggerID = "tg-mood_type-black_club"
	m.Skills[sk.ID] = sk
	m.Triggers[sk.Levels[0].TriggerID] = PlainSkillDetailTrigger{ID: sk.Levels[0].TriggerID, Type: 17}
	in.Cards[0].Skills = []ProvidedInitialLiveSkill{{SkillID: sk.ID, SkillLevel: 1, Status: OpeningSkillStatus{SkillIndex: 3}}}

	in.MoodType = 4 // black_club matches
	res, err := SimulateBattleLive(in, m)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Charts[0].Passives) != 1 {
		t.Fatalf("expected MoodType=4 to trigger tg-mood_type-black_club in battle, got %+v", res.Charts[0].Passives)
	}

	in.MoodType = 1 // black_heart mismatch
	resMismatch, err := SimulateBattleLive(in, m)
	if err != nil {
		t.Fatal(err)
	}
	if len(resMismatch.Charts[0].Passives) != 0 {
		t.Fatalf("expected MoodType=1 mismatch not to trigger black_club, got %+v", resMismatch.Charts[0].Passives)
	}

	in.MoodType = 99 // unknown enum must fail closed
	if _, err := SimulateBattleLive(in, m); err == nil {
		t.Fatal("expected error for unknown MoodType=99 in Battle")
	}

	// Solo propagation test as well
	sm := testSoloMasterBase()
	sm.MusicCharts["chart-test"] = []TransitionMusicChart{{ID: "chart-test", Number: 1, Type: 1}}
	sm.Skills[sk.ID] = sk
	sm.Efficacies["ef-vocal_up-2-target-self-20"] = m.Efficacies["ef-vocal_up-2-target-self-20"]
	sm.Triggers[sk.Levels[0].TriggerID] = m.Triggers[sk.Levels[0].TriggerID]
	sin := testSoloBaseInput(1000, 50)
	sin.Cards[0].Skills = []ProvidedInitialLiveSkill{{SkillID: sk.ID, SkillLevel: 1, Status: OpeningSkillStatus{SkillIndex: 3, RemainCount: 10}}}
	sin.MoodType = 4
	sres, err := EvaluateSoloLive(sin, sm)
	if err != nil || len(sres.Charts[0].Passives) != 1 {
		t.Fatalf("expected Solo MoodType=4 match to fire once, err=%v passives=%+v", err, sres.Charts[0].Passives)
	}
	sin.MoodType = 99
	if _, err := EvaluateSoloLive(sin, sm); err == nil {
		t.Fatal("expected error for unknown MoodType=99 in Solo")
	}
}

func TestRegressionFailClosedOnMissingOrUnknownRules(t *testing.T) {
	t.Run("missing_parent_or_detail_trigger", func(t *testing.T) {
		for _, where := range []string{"parent", "detail"} {
			m := testSoloMasterBase()
			m.MusicCharts["chart-test"] = []TransitionMusicChart{{ID: "chart-test", Number: 1, Type: 1}}
			addSoloSkill(&m, "syn-missing-tr", 3, 1000, openingEfficacy{
				ID: "ef-vocal_up-2-target-self-20", Type: 14, Grade: 2, MaxGrade: 20, SkillTargetID: "target-self",
			})
			sk := m.Skills["syn-missing-tr"]
			if where == "parent" {
				sk.Levels[0].TriggerID = "tg-missing-def"
			} else {
				sk.Levels[0].Details[0].TriggerID = "tg-missing-def"
			}
			m.Skills[sk.ID] = sk
			in := testSoloBaseInput(1000, 50)
			in.Cards[0].Skills = []ProvidedInitialLiveSkill{{SkillID: sk.ID, SkillLevel: 1, Status: OpeningSkillStatus{SkillIndex: 3}}}
			if _, err := EvaluateSoloLive(in, m); err == nil {
				t.Fatalf("expected compile/runtime error for missing %s trigger", where)
			}
		}
	})

	t.Run("unknown_trigger_type_and_target_type", func(t *testing.T) {
		m := testSoloMasterBase()
		m.MusicCharts["chart-test"] = []TransitionMusicChart{{ID: "chart-test", Number: 1, Type: 1}}
		addSoloSkill(&m, "syn-bad-tr-type", 3, 1000, openingEfficacy{
			ID: "ef-vocal_up-2-target-self-20", Type: 14, Grade: 2, MaxGrade: 20, SkillTargetID: "target-self",
		})
		sk := m.Skills["syn-bad-tr-type"]
		sk.Levels[0].TriggerID = "tg-unknown-999"
		m.Skills[sk.ID] = sk
		m.Triggers["tg-unknown-999"] = PlainSkillDetailTrigger{ID: "tg-unknown-999", Type: 999}
		in := testSoloBaseInput(1000, 50)
		in.Cards[0].Skills = []ProvidedInitialLiveSkill{{SkillID: sk.ID, SkillLevel: 1, Status: OpeningSkillStatus{SkillIndex: 3}}}
		if _, err := EvaluateSoloLive(in, m); err == nil || !strings.Contains(strings.ToLower(err.Error()), "unsupported") {
			t.Fatalf("expected unsupported error for trigger type 999, got %v", err)
		}

		m2 := testSoloMasterBase()
		m2.MusicCharts["chart-test"] = []TransitionMusicChart{{ID: "chart-test", Number: 1, Type: 1}}
		addSoloSkill(&m2, "syn-bad-tgt-type", 3, 1000, openingEfficacy{
			ID: "ef-vocal_up-2-target-unknown-20", Type: 14, Grade: 2, MaxGrade: 20, SkillTargetID: "target-unknown-999",
		})
		m2.Targets["target-unknown-999"] = openingTarget{ID: "target-unknown-999", Type: 999}
		in2 := testSoloBaseInput(1000, 50)
		in2.Cards[0].Skills = []ProvidedInitialLiveSkill{{SkillID: "syn-bad-tgt-type", SkillLevel: 1, Status: OpeningSkillStatus{SkillIndex: 3}}}
		if _, err := EvaluateSoloLive(in2, m2); err == nil {
			t.Fatalf("expected error for unknown target type 999, got nil")
		}

		// Non-score efficacy missing SkillTargetID must fail closed cleanly.
		m3 := testSoloMasterBase()
		m3.MusicCharts["chart-test"] = []TransitionMusicChart{{ID: "chart-test", Number: 1, Type: 1}}
		addSoloSkill(&m3, "syn-no-tgt", 3, 1000, openingEfficacy{
			ID: "ef-vocal_up-2-no-target-20", Type: 14, Grade: 2, MaxGrade: 20, SkillTargetID: "",
		})
		in3 := testSoloBaseInput(1000, 50)
		in3.Cards[0].Skills = []ProvidedInitialLiveSkill{{SkillID: "syn-no-tgt", SkillLevel: 1, Status: OpeningSkillStatus{SkillIndex: 3}}}
		if _, err := EvaluateSoloLive(in3, m3); err == nil {
			t.Fatalf("expected error for non-score efficacy missing SkillTargetID")
		}
	})
}

func TestRegressionSkillRewritesUnsupported(t *testing.T) {
	t.Run("rewritten_efficacy_ids", func(t *testing.T) {
		m := testSoloMasterBase()
		m.MusicCharts["chart-test"] = []TransitionMusicChart{{ID: "chart-test", Number: 1, Type: 2, Position: 1}}
		addSoloSkill(&m, "syn-a-rw", 2, 1000, openingEfficacy{ID: "ef-score_get-1000-chart_dependence", Type: 1})

		in := testSoloBaseInput(1000, 50)
		in.Cards[0].Skills = []ProvidedInitialLiveSkill{{
			SkillID:              "syn-a-rw",
			SkillLevel:           1,
			PossessionType:       1,
			RewrittenEfficacyIDs: []string{"ef-other"},
			Status:               OpeningSkillStatus{SkillIndex: 1},
		}}
		if _, err := EvaluateSoloLive(in, m); !IsUnsupportedRule(err) {
			t.Fatalf("expected Solo unsupported error for RewrittenEfficacyIDs, got %v", err)
		}
	})

	t.Run("live_ability_rewrite_and_possession_type_3", func(t *testing.T) {
		m := testBattleMasterBase()
		m.MusicCharts["chart-battle"] = []TransitionMusicChart{{ID: "chart-battle", Number: 1, Type: 2, Position: 1}}
		addBattleSkill(&m, "sk-ok", 2, 1000, openingEfficacy{ID: "ef-score_get-1000-chart_dependence", Type: 1})
		in := testBattleBaseInput(&m, m.MusicCharts["chart-battle"])
		in.Cards[0].Skills = []ProvidedInitialLiveSkill{{
			SkillID: "sk-ok", SkillLevel: 1, LiveAbilityID: "lba-1", LiveAbilityLevel: 1,
			Status: OpeningSkillStatus{SkillIndex: 1},
		}}
		if _, err := SimulateBattleLive(in, m); !IsUnsupportedRule(err) {
			t.Fatalf("expected Battle unsupported error for LiveAbility rewrite, got %v", err)
		}
		in.Cards[0].Skills = []ProvidedInitialLiveSkill{{
			SkillID: "sk-ok", SkillLevel: 1, PossessionType: 3,
			Status: OpeningSkillStatus{SkillIndex: 1},
		}}
		if _, err := SimulateBattleLive(in, m); !IsUnsupportedRule(err) {
			t.Fatalf("expected Battle unsupported error for PossessionType=3, got %v", err)
		}
	})
}

func TestRegressionQuestCharacterAdvantageHandling(t *testing.T) {
	t.Run("unknown_character_advantage_rejected", func(t *testing.T) {
		m := testSoloMasterBase()
		m.MusicCharts["chart-test"] = []TransitionMusicChart{{ID: "chart-test", Number: 1, Type: 1}}
		q := m.Quests["q-test"]
		q.CharacterAdvantageID = "qca-missing"
		m.Quests[q.ID] = q
		if _, err := EvaluateSoloLive(testSoloBaseInput(1000, 50), m); !IsInvalidInput(err) {
			t.Fatalf("expected invalid error for unknown CharacterAdvantageID, got %v", err)
		}
	})

	t.Run("invalid_character_advantage_rows_rejected", func(t *testing.T) {
		m := testSoloMasterBase()
		m.MusicCharts["chart-test"] = []TransitionMusicChart{{ID: "chart-test", Number: 1, Type: 1}}
		q := m.Quests["q-test"]
		q.CharacterAdvantageID = "qca-bad-grp"
		m.Quests[q.ID] = q
		m.CharacterAdv = map[string]QuestCharacterAdvantageRow{
			"qca-bad-grp": {ID: "qca-bad-grp", CharacterGroupID: "grp-missing", AdvantagePermil: 1200},
		}
		if _, err := EvaluateSoloLive(testSoloBaseInput(1000, 50), m); !IsInvalidInput(err) {
			t.Fatalf("expected invalid error for missing CharacterGroupID, got %v", err)
		}

		q.CharacterAdvantageID = "qca-nonpos"
		m.Quests[q.ID] = q
		m.CharacterAdv["qca-nonpos"] = QuestCharacterAdvantageRow{ID: "qca-nonpos", CharacterIDs: []string{"char-c0"}, AdvantagePermil: 0}
		if _, err := EvaluateSoloLive(testSoloBaseInput(1000, 50), m); !IsInvalidInput(err) {
			t.Fatalf("expected invalid error for non-positive AdvantagePermil, got %v", err)
		}
	})

	t.Run("known_character_advantage_applies_by_char_and_group_on_beats_skills_and_eff70", func(t *testing.T) {
		runSolo := func(qcaID string, qca map[string]QuestCharacterAdvantageRow, groups map[string]map[string]bool) SoloLiveResult {
			m := testSoloMasterBase()
			m.MusicCharts["chart-test"] = []TransitionMusicChart{
				{ID: "chart-test", Number: 1, Type: 1},
				{ID: "chart-test", Number: 2, Type: 2, Position: 1},
			}
			addSoloSkill(&m, "sk-mix", 2, 1000,
				openingEfficacy{ID: "ef-score_get-1000-chart_dependence", Type: 1},
				openingEfficacy{ID: "ef-score_get_by_score_ratio-200-target-self", Type: 70, SkillTargetID: "target-self"},
			)
			q := m.Quests["q-test"]
			q.CharacterAdvantageID = qcaID
			m.Quests[q.ID] = q
			m.CharacterAdv = qca
			m.CharacterGroups = groups
			in := testSoloBaseInput(1000, 50)
			in.IncludeDrawSpectrum = true
			in.Cards[0].CharacterID = "char-c0"
			in.Cards[0].Skills = []ProvidedInitialLiveSkill{
				{SkillID: "sk-mix", SkillLevel: 1, Status: OpeningSkillStatus{SkillIndex: 1, RemainCount: 2}},
			}
			res, err := EvaluateSoloLive(in, m)
			if err != nil {
				t.Fatalf("EvaluateSoloLive(qca=%s) failed: %v", qcaID, err)
			}
			return res
		}

		base := runSolo("", nil, nil)
		nonMatch := runSolo("qca-other", map[string]QuestCharacterAdvantageRow{
			"qca-other": {ID: "qca-other", CharacterIDs: []string{"char-other"}, AdvantagePermil: 1200},
		}, nil)
		if nonMatch.TotalScore != base.TotalScore {
			t.Fatalf("non-matching QCA should leave score unchanged: got %d want %d", nonMatch.TotalScore, base.TotalScore)
		}

		matchChar := runSolo("qca-char", map[string]QuestCharacterAdvantageRow{
			"qca-char": {ID: "qca-char", CharacterIDs: []string{"char-c0"}, AdvantagePermil: 1200},
		}, nil)
		matchGrp := runSolo("qca-grp", map[string]QuestCharacterAdvantageRow{
			"qca-grp": {ID: "qca-grp", CharacterGroupID: "grp-0", AdvantagePermil: 1200},
		}, map[string]map[string]bool{"grp-0": {"char-c0": true}})

		if matchChar.TotalScore != matchGrp.TotalScore {
			t.Fatalf("matching CharacterIDs and CharacterGroupID should yield identical score: char=%d grp=%d", matchChar.TotalScore, matchGrp.TotalScore)
		}
		if matchChar.Charts[0].Beats[0].Score <= base.Charts[0].Beats[0].Score {
			t.Fatalf("expected QCA 1200 to boost beat score on slot 0: base=%d qca=%d", base.Charts[0].Beats[0].Score, matchChar.Charts[0].Beats[0].Score)
		}
		if matchChar.Charts[1].MainSkill.Details[0].Score <= base.Charts[1].MainSkill.Details[0].Score {
			t.Fatalf("expected QCA 1200 to boost normal skill detail: base=%d qca=%d", base.Charts[1].MainSkill.Details[0].Score, matchChar.Charts[1].MainSkill.Details[0].Score)
		}
		eff70Base := base.Charts[1].MainSkill.Details[1]
		eff70QCA := matchChar.Charts[1].MainSkill.Details[1]
		if eff70QCA.Score <= eff70Base.Score {
			t.Fatalf("expected QCA 1200 to boost eff 70 score: base=%d qca=%d", eff70Base.Score, eff70QCA.Score)
		}
		if eff70Base.DrawBaseScale == nil || eff70Base.DrawBaseScale.ScaleDenomPow != 5 {
			t.Fatalf("expected baseline eff 70 ScaleDenomPow=5, got %+v", eff70Base.DrawBaseScale)
		}
		if eff70QCA.DrawBaseScale == nil || eff70QCA.DrawBaseScale.ScaleDenomPow != 6 {
			t.Fatalf("expected QCA eff 70 ScaleDenomPow=6, got %+v", eff70QCA.DrawBaseScale)
		}

		// Battle uses the same QuestCharacterAdvantage lookup and applies cleanly.
		bm := testBattleMasterBase()
		bm.MusicCharts["chart-battle"] = []TransitionMusicChart{{ID: "chart-battle", Number: 1, Type: 1}}
		bq := bm.Quests["q-test"]
		bq.CharacterAdvantageID = "qca-char"
		bm.Quests[bq.ID] = bq
		bm.CharacterAdv = map[string]QuestCharacterAdvantageRow{
			"qca-char": {ID: "qca-char", CharacterIDs: []string{"char-c0"}, AdvantagePermil: 1200},
		}
		bin := testBattleBaseInput(&bm, bm.MusicCharts["chart-battle"])
		if _, err := SimulateBattleLive(bin, bm); err != nil {
			t.Fatalf("expected Battle to apply known CharacterAdvantageID cleanly, got %v", err)
		}
	})
}

func TestRegressionUnknownRulesAndStrictDecisionsFailClosed(t *testing.T) {
	t.Run("unknown_opponent_efficacy_rejected_solo_and_battle", func(t *testing.T) {
		for _, isBattle := range []bool{false, true} {
			m := testSoloMasterBase()
			m.Targets["target-opponent_all"] = openingTarget{ID: "target-opponent_all", Type: 24, IsOpponent: true}
			addSoloSkill(&m, "sk-unk-opp", 2, 1000, openingEfficacy{ID: "ef-unk-opp", Type: 999999, SkillTargetID: "target-opponent_all"})
			if isBattle {
				bm := testBattleMasterBase()
				bm.Targets["target-opponent_all"] = m.Targets["target-opponent_all"]
				bm.Skills["sk-unk-opp"] = m.Skills["sk-unk-opp"]
				bm.Efficacies["ef-unk-opp"] = m.Efficacies["ef-unk-opp"]
				in := testBattleBaseInput(&bm, []TransitionMusicChart{{ID: "chart-battle", Number: 1, Type: 2, Position: 1}})
				in.Cards[0].Skills = []ProvidedInitialLiveSkill{{SkillID: "sk-unk-opp", SkillLevel: 1, Status: OpeningSkillStatus{SkillIndex: 1}}}
				if _, err := SimulateBattleLive(in, bm); !IsUnsupportedRule(err) {
					t.Fatalf("expected Battle unsupported error for unknown opponent efficacy, got %v", err)
				}
			} else {
				m.MusicCharts["chart-test"] = []TransitionMusicChart{{ID: "chart-test", Number: 1, Type: 2, Position: 1}}
				in := testSoloBaseInput(1000, 50)
				in.Cards[0].Skills = []ProvidedInitialLiveSkill{{SkillID: "sk-unk-opp", SkillLevel: 1, Status: OpeningSkillStatus{SkillIndex: 1}}}
				if _, err := EvaluateSoloLive(in, m); !IsUnsupportedRule(err) {
					t.Fatalf("expected Solo unsupported error for unknown opponent efficacy, got %v", err)
				}
			}
		}
	})

	t.Run("unknown_chart_type_and_bad_position_rejected", func(t *testing.T) {
		m := testSoloMasterBase()
		m.MusicCharts["chart-test"] = []TransitionMusicChart{{ID: "chart-test", Number: 1, Type: 99, Position: 1}}
		if _, err := EvaluateSoloLive(testSoloBaseInput(1000, 50), m); !IsUnsupportedRule(err) {
			t.Fatalf("expected unsupported error for MusicChartPattern.Type=99 in Solo, got %v", err)
		}
		bm := testBattleMasterBase()
		if _, err := SimulateBattleLive(testBattleBaseInput(&bm, []TransitionMusicChart{{ID: "chart-battle", Number: 1, Type: 99, Position: 1}}), bm); !IsUnsupportedRule(err) {
			t.Fatalf("expected unsupported error for MusicChartPattern.Type=99 in Battle, got %v", err)
		}
		m.MusicCharts["chart-test"] = []TransitionMusicChart{{ID: "chart-test", Number: 1, Type: 2, Position: 6}}
		if _, err := EvaluateSoloLive(testSoloBaseInput(1000, 50), m); !IsInvalidInput(err) {
			t.Fatalf("expected invalid error for Position=6, got %v", err)
		}
	})

	t.Run("explicit_zero_and_out_of_range_draw_rejected_not_replaced_by_prng", func(t *testing.T) {
		m := testSoloMasterBase()
		m.MusicCharts["chart-test"] = []TransitionMusicChart{
			{ID: "chart-test", Number: 1, Type: 1},
			{ID: "chart-test", Number: 2, Type: 2, Position: 1},
		}
		addSoloSkill(&m, "syn-a", 2, 1000, openingEfficacy{ID: "ef-score_get-1000-chart_dependence", Type: 1})
		in := testSoloBaseInput(1000, 50)
		in.Cards[0].Skills = []ProvidedInitialLiveSkill{{SkillID: "syn-a", SkillLevel: 1, Status: OpeningSkillStatus{SkillIndex: 1}}}

		for _, payload := range []string{
			`{"1":{"chart_number":1,"beats":[{"card_index":1,"critical":false,"draw_permille":900}]}}`,
			`{"1":{"chart_number":1,"beats":[{"card_index":1,"critical":false,"draw_permille":0}]}}`,
			`{"2":{"chart_number":2,"main":{"fired":true,"critical":false,"draw_permille":1051}}}`,
			`{"2":{"chart_number":2,"main":{"fired":true,"critical":false,"draw_permille":0}}}`,
		} {
			var decs map[int64]SoloChartDecision
			if err := json.Unmarshal([]byte(payload), &decs); err != nil {
				t.Fatalf("unmarshal test decision failed: %v", err)
			}
			cIn := in
			cIn.Decisions = decs
			if _, err := EvaluateSoloLive(cIn, m); !IsInvalidInput(err) {
				t.Fatalf("expected invalid error for %s, got %v", payload, err)
			}
		}

		// Omitted draw_permille succeeds via seeded PRNG and stays deterministic.
		r1, err := EvaluateSoloLive(in, m)
		if err != nil {
			t.Fatalf("expected omitted draw to succeed via PRNG, got %v", err)
		}
		r2, err := EvaluateSoloLive(in, m)
		if err != nil || r1.TotalScore != r2.TotalScore {
			t.Fatalf("expected deterministic omitted draw PRNG, got %v / %d vs %d", err, r1.TotalScore, r2.TotalScore)
		}
	})

	t.Run("invalid_decision_identities_and_clash_winners_rejected", func(t *testing.T) {
		bm := testBattleMasterBase()
		charts := []TransitionMusicChart{
			{ID: "chart-battle", Number: 1, Type: 1},
			{ID: "chart-battle", Number: 2, Type: 2, Position: 1},
		}
		addBattleSkill(&bm, "sk-a", 2, 1000, openingEfficacy{ID: "ef-score_get-1000-chart_dependence", Type: 1})
		base := testBattleBaseInput(&bm, charts)
		base.Cards[0].Skills = []ProvidedInitialLiveSkill{{SkillID: "sk-a", SkillLevel: 1, Status: OpeningSkillStatus{SkillIndex: 1, CoolTime: 10}}}
		// Neither card 1 (CT=10) nor card 6 (no A skill) can activate on chart 2.
		w1 := int32(1)
		w6 := int32(6)
		badClash := base
		badClash.Decisions = map[int64]BattleChartDecision{2: {ClashWinnerCardIndex: &w1}}
		if _, err := SimulateBattleLive(badClash, bm); !IsInvalidInput(err) {
			t.Fatalf("expected invalid error when ClashWinnerCardIndex picks non-ready card 1, got %v", err)
		}
		badLane := base
		badLane.Decisions = map[int64]BattleChartDecision{2: {ClashWinnerCardIndex: &w6}}
		if _, err := SimulateBattleLive(badLane, bm); !IsInvalidInput(err) {
			t.Fatalf("expected invalid error when ClashWinnerCardIndex picks non-ready card 6, got %v", err)
		}
		w2 := int32(2)
		wrongLane := base
		wrongLane.Decisions = map[int64]BattleChartDecision{2: {ClashWinnerCardIndex: &w2}}
		if _, err := SimulateBattleLive(wrongLane, bm); !IsInvalidInput(err) {
			t.Fatalf("expected invalid error for off-lane ClashWinnerCardIndex=2, got %v", err)
		}
		tr := true
		badForcedMain := base
		badForcedMain.Decisions = map[int64]BattleChartDecision{2: {SoloChartDecision: SoloChartDecision{Main: &SoloSkillDecision{Fired: &tr}}}}
		if _, err := SimulateBattleLive(badForcedMain, bm); !IsInvalidInput(err) {
			t.Fatalf("expected invalid error when Main.Fired=true on unready chart, got %v", err)
		}
		badUnknownChart := base
		badUnknownChart.Decisions = map[int64]BattleChartDecision{99: {}}
		if _, err := SimulateBattleLive(badUnknownChart, bm); !IsInvalidInput(err) {
			t.Fatalf("expected invalid error for decision referencing unknown chart 99, got %v", err)
		}
		badPassiveTarget := base
		badPassiveTarget.Decisions = map[int64]BattleChartDecision{2: {SoloChartDecision: SoloChartDecision{
			Passives: []SoloPassiveDecision{{CardIndex: 1, SkillIndex: 1, Phase: "pre_main"}},
		}}}
		if _, err := SimulateBattleLive(badPassiveTarget, bm); !IsInvalidInput(err) {
			t.Fatalf("expected invalid error for passive decision referencing non-passive skill, got %v", err)
		}
	})
}

func TestRegressionEffect26LongestRemainingSelectionAndFailurePhotoSkills(t *testing.T) {
	t.Run("effect26_selects_longest_remaining_contribution_per_status", func(t *testing.T) {
		m := testSoloMasterBase()
		m.MusicCharts["chart-test"] = []TransitionMusicChart{
			{ID: "chart-test", Number: 1, Type: 2, Position: 1},
			{ID: "chart-test", Number: 2, Type: 2, Position: 2},
			{ID: "chart-test", Number: 3, Type: 2, Position: 3},
		}
		addSoloSkill(&m, "sk-vup-short", 2, 1000, openingEfficacy{
			ID: "ef-vocal_up-2-target-all-10", Type: 14, Grade: 2, MaxGrade: 20, SkillTargetID: "target-all",
			Description: "全員に2段階ボーカル上昇効果[10ビート]",
		})
		addSoloSkill(&m, "sk-vup-long", 2, 1000, openingEfficacy{
			ID: "ef-vocal_up-2-target-all-25", Type: 14, Grade: 2, MaxGrade: 20, SkillTargetID: "target-all",
			Description: "全員に2段階ボーカル上昇効果[25ビート]",
		})
		addSoloSkill(&m, "sk-inc-grade", 2, 1000, openingEfficacy{
			ID: "ef-strength_effect_value_increase-2-target-all", Type: 26, Grade: 2, SkillTargetID: "target-all",
		})
		in := testSoloBaseInput(1000, 50)
		in.Cards[0].Skills = []ProvidedInitialLiveSkill{{SkillID: "sk-vup-short", SkillLevel: 1, Status: OpeningSkillStatus{SkillIndex: 1, RemainCount: 10}}}
		in.Cards[1].Skills = []ProvidedInitialLiveSkill{{SkillID: "sk-vup-long", SkillLevel: 1, Status: OpeningSkillStatus{SkillIndex: 1, RemainCount: 10}}}
		in.Cards[2].Skills = []ProvidedInitialLiveSkill{{SkillID: "sk-inc-grade", SkillLevel: 1, Status: OpeningSkillStatus{SkillIndex: 1, RemainCount: 10}}}
		res, err := EvaluateSoloLive(in, m)
		if err != nil {
			t.Fatalf("EvaluateSoloLive failed: %v", err)
		}
		// Chart 1 casts short (rem 10 -> 8 before chart 3); Chart 2 casts long (rem 25 -> 24 before chart 3);
		// Chart 3 casts type26 (+2): selects longest remaining (24), clones 1 contribution -> VocalUp G6 (+300 permil, 3 reasons).
		eff := res.Charts[2].Cards[0].Effects[0]
		if eff.StatusType != 2 || eff.Grade != 6 || eff.Value != 300 || len(eff.StatusReasons) != 3 {
			t.Fatalf("expected VocalUp G6 (+300 permil, 3 reasons via single longest source), got %+v", eff)
		}
		// Projected RemainingCharts is the first active entry's remaining (7 after tick), and unit-level check confirms cloned duration = 24->23.
		state, err := newSoloLiveState(m, m.Quests[in.QuestID], 0, in.Cards[:], false, 0)
		if err != nil {
			t.Fatal(err)
		}
		state.active[0] = []soloContribution{
			{effect: OpeningStatusEffect{StatusType: 2, Grade: 2, MaxGrade: 20, RemainingCharts: 10}, unit1: 50, sourceCard: 1, sourceSkill: 1},
			{effect: OpeningStatusEffect{StatusType: 2, Grade: 2, MaxGrade: 20, RemainingCharts: 24}, unit1: 50, sourceCard: 2, sourceSkill: 1},
		}
		ef := m.Efficacies["ef-strength_effect_value_increase-2-target-all"]
		pe, err := parseEfficacyForLive(ef, m, false)
		if err != nil {
			t.Fatal(err)
		}
		ctx := state.triggerContext("detail", 0, 2, 0, false, [2]bool{}, [2]bool{})
		ctx.ActorSlot = 2
		if _, _, _, err := state.applySkillDetails(2, 2, 1, TransitionSkillLevel{Details: []TransitionSkillDetail{{EfficacyID: ef.ID}}}, []soloParsedEfficacy{pe}, ctx, 0, false, 1000, 1000); err != nil {
			t.Fatal(err)
		}
		if len(state.active[0]) != 3 || state.active[0][2].effect.RemainingCharts != 24 || state.active[0][2].effect.Grade != 2 {
			t.Fatalf("expected exactly 1 cloned contribution from longest source (rem=24, grade=2), got %+v", state.active[0])
		}
	})

	t.Run("effect26_equal_remaining_tie_and_independent_expiration", func(t *testing.T) {
		m := testSoloMasterBase()
		m.MusicCharts["chart-test"] = []TransitionMusicChart{{ID: "chart-test", Number: 1, Type: 1}}
		ef := openingEfficacy{ID: "ef-strength_effect_value_increase-2-target-all", Type: 26, Grade: 2, SkillTargetID: "target-all"}
		pe, err := parseEfficacyForLive(ef, m, false)
		if err != nil {
			t.Fatal(err)
		}
		baseIn := testSoloBaseInput(1000, 50)
		// Equal remaining duration tie across two sources: appends exactly 1 clone selecting the earlier equal-max entry.
		stTie, err := newSoloLiveState(m, m.Quests["q-test"], 0, baseIn.Cards[:], false, 0)
		if err != nil {
			t.Fatal(err)
		}
		stTie.active[0] = []soloContribution{
			{effect: OpeningStatusEffect{StatusType: 2, Grade: 2, MaxGrade: 20, RemainingCharts: 15}, unit1: 50, sourceCard: 1, sourceSkill: 1},
			{effect: OpeningStatusEffect{StatusType: 2, Grade: 3, MaxGrade: 20, RemainingCharts: 15}, unit1: 50, sourceCard: 2, sourceSkill: 1},
		}
		ctx := stTie.triggerContext("detail", 0, 2, 0, false, [2]bool{}, [2]bool{})
		ctx.ActorSlot = 2
		if _, _, _, err := stTie.applySkillDetails(2, 2, 1, TransitionSkillLevel{Details: []TransitionSkillDetail{{EfficacyID: ef.ID}}}, []soloParsedEfficacy{pe}, ctx, 0, false, 1000, 1000); err != nil {
			t.Fatal(err)
		}
		if len(stTie.active[0]) != 3 || stTie.active[0][2].sourceCard != 1 || stTie.active[0][2].effect.RemainingCharts != 15 || stTie.active[0][2].effect.Grade != 2 {
			t.Fatalf("equal-remaining tie must clone earlier source once (src=1, rem=15, grade=2), got %+v", stTie.active[0])
		}

		// Independent expiration: short source expires after 5 ticks while long source and cloned increment remain active.
		stExp, err := newSoloLiveState(m, m.Quests["q-test"], 0, baseIn.Cards[:], false, 0)
		if err != nil {
			t.Fatal(err)
		}
		stExp.active[0] = []soloContribution{
			{effect: OpeningStatusEffect{StatusType: 2, Grade: 2, MaxGrade: 20, RemainingCharts: 5}, unit1: 50, sourceCard: 1, sourceSkill: 1},
			{effect: OpeningStatusEffect{StatusType: 2, Grade: 2, MaxGrade: 20, RemainingCharts: 20}, unit1: 50, sourceCard: 2, sourceSkill: 1},
		}
		if _, _, _, err := stExp.applySkillDetails(2, 2, 1, TransitionSkillLevel{Details: []TransitionSkillDetail{{EfficacyID: ef.ID}}}, []soloParsedEfficacy{pe}, ctx, 0, false, 1000, 1000); err != nil {
			t.Fatal(err)
		}
		for i := 0; i < 5; i++ {
			stExp.tickEndOfChart()
		}
		effs := stExp.projectEffects(0)
		if len(effs) != 1 || effs[0].Grade != 4 || effs[0].Value != 200 || effs[0].RemainingCharts != 15 ||
			!reflect.DeepEqual(effs[0].StatusReasons, []OpeningStatusReason{{CardIndex: 2, SkillIndex: 1}, {CardIndex: 2, SkillIndex: 1}}) {
			t.Fatalf("after short expiry expected only long + cloned contributions (G4, val=200, rem=15, 2 reasons from c2), got %+v", effs)
		}
	})

	t.Run("failure_each_failure_types_includes_photo_skills", func(t *testing.T) {
		m := testSoloMasterBase()
		m.MusicCharts["chart-test"] = []TransitionMusicChart{{ID: "chart-test", Number: 1, Type: 2, Position: 1}}
		addSoloSkill(&m, "sk-sp", 1, 1000, openingEfficacy{ID: "ef-score_get-1000-chart_dependence", Type: 1})
		addSoloSkill(&m, "sk-a-ct", 2, 1000, openingEfficacy{ID: "ef-score_get-1000-chart_dependence", Type: 1})
		addSoloSkill(&m, "sk-p", 3, 1000, openingEfficacy{ID: "ef-vocal_up-1-target-self-10", Type: 14, Grade: 1, MaxGrade: 20, SkillTargetID: "target-self"})
		in := testSoloBaseInput(1000, 50)
		in.Cards[0].Skills = []ProvidedInitialLiveSkill{
			{SkillID: "sk-sp", SkillLevel: 1, Status: OpeningSkillStatus{SkillIndex: 1}},
			{SkillID: "sk-a-ct", SkillLevel: 1, Status: OpeningSkillStatus{SkillIndex: 2, CoolTime: 5}},
			{SkillID: "sk-p", SkillLevel: 1, Status: OpeningSkillStatus{SkillIndex: 3}},
			{SkillID: "sk-p", SkillLevel: 1, Status: OpeningSkillStatus{SkillIndex: 1001}},
			{SkillID: "sk-p", SkillLevel: 1, Status: OpeningSkillStatus{SkillIndex: 1002}},
		}
		res, err := EvaluateSoloLive(in, m)
		if err != nil {
			t.Fatalf("EvaluateSoloLive failed: %v", err)
		}
		want := []BattleSkillFailure{{CardIndex: 1, Type: BattleFailureOther, EachFailureTypes: []int32{4, 2, 4, 4, 4}}}
		if !reflect.DeepEqual(res.Charts[0].Failures, want) {
			t.Fatalf("failure each_failure_types mismatch: got %+v, want %+v", res.Charts[0].Failures, want)
		}
	})
}

func TestRegressionN1DetailValuesAndImplicitScore(t *testing.T) {
	t.Run("recovery_consumption_cooltime_detail_values", func(t *testing.T) {
		m := testSoloMasterBase()
		m.MusicCharts["chart-test"] = []TransitionMusicChart{
			{ID: "chart-test", Number: 1, Type: 2, Position: 1},
		}
		q := m.Quests["q-test"]
		q.StaminaRecoveryWeightPermil = 1000
		q.SkillStaminaWeightPermil = 1000
		m.Quests[q.ID] = q

		addSoloSkill(&m, "sk-n1", 2, 1000,
			openingEfficacy{ID: "ef-fix_stamina_recovery-3100-target-all", Type: 23, SkillTargetID: "target-all"},
			openingEfficacy{ID: "ef-target_stamina_recovery-250-target-all", Type: 35, SkillTargetID: "target-all"},
			openingEfficacy{ID: "ef-stamina_consumption-2100-target-self", Type: 49, SkillTargetID: "target-self"},
			openingEfficacy{ID: "ef-cool_time_increase-9-target-opponent_all", Type: 50, SkillTargetID: "target-opponent_all"},
		)
		in := testSoloBaseInput(1000, 50)
		in.Cards[0].Stamina = 10000
		in.Cards[0].Skills = []ProvidedInitialLiveSkill{{SkillID: "sk-n1", SkillLevel: 1, Status: OpeningSkillStatus{SkillIndex: 1, RemainCount: 5}}}
		res, err := EvaluateSoloLive(in, m)
		if err != nil {
			t.Fatalf("EvaluateSoloLive failed: %v", err)
		}
		ms := res.Charts[0].MainSkill
		if ms == nil || !ms.Activated || len(ms.Details) != 4 {
			t.Fatalf("expected 4 main details, got %+v", ms)
		}
		wantVals := []Integer{3100, 2500, 0, 9}
		for i, want := range wantVals {
			if ms.Details[i].Value != want {
				t.Fatalf("detail[%d] efficacy_type=%d value=%d, want %d", i, ms.Details[i].EfficacyType, ms.Details[i].Value, want)
			}
		}
	})

	t.Run("passive_implicit_score_ledger_recorded", func(t *testing.T) {
		m := testSoloMasterBase()
		m.MusicCharts["chart-test"] = []TransitionMusicChart{
			{ID: "chart-test", Number: 1, Type: 1},
			{ID: "chart-test", Number: 2, Type: 2, Position: 1},
		}
		m.Triggers["tg-live_start"] = PlainSkillDetailTrigger{ID: "tg-live_start", Type: 2}
		addSoloSkill(&m, "sk-a-score", 2, 1000, openingEfficacy{ID: "ef-score_get-1000-chart_dependence", Type: 1})
		addSoloSkill(&m, "sk-p-grant23", 3, 1000, openingEfficacy{
			ID: "ef-score_gain_up-2-target-self-20", Type: 61, Grade: 2, MaxGrade: 20, SkillTargetID: "target-self",
		})
		sk1 := m.Skills["sk-p-grant23"]
		sk1.Levels[0].TriggerID = "tg-live_start"
		m.Skills[sk1.ID] = sk1
		addSoloSkill(&m, "sk-p-buf", 3, 1000, openingEfficacy{
			ID: "ef-vocal_up-2-target-self-20", Type: 14, Grade: 2, MaxGrade: 20, SkillTargetID: "target-self",
		})
		in := testSoloBaseInput(1000, 50)
		in.Cards[0].Skills = []ProvidedInitialLiveSkill{
			{SkillID: "sk-a-score", SkillLevel: 1, Status: OpeningSkillStatus{SkillIndex: 1, RemainCount: 5}},
			{SkillID: "sk-p-grant23", SkillLevel: 1, Status: OpeningSkillStatus{SkillIndex: 3, RemainCount: 5}},
			{SkillID: "sk-p-buf", SkillLevel: 1, Status: OpeningSkillStatus{SkillIndex: 1001, RemainCount: 5}},
		}
		res, err := EvaluateSoloLive(in, m)
		if err != nil {
			t.Fatalf("EvaluateSoloLive failed: %v", err)
		}
		var impPassive *SoloSkillResult
		for i := range res.Charts[1].Passives {
			if res.Charts[1].Passives[i].SkillIndex == 1001 {
				impPassive = &res.Charts[1].Passives[i]
				break
			}
		}
		if impPassive == nil {
			t.Fatalf("expected passive 1001 on chart 2, got %+v", res.Charts[1].Passives)
		}
		if impPassive.Score <= 0 || impPassive.ImplicitScore != impPassive.Score {
			t.Fatalf("expected non-zero passive score matching ImplicitScore, got score=%d implicit=%d", impPassive.Score, impPassive.ImplicitScore)
		}
		b, _ := json.Marshal(impPassive)
		if !strings.Contains(string(b), `"implicit_score"`) {
			t.Fatalf("expected implicit_score in JSON: %s", string(b))
		}
	})

	t.Run("passive_with_score_detail_and_status23_separates_detail_and_implicit_score", func(t *testing.T) {
		m := testSoloMasterBase()
		m.MusicCharts["chart-test"] = []TransitionMusicChart{
			{ID: "chart-test", Number: 1, Type: 1},
			{ID: "chart-test", Number: 2, Type: 2, Position: 1},
		}
		m.Triggers["tg-live_start"] = PlainSkillDetailTrigger{ID: "tg-live_start", Type: 2}
		addSoloSkill(&m, "sk-a-score", 2, 1000, openingEfficacy{ID: "ef-score_get-1000-chart_dependence", Type: 1})
		addSoloSkill(&m, "sk-p-grant23", 3, 1000, openingEfficacy{
			ID: "ef-score_gain_up-3-target-self-20", Type: 61, Grade: 3, MaxGrade: 30, SkillTargetID: "target-self",
		})
		sk1 := m.Skills["sk-p-grant23"]
		sk1.Levels[0].TriggerID = "tg-live_start"
		m.Skills[sk1.ID] = sk1
		addSoloSkill(&m, "sk-p-mixed", 3, 1000,
			openingEfficacy{ID: "ef-score_get-650-chart_dependence", Type: 1},
			openingEfficacy{ID: "ef-strength_effect_value_increase-1-target-self", Type: 26, Grade: 1, SkillTargetID: "target-self"},
		)
		in := testSoloBaseInput(1000, 50)
		in.Cards[0].Skills = []ProvidedInitialLiveSkill{
			{SkillID: "sk-a-score", SkillLevel: 1, Status: OpeningSkillStatus{SkillIndex: 1, RemainCount: 5}},
			{SkillID: "sk-p-grant23", SkillLevel: 1, Status: OpeningSkillStatus{SkillIndex: 3, RemainCount: 5}},
			{SkillID: "sk-p-mixed", SkillLevel: 1, Status: OpeningSkillStatus{SkillIndex: 1001, RemainCount: 5}},
		}
		res, err := EvaluateSoloLive(in, m)
		if err != nil {
			t.Fatalf("EvaluateSoloLive failed: %v", err)
		}
		// Status 23 implicit score and explicit detail score must roll independently in autonomous mode,
		// and each chart's terms must lie inside [950..1050] draw range around midpoint 1000.
		for ci, wantRatio := range []struct {
			chartIdx int
			impRate  Integer
		}{{0, 300}, {1, 400}} {
			var mixed *SoloSkillResult
			for i := range res.Charts[wantRatio.chartIdx].Passives {
				if res.Charts[wantRatio.chartIdx].Passives[i].SkillIndex == 1001 {
					mixed = &res.Charts[wantRatio.chartIdx].Passives[i]
					break
				}
			}
			if mixed == nil || len(mixed.Details) != 2 {
				t.Fatalf("chart %d expected 2 details on mixed passive, got %+v", wantRatio.chartIdx+1, mixed)
			}
			if mixed.Details[0].Score <= 0 || mixed.ImplicitScore <= 0 || mixed.Score != mixed.Details[0].Score+mixed.ImplicitScore {
				t.Fatalf("chart %d expected Score == Details[0].Score + ImplicitScore, got score=%d det=%d imp=%d",
					ci+1, mixed.Score, mixed.Details[0].Score, mixed.ImplicitScore)
			}
			if mixed.ImplicitDrawGroup != "implicit" || mixed.Details[0].DrawGroup != "detail:1" {
				t.Fatalf("chart %d expected distinct implicit/detail draw groups, got imp=%q det=%q",
					ci+1, mixed.ImplicitDrawGroup, mixed.Details[0].DrawGroup)
			}
			minCross := mixed.Details[0].Score * wantRatio.impRate * 950 / 1050
			maxCross := mixed.Details[0].Score * wantRatio.impRate * 1050 / 950
			if got := mixed.ImplicitScore * 650; got < minCross-1000 || got > maxCross+1000 {
				t.Fatalf("chart %d expected implicit/detail ratio within [950..1050] band, got det=%d imp=%d",
					ci+1, mixed.Details[0].Score, mixed.ImplicitScore)
			}
		}

		// Controlled equal midpoint draws (draw_permille=1000) restore exact 300/650 and 400/650 proportions.
		ctrlIn := in
		ctrlIn.Decisions = map[int64]SoloChartDecision{
			1: {Passives: []SoloPassiveDecision{{CardIndex: 1, SkillIndex: 1001, Phase: "pre_main", DrawPermil: 1000}}},
			2: {Passives: []SoloPassiveDecision{{CardIndex: 1, SkillIndex: 1001, Phase: "pre_main", DrawPermil: 1000}}},
		}
		ctrlRes, err := EvaluateSoloLive(ctrlIn, m)
		if err != nil {
			t.Fatalf("EvaluateSoloLive(controlled equal draw=1000) failed: %v", err)
		}
		for ci, wantRatio := range []struct {
			chartIdx int
			impRate  Integer
		}{{0, 300}, {1, 400}} {
			var mixed *SoloSkillResult
			for i := range ctrlRes.Charts[wantRatio.chartIdx].Passives {
				if ctrlRes.Charts[wantRatio.chartIdx].Passives[i].SkillIndex == 1001 {
					mixed = &ctrlRes.Charts[wantRatio.chartIdx].Passives[i]
					break
				}
			}
			if mixed == nil {
				t.Fatalf("controlled chart %d missing skill 1001", wantRatio.chartIdx+1)
			}
			if got, want := mixed.ImplicitScore*650, mixed.Details[0].Score*wantRatio.impRate; got < want-1000 || got > want+1000 {
				t.Fatalf("controlled equal-draw chart %d expected %d/650 implicit/detail proportion, got det=%d imp=%d",
					ci+1, wantRatio.impRate, mixed.Details[0].Score, mixed.ImplicitScore)
			}
		}
	})
}

func TestRegressionMainlineIterFixes(t *testing.T) {
	t.Run("status11_grade9_value2_is_48", func(t *testing.T) {
		for _, tc := range []struct {
			grade Integer
			want2 Integer
		}{
			{8, 44},
			{9, 48},
			{10, 50},
		} {
			eff := OpeningStatusEffect{StatusType: 11, SkillEfficacyType: 21, Grade: tc.grade, MaxGrade: 20}
			ComputeSoloStatusValue(&eff, 50)
			if eff.Value != 50*tc.grade || eff.Value2 != tc.want2 {
				t.Fatalf("grade %d: got (value=%d, value2=%d), want (%d, %d)", tc.grade, eff.Value, eff.Value2, 50*tc.grade, tc.want2)
			}
		}
	})

	t.Run("ratio_recovery_detail_value_tracks_last_target_request", func(t *testing.T) {
		m := testSoloMasterBase()
		m.MusicCharts["chart-test"] = []TransitionMusicChart{{ID: "chart-test", Number: 1, Type: 2, Position: 1}}
		addSoloSkill(&m, "sk-rec", 2, 1000, openingEfficacy{
			ID: "ef-target_stamina_recovery-500-target-all", Type: 35, SkillTargetID: "target-all",
		})
		in := testSoloBaseInput(1000, 50)
		in.Cards[0].MaxStamina, in.Cards[0].Stamina = 1000, 950
		in.Cards[4].MaxStamina, in.Cards[4].Stamina = 2400, 100
		in.Cards[0].Skills = []ProvidedInitialLiveSkill{{SkillID: "sk-rec", SkillLevel: 1, Status: OpeningSkillStatus{SkillIndex: 1, RemainCount: 3}}}
		res, err := EvaluateSoloLive(in, m)
		if err != nil {
			t.Fatalf("EvaluateSoloLive failed: %v", err)
		}
		ms := res.Charts[0].MainSkill
		if ms == nil || len(ms.Details) != 1 || ms.Details[0].Value != 1200 {
			t.Fatalf("expected last target requested recovery 1200 (50%% of 2400), got %+v", ms)
		}
	})

	t.Run("weakness_inversion_and_self_transfer_update_source_reasons", func(t *testing.T) {
		m := testSoloMasterBase()
		m.MusicCharts["chart-test"] = []TransitionMusicChart{
			{ID: "chart-test", Number: 1, Type: 2, Position: 1},
			{ID: "chart-test", Number: 2, Type: 2, Position: 2},
		}
		m.Triggers["tg-live_start"] = PlainSkillDetailTrigger{ID: "tg-live_start", Type: 2}
		addSoloSkill(&m, "sk-debuff", 3, 1000, openingEfficacy{
			ID: "ef-dance_down-2-target-all-20", Type: 30, Grade: 2, MaxGrade: 20, SkillTargetID: "target-all",
		})
		skDeb := m.Skills["sk-debuff"]
		skDeb.Levels[0].TriggerID = "tg-live_start"
		m.Skills[skDeb.ID] = skDeb

		addSoloSkill(&m, "sk-buf2", 3, 1000, openingEfficacy{
			ID: "ef-vocal_up-2-target-all-20", Type: 14, Grade: 2, MaxGrade: 20, SkillTargetID: "target-all",
		})
		skBuf := m.Skills["sk-buf2"]
		skBuf.Levels[0].TriggerID = "tg-live_start"
		m.Skills[skBuf.ID] = skBuf

		addSoloSkill(&m, "sk-invert", 2, 1000, openingEfficacy{
			ID: "ef-weakness_effect_inversion-target-self", Type: 44, SkillTargetID: "target-self",
		})
		addSoloSkill(&m, "sk-xfer-self", 2, 1000, openingEfficacy{
			ID: "ef-strength_effect_assignment-vocal_up-target-self", Type: 52, SkillTargetID: "target-self",
		})

		in := testSoloBaseInput(1000, 50)
		in.Cards[2].Skills = []ProvidedInitialLiveSkill{{SkillID: "sk-debuff", SkillLevel: 1, Status: OpeningSkillStatus{SkillIndex: 1001, RemainCount: 1}}}
		in.Cards[3].Skills = []ProvidedInitialLiveSkill{{SkillID: "sk-buf2", SkillLevel: 1, Status: OpeningSkillStatus{SkillIndex: 1002, RemainCount: 1}}}
		in.Cards[0].Skills = []ProvidedInitialLiveSkill{{SkillID: "sk-invert", SkillLevel: 1, Status: OpeningSkillStatus{SkillIndex: 1, RemainCount: 2}}}
		in.Cards[1].Skills = []ProvidedInitialLiveSkill{{SkillID: "sk-xfer-self", SkillLevel: 1, Status: OpeningSkillStatus{SkillIndex: 2, RemainCount: 2}}}
		res, err := EvaluateSoloLive(in, m)
		if err != nil {
			t.Fatalf("EvaluateSoloLive failed: %v", err)
		}
		var invEff, xferEff *OpeningStatusEffect
		for i := range res.Charts[0].Cards[0].Effects {
			if res.Charts[0].Cards[0].Effects[i].StatusType == 1 {
				invEff = &res.Charts[0].Cards[0].Effects[i]
			}
		}
		if invEff == nil || len(invEff.StatusReasons) != 1 || invEff.StatusReasons[0] != (OpeningStatusReason{CardIndex: 1, SkillIndex: 1}) {
			t.Fatalf("expected WeaknessInversion reason [{1, 1}], got %+v", invEff)
		}
		for i := range res.Charts[1].Cards[1].Effects {
			if res.Charts[1].Cards[1].Effects[i].StatusType == 2 {
				xferEff = &res.Charts[1].Cards[1].Effects[i]
			}
		}
		if xferEff == nil || len(xferEff.StatusReasons) != 1 || xferEff.StatusReasons[0] != (OpeningStatusReason{CardIndex: 2, SkillIndex: 2}) {
			t.Fatalf("expected rec==slot Transfer reason [{2, 2}], got %+v", xferEff)
		}
	})

	t.Run("passive_score_and_ratio_include_status14_tension_up", func(t *testing.T) {
		makeState := func(withTension bool) SoloLiveResult {
			m := testSoloMasterBase()
			m.MusicCharts["chart-test"] = []TransitionMusicChart{
				{ID: "chart-test", Number: 1, Type: 2, Position: 2},
				{ID: "chart-test", Number: 2, Type: 1},
			}
			m.Triggers["tg-live_start"] = PlainSkillDetailTrigger{ID: "tg-live_start", Type: 2}
			addSoloSkill(&m, "sk-score2", 2, 1000, openingEfficacy{ID: "ef-score_get-1000-chart_dependence", Type: 1})
			addSoloSkill(&m, "sk-p-score-ratio", 3, 1000,
				openingEfficacy{ID: "ef-score_get-1000-chart_dependence", Type: 1},
				openingEfficacy{ID: "ef-score_get_by_score_ratio-500-target-self", Type: 70, SkillTargetID: "target-self"},
			)
			in := testSoloBaseInput(1000, 50)
			tr, f := true, false
			c1Passives := []SoloPassiveDecision{{CardIndex: 1, SkillIndex: 1001, Phase: "pre_main", Activated: &tr, Critical: &f, DrawPermil: 1000}}
			in.Cards[1].Skills = []ProvidedInitialLiveSkill{{SkillID: "sk-score2", SkillLevel: 1, Status: OpeningSkillStatus{SkillIndex: 1, RemainCount: 2}}}
			in.Cards[0].Skills = []ProvidedInitialLiveSkill{{SkillID: "sk-p-score-ratio", SkillLevel: 1, Status: OpeningSkillStatus{SkillIndex: 1001, RemainCount: 2}}}
			if withTension {
				addSoloSkill(&m, "sk-tens", 3, 1000, openingEfficacy{
					ID: "ef-tension_up-2-target-all-20", Type: 38, Grade: 2, MaxGrade: 10, SkillTargetID: "target-all",
				})
				st := m.Skills["sk-tens"]
				st.Levels[0].TriggerID = "tg-live_start"
				m.Skills[st.ID] = st
				in.Cards[2].Skills = []ProvidedInitialLiveSkill{{SkillID: "sk-tens", SkillLevel: 1, Status: OpeningSkillStatus{SkillIndex: 1001, RemainCount: 1}}}
				c1Passives = append(c1Passives, SoloPassiveDecision{CardIndex: 3, SkillIndex: 1001, Phase: "pre_main", Activated: &tr, Critical: &f, DrawPermil: 1000})
			}
			in.Decisions = map[int64]SoloChartDecision{
				1: {ChartNumber: 1, Main: &SoloSkillDecision{Fired: &tr, Critical: &f, DrawPermil: 1000}, Passives: c1Passives},
				2: {
					ChartNumber: 2,
					Beats: []SoloBeatDecision{
						{CardIndex: 1, Critical: false, DrawPermil: 1000},
						{CardIndex: 2, Critical: false, DrawPermil: 1000},
						{CardIndex: 3, Critical: false, DrawPermil: 1000},
						{CardIndex: 4, Critical: false, DrawPermil: 1000},
						{CardIndex: 5, Critical: false, DrawPermil: 1000},
					},
					Passives: []SoloPassiveDecision{{CardIndex: 1, SkillIndex: 1001, Phase: "pre_main", Activated: &tr, Critical: &f, DrawPermil: 1000}},
				},
			}
			res, err := EvaluateSoloLive(in, m)
			if err != nil {
				t.Fatalf("EvaluateSoloLive failed: %v", err)
			}
			return res
		}
		noT, withT := makeState(false), makeState(true)
		var pNoT, pWithT *SoloSkillResult
		for i := range noT.Charts[1].Passives {
			if noT.Charts[1].Passives[i].SkillIndex == 1001 {
				pNoT = &noT.Charts[1].Passives[i]
			}
		}
		for i := range withT.Charts[1].Passives {
			if withT.Charts[1].Passives[i].SkillIndex == 1001 {
				pWithT = &withT.Charts[1].Passives[i]
			}
		}
		if pNoT == nil || pWithT == nil || len(pWithT.Details) != 2 {
			t.Fatalf("missing passive 1001 details: noT=%+v withT=%+v", pNoT, pWithT)
		}
		// Status 14 G2 = +100 permille (+10% on top of 1000 = 1100/1000) on BOTH direct passive score and eff 70 ratio detail.
		if pWithT.Details[0].Score*10 != pNoT.Details[0].Score*11 {
			t.Fatalf("expected passive detail 0 +10%% from Status 14, got noT=%d withT=%d", pNoT.Details[0].Score, pWithT.Details[0].Score)
		}
		if pWithT.Details[1].Score <= pNoT.Details[1].Score {
			t.Fatalf("expected passive eff 70 detail 1 boosted by Status 14, got noT=%d withT=%d", pNoT.Details[1].Score, pWithT.Details[1].Score)
		}
	})

	t.Run("eff9_limit9_and_float64_rate_truncation_for_eff9_and_eff36", func(t *testing.T) {
		m := testSoloMasterBase()
		baseIn := testSoloBaseInput(1000, 50)
		st, err := newSoloLiveState(m, m.Quests["q-test"], 0, baseIn.Cards[:], false, 0)
		if err != nil {
			t.Fatal(err)
		}
		for stType := int32(1); stType <= 10; stType++ {
			st.active[0] = append(st.active[0], soloContribution{
				effect: OpeningStatusEffect{StatusType: stType, Grade: 1, MaxGrade: 20, RemainingCharts: 20},
			})
		}
		st.reprojectCard(0)
		ctx := st.triggerContext("detail", 0, 2, 0, false, [2]bool{}, [2]bool{})
		ef9 := openingEfficacy{ID: "ef-score_get_by_strength_effect_count-3600-chart_dependence", Type: 9}
		pe9, err := parseSoloEfficacy(ef9, m)
		if err != nil {
			t.Fatal(err)
		}
		lv := TransitionSkillLevel{}
		got9, err := st.computeSkillDetailScore(2, 0, lv, pe9, ctx, 0, false, 1000, 1000)
		if err != nil {
			t.Fatal(err)
		}
		// Capped at 9 effects: float64(3600) * (1.0 + 1260.0/1000.0) truncates to 8135 -> 102*8135 = 829770.
		if got9 != 829770 {
			t.Fatalf("eff9 with 10 effects (capped at 9, float64 rate=8135): got score=%d, want 829770", got9)
		}
		st.active[0] = append(st.active[0], soloContribution{
			effect:   OpeningStatusEffect{StatusType: 59, Grade: 1, MaxGrade: 1, RemainingCharts: 20},
			capDelta: 10,
		})
		st.reprojectCard(0)
		gotCapOpened, err := st.computeSkillDetailScore(2, 0, lv, pe9, ctx, 0, false, 1000, 1000)
		if err != nil {
			t.Fatal(err)
		}
		// Status 59 with delta 10 raises limit to 19, so all 10 strength statuses count: 3600*(1+1.4)=8640 -> 102*8640 = 881280.
		if gotCapOpened != 881280 {
			t.Fatalf("eff9 with Status 59 limit break: got score=%d, want 881280", gotCapOpened)
		}

		st36, err := newSoloLiveState(m, m.Quests["q-test"], 0, baseIn.Cards[:], false, 0)
		if err != nil {
			t.Fatal(err)
		}
		st36.active[0] = []soloContribution{{
			effect: OpeningStatusEffect{StatusType: 19, Grade: 6, Value: 450, MaxGrade: 20, RemainingCharts: 20},
		}}
		st36.reprojectCard(0)
		ef36 := openingEfficacy{ID: "ef-score_get_by_status_effect_type_grade-dance_boost-4500-chart_dependence", Type: 36}
		pe36, err := parseSoloEfficacy(ef36, m)
		if err != nil {
			t.Fatal(err)
		}
		got36, err := st36.computeSkillDetailScore(2, 0, lv, pe36, ctx, 0, false, 1000, 1000)
		if err != nil {
			t.Fatal(err)
		}
		if got36 != 624138 {
			t.Fatalf("eff36 G6 dance_boost 4500: got score=%d, want 624138", got36)
		}
	})

	t.Run("pre_main_sees_eligible_main_slot_and_live_bonus_trigger_rules", func(t *testing.T) {
		setup := func(withCooldown Integer, lbTriggerID string, lbLimit Integer, lbCT Integer) SoloLiveResult {
			m := testSoloMasterBase()
			m.MusicCharts["chart-test"] = []TransitionMusicChart{
				{ID: "chart-test", Number: 1, Type: 2, Position: 1},
				{ID: "chart-test", Number: 2, Type: 1},
			}
			m.Triggers["tg-before_active"] = PlainSkillDetailTrigger{ID: "tg-before_active", Type: 5}
			m.Triggers["tg-beat"] = PlainSkillDetailTrigger{ID: "tg-beat", Type: 1}
			addSoloSkill(&m, "sk-main", 2, 1000, openingEfficacy{ID: "ef-score_get-1000-chart_dependence", Type: 1})
			addSoloSkill(&m, "sk-pre", 3, 1000, openingEfficacy{
				ID: "ef-vocal_up-2-target-self-20", Type: 14, Grade: 2, MaxGrade: 20, SkillTargetID: "target-self",
			})
			skp := m.Skills["sk-pre"]
			skp.Levels[0].TriggerID = "tg-before_active"
			m.Skills[skp.ID] = skp

			addSoloSkill(&m, "sk-lb", 3, 1000, openingEfficacy{
				ID: "ef-score_up-2-target-all-20", Type: 16, Grade: 2, MaxGrade: 20, SkillTargetID: "target-all",
			})
			sklb := m.Skills["sk-lb"]
			sklb.Levels[0].TriggerID = lbTriggerID
			sklb.Levels[0].LimitCount = lbLimit
			sklb.Levels[0].CoolTime = lbCT
			m.Skills[sklb.ID] = sklb
			q := m.Quests["q-test"]
			q.LiveBonusGroupID = "lb-grp"
			m.Quests[q.ID] = q
			m.LiveBonusGroups = map[string][]string{"lb-grp": {"lb-1"}}
			m.LiveBonuses = map[string]LiveBonusRow{"lb-1": {ID: "lb-1", LiveAbilityID: "lba-1", LiveAbilityLevel: 1}}
			m.LiveAbilities = map[string]LiveAbilityRow{"lba-1": {ID: "lba-1", Levels: []LiveAbilityLevelRow{{Level: 1, Type: 13, SkillID: "sk-lb"}}}}

			in := testSoloBaseInput(1000, 50)
			in.Cards[0].Skills = []ProvidedInitialLiveSkill{
				{SkillID: "sk-main", SkillLevel: 1, Status: OpeningSkillStatus{SkillIndex: 1, RemainCount: 2, CoolTime: withCooldown}},
			}
			in.Cards[1].Skills = []ProvidedInitialLiveSkill{
				{SkillID: "sk-pre", SkillLevel: 1, Status: OpeningSkillStatus{SkillIndex: 1001, RemainCount: 2}},
			}
			res, err := EvaluateSoloLive(in, m)
			if err != nil {
				t.Fatalf("EvaluateSoloLive failed: %v", err)
			}
			return res
		}
		// Empty-trigger LiveBonus fires in chart 1 pre_main even when main is eligible, and reactivates in post_main when CT=1 ticks to 0.
		emptyRes := setup(0, "", 2, 1)
		if len(emptyRes.Charts[0].Passives) != 3 ||
			emptyRes.Charts[0].Passives[0].CardIndex != 999 || emptyRes.Charts[0].Passives[0].Phase != "pre_main" ||
			emptyRes.Charts[0].Passives[1].SkillIndex != 1001 || emptyRes.Charts[0].Passives[1].Phase != "pre_main" ||
			emptyRes.Charts[0].Passives[2].CardIndex != 999 || emptyRes.Charts[0].Passives[2].Phase != "post_main" {
			t.Fatalf("expected empty-trigger LiveBonus in chart 1 pre_main and post_main reactivation when CT hits 0, got %+v", emptyRes.Charts[0].Passives)
		}

		// Triggered LiveBonus (Type 1) defers past chart 1 pre_main when main is eligible, firing on chart 2 pre_main instead.
		trigRes := setup(0, "tg-beat", 1, 0)
		if len(trigRes.Charts[0].Passives) != 1 || trigRes.Charts[0].Passives[0].SkillIndex != 1001 || trigRes.Charts[0].Passives[0].Phase != "pre_main" {
			t.Fatalf("expected only tg-before_active in chart 1 pre_main when main is eligible, got %+v", trigRes.Charts[0].Passives)
		}
		if len(trigRes.Charts[1].Passives) != 1 || trigRes.Charts[1].Passives[0].CardIndex != 999 || trigRes.Charts[1].Passives[0].Phase != "pre_main" {
			t.Fatalf("expected triggered LiveBonus deferred past chart 1 to chart 2 pre_main, got %+v", trigRes.Charts[1].Passives)
		}

		// When main is blocked on chart 1 (effIdx=0), tg-before_active skips and triggered LiveBonus fires in chart 1 pre_main.
		blockedRes := setup(5, "tg-beat", 1, 0)
		if len(blockedRes.Charts[0].Passives) != 1 || blockedRes.Charts[0].Passives[0].CardIndex != 999 || blockedRes.Charts[0].Passives[0].Phase != "pre_main" {
			t.Fatalf("when main is blocked, expected tg-before_active skipped and LiveBonus in chart 1 pre_main, got %+v", blockedRes.Charts[0].Passives)
		}
		if len(blockedRes.Charts[1].Passives) != 0 {
			t.Fatalf("expected 1-use LiveBonus exhausted on chart 2 after firing on blocked chart 1, got %+v", blockedRes.Charts[1].Passives)
		}

		// tg-someone_recovered (Trigger Type 26) LiveBonus runs AFTER card/photo passives in post_main and populates target-trigger with recovered slot.
		mRec := testSoloMasterBase()
		mRec.MusicCharts["chart-test"] = []TransitionMusicChart{{ID: "chart-test", Number: 1, Type: 1}}
		mRec.Triggers["tg-someone_recovered"] = PlainSkillDetailTrigger{ID: "tg-someone_recovered", Type: 26}
		mRec.Targets["target-trigger"] = openingTarget{ID: "target-trigger", Type: 13}
		addSoloSkill(&mRec, "sk-heal", 3, 1000, openingEfficacy{
			ID: "ef-fix_stamina_recovery-500-target-self", Type: 23, SkillTargetID: "target-self",
		})
		addSoloSkill(&mRec, "sk-lb-rec", 3, 1000, openingEfficacy{
			ID: "ef-score_up-2-target-trigger-20", Type: 16, Grade: 2, MaxGrade: 20, SkillTargetID: "target-trigger",
		})
		sklbRec := mRec.Skills["sk-lb-rec"]
		sklbRec.Levels[0].TriggerID = "tg-someone_recovered"
		sklbRec.Levels[0].LimitCount = 1
		mRec.Skills[sklbRec.ID] = sklbRec
		qRec := mRec.Quests["q-test"]
		qRec.LiveBonusGroupID = "lb-grp-rec"
		mRec.Quests[qRec.ID] = qRec
		mRec.LiveBonusGroups = map[string][]string{"lb-grp-rec": {"lb-rec"}}
		mRec.LiveBonuses = map[string]LiveBonusRow{"lb-rec": {ID: "lb-rec", LiveAbilityID: "lba-rec", LiveAbilityLevel: 1}}
		mRec.LiveAbilities = map[string]LiveAbilityRow{"lba-rec": {ID: "lba-rec", Levels: []LiveAbilityLevelRow{{Level: 1, Type: 13, SkillID: "sk-lb-rec"}}}}
		inRec := testSoloBaseInput(1000, 50)
		inRec.Cards[2].Stamina = 500
		inRec.Cards[2].MaxStamina = 2000
		inRec.Cards[2].Skills = []ProvidedInitialLiveSkill{
			{SkillID: "sk-heal", SkillLevel: 1, Status: OpeningSkillStatus{SkillIndex: 3, RemainCount: 1}},
		}
		resRec, err := EvaluateSoloLive(inRec, mRec)
		if err != nil {
			t.Fatalf("EvaluateSoloLive(tg-someone_recovered) failed: %v", err)
		}
		if len(resRec.Charts[0].Passives) != 2 ||
			resRec.Charts[0].Passives[0].CardIndex != 3 ||
			resRec.Charts[0].Passives[1].CardIndex != 999 || resRec.Charts[0].Passives[1].Phase != "post_main" {
			t.Fatalf("expected sk-heal on card 3 before tg-someone_recovered LiveBonus in post_main, got %+v", resRec.Charts[0].Passives)
		}
		if len(resRec.Charts[0].Passives[1].Details) != 1 || !reflect.DeepEqual(resRec.Charts[0].Passives[1].Details[0].TargetSlots, []int32{3}) {
			t.Fatalf("expected target-trigger on tg-someone_recovered LiveBonus to hit recovered card 3, got %+v", resRec.Charts[0].Passives[1].Details)
		}
	})

	t.Run("solo_audience_runtime_equal_base_and_bidirectional_redistribution", func(t *testing.T) {
		m := testSoloMasterBase()
		m.AudienceAdv = append(m.AudienceAdv, skillScoreAdvantage{ID: "aud-1", AudienceAmount: 30, AdvantagePermille: 1003})
		in100 := testSoloBaseInput(100, 50)
		st, err := newSoloLiveState(m, m.Quests["q-test"], 0, in100.Cards[:], false, 0)
		if err != nil {
			t.Fatal(err)
		}
		// Synthetic cap=100 proportional ceil: unequal CardCandidates ignored, Status 11 (+650, v2=79) + Status 1006 (-300, v2=21).
		// Proportional ceil on equal base gives slot 0 seat >= 30 (adv=1003, not 29->1002) and directBonus=100 -> 1103.
		st.cardCandidates = []Integer{20000, 20100, 20000, 20200, 20050}
		st.active[0] = []soloContribution{{unit1: 50, effect: OpeningStatusEffect{StatusType: 11, Grade: 13, MaxGrade: 20, Value: 650, Value2: 79, RemainingCharts: 10}}}
		st.active[4] = []soloContribution{{unit1: 50, effect: OpeningStatusEffect{StatusType: 1006, Grade: 6, MaxGrade: 20, Value: 300, Value2: 21, RemainingCharts: 10}}}
		st.reprojectCard(0)
		st.reprojectCard(4)
		adv0, dir0 := st.audienceFactor(0, 100)
		if adv0 != 1003 || dir0 != 100 {
			t.Fatalf("cap=100 proportional ceil: got (adv=%d, dir=%d), want (1003, 100)", adv0, dir0)
		}

		// Solo Status 1006 only (sumRaw < totalAud): unoccupied seats redistribute proportionally to allies.
		in1000 := testSoloBaseInput(1000, 50)
		stStealth, err := newSoloLiveState(m, m.Quests["q-test"], 0, in1000.Cards[:], false, 0)
		if err != nil {
			t.Fatal(err)
		}
		stStealth.active[0] = []soloContribution{{unit1: 50, effect: OpeningStatusEffect{StatusType: 1006, Grade: 4, MaxGrade: 20, Value: 200, Value2: 15, RemainingCharts: 10}}}
		stStealth.reprojectCard(0)
		advAlly, dirAlly := stStealth.audienceFactor(1, 1000)
		// raw=[160, 200, 200, 200, 200], sum=960 < 1000 -> slot 1 ceil(200*1000/960)=209 -> aud-1(>=200)=1020, plus stealth Value2=15.
		if advAlly != 1020 || dirAlly != 15 {
			t.Fatalf("Solo Status 1006 redistribution (< totalAud): got (adv=%d, dir=%d), want (1020, 15)", advAlly, dirAlly)
		}
		// Battle retains > totalAud scaling only until Battle runtime redistribution is separately verified.
		in10 := append([]SoloCardInput(nil), in1000.Cards[:]...)
		in10 = append(in10, in1000.Cards[:]...)
		stBattle, err := newSoloLiveState(m, m.Quests["q-test"], 0, in10, true, 0)
		if err != nil {
			t.Fatal(err)
		}
		stBattle.active[0] = []soloContribution{{unit1: 50, effect: OpeningStatusEffect{StatusType: 1006, Grade: 4, MaxGrade: 20, Value: 200, Value2: 15, RemainingCharts: 10}}}
		stBattle.reprojectCard(0)
		if gotB, dirB := stBattle.audienceFactor(0, 1000); gotB != 1005 || dirB != 0 {
			t.Fatalf("Battle Stealth behavior unexpected: got (%d, %d), want (1005, 0)", gotB, dirB)
		}
	})
}

func TestRegressionZeroCardAudienceSeatHandling(t *testing.T) {
	m := testSoloMasterBase()
	m.AudienceAdv = append(m.AudienceAdv,
		skillScoreAdvantage{ID: "aud-1", AudienceAmount: 1, AdvantagePermille: 1005},
		skillScoreAdvantage{ID: "aud-1", AudienceAmount: 100, AdvantagePermille: 1010},
		skillScoreAdvantage{ID: "aud-1", AudienceAmount: 200, AdvantagePermille: 1020},
		skillScoreAdvantage{ID: "aud-1", AudienceAmount: 250, AdvantagePermille: 1025},
	)
	addSoloSkill(&m, "sk-eff4", 2, 1000, openingEfficacy{ID: "ef-score_get-less_fan-1000", Type: 4})
	m.MusicCharts["chart-test"] = []TransitionMusicChart{
		{ID: "chart-test", Number: 1, Type: 1},
		{ID: "chart-test", Number: 2, Type: 2, Position: 1},
	}

	baseCards := testSoloBaseInput(1000, 100).Cards
	for i := range baseCards {
		baseCards[i].Vocal = 10000
		baseCards[i].Dance = 10000
		baseCards[i].Visual = 10000
		baseCards[i].Skills = []ProvidedInitialLiveSkill{{SkillID: "sk-eff4", SkillLevel: 1, Status: OpeningSkillStatus{SkillIndex: 1, RemainCount: 2}}}
	}

	// 1. Unit seatAudience & audienceFactor: [0, 250, 250, 250, 250] keeps slot 0 at 0 (not fallback 200).
	stZero, err := newSoloLiveState(m, m.Quests["q-test"], 0, baseCards[:], false, 0)
	if err != nil {
		t.Fatal(err)
	}
	stZero.cardAudiences = []Integer{0, 250, 250, 250, 250}
	if got := stZero.seatAudience(0, 1000); got != 0 {
		t.Fatalf("seatAudience(0) with explicit zero seat = %d, want 0", got)
	}
	if adv0, _ := stZero.audienceFactor(0, 1000); adv0 != 1000 {
		t.Fatalf("audienceFactor(0) with explicit zero seat = %d, want 1000", adv0)
	}
	if adv1, _ := stZero.audienceFactor(1, 1000); adv1 != 1025 {
		t.Fatalf("audienceFactor(1) with seat 250 = %d, want 1025", adv1)
	}

	// 2. Fixed-seed Solo EvaluateSoloLive: moving 1 audience into slot 0 ([0,250,250,250,250] -> [1,249,250,250,250])
	// increases slot 0 Beat score (audienceFactor 1000 -> 1005) and lowers eff 4 score (less-fan advantage).
	boolPtr := func(v bool) *bool { return &v }
	runWithSeats := func(seats [5]Integer, explicit bool, seed int64) SoloLiveResult {
		in := SoloLiveInput{
			QuestID: "q-test", TotalAudience: 1000, BeatRatePermille: 100, RNGSeed: seed,
			Cards: baseCards, CardAudiences: seats, HasCardAudiences: explicit,
			Decisions: map[int64]SoloChartDecision{
				1: {Beats: []SoloBeatDecision{
					{CardIndex: 1, Critical: false, DrawPermil: 1000},
					{CardIndex: 2, Critical: false, DrawPermil: 1000},
					{CardIndex: 3, Critical: false, DrawPermil: 1000},
					{CardIndex: 4, Critical: false, DrawPermil: 1000},
					{CardIndex: 5, Critical: false, DrawPermil: 1000},
				}},
				2: {Main: &SoloSkillDecision{Fired: boolPtr(true), Critical: boolPtr(false), DrawPermil: 1000}},
			},
		}
		res, err := EvaluateSoloLive(in, m)
		if err != nil {
			t.Fatalf("EvaluateSoloLive failed for %v: %v", seats, err)
		}
		return res
	}
	resZero := runWithSeats([5]Integer{0, 250, 250, 250, 250}, true, 7)
	resOne := runWithSeats([5]Integer{1, 249, 250, 250, 250}, true, 7)
	resOmitted := runWithSeats([5]Integer{0, 0, 0, 0, 0}, false, 7)
	resAllZero := runWithSeats([5]Integer{0, 0, 0, 0, 0}, true, 7)

	b0Zero := resZero.Charts[0].Beats[0].Score
	b0One := resOne.Charts[0].Beats[0].Score
	b0Omitted := resOmitted.Charts[0].Beats[0].Score
	b0AllZero := resAllZero.Charts[0].Beats[0].Score
	if !(b0One > b0Zero) || !(b0Omitted > b0Zero) || b0AllZero != b0Zero {
		t.Fatalf("expected b0One > b0Zero and b0Omitted > b0Zero and b0AllZero == b0Zero, got zero=%d one=%d omitted=%d allZero=%d",
			b0Zero, b0One, b0Omitted, b0AllZero)
	}
	eff4Zero := resZero.Charts[1].MainSkill.Score
	eff4One := resOne.Charts[1].MainSkill.Score
	eff4Omitted := resOmitted.Charts[1].MainSkill.Score
	// With explicit 0 seat, eff4 gets maximum less-fan boost (1 + 0.45*1^2 = 1450 permil) with audF=1000 -> 14500,
	// whereas omitted falls back to seat 200 (share=200‰ -> rem=800 -> rate=12880, audF=1020 -> 13137).
	if eff4Zero != 14500 || eff4Omitted != 13137 || eff4Zero == eff4One {
		t.Fatalf("unexpected eff4 scores across zero/one/omitted seats: zero=%d one=%d omitted=%d", eff4Zero, eff4One, eff4Omitted)
	}
	// Isolating eff4 rate without aud=1 jump in AudienceAdv: [0,250,250,250,250] > [1,249,250,250,250] > [200,...].
	mFlatAdv := testSoloMasterBase()
	mFlatAdv.Efficacies = m.Efficacies
	mFlatAdv.Skills = m.Skills
	mFlatAdv.MusicCharts = m.MusicCharts
	inFlatZero := SoloLiveInput{
		QuestID: "q-test", TotalAudience: 1000, BeatRatePermille: 100, RNGSeed: 7,
		Cards: baseCards, CardAudiences: [5]Integer{0, 250, 250, 250, 250}, HasCardAudiences: true,
		Decisions: map[int64]SoloChartDecision{
			1: {Beats: []SoloBeatDecision{{CardIndex: 1, DrawPermil: 1000}, {CardIndex: 2, DrawPermil: 1000}, {CardIndex: 3, DrawPermil: 1000}, {CardIndex: 4, DrawPermil: 1000}, {CardIndex: 5, DrawPermil: 1000}}},
			2: {Main: &SoloSkillDecision{Fired: boolPtr(true), Critical: boolPtr(false), DrawPermil: 1000}},
		},
	}
	rFlatZero, err := EvaluateSoloLive(inFlatZero, mFlatAdv)
	if err != nil {
		t.Fatal(err)
	}
	inFlatOne := inFlatZero
	inFlatOne.CardAudiences = [5]Integer{1, 249, 250, 250, 250}
	rFlatOne, err := EvaluateSoloLive(inFlatOne, mFlatAdv)
	if err != nil {
		t.Fatal(err)
	}
	if !(rFlatZero.Charts[1].MainSkill.Score > rFlatOne.Charts[1].MainSkill.Score) {
		t.Fatalf("expected isolated eff4 zero-seat=%d > one-seat=%d", rFlatZero.Charts[1].MainSkill.Score, rFlatOne.Charts[1].MainSkill.Score)
	}

	// 3. Direct JSON Unmarshal detects explicit all-zero `[0,0,0,0,0]` vs omitted, and rejects negative seats.
	var decodedAllZero, decodedNeg SoloLiveInput
	if err := json.Unmarshal([]byte(`{"quest_id":"q-test","total_audience_amount":1000,"beat_rate_permille":100,"card_audiences":[0,0,0,0,0]}`), &decodedAllZero); err != nil {
		t.Fatal(err)
	}
	if !decodedAllZero.HasCardAudiences {
		t.Fatalf("expected JSON unmarshal of explicit all-zero card_audiences to set HasCardAudiences=true")
	}
	if err := json.Unmarshal([]byte(`{"quest_id":"q-test","total_audience_amount":1000,"beat_rate_permille":100,"card_audiences":[-1,250,250,250,250]}`), &decodedNeg); err != nil {
		t.Fatal(err)
	}
	decodedNeg.Cards = baseCards
	if _, err := EvaluateSoloLive(decodedNeg, m); err == nil {
		t.Fatalf("expected negative card_audiences seat to fail validation")
	}

	// 4. Battle input keeps explicit zero seat on slot 0 cleanly.
	bIn := testBattleBaseInput(&m, []TransitionMusicChart{{ID: "chart-test", Number: 1, Type: 1}})
	bIn.CardAudiences = [10]Integer{0, 125, 125, 125, 125, 100, 100, 100, 100, 100}
	bIn.HasCardAudiences = true
	bIn.Decisions = map[int64]BattleChartDecision{
		1: {Beats: func() []SoloBeatDecision {
			bs := make([]SoloBeatDecision, 10)
			for i := 0; i < 10; i++ {
				bs[i] = SoloBeatDecision{CardIndex: int32(i + 1), Critical: false, DrawPermil: 1000}
			}
			return bs
		}()},
	}
	bResZero, err := SimulateBattleLive(bIn, m)
	if err != nil {
		t.Fatal(err)
	}
	bIn.CardAudiences[0] = 1
	bIn.CardAudiences[1] = 124
	bResOne, err := SimulateBattleLive(bIn, m)
	if err != nil {
		t.Fatal(err)
	}
	if !(bResOne.Charts[0].Beats[0].Score > bResZero.Charts[0].Beats[0].Score) {
		t.Fatalf("expected Battle slot 0 zero-seat beat %d < one-seat beat %d", bResZero.Charts[0].Beats[0].Score, bResOne.Charts[0].Beats[0].Score)
	}
}

func TestRegressionEff113AndStatus59ParsingAndBoundaries(t *testing.T) {
	m := testSoloMasterBase()
	// 1) MasterDB eff 113 parsing (Grade/MaxGrade=0, parameterized delta in ID, duration in Description).
	ef113Delta10 := openingEfficacy{
		ID:            "ef-score_get_by_strength_effect_count_limit_increase-10-target-center-chart_dependence-21",
		Type:          113,
		Grade:         0,
		MaxGrade:      0,
		SkillTargetID: "target-center",
		Description:   "センターの強化効果数参照の上限を10増加[21ビート]",
	}
	pe10, err := parseSoloEfficacy(ef113Delta10, m)
	if err != nil {
		t.Fatalf("parseSoloEfficacy(eff 113 delta=10): %v", err)
	}
	if pe10.category != soloCatStatus || pe10.mech.statusType != 59 || pe10.amount != 10 || pe10.duration != 21 {
		t.Fatalf("unexpected eff 113 parse result: %+v", pe10)
	}

	ef113Delta6 := openingEfficacy{
		ID:            "ef-score_get_by_strength_effect_count_limit_increase-6-target-self-chart_dependence-29",
		Type:          113,
		SkillTargetID: "target-self",
		Description:   "自分の強化効果数参照の上限を6増加[29ビート]",
	}
	pe6, err := parseSoloEfficacy(ef113Delta6, m)
	if err != nil {
		t.Fatalf("parseSoloEfficacy(eff 113 delta=6): %v", err)
	}
	if pe6.amount != 6 || pe6.duration != 29 || pe6.mech.statusType != 59 {
		t.Fatalf("unexpected eff 113 delta=6 parse result: %+v", pe6)
	}

	// Malformed or missing SkillTargetID eff 113 rows must fail closed (never fall back to duration 21 or default 20).
	for _, bad := range []openingEfficacy{
		{ID: "ef-score_get_by_strength_effect_count_limit_increase-target-center-chart_dependence-21", Type: 113, SkillTargetID: "target-center"},
		{ID: "ef-score_get_by_strength_effect_count_limit_increase-0-target-center-chart_dependence-21", Type: 113, SkillTargetID: "target-center"},
		{ID: "10-target-center-chart_dependence-21", Type: 113, SkillTargetID: "target-center"},
		{ID: ef113Delta10.ID, Type: 113, SkillTargetID: ""},
	} {
		if _, err := parseSoloEfficacy(bad, m); err == nil {
			t.Fatalf("expected error for malformed eff 113 %+v, got nil", bad)
		}
	}

	// 2) Unparameterized Status 59 (capDelta==0 && Value==0) must fail closed as unsupported, not assume limit=20.
	in := testSoloBaseInput(1000, 1000)
	ef9 := openingEfficacy{ID: "ef-score_get_by_strength_effect_count-1000-chart_dependence", Type: 9}
	pe9, err := parseSoloEfficacy(ef9, m)
	if err != nil {
		t.Fatal(err)
	}
	lv := TransitionSkillLevel{Level: 1, ProbabilityPermille: 1000, Details: []TransitionSkillDetail{{EfficacyID: ef9.ID}}}
	ctx := SoloTriggerContext{ChartIndex: 0, ChartType: 2, ActorSlot: 0}

	stNoDelta, err := newSoloLiveState(m, m.Quests["q-test"], 1, in.Cards[:], false, 1)
	if err != nil {
		t.Fatal(err)
	}
	stNoDelta.active[0] = []soloContribution{{
		effect: OpeningStatusEffect{StatusType: 59, RemainingCharts: 20},
	}}
	if _, err := stNoDelta.computeSkillDetailScore(2, 0, lv, pe9, ctx, 0, false, 1000, 1000); err == nil || !strings.Contains(err.Error(), "unsupported") {
		t.Fatalf("expected unsupported error for unparameterized status 59, got %v", err)
	}

	// 3) Parameterized boundary cases: distinct delta (10 -> limit=19 vs 6 -> limit=15),
	// exact clamp across n=18, 19, 20, 21 (proving 19 != 20), and Setting.StrengthSt[59] self-inclusion.
	evalBoundary := func(capPe soloParsedEfficacy, nOther int, includeStatus59InStrengthSt bool) Integer {
		t.Helper()
		mCase := testSoloMasterBase()
		for i := 1; i <= 25; i++ {
			mCase.StrengthSt[int32(200+i)] = true
		}
		if includeStatus59InStrengthSt {
			mCase.StrengthSt[59] = true
		}
		// Apply eff 113 through applySkillDetails on center slot (slot 0 == CardIndex 1).
		capSelfPe := capPe
		capSelfPe.target = openingTarget{ID: "target-self", Type: 1}
		st, err := newSoloLiveState(mCase, mCase.Quests["q-test"], 1, in.Cards[:], false, 1)
		if err != nil {
			t.Fatal(err)
		}
		if _, _, _, err := st.applySkillDetails(2, 0, 1, TransitionSkillLevel{
			Level: 1, ProbabilityPermille: 1000,
			Details: []TransitionSkillDetail{{EfficacyID: capSelfPe.efficacy.ID}},
		}, []soloParsedEfficacy{capSelfPe}, ctx, 0, false, 1000, 1000); err != nil {
			t.Fatalf("applySkillDetails(eff 113): %v", err)
		}
		for i := 1; i <= nOther; i++ {
			st.active[0] = append(st.active[0], soloContribution{
				effect: OpeningStatusEffect{StatusType: int32(200 + i), Grade: 1, MaxGrade: 1, RemainingCharts: 20},
			})
		}
		score, err := st.computeSkillDetailScore(2, 0, lv, pe9, ctx, 0, false, 1000, 1000)
		if err != nil {
			t.Fatal(err)
		}
		return score
	}

	// rate=1000, audFactor=1020, Vocal=100000 => 102 * (1000 * (1 + 0.14*n)).
	// delta=10 -> limit=19: n=18 => 102*3520=359040; n=19 => 102*3660=373320; n=20,21 => clamped at 19 (373320, not 387600).
	if got := evalBoundary(pe10, 18, false); got != 359040 {
		t.Fatalf("delta=10, 18 other strengths, StrengthSt[59]=false: got %d, want 359040", got)
	}
	if got := evalBoundary(pe10, 19, false); got != 373320 {
		t.Fatalf("delta=10, 19 other strengths, StrengthSt[59]=false: got %d, want 373320", got)
	}
	if got := evalBoundary(pe10, 20, false); got != 373320 {
		t.Fatalf("delta=10, 20 other strengths (clamped at 19), StrengthSt[59]=false: got %d, want 373320 (not 387600)", got)
	}
	if got := evalBoundary(pe10, 21, false); got != 373320 {
		t.Fatalf("delta=10, 21 other strengths (clamped at 19), StrengthSt[59]=false: got %d, want 373320", got)
	}

	// With MasterDB Setting.StatusEffectTypeStrengthList containing 59, status 59 itself adds 1 toward n:
	// 18 other + status 59 = 19 (vs 18 above); 19 other + status 59 = 20 clamped to 19.
	if got := evalBoundary(pe10, 18, true); got != 373320 {
		t.Fatalf("delta=10, 18 other strengths, StrengthSt[59]=true: got %d, want 373320", got)
	}
	if got := evalBoundary(pe10, 19, true); got != 373320 {
		t.Fatalf("delta=10, 19 other strengths, StrengthSt[59]=true: got %d, want 373320", got)
	}

	// delta=6 -> limit=15: 18 other strengths clamps at 15 => 102*(1000*(1+0.14*15))=102*3100=316200.
	if got := evalBoundary(pe6, 18, false); got != 316200 {
		t.Fatalf("delta=6, 18 other strengths (clamped at 15): got %d, want 316200", got)
	}

	// 4) End-to-end EvaluateSoloLive using MasterDB Grade=0 eff 113 with target-center -> card 1 StatusType 59 active.
	mE2E := testSoloMasterBase()
	mE2E.StrengthSt[59] = true
	mE2E.MusicCharts["chart-test"] = []TransitionMusicChart{
		{ID: "chart-test", Number: 1, Type: 2, Position: 2},
		{ID: "chart-test", Number: 2, Type: 2, Position: 1},
	}
	addSoloSkill(&mE2E, "sk-cap113", 2, 1000, ef113Delta10)
	addSoloSkill(&mE2E, "sk-eff9", 2, 1000, ef9)
	e2eIn := testSoloBaseInput(1000, 1000)
	e2eIn.Cards[1].Skills = []ProvidedInitialLiveSkill{{SkillID: "sk-cap113", SkillLevel: 1, Status: OpeningSkillStatus{SkillIndex: 1, RemainCount: 2}}}
	e2eIn.Cards[0].Skills = []ProvidedInitialLiveSkill{{SkillID: "sk-eff9", SkillLevel: 1, Status: OpeningSkillStatus{SkillIndex: 1, RemainCount: 2}}}
	boolPtr := func(v bool) *bool { return &v }
	e2eIn.Decisions = map[int64]SoloChartDecision{
		1: {Main: &SoloSkillDecision{Fired: boolPtr(true), Critical: boolPtr(false), DrawPermil: 1000}},
		2: {Main: &SoloSkillDecision{Fired: boolPtr(true), Critical: boolPtr(false), DrawPermil: 1000}},
	}
	resE2E, err := EvaluateSoloLive(e2eIn, mE2E)
	if err != nil {
		t.Fatalf("EvaluateSoloLive(eff 113 -> eff 9): %v", err)
	}
	// At chart 2, card 1 has only Status 59 (counted once since StrengthSt[59]=true): 102*(1000*1.14) = 116280.
	if got := resE2E.Charts[1].MainSkill.Score; got != 116280 {
		t.Fatalf("EvaluateSoloLive eff 113 + eff 9 score: got %d, want 116280", got)
	}
}

func TestRegressionRereview1PerTermDraws(t *testing.T) {
	m := testSoloMasterBase()
	m.Triggers["tg-status-visual_up"] = PlainSkillDetailTrigger{ID: "tg-status-visual_up", Type: 10}
	m.Triggers["tg-live_start"] = PlainSkillDetailTrigger{ID: "tg-live_start", Type: 2}
	m.Quests["q-test"] = SoloQuest{
		ID: "q-test", MusicID: "m-test", MusicChartPatternID: "chart-test",
		Position1AttributeType: 3, Position2AttributeType: 3, Position3AttributeType: 3, Position4AttributeType: 3, Position5AttributeType: 3,
		BeatDanceWeightPermil: 1000, BeatVocalWeightPermil: 1000, BeatVisualWeightPermil: 1000,
		ActiveSkillWeightPermil: 1000, SpecialSkillWeightPermil: 1000, MaxCapacity: 1000, ClearScore: 1,
	}
	m.MusicCharts["chart-test"] = []TransitionMusicChart{
		{ID: "chart-test", Number: 1, Type: 2, Position: 2},
		{ID: "chart-test", Number: 2, Type: 3, Position: 1},
	}
	// Dual scoring main skill modeled on eff 9 + conditional eff 1.
	addSoloSkill(&m, "sk-vis-up", 2, 1000, openingEfficacy{
		ID: "ef-vis_up-2-target-all-20", Type: 15, Grade: 2, MaxGrade: 10, SkillTargetID: "target-all",
	})
	m.Efficacies["ef-score_get_str-10000"] = openingEfficacy{ID: "ef-score_get_str-10000", Type: 9}
	m.Efficacies["ef-score_get-7800"] = openingEfficacy{ID: "ef-score_get-7800", Type: 1}
	m.Skills["sk-dual-score"] = TransitionSkill{
		ID: "sk-dual-score", CategoryType: 1,
		Levels: []TransitionSkillLevel{{
			Level: 1, ProbabilityPermille: 1000,
			Details: []TransitionSkillDetail{
				{EfficacyID: "ef-score_get_str-10000"},
				{EfficacyID: "ef-score_get-7800", TriggerID: "tg-status-visual_up"},
			},
		}},
	}
	// Passive combining Status 23 grant + explicit score detail + another card with Status 23 implicit + explicit score.
	addSoloSkill(&m, "sk-grant23", 3, 1000, openingEfficacy{
		ID: "ef-score_gain_up-5-target-self-20", Type: 61, Grade: 5, MaxGrade: 20, SkillTargetID: "target-self",
	})
	skg := m.Skills["sk-grant23"]
	skg.Levels[0].TriggerID = "tg-live_start"
	m.Skills[skg.ID] = skg
	addSoloSkill(&m, "sk-p-dual", 3, 1000, openingEfficacy{
		ID: "ef-score_get-650-chart_dependence", Type: 1,
	})

	base := testSoloBaseInput(1000, 50)
	base.IncludeDrawSpectrum = true
	base.Cards[0].Skills = []ProvidedInitialLiveSkill{
		{SkillID: "sk-dual-score", SkillLevel: 1, Status: OpeningSkillStatus{SkillIndex: 1, RemainCount: 2}},
		{SkillID: "sk-grant23", SkillLevel: 1, Status: OpeningSkillStatus{SkillIndex: 3, RemainCount: 2}},
		{SkillID: "sk-p-dual", SkillLevel: 1, Status: OpeningSkillStatus{SkillIndex: 1001, RemainCount: 2}},
	}
	base.Cards[1].Skills = []ProvidedInitialLiveSkill{
		{SkillID: "sk-vis-up", SkillLevel: 1, Status: OpeningSkillStatus{SkillIndex: 2, RemainCount: 2}},
	}

	// 1) Controlled JSON replay with split draws: main (1009, 1022) and passive (implicit 968, detail:1 997).
	decJSON := []byte(`{
		"1": {"main": {"fired": true, "critical": false, "draw_permille": 1000},
		      "passives": [
		        {"card_index": 1, "skill_index": 3, "phase": "pre_main", "activated": true},
		        {"card_index": 1, "skill_index": 1001, "phase": "pre_main", "activated": true, "critical": false, "implicit_draw_permille": 968, "detail_draw_permilles": {"1": 997}}
		      ]},
		"2": {"main": {"fired": true, "critical": false, "detail_draw_permilles": {"1": 1009, "2": 1022}}}
	}`)
	var decs map[int64]SoloChartDecision
	if err := json.Unmarshal(decJSON, &decs); err != nil {
		t.Fatalf("unmarshal split-draw decisions: %v", err)
	}
	in := base
	in.Decisions = decs
	res, err := EvaluateSoloLive(in, m)
	if err != nil {
		t.Fatalf("EvaluateSoloLive split replay failed: %v", err)
	}
	// Check chart 2 main details match DrawScores[1009-950] and DrawScores[1022-950], with distinct draw_group labels.
	ms := res.Charts[1].MainSkill
	if ms == nil || len(ms.Details) != 2 {
		t.Fatalf("expected 2 scoring details on chart 2 main, got %+v", ms)
	}
	if ms.Details[0].DrawGroup != "detail:1" || ms.Details[1].DrawGroup != "detail:2" {
		t.Fatalf("expected detail:1 and detail:2 draw_group, got %q and %q", ms.Details[0].DrawGroup, ms.Details[1].DrawGroup)
	}
	if want0, got0 := ms.Details[0].DrawScores[1009-950], ms.Details[0].Score; got0 != want0 {
		t.Fatalf("detail 1 at 1009: got %d, want %d", got0, want0)
	}
	if want1, got1 := ms.Details[1].DrawScores[1022-950], ms.Details[1].Score; got1 != want1 {
		t.Fatalf("detail 2 at 1022: got %d, want %d", got1, want1)
	}
	if ms.Score != ms.Details[0].Score+ms.Details[1].Score {
		t.Fatalf("main score %d != sum of independent details %d + %d", ms.Score, ms.Details[0].Score, ms.Details[1].Score)
	}

	// Check chart 1 passive 1001 matches ImplicitDrawScores[968-950] and Details[0].DrawScores[997-950].
	var p1001 *SoloSkillResult
	for i := range res.Charts[0].Passives {
		if res.Charts[0].Passives[i].SkillIndex == 1001 {
			p1001 = &res.Charts[0].Passives[i]
			break
		}
	}
	if p1001 == nil || len(p1001.Details) != 1 {
		t.Fatalf("expected passive 1001 with 1 detail, got %+v", p1001)
	}
	if p1001.ImplicitDrawGroup != "implicit" || p1001.Details[0].DrawGroup != "detail:1" {
		t.Fatalf("expected implicit and detail:1 groups, got %q and %q", p1001.ImplicitDrawGroup, p1001.Details[0].DrawGroup)
	}
	if wantImp, gotImp := p1001.ImplicitDrawScores[968-950], p1001.ImplicitScore; gotImp != wantImp {
		t.Fatalf("passive implicit at 968: got %d, want %d", gotImp, wantImp)
	}
	if wantDet, gotDet := p1001.Details[0].DrawScores[997-950], p1001.Details[0].Score; gotDet != wantDet {
		t.Fatalf("passive detail 1 at 997: got %d, want %d", gotDet, wantDet)
	}

	// 2) Autonomous mode must actually sample differing draws across multi-detail skills & passive implicit vs detail.
	sawMainSplit := false
	sawPassiveSplit := false
	for seed := int64(1); seed <= 20; seed++ {
		autoIn := base
		autoIn.RNGSeed = seed
		autoRes, err := EvaluateSoloLive(autoIn, m)
		if err != nil {
			t.Fatalf("autonomous seed %d failed: %v", seed, err)
		}
		am := autoRes.Charts[1].MainSkill
		if am != nil && len(am.Details) == 2 {
			d0 := findSpectrumDraw(am.Details[0].DrawScores, am.Details[0].Score)
			d1 := findSpectrumDraw(am.Details[1].DrawScores, am.Details[1].Score)
			if d0 >= 950 && d1 >= 950 && d0 != d1 {
				sawMainSplit = true
			}
		}
		for i := range autoRes.Charts[0].Passives {
			ap := &autoRes.Charts[0].Passives[i]
			if ap.SkillIndex == 1001 && len(ap.Details) == 1 && len(ap.ImplicitDrawScores) == 101 {
				di := findSpectrumDraw(ap.ImplicitDrawScores, ap.ImplicitScore)
				dd := findSpectrumDraw(ap.Details[0].DrawScores, ap.Details[0].Score)
				if di >= 950 && dd >= 950 && di != dd {
					sawPassiveSplit = true
				}
			}
		}
	}
	if !sawMainSplit || !sawPassiveSplit {
		t.Fatalf("expected autonomous RNG to produce distinct per-term draws, got main=%v passive=%v", sawMainSplit, sawPassiveSplit)
	}

	// 3) Out-of-range, non-existent detail_draw_permilles (999), non-score detail, and idle implicit_draw_permille must return InvalidInput.
	for idxCase, badDecJSON := range [][]byte{
		[]byte(`{"2": {"main": {"fired": true, "critical": false, "detail_draw_permilles": {"0": 1000}}}}`),
		[]byte(`{"2": {"main": {"fired": true, "critical": false, "detail_draw_permilles": {"1": 949}}}}`),
		[]byte(`{"2": {"main": {"fired": true, "critical": false, "detail_draw_permilles": {"2": 0}}}}`),
		[]byte(`{"2": {"main": {"fired": true, "critical": false, "detail_draw_permilles": {"1": 1009, "999": 1000}}}}`),
		[]byte(`{"2": {"main": {"fired": true, "critical": false, "detail_draw_permilles": {"3": 1000}}}}`),
		[]byte(`{"1": {"main": {"fired": true, "critical": false, "detail_draw_permilles": {"1": 1000}}}}`),
		[]byte(`{"1": {"passives": [{"card_index": 1, "skill_index": 3, "phase": "pre_main", "activated": true, "implicit_draw_permille": 1000}]}}`),
		[]byte(`{"1": {"passives": [{"card_index": 1, "skill_index": 1001, "phase": "pre_main", "activated": true, "implicit_draw_permille": 1051}]}}`),
		[]byte(`{"1": {"passives": [{"card_index": 1, "skill_index": 1001, "phase": "pre_main", "activated": true, "detail_draw_permilles": {"1": 1051}}]}}`),
		[]byte(`{"1": {"passives": [{"card_index": 1, "skill_index": 1001, "phase": "pre_main", "activated": true, "detail_draw_permilles": {"999": 1000}}]}}`),
	} {
		var badDecs map[int64]SoloChartDecision
		if err := json.Unmarshal(badDecJSON, &badDecs); err != nil {
			t.Fatalf("case %d unmarshal failed: %v", idxCase, err)
		}
		badIn := base
		badIn.Decisions = badDecs
		if _, err := EvaluateSoloLive(badIn, m); !IsInvalidInput(err) {
			t.Fatalf("case %d expected IsInvalidInput, got %v", idxCase, err)
		}
	}
	var badMainImp map[int64]SoloChartDecision
	if err := json.Unmarshal([]byte(`{"2": {"main": {"fired": true, "critical": false, "implicit_draw_permille": 1000}}}`), &badMainImp); !IsInvalidInput(err) {
		t.Fatalf("expected IsInvalidInput for main implicit_draw_permille, got %v", err)
	}
}

func findSpectrumDraw(spec []Integer, score Integer) Integer {
	for k, v := range spec {
		if v == score {
			return Integer(950 + k)
		}
	}
	return -1
}

// TestRegressionRereview6CardAudiencesRoundTripAndLength covers Issue #6:
// SoloLiveInput & BattleLiveInput JSON round-trip must preserve omitted vs explicit
// zero card_audiences and reject wrong-length arrays identically to the CLI.
func TestRegressionRereview6CardAudiencesRoundTripAndLength(t *testing.T) {
	m := testSoloMasterBase()
	m.MusicCharts["chart-test"] = []TransitionMusicChart{
		{ID: "chart-test", Number: 1, Type: 1},
	}

	// 1) Solo omitted card_audiences survives MarshalJSON -> UnmarshalJSON with identical Beat & Total scores.
	soloOmit := testSoloBaseInput(1000, 100)
	soloOmit.RNGSeed = 1
	soloOmit.Decisions = map[int64]SoloChartDecision{
		1: {Beats: []SoloBeatDecision{
			{CardIndex: 1, DrawPermil: 1000},
			{CardIndex: 2, DrawPermil: 1000},
			{CardIndex: 3, DrawPermil: 1000},
			{CardIndex: 4, DrawPermil: 1000},
			{CardIndex: 5, DrawPermil: 1000},
		}},
	}
	resDirect, err := EvaluateSoloLive(soloOmit, m)
	if err != nil {
		t.Fatal(err)
	}
	rawOmit, err := json.Marshal(soloOmit)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(rawOmit), `"card_audiences"`) {
		t.Fatalf("expected omitted card_audiences to be excluded from JSON, got %s", string(rawOmit))
	}
	var soloRound SoloLiveInput
	if err := json.Unmarshal(rawOmit, &soloRound); err != nil {
		t.Fatal(err)
	}
	if soloRound.HasCardAudiences {
		t.Fatalf("expected HasCardAudiences=false after round-trip, got true")
	}
	resRound, err := EvaluateSoloLive(soloRound, m)
	if err != nil {
		t.Fatal(err)
	}
	if resRound.TotalScore != resDirect.TotalScore || resRound.Charts[0].Beats[0].Score != resDirect.Charts[0].Beats[0].Score {
		t.Fatalf("Solo round-trip altered score: direct=(tot=%d beat0=%d), round=(tot=%d beat0=%d)",
			resDirect.TotalScore, resDirect.Charts[0].Beats[0].Score, resRound.TotalScore, resRound.Charts[0].Beats[0].Score)
	}

	// 2) Solo explicit all-zero card_audiences survives round-trip with HasCardAudiences=true and lower score than equal-split.
	soloZero := soloOmit
	soloZero.HasCardAudiences = true
	soloZero.CardAudiences = [5]Integer{0, 0, 0, 0, 0}
	resZeroDirect, err := EvaluateSoloLive(soloZero, m)
	if err != nil {
		t.Fatal(err)
	}
	if resZeroDirect.TotalScore == resDirect.TotalScore {
		t.Fatalf("expected explicit [0,0,0,0,0] score (%d) to differ from omitted equal-split (%d)", resZeroDirect.TotalScore, resDirect.TotalScore)
	}
	rawZero, err := json.Marshal(soloZero)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(rawZero), `"card_audiences":["0","0","0","0","0"]`) {
		t.Fatalf("expected explicit all-zero card_audiences in JSON, got %s", string(rawZero))
	}
	var soloZeroRound SoloLiveInput
	if err := json.Unmarshal(rawZero, &soloZeroRound); err != nil {
		t.Fatal(err)
	}
	if !soloZeroRound.HasCardAudiences {
		t.Fatalf("expected HasCardAudiences=true after explicit zero round-trip")
	}
	resZeroRound, err := EvaluateSoloLive(soloZeroRound, m)
	if err != nil {
		t.Fatal(err)
	}
	if resZeroRound.TotalScore != resZeroDirect.TotalScore {
		t.Fatalf("explicit zero round-trip score mismatch: got %d want %d", resZeroRound.TotalScore, resZeroDirect.TotalScore)
	}

	// 3) Solo null treated as omitted; wrong-length card_audiences ([1], [1..6]) rejected as InvalidInput.
	var soloNull SoloLiveInput
	if err := json.Unmarshal([]byte(`{"quest_id":"q-test","total_audience_amount":1000,"beat_rate_permille":100,"card_audiences":null}`), &soloNull); err != nil {
		t.Fatalf("null card_audiences should decode cleanly: %v", err)
	}
	if soloNull.HasCardAudiences {
		t.Fatalf("null card_audiences must leave HasCardAudiences=false")
	}
	for _, badJSON := range []string{
		`{"quest_id":"q-test","total_audience_amount":1000,"beat_rate_permille":100,"card_audiences":[1]}`,
		`{"quest_id":"q-test","total_audience_amount":1000,"beat_rate_permille":100,"card_audiences":[1,2,3,4,5,6]}`,
	} {
		var badSolo SoloLiveInput
		if err := json.Unmarshal([]byte(badJSON), &badSolo); !IsInvalidInput(err) {
			t.Fatalf("expected IsInvalidInput for %s, got %v", badJSON, err)
		}
	}

	// 4) BattleLiveInput round-trips omitted vs explicit all-zero and rejects wrong-length arrays.
	bOmit := testBattleBaseInput(&m, []TransitionMusicChart{{ID: "chart-test", Number: 1, Type: 1}})
	bOmit.Decisions = map[int64]BattleChartDecision{
		1: {Beats: func() []SoloBeatDecision {
			out := make([]SoloBeatDecision, 10)
			for i := range out {
				out[i] = SoloBeatDecision{CardIndex: int32(i + 1), DrawPermil: 1000}
			}
			return out
		}()},
	}
	bDirect, err := SimulateBattleLive(bOmit, m)
	if err != nil {
		t.Fatal(err)
	}
	rawBOmit, err := json.Marshal(bOmit)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(rawBOmit), `"card_audiences"`) {
		t.Fatalf("Battle expected omitted card_audiences excluded from JSON, got %s", string(rawBOmit))
	}
	var bRound BattleLiveInput
	if err := json.Unmarshal(rawBOmit, &bRound); err != nil {
		t.Fatal(err)
	}
	if bRound.HasCardAudiences {
		t.Fatalf("Battle expected HasCardAudiences=false after round-trip")
	}
	bRoundRes, err := SimulateBattleLive(bRound, m)
	if err != nil {
		t.Fatal(err)
	}
	if bRoundRes.UserScores != bDirect.UserScores {
		t.Fatalf("Battle round-trip altered UserScores: direct=%v round=%v", bDirect.UserScores, bRoundRes.UserScores)
	}

	bZero := bOmit
	bZero.HasCardAudiences = true
	bZero.CardAudiences = [10]Integer{}
	rawBZero, err := json.Marshal(bZero)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(rawBZero), `"card_audiences":["0","0","0","0","0","0","0","0","0","0"]`) {
		t.Fatalf("Battle expected explicit zero card_audiences preserved in JSON, got %s", string(rawBZero))
	}
	var bZeroRound BattleLiveInput
	if err := json.Unmarshal(rawBZero, &bZeroRound); err != nil {
		t.Fatal(err)
	}
	if !bZeroRound.HasCardAudiences {
		t.Fatalf("Battle explicit zeros lost HasCardAudiences=true")
	}
	bZeroDirect, err := SimulateBattleLive(bZero, m)
	if err != nil {
		t.Fatal(err)
	}
	bZeroRoundRes, err := SimulateBattleLive(bZeroRound, m)
	if err != nil {
		t.Fatal(err)
	}
	if bZeroRoundRes.UserScores != bZeroDirect.UserScores || bZeroDirect.UserScores == bDirect.UserScores {
		t.Fatalf("Battle zero round-trip mismatch: zero=%v round=%v omit=%v", bZeroDirect.UserScores, bZeroRoundRes.UserScores, bDirect.UserScores)
	}
	for _, badBJSON := range []string{
		`{"quest_id":"q-battle","total_audience_amount":1000,"rng_seed":1,"card_audiences":[1,2,3,4,5]}`,
		`{"quest_id":"q-battle","total_audience_amount":1000,"rng_seed":1,"card_audiences":[1,2,3,4,5,6,7,8,9,10,11]}`,
	} {
		var badB BattleLiveInput
		if err := json.Unmarshal([]byte(badBJSON), &badB); !IsInvalidInput(err) {
			t.Fatalf("expected IsInvalidInput for %s, got %v", badBJSON, err)
		}
	}

	// 5) Non-zero CardAudiences constructed in Go without HasCardAudiences=true
	// must serialize into JSON and preserve exact simulation parity across MarshalJSON/UnmarshalJSON.
	sNZ := soloZero
	sNZ.TotalAudience = 100000
	sNZ.HasCardAudiences = false
	sNZ.CardAudiences = [5]Integer{0, 250, 250, 250, 250}
	sOmitHigh := soloOmit
	sOmitHigh.TotalAudience = 100000
	sOmitHighRes, err := EvaluateSoloLive(sOmitHigh, m)
	if err != nil {
		t.Fatal(err)
	}
	sNZDirect, err := EvaluateSoloLive(sNZ, m)
	if err != nil {
		t.Fatal(err)
	}
	if sNZDirect.TotalScore == sOmitHighRes.TotalScore {
		t.Fatalf("expected non-zero [0,250,250,250,250] score (%d) to differ from omitted equal-split (%d)", sNZDirect.TotalScore, sOmitHighRes.TotalScore)
	}
	rawSNZ, err := json.Marshal(sNZ)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(rawSNZ), `"card_audiences":["0","250","250","250","250"]`) {
		t.Fatalf("Solo non-zero CardAudiences without HasCardAudiences lost during MarshalJSON: %s", string(rawSNZ))
	}
	var sNZRound SoloLiveInput
	if err := json.Unmarshal(rawSNZ, &sNZRound); err != nil {
		t.Fatal(err)
	}
	if !sNZRound.HasCardAudiences || sNZRound.CardAudiences != sNZ.CardAudiences {
		t.Fatalf("Solo non-zero round-trip decode mismatch: got Has=%v vals=%v", sNZRound.HasCardAudiences, sNZRound.CardAudiences)
	}
	sNZRoundRes, err := EvaluateSoloLive(sNZRound, m)
	if err != nil {
		t.Fatal(err)
	}
	if sNZRoundRes.TotalScore != sNZDirect.TotalScore || !reflect.DeepEqual(sNZRoundRes.CardScores, sNZDirect.CardScores) {
		t.Fatalf("Solo non-zero CardAudiences round-trip parity failed: direct=%v/%v round=%v/%v",
			sNZDirect.TotalScore, sNZDirect.CardScores, sNZRoundRes.TotalScore, sNZRoundRes.CardScores)
	}

	bNZ := bOmit
	bNZ.TotalAudience = 100000
	bNZ.HasCardAudiences = false
	bNZ.CardAudiences = [10]Integer{0, 250, 250, 250, 250, 0, 250, 250, 250, 250}
	bOmitHigh := bOmit
	bOmitHigh.TotalAudience = 100000
	bOmitHighRes, err := SimulateBattleLive(bOmitHigh, m)
	if err != nil {
		t.Fatal(err)
	}
	bNZDirect, err := SimulateBattleLive(bNZ, m)
	if err != nil {
		t.Fatal(err)
	}
	if bNZDirect.UserScores == bOmitHighRes.UserScores {
		t.Fatalf("expected Battle non-zero CardAudiences %v to differ from omitted %v", bNZDirect.UserScores, bOmitHighRes.UserScores)
	}
	rawBNZ, err := json.Marshal(bNZ)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(rawBNZ), `"card_audiences":["0","250","250","250","250","0","250","250","250","250"]`) {
		t.Fatalf("Battle non-zero CardAudiences without HasCardAudiences lost during MarshalJSON: %s", string(rawBNZ))
	}
	var bNZRound BattleLiveInput
	if err := json.Unmarshal(rawBNZ, &bNZRound); err != nil {
		t.Fatal(err)
	}
	if !bNZRound.HasCardAudiences || bNZRound.CardAudiences != bNZ.CardAudiences {
		t.Fatalf("Battle non-zero round-trip decode mismatch: got Has=%v vals=%v", bNZRound.HasCardAudiences, bNZRound.CardAudiences)
	}
	bNZRoundRes, err := SimulateBattleLive(bNZRound, m)
	if err != nil {
		t.Fatal(err)
	}
	if bNZRoundRes.UserScores != bNZDirect.UserScores || !reflect.DeepEqual(bNZRoundRes.CardScores, bNZDirect.CardScores) {
		t.Fatalf("Battle non-zero CardAudiences round-trip parity failed: direct=%v round=%v",
			bNZDirect.UserScores, bNZRoundRes.UserScores)
	}

	sNeg := soloZero
	sNeg.HasCardAudiences = false
	sNeg.CardAudiences = [5]Integer{-1, 0, 0, 0, 0}
	rawSNeg, err := json.Marshal(sNeg)
	if err != nil {
		t.Fatal(err)
	}
	var sNegRound SoloLiveInput
	if err := json.Unmarshal(rawSNeg, &sNegRound); err != nil {
		t.Fatal(err)
	}
	if _, err := EvaluateSoloLive(sNegRound, m); !IsInvalidInput(err) {
		t.Fatalf("negative CardAudiences without HasCardAudiences should survive round-trip and fail validation, got %v", err)
	}
}

func TestRegressionTowerSoloRules(t *testing.T) {
	t.Run("eff54_mental_threshold_pressure_occupation_status13_and_2000_cap", func(t *testing.T) {
		m := testSoloMasterBase()
		m.QuestPressures = map[string]Integer{"qp-1200": 1200}
		q := m.Quests["q-test"]
		q.MentalThreshold = 1000
		q.QuestPressureID = "qp-1200"
		q.MaxCapacity = 1000
		m.Quests[q.ID] = q

		baseIn := testSoloBaseInput(1000, 50)
		baseIn.Cards[0].Mental = 1200 // baseSR = floor(1200*1_000_000 / (1000*1200)) = 1000
		st, err := newSoloLiveState(m, q, 0, baseIn.Cards[:], false, 0)
		if err != nil {
			t.Fatal(err)
		}
		ctx := st.triggerContext("detail", 0, 2, 0, false, [2]bool{}, [2]bool{})
		ef54 := openingEfficacy{ID: "ef-score_get_by_skill_success_rate-4000-chart_dependence", Type: 54}
		pe54, err := parseSoloEfficacy(ef54, m)
		if err != nil {
			t.Fatal(err)
		}
		lv := TransitionSkillLevel{ProbabilityPermille: 1000}

		// Base SR = 1000 at full occupation (totalAud == MaxCapacity == 1000) -> rate=4000*1 = 4000 -> 102*4000 = 408000.
		scFull, err := st.computeSkillDetailScore(2, 0, lv, pe54, ctx, 0, false, 1000, 1000)
		if err != nil {
			t.Fatal(err)
		}
		wantFull := Integer(102) * successRateEffectiveRate(4000, 1000)
		if scFull != wantFull {
			t.Fatalf("eff54 baseSR=1000: got %d, want %d", scFull, wantFull)
		}

		// Partial occupation totalAud=500 (< MaxCapacity 1000) halves baseSR to 500 (and per-card seat=100 -> audFactor=1010).
		scHalf, err := st.computeSkillDetailScore(2, 0, lv, pe54, ctx, 0, false, 1000, 500)
		if err != nil {
			t.Fatal(err)
		}
		wantHalf := Integer(101) * successRateEffectiveRate(4000, 500)
		if scHalf != wantHalf {
			t.Fatalf("eff54 half-occupation baseSR=500: got %d, want %d", scHalf, wantHalf)
		}

		// Status 13 adds Value (+350 -> sr=1350); large Status 13 (+1500 -> 2500) clamps at 2000.
		st.active[0] = []soloContribution{{unit1: 50, effect: OpeningStatusEffect{StatusType: 13, Grade: 7, MaxGrade: 20, Value: 350, RemainingCharts: 10}}}
		st.reprojectCard(0)
		scBuff, err := st.computeSkillDetailScore(2, 0, lv, pe54, ctx, 0, false, 1000, 1000)
		if err != nil {
			t.Fatal(err)
		}
		wantBuff := Integer(102) * successRateEffectiveRate(4000, 1350)
		if scBuff != wantBuff {
			t.Fatalf("eff54 with Status 13 (+350 -> sr=1350): got %d, want %d", scBuff, wantBuff)
		}

		st.active[0] = []soloContribution{{unit1: 75, effect: OpeningStatusEffect{StatusType: 13, Grade: 20, MaxGrade: 20, Value: 1500, RemainingCharts: 10}}}
		st.reprojectCard(0)
		scCap, err := st.computeSkillDetailScore(2, 0, lv, pe54, ctx, 0, false, 1000, 1000)
		if err != nil {
			t.Fatal(err)
		}
		wantCap := Integer(102) * successRateEffectiveRate(4000, 2000)
		if scCap != wantCap {
			t.Fatalf("eff54 capped at sr=2000: got %d, want %d", scCap, wantCap)
		}
	})

	t.Run("eff23_description_overrides_stale_id_token", func(t *testing.T) {
		m := testSoloMasterBase()
		peDesc, err := parseSoloEfficacy(openingEfficacy{
			ID:            "ef-fix_stamina_recovery-1700-target-character_type-1-1",
			Type:          23,
			Description:   "スコアラータイプのスタミナを2600回復",
			SkillTargetID: "target-self",
		}, m)
		if err != nil {
			t.Fatal(err)
		}
		if peDesc.amount != 2600 {
			t.Fatalf("expected eff 23 Description 2600 to override stale ID 1700, got %d", peDesc.amount)
		}
		peFallback, err := parseSoloEfficacy(openingEfficacy{
			ID:            "ef-fix_stamina_recovery-1700-target-self",
			Type:          23,
			SkillTargetID: "target-self",
		}, m)
		if err != nil {
			t.Fatal(err)
		}
		if peFallback.amount != 1700 {
			t.Fatalf("expected eff 23 ID fallback 1700 when Description empty, got %d", peFallback.amount)
		}
	})

	t.Run("cap_release_grade_clamped_by_source_max_grade", func(t *testing.T) {
		m := testSoloMasterBase()
		baseIn := testSoloBaseInput(1000, 50)
		st, err := newSoloLiveState(m, m.Quests["q-test"], 0, baseIn.Cards[:], false, 0)
		if err != nil {
			t.Fatal(err)
		}
		// Two Status 36 contributions each Grade=5, MaxGrade=5 -> source cap is 5, NOT 10 -> Status 14 cap becomes min(20, 10+5)=15.
		st.active[0] = []soloContribution{
			{unit1: 50, effect: OpeningStatusEffect{StatusType: 14, SkillEfficacyType: 30, Grade: 10, MaxGrade: 10, LimitBreakMaxGrade: 20, RemainingCharts: 20}},
			{unit1: 50, effect: OpeningStatusEffect{StatusType: 14, SkillEfficacyType: 30, Grade: 10, MaxGrade: 10, LimitBreakMaxGrade: 20, RemainingCharts: 20}},
			{unit1: 1, effect: OpeningStatusEffect{StatusType: 36, SkillEfficacyType: 84, Grade: 5, MaxGrade: 5, LimitBreakMaxGrade: 10, RemainingCharts: 20}, mech: soloStatusMechanism{capTarget: 14}},
			{unit1: 1, effect: OpeningStatusEffect{StatusType: 36, SkillEfficacyType: 84, Grade: 5, MaxGrade: 5, LimitBreakMaxGrade: 10, RemainingCharts: 20}, mech: soloStatusMechanism{capTarget: 14}},
		}
		st.reprojectCard(0)
		var got14Grade Integer
		for _, e := range st.projectEffects(0) {
			if e.StatusType == 14 {
				got14Grade = e.Grade
			}
		}
		if got14Grade != 15 {
			t.Fatalf("expected Status 14 grade capped at 10+5=15 (source Status 36 MaxGrade=5), got %d", got14Grade)
		}
	})

	t.Run("status_1004_blocks_main_only_status_1009_blocks_passives", func(t *testing.T) {
		runWithEff := func(effID string, effType Integer) SoloLiveResult {
			m := testSoloMasterBase()
			m.MusicCharts["chart-test"] = []TransitionMusicChart{
				{ID: "chart-test", Number: 1, Type: 1},
				{ID: "chart-test", Number: 2, Type: 2, Position: 1},
			}
			addSoloSkill(&m, "sk-debuff", 3, 1000, openingEfficacy{
				ID: effID, Type: effType, Grade: 1, MaxGrade: 1, SkillTargetID: "target-all",
			})
			skD := m.Skills["sk-debuff"]
			skD.Levels[0].LimitCount = 1
			m.Skills[skD.ID] = skD

			addSoloSkill(&m, "sk-main", 2, 1000, openingEfficacy{ID: "ef-score_get-1000-chart_dependence", Type: 1})
			addSoloSkill(&m, "sk-pass", 3, 1000, openingEfficacy{
				ID: "ef-vocal_up-2-target-self-20", Type: 14, Grade: 2, MaxGrade: 20, SkillTargetID: "target-self",
			})
			in := testSoloBaseInput(1000, 50)
			in.Cards[1].Skills = []ProvidedInitialLiveSkill{
				{SkillID: "sk-debuff", SkillLevel: 1, Status: OpeningSkillStatus{SkillIndex: 3, RemainCount: 1}},
			}
			// Card 0 passive has CT=1 so it wakes up on Chart 2 AFTER Chart 1 applied the debuff.
			in.Cards[0].Skills = []ProvidedInitialLiveSkill{
				{SkillID: "sk-main", SkillLevel: 1, Status: OpeningSkillStatus{SkillIndex: 1, RemainCount: 2}},
				{SkillID: "sk-pass", SkillLevel: 1, Status: OpeningSkillStatus{SkillIndex: 3, RemainCount: 2, CoolTime: 1}},
			}
			res, err := EvaluateSoloLive(in, m)
			if err != nil {
				t.Fatalf("EvaluateSoloLive(eff=%d) failed: %v", effType, err)
			}
			return res
		}
		res1004 := runWithEff("ef-skill_impossible-1-target-all-10", 29)
		if res1004.Charts[1].MainSkill != nil && res1004.Charts[1].MainSkill.Activated {
			t.Fatalf("expected Status 1004 to block main skill on chart 2, got activated main: %+v", res1004.Charts[1].MainSkill)
		}
		if len(res1004.Charts[1].Passives) != 1 || res1004.Charts[1].Passives[0].SkillIndex != 3 {
			t.Fatalf("expected Status 1004 NOT to block passive skill 3 on chart 2, got %+v", res1004.Charts[1].Passives)
		}

		res1009 := runWithEff("ef-passive_skill_impossible-1-target-all-10", 74)
		if res1009.Charts[1].MainSkill == nil || !res1009.Charts[1].MainSkill.Activated {
			t.Fatalf("expected Status 1009 NOT to block main skill on chart 2, got %+v", res1009.Charts[1].MainSkill)
		}
		if len(res1009.Charts[1].Passives) != 0 {
			t.Fatalf("expected Status 1009 to block passive skill 3 on chart 2, got %+v", res1009.Charts[1].Passives)
		}
	})

	t.Run("status_1006_value2_and_status_44_constant_125", func(t *testing.T) {
		want1006 := map[Integer]Integer{5: 18, 6: 21, 7: 25, 8: 29, 9: 33, 10: 37}
		for g, want := range want1006 {
			ef := OpeningStatusEffect{StatusType: 1006, SkillEfficacyType: 28, Grade: g}
			ComputeSoloStatusValue(&ef, 50)
			if ef.Value2 != want {
				t.Fatalf("Status 1006 (et=28) grade %d: got Value2=%d, want %d", g, ef.Value2, want)
			}
		}
		for _, g := range []Integer{5, 6, 10} {
			ef := OpeningStatusEffect{StatusType: 44, SkillEfficacyType: 93, Grade: g}
			ComputeSoloStatusValue(&ef, 25)
			if ef.Value != 125 {
				t.Fatalf("Status 44 (et=93) grade %d: got Value=%d, want 125", g, ef.Value)
			}
		}
	})

	t.Run("eff36_per_status_steps_and_vocal_up_alias", func(t *testing.T) {
		m := testSoloMasterBase()
		baseIn := testSoloBaseInput(1000, 50)
		lv := TransitionSkillLevel{}
		cases := []struct {
			token  string
			status int32
			step   Integer
		}{
			{"vocal-up", 2, 60},
			{"active_skill_score_up", 6, 63},
			{"critical_rate_up", 7, 67},
			{"critical_bonus_permil_up", 8, 63},
			{"audience_amount_increase", 11, 70},
		}
		for _, tc := range cases {
			st, err := newSoloLiveState(m, m.Quests["q-test"], 0, baseIn.Cards[:], false, 0)
			if err != nil {
				t.Fatal(err)
			}
			st.active[0] = []soloContribution{{effect: OpeningStatusEffect{StatusType: tc.status, Grade: 4, MaxGrade: 20, RemainingCharts: 20}}}
			st.reprojectCard(0)
			ctx := st.triggerContext("detail", 0, 2, 0, false, [2]bool{}, [2]bool{})
			pe, err := parseSoloEfficacy(openingEfficacy{
				ID:   "ef-score_get_by_status_effect_type_grade-" + tc.token + "-4000-chart_dependence",
				Type: 36,
			}, m)
			if err != nil {
				t.Fatalf("token=%s parse failed: %v", tc.token, err)
			}
			if pe.fromStatus != tc.status {
				t.Fatalf("token=%s fromStatus=%d, want %d", tc.token, pe.fromStatus, tc.status)
			}
			got, err := st.computeSkillDetailScore(2, 0, lv, pe, ctx, 0, false, 1000, 1000)
			if err != nil {
				t.Fatal(err)
			}
			wantRate := Integer(float64(4000) * (1.0 + float64(tc.step*4)/1000.0))
			if want := Integer(102) * wantRate; got != want {
				t.Fatalf("eff36 status %d (step=%d): got %d, want %d", tc.status, tc.step, got, want)
			}
		}
	})

	t.Run("eff67_low_combo_non_fma_ieee754_exact_values", func(t *testing.T) {
		cases := []struct {
			combo   Integer
			nominal Integer
			want    Integer
		}{
			{15, 5000, 13100},
			{30, 5000, 11400},
			{45, 5000, 9900},
			{75, 5000, 7500},
			{120, 5000, 5400},
			{60, 8000, 13760},
		}
		for _, tc := range cases {
			got := lowComboEffectiveRate(tc.combo, tc.nominal, lowComboScoreLimit)
			if got != tc.want {
				t.Fatalf("lowComboEffectiveRate(combo=%d, nominal=%d): got %d, want %d", tc.combo, tc.nominal, got, tc.want)
			}
		}
	})

	t.Run("eff70_doubles_flat_add_when_status21_or_22_active", func(t *testing.T) {
		m := testSoloMasterBase()
		pe70, err := parseSoloEfficacy(openingEfficacy{
			ID: "ef-score_get_by_score_ratio-500-target-self", Type: 70, SkillTargetID: "target-self",
		}, m)
		if err != nil {
			t.Fatal(err)
		}
		lv := TransitionSkillLevel{}
		for _, tc := range []struct {
			cat    Integer
			status int32
		}{
			{1, 21},
			{2, 22},
		} {
			baseIn := testSoloBaseInput(1000, 50)
			baseIn.Cards[0].StaticFlatSPAdd = 777
			baseIn.Cards[0].StaticFlatAAdd = 888
			st, err := newSoloLiveState(m, m.Quests["q-test"], 0, baseIn.Cards[:], false, 0)
			if err != nil {
				t.Fatal(err)
			}
			st.cardScores[0] = 10000
			ctx := st.triggerContext("detail", 0, tc.cat, 0, false, [2]bool{}, [2]bool{})
			scOff, err := st.computeSkillDetailScore(tc.cat, 0, lv, pe70, ctx, 0, false, 1000, 1000)
			if err != nil {
				t.Fatal(err)
			}
			st.active[0] = []soloContribution{{unit1: 50, effect: OpeningStatusEffect{StatusType: tc.status, Grade: 2, MaxGrade: 20, Value: 100, RemainingCharts: 10}}}
			st.reprojectCard(0)
			scOn, err := st.computeSkillDetailScore(tc.cat, 0, lv, pe70, ctx, 0, false, 1000, 1000)
			if err != nil {
				t.Fatal(err)
			}
			wantDelta := Integer(777)
			if tc.cat == 2 {
				wantDelta = 888
			}
			if scOn-scOff != wantDelta {
				t.Fatalf("eff70 cat=%d status=%d: got delta=%d (off=%d on=%d), want %d", tc.cat, tc.status, scOn-scOff, scOff, scOn, wantDelta)
			}
		}
	})

	t.Run("prepare_main_candidate_stamina_fallthrough", func(t *testing.T) {
		m := testSoloMasterBase()
		m.MusicCharts["chart-test"] = []TransitionMusicChart{{ID: "chart-test", Number: 1, Type: 2, Position: 1}}
		addSoloSkill(&m, "sk-expensive", 2, 1000, openingEfficacy{ID: "ef-score_get-1000-chart_dependence", Type: 1})
		skExp := m.Skills["sk-expensive"]
		skExp.Levels[0].Stamina = 1200
		m.Skills[skExp.ID] = skExp
		addSoloSkill(&m, "sk-cheap", 2, 1000, openingEfficacy{ID: "ef-score_get-1000-chart_dependence", Type: 1})
		skChp := m.Skills["sk-cheap"]
		skChp.Levels[0].Stamina = 500
		m.Skills[skChp.ID] = skChp

		in := testSoloBaseInput(1000, 50)
		in.Cards[0].Stamina = 800
		in.Cards[0].MaxStamina = 2000
		in.Cards[0].Skills = []ProvidedInitialLiveSkill{
			{SkillID: "sk-expensive", SkillLevel: 1, Status: OpeningSkillStatus{SkillIndex: 2, RemainCount: 2}},
			{SkillID: "sk-cheap", SkillLevel: 1, Status: OpeningSkillStatus{SkillIndex: 3, RemainCount: 2}},
		}
		res, err := EvaluateSoloLive(in, m)
		if err != nil {
			t.Fatal(err)
		}
		if res.Charts[0].MainSkill == nil || !res.Charts[0].MainSkill.Activated || res.Charts[0].MainSkill.SkillIndex != 3 {
			t.Fatalf("expected stamina fallthrough from skill 2 (fee=1200) to skill 3 (fee=500), got %+v", res.Charts[0].MainSkill)
		}
	})

	t.Run("solo_no_duplicate_pre_main_pass1_and_failed_main_defers_empty_passives", func(t *testing.T) {
		m := testSoloMasterBase()
		m.MusicCharts["chart-test"] = []TransitionMusicChart{
			{ID: "chart-test", Number: 1, Type: 2, Position: 1},
			{ID: "chart-test", Number: 2, Type: 2, Position: 1},
		}
		m.Triggers["tg-status-critical_rate_up"] = PlainSkillDetailTrigger{ID: "tg-status-critical_rate_up", Type: 10}
		addSoloSkill(&m, "sk-main-only1", 2, 1000, openingEfficacy{ID: "ef-score_get-1000-chart_dependence", Type: 1})
		skM := m.Skills["sk-main-only1"]
		skM.Levels[0].LimitCount = 1
		m.Skills[skM.ID] = skM

		addSoloSkill(&m, "sk-grant-st7", 3, 1000, openingEfficacy{
			ID: "ef-critical_rate_up-2-target-all-20", Type: 19, Grade: 2, MaxGrade: 20, SkillTargetID: "target-all",
		})
		addSoloSkill(&m, "sk-need-st7", 3, 1000, openingEfficacy{
			ID: "ef-vocal_up-2-target-self-20", Type: 14, Grade: 2, MaxGrade: 20, SkillTargetID: "target-self",
		})
		skNeed := m.Skills["sk-need-st7"]
		skNeed.Levels[0].TriggerID = "tg-status-critical_rate_up"
		skNeed.Levels[0].LimitCount = 1
		m.Skills[skNeed.ID] = skNeed

		addSoloSkill(&m, "sk-empty-c2", 3, 1000, openingEfficacy{
			ID: "ef-vocal_up-2-target-self-20", Type: 14, Grade: 2, MaxGrade: 20, SkillTargetID: "target-self",
		})
		skEmpty := m.Skills["sk-empty-c2"]
		skEmpty.Levels[0].LimitCount = 1
		m.Skills[skEmpty.ID] = skEmpty

		in := testSoloBaseInput(1000, 50)
		in.Cards[0].Mental = 2000 // checked FIRST in pre_main
		in.Cards[4].Mental = 500  // checked LAST in pre_main
		in.Cards[0].Skills = []ProvidedInitialLiveSkill{
			{SkillID: "sk-main-only1", SkillLevel: 1, Status: OpeningSkillStatus{SkillIndex: 1, RemainCount: 1}},
			{SkillID: "sk-need-st7", SkillLevel: 1, Status: OpeningSkillStatus{SkillIndex: 3, RemainCount: 1}},
		}
		in.Cards[4].Skills = []ProvidedInitialLiveSkill{
			{SkillID: "sk-grant-st7", SkillLevel: 1, Status: OpeningSkillStatus{SkillIndex: 3, RemainCount: 1}},
		}
		// Chart 2 (effIdx=1) fails main (sk-main-only1 exhausted). Card 2 has an empty-trigger passive with CT=2 so it only becomes ready on chart 2.
		in.Cards[2].Skills = []ProvidedInitialLiveSkill{
			{SkillID: "sk-empty-c2", SkillLevel: 1, Status: OpeningSkillStatus{SkillIndex: 3, RemainCount: 1, CoolTime: 2}},
		}
		res, err := EvaluateSoloLive(in, m)
		if err != nil {
			t.Fatal(err)
		}
		// Chart 1: card 4 grants Status 7 in pre_main; card 0's sk-need-st7 must NOT fire in a duplicate pre_main pass, it waits until post_main!
		for _, p := range res.Charts[0].Passives {
			if p.CardIndex == 1 && p.SkillIndex == 3 && p.Phase == "pre_main" {
				t.Fatalf("unexpected duplicate pre_main firing of sk-need-st7 before main: %+v", res.Charts[0].Passives)
			}
		}
		foundPostNeed := false
		for _, p := range res.Charts[0].Passives {
			if p.CardIndex == 1 && p.SkillIndex == 3 && p.Phase == "post_main" {
				foundPostNeed = true
			}
		}
		if !foundPostNeed {
			t.Fatalf("expected sk-need-st7 to fire in chart 1 post_main, got %+v", res.Charts[0].Passives)
		}

		// Chart 2 (effIdx=1, failed A-skill main): card 2's empty-trigger sk-empty-c2 must defer to post_main (not pre_main).
		if len(res.Charts[1].Passives) != 1 || res.Charts[1].Passives[0].CardIndex != 3 || res.Charts[1].Passives[0].Phase != "post_main" {
			t.Fatalf("expected empty-trigger passive on failed A/SP chart (effIdx>0) to defer to post_main, got %+v", res.Charts[1].Passives)
		}
	})
}

func TestRegressionQuestPressureFailClosed(t *testing.T) {
	setupEff54 := func(pressures map[string]Integer) (SoloMasterTables, SoloLiveInput, SoloQuest) {
		m := testSoloMasterBase()
		m.QuestPressures = pressures
		q := m.Quests["q-test"]
		q.MentalThreshold = 1000
		q.QuestPressureID = "quest_pressure-2"
		q.MaxCapacity = 1000
		m.Quests[q.ID] = q
		ef54 := openingEfficacy{ID: "ef-score_get_by_skill_success_rate-4000-chart_dependence", Type: 54}
		addSoloSkill(&m, "sk-54-fc", 2, 1000, ef54)
		in := testSoloBaseInput(1000, 50)
		in.Cards[0].Mental = 1200
		in.Cards[0].Skills = []ProvidedInitialLiveSkill{
			{SkillID: "sk-54-fc", SkillLevel: 1, Status: OpeningSkillStatus{SkillIndex: 1}},
		}
		return m, in, q
	}

	t.Run("missing_quest_pressure_row_rejected_in_solo_and_battle", func(t *testing.T) {
		m, in, q := setupEff54(map[string]Integer{})
		if _, err := EvaluateSoloLive(in, m); !IsInvalidInput(err) || !strings.Contains(err.Error(), "quest_pressure-2") {
			t.Fatalf("expected QuestPressure invalid input error on missing row in Solo, got: %v", err)
		}
		if err := validateQuestRules(q, m); !IsInvalidInput(err) || !strings.Contains(err.Error(), "quest_pressure-2") {
			t.Fatalf("expected validateQuestRules to reject missing questPressureId, got: %v", err)
		}
		// Direct state-level case 54 check (defense in depth bypassing validateQuestRules)
		st, err := newSoloLiveState(m, q, 0, in.Cards[:], false, 0)
		if err != nil {
			t.Fatal(err)
		}
		pe54, err := parseSoloEfficacy(m.Efficacies["ef-score_get_by_skill_success_rate-4000-chart_dependence"], m)
		if err != nil {
			t.Fatal(err)
		}
		ctx := st.triggerContext("detail", 0, 2, 0, false, [2]bool{}, [2]bool{})
		if _, err := st.computeSkillDetailScore(2, 0, m.Skills["sk-54-fc"].Levels[0], pe54, ctx, 0, false, 1000, 1000); !IsInvalidInput(err) || !strings.Contains(err.Error(), "quest_pressure-2") {
			t.Fatalf("expected direct case 54 to fail closed on missing QuestPressure, got: %v", err)
		}
	})

	t.Run("non_positive_quest_pressure_weight_rejected", func(t *testing.T) {
		for _, badW := range []Integer{0, -100} {
			m, in, q := setupEff54(map[string]Integer{"quest_pressure-2": badW})
			if _, err := EvaluateSoloLive(in, m); !IsInvalidInput(err) || !strings.Contains(err.Error(), "quest_pressure-2") {
				t.Fatalf("weightPermil=%d: expected QuestPressure invalid input error in Solo, got: %v", badW, err)
			}
			st, err := newSoloLiveState(m, q, 0, in.Cards[:], false, 0)
			if err != nil {
				t.Fatal(err)
			}
			pe54, err := parseSoloEfficacy(m.Efficacies["ef-score_get_by_skill_success_rate-4000-chart_dependence"], m)
			if err != nil {
				t.Fatal(err)
			}
			ctx := st.triggerContext("detail", 0, 2, 0, false, [2]bool{}, [2]bool{})
			if _, err := st.computeSkillDetailScore(2, 0, m.Skills["sk-54-fc"].Levels[0], pe54, ctx, 0, false, 1000, 1000); !IsInvalidInput(err) || !strings.Contains(err.Error(), "quest_pressure-2") {
				t.Fatalf("weightPermil=%d: expected direct case 54 to fail closed, got: %v", badW, err)
			}
		}
	})

	t.Run("valid_positive_quest_pressure_succeeds", func(t *testing.T) {
		m, in, _ := setupEff54(map[string]Integer{"quest_pressure-2": 999})
		res, err := EvaluateSoloLive(in, m)
		if err != nil {
			t.Fatalf("expected valid quest_pressure-2=999 to succeed, got: %v", err)
		}
		if res.TotalScore <= 0 {
			t.Fatalf("expected positive total score with valid questPressureId, got %d", res.TotalScore)
		}
	})
}

func TestP1S1PrestartBeatRateDerivation(t *testing.T) {
	makeChart := func(id string, t1 int) []TransitionMusicChart {
		rows := make([]TransitionMusicChart, 0, t1+1)
		for i := 1; i <= t1; i++ {
			rows = append(rows, TransitionMusicChart{ID: id, Number: Integer(i), Type: 1})
		}
		rows = append(rows, TransitionMusicChart{ID: id, Number: Integer(t1 + 1), Type: 2, Position: 1})
		return rows
	}

	m := testSoloMasterBase()
	m.MusicCharts["pat-song-a-001"] = makeChart("pat-song-a-001", 138)
	m.MusicCharts["pat-song-a-002"] = makeChart("pat-song-a-002", 142)
	m.MusicCharts["pat-song-b-001"] = makeChart("pat-song-b-001", 120)
	m.MusicCharts["pat-song-b-002"] = makeChart("pat-song-b-002", 122)
	m.MusicCharts["pat-edge-single"] = makeChart("pat-edge-single", 135)
	m.MusicCharts["pat-zero-beats"] = []TransitionMusicChart{{ID: "pat-zero-beats", Number: 1, Type: 2, Position: 1}}

	m.Quests["q-a-001"] = SoloQuest{ID: "q-a-001", MusicID: "song-a", MusicChartPatternID: "pat-song-a-001"}
	m.Quests["q-a-002"] = SoloQuest{ID: "q-a-002", MusicID: "song-a", MusicChartPatternID: "pat-song-a-002"}
	m.Quests["q-b-002"] = SoloQuest{ID: "q-b-002", MusicID: "song-b", MusicChartPatternID: "pat-song-b-002"}
	m.Quests["q-edge"] = SoloQuest{ID: "q-edge", MusicID: "song-edge", MusicChartPatternID: "pat-edge-single"}
	m.Quests["q-legacy"] = SoloQuest{ID: "q-legacy", MusicID: "song-legacy", MusicChartPatternID: "pat-song-a-001"}
	m.Quests["q-unv"] = SoloQuest{ID: "q-unv", MusicID: "song-unv", MusicChartPatternID: "pat-edge-single"}
	m.Quests["q-zero"] = SoloQuest{ID: "q-zero", MusicID: "song-zero", MusicChartPatternID: "pat-zero-beats"}

	// Load external supplement JSON
	suppPath := filepath.Join(t.TempDir(), "music_supp.json")
	suppJSON := `{"legacy_overrides":{"song-legacy":{"beat_rate_permille":33}},"unverified_legacy_musics":{"song-unv":"unobserved legacy"}}`
	if err := os.WriteFile(suppPath, []byte(suppJSON), 0600); err != nil {
		t.Fatal(err)
	}
	if err := LoadMusicBeatRateSupplement(suppPath, &m); err != nil {
		t.Fatalf("LoadMusicBeatRateSupplement failed: %v", err)
	}

	// -002 pattern resolves to -001 sibling via master.Quests (t1=138 -> (16000+139)/(2*139) = 58, NOT 56)
	if br, src, err := DerivePrestartBeatRatePermille(m.Quests["q-a-002"], m); err != nil || br != 58 || src != "formula" {
		t.Fatalf("q-a-002: got (%d, %q, %v), want (58, formula, nil)", br, src, err)
	}
	// -002 suffix fallback to -001 even without a -001 quest row (t1=120 -> (16000+121)/(2*121) = 66, NOT 65)
	if br, src, err := DerivePrestartBeatRatePermille(m.Quests["q-b-002"], m); err != nil || br != 66 || src != "formula" {
		t.Fatalf("q-b-002: got (%d, %q, %v), want (66, formula, nil)", br, src, err)
	}
	// Edge single pattern fallback (t1=135 -> (16000+136)/(2*136) = 59)
	if br, src, err := DerivePrestartBeatRatePermille(m.Quests["q-edge"], m); err != nil || br != 59 || src != "formula" {
		t.Fatalf("q-edge: got (%d, %q, %v), want (59, formula, nil)", br, src, err)
	}
	// External legacy override wins over formula
	if br, src, err := DerivePrestartBeatRatePermille(m.Quests["q-legacy"], m); err != nil || br != 33 || src != "legacy_override" {
		t.Fatalf("q-legacy: got (%d, %q, %v), want (33, legacy_override, nil)", br, src, err)
	}
	// Unverified pre-Mar-2023 variant fails closed with UnsupportedRule
	if _, _, err := DerivePrestartBeatRatePermille(m.Quests["q-unv"], m); !IsUnsupportedRule(err) {
		t.Fatalf("q-unv: expected UnsupportedRule, got %v", err)
	}
	// Zero type-1 beats fails closed with InvalidInput
	if _, _, err := DerivePrestartBeatRatePermille(m.Quests["q-zero"], m); !IsInvalidInput(err) {
		t.Fatalf("q-zero: expected InvalidInput, got %v", err)
	}
}

func TestP1S3LowAudienceUnroundedCeilRenormalization(t *testing.T) {
	// Synthetic low-audience boundary: totalAud=220 (seat=44), deltas=[500,0,0,400,-300].
	// Unrounded weights w = [66000, 44000, 44000, 61600, 30800], sumW = 246400.
	// Slot 1 & Slot 2: ceil(44000 * 220 / 246400) = ceil(39.2857...) = 40 -> 1025 (pre-truncated 39 -> 1024).
	m := testSoloMasterBase()
	m.AudienceAdv = []skillScoreAdvantage{
		{ID: "adv-220", AudienceAmount: 0, AdvantagePermille: 1000},
		{ID: "adv-220", AudienceAmount: 30, AdvantagePermille: 1024},
		{ID: "adv-220", AudienceAmount: 40, AdvantagePermille: 1025},
		{ID: "adv-220", AudienceAmount: 50, AdvantagePermille: 1026},
	}
	q := m.Quests["q-test"]
	q.AudienceAdvantageID = "adv-220"
	q.MaxCapacity = 220
	m.Quests[q.ID] = q
	in := testSoloBaseInput(220, 54)
	st, err := newSoloLiveState(m, q, 0, in.Cards[:], false, 1)
	if err != nil {
		t.Fatal(err)
	}
	addEff := func(slot int, statusType int32, grade Integer) {
		st.active[slot] = append(st.active[slot], soloContribution{
			effect: OpeningStatusEffect{StatusType: statusType, Grade: grade, MaxGrade: 20, Value: grade * 50, RemainingCharts: 10},
			unit1:  50,
		})
	}
	addEff(0, 11, 10)   // +500 permil
	addEff(3, 11, 8)    // +400 permil
	addEff(4, 1006, 6)  // -300 permil

	if adv1, _ := st.audienceFactor(1, 220); adv1 != 1025 {
		t.Fatalf("H1 c2 unrounded ceil effSeat=40 expected adv=1025, got %d", adv1)
	}
	if adv2, _ := st.audienceFactor(2, 220); adv2 != 1025 {
		t.Fatalf("H1 c3 unrounded ceil effSeat=40 expected adv=1025, got %d", adv2)
	}
	// Slot 4 with -1000 permil total delta (grade 6+14=20 -> w=0) clamps cleanly to effSeat=0 -> adv=1000.
	addEff(4, 1006, 14)
	if adv4, _ := st.audienceFactor(4, 220); adv4 != 1000 {
		t.Fatalf("zero-weight slot expected adv=1000, got %d", adv4)
	}
}

func TestP1S7AutonomousRNGLaws(t *testing.T) {
	t.Run("draw_permille_rounded_continuous_uniform", func(t *testing.T) {
		m := testSoloMasterBase()
		in := testSoloBaseInput(1000, 50)
		st, err := newSoloLiveState(m, m.Quests["q-test"], 0, in.Cards[:], false, 20261122)
		if err != nil {
			t.Fatal(err)
		}
		const n = 100000
		counts := make(map[Integer]int, 101)
		var sum, sumSq float64
		for i := 0; i < n; i++ {
			v, err := st.drawPermilChecked(0, false)
			if err != nil {
				t.Fatal(err)
			}
			if v < 950 || v > 1050 {
				t.Fatalf("draw out of [950..1050]: %d", v)
			}
			counts[v]++
			d := float64(v - 1000)
			sum += d
			sumSq += d * d
		}
		// Edge bins 950 & 1050 must be ~0.005 (500/100000), decisively below 1/101 (~990).
		for _, edge := range []Integer{950, 1050} {
			if counts[edge] < 400 || counts[edge] > 620 {
				t.Fatalf("edge bin %d count=%d outside [400..620] for p=0.005", edge, counts[edge])
			}
		}
		// Interior bin 1000 must be ~0.01 (1000/100000).
		if counts[1000] < 850 || counts[1000] > 1150 {
			t.Fatalf("interior bin 1000 count=%d outside [850..1150] for p=0.01", counts[1000])
		}
		variance := sumSq/float64(n) - (sum/float64(n))*(sum/float64(n))
		if math.Abs(variance-833.5) > 20.0 {
			t.Fatalf("draw variance %.2f too far from theoretical 833.5", variance)
		}
	})

	t.Run("passives_never_crit_in_autonomous_mode", func(t *testing.T) {
		m := testSoloMasterBase()
		m.MusicCharts["chart-test"] = []TransitionMusicChart{
			{ID: "chart-test", Number: 1, Type: 1},
		}
		// Give slot 0 a scoring passive + Status 7=1000‰ and an on_critical passive on slot 1.
		addSoloSkill(&m, "syn-p-score", 3, 1000, openingEfficacy{ID: "ef-score_get-500-chart_dependence", Type: 1})
		skP := m.Skills["syn-p-score"]
		skP.Levels[0].TriggerID = "tg-live_start"
		m.Skills["syn-p-score"] = skP
		m.Triggers["tg-live_start"] = PlainSkillDetailTrigger{ID: "tg-live_start", Type: 2}
		m.Triggers["tg-crit-on-p"] = PlainSkillDetailTrigger{ID: "tg-crit-on-p", Type: 9}
		addSoloSkill(&m, "syn-p-oncrit", 3, 1000, openingEfficacy{ID: "ef-score_get-500-chart_dependence", Type: 1})
		skC := m.Skills["syn-p-oncrit"]
		skC.Levels[0].TriggerID = "tg-crit-on-p"
		m.Skills["syn-p-oncrit"] = skC

		in := testSoloBaseInput(1000, 50)
		in.Cards[0].Technique = 100000
		in.Cards[0].Skills = []ProvidedInitialLiveSkill{
			{SkillID: "syn-p-score", SkillLevel: 1, Status: OpeningSkillStatus{SkillIndex: 3, RemainCount: 1}},
		}
		in.Cards[1].Skills = []ProvidedInitialLiveSkill{
			{SkillID: "syn-p-oncrit", SkillLevel: 1, Status: OpeningSkillStatus{SkillIndex: 3, RemainCount: 1}},
		}
		// Pre-supply Status 7 = 1000 via live_start buff before syn-p-score? Even simpler: check 200 seeds with huge Technique.
		for seed := int64(1); seed <= 200; seed++ {
			in.RNGSeed = seed
			res, err := EvaluateSoloLive(in, m)
			if err != nil {
				t.Fatal(err)
			}
			for _, p := range res.Charts[0].Passives {
				if p.Critical {
					t.Fatalf("seed %d: autonomous passive %s critted unexpectedly", seed, p.SkillID)
				}
			}
		}
	})

	t.Run("critical_rate_base_cap_additive_status7_and_external_tcrit", func(t *testing.T) {
		m := testSoloMasterBase()
		q := m.Quests["q-test"]
		q.MentalThreshold = 4000 // default T_crit = min(4000, 3150) = 3150 -> D = 63000
		m.Quests[q.ID] = q
		in := testSoloBaseInput(1000, 50)
		in.Cards[0].Technique = 6300 // p0 = 6300 / 63000 = 0.10
		in.Cards[1].Technique = 999999 // p0 capped at 0.50

		st, err := newSoloLiveState(m, q, 0, in.Cards[:], false, 99)
		if err != nil {
			t.Fatal(err)
		}
		// 1) Base cap 50% on huge Technique (st7=0)
		const n = 10000
		hiCrits := 0
		for i := 0; i < n; i++ {
			if st.checkCritical(1, nil) {
				hiCrits++
			}
		}
		if hiCrits < 4750 || hiCrits > 5250 {
			t.Fatalf("base crit cap 50%% failed: got %d/%d", hiCrits, n)
		}
		// 2) Additive Status 7 = 200‰ (grade 4 * unit 50) on p0 = 0.10 -> 0.30 (rejects multiplicative 0.12)
		st.active[0] = []soloContribution{{effect: OpeningStatusEffect{StatusType: 7, Grade: 4, MaxGrade: 20, Value: 200, RemainingCharts: 10}, unit1: 50}}
		addCrits := 0
		for i := 0; i < n; i++ {
			if st.checkCritical(0, nil) {
				addCrits++
			}
		}
		if addCrits < 2750 || addCrits > 3250 {
			t.Fatalf("additive Status 7=200‰ on p0=0.10 expected ~3000/%d, got %d", n, addCrits)
		}
		// 3) Status 7 = 950‰ (grade 19 * unit 50) on p0 = 0.10 -> 1.000 (100%, NOT old 950‰ cap!)
		st.active[0] = []soloContribution{{effect: OpeningStatusEffect{StatusType: 7, Grade: 19, MaxGrade: 20, Value: 950, RemainingCharts: 10}, unit1: 50}}
		for i := 0; i < 1000; i++ {
			if !st.checkCritical(0, nil) {
				t.Fatalf("Status 7=950‰ + p0=10%% must be guaranteed 100%% crit (miss at %d)", i)
			}
		}
		// 4) External QuestCriticalThresholdSupplement override T_crit=5600 lowers p0 from 0.10 to 6300/112000=0.05625
		suppPath := filepath.Join(t.TempDir(), "qcrit.json")
		if err := os.WriteFile(suppPath, []byte(`{"quest_overrides":{"q-test":5600}}`), 0600); err != nil {
			t.Fatal(err)
		}
		if err := LoadQuestCriticalThresholdSupplement(suppPath, &m); err != nil {
			t.Fatal(err)
		}
		st.criticalThreshold = m.QuestCriticalThresholds["q-test"]
		st.active[0] = nil
		extCrits := 0
		for i := 0; i < n; i++ {
			if st.checkCritical(0, nil) {
				extCrits++
			}
		}
		if extCrits < 450 || extCrits > 680 {
			t.Fatalf("external T_crit=5600 expected ~562/%d, got %d", n, extCrits)
		}
	})

	t.Run("main_skill_calc_skill_rate_low_mental_and_status13", func(t *testing.T) {
		m := testSoloMasterBase()
		m.QuestPressures = map[string]Integer{"qp-1": 1000}
		q := m.Quests["q-test"]
		q.MentalThreshold = 10000
		q.QuestPressureID = "qp-1"
		q.MaxCapacity = 1000
		m.Quests[q.ID] = q
		in := testSoloBaseInput(1000, 50)
		in.Cards[0].Mental = 8000 // baseSR = 800‰
		st, err := newSoloLiveState(m, q, 0, in.Cards[:], false, 12345)
		if err != nil {
			t.Fatal(err)
		}
		const n = 5000
		hits := 0
		for i := 0; i < n; i++ {
			if st.checkMainSkillProbability(0, 1000, 1000, nil) {
				hits++
			}
		}
		if hits < 3820 || hits > 4180 {
			t.Fatalf("CalcSkillRate 80%% expected ~4000/%d, got %d", n, hits)
		}
		// Additive Status 13 = 200‰ (grade 4 * unit 50) raises 80% -> 100%
		st.active[0] = []soloContribution{{effect: OpeningStatusEffect{StatusType: 13, Grade: 4, MaxGrade: 20, Value: 200, RemainingCharts: 10}, unit1: 50}}
		for i := 0; i < 1000; i++ {
			if !st.checkMainSkillProbability(0, 1000, 1000, nil) {
				t.Fatalf("CalcSkillRate 80%% + st13=200‰ must be 100%% (miss at %d)", i)
			}
		}
	})
}

func TestP1S4Trigger26FullStaminaAndStatus24ContinuousRecovery(t *testing.T) {
	makeBase := func() (SoloMasterTables, SoloLiveInput) {
		m := testSoloMasterBase()
		m.Triggers = map[string]PlainSkillDetailTrigger{
			"tg-rec": {ID: "tg-rec", Type: 26},
		}
		m.Targets = map[string]openingTarget{
			"tgt-self": {ID: "tgt-self", Type: 1},
			"tgt-trig": {ID: "target-trigger-1", Type: 19},
		}
		m.Efficacies = map[string]openingEfficacy{
			"ef-rec-fix": {ID: "ef-stamina_fix_recovery-500-self", Type: 23, Description: "スタミナを500回復", SkillTargetID: "tgt-self"},
			"ef-rec-cont": {
				ID: "ef-stamina_continuous_recovery-1-self-10", Type: 62, Grade: 1, MaxGrade: 20, SkillTargetID: "tgt-self",
			},
			"ef-lb-buff": {ID: "ef-score_up-2-target_trigger-10", Type: 16, Grade: 2, MaxGrade: 20, SkillTargetID: "tgt-trig"},
		}
		m.Skills = map[string]TransitionSkill{
			"sk-fix": {
				ID: "sk-fix", CategoryType: 3,
				Levels: []TransitionSkillLevel{{
					Level: 1, CoolTime: 50, ProbabilityPermille: 1000, Stamina: 0,
					Details: []TransitionSkillDetail{{EfficacyID: "ef-rec-fix"}},
				}},
			},
			"sk-cont": {
				ID: "sk-cont", CategoryType: 3,
				Levels: []TransitionSkillLevel{{
					Level: 1, CoolTime: 50, ProbabilityPermille: 1000, Stamina: 0,
					Details: []TransitionSkillDetail{{EfficacyID: "ef-rec-cont"}},
				}},
			},
			"sk-lb-rec": {
				ID: "sk-lb-rec", CategoryType: 3,
				Levels: []TransitionSkillLevel{{
					Level: 1, CoolTime: 2, ProbabilityPermille: 1000, Stamina: 0, TriggerID: "tg-rec",
					Details: []TransitionSkillDetail{{EfficacyID: "ef-lb-buff"}},
				}},
			},
		}
		m.MusicCharts = map[string][]TransitionMusicChart{
			"chart-test": {
				{ID: "chart-test", Number: 1, Type: 1},
				{ID: "chart-test", Number: 2, Type: 1},
			},
		}
		in := testSoloBaseInput(1000, 100)
		in.LiveBonusSkills = []ProvidedInitialLiveSkill{{
			SkillID: "sk-lb-rec", SkillLevel: 1,
			Status: OpeningSkillStatus{SkillIndex: 3001, CoolTime: 0, RemainCount: 0},
		}}
		in.Decisions = map[int64]SoloChartDecision{
			1: {Beats: []SoloBeatDecision{{CardIndex: 1, DrawPermil: 1000}, {CardIndex: 2, DrawPermil: 1000}, {CardIndex: 3, DrawPermil: 1000}, {CardIndex: 4, DrawPermil: 1000}, {CardIndex: 5, DrawPermil: 1000}}},
			2: {Beats: []SoloBeatDecision{{CardIndex: 1, DrawPermil: 1000}, {CardIndex: 2, DrawPermil: 1000}, {CardIndex: 3, DrawPermil: 1000}, {CardIndex: 4, DrawPermil: 1000}, {CardIndex: 5, DrawPermil: 1000}}},
		}
		return m, in
	}

	t.Run("full_stamina_eff23_triggers_tg26", func(t *testing.T) {
		m, in := makeBase()
		// Card 1 starts at 100% MaxStamina; eff 23 req=500 > 0 must still fire Trigger 26!
		in.Cards[0].Skills = []ProvidedInitialLiveSkill{{
			SkillID: "sk-fix", SkillLevel: 1,
			Status: OpeningSkillStatus{SkillIndex: 3, CoolTime: 0},
		}}
		res, err := EvaluateSoloLive(in, m)
		if err != nil {
			t.Fatal(err)
		}
		firedLB := false
		for _, p := range res.Charts[0].Passives {
			if p.CardIndex == 999 && p.SkillIndex == 3001 {
				firedLB = true
				if len(p.Details) != 1 || len(p.Details[0].TargetSlots) != 1 || p.Details[0].TargetSlots[0] != 1 {
					t.Fatalf("expected target-trigger [1], got %+v", p.Details)
				}
			}
		}
		if !firedLB {
			t.Fatalf("expected Trigger 26 LiveBonus to fire on full-stamina req>0 eff 23 recovery")
		}
	})

	t.Run("status24_continuous_tick_triggers_tg26_and_negative_control", func(t *testing.T) {
		m, in := makeBase()
		// Card 1 applies Status 24 on chart 1; on chart 1 tickEndOfChart ticks Status 24 -> LiveBonus fires in post_main!
		in.Cards[0].Skills = []ProvidedInitialLiveSkill{{
			SkillID: "sk-cont", SkillLevel: 1,
			Status: OpeningSkillStatus{SkillIndex: 3, CoolTime: 0},
		}}
		res, err := EvaluateSoloLive(in, m)
		if err != nil {
			t.Fatal(err)
		}
		firedCh1 := false
		for _, p := range res.Charts[0].Passives {
			if p.CardIndex == 999 && p.SkillIndex == 3001 && p.Phase == "post_main" {
				firedCh1 = true
			}
		}
		if !firedCh1 {
			t.Fatalf("expected Trigger 26 LiveBonus to fire after Status 24 tickEndOfChart")
		}
		// Negative control: no recovery skill at all -> LiveBonus must NOT fire.
		m2, in2 := makeBase()
		res2, err := EvaluateSoloLive(in2, m2)
		if err != nil {
			t.Fatal(err)
		}
		for _, ch := range res2.Charts {
			for _, p := range ch.Passives {
				if p.CardIndex == 999 {
					t.Fatalf("unexpected Trigger 26 LiveBonus activation without recovery: %+v", p)
				}
			}
		}
	})
}

func TestP1S5PreLockedMainSkillLowStaminaDrain(t *testing.T) {
	boolPtr := func(v bool) *bool { return &v }
	m := testSoloMasterBase()
	m.Triggers = map[string]PlainSkillDetailTrigger{
		"tg-before-sp": {ID: "tg-before-sp", Type: 37},
	}
	m.Targets = map[string]openingTarget{
		"tgt-self": {ID: "tgt-self", Type: 1},
	}
	m.Efficacies = map[string]openingEfficacy{
		"ef-sp-score": {ID: "ef-score_get-1000", Type: 1},
		"ef-pass-up":  {ID: "ef-score_up-2-10-self", Type: 16, SkillTargetID: "tgt-self"},
	}
	m.Skills = map[string]TransitionSkill{
		"sk-sp": {
			ID: "sk-sp", CategoryType: 1,
			Levels: []TransitionSkillLevel{{
				Level: 1, CoolTime: 50, ProbabilityPermille: 1000, Stamina: 1500,
				Details: []TransitionSkillDetail{{EfficacyID: "ef-sp-score"}},
			}},
		},
		"sk-drain": {
			ID: "sk-drain", CategoryType: 3,
			Levels: []TransitionSkillLevel{{
				Level: 1, CoolTime: 50, ProbabilityPermille: 1000, Stamina: 2500, TriggerID: "tg-before-sp",
				Details: []TransitionSkillDetail{{EfficacyID: "ef-pass-up"}},
			}},
		},
	}
	m.MusicCharts = map[string][]TransitionMusicChart{
		"chart-test": {{ID: "chart-test", Number: 1, Type: 3, Position: 1}},
	}
	// Positive: pre-chart stamina 2800 >= SP fee 1500; pre_main drains 2500 -> 300 < 1500; SP STILL fires, logs fee=1500, clamps stamina=0!
	in := testSoloBaseInput(1000, 100)
	in.Cards[0].Stamina = 2800
	in.Cards[0].MaxStamina = 5000
	in.Cards[0].Skills = []ProvidedInitialLiveSkill{
		{SkillID: "sk-sp", SkillLevel: 1, Status: OpeningSkillStatus{SkillIndex: 1}},
		{SkillID: "sk-drain", SkillLevel: 1, Status: OpeningSkillStatus{SkillIndex: 1001}},
	}
	in.Decisions = map[int64]SoloChartDecision{
		1: {Main: &SoloSkillDecision{Fired: boolPtr(true), Critical: boolPtr(false), DrawPermil: 1000}},
	}
	res, err := EvaluateSoloLive(in, m)
	if err != nil {
		t.Fatal(err)
	}
	if res.Charts[0].MainSkill == nil || !res.Charts[0].MainSkill.Activated {
		t.Fatalf("expected pre-locked SP skill to activate despite pre_main stamina drain")
	}
	if res.Charts[0].MainSkill.StaminaFee != 1500 {
		t.Fatalf("expected logged full StaminaFee=1500, got %d", res.Charts[0].MainSkill.StaminaFee)
	}
	if res.Charts[0].Cards[0].Stamina != 0 {
		t.Fatalf("expected final clamped stamina=0, got %d", res.Charts[0].Cards[0].Stamina)
	}
	// Negative control: pre-chart stamina 1499 < SP fee 1500 -> must fail with StaminaShortage!
	inNeg := testSoloBaseInput(1000, 100)
	inNeg.Cards[0].Stamina = 1499
	inNeg.Cards[0].MaxStamina = 5000
	inNeg.Cards[0].Skills = []ProvidedInitialLiveSkill{
		{SkillID: "sk-sp", SkillLevel: 1, Status: OpeningSkillStatus{SkillIndex: 1}},
	}
	resNeg, err := EvaluateSoloLive(inNeg, m)
	if err != nil {
		t.Fatal(err)
	}
	if resNeg.Charts[0].MainSkill != nil {
		t.Fatalf("expected SP skill with pre-chart stamina 1499 < 1500 to fail, but it activated")
	}
	if len(resNeg.Charts[0].Failures) != 1 {
		t.Fatalf("expected 1 StaminaShortage failure, got %+v", resNeg.Charts[0].Failures)
	}
}

func TestP1S6ExactScoreRatesEff43Eff68Eff4(t *testing.T) {
	boolPtr := func(v bool) *bool { return &v }
	// Synthetic eff 43 non-FMA IEEE-754 float64 checks
	for _, tc := range []struct {
		nom, paid, want Integer
	}{
		{4000, 10000, 8400},
		{4000, 5000, 6200},
		{4000, 2500, 5100},
		{4000, 1000, 4440},
		{5000, 300, 5165},
	} {
		if got := cumulativeStaminaEffectiveRate(tc.nom, tc.paid); got != tc.want {
			t.Fatalf("cumulativeStaminaEffectiveRate(%d, %d) = %d, want %d", tc.nom, tc.paid, got, tc.want)
		}
	}

	// P1-S6b: eff 68 330‰ per matching group member (cnt = 1, 3, 5 -> 9975, 14925, 19875 on nom=7500)
	for _, tc := range []struct {
		cnt  int
		want Integer
	}{
		{1, 9975},
		{3, 14925},
		{5, 19875},
	} {
		m := testSoloMasterBase()
		m.AudienceAdv = nil
		m.CharacterGroups = map[string]map[string]bool{"grp1": {"c-match": true}}
		m.Efficacies = map[string]openingEfficacy{
			"ef-g68": {ID: "ef-score_get_by_character_count-grp1-7500", Type: 68},
		}
		m.Skills = map[string]TransitionSkill{
			"sk-g68": {ID: "sk-g68", CategoryType: 1, Levels: []TransitionSkillLevel{{Level: 1, ProbabilityPermille: 1000, Details: []TransitionSkillDetail{{EfficacyID: "ef-g68"}}}}},
		}
		m.MusicCharts = map[string][]TransitionMusicChart{"chart-test": {{ID: "chart-test", Number: 1, Type: 3, Position: 1}}}
		in := testSoloBaseInput(1000, 100)
		in.Cards[0].Dance = 1000
		in.Cards[0].Vocal = 1000
		in.Cards[0].Visual = 1000
		for i := 0; i < 5; i++ {
			if i < tc.cnt {
				in.Cards[i].CharacterID = "c-match"
			} else {
				in.Cards[i].CharacterID = "c-other"
			}
		}
		in.Cards[0].Skills = []ProvidedInitialLiveSkill{{SkillID: "sk-g68", SkillLevel: 1, Status: OpeningSkillStatus{SkillIndex: 1}}}
		in.Decisions = map[int64]SoloChartDecision{1: {Main: &SoloSkillDecision{Fired: boolPtr(true), Critical: boolPtr(false), DrawPermil: 1000}}}
		res, err := EvaluateSoloLive(in, m)
		if err != nil {
			t.Fatal(err)
		}
		// attr=1000, questW=1000, audF=1000, comboF=1000, bonus=1000, draw=1000 -> score == rate!
		if got := res.Charts[0].MainSkill.Score; got != tc.want {
			t.Fatalf("eff 68 cnt=%d got score/rate=%d, want %d", tc.cnt, got, tc.want)
		}
	}

	// P1-S6c: eff 4 exact 4-pin quadratic zero-float formula
	for _, tc := range []struct {
		name     string
		nom      Integer
		totalAud Integer
		seats    [5]Integer
		deltas   [5]Integer
		wantRate Integer
	}{
		{"solo_share_200", 450, 100, [5]Integer{20, 20, 20, 20, 20}, [5]Integer{}, 579},
		{"solo_share_208", 450, 100, [5]Integer{20, 20, 20, 20, 20}, [5]Integer{0, 150, 0, -350, 0}, 577},
		{"solo_share_215", 450, 100, [5]Integer{20, 20, 20, 20, 20}, [5]Integer{0, -350, 0, 0, 0}, 574},
		{"battle_share_97", 900, 80000, [5]Integer{8000, 8000, 8000, 8000, 50400}, [5]Integer{}, 1230},
	} {
		m := testSoloMasterBase()
		m.AudienceAdv = nil
		m.Efficacies = map[string]openingEfficacy{
			"ef-e4": {ID: fmt.Sprintf("ef-score_get_by_less_fan_amount-%d", tc.nom), Type: 4},
		}
		m.Skills = map[string]TransitionSkill{
			"sk-e4": {ID: "sk-e4", CategoryType: 1, Levels: []TransitionSkillLevel{{Level: 1, ProbabilityPermille: 1000, Details: []TransitionSkillDetail{{EfficacyID: "ef-e4"}}}}},
		}
		m.MusicCharts = map[string][]TransitionMusicChart{"chart-test": {{ID: "chart-test", Number: 1, Type: 3, Position: 1}}}
		q := m.Quests["q-test"]
		in := testSoloBaseInput(tc.totalAud, 100)
		in.Cards[0].Dance = 1000
		in.Cards[0].Vocal = 1000
		in.Cards[0].Visual = 1000
		in.CardAudiences = tc.seats
		in.HasCardAudiences = true
		st, err := newSoloLiveState(m, q, 0, in.Cards[:], false, 1)
		if err != nil {
			t.Fatal(err)
		}
		st.cardAudiences = tc.seats[:]
		for j := 0; j < 5; j++ {
			if tc.deltas[j] > 0 {
				st.active[j] = []soloContribution{{effect: OpeningStatusEffect{StatusType: 11, Grade: 3, MaxGrade: 20, Value: tc.deltas[j], RemainingCharts: 10}, unit1: 50}}
			} else if tc.deltas[j] < 0 {
				st.active[j] = []soloContribution{{effect: OpeningStatusEffect{StatusType: 1006, Grade: 7, MaxGrade: 20, Value: -tc.deltas[j], RemainingCharts: 10}, unit1: 50}}
			}
		}
		pe := soloParsedEfficacy{category: soloCatScore, efficacy: m.Efficacies["ef-e4"], ratePermille: tc.nom}
		sc, _, err := st.computeSkillDetailScoreWithScale(1, 0, m.Skills["sk-e4"].Levels[0], pe, SoloTriggerContext{}, 0, false, 1000, tc.totalAud)
		if err != nil {
			t.Fatal(err)
		}
		// Remove directBonus if any (only on slot 0 which has delta=0 in all 4 pins); audBase=1000, attr=1000 -> sc == wantRate!
		if sc != tc.wantRate {
			t.Fatalf("eff 4 pin %s got %d, want %d", tc.name, sc, tc.wantRate)
		}
	}
}

func TestP1S13BeforeCriticalTriggerlessPassiveOnMainAndBeat(t *testing.T) {
	boolPtr := func(v bool) *bool { return &v }
	makeEnv := func(chartType Integer) (SoloMasterTables, SoloLiveInput) {
		m := testSoloMasterBase()
		m.Targets = map[string]openingTarget{"tgt-all": {ID: "tgt-all", Type: 2}}
		m.Efficacies = map[string]openingEfficacy{
			"ef-st9":  {ID: "ef-stamina_consumption_reduction-6-all-10", Type: 11, Grade: 6, MaxGrade: 20, SkillTargetID: "tgt-all"},
			"ef-sc":   {ID: "ef-score_get-1000", Type: 1},
			"ef-main": {ID: "ef-score_get-500", Type: 1},
		}
		m.Skills = map[string]TransitionSkill{
			"sk-st9": {
				ID: "sk-st9", CategoryType: 3,
				Levels: []TransitionSkillLevel{{Level: 1, CoolTime: 50, ProbabilityPermille: 1000, Stamina: 0, Details: []TransitionSkillDetail{{EfficacyID: "ef-st9"}}}},
			},
			"sk-trigless": {
				ID: "sk-trigless", CategoryType: 3,
				Levels: []TransitionSkillLevel{{Level: 1, CoolTime: 70, ProbabilityPermille: 1000, Stamina: 5000, Details: []TransitionSkillDetail{{EfficacyID: "ef-sc"}}}},
			},
			"sk-main": {
				ID: "sk-main", CategoryType: 2,
				Levels: []TransitionSkillLevel{{Level: 1, CoolTime: 50, ProbabilityPermille: 1000, Stamina: 1000, Details: []TransitionSkillDetail{{EfficacyID: "ef-main"}}}},
			},
		}
		m.MusicCharts = map[string][]TransitionMusicChart{
			"chart-test": {{ID: "chart-test", Number: 1, Type: chartType, Position: 4}},
		}
		in := testSoloBaseInput(1000, 100)
		// Card 2 has higher Mental than Card 4 so Card 2 is scanned BEFORE Card 4 in chart-start pre_main!
		in.Cards[1].Mental = 9000
		in.Cards[1].Stamina = 3500 // < 5000 before Status 9 (300‰ -> fee=3500), affordable after Card 4 grants Status 9!
		in.Cards[1].MaxStamina = 10000
		in.Cards[1].Skills = []ProvidedInitialLiveSkill{{SkillID: "sk-trigless", SkillLevel: 1, Status: OpeningSkillStatus{SkillIndex: 1001}}}
		in.Cards[3].Mental = 5000
		in.Cards[3].Stamina = 5000
		in.Cards[3].MaxStamina = 10000
		in.Cards[3].Skills = []ProvidedInitialLiveSkill{
			{SkillID: "sk-main", SkillLevel: 1, Status: OpeningSkillStatus{SkillIndex: 2}},
			{SkillID: "sk-st9", SkillLevel: 1, Status: OpeningSkillStatus{SkillIndex: 3}},
		}
		return m, in
	}

	// Controlled A/B on Main A-skill: crit=False waits for post_main (CT=70); crit=True fires in pre_main (CT=69)!
	for _, critMain := range []bool{false, true} {
		m, in := makeEnv(2)
		in.Decisions = map[int64]SoloChartDecision{
			1: {Main: &SoloSkillDecision{Fired: boolPtr(true), Critical: boolPtr(critMain), DrawPermil: 1000}},
		}
		res, err := EvaluateSoloLive(in, m)
		if err != nil {
			t.Fatal(err)
		}
		var found *SoloSkillResult
		for i := range res.Charts[0].Passives {
			p := &res.Charts[0].Passives[i]
			if p.CardIndex == 2 && p.SkillIndex == 1001 {
				found = p
			}
		}
		if found == nil {
			t.Fatalf("critMain=%v: expected c2/sk1001 to activate", critMain)
		}
		wantPhase := "post_main"
		wantCT := Integer(70)
		if critMain {
			wantPhase = "pre_main"
			wantCT = 69
		}
		if found.Phase != wantPhase {
			t.Fatalf("critMain=%v: phase=%q, want %q", critMain, found.Phase, wantPhase)
		}
		if critMain {
			// Main skill stamina fee (1000 * 700/1000 = 700 with Status 9=300‰) is already deducted before Pass 2 before_critical snapshot!
			if gotC4St := found.Cards[3].Stamina; gotC4St != 4300 {
				t.Fatalf("critMain=true: expected c4 post-fee stamina=4300 in before_critical passive snapshot, got %d", gotC4St)
			}
		}
		if gotCT := res.Charts[0].Cards[1].SkillStatuses[0].CoolTime; gotCT != wantCT {
			t.Fatalf("critMain=%v: end CT=%d, want %d", critMain, gotCT, wantCT)
		}
	}

	// Beat chart: Beat c1 non-crit, Beat c2 crit -> c2/sk1001 fires before Beat c2 with BeforeBeatCardIndex=2,
	// phase="pre_main", end CT=69, and UserScores BEFORE beat scores are credited!
	m, in := makeEnv(1)
	in.Decisions = map[int64]SoloChartDecision{
		1: {Beats: []SoloBeatDecision{
			{CardIndex: 1, Critical: false, DrawPermil: 1000},
			{CardIndex: 2, Critical: true, DrawPermil: 1000},
			{CardIndex: 3, Critical: false, DrawPermil: 1000},
			{CardIndex: 4, Critical: false, DrawPermil: 1000},
			{CardIndex: 5, Critical: false, DrawPermil: 1000},
		}},
	}
	res, err := EvaluateSoloLive(in, m)
	if err != nil {
		t.Fatal(err)
	}
	var c2p *SoloSkillResult
	for i := range res.Charts[0].Passives {
		p := &res.Charts[0].Passives[i]
		if p.CardIndex == 2 && p.SkillIndex == 1001 {
			c2p = p
		}
	}
	if c2p == nil {
		t.Fatalf("expected c2/sk1001 to fire before critical Beat c2")
	}
	if c2p.Phase != "pre_main" || c2p.BeforeBeatCardIndex != 2 {
		t.Fatalf("got phase=%q before_beat=%d, want pre_main / 2", c2p.Phase, c2p.BeforeBeatCardIndex)
	}
	if c2p.UserScores[0] != c2p.Score {
		t.Fatalf("expected Beat-interleaved passive UserScores[0]=%d (without Beat c1 score yet), got %d", c2p.Score, c2p.UserScores[0])
	}
	if gotCT := res.Charts[0].Cards[1].SkillStatuses[0].CoolTime; gotCT != 69 {
		t.Fatalf("expected end CT=69 after pre_main beat before_critical passive, got %d", gotCT)
	}
}

func TestD11LiveResultEmitsBeatRatePermille(t *testing.T) {
	// 1. SoloLiveResult emits derived formula BR, legacy override BR, and explicit BR cleanly in JSON.
	m := testSoloMasterBase()
	var ch001 []TransitionMusicChart
	for i := 1; i <= 137; i++ {
		ch001 = append(ch001, TransitionMusicChart{ID: "chart-test-001", Number: Integer(i), Type: 1})
	}
	m.MusicCharts = map[string][]TransitionMusicChart{
		"chart-test-001": ch001,
		"chart-test-002": {{ID: "chart-test-002", Number: 1, Type: 1}},
	}
	baseQ := m.Quests["q-test"]
	qFormula := baseQ
	qFormula.ID = "q-formula"
	qFormula.MusicID = "music-test"
	qFormula.MusicChartPatternID = "chart-test-002"
	qLegacy := baseQ
	qLegacy.ID = "q-legacy"
	qLegacy.MusicID = "music-legacy"
	qLegacy.MusicChartPatternID = "chart-test-002"
	m.Quests["q-formula"] = qFormula
	m.Quests["q-legacy"] = qLegacy
	m.MusicBeatRateOverrides = map[string]Integer{"music-legacy": 33}

	inFormula := testSoloBaseInput(1000, 0)
	inFormula.QuestID = "q-formula"
	resFormula, err := EvaluateSoloLive(inFormula, m)
	if err != nil {
		t.Fatal(err)
	}
	if resFormula.BeatRatePermille != 58 {
		t.Fatalf("formula SoloLiveResult.BeatRatePermille=%d, want 58", resFormula.BeatRatePermille)
	}
	rawF, err := json.Marshal(resFormula)
	if err != nil {
		t.Fatal(err)
	}
	var objF map[string]any
	if err := json.Unmarshal(rawF, &objF); err != nil {
		t.Fatal(err)
	}
	if got, ok := objF["beat_rate_permille"].(string); !ok || got != "58" {
		t.Fatalf("SoloLiveResult JSON beat_rate_permille=%#v, want \"58\"", objF["beat_rate_permille"])
	}

	inLegacy := testSoloBaseInput(1000, 0)
	inLegacy.QuestID = "q-legacy"
	resLegacy, err := EvaluateSoloLive(inLegacy, m)
	if err != nil {
		t.Fatal(err)
	}
	if resLegacy.BeatRatePermille != 33 {
		t.Fatalf("legacy SoloLiveResult.BeatRatePermille=%d, want 33", resLegacy.BeatRatePermille)
	}

	inExplicit := testSoloBaseInput(1000, 77)
	inExplicit.QuestID = "q-formula"
	resExplicit, err := EvaluateSoloLive(inExplicit, m)
	if err != nil {
		t.Fatal(err)
	}
	if resExplicit.BeatRatePermille != 77 {
		t.Fatalf("explicit SoloLiveResult.BeatRatePermille=%d, want 77", resExplicit.BeatRatePermille)
	}

	// 2. BattleLiveResult emits DerivePrestartBeatRatePermille (formula & legacy override),
	// 8000/beatCount fallback when MusicID is empty, and explicit beat_rate_permille in JSON.
	var battleCards [10]SoloCardInput
	for i := 0; i < 10; i++ {
		c := inFormula.Cards[i%5]
		c.CardIndex = int32(i + 1)
		battleCards[i] = c
	}
	bResFormula, err := SimulateBattleLive(BattleLiveInput{
		QuestID: "q-formula", TotalAudience: 1000, BeatRatePermille: 0, Cards: battleCards,
	}, m)
	if err != nil {
		t.Fatal(err)
	}
	if bResFormula.BeatRatePermille != 58 {
		t.Fatalf("formula BattleLiveResult.BeatRatePermille=%d, want 58", bResFormula.BeatRatePermille)
	}
	bResLegacy, err := SimulateBattleLive(BattleLiveInput{
		QuestID: "q-legacy", TotalAudience: 1000, BeatRatePermille: 0, Cards: battleCards,
	}, m)
	if err != nil {
		t.Fatal(err)
	}
	if bResLegacy.BeatRatePermille != 33 {
		t.Fatalf("legacy BattleLiveResult.BeatRatePermille=%d, want 33", bResLegacy.BeatRatePermille)
	}
	qNoMusic := baseQ
	qNoMusic.ID = "q-no-music"
	qNoMusic.MusicID = ""
	qNoMusic.MusicChartPatternID = "chart-test-002"
	m.Quests["q-no-music"] = qNoMusic
	bResFallback, err := SimulateBattleLive(BattleLiveInput{
		QuestID: "q-no-music", TotalAudience: 1000, BeatRatePermille: 0, Cards: battleCards,
	}, m)
	if err != nil {
		t.Fatal(err)
	}
	if bResFallback.BeatRatePermille != 8000 {
		t.Fatalf("synthetic no-music BattleLiveResult.BeatRatePermille=%d, want 8000", bResFallback.BeatRatePermille)
	}
	bResExplicit, err := SimulateBattleLive(BattleLiveInput{
		QuestID: "q-formula", TotalAudience: 1000, BeatRatePermille: 64, Cards: battleCards,
	}, m)
	if err != nil {
		t.Fatal(err)
	}
	if bResExplicit.BeatRatePermille != 64 {
		t.Fatalf("explicit BattleLiveResult.BeatRatePermille=%d, want 64", bResExplicit.BeatRatePermille)
	}
	rawB, err := json.Marshal(bResExplicit)
	if err != nil {
		t.Fatal(err)
	}
	var objB map[string]any
	if err := json.Unmarshal(rawB, &objB); err != nil {
		t.Fatal(err)
	}
	if got, ok := objB["beat_rate_permille"].(string); !ok || got != "64" {
		t.Fatalf("BattleLiveResult JSON beat_rate_permille=%#v, want \"64\"", objB["beat_rate_permille"])
	}
}
