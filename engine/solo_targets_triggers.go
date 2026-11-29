package engine

import (
	"cmp"
	"slices"
	"strconv"
	"strings"
)

// SoloTriggerContext captures context needed when evaluating MasterDB SkillTriggers in Solo and Battle Live.
type SoloTriggerContext struct {
	Phase               string // "opening", "pre_main", "after_opp_active", "post_main", "detail", "beat"
	ChartIndex          int
	ChartType           Integer
	ActorSlot           int // 0..9 for acting card, or -1 for LiveBonus
	ActorTeam           int // 0 (cards 1..5 / bonus 999) or 1 (cards 6..10 / bonus 1000)
	MainActorSlot       int // 0..9 for main A/SP skill actor on current chart, or -1
	MainCategory        Integer
	MainCritical        bool
	TeamCritical        [2]bool
	TeamRecovered       [2]bool
	RecoveredSlots      [2][]int32
	AnyCriticalOnChart  bool
	AnyRecoveredOnChart bool
	DeckCharacterIDs    []string
	DeckCharacterRoles  []Integer
	DeckInnateAttrs     []int // 0=Dance, 1=Vocal, 2=Visual
	Lanes               [5]Integer
	FanEngagePermille   [2]Integer // Optional per-team fan engage permille for trigger type 15
	MoodType            Integer
	MusicID             string
	TriggeredSlots      []int32 // Optional slots matching someone_* trigger
}

func teamRange(team int) int {
	if team == 1 {
		return 5
	}
	return 0
}

