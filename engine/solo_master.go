package engine

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// SoloSetting decodes status effect classification lists directly from Setting.json
// without delegating to Setting.UnmarshalJSON.
type SoloSetting struct {
	StatusEffectTypeStrengthList        []Integer `json:"statusEffectTypeStrengthList"`
	StatusEffectTypeWeaknessDownList    []Integer `json:"statusEffectTypeWeaknessDownList"`
	StatusEffectTypeWeaknessOtherList   []Integer `json:"statusEffectTypeWeaknessOtherList"`
	SkillEfficacyTypeWeaknessDownList   []Integer `json:"skillEfficacyTypeWeaknessDownList"`
	SkillEfficacyTypeWeaknessOtherList  []Integer `json:"skillEfficacyTypeWeaknessOtherList"`
	LiveMinimumGuaranteedAudienceAmount Integer   `json:"liveMinimumGuaranteedAudienceAmount"`
	LiveLightFanAmountWeightPermil      Integer   `json:"liveLightFanAmountWeightPermil"`
	LiveMiddleFanAmountWeightPermil     Integer   `json:"liveMiddleFanAmountWeightPermil"`
	LiveHeavyFanAmountWeightPermil      Integer   `json:"liveHeavyFanAmountWeightPermil"`
}

// SoloQuest decodes all Solo Live fields from Quest.json cleanly.
type SoloQuest struct {
	ID                            string  `json:"id"`
	MusicID                       string  `json:"musicId"`
	MusicChartPatternID           string  `json:"musicChartPatternId"`
	MoodType                      Integer `json:"moodType"`
	Position1AttributeType        Integer `json:"position1AttributeType"`
	Position2AttributeType        Integer `json:"position2AttributeType"`
	Position3AttributeType        Integer `json:"position3AttributeType"`
	Position4AttributeType        Integer `json:"position4AttributeType"`
	Position5AttributeType        Integer `json:"position5AttributeType"`
	BeatDanceWeightPermil         Integer `json:"beatDanceWeightPermil"`
	BeatVocalWeightPermil         Integer `json:"beatVocalWeightPermil"`
	BeatVisualWeightPermil        Integer `json:"beatVisualWeightPermil"`
	ActiveSkillWeightPermil       Integer `json:"activeSkillWeightPermil"`
	SpecialSkillWeightPermil      Integer `json:"specialSkillWeightPermil"`
	SkillStaminaWeightPermil      Integer `json:"skillStaminaWeightPermil"`
	StaminaRecoveryWeightPermil   Integer `json:"staminaRecoveryWeightPermil"`
	MaxCapacity                   Integer `json:"maxCapacity"`
	ClearScore                    Integer `json:"clearScore"`
	AudienceAdvantageID           string  `json:"questAudienceAdvantageId"`
	CharacterAdvantageID          string  `json:"questCharacterAdvantageId"`
	MentalThreshold               Integer `json:"mentalThreshold"`
	QuestPressureID               string  `json:"questPressureId"`
	LiveBonusGroupID              string  `json:"liveBonusGroupId"`
}

// LiveBonusGroupRow decodes LiveBonusGroup.json cleanly.
type LiveBonusGroupRow struct {
	GroupID      string   `json:"groupId"`
	LiveBonusIDs []string `json:"liveBonusIds"`
}

// LiveBonusRow decodes LiveBonus.json cleanly.
type LiveBonusRow struct {
	ID               string  `json:"id"`
	LiveAbilityID    string  `json:"liveAbilityId"`
	LiveAbilityLevel Integer `json:"liveAbilityLevel"`
}

// LiveAbilityLevelRow decodes each level entry inside LiveAbility.json.
type LiveAbilityLevelRow struct {
	Level   Integer `json:"level"`
	SkillID string  `json:"skillId"`
	Value   Integer `json:"value"`
	Type    Integer `json:"type"`
}

// LiveAbilityRow decodes LiveAbility.json cleanly.
type LiveAbilityRow struct {
	ID     string                `json:"id"`
	Levels []LiveAbilityLevelRow `json:"levels"`
}

// QuestCharacterAdvantageRow decodes QuestCharacterAdvantage.json.
type QuestCharacterAdvantageRow struct {
	ID               string   `json:"id"`
	CharacterGroupID string   `json:"characterGroupId"`
	CharacterIDs     []string `json:"characterIds"`
	AdvantagePermil  Integer  `json:"advantagePermil"`
}

// SoloMasterTables holds all MasterDB definitions required for general Solo Live
// state transitions and scoring, driven exclusively by Master data.
type SoloMasterTables struct {
	Setting         SoloSetting
	Quests          map[string]SoloQuest
	QuestPressures  map[string]Integer
	CharacterAdv    map[string]QuestCharacterAdvantageRow
	Musics          map[string]skillScoreMusic
	MusicCharts     map[string][]TransitionMusicChart
	ComboAdvantages []skillScoreAdvantage
	AudienceAdv     []skillScoreAdvantage
	Skills          map[string]TransitionSkill
	Efficacies      map[string]openingEfficacy
	Targets         map[string]openingTarget
	Triggers        map[string]PlainSkillDetailTrigger
	Characters      map[string]Integer
	CharacterGroups map[string]map[string]bool
	LiveBonusGroups map[string][]string
	LiveBonuses     map[string]LiveBonusRow
	LiveAbilities   map[string]LiveAbilityRow
	StrengthSt              map[int32]bool
	WeaknessDownSt          map[int32]bool
	WeaknessOtherSt         map[int32]bool
	WeaknessSt              map[int32]bool
	WeaknessEff             map[int32]bool
	MusicBeatRateOverrides  map[string]Integer
	MusicBeatRateUnverified map[string]string
	QuestCriticalThresholds map[string]Integer
}

type rawSoloQuestPressure struct {
	ID           string  `json:"id"`
	WeightPermil Integer `json:"weightPermil"`
}

