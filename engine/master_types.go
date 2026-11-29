package engine

import "math"

// MasterDB, opening-state, and beat-score input records shared by the Solo
// and Battle scoring engines.

type TransitionQuest struct {
	ID                            string  `json:"id"`
	MusicChartPatternID           string  `json:"musicChartPatternId"`
	SkillStaminaWeightPermille    Integer `json:"skillStaminaWeightPermil"`
	StaminaRecoveryWeightPermille Integer `json:"staminaRecoveryWeightPermil"`
	MentalThreshold               Integer `json:"mentalThreshold"`
	QuestPressureID               string  `json:"questPressureId"`
	LiveBonusGroupID              string  `json:"liveBonusGroupId"`
	fields                        fieldSet
}

func (v *TransitionQuest) UnmarshalJSON(data []byte) error {
	type plain TransitionQuest
	var decoded plain
	fields, err := decodeRecord(data, &decoded)
	if err != nil {
		return err
	}
	*v = TransitionQuest(decoded)
	v.fields = fields
	return nil
}

type TransitionMusicChart struct {
	ID       string  `json:"id"`
	Number   Integer `json:"number"`
	Type     Integer `json:"type"`
	Position Integer `json:"position"`
	fields   fieldSet
}

func (v *TransitionMusicChart) UnmarshalJSON(data []byte) error {
	type plain TransitionMusicChart
	var decoded plain
	fields, err := decodeRecord(data, &decoded)
	if err != nil {
		return err
	}
	*v = TransitionMusicChart(decoded)
	v.fields = fields
	return nil
}

type TransitionSkill struct {
	ID           string                 `json:"id"`
	CategoryType Integer                `json:"categoryType"`
	Levels       []TransitionSkillLevel `json:"levels"`
	fields       fieldSet
}

func (v *TransitionSkill) UnmarshalJSON(data []byte) error {
	type plain TransitionSkill
	var decoded plain
	fields, err := decodeRecord(data, &decoded)
	if err != nil {
		return err
	}
	*v = TransitionSkill(decoded)
	v.fields = fields
	return nil
}

type TransitionSkillLevel struct {
	Level               Integer                 `json:"level"`
	CoolTime            Integer                 `json:"coolTime"`
	Stamina             Integer                 `json:"stamina"`
	StaminaPermille     Integer                 `json:"staminaPermil"`
	ProbabilityPermille Integer                 `json:"probabilityPermil"`
	LimitCount          Integer                 `json:"limitCount"`
	TriggerID           string                  `json:"triggerId"`
	Details             []TransitionSkillDetail `json:"skillDetails"`
	fields              fieldSet
}

func (v *TransitionSkillLevel) UnmarshalJSON(data []byte) error {
	type plain TransitionSkillLevel
	var decoded plain
	fields, err := decodeRecord(data, &decoded)
	if err != nil {
		return err
	}
	*v = TransitionSkillLevel(decoded)
	v.fields = fields
	return nil
}

type TransitionSkillDetail struct {
	EfficacyID string `json:"efficacyId"`
	TriggerID  string `json:"triggerId"`
	fields     fieldSet
}

func (v *TransitionSkillDetail) UnmarshalJSON(data []byte) error {
	type plain TransitionSkillDetail
	var decoded plain
	fields, err := decodeRecord(data, &decoded)
	if err != nil {
		return err
	}
	*v = TransitionSkillDetail(decoded)
	v.fields = fields
	return nil
}

type TransitionSkillEfficacy struct {
	ID     string  `json:"id"`
	Type   Integer `json:"type"`
	fields fieldSet
}

func (v *TransitionSkillEfficacy) UnmarshalJSON(data []byte) error {
	type plain TransitionSkillEfficacy
	var decoded plain
	fields, err := decodeRecord(data, &decoded)
	if err != nil {
		return err
	}
	*v = TransitionSkillEfficacy(decoded)
	v.fields = fields
	return nil
}

type PlainSkillDetailTrigger struct {
	ID           string   `json:"id"`
	Type         Integer  `json:"type"`
	CharacterIDs []string `json:"characterIds"`
	fields       fieldSet
}

func (v *PlainSkillDetailTrigger) UnmarshalJSON(data []byte) error {
	type plain PlainSkillDetailTrigger
	var decoded plain
	fields, err := decodeRecord(data, &decoded)
	if err != nil {
		return err
	}
	*v = PlainSkillDetailTrigger(decoded)
	v.fields = fields
	return nil
}

type openingTarget struct {
	ID         string  `json:"id"`
	Type       Integer `json:"type"`
	IsOpponent bool    `json:"isOpponent"`
	fields     fieldSet
}

func (v *openingTarget) UnmarshalJSON(data []byte) error {
	type plain openingTarget
	var decoded plain
	fields, err := decodeRecord(data, &decoded)
	if err != nil {
		return err
	}
	*v = openingTarget(decoded)
	v.fields = fields
	return nil
}

type openingEfficacy struct {
	ID                 string  `json:"id"`
	Type               Integer `json:"type"`
	Name               string  `json:"name"`
	Description        string  `json:"description"`
	ShortDescription   string  `json:"shortDescription"`
	Grade              Integer `json:"grade"`
	MaxGrade           Integer `json:"maxGrade"`
	LimitBreakMaxGrade Integer `json:"limitBreakMaxGrade"`
	SkillTargetID      string  `json:"skillTargetId"`
	fields             fieldSet
}

