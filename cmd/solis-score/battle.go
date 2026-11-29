package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"runtime"
	"sync"

	"solis-live-scoring/engine"
)

type battleCardInput struct {
	engine.SoloCardInput
	hasCardIndex bool
	hasSkills    bool
	missingField string
}

func (b *battleCardInput) UnmarshalJSON(data []byte) error {
	var rawMap map[string]json.RawMessage
	if err := json.Unmarshal(data, &rawMap); err != nil {
		return err
	}
	if _, ok := rawMap["card_index"]; ok {
		var idx *int32
		if err := json.Unmarshal(rawMap["card_index"], &idx); err == nil && idx != nil {
			b.hasCardIndex = true
		}
	}
	if _, ok := rawMap["skills"]; ok {
		var sk *[]engine.ProvidedInitialLiveSkill
		if err := json.Unmarshal(rawMap["skills"], &sk); err == nil && sk != nil {
			b.hasSkills = true
		}
	}
	for _, k := range []string{"vocal", "dance", "visual", "stamina"} {
		raw, ok := rawMap[k]
		if !ok || string(raw) == "null" {
			b.missingField = k
			break
		}
	}
	return json.Unmarshal(data, &b.SoloCardInput)
}

type battleSimulateInput struct {
	QuestID          *string                              `json:"quest_id"`
	Quest            *engine.SoloQuest                    `json:"quest,omitempty"`
	MoodType         engine.Integer                       `json:"mood_type,omitempty"`
	FanEngagePermil  [2]engine.Integer                    `json:"fan_engage_permil,omitempty"`
	TotalAudience       *engine.Integer                      `json:"total_audience_amount"`
	BeatRatePermille    *engine.Integer                      `json:"beat_rate_permille,omitempty"`
	CriticalThreshold   engine.Integer                       `json:"critical_threshold,omitempty"`
	RNGSeed             int64                                `json:"rng_seed"`
	CardAudiences    *[]engine.Integer                  `json:"card_audiences,omitempty"`
	CardCandidates   [10]engine.Integer                   `json:"card_candidates,omitempty"`
	LiveBonusSkills  [2][]engine.ProvidedInitialLiveSkill `json:"live_bonus_skills,omitempty"`
	CardSkills       *[]soloCardSkillInput                `json:"card_skills,omitempty"`
	Cards               *[]battleCardInput                   `json:"cards,omitempty"`
	Decisions           map[int64]engine.BattleChartDecision `json:"decisions,omitempty"`
	IncludeDrawSpectrum bool                                 `json:"include_draw_spectrum,omitempty"`
}

func validateBattleCardInput(b battleCardInput, minSlot, maxSlot int32, seen map[int32]bool) (engine.SoloCardInput, error) {
	c := b.SoloCardInput
	if !b.hasCardIndex || c.CardIndex < minSlot || c.CardIndex > maxSlot {
		return c, fmt.Errorf("input.cards entry missing or out-of-range card_index %d (expected %d..%d)", c.CardIndex, minSlot, maxSlot)
	}
	if seen[c.CardIndex] {
		return c, fmt.Errorf("input.cards duplicate card_index %d", c.CardIndex)
	}
	seen[c.CardIndex] = true
	if c.CardID == "" {
		return c, fmt.Errorf("input.cards card_index %d missing card_id", c.CardIndex)
	}
	if c.RoleType < 0 || c.RoleType > 3 {
		return c, fmt.Errorf("input.cards card_index %d invalid role_type %d", c.CardIndex, c.RoleType)
	}
	if b.missingField != "" {
		return c, fmt.Errorf("input.cards card_index %d missing required field %s", c.CardIndex, b.missingField)
	}
	if c.Vocal < 0 || c.Dance < 0 || c.Visual < 0 || c.Stamina < 0 || c.MaxStamina < 0 {
		return c, fmt.Errorf("input.cards card_index %d negative stat or stamina", c.CardIndex)
	}
	if !b.hasSkills {
		return c, fmt.Errorf("input.cards card_index %d missing required skills list", c.CardIndex)
	}
	if err := validateProvidedSkillsList(fmt.Sprintf("input.cards[%d]", c.CardIndex), c.Skills); err != nil {
		return c, err
	}
	if c.MaxStamina <= 0 {
		c.MaxStamina = c.Stamina
	}
	return c, nil
}