// evaluateSoloTrigger evaluates any MasterDB SkillTrigger in Solo or Battle context.
// It returns (matched, triggeredSlots).
func evaluateSoloTrigger(tr PlainSkillDetailTrigger, ctx SoloTriggerContext, state *soloLiveState, master SoloMasterTables) (bool, []int32) {
	if tr.ID == "" {
		return true, nil
	}
	allyBase := teamRange(ctx.ActorTeam)
	sameTeamMain := ctx.MainActorSlot >= 0 && (ctx.MainActorSlot/5) == ctx.ActorTeam
	oppTeamMain := ctx.MainActorSlot >= 0 && (ctx.MainActorSlot/5) != ctx.ActorTeam
	anyCrit := ctx.TeamCritical[ctx.ActorTeam]
	anyRec := ctx.TeamRecovered[ctx.ActorTeam]
	if !state.isBattle {
		anyCrit = ctx.AnyCriticalOnChart
		anyRec = ctx.AnyRecoveredOnChart
	}
	switch tr.Type {
	case 1: // tg-beat
		return ctx.Phase == "post_main" || ctx.Phase == "pre_main" || ctx.Phase == "detail", nil
	case 2: // tg-live_start
		return ctx.ChartIndex == 0 && (ctx.Phase == "pre_main" || ctx.Phase == "opening"), nil
	case 3: // tg-combo-<N>
		n := parseTrailingIntFromID(tr.ID)
		return state.combos[ctx.ActorTeam] >= n, nil
	case 33: // tg-combo_less_equal-<N>
		n := parseTrailingIntFromID(tr.ID)
		return state.combos[ctx.ActorTeam] <= n, nil
	case 4: // tg-more_than_character_count-<char_or_group>-<N>
		return evalMoreThanCharCountTrigger(tr, ctx), nil
	case 5: // tg-before_active_skill_by_someone
		if ctx.Phase == "pre_main" && ctx.ChartType == 2 && sameTeamMain {
			return true, []int32{int32(ctx.MainActorSlot + 1)}
		}
		return false, nil
	case 6: // tg-before_special_skill_by_someone
		if ctx.Phase == "pre_main" && ctx.ChartType == 3 && sameTeamMain {
			return true, []int32{int32(ctx.MainActorSlot + 1)}
		}
		return false, nil
	case 7: // tg-before_critical
		if (ctx.Phase == "detail" || ctx.Phase == "pre_main") && ctx.ActorSlot >= 0 && ctx.MainActorSlot == ctx.ActorSlot && ctx.MainCritical {
			return true, []int32{int32(ctx.ActorSlot + 1)}
		}
		return false, nil
	case 8: // tg-before_critical_by_someone
		if (ctx.Phase == "detail" || ctx.Phase == "pre_main") && ctx.MainCritical && sameTeamMain {
			return true, []int32{int32(ctx.MainActorSlot + 1)}
		}
		return false, nil
	case 9: // tg-critical
		if ctx.Phase == "detail" {
			return ctx.MainCritical, nil
		}
		if ctx.Phase == "after_opp_active" {
			return false, nil
		}
		return anyCrit, nil
	case 10: // tg-status-<token>
		if ctx.ActorSlot < 0 {
			return false, nil
		}
		st := soloTriggerStatusType(tr.ID, "tg-status-")
		ok := state.hasProjectedStatus(ctx.ActorSlot, st)
		if ok {
			return true, []int32{int32(ctx.ActorSlot + 1)}
		}
		return false, nil
	case 11: // tg-someone_status-<token>
		st := soloTriggerStatusType(tr.ID, "tg-someone_status-")
		var matched []int32
		for s := allyBase; s < allyBase+5; s++ {
			if state.hasProjectedStatus(s, st) {
				matched = append(matched, int32(s+1))
			}
		}
		return len(matched) > 0, matched
	case 12: // tg-stamina_lower-<pct>
		if ctx.ActorSlot < 0 {
			return false, nil
		}
		pct := parseTrailingIntFromID(tr.ID)
		return soloStaminaRatio(state.cards[ctx.ActorSlot].Stamina, state.maxStamina[ctx.ActorSlot], pct, false), nil
	case 13: // tg-stamina_higher-<pct>
		if ctx.ActorSlot < 0 {
			return false, nil
		}
		pct := parseTrailingIntFromID(tr.ID)
		return soloStaminaRatio(state.cards[ctx.ActorSlot].Stamina, state.maxStamina[ctx.ActorSlot], pct, true), nil
	case 14: // tg-someone_stamina_lower-<pct>
		pct := parseTrailingIntFromID(tr.ID)
		var matched []int32
		for s := allyBase; s < allyBase+5; s++ {
			if soloStaminaRatio(state.cards[s].Stamina, state.maxStamina[s], pct, false) {
				matched = append(matched, int32(s+1))
			}
		}
		return len(matched) > 0, matched
	case 15: // tg-fan_engage_higher-<pct>
		pct := parseTrailingIntFromID(tr.ID)
		return ctx.FanEngagePermille[ctx.ActorTeam] >= pct*10, nil
	case 16: // tg-center
		return ctx.ActorSlot >= 0 && (ctx.ActorSlot%5) == 0, nil
	case 17: // tg-mood_type-<name>
		return evalMoodTrigger(tr.ID, ctx.MoodType), nil
	case 18: // tg-music-<id>
		want := strings.TrimPrefix(tr.ID, "tg-music-")
		return ctx.MusicID == want, nil
	case 19: // tg-status_group-weekness
		if ctx.ActorSlot < 0 {
			return false, nil
		}
		return state.hasAnyStatusInSet(ctx.ActorSlot, master.WeaknessSt), nil
	case 20: // tg-someone_status_group-weekness
		var matched []int32
		for s := allyBase; s < allyBase+5; s++ {
			if state.hasAnyStatusInSet(s, master.WeaknessSt) {
				matched = append(matched, int32(s+1))
			}
		}
		return len(matched) > 0, matched
	case 21: // tg-position_attribute_vocal
		return ctx.ActorSlot >= 0 && ctx.Lanes[ctx.ActorSlot%5] == 2, nil
	case 22: // tg-position_attribute_dance
		return ctx.ActorSlot >= 0 && ctx.Lanes[ctx.ActorSlot%5] == 1, nil
	case 23: // tg-position_attribute_visual
		return ctx.ActorSlot >= 0 && ctx.Lanes[ctx.ActorSlot%5] == 3, nil
	case 26: // tg-someone_recovered
		if ctx.Phase == "after_opp_active" {
			return false, nil
		}
		if !anyRec {
			return false, nil
		}
		return true, slices.Clone(ctx.RecoveredSlots[ctx.ActorTeam])
	case 28: // tg-most_left (stage order 4-2-1-3-5 => index 3 is leftmost slot 4)
		return ctx.ActorSlot >= 0 && (ctx.ActorSlot%5) == 3, nil
	case 29: // tg-most_right (stage order 4-2-1-3-5 => index 4 is rightmost slot 5)
		return ctx.ActorSlot >= 0 && (ctx.ActorSlot%5) == 4, nil
	case 37: // tg-before_special_skill
		return ctx.Phase == "pre_main" && ctx.ChartType == 3 && ctx.ActorSlot >= 0 && ctx.MainActorSlot == ctx.ActorSlot, nil
	case 41: // tg-someone_status_effect_grade_higher_<name>-<N>
		st, thr := parseStatusGradeHigherTrigger(tr.ID)
		if st == 0 {
			return false, nil
		}
		var matched []int32
		for s := allyBase; s < allyBase+5; s++ {
			if state.projectedStatusGrade(s, st) >= thr {
				matched = append(matched, int32(s+1))
			}
		}
		return len(matched) > 0, matched
	case 43: // tg-after_active_skill_by_opponent_someone
		if state.isBattle && ctx.Phase == "after_opp_active" && ctx.ChartType == 2 && oppTeamMain {
			return true, []int32{int32(ctx.MainActorSlot + 1)}
		}
		return false, nil
	}
	return false, nil
}

