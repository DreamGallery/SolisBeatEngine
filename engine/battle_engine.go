package engine

import (
	"cmp"
	"encoding/json"
	"fmt"
	"slices"
)

// BattleFailureType constants match wire SkillFailureType enum values.
const (
	BattleFailureOther                   int32 = 0
	BattleFailureStaminaShortage         int32 = 1
	BattleFailureInCoolTime              int32 = 2
	BattleFailureNoRemainingCount        int32 = 3
	BattleFailureNotHaveSkill            int32 = 4
	BattleFailureInSkillImpossibleEffect int32 = 5
	BattleFailureOpponentActivation      int32 = 6
	BattleFailureMiss                    int32 = 7
)

// BattleChartDecision supplies optional recorded/simulated outcomes for one Battle chart step.
type BattleChartDecision struct {
	SoloChartDecision
	// ClashWinnerCardIndex overrides lane clash selection when non-nil:
	// 1..10 picks that slot, 0 forces mutual fail/no activation.
	ClashWinnerCardIndex *int32 `json:"clash_winner_card_index,omitempty"`
	// ClashFirstCardIndex optionally specifies which lane slot (1..10) was tried first
	// in clash priority order before eligibility fallback (determines loser failure type
	// and double-fail ordering when observed in replay).
	ClashFirstCardIndex *int32 `json:"clash_first_card_index,omitempty"`
}

// BattleSkillFailure records why a lane slot failed to activate on an A/SP chart.
type BattleSkillFailure struct {
	CardIndex        int32   `json:"card_index"`
	Type             int32   `json:"type"`
	EachFailureTypes []int32 `json:"each_failure_types,omitempty"`
}

// BattleAudienceCandidates supplies pre-allocation counts for both five-card teams.
type BattleAudienceCandidates [10]Integer

func (c *BattleAudienceCandidates) UnmarshalJSON(data []byte) error {
	var values []Integer
	if err := json.Unmarshal(data, &values); err != nil {
		return err
	}
	if values != nil && len(values) != len(c) {
		return invalid("BattleLiveInput", "card_candidates must contain ten entries")
	}
	*c = BattleAudienceCandidates{}
	copy(c[:], values)
	return nil
}

// BattleLiveInput specifies all inputs for a general 5v5 Live Battle simulation.
type BattleLiveInput struct {
	QuestID             string                        `json:"quest_id"`
	Quest               *SoloQuest                    `json:"quest,omitempty"` // Optional inline PvpQuest definition
	MoodType            Integer                       `json:"mood_type,omitempty"`
	FanEngagePermil     [2]Integer                    `json:"fan_engage_permil,omitempty"`
	TotalAudience       Integer                       `json:"total_audience_amount"`
	BeatRatePermille    Integer                       `json:"beat_rate_permille,omitempty"` // Derived via DerivePrestartBeatRatePermille (when MusicID set) or 8000/beatCount when <= 0
	CriticalThreshold   Integer                       `json:"critical_threshold,omitempty"`
	RNGSeed             int64                         `json:"rng_seed"`
	Cards               [10]SoloCardInput            `json:"cards"` // 0..4 team 1 (1..5), 5..9 team 2 (6..10)
	CardAudiences       [10]Integer                   `json:"-"`
	HasCardAudiences    bool                          `json:"-"`
	CardCandidates      BattleAudienceCandidates      `json:"card_candidates,omitempty"`
	LiveBonusSkills     [2][]ProvidedInitialLiveSkill `json:"live_bonus_skills,omitempty"`
	Decisions           map[int64]BattleChartDecision `json:"decisions,omitempty"`
	IncludeDrawSpectrum bool                          `json:"include_draw_spectrum,omitempty"`
}

func (in BattleLiveInput) MarshalJSON() ([]byte, error) {
	type plain BattleLiveInput
	type wire struct {
		plain
		CardAudiences *[]Integer `json:"card_audiences,omitempty"`
	}
	return json.Marshal(wire{
		plain:         plain(in),
		CardAudiences: encodeCardAudiencesSlice(in.CardAudiences[:], in.HasCardAudiences),
	})
}

