package engine

import (
	"fmt"
	"slices"
	"testing"
)

func TestBattleStatus1008InversionUsesEachStrengthMaximum(t *testing.T) {
	for _, tc := range []struct {
		name                   string
		restrictionGrades      []Integer
		want10, want20, want30 Integer // bonus for each normal maximum
	}{
		{"half", []Integer{10}, 5, 10, 15},
		{"quarter", []Integer{5}, 3, 5, 8},
		{"overlapping restrictions capped at grade 10", []Integer{6, 6}, 5, 10, 15},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m := testBattleMasterBase()
			m.StrengthSt[21] = true
			m.StrengthSt[56] = true
			charts := make([]TransitionMusicChart, 22)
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
			if e := effectAt(3, 56); e.Grade != 1 || len(e.StatusReasons) != 2 {
				t.Errorf("cap-one bonus must round up to a separately credited grant: %+v", e)
			}
			if e := effectAt(5, 11); e.Grade != 1+tc.want10 || len(e.StatusReasons) != 1+len(tc.restrictionGrades) {
				t.Errorf("after the short source expired: got %+v, want one source and the inversion bonus", e)
			}
			if e := effectAt(8, 11); e.Grade != tc.want10 || e.RemainingCharts != 12 {
				t.Errorf("after both original strengths expired: unexpected inversion bonus %+v", e)
			}
			if e := effectAt(20, 11); e.StatusType != 0 {
				t.Errorf("bonus survived the original restriction timer: %+v", e)
			}
		})
	}
}

func TestWeaknessInversionClearsSkillLockAndReducesHolderCooldowns(t *testing.T) {
	s := routingState(t)
	lock := openingEfficacy{ID: "lock", Type: 29, SkillTargetID: "target-opponent_center", Description: "[8ビート]"}
	castRoutingEffect(t, s, 6, 1, lock)
	lock.Description = "[3ビート]"
	castRoutingEffect(t, s, 7, 1, lock)
	lock.SkillTargetID = "target-self"
	castRoutingEffect(t, s, 2, 1, lock)
	castRoutingEffect(t, s, 1, 2, openingEfficacy{ID: "score-up", Type: 16, Grade: 3, MaxGrade: 20, SkillTargetID: "target-self", Description: "[5ビート]"})
	s.tickEndOfChart() // Seven beats remain on the longer A/SP lock.
	for _, ct := range []Integer{12, 2, 0} {
		s.skills[0] = append(s.skills[0], soloSkillRuntime{status: OpeningSkillStatus{CoolTime: ct, RemainCount: 2}})
	}
	s.skills[1] = []soloSkillRuntime{{status: OpeningSkillStatus{CoolTime: 9}}}
	s.liveBonus[0] = []soloSkillRuntime{{status: OpeningSkillStatus{CoolTime: 8}}}
	invert := openingEfficacy{ID: "inversion", Type: 44, SkillTargetID: "target-center"}
	for i := 0; i < 2; i++ {
		castRoutingEffect(t, s, 3, 2, invert)
		if s.hasProjectedStatus(0, 1004) || !s.hasProjectedStatus(1, 1004) || s.projectedStatusGrade(0, 4) != 3 {
			t.Fatalf("cast %d: unexpected holder or teammate status after inversion", i+1)
		}
		for j, want := range []Integer{5, 0, 0} {
			if got := s.skills[0][j].status; got.CoolTime != want || got.RemainCount != 2 {
				t.Errorf("cast %d, holder skill %d: got %+v, want cooldown %d, remaining uses 2", i+1, j+1, got, want)
			}
		}
		if s.skills[1][0].status.CoolTime != 9 || s.liveBonus[0][0].status.CoolTime != 8 {
			t.Fatal("inversion changed another card's or the stage's cooldown")
		}
	}
}