func runBattleSimulate(args []string, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("battle-simulate", flag.ContinueOnError)
	flags.SetOutput(stderr)
	accountPath := flags.String("account", "", "optional raw pre-Live User.Get JSON for team 1")
	masterDir := flags.String("master-dir", "", "directory of decoded master table JSON files")
	deck := flags.Int64("deck", 0, "optional deck number for team 1 when --account is supplied")
	inputPath := flags.String("input", "", "battle simulation input JSON")
	outputPath := flags.String("output", "", "write output JSON to a new private file")
	includeDrawSpectrum := flags.Bool("include-draw-spectrum", false, "emit 950..1050 discrete score spectra per scoring event")
	musicSupplementPath := flags.String("music-supplement", "", "optional external versioned music beat_rate_permille supplement JSON")
	questCriticalSupplementPath := flags.String("quest-critical-supplement", "", "optional external versioned quest critical_threshold supplement JSON")
	if err := flags.Parse(args); err != nil {
		return 2
	}
	if len(flags.Args()) != 0 || *masterDir == "" || *inputPath == "" {
		fmt.Fprintln(stderr, "Usage: solis-score battle-simulate --master-dir decoded --input battle.json [--account User.Get.json --deck NUMBER] [--output PATH]")
		return 2
	}
	if (*accountPath != "" && *deck <= 0) || (*accountPath == "" && *deck > 0) {
		fmt.Fprintln(stderr, "--account and --deck must be provided together")
		return 2
	}

	rawInput, err := os.ReadFile(*inputPath)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	var simIn battleSimulateInput
	if err := json.Unmarshal(rawInput, &simIn); err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	var questID string
	if simIn.QuestID != nil {
		questID = *simIn.QuestID
	}
	if questID == "" && simIn.Quest != nil {
		questID = simIn.Quest.ID
	}
	if questID == "" {
		fmt.Fprintln(stderr, "battle-simulate input missing non-empty quest_id")
		return 1
	}
	if simIn.TotalAudience == nil || *simIn.TotalAudience <= 0 {
		fmt.Fprintln(stderr, "battle-simulate input missing positive total_audience_amount")
		return 1
	}
	var beatRate engine.Integer
	if simIn.BeatRatePermille != nil {
		if *simIn.BeatRatePermille <= 0 {
			fmt.Fprintln(stderr, "battle-simulate explicit beat_rate_permille must be > 0")
			return 1
		}
		beatRate = *simIn.BeatRatePermille
	}
	if simIn.CriticalThreshold < 0 {
		fmt.Fprintln(stderr, "battle-simulate input critical_threshold must be >= 0")
		return 1
	}
	for team := 0; team < 2; team++ {
		if len(simIn.LiveBonusSkills[team]) > 0 {
			if err := validateProvidedSkillsList(fmt.Sprintf("live_bonus_skills[%d]", team), simIn.LiveBonusSkills[team]); err != nil {
				fmt.Fprintln(stderr, err)
				return 1
			}
		}
	}

	soloMaster, err := engine.LoadSoloMasterTables(*masterDir)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	if *musicSupplementPath != "" {
		if err := engine.LoadMusicBeatRateSupplement(*musicSupplementPath, &soloMaster); err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
	}
	if *questCriticalSupplementPath != "" {
		if err := engine.LoadQuestCriticalThresholdSupplement(*questCriticalSupplementPath, &soloMaster); err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
	}
	if simIn.BeatRatePermille == nil && *musicSupplementPath == "" {
		var q engine.SoloQuest
		hasQ := false
		if simIn.Quest != nil {
			q = *simIn.Quest
			hasQ = true
		} else if mq, ok := soloMaster.Quests[questID]; ok {
			q = mq
			hasQ = true
		}
		if hasQ && q.MusicID != "" {
			fmt.Fprintln(stderr, "battle-simulate input missing positive beat_rate_permille (or pass --music-supplement)")
			return 1
		}
	}
	cardsTbl, err := loadCardTable(*masterDir)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}

	var tenCards [10]engine.SoloCardInput
	if *accountPath != "" {
		account, err := loadAccountSnapshot(*accountPath)
		if err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
		if simIn.CardSkills == nil {
			fmt.Fprintln(stderr, "when --account is supplied, input.card_skills is required for team 1 (1..5)")
			return 1
		}
		t1, err := buildTeamCardsFromAccount(account, *masterDir, *deck, 2, *simIn.CardSkills, soloMaster, cardsTbl)
		if err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
		copy(tenCards[:5], t1[:])

		if simIn.Cards == nil || (len(*simIn.Cards) != 5 && len(*simIn.Cards) != 10) {
			fmt.Fprintln(stderr, "when --account is supplied, input.cards must have 5 opponent cards (6..10) or 10 total cards (1..10)")
			return 1
		}
		seen := make(map[int32]bool, len(*simIn.Cards))
		minSlot := int32(6)
		if len(*simIn.Cards) == 10 {
			minSlot = 1
		}
		for _, bc := range *simIn.Cards {
			c, err := validateBattleCardInput(bc, minSlot, 10, seen)
			if err != nil {
				fmt.Fprintln(stderr, err)
				return 1
			}
			if c.CardIndex >= 6 {
				tenCards[c.CardIndex-1] = c
			}
		}
	} else {
		if simIn.Cards == nil || len(*simIn.Cards) != 10 {
			fmt.Fprintln(stderr, "input.cards must have 10 cards (1..10) when --account is omitted")
			return 1
		}
		seen := make(map[int32]bool, 10)
		for _, bc := range *simIn.Cards {
			c, err := validateBattleCardInput(bc, 1, 10, seen)
			if err != nil {
				fmt.Fprintln(stderr, err)
				return 1
			}
			tenCards[c.CardIndex-1] = c
		}
		if simIn.CardSkills != nil {
			n := len(*simIn.CardSkills)
			if n != 5 && n != 10 {
				fmt.Fprintln(stderr, "optional input.card_skills without --account must have 5 (1..5) or 10 (1..10) entries")
				return 1
			}
			bound, err := bindIndexedCardSkills(*simIn.CardSkills, 1, int32(n))
			if err != nil {
				fmt.Fprintln(stderr, err)
				return 1
			}
			for idx, entry := range bound {
				slot := int(idx - 1)
				tenCards[slot].Skills = *entry.Skills
				if entry.RoleType != 0 {
					tenCards[slot].RoleType = entry.RoleType
				}
			}
		}
	}

	for i := 0; i < 10; i++ {
		if meta, ok := cardsTbl[tenCards[i].CardID]; ok {
			if tenCards[i].CharacterID == "" {
				tenCards[i].CharacterID = meta.CharacterID
			}
			if tenCards[i].RoleType == 0 {
				tenCards[i].RoleType = meta.Type
			}
			tenCards[i].InnateAttribute = engine.InnateAttributeFromRatios(meta.DanceRatioPermille, meta.VocalRatioPermille, meta.VisualRatioPermille)
		} else if tenCards[i].RoleType == 0 {
			fmt.Fprintf(stderr, "card_index %d unknown card_id %q cannot resolve default role_type\n", i+1, tenCards[i].CardID)
			return 1
		}
	}

	var cardAudiences [10]engine.Integer
	hasCardAudiences, err := parseCardAudiences(simIn.CardAudiences, cardAudiences[:])
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	res, err := engine.SimulateBattleLive(engine.BattleLiveInput{
		QuestID:             questID,
		Quest:               simIn.Quest,
		MoodType:            simIn.MoodType,
		FanEngagePermil:     simIn.FanEngagePermil,
		TotalAudience:       *simIn.TotalAudience,
		BeatRatePermille:    beatRate,
		CriticalThreshold:   simIn.CriticalThreshold,
		RNGSeed:             simIn.RNGSeed,
		Cards:            tenCards,
		CardAudiences:    cardAudiences,
		HasCardAudiences: hasCardAudiences,
		CardCandidates:   simIn.CardCandidates,
		LiveBonusSkills:     simIn.LiveBonusSkills,
		Decisions:           simIn.Decisions,
		IncludeDrawSpectrum: simIn.IncludeDrawSpectrum || *includeDrawSpectrum,
	}, soloMaster)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	return writeRuntimeTrace(map[string]any{"schema_version": 1, "result": res}, *outputPath, stdout, stderr)
}