var soloMoodTriggerTypes = map[string]Integer{
	"tg-mood_type-black_heart":   1,
	"tg-mood_type-black_diamond": 2,
	"tg-mood_type-black_spade":   3,
	"tg-mood_type-black_club":    4,
	"tg-mood_type-white_heart":   5,
	"tg-mood_type-white_diamond": 6,
	"tg-mood_type-white_spade":   7,
	"tg-mood_type-white_club":    8,
}

func parsePrefixedNonNegInt(id, prefix string) (Integer, bool) {
	if !strings.HasPrefix(id, prefix) {
		return 0, false
	}
	v, err := strconv.ParseInt(strings.TrimPrefix(id, prefix), 10, 64)
	if err != nil || v < 0 {
		return 0, false
	}
	return Integer(v), true
}

func parseTrailingPositiveIntStrict(id string) (int, bool) {
	i := strings.LastIndex(id, "-")
	if i < 0 {
		return 0, false
	}
	v, err := strconv.Atoi(id[i+1:])
	if err != nil || v <= 0 {
		return 0, false
	}
	return v, true
}

// validateSoloTrigger validates that a SkillTrigger has a supported type and well-formed parameters.
func validateSoloTrigger(tr PlainSkillDetailTrigger, _ SoloMasterTables) error {
	if tr.ID == "" {
		return invalid("SkillTrigger", "empty SkillTrigger id")
	}
	switch tr.Type {
	case 1, 2, 5, 6, 7, 8, 9, 16, 19, 20, 21, 22, 23, 26, 28, 29, 37, 43:
		return nil
	case 3:
		if _, ok := parsePrefixedNonNegInt(tr.ID, "tg-combo-"); !ok {
			return invalid("SkillTrigger", "malformed combo trigger "+tr.ID)
		}
		return nil
	case 33:
		if _, ok := parsePrefixedNonNegInt(tr.ID, "tg-combo_less_equal-"); !ok {
			return invalid("SkillTrigger", "malformed combo_less_equal trigger "+tr.ID)
		}
		return nil
	case 4:
		if !strings.HasPrefix(tr.ID, "tg-more_than_character_count-") || len(tr.CharacterIDs) == 0 {
			return invalid("SkillTrigger", "malformed character count trigger "+tr.ID)
		}
		if _, ok := parseTrailingPositiveIntStrict(tr.ID); !ok {
			return invalid("SkillTrigger", "missing character count threshold in "+tr.ID)
		}
		return nil
	case 10:
		if !strings.HasPrefix(tr.ID, "tg-status-") || soloTriggerStatusType(tr.ID, "tg-status-") == 0 {
			return invalid("SkillTrigger", "unknown status token in trigger "+tr.ID)
		}
		return nil
	case 11:
		if !strings.HasPrefix(tr.ID, "tg-someone_status-") || soloTriggerStatusType(tr.ID, "tg-someone_status-") == 0 {
			return invalid("SkillTrigger", "unknown status token in trigger "+tr.ID)
		}
		return nil
	case 12:
		if v, ok := parsePrefixedNonNegInt(tr.ID, "tg-stamina_lower-"); !ok || v > 100 {
			return invalid("SkillTrigger", "malformed stamina_lower trigger "+tr.ID)
		}
		return nil
	case 13:
		if v, ok := parsePrefixedNonNegInt(tr.ID, "tg-stamina_higher-"); !ok || v > 100 {
			return invalid("SkillTrigger", "malformed stamina_higher trigger "+tr.ID)
		}
		return nil
	case 14:
		if v, ok := parsePrefixedNonNegInt(tr.ID, "tg-someone_stamina_lower-"); !ok || v > 100 {
			return invalid("SkillTrigger", "malformed someone_stamina_lower trigger "+tr.ID)
		}
		return nil
	case 15:
		if _, ok := parsePrefixedNonNegInt(tr.ID, "tg-fan_engage_higher-"); !ok {
			return invalid("SkillTrigger", "malformed fan_engage_higher trigger "+tr.ID)
		}
		return nil
	case 17:
		if _, ok := soloMoodTriggerTypes[tr.ID]; !ok {
			return unsupported("live-state-general-solo-v1", "unknown MoodType trigger "+tr.ID)
		}
		return nil
	case 18:
		if !strings.HasPrefix(tr.ID, "tg-music-") || len(strings.TrimPrefix(tr.ID, "tg-music-")) == 0 {
			return invalid("SkillTrigger", "malformed music trigger "+tr.ID)
		}
		return nil
	case 41:
		st, thr := parseStatusGradeHigherTrigger(tr.ID)
		if !strings.HasPrefix(tr.ID, "tg-someone_status_effect_grade_higher_") || st == 0 || thr <= 0 {
			return invalid("SkillTrigger", "malformed status_effect_grade_higher trigger "+tr.ID)
		}
		return nil
	default:
		return unsupported("live-state-general-solo-v1", "unknown SkillTrigger type "+strconv.FormatInt(int64(tr.Type), 10)+" ("+tr.ID+")")
	}
}

