package engine

import (
	"cmp"
	"encoding/json"
	"fmt"
	"math"
	"math/big"
	"math/rand"
	"slices"
	"strconv"
)

// SoloSkillDecision supplies optional recorded/simulated skill outcomes for one chart step.
type SoloSkillDecision struct {
	Fired             *bool             `json:"fired,omitempty"`
	Critical          *bool             `json:"critical,omitempty"`
	DrawPermil        Integer           `json:"draw_permille,omitempty"`         // [950..1050]; defaults to random/1000 when omitted
	DetailDrawPermils map[int32]Integer `json:"detail_draw_permilles,omitempty"` // optional per-detail (1-based efficacy_index) draw_permille [950..1050]
	hasDrawPermil     bool
}

func (d *SoloSkillDecision) UnmarshalJSON(data []byte) error {
	type plain SoloSkillDecision
	var decoded plain
	fields, err := decodeRecord(data, &decoded)
	if err != nil {
		return err
	}
	if _, hasImp := fields["implicit_draw_permille"]; hasImp {
		return invalid("Decision", "main skill decision cannot specify implicit_draw_permille")
	}
	*d = SoloSkillDecision(decoded)
	_, d.hasDrawPermil = fields["draw_permille"]
	return nil
}

// SoloBeatDecision supplies optional recorded/simulated outcomes for one beat slot.
type SoloBeatDecision struct {
	CardIndex     int32   `json:"card_index"`
	Critical      bool    `json:"critical"`
	DrawPermil    Integer `json:"draw_permille,omitempty"` // [950..1050]; defaults to 1000 when omitted
	hasDrawPermil bool
}

func (d *SoloBeatDecision) UnmarshalJSON(data []byte) error {
	type plain SoloBeatDecision
	var decoded plain
	fields, err := decodeRecord(data, &decoded)
	if err != nil {
		return err
	}
	*d = SoloBeatDecision(decoded)
	_, d.hasDrawPermil = fields["draw_permille"]
	return nil
}

// SoloPassiveDecision supplies an explicit passive outcome at a specific chart and phase.
type SoloPassiveDecision struct {
	CardIndex          int32             `json:"card_index"`
	SkillIndex         int32             `json:"skill_index"`
	Phase              string            `json:"phase"` // "pre_main", "post_main", or Battle "after_opp_active"
	Activated          *bool             `json:"activated,omitempty"`
	Critical           *bool             `json:"critical,omitempty"`
	DrawPermil         Integer           `json:"draw_permille,omitempty"`
	ImplicitDrawPermil Integer           `json:"implicit_draw_permille,omitempty"` // optional draw_permille [950..1050] for Status 23 implicit score
	DetailDrawPermils  map[int32]Integer `json:"detail_draw_permilles,omitempty"`  // optional per-detail (1-based efficacy_index) draw_permille [950..1050]
	hasDrawPermil      bool
	hasImplicitDraw    bool
}

func (d *SoloPassiveDecision) UnmarshalJSON(data []byte) error {
	type plain SoloPassiveDecision
	var decoded plain
	fields, err := decodeRecord(data, &decoded)
	if err != nil {
		return err
	}
	*d = SoloPassiveDecision(decoded)
	_, d.hasDrawPermil = fields["draw_permille"]
	_, d.hasImplicitDraw = fields["implicit_draw_permille"]
	return nil
}

// SoloChartDecision optionally overrides random draws on one effective chart number.
type SoloChartDecision struct {
	ChartNumber int64                 `json:"chart_number"`
	Main        *SoloSkillDecision    `json:"main,omitempty"`
	Beats       []SoloBeatDecision    `json:"beats,omitempty"`
	Passives    []SoloPassiveDecision `json:"passives,omitempty"`
}

// SoloCardInput describes one card slot in a Solo Live deck after opening attribute resolution.
type SoloCardInput struct {
	CardIndex           int32              `json:"card_index"`
	CardID              string             `json:"card_id"`
	CharacterID         string             `json:"character_id"`
	RoleType            Integer            `json:"role_type"` // 1=Scorer, 2=Buffer, 3=Supporter
	InnateAttribute     int                `json:"innate_attribute"` // 0=Dance, 1=Vocal, 2=Visual
	Vocal               Integer            `json:"vocal"`
	Dance               Integer            `json:"dance"`
	Visual              Integer            `json:"visual"`
	Stamina             Integer            `json:"stamina"`
	MaxStamina          Integer            `json:"max_stamina"`
	Mental              Integer            `json:"mental"`
	Technique           Integer            `json:"technique"`
	StaticBeatBonus     Integer            `json:"static_beat_bonus_permille"`
	StaticABonus        Integer            `json:"static_a_bonus_permille"`
	StaticSPBonus       Integer            `json:"static_sp_bonus_permille"`
	StaticPassiveBonus  Integer            `json:"static_passive_bonus_permille"`
	StaticCritBonus     Integer            `json:"static_crit_bonus_permille"`
	StaticFlatBeatAdd   Integer            `json:"static_flat_beat_add"`
	StaticFlatAAdd      Integer            `json:"static_flat_a_add"`
	StaticFlatSPAdd        Integer                  `json:"static_flat_sp_add"`
	StaticFlatPassive      Integer                  `json:"static_flat_passive_add"`
	SkillCoolTimeReduction [3]Integer               `json:"skill_cool_time_reduction,omitempty"`
	LightFans              Integer                  `json:"light_fans,omitempty"`
	MiddleFans             Integer                  `json:"middle_fans,omitempty"`
	HeavyFans              Integer                  `json:"heavy_fans,omitempty"`
	// ScoreAudienceCandidate is the pre-allocation fan candidate for Battle scoring.
	ScoreAudienceCandidate *Integer                 `json:"score_audience_candidate,omitempty"`
	StrengthModifiers      []StrengthEffectModifier `json:"strength_modifiers,omitempty"`
	Skills                 []ProvidedInitialLiveSkill `json:"skills"`
}

// StrengthEffectModifier carries PhotoAbility non-parameter strength buff modifiers (types 27..30).
type StrengthEffectModifier struct {
	EffectType       int64   `json:"effect_type"` // 27=RecGrade, 28=RecCount, 29=AffGrade, 30=AffCount
	StatusEffectType int32   `json:"status_effect_type"`
	Value            Integer `json:"value"`
}

func decodeCardAudiencesFromRaw(data []byte, dst []Integer) (bool, error) {
	var raw struct {
		CardAudiences *[]Integer `json:"card_audiences"`
	}
	if err := json.Unmarshal(data, &raw); err != nil {
		return false, invalid("card_audiences", err.Error())
	}
	if raw.CardAudiences == nil {
		return false, nil
	}
	if len(*raw.CardAudiences) != len(dst) {
		return false, invalid("card_audiences", fmt.Sprintf("expected %d entries, got %d", len(dst), len(*raw.CardAudiences)))
	}
	copy(dst, *raw.CardAudiences)
	return true, nil
}

func hasEffectiveCardAudiences(vals []Integer, explicit bool) bool {
	if explicit {
		return true
	}
	for _, v := range vals {
		if v != 0 {
			return true
		}
	}
	return false
}

func encodeCardAudiencesSlice(vals []Integer, has bool) *[]Integer {
	if !hasEffectiveCardAudiences(vals, has) {
		return nil
	}
	out := slices.Clone(vals)
	return &out
}

// SoloLiveInput configures a full general Solo Live simulation.
type SoloLiveInput struct {
	QuestID             string                      `json:"quest_id"`
	LiveType            Integer                     `json:"live_type,omitempty"` // 1=Solo
	MoodType            Integer                     `json:"mood_type,omitempty"`
	TotalAudience       Integer                     `json:"total_audience_amount"`
	BeatRatePermille    Integer                     `json:"beat_rate_permille"`
	CriticalThreshold   Integer                     `json:"critical_threshold,omitempty"`
	FanEngagePermil     Integer                     `json:"fan_engage_permille,omitempty"`
	RNGSeed             int64                       `json:"rng_seed,omitempty"`
	Cards               [5]SoloCardInput            `json:"cards"`
	CardAudiences       [5]Integer                  `json:"-"`
	HasCardAudiences    bool                        `json:"-"`
	CardCandidates      [5]Integer                  `json:"card_candidates,omitempty"`
	LiveBonusSkills     []ProvidedInitialLiveSkill  `json:"live_bonus_skills,omitempty"`
	Decisions           map[int64]SoloChartDecision `json:"decisions,omitempty"`
	IncludeDrawSpectrum bool                        `json:"include_draw_spectrum,omitempty"`
}

func (in SoloLiveInput) MarshalJSON() ([]byte, error) {
	type plain SoloLiveInput
	type wire struct {
		plain
		CardAudiences *[]Integer `json:"card_audiences,omitempty"`
	}
	return json.Marshal(wire{
		plain:         plain(in),
		CardAudiences: encodeCardAudiencesSlice(in.CardAudiences[:], in.HasCardAudiences),
	})
}

func (in *SoloLiveInput) UnmarshalJSON(data []byte) error {
	type plain SoloLiveInput
	var decoded plain
	if _, err := decodeRecord(data, &decoded); err != nil {
		return err
	}
	*in = SoloLiveInput(decoded)
	hasAud, err := decodeCardAudiencesFromRaw(data, in.CardAudiences[:])
	if err != nil {
		return err
	}
	in.HasCardAudiences = hasAud
	return nil
}

// SoloBeatResult records the computed score of a single beat event.
type SoloBeatResult struct {
	CardIndex  int32     `json:"card_index"`
	Critical   bool      `json:"critical"`
	Score      Integer   `json:"score"`
	DrawPermil Integer   `json:"-"`
	DrawScores []Integer `json:"draw_scores,omitempty"`
}

// DrawBaseScale describes an upstream-score-dependent score formula factor for discrete reachability verification.
type DrawBaseScale struct {
	TargetCardIndex int32   `json:"target_card_index"`
	TargetBaseScore Integer `json:"target_base_score"`
	ScaleNumerator  string  `json:"scale_numerator"`
	ScaleDenomPow   int     `json:"scale_denom_pow"`
	FlatAdd         Integer `json:"flat_add"`
}

// SoloDetailResult records the computed effect/score of a single skill detail.
type SoloDetailTargetInfo struct {
 TargetCardIndex int32 `json:"target_card_index"`
 Value Integer `json:"value"`
}

type SoloDetailResult struct {
 EffectiveChartCount int32 `json:"effective_chart_count,omitempty"`
 TargetCardInfos []SoloDetailTargetInfo `json:"target_card_infos,omitempty"`
	EfficacyIndex int32          `json:"efficacy_index"`
	EfficacyType  Integer        `json:"efficacy_type"`
	StatusType    int32          `json:"status_type"`
	TargetSlots   []int32        `json:"target_card_indexes"`
	Score         Integer        `json:"score,omitempty"`
	Value         Integer        `json:"value,omitempty"`
	DrawPermil    Integer        `json:"-"`
	DrawGroup     string         `json:"draw_group,omitempty"`
	DrawScores    []Integer      `json:"draw_scores,omitempty"`
	DrawBaseScale *DrawBaseScale `json:"draw_base_scale,omitempty"`
}

// SoloSkillResult records one executed main or passive skill event.
type SoloSkillResult struct {
	Phase               string             `json:"phase"`
	BeforeBeatCardIndex int32              `json:"before_beat_card_index,omitempty"`
	CardIndex           int32              `json:"card_index"`
	SkillIndex          int32              `json:"skill_index"`
	SkillID             string             `json:"skill_id"`
	Activated           bool               `json:"activated"`
	Critical            bool               `json:"critical"`
	IsComboBreak        bool               `json:"is_combo_break"`
	StaminaFee          Integer            `json:"stamina"`
	Score               Integer            `json:"score"`
	ImplicitScore       Integer            `json:"implicit_score,omitempty"`
	ImplicitDrawPermil  Integer            `json:"-"`
	ImplicitDrawGroup   string             `json:"implicit_draw_group,omitempty"`
	ImplicitDrawScores  []Integer          `json:"implicit_draw_scores,omitempty"`
	UserCombos          [2]Integer         `json:"user_combos,omitempty"`
	UserScores          [2]Integer         `json:"user_scores,omitempty"`
	Cards               []SoloCardSnapshot `json:"cards,omitempty"`
	Details             []SoloDetailResult `json:"details"`
}

// SoloCardSnapshot captures card stats and effects at chart end.
type SoloCardSnapshot struct {
	CardIndex     int32                 `json:"card_index"`
	Vocal         Integer               `json:"vocal"`
	Dance         Integer               `json:"dance"`
	Visual        Integer               `json:"visual"`
	Stamina       Integer               `json:"stamina"`
	SkillStatuses []OpeningSkillStatus  `json:"skill_statuses"`
	Effects       []OpeningStatusEffect `json:"effects"`
}

// SoloChartResult captures state and scoring output for one effective chart.
type SoloChartResult struct {
	ChartNumber    int64                `json:"chart_number"`
	ChartType      Integer              `json:"chart_type"`
	AttributeType  Integer              `json:"attribute_type"`
	Position       Integer              `json:"position"`
	Combo          Integer              `json:"combo"`
	TotalScore     Integer              `json:"total_score"`
	Beats          []SoloBeatResult     `json:"beats,omitempty"`
	MainSkill      *SoloSkillResult     `json:"main_skill,omitempty"`
	MainComboBreak bool                 `json:"main_combo_break"`
	MainStaminaFee Integer              `json:"main_stamina,omitempty"`
	MainUserCombos [2]Integer           `json:"main_user_combos,omitempty"`
	MainUserScores [2]Integer           `json:"main_user_scores,omitempty"`
	MainCards      []SoloCardSnapshot   `json:"main_cards,omitempty"`
	Failures       []BattleSkillFailure `json:"failures,omitempty"`
	Passives       []SoloSkillResult    `json:"passives,omitempty"`
	Cards          [5]SoloCardSnapshot  `json:"cards"`
}

// SoloLiveResult is the complete output of EvaluateSoloLive.
type SoloLiveResult struct {
	QuestID          string              `json:"quest_id"`
	TotalAudience    Integer             `json:"total_audience_amount"`
	BeatRatePermille Integer             `json:"beat_rate_permille"`
	ClearScore       Integer             `json:"clear_score"`
	Cleared          bool                `json:"cleared"`
	TotalScore       Integer             `json:"total_score"`
	CardScores       [5]Integer          `json:"card_scores"`
	OpeningCards     [5]SoloCardSnapshot `json:"opening_cards"`
	Charts           []SoloChartResult   `json:"charts"`
}

type soloContribution struct {
	effect        OpeningStatusEffect
	unit1         Integer
	sourceCard    int32
	sourceSkill   int32
	mech          soloStatusMechanism
	heldCategory  int     // 0=active, 1=beforeA, 2=beforeSP
	appliedCapMax int32   // Nonzero when capped at application time by status 1008
	capDelta      Integer // Parsed limit increase for limit-raising statuses (e.g. eff 113 / status 59)
}

type soloSkillRuntime struct {
	input  ProvidedInitialLiveSkill
	skill  TransitionSkill
	level  TransitionSkillLevel
	status OpeningSkillStatus
	parsed []soloParsedEfficacy
}

type soloLiveState struct {
	isBattle        bool
	master          SoloMasterTables
	quest           SoloQuest
	moodType        Integer
	cards           []SoloCardInput
	baseAttr        [][3]Integer // Dance, Vocal, Visual before runtime buffs
	maxStamina      []Integer
	lanes           [5]Integer
	charIDs         []string
	roles           []Integer
	innateAttrs     []int
	skills          [][]soloSkillRuntime
	liveBonus       [2][]soloSkillRuntime
	active          [][]soloContribution
	heldBeforeA     [][]soloContribution
	heldBeforeSP    [][]soloContribution
	cardAudiences   []Integer
	battleScoreSeats []Integer
	battleScoreAudienceTotal Integer
	cardCandidates  []Integer
	fanEngagePermil [2]Integer
	combos          [2]Integer
	userScores      [2]Integer
	cardScores      []Integer
	actCounts           []Integer
	cumStaminaPaid      []Integer
	chartRecoveredSlots [2][]int32
	criticalThreshold   Integer
	rng                 *rand.Rand
	includeDrawSpectrum bool
}

func resolveLiveMoodType(inputMood, questMood Integer) (Integer, error) {
	if inputMood != 0 {
		if inputMood < 0 || inputMood > 8 {
			return 0, invalid("MoodType", fmt.Sprintf("unknown MoodType %d", inputMood))
		}
		return inputMood, nil
	}
	if questMood < 0 || questMood > 8 {
		return 0, invalid("MoodType", fmt.Sprintf("unknown quest MoodType %d", questMood))
	}
	return questMood, nil
}

func (s *soloLiveState) initLiveBonusTeam(team int, provided []ProvidedInitialLiveSkill, groupID string) error {
	if len(provided) == 0 && groupID != "" {
		resolved, err := ResolveLiveBonusSkills(groupID, s.master)
		if err != nil {
			return err
		}
		provided = resolved
	}
	if len(provided) > 0 {
		compiled, err := compileSkillRuntimes(provided, s.master, s.isBattle)
		if err != nil {
			return err
		}
		s.liveBonus[team] = compiled
	}
	return nil
}