// LoadSoloMasterTables reads the MasterDB JSON directory for the general Solo simulator.
func LoadSoloMasterTables(masterDir string) (SoloMasterTables, error) {
	var out SoloMasterTables
	var settings []SoloSetting
	if err := readSoloJSON(filepath.Join(masterDir, "Setting.json"), &settings); err != nil {
		return out, err
	}
	if len(settings) == 0 {
		return out, invalid("Setting", "empty Setting.json")
	}
	out.Setting = settings[0]
	out.StrengthSt = make(map[int32]bool, len(out.Setting.StatusEffectTypeStrengthList))
	for _, v := range out.Setting.StatusEffectTypeStrengthList {
		out.StrengthSt[int32(v)] = true
	}
	out.WeaknessDownSt = make(map[int32]bool, len(out.Setting.StatusEffectTypeWeaknessDownList))
	out.WeaknessSt = make(map[int32]bool, len(out.Setting.StatusEffectTypeWeaknessDownList)+len(out.Setting.StatusEffectTypeWeaknessOtherList))
	for _, v := range out.Setting.StatusEffectTypeWeaknessDownList {
		out.WeaknessDownSt[int32(v)] = true
		out.WeaknessSt[int32(v)] = true
	}
	out.WeaknessOtherSt = make(map[int32]bool, len(out.Setting.StatusEffectTypeWeaknessOtherList))
	for _, v := range out.Setting.StatusEffectTypeWeaknessOtherList {
		out.WeaknessOtherSt[int32(v)] = true
		out.WeaknessSt[int32(v)] = true
	}
	out.WeaknessEff = make(map[int32]bool, len(out.Setting.SkillEfficacyTypeWeaknessDownList)+len(out.Setting.SkillEfficacyTypeWeaknessOtherList))
	for _, v := range out.Setting.SkillEfficacyTypeWeaknessDownList {
		out.WeaknessEff[int32(v)] = true
	}
	for _, v := range out.Setting.SkillEfficacyTypeWeaknessOtherList {
		out.WeaknessEff[int32(v)] = true
	}

	var quests []SoloQuest
	if err := readSoloJSON(filepath.Join(masterDir, "Quest.json"), &quests); err != nil {
		return out, err
	}
	out.Quests = make(map[string]SoloQuest, len(quests))
	for _, q := range quests {
		out.Quests[q.ID] = q
	}

	var pressures []rawSoloQuestPressure
	if err := readSoloJSON(filepath.Join(masterDir, "QuestPressure.json"), &pressures); err != nil {
		return out, err
	}
	out.QuestPressures = make(map[string]Integer, len(pressures))
	for _, p := range pressures {
		out.QuestPressures[p.ID] = p.WeightPermil
	}

	var musics []skillScoreMusic
	if err := readSoloJSON(filepath.Join(masterDir, "Music.json"), &musics); err != nil {
		return out, err
	}
	out.Musics = make(map[string]skillScoreMusic, len(musics))
	for _, m := range musics {
		out.Musics[m.ID] = m
	}

	var charts []TransitionMusicChart
	if err := readSoloJSON(filepath.Join(masterDir, "MusicChartPattern.json"), &charts); err != nil {
		return out, err
	}
	out.MusicCharts = make(map[string][]TransitionMusicChart)
	for _, row := range charts {
		out.MusicCharts[row.ID] = append(out.MusicCharts[row.ID], row)
	}

	if err := readSoloJSON(filepath.Join(masterDir, "ComboAdvantage.json"), &out.ComboAdvantages); err != nil {
		return out, err
	}
	if err := readSoloJSON(filepath.Join(masterDir, "QuestAudienceAdvantage.json"), &out.AudienceAdv); err != nil {
		return out, err
	}

	var skills []TransitionSkill
	if err := readSoloJSON(filepath.Join(masterDir, "Skill.json"), &skills); err != nil {
		return out, err
	}
	out.Skills = make(map[string]TransitionSkill, len(skills))
	for _, s := range skills {
		out.Skills[s.ID] = s
	}

	var effs []openingEfficacy
	if err := readSoloJSON(filepath.Join(masterDir, "SkillEfficacy.json"), &effs); err != nil {
		return out, err
	}
	out.Efficacies = make(map[string]openingEfficacy, len(effs))
	for _, e := range effs {
		out.Efficacies[e.ID] = e
	}

	var targets []openingTarget
	if err := readSoloJSON(filepath.Join(masterDir, "SkillTarget.json"), &targets); err != nil {
		return out, err
	}
	out.Targets = make(map[string]openingTarget, len(targets))
	for _, t := range targets {
		out.Targets[t.ID] = t
	}

	var triggers []PlainSkillDetailTrigger
	if err := readSoloJSON(filepath.Join(masterDir, "SkillTrigger.json"), &triggers); err != nil {
		return out, err
	}
	out.Triggers = make(map[string]PlainSkillDetailTrigger, len(triggers))
	for _, tr := range triggers {
		out.Triggers[tr.ID] = tr
	}

	var charGroups []struct {
		ID       string `json:"id"`
		Mappings []struct {
			CharacterID string `json:"characterId"`
		} `json:"mappings"`
	}
	cgPath := filepath.Join(masterDir, "CharacterGroup.json")
	if _, err := os.Stat(cgPath); err == nil {
		if err := readSoloJSON(cgPath, &charGroups); err != nil {
			return out, err
		}
		out.CharacterGroups = make(map[string]map[string]bool, len(charGroups))
		for _, g := range charGroups {
			m := make(map[string]bool, len(g.Mappings))
			for _, mp := range g.Mappings {
				if mp.CharacterID != "" {
					m[mp.CharacterID] = true
				}
			}
			out.CharacterGroups[g.ID] = m
		}
	}

	var lbg []LiveBonusGroupRow
	if ok, err := readOptionalSoloJSON(filepath.Join(masterDir, "LiveBonusGroup.json"), &lbg); err != nil {
		return out, err
	} else if ok {
		out.LiveBonusGroups = make(map[string][]string, len(lbg))
		for _, g := range lbg {
			out.LiveBonusGroups[g.GroupID] = g.LiveBonusIDs
		}
	}
	var lb []LiveBonusRow
	if ok, err := readOptionalSoloJSON(filepath.Join(masterDir, "LiveBonus.json"), &lb); err != nil {
		return out, err
	} else if ok {
		out.LiveBonuses = make(map[string]LiveBonusRow, len(lb))
		for _, r := range lb {
			out.LiveBonuses[r.ID] = r
		}
	}
	var la []LiveAbilityRow
	if ok, err := readOptionalSoloJSON(filepath.Join(masterDir, "LiveAbility.json"), &la); err != nil {
		return out, err
	} else if ok {
		out.LiveAbilities = make(map[string]LiveAbilityRow, len(la))
		for _, r := range la {
			out.LiveAbilities[r.ID] = r
		}
	}
	var cadv []QuestCharacterAdvantageRow
	if ok, err := readOptionalSoloJSON(filepath.Join(masterDir, "QuestCharacterAdvantage.json"), &cadv); err != nil {
		return out, err
	} else if ok {
		out.CharacterAdv = make(map[string]QuestCharacterAdvantageRow, len(cadv))
		for _, r := range cadv {
			out.CharacterAdv[r.ID] = r
		}
	}
	var chars []struct {
		ID   string  `json:"id"`
		Type Integer `json:"type"`
	}
	if ok, err := readOptionalSoloJSON(filepath.Join(masterDir, "Character.json"), &chars); err != nil {
		return out, err
	} else if ok {
		out.Characters = make(map[string]Integer, len(chars))
		for _, ch := range chars {
			out.Characters[ch.ID] = ch.Type
		}
	}

	return out, nil
}