// validateSoloTarget validates that a SkillTarget has a supported type and well-formed parameters.
func validateSoloTarget(target openingTarget) error {
	if target.ID == "" {
		return invalid("SkillTarget", "empty SkillTarget id")
	}
	if target.IsOpponent {
		switch target.Type {
		case 22, 24, 25:
			return nil
		case 23:
			if !strings.HasPrefix(target.ID, "target-opponent_character_type-") {
				return invalid("SkillTarget", "malformed opponent_character_type target "+target.ID)
			}
			rStr, cStr, ok := strings.Cut(strings.TrimPrefix(target.ID, "target-opponent_character_type-"), "-")
			role, rErr := strconv.Atoi(rStr)
			count, cErr := strconv.Atoi(cStr)
			if !ok || rErr != nil || cErr != nil || role <= 0 || count <= 0 {
				return invalid("SkillTarget", "invalid parameters in opponent target "+target.ID)
			}
			return nil
		case 26, 27, 28, 31:
			if _, ok := parseTrailingPositiveIntStrict(target.ID); !ok {
				return invalid("SkillTarget", "missing positive count in opponent target "+target.ID)
			}
			return nil
		case 38:
			if !strings.HasPrefix(target.ID, "target-opponent_stamina_less_than_equal-") {
				return invalid("SkillTarget", "malformed opponent_stamina target "+target.ID)
			}
			cStr, pStr, ok := strings.Cut(strings.TrimPrefix(target.ID, "target-opponent_stamina_less_than_equal-"), "-")
			count, cErr := strconv.Atoi(cStr)
			pct, pErr := strconv.ParseInt(pStr, 10, 64)
			if !ok || cErr != nil || pErr != nil || count <= 0 || pct < 0 || pct > 100 {
				return invalid("SkillTarget", "invalid parameters in opponent target "+target.ID)
			}
			return nil
		default:
			return unsupported("live-state-general-solo-v1", "unknown opponent SkillTarget type "+strconv.FormatInt(int64(target.Type), 10)+" ("+target.ID+")")
		}
	}
	switch target.Type {
	case 1, 2, 3, 15:
		return nil
	case 13:
		if target.ID == "target-trigger" {
			return nil
		}
		if !strings.HasPrefix(target.ID, "target-trigger-") {
			return invalid("SkillTarget", "malformed trigger target "+target.ID)
		}
		if _, ok := parseTrailingPositiveIntStrict(target.ID); !ok {
			return invalid("SkillTarget", "missing positive count in trigger target "+target.ID)
		}
		return nil
	case 14:
		if !strings.HasPrefix(target.ID, "target-character_type-") {
			return invalid("SkillTarget", "malformed character_type target "+target.ID)
		}
		rStr, cStr, ok := strings.Cut(strings.TrimPrefix(target.ID, "target-character_type-"), "-")
		role, rErr := strconv.Atoi(rStr)
		count, cErr := strconv.Atoi(cStr)
		if !ok || rErr != nil || cErr != nil || role <= 0 || count <= 0 {
			return invalid("SkillTarget", "invalid parameters in target "+target.ID)
		}
		return nil
	case 12:
		if !strings.HasPrefix(target.ID, "target-status-") {
			return invalid("SkillTarget", "malformed status target "+target.ID)
		}
		rest := strings.TrimPrefix(target.ID, "target-status-")
		lastDash := strings.LastIndex(rest, "-")
		if lastDash <= 0 {
			return invalid("SkillTarget", "malformed status target "+target.ID)
		}
		st := soloStatusTokens[rest[:lastDash]]
		count, cErr := strconv.Atoi(rest[lastDash+1:])
		if st == 0 || cErr != nil || count <= 0 {
			return invalid("SkillTarget", "unknown status or count in target "+target.ID)
		}
		return nil
	case 4, 6, 8, 10, 11, 16, 17, 18, 19, 20, 21:
		if _, ok := parseTrailingPositiveIntStrict(target.ID); !ok {
			return invalid("SkillTarget", "missing positive count in target "+target.ID)
		}
		return nil
	case 35:
		if !strings.HasPrefix(target.ID, "target-stamina_more_than_equal-") {
			return invalid("SkillTarget", "malformed stamina_more_than_equal target "+target.ID)
		}
		cStr, pStr, ok := strings.Cut(strings.TrimPrefix(target.ID, "target-stamina_more_than_equal-"), "-")
		count, cErr := strconv.Atoi(cStr)
		pct, pErr := strconv.ParseInt(pStr, 10, 64)
		if !ok || cErr != nil || pErr != nil || count <= 0 || pct < 0 || pct > 100 {
			return invalid("SkillTarget", "invalid parameters in target "+target.ID)
		}
		return nil
	default:
		return unsupported("live-state-general-solo-v1", "unknown SkillTarget type "+strconv.FormatInt(int64(target.Type), 10)+" ("+target.ID+")")
	}
}

