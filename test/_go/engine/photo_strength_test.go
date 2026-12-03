package engine

import (
	"fmt"
	"math"
	"testing"
)

func photoTestStatus(t *testing.T, effects []OpeningStatusEffect, status int32) OpeningStatusEffect {
	t.Helper()
	for _, effect := range effects {
		if effect.StatusType == status {
			return effect
		}
	}
	t.Fatalf("status %d missing from %+v", status, effects)
	return OpeningStatusEffect{}
}

func TestStrengthDurationExtensions(t *testing.T) {
	for _, tc := range []struct {
		name        string
		description string
		received    Integer
		given       Integer
		skillBeats  Integer
		want        int32 // Remaining after the first tick.
	}{
		{"ordinary", "[8ビート]", 2, 3, 4, 16},
		{"photo crosses 999", "[997ビート]", 1, 3, 0, 1000},
		{"photo extends a 999-beat grant", "", 1, 3, 0, 1002},
		{"skill extends a 999-beat grant", "", 0, 0, 16, 1014},
		{"stacked photo and skill", "", 1, 3, 16, 1018},
		{"largest wire duration", "[8ビート]", math.MaxInt32 - 8, 0, 0, math.MaxInt32 - 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m := testSoloMasterBase()
			m.MusicCharts["chart-test"] = []TransitionMusicChart{{ID: "chart-test", Number: 1, Type: 1}}
			effects := []openingEfficacy{{ID: "grant-vocal", Type: 14, Grade: 2, MaxGrade: 20, Description: tc.description, SkillTargetID: "target-self"}}
			if tc.skillBeats > 0 {
				effects = append(effects, openingEfficacy{ID: fmt.Sprintf("ef-strength_effect_count_increase-%d-target-self", tc.skillBeats), Type: 25, SkillTargetID: "target-self"})
			}
			addSoloSkill(&m, "buff", 3, 1000, effects...)
			in := testSoloBaseInput(1000, 50)
			in.Cards[0].Skills = []ProvidedInitialLiveSkill{{SkillID: "buff", SkillLevel: 1, Status: OpeningSkillStatus{SkillIndex: 3, RemainCount: 1}}}
			in.Cards[0].StrengthModifiers = []StrengthEffectModifier{
				{EffectType: 28, StatusEffectType: 2, Value: tc.received},
				{EffectType: 30, StatusEffectType: 2, Value: tc.given},
			}
			result, err := EvaluateSoloLive(in, m)
			if err != nil {
				t.Fatal(err)
			}
			got := photoTestStatus(t, result.Charts[0].Cards[0].Effects, 2)
			if got.RemainingCharts != tc.want || got.Grade != 2 {
				t.Fatalf("got %+v, want grade 2 with %d beats left", got, tc.want)
			}
		})
	}
}

func TestStatusDurationRejectsWireOverflow(t *testing.T) {
	effect := OpeningStatusEffect{RemainingCharts: 999}
	if err := extendStatusDuration(&effect, math.MaxInt64); !IsInvalidInput(err) || effect.RemainingCharts != 999 {
		t.Fatalf("unrepresentable duration: got %d beats, error %v", effect.RemainingCharts, err)
	}
}

func TestPhotoGradeSkipsIneligibleEffects(t *testing.T) {
	m := testSoloMasterBase()
	m.MusicCharts["chart-test"] = []TransitionMusicChart{{ID: "chart-test", Number: 1, Type: 1}}
	addSoloSkill(&m, "buffs", 3, 1000,
		openingEfficacy{ID: "ef-score_get_by_strength_effect_count_limit_increase-10-target-self", Type: 113, Description: "[6ビート]", SkillTargetID: "target-self"},
		openingEfficacy{ID: "vocal-cap-release", Type: 77, Grade: 5, MaxGrade: 10, Description: "[6ビート]", SkillTargetID: "target-self"},
		openingEfficacy{ID: "vocal-amplifier", Type: 95, Grade: 5, MaxGrade: 10, Description: "[6ビート]", SkillTargetID: "target-self"},
		openingEfficacy{ID: "vocal-up", Type: 14, Grade: 4, MaxGrade: 20, Description: "[6ビート]", SkillTargetID: "target-self"},
	)
	in := testSoloBaseInput(1000, 50)
	in.Cards[0].Skills = []ProvidedInitialLiveSkill{{SkillID: "buffs", SkillLevel: 1, Status: OpeningSkillStatus{SkillIndex: 3, RemainCount: 1}}}
	for _, status := range []int32{59, 28, 46, 2} {
		m.StrengthSt[status] = true
		in.Cards[0].StrengthModifiers = append(in.Cards[0].StrengthModifiers,
			StrengthEffectModifier{EffectType: 27, StatusEffectType: status, Value: 1},
			StrengthEffectModifier{EffectType: 29, StatusEffectType: status, Value: 2})
	}
	result, err := EvaluateSoloLive(in, m)
	if err != nil {
		t.Fatal(err)
	}
	for status, grade := range map[int32]Integer{59: 0, 28: 5, 46: 5, 2: 7} {
		got := photoTestStatus(t, result.Charts[0].Cards[0].Effects, status)
		if got.Grade != grade || got.RemainingCharts != 5 || len(got.StatusReasons) != 1 {
			t.Fatalf("status %d: got %+v, want grade %d with its original duration and source", status, got, grade)
		}
	}
}

