package engine

import (
	"math/rand"
	"slices"
	"testing"
)

func routingState(t *testing.T) *soloLiveState {
	t.Helper()
	m := testBattleMasterBase()
	for _, status := range []int32{15, 35, 46, 56} {
		m.StrengthSt[status] = true
	}
	in := testBattleBaseInput(&m, nil)
	s, err := newSoloLiveState(m, m.Quests[in.QuestID], 0, in.Cards[:], true, 17)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

// Card indexes are one-based. The stage indexes are 999 and 1000.
func castRoutingEffect(t *testing.T, s *soloLiveState, card, skill int32, effect openingEfficacy) SoloDetailResult {
	t.Helper()
	slot, team := int(card)-1, (int(card)-1)/5
	if card >= 999 {
		slot, team = -1, int(card)-999
	}
	parsed, err := parseEfficacyForLive(effect, s.master, s.isBattle)
	if err != nil {
		t.Fatal(err)
	}
	ctx := s.triggerContext("detail", 1, 1, slot, false, [2]bool{}, [2]bool{})
	ctx.ActorSlot, ctx.ActorTeam = slot, team
	level := TransitionSkillLevel{Details: []TransitionSkillDetail{{EfficacyID: effect.ID}}}
	result, _, _, err := s.applySkillDetails(3, slot, skill, level, []soloParsedEfficacy{parsed}, ctx, 0, false, 1000, 200)
	if err != nil || len(result) != 1 {
		t.Fatalf("effect %s: details %v, error %v", effect.ID, result, err)
	}
	return result[0]
}

func guardEffect(effect, grade Integer) openingEfficacy {
	return openingEfficacy{ID: "guard", Type: effect, Grade: grade, MaxGrade: grade, SkillTargetID: "target-self", Description: "[8ビート]"}
}

func TestCoverPriorityBothTeams(t *testing.T) {
	down := openingEfficacy{ID: "self-cost", Type: 33, Grade: 2, MaxGrade: 20, SkillTargetID: "target-self", Description: "[4ビート]"}
	for _, offset := range []int32{0, 5} {
		s := routingState(t)
		for _, local := range []int32{1, 2, 3, 4, 5} {
			castRoutingEffect(t, s, offset+local, 1, guardEffect(75, 0))
		}
		for _, original := range []int32{5, 1} {
			want := offset + 1
			if original == 1 {
				want = offset + 2
			}
			got := castRoutingEffect(t, s, offset+original, 7, down)
			if !slices.Equal(got.TargetSlots, []int32{want}) {
				t.Fatalf("original %d: %v, want [%d]", offset+original, got.TargetSlots, want)
			}
			row := photoTestStatus(t, s.projectEffects(int(want)-1), 1005)
			if row.RemainingCharts != 4 || !slices.Equal(row.StatusReasons, []OpeningStatusReason{{CardIndex: offset + original, SkillIndex: 7}}) {
				t.Fatalf("covered hit: %+v", row)
			}
		}
	}
}

func TestPreventionAtFinalRecipientPerHit(t *testing.T) {
	s := routingState(t)
	castRoutingEffect(t, s, 6, 1, guardEffect(40, 10))
	castRoutingEffect(t, s, 9, 1, guardEffect(75, 0))
	partial := guardEffect(40, 7)
	partial.MaxGrade = 10
	castRoutingEffect(t, s, 9, 2, partial)
	// Stage reductions use Cover too. The original target's full prevention and
	// the covering card's reflection cannot change the destination.
	castRoutingEffect(t, s, 9, 3, guardEffect(108, 1))
	down := openingEfficacy{ID: "stage-down", Type: 32, Grade: 2, MaxGrade: 20, SkillTargetID: "target-all", Description: "[4ビート]"}
	draws := rand.New(rand.NewSource(17))
	var want []OpeningStatusReason
	for range 5 {
		if draws.Intn(1000) >= 700 {
			want = append(want, OpeningStatusReason{CardIndex: 1000, SkillIndex: 3001})
		}
	}
	if len(want) == 0 || len(want) == 5 {
		t.Fatal("seed must exercise both outcomes")
	}
	got := castRoutingEffect(t, s, 1000, 3001, down)
	status := photoTestStatus(t, s.projectEffects(8), 1003)
	if !slices.Equal(got.TargetSlots, []int32{9}) || status.Grade != Integer(2*len(want)) || !slices.Equal(status.StatusReasons, want) || status.RemainingCharts != 4 {
		t.Fatalf("partial prevention: detail %+v, status %+v, want %v", got, status, want)
	}
	down.SkillTargetID = "target-opponent_center"
	s.active[8] = nil
	got = castRoutingEffect(t, s, 1, 3, down)
	if len(got.TargetSlots) != 0 || s.rng.Intn(1000) != draws.Intn(1000) {
		t.Fatalf("full prevention: %+v or unexpected RNG consumption", got)
	}
}

func TestInstantCoverAndInPlaceConversion(t *testing.T) {
	s := routingState(t)
	grant := openingEfficacy{ID: "vocal", Type: 14, Grade: 7, MaxGrade: 20, SkillTargetID: "target-self", Description: "[8ビート]"}
	for _, card := range []int32{6, 9} {
		castRoutingEffect(t, s, card, 1, grant)
		castRoutingEffect(t, s, card, 2, guardEffect(40, 10))
		castRoutingEffect(t, s, card, 3, guardEffect(108, 1))
	}
	castRoutingEffect(t, s, 9, 4, guardEffect(75, 0))
	detail := func(id string, typ Integer, target string) SoloDetailResult {
		return castRoutingEffect(t, s, 1, 5, openingEfficacy{ID: id, Type: typ, SkillTargetID: target})
	}
	check := func(got SoloDetailResult, want int32) {
		t.Helper()
		if !slices.Equal(got.TargetSlots, []int32{want}) {
			t.Fatalf("effect %d got %v, want [%d]", got.EfficacyType, got.TargetSlots, want)
		}
	}
	check(detail("ef-status_effect_change-target-opponent_center-vocal_up-vocal_down", 72, "target-opponent_center"), 6)
	if down := photoTestStatus(t, s.projectEffects(5), 1002); down.Grade != 7 || down.RemainingCharts != 8 || s.hasProjectedStatus(8, 1002) {
		t.Fatalf("in-place conversion: %+v", down)
	}
	drain := detail("ef-stamina_consumption-12-target-opponent_all", 49, "target-opponent_all")
	check(drain, 9)
	if !slices.Equal(drain.TargetCardInfos, []SoloDetailTargetInfo{{TargetCardIndex: 9, Value: 60}}) || drain.Value != 0 {
		t.Fatalf("covered stamina drain detail: %+v", drain)
	}
	if s.cards[8].Stamina != s.maxStamina[8]-5*12 || s.cards[5].Stamina != s.maxStamina[5] {
		t.Fatal("cover must absorb all five stamina drains")
	}
	for _, slot := range []int{5, 8} {
		s.skills[slot] = []soloSkillRuntime{{status: OpeningSkillStatus{CoolTime: 2}}}
	}
	check(detail("ef-cool_time_increase-3-target-opponent_center", 50, "target-opponent_center"), 9)
	if s.skills[5][0].status.CoolTime != 2 || s.skills[8][0].status.CoolTime != 5 {
		t.Fatal("cooldown increase went to the wrong card")
	}
	check(detail("ef-strength_effect_erasing-vocal_up-target-opponent_center", 51, "target-opponent_center"), 9)
	if s.hasProjectedStatus(8, 2) {
		t.Fatal("single erase missed the covering card")
	}
	check(detail("ef-strength_effect_erasing_all-target-opponent_all", 65, "target-opponent_all"), 9)
	if s.hasProjectedStatus(8, 26) || s.hasProjectedStatus(8, 15) || !s.hasProjectedStatus(5, 15) {
		t.Fatal("erasing Cover rerouted later hits of the same detail")
	}
}

func TestGradeDebitsSurviveCapAndShortGrants(t *testing.T) {
	s := routingState(t)
	s.cards[5].StrengthModifiers = []StrengthEffectModifier{{EffectType: 27, StatusEffectType: 2, Value: 2}}
	castRoutingEffect(t, s, 1, 1, openingEfficacy{ID: "restriction", Type: 71, Grade: 10, MaxGrade: 10, SkillTargetID: "target-opponent_center", Description: "[1ビート]"})
	vocal := openingEfficacy{ID: "vocal", Type: 14, Grade: 7, MaxGrade: 20, SkillTargetID: "target-center", Description: "[2ビート]"}
	castRoutingEffect(t, s, 8, 2, vocal) // 9 raw, short grant.
	vocal.Grade, vocal.Description = 11, "[6ビート]"
	castRoutingEffect(t, s, 9, 3, vocal) // 13 raw, long grant.
	castRoutingEffect(t, s, 6, 4, openingEfficacy{ID: "release", Type: 84, Grade: 5, MaxGrade: 5, SkillTargetID: "target-self", Description: "[6ビート]"})
	castRoutingEffect(t, s, 6, 5, guardEffect(40, 10))
	castRoutingEffect(t, s, 6, 6, guardEffect(108, 1))
	castRoutingEffect(t, s, 9, 7, guardEffect(75, 0))
	castRoutingEffect(t, s, 9, 8, guardEffect(40, 10))
	down := openingEfficacy{ID: "ef-strength_effect_value_decrease-3-target-opponent_center", Type: 111, SkillTargetID: "target-opponent_center"}
	hit := castRoutingEffect(t, s, 1, 9, down)
	if !slices.Equal(hit.TargetSlots, []int32{6}) || s.hasProjectedStatus(5, 56) || s.projectedStatusGrade(8, 15) != 10 {
		t.Fatalf("in-place grade decrease: %+v", hit)
	}
	assertGrade := func(grade Integer, remaining int32, reasons []OpeningStatusReason) {
		t.Helper()
		st := photoTestStatus(t, s.projectEffects(5), 2)
		if st.Grade != grade || st.Value != 50*grade || st.RemainingCharts != remaining || !slices.Equal(st.StatusReasons, reasons) {
			t.Fatalf("Vocal Up: %+v; want %d, %d beats, %v", st, grade, remaining, reasons)
		}
	}
	reasons := []OpeningStatusReason{{8, 2}, {9, 3}, {9, 3}}
	assertGrade(10, 2, reasons)
	s.tickEndOfChart()
	assertGrade(19, 1, reasons)
	if cap := photoTestStatus(t, s.projectEffects(5), 35); cap.Grade != 2 || cap.Value != 200 || cap.RemainingCharts != 5 {
		t.Fatalf("cap release after 111: %+v", cap)
	}
	if got := s.projectedStatusValue(5, 15); got != 700 {
		t.Fatalf("weakness prevention %d, want 700 permille", got)
	}
	s.tickEndOfChart()
	assertGrade(10, 4, reasons[1:])
	hit = castRoutingEffect(t, s, 1, 9, down)
	if !slices.Equal(hit.TargetSlots, []int32{6}) || s.hasProjectedStatus(5, 35) {
		t.Fatal("depleted graded cap release remained active")
	}
}

func TestSameLaneAndCoverRanks(t *testing.T) {
	s := routingState(t)
	for _, side := range []int{0, 5} {
		for priority := 0; priority < 5; priority++ {
			for lane := range 5 {
				s.active[side+lane] = nil
			}
			for rank := priority; rank < 5; rank++ {
				castRoutingEffect(t, s, int32(side+rank+1), 1, guardEffect(75, 0))
			}
			original := (priority + 1) % 5
			if got := s.coverRecipient(side + original); got != side+priority {
				t.Fatalf("priority %d, side %d: chose slot %d", priority+1, side, got)
			}
			caster := (5 - side) + original
			ctx := s.triggerContext("detail", 1, 1, caster, false, [2]bool{}, [2]bool{})
			ctx.ActorTeam = caster / 5
			want := int32(side + original + 1)
			if got := selectSoloTargetSlots(s.master.Targets["target-opponent_same_position"], caster, ctx, s, nil); !slices.Equal(got, []int32{want}) {
				t.Fatalf("same lane for card %d: %v, want [%d]", caster+1, got, want)
			}
		}
	}
}

func TestGradeDecreaseAtNormalCapAndExhaustion(t *testing.T) {
	s := routingState(t)
	vocal := openingEfficacy{ID: "vocal", Type: 14, Grade: 20, MaxGrade: 20, SkillTargetID: "target-center", Description: "[2ビート]"}
	castRoutingEffect(t, s, 6, 1, vocal)
	vocal.Description = "[4ビート]"
	castRoutingEffect(t, s, 7, 2, vocal)
	castRoutingEffect(t, s, 1, 1, openingEfficacy{ID: "ef-strength_effect_value_decrease-4-target-opponent_center", Type: 111, SkillTargetID: "target-opponent_center"})
	if got := s.projectedStatusGrade(5, 2); got != 20 {
		t.Fatalf("40 minus 4 at a cap of 20: got %d", got)
	}
	s.tickEndOfChart()
	s.tickEndOfChart()
	if got := s.projectedStatusGrade(5, 2); got != 16 {
		t.Fatalf("after the first grant expires: got %d", got)
	}
	// A debit can outlive enough positive grades to exhaust its status at a tick.
	vocal.Grade, vocal.Description = 2, "[6ビート]"
	castRoutingEffect(t, s, 8, 3, vocal)
	castRoutingEffect(t, s, 1, 1, openingEfficacy{ID: "ef-strength_effect_value_decrease-3-target-opponent_center", Type: 111, SkillTargetID: "target-opponent_center"})
	s.tickEndOfChart()
	s.tickEndOfChart()
	if s.hasProjectedStatus(5, 2) {
		t.Fatalf("exhausted grade still active: %+v", s.projectEffects(5))
	}
	castRoutingEffect(t, s, 8, 3, vocal)
	if st := photoTestStatus(t, s.projectEffects(5), 2); st.Grade != 2 || len(st.StatusReasons) != 1 {
		t.Fatalf("new grant inherited an expired reduction: %+v", st)
	}
}

func TestGradeDecreaseOnAmplifierKeepsGradelessCover(t *testing.T) {
	s := routingState(t)
	castRoutingEffect(t, s, 6, 1, openingEfficacy{ID: "amplifier", Type: 95, Grade: 5, MaxGrade: 10, SkillTargetID: "target-self", Description: "[9ビート]"})
	castRoutingEffect(t, s, 6, 2, guardEffect(75, 0))
	castRoutingEffect(t, s, 1, 1, openingEfficacy{ID: "ef-strength_effect_value_decrease-3-target-opponent_center", Type: 111, SkillTargetID: "target-opponent_center"})
	amp := photoTestStatus(t, s.projectEffects(5), 46)
	cover := photoTestStatus(t, s.projectEffects(5), 26)
	if amp.Grade != 2 || amp.RemainingCharts != 9 || len(amp.StatusReasons) != 2 || cover.RemainingCharts != 8 || len(cover.StatusReasons) != 1 {
		t.Fatalf("after grade decrease: amplifier %+v, cover %+v", amp, cover)
	}
}
