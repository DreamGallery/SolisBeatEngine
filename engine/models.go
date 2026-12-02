package engine

import (
	"bytes"
	"encoding/json"
	"io"
	"strconv"
)

// Integer preserves source integers across protobuf JSON, regular JSON, and
// Go. It accepts decimal strings or integer tokens and marshals as a decimal
// string. Floating-point/exponent tokens are rejected rather than rounded.
type Integer int64

func (v *Integer) UnmarshalJSON(data []byte) error {
	data = bytes.TrimSpace(data)
	if len(data) == 0 {
		return invalid("integer", "empty JSON value")
	}
	value := string(data)
	if data[0] == '"' {
		if err := json.Unmarshal(data, &value); err != nil {
			return invalid("integer", "malformed decimal string")
		}
	}
	start := 0
	if len(value) > 0 && value[0] == '-' {
		start = 1
	}
	if start == len(value) {
		return invalid("integer", "expected decimal digits")
	}
	for i := start; i < len(value); i++ {
		if value[i] < '0' || value[i] > '9' {
			return invalid("integer", "only decimal integers are supported")
		}
	}
	parsed, err := strconv.ParseInt(value, 10, 64)
	if err != nil {
		return unsupported("integer", "value exceeds int64")
	}
	*v = Integer(parsed)
	return nil
}

func (v Integer) MarshalJSON() ([]byte, error) {
	return []byte(strconv.Quote(strconv.FormatInt(int64(v), 10))), nil
}

type fieldSet map[string]struct{}

func decodeRecord(data []byte, target any) (fieldSet, error) {
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(data, &raw); err != nil || raw == nil {
		return nil, invalid("JSON", "expected an object")
	}
	if err := json.Unmarshal(data, target); err != nil {
		if IsInvalidInput(err) || IsUnsupportedRule(err) {
			return nil, err
		}
		return nil, invalid("JSON", "field has an invalid type")
	}
	fields := make(fieldSet, len(raw))
	for name, value := range raw {
		if !bytes.Equal(bytes.TrimSpace(value), []byte("null")) {
			fields[name] = struct{}{}
		}
	}
	return fields, nil
}

func requireFields(fields fieldSet, names ...string) error {
	// Go-native typed values are explicit inputs; decoded JSON additionally
	// tracks presence so omission can never masquerade as an explicit zero.
	if fields == nil {
		return nil
	}
	for _, name := range names {
		if _, ok := fields[name]; !ok {
			return invalid(name, "required field is absent or null")
		}
	}
	return nil
}

func decodeTop(data []byte, target any) error {
	d := json.NewDecoder(bytes.NewReader(data))
	d.UseNumber()
	if err := d.Decode(target); err != nil {
		if IsInvalidInput(err) || IsUnsupportedRule(err) {
			return err
		}
		return invalid("JSON", "cannot decode object")
	}
	var extra any
	if err := d.Decode(&extra); err != io.EOF {
		return invalid("JSON", "unexpected trailing data")
	}
	return nil
}

// AccountSnapshot is the attribute-relevant subset of a raw User.Get response.
// It deliberately has no LiveResult, score, or future-event fields.
type AccountSnapshot struct {
	Cards         []UserCard      `json:"cards"`
	DeckPositions []DeckPosition  `json:"deckPositions"`
	Characters    []UserCharacter `json:"characters"`
	Staffs        []UserStaff     `json:"staffs"`
	Photos        []UserPhoto     `json:"photos"`
	fields        fieldSet
}

func (v *AccountSnapshot) UnmarshalJSON(data []byte) error {
	type plain AccountSnapshot
	var decoded plain
	fields, err := decodeRecord(data, &decoded)
	if err != nil {
		return err
	}
	*v = AccountSnapshot(decoded)
	v.fields = fields
	return nil
}

