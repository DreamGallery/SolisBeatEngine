package engine

import (
	"slices"
	"testing"
)

func TestAttributeDownReflection(t *testing.T) {
	for _, tc := range []struct {
		name           string
		effect         Integer
		status         int32
		caster, holder int32
	}{
		{"vocal", 31, 1002, 7, 2},
		{"dance", 30, 1001, 2, 7},
		{"visual", 32, 1003, 7, 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m := testBattleMasterBase()
			charts := []TransitionMusicChart{
				{ID: "chart-battle", Number: 1, Type: 2, Position: 2},
				{ID: "chart-battle", Number: 5, Type: 2, Position: 2},
				{ID: "chart-battle", Number: 8, Type: 2, Position: 2},
				{ID: "chart-battle", Number: 13, Type: 2, Position: 2},
			}
			in := testBattleBaseInput(&m, charts)
			addBattleSkill(&m, "grant", 2, 1000, openingEfficacy{
				ID: "ward", Type: 108, Grade: 1, MaxGrade: 1, SkillTargetID: "target-self", Description: "[3ビート]",
			})
			addBattleSkill(&m, "reduce", 2, 1000, openingEfficacy{
				ID: "stat-down", Type: tc.effect, Grade: 2, MaxGrade: 20, SkillTargetID: "target-opponent_same_position", Description: "[1ビート]",
			}, openingEfficacy{
				ID: "stamina-cost-up", Type: 33, Grade: 1, MaxGrade: 20, SkillTargetID: "target-opponent_same_position", Description: "[2ビート]",
			})
			equip := func(card int32, id string) {
				in.Cards[card-1].Skills = []ProvidedInitialLiveSkill{{SkillID: id, SkillLevel: 1, Status: OpeningSkillStatus{SkillIndex: 2}}}
			}
			equip(tc.holder, "grant")
			equip(tc.caster, "reduce")
			yes, no := true, false
			for i, row := range charts {
				actor := tc.caster
				if i == 0 {
					actor = tc.holder
				}
				in.Decisions[int64(row.Number)] = BattleChartDecision{ClashWinnerCardIndex: &actor, SoloChartDecision: SoloChartDecision{
					Main: &SoloSkillDecision{Fired: &yes, Critical: &no, DrawPermil: 1000},
				}}
			}
			res, err := SimulateBattleLive(in, m)
			if err != nil {
				t.Fatal(err)
			}
			for i, ch := range res.Charts {
				main := ch.MainSkill
				if main == nil || !main.Activated {
					t.Fatalf("chart %d missing activation", ch.ChartNumber)
				}
				if i == 0 {
					d := main.Details[0]
					if d.StatusType != 56 || d.EffectiveChartCount != 3 || !slices.Equal(d.TargetSlots, []int32{tc.holder}) {
						t.Fatalf("grant: %+v", d)
					}
					continue
				}
				want := tc.caster
				if i == 3 {
					want = tc.holder
				}
				d := main.Details[0]
				if d.StatusType != tc.status || d.EffectiveChartCount != 1 || !slices.Equal(d.TargetSlots, []int32{want}) ||
					!slices.Equal(d.TargetCardInfos, []SoloDetailTargetInfo{{TargetCardIndex: want}}) {
					t.Fatalf("chart %d reduction: %+v", ch.ChartNumber, d)
				}
				if other := main.Details[1]; other.StatusType != 1005 || !slices.Equal(other.TargetSlots, []int32{tc.holder}) {
					t.Fatalf("non-attribute weakness: %+v", other)
				}
				seen := false
				for _, e := range main.Cards[want-1].Effects {
					if e.StatusType == tc.status {
						seen = true
						if e.RemainingCharts != 1 || e.Value != 50*e.Grade || len(e.StatusReasons) == 0 ||
							e.StatusReasons[len(e.StatusReasons)-1] != (OpeningStatusReason{CardIndex: tc.caster, SkillIndex: 2}) {
							t.Fatalf("chart %d reduction state: %+v", ch.ChartNumber, e)
						}
					}
				}
				if !seen {
					t.Fatalf("chart %d missing reduction on card %d", ch.ChartNumber, want)
				}
				otherCard := tc.holder
				if want == tc.holder {
					otherCard = tc.caster
				}
				if slices.ContainsFunc(main.Cards[otherCard-1].Effects, func(e OpeningStatusEffect) bool { return e.StatusType == tc.status }) {
					t.Fatalf("chart %d also applied the reduction to card %d", ch.ChartNumber, otherCard)
				}
				ward := slices.IndexFunc(main.Cards[tc.holder-1].Effects, func(e OpeningStatusEffect) bool { return e.StatusType == 56 })
				if (ward >= 0) != (i < 3) {
					t.Fatalf("chart %d ward lifetime: %+v", ch.ChartNumber, main.Cards[tc.holder-1])
				}
				if ward >= 0 {
					e := main.Cards[tc.holder-1].Effects[ward]
					if e.Value != 1000 || e.Value2 != 0 || e.Grade != 1 || e.MaxGrade != 1 || e.RemainingCharts != int32(3-i) {
						t.Fatalf("ward changed on reflection: %+v", e)
					}
				}
			}
		})
	}
}