func (in *BattleLiveInput) UnmarshalJSON(data []byte) error {
	type plain BattleLiveInput
	var decoded plain
	if _, err := decodeRecord(data, &decoded); err != nil {
		return err
	}
	*in = BattleLiveInput(decoded)
	hasAud, err := decodeCardAudiencesFromRaw(data, in.CardAudiences[:])
	if err != nil {
		return err
	}
	in.HasCardAudiences = hasAud
	return nil
}

// BattleChartResult captures state and scoring output for one Battle chart step.
type BattleChartResult struct {
	ChartNumber    int64                `json:"chart_number"`
	ChartType      Integer              `json:"chart_type"`
	AttributeType  Integer              `json:"attribute_type"`
	Position       Integer              `json:"position"`
	Combos         [2]Integer           `json:"combos"`
	UserScores     [2]Integer           `json:"user_scores"`
	Beats          []SoloBeatResult     `json:"beats,omitempty"`
	MainSkill      *SoloSkillResult     `json:"main_skill,omitempty"`
	MainComboBreak bool                 `json:"main_combo_break"`
	MainStaminaFee Integer              `json:"main_stamina,omitempty"`
	MainUserCombos [2]Integer           `json:"main_user_combos,omitempty"`
	MainUserScores [2]Integer           `json:"main_user_scores,omitempty"`
	MainCards      []SoloCardSnapshot   `json:"main_cards,omitempty"`
	Failures       []BattleSkillFailure `json:"failures,omitempty"`
	Passives       []SoloSkillResult    `json:"passives,omitempty"`
	Cards          [10]SoloCardSnapshot `json:"cards"`
}

// BattleLiveResult is the complete output of SimulateBattleLive.
type BattleLiveResult struct {
	QuestID          string               `json:"quest_id"`
	TotalAudience    Integer              `json:"total_audience_amount"`
	BeatRatePermille Integer              `json:"beat_rate_permille"`
	Cleared          bool                 `json:"cleared"`
	UserScores       [2]Integer           `json:"user_scores"`
	CardScores       [10]Integer          `json:"card_scores"`
	OpeningCards     [10]SoloCardSnapshot `json:"opening_cards"`
	Charts           []BattleChartResult  `json:"charts"`
}

// BuildBattleTeamInputs converts Opening DeckAttributes and skill sets into 5 SoloCardInputs cleanly.
// Notice cardIndexBase is 0 for Team 1 (CardIndex 1..5) and 5 for Team 2 (CardIndex 6..10).
func BuildBattleTeamInputs(attrs DeckAttributes, skills [5][]ProvidedInitialLiveSkill, cardsTbl map[string]CardDefinition, roles [5]Integer, cardIndexBase int32) ([5]SoloCardInput, error) {
	var out [5]SoloCardInput
	if len(attrs.Cards) != 5 {
		return out, invalid("DeckAttributes", "expected 5 cards")
	}
	built, err := BuildSoloCardInputs(attrs, skills, SoloMasterTables{}, cardsTbl, roles)
	if err != nil {
		return out, err
	}
	for i := range built {
		built[i].CardIndex += cardIndexBase
		out[i] = built[i]
	}
	return out, nil
}

// InnateAttributeFromRatios derives innate attribute index (0=Dance, 1=Vocal, 2=Visual) from Card ratios.
func InnateAttributeFromRatios(dance, vocal, visual Integer) int {
	return openingInnateAttribute([3]Integer{dance, vocal, visual})
}

// AllocateBattleAudience allocates totalCap across 10 cards proportionally to positive candidate weights.
func AllocateBattleAudience(candidates [10]Integer, totalCap Integer) [10]Integer {
	var out [10]Integer
	if totalCap <= 0 {
		return out
	}
	var sum Integer
	for _, c := range candidates {
		if c > 0 {
			sum += c
		}
	}
	if sum <= 0 {
		share := totalCap / 10
		for i := range out {
			out[i] = share
		}
		return out
	}
	var allocated Integer
	for i, c := range candidates {
		if c > 0 {
			out[i] = totalCap * c / sum
			allocated += out[i]
		}
	}
	rem := totalCap - allocated
	for i := 0; i < 10 && rem > 0; i++ {
		if candidates[i] > 0 {
			out[i]++
			rem--
		}
	}
	return out
}