// selectSoloTargetSlots evaluates any MasterDB SkillTarget in Solo or Battle context.
// Ties on ranked attributes break deterministically by slot index ascending.
func selectSoloTargetSlots(target openingTarget, effType Integer, actorSlot int, ctx SoloTriggerContext, state *soloLiveState, triggerMatchedSlots []int32) []int32 {
	allyBase := teamRange(ctx.ActorTeam)
	oppBase := teamRange(1 - ctx.ActorTeam)
	if target.IsOpponent {
		if !state.isBattle {
			return nil
		}
		var out []int32
		switch target.Type {
		case 22: // target-opponent_center
			out = []int32{int32(oppBase + 1)}
		case 23: // target-opponent_character_type-<role>-<count>
			rest := strings.TrimPrefix(target.ID, "target-opponent_character_type-")
			rStr, cStr, ok := strings.Cut(rest, "-")
			if !ok {
				return nil
			}
			role, _ := strconv.Atoi(rStr)
			count, _ := strconv.Atoi(cStr)
			out = pickMatchingSlotsInRange(oppBase, 5, count, func(s int) bool { return int(ctx.DeckCharacterRoles[s]) == role })
		case 24: // target-opponent_all
			out = []int32{int32(oppBase + 1), int32(oppBase + 2), int32(oppBase + 3), int32(oppBase + 4), int32(oppBase + 5)}
		case 25: // target-opponent_same_position
			if actorSlot < 0 {
				return nil
			}
			out = []int32{int32(oppBase + (actorSlot % 5) + 1)}
		case 26, 27, 28: // target-opponent_vocal, dance, visual
			wantAttr := [...]int{1, 0, 2}[target.Type-26]
			count := int(parseTrailingIntFromID(target.ID))
			out = pickMatchingSlotsInRange(oppBase, 5, count, func(s int) bool { return ctx.DeckInnateAttrs[s] == wantAttr })
		case 31: // target-opponent_position_attribute_dance-<count>
			count := int(parseTrailingIntFromID(target.ID))
			out = pickMatchingSlotsInRange(oppBase, 5, count, func(s int) bool { return ctx.Lanes[s%5] == 1 })
		case 38: // target-opponent_stamina_less_than_equal-<count>-<pct>
			rest := strings.TrimPrefix(target.ID, "target-opponent_stamina_less_than_equal-")
			cStr, pStr, ok := strings.Cut(rest, "-")
			if !ok {
				return nil
			}
			count, _ := strconv.Atoi(cStr)
			pct, _ := strconv.ParseInt(pStr, 10, 64)
			out = pickMatchingSlotsInRange(oppBase, 5, count, func(s int) bool {
				return soloStaminaRatio(state.cards[s].Stamina, state.maxStamina[s], Integer(pct), false)
			})
		}
		// Cover (Status 26 / eff 75) redirects each non-AoE opponent-targeted weakness hit
		// (Setting.skillEfficacyTypeWeaknessDownList ∪ skillEfficacyTypeWeaknessOtherList)
		// to the covering opponent card(s). Multi-target skills apply once per covered original target.
		coverEligible := effType != 0 && (len(state.master.WeaknessEff) == 0 || state.master.WeaknessEff[int32(effType)])
		if len(out) > 0 && target.Type != 24 && coverEligible {
			var cover []int32
			for s := oppBase; s < oppBase+5; s++ {
				if state.hasProjectedStatus(s, 26) {
					cover = append(cover, int32(s+1))
				}
			}
			if len(cover) > 0 {
				redirected := make([]int32, 0, len(out)*len(cover))
				for range out {
					redirected = append(redirected, cover...)
				}
				return redirected
			}
		}
		return out
	}
	switch target.Type {
	case 1: // target-self
		if actorSlot < 0 {
			return nil
		}
		return []int32{int32(actorSlot + 1)}
	case 2: // target-all
		return []int32{int32(allyBase + 1), int32(allyBase + 2), int32(allyBase + 3), int32(allyBase + 4), int32(allyBase + 5)}
	case 3: // target-center
		return []int32{int32(allyBase + 1)}
	case 15: // target-neighbor
		if actorSlot < 0 {
			return nil
		}
		localNeighbors := [...][]int32{{2, 3}, {1, 4}, {1, 5}, {2}, {3}}[actorSlot%5]
		out := make([]int32, len(localNeighbors))
		for i, n := range localNeighbors {
			out[i] = int32(allyBase) + n
		}
		return out
	case 13: // target-trigger, target-trigger-2
		limit := 1
		if n := parseTrailingIntFromID(target.ID); target.ID != "target-trigger" && n > 0 {
			limit = int(n)
		}
		if len(triggerMatchedSlots) > limit {
			return triggerMatchedSlots[:limit]
		}
		return slices.Clone(triggerMatchedSlots)
	case 14: // target-character_type-<role>-<count>
		rest := strings.TrimPrefix(target.ID, "target-character_type-")
		rStr, cStr, ok := strings.Cut(rest, "-")
		if !ok {
			return nil
		}
		role, _ := strconv.Atoi(rStr)
		count, _ := strconv.Atoi(cStr)
		return pickMatchingSlotsInRange(allyBase, 5, count, func(s int) bool { return int(ctx.DeckCharacterRoles[s]) == role })
	case 16, 17, 18: // vocal, dance, visual innate attribute
		wantAttr := [...]int{1, 0, 2}[target.Type-16]
		count := int(parseTrailingIntFromID(target.ID))
		return pickMatchingSlotsInRange(allyBase, 5, count, func(s int) bool { return ctx.DeckInnateAttrs[s] == wantAttr })
	case 19, 20, 21: // position_attribute_vocal/dance/visual
		wantLane := [...]Integer{2, 1, 3}[target.Type-19]
		count := int(parseTrailingIntFromID(target.ID))
		return pickMatchingSlotsInRange(allyBase, 5, count, func(s int) bool { return ctx.Lanes[s%5] == wantLane })
	case 4, 6, 8: // dance_higher, vocal_higher, visual_higher
		attrIdx := int((target.Type - 4) / 2)
		count := int(parseTrailingIntFromID(target.ID))
		return pickRankedSlotsInRange(allyBase, 5, count, true, func(s int) Integer {
			c := state.cards[s]
			return [...]Integer{c.Dance, c.Vocal, c.Visual}[attrIdx]
		})
	case 10: // stamina_higher
		count := int(parseTrailingIntFromID(target.ID))
		return pickRankedSlotsInRange(allyBase, 5, count, true, func(s int) Integer { return state.cards[s].Stamina })
	case 11: // stamina_lower
		count := int(parseTrailingIntFromID(target.ID))
		return pickRankedSlotsInRange(allyBase, 5, count, false, func(s int) Integer { return state.cards[s].Stamina })
	case 12: // target-status-<token>-<count>
		rest := strings.TrimPrefix(target.ID, "target-status-")
		lastDash := strings.LastIndex(rest, "-")
		if lastDash <= 0 {
			return nil
		}
		st := soloStatusTokens[rest[:lastDash]]
		count, _ := strconv.Atoi(rest[lastDash+1:])
		return pickMatchingSlotsInRange(allyBase, 5, count, func(s int) bool { return state.hasProjectedStatus(s, st) })
	case 35: // target-stamina_more_than_equal-<count>-<pct>
		rest := strings.TrimPrefix(target.ID, "target-stamina_more_than_equal-")
		cStr, pStr, ok := strings.Cut(rest, "-")
		if !ok {
			return nil
		}
		count, _ := strconv.Atoi(cStr)
		pct, _ := strconv.ParseInt(pStr, 10, 64)
		return pickMatchingSlotsInRange(allyBase, 5, count, func(s int) bool {
			return soloStaminaRatio(state.cards[s].Stamina, state.maxStamina[s], Integer(pct), true)
		})
	}
	return nil
}