// DecodeAccountSnapshot accepts only the top-level raw User.Get response,
// not a SampleBundle effective_input mapping or an official LiveResult.
func DecodeAccountSnapshot(data []byte) (AccountSnapshot, error) {
	var account AccountSnapshot
	if err := decodeTop(data, &account); err != nil {
		return AccountSnapshot{}, err
	}
	if err := requireFields(account.fields, "cards", "deckPositions", "characters", "staffs", "photos"); err != nil {
		return AccountSnapshot{}, err
	}
	if account.Cards == nil || account.DeckPositions == nil || account.Characters == nil || account.Staffs == nil || account.Photos == nil {
		return AccountSnapshot{}, invalid("User.Get", "required collections must be arrays")
	}
	return account, nil
}

type UserCard struct {
	CardID              string  `json:"cardId"`
	Level               Integer `json:"level"`
	BaseLevel           Integer `json:"baseLevel"`
	Rarity              Integer `json:"rarity"`
	Dance               Integer `json:"dance"`
	Vocal               Integer `json:"vocal"`
	Visual              Integer `json:"visual"`
	Stamina             Integer `json:"stamina"`
	Mental              Integer `json:"mental"`
	Technique           Integer `json:"technique"`
	BaseDance           Integer `json:"baseDance"`
	BaseVocal           Integer `json:"baseVocal"`
	BaseVisual          Integer `json:"baseVisual"`
	BaseStamina         Integer `json:"baseStamina"`
	LiveAbilityID       string  `json:"liveAbilityId"`
	LiveAbilityLevel    Integer `json:"liveAbilityLevel"`
	PhotoEquipableCount Integer `json:"photoEquipableCount"`
	SkillID1            string  `json:"skillId1"`
	SkillID2            string  `json:"skillId2"`
	SkillID3            string  `json:"skillId3"`
	SkillID4            string  `json:"skillId4"`
	SkillLevel1         Integer `json:"skillLevel1"`
	SkillLevel2         Integer `json:"skillLevel2"`
	SkillLevel3         Integer `json:"skillLevel3"`
	SkillLevel4         Integer `json:"skillLevel4"`
	fields              fieldSet
}

func (v *UserCard) UnmarshalJSON(data []byte) error {
	type plain UserCard
	var decoded plain
	fields, err := decodeRecord(data, &decoded)
	if err != nil {
		return err
	}
	*v = UserCard(decoded)
	v.fields = fields
	return nil
}

type DeckPosition struct {
	Number           Integer  `json:"number"`
	Position         Integer  `json:"position"`
	CardID           string   `json:"cardId"`
	Part1AccessoryID string   `json:"part1AccessoryId"`
	Part2AccessoryID string   `json:"part2AccessoryId"`
	PhotoIDs         []string `json:"photoIds"`
	fields           fieldSet
}

func (v *DeckPosition) UnmarshalJSON(data []byte) error {
	type plain DeckPosition
	var decoded plain
	fields, err := decodeRecord(data, &decoded)
	if err != nil {
		return err
	}
	*v = DeckPosition(decoded)
	v.fields = fields
	return nil
}

type UserCharacter struct {
	CharacterID                string                  `json:"characterId"`
	CompanyEnjoyPoint          Integer                 `json:"companyEnjoyPoint"`
	CompanyBonusParameterInfos []CompanyParameterBonus `json:"companyBonusParameterInfos"`
	LightFanAmount             Integer                 `json:"lightFanAmount"`
	MiddleFanAmount            Integer                 `json:"middleFanAmount"`
	HeavyFanAmount             Integer                 `json:"heavyFanAmount"`
	AudienceCandidateAmount    Integer                 `json:"audienceCandidateAmount"`
	fields                     fieldSet
}

func (v *UserCharacter) UnmarshalJSON(data []byte) error {
	type plain UserCharacter
	var decoded plain
	fields, err := decodeRecord(data, &decoded)
	if err != nil {
		return err
	}
	*v = UserCharacter(decoded)
	v.fields = fields
	return nil
}

// HasAudienceCandidate distinguishes an explicit zero from an omitted legacy field.
func (v UserCharacter) HasAudienceCandidate() bool {
	_, present := v.fields["audienceCandidateAmount"]
	return present || v.AudienceCandidateAmount != 0
}

type CompanyParameterBonus struct {
	ParameterType Integer `json:"bonusParameterType"`
	UpPermille    Integer `json:"bonusParameterUpPermil"`
	fields        fieldSet
}