func TestSoloReflectionGrant(t *testing.T) {
	m := testSoloMasterBase()
	addSoloSkill(&m, "grant", 2, 1000, openingEfficacy{
		ID: "ward", Type: 108, Grade: 1, MaxGrade: 1, SkillTargetID: "target-self", Description: "[3ビート]",
	})
	in := testSoloBaseInput(1000, 50)
	in.Cards[0].Skills = []ProvidedInitialLiveSkill{{SkillID: "grant", SkillLevel: 1, Status: OpeningSkillStatus{SkillIndex: 1, RemainCount: 10}}}
	yes, no := true, false
	in.Decisions = map[int64]SoloChartDecision{1: {Main: &SoloSkillDecision{Fired: &yes, Critical: &no, DrawPermil: 1000}}}
	r, err := EvaluateSoloLive(in, m)
	if err != nil {
		t.Fatal(err)
	}
	for i, ch := range r.Charts {
		got := ch.Cards[0].Effects
		if i == 2 {
			if len(got) != 0 {
				t.Fatalf("expired ward at chart %d: %+v", ch.ChartNumber, got)
			}
			continue
		}
		if len(got) != 1 || got[0].StatusType != 56 || got[0].Value != 1000 || got[0].RemainingCharts != int32(2-i) {
			t.Fatalf("chart %d ward state: %+v", ch.ChartNumber, got)
		}
	}
}

