package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"sync"

	"solis-live-scoring/engine"
)

type soloCardSkillInput struct {
	CardIndex *int32                             `json:"card_index"`
	RoleType  engine.Integer                     `json:"role_type"`
	Skills    *[]engine.ProvidedInitialLiveSkill `json:"skills"`
}

type soloSimulateInput struct {
	QuestID             *string                              `json:"quest_id"`
	MoodType            engine.Integer                       `json:"mood_type,omitempty"`
	TotalAudience       *engine.Integer                      `json:"total_audience_amount"`
	BeatRatePermille    *engine.Integer                      `json:"beat_rate_permille,omitempty"`
	CriticalThreshold   engine.Integer                       `json:"critical_threshold,omitempty"`
	FanEngagePermil     engine.Integer                       `json:"fan_engage_permille,omitempty"`
	RNGSeed             int64                                `json:"rng_seed,omitempty"`
	CardAudiences       *[]engine.Integer                    `json:"card_audiences,omitempty"`
	CardCandidates      [5]engine.Integer                    `json:"card_candidates,omitempty"`
	CardSkills          *[]soloCardSkillInput                `json:"card_skills"`
	LiveBonusSkills     []engine.ProvidedInitialLiveSkill    `json:"live_bonus_skills,omitempty"`
	Decisions           map[int64]engine.SoloChartDecision   `json:"decisions,omitempty"`
	IncludeDrawSpectrum bool                                 `json:"include_draw_spectrum,omitempty"`
}

func parseCardAudiences(raw *[]engine.Integer, dst []engine.Integer) (bool, error) {
	if raw == nil {
		return false, nil
	}
	if len(*raw) != len(dst) {
		return false, fmt.Errorf("card_audiences length %d != %d", len(*raw), len(dst))
	}
	copy(dst, *raw)
	return true, nil
}