// initBattleScoreSeats limits each card's opening score audience to its share of
// venue capacity. Audience statuses redistribute this pool during a Battle.
// The live attendance and the seats used for fan-share skills stay independent.
func (s *soloLiveState) initBattleScoreSeats(totalAudience Integer) error {
	if s.quest.MaxCapacity <= 0 {
		return nil
	}
	quota := s.quest.MaxCapacity / Integer(len(s.cards))
	setting := s.master.Setting
	haveWeights := setting.LiveLightFanAmountWeightPermil != 0 || setting.LiveMiddleFanAmountWeightPermil != 0 || setting.LiveHeavyFanAmountWeightPermil != 0
	seats := make([]Integer, len(s.cards))
	useScoreSeats := s.cardAudiences != nil || totalAudience > s.quest.MaxCapacity
	var pool Integer
	for i, card := range s.cards {
		candidate := s.seatAudience(i, totalAudience)
		switch {
		case card.ScoreAudienceCandidate != nil:
			candidate = *card.ScoreAudienceCandidate
			useScoreSeats = true
		case haveWeights && (card.LightFans != 0 || card.MiddleFans != 0 || card.HeavyFans != 0):
			count, err := ComputeAudienceCandidate(int64(card.LightFans), int64(card.MiddleFans), int64(card.HeavyFans),
				int64(setting.LiveLightFanAmountWeightPermil), int64(setting.LiveMiddleFanAmountWeightPermil),
				int64(setting.LiveHeavyFanAmountWeightPermil), int64(setting.LiveMinimumGuaranteedAudienceAmount))
			if err != nil {
				return err
			}
			candidate = Integer(count)
			useScoreSeats = true
		}
		seats[i] = min(candidate, quota)
		pool += seats[i]
	}
	if useScoreSeats {
		s.battleScoreSeats = seats
		s.battleScoreAudienceTotal = pool
	}
	return nil
}

