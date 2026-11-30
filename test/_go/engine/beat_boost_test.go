package engine

import "testing"

func TestBeatBoostPaysPerCardOnlyOnOrdinaryBeats(t *testing.T) {
	m := testSoloMasterBase()
	m.AudienceAdv, m.ComboAdvantages = nil, nil
	m.MusicCharts["chart-test"] = []TransitionMusicChart{
		{ID: "chart-test", Number: 1, Type: 2, Position: 1},
		{ID: "chart-test", Number: 2, Type: 3, Position: 2},
		{ID: "chart-test", Number: 3, Type: 1},
		{ID: "chart-test", Number: 4, Type: 1},
	}
	addSoloSkill(&m, "grant", 2, 1000,
		openingEfficacy{ID: "boost", Type: 109, Grade: 9, MaxGrade: 20, SkillTargetID: "target-all", Description: "[3ビート]"},
		openingEfficacy{ID: "beat-up", Type: 17, Grade: 2, MaxGrade: 20, SkillTargetID: "target-all", Description: "[6ビート]"})
	in := testSoloBaseInput(1000, 50)
	in.Cards[0].Skills = []ProvidedInitialLiveSkill{{SkillID: "grant", SkillLevel: 1}}
	in.Cards[0].Stamina = 18
	in.Cards[1].Stamina = 17
	beats := make([]SoloBeatDecision, len(in.Cards))
	for i := range beats {
		beats[i] = SoloBeatDecision{CardIndex: int32(i + 1), DrawPermil: 1000, hasDrawPermil: true}
	}
	fired := true
	in.Decisions = map[int64]SoloChartDecision{
		1: {Main: &SoloSkillDecision{Fired: &fired}},
		3: {Beats: beats},
		4: {Beats: beats},
	}
	out, err := EvaluateSoloLive(in, m)
	if err != nil {
		t.Fatal(err)
	}
	for _, index := range []int{0, 1} {
		if out.Charts[index].Cards[0].Stamina != 18 || out.Charts[index].Cards[1].Stamina != 17 {
			t.Fatalf("skill cue %d charged Beat Boost", index+1)
		}
	}
	active := out.Charts[1].Cards[0].Effects[0]
	if active.StatusType != 57 || active.Grade != 9 || active.Value != 1350 || active.Value2 != 18 || active.RemainingCharts != 1 {
		t.Fatalf("unexpected boost before the ordinary beat: %+v", active)
	}
	paid := out.Charts[2]
	if paid.Beats[0].Score != 12750 || paid.Cards[0].Stamina != 0 ||
		paid.Beats[1].Score != 6000 || paid.Cards[1].Stamina != 17 {
		t.Fatalf("payable vs insufficient stamina: scores %d/%d, stamina %d/%d",
			paid.Beats[0].Score, paid.Beats[1].Score, paid.Cards[0].Stamina, paid.Cards[1].Stamina)
	}
	if after := out.Charts[3]; after.Beats[2].Score != 6000 || after.Cards[2].Stamina != paid.Cards[2].Stamina {
		t.Fatalf("expired boost changed the following beat: %+v", after.Beats[2])
	}
}

func TestBeatBoostBattleChargesOnlyTheGrantingSide(t *testing.T) {
	m := testBattleMasterBase()
	in := testBattleBaseInput(&m, []TransitionMusicChart{
		{ID: "chart-battle", Number: 1, Type: 2, Position: 1},
		{ID: "chart-battle", Number: 2, Type: 1},
	})
	addBattleSkill(&m, "guest-boost", 2, 1000, openingEfficacy{
		ID: "boost", Type: 109, Grade: 10, MaxGrade: 20, SkillTargetID: "target-all", Description: "[3ビート]",
	})
	in.Cards[5].Skills = []ProvidedInitialLiveSkill{{SkillID: "guest-boost", SkillLevel: 1}}
	winner := int32(6)
	fired := true
	in.Decisions[1] = BattleChartDecision{ClashWinnerCardIndex: &winner,
		SoloChartDecision: SoloChartDecision{Main: &SoloSkillDecision{Fired: &fired}}}
	out, err := SimulateBattleLive(in, m)
	if err != nil {
		t.Fatal(err)
	}
	for i, card := range out.Charts[1].Cards {
		want := in.Cards[i].Stamina
		if i >= 5 {
			want -= 20
		}
		if card.Stamina != want {
			t.Fatalf("slot %d stamina %d, want %d", i+1, card.Stamina, want)
		}
	}
}

func TestBeatBoostStackUsesProjectedGradeOnce(t *testing.T) {
	m := testSoloMasterBase()
	m.AudienceAdv, m.ComboAdvantages = nil, nil
	m.MusicCharts["chart-test"] = []TransitionMusicChart{
		{ID: "chart-test", Number: 1, Type: 2, Position: 1},
		{ID: "chart-test", Number: 2, Type: 2, Position: 2},
		{ID: "chart-test", Number: 3, Type: 2, Position: 3},
		{ID: "chart-test", Number: 4, Type: 1},
	}
	addSoloSkill(&m, "boost-all", 2, 1000,
		openingEfficacy{ID: "boost", Type: 109, Grade: 10, MaxGrade: 20, SkillTargetID: "target-all", Description: "[8ビート]"})
	in := testSoloBaseInput(1000, 50)
	in.Decisions = make(map[int64]SoloChartDecision)
	fired := true
	for i := 0; i < 3; i++ {
		in.Cards[i].Skills = []ProvidedInitialLiveSkill{{SkillID: "boost-all", SkillLevel: 1}}
		in.Decisions[int64(i+1)] = SoloChartDecision{Main: &SoloSkillDecision{Fired: &fired}}
	}
	in.Decisions[4] = SoloChartDecision{Beats: []SoloBeatDecision{{CardIndex: 4, DrawPermil: 1000, hasDrawPermil: true}}}
	out, err := EvaluateSoloLive(in, m)
	if err != nil {
		t.Fatal(err)
	}
	status := out.Charts[2].Cards[3].Effects[0]
	beat := out.Charts[3]
	if status.Grade != 20 || status.Value != 3000 || status.Value2 != 40 ||
		beat.Cards[3].Stamina != in.Cards[3].Stamina-40 || beat.Beats[3].Score != 20000 {
		t.Fatalf("capped boost: status %+v, stamina %d, score %d", status, beat.Cards[3].Stamina, beat.Beats[3].Score)
	}
}