func TestRestrictionInversionSeparatesSourcesAndUsesReleasedMaximum(t *testing.T) {
	s := routingState(t)
	s.master.StrengthSt[27] = true
	apply := func(card int32, kind, grade, cap, limit Integer, beats int, target string) {
		t.Helper()
		castRoutingEffect(t, s, card, 1, openingEfficacy{ID: "grant", Type: kind, Grade: grade, MaxGrade: cap, LimitBreakMaxGrade: limit, SkillTargetID: target, Description: fmt.Sprintf("[%dビート]", beats)})
	}
	apply(6, 76, 10, 10, 0, 12, "target-self") // Dance Up cap 20 + 10.
	apply(6, 84, 5, 5, 0, 2, "target-self")
	apply(6, 13, 2, 20, 0, 10, "target-self")
	apply(6, 13, 1, 20, 30, 10, "target-self")
	apply(1, 71, 4, 10, 0, 3, "target-opponent_center")
	apply(2, 71, 8, 10, 0, 7, "target-opponent_center")
	if got := s.projectedStatusGrade(5, 35); got != 3 {
		t.Fatalf("half of a cap of 5 before inversion: got %d, want 3", got)
	}
	castRoutingEffect(t, s, 7, 2, openingEfficacy{ID: "invert", Type: 44, SkillTargetID: "target-center"})
	check := func(grade Integer, durations ...int32) {
		t.Helper()
		var got []int32
		for _, c := range s.active[5] {
			if c.effect.StatusType == 1 && c.sourceCard == 7 && c.sourceSkill == 2 {
				got = append(got, c.effect.RemainingCharts)
			}
		}
		if s.projectedStatusGrade(5, 1) != grade || !slices.Equal(got, durations) {
			t.Fatalf("Dance Up grade %d, inversion durations %v; want %d and %v", s.projectedStatusGrade(5, 1), got, grade, durations)
		}
	}
	check(18, 7, 3) // The long 400‰ gives +12. The short source supplies the last +3 up to 500‰.
	for range 3 {
		s.tickEndOfChart()
	}
	check(15, 4)
	if got := rawStatusGrades(s.active[5])[35]; got != 2 {
		t.Fatalf("after the original cap release expired, its long inversion bonus = %d, want 2", got)
	}
	for range 4 {
		s.tickEndOfChart()
	}
	check(3)
}

func TestWeaknessInversionKeepsStealthAndClearsPassiveLock(t *testing.T) {
	s := routingState(t)
	castRoutingEffect(t, s, 1, 3, openingEfficacy{ID: "stealth", Type: 28, Grade: 7, MaxGrade: 10, SkillTargetID: "target-self", Description: "[9ビート]"})
	castRoutingEffect(t, s, 6, 1, openingEfficacy{ID: "seal", Type: 74, SkillTargetID: "target-opponent_center", Description: "[6ビート]"})
	s.skills[0] = []soloSkillRuntime{{skill: TransitionSkill{CategoryType: 3}, status: OpeningSkillStatus{SkillIndex: 2, CoolTime: 11, RemainCount: 2}}}
	invert := openingEfficacy{ID: "invert", Type: 44, SkillTargetID: "target-center"}
	castRoutingEffect(t, s, 2, 2, invert)
	stealth := photoTestStatus(t, s.projectEffects(0), 1006)
	if stealth.Grade != 7 || stealth.RemainingCharts != 9 || !slices.Equal(stealth.StatusReasons, []OpeningStatusReason{{CardIndex: 1, SkillIndex: 3}}) {
		t.Fatalf("Stealth changed: %+v", stealth)
	}
	if s.hasProjectedStatus(0, 11) || s.hasProjectedStatus(0, 1009) || s.skills[0][0].status.CoolTime != 11 {
		t.Fatal("unexpected Audience Up, remaining passive lock or changed cooldown")
	}
}

func TestRestrictionUsesReleasedCapAndDebuffsExpireIndividually(t *testing.T) {
	s := routingState(t)
	s.master.StrengthSt[27] = true
	grant := func(card int32, eff, grade, cap, limit Integer, target, duration string) {
		castRoutingEffect(t, s, card, 1, openingEfficacy{ID: "grant", Type: eff, Grade: grade, MaxGrade: cap, LimitBreakMaxGrade: limit, SkillTargetID: target, Description: duration})
	}
	grant(6, 76, 10, 10, 0, "target-self", "[8ビート]")
	grant(6, 13, 18, 20, 30, "target-self", "[8ビート]")
	grant(6, 13, 12, 20, 30, "target-self", "[8ビート]")
	grant(1, 71, 10, 10, 0, "target-opponent_center", "[2ビート]")
	grant(2, 71, 5, 10, 0, "target-opponent_center", "[4ビート]")
	grant(1, 31, 2, 20, 0, "target-opponent_center", "[1ビート]")
	grant(2, 31, 3, 20, 0, "target-opponent_center", "[3ビート]")
	for beat, want := range [][3]Integer{{15, 500, 5}, {15, 500, 3}, {23, 250, 3}, {23, 250, 0}, {30, 0, 0}} {
		got := [3]Integer{s.projectedStatusGrade(5, 1), s.projectedStatusValue(5, 1008), s.projectedStatusGrade(5, 1002)}
		if got != want {
			t.Fatalf("tick %d: got %v, want %v", beat, got, want)
		}
		s.tickEndOfChart()
	}
}