func TestBattlePhotoGradeDuringStatus1008(t *testing.T) {
	for _, tc := range []struct {
		name      string
		before    Integer // Base grade granted before 1008, with a +1 recipient photo.
		during    Integer // Base grade granted during 1008, with +1 caster and +1 recipient photos.
		capped    Integer
		released  Integer
		surviving Integer // Grade of the second buff after the first expires.
	}{
		{"below cap", 0, 5, 7, 7, 7},
		{"new photo crosses cap", 0, 9, 10, 11, 11},
		{"preexisting photo recovers", 10, 0, 10, 11, 0},
		{"existing stack crosses cap", 7, 1, 10, 11, 3},
		{"native base alone exceeds cap", 0, 12, 10, 14, 14},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m := testBattleMasterBase()
			charts := make([]TransitionMusicChart, 5)
			for i := range charts {
				charts[i] = TransitionMusicChart{ID: "chart-battle", Number: Integer(i + 1), Type: 1}
			}
			charts[1].Type, charts[1].Position = 2, 1
			if tc.before > 0 {
				charts[0].Type, charts[0].Position = 2, 1
			}
			if tc.during > 0 {
				charts[2].Type, charts[2].Position = 2, 2
			}
			in := testBattleBaseInput(&m, charts)
			grant := func(chart int64, card int32, id string, effect openingEfficacy) {
				addBattleSkill(&m, id, 2, 1000, effect)
				in.Cards[card-1].Skills = []ProvidedInitialLiveSkill{{SkillID: id, SkillLevel: 1, Status: OpeningSkillStatus{SkillIndex: 1}}}
				fired := true
				in.Decisions[chart] = BattleChartDecision{ClashWinnerCardIndex: &card, SoloChartDecision: SoloChartDecision{Main: &SoloSkillDecision{Fired: &fired}}}
			}
			in.Cards[0].StrengthModifiers = []StrengthEffectModifier{{EffectType: 27, StatusEffectType: 2, Value: 1}}
			in.Cards[1].StrengthModifiers = []StrengthEffectModifier{{EffectType: 29, StatusEffectType: 2, Value: 1}}
			if tc.before > 0 {
				grant(1, 1, "early", openingEfficacy{ID: "early-vocal", Type: 14, Grade: tc.before, MaxGrade: 20, Description: "[5ビート]", SkillTargetID: "target-self"})
			}
			grant(2, 6, "restriction", openingEfficacy{ID: "limit", Type: 71, Grade: 10, MaxGrade: 10, Description: "[3ビート]", SkillTargetID: "target-opponent_center"})
			if tc.during > 0 {
				grant(3, 2, "late", openingEfficacy{ID: "late-vocal", Type: 14, Grade: tc.during, MaxGrade: 20, Description: "[8ビート]", SkillTargetID: "target-center"})
			}
			result, err := SimulateBattleLive(in, m)
			if err != nil {
				t.Fatal(err)
			}
			if cap := photoTestStatus(t, result.Charts[2].Cards[0].Effects, 1008); cap.RemainingCharts != 1 || cap.Value != 500 {
				t.Fatalf("unexpected restriction at chart 3: %+v", cap)
			}
			for i, want := range []Integer{tc.capped, tc.released, tc.surviving} {
				effects := result.Charts[i+2].Cards[0].Effects
				if want == 0 {
					if len(effects) != 0 {
						t.Fatalf("chart %d: expected all effects to have expired, got %+v", i+3, effects)
					}
					continue
				}
				got := photoTestStatus(t, effects, 2)
				if got.Grade != want || got.Value != 50*want {
					t.Fatalf("chart %d: got %+v, want grade %d", i+3, got, want)
				}
			}
		})
	}
}