func newSoloLiveState(master SoloMasterTables, quest SoloQuest, moodType Integer, cards []SoloCardInput, isBattle bool, rngSeed int64) (*soloLiveState, error) {
	mood, err := resolveLiveMoodType(moodType, quest.MoodType)
	if err != nil {
		return nil, err
	}
	n := len(cards)
	state := &soloLiveState{
		isBattle:       isBattle,
		master:         master,
		quest:          quest,
		moodType:       mood,
		cards:          make([]SoloCardInput, n),
		baseAttr:       make([][3]Integer, n),
		maxStamina:     make([]Integer, n),
		lanes:          [5]Integer{quest.Position1AttributeType, quest.Position2AttributeType, quest.Position3AttributeType, quest.Position4AttributeType, quest.Position5AttributeType},
		charIDs:        make([]string, n),
		roles:          make([]Integer, n),
		innateAttrs:    make([]int, n),
		skills:         make([][]soloSkillRuntime, n),
		active:         make([][]soloContribution, n),
		heldBeforeA:    make([][]soloContribution, n),
		heldBeforeSP:   make([][]soloContribution, n),
		cardScores:     make([]Integer, n),
		actCounts:      make([]Integer, n),
		cumStaminaPaid: make([]Integer, n),
		rng:            rand.New(rand.NewSource(rngSeed)),
	}
	for s := 0; s < n; s++ {
		c := cards[s]
		if isBattle && c.ScoreAudienceCandidate != nil && *c.ScoreAudienceCandidate < 0 {
			return nil, invalid("BattleLiveInput", "negative score_audience_candidate")
		}
		for _, sm := range c.StrengthModifiers {
			if sm.EffectType < 27 || sm.EffectType > 30 || sm.Value < 0 || sm.StatusEffectType <= 0 {
				return nil, invalid("PhotoAbility", fmt.Sprintf("invalid StrengthModifier on card %d: %+v", s+1, sm))
			}
			if !master.StrengthSt[sm.StatusEffectType] || master.WeaknessSt[sm.StatusEffectType] {
				return nil, unsupported("PhotoAbility", fmt.Sprintf("PhotoAbility %d requires ordinary Strength status, got %d", sm.EffectType, sm.StatusEffectType))
			}
		}
		state.cards[s] = c
		state.baseAttr[s] = [3]Integer{c.Dance, c.Vocal, c.Visual}
		state.maxStamina[s] = c.MaxStamina
		if state.maxStamina[s] <= 0 {
			state.maxStamina[s] = c.Stamina
		}
		state.charIDs[s] = c.CharacterID
		state.roles[s] = c.RoleType
		state.innateAttrs[s] = c.InnateAttribute
		compiled, err := compileSkillRuntimes(c.Skills, master, isBattle)
		if err != nil {
			return nil, err
		}
		state.skills[s] = compiled
	}
	return state, nil
}

func compileSkillRuntimes(skills []ProvidedInitialLiveSkill, master SoloMasterTables, isBattle bool) ([]soloSkillRuntime, error) {
	out := make([]soloSkillRuntime, 0, len(skills))
	seenIdx := make(map[int32]bool, len(skills))
	for _, rsk := range skills {
		if len(rsk.RewrittenEfficacyIDs) > 0 || rsk.LiveAbilityID != "" || rsk.LiveAbilityLevel != 0 ||
			rsk.PossessionType == 3 || (rsk.PossessionType != 0 && rsk.PossessionType != 1 && rsk.PossessionType != 2) {
			return nil, unsupported("SkillRewrite", fmt.Sprintf(
				"rewritten efficacies or card LiveAbility source on %s (possession=%d, liveAbility=%q/%d, rewrites=%v) are unsupported",
				rsk.SkillID, rsk.PossessionType, rsk.LiveAbilityID, rsk.LiveAbilityLevel, rsk.RewrittenEfficacyIDs))
		}
		if rsk.Status.SkillIndex < 0 || rsk.Status.CoolTime < 0 || rsk.Status.RemainCount < 0 {
			return nil, invalid("SkillStatus", fmt.Sprintf("negative skill status values on %s", rsk.SkillID))
		}
		sk, ok := master.Skills[rsk.SkillID]
		if !ok {
			return nil, invalid("Skill", "missing skill "+rsk.SkillID)
		}
		var lvl TransitionSkillLevel
		found := false
		for _, cand := range sk.Levels {
			if cand.Level == rsk.SkillLevel {
				lvl = cand
				found = true
				break
			}
		}
		if !found {
			return nil, invalid("SkillLevel", fmt.Sprintf("missing level %d for %s", rsk.SkillLevel, rsk.SkillID))
		}
		if lvl.TriggerID != "" {
			tr, ok := master.Triggers[lvl.TriggerID]
			if !ok {
				return nil, invalid("SkillTrigger", "missing trigger "+lvl.TriggerID+" on skill "+rsk.SkillID)
			}
			if err := validateSoloTrigger(tr, master); err != nil {
				return nil, err
			}
		}
		parsed := make([]soloParsedEfficacy, 0, len(lvl.Details))
		for _, det := range lvl.Details {
			if det.TriggerID != "" {
				tr, ok := master.Triggers[det.TriggerID]
				if !ok {
					return nil, invalid("SkillTrigger", "missing detail trigger "+det.TriggerID+" on skill "+rsk.SkillID)
				}
				if err := validateSoloTrigger(tr, master); err != nil {
					return nil, err
				}
			}
			ef, ok := master.Efficacies[det.EfficacyID]
			if !ok {
				return nil, invalid("SkillEfficacy", "missing "+det.EfficacyID)
			}
			pe, err := parseEfficacyForLive(ef, master, isBattle)
			if err != nil {
				return nil, err
			}
			parsed = append(parsed, pe)
		}
		st := rsk.Status
		if st.SkillIndex == 0 {
			st.SkillIndex = 1
		}
		if seenIdx[st.SkillIndex] {
			return nil, invalid("SkillStatus", fmt.Sprintf("duplicate skillIndex %d for skill %s", st.SkillIndex, rsk.SkillID))
		}
		seenIdx[st.SkillIndex] = true
		if lvl.LimitCount > 0 && st.RemainCount == 0 && rsk.Status.SkillIndex == 0 {
			st.RemainCount = lvl.LimitCount
		}
		out = append(out, soloSkillRuntime{
			input: rsk, skill: sk, level: lvl, status: st, parsed: parsed,
		})
	}
	return out, nil
}

// BuildSoloCardInputs constructs 5 SoloCardInputs cleanly from opening DeckAttributes and card skill descriptors.
func BuildSoloCardInputs(attrs DeckAttributes, skills [5][]ProvidedInitialLiveSkill, master SoloMasterTables, cardsTbl map[string]CardDefinition, roles [5]Integer) ([5]SoloCardInput, error) {
	var out [5]SoloCardInput
	if len(attrs.Cards) != 5 {
		return out, invalid("DeckAttributes", "expected 5 cards")
	}
	for _, c := range attrs.Cards {
		pos := int(c.Position) - 1
		if pos < 0 || pos >= 5 {
			return out, invalid("DeckAttributes", "card position out of 1..5")
		}
		cardMeta, ok := cardsTbl[c.CardID]
		if !ok {
			return out, invalid("Card", "missing card "+c.CardID)
		}
		role := roles[pos]
		if role == 0 {
			role = cardMeta.Type
		}
		out[pos] = SoloCardInput{
			CardIndex:       int32(c.Position),
			CardID:          c.CardID,
			CharacterID:     cardMeta.CharacterID,
			RoleType:        role,
			InnateAttribute: openingInnateAttribute([3]Integer{cardMeta.DanceRatioPermille, cardMeta.VocalRatioPermille, cardMeta.VisualRatioPermille}),
			Vocal:           c.Parameters.Vocal,
			Dance:           c.Parameters.Dance,
			Visual:          c.Parameters.Visual,
			Stamina:         c.Parameters.Stamina,
			MaxStamina:      c.Parameters.Stamina,
			Mental:          c.Parameters.Mental,
			Technique:       c.Parameters.Technique,
			Skills:          skills[pos],
		}
	}
	for _, ef := range attrs.NonParameterEffects {
		if !ef.ConditionSatisfied {
			continue
		}
		if ef.MoodType != 0 {
			return out, unsupported("NonParameterEffect", fmt.Sprintf("MoodType %d on NonParameterEffect %s is unsupported", ef.MoodType, ef.SourceID))
		}
		switch ef.EffectType {
		case 13:
			// Photo/GlobalYell passive skill grants are passed explicitly in skills[idx].
			continue
		case 27, 28, 29, 30:
			if ef.SourcePosition == nil || len(ef.TargetPositions) != 1 || ef.TargetPositions[0] != *ef.SourcePosition {
				return out, unsupported("PhotoAbility", fmt.Sprintf("non-self target on PhotoAbility %d (%s) is unsupported", ef.EffectType, ef.SourceID))
			}
			idx := int(*ef.SourcePosition) - 1
			if idx < 0 || idx >= 5 {
				return out, invalid("PhotoAbility", "source position out of 1..5 on "+ef.SourceID)
			}
			if ef.StatusEffectType <= 0 {
				return out, invalid("PhotoAbility", fmt.Sprintf("missing statusEffectType on PhotoAbility %d (%s)", ef.EffectType, ef.SourceID))
			}
			if len(master.StrengthSt) > 0 && (!master.StrengthSt[int32(ef.StatusEffectType)] || master.WeaknessSt[int32(ef.StatusEffectType)]) {
				return out, unsupported("PhotoAbility", fmt.Sprintf("PhotoAbility %d requires Strength status, got %d", ef.EffectType, ef.StatusEffectType))
			}
			if ef.Value < 0 {
				return out, invalid("PhotoAbility", "negative PhotoAbility value on "+ef.SourceID)
			}
			if ef.Value > 0 {
				out[idx].StrengthModifiers = append(out[idx].StrengthModifiers, StrengthEffectModifier{
					EffectType:       int64(ef.EffectType),
					StatusEffectType: int32(ef.StatusEffectType),
					Value:            ef.Value,
				})
			}
			continue
		}
		for _, pos := range ef.TargetPositions {
			idx := int(pos) - 1
			if idx < 0 || idx >= 5 {
				return out, invalid("NonParameterEffect", fmt.Sprintf("target position %d out of 1..5 on %s", pos, ef.SourceID))
			}
			switch ef.EffectType {
			case 17:
				out[idx].StaticFlatBeatAdd += ef.Value
			case 18:
				out[idx].StaticBeatBonus += ef.Value
			case 19:
				out[idx].StaticFlatAAdd += ef.Value
			case 20:
				out[idx].StaticABonus += ef.Value
			case 21:
				out[idx].StaticFlatSPAdd += ef.Value
			case 22:
				out[idx].StaticSPBonus += ef.Value
			case 23:
				out[idx].StaticCritBonus += ef.Value
			case 24:
				return out, unsupported("NonParameterEffect", "AudienceAmountUp (effectType 24) is unsupported on "+ef.SourceID)
			case 31, 32, 33:
				out[idx].SkillCoolTimeReduction[ef.EffectType-31] += ef.Value
			default:
				return out, unsupported("NonParameterEffect", fmt.Sprintf("unsupported NonParameterEffect type %d (%s)", ef.EffectType, ef.SourceID))
			}
		}
	}
	return out, nil
}

func validateQuestRules(quest SoloQuest, master SoloMasterTables) error {
	if quest.CharacterAdvantageID != "" {
		row, ok := master.CharacterAdv[quest.CharacterAdvantageID]
		if !ok {
			return invalid("QuestCharacterAdvantage", "missing QuestCharacterAdvantage "+quest.CharacterAdvantageID)
		}
		if row.CharacterGroupID != "" {
			if _, ok := master.CharacterGroups[row.CharacterGroupID]; !ok {
				return invalid("QuestCharacterAdvantage", "missing CharacterGroup "+row.CharacterGroupID+" for "+quest.CharacterAdvantageID)
			}
		}
		if row.AdvantagePermil <= 0 {
			return invalid("QuestCharacterAdvantage", "non-positive advantagePermil for "+quest.CharacterAdvantageID)
		}
	}
	if quest.QuestPressureID != "" {
		pw, ok := master.QuestPressures[quest.QuestPressureID]
		if !ok {
			return invalid("QuestPressure", "missing QuestPressure "+quest.QuestPressureID+" for quest "+quest.ID)
		}
		if pw <= 0 {
			return invalid("QuestPressure", "non-positive weightPermil for QuestPressure "+quest.QuestPressureID+" on quest "+quest.ID)
		}
	}
	return nil
}

func (s *soloLiveState) characterAdvantageFactor(slot int) Integer {
	if s.quest.CharacterAdvantageID == "" {
		return 1000
	}
	row, ok := s.master.CharacterAdv[s.quest.CharacterAdvantageID]
	if !ok || row.AdvantagePermil <= 0 {
		return 1000
	}
	cid := s.charIDs[slot]
	for _, want := range row.CharacterIDs {
		if want == cid {
			return row.AdvantagePermil
		}
	}
	if row.CharacterGroupID != "" {
		if grp, ok := s.master.CharacterGroups[row.CharacterGroupID]; ok && grp[cid] {
			return row.AdvantagePermil
		}
	}
	return 1000
}

func validateOrderedCharts(orderedCharts []TransitionMusicChart) error {
	if len(orderedCharts) == 0 {
		return invalid("MusicChartPattern", "empty MusicChartPattern")
	}
	seenNumbers := make(map[Integer]bool, len(orderedCharts))
	activeCount := 0
	for _, row := range orderedCharts {
		if seenNumbers[row.Number] {
			return invalid("MusicChartPattern", fmt.Sprintf("duplicate chart number %d", row.Number))
		}
		seenNumbers[row.Number] = true
		switch row.Type {
		case 0:
			continue
		case 1:
			activeCount++
		case 2, 3:
			if row.Position < 1 || row.Position > 5 {
				return invalid("MusicChartPattern", fmt.Sprintf("chart %d type %d has invalid position %d", row.Number, row.Type, row.Position))
			}
			activeCount++
		default:
			return unsupported("MusicChartPattern", fmt.Sprintf("unsupported MusicChartPattern.type %d on chart %d", row.Type, row.Number))
		}
	}
	if activeCount == 0 {
		return invalid("MusicChartPattern", "MusicChartPattern has no active charts")
	}
	return nil
}

func validateDrawPermilValue(draw Integer, hasExplicit bool) error {
	if hasExplicit || draw != 0 {
		if draw < 950 || draw > 1050 {
			return invalid("Decision", fmt.Sprintf("draw_permille %d out of [950, 1050]", draw))
		}
	}
	return nil
}

func validateDetailDrawPermils(detailDraws map[int32]Integer) error {
	for eidx, draw := range detailDraws {
		if eidx < 1 {
			return invalid("Decision", fmt.Sprintf("detail_draw_permilles efficacy_index %d must be >= 1", eidx))
		}
		if err := validateDrawPermilValue(draw, true); err != nil {
			return err
		}
	}
	return nil
}

func validateDetailDrawPermilsForSkill(detailDraws map[int32]Integer, parsed []soloParsedEfficacy) error {
	if err := validateDetailDrawPermils(detailDraws); err != nil {
		return err
	}
	for eidx := range detailDraws {
		idx := int(eidx) - 1
		if idx < 0 || idx >= len(parsed) {
			return invalid("Decision", fmt.Sprintf("detail_draw_permilles efficacy_index %d out of range 1..%d", eidx, len(parsed)))
		}
		if parsed[idx].category != soloCatScore {
			return invalid("Decision", fmt.Sprintf("detail_draw_permilles efficacy_index %d is not a scoring detail (type %d)", eidx, parsed[idx].efficacy.Type))
		}
	}
	return nil
}

func (s *soloLiveState) hasRuntimePassive(cardIndex, skillIndex int32) bool {
	if cardIndex == 999 || cardIndex == 1000 {
		team := int(cardIndex - 999)
		if team != 0 && !s.isBattle {
			return false
		}
		for _, sk := range s.liveBonus[team] {
			if sk.status.SkillIndex == skillIndex {
				return true
			}
		}
		return false
	}
	slot := int(cardIndex - 1)
	if slot < 0 || slot >= len(s.skills) {
		return false
	}
	for _, sk := range s.skills[slot] {
		if sk.status.SkillIndex == skillIndex && sk.skill.CategoryType == 3 {
			return true
		}
	}
	return false
}

func (s *soloLiveState) validateSoloDecisions(orderedCharts []TransitionMusicChart, decs map[int64]SoloChartDecision) error {
	byNum := make(map[int64]TransitionMusicChart, len(orderedCharts))
	for _, row := range orderedCharts {
		if row.Type != 0 {
			byNum[int64(row.Number)] = row
		}
	}
	for num, dec := range decs {
		if dec.ChartNumber != 0 && dec.ChartNumber != num {
			return invalid("Decision", fmt.Sprintf("decision key %d disagrees with chart_number %d", num, dec.ChartNumber))
		}
		row, ok := byNum[num]
		if !ok {
			return invalid("Decision", fmt.Sprintf("decision for unknown or inactive chart %d", num))
		}
		if err := s.validateOneChartDecision(num, row, dec, nil, nil); err != nil {
			return err
		}
	}
	return nil
}