func (v *CompanyParameterBonus) UnmarshalJSON(data []byte) error {
	type plain CompanyParameterBonus
	var decoded plain
	fields, err := decodeRecord(data, &decoded)
	if err != nil {
		return err
	}
	*v = CompanyParameterBonus(decoded)
	v.fields = fields
	return nil
}

type UserStaff struct {
	ParameterType Integer `json:"parameterType"`
	Level         Integer `json:"level"`
	fields        fieldSet
}

func (v *UserStaff) UnmarshalJSON(data []byte) error {
	type plain UserStaff
	var decoded plain
	fields, err := decodeRecord(data, &decoded)
	if err != nil {
		return err
	}
	*v = UserStaff(decoded)
	v.fields = fields
	return nil
}

type UserPhoto struct {
	PhotoID      string             `json:"photoId"`
	CharacterIDs []string           `json:"characterIds,omitempty"` // Empty allows any wearer.
	Abilities    []UserPhotoAbility `json:"abilities"`
	fields       fieldSet
}

func (v *UserPhoto) UnmarshalJSON(data []byte) error {
	type plain UserPhoto
	var decoded plain
	fields, err := decodeRecord(data, &decoded)
	if err != nil {
		return err
	}
	*v = UserPhoto(decoded)
	v.fields = fields
	return nil
}

type UserPhotoAbility struct {
	PhotoAbilityID string  `json:"photoAbilityId"`
	EffectValue    Integer `json:"effectValue"`
	IsAvailable    bool    `json:"isAvailable"`
	fields         fieldSet
}

func (v *UserPhotoAbility) UnmarshalJSON(data []byte) error {
	type plain UserPhotoAbility
	var decoded plain
	fields, err := decodeRecord(data, &decoded)
	if err != nil {
		return err
	}
	*v = UserPhotoAbility(decoded)
	v.fields = fields
	return nil
}

// MasterTables names the decoded master arrays needed by these rules.
// Other master tables stay in the evidence archive and are not score input.
type MasterTables struct {
	Settings                    []Setting                    `json:"Setting"`
	Cards                       []CardDefinition             `json:"Card"`
	CardParameters              []CardParameter              `json:"CardParameter"`
	CardRarities                []CardRarity                 `json:"CardRarity"`
	LiveAbilities               []LiveAbility                `json:"LiveAbility"`
	StaffLevels                 []StaffLevel                 `json:"StaffLevel"`
	Accessories                 []Accessory                  `json:"Accessory"`
	PhotoAbilities              []PhotoAbility               `json:"PhotoAbility"`
	PhotoTargets                []PhotoAbilityTarget         `json:"PhotoAbilityTarget"`
	Characters                  []CharacterDefinition        `json:"Character"`
	CompanyEnjoyCharacterLevels []CompanyEnjoyCharacterLevel `json:"CompanyEnjoyCharacterLevel"`
	Quests                      []TransitionQuest            `json:"Quest"`
	MusicCharts                 []TransitionMusicChart       `json:"MusicChartPattern"`
	Skills                      []TransitionSkill            `json:"Skill"`
	SkillEfficacies             []TransitionSkillEfficacy    `json:"SkillEfficacy"`
	fields                      fieldSet
}

func (v *MasterTables) UnmarshalJSON(data []byte) error {
	type plain MasterTables
	var decoded plain
	fields, err := decodeRecord(data, &decoded)
	if err != nil {
		return err
	}
	*v = MasterTables(decoded)
	v.fields = fields
	return nil
}

func DecodeMasterTables(data []byte) (MasterTables, error) {
	var master MasterTables
	if err := decodeTop(data, &master); err != nil {
		return MasterTables{}, err
	}
	return master, nil
}