// SimulateBattleLive executes a complete 5v5 Battle simulation driven cleanly by MasterDB tables.
func SimulateBattleLive(input BattleLiveInput, master SoloMasterTables) (BattleLiveResult, error) {
	var res BattleLiveResult
	res.QuestID = input.QuestID
	if input.TotalAudience < 0 || input.BeatRatePermille < 0 || input.CriticalThreshold < 0 {
		return res, invalid("BattleLiveInput", "negative total_audience_amount, beat_rate_permille, or critical_threshold")
	}
	var quest SoloQuest
	if input.Quest != nil {
		quest = *input.Quest
		if res.QuestID == "" {
			res.QuestID = quest.ID
		}
	} else {
		q, ok := master.Quests[input.QuestID]
		if !ok {
			return res, invalid("Quest", "missing quest "+input.QuestID)
		}
		quest = q
	}
	if err := validateQuestRules(quest, master); err != nil {
		return res, err
	}
	chartRows, ok := master.MusicCharts[quest.MusicChartPatternID]
	if !ok || len(chartRows) == 0 {
		return res, invalid("MusicChartPattern", "missing chart "+quest.MusicChartPatternID)
	}
	orderedCharts := slices.Clone(chartRows)
	slices.SortFunc(orderedCharts, func(a, b TransitionMusicChart) int {
		return cmp.Compare(a.Number, b.Number)
	})
	if err := validateOrderedCharts(orderedCharts); err != nil {
		return res, err
	}

	beatRate := input.BeatRatePermille
	hasBeatChart := false
	for _, row := range orderedCharts {
		if row.Type == 1 {
			hasBeatChart = true
			break
		}
	}
	if beatRate == 0 && hasBeatChart {
		if quest.MusicID != "" {
			derived, _, err := DerivePrestartBeatRatePermille(quest, master)
			if err != nil {
				return res, err
			}
			beatRate = derived
		} else {
			var beatCount Integer
			for _, row := range orderedCharts {
				if row.Type == 1 {
					beatCount++
				}
			}
			if beatCount > 0 {
				beatRate = 8000 / beatCount
			}
		}
	}
	res.BeatRatePermille = beatRate
	totalAud := input.TotalAudience
	if totalAud <= 0 {
		totalAud = quest.MaxCapacity
	}

	// An explicit full-deck vector overrides individual candidate sources.
	// Older Go inputs encode the omitted fixed-size vector as ten zeroes.
	if input.CardCandidates != ([10]Integer{}) {
		for i := range input.Cards {
			input.Cards[i].ScoreAudienceCandidate = &input.CardCandidates[i]
		}
	}
	state, err := newSoloLiveState(master, quest, input.MoodType, input.Cards[:], true, input.RNGSeed)
	if err != nil {
		return res, err
	}
	if input.CriticalThreshold > 0 {
		state.criticalThreshold = input.CriticalThreshold
	} else if t, ok := master.QuestCriticalThresholds[quest.ID]; ok && t > 0 {
		state.criticalThreshold = t
	} else if quest.MentalThreshold > 0 {
		t := quest.MentalThreshold
		if t > 3150 {
			t = 3150
		}
		state.criticalThreshold = t
	}
	state.fanEngagePermil = input.FanEngagePermil
	state.includeDrawSpectrum = input.IncludeDrawSpectrum

	audSlice, err := resolveCardAudiences("BattleLiveInput", input.CardAudiences[:], input.HasCardAudiences)
	if err != nil {
		return res, err
	}
	state.cardAudiences = audSlice
	if err := state.initBattleScoreSeats(totalAud); err != nil {
		return res, err
	}

	for team := 0; team < 2; team++ {
		if err := state.initLiveBonusTeam(team, input.LiveBonusSkills[team], quest.LiveBonusGroupID); err != nil {
			return res, err
		}
	}
	if err := state.validateBattleDecisions(orderedCharts, input.Decisions); err != nil {
		return res, err
	}
	res.TotalAudience = totalAud
	for s := 0; s < 10; s++ {
		res.OpeningCards[s] = state.snapshotCard(s)
	}

	effIdx := 0
	for _, row := range orderedCharts {
		if row.Type == 0 {
			continue
		}
		var bdec *BattleChartDecision
		var dec *SoloChartDecision
		if d, ok := input.Decisions[int64(row.Number)]; ok {
			bdec = &d
			dec = &d.SoloChartDecision
		}
		cr := BattleChartResult{
			ChartNumber:   int64(row.Number),
			ChartType:     row.Type,
			AttributeType: state.chartAttributeType(row),
			Position:      row.Position,
		}
		mainPos := int(row.Position) - 1

		// 1. Wake held pre-A/SP buffs on matching lane positions for both teams,
		// then snapshot exact integer clash powers BEFORE pre_main passives run.
		var clashPwr0, clashPwr1 int64
		if (row.Type == 2 || row.Type == 3) && mainPos >= 0 && mainPos < 5 {
			state.wakeHeldForChart(row.Type, mainPos)
			state.wakeHeldForChart(row.Type, 5+mainPos)
			clashPwr0 = state.battleClashPower(mainPos, state.lanes[mainPos])
			clashPwr1 = state.battleClashPower(5+mainPos, state.lanes[mainPos])
		}

		var teamCrit, teamRec [2]bool
		state.chartRecoveredSlots = [2][]int32{}
		actedChart := make([][2]bool, len(state.cards))

		// 2a. Chart-start pre_main passives (includes LiveBonus, excludes winner/critical before_* passives).
		preCtx := state.triggerContext("pre_main", effIdx, row.Type, -1, false, teamCrit, teamRec)
		prePassives, err := state.runPassiveScan(preCtx, dec, totalAud, actedChart, soloTrigFilterExcludeBeforeCrit, &teamCrit, &teamRec)
		if err != nil {
			return res, err
		}
		cr.Passives = append(cr.Passives, prePassives...)

		// 2b & 3. Execute chart main action: Beat(1) or A/SP clash winner(2/3).
		winnerSlot := -1
		var winSkill *soloSkillRuntime
		var laneFailures []BattleSkillFailure
		if row.Type == 1 {
			beats, err := state.executeBeats(effIdx, beatRate, totalAud, dec, actedChart, &cr.Passives, &teamCrit, &teamRec)
			if err != nil {
				return res, err
			}
			cr.Beats = beats
			for _, b := range beats {
				if b.Critical {
					teamCrit[(b.CardIndex-1)/5] = true
				}
			}
		} else if (row.Type == 2 || row.Type == 3) && mainPos >= 0 && mainPos < 5 {
			var err error
			winnerSlot, winSkill, _, laneFailures, err = state.resolveBattleClash(int64(row.Number), row.Type, mainPos, clashPwr0, clashPwr1, bdec)
			if err != nil {
				return res, err
			}
			if winSkill == nil && bdec != nil && bdec.Main != nil && bdec.Main.Fired != nil && *bdec.Main.Fired {
				return res, invalid("Decision", fmt.Sprintf("chart %d main decision forced fired=true when neither slot can activate", row.Number))
			}
			cr.Failures = laneFailures
			if winnerSlot >= 0 && winSkill != nil {
				mr, missed, mainFee, err := state.executeMainWithBeforePassives(effIdx, row.Type, winnerSlot, winSkill, dec, totalAud, actedChart, &cr.Passives, &teamCrit, &teamRec, false)
				if err != nil {
					return res, err
				}
				if mr != nil {
					cr.MainSkill = mr
					// After opponent's A-skill (trigger type 43) executes immediately before tickEndOfChart.
					if row.Type == 2 {
						oppCtx := state.triggerContext("after_opp_active", effIdx, row.Type, winnerSlot, mr.Critical, teamCrit, teamRec)
						oppPassives, err := state.runPassiveScan(oppCtx, dec, totalAud, actedChart, soloTrigFilterAll, &teamCrit, &teamRec)
						if err != nil {
							return res, err
						}
						cr.Passives = append(cr.Passives, oppPassives...)
					}
				} else if missed {
					cr.Failures = append(cr.Failures, BattleSkillFailure{CardIndex: int32(winnerSlot + 1), Type: BattleFailureMiss})
					oppSlot := (1-(winnerSlot/5))*5 + mainPos
					if !state.hasProjectedStatus(oppSlot, 10) {
						state.combos[oppSlot/5] = 0
					}
					cr.MainStaminaFee = mainFee
					cr.MainComboBreak = !state.hasProjectedStatus(mainPos, 10)
					cr.MainCards = state.snapshotAllCards()
					cr.MainUserCombos = state.combos
					cr.MainUserScores = state.userScores
				}
			} else {
				// Neither side could act: each team independently resets combo unless protected by ComboContinuation (status 10).
				// Wire isComboBreak reflects Team 1's lane slot (cards 1..5).
				for t := 0; t < 2; t++ {
					if !state.hasProjectedStatus(t*5+mainPos, 10) {
						state.combos[t] = 0
					}
				}
				cr.MainComboBreak = !state.hasProjectedStatus(mainPos, 10)
				cr.MainCards = state.snapshotAllCards()
				cr.MainUserCombos = state.combos
				cr.MainUserScores = state.userScores
			}
		}

		// 4. End-of-chart recovery, continuous consumption (1007), CT tick, and duration tick.
		tickRec := state.tickEndOfChart()
		for t := 0; t < 2; t++ {
			if tickRec[t] {
				teamRec[t] = true
			}
		}

		// 5. Post-main passive scan (includes LiveBonus slots 999 / 1000).
		postMainCrit := teamCrit[0] || teamCrit[1]
		postCtx := state.triggerContext("post_main", effIdx, row.Type, winnerSlot, postMainCrit, teamCrit, teamRec)
		postPassives, err := state.runPassiveScan(postCtx, dec, totalAud, actedChart, soloTrigFilterAll, &teamCrit, &teamRec)
		if err != nil {
			return res, err
		}
		cr.Passives = append(cr.Passives, postPassives...)

		cr.Combos = state.combos
		cr.UserScores = state.userScores
		for s := 0; s < 10; s++ {
			cr.Cards[s] = state.snapshotCard(s)
		}
		res.Charts = append(res.Charts, cr)
		effIdx++
	}
	res.UserScores = state.userScores
	res.Cleared = state.userScores[0] > state.userScores[1]
	copy(res.CardScores[:], state.cardScores[:10])
	return res, nil
}