func (s *soloLiveState) validateBattleDecisions(orderedCharts []TransitionMusicChart, decs map[int64]BattleChartDecision) error {
	byNum := make(map[int64]TransitionMusicChart, len(orderedCharts))
	for _, row := range orderedCharts {
		if row.Type != 0 {
			byNum[int64(row.Number)] = row
		}
	}
	for num, bdec := range decs {
		if bdec.ChartNumber != 0 && bdec.ChartNumber != num {
			return invalid("Decision", fmt.Sprintf("decision key %d disagrees with chart_number %d", num, bdec.ChartNumber))
		}
		row, ok := byNum[num]
		if !ok {
			return invalid("Decision", fmt.Sprintf("decision for unknown or inactive chart %d", num))
		}
		if err := s.validateOneChartDecision(num, row, bdec.SoloChartDecision, bdec.ClashWinnerCardIndex, bdec.ClashFirstCardIndex); err != nil {
			return err
		}
	}
	return nil
}

func (s *soloLiveState) validateOneChartDecision(num int64, row TransitionMusicChart, dec SoloChartDecision, clashWinner, clashFirst *int32) error {
	nCards := int32(len(s.cards))
	if row.Type == 1 {
		if dec.Main != nil {
			return invalid("Decision", fmt.Sprintf("chart %d is Beat chart, unexpected main decision", num))
		}
		if clashWinner != nil {
			return invalid("Decision", fmt.Sprintf("chart %d is Beat chart, unexpected clash_winner_card_index", num))
		}
		if clashFirst != nil {
			return invalid("Decision", fmt.Sprintf("chart %d is Beat chart, unexpected clash_first_card_index", num))
		}
		seenBeat := make(map[int32]bool, len(dec.Beats))
		for _, bd := range dec.Beats {
			if bd.CardIndex < 1 || bd.CardIndex > nCards {
				return invalid("Decision", fmt.Sprintf("chart %d beat decision card_index %d out of 1..%d", num, bd.CardIndex, nCards))
			}
			if seenBeat[bd.CardIndex] {
				return invalid("Decision", fmt.Sprintf("chart %d duplicate beat decision card_index %d", num, bd.CardIndex))
			}
			seenBeat[bd.CardIndex] = true
			if err := validateDrawPermilValue(bd.DrawPermil, bd.hasDrawPermil); err != nil {
				return err
			}
		}
	} else {
		if len(dec.Beats) > 0 {
			return invalid("Decision", fmt.Sprintf("chart %d (type %d) cannot contain beat decisions", num, row.Type))
		}
		if dec.Main != nil {
			if err := validateDrawPermilValue(dec.Main.DrawPermil, dec.Main.hasDrawPermil); err != nil {
				return err
			}
			if err := validateDetailDrawPermils(dec.Main.DetailDrawPermils); err != nil {
				return err
			}
		}
		if clashWinner != nil {
			pos := int32(row.Position)
			if *clashWinner != 0 && *clashWinner != pos && *clashWinner != 5+pos {
				return invalid("Decision", fmt.Sprintf("chart %d clash_winner_card_index %d invalid for lane position %d", num, *clashWinner, pos))
			}
		}
		if clashFirst != nil {
			pos := int32(row.Position)
			if *clashFirst != pos && *clashFirst != 5+pos {
				return invalid("Decision", fmt.Sprintf("chart %d clash_first_card_index %d invalid for lane position %d", num, *clashFirst, pos))
			}
		}
	}
	type passiveKey struct {
		card  int32
		skill int32
		phase string
	}
	seenPassive := make(map[passiveKey]bool, len(dec.Passives))
	for _, pd := range dec.Passives {
		switch pd.Phase {
		case "pre_main", "post_main":
		case "after_opp_active":
			if !s.isBattle {
				return invalid("Decision", fmt.Sprintf("chart %d invalid solo passive phase %q", num, pd.Phase))
			}
		default:
			return invalid("Decision", fmt.Sprintf("chart %d invalid passive phase %q", num, pd.Phase))
		}
		if pd.SkillIndex <= 0 || !s.hasRuntimePassive(pd.CardIndex, pd.SkillIndex) {
			return invalid("Decision", fmt.Sprintf("chart %d passive decision references unknown skill (%d, %d)", num, pd.CardIndex, pd.SkillIndex))
		}
		k := passiveKey{pd.CardIndex, pd.SkillIndex, pd.Phase}
		if seenPassive[k] {
			return invalid("Decision", fmt.Sprintf("chart %d duplicate passive decision (%d, %d, %s)", num, pd.CardIndex, pd.SkillIndex, pd.Phase))
		}
		seenPassive[k] = true
		if err := validateDrawPermilValue(pd.DrawPermil, pd.hasDrawPermil); err != nil {
			return err
		}
		if err := validateDrawPermilValue(pd.ImplicitDrawPermil, pd.hasImplicitDraw); err != nil {
			return err
		}
		if err := validateDetailDrawPermils(pd.DetailDrawPermils); err != nil {
			return err
		}
	}
	return nil
}

// EvaluateSoloLive simulates a complete Solo Live quest from opening attributes and MasterDB tables.
func EvaluateSoloLive(input SoloLiveInput, master SoloMasterTables) (SoloLiveResult, error) {
	var res SoloLiveResult
	res.QuestID = input.QuestID
	if input.TotalAudience < 0 || input.BeatRatePermille < 0 || input.CriticalThreshold < 0 {
		return res, invalid("SoloLiveInput", "negative total_audience_amount, beat_rate_permille, or critical_threshold")
	}
	quest, ok := master.Quests[input.QuestID]
	if !ok {
		return res, invalid("Quest", "missing quest "+input.QuestID)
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
		derived, _, err := DerivePrestartBeatRatePermille(quest, master)
		if err != nil {
			return res, err
		}
		beatRate = derived
	}
	res.BeatRatePermille = beatRate

	state, err := newSoloLiveState(master, quest, input.MoodType, input.Cards[:], false, input.RNGSeed)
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
	state.fanEngagePermil[0] = input.FanEngagePermil
	state.includeDrawSpectrum = input.IncludeDrawSpectrum
	audSlice, err := resolveCardAudiences("SoloLiveInput", input.CardAudiences[:], input.HasCardAudiences)
	if err != nil {
		return res, err
	}
	state.cardAudiences = audSlice
	hasCand := false
	for _, v := range input.CardCandidates {
		if v > 0 {
			hasCand = true
			break
		}
	}
	if hasCand {
		state.cardCandidates = slices.Clone(input.CardCandidates[:])
	}
	if err := state.initLiveBonusTeam(0, input.LiveBonusSkills, quest.LiveBonusGroupID); err != nil {
		return res, err
	}
	if err := state.validateSoloDecisions(orderedCharts, input.Decisions); err != nil {
		return res, err
	}
	res.TotalAudience = input.TotalAudience
	res.ClearScore = quest.ClearScore
	for s := 0; s < 5; s++ {
		res.OpeningCards[s] = state.snapshotCard(s)
	}

	effIdx := 0
	for _, row := range orderedCharts {
		if row.Type == 0 {
			continue
		}
		var dec *SoloChartDecision
		if d, ok := input.Decisions[int64(row.Number)]; ok {
			dec = &d
		}
		cr := SoloChartResult{
			ChartNumber:   int64(row.Number),
			ChartType:     row.Type,
			AttributeType: state.chartAttributeType(row),
			Position:      row.Position,
		}
		mainSlot := int(row.Position) - 1

		// 1. Wake up migrated statuses if current chart is A/SP for that card.
		state.wakeHeldForChart(row.Type, mainSlot)

		// 2a. Pre-main / chart-start passive scan (includes LiveBonus, excludes winner/critical before_* passives).
		// Lock eligible main candidate beforehand so before_active/before_special passives trigger in strict order
		// and pre_main stamina drain does not disqualify an already-eligible main skill (P1-S5).
		var preMainSlot = -1
		var preChosen *soloSkillRuntime
		var preOK bool
		if row.Type == 2 || row.Type == 3 {
			wantCat := Integer(2)
			if row.Type == 3 {
				wantCat = 1
			}
			if cand, _, ok, _ := state.prepareMainCandidate(int(row.Position)-1, wantCat); ok {
				preMainSlot = int(row.Position) - 1
				preChosen = cand
				preOK = true
			}
		}
		var teamCrit, teamRec [2]bool
		state.chartRecoveredSlots = [2][]int32{}
		actedChart := make([][2]bool, len(state.cards))
		preCtx := state.triggerContext("pre_main", effIdx, row.Type, preMainSlot, false, teamCrit, teamRec)
		prePassives, err := state.runPassiveScan(preCtx, dec, input.TotalAudience, actedChart, soloTrigFilterExcludeBeforeCrit, &teamCrit, &teamRec)
		if err != nil {
			return res, err
		}
		cr.Passives = append(cr.Passives, prePassives...)

		// 2b & 3. Chart main action: Beat(1), Active(2), Special(3)
		if row.Type == 1 {
			beats, err := state.executeBeats(effIdx, beatRate, input.TotalAudience, dec, actedChart, &cr.Passives, &teamCrit, &teamRec)
			if err != nil {
				return res, err
			}
			cr.Beats = beats
			for _, b := range beats {
				if b.Critical {
					teamCrit[0] = true
				}
			}
		} else {
			wantCat := Integer(2)
			if row.Type == 3 {
				wantCat = 1
			}
			var chosen *soloSkillRuntime
			var ok bool
			if preOK && preChosen != nil && !state.hasProjectedStatus(mainSlot, 1004) &&
				preChosen.status.CoolTime == 0 && (preChosen.level.LimitCount == 0 || preChosen.status.RemainCount > 0) {
				chosen = preChosen
				ok = true
			} else {
				chosen, _, ok, _ = state.prepareMainCandidate(mainSlot, wantCat)
			}
			if !ok {
				if dec != nil && dec.Main != nil && dec.Main.Fired != nil && *dec.Main.Fired {
					return res, invalid("Decision", fmt.Sprintf("chart %d main decision forced fired=true when slot %d cannot activate", row.Number, mainSlot+1))
				}
				cr.Failures = []BattleSkillFailure{state.buildMainFailure(mainSlot, wantCat)}
				broke := !state.hasProjectedStatus(mainSlot, 10)
				if broke {
					state.combos[0] = 0
				}
				cr.MainComboBreak = broke
				cr.MainCards = state.snapshotAllCards()
				cr.MainUserCombos = state.combos
				cr.MainUserScores = state.userScores
			} else {
				mr, missed, mainFee, err := state.executeMainWithBeforePassives(effIdx, row.Type, mainSlot, chosen, dec, input.TotalAudience, actedChart, &cr.Passives, &teamCrit, &teamRec, preMainSlot == mainSlot)
				if err != nil {
					return res, err
				}
				if mr != nil {
					cr.MainSkill = mr
				} else if missed {
					cr.Failures = []BattleSkillFailure{{CardIndex: int32(mainSlot + 1), Type: BattleFailureMiss}}
					cr.MainStaminaFee = mainFee
					cr.MainComboBreak = !state.hasProjectedStatus(mainSlot, 10)
					cr.MainCards = state.snapshotAllCards()
					cr.MainUserCombos = state.combos
					cr.MainUserScores = state.userScores
				}
			}
		}

		// 4. End-of-chart continuous recovery, CT tick, and duration tick occur BEFORE post_main passives.
		tickRec := state.tickEndOfChart()
		for t := 0; t < 2; t++ {
			if tickRec[t] {
				teamRec[t] = true
			}
		}

		// 5. Post-main passive scan (after tick)
		postCtx := state.triggerContext("post_main", effIdx, row.Type, mainSlot, teamCrit[0], teamCrit, teamRec)
		postPassives, err := state.runPassiveScan(postCtx, dec, input.TotalAudience, actedChart, soloTrigFilterAll, &teamCrit, &teamRec)
		if err != nil {
			return res, err
		}
		cr.Passives = append(cr.Passives, postPassives...)

		cr.Combo = state.combos[0]
		cr.TotalScore = state.userScores[0]
		for s := 0; s < 5; s++ {
			cr.Cards[s] = state.snapshotCard(s)
		}
		res.Charts = append(res.Charts, cr)
		effIdx++
	}
	res.TotalScore = state.userScores[0]
	res.Cleared = state.userScores[0] >= quest.ClearScore
	copy(res.CardScores[:], state.cardScores[:5])
	return res, nil
}

func (s *soloLiveState) wakeHeldForChart(chartType Integer, mainSlot int) {
	if (chartType != 2 && chartType != 3) || mainSlot < 0 || mainSlot >= len(s.cards) {
		return
	}
	if chartType == 2 && len(s.heldBeforeA[mainSlot]) > 0 {
		s.active[mainSlot] = append(s.active[mainSlot], s.heldBeforeA[mainSlot]...)
		s.heldBeforeA[mainSlot] = nil
		s.reprojectCard(mainSlot)
	} else if chartType == 3 && len(s.heldBeforeSP[mainSlot]) > 0 {
		s.active[mainSlot] = append(s.active[mainSlot], s.heldBeforeSP[mainSlot]...)
		s.heldBeforeSP[mainSlot] = nil
		s.reprojectCard(mainSlot)
	}
}

func (s *soloLiveState) triggerContext(phase string, effIdx int, chartType Integer, mainSlot int, mainCrit bool, teamCrit, teamRec [2]bool) SoloTriggerContext {
	return SoloTriggerContext{
		Phase: phase, ChartIndex: effIdx, ChartType: chartType,
		MainActorSlot: mainSlot, MainCritical: mainCrit,
		TeamCritical: teamCrit, TeamRecovered: teamRec,
		RecoveredSlots:     s.chartRecoveredSlots,
		AnyCriticalOnChart: teamCrit[0], AnyRecoveredOnChart: teamRec[0],
		DeckCharacterIDs: s.charIDs, DeckCharacterRoles: s.roles,
		DeckInnateAttrs: s.innateAttrs, Lanes: s.lanes,
		FanEngagePermille: s.fanEngagePermil, MoodType: s.moodType, MusicID: s.quest.MusicID,
	}
}

func (s *soloLiveState) snapshotCard(slot int) SoloCardSnapshot {
	statuses := make([]OpeningSkillStatus, len(s.skills[slot]))
	for k, sk := range s.skills[slot] {
		statuses[k] = sk.status
	}
	return SoloCardSnapshot{
		CardIndex:     int32(slot + 1),
		Vocal:         s.cards[slot].Vocal,
		Dance:         s.cards[slot].Dance,
		Visual:        s.cards[slot].Visual,
		Stamina:       s.cards[slot].Stamina,
		SkillStatuses: statuses,
		Effects:       s.projectEffects(slot),
	}
}

func (s *soloLiveState) snapshotAllCards() []SoloCardSnapshot {
	out := make([]SoloCardSnapshot, len(s.cards))
	for i := range s.cards {
		out[i] = s.snapshotCard(i)
	}
	return out
}

func (s *soloLiveState) chartAttributeType(row TransitionMusicChart) Integer {
	if row.Type == 1 {
		return 0
	}
	switch row.Position {
	case 1:
		return s.quest.Position1AttributeType
	case 2:
		return s.quest.Position2AttributeType
	case 3:
		return s.quest.Position3AttributeType
	case 4:
		return s.quest.Position4AttributeType
	case 5:
		return s.quest.Position5AttributeType
	default:
		return 0
	}
}

func (s *soloLiveState) hasProjectedStatus(slot int, statusType int32) bool {
	if statusType == 0 {
		return false
	}
	for _, e := range s.active[slot] {
		if e.effect.StatusType == statusType && e.effect.RemainingCharts > 0 {
			return true
		}
	}
	return false
}

func (s *soloLiveState) hasAnyStatusInSet(slot int, set map[int32]bool) bool {
	for _, e := range s.active[slot] {
		if set[e.effect.StatusType] && e.effect.RemainingCharts > 0 {
			return true
		}
	}
	return false
}

// Only an opposing card's attribute reduction can reflect. The original caster
// still owns the skill detail and status reason after reflection.
func (s *soloLiveState) attributeDownRecipient(caster, target int) (int, error) {
	if caster < 0 || caster/5 == target/5 {
		return target, nil
	}
	if s.projectedStatusValue(target, 56) == 0 {
		return target, nil
	}
	if s.projectedStatusValue(caster, 56) > 0 {
		return 0, unsupported("SkillEfficacy 108", "an opposing attribute-down caster with reflection is outside the current MasterDB loadouts")
	}
	return caster, nil
}

func (s *soloLiveState) projectedStatusGrade(slot int, statusType int32) Integer {
	for _, e := range s.projectEffects(slot) {
		if e.StatusType == statusType {
			return e.Grade
		}
	}
	return 0
}

func (s *soloLiveState) projectedStatusValue(slot int, statusType int32) Integer {
	for _, e := range s.projectEffects(slot) {
		if e.StatusType == statusType {
			return e.Value
		}
	}
	return 0
}