type Setting struct {
	CardDefaultMental                   Integer   `json:"cardDefaultMental"`
	CardDefaultTechnique                Integer   `json:"cardDefaultTechnique"`
	LiveMaxParameterBonusPermille       Integer   `json:"liveMaxParameterBonusPermil"`
	LiveLightFanAmountWeightPermille    Integer   `json:"liveLightFanAmountWeightPermil"`
	LiveMiddleFanAmountWeightPermille   Integer   `json:"liveMiddleFanAmountWeightPermil"`
	LiveHeavyFanAmountWeightPermille    Integer   `json:"liveHeavyFanAmountWeightPermil"`
	LiveMinimumGuaranteedAudienceAmount Integer   `json:"liveMinimumGuaranteedAudienceAmount"`
	SkillEfficacyTypeStrengthList       []Integer `json:"skillEfficacyTypeStrengthList"`
	SkillEfficacyTypeWeaknessDownList   []Integer `json:"skillEfficacyTypeWeaknessDownList"`
	SkillEfficacyTypeWeaknessOtherList  []Integer `json:"skillEfficacyTypeWeaknessOtherList"`
	StatusEffectTypeWeaknessDownList    []Integer `json:"statusEffectTypeWeaknessDownList"`
	StatusEffectTypeWeaknessOtherList   []Integer `json:"statusEffectTypeWeaknessOtherList"`
	fields                              fieldSet
}

func (v *Setting) UnmarshalJSON(data []byte) error {
	type plain Setting
	var decoded plain
	fields, err := decodeRecord(data, &decoded)
	if err != nil {
		return err
	}
	*v = Setting(decoded)
	v.fields = fields
	return nil
}

type CardDefinition struct {
	ID                   string  `json:"id"`
	CharacterID          string  `json:"characterId"`
	Type                 Integer `json:"type"`
	CardParameterID      string  `json:"cardParameterId"`
	LiveAbilityID        string  `json:"liveAbilityId"`
	DanceRatioPermille   Integer `json:"danceRatioPermil"`
	VocalRatioPermille   Integer `json:"vocalRatioPermil"`
	VisualRatioPermille  Integer `json:"visualRatioPermil"`
	StaminaRatioPermille Integer `json:"staminaRatioPermil"`
	fields               fieldSet
}

func (v *CardDefinition) UnmarshalJSON(data []byte) error {
	type plain CardDefinition
	var decoded plain
	fields, err := decodeRecord(data, &decoded)
	if err != nil {
		return err
	}
	*v = CardDefinition(decoded)
	v.fields = fields
	return nil
}

type CardParameter struct {
	ID           string  `json:"id"`
	Level        Integer `json:"level"`
	Value        Integer `json:"value"`
	StaminaValue Integer `json:"staminaValue"`
	fields       fieldSet
}

func (v *CardParameter) UnmarshalJSON(data []byte) error {
	type plain CardParameter
	var decoded plain
	fields, err := decodeRecord(data, &decoded)
	if err != nil {
		return err
	}
	*v = CardParameter(decoded)
	v.fields = fields
	return nil
}

type CardRarity struct {
	Rarity                 Integer `json:"rarity"`
	ParameterBonusPermille Integer `json:"parameterBonusPermil"`
	fields                 fieldSet
}

func (v *CardRarity) UnmarshalJSON(data []byte) error {
	type plain CardRarity
	var decoded plain
	fields, err := decodeRecord(data, &decoded)
	if err != nil {
		return err
	}
	*v = CardRarity(decoded)
	v.fields = fields
	return nil
}

type LiveAbility struct {
	ID     string             `json:"id"`
	Levels []LiveAbilityLevel `json:"levels"`
	fields fieldSet
}

func (v *LiveAbility) UnmarshalJSON(data []byte) error {
	type plain LiveAbility
	var decoded plain
	fields, err := decodeRecord(data, &decoded)
	if err != nil {
		return err
	}
	*v = LiveAbility(decoded)
	v.fields = fields
	return nil
}

type LiveAbilityLevel struct {
	Level    Integer `json:"level"`
	Type     Integer `json:"type"`
	Value    Integer `json:"value"`
	SkillID  string  `json:"skillId"`
	MoodType Integer `json:"moodType"`
	fields   fieldSet
}

func (v *LiveAbilityLevel) UnmarshalJSON(data []byte) error {
	type plain LiveAbilityLevel
	var decoded plain
	fields, err := decodeRecord(data, &decoded)
	if err != nil {
		return err
	}
	*v = LiveAbilityLevel(decoded)
	v.fields = fields
	return nil
}