func pickMatchingSlotsInRange(start, length, limit int, match func(slot int) bool) []int32 {
	out := make([]int32, 0, limit)
	for s := start; s < start+length; s++ {
		if match(s) {
			out = append(out, int32(s+1))
			if limit > 0 && len(out) >= limit {
				break
			}
		}
	}
	return out
}

func pickRankedSlotsInRange(start, length, limit int, desc bool, score func(slot int) Integer) []int32 {
	slots := make([]int32, length)
	for i := 0; i < length; i++ {
		slots[i] = int32(start + i + 1)
	}
	slices.SortStableFunc(slots, func(a, b int32) int {
		va, vb := score(int(a-1)), score(int(b-1))
		if va == vb {
			return cmp.Compare(a, b)
		}
		if desc {
			return cmp.Compare(vb, va)
		}
		return cmp.Compare(va, vb)
	})
	if limit > len(slots) {
		limit = len(slots)
	}
	return slots[:limit]
}

func soloStaminaRatio(cur, max, pct Integer, higher bool) bool {
	if max <= 0 || cur < 0 {
		return false
	}
	whole, rem := max/100*pct, (max%100)*pct
	if higher {
		return cur >= whole+(rem+99)/100
	}
	return cur <= whole+rem/100
}

func parseTrailingIntFromID(id string) Integer {
	if i := strings.LastIndex(id, "-"); i >= 0 {
		if v, err := strconv.ParseInt(id[i+1:], 10, 64); err == nil {
			return Integer(v)
		}
	}
	return 0
}