func readOptionalSoloJSON(path string, dst any) (bool, error) {
	if _, err := os.Stat(path); err != nil {
		if os.IsNotExist(err) {
			return false, nil
		}
		return false, err
	}
	return true, readSoloJSON(path, dst)
}

type rawMusicBeatRateSupplement struct {
	LegacyOverrides        map[string]json.RawMessage `json:"legacy_overrides"`
	UnverifiedLegacyMusics map[string]string          `json:"unverified_legacy_musics"`
}

// LoadMusicBeatRateSupplement loads an external versioned Music beat_rate_permille supplement JSON
// into SoloMasterTables without hardcoding any musicId in Go code.
func LoadMusicBeatRateSupplement(path string, dst *SoloMasterTables) error {
	var raw rawMusicBeatRateSupplement
	if err := readSoloJSON(path, &raw); err != nil {
		return err
	}
	if len(raw.LegacyOverrides) == 0 {
		return invalid("MusicSupplement", "music supplement contains no legacy_overrides")
	}
	overrides := make(map[string]Integer, len(raw.LegacyOverrides))
	for mid, blob := range raw.LegacyOverrides {
		if strings.TrimSpace(mid) == "" {
			return invalid("MusicSupplement", "empty musicId key in legacy_overrides")
		}
		var obj struct {
			BeatRatePermille *Integer `json:"beat_rate_permille"`
		}
		var br Integer
		if err := json.Unmarshal(blob, &obj); err == nil && obj.BeatRatePermille != nil {
			br = *obj.BeatRatePermille
		} else {
			if err2 := json.Unmarshal(blob, &br); err2 != nil {
				return invalid("MusicSupplement", "invalid beat_rate_permille entry for "+mid)
			}
		}
		if br <= 0 {
			return invalid("MusicSupplement", "non-positive beat_rate_permille override for "+mid)
		}
		overrides[mid] = br
	}
	unverified := make(map[string]string, len(raw.UnverifiedLegacyMusics))
	for mid, reason := range raw.UnverifiedLegacyMusics {
		if strings.TrimSpace(mid) != "" {
			unverified[mid] = reason
		}
	}
	dst.MusicBeatRateOverrides = overrides
	dst.MusicBeatRateUnverified = unverified
	return nil
}

type rawQuestCriticalSupplement struct {
	QuestOverrides map[string]Integer `json:"quest_overrides"`
}

// LoadQuestCriticalThresholdSupplement loads an external versioned Quest T_crit supplement JSON
// into SoloMasterTables without hardcoding any quest or tower IDs in Go code.
func LoadQuestCriticalThresholdSupplement(path string, dst *SoloMasterTables) error {
	var raw rawQuestCriticalSupplement
	if err := readSoloJSON(path, &raw); err != nil {
		return err
	}
	overrides := make(map[string]Integer, len(raw.QuestOverrides))
	for qid, thr := range raw.QuestOverrides {
		if strings.TrimSpace(qid) == "" {
			return invalid("QuestCriticalSupplement", "empty questId key in quest_overrides")
		}
		if thr <= 0 {
			return invalid("QuestCriticalSupplement", "non-positive critical_threshold override for "+qid)
		}
		overrides[qid] = thr
	}
	dst.QuestCriticalThresholds = overrides
	return nil
}

// DerivePrestartBeatRatePermille derives the server-side Music beat_rate_permille strictly from
// pre-start MasterDB (MusicChartPattern -001 beat count + optional external legacy supplement).
// Returns (beatRatePermille, sourceTag, error) where sourceTag is "legacy_override" or "formula".
func DerivePrestartBeatRatePermille(quest SoloQuest, master SoloMasterTables) (Integer, string, error) {
	if quest.MusicID == "" {
		return 0, "", invalid("Quest", "quest "+quest.ID+" missing musicId for beat_rate_permille derivation")
	}
	if br, ok := master.MusicBeatRateOverrides[quest.MusicID]; ok {
		if br <= 0 {
			return 0, "", invalid("MusicSupplement", "non-positive beat_rate_permille override for "+quest.MusicID)
		}
		return br, "legacy_override", nil
	}
	if reason, unv := master.MusicBeatRateUnverified[quest.MusicID]; unv {
		return 0, "", unsupported("Music", "unverified pre-Mar-2023 beat_rate_permille for "+quest.MusicID+": "+reason)
	}
	pat := ""
	if strings.HasSuffix(quest.MusicChartPatternID, "-001") && len(master.MusicCharts[quest.MusicChartPatternID]) > 0 {
		pat = quest.MusicChartPatternID
	}
	if pat == "" {
		// Look up canonical -001 pattern across MasterDB quests sharing the same MusicID (zero ID prefix hardcoding).
		for _, q := range master.Quests {
			if q.MusicID == quest.MusicID && strings.HasSuffix(q.MusicChartPatternID, "-001") && len(master.MusicCharts[q.MusicChartPatternID]) > 0 {
				if pat == "" || q.MusicChartPatternID < pat {
					pat = q.MusicChartPatternID
				}
			}
		}
	}
	if pat == "" && strings.HasSuffix(quest.MusicChartPatternID, "-002") {
		alt := strings.TrimSuffix(quest.MusicChartPatternID, "-002") + "-001"
		if len(master.MusicCharts[alt]) > 0 {
			pat = alt
		}
	}
	if pat == "" && len(master.MusicCharts[quest.MusicChartPatternID]) > 0 {
		pat = quest.MusicChartPatternID
	}
	if pat == "" {
		return 0, "", invalid("MusicChartPattern", "missing chart pattern for beat_rate_permille derivation on quest "+quest.ID)
	}
	var t1 Integer
	for _, row := range master.MusicCharts[pat] {
		if row.Type == 1 {
			t1++
		}
	}
	if t1 <= 0 {
		return 0, "", invalid("MusicChartPattern", "no type-1 beats in "+pat+" for beat_rate_permille derivation")
	}
	br := (16000 + t1 + 1) / (2 * (t1 + 1))
	return br, "formula", nil
}