func (s *soloLiveState) projectEffects(slot int) []OpeningStatusEffect {
	entries := s.active[slot]
	if len(entries) == 0 {
		return []OpeningStatusEffect{}
	}
	capReleaseBySrc := make(map[int32]Integer)
	capReleaseMax := make(map[int32]Integer)
	capTargetBySrc := make(map[int32]int32)
	for _, entry := range entries {
		if entry.mech.capTarget != 0 {
			srcSt := entry.effect.StatusType
			capTargetBySrc[srcSt] = entry.mech.capTarget
			capReleaseBySrc[srcSt] += entry.effect.Grade
			if entry.effect.MaxGrade > capReleaseMax[srcSt] {
				capReleaseMax[srcSt] = entry.effect.MaxGrade
			}
		}
	}
	capReleaseGrade := make(map[int32]Integer)
	for srcSt, sumG := range capReleaseBySrc {
		if maxG := capReleaseMax[srcSt]; maxG > 0 && sumG > maxG {
			sumG = maxG
		}
		capReleaseGrade[capTargetBySrc[srcSt]] += sumG
	}
	rows := make([]OpeningStatusEffect, 0, len(entries))
	pos := make(map[int32]int, len(entries))
	uncappedGrade := make(map[int32]Integer, len(entries))
	cappedLimit := make(map[int32]Integer, len(entries))
	for _, entry := range entries {
		st := entry.effect.StatusType
		idx := pos[st] - 1
		if idx < 0 {
			row := entry.effect
			if entry.appliedCapMax > 0 {
				if lim, exists := cappedLimit[st]; !exists || Integer(entry.appliedCapMax) < lim {
					cappedLimit[st] = Integer(entry.appliedCapMax)
				}
			} else {
				uncappedGrade[st] += entry.effect.Grade
			}
			capG := row.MaxGrade
			if relG := capReleaseGrade[st]; relG > 0 && row.LimitBreakMaxGrade > capG {
				capG += relG
				if capG > row.LimitBreakMaxGrade {
					capG = row.LimitBreakMaxGrade
				}
			}
			if lim, exists := cappedLimit[st]; exists && uncappedGrade[st] == 0 {
				if capG == 0 || lim < capG {
					capG = lim
				}
			} else if lim, exists := cappedLimit[st]; exists && uncappedGrade[st] > 0 && (capG == 0 || lim < capG) {
				if row.Grade > uncappedGrade[st] && row.Grade > lim {
					row.Grade = max(uncappedGrade[st], lim)
				}
			}
			if capG > 0 && row.Grade > capG {
				row.Grade = capG
			}
			ComputeSoloStatusValue(&row, entry.unit1)
			row.StatusReasons = []OpeningStatusReason{{CardIndex: entry.sourceCard, SkillIndex: entry.sourceSkill}}
			rows = append(rows, row)
			pos[st] = len(rows)
			continue
		}
		row := &rows[idx]
		if entry.appliedCapMax > 0 {
			if lim, exists := cappedLimit[st]; !exists || Integer(entry.appliedCapMax) < lim {
				cappedLimit[st] = Integer(entry.appliedCapMax)
			}
		} else {
			uncappedGrade[st] += entry.effect.Grade
		}
		capG := row.MaxGrade
		if relG := capReleaseGrade[st]; relG > 0 && row.LimitBreakMaxGrade > capG {
			capG += relG
			if capG > row.LimitBreakMaxGrade {
				capG = row.LimitBreakMaxGrade
			}
		}
		newG := row.Grade + entry.effect.Grade
		if capG > 0 && newG > capG {
			newG = capG
		}
		if lim, exists := cappedLimit[st]; exists && entry.appliedCapMax > 0 {
			allowed := max(uncappedGrade[st], lim)
			if newG > allowed {
				newG = allowed
			}
		}
		if entry.effect.LimitBreakMaxGrade > row.LimitBreakMaxGrade {
			row.LimitBreakMaxGrade = entry.effect.LimitBreakMaxGrade
		}
		row.Grade = newG
		ComputeSoloStatusValue(row, entry.unit1)
		row.StatusReasons = append(row.StatusReasons, OpeningStatusReason{CardIndex: entry.sourceCard, SkillIndex: entry.sourceSkill})
	}
	// Apply active Status 1008 (Battle strength grade limit) retroactively across all active strength statuses.
	if s.isBattle {
		if idx1008 := pos[1008]; idx1008 > 0 {
			limVal := rows[idx1008-1].Value
			if limVal > 0 {
				for i := range rows {
					st := rows[i].StatusType
					if s.master.StrengthSt[st] && rows[i].MaxGrade > 0 {
						limCap := battleStrengthGradeCap(rows[i].MaxGrade, limVal)
						if rows[i].Grade > limCap {
							rows[i].Grade = limCap
							unit1 := Integer(0)
							for _, entry := range entries {
								if entry.effect.StatusType == st {
									unit1 = entry.unit1
									break
								}
							}
							ComputeSoloStatusValue(&rows[i], unit1)
						}
					}
				}
			}
		}
	}
	// Apply additive amplifiers cleanly once per aggregated amplifier StatusType.
	ampTargets := make(map[int32]int32, len(entries))
	for _, entry := range entries {
		if entry.mech.ampTarget != 0 {
			ampTargets[entry.effect.StatusType] = entry.mech.ampTarget
		}
	}
	for ampIdx, ampRow := range rows {
		if tgtSt := ampTargets[ampRow.StatusType]; tgtSt != 0 {
			if tgtIdx := pos[tgtSt]; tgtIdx > 0 && tgtIdx-1 != ampIdx {
				rows[tgtIdx-1].Value += ampRow.Value
				rows[tgtIdx-1].Value2 += ampRow.Value2
			}
		}
	}
	return rows
}

func (s *soloLiveState) reprojectCard(slot int) {
	effects := s.projectEffects(slot)
	byType := make(map[int32]OpeningStatusEffect, len(effects))
	for _, e := range effects {
		byType[e.StatusType] = e
	}
	var next [3]Integer
	for attr := 0; attr < 3; attr++ {
		up := byType[int32(attr+1)].Value
		down := byType[int32(attr+1001)].Value
		boostStatus := [...]int32{19, 18, 20}[attr]
		boost := byType[boostStatus].Value
		base := s.baseAttr[slot][attr]
		factor := int64(1000) + int64(up) - int64(down) + int64(boost)
		if factor < 0 {
			factor = 0
		}
		val := (int64(base) * factor) / 1000
		next[attr] = Integer(val)
	}
	s.cards[slot].Dance = next[0]
	s.cards[slot].Vocal = next[1]
	s.cards[slot].Visual = next[2]
}

func (s *soloLiveState) staminaConsumptionFactor(slot int) Integer {
	effects := s.projectEffects(slot)
	factor := Integer(1000)
	for _, e := range effects {
		switch e.StatusType {
		case 9:
			factor -= e.Value
		case 1005:
			factor += e.Value
		case 18, 19, 20:
			factor += e.Value2
		}
	}
	if factor < 0 {
		factor = 0
	}
	return factor
}

func (s *soloLiveState) staminaFee(slot int, level TransitionSkillLevel) Integer {
	base := level.Stamina
	if level.StaminaPermille > 0 {
		base += (level.StaminaPermille * s.maxStamina[slot]) / 1000
	}
	if base <= 0 {
		return 0
	}
	w := s.quest.SkillStaminaWeightPermil
	if w <= 0 {
		w = 1000
	}
	// Two-step integer floor matching server arithmetic cleanly:
	// step1 = floor(base * skillStaminaWeightPermil / 1000)
	// fee   = floor(step1 * factor / 1000)
	factor := s.staminaConsumptionFactor(slot)
	step1 := base * w / 1000
	return step1 * factor / 1000
}

func (s *soloLiveState) checkProbability(prob Integer, slot int, explicit *bool) bool {
	if explicit != nil {
		return *explicit
	}
	if prob >= 1000 {
		return true
	}
	rateUp := Integer(0)
	for _, e := range s.projectEffects(slot) {
		if e.StatusType == 13 {
			rateUp += e.Value
		}
	}
	eff := prob * (1000 + rateUp) / 1000
	return Integer(s.rng.Intn(1000)) < eff
}

// checkMainSkillProbability evaluates Main Skill (A/SP) activation probability using CalcSkillRate
// (OccupationRate * Mental / (MentalThreshold * Pressure/1000) + Status13/1000) when autonomous.
func (s *soloLiveState) checkMainSkillProbability(slot int, prob Integer, totalAud Integer, explicit *bool) bool {
	if explicit != nil {
		return *explicit
	}
	if s.quest.MentalThreshold <= 0 {
		return s.checkProbability(prob, slot, nil)
	}
	press := Integer(1000)
	if s.quest.QuestPressureID != "" {
		if pw, ok := s.master.QuestPressures[s.quest.QuestPressureID]; ok && pw > 0 {
			press = pw
		}
	}
	rateUp := Integer(0)
	for _, e := range s.projectEffects(slot) {
		if e.StatusType == 13 {
			rateUp += e.Value
		}
	}
	// Exact integer ppm scale (1_000_000 == 100.0000%) with zero float rounding.
	num := new(big.Int).Mul(big.NewInt(int64(s.cards[slot].Mental)), big.NewInt(1_000_000_000))
	den := new(big.Int).Mul(big.NewInt(int64(s.quest.MentalThreshold)), big.NewInt(int64(press)))
	if s.quest.MaxCapacity > 0 && totalAud > 0 && totalAud < s.quest.MaxCapacity {
		num.Mul(num, big.NewInt(int64(totalAud)))
		den.Mul(den, big.NewInt(int64(s.quest.MaxCapacity)))
	}
	basePpm := new(big.Int).Quo(num, den)
	totalPpm := new(big.Int).Add(basePpm, new(big.Int).Mul(big.NewInt(int64(rateUp)), big.NewInt(1000)))
	if prob < 1000 {
		totalPpm.Mul(totalPpm, big.NewInt(int64(prob)))
		totalPpm.Quo(totalPpm, big.NewInt(1000))
	}
	if totalPpm.Cmp(big.NewInt(1_000_000)) >= 0 {
		return true
	}
	if totalPpm.Sign() <= 0 {
		return false
	}
	return s.rng.Int63n(1_000_000) < totalPpm.Int64()
}

func (s *soloLiveState) checkCritical(slot int, explicit *bool) bool {
	if explicit != nil {
		return *explicit
	}
	rateUp := Integer(0)
	for _, e := range s.projectEffects(slot) {
		if e.StatusType == 7 {
			rateUp += e.Value
		}
	}
	tCrit := s.criticalThreshold
	if tCrit <= 0 && s.quest.MentalThreshold > 0 {
		tCrit = s.quest.MentalThreshold
		if tCrit > 3150 {
			tCrit = 3150
		}
	}
	if tCrit > 0 {
		// Exact rational critical probability law (Beat / A / SP):
		// p = min(1.0, min(0.5, Technique / (20 * T_crit)) + Status7 / 1000)
		// Common denominator D = 20_000 * T_crit (zero float).
		d := new(big.Int).Mul(big.NewInt(20000), big.NewInt(int64(tCrit)))
		baseNum := new(big.Int).Mul(big.NewInt(int64(s.cards[slot].Technique)), big.NewInt(1000))
		if baseNum.Sign() < 0 {
			baseNum.SetInt64(0)
		}
		halfD := new(big.Int).Mul(big.NewInt(10000), big.NewInt(int64(tCrit)))
		if baseNum.Cmp(halfD) > 0 {
			baseNum.Set(halfD)
		}
		st7Num := new(big.Int).Mul(big.NewInt(int64(rateUp)), new(big.Int).Mul(big.NewInt(20), big.NewInt(int64(tCrit))))
		totalNum := new(big.Int).Add(baseNum, st7Num)
		if totalNum.Cmp(d) >= 0 {
			return true
		}
		if totalNum.Sign() <= 0 {
			return false
		}
		if d.IsInt64() {
			return s.rng.Int63n(d.Int64()) < totalNum.Int64()
		}
		ppm := new(big.Int).Quo(new(big.Int).Mul(totalNum, big.NewInt(1_000_000_000)), d).Int64()
		return s.rng.Int63n(1_000_000_000) < ppm
	}
	// Synthetic fallback when both CriticalThreshold and MentalThreshold are 0:
	// 500‰ base cap + additive Status 7 up to 1000‰.
	basePermil := s.cards[slot].Technique / 50
	if basePermil < 0 {
		basePermil = 0
	}
	if basePermil > 500 {
		basePermil = 500
	}
	probPermil := basePermil + rateUp
	if probPermil >= 1000 {
		return true
	}
	if probPermil <= 0 {
		return false
	}
	return Integer(s.rng.Intn(1000)) < probPermil
}

func (s *soloLiveState) drawPermilChecked(explicit Integer, hasExplicit bool) (Integer, error) {
	if err := validateDrawPermilValue(explicit, hasExplicit); err != nil {
		return 0, err
	}
	if hasExplicit || explicit != 0 {
		return explicit, nil
	}
	// Exact rounded continuous Uniform(950.0, 1050.0): p(950)=p(1050)=1/200, p(951..1049)=1/100.
	return Integer(950 + (s.rng.Intn(200)+1)/2), nil
}

func resolveCardAudiences(role string, slice []Integer, explicit bool) ([]Integer, error) {
	for _, v := range slice {
		if v < 0 {
			return nil, invalid(role, "negative card_audiences entry")
		}
	}
	if hasEffectiveCardAudiences(slice, explicit) {
		return slices.Clone(slice), nil
	}
	return nil, nil
}

func (s *soloLiveState) seatAudience(slot int, totalAud Integer) Integer {
	if slot >= 0 && slot < len(s.cardAudiences) {
		return s.cardAudiences[slot]
	}
	if len(s.cards) == 0 {
		return 0
	}
	return totalAud / Integer(len(s.cards))
}

func (s *soloLiveState) audienceWeightsAndDirectBonus(slot int, totalAud Integer, scoreSeats []Integer) ([]Integer, Integer, Integer) {
	n := len(s.cards)
	var directBonus Integer
	deltas := make([]Integer, n)
	for j := 0; j < n; j++ {
		delta := Integer(0)
		for _, e := range s.projectEffects(j) {
			switch e.StatusType {
			case 11:
				delta += e.Value
				if j == slot {
					directBonus += e.Value2
				}
			case 1006:
				delta -= e.Value
				if j != slot {
					directBonus += e.Value2
				}
			}
		}
		deltas[j] = delta
	}

	w := make([]Integer, n)
	var sumW Integer
	for j := 0; j < n; j++ {
		seat := s.seatAudience(j, totalAud)
		if scoreSeats != nil {
			seat = scoreSeats[j]
		}
		wj := seat * (1000 + deltas[j])
		if wj < 0 {
			wj = 0
		}
		w[j] = wj
		sumW += wj
	}
	return w, sumW, directBonus
}

func (s *soloLiveState) audienceFactor(slot int, totalAud Integer) (Integer, Integer) {
	if s.battleScoreSeats != nil {
		totalAud = s.battleScoreAudienceTotal
	}
	w, sumW, directBonus := s.audienceWeightsAndDirectBonus(slot, totalAud, s.battleScoreSeats)
	var effSeat Integer
	if totalAud > 0 && sumW > 0 && sumW != totalAud*1000 {
		num := new(big.Int).Mul(big.NewInt(int64(w[slot])), big.NewInt(int64(totalAud)))
		den := big.NewInt(int64(sumW))
		num.Add(num, new(big.Int).Sub(den, big.NewInt(1)))
		effSeat = Integer(new(big.Int).Quo(num, den).Int64())
	} else {
		effSeat = w[slot] / 1000
	}
	if effSeat < 0 {
		effSeat = 0
	}
	best := Integer(1000)
	bestAmt := Integer(-1)
	for _, row := range s.master.AudienceAdv {
		if row.ID == s.quest.AudienceAdvantageID && row.AudienceAmount <= effSeat && row.AudienceAmount > bestAmt {
			bestAmt = row.AudienceAmount
			best = row.AdvantagePermille
		}
	}
	return best, directBonus
}

func (s *soloLiveState) comboFactor(slot int) Integer {
	id := s.master.Musics[s.quest.MusicID].ComboAdvantageID
	teamCombo := s.combos[slot/5]
	best := Integer(1000)
	bestC := Integer(-1)
	for _, row := range s.master.ComboAdvantages {
		if (id == "" || row.ID == id) && row.ComboCount <= teamCombo && row.ComboCount > bestC {
			bestC = row.ComboCount
			best = row.AdvantagePermille
		}
	}
	var comboUp Integer
	for _, e := range s.projectEffects(slot) {
		if e.StatusType == 16 {
			comboUp += e.Value
		}
	}
	if comboUp > 0 {
		best = comboScoreFactorWithUp(best, comboUp)
	}
	return best
}

func (s *soloLiveState) skillCooldownDuration(slot int, sk *soloSkillRuntime) Integer {
	ct := sk.level.CoolTime
	if slot >= 0 && slot < len(s.cards) && sk.status.SkillIndex >= 1 && sk.status.SkillIndex <= 3 {
		ct -= s.cards[slot].SkillCoolTimeReduction[sk.status.SkillIndex-1]
		if ct < 0 {
			ct = 0
		}
	}
	return ct
}

const (
	soloTrigFilterAll = iota
	soloTrigFilterExcludeBeforeCrit
	soloTrigFilterOnlyBeforeCrit
)

func battleStrengthGradeCap(maxGrade, restrictionPermille Integer) Integer {
	return maxGrade * max(0, 1000-restrictionPermille) / 1000
}

func extendStatusDuration(effect *OpeningStatusEffect, extra Integer) error {
	if extra > math.MaxInt32-Integer(effect.RemainingCharts) {
		return invalid("status duration", "extended remaining beat count exceeds int32")
	}
	effect.RemainingCharts += int32(extra)
	return nil
}