func TestAttributeDownReflectionRoutesOffLane(t *testing.T) {
	for _, tc := range []struct {
		name                  string
		holder, caster, cover int32
		sourcePreventionGrade Integer
		wantRecipient         int32
	}{
		{"opponent caster with full prevention and cover", 1, 8, 9, 10, 8},
		{"own caster with partial prevention and cover", 6, 3, 4, 5, 3},
		{"incoming cover intercepts before reflection", 1, 8, 2, 0, 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m := testBattleMasterBase()
			in := testBattleBaseInput(&m, []TransitionMusicChart{
				{ID: "chart-battle", Number: 1, Type: 2, Position: 3},
			})
			addBattleSkill(&m, "reflect", 3, 1000, openingEfficacy{
				ID: "ward", Type: 108, Grade: 1, MaxGrade: 1, SkillTargetID: "target-self", Description: "[8ビート]",
			})
			guard := []openingEfficacy{{ID: "cover", Type: 75, SkillTargetID: "target-self", Description: "[8ビート]"}}
			if tc.sourcePreventionGrade > 0 {
				guard = append(guard, openingEfficacy{ID: "prevention", Type: 40, Grade: tc.sourcePreventionGrade,
					MaxGrade: 10, SkillTargetID: "target-all", Description: "[8ビート]"})
			}
			addBattleSkill(&m, "guard", 3, 1000, guard...)
			addBattleSkill(&m, "lower-vocal", 2, 1000, openingEfficacy{ID: "vocal-down", Type: 31,
				Grade: 2, MaxGrade: 20, SkillTargetID: "target-opponent_center", Description: "[3ビート]"})
			in.Cards[tc.holder-1].Skills = []ProvidedInitialLiveSkill{{SkillID: "reflect", SkillLevel: 1, Status: OpeningSkillStatus{SkillIndex: 3}}}
			in.Cards[tc.cover-1].Skills = []ProvidedInitialLiveSkill{{SkillID: "guard", SkillLevel: 1, Status: OpeningSkillStatus{SkillIndex: 3}}}
			in.Cards[tc.caster-1].Skills = []ProvidedInitialLiveSkill{{SkillID: "lower-vocal", SkillLevel: 1, Status: OpeningSkillStatus{SkillIndex: 1}}}
			yes, no := true, false
			in.Decisions[1] = BattleChartDecision{ClashWinnerCardIndex: &tc.caster, SoloChartDecision: SoloChartDecision{
				Main: &SoloSkillDecision{Fired: &yes, Critical: &no, DrawPermil: 1000},
			}}
			res, err := SimulateBattleLive(in, m)
			if err != nil {
				t.Fatal(err)
			}
			main := res.Charts[0].MainSkill
			if main == nil || main.CardIndex != tc.caster || len(main.Details) != 1 {
				t.Fatalf("missing reduction from card %d: %+v", tc.caster, main)
			}
			detail := main.Details[0]
			if !slices.Equal(detail.TargetSlots, []int32{tc.wantRecipient}) ||
				!slices.Equal(detail.TargetCardInfos, []SoloDetailTargetInfo{{TargetCardIndex: tc.wantRecipient}}) {
				t.Fatalf("want card %d as sole recipient: %+v", tc.wantRecipient, detail)
			}
			for _, setup := range []struct{ card, status int32 }{{tc.holder, 56}, {tc.cover, 26}} {
				if !slices.ContainsFunc(main.Cards[setup.card-1].Effects, func(e OpeningStatusEffect) bool { return e.StatusType == setup.status }) {
					t.Fatalf("card %d missing status %d at hit", setup.card, setup.status)
				}
			}
			if tc.sourcePreventionGrade > 0 && !slices.ContainsFunc(main.Cards[tc.caster-1].Effects, func(e OpeningStatusEffect) bool {
				return e.StatusType == 15 && e.Value == 100*tc.sourcePreventionGrade
			}) {
				t.Fatalf("missing active prevention on caster: %+v", main.Cards[tc.caster-1])
			}
			for _, card := range main.Cards {
				index := slices.IndexFunc(card.Effects, func(e OpeningStatusEffect) bool { return e.StatusType == 1002 })
				if (index >= 0) != (card.CardIndex == tc.wantRecipient) {
					t.Fatalf("unexpected Vocal Down recipient: %+v", card)
				}
				if index >= 0 {
					e := card.Effects[index]
					if card.Vocal != 9000 || e.Value != 100 || e.RemainingCharts != 3 ||
						!slices.Equal(e.StatusReasons, []OpeningStatusReason{{CardIndex: tc.caster, SkillIndex: 1}}) {
						t.Fatalf("incorrect reduction or attribution: %+v", card)
					}
				}
			}
		})
	}
}