// ResolveLiveBonusSkills resolves active passive skills configured by a Quest's liveBonusGroupId.
func ResolveLiveBonusSkills(groupID string, master SoloMasterTables) ([]ProvidedInitialLiveSkill, error) {
	if groupID == "" {
		return nil, nil
	}
	ids, ok := master.LiveBonusGroups[groupID]
	if !ok {
		return nil, invalid("LiveBonusGroup", "missing LiveBonusGroup "+groupID)
	}
	out := make([]ProvidedInitialLiveSkill, 0, len(ids))
	for i, lbid := range ids {
		lb, ok := master.LiveBonuses[lbid]
		if !ok {
			return nil, invalid("LiveBonus", "missing LiveBonus "+lbid)
		}
		la, ok := master.LiveAbilities[lb.LiveAbilityID]
		if !ok {
			return nil, invalid("LiveAbility", "missing LiveAbility "+lb.LiveAbilityID)
		}
		var lvlRow *LiveAbilityLevelRow
		for j := range la.Levels {
			if la.Levels[j].Level == lb.LiveAbilityLevel {
				lvlRow = &la.Levels[j]
				break
			}
		}
		if lvlRow == nil {
			return nil, invalid("LiveAbility", "missing LiveAbility level for "+lb.LiveAbilityID)
		}
		if (lvlRow.Type != 0 && lvlRow.Type != 13) || lvlRow.SkillID == "" {
			return nil, unsupported("LiveBonus", "unsupported non-skill LiveAbility "+lb.LiveAbilityID)
		}
		sk, ok := master.Skills[lvlRow.SkillID]
		if !ok {
			return nil, invalid("Skill", "missing LiveBonus skill "+lvlRow.SkillID)
		}
		var skLvl *TransitionSkillLevel
		for j := range sk.Levels {
			if sk.Levels[j].Level == lb.LiveAbilityLevel {
				skLvl = &sk.Levels[j]
				break
			}
		}
		if skLvl == nil {
			return nil, invalid("SkillLevel", "missing LiveBonus SkillLevel for "+lvlRow.SkillID)
		}
		out = append(out, ProvidedInitialLiveSkill{
			SkillID:    lvlRow.SkillID,
			SkillLevel: lb.LiveAbilityLevel,
			Status: OpeningSkillStatus{
				SkillIndex:  int32(3001 + i),
				RemainCount: skLvl.LimitCount,
			},
		})
	}
	return out, nil
}

// BuildSoloAudienceCandidates computes opening per-slot audience candidates for a 5-card Solo deck.
func BuildSoloAudienceCandidates(account AccountSnapshot, master SoloMasterTables, deckNumber int64, cardsTbl map[string]CardDefinition) ([5]Integer, error) {
	var out [5]Integer
	if len(master.Characters) == 0 {
		return out, invalid("Character", "Character master table is required")
	}
	deckCards := make(map[Integer]string, 5)
	for _, dp := range account.DeckPositions {
		if int64(dp.Number) == deckNumber {
			deckCards[dp.Position] = dp.CardID
		}
	}
	charByID := make(map[string]UserCharacter, len(account.Characters))
	var sumLight, sumMid, sumHeavy, normalCount int64
	for _, uc := range account.Characters {
		charByID[uc.CharacterID] = uc
		if master.Characters[uc.CharacterID] == 1 {
			normalCount++
			sumLight += int64(uc.LightFanAmount)
			sumMid += int64(uc.MiddleFanAmount)
			sumHeavy += int64(uc.HeavyFanAmount)
		}
	}
	if normalCount == 0 {
		return out, invalid("UserCharacter", "no normal characters in AccountSnapshot")
	}
	avgCand, err := ComputeAudienceCandidate(
		sumLight/normalCount, sumMid/normalCount, sumHeavy/normalCount,
		int64(master.Setting.LiveLightFanAmountWeightPermil),
		int64(master.Setting.LiveMiddleFanAmountWeightPermil),
		int64(master.Setting.LiveHeavyFanAmountWeightPermil),
		int64(master.Setting.LiveMinimumGuaranteedAudienceAmount),
	)
	if err != nil {
		return out, err
	}
	for pos := int64(1); pos <= 5; pos++ {
		cardID, ok := deckCards[Integer(pos)]
		if !ok {
			return out, invalid("DeckPosition", "missing position for deck")
		}
		meta, ok := cardsTbl[cardID]
		if !ok {
			return out, invalid("Card", "unknown deck cardId "+cardID)
		}
		if master.Characters[meta.CharacterID] == 1 {
			uc, ok := charByID[meta.CharacterID]
			if !ok {
				return out, invalid("UserCharacter", "missing character "+meta.CharacterID)
			}
			out[pos-1] = uc.AudienceCandidateAmount
		} else {
			out[pos-1] = Integer(avgCand)
		}
	}
	return out, nil
}

func readSoloJSON(path string, dst any) error {
	raw, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	return json.Unmarshal(raw, dst)
}

type soloEffectCategory int

const (
	soloCatScore soloEffectCategory = iota + 1
	soloCatStatus
	soloCatFixedRecovery
	soloCatRatioRecovery
	soloCatWeaknessRecovery
	soloCatWeaknessInversion
	soloCatExtendDuration
	soloCatIncreaseGrade
	soloCatCooldownReduce
	soloCatCooldownIncrease
	soloCatPassiveCooldownReset
	soloCatLiveBonusCooldownReduce
	soloCatMigrateBeforeActive
	soloCatMigrateBeforeSpecial
	soloCatTransferStatus
	soloCatTransferAllStrength
	soloCatStatusChange
	soloCatStaminaConsume
	soloCatEraseStatus
	soloCatEraseAllStrength
	soloCatDecreaseGrade
	soloCatOpponentNoop
)

type soloStatusMechanism struct {
	statusType        int32
	unit1             Integer
	defaultMax        Integer
	defaultLimitBreak Integer
	ampTarget         int32 // For amplifiers: ordinary status type boosted additively
	capTarget         int32 // For limit_break: ordinary status type unlocked to LimitBreakMaxGrade
}

