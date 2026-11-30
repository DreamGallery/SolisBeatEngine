package engine

import (
	"encoding/json"
	"slices"
	"testing"
)

func TestBattleScoreAudienceRedistributesCappedOpeningCandidates(t *testing.T) {
	m := testBattleMasterBase()
	in := testBattleBaseInput(&m, []TransitionMusicChart{{ID: "chart-battle", Number: 1, Type: 1}})
	q := m.Quests[in.QuestID]
	q.MaxCapacity = 503
	m.AudienceAdv = nil
	for _, n := range []Integer{0, 10, 50, 60, 70} {
		m.AudienceAdv = append(m.AudienceAdv, skillScoreAdvantage{ID: q.AudienceAdvantageID, AudienceAmount: n, AdvantagePermille: 1000 + n})
	}
	s, err := newSoloLiveState(m, q, 0, in.Cards[:], true, 1)
	if err != nil {
		t.Fatal(err)
	}
	const attendance Integer = 400
	s.cardAudiences = []Integer{10, 10, 10, 10, 10, 70, 70, 70, 70, 70}
	if err := s.initBattleScoreSeats(attendance); err != nil {
		t.Fatal(err)
	}
	want := []Integer{10, 10, 10, 10, 10, 50, 50, 50, 50, 50}
	if !slices.Equal(s.battleScoreSeats, want) || s.battleScoreAudienceTotal != 300 {
		t.Fatalf("score seats %v, pool %d; want %v and 300", s.battleScoreSeats, s.battleScoreAudienceTotal, want)
	}
	if factor, direct := s.audienceFactor(5, attendance); factor != 1050 || direct != 0 {
		t.Fatalf("opening audience factors = %d, %d; want 1050, 0", factor, direct)
	}
	weights, totalWeight, _ := s.audienceWeightsAndDirectBonus(5, attendance, nil)
	if weights[5] != 70000 || totalWeight != 400000 || s.seatAudience(5, attendance) != 70 {
		t.Fatalf("fan-share weights = %v, total = %d; physical seats must use attendance", weights, totalWeight)
	}

	s.active[5] = []soloContribution{{
		effect: OpeningStatusEffect{StatusType: 11, SkillEfficacyType: 21, Grade: 10, MaxGrade: 10},
		unit1:  50,
	}}
	// ceil(75 * 300 / 325) = 70, above the opening quota of 50.
	if factor, direct := s.audienceFactor(5, attendance); factor != 1070 || direct != 50 {
		t.Fatalf("after attraction = %d, %d; want 1070, 50", factor, direct)
	}
	// ceil(50 * 300 / 325) = 47; only the 10-person threshold qualifies.
	if factor, direct := s.audienceFactor(6, attendance); factor != 1010 || direct != 0 {
		t.Fatalf("other card after attraction = %d, %d; want 1010, 0", factor, direct)
	}
}