func TestAllStrengthTransferOnlyMovesCastersReflection(t *testing.T) {
	// The synthetic control equips the ward holder with a transfer skill.
	// Current card and photo skills only allow the other-teammate case.
	const holder, center int32 = 3, 1
	for _, tc := range []struct {
		name               string
		transferActor, end int32
	}{{"teammate transfers own buffs", 2, holder}, {"ward holder transfers own buffs", holder, center}} {
		t.Run(tc.name, func(t *testing.T) {
			m := testBattleMasterBase()
			m.StrengthSt[56] = true
			in := testBattleBaseInput(&m, []TransitionMusicChart{
				{ID: "chart-battle", Number: 1, Type: 2, Position: Integer(tc.transferActor)},
			})
			addBattleSkill(&m, "ward", 3, 1000, openingEfficacy{ID: "ward-self", Type: 108,
				Grade: 1, MaxGrade: 1, SkillTargetID: "target-self", Description: "[8ビート]"})
			addBattleSkill(&m, "transfer", 2, 1000, openingEfficacy{ID: "ef-strength_effect_assignment_all-target-center",
				Type: 66, SkillTargetID: "target-center"})
			in.Cards[holder-1].Skills = []ProvidedInitialLiveSkill{{SkillID: "ward", SkillLevel: 1, Status: OpeningSkillStatus{SkillIndex: 3}}}
			actor := &in.Cards[tc.transferActor-1]
			actor.Skills = append(actor.Skills, ProvidedInitialLiveSkill{SkillID: "transfer", SkillLevel: 1, Status: OpeningSkillStatus{SkillIndex: 1}})
			yes, no := true, false
			in.Decisions[1] = BattleChartDecision{ClashWinnerCardIndex: &tc.transferActor, SoloChartDecision: SoloChartDecision{
				Main: &SoloSkillDecision{Fired: &yes, Critical: &no, DrawPermil: 1000},
			}}
			r, err := SimulateBattleLive(in, m)
			if err != nil {
				t.Fatal(err)
			}
			ch := r.Charts[0]
			if ch.MainSkill == nil || !ch.MainSkill.Activated || ch.MainSkill.SkillID != "transfer" {
				t.Fatalf("transfer did not fire: %+v", ch.MainSkill)
			}
			for _, card := range ch.MainSkill.Cards {
				active := slices.ContainsFunc(card.Effects, func(e OpeningStatusEffect) bool { return e.StatusType == 56 })
				if active != (card.CardIndex == tc.end) {
					t.Fatalf("expected reflection only on card %d: %+v", tc.end, card)
				}
			}
		})
	}
}