// Strength modifiers are nonnegative, including those supplied through the Go and JSON inputs.
func addStrengthModifier(value, bonus Integer) Integer {
	return value + min(bonus, math.MaxInt64-value)
}

func (s *soloLiveState) photoGradeAtGrant(slot int, effect OpeningStatusEffect, bonus Integer) Integer {
	if s.isBattle && effect.MaxGrade > 0 {
		if restriction := s.projectedStatusValue(slot, 1008); restriction > 0 {
			// Skill grades still recover when 1008 ends. Only the new photo bonus
			// uses the room left after existing grades and this skill's base grant.
			room := battleStrengthGradeCap(effect.MaxGrade, restriction) - s.projectedStatusGrade(slot, effect.StatusType)
			bonus = min(bonus, max(0, room-effect.Grade))
		}
	}
	return addStrengthModifier(effect.Grade, bonus)
}

func (s *soloLiveState) strengthModifiersFor(slot int, effectType int64, statusType int32) Integer {
	if slot < 0 || slot >= len(s.cards) {
		return 0
	}
	var sum Integer
	for _, sm := range s.cards[slot].StrengthModifiers {
		if sm.EffectType == effectType && sm.StatusEffectType == statusType {
			sum = addStrengthModifier(sum, sm.Value)
		}
	}
	return sum
}

func (s *soloLiveState) runLiveBonusScan(ctx SoloTriggerContext, dec *SoloChartDecision, totalAud Integer, teamRec *[2]bool, onlyRecovered bool) ([]SoloSkillResult, error) {
	if ctx.Phase != "pre_main" && ctx.Phase != "post_main" {
		return nil, nil
	}
	var results []SoloSkillResult
	for team := 0; team < 2; team++ {
		cardIdx := int32(999 + team)
		for idx := range s.liveBonus[team] {
			sk := &s.liveBonus[team][idx]
			if sk.status.CoolTime > 0 || (sk.level.LimitCount > 0 && sk.status.RemainCount <= 0) {
				continue
			}
			c := ctx
			c.ActorSlot = -1
			c.ActorTeam = team
			var trigMatched bool
			var trigSlots []int32
			if sk.level.TriggerID == "" {
				if onlyRecovered {
					continue
				}
				if ctx.Phase == "pre_main" && ctx.ChartIndex > 0 && (ctx.ChartType == 2 || ctx.ChartType == 3) && ctx.MainActorSlot < 0 {
					continue
				}
				trigMatched = true
			} else {
				if ctx.Phase == "pre_main" && ctx.MainActorSlot >= 0 {
					continue
				}
				tr, ok := s.master.Triggers[sk.level.TriggerID]
				if !ok {
					return nil, invalid("SkillTrigger", "missing trigger "+sk.level.TriggerID+" on LiveBonus "+sk.skill.ID)
				}
				isRecTrig := tr.Type == 26
				if onlyRecovered != isRecTrig {
					continue
				}
				if soloPassiveTriggerMatchesPhase(tr, ctx.ChartIndex, ctx.Phase) {
					trigMatched, trigSlots = evaluateSoloTrigger(tr, c, s, s.master)
				}
			}
			if !trigMatched {
				continue
			}
			var draw Integer
			var hasDraw bool
			var detailDraws map[int32]Integer
			if dec != nil {
				for i := range dec.Passives {
					d := &dec.Passives[i]
					if d.CardIndex == cardIdx && d.SkillIndex == sk.status.SkillIndex && d.Phase == ctx.Phase {
						draw, hasDraw, detailDraws = d.DrawPermil, d.hasDrawPermil, d.DetailDrawPermils
						break
					}
				}
			}
			c.TriggeredSlots = trigSlots
			details, _, rec, err := s.applySkillDetailsFull(3, -1, sk.status.SkillIndex, sk.level, sk.parsed, c, 0, false, draw, hasDraw, detailDraws, totalAud)
			if err != nil {
				return nil, err
			}
			if sk.level.LimitCount > 0 && sk.status.RemainCount > 0 {
				sk.status.RemainCount--
			}
			if sk.level.LimitCount == 0 || sk.status.RemainCount > 0 {
				sk.status.CoolTime = sk.level.CoolTime
			} else {
				sk.status.CoolTime = 0
			}
			if rec {
				teamRec[team] = true
			}
			results = append(results, SoloSkillResult{
				Phase: ctx.Phase, CardIndex: cardIdx, SkillIndex: sk.status.SkillIndex,
				SkillID: sk.skill.ID, Activated: true, IsComboBreak: false,
				UserCombos: s.combos, UserScores: s.userScores, Cards: s.snapshotAllCards(),
				Details: details,
			})
		}
	}
	return results, nil
}

func (s *soloLiveState) scanCardPassives(ctx SoloTriggerContext, order []int, dec *SoloChartDecision, totalAud Integer, actedChart [][2]bool, trigFilter int, onlyRecovered bool, teamCrit, teamRec *[2]bool) ([]SoloSkillResult, error) {
	var results []SoloSkillResult
	for _, slot := range order {
		if s.hasProjectedStatus(slot, 1009) {
			continue
		}
		team := slot / 5
		for idx := range s.skills[slot] {
			sk := &s.skills[slot][idx]
			if sk.skill.CategoryType != 3 || sk.status.CoolTime > 0 {
				continue
			}
			kindIdx := 0
			if sk.status.SkillIndex >= 1000 {
				kindIdx = 1
			}
			if actedChart[slot][kindIdx] {
				continue
			}
			if sk.level.LimitCount > 0 && sk.status.RemainCount <= 0 {
				continue
			}
			var trigMatched bool
			var trigSlots []int32
			c := ctx
			c.ActorSlot = slot
			c.ActorTeam = team
			if sk.level.TriggerID == "" {
				if onlyRecovered {
					continue
				}
				if ctx.Phase == "pre_main" && ctx.ChartIndex > 0 && (ctx.ChartType == 2 || ctx.ChartType == 3) && ctx.MainActorSlot < 0 {
					continue
				}
				trigMatched = ctx.Phase != "after_opp_active"
			} else {
				tr, ok := s.master.Triggers[sk.level.TriggerID]
				if !ok {
					return nil, invalid("SkillTrigger", "missing trigger "+sk.level.TriggerID+" on skill "+sk.skill.ID)
				}
				if onlyRecovered {
					if tr.Type != 26 {
						continue
					}
				} else if ctx.Phase == "post_main" && tr.Type == 26 {
					continue
				}
				isBeforeCrit := tr.Type == 7 || tr.Type == 8
				if trigFilter == soloTrigFilterExcludeBeforeCrit && isBeforeCrit {
					continue
				}
				if trigFilter == soloTrigFilterOnlyBeforeCrit && !isBeforeCrit {
					continue
				}
				if !soloPassiveTriggerMatchesPhase(tr, ctx.ChartIndex, ctx.Phase) {
					continue
				}
				trigMatched, trigSlots = evaluateSoloTrigger(tr, c, s, s.master)
			}
			if !trigMatched {
				continue
			}
			fee := s.staminaFee(slot, sk.level)
			if s.cards[slot].Stamina < fee {
				continue
			}
			var pdec *SoloPassiveDecision
			if dec != nil {
				for i := range dec.Passives {
					d := &dec.Passives[i]
					if d.CardIndex == int32(slot+1) && d.SkillIndex == sk.status.SkillIndex && d.Phase == ctx.Phase {
						pdec = d
						break
					}
				}
			}
			var actPtr, critPtr *bool
			var draw, impDraw Integer
			var hasDraw, hasImpDraw bool
			var detailDraws map[int32]Integer
			if pdec != nil {
				actPtr, critPtr = pdec.Activated, pdec.Critical
				draw, hasDraw, detailDraws = pdec.DrawPermil, pdec.hasDrawPermil, pdec.DetailDrawPermils
				if pdec.hasImplicitDraw || pdec.ImplicitDrawPermil != 0 {
					impDraw, hasImpDraw = pdec.ImplicitDrawPermil, true
				} else {
					impDraw, hasImpDraw = draw, hasDraw
				}
			}
			if !s.checkProbability(sk.level.ProbabilityPermille, slot, actPtr) {
				continue
			}
			if err := validateDrawPermilValue(draw, hasDraw); err != nil {
				return nil, err
			}
			if err := validateDrawPermilValue(impDraw, hasImpDraw); err != nil {
				return nil, err
			}
			s.actCounts[slot]++
			actedChart[slot][kindIdx] = true
			s.cards[slot].Stamina -= fee
			s.cumStaminaPaid[slot] += fee
			// Passives never critical hit in autonomous mode (0 / 109,127 observed on server).
			crit := false
			if critPtr != nil {
				crit = *critPtr
			}
			if crit {
				teamCrit[team] = true
			}
			if sk.level.LimitCount > 0 && sk.status.RemainCount > 0 {
				sk.status.RemainCount--
			}

			cCtx := c
			cCtx.TriggeredSlots = trigSlots
			cCtx.MainCritical = crit
			var preImplicitScore Integer
			var preImplicitDrawPermil Integer
			var preImplicitDrawGroup string
			var preImplicitDrawScores []Integer
			hasStatus23Implicit := false
			for _, ef := range s.projectEffects(slot) {
				if ef.StatusType == 23 && ef.Value > 0 {
					hasStatus23Implicit = true
					impPermil, err := s.drawPermilChecked(impDraw, hasImpDraw)
					if err != nil {
						return nil, err
					}
					impPe := soloParsedEfficacy{
						category:     soloCatScore,
						efficacy:     openingEfficacy{Type: 1},
						ratePermille: ef.Value,
					}
					sc, err := s.computeSkillDetailScore(3, slot, sk.level, impPe, cCtx, fee, crit, impPermil, totalAud)
					if err != nil {
						return nil, err
					}
					preImplicitScore = sc
					preImplicitDrawPermil = impPermil
					preImplicitDrawGroup = "implicit"
					if s.includeDrawSpectrum {
						preImplicitDrawScores = make([]Integer, 101)
						for k := 0; k <= 100; k++ {
							dsc, err := s.computeSkillDetailScore(3, slot, sk.level, impPe, cCtx, fee, crit, Integer(950+k), totalAud)
							if err != nil {
								return nil, err
							}
							preImplicitDrawScores[k] = dsc
						}
					}
					break
				}
			}
			if pdec != nil && pdec.hasImplicitDraw && !hasStatus23Implicit {
				return nil, invalid("Decision", fmt.Sprintf("passive (%d,%d) specifies implicit_draw_permille without active Status 23", slot+1, sk.status.SkillIndex))
			}
			details, totalSc, rec, err := s.applySkillDetailsFull(3, slot, sk.status.SkillIndex, sk.level, sk.parsed, cCtx, fee, crit, draw, hasDraw, detailDraws, totalAud)
			if err != nil {
				return nil, err
			}
			if preImplicitScore > 0 {
				totalSc += preImplicitScore
				s.cardScores[slot] += preImplicitScore
				s.userScores[team] += preImplicitScore
			}
			if sk.level.LimitCount == 0 || sk.status.RemainCount > 0 {
				sk.status.CoolTime = s.skillCooldownDuration(slot, sk)
			} else {
				sk.status.CoolTime = 0
			}
			if rec {
				teamRec[team] = true
			}
			results = append(results, SoloSkillResult{
				Phase: ctx.Phase, CardIndex: int32(slot + 1), SkillIndex: sk.status.SkillIndex,
				SkillID: sk.skill.ID, Activated: true, Critical: crit, IsComboBreak: false, StaminaFee: fee,
				Score: totalSc, ImplicitScore: preImplicitScore, ImplicitDrawPermil: preImplicitDrawPermil,
				ImplicitDrawGroup: preImplicitDrawGroup, ImplicitDrawScores: preImplicitDrawScores,
				UserCombos: s.combos, UserScores: s.userScores, Cards: s.snapshotAllCards(),
				Details: details,
			})
		}
	}
	return results, nil
}

func (s *soloLiveState) runPassiveScan(ctx SoloTriggerContext, dec *SoloChartDecision, totalAud Integer, actedChart [][2]bool, trigFilter int, teamCrit, teamRec *[2]bool) ([]SoloSkillResult, error) {
	n := len(s.cards)
	order := make([]int, n)
	for i := 0; i < n; i++ {
		order[i] = i
	}
	slices.SortStableFunc(order, func(a, b int) int {
		if s.cards[a].Mental != s.cards[b].Mental {
			return cmp.Compare(s.cards[b].Mental, s.cards[a].Mental)
		}
		return cmp.Compare(a, b)
	})
	var results []SoloSkillResult

	if trigFilter != soloTrigFilterOnlyBeforeCrit && (ctx.Phase == "pre_main" || ctx.Phase == "post_main") {
		lbRes, err := s.runLiveBonusScan(ctx, dec, totalAud, teamRec, false)
		if err != nil {
			return nil, err
		}
		results = append(results, lbRes...)
	}

	cardRes, err := s.scanCardPassives(ctx, order, dec, totalAud, actedChart, trigFilter, false, teamCrit, teamRec)
	if err != nil {
		return nil, err
	}
	results = append(results, cardRes...)

	if trigFilter != soloTrigFilterOnlyBeforeCrit && ctx.Phase == "post_main" {
		recCtx := ctx
		recCtx.TeamRecovered = *teamRec
		recCtx.RecoveredSlots = s.chartRecoveredSlots
		recCtx.AnyRecoveredOnChart = teamRec[0]
		lbRecRes, err := s.runLiveBonusScan(recCtx, dec, totalAud, teamRec, true)
		if err != nil {
			return nil, err
		}
		results = append(results, lbRecRes...)
		recCtx.TeamRecovered = *teamRec
		recCtx.RecoveredSlots = s.chartRecoveredSlots
		recCtx.AnyRecoveredOnChart = teamRec[0]
		cardRecRes, err := s.scanCardPassives(recCtx, order, dec, totalAud, actedChart, trigFilter, true, teamCrit, teamRec)
		if err != nil {
			return nil, err
		}
		results = append(results, cardRecRes...)
	}
	return results, nil
}

func soloPassiveTriggerMatchesPhase(tr PlainSkillDetailTrigger, chartIdx int, phase string) bool {
	if tr.Type == 43 {
		return phase == "after_opp_active"
	}
	if phase == "after_opp_active" {
		return false
	}
	switch tr.Type {
	case 1, 2, 5, 6, 7, 8, 37:
		return phase == "pre_main"
	case 13: // stamina_higher-100 can evaluate pre_main on chart > 0; others post_main
		if tr.ID == "tg-stamina_higher-100" && chartIdx > 0 {
			return phase == "pre_main"
		}
		return phase == "post_main"
	default:
		return phase == "post_main"
	}
}

func (s *soloLiveState) executeBeats(
	effIdx int,
	beatRate Integer,
	totalAud Integer,
	dec *SoloChartDecision,
	actedChart [][2]bool,
	passives *[]SoloSkillResult,
	teamCrit, teamRec *[2]bool,
) ([]SoloBeatResult, error) {
	n := len(s.cards)
	results := make([]SoloBeatResult, 0, n)
	if beatRate <= 0 {
		return results, nil
	}
	for slot := 0; slot < n; slot++ {
		crit := false
		var draw Integer
		var hasDraw bool
		foundDec := false
		if dec != nil {
			for _, bd := range dec.Beats {
				if bd.CardIndex == int32(slot+1) {
					crit = bd.Critical
					draw = bd.DrawPermil
					hasDraw = bd.hasDrawPermil
					foundDec = true
					break
				}
			}
		}
		if !foundDec {
			crit = s.checkCritical(slot, nil)
		}
		if crit && passives != nil {
			critCtx := s.triggerContext("pre_main", effIdx, 1, slot, true, *teamCrit, *teamRec)
			bcPassives, err := s.runPassiveScan(critCtx, dec, totalAud, actedChart, soloTrigFilterOnlyBeforeCrit, teamCrit, teamRec)
			if err != nil {
				return nil, err
			}
			for i := range bcPassives {
				bcPassives[i].BeforeBeatCardIndex = int32(slot + 1)
			}
			*passives = append(*passives, bcPassives...)
		}
		dPermil, err := s.drawPermilChecked(draw, hasDraw)
		if err != nil {
			return nil, err
		}
		effs := s.projectEffects(slot)
		var rtScore, rtBeat, rtCrit Integer
		for _, e := range effs {
			switch e.StatusType {
			case 4:
				rtScore += e.Value
			case 5:
				rtBeat += e.Value
			case 8:
				rtCrit += e.Value
			case 57:
				// The icon can remain active when the card cannot pay for this beat.
				if e.Value2 > 0 && s.cards[slot].Stamina >= e.Value2 {
					s.cards[slot].Stamina -= e.Value2
					s.cumStaminaPaid[slot] += e.Value2
					rtBeat += e.Value
				}
			}
		}
		audBase, audDelta := s.audienceFactor(slot, totalAud)
		team := slot / 5
		cIn := BeatScoreCandidateInput{
			RuleVersion: BeatScoreCandidateRuleVersion,
			Parameters:  BeatScoreVector{Dance: s.cards[slot].Dance, Vocal: s.cards[slot].Vocal, Visual: s.cards[slot].Visual},
			QuestWeightsPermille: BeatScoreVector{
				Dance: s.quest.BeatDanceWeightPermil, Vocal: s.quest.BeatVocalWeightPermil, Visual: s.quest.BeatVisualWeightPermil,
			},
			RatePermille:                 beatRate,
			StaticBeatBonusPermille:      s.cards[slot].StaticBeatBonus,
			RuntimeScoreBonusPermille:    rtScore,
			RuntimeBeatBonusPermille:     rtBeat,
			RuntimeAudienceDeltaPermille: audDelta,
			AudienceAdvantagePermille:    audBase,
			ComboAdvantagePermille:       s.comboFactor(slot),
			PriorCombo:                   s.combos[team],
			CriticalBonusPermille:        s.cards[slot].StaticCritBonus,
			RuntimeCriticalBonusPermille: rtCrit,
			FlatAdd:                      s.cards[slot].StaticFlatBeatAdd,
		}
		charAdv := s.characterAdvantageFactor(slot)
		sc, err := s.computeBeatScoreDirect(cIn, crit, charAdv, dPermil)
		if err != nil {
			return nil, err
		}
		var drawScores []Integer
		if s.includeDrawSpectrum {
			drawScores = make([]Integer, 101)
			for k := 0; k <= 100; k++ {
				dsc, err := s.computeBeatScoreDirect(cIn, crit, charAdv, Integer(950+k))
				if err != nil {
					return nil, err
				}
				drawScores[k] = dsc
			}
		}
		results = append(results, SoloBeatResult{CardIndex: int32(slot + 1), Critical: crit, Score: sc, DrawPermil: dPermil, DrawScores: drawScores})
	}
	// Credit all beat scores to userScores/cardScores together after beat evaluation completes,
	// matching live server totalScore snapshots on beat-interleaved before_critical passives.
	for _, b := range results {
		slot := int(b.CardIndex - 1)
		s.userScores[slot/5] += b.Score
		s.cardScores[slot] += b.Score
	}
	s.combos[0]++
	if s.isBattle {
		s.combos[1]++
	}
	return results, nil
}