func TestInvertedAttributeGrantsRetainIndividualExpiries(t *testing.T) {
	s := routingState(t)
	for _, src := range []struct {
		card     int32
		grade    Integer
		duration string
	}{{1, 3, "[2ビート]"}, {2, 5, "[5ビート]"}} {
		castRoutingEffect(t, s, src.card, 1, openingEfficacy{ID: "down", Type: 31, Grade: src.grade, MaxGrade: 20, SkillTargetID: "target-opponent_center", Description: src.duration})
	}
	castRoutingEffect(t, s, 7, 2, openingEfficacy{ID: "invert", Type: 44, SkillTargetID: "target-center"})
	for beat, want := range []Integer{8, 8, 5, 5, 5, 0} {
		if got := s.projectedStatusGrade(5, 2); got != want || s.hasProjectedStatus(5, 1002) {
			t.Fatalf("tick %d: Vocal Up %d, want %d with no Vocal Down", beat, got, want)
		}
		s.tickEndOfChart()
	}
}

func TestFullGradeRestrictionReapplicationKeepsSourceTimers(t *testing.T) {
	for _, tc := range []struct {
		name          string
		first, second int
		survivingCard int32
	}{{"later source lasts longer", 3, 5, 2}, {"earlier source lasts longer", 7, 3, 1}} {
		t.Run(tc.name, func(t *testing.T) {
			s := routingState(t)
			cast := func(card int32, duration int) {
				castRoutingEffect(t, s, card, 1, openingEfficacy{ID: "restriction", Type: 71, Grade: 10, MaxGrade: 10, SkillTargetID: "target-opponent_center", Description: fmt.Sprintf("[%dビート]", duration)})
			}
			cast(1, tc.first)
			s.tickEndOfChart()
			cast(2, tc.second)
			firstLeft := tc.first - 1
			for elapsed := 0; elapsed < max(firstLeft, tc.second); elapsed++ {
				row := photoTestStatus(t, s.projectEffects(5), 1008)
				if row.Grade != 10 || row.Value != 500 {
					t.Fatalf("after %d ticks: grade %d, rate %d", elapsed, row.Grade, row.Value)
				}
				if elapsed < min(firstLeft, tc.second) {
					if len(row.StatusReasons) != 2 {
						t.Fatalf("after %d ticks: missing overlapping source: %+v", elapsed, row)
					}
				} else if !slices.Equal(row.StatusReasons, []OpeningStatusReason{{CardIndex: tc.survivingCard, SkillIndex: 1}}) {
					t.Fatalf("after %d ticks: unexpected surviving source: %+v", elapsed, row)
				}
				s.tickEndOfChart()
			}
			if s.hasProjectedStatus(5, 1008) {
				t.Fatal("restriction still active after both source timers elapsed")
			}
		})
	}
}

func TestInvertingTwoFullRestrictionsGrantsHalfOnceUntilLastExpiry(t *testing.T) {
	for _, firstLonger := range []bool{false, true} {
		s := routingState(t)
		short, long := "[2ビート]", "[5ビート]"
		first, second := short, long
		if firstLonger {
			first, second = long, short
		}
		castRoutingEffect(t, s, 6, 1, openingEfficacy{ID: "dance", Type: 13, Grade: 1, MaxGrade: 20, SkillTargetID: "target-self", Description: "[10ビート]"})
		for i, duration := range []string{first, second} {
			castRoutingEffect(t, s, int32(i+1), 1, openingEfficacy{ID: "limit", Type: 71, Grade: 10, MaxGrade: 10, SkillTargetID: "target-opponent_center", Description: duration})
		}
		castRoutingEffect(t, s, 7, 2, openingEfficacy{ID: "invert", Type: 44, SkillTargetID: "target-center"})
		for tick, want := range []Integer{11, 11, 11, 11, 11, 1} {
			if got := s.projectedStatusGrade(5, 1); got != want || s.hasProjectedStatus(5, 1008) {
				t.Fatalf("firstLonger=%v tick %d: Dance Up = %d, want %d with the restriction cleared", firstLonger, tick, got, want)
			}
			s.tickEndOfChart()
		}
	}
}