func TestTargetReflectionPrecedesWeaknessPrevention(t *testing.T) {
	m := testBattleMasterBase()
	charts := []TransitionMusicChart{
		{ID: "chart-battle", Number: 1, Type: 2, Position: 2},
		{ID: "chart-battle", Number: 2, Type: 2, Position: 1},
		{ID: "chart-battle", Number: 3, Type: 2, Position: 3},
		{ID: "chart-battle", Number: 4, Type: 2, Position: 3},
	}
	in := testBattleBaseInput(&m, charts)
	addBattleSkill(&m, "team-prevention", 2, 1000, openingEfficacy{ID: "prevent", Type: 40, Grade: 10,
		MaxGrade: 10, SkillTargetID: "target-all", Description: "[6ビート]"})
	addBattleSkill(&m, "reflect", 2, 1000, openingEfficacy{ID: "ward", Type: 108, Grade: 1,
		MaxGrade: 1, SkillTargetID: "target-self", Description: "[2ビート]"})
	addBattleSkill(&m, "weaken-center", 2, 1000,
		openingEfficacy{ID: "vocal-down", Type: 31, Grade: 2, MaxGrade: 20, SkillTargetID: "target-opponent_center", Description: "[1ビート]"},
		openingEfficacy{ID: "stamina-cost-up", Type: 33, Grade: 1, MaxGrade: 20, SkillTargetID: "target-opponent_center", Description: "[1ビート]"})
	const target, teammate, caster int32 = 1, 2, 8
	for card, skill := range map[int32]string{target: "reflect", teammate: "team-prevention", caster: "weaken-center"} {
		in.Cards[card-1].Skills = []ProvidedInitialLiveSkill{{SkillID: skill, SkillLevel: 1, Status: OpeningSkillStatus{SkillIndex: 1}}}
	}
	yes, no := true, false
	for i, actor := range []int32{teammate, target, caster, caster} {
		in.Decisions[int64(charts[i].Number)] = BattleChartDecision{ClashWinnerCardIndex: &actor, SoloChartDecision: SoloChartDecision{
			Main: &SoloSkillDecision{Fired: &yes, Critical: &no, DrawPermil: 1000},
		}}
	}
	r, err := SimulateBattleLive(in, m)
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Charts) != len(charts) {
		t.Fatalf("got %d charts, want %d", len(r.Charts), len(charts))
	}
	for _, ch := range r.Charts[2:] {
		main := ch.MainSkill
		if main == nil || !main.Activated || main.CardIndex != caster || len(main.Details) != 2 {
			t.Fatalf("chart %d: missing attack from card %d", ch.ChartNumber, caster)
		}
		effects := main.Cards[target-1].Effects
		if !slices.ContainsFunc(effects, func(e OpeningStatusEffect) bool { return e.StatusType == 15 && e.Value == 1000 }) {
			t.Fatalf("chart %d: prevention missing on target", ch.ChartNumber)
		}
		hasWard := slices.ContainsFunc(effects, func(e OpeningStatusEffect) bool { return e.StatusType == 56 })
		if hasWard != (ch.ChartNumber == 3) {
			t.Fatalf("chart %d: unexpected ward state %v", ch.ChartNumber, hasWard)
		}
		var want []int32
		if hasWard {
			want = []int32{caster}
		}
		if got := main.Details[0]; got.StatusType != 1002 || !slices.Equal(got.TargetSlots, want) {
			t.Fatalf("chart %d: want Vocal Down on %v, got %+v", ch.ChartNumber, want, got)
		}
		isVocalDown := func(e OpeningStatusEffect) bool { return e.StatusType == 1002 }
		if slices.ContainsFunc(effects, isVocalDown) || slices.ContainsFunc(main.Cards[caster-1].Effects, isVocalDown) != hasWard {
			t.Fatalf("chart %d: Vocal Down state disagrees with the expected recipients %v", ch.ChartNumber, want)
		}
		if got := main.Details[1]; got.StatusType != 1005 || len(got.TargetSlots) != 0 {
			t.Fatalf("chart %d: prevention should block the stamina weakness: %+v", ch.ChartNumber, got)
		}
	}
}