func (s *soloLiveState) computeBeatScoreDirect(in BeatScoreCandidateInput, crit bool, charAdv, draw Integer) (Integer, error) {
	bonus := int64(1000) + int64(in.StaticBeatBonusPermille) + int64(in.RuntimeScoreBonusPermille) + int64(in.RuntimeBeatBonusPermille)
	critF := int64(1000)
	if crit {
		critF = int64(1500) + int64(in.CriticalBonusPermille) + int64(in.RuntimeCriticalBonusPermille)
	}
	base := new(big.Int)
	for _, comp := range [][2]Integer{
		{in.Parameters.Dance, in.QuestWeightsPermille.Dance},
		{in.Parameters.Vocal, in.QuestWeightsPermille.Vocal},
		{in.Parameters.Visual, in.QuestWeightsPermille.Visual},
	} {
		p := new(big.Int).Mul(big.NewInt(int64(comp[0])), big.NewInt(int64(comp[1])))
		base.Add(base, p.Quo(p, big.NewInt(1000)))
	}
	aud := int64(in.AudienceAdvantagePermille) + int64(in.RuntimeAudienceDeltaPermille)
	if charAdv != 1000 {
		return floorPermilleProductWithFlat(BeatScoreCandidateRuleVersion, base, in.FlatAdd, int64(in.RatePermille),
			aud, int64(in.ComboAdvantagePermille), bonus, critF, int64(charAdv), int64(draw))
	}
	return floorPermilleProductWithFlat(BeatScoreCandidateRuleVersion, base, in.FlatAdd, int64(in.RatePermille),
		aud, int64(in.ComboAdvantagePermille), bonus, critF, int64(draw))
}

func (s *soloLiveState) prepareMainCandidate(slot int, wantCat Integer) (*soloSkillRuntime, Integer, bool, int32) {
	if s.hasProjectedStatus(slot, 1004) {
		return nil, 0, false, 0
	}
	var hasCat bool
	var firstReady *soloSkillRuntime
	var firstReadyFee Integer
	for i := range s.skills[slot] {
		sk := &s.skills[slot][i]
		if sk.skill.CategoryType != wantCat {
			continue
		}
		hasCat = true
		if sk.status.CoolTime > 0 || (sk.level.LimitCount > 0 && sk.status.RemainCount <= 0) {
			continue
		}
		fee := s.staminaFee(slot, sk.level)
		if firstReady == nil {
			firstReady, firstReadyFee = sk, fee
		}
		if s.cards[slot].Stamina >= fee {
			return sk, fee, true, 0
		}
	}
	if firstReady != nil {
		return firstReady, firstReadyFee, false, 0
	}
	if !hasCat {
		return nil, 0, false, 4 // NotHaveSkill
	}
	return nil, 0, false, 0
}

func (s *soloLiveState) buildMainFailure(slot int, wantCat Integer) BattleSkillFailure {
	if s.hasProjectedStatus(slot, 1004) {
		return BattleSkillFailure{CardIndex: int32(slot + 1), Type: BattleFailureInSkillImpossibleEffect}
	}
	var hasCat bool
	var each []int32
	for i := range s.skills[slot] {
		sk := &s.skills[slot][i]
		if sk.skill.CategoryType != wantCat {
			each = append(each, BattleFailureNotHaveSkill)
			continue
		}
		hasCat = true
		if sk.status.CoolTime > 0 {
			each = append(each, BattleFailureInCoolTime)
		} else if sk.level.LimitCount > 0 && sk.status.RemainCount <= 0 {
			each = append(each, BattleFailureNoRemainingCount)
		} else if s.cards[slot].Stamina < s.staminaFee(slot, sk.level) {
			each = append(each, BattleFailureStaminaShortage)
		} else {
			each = append(each, BattleFailureOther)
		}
	}
	if !hasCat {
		return BattleSkillFailure{CardIndex: int32(slot + 1), Type: BattleFailureNotHaveSkill}
	}
	return BattleSkillFailure{CardIndex: int32(slot + 1), Type: BattleFailureOther, EachFailureTypes: each}
}

// executeMainWithBeforePassives coordinates the two-pass pre_main ordering around A/SP outcomes
// (before_active/before_special -> outcome resolution -> before_critical -> main skill execution)
// uniformly for Solo and Battle Live, whether outcomes are autonomous RNG or explicit decisions.
func (s *soloLiveState) executeMainWithBeforePassives(
	effIdx int, chartType Integer, mainSlot int, chosen *soloSkillRuntime,
	dec *SoloChartDecision, totalAud Integer, actedChart [][2]bool,
	passives *[]SoloSkillResult, teamCrit, teamRec *[2]bool, skipPass1 bool,
) (*SoloSkillResult, bool, Integer, error) {
	// Pass 1: non-critical before_active / before_special passives may alter SkillSuccessRateUp / CriticalRateUp.
	// Solo's chart-start pre_main scan already passes mainSlot when eligible, so skip repeating Pass 1 there.
	if !skipPass1 {
		pass1Ctx := s.triggerContext("pre_main", effIdx, chartType, mainSlot, false, *teamCrit, *teamRec)
		p1, err := s.runPassiveScan(pass1Ctx, dec, totalAud, actedChart, soloTrigFilterExcludeBeforeCrit, teamCrit, teamRec)
		if err != nil {
			return nil, false, 0, err
		}
		*passives = append(*passives, p1...)
	}

	// Deduct main skill stamina fee after Pass 1 and before outcome / Pass 2 before_critical passives
	// (live server deducts main fee on attempt so both Miss and before_critical snapshots observe post-fee stamina).
	fee := s.staminaFee(mainSlot, chosen.level)
	s.cards[mainSlot].Stamina -= fee
	if s.cards[mainSlot].Stamina < 0 {
		s.cards[mainSlot].Stamina = 0
	}
	s.cumStaminaPaid[mainSlot] += fee

	var actPtr, critPtr *bool
	if dec != nil && dec.Main != nil {
		actPtr, critPtr = dec.Main.Fired, dec.Main.Critical
	}
	fired := s.checkMainSkillProbability(mainSlot, chosen.level.ProbabilityPermille, totalAud, actPtr)
	crit := false
	if fired {
		crit = s.checkCritical(mainSlot, critPtr)
	}

	// Pass 2: trigger 7/8 and trigger-less before_critical passives run after critical is known and before main skill calculation.
	if fired && crit {
		pass2Ctx := s.triggerContext("pre_main", effIdx, chartType, mainSlot, true, *teamCrit, *teamRec)
		p2, err := s.runPassiveScan(pass2Ctx, dec, totalAud, actedChart, soloTrigFilterOnlyBeforeCrit, teamCrit, teamRec)
		if err != nil {
			return nil, false, 0, err
		}
		*passives = append(*passives, p2...)
	}

	mr, mRec, missed, err := s.executeMainCandidateWithOutcome(effIdx, chartType, mainSlot, chosen, fee, &fired, &crit, dec, totalAud)
	if err != nil {
		return nil, false, 0, err
	}
	team := mainSlot / 5
	if mr != nil {
		if mr.Critical {
			teamCrit[team] = true
		}
		if mRec {
			teamRec[team] = true
		}
	}
	return mr, missed, fee, nil
}

func (s *soloLiveState) executeMainCandidateWithOutcome(effIdx int, chartType Integer, slot int, chosen *soloSkillRuntime, fee Integer, actOverride, critOverride *bool, dec *SoloChartDecision, totalAud Integer) (*SoloSkillResult, bool, bool, error) {
	team := slot / 5
	wantCat := Integer(2)
	if chartType == 3 {
		wantCat = 1
	}
	actPtr, critPtr := actOverride, critOverride
	var draw Integer
	var hasDraw bool
	var detailDraws map[int32]Integer
	if dec != nil && dec.Main != nil {
		if actPtr == nil {
			actPtr = dec.Main.Fired
		}
		if critPtr == nil {
			critPtr = dec.Main.Critical
		}
		draw = dec.Main.DrawPermil
		hasDraw = dec.Main.hasDrawPermil
		detailDraws = dec.Main.DetailDrawPermils
	}
	if !s.checkProbability(chosen.level.ProbabilityPermille, slot, actPtr) {
		if !s.hasProjectedStatus(slot, 10) {
			s.combos[team] = 0
		}
		return nil, false, true, nil // Miss
	}
	s.actCounts[slot]++
	crit := s.checkCritical(slot, critPtr)
	if chosen.level.LimitCount > 0 && chosen.status.RemainCount > 0 {
		chosen.status.RemainCount--
	}
	ctx := s.triggerContext("detail", effIdx, chartType, slot, crit, [2]bool{}, [2]bool{})
	ctx.ActorSlot = slot
	ctx.ActorTeam = team
	ctx.MainCategory = wantCat
	details, totalSc, rec, err := s.applySkillDetailsFull(wantCat, slot, chosen.status.SkillIndex, chosen.level, chosen.parsed, ctx, fee, crit, draw, hasDraw, detailDraws, totalAud)
	if err != nil {
		return nil, false, false, err
	}
	if chosen.level.LimitCount == 0 || chosen.status.RemainCount > 0 {
		chosen.status.CoolTime = s.skillCooldownDuration(slot, chosen)
	} else {
		chosen.status.CoolTime = 0
	}
	s.combos[team]++
	return &SoloSkillResult{
		Phase: "main", CardIndex: int32(slot + 1), SkillIndex: chosen.status.SkillIndex,
		SkillID: chosen.skill.ID, Activated: true, Critical: crit, IsComboBreak: false, StaminaFee: fee, Score: totalSc,
		UserCombos: s.combos, UserScores: s.userScores, Cards: s.snapshotAllCards(),
		Details: details,
	}, rec, false, nil
}

func (s *soloLiveState) applySkillDetails(category Integer, slot int, skillIdx int32, level TransitionSkillLevel, parsed []soloParsedEfficacy, ctx SoloTriggerContext, fee Integer, crit bool, draw Integer, totalAud Integer) ([]SoloDetailResult, Integer, bool, error) {
	return s.applySkillDetailsChecked(category, slot, skillIdx, level, parsed, ctx, fee, crit, draw, false, totalAud)
}

func (s *soloLiveState) applySkillDetailsChecked(category Integer, slot int, skillIdx int32, level TransitionSkillLevel, parsed []soloParsedEfficacy, ctx SoloTriggerContext, fee Integer, crit bool, draw Integer, hasDraw bool, totalAud Integer) ([]SoloDetailResult, Integer, bool, error) {
	return s.applySkillDetailsFull(category, slot, skillIdx, level, parsed, ctx, fee, crit, draw, hasDraw, nil, totalAud)
}