var soloStatusMechanisms = map[Integer]soloStatusMechanism{
	11:  {statusType: 9, unit1: 50, defaultMax: 20, defaultLimitBreak: 30},
	12:  {statusType: 10, unit1: 0},
	13:  {statusType: 1, unit1: 50, defaultMax: 20, defaultLimitBreak: 30},
	14:  {statusType: 2, unit1: 50, defaultMax: 20, defaultLimitBreak: 30},
	15:  {statusType: 3, unit1: 50, defaultMax: 20, defaultLimitBreak: 30},
	16:  {statusType: 4, unit1: 25, defaultMax: 20, defaultLimitBreak: 30},
	17:  {statusType: 5, unit1: 100, defaultMax: 20, defaultLimitBreak: 21},
	18:  {statusType: 6, unit1: 50, defaultMax: 20, defaultLimitBreak: 30},
	19:  {statusType: 7, unit1: 50, defaultMax: 20, defaultLimitBreak: 0},
	20:  {statusType: 8, unit1: 50, defaultMax: 20, defaultLimitBreak: 30},
	21:  {statusType: 11, unit1: 50, defaultMax: 10, defaultLimitBreak: 20},
	28:  {statusType: 1006, unit1: 50, defaultMax: 20},
	29:  {statusType: 1004, unit1: 0},
	30:  {statusType: 1001, unit1: 50, defaultMax: 20},
	31:  {statusType: 1002, unit1: 50, defaultMax: 20},
	32:  {statusType: 1003, unit1: 50, defaultMax: 20},
	33:  {statusType: 1005, unit1: 50, defaultMax: 20},
	34:  {statusType: 12, unit1: 30, defaultMax: 20, defaultLimitBreak: 30},
	37:  {statusType: 13, unit1: 50, defaultMax: 10, defaultLimitBreak: 20},
	38:  {statusType: 14, unit1: 50, defaultMax: 10, defaultLimitBreak: 20},
	40:  {statusType: 15, unit1: 100, defaultMax: 10},
	41:  {statusType: 16, unit1: 100, defaultMax: 20, defaultLimitBreak: 30},
	42:  {statusType: 17, unit1: 100, defaultMax: 20, defaultLimitBreak: 30},
	56:  {statusType: 18, unit1: 75, defaultMax: 20, defaultLimitBreak: 30},
	57:  {statusType: 19, unit1: 75, defaultMax: 20, defaultLimitBreak: 30},
	58:  {statusType: 20, unit1: 75, defaultMax: 20, defaultLimitBreak: 30},
	109: {statusType: 57, unit1: 150, defaultMax: 20},
	59:  {statusType: 21, unit1: 400, defaultMax: 30},
	60:  {statusType: 22, unit1: 150, defaultMax: 30},
	61:  {statusType: 23, unit1: 100, defaultMax: 30},
	62:  {statusType: 24, unit1: 15, defaultMax: 20, defaultLimitBreak: 30},
	63:  {statusType: 1007, unit1: 15, defaultMax: 20},
	64:  {statusType: 25, unit1: 0},
	71:  {statusType: 1008, unit1: 50, defaultMax: 20},
	74:  {statusType: 1009, unit1: 0},
	75:  {statusType: 26, unit1: 0},
	76:  {statusType: 27, unit1: 50, capTarget: 1},
	77:  {statusType: 28, unit1: 50, capTarget: 2},
	78:  {statusType: 29, unit1: 50, capTarget: 3},
	79:  {statusType: 30, unit1: 50, capTarget: 5},
	80:  {statusType: 31, unit1: 50, capTarget: 6},
	81:  {statusType: 32, unit1: 50, capTarget: 8},
	82:  {statusType: 33, unit1: 100, capTarget: 11},
	84:  {statusType: 35, unit1: 100, capTarget: 13},
	85:  {statusType: 36, unit1: 100, capTarget: 14},
	86:  {statusType: 37, unit1: 50, capTarget: 16},
	88:  {statusType: 39, unit1: 50, capTarget: 18},
	89:  {statusType: 40, unit1: 50, capTarget: 19},
	90:  {statusType: 41, unit1: 50, capTarget: 20},
	92:  {statusType: 43, unit1: 50, capTarget: 4},
	93:  {statusType: 44, unit1: 25, ampTarget: 4},
	94:  {statusType: 45, unit1: 25, ampTarget: 1},
	95:  {statusType: 46, unit1: 25, ampTarget: 2},
	96:  {statusType: 47, unit1: 25, ampTarget: 3},
	97:  {statusType: 48, unit1: 50, ampTarget: 5},
	98:  {statusType: 49, unit1: 25, ampTarget: 6},
	99:  {statusType: 50, unit1: 25, ampTarget: 8},
	100: {statusType: 51, unit1: 25, ampTarget: 11},
	101: {statusType: 52, unit1: 15, ampTarget: 12},
	102: {statusType: 53, unit1: 25, ampTarget: 13},
	103: {statusType: 54, unit1: 50, ampTarget: 17},
	104: {statusType: 55, unit1: 25, ampTarget: 1006},
	105: {statusType: 1010, unit1: 25, ampTarget: 1001},
	108: {statusType: 56, unit1: 1000, defaultMax: 1},
	110: {statusType: 58, unit1: 25, ampTarget: 14},
	113: {statusType: 59, unit1: 0},
}

// soloStatusTokens maps MasterDB status tokens used in SkillEfficacy/SkillTarget/SkillTrigger IDs to wire status types.
var soloStatusTokens = map[string]int32{
	"dance_up":                     1,
	"vocal_up":                     2,
	"vocal":                        2,
	"vocal-up":                     2,
	"visual_up":                    3,
	"score_up":                     4,
	"beat_score_up":                5,
	"active_skill_score_up":        6,
	"skill_score_up":               6,
	"critical_rate_up":             7,
	"critical_bonus_permil_up":     8,
	"stamina_consumption_reduction": 9,
	"combo_continuation":           10,
	"audience_amount_increase":     11,
	"special_skill_score_up":       12,
	"skill_success_rate_up":        13,
	"tension_up":                   14,
	"weakness_effect_prevention":   15,
	"weakness_effect_reflection":   56,
	"combo_score_up":               16,
	"passive_skill_score_up":       17,
	"vocal_boost":                  18,
	"dance_boost":                  19,
	"visual_boost":                 20,
	"beat_boost":                   57,
	"dance_down":                   1001,
	"vocal_down":                   1002,
	"visual_down":                  1003,
	"skill_impossible":             1004,
	"stamina_consumption_increase": 1005,
	"audience_amount_reduction":    1006,
}