func (s *soloLiveState) hasSkillOfCategory(slot int, wantCat Integer) bool {
	for i := range s.skills[slot] {
		if s.skills[slot][i].skill.CategoryType == wantCat {
			return true
		}
	}
	return false
}

func (s *soloLiveState) buildClashSecondFailure(slot int, wantCat Integer) BattleSkillFailure {
	if s.hasProjectedStatus(slot, 1004) {
		return BattleSkillFailure{CardIndex: int32(slot + 1), Type: BattleFailureInSkillImpossibleEffect}
	}
	if !s.hasSkillOfCategory(slot, wantCat) {
		return BattleSkillFailure{CardIndex: int32(slot + 1), Type: BattleFailureNotHaveSkill}
	}
	return BattleSkillFailure{CardIndex: int32(slot + 1), Type: BattleFailureOpponentActivation}
}

func (s *soloLiveState) hardClashDisqualifier(slot int, wantCat Integer) (BattleSkillFailure, bool) {
	if s.hasProjectedStatus(slot, 1004) {
		return BattleSkillFailure{CardIndex: int32(slot + 1), Type: BattleFailureInSkillImpossibleEffect}, true
	}
	if !s.hasSkillOfCategory(slot, wantCat) {
		return BattleSkillFailure{CardIndex: int32(slot + 1), Type: BattleFailureNotHaveSkill}, true
	}
	return BattleSkillFailure{}, false
}