type StaffLevel struct {
	ParameterType Integer `json:"parameterType"`
	Level         Integer `json:"level"`
	Advantage     Integer `json:"advantage"`
	fields        fieldSet
}

func (v *StaffLevel) UnmarshalJSON(data []byte) error {
	type plain StaffLevel
	var decoded plain
	fields, err := decodeRecord(data, &decoded)
	if err != nil {
		return err
	}
	*v = StaffLevel(decoded)
	v.fields = fields
	return nil
}

type Accessory struct {
	ID               string  `json:"id"`
	CharacterID      string  `json:"characterId"`
	CharacterGroupID string  `json:"characterGroupId"`
	Param1Type       Integer `json:"param1Type"`
	Param1Value      Integer `json:"param1Value"`
	Param1Permille   Integer `json:"param1Permil"`
	Param2Type       Integer `json:"param2Type"`
	Param2Value      Integer `json:"param2Value"`
	Param2Permille   Integer `json:"param2Permil"`
	fields           fieldSet
}

func (v *Accessory) UnmarshalJSON(data []byte) error {
	type plain Accessory
	var decoded plain
	fields, err := decodeRecord(data, &decoded)
	if err != nil {
		return err
	}
	*v = Accessory(decoded)
	v.fields = fields
	return nil
}

type PhotoAbility struct {
	ID                string  `json:"id"`
	AbilityType       Integer `json:"abilityType"`
	AbilityTargetID   string  `json:"abilityTargetId"`
	ConditionCardType Integer `json:"conditionCardType"`
	ConditionLiveType Integer `json:"conditionLiveType"`
	SkillID           string  `json:"skillId"`
	MoodType          Integer `json:"moodType"`
	StatusEffectType  Integer `json:"statusEffectType"`
	fields            fieldSet
}

func (v *PhotoAbility) UnmarshalJSON(data []byte) error {
	type plain PhotoAbility
	var decoded plain
	fields, err := decodeRecord(data, &decoded)
	if err != nil {
		return err
	}
	*v = PhotoAbility(decoded)
	v.fields = fields
	return nil
}

type PhotoAbilityTarget struct {
	ID       string  `json:"id"`
	Type     Integer `json:"type"`
	TargetID string  `json:"targetId"`
	fields   fieldSet
}

func (v *PhotoAbilityTarget) UnmarshalJSON(data []byte) error {
	type plain PhotoAbilityTarget
	var decoded plain
	fields, err := decodeRecord(data, &decoded)
	if err != nil {
		return err
	}
	*v = PhotoAbilityTarget(decoded)
	v.fields = fields
	return nil
}

type CharacterDefinition struct {
	ID     string  `json:"id"`
	Type   Integer `json:"type"`
	fields fieldSet
}

func (v *CharacterDefinition) UnmarshalJSON(data []byte) error {
	type plain CharacterDefinition
	var decoded plain
	fields, err := decodeRecord(data, &decoded)
	if err != nil {
		return err
	}
	*v = CharacterDefinition(decoded)
	v.fields = fields
	return nil
}

type CompanyEnjoyCharacterLevel struct {
	LevelKey      Integer `json:"levelKey"`
	RequiredPoint Integer `json:"requiredPoint"`
	ParameterType Integer `json:"bonusParameterType"`
	UpPermille    Integer `json:"bonusParameterUpPermil"`
	fields        fieldSet
}

func (v *CompanyEnjoyCharacterLevel) UnmarshalJSON(data []byte) error {
	type plain CompanyEnjoyCharacterLevel
	var decoded plain
	fields, err := decodeRecord(data, &decoded)
	if err != nil {
		return err
	}
	*v = CompanyEnjoyCharacterLevel(decoded)
	v.fields = fields
	return nil
}

type BuildOptions struct {
	LiveType int64 `json:"live_type"` // 0 unspecified, 1 Score, 2 Battle
}

type ParameterValues struct {
	Dance     Integer `json:"dance"`
	Vocal     Integer `json:"vocal"`
	Visual    Integer `json:"visual"`
	Stamina   Integer `json:"stamina"`
	Mental    Integer `json:"mental"`
	Technique Integer `json:"technique"`
}