type soloParsedEfficacy struct {
	efficacy        openingEfficacy
	category        soloEffectCategory
	target          openingTarget
	hasTarget       bool
	ratePermille    Integer
	altRatePermille Integer
	altTriggerID    string
	amount          Integer
	duration        int32
	mech            soloStatusMechanism
	fromStatus      int32
	toStatus        int32
	statusToken     string
	charGroupToken  string
}

func parseSoloEfficacy(e openingEfficacy, master SoloMasterTables) (soloParsedEfficacy, error) {
	return parseEfficacyForLive(e, master, false)
}

func parseBattleEfficacy(e openingEfficacy, master SoloMasterTables) (soloParsedEfficacy, error) {
	return parseEfficacyForLive(e, master, true)
}

func parseEfficacyForLive(e openingEfficacy, master SoloMasterTables, isBattle bool) (soloParsedEfficacy, error) {
	p, err := parseEfficacyCore(e, master)
	if err != nil {
		return p, err
	}
	// Validate efficacy type and parameters BEFORE converting opponent-targeted
	// details to Solo no-op so unknown/malformed rules fail closed in both modes.
	if !isBattle && p.hasTarget && p.target.IsOpponent {
		p.category = soloCatOpponentNoop
	}
	return p, nil
}

func parseEfficacyCore(e openingEfficacy, master SoloMasterTables) (soloParsedEfficacy, error) {
	p := soloParsedEfficacy{efficacy: e}
	if e.SkillTargetID != "" {
		t, ok := master.Targets[e.SkillTargetID]
		if !ok {
			return p, invalid("SkillTarget", "missing SkillTarget "+e.SkillTargetID)
		}
		if err := validateSoloTarget(t); err != nil {
			return p, err
		}
		p.target = t
		p.hasTarget = true
	}

	switch e.Type {
	case 1, 4, 5, 6, 7, 8, 9, 39, 43, 54, 55, 67:
		p.category = soloCatScore
		p.ratePermille = parseTrailingIntToken(e.ID, e.Type)
		if p.ratePermille <= 0 {
			p.ratePermille = parseScoreRateFromEfficacyID(e.ID)
		}
		if p.ratePermille <= 0 {
			return p, invalid("SkillEfficacy", "missing positive score rate in "+e.ID)
		}
		return p, nil
	case 10:
		p.category = soloCatScore
		r1, trID, r2 := parseScoreByTriggerID(e.ID)
		if r1 <= 0 || r2 <= 0 || trID == "" {
			return p, invalid("SkillEfficacy", "malformed trigger score efficacy "+e.ID)
		}
		tr, ok := master.Triggers[trID]
		if !ok {
			return p, invalid("SkillTrigger", "missing score_get_by_trigger target "+trID)
		}
		if err := validateSoloTrigger(tr, master); err != nil {
			return p, err
		}
		p.ratePermille, p.altTriggerID, p.altRatePermille = r1, trID, r2
		return p, nil
	case 36:
		p.category = soloCatScore
		tok, rate := parseScoreByStatusGradeID(e.ID)
		st := soloStatusTokens[tok]
		if tok == "" || st == 0 || rate <= 0 {
			return p, invalid("SkillEfficacy", "malformed status grade score efficacy "+e.ID)
		}
		p.statusToken, p.ratePermille = tok, rate
		p.fromStatus = st
		return p, nil
	case 68:
		p.category = soloCatScore
		grp, rate := parseScoreByCharacterCountID(e.ID)
		if grp == "" || rate <= 0 {
			return p, invalid("SkillEfficacy", "malformed character count score efficacy "+e.ID)
		}
		if len(master.CharacterGroups[grp]) == 0 {
			return p, invalid("CharacterGroup", "missing or empty CharacterGroup "+grp)
		}
		p.charGroupToken, p.ratePermille = grp, rate
		return p, nil
	case 70:
		p.category = soloCatScore
		if !p.hasTarget {
			return p, invalid("SkillTarget", "score_ratio requires non-empty SkillTargetID "+e.ID)
		}
		p.ratePermille = parseScoreRatioID(e.ID)
		if p.ratePermille <= 0 {
			return p, invalid("SkillEfficacy", "malformed score_ratio efficacy "+e.ID)
		}
		return p, nil
	case 23:
		if !p.hasTarget {
			return p, invalid("SkillTarget", "fixed stamina recovery requires SkillTargetID "+e.ID)
		}
		p.category = soloCatFixedRecovery
		p.amount = parseRecoveryAmountFromDescription(e.Description)
		if p.amount <= 0 {
			p.amount = parseRecoveryAmountID(e.ID, "ef-fix_stamina_recovery-")
		}
		if p.amount <= 0 {
			return p, invalid("SkillEfficacy", "missing recovery amount in "+e.ID)
		}
		return p, nil
	case 35:
		if !p.hasTarget {
			return p, invalid("SkillTarget", "ratio stamina recovery requires SkillTargetID "+e.ID)
		}
		p.category = soloCatRatioRecovery
		p.ratePermille = parseRecoveryAmountID(e.ID, "ef-target_stamina_recovery-")
		if p.ratePermille <= 0 {
			return p, invalid("SkillEfficacy", "missing recovery rate in "+e.ID)
		}
		return p, nil
	case 24:
		if !p.hasTarget {
			return p, invalid("SkillTarget", "weakness recovery requires SkillTargetID "+e.ID)
		}
		p.category = soloCatWeaknessRecovery
		return p, nil
	case 44:
		if !p.hasTarget {
			return p, invalid("SkillTarget", "weakness inversion requires SkillTargetID "+e.ID)
		}
		p.category = soloCatWeaknessInversion
		return p, nil
	case 25:
		if !p.hasTarget {
			return p, invalid("SkillTarget", "extend duration requires SkillTargetID "+e.ID)
		}
		p.category = soloCatExtendDuration
		p.amount = parseInteractionIntID(e.ID, "ef-strength_effect_count_increase-")
		if p.amount <= 0 {
			return p, invalid("SkillEfficacy", "missing positive amount in "+e.ID)
		}
		return p, nil
	case 26:
		if !p.hasTarget {
			return p, invalid("SkillTarget", "increase grade requires SkillTargetID "+e.ID)
		}
		p.category = soloCatIncreaseGrade
		p.amount = parseInteractionIntID(e.ID, "ef-strength_effect_value_increase-")
		if p.amount <= 0 {
			return p, invalid("SkillEfficacy", "missing positive amount in "+e.ID)
		}
		return p, nil
	case 27:
		if !p.hasTarget {
			return p, invalid("SkillTarget", "cooldown reduction requires SkillTargetID "+e.ID)
		}
		p.category = soloCatCooldownReduce
		p.amount = parseInteractionIntID(e.ID, "ef-cool_time_reduction-")
		if p.amount <= 0 {
			return p, invalid("SkillEfficacy", "missing positive amount in "+e.ID)
		}
		return p, nil
	case 50:
		if !p.hasTarget {
			return p, invalid("SkillTarget", "cooldown increase requires SkillTargetID "+e.ID)
		}
		p.category = soloCatCooldownIncrease
		p.amount = parseInteractionIntID(e.ID, "ef-cool_time_increase-")
		if p.amount <= 0 {
			return p, invalid("SkillEfficacy", "missing positive amount in "+e.ID)
		}
		return p, nil
	case 73:
		if !p.hasTarget {
			return p, invalid("SkillTarget", "passive cooldown reset requires SkillTargetID "+e.ID)
		}
		p.category = soloCatPassiveCooldownReset
		return p, nil
	case 53:
		p.category = soloCatLiveBonusCooldownReduce
		p.amount = parseInteractionIntID(e.ID, "ef-live_ability_cool_time_reduction-")
		if p.amount <= 0 {
			return p, invalid("SkillEfficacy", "missing positive amount in "+e.ID)
		}
		return p, nil
	case 45:
		if !p.hasTarget {
			return p, invalid("SkillTarget", "migrate_before_active requires SkillTargetID "+e.ID)
		}
		p.category = soloCatMigrateBeforeActive
		return p, nil
	case 46:
		if !p.hasTarget {
			return p, invalid("SkillTarget", "migrate_before_special requires SkillTargetID "+e.ID)
		}
		p.category = soloCatMigrateBeforeSpecial
		return p, nil
	case 52:
		if !p.hasTarget {
			return p, invalid("SkillTarget", "strength transfer requires SkillTargetID "+e.ID)
		}
		p.category = soloCatTransferStatus
		tok := parseTokenBeforeTarget(e.ID, "ef-strength_effect_assignment-")
		p.statusToken = tok
		p.fromStatus = soloStatusTokens[tok]
		if p.fromStatus == 0 {
			return p, invalid("SkillEfficacy", "unknown transfer status token in "+e.ID)
		}
		return p, nil
	case 66:
		if !p.hasTarget {
			return p, invalid("SkillTarget", "transfer_all_strength requires SkillTargetID "+e.ID)
		}
		p.category = soloCatTransferAllStrength
		return p, nil
	case 72:
		if !p.hasTarget {
			return p, invalid("SkillTarget", "status_effect_change requires SkillTargetID "+e.ID)
		}
		p.category = soloCatStatusChange
		fromTok, toTok := parseStatusChangeTokens(e.ID, e.SkillTargetID)
		p.fromStatus = soloStatusTokens[fromTok]
		p.toStatus = soloStatusTokens[toTok]
		if p.fromStatus == 0 || p.toStatus == 0 {
			return p, invalid("SkillEfficacy", "unknown status_effect_change tokens in "+e.ID)
		}
		if _, ok := soloMechByStatus[p.toStatus]; !ok {
			return p, unsupported("SkillEfficacy", "unsupported status_effect_change target token "+toTok)
		}
		return p, nil
	case 49:
		if !p.hasTarget {
			return p, invalid("SkillTarget", "stamina_consumption requires SkillTargetID "+e.ID)
		}
		p.category = soloCatStaminaConsume
		p.amount = parseInteractionIntID(e.ID, "ef-stamina_consumption-")
		if p.amount <= 0 {
			return p, invalid("SkillEfficacy", "missing positive amount in "+e.ID)
		}
		return p, nil
	case 51:
		if !p.hasTarget {
			return p, invalid("SkillTarget", "strength_effect_erasing requires SkillTargetID "+e.ID)
		}
		p.category = soloCatEraseStatus
		tok := parseTokenBeforeTarget(e.ID, "ef-strength_effect_erasing-")
		p.statusToken = tok
		p.fromStatus = soloStatusTokens[tok]
		if p.fromStatus == 0 {
			return p, invalid("SkillEfficacy", "unknown erasing status token in "+e.ID)
		}
		return p, nil
	case 65:
		if !p.hasTarget {
			return p, invalid("SkillTarget", "erasing_all requires SkillTargetID "+e.ID)
		}
		p.category = soloCatEraseAllStrength
		return p, nil
	case 111:
		if !p.hasTarget {
			return p, invalid("SkillTarget", "strength_effect_value_decrease requires SkillTargetID "+e.ID)
		}
		p.category = soloCatDecreaseGrade
		p.amount = parseInteractionIntID(e.ID, "ef-strength_effect_value_decrease-")
		if p.amount <= 0 {
			return p, invalid("SkillEfficacy", "missing positive amount in "+e.ID)
		}
		return p, nil
	case 113:
		if !p.hasTarget {
			return p, invalid("SkillTarget", "strength_effect_count_limit_increase requires SkillTargetID "+e.ID)
		}
		p.amount = parseInteractionIntID(e.ID, "ef-score_get_by_strength_effect_count_limit_increase-")
		if p.amount <= 0 {
			return p, invalid("SkillEfficacy", "missing positive limit increase in "+e.ID)
		}
	case 63, 71, 74, 105:
		if !p.hasTarget {
			return p, invalid("SkillTarget", "battle debuff requires SkillTargetID "+e.ID)
		}
	}

	if !p.hasTarget {
		return p, invalid("SkillTarget", "status efficacy requires SkillTargetID "+e.ID)
	}
	mech, ok := soloStatusMechanisms[e.Type]
	if !ok {
		return p, unsupported("live-state-general-solo-v1", "unknown SkillEfficacy type "+strconv.FormatInt(int64(e.Type), 10))
	}
	p.category = soloCatStatus
	p.mech = mech
	p.duration = parseSoloDuration(e)
	return p, nil
}