func (s *soloLiveState) resolveBattleClash(chartNum int64, chartType Integer, mainPos int, clashPwr0, clashPwr1 int64, bdec *BattleChartDecision) (int, *soloSkillRuntime, Integer, []BattleSkillFailure, error) {
	wantCat := Integer(2)
	if chartType == 3 {
		wantCat = 1
	}
	s0, s1 := mainPos, 5+mainPos
	sk0, fee0, ok0, _ := s.prepareMainCandidate(s0, wantCat)
	sk1, fee1, ok1, _ := s.prepareMainCandidate(s1, wantCat)

	candFor := func(slot int) (*soloSkillRuntime, Integer, bool) {
		if slot == s0 {
			return sk0, fee0, ok0
		}
		return sk1, fee1, ok1
	}

	var winSlot int
	var winSk *soloSkillRuntime
	var winFee Integer
	var fails []BattleSkillFailure

	// Stage 1: Hard disqualifiers (NotHaveSkill=4, InSkillImpossibleEffect=5) are always checked
	// in [s0, s1] order before clash ranking and before type=0 failures.
	hard0, isHard0 := s.hardClashDisqualifier(s0, wantCat)
	hard1, isHard1 := s.hardClashDisqualifier(s1, wantCat)
	switch {
	case isHard0 && isHard1:
		winSlot, winSk, winFee = -1, nil, 0
		fails = []BattleSkillFailure{hard0, hard1}
	case isHard0:
		if ok1 {
			winSlot, winSk, winFee = s1, sk1, fee1
			fails = []BattleSkillFailure{hard0}
		} else {
			winSlot, winSk, winFee = -1, nil, 0
			fails = []BattleSkillFailure{hard0, s.buildMainFailure(s1, wantCat)}
		}
	case isHard1:
		if ok0 {
			winSlot, winSk, winFee = s0, sk0, fee0
			fails = []BattleSkillFailure{hard1}
		} else {
			winSlot, winSk, winFee = -1, nil, 0
			fails = []BattleSkillFailure{hard1, s.buildMainFailure(s0, wantCat)}
		}
	default:
		// Stage 2: Both survive Stage 1; rank [first, second] by explicit decision if supplied,
		// else by exact integer pre-pre_main clash power (ties break to s0).
		first, second := s0, s1
		if bdec != nil && bdec.ClashFirstCardIndex != nil {
			if *bdec.ClashFirstCardIndex == int32(s1+1) {
				first, second = s1, s0
			}
		} else if bdec != nil && bdec.ClashWinnerCardIndex != nil {
			switch *bdec.ClashWinnerCardIndex {
			case int32(s0 + 1):
				first, second = s0, s1
			case int32(s1 + 1):
				first, second = s1, s0
			default: // 0: mutual fail; order by pre-pre_main clash power
				if clashPwr1 > clashPwr0 {
					first, second = s1, s0
				}
			}
		} else if clashPwr1 > clashPwr0 {
			first, second = s1, s0
		}

		// Stage 3: Sequential trial [first, second].
		skF, feeF, okF := candFor(first)
		skS, feeS, okS := candFor(second)
		switch {
		case okF:
			winSlot, winSk, winFee = first, skF, feeF
			fails = []BattleSkillFailure{s.buildClashSecondFailure(second, wantCat)}
		case okS:
			winSlot, winSk, winFee = second, skS, feeS
			fails = []BattleSkillFailure{s.buildMainFailure(first, wantCat)}
		default:
			winSlot, winSk, winFee = -1, nil, 0
			fails = []BattleSkillFailure{
				s.buildMainFailure(first, wantCat),
				s.buildMainFailure(second, wantCat),
			}
		}
	}

	if bdec != nil && bdec.ClashWinnerCardIndex != nil {
		want := *bdec.ClashWinnerCardIndex
		if want == 0 {
			if winSlot >= 0 {
				return -1, nil, 0, nil, invalid("Decision", fmt.Sprintf("chart %d clash_winner_card_index=0 conflicts with eligible card %d", chartNum, winSlot+1))
			}
		} else if int32(winSlot+1) != want {
			return -1, nil, 0, nil, invalid("Decision", fmt.Sprintf("chart %d clash winner card %d cannot activate main skill", chartNum, want))
		}
	}
	return winSlot, winSk, winFee, fails, nil
}