func runBattleMonteCarlo(args []string, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("battle-monte-carlo", flag.ContinueOnError)
	flags.SetOutput(stderr)
	accountPath := flags.String("account", "", "optional raw pre-Live User.Get JSON for team 1")
	masterDir := flags.String("master-dir", "", "directory of decoded master table JSON files")
	deck := flags.Int64("deck", 0, "optional deck number for team 1 when --account is supplied")
	inputPath := flags.String("input", "", "battle simulation input JSON (decisions must be empty)")
	outputPath := flags.String("output", "", "write output JSON to a new private file")
	count := flags.Int("count", 200, "number of autonomous Monte Carlo rollouts")
	seedStart := flags.Int64("seed-start", 1, "starting RNG seed")
	musicSupplementPath := flags.String("music-supplement", "", "optional external versioned music beat_rate_permille supplement JSON")
	questCriticalSupplementPath := flags.String("quest-critical-supplement", "", "optional external versioned quest critical_threshold supplement JSON")
	if err := flags.Parse(args); err != nil {
		return 2
	}
	if len(flags.Args()) != 0 || *masterDir == "" || *inputPath == "" || *count <= 0 {
		fmt.Fprintln(stderr, "Usage: solis-score battle-monte-carlo --master-dir decoded --input battle.json --count K [--seed-start S] [--account User.Get.json --deck NUMBER] [--music-supplement PATH] [--quest-critical-supplement PATH] [--output PATH]")
		return 2
	}
	if (*accountPath != "" && *deck <= 0) || (*accountPath == "" && *deck > 0) {
		fmt.Fprintln(stderr, "--account and --deck must be provided together")
		return 2
	}

	rawInput, err := os.ReadFile(*inputPath)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	var simIn battleSimulateInput
	if err := json.Unmarshal(rawInput, &simIn); err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	if len(simIn.Decisions) > 0 {
		fmt.Fprintln(stderr, "battle-monte-carlo requires empty decisions (strictly autonomous forward PRNG)")
		return 1
	}
	var questID string
	if simIn.QuestID != nil {
		questID = *simIn.QuestID
	}
	if questID == "" && simIn.Quest != nil {
		questID = simIn.Quest.ID
	}
	if questID == "" {
		fmt.Fprintln(stderr, "battle-monte-carlo input missing non-empty quest_id")
		return 1
	}
	if simIn.TotalAudience == nil || *simIn.TotalAudience <= 0 {
		fmt.Fprintln(stderr, "battle-monte-carlo input missing positive total_audience_amount")
		return 1
	}
	var beatRate engine.Integer
	if simIn.BeatRatePermille != nil {
		if *simIn.BeatRatePermille <= 0 {
			fmt.Fprintln(stderr, "battle-monte-carlo explicit beat_rate_permille must be > 0")
			return 1
		}
		beatRate = *simIn.BeatRatePermille
	}
	if simIn.CriticalThreshold < 0 {
		fmt.Fprintln(stderr, "battle-monte-carlo input critical_threshold must be >= 0")
		return 1
	}
	for team := 0; team < 2; team++ {
		if len(simIn.LiveBonusSkills[team]) > 0 {
			if err := validateProvidedSkillsList(fmt.Sprintf("live_bonus_skills[%d]", team), simIn.LiveBonusSkills[team]); err != nil {
				fmt.Fprintln(stderr, err)
				return 1
			}
		}
	}

	soloMaster, err := engine.LoadSoloMasterTables(*masterDir)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	if *musicSupplementPath != "" {
		if err := engine.LoadMusicBeatRateSupplement(*musicSupplementPath, &soloMaster); err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
	}
	if *questCriticalSupplementPath != "" {
		if err := engine.LoadQuestCriticalThresholdSupplement(*questCriticalSupplementPath, &soloMaster); err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
	}
	if simIn.BeatRatePermille == nil && *musicSupplementPath == "" {
		var q engine.SoloQuest
		hasQ := false
		if simIn.Quest != nil {
			q = *simIn.Quest
			hasQ = true
		} else if mq, ok := soloMaster.Quests[questID]; ok {
			q = mq
			hasQ = true
		}
		if hasQ && q.MusicID != "" {
			fmt.Fprintln(stderr, "battle-monte-carlo input missing positive beat_rate_permille (or pass --music-supplement)")
			return 1
		}
	}
	cardsTbl, err := loadCardTable(*masterDir)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}

	var tenCards [10]engine.SoloCardInput
	if *accountPath != "" {
		account, err := loadAccountSnapshot(*accountPath)
		if err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
		if simIn.CardSkills == nil {
			fmt.Fprintln(stderr, "when --account is supplied, input.card_skills is required for team 1 (1..5)")
			return 1
		}
		t1, err := buildTeamCardsFromAccount(account, *masterDir, *deck, 2, *simIn.CardSkills, soloMaster, cardsTbl)
		if err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
		copy(tenCards[:5], t1[:])
		if simIn.Cards == nil || (len(*simIn.Cards) != 5 && len(*simIn.Cards) != 10) {
			fmt.Fprintln(stderr, "when --account is supplied, input.cards must have 5 opponent cards (6..10) or 10 total cards (1..10)")
			return 1
		}
		seen := make(map[int32]bool, len(*simIn.Cards))
		minSlot := int32(6)
		if len(*simIn.Cards) == 10 {
			minSlot = 1
		}
		for _, bc := range *simIn.Cards {
			c, err := validateBattleCardInput(bc, minSlot, 10, seen)
			if err != nil {
				fmt.Fprintln(stderr, err)
				return 1
			}
			if c.CardIndex >= 6 {
				tenCards[c.CardIndex-1] = c
			}
		}
	} else {
		if simIn.Cards == nil || len(*simIn.Cards) != 10 {
			fmt.Fprintln(stderr, "input.cards must have 10 cards (1..10) when --account is omitted")
			return 1
		}
		seen := make(map[int32]bool, 10)
		for _, bc := range *simIn.Cards {
			c, err := validateBattleCardInput(bc, 1, 10, seen)
			if err != nil {
				fmt.Fprintln(stderr, err)
				return 1
			}
			tenCards[c.CardIndex-1] = c
		}
	}
	for i := 0; i < 10; i++ {
		if meta, ok := cardsTbl[tenCards[i].CardID]; ok {
			if tenCards[i].CharacterID == "" {
				tenCards[i].CharacterID = meta.CharacterID
			}
			if tenCards[i].RoleType == 0 {
				tenCards[i].RoleType = meta.Type
			}
			tenCards[i].InnateAttribute = engine.InnateAttributeFromRatios(meta.DanceRatioPermille, meta.VocalRatioPermille, meta.VisualRatioPermille)
		} else if tenCards[i].RoleType == 0 {
			fmt.Fprintf(stderr, "card_index %d unknown card_id %q cannot resolve default role_type\n", i+1, tenCards[i].CardID)
			return 1
		}
	}
	var cardAudiences [10]engine.Integer
	hasCardAudiences, err := parseCardAudiences(simIn.CardAudiences, cardAudiences[:])
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}

	k := *count
	t1Scores := make([]engine.Integer, k)
	t2Scores := make([]engine.Integer, k)
	margins := make([]engine.Integer, k)
	clearedFlags := make([]bool, k)
	t1BC, t1BT := make([]int, k), make([]int, k)
	t2BC, t2BT := make([]int, k), make([]int, k)
	t1MC, t1MT := make([]int, k), make([]int, k)
	t2MC, t2MT := make([]int, k), make([]int, k)
	mainMisses := make([]int, k)
	passiveCrits, passiveTotals := make([]int, k), make([]int, k)
	clashT1, clashT2, clashMutual := make([]int, k), make([]int, k), make([]int, k)
	drawHists := make([][101]int64, k)
	var usedBR engine.Integer
	var firstErr error
	var errOnce sync.Once

	workers := runtime.NumCPU()
	if workers > k {
		workers = k
	}
	if workers < 1 {
		workers = 1
	}
	jobs := make(chan int, k)
	for i := 0; i < k; i++ {
		jobs <- i
	}
	close(jobs)

	var wg sync.WaitGroup
	for w := 0; w < workers; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for idx := range jobs {
				r, runErr := engine.SimulateBattleLive(engine.BattleLiveInput{
					QuestID:             questID,
					Quest:               simIn.Quest,
					MoodType:            simIn.MoodType,
					FanEngagePermil:     simIn.FanEngagePermil,
					TotalAudience:       *simIn.TotalAudience,
					BeatRatePermille:    beatRate,
					CriticalThreshold:   simIn.CriticalThreshold,
					RNGSeed:             *seedStart + int64(idx),
					Cards:               tenCards,
					CardAudiences:       cardAudiences,
					HasCardAudiences:    hasCardAudiences,
					CardCandidates:      simIn.CardCandidates,
					LiveBonusSkills:     simIn.LiveBonusSkills,
					Decisions:           nil,
					IncludeDrawSpectrum: false,
				}, soloMaster)
				if runErr != nil {
					errOnce.Do(func() { firstErr = runErr })
					return
				}
				if idx == 0 {
					usedBR = r.BeatRatePermille
				}
				t1Scores[idx] = r.UserScores[0]
				t2Scores[idx] = r.UserScores[1]
				margins[idx] = r.UserScores[0] - r.UserScores[1]
				clearedFlags[idx] = r.Cleared
				var bc1, bt1, bc2, bt2, mc1, mt1, mc2, mt2, mm, pc, pt, ct1, ct2, cm int
				var dh [101]int64
				recordDraw := func(d engine.Integer) {
					if d >= 950 && d <= 1050 {
						dh[d-950]++
					}
				}
				for _, ch := range r.Charts {
					for _, b := range ch.Beats {
						if b.CardIndex <= 5 {
							bt1++
							if b.Critical {
								bc1++
							}
						} else {
							bt2++
							if b.Critical {
								bc2++
							}
						}
						recordDraw(b.DrawPermil)
					}
					if ch.ChartType == 2 || ch.ChartType == 3 {
						if ch.MainSkill != nil {
							if ch.MainSkill.CardIndex <= 5 {
								ct1++
								mt1++
								if ch.MainSkill.Critical {
									mc1++
								}
							} else {
								ct2++
								mt2++
								if ch.MainSkill.Critical {
									mc2++
								}
							}
							for _, d := range ch.MainSkill.Details {
								recordDraw(d.DrawPermil)
							}
						} else {
							sawMiss := false
							for _, f := range ch.Failures {
								if f.Type == engine.BattleFailureMiss {
									mm++
									sawMiss = true
								}
							}
							if !sawMiss {
								cm++
							}
						}
					}
					for _, p := range ch.Passives {
						pt++
						if p.Critical {
							pc++
						}
						recordDraw(p.ImplicitDrawPermil)
						for _, d := range p.Details {
							recordDraw(d.DrawPermil)
						}
					}
				}
				t1BC[idx], t1BT[idx] = bc1, bt1
				t2BC[idx], t2BT[idx] = bc2, bt2
				t1MC[idx], t1MT[idx] = mc1, mt1
				t2MC[idx], t2MT[idx] = mc2, mt2
				mainMisses[idx] = mm
				passiveCrits[idx], passiveTotals[idx] = pc, pt
				clashT1[idx], clashT2[idx], clashMutual[idx] = ct1, ct2, cm
				drawHists[idx] = dh
			}
		}()
	}
	wg.Wait()
	if firstErr != nil {
		fmt.Fprintln(stderr, firstErr)
		return 1
	}
	var clearedCount, sT1BC, sT1BT, sT2BC, sT2BT, sT1MC, sT1MT, sT2MC, sT2MT, sMM, sPC, sPT, sCT1, sCT2, sCM int
	var totDrawHist [101]int64
	for i := 0; i < k; i++ {
		if clearedFlags[i] {
			clearedCount++
		}
		sT1BC += t1BC[i]
		sT1BT += t1BT[i]
		sT2BC += t2BC[i]
		sT2BT += t2BT[i]
		sT1MC += t1MC[i]
		sT1MT += t1MT[i]
		sT2MC += t2MC[i]
		sT2MT += t2MT[i]
		sMM += mainMisses[i]
		sPC += passiveCrits[i]
		sPT += passiveTotals[i]
		sCT1 += clashT1[i]
		sCT2 += clashT2[i]
		sCM += clashMutual[i]
		for j := 0; j < 101; j++ {
			totDrawHist[j] += drawHists[i][j]
		}
	}
	return writeRuntimeTrace(map[string]any{
		"schema_version": 1,
		"result": map[string]any{
			"quest_id":           questID,
			"beat_rate_permille": usedBR,
			"seed_start":         *seedStart,
			"count":              k,
			"team1_scores":       t1Scores,
			"team2_scores":       t2Scores,
			"score_margins":      margins,
			"cleared_count":      clearedCount,
			"t1_beat_crits":      sT1BC,
			"t1_beat_total":      sT1BT,
			"t2_beat_crits":      sT2BC,
			"t2_beat_total":      sT2BT,
			"t1_main_crits":      sT1MC,
			"t1_main_total":      sT1MT,
			"t2_main_crits":      sT2MC,
			"t2_main_total":      sT2MT,
			"main_misses":        sMM,
			"passive_crits":      sPC,
			"passive_total":      sPT,
			"clash_t1_wins":      sCT1,
			"clash_t2_wins":      sCT2,
			"clash_mutual_fails": sCM,
			"draw_histogram":     totDrawHist,
		},
	}, *outputPath, stdout, stderr)
}