const defaultStatusDuration = 999

func parseSoloDuration(e openingEfficacy) int32 {
	if idx := strings.LastIndex(e.Description, "["); idx >= 0 {
		rest := e.Description[idx+1:]
		if end := strings.Index(rest, "ビート]"); end > 0 {
			if n, err := strconv.ParseInt(rest[:end], 10, 32); err == nil && n > 0 {
				return int32(n)
			}
		}
	}
	return defaultStatusDuration
}

func parseScoreRateFromEfficacyID(id string) Integer {
	parts := strings.Split(id, "-")
	for i := len(parts) - 1; i >= 0; i-- {
		tok := strings.TrimRight(parts[i], ".")
		if v, err := strconv.ParseInt(tok, 10, 64); err == nil && v > 0 {
			return Integer(v)
		}
	}
	return 0
}

func parseTrailingIntToken(id string, _ Integer) Integer {
	parts := strings.Split(id, "-")
	for i := len(parts) - 1; i >= 0; i-- {
		if parts[i] == "chart_dependence" {
			if i > 0 {
				if v, err := strconv.ParseInt(parts[i-1], 10, 64); err == nil {
					return Integer(v)
				}
			}
		}
	}
	return 0
}

func parseScoreByTriggerID(id string) (Integer, string, Integer) {
	rest := strings.TrimPrefix(id, "ef-score_get_by_trigger-")
	rest = strings.TrimSuffix(rest, "-chart_dependence")
	idx := strings.Index(rest, "-tg-")
	if idx < 0 {
		return 0, "", 0
	}
	r1, _ := strconv.ParseInt(rest[:idx], 10, 64)
	after := rest[idx+1:]
	lastDash := strings.LastIndex(after, "-")
	if lastDash < 0 {
		return Integer(r1), "", 0
	}
	trID := after[:lastDash]
	r2, _ := strconv.ParseInt(after[lastDash+1:], 10, 64)
	return Integer(r1), trID, Integer(r2)
}