func (v *openingEfficacy) UnmarshalJSON(data []byte) error {
	type plain openingEfficacy
	var decoded plain
	fields, err := decodeRecord(data, &decoded)
	if err != nil {
		return err
	}
	*v = openingEfficacy(decoded)
	v.fields = fields
	return nil
}

type skillScoreMusic struct {
	ID               string `json:"id"`
	ComboAdvantageID string `json:"comboAdvantageId"`
	fields           fieldSet
}

func (v *skillScoreMusic) UnmarshalJSON(data []byte) error {
	type plain skillScoreMusic
	var decoded plain
	fields, err := decodeRecord(data, &decoded)
	if err != nil {
		return err
	}
	*v = skillScoreMusic(decoded)
	v.fields = fields
	return nil
}

type skillScoreAdvantage struct {
	ID                string  `json:"id"`
	ComboCount        Integer `json:"comboCount"`
	AudienceAmount    Integer `json:"audienceAmount"`
	AdvantagePermille Integer `json:"advantagePermil"`
	fields            fieldSet
}

func (v *skillScoreAdvantage) UnmarshalJSON(data []byte) error {
	type plain skillScoreAdvantage
	var decoded plain
	fields, err := decodeRecord(data, &decoded)
	if err != nil {
		return err
	}
	*v = skillScoreAdvantage(decoded)
	v.fields = fields
	return nil
}

type OpeningSkillStatus struct {
	SkillIndex  int32   `json:"skillIndex"`
	CoolTime    Integer `json:"coolTime"`
	RemainCount Integer `json:"remainCount"`
}

type OpeningStatusReason struct {
	CardIndex  int32 `json:"cardIndex"`
	SkillIndex int32 `json:"skillIndex"`
}

type OpeningStatusEffect struct {
	StatusType         int32                 `json:"statusType"`
	SkillEfficacyType  Integer               `json:"skillEfficacyType"`
	Value              Integer               `json:"value"`
	Grade              Integer               `json:"grade"`
	RemainingCharts    int32                 `json:"remainEffectedChartCount"`
	MaxGrade           Integer               `json:"maxGrade"`
	Value2             Integer               `json:"value2"`
	StatusReasons      []OpeningStatusReason `json:"statusReasons"`
	LimitBreakMaxGrade Integer               `json:"limitBreakMaxGrade"`
}

type ProvidedInitialLiveSkill struct {
	SkillID              string             `json:"skill_id"`
	SkillLevel           Integer            `json:"skill_level"`
	PossessionType       int32              `json:"possession_type"`
	Status               OpeningSkillStatus `json:"status"`
	LiveAbilityID        string             `json:"live_ability_id"`
	LiveAbilityLevel     Integer            `json:"live_ability_level"`
	RewrittenEfficacyIDs []string           `json:"rewritten_efficacy_ids"`
}

const BeatScoreCandidateRuleVersion = "solis-beat-score-v1"

type BeatScoreVector struct {
	Dance  Integer `json:"dance"`
	Vocal  Integer `json:"vocal"`
	Visual Integer `json:"visual"`
	fields fieldSet
}

func (v *BeatScoreVector) UnmarshalJSON(data []byte) error {
	type plain BeatScoreVector
	var decoded plain
	fields, err := decodeRecord(data, &decoded)
	if err != nil {
		return err
	}
	*v = BeatScoreVector(decoded)
	v.fields = fields
	return nil
}

type BeatScoreCandidateInput struct {
	RuleVersion                  string          `json:"rule_version"`
	Parameters                   BeatScoreVector `json:"parameters"`
	QuestWeightsPermille         BeatScoreVector `json:"quest_weights_permille"`
	RatePermille                 Integer         `json:"rate_permille"`
	StaticBeatBonusPermille      Integer         `json:"static_beat_bonus_permille"`
	RuntimeScoreBonusPermille    Integer         `json:"runtime_score_bonus_permille"`
	RuntimeBeatBonusPermille     Integer         `json:"runtime_beat_bonus_permille"`
	RuntimeAudienceDeltaPermille Integer         `json:"runtime_audience_delta_permille,omitempty"`
	AudienceAdvantagePermille    Integer         `json:"audience_advantage_permille"`
	ComboAdvantagePermille       Integer         `json:"combo_advantage_permille"`
	PriorCombo                   Integer         `json:"prior_combo"`
	CriticalBonusPermille        Integer         `json:"critical_bonus_permille"`
	RuntimeCriticalBonusPermille Integer         `json:"runtime_critical_bonus_permille"`
	FlatAdd                      Integer         `json:"flat_add"`
	fields                       fieldSet
}

func (v *BeatScoreCandidateInput) UnmarshalJSON(data []byte) error {
	type plain BeatScoreCandidateInput
	var decoded plain
	fields, err := decodeRecord(data, &decoded)
	if err != nil {
		return err
	}
	*v = BeatScoreCandidateInput(decoded)
	v.fields = fields
	return nil
}

func transitionInt32(name string, values ...Integer) error {
	for _, v := range values {
		if v < 0 || v > math.MaxInt32 {
			return invalid(name, "must fit a nonnegative source int32")
		}
	}
	return nil
}

func openingInnateAttribute(ratios [3]Integer) int {
	for i, value := range ratios {
		if value > ratios[(i+1)%3] && value > ratios[(i+2)%3] {
			return i
		}
	}
	return -1
}