func (s *soloLiveState) applySkillDetailsFull(category Integer, slot int, skillIdx int32, level TransitionSkillLevel, parsed []soloParsedEfficacy, ctx SoloTriggerContext, fee Integer, crit bool, draw Integer, hasDraw bool, detailDraws map[int32]Integer, totalAud Integer) ([]SoloDetailResult, Integer, bool, error) {
	out := make([]SoloDetailResult, 0, len(parsed))
	totalScore := Integer(0)
	anyRecovered := false
	if err := validateDrawPermilValue(draw, hasDraw); err != nil {
		return nil, 0, false, err
	}
	if err := validateDetailDrawPermilsForSkill(detailDraws, parsed); err != nil {
		return nil, 0, false, err
	}
	consumedDetailDraws := make(map[int32]bool, len(detailDraws))
	preSkillCards := slices.Clone(s.cards)
	preSkillActive := make([][]soloContribution, len(s.active))
	for ai := range s.active {
		preSkillActive[ai] = slices.Clone(s.active[ai])
	}
	var curEffType Integer
	selectTargets := func(tgt openingTarget, trig []int32) []int32 {
		curCards, curActive := s.cards, s.active
		s.cards, s.active = preSkillCards, preSkillActive
		targets := selectSoloTargetSlots(tgt, curEffType, slot, ctx, s, trig)
		s.cards, s.active = curCards, curActive
		return targets
	}
	evalDetailTrigger := func(tr PlainSkillDetailTrigger) (bool, []int32) {
		curCards, curActive := s.cards, s.active
		s.cards, s.active = preSkillCards, preSkillActive
		okTrig, tSlots := evaluateSoloTrigger(tr, ctx, s, s.master)
		s.cards, s.active = curCards, curActive
		return okTrig, tSlots
	}

	dedupSlots := func(slots []int32) []int32 {
		if len(slots) <= 1 {
			return slots
		}
		res := make([]int32, 0, len(slots))
		for _, v := range slots {
			if !slices.Contains(res, v) {
				res = append(res, v)
			}
		}
		return res
	}

	// Execute score details before non-score details, preserving relative order within each group
	// (matches live server detail execution order e.g. passive [audience_up, score_get] -> [score_get, audience_up]).
	execOrder := make([]int, 0, len(parsed))
	for i, pe := range parsed {
		if pe.category == soloCatScore {
			execOrder = append(execOrder, i)
		}
	}
	for i, pe := range parsed {
		if pe.category != soloCatScore {
			execOrder = append(execOrder, i)
		}
	}

	for _, i := range execOrder {
		pe := parsed[i]
		curEffType = pe.efficacy.Type
		det := level.Details[i]
		if det.TriggerID != "" {
			tr, ok := s.master.Triggers[det.TriggerID]
			if !ok {
				return nil, 0, false, invalid("SkillTrigger", "missing detail trigger "+det.TriggerID)
			}
			okTrig, tSlots := evalDetailTrigger(tr)
			if !okTrig {
				continue
			}
			ctx.TriggeredSlots = tSlots
		}

		dr := SoloDetailResult{EfficacyIndex: int32(i + 1), EfficacyType: pe.efficacy.Type, EffectiveChartCount: pe.duration}
		switch pe.category {
		case soloCatScore:
			detDraw, hasDetDraw := draw, hasDraw
			if v, ok := detailDraws[int32(i+1)]; ok {
				detDraw, hasDetDraw = v, true
				consumedDetailDraws[int32(i+1)] = true
			}
			dPermil, err := s.drawPermilChecked(detDraw, hasDetDraw)
			if err != nil {
				return nil, 0, false, err
			}
			dr.DrawPermil = dPermil
			dr.DrawGroup = fmt.Sprintf("detail:%d", i+1)
			sc, scaleInfo, err := s.computeSkillDetailScoreWithScale(category, slot, level, pe, ctx, fee, crit, dPermil, totalAud)
			if err != nil {
				return nil, 0, false, err
			}
			if s.includeDrawSpectrum {
				dr.DrawScores = make([]Integer, 101)
				for k := 0; k <= 100; k++ {
					dsc, err := s.computeSkillDetailScore(category, slot, level, pe, ctx, fee, crit, Integer(950+k), totalAud)
					if err != nil {
						return nil, 0, false, err
					}
					dr.DrawScores[k] = dsc
				}
				dr.DrawBaseScale = scaleInfo
			}
			dr.Score = sc
			dr.Value = sc
			totalScore += sc
			s.cardScores[slot] += sc
			s.userScores[slot/5] += sc

		case soloCatOpponentNoop:
			dr.StatusType = pe.mech.statusType
			if pe.efficacy.Type != 49 {
				dr.Value = pe.amount
			}
			dr.TargetSlots = []int32{}
			out = append(out, dr)
			continue

		case soloCatStatus:
			targets := selectTargets(pe.target, ctx.TriggeredSlots)
			dr.StatusType = pe.mech.statusType
			affGrade := s.strengthModifiersFor(slot, 29, pe.mech.statusType)
			affCount := s.strengthModifiersFor(slot, 30, pe.mech.statusType)
			appliedTargets := make([]int32, 0, len(targets))
			for _, target := range targets {
				initialSlot := int(target - 1)
				ts := initialSlot
				if s.master.WeaknessDownSt[pe.mech.statusType] {
					recipient, err := s.attributeDownRecipient(slot, initialSlot)
					if err != nil {
						return nil, 0, false, err
					}
					ts = recipient
				}
				// Reflection takes priority on the incoming target. Only a direct
				// hit reaches that target's weakness-prevention roll.
				if ts == initialSlot && s.master.WeaknessSt[pe.mech.statusType] {
					if wpVal := s.projectedStatusValue(ts, 15); wpVal > 0 {
						if wpVal >= 1000 || Integer(s.rng.Intn(1000)) < wpVal {
							continue
						}
					}
				}
				recipientCard := int32(ts + 1)
				if !slices.Contains(appliedTargets, recipientCard) {
					appliedTargets = append(appliedTargets, recipientCard)
				}
				ef := OpeningStatusEffect{
					StatusType: pe.mech.statusType, SkillEfficacyType: pe.efficacy.Type,
					Grade: pe.efficacy.Grade, MaxGrade: pe.efficacy.MaxGrade,
					LimitBreakMaxGrade: pe.efficacy.LimitBreakMaxGrade,
					RemainingCharts:    pe.duration,
				}
				recGrade := s.strengthModifiersFor(ts, 27, pe.mech.statusType)
				recCount := s.strengthModifiersFor(ts, 28, pe.mech.statusType)
				totalGradeDelta := addStrengthModifier(affGrade, recGrade)
				totalCountDelta := addStrengthModifier(affCount, recCount)
				if err := extendStatusDuration(&ef, totalCountDelta); err != nil {
					return nil, 0, false, err
				}
				if totalGradeDelta > 0 && ef.Grade > 0 && pe.mech.unit1 > 0 && pe.mech.ampTarget == 0 && pe.mech.capTarget == 0 {
					ef.Grade = s.photoGradeAtGrant(ts, ef, totalGradeDelta)
				}
				ComputeSoloStatusValue(&ef, pe.mech.unit1)
				srcCard := int32(slot + 1)
				if slot < 0 {
					srcCard = int32(999 + ctx.ActorTeam)
				}
				s.active[ts] = append(s.active[ts], soloContribution{
					effect: ef, unit1: pe.mech.unit1,
					sourceCard: srcCard, sourceSkill: skillIdx, mech: pe.mech,
					capDelta: pe.amount,
				})
				s.reprojectCard(ts)
			}
			dr.TargetSlots = appliedTargets

		case soloCatFixedRecovery, soloCatRatioRecovery:
			targets := selectTargets(pe.target, ctx.TriggeredSlots)
			dr.TargetSlots = targets
			w := s.quest.StaminaRecoveryWeightPermil
			var lastReq Integer
			for _, t := range targets {
				ts := int(t - 1)
				req := pe.amount
				if pe.category == soloCatRatioRecovery {
					req = pe.ratePermille * s.maxStamina[ts] / 1000
				}
				if w > 0 && w != 1000 {
					req = req * w / 1000
				}
				lastReq = req
				dr.TargetCardInfos = append(dr.TargetCardInfos, SoloDetailTargetInfo{TargetCardIndex:t, Value:req})
				before := s.cards[ts].Stamina
				after := before + req
				if after > s.maxStamina[ts] {
					after = s.maxStamina[ts]
				}
				s.cards[ts].Stamina = after
				if req > 0 {
					anyRecovered = true
					recTeam := ts / 5
					if !slices.Contains(s.chartRecoveredSlots[recTeam], t) {
						s.chartRecoveredSlots[recTeam] = append(s.chartRecoveredSlots[recTeam], t)
					}
				}
			}
			if len(targets) > 0 {
				dr.Value = lastReq
			}

		case soloCatWeaknessRecovery:
			targets := selectTargets(pe.target, ctx.TriggeredSlots)
			dr.TargetSlots = targets
			for _, t := range targets {
				ts := int(t - 1)
				s.active[ts] = slices.DeleteFunc(s.active[ts], func(c soloContribution) bool {
					return s.master.WeaknessSt[c.effect.StatusType]
				})
				s.reprojectCard(ts)
			}

		case soloCatWeaknessInversion:
			targets := selectTargets(pe.target, ctx.TriggeredSlots)
			dr.TargetSlots = dedupSlots(targets)
			srcCard := int32(slot + 1)
			if slot < 0 {
				srcCard = int32(999 + ctx.ActorTeam)
			}
			for _, t := range targets {
				ts := int(t - 1)
				restrictionPermille := min(Integer(1000), s.projectedStatusValue(ts, 1008))
				kept := make([]soloContribution, 0, len(s.active[ts]))
				for _, c := range s.active[ts] {
					switch c.effect.StatusType {
					case 1001, 1002, 1003:
						c.effect.StatusType = c.effect.StatusType - 1000
						c.effect.SkillEfficacyType = Integer(c.effect.StatusType + 12)
						c.effect.MaxGrade, c.effect.LimitBreakMaxGrade = 20, 30
						c.sourceCard = srcCard
						c.sourceSkill = skillIdx
						kept = append(kept, c)
					case 1005:
						c.effect.StatusType = 9
						c.effect.SkillEfficacyType = 11
						c.effect.MaxGrade, c.effect.LimitBreakMaxGrade = 20, 0
						c.sourceCard = srcCard
						c.sourceSkill = skillIdx
						kept = append(kept, c)
					case 1006:
						c.effect.StatusType = 11
						c.effect.SkillEfficacyType = 21
						c.effect.MaxGrade, c.effect.LimitBreakMaxGrade = 10, 20
						if meta, ok := soloMechByStatus[11]; ok {
							c.unit1 = meta.mech.unit1
							c.mech = meta.mech
						}
						c.sourceCard = srcCard
						c.sourceSkill = skillIdx
						ComputeSoloStatusValue(&c.effect, c.unit1)
						kept = append(kept, c)
					case 1007:
						c.effect.StatusType = 24
						c.effect.SkillEfficacyType = 62
						c.effect.MaxGrade, c.effect.LimitBreakMaxGrade = 20, 0
						if meta, ok := soloMechByStatus[24]; ok {
							c.unit1 = meta.mech.unit1
							c.mech = meta.mech
						} else {
							c.unit1 = 15
						}
						c.sourceCard = srcCard
						c.sourceSkill = skillIdx
						ComputeSoloStatusValue(&c.effect, c.unit1)
						kept = append(kept, c)
					case 1008:
						// Convert the effective restriction once, after the other weaknesses.
						continue
					default:
						kept = append(kept, c)
					}
				}
				s.active[ts] = kept
				if restrictionPermille > 0 {
					bestIdx := make(map[int32]int)
					bestRem := make(map[int32]int32)
					for idx := range s.active[ts] {
						c := &s.active[ts][idx]
						st := c.effect.StatusType
						if c.unit1 > 0 && s.master.StrengthSt[st] {
							if _, ok := bestIdx[st]; !ok || c.effect.RemainingCharts > bestRem[st] {
								bestIdx[st] = idx
								bestRem[st] = c.effect.RemainingCharts
							}
						}
					}
					idxs := make([]int, 0, len(bestIdx))
					for _, idx := range bestIdx {
						idxs = append(idxs, idx)
					}
					slices.Sort(idxs)
					for _, idx := range idxs {
						inc := s.active[ts][idx]
						inc.effect.Grade = inc.effect.MaxGrade * restrictionPermille / 1000
						if inc.effect.Grade == 0 {
							continue
						}
						inc.sourceCard = srcCard
						inc.sourceSkill = skillIdx
						ComputeSoloStatusValue(&inc.effect, inc.unit1)
						s.active[ts] = append(s.active[ts], inc)
					}
				}
				s.reprojectCard(ts)
			}

		case soloCatExtendDuration:
			targets := selectTargets(pe.target, ctx.TriggeredSlots)
			dr.TargetSlots = targets
			dr.Value = pe.amount
			for _, t := range targets {
				ts := int(t - 1)
				for idx := range s.active[ts] {
					c := &s.active[ts][idx]
					if s.master.StrengthSt[c.effect.StatusType] {
						if err := extendStatusDuration(&c.effect, pe.amount); err != nil {
							return nil, 0, false, err
						}
					}
				}
			}

		case soloCatIncreaseGrade:
			targets := selectTargets(pe.target, ctx.TriggeredSlots)
			dr.TargetSlots = targets
			dr.Value = pe.amount
			for _, t := range targets {
				ts := int(t - 1)
				bestIdx := make(map[int32]int)
				bestRem := make(map[int32]int32)
				for idx := range s.active[ts] {
					c := &s.active[ts][idx]
					st := c.effect.StatusType
					if c.unit1 > 0 && s.master.StrengthSt[st] {
						if prevIdx, ok := bestIdx[st]; !ok || c.effect.RemainingCharts > bestRem[st] {
							bestIdx[st] = idx
							bestRem[st] = c.effect.RemainingCharts
							_ = prevIdx
						}
					}
				}
				idxs := make([]int, 0, len(bestIdx))
				for _, idx := range bestIdx {
					idxs = append(idxs, idx)
				}
				slices.Sort(idxs)
				for _, idx := range idxs {
					inc := s.active[ts][idx]
					inc.effect.Grade = pe.amount
					ComputeSoloStatusValue(&inc.effect, inc.unit1)
					s.active[ts] = append(s.active[ts], inc)
				}
				s.reprojectCard(ts)
			}

		case soloCatCooldownReduce, soloCatCooldownIncrease:
			targets := selectTargets(pe.target, ctx.TriggeredSlots)
			dr.TargetSlots = dedupSlots(targets)
			dr.Value = pe.amount
			for _, t := range targets {
				ts := int(t - 1)
				for idx := range s.skills[ts] {
					sk := &s.skills[ts][idx]
					if pe.category == soloCatCooldownReduce && sk.status.CoolTime > 0 {
						sk.status.CoolTime -= pe.amount
						if sk.status.CoolTime < 0 {
							sk.status.CoolTime = 0
						}
					} else if pe.category == soloCatCooldownIncrease {
						if (s.isBattle && sk.status.CoolTime > 0) || (!s.isBattle && sk.level.CoolTime > 0) {
							sk.status.CoolTime += pe.amount
						}
					}
				}
			}

		case soloCatLiveBonusCooldownReduce:
			targets := selectTargets(pe.target, ctx.TriggeredSlots)
			dr.TargetSlots = targets
			dr.Value = pe.amount
			for idx := range s.liveBonus[ctx.ActorTeam] {
				sk := &s.liveBonus[ctx.ActorTeam][idx]
				if sk.status.CoolTime > 0 {
					sk.status.CoolTime -= pe.amount
					if sk.status.CoolTime < 0 {
						sk.status.CoolTime = 0
					}
				}
			}

		case soloCatPassiveCooldownReset:
			targets := selectTargets(pe.target, ctx.TriggeredSlots)
			dr.TargetSlots = targets
			for _, t := range targets {
				ts := int(t - 1)
				for idx := range s.skills[ts] {
					if s.skills[ts][idx].skill.CategoryType == 3 {
						s.skills[ts][idx].status.CoolTime = 0
					}
				}
			}

		case soloCatMigrateBeforeActive, soloCatMigrateBeforeSpecial:
			targets := selectTargets(pe.target, ctx.TriggeredSlots)
			dr.TargetSlots = targets
			srcCard := int32(slot + 1)
			if slot < 0 {
				srcCard = int32(999 + ctx.ActorTeam)
			}
			for _, t := range targets {
				ts := int(t - 1)
				kept := make([]soloContribution, 0, len(s.active[ts]))
				for _, c := range s.active[ts] {
					if s.master.StrengthSt[c.effect.StatusType] {
						c.sourceCard = srcCard
						c.sourceSkill = skillIdx
						if pe.category == soloCatMigrateBeforeActive {
							s.heldBeforeA[ts] = append(s.heldBeforeA[ts], c)
						} else {
							s.heldBeforeSP[ts] = append(s.heldBeforeSP[ts], c)
						}
					} else {
						kept = append(kept, c)
					}
				}
				s.active[ts] = kept
				s.reprojectCard(ts)
			}

		case soloCatTransferStatus, soloCatTransferAllStrength:
			targets := selectTargets(pe.target, ctx.TriggeredSlots)
			dr.TargetSlots = dedupSlots(targets)
			if len(targets) > 0 && slot >= 0 {
				srcCard := int32(slot + 1)
				kept := make([]soloContribution, 0, len(s.active[slot]))
				moved := make([]soloContribution, 0)
				for _, c := range s.active[slot] {
					move := false
					if pe.category == soloCatTransferStatus {
						move = c.effect.StatusType == pe.fromStatus
					} else {
						move = s.master.StrengthSt[c.effect.StatusType]
					}
					if move {
						c.sourceCard = srcCard
						c.sourceSkill = skillIdx
						moved = append(moved, c)
					} else {
						kept = append(kept, c)
					}
				}
				s.active[slot] = kept
				for _, t := range targets {
					rec := int(t - 1)
					s.active[rec] = append(s.active[rec], moved...)
				}
				s.reprojectCard(slot)
				for _, t := range targets {
					rec := int(t - 1)
					if rec != slot {
						s.reprojectCard(rec)
					}
				}
			}

		case soloCatStatusChange:
			targets := selectTargets(pe.target, ctx.TriggeredSlots)
			dr.TargetSlots = targets
			for _, t := range targets {
				ts := int(t - 1)
				toMeta, okMeta := soloMechByStatus[pe.toStatus]
				if !okMeta {
					return nil, 0, false, invalid("SkillEfficacy", fmt.Sprintf("unknown target status %d in status_effect_change", pe.toStatus))
				}
				for idx := range s.active[ts] {
					c := &s.active[ts][idx]
					if c.effect.StatusType == pe.fromStatus && pe.toStatus != 0 {
						c.effect.StatusType = pe.toStatus
						c.effect.SkillEfficacyType = toMeta.effType
						c.unit1 = toMeta.mech.unit1
						c.mech = toMeta.mech
						if toMeta.mech.defaultMax > 0 {
							c.effect.MaxGrade = toMeta.mech.defaultMax
						} else if c.effect.MaxGrade == 0 {
							c.effect.MaxGrade = 20
						}
						c.effect.LimitBreakMaxGrade = toMeta.mech.defaultLimitBreak
						c.sourceCard = int32(slot + 1)
						c.sourceSkill = skillIdx
						ComputeSoloStatusValue(&c.effect, c.unit1)
					}
				}
				s.reprojectCard(ts)
			}

		case soloCatStaminaConsume:
			targets := selectTargets(pe.target, ctx.TriggeredSlots)
			dr.TargetSlots = dedupSlots(targets)
			w := s.quest.SkillStaminaWeightPermil
			if w <= 0 {
				w = 1000
			}
			step1 := pe.amount * w / 1000
			for _, t := range targets {
				ts := int(t - 1)
				consumed := step1 * s.staminaConsumptionFactor(ts) / 1000
				s.cards[ts].Stamina -= consumed
				if s.cards[ts].Stamina < 0 {
					s.cards[ts].Stamina = 0
				}
				if consumed > 0 {
					s.cumStaminaPaid[ts] += consumed
				}
			}

		case soloCatEraseStatus:
			targets := selectTargets(pe.target, ctx.TriggeredSlots)
			dr.TargetSlots = dedupSlots(targets)
			for _, t := range targets {
				ts := int(t - 1)
				kept := make([]soloContribution, 0, len(s.active[ts]))
				for _, c := range s.active[ts] {
					if c.effect.StatusType != pe.fromStatus {
						kept = append(kept, c)
					}
				}
				s.active[ts] = kept
				s.reprojectCard(ts)
			}

		case soloCatEraseAllStrength:
			targets := selectTargets(pe.target, ctx.TriggeredSlots)
			dr.TargetSlots = dedupSlots(targets)
			for _, t := range targets {
				ts := int(t - 1)
				kept := make([]soloContribution, 0, len(s.active[ts]))
				for _, c := range s.active[ts] {
					if !s.master.StrengthSt[c.effect.StatusType] {
						kept = append(kept, c)
					}
				}
				s.active[ts] = kept
				s.reprojectCard(ts)
			}

		case soloCatDecreaseGrade:
			targets := selectTargets(pe.target, ctx.TriggeredSlots)
			dr.TargetSlots = dedupSlots(targets)
			dr.Value = pe.amount
			for _, t := range targets {
				ts := int(t - 1)
				remBySt := make(map[int32]Integer)
				for _, c := range s.active[ts] {
					st := c.effect.StatusType
					if c.unit1 > 0 && c.effect.Grade > 0 && s.master.StrengthSt[st] && c.mech.ampTarget == 0 && c.mech.capTarget == 0 {
						remBySt[st] = pe.amount
					}
				}
				kept := make([]soloContribution, 0, len(s.active[ts]))
				for _, c := range s.active[ts] {
					st := c.effect.StatusType
					dec := remBySt[st]
					if dec > 0 && c.unit1 > 0 && c.effect.Grade > 0 && s.master.StrengthSt[st] && c.mech.ampTarget == 0 && c.mech.capTarget == 0 {
						if c.effect.Grade <= dec {
							remBySt[st] = dec - c.effect.Grade
							continue
						}
						c.effect.Grade -= dec
						remBySt[st] = 0
						ComputeSoloStatusValue(&c.effect, c.unit1)
					}
					kept = append(kept, c)
				}
				s.active[ts] = kept
				s.reprojectCard(ts)
			}
		}
		if dr.TargetSlots == nil {
			dr.TargetSlots = []int32{}
		}
		if dr.TargetCardInfos == nil {
			for _, target := range dr.TargetSlots { dr.TargetCardInfos = append(dr.TargetCardInfos, SoloDetailTargetInfo{TargetCardIndex:target, Value:dr.Value}) }
		}
		out = append(out, dr)
	}
	for eidx := range detailDraws {
		if !consumedDetailDraws[eidx] {
			return nil, 0, false, invalid("Decision", fmt.Sprintf("detail_draw_permilles efficacy_index %d did not trigger/score on skill", eidx))
		}
	}
	return out, totalScore, anyRecovered, nil
}