func runSoloSimulate(args []string, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("solo-simulate", flag.ContinueOnError)
	flags.SetOutput(stderr)
	accountPath := flags.String("account", "", "raw pre-Live User.Get JSON")
	masterDir := flags.String("master-dir", "", "directory of decoded master table JSON files")
	deck := flags.Int64("deck", 0, "deck number from User.Get")
	inputPath := flags.String("input", "", "solo simulate input JSON")
	outputPath := flags.String("output", "", "output JSON path")
	includeDrawSpectrum := flags.Bool("include-draw-spectrum", false, "emit 950..1050 discrete score spectra per scoring event")
	musicSupplementPath := flags.String("music-supplement", "", "optional external versioned music beat_rate_permille supplement JSON")
	questCriticalSupplementPath := flags.String("quest-critical-supplement", "", "optional external versioned quest critical_threshold supplement JSON")
	if err := flags.Parse(args); err != nil {
		return 2
	}
	if flags.NArg() != 0 || *accountPath == "" || *masterDir == "" || *deck <= 0 || *inputPath == "" {
		fmt.Fprintln(stderr, "--account, --master-dir, --deck, and --input are required")
		return 2
	}

	account, err := loadAccountSnapshot(*accountPath)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	rawInput, err := os.ReadFile(*inputPath)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	var simIn soloSimulateInput
	if err := json.Unmarshal(rawInput, &simIn); err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	if simIn.QuestID == nil || *simIn.QuestID == "" {
		fmt.Fprintln(stderr, "solo-simulate input missing non-empty quest_id")
		return 1
	}
	if simIn.TotalAudience == nil || *simIn.TotalAudience < 0 {
		fmt.Fprintln(stderr, "solo-simulate input missing valid total_audience_amount")
		return 1
	}
	if simIn.BeatRatePermille != nil && *simIn.BeatRatePermille <= 0 {
		fmt.Fprintln(stderr, "solo-simulate input explicit beat_rate_permille must be > 0")
		return 1
	}
	if simIn.BeatRatePermille == nil && *musicSupplementPath == "" {
		fmt.Fprintln(stderr, "solo-simulate input missing positive beat_rate_permille (or pass --music-supplement)")
		return 1
	}
	if simIn.CriticalThreshold < 0 {
		fmt.Fprintln(stderr, "solo-simulate input critical_threshold must be >= 0")
		return 1
	}
	if simIn.CardSkills == nil {
		fmt.Fprintln(stderr, "solo-simulate input missing required card_skills")
		return 1
	}
	if len(simIn.LiveBonusSkills) > 0 {
		if err := validateProvidedSkillsList("live_bonus_skills", simIn.LiveBonusSkills); err != nil {
			fmt.Fprintln(stderr, err)
			return 1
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
	var beatRate engine.Integer
	if simIn.BeatRatePermille != nil {
		beatRate = *simIn.BeatRatePermille
	} else {
		q, ok := soloMaster.Quests[*simIn.QuestID]
		if !ok {
			fmt.Fprintln(stderr, "invalid input Quest: missing quest", *simIn.QuestID)
			return 1
		}
		derived, _, err := engine.DerivePrestartBeatRatePermille(q, soloMaster)
		if err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
		beatRate = derived
	}
	cardsTbl, err := loadCardTable(*masterDir)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	cards, err := buildTeamCardsFromAccount(account, *masterDir, *deck, 1, *simIn.CardSkills, soloMaster, cardsTbl)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	cardCandidates := simIn.CardCandidates
	if cardCandidates == ([5]engine.Integer{}) && len(soloMaster.Characters) > 0 {
		cand, err := engine.BuildSoloAudienceCandidates(account, soloMaster, *deck, cardsTbl)
		if err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
		cardCandidates = cand
	}
	var cardAudiences [5]engine.Integer
	hasCardAudiences, err := parseCardAudiences(simIn.CardAudiences, cardAudiences[:])
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	res, err := engine.EvaluateSoloLive(engine.SoloLiveInput{
		QuestID:             *simIn.QuestID,
		LiveType:            1,
		MoodType:            simIn.MoodType,
		TotalAudience:       *simIn.TotalAudience,
		BeatRatePermille:    beatRate,
		CriticalThreshold:   simIn.CriticalThreshold,
		FanEngagePermil:     simIn.FanEngagePermil,
		RNGSeed:             simIn.RNGSeed,
		Cards:               cards,
		CardAudiences:       cardAudiences,
		HasCardAudiences:    hasCardAudiences,
		CardCandidates:      cardCandidates,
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

func runSoloMonteCarlo(args []string, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("solo-monte-carlo", flag.ContinueOnError)
	flags.SetOutput(stderr)
	accountPath := flags.String("account", "", "raw pre-Live User.Get JSON")
	masterDir := flags.String("master-dir", "", "directory of decoded master table JSON files")
	deck := flags.Int64("deck", 0, "deck number from User.Get")
	inputPath := flags.String("input", "", "solo simulate input JSON (decisions must be empty)")
	outputPath := flags.String("output", "", "output JSON path")
	count := flags.Int("count", 500, "number of autonomous Monte Carlo rollouts")
	seedStart := flags.Int64("seed-start", 1, "starting RNG seed")
	musicSupplementPath := flags.String("music-supplement", "", "optional external versioned music beat_rate_permille supplement JSON")
	questCriticalSupplementPath := flags.String("quest-critical-supplement", "", "optional external versioned quest critical_threshold supplement JSON")
	if err := flags.Parse(args); err != nil {
		return 2
	}
	if flags.NArg() != 0 || *accountPath == "" || *masterDir == "" || *deck <= 0 || *inputPath == "" || *count <= 0 {
		fmt.Fprintln(stderr, "--account, --master-dir, --deck, --input, and positive --count are required")
		return 2
	}

	account, err := loadAccountSnapshot(*accountPath)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	rawInput, err := os.ReadFile(*inputPath)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	var simIn soloSimulateInput
	if err := json.Unmarshal(rawInput, &simIn); err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	if len(simIn.Decisions) > 0 {
		fmt.Fprintln(stderr, "solo-monte-carlo requires empty decisions (strictly autonomous forward PRNG)")
		return 1
	}
	if simIn.QuestID == nil || *simIn.QuestID == "" {
		fmt.Fprintln(stderr, "solo-monte-carlo input missing non-empty quest_id")
		return 1
	}
	if simIn.TotalAudience == nil || *simIn.TotalAudience < 0 {
		fmt.Fprintln(stderr, "solo-monte-carlo input missing valid total_audience_amount")
		return 1
	}
	if simIn.BeatRatePermille != nil && *simIn.BeatRatePermille <= 0 {
		fmt.Fprintln(stderr, "solo-monte-carlo input explicit beat_rate_permille must be > 0")
		return 1
	}
	if simIn.BeatRatePermille == nil && *musicSupplementPath == "" {
		fmt.Fprintln(stderr, "solo-monte-carlo input missing positive beat_rate_permille (or pass --music-supplement)")
		return 1
	}
	if simIn.CriticalThreshold < 0 || simIn.CardSkills == nil {
		fmt.Fprintln(stderr, "solo-monte-carlo input invalid critical_threshold or missing card_skills")
		return 1
	}
	if len(simIn.LiveBonusSkills) > 0 {
		if err := validateProvidedSkillsList("live_bonus_skills", simIn.LiveBonusSkills); err != nil {
			fmt.Fprintln(stderr, err)
			return 1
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
	var beatRate engine.Integer
	if simIn.BeatRatePermille != nil {
		beatRate = *simIn.BeatRatePermille
	} else {
		q, ok := soloMaster.Quests[*simIn.QuestID]
		if !ok {
			fmt.Fprintln(stderr, "invalid input Quest: missing quest", *simIn.QuestID)
			return 1
		}
		derived, _, err := engine.DerivePrestartBeatRatePermille(q, soloMaster)
		if err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
		beatRate = derived
	}
	cardsTbl, err := loadCardTable(*masterDir)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	cards, err := buildTeamCardsFromAccount(account, *masterDir, *deck, 1, *simIn.CardSkills, soloMaster, cardsTbl)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	cardCandidates := simIn.CardCandidates
	if cardCandidates == ([5]engine.Integer{}) && len(soloMaster.Characters) > 0 {
		cand, err := engine.BuildSoloAudienceCandidates(account, soloMaster, *deck, cardsTbl)
		if err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
		cardCandidates = cand
	}
	var cardAudiences [5]engine.Integer
	hasCardAudiences, err := parseCardAudiences(simIn.CardAudiences, cardAudiences[:])
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}

	k := *count
	scores := make([]engine.Integer, k)
	clearedFlags := make([]bool, k)
	beatCrits := make([]int, k)
	beatTotals := make([]int, k)
	mainCrits := make([]int, k)
	mainTotals := make([]int, k)
	mainMisses := make([]int, k)
	passiveCrits := make([]int, k)
	passiveTotals := make([]int, k)
	drawHists := make([][101]int64, k)
	var clearScore engine.Integer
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
				baseIn := engine.SoloLiveInput{
					QuestID:             *simIn.QuestID,
					LiveType:            1,
					MoodType:            simIn.MoodType,
					TotalAudience:       *simIn.TotalAudience,
					BeatRatePermille:    beatRate,
					CriticalThreshold:   simIn.CriticalThreshold,
					FanEngagePermil:     simIn.FanEngagePermil,
					RNGSeed:             *seedStart + int64(idx),
					Cards:               cards,
					CardAudiences:       cardAudiences,
					HasCardAudiences:    hasCardAudiences,
					CardCandidates:      cardCandidates,
					LiveBonusSkills:     simIn.LiveBonusSkills,
					Decisions:           nil,
					IncludeDrawSpectrum: false,
				}
				r, runErr := engine.EvaluateSoloLive(baseIn, soloMaster)
				if runErr != nil {
					errOnce.Do(func() { firstErr = runErr })
					return
				}
				if idx == 0 {
					clearScore = r.ClearScore
				}
				scores[idx] = r.TotalScore
				clearedFlags[idx] = r.Cleared
				var bc, bt, mc, mt, mm, pc, pt int
				var dh [101]int64
				recordDraw := func(d engine.Integer) {
					if d >= 950 && d <= 1050 {
						dh[d-950]++
					}
				}
				for _, ch := range r.Charts {
					for _, b := range ch.Beats {
						bt++
						if b.Critical {
							bc++
						}
						recordDraw(b.DrawPermil)
					}
					if ch.MainSkill != nil {
						mt++
						if ch.MainSkill.Critical {
							mc++
						}
						for _, d := range ch.MainSkill.Details {
							recordDraw(d.DrawPermil)
						}
					} else {
						for _, f := range ch.Failures {
							if f.Type == engine.BattleFailureMiss {
								mm++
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
				beatCrits[idx], beatTotals[idx] = bc, bt
				mainCrits[idx], mainTotals[idx], mainMisses[idx] = mc, mt, mm
				passiveCrits[idx], passiveTotals[idx] = pc, pt
				drawHists[idx] = dh
			}
		}()
	}
	wg.Wait()
	if firstErr != nil {
		fmt.Fprintln(stderr, firstErr)
		return 1
	}
	var clearedCount, totBC, totBT, totMC, totMT, totMM, totPC, totPT int
	var totDrawHist [101]int64
	for i := 0; i < k; i++ {
		if clearedFlags[i] {
			clearedCount++
		}
		totBC += beatCrits[i]
		totBT += beatTotals[i]
		totMC += mainCrits[i]
		totMT += mainTotals[i]
		totMM += mainMisses[i]
		totPC += passiveCrits[i]
		totPT += passiveTotals[i]
		for j := 0; j < 101; j++ {
			totDrawHist[j] += drawHists[i][j]
		}
	}
	return writeRuntimeTrace(map[string]any{
		"schema_version": 1,
		"result": map[string]any{
			"quest_id":           *simIn.QuestID,
			"beat_rate_permille": beatRate,
			"clear_score":        clearScore,
			"seed_start":         *seedStart,
			"count":              k,
			"scores":             scores,
			"cleared_count":      clearedCount,
			"beat_crits":         totBC,
			"beat_total":         totBT,
			"main_crits":         totMC,
			"main_total":         totMT,
			"main_misses":        totMM,
			"passive_crits":      totPC,
			"passive_total":      totPT,
			"draw_histogram":     totDrawHist,
		},
	}, *outputPath, stdout, stderr)
}

func loadAccountSnapshot(path string) (engine.AccountSnapshot, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return engine.AccountSnapshot{}, err
	}
	return engine.DecodeAccountSnapshot(raw)
}

func loadCardTable(masterDir string) (map[string]engine.CardDefinition, error) {
	var rawCards []engine.CardDefinition
	raw, err := os.ReadFile(filepath.Join(masterDir, "Card.json"))
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(raw, &rawCards); err != nil {
		return nil, err
	}
	cardsTbl := make(map[string]engine.CardDefinition, len(rawCards))
	for _, c := range rawCards {
		cardsTbl[c.ID] = c
	}
	return cardsTbl, nil
}

func validateProvidedSkillsList(ctx string, skills []engine.ProvidedInitialLiveSkill) error {
	seenIdx := make(map[int32]bool, len(skills))
	for i, sk := range skills {
		if sk.SkillID == "" {
			return fmt.Errorf("%s skill[%d] missing skill_id", ctx, i)
		}
		if sk.SkillLevel < 1 {
			return fmt.Errorf("%s skill[%d] invalid skill_level %d", ctx, i, sk.SkillLevel)
		}
		if sk.Status.SkillIndex < 1 {
			return fmt.Errorf("%s skill[%d] invalid status.skillIndex %d", ctx, i, sk.Status.SkillIndex)
		}
		if seenIdx[sk.Status.SkillIndex] {
			return fmt.Errorf("%s duplicate status.skillIndex %d", ctx, sk.Status.SkillIndex)
		}
		seenIdx[sk.Status.SkillIndex] = true
		if sk.Status.CoolTime < 0 || sk.Status.RemainCount < 0 {
			return fmt.Errorf("%s skill[%d] negative skill status field", ctx, i)
		}
	}
	return nil
}

func bindIndexedCardSkills(raw []soloCardSkillInput, minSlot, maxSlot int32) (map[int32]soloCardSkillInput, error) {
	wantLen := int(maxSlot - minSlot + 1)
	if len(raw) != wantLen {
		return nil, fmt.Errorf("card_skills must contain %d entries covering card_index %d..%d, got %d", wantLen, minSlot, maxSlot, len(raw))
	}
	byIdx := make(map[int32]soloCardSkillInput, wantLen)
	for i, entry := range raw {
		if entry.CardIndex == nil {
			return nil, fmt.Errorf("card_skills[%d] missing required card_index", i)
		}
		idx := *entry.CardIndex
		if idx < minSlot || idx > maxSlot {
			return nil, fmt.Errorf("card_skills[%d] card_index %d out of [%d..%d]", i, idx, minSlot, maxSlot)
		}
		if _, dup := byIdx[idx]; dup {
			return nil, fmt.Errorf("card_skills duplicate card_index %d", idx)
		}
		if entry.RoleType < 0 || entry.RoleType > 3 {
			return nil, fmt.Errorf("card_skills[%d] invalid role_type %d", i, entry.RoleType)
		}
		if entry.Skills == nil {
			return nil, fmt.Errorf("card_skills card_index %d missing required skills list", idx)
		}
		if err := validateProvidedSkillsList(fmt.Sprintf("card_skills[%d]", idx), *entry.Skills); err != nil {
			return nil, err
		}
		byIdx[idx] = entry
	}
	return byIdx, nil
}

func buildTeamCardsFromAccount(account engine.AccountSnapshot, masterDir string, deck int64, liveType int64, skillInputs []soloCardSkillInput, soloMaster engine.SoloMasterTables, cardsTbl map[string]engine.CardDefinition) ([5]engine.SoloCardInput, error) {
	var out [5]engine.SoloCardInput
	bound, err := bindIndexedCardSkills(skillInputs, 1, 5)
	if err != nil {
		return out, err
	}
	attrMaster, err := readMaster(masterDir)
	if err != nil {
		return out, err
	}
	attrs, err := engine.BuildDeckAttributes(account, attrMaster, deck, engine.BuildOptions{LiveType: liveType})
	if err != nil {
		return out, err
	}
	var skills [5][]engine.ProvidedInitialLiveSkill
	var roles [5]engine.Integer
	for slot := 0; slot < 5; slot++ {
		entry := bound[int32(slot+1)]
		skills[slot] = *entry.Skills
		roles[slot] = entry.RoleType
	}
	cards, err := engine.BuildSoloCardInputs(attrs, skills, soloMaster, cardsTbl, roles)
	if err != nil {
		return out, err
	}
	characters := make(map[string]engine.UserCharacter, len(account.Characters))
	hasNormalCharacter := false
	for _, ch := range account.Characters {
		characters[ch.CharacterID] = ch
		if soloMaster.Characters[ch.CharacterID] == 1 {
			hasNormalCharacter = true
		}
	}
	for i := range cards {
		if ch, ok := characters[cards[i].CharacterID]; ok {
			cards[i].LightFans, cards[i].MiddleFans, cards[i].HeavyFans = ch.LightFanAmount, ch.MiddleFanAmount, ch.HeavyFanAmount
		}
	}
	if liveType == 2 && hasNormalCharacter {
		candidates, err := engine.BuildSoloAudienceCandidates(account, soloMaster, deck, cardsTbl)
		if err != nil {
			return out, err
		}
		for i, card := range cards {
			kind := soloMaster.Characters[card.CharacterID]
			// Special characters use the account-wide normal-character average.
			if kind == 3 || kind == 4 || (kind == 1 && characters[card.CharacterID].HasAudienceCandidate()) {
				cards[i].ScoreAudienceCandidate = &candidates[i]
			}
		}
	}
	return cards, nil
}