func soloTriggerStatusType(id, prefix string) int32 {
	tok := strings.TrimPrefix(id, prefix)
	return soloStatusTokens[tok]
}

func parseStatusGradeHigherTrigger(id string) (int32, Integer) {
	// e.g. tg-someone_status_effect_grade_higher_vocal_boost-10 or ...audience_amount_increase -10
	rest := strings.TrimPrefix(id, "tg-someone_status_effect_grade_higher_")
	lastDash := strings.LastIndex(rest, "-")
	if lastDash <= 0 {
		return 0, 0
	}
	tok := strings.TrimSpace(rest[:lastDash])
	thr, err := strconv.ParseInt(strings.TrimSpace(rest[lastDash+1:]), 10, 64)
	if err != nil {
		return 0, 0
	}
	return soloStatusTokens[tok], Integer(thr)
}

func evalMoreThanCharCountTrigger(tr PlainSkillDetailTrigger, ctx SoloTriggerContext) bool {
	need := int(parseTrailingIntFromID(tr.ID))
	if need <= 0 {
		need = 1
	}
	if len(tr.CharacterIDs) == 0 {
		return need <= 1
	}
	allyBase := teamRange(ctx.ActorTeam)
	count := 0
	for _, cid := range ctx.DeckCharacterIDs[allyBase : allyBase+5] {
		if slices.Contains(tr.CharacterIDs, cid) {
			count++
		}
	}
	return count >= need
}

func evalMoodTrigger(id string, mood Integer) bool {
	if mood <= 0 {
		return false
	}
	want, ok := soloMoodTriggerTypes[id]
	return ok && mood == want
}
