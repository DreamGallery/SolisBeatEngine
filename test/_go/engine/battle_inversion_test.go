package engine

import (
	"fmt"
	"testing"
)

func TestBattleStatus1008InversionUsesEachStrengthMaximum(t *testing.T) {
	for _, tc := range []struct {
		name                   string
		restrictionGrades      []Integer
		want10, want20, want30 Integer // bonus for each normal maximum
	}{
		{"half", []Integer{10}, 5, 10, 15},
		{"quarter", []Integer{5}, 2, 5, 7},
		{"overlapping restrictions capped at grade 10", []Integer{6, 6}, 5, 10, 15},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m := testBattleMasterBase()
			m.StrengthSt[21] = true
			m.StrengthSt[56] = true
			charts := make([]TransitionMusicChart, 8)
			for i := range charts {
				charts[i] = TransitionMusicChart{ID: "chart-battle", Number: Integer(i + 1), Type: 1}
			}
			charts[0].Type, charts[0].Position = 2, 1
			charts[1].Type, charts[1].Position = 2, 1
			charts[2].Type, charts[2].Position = 2, 2
			in := testBattleBaseInput(&m, charts)
			var restrictions []openingEfficacy
			for i, grade := range tc.restrictionGrades {
				restrictions = append(restrictions, openingEfficacy{
					ID: fmt.Sprintf("limit-%d", i), Type: 71, Grade: grade, MaxGrade: 10,
					SkillTargetID: "target-opponent_center", Description: "[20ビート]",
				})
			}
			addBattleSkill(&m, "limit", 2, 1000, restrictions...)
			addBattleSkill(&m, "strengths", 2, 1000,
				openingEfficacy{ID: "attention-short", Type: 21, Grade: 1, MaxGrade: 10, LimitBreakMaxGrade: 20, SkillTargetID: "target-self", Description: "[3ビート]"},
				openingEfficacy{ID: "attention-long", Type: 21, Grade: 1, MaxGrade: 10, LimitBreakMaxGrade: 20, SkillTargetID: "target-self", Description: "[6ビート]"},
				openingEfficacy{ID: "score", Type: 16, Grade: 2, MaxGrade: 20, SkillTargetID: "target-self", Description: "[8ビート]"},
				openingEfficacy{ID: "extra-sp", Type: 59, Grade: 2, MaxGrade: 30, SkillTargetID: "target-self", Description: "[8ビート]"},
				openingEfficacy{ID: "reflection", Type: 108, Grade: 1, MaxGrade: 1, SkillTargetID: "target-self", Description: "[8ビート]"},
			)
			addBattleSkill(&m, "invert", 2, 1000, openingEfficacy{ID: "invert-center", Type: 44, SkillTargetID: "target-center"})
			yes := true
			for i, cast := range []struct {
				card int32
				id   string
			}{{6, "limit"}, {1, "strengths"}, {2, "invert"}} {
				in.Cards[cast.card-1].Skills = []ProvidedInitialLiveSkill{{SkillID: cast.id, SkillLevel: 1, Status: OpeningSkillStatus{SkillIndex: 1}}}
				beat := int64(i + 1)
				in.Decisions[beat] = BattleChartDecision{ClashWinnerCardIndex: &cast.card, SoloChartDecision: SoloChartDecision{ChartNumber: beat, Main: &SoloSkillDecision{Fired: &yes}}}
			}
			res, err := SimulateBattleLive(in, m)
			if err != nil {
				t.Fatal(err)
			}
			effectAt := func(beat int, status int32) OpeningStatusEffect {
				for _, e := range res.Charts[beat-1].Cards[0].Effects {
					if e.StatusType == status {
						return e
					}
				}
				return OpeningStatusEffect{}
			}
			for st, want := range map[int32]Integer{11: 2 + tc.want10, 4: 2 + tc.want20, 21: 2 + tc.want30} {
				e := effectAt(3, st)
				if e.Grade != want || len(e.StatusReasons) == 0 || e.StatusReasons[len(e.StatusReasons)-1] != (OpeningStatusReason{CardIndex: 2, SkillIndex: 1}) {
					t.Errorf("beat 3 status %d: got %+v, want grade %d with the inverter as the last source", st, e, want)
				}
			}
			if got := effectAt(3, 1008); got.StatusType != 0 {
				t.Errorf("restriction survived inversion: %+v", got)
			}
			if e := effectAt(3, 56); e.Grade != 1 || len(e.StatusReasons) != 1 {
				t.Errorf("fractional bonus below one grade added a source: %+v", e)
			}
			if e := effectAt(5, 11); e.Grade != 1+tc.want10 || len(e.StatusReasons) != 2 {
				t.Errorf("after the short source expired: got %+v, want one source and the inversion bonus", e)
			}
			if e := effectAt(8, 11); e.StatusType != 0 {
				t.Errorf("after the long source expired: unexpected bonus %+v", e)
			}
		})
	}
}