// battleClashStaminaPermil returns the exact 5%-stepped piecewise stamina multiplier in permille [300..1000]:
//
//	st <= 0             -> 300
//	b = min(20, (st*20 + maxSt - 1) / maxSt)   // bucket 1=(0%,5%], ..., 10=(45%,50%], ..., 20=(95%,100%]
//	b >= 10 (45%..100%) -> 1000 - 25*(20 - b)  // 750, 775, ..., 975, 1000
//	1 <= b < 10         -> max(300, 750 - 50*(10 - b)) // 300, 350, ..., 700
func battleClashStaminaPermil(st, maxSt Integer) Integer {
	if maxSt <= 0 {
		return 1000
	}
	if st <= 0 {
		return 300
	}
	b := (st*20 + maxSt - 1) / maxSt
	if b > 20 {
		b = 20
	}
	if b >= 10 {
		return 1000 - 25*(20-b)
	}
	v := 750 - 50*(10-b)
	if v < 300 {
		return 300
	}
	return v
}

// battleClashPower computes the exact integer Battle clash rating:
//
//	int64(laneAttr) * int64(battleClashStaminaPermil(stamina, maxStamina) + projectedStatusValue2(slot, 13))
//
// Evaluated after wakeHeldForChart and before pre_main passives, with NO Status 14 penalty and NO 1.5 cap.
func (s *soloLiveState) battleClashPower(slot int, lane Integer) int64 {
	attr := s.cards[slot].Vocal
	switch lane {
	case 1:
		attr = s.cards[slot].Dance
	case 3:
		attr = s.cards[slot].Visual
	}
	stPermil := battleClashStaminaPermil(s.cards[slot].Stamina, s.maxStamina[slot])
	var sr2 Integer
	for _, e := range s.projectEffects(slot) {
		if e.StatusType == 13 {
			sr2 = e.Value2
			break
		}
	}
	return int64(attr) * int64(stPermil+sr2)
}