func (s *soloLiveState) consumeWeaknessPrevention(slot int) {
	for i := range s.active[slot] {
		if s.active[slot][i].effect.StatusType == 15 && s.active[slot][i].effect.Grade > 0 {
			s.active[slot][i].effect.Grade--
			if s.active[slot][i].effect.Grade <= 0 {
				s.active[slot] = slices.Delete(s.active[slot], i, i+1)
			}
			return
		}
	}
}

func (s *soloLiveState) strengthCountCapDelta(slot int) Integer {
	best := Integer(0)
	for _, c := range s.active[slot] {
		if c.effect.StatusType != 59 || c.effect.RemainingCharts <= 0 {
			continue
		}
		d := c.capDelta
		if d <= 0 {
			d = c.effect.Value
		}
		if d > best {
			best = d
		}
	}
	return best
}

func (s *soloLiveState) computeSkillDetailScore(category Integer, slot int, level TransitionSkillLevel, pe soloParsedEfficacy, ctx SoloTriggerContext, fee Integer, crit bool, draw Integer, totalAud Integer) (Integer, error) {
	sc, _, err := s.computeSkillDetailScoreWithScale(category, slot, level, pe, ctx, fee, crit, draw, totalAud)
	return sc, err
}

func (s *soloLiveState) computeSkillDetailScoreWithScale(category Integer, slot int, level TransitionSkillLevel, pe soloParsedEfficacy, ctx SoloTriggerContext, fee Integer, crit bool, draw Integer, totalAud Integer) (Integer, *DrawBaseScale, error) {
	effs := s.projectEffects(slot)
	bySt := make(map[int32]OpeningStatusEffect, len(effs))
	for _, e := range effs {
		bySt[e.StatusType] = e
	}
	rate := pe.ratePermille
	switch pe.efficacy.Type {
	case 4: // less fan amount: floor(rate * (1 + 0.45 * (1 - floor(1000*w[slot]/sumW)/1000)^2))
		w, sumW, _ := s.audienceWeightsAndDirectBonus(slot, totalAud, nil)
		if sumW > 0 {
			shareBig := new(big.Int).Quo(
				new(big.Int).Mul(big.NewInt(int64(w[slot])), big.NewInt(1000)),
				big.NewInt(int64(sumW)),
			)
			sharePermil := Integer(shareBig.Int64())
			if sharePermil < 0 {
				sharePermil = 0
			}
			if sharePermil > 1000 {
				sharePermil = 1000
			}
			rem := 1000 - sharePermil
			mult := new(big.Int).Add(
				big.NewInt(1_000_000_000),
				new(big.Int).Mul(big.NewInt(450), new(big.Int).Mul(big.NewInt(int64(rem)), big.NewInt(int64(rem)))),
			)
			rate = Integer(new(big.Int).Quo(
				new(big.Int).Mul(big.NewInt(int64(rate)), mult),
				big.NewInt(1_000_000_000),
			).Int64())
		}
	case 5: // more fan engage (core fan rate, integer permille truncation via ClientCoreFanRatePermille)
		card := s.cards[slot]
		perm, err := ClientCoreFanRatePermille(card.LightFans, card.MiddleFans, card.HeavyFans)
		if err != nil {
			return 0, nil, err
		}
		if card.LightFans == 0 && card.MiddleFans == 0 && card.HeavyFans == 0 {
			perm = s.fanEngagePermil[slot/5]
		}
		if perm > 0 {
			rate = coreFanEffectiveRate(rate, perm, 1000)
		}
	case 6: // more stamina
		maxSt := s.maxStamina[slot]
		if maxSt <= 0 {
			return 0, nil, invalid("Card", "positive MaxStamina required for remaining stamina score")
		}
		r, err := remainingStaminaScoreRate(rate, s.cards[slot].Stamina, maxSt)
		if err != nil {
			return 0, nil, err
		}
		rate = r
	case 7: // less stamina
		maxSt := s.maxStamina[slot]
		if maxSt <= 0 {
			return 0, nil, invalid("Card", "positive MaxStamina required for deficit stamina score")
		}
		deficit := maxSt - s.cards[slot].Stamina
		r, err := remainingStaminaScoreRate(rate, deficit, maxSt)
		if err != nil {
			return 0, nil, err
		}
		rate = r
	case 8: // more combo
		r, err := skillScoreRateFromCombo(int64(rate), int64(s.combos[slot/5]))
		if err != nil {
			return 0, nil, err
		}
		rate = Integer(r)
	case 9: // strength effect count
		n := Integer(0)
		for _, e := range effs {
			if s.master.StrengthSt[e.StatusType] {
				n++
			}
		}
		limit := Integer(9)
		if _, ok := bySt[59]; ok {
			delta := s.strengthCountCapDelta(slot)
			if delta <= 0 {
				return 0, nil, unsupported("live-state-general-solo-v1", "missing positive strength effect count limit increase for status 59")
			}
			limit += delta
		}
		if n > limit {
			n = limit
		}
		rate = Integer(float64(rate) * (1.0 + float64(140*n)/1000.0))
	case 10: // by trigger
		tr, ok := s.master.Triggers[pe.altTriggerID]
		if !ok {
			return 0, nil, invalid("SkillTrigger", "missing alt trigger "+pe.altTriggerID)
		}
		if matched, _ := evaluateSoloTrigger(tr, ctx, s, s.master); matched {
			rate = pe.altRatePermille
		}
	case 36: // by status grade
		if pe.fromStatus != 0 {
			step := Integer(60)
			gr := bySt[pe.fromStatus].Grade
			switch pe.fromStatus {
			case 6, 8:
				step = 63
			case 7:
				step = 67
			case 11:
				step = 70
			}
			rate = Integer(float64(rate) * (1.0 + float64(step*gr)/1000.0))
		}
	case 39: // by skill activation count (prior activations on this slot before current main action)
		prior := s.actCounts[slot] - 1
		if prior < 0 {
			prior = 0
		}
		rate = activationCountEffectiveRate(rate, prior)
	case 43: // cumulative stamina paid
		rate = cumulativeStaminaEffectiveRate(rate, s.cumStaminaPaid[slot])
	case 54: // skill success rate up: mental/(mentalThreshold*pressure)*occupation + Status 13, capped at 2000
		var baseSR Integer
		if s.quest.MentalThreshold > 0 {
			press := Integer(1000)
			if s.quest.QuestPressureID != "" {
				pw, ok := s.master.QuestPressures[s.quest.QuestPressureID]
				if !ok {
					return 0, nil, invalid("QuestPressure", "missing QuestPressure "+s.quest.QuestPressureID+" for quest "+s.quest.ID)
				}
				if pw <= 0 {
					return 0, nil, invalid("QuestPressure", "non-positive weightPermil for QuestPressure "+s.quest.QuestPressureID+" on quest "+s.quest.ID)
				}
				press = pw
			}
			num := new(big.Int).Mul(big.NewInt(int64(s.cards[slot].Mental)), big.NewInt(1_000_000))
			den := new(big.Int).Mul(big.NewInt(int64(s.quest.MentalThreshold)), big.NewInt(int64(press)))
			if s.quest.MaxCapacity > 0 && totalAud > 0 && totalAud < s.quest.MaxCapacity {
				num.Mul(num, big.NewInt(int64(totalAud)))
				den.Mul(den, big.NewInt(int64(s.quest.MaxCapacity)))
			}
			baseSR = Integer(new(big.Int).Quo(num, den).Int64())
		} else {
			baseSR = level.ProbabilityPermille
			if baseSR >= 1000 {
				baseSR = 2000
			}
		}
		sr := baseSR + bySt[13].Value
		if sr > 2000 {
			sr = 2000
		}
		rate = successRateEffectiveRate(rate, sr)
	case 55: // stamina consumption on current skill
		rate = staminaScoreRate(rate, fee)
	case 67: // less combo
		rate = lowComboEffectiveRate(s.combos[slot/5], rate, lowComboScoreLimit)
	case 68: // character group count
		grp, ok := s.master.CharacterGroups[pe.charGroupToken]
		if !ok {
			return 0, nil, invalid("CharacterGroup", "missing character group "+pe.charGroupToken)
		}
		cnt := Integer(0)
		allyBase := teamRange(slot / 5)
		for i := allyBase; i < allyBase+5; i++ {
			if grp[s.charIDs[i]] {
				cnt++
			}
		}
		rate = rate * (1000 + 330*cnt) / 1000
	case 70: // ratio of target current score (scaled by questW * bonus * critF * draw + flatAdd, no audF/comboF)
		tSlots := selectSoloTargetSlots(pe.target, 0, slot, ctx, s, ctx.TriggeredSlots)
		targetSlot := int32(0)
		targetScore := Integer(0)
		if len(tSlots) > 0 {
			targetSlot = tSlots[0]
			targetScore = s.cardScores[tSlots[0]-1]
		}
		var staticB, flatAdd70, questW Integer
		switch category {
		case 1:
			staticB = s.cards[slot].StaticSPBonus
			flatAdd70 = s.cards[slot].StaticFlatSPAdd
			if bySt[21].Value > 0 {
				flatAdd70 += s.cards[slot].StaticFlatSPAdd
			}
			questW = s.quest.SpecialSkillWeightPermil
		case 2:
			staticB = s.cards[slot].StaticABonus
			flatAdd70 = s.cards[slot].StaticFlatAAdd
			if bySt[22].Value > 0 {
				flatAdd70 += s.cards[slot].StaticFlatAAdd
			}
			questW = s.quest.ActiveSkillWeightPermil
		default:
			staticB = s.cards[slot].StaticPassiveBonus
			questW = 1000
		}
		if questW == 0 {
			questW = 1000
		}
		rtB := bySt[4].Value
		switch category {
		case 1:
			rtB += bySt[12].Value + bySt[14].Value
		case 2:
			rtB += bySt[6].Value + bySt[14].Value
		default:
			rtB += bySt[17].Value + bySt[14].Value
		}
		bonus := int64(1000) + int64(staticB) + int64(rtB)
		critF := int64(1000)
		if crit {
			critF = int64(1500) + int64(s.cards[slot].StaticCritBonus) + int64(bySt[8].Value)
		}
		charAdv70 := s.characterAdvantageFactor(slot)
		var sc Integer
		var err error
		if charAdv70 != 1000 {
			sc, err = floorPermilleProductWithFlat("live-state-general-solo-v1", big.NewInt(int64(targetScore)), flatAdd70,
				int64(rate), int64(questW), bonus, critF, int64(charAdv70), int64(draw))
		} else {
			sc, err = floorPermilleProductWithFlat("live-state-general-solo-v1", big.NewInt(int64(targetScore)), flatAdd70,
				int64(rate), int64(questW), bonus, critF, int64(draw))
		}
		if err != nil {
			return 0, nil, err
		}
		scale := big.NewInt(int64(rate))
		scale.Mul(scale, big.NewInt(int64(questW)))
		scale.Mul(scale, big.NewInt(bonus))
		scale.Mul(scale, big.NewInt(critF))
		denomPow := 5
		if charAdv70 != 1000 {
			scale.Mul(scale, big.NewInt(int64(charAdv70)))
			denomPow = 6
		}
		return sc, &DrawBaseScale{
			TargetCardIndex: targetSlot,
			TargetBaseScore: targetScore,
			ScaleNumerator:  scale.String(),
			ScaleDenomPow:   denomPow,
			FlatAdd:         flatAdd70,
		}, nil
	}

	// SP multiplier add (type 59 -> status 21), A multiplier add (type 60 -> status 22), P multiplier add (type 61 -> status 23)
	var staticBonus, flatAdd, questW Integer
	switch category {
	case 1: // SP
		rate += bySt[21].Value
		staticBonus = s.cards[slot].StaticSPBonus
		flatAdd = s.cards[slot].StaticFlatSPAdd
		questW = s.quest.SpecialSkillWeightPermil
	case 2: // A
		rate += bySt[22].Value
		staticBonus = s.cards[slot].StaticABonus
		flatAdd = s.cards[slot].StaticFlatAAdd
		questW = s.quest.ActiveSkillWeightPermil
	default: // Passive score (cat 3); Status 23 is scored as separate preImplicitScore, not added to detail rate.
		staticBonus = s.cards[slot].StaticPassiveBonus
		flatAdd = s.cards[slot].StaticFlatPassive
		questW = 1000
	}
	if questW == 0 {
		questW = 1000
	}

	lane := s.lanes[slot%5]
	attrVal := s.cards[slot].Vocal
	switch lane {
	case 1:
		attrVal = s.cards[slot].Dance
	case 3:
		attrVal = s.cards[slot].Visual
	}

	runtimeBonus := bySt[4].Value
	switch category {
	case 1:
		runtimeBonus += bySt[12].Value + bySt[14].Value
	case 2:
		runtimeBonus += bySt[6].Value + bySt[14].Value
	case 3:
		runtimeBonus += bySt[17].Value + bySt[14].Value
	}
	bonus := int64(1000) + int64(staticBonus) + int64(runtimeBonus)
	critF := int64(1000)
	if crit {
		critF = int64(1500) + int64(s.cards[slot].StaticCritBonus) + int64(bySt[8].Value)
	}
	audBase, audDelta := s.audienceFactor(slot, totalAud)
	audF := int64(audBase + audDelta)
	comboF := int64(s.comboFactor(slot))
	charAdv := s.characterAdvantageFactor(slot)
	if charAdv != 1000 {
		sc, err := floorPermilleProductWithFlat("live-state-general-solo-v1", big.NewInt(int64(attrVal)), flatAdd,
			int64(rate), int64(questW), audF, comboF, bonus, critF, int64(charAdv), int64(draw))
		return sc, nil, err
	}
	sc, err := floorPermilleProductWithFlat("live-state-general-solo-v1", big.NewInt(int64(attrVal)), flatAdd,
		int64(rate), int64(questW), audF, comboF, bonus, critF, int64(draw))
	return sc, nil, err
}

func (s *soloLiveState) tickEndOfChart() [2]bool {
	var tickRec [2]bool
	n := len(s.cards)
	for slot := 0; slot < n; slot++ {
		effs := s.projectEffects(slot)
		// Continuous recovery (status 24) and continuous consumption (status 1007) net before clamping to [0, maxStamina];
		// raw unclamped continuous drain counts toward cumulative stamina paid (eff 43).
		var recSum, drainSum Integer
		for _, e := range effs {
			if e.StatusType == 24 && e.Value > 0 {
				recSum += e.Value
			} else if e.StatusType == 1007 && e.Value > 0 {
				w := s.quest.SkillStaminaWeightPermil
				if w <= 0 {
					w = 1000
				}
				factor := s.staminaConsumptionFactor(slot)
				step1 := e.Value * w / 1000
				drainSum += step1 * factor / 1000
			}
		}
		if recSum > 0 {
			recTeam := slot / 5
			tickRec[recTeam] = true
			slotIdx := int32(slot + 1)
			if !slices.Contains(s.chartRecoveredSlots[recTeam], slotIdx) {
				s.chartRecoveredSlots[recTeam] = append(s.chartRecoveredSlots[recTeam], slotIdx)
			}
		}
		if drainSum > 0 {
			s.cumStaminaPaid[slot] += drainSum
		}
		if recSum > 0 || drainSum > 0 {
			nextSt := s.cards[slot].Stamina + recSum - drainSum
			if nextSt > s.maxStamina[slot] {
				nextSt = s.maxStamina[slot]
			}
			if nextSt < 0 {
				nextSt = 0
			}
			s.cards[slot].Stamina = nextSt
		}
		// Tick skill cooltimes
		for idx := range s.skills[slot] {
			if s.skills[slot][idx].status.CoolTime > 0 {
				s.skills[slot][idx].status.CoolTime--
			}
		}
		// Tick effect durations
		kept := make([]soloContribution, 0, len(s.active[slot]))
		for _, c := range s.active[slot] {
			if c.effect.RemainingCharts > 0 {
				c.effect.RemainingCharts--
			}
			if c.effect.RemainingCharts > 0 {
				kept = append(kept, c)
			}
		}
		s.active[slot] = kept
		s.reprojectCard(slot)
	}
	for team := 0; team < 2; team++ {
		for idx := range s.liveBonus[team] {
			if s.liveBonus[team][idx].status.CoolTime > 0 {
				s.liveBonus[team][idx].status.CoolTime--
			}
		}
	}
	return tickRec
}

var _ = strconv.Itoa