func parseScoreByStatusGradeID(id string) (string, Integer) {
	rest := strings.TrimPrefix(id, "ef-score_get_by_status_effect_type_grade-")
	rest = strings.TrimSuffix(rest, "-chart_dependence")
	idx := strings.LastIndex(rest, "-")
	if idx <= 0 {
		return "", 0
	}
	r, _ := strconv.ParseInt(rest[idx+1:], 10, 64)
	tok := strings.ReplaceAll(rest[:idx], "-", "_")
	return tok, Integer(r)
}

func parseScoreByCharacterCountID(id string) (string, Integer) {
	rest := strings.TrimPrefix(id, "ef-score_get_by_character_count-")
	rest = strings.TrimSuffix(rest, "-chart_dependence")
	last := strings.LastIndex(rest, "-")
	if last < 0 {
		return "", 0
	}
	r, _ := strconv.ParseInt(rest[last+1:], 10, 64)
	return rest[:last], Integer(r)
}

func parseScoreRatioID(id string) Integer {
	rest := strings.TrimPrefix(id, "ef-score_get_by_score_ratio-")
	if i := strings.Index(rest, "-"); i > 0 {
		v, _ := strconv.ParseInt(rest[:i], 10, 64)
		return Integer(v)
	}
	return 0
}

func parseRecoveryAmountFromDescription(desc string) Integer {
	const prefix = "スタミナを"
	const suffix = "回復"
	i := strings.Index(desc, prefix)
	if i < 0 {
		return 0
	}
	rest := desc[i+len(prefix):]
	j := strings.Index(rest, suffix)
	if j <= 0 {
		return 0
	}
	v, err := strconv.ParseInt(rest[:j], 10, 64)
	if err != nil || v <= 0 {
		return 0
	}
	return Integer(v)
}

func parseRecoveryAmountID(id, prefix string) Integer {
	rest := strings.TrimPrefix(id, prefix)
	if i := strings.Index(rest, "-"); i > 0 {
		v, _ := strconv.ParseInt(rest[:i], 10, 64)
		return Integer(v)
	}
	return 0
}

func parseInteractionIntID(id, prefix string) Integer {
	rest, ok := strings.CutPrefix(id, prefix)
	if !ok {
		return 0
	}
	if i := strings.Index(rest, "-"); i >= 0 {
		rest = rest[:i]
	}
	v, err := strconv.ParseInt(rest, 10, 64)
	if err != nil {
		return 0
	}
	return Integer(v)
}

var soloMechByStatus = func() map[int32]struct {
	effType Integer
	mech    soloStatusMechanism
} {
	out := make(map[int32]struct {
		effType Integer
		mech    soloStatusMechanism
	}, len(soloStatusMechanisms))
	for efType, mech := range soloStatusMechanisms {
		if prev, exists := out[mech.statusType]; !exists || efType < prev.effType {
			out[mech.statusType] = struct {
				effType Integer
				mech    soloStatusMechanism
			}{effType: efType, mech: mech}
		}
	}
	return out
}()

func parseTokenBeforeTarget(id, prefix string) string {
	rest := strings.TrimPrefix(id, prefix)
	if i := strings.Index(rest, "-target-"); i > 0 {
		return rest[:i]
	}
	return ""
}

func parseStatusChangeTokens(id, targetID string) (string, string) {
	prefix := "ef-status_effect_change-" + targetID + "-"
	rest := strings.TrimPrefix(id, prefix)
	parts := strings.SplitN(rest, "-", 2)
	if len(parts) == 2 {
		return parts[0], parts[1]
	}
	return "", ""
}

// ComputeSoloStatusValue sets Value and Value2 matching MasterDB wire conventions.
func ComputeSoloStatusValue(effect *OpeningStatusEffect, unit1 Integer) {
	effect.Value = unit1 * effect.Grade
	switch effect.SkillEfficacyType {
	case 109:
		effect.Value2 = 2 * effect.Grade
	case 21:
		v2 := 7 * effect.Grade
		if alt := 20 + 3*effect.Grade; alt < v2 {
			v2 = alt
		}
		if effect.Grade == 9 {
			v2 = 48
		}
		effect.Value2 = v2
	case 93:
		effect.Value = 125
	case 100:
		effect.Value2 = 35
	case 28, 104:
		if effect.SkillEfficacyType == 28 {
			if denom := 3 * (5000 - effect.Value); effect.Value > 0 && denom > 0 {
				effect.Value2 = (1000*effect.Value + denom/2) / denom
			} else {
				effect.Value2 = 4*effect.Grade - 3
			}
		} else {
			effect.Value2 = 18
		}
	case 37, 102:
		effect.Value2 = 3 * effect.Value / 4
	case 38:
		effect.Value2 = 15 * effect.Grade
	case 56, 57, 58:
		effect.Value2 = 10 * effect.Grade
	}
}