func TestStageAttributeDownWithReflection(t *testing.T) {
	for _, tc := range []struct {
		name       string
		team       int
		prevention bool
	}{
		{"reflection alone", 0, false},
		{"reflection and full prevention", 1, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m := testBattleMasterBase()
			in := testBattleBaseInput(&m, []TransitionMusicChart{
				{ID: "chart-battle", Number: 1, Type: 2, Position: 1},
				{ID: "chart-battle", Number: 2, Type: 1},
			})
			ward := []openingEfficacy{{ID: "ward", Type: 108, Grade: 1, MaxGrade: 1, SkillTargetID: "target-self", Description: "[5ビート]"}}
			if tc.prevention {
				ward = append(ward, openingEfficacy{ID: "prevention", Type: 40, Grade: 10, MaxGrade: 10, SkillTargetID: "target-self", Description: "[5ビート]"})
			}
			addBattleSkill(&m, "protection", 2, 1000, ward...)
			addSoloSkill(&m, "stage-dance-down", 3, 1000, openingEfficacy{ID: "dance-down", Type: 30, Grade: 2,
				MaxGrade: 20, SkillTargetID: "target-center", Description: "[4ビート]"})
			holder := int32(tc.team*5 + 1)
			stage := int32(999 + tc.team)
			in.Cards[holder-1].Skills = []ProvidedInitialLiveSkill{{SkillID: "protection", SkillLevel: 1, Status: OpeningSkillStatus{SkillIndex: 1}}}
			in.LiveBonusSkills[tc.team] = []ProvidedInitialLiveSkill{{SkillID: "stage-dance-down", SkillLevel: 1,
				Status: OpeningSkillStatus{SkillIndex: 3001, CoolTime: 2, RemainCount: 1}}}
			yes := true
			in.Decisions[1] = BattleChartDecision{ClashWinnerCardIndex: &holder, SoloChartDecision: SoloChartDecision{
				Main: &SoloSkillDecision{Fired: &yes, DrawPermil: 1000},
			}}

			r, err := SimulateBattleLive(in, m)
			if err != nil {
				t.Fatal(err)
			}
			passives := r.Charts[1].Passives
			if len(passives) != 1 || !passives[0].Activated || passives[0].SkillID != "stage-dance-down" || passives[0].CardIndex != stage || len(passives[0].Details) != 1 {
				t.Fatalf("missing stage reduction on the second chart: %+v", passives)
			}
			p := passives[0]
			card := p.Cards[holder-1]
			if !slices.ContainsFunc(card.Effects, func(e OpeningStatusEffect) bool { return e.StatusType == 56 && e.Value == 1000 }) ||
				slices.ContainsFunc(card.Effects, func(e OpeningStatusEffect) bool { return e.StatusType == 15 && e.Value == 1000 }) != tc.prevention {
				t.Fatalf("unexpected protection on target: %+v", card.Effects)
			}
			var targets []int32
			wantDance := in.Cards[holder-1].Dance
			if !tc.prevention {
				targets = []int32{holder}
				wantDance = wantDance * 9 / 10 // Grade 2 Dance Down.
			}
			if detail := p.Details[0]; detail.StatusType != 1001 || !slices.Equal(detail.TargetSlots, targets) || card.Dance != wantDance {
				t.Fatalf("got stage targets %v and Dance %d, want %v and %d", detail.TargetSlots, card.Dance, targets, wantDance)
			}
			index := slices.IndexFunc(card.Effects, func(e OpeningStatusEffect) bool { return e.StatusType == 1001 })
			if (index >= 0) == tc.prevention {
				t.Fatalf("unexpected Dance Down state on target: %+v", card.Effects)
			}
			if index >= 0 && !slices.Equal(card.Effects[index].StatusReasons, []OpeningStatusReason{{CardIndex: stage, SkillIndex: 3001}}) {
				t.Fatalf("wrong source for stage reduction: %+v", card.Effects[index])
			}
		})
	}
}

func TestAttributeDownRecipientBySource(t *testing.T) {
	const firstHolder, secondHolder = 4, 5 // Zero-based slots on opposite teams.
	ward := soloContribution{effect: OpeningStatusEffect{StatusType: 56, SkillEfficacyType: 108, Grade: 1, MaxGrade: 1, Value: 1000, RemainingCharts: 3}, unit1: 1000}
	s := soloLiveState{isBattle: true, master: testBattleMasterBase(), active: make([][]soloContribution, 10)}
	s.active[firstHolder] = []soloContribution{ward}
	s.active[secondHolder] = []soloContribution{ward}

	for _, tc := range []struct {
		name                 string
		caster, target, want int
	}{
		{"self", firstHolder, firstHolder, firstHolder},
		{"first team ally", 0, firstHolder, firstHolder},
		{"second team ally", 9, secondHolder, secondHolder},
		{"opposing caster", 9, firstHolder, 9},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := s.attributeDownRecipient(tc.caster, tc.target)
			if err != nil || got != tc.want {
				t.Fatalf("recipient = %d, error = %v, want slot %d", got, err, tc.want)
			}
		})
	}
	if _, err := s.attributeDownRecipient(firstHolder, secondHolder); !IsUnsupportedRule(err) {
		t.Fatalf("an opposing caster with an active ward should be unsupported, got %v", err)
	}
}