func TestBattleScoreAudienceInputPrecedenceAndFallback(t *testing.T) {
	m := testBattleMasterBase()
	in := testBattleBaseInput(&m, []TransitionMusicChart{{ID: "chart-battle", Number: 1, Type: 1}})
	m.Setting.LiveLightFanAmountWeightPermil = 1000
	q := m.Quests[in.QuestID]
	q.MaxCapacity = 503
	zero, explicit := Integer(0), Integer(20)
	in.Cards[0].LightFans = 80
	in.Cards[1].LightFans, in.Cards[1].ScoreAudienceCandidate = 80, &zero
	in.Cards[2].LightFans, in.Cards[2].ScoreAudienceCandidate = 90, &explicit
	s, err := newSoloLiveState(m, q, 0, in.Cards[:], true, 1)
	if err != nil {
		t.Fatal(err)
	}
	s.cardAudiences = []Integer{7, 7, 7, 2, 10, 10, 10, 10, 10, 10}
	if err := s.initBattleScoreSeats(83); err != nil {
		t.Fatal(err)
	}
	want := []Integer{50, 0, 20, 2, 10, 10, 10, 10, 10, 10}
	if !slices.Equal(s.battleScoreSeats, want) || s.battleScoreAudienceTotal != 132 {
		t.Fatalf("score seats %v, pool %d; want %v and 132", s.battleScoreSeats, s.battleScoreAudienceTotal, want)
	}

	legacy := testBattleBaseInput(&m, []TransitionMusicChart{{ID: "chart-battle", Number: 1, Type: 1}})
	for _, tc := range []struct {
		attendance Integer
		wantPool   Integer
		wantSeats  bool
	}{{101, 0, false}, {600, 500, true}} {
		s, err := newSoloLiveState(m, q, 0, legacy.Cards[:], true, 1)
		if err != nil {
			t.Fatal(err)
		}
		if err := s.initBattleScoreSeats(tc.attendance); err != nil {
			t.Fatal(err)
		}
		if (s.battleScoreSeats != nil) != tc.wantSeats || s.battleScoreAudienceTotal != tc.wantPool {
			t.Fatalf("attendance %d: score seats %v, pool %d", tc.attendance, s.battleScoreSeats, s.battleScoreAudienceTotal)
		}
	}
	negative := Integer(-1)
	legacy.Cards[0].ScoreAudienceCandidate = &negative
	for _, cap := range []Integer{0, 503} {
		q.MaxCapacity = cap
		legacy.Quest = &q
		if _, err := SimulateBattleLive(legacy, m); !IsInvalidInput(err) {
			t.Fatalf("negative candidate with capacity %d: got %v; want InvalidInput", cap, err)
		}
	}
}

func TestBattleScoreAudienceFullVectorOverridesIndividualCandidates(t *testing.T) {
	m := testBattleMasterBase()
	in := testBattleBaseInput(&m, []TransitionMusicChart{{ID: "chart-battle", Number: 1, Type: 1}})
	m.AudienceAdv = []skillScoreAdvantage{{ID: m.Quests[in.QuestID].AudienceAdvantageID, AudienceAmount: 20, AdvantagePermille: 1500}}
	zero := Integer(0)
	for i := range in.Cards {
		in.Cards[i].ScoreAudienceCandidate = &zero
	}
	run := func(in BattleLiveInput) []SoloBeatResult {
		t.Helper()
		out, err := SimulateBattleLive(in, m)
		if err != nil {
			t.Fatal(err)
		}
		return out.Charts[0].Beats
	}
	base := run(in)
	in.CardCandidates[0] = 25
	withVector := run(in)
	if len(base) != 10 || len(withVector) != 10 || withVector[0].Score <= base[0].Score {
		t.Fatalf("full vector did not raise the first card's Beat score")
	}
	for i := 1; i < len(base); i++ {
		if base[i].Score != withVector[i].Score {
			t.Errorf("slot %d with zero score audience changed from %d to %d", i+1, base[i].Score, withVector[i].Score)
		}
	}
}

func TestBattleAccountDistinguishesMissingAndZeroScoreCandidate(t *testing.T) {
	for _, tc := range []struct {
		raw     string
		present bool
	}{{"{}", false}, {`{"audienceCandidateAmount":0}`, true}, {`{"audienceCandidateAmount":"12"}`, true}} {
		var c UserCharacter
		if err := json.Unmarshal([]byte(tc.raw), &c); err != nil {
			t.Fatal(err)
		}
		if c.HasAudienceCandidate() != tc.present {
			t.Errorf("%s: HasAudienceCandidate() = %v, want %v", tc.raw, c.HasAudienceCandidate(), tc.present)
		}
	}
}

func TestBattleScoreAudienceFullVectorJSONLength(t *testing.T) {
	for _, tc := range []struct {
		raw   string
		valid bool
	}{
		{`{"card_candidates":null}`, true},
		{`{"card_candidates":[]}`, false},
		{`{"card_candidates":[5]}`, false},
		{`{"card_candidates":[1,2,3,4,5,6,7,8,9,10]}`, true},
		{`{"card_candidates":[1,2,3,4,5,6,7,8,9,10,11]}`, false},
	} {
		var in BattleLiveInput
		err := json.Unmarshal([]byte(tc.raw), &in)
		if (err == nil) != tc.valid {
			t.Errorf("%s: error %v, want valid %t", tc.raw, err, tc.valid)
		}
	}
}