func (v ParameterValues) array() [6]int64 {
	return [6]int64{int64(v.Dance), int64(v.Vocal), int64(v.Visual), int64(v.Stamina), int64(v.Mental), int64(v.Technique)}
}

func parameterValues(v [6]int64) ParameterValues {
	return ParameterValues{Integer(v[0]), Integer(v[1]), Integer(v[2]), Integer(v[3]), Integer(v[4]), Integer(v[5])}
}

type BonusContribution struct {
	SourceKind     string  `json:"source_kind"`
	SourceID       string  `json:"source_id"`
	Parameter      string  `json:"parameter"`
	Permille       Integer `json:"permille"`
	Flat           Integer `json:"flat"`
	SourceCardID   string  `json:"source_card_id"`
	SourcePosition *int64  `json:"source_position"`
}

type NonParameterEffect struct {
	SourceKind         string  `json:"source_kind"`
	SourceID           string  `json:"source_id"`
	EffectType         Integer `json:"effect_type"`
	Value              Integer `json:"value"`
	SourceCardID       string  `json:"source_card_id"`
	SourcePosition     *int64  `json:"source_position"`
	TargetPositions    []int64 `json:"target_positions"`
	PhotoID            string  `json:"photo_id"`
	SkillID            string  `json:"skill_id"`
	MoodType           Integer `json:"mood_type"`
	StatusEffectType   Integer `json:"status_effect_type"`
	ConditionCardType  Integer `json:"condition_card_type"`
	ConditionLiveType  Integer `json:"condition_live_type"`
	ConditionSatisfied bool    `json:"condition_satisfied"`
}

// ScoreBonusValues contains uncapped sums of eligible static effects, not
// a confirmed scoring formula. Passive skill levels are never summed here.
type ScoreBonusValues struct {
	BeatAdd                       Integer `json:"beat_add"`
	BeatMultiplyPermille          Integer `json:"beat_multiply_permille"`
	ActiveSkillAdd                Integer `json:"active_skill_add"`
	ActiveSkillMultiplyPermille   Integer `json:"active_skill_multiply_permille"`
	SpecialSkillAdd               Integer `json:"special_skill_add"`
	SpecialSkillMultiplyPermille  Integer `json:"special_skill_multiply_permille"`
	CriticalScoreMultiplyPermille Integer `json:"critical_score_multiply_permille"`
	AudienceAmountUpPermille      Integer `json:"audience_amount_up_permille"`
}

type DeckCardAttributes struct {
	Position      int64               `json:"position"`
	CardID        string              `json:"card_id"`
	CharacterID   string              `json:"character_id"`
	CardType      Integer             `json:"card_type"`
	Level         Integer             `json:"level"`
	RawParameters ParameterValues     `json:"raw_parameters"`
	Parameters    ParameterValues     `json:"parameters"`
	Bonuses       []BonusContribution `json:"bonuses"`
	ScoreBonuses  ScoreBonusValues    `json:"score_bonuses"`
}

type DeckAttributes struct {
	DeckNumber          int64                `json:"deck_number"`
	Cards               []DeckCardAttributes `json:"cards"`
	NonParameterEffects []NonParameterEffect `json:"non_parameter_effects"`
	ParameterBonusCap   Integer              `json:"parameter_bonus_cap"`
	Rules               []string             `json:"rules"`
}

type AudienceCardCandidate struct {
	Position                   int64   `json:"position"`
	CardID                     string  `json:"card_id"`
	CharacterID                string  `json:"character_id"`
	RawCandidate               Integer `json:"raw_candidate"`
	ClientModifiedCandidate    Integer `json:"client_modified_candidate"`
	UsesNormalCharacterAverage bool    `json:"uses_normal_character_average"`
}

type AudienceCandidates struct {
	DeckNumber                      int64                   `json:"deck_number"`
	Cards                           []AudienceCardCandidate `json:"cards"`
	NormalCharacterAverageCandidate Integer                 `json:"normal_character_average_candidate"`
	ServerAllocationSupported       bool                    `json:"server_allocation_supported"`
}
