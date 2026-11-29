# SolisBeatEngine Scoring Model

This reference specifies how `SolisBeatEngine` calculates Solo Live (`EvaluateSoloLive`) and 5v5 Live Battle (`SimulateBattleLive`) scores, skill activations, critical hits, stamina fees, audience/buff projections, and Battle lane clashes.

All rates and multipliers use **permille (`‰`, `1000 = 1.0`)** unless stated otherwise. Integer division `floor(a / b)` denotes exact truncation toward zero on nonnegative integers (`big.Int.Quo` or Go `int64` division). Status labels distinguish **MasterDB-driven**, **Inferred** (derived from live reports / client inspection), **Calibrated** (empirically estimated constant or external supplement), and **Unsupported (fail-closed)** behavior.

---

## Compact Formula Table

| Rule | Equation / Decision | Caps & Rounding | Provenance | Go Implementation |
|---|---|---|---|---|
| **Pre-start `beat_rate_permille`** | External override for `musicId`, else `floor((16000 + t1 + 1) / (2 * (t1 + 1)))` using Type-1 Beat count `t1` of standard `-001` pattern (falling back to current pattern if `-001` is absent). In Battle with empty `musicId`, uses `floor(8000 / currentBeatCount)` | Round-half-up integer permille (`floor(8000 / B)` if Battle `musicId == ""`); automatic derivation fails closed on unverified legacy music (`music-hsm-007-gwhs-01`), while an explicit positive `beat_rate_permille` bypasses derivation as a caller-supplied assumption. On the CLI, omitting `beat_rate_permille` on `musicId`-backed quests requires `--music-supplement` | Inferred + Calibrated supplement (`13` legacy overrides) | [`DerivePrestartBeatRatePermille`](../engine/solo_master.go#L395), [`SimulateBattleLive`](../engine/battle_engine.go#L221) |
| **Client pre-Live A/SP rate** | `occ = min(1, float32(aud)/float32(cap))` (`0.0` if `aud == 0` or `cap == 0`); `rate = min(1, occ * float32(float64(Mental) / (float64(MentalThreshold) * float64(Pressure)/1000)))` | `float32` rounding after `double` division; capped at `1.0`; preview only (`ServerEquivalenceVerified = false`) | Inferred (client 6.1.0 `CalcSkillRate`) | [`ClientOccupationRate`](../engine/client_skill_rate.go#L28), [`ClientSkillSuccessRate`](../engine/client_skill_rate.go#L42) |
| **Runtime A/SP activation** | If `MentalThreshold <= 0`, delegates to `checkProbability(prob)`; else `basePpm = floor(Mental * 10^9 * occNum / (MentalThreshold * Pressure * occDen))`, `totalPpm = basePpm + Status13 * 1000`; **only if `prob < 1000`**: `totalPpm = floor(totalPpm * prob / 1000)`; fires if `rng.Int63n(10^6) < totalPpm` | Exact `big.Int` ppm; `occNum/occDen = totalAud/MaxCapacity` only when `MaxCapacity > 0 && totalAud > 0 && totalAud < MaxCapacity` (`totalAud == 0` skips occupation reduction in runtime); activation capped at `100%` (`10^6` ppm) | Inferred (omits unverified `Status 14` low-Mental penalty) | [`checkMainSkillProbability`](../engine/solo_engine.go#L1467) |
| **Runtime Card/Photo Passive (`P`)** | Eligibility (trigger, CT, remain count, stamina, no `Status 1009`), then `checkProbability(prob)`: if `prob >= 1000`, `true`; else `eff = floor(prob * (1000 + Status13) / 1000)`, fires if `rng.Intn(1000) < eff`. Autonomous `crit = false`; replay honors `Activated` & `Critical` overrides | Integer permille truncation; Mental-invariant; `0` autonomous crits | Inferred | [`checkProbability`](../engine/solo_engine.go#L1448), [`scanCardPassives`](../engine/solo_engine.go#L1802) |
| **Stage `LiveBonus`** | Ignores `level.ProbabilityPermille` (fires even at `0‰` once trigger, CT, and remain-count gates pass); always `crit = false`; replay honors only `DrawPermil` / `DetailDrawPermils` (ignores `Activated` & `Critical`) | No probability roll; no stamina fee; never crits | Inferred | [`runLiveBonusScan`](../engine/solo_engine.go#L1719) |
| **Critical probability (Beat, A, SP)** | `p = min(1, min(0.5, Technique / (20 * T_crit)) + Status7 / 1000)` via exact `big.Int` denominator `D = 20000 * T_crit`; `T_crit` priority: `input > supplement > min(MentalThreshold, 3150)` | Base capped at `50%` (`500‰`), total capped at `100%` (`1000‰`); if `20000 * T_crit` overflows `int64`, falls back to `10^9` ppb via `big.Int`; if `T_crit == 0`, falls back to `min(500, floor(Tech/50)) + Status7` | Inferred + Calibrated supplement (`551` tower quest overrides) | [`checkCritical`](../engine/solo_engine.go#L1508) |
| **Critical score multiplier** | `critF = 1000` if non-crit, else `1500 + StaticCritBonus + Status8.Value` | Uncapped integer permille | MasterDB + Inferred | [`computeBeatScoreDirect`](../engine/solo_engine.go#L2173), [`computeSkillDetailScoreWithScale`](../engine/solo_engine.go#L3307) |
| **Per-event random draw** | `draw = 950 + (rng.Intn(200) + 1) / 2` (exact rounded continuous `Uniform(950.0, 1050.0)`) | Endpoints `950, 1050` weight `1/200`; `951..1049` weight `1/100`; independent per Beat, scoring detail, and `Status 23` implicit score | Inferred | [`drawPermilChecked`](../engine/solo_engine.go#L1571) |
| **Beat score** | `base = sum_{c in {D,V,Vi}} floor(stat_c * beatWeight_c / 1000)`; `bonus = 1000 + StaticBeatBonus + Status4 + Status5 + Status57`; `score = floor(base * beatRate * audF * comboF * bonus * critF [* charAdv] * draw / 1000^k) + StaticFlatBeatAdd` | Per-axis `floor` in `base`; single exact `big.Int` `floor` over `k = 6` (`k = 7` if `charAdv != 1000`), then `+ flat` (`Status 57` branch retained in Beat scoring while `eff 109` is rejected at parse time) | MasterDB + Inferred | [`executeBeats`](../engine/solo_engine.go#L2059), [`computeBeatScoreDirect`](../engine/solo_engine.go#L2173), [`floorPermilleProductWithFlat`](../engine/score_math.go#L23) |
| **Skill detail score (A, SP, P)** | `score = floor(laneAttr * effRate * questW * audF * comboF * bonus * critF [* charAdv] * draw / 1000^k) + flatAdd` | Single exact `big.Int` `floor` over `k = 7` (`k = 8` if `charAdv != 1000`), then `+ flatAdd`; `eff 70` uses target's `cardScore` without `audF`/`comboF` (`k = 5` or `6`) | MasterDB + Inferred / Calibrated per efficacy | [`computeSkillDetailScore`](../engine/solo_engine.go#L3016), [`computeSkillDetailScoreWithScale`](../engine/solo_engine.go#L3021) |
| **Stamina fee** | `base = level.Stamina + floor(level.StaminaPermille * maxStamina / 1000)`; `w = skillStaminaWeightPermil` if `> 0`, else `1000`; `step1 = floor(base * w / 1000)`; `fee = floor(step1 * max(0, 1000 - St9 + St1005 + St18/19/20.Value2) / 1000)` | Missing or non-positive `skillStaminaWeightPermil` defaults to `1000‰`; two-step integer `floor` (intermediate truncation required); factor floored at `0` | MasterDB + Inferred | [`staminaConsumptionFactor`](../engine/solo_engine.go#L1409), [`staminaFee`](../engine/solo_engine.go#L1428) |
| **Audience factor** | `w[j] = max(0, seat[j] * (1000 + St11_j - St1006_j))`; if `totalAud > 0 && sumW > 0 && sumW != totalAud * 1000`, `effSeat = ceil(w[slot] * totalAud / sumW)`, else `floor(w[slot] / 1000)`; lookup `QuestAudienceAdvantage(effSeat)` + `directBonus` | Exact `big.Int` ceiling renormalization `(w[slot]*totalAud + sumW - 1) / sumW`; `directBonus` adds self `St11.Value2` and cross-card (`j != slot`) `St1006.Value2` | MasterDB + Inferred | [`audienceWeightsAndDirectBonus`](../engine/solo_engine.go#L1604), [`audienceFactor`](../engine/solo_engine.go#L1641) |
| **Attribute projection** | `stat = floor(baseAttr * max(0, 1000 + Up - Down + Boost) / 1000)` per axis (Dance/Vocal/Visual) | Factor clamped `>= 0`; integer truncation per axis | MasterDB + Inferred | [`reprojectCard`](../engine/solo_engine.go#L1384) |
| **Battle clash power** | `clashPwr = int64(laneAttr) * int64(battleClashStaminaPermil(st, maxSt) + Status13.Value2)` | Exact 64-bit integer product; 5%-stepped stamina multiplier `[300..1000]`; `Status13.Value2 = floor(3 * Value / 4)`; snapshotted **before** `pre_main` passives; ties break to Team 1 (`s0`) | Inferred | [`battleClashStaminaPermil`](../engine/battle_engine.go#L558), [`battleClashPower`](../engine/battle_engine.go#L584) |
| **Core fan rate (`eff 5`)** | `corePermil = floor(1000 * (middle + 2 * heavy) / (2 * (light + middle + heavy)))` (`0` if total fans `0`) | Exact integer truncation (`int32` domain check on `2 * total`); Go library function only (not in `client-skill-rate` CLI) | Inferred (client 6.1.0 `UserCharacter`) | [`ClientCoreFanRatePermille`](../engine/client_skill_rate.go#L12) |

---

## 1. Execution Lifecycle & Evaluation Order

Both [`EvaluateSoloLive`](../engine/solo_engine.go#L909) (5 cards, slots `0..4`, `card_index 1..5`) and [`SimulateBattleLive`](../engine/battle_engine.go#L179) (10 cards, Team 1 slots `0..4` / `1..5`, Team 2 slots `5..9` / `6..10`) share `soloLiveState` and iterate over `MusicChartPattern` rows sorted ascending by `number` (skipping `type == 0`).

When a chart contains Beat rows (`type == 1`) and `beat_rate_permille` is omitted (`0`):
- In Solo (`solo_engine.go:941`) and in Battle when `quest.MusicID != ""` (`battle_engine.go:221`), [`DerivePrestartBeatRatePermille`](../engine/solo_master.go#L395) checks external `MusicBeatRateOverrides` / `MusicBeatRateUnverified` first, then selects the Type-1 Beat count `t1` from the standard `-001` chart pattern (falling back to `quest.MusicChartPatternID` itself if no `-001` pattern is present, [`solo_master.go:428`](../engine/solo_master.go#L428)) and computes `floor((16000 + t1 + 1) / (2 * (t1 + 1)))`.
- In Battle when `quest.MusicID == ""` (`battle_engine.go:228-238`), automatic derivation falls back to exact integer `floor(8000 / currentBeatCount)`.
- Supplying an explicit positive `beat_rate_permille` bypasses automatic derivation and runs directly as a caller-supplied assumption (even for an unverified music ID in the supplement). On the CLI, omitting `beat_rate_permille` for `solo-simulate`/`solo-monte-carlo` or for any `musicId`-backed `battle-simulate`/`battle-monte-carlo` quest requires passing `--music-supplement` even for ordinary formula-derived songs.

### Per-Chart Evaluation Order

Ordering affects stamina availability, buff visibility, combo values, and intermediate score snapshots:

1. **Wake held buffs** ([`wakeHeldForChart`](../engine/solo_engine.go#L1128)): On A (`type == 2`) or SP (`type == 3`) charts, any buffs migrated onto the acting lane slot(s) via `eff 47/48` (`heldBeforeA` / `heldBeforeSP`) move into `active` and trigger `reprojectCard`.
2. **Pre-`pre_main` lock or clash snapshot**:
   - **Solo**: `prepareMainCandidate(mainSlot, wantCat)` locks `preChosen` **before** `pre_main` passives ([`solo_engine.go:1017`](../engine/solo_engine.go#L1017)). If `pre_main` drains stamina so `0 < Stamina < fee` (and the card does not gain `Status 1004`), the locked main skill still fires, logs its full `fee`, and clamps remaining stamina to `0`.
   - **Battle**: `clashPwr0` and `clashPwr1` are snapshotted immediately after `wakeHeldForChart` and **before** `pre_main` passives run ([`battle_engine.go:304`](../engine/battle_engine.go#L304)). Buffs or drains applied during `pre_main` do not alter that chart's clash ranking.
3. **Chart-start `pre_main` passive & LiveBonus scan** ([`runPassiveScan`](../engine/solo_engine.go#L1989) with `soloTrigFilterExcludeBeforeCrit`):
   - Stage `LiveBonus` skills (`card_index 999` Team 1, `1000` Team 2) run first via [`runLiveBonusScan`](../engine/solo_engine.go#L1719).
   - Card/photo passives (`CategoryType == 3`) run via [`scanCardPassives`](../engine/solo_engine.go#L1802) in **descending current `Mental` order** (ties broken by lower `slot` index), skipping cards with `Status 1009` (`passive_skill_impossible`). Each card may fire at most one native passive (`SkillIndex < 1000`) and one photo passive (`SkillIndex >= 1000`) per chart (`actedChart[slot][kindIdx]`).
4. **Main chart action**:
   - **Beat (`type == 1`)** ([`executeBeats`](../engine/solo_engine.go#L2059)): Loops `slot = 0..n-1`. For each card:
     1. Evaluates `crit = checkCritical(slot)` (unless explicit decision provided).
     2. If `crit == true`, immediately runs `runPassiveScan(..., soloTrigFilterOnlyBeforeCrit)` (`Trigger 7/8` and triggerless `TriggerID == ""` passives that became affordable), tagging emitted passives with `before_beat_card_index = slot + 1`.
     3. Samples independent `draw = drawPermilChecked()` and computes the Beat score using post-`before_critical` effects.
     4. After all cards finish, credits **all** Beat scores to `userScores` and `cardScores` together (so beat-interleaved `before_critical` passives observe pre-beat `userScores`), then increments team combo(s) by `+1`.
   - **A (`type == 2`) / SP (`type == 3`)**:
     - **Battle only**: [`resolveBattleClash`](../engine/battle_engine.go#L452) determines `(winnerSlot, winSkill, laneFailures)` (Section 5).
     - [`executeMainWithBeforePassives`](../engine/solo_engine.go#L2262):
       1. *(Battle only, `skipPass1=false`)* Runs Pass 1 `pre_main` passives with `MainActorSlot = winnerSlot` (`Trigger 5/6/37` `before_active`/`before_special`).
       2. Computes `fee = staminaFee(mainSlot, chosen.level)`, deducts `fee` (clamped at `0`), and adds unclamped `fee` to `cumStaminaPaid[mainSlot]` **before** checking activation or running Pass 2.
       3. Evaluates `fired = checkMainSkillProbability(...)`; if `fired`, evaluates `crit = checkCritical(...)`.
       4. If `fired && crit`, runs Pass 2 `before_critical` passives (`soloTrigFilterOnlyBeforeCrit`: `Trigger 7/8` and newly affordable triggerless passives) before scoring.
       5. [`executeMainCandidateWithOutcome`](../engine/solo_engine.go#L2323): On **Miss** (`!fired`), resets the acting team's combo to `0` unless protected by `Status 10` (`combo_continuation`) and records `BattleFailureMiss (7)` (in Battle, the opposing lane slot's team also breaks combo unless protected by `Status 10`). On **Hit**, increments `actCounts[slot]`, decrements `RemainCount` if limited, executes [`applySkillDetailsFull`](../engine/solo_engine.go#L2385), sets cooldown `skillCooldownDuration(slot, chosen)` (or `0` if `RemainCount == 0`), and increments the acting team's combo by `+1`.
       6. *(Battle A-skill only)* If the A-skill succeeded, scans `after_opp_active` passives (`Trigger 43` `tg-after_active_skill_by_opponent_someone`).
     - If no card can activate: records failure(s), breaks combo unless `Status 10` protects the slot, and defers triggerless passives/LiveBonus on `ChartIndex > 0` to `post_main`.
5. **End-of-chart tick** ([`tickEndOfChart`](../engine/solo_engine.go#L3325)):
   - For each card: sums `Status 24` continuous recovery (`recSum`) and `Status 1007` continuous drain (`drainSum`, scaled with the same two-step floor as `staminaFee`), adds unclamped `drainSum` to `cumStaminaPaid[slot]`, marks `teamRec` / `chartRecoveredSlots` whenever `recSum > 0`, and applies `stamina = clamp(stamina + recSum - drainSum, 0, maxStamina)` **net before clamping**.
   - Decrements positive skill cooltimes, LiveBonus cooltimes, and status `RemainingCharts` by `1`, removing expired contributions (`RemainingCharts == 0`) and reprojecting stats.
6. **`post_main` passive & LiveBonus scan** ([`runPassiveScan`](../engine/solo_engine.go#L1989) with `soloTrigFilterAll`):
   - Runs non-recovery LiveBonus and card/photo passives, then runs recovery-triggered (`Trigger 26` `tg-someone_recovered`) LiveBonus and card/photo passives using `teamRec` and `chartRecoveredSlots`.
7. **Match outcome**:
   - **Solo**: `Cleared = (TotalScore >= Quest.ClearScore)`.
   - **Battle**: `Cleared = (UserScores[0] > UserScores[1])`.

### Inside `applySkillDetailsFull`

Within a single activated skill ([`solo_engine.go:2385`](../engine/solo_engine.go#L2385)):

1. A pre-skill snapshot `(preSkillCards, preSkillActive)` is captured so detail-level trigger checks (`det.TriggerID`) and target selection (`selectSoloTargetSlots`) read pre-skill state consistently.
2. **Score details (`soloCatScore`) execute before non-score details**, preserving original `EfficacyIndex` order within each group.
3. Each scoring detail draws its own independent `draw_permille` via `drawPermilChecked`, computes `score`, and immediately adds `score` to `cardScores[slot]` and `userScores[slot/5]`.
4. On card/photo passives, if `Status 23` (`passive_skill_score_add`) is active on the actor **before** `applySkillDetailsFull`, a separate `preImplicitScore` (`efficacy.Type = 1`, `ratePermille = Status23.Value`, independent `draw_permille`) is computed and added to the passive's total score and ledgers ([`solo_engine.go:1924`](../engine/solo_engine.go#L1924)).

---

## 2. Activation Probability, Card/Photo Passives, and Stage `LiveBonus`

### 2.1 Client Pre-Live Preview vs. Runtime A/SP Activation

1. **Client pre-Live preview (`EstimateClientSkillRate` / `ClientSkillSuccessRate`)** ([`engine/client_skill_rate.go:28`](../engine/client_skill_rate.go#L28)):
   - Exposed via `solis-score client-skill-rate`; outputs ONLY `occupation_rate` and `skill_success_rate` (does not compute per-card core fan rate).
   - Computes `occupation = min(1.0, float32(audienceAmount) / float32(capacity))` (`0.0` if `capacity == 0` or `audienceAmount == 0`), computes `mentalRate = float32(float64(mental) / (float64(threshold) * (float64(pressurePermille) / 1000.0)))` (rounding `double` to `float32` **before** multiplying `occupation`), and returns `min(float32(1), occupation * mentalRate)`.
   - Sets `ServerEquivalenceVerified = false` — static UI preview only, never called by the runtime simulation.

2. **Runtime A/SP activation (`checkMainSkillProbability`)** ([`engine/solo_engine.go:1467`](../engine/solo_engine.go#L1467)):
   - If an explicit replay override `explicit != nil` is supplied, returns `*explicit`.
   - **Non-positive Mental threshold (`Quest.MentalThreshold <= 0`)**: Delegates directly to [`checkProbability`](../engine/solo_engine.go#L1448) using `level.ProbabilityPermille` and `Status 13`.
   - **Positive Mental threshold (`Quest.MentalThreshold > 0`)**: Computes exact integer parts-per-million (`1,000,000 = 100%`) using `big.Int`:
     - `press = QuestPressures[Quest.QuestPressureID]` (defaults to `1000` when `QuestPressureID == ""`; missing or `<= 0` rows for a non-empty `QuestPressureID` fail closed in `validateQuestRules`).
     - **Occupation scaling**: Multiplies numerator by `totalAud` and denominator by `MaxCapacity` **only when `MaxCapacity > 0 && totalAud > 0 && totalAud < MaxCapacity`**. Consequently, when `totalAud == 0`, runtime `checkMainSkillProbability` skips occupation reduction (unlike client preview `EstimateClientSkillRate`, which returns `0.0`).
     - `basePpm = floor(Mental * 1,000,000,000 [* totalAud] / (MentalThreshold * press [* MaxCapacity]))`.
     - `totalPpm = basePpm + Status13.Value * 1000`.
     - **Skill probability scaling**: Multiplies **only when `level.ProbabilityPermille < 1000`**: `totalPpm = floor(totalPpm * level.ProbabilityPermille / 1000)` ([`solo_engine.go:1495`](../engine/solo_engine.go#L1495)). When `level.ProbabilityPermille >= 1000`, this multiplication is skipped.
     - **Cap (`100%`)**: Always returns `true` when `totalPpm >= 1,000,000`, `false` when `totalPpm <= 0`, otherwise `rng.Int63n(1,000,000) < totalPpm`. (Contrast with `eff 54`'s `2000‰` scoring cap in Section 4.2.)
   - **Unverified boundary**: `Status 14` (`tension_up`) does not subtract from `totalPpm` here because its low-Mental per-grade coefficient lacks sufficient live data.

### 2.2 Card & Photo Passives (`scanCardPassives`) vs. Stage `LiveBonus` (`runLiveBonusScan`)

These two passive-category entry points have distinct firing, critical, and replay rules:

- **Card & Photo Passives** ([`scanCardPassives`](../engine/solo_engine.go#L1802)):
  - **Eligibility**: `CategoryType == 3`, `CoolTime == 0`, `!actedChart[slot][kindIdx]`, `LimitCount == 0 || RemainCount > 0`, `!hasProjectedStatus(slot, 1009)`, phase-matched trigger (`evaluateSoloTrigger == true`), and `Stamina >= staminaFee(slot, level)`.
  - **Phase routing** ([`soloPassiveTriggerMatchesPhase`](../engine/solo_engine.go#L2039)):
    - `pre_main`: Trigger types `1` (`tg-beat`), `2` (`tg-live_start`, `ChartIndex == 0`), `5` (`before_active`), `6` (`before_special`), `7` (`before_critical`), `8` (`before_critical_by_someone`), `37` (`before_special_skill`), and `tg-stamina_higher-100` (`type 13` on `ChartIndex > 0`).
    - `after_opp_active`: Trigger type `43` (`tg-after_active_skill_by_opponent_someone`, Battle only).
    - `post_main`: All other triggers (including `3/33` combo, `9` critical, `10/11/19/20/41` status, `12/13/14` stamina, `15` fan engage, `16/21/22/23/28/29` position/lane, `17` mood, `18` music, and `26` `tg-someone_recovered`).
    - Triggerless passives (`TriggerID == ""`) can fire in `pre_main` (except failed A/SP charts with `ChartIndex > 0`), in `before_critical` passes if newly affordable, or in `post_main`.
  - **Probability**: Calls `checkProbability(level.ProbabilityPermille, slot, actPtr)` ([`solo_engine.go:1891`](../engine/solo_engine.go#L1891)): returns `true` for `prob >= 1000`, else `rng.Intn(1000) < floor(prob * (1000 + Status13.Value) / 1000)` (Mental-invariant).
  - **Critical**: Always `false` in autonomous mode (`crit = false`, [`solo_engine.go:1905`](../engine/solo_engine.go#L1905)).
  - **Replay overrides**: Honors `Activated`, `Critical`, `DrawPermil`, `DetailDrawPermils`, and `ImplicitDrawPermil`.

- **Stage `LiveBonus`** ([`runLiveBonusScan`](../engine/solo_engine.go#L1719)):
  - **Eligibility**: `CoolTime == 0`, `LimitCount == 0 || RemainCount > 0`, and phase-matched trigger (triggerless LiveBonus fires on chart 0 or when a main action can occur; triggered LiveBonus is deferred past `pre_main` when a main actor is ready). Charges no stamina fee (`slot = -1`, `card_index = 999` Team 1 / `1000` Team 2).
  - **Probability**: **Ignores `level.ProbabilityPermille`** completely — even a `0‰` LiveBonus executes whenever its trigger, cooldown, and remaining-count gates pass.
  - **Critical**: Always executes with `crit = false` ([`solo_engine.go:1776`](../engine/solo_engine.go#L1776)).
  - **Replay overrides**: Reads **only** `DrawPermil` and `DetailDrawPermils` from matching `SoloPassiveDecision` entries ([`solo_engine.go:1766-1774`](../engine/solo_engine.go#L1766)); `Activated` and `Critical` flags in replay decisions are ignored on this path.

---

## 3. Critical Hits & Random Draws

### Critical Probability (`checkCritical`)

- **Beat, A, and SP** ([`checkCritical`](../engine/solo_engine.go#L1508)):
  - Resolves threshold `T_crit` in priority order:
    1. Explicit `input.CriticalThreshold` (`> 0`),
    2. External supplement `master.QuestCriticalThresholds[quest.ID]` (`> 0`),
    3. Default `min(Quest.MentalThreshold, 3150)` (`> 0`).
  - With `T_crit > 0`, forms exact `big.Int` denominator `D = 20,000 * T_crit`:
    - `baseNum = min(max(0, Technique) * 1000, 10,000 * T_crit)` — exact **`50%` base cap**.
    - `st7Num = Status7.Value * 20 * T_crit` — additive `Status 7` contribution.
    - `totalNum = baseNum + st7Num` — exact **`100%` total cap** (`totalNum >= D` always returns `true`; `totalNum <= 0` always returns `false`).
    - **Draw path**: Whenever `D` fits in `int64`, draws `rng.Int63n(D) < totalNum`. On extreme inputs where `20,000 * T_crit` overflows `int64` ([`solo_engine.go:1546-1550`](../engine/solo_engine.go#L1546)), falls back to parts-per-billion (`1,000,000,000`) via `big.Int`: `ppb = floor(totalNum * 10^9 / D)` and draws `rng.Int63n(10^9) < ppb`.
  - If both `CriticalThreshold` and `MentalThreshold` are `0` (synthetic charts), falls back to `probPermil = min(500, max(0, floor(Technique / 50))) + Status7.Value` (capped at `1000‰`) against `rng.Intn(1000)`.
- **Card/Photo Passives**: Always `crit = false` autonomously; explicit `Critical` override allowed in replay.
- **Stage `LiveBonus`**: Always `crit = false` in both autonomous and replay modes.

### Critical Score Multiplier

Applied identically to Beat, A, SP, and `eff 70` (and to card/photo P only when a replay decision sets `critical: true`):

```text
critF = 1000                                                  (if !critical)
critF = 1500 + StaticCritBonus + Status8.Value                (if critical)
```

where `StaticCritBonus` comes from pre-Live photos/accessories and `Status8.Value` is projected `critical_bonus_permil_up` (including `Status 50` amplifier).

### Independent Per-Event Score Draw (`drawPermilChecked`)

Each Beat card, each scoring detail inside an A/SP/P skill, and each passive `Status 23` implicit score draws its own integer `draw` in `[950, 1050]` ([`solo_engine.go:1571`](../engine/solo_engine.go#L1571)):

```text
draw = 950 + (rng.Intn(200) + 1) / 2
```

This reproduces rounded continuous `Uniform(950.0, 1050.0)` with zero floating-point arithmetic (`P(950) = P(1050) = 1/200`, `P(951..1049) = 1/100`, variance `833.5`).

---

## 4. Beat & Skill Scoring Formulas

### 4.1 Beat Score (`executeBeats` / `computeBeatScoreDirect`)

For card `slot` on a Type-1 Beat chart ([`solo_engine.go:2108-2195`](../engine/solo_engine.go#L2108)):

```text
weightedBase = floor(Dance * BeatDanceWeightPermil / 1000)
             + floor(Vocal * BeatVocalWeightPermil / 1000)
             + floor(Visual * BeatVisualWeightPermil / 1000)

bonus        = 1000 + StaticBeatBonus + Status4.Value + Status5.Value + Status57.Value
audF         = audBase + audDelta          // from audienceFactor(slot, totalAud)
comboF       = comboFactor(slot)           // ComboAdvantage(teamCombo), adjusted by Status 16
charAdv      = characterAdvantageFactor(slot)
```

Note on `Status 57`: [`executeBeats`](../engine/solo_engine.go#L2117) retains the `Status 57` (`beatBoostVal`) accumulation branch into `RuntimeBeatBonusPermille`, but `SkillEfficacy 109` (the efficacy that would produce `Status 57`) is explicitly rejected as `unsupported` at parse time ([`solo_master.go:977`](../engine/solo_master.go#L977)) and cannot be created from MasterDB.

Score via exact `big.Int` numerator / denominator ([`floorPermilleProductWithFlat`](../engine/score_math.go#L23)):

```text
if charAdv == 1000:
    score = floor(weightedBase * beatRate * audF * comboF * bonus * critF * draw / 1000^6) + StaticFlatBeatAdd
else:
    score = floor(weightedBase * beatRate * audF * comboF * bonus * critF * charAdv * draw / 1000^7) + StaticFlatBeatAdd
```

### 4.2 Standard & State-Dependent Skill Score (`computeSkillDetailScoreWithScale`)

For a scoring detail on card `slot` ([`solo_engine.go:3021-3323`](../engine/solo_engine.go#L3021)):

1. **Effective Rate (`effRate`) by `SkillEfficacy.Type`** (starting from nominal `rate` parsed from MasterDB `SkillEfficacy.id`):

| `Type` | Rule | Formula & Rounding | Provenance |
|---:|---|---|---|
| `1` | Fixed rate | `rate` | MasterDB |
| `4` | Less fan share | `share = clamp(floor(1000 * w[slot] / sumW), 0, 1000)`; `rem = 1000 - share`; `floor(rate * (10^9 + 450 * rem^2) / 10^9)` (`big.Int`) | Calibrated (`450`) |
| `5` | Core fan rate | `perm = ClientCoreFanRatePermille(LightFans, MiddleFans, HeavyFans)` (falls back to `FanEngagePermil[team]` only when all three card fan counts are `0`); `rate + floor(9 * rate * perm^2 / (5 * 1000^2))` ([`coreFanEffectiveRate`](../engine/score_math.go#L38)) | Inferred |
| `6` | Remaining stamina | `floor(rate * (5 * maxSt^2 + 4 * stamina^2) / (5 * maxSt^2))` (`big.Int`, [`remainingStaminaScoreRate`](../engine/score_math.go#L56)) | Inferred |
| `7` | Missing stamina | Same as Type `6` with `deficit = maxSt - stamina` | Inferred |
| `8` | More combo | `floor(rate * (110 + teamCombo) / 110)` (`big.Int`, [`skillScoreRateFromCombo`](../engine/score_math.go#L11)) | Inferred |
| `9` | Strength buff count | Count active `StrengthSt` entries `n`, capped at `9 + capDelta(Status 59)` (`Status 59` requires positive `capDelta` or fails closed); `int64(float64(rate) * (1.0 + float64(140*n)/1000.0))` | Inferred |
| `10` | Alternate trigger | `altRate` if `evaluateSoloTrigger(altTriggerID)` matches, else `rate` | MasterDB |
| `36` | Status grade | `int64(float64(rate) * (1.0 + float64(step * grade)/1000.0))`; `step = 63` (`St 6,8`), `67` (`St 7`), `70` (`St 11`), else `60` | Calibrated (`step`) |
| `39` | Prior skill activations | `prior = max(0, actCounts[slot] - 1)`; `int64(float64(rate) * (1.0 + float64(prior) * 97.0 / 1000.0))` ([`activationCountEffectiveRate`](../engine/score_math.go#L98)) | Calibrated (`97`, `float64`) |
| `43` | Cumulative stamina paid | Non-FMA `float64`: `add = float64(11 * cumStaminaPaid) / 100000.0`; `int64(float64(rate) * float64(1.0 + add))` ([`cumulativeStaminaEffectiveRate`](../engine/score_math.go#L86)) | Calibrated (`11/1e5`, non-FMA) |
| `54` | Skill success rate | If `MentalThreshold > 0`: `baseSR = floor(Mental * 10^6 [* totalAud] / (MentalThreshold * press [* MaxCapacity]))` (applying `totalAud / MaxCapacity` only when `MaxCapacity > 0 && 0 < totalAud < MaxCapacity`; fails closed on missing/non-positive `QuestPressure`). **If `MentalThreshold <= 0`**: `baseSR = level.ProbabilityPermille`, promoted to `2000` if `baseSR >= 1000`. Then `sr = min(2000, baseSR + Status13.Value)` (`2000‰` scoring cap, distinct from `100%` activation cap) and `floor(rate * (25000 + 12 * sr) / 25000)` ([`solo_engine.go:3141`](../engine/solo_engine.go#L3141), [`successRateEffectiveRate`](../engine/score_math.go#L92)) | MasterDB + Inferred |
| `55` | Current skill fee | `rate` if `fee <= 900`, `2 * rate` if `fee >= 9000`, else `floor(rate * (1 + log10(fee / 900)))` ([`staminaScoreRate`](../engine/score_math.go#L73)) | Inferred |
| `67` | Less combo (`limit = 150`) | `rate` if `combo >= 150`; else non-FMA `float64`: `r = 1.0 - float64(combo)/150.0`, `sq = float64(r*r)`, `add = float64(2.0*sq)`, `int64(float64(rate) * float64(1.0 + add))` ([`lowComboEffectiveRate`](../engine/score_math.go#L45)) | Inferred (non-FMA) |
| `68` | Character group count | Count `cnt` ally slots in `CharacterGroups[token]`; `floor(rate * (1000 + 330 * cnt) / 1000)` | Calibrated (`330`) |
| `70` | Ratio of target score | Uses target slot's current `cardScore` instead of `laneAttr`, omits `audF`/`comboF`; doubles `StaticFlatSPAdd`/`StaticFlatAAdd` when `Status 21`/`22` > 0 (see below) | Inferred |

2. **Category Modifiers & Score Product** (for all types except `70`):
   - **SP (`category == 1`)**: `effRate += Status21.Value`, `staticB = StaticSPBonus`, `flatAdd = StaticFlatSPAdd`, `questW = Quest.SpecialSkillWeightPermil` (default `1000`), `rtB = Status4 + Status12 + Status14`.
   - **A (`category == 2`)**: `effRate += Status22.Value`, `staticB = StaticABonus`, `flatAdd = StaticFlatAAdd`, `questW = Quest.ActiveSkillWeightPermil` (default `1000`), `rtB = Status4 + Status6 + Status14`.
   - **P (`category == 3`)**: `staticB = StaticPassiveBonus`, `flatAdd = StaticFlatPassive`, `questW = 1000`, `rtB = Status4 + Status17 + Status14`. (`Status 23` is scored separately as `preImplicitScore`, never added to a detail's `effRate`.)
   - `laneAttr` selects `Dance` (lane `1`), `Vocal` (lane `2`), or `Visual` (lane `3`) from `Quest.position{1..5}AttributeType` using `slot % 5`.
   - `bonus = 1000 + staticB + rtB`.
   - Single exact `big.Int` floor:
     ```text
     score = floor(laneAttr * effRate * questW * audF * comboF * bonus * critF [* charAdv] * draw / 1000^k) + flatAdd
     ```
     with `k = 7` (`charAdv == 1000`) or `k = 8` (`charAdv != 1000`).
   - **Type `70` (`score_get_by_score_ratio`)**:
     ```text
     score = floor(targetCardScore * rate * questW * bonus * critF [* charAdv] * draw / 1000^k) + flatAdd70
     ```
     with `k = 5` (`charAdv == 1000`) or `k = 6` (`charAdv != 1000`).

---

## 5. MasterDB, Audience, Stamina, Buffs, and Battle Clashes

### MasterDB Parameters & Supplements
- **Opening attributes** combine `CardParameter`, `CardRarity`, `StaffLevel`, `CompanyEnjoyCharacterLevel`, `Accessory`, and `PhotoAbility`. Equipped accessories contribute the flat and per-mille values for their listed attributes. Photos can also grant static score or critical bonuses, cooldown reductions (`31..33`), and strength modifiers (`27..30`). [Deck attribute calculation](../engine/attributes.go#L615) · [Accessory bonuses](../engine/attributes.go#L396)
- **Combo factor** ([`comboFactor`](../engine/solo_engine.go#L1666)): Looks up the highest `ComboAdvantage` threshold `<= teamCombo` for `Music.comboAdvantageId`, then applies `Status 16` (`combo_score_up`) via `1000 + floor((base - 1000) * (1000 + Status16.Value) / 1000)` ([`comboScoreFactorWithUp`](../engine/score_math.go#L103)).
- **`QuestCharacterAdvantage`** ([`characterAdvantageFactor`](../engine/solo_engine.go#L662)): Matches `CharacterIDs` or `CharacterGroups[CharacterGroupID]`; applies `AdvantagePermil` to Beat, A/SP/P, and `eff 70`. Missing group or non-positive `AdvantagePermil` fails closed.

### PvE NPC team input

The optional [NPC team file](../data/pve-npc/teams.json) is keyed by quest ID and identifies the snapshot date and MasterDB version. Each entry records the stage type and area ID. Its `roster` lists card level, rarity, and evolution level by slot. Its `cards` are resolved Battle inputs for slots 6–10. Cards start at full stamina with zero skill cooldown and the use limit for their skill level in MasterDB. Team-wide skills use the same initial state. Match audience, beat-zero activations, and random decisions are determined separately for each battle.

Given `battle-player.json` with a covered `quest_id`, the player’s five resolved cards (slots 1–5), and a positive `total_audience_amount`, this command builds an input for `battle-simulate`. For a historical replay, supply the observed per-slot audience in `card_audiences` when available.

```sh
jq --slurpfile teams data/pve-npc/teams.json '
  .quest_id as $q
  | ($teams[0].quests[$q] // error("No NPC team for " + $q)) as $npc
  | .cards = ([.cards[] | select(.card_index <= 5)] + $npc.cards)
  | .live_bonus_skills = [(.live_bonus_skills[0] // []), $npc.live_bonus_skills]
' battle-player.json > battle.json
```

### Audience & Per-Card Fan Counts
- **Opening candidate fans** — two distinct entry points:
  - **Solo deck entry ([`BuildSoloAudienceCandidates`](../engine/solo_master.go#L506))**: For normal characters (`Character.type == 1`), reads `UserCharacter.AudienceCandidateAmount` directly from the account snapshot ([`solo_master.go:555`](../engine/solo_master.go#L555)). Only for special characters (`Character.type != 1`) does it compute the weighted fan average of normal characters (`sum_g floor(avgFans_g * weight_g / 1000)`, floored at `liveMinimumGuaranteedAudienceAmount`).
  - **Standalone audience verification entry ([`BuildAudienceCandidates`](../engine/audience.go#L49), `solis-score audience-candidates`)**: Independently recomputes [`ComputeAudienceCandidate`](../engine/audience.go#L10) from 3-tier fans (`lightFanAmount`, `middleFanAmount`, `heavyFanAmount`) for every character and verifies equality with `UserCharacter.AudienceCandidateAmount` ([`audience.go:83-89`](../engine/audience.go#L83)).
- **Seat audience & redistribution** ([`seatAudience`](../engine/solo_engine.go#L1594), [`audienceWeightsAndDirectBonus`](../engine/solo_engine.go#L1604), [`audienceFactor`](../engine/solo_engine.go#L1641)):
  - Base seat is explicit `card_audiences[j]` when supplied, else `floor(totalAud / 5)` (Solo) or `floor(totalAud / 10)` (Battle).
  - For every slot `j`, `w[j] = max(0, seat[j] * (1000 + Status11_j.Value - Status1006_j.Value))` and `sumW = sum_j w[j]`.
  - When `totalAud > 0 && sumW > 0 && sumW != totalAud * 1000`, `effSeat = floor((w[slot] * totalAud + sumW - 1) / sumW)` (exact `big.Int` ceiling renormalization for both overflow and deficit); otherwise `effSeat = floor(w[slot] / 1000)`.
  - `audBase` is the highest `QuestAudienceAdvantage` entry with `audienceAmount <= effSeat`; `audDelta` adds `Status 11.Value2` on `j == slot` plus `Status 1006.Value2` on every other slot `j != slot` (across both teams in Battle).
- **Audience input by entry point.** The Battle CLI requires a positive `total_audience_amount` for both [`battle-simulate`](../cmd/solis-score/battle.go#L144) and [`battle-monte-carlo`](../cmd/solis-score/battle.go#L373). In Go, [`SimulateBattleLive`](../engine/battle_engine.go#L182) rejects negative values with `InvalidInput` and [replaces zero with `quest.MaxCapacity`](../engine/battle_engine.go#L241). The HTTP Battle service uses the same rule and [returns HTTP `422` on invalid input](../cmd/solis-live-service/main.go#L115). Solo `EvaluateSoloLive` preserves zero, which skips the occupation reduction in `checkMainSkillProbability`.
- **Executable Battle inputs & per-card 3-tier fans**: Running a Battle simulation requires only resolved opening attributes and skills for all `10` cards (opponent equipment and per-card fans are not required to execute; complete pre-match reconstruction of live server matches is tracked separately in Section 7). For `eff 5`, `SoloCardInput.{LightFans, MiddleFans, HeavyFans}` drive [`ClientCoreFanRatePermille`](../engine/client_skill_rate.go#L12); when all three are `0`, the engine falls back to team `FanEngagePermil[team]`, and when that is also `0`/omitted it continues scoring at `0‰` (nominal rate, [`solo_engine.go:3053`](../engine/solo_engine.go#L3053)).

### Stamina & Buff Projection
- **Stamina fee & recovery**: `staminaFee` ([`solo_engine.go:1428`](../engine/solo_engine.go#L1428)) substitutes `w = 1000‰` whenever `Quest.SkillStaminaWeightPermil <= 0` ([`solo_engine.go:1436`](../engine/solo_engine.go#L1436)), then applies two-step integer truncation (`floor(floor(base * w / 1000) * factor / 1000)`). Fixed recovery (`eff 23`) parses `スタミナを(\d+)回復` from `SkillEfficacy.description` first before falling back to the ID token ([`parseRecoveryAmountFromDescription`](../engine/solo_master.go#L1103)). `cumStaminaPaid` accumulates unclamped main/passive `fee`, `eff 49` drain, and `Status 1007` continuous drain.
- **Status projection** ([`projectEffects`](../engine/solo_engine.go#L1239), [`ComputeSoloStatusValue`](../engine/solo_master.go#L1184)):
  - Contributions sum grades per `StatusType`, capped at `min(LimitBreakMaxGrade, MaxGrade + capReleaseGrade[st])` where each cap-release source (`eff 76..92`) is first capped at its own `MaxGrade`.
  - In Battle, active `Status 1008` dynamically caps every `StrengthSt` status at `floor(MaxGrade * max(0, 1000 - val1008) / 1000)` during projection (original grades restore once `Status 1008` expires or is inverted by `eff 44`).
  - Additive amplifiers (`eff 93..105, 110`) add `Value` and `Value2` once onto their target `StatusType` (`Status 44` / `eff 93` uses calibrated constant `Value = 125`; `Status 11` G9 uses `Value2 = 48`; `Status 1006` uses `round(1000 * V / (3 * (5000 - V)))`; `Status 13` uses `Value2 = floor(3 * Value / 4)`).
  - **Cover (`Status 26`)**: In Battle, non-AoE (`target.Type != 24`) weakness efficacies listed in `Setting.SkillEfficacyTypeWeaknessDownList`/`OtherList` redirect onto the covering ally, preserving multi-target hit multiplicity.
  - **Weakness prevention (`Status 15`)**: Prevents `WeaknessSt` application with probability `min(1000, Value) / 1000`; prevented slots are omitted from `target_card_indexes`.
  - **Skill locks**: `Status 1004` (`eff 29`) blocks only A/SP main skills; `Status 1009` (`eff 74`) blocks only passives.

### Battle Clashes (`SimulateBattleLive`)

On Battle A/SP charts for lane position `mainPos` (`s0 = mainPos`, `s1 = 5 + mainPos`):

1. **Snapshot clash power before `pre_main`** ([`battleClashPower`](../engine/battle_engine.go#L584)):
   ```text
   clashPwr(slot) = int64(laneAttr) * int64(battleClashStaminaPermil(stamina, maxStamina) + Status13.Value2)
   ```
   where [`battleClashStaminaPermil`](../engine/battle_engine.go#L558) buckets `stamina / maxStamina` into 5% ceiling buckets `b = min(20, floor((st*20 + maxSt - 1) / maxSt))` (`300` if `st <= 0`; `1000 - 25*(20 - b)` for `b >= 10` giving `750..1000`; `max(300, 750 - 50*(10 - b))` for `1 <= b < 10` giving `300..700`). No `Status 14` penalty and no `1.5` cap apply.
2. **Three-stage resolution** ([`resolveBattleClash`](../engine/battle_engine.go#L452)):
   - **Stage 1 (Hard disqualifiers)**: Checks `Status 1004` (`BattleFailureInSkillImpossibleEffect = 5`) and missing category skill (`BattleFailureNotHaveSkill = 4`) in `[s0, s1]` order **before** clash ranking and before `type = 0` (`BattleFailureOther`) failures.
   - **Stage 2 (Ranking)**: If both survive Stage 1, ranks `[first, second]` by higher pre-`pre_main` `clashPwr` (ties go to `s0`).
   - **Stage 3 (Sequential trial)**: Tries `first`, then `second`. If `first` is eligible (`prepareMainCandidate` succeeds), `first` wins and `second` records `BattleFailureOpponentActivation (6)` (or `4/5` if hard-disqualified). If neither is eligible, both record their per-skill failures (`1 = StaminaShortage`, `2 = InCoolTime`, `3 = NoRemainingCount`).

---

## 6. Worked Synthetic Example

All inputs and expected outputs below are synthetic and regression-tested directly in `TestWorkedSyntheticExampleScoringModel`.

### Inputs

- **Quest (`syn-quest`)**: `Position1AttributeType = 2` (Vocal), `BeatWeights = (1000, 1000, 1000)`, `ActiveSkillWeightPermil = 1200`, `SkillStaminaWeightPermil = 1500`, `MaxCapacity = 1000`, `ClearScore = 10000`, `MentalThreshold = 2000`, `QuestPressure = 1200‰`, `TotalAudience = 1000` (`seat = 1000 / 5 = 200`), `beat_rate_permille = 100` (explicit).
- **Tables**: `QuestAudienceAdvantage` gives `1050‰` at `>= 200` audience; `ComboAdvantage` gives `1000‰` at combo `0` and `1020‰` at combo `1`.
- **Chart (`syn-chart-001`)**: Chart `#1` = Beat (`type = 1`); Chart `#2` = Active Skill (`type = 2`, `position = 1`).
- **Cards `1..5`**: All have `Vocal = Dance = Visual = 10000`, `Stamina = MaxStamina = 5000`, `Mental = 1800`, `Technique = 1200`. Card 1 additionally has `StaticBeatBonus = 50`, `StaticABonus = 100`, `StaticCritBonus = 150`, `StaticFlatBeatAdd = 10`, `StaticFlatAAdd = 20`, and A-skill `syn-a-1` (`stamina = 200`, `probabilityPermil = 1000`, `ef-score_get-5000` -> `rate = 5000‰`).

### Step-by-Step Calculation (Controlled Outcomes: Chart `#1` non-crit `draw = 1000`; Chart `#2` hit, crit `draw = 1000`)

1. **Chart `#1` — Beat (`combo = 0 -> comboF = 1000`, `seat = 200 -> audF = 1050`)**:
   - `weightedBase = floor(10000*1000/1000) * 3 = 30000`.
   - **Card 1** (`bonus = 1000 + 50 = 1050`, `critF = 1000`):
     `floor(30000 * 100 * 1050 * 1000 * 1050 * 1000 * 1000 / 1000^6) + 10 = floor(3307.5) + 10 = 3317`.
   - **Cards 2–5** (`bonus = 1000`, `flat = 0`):
     `floor(30000 * 100 * 1050 * 1000 * 1000 * 1000 * 1000 / 1000^6) = 3150` each (`4 * 3150 = 12600`).
   - Chart `#1` totals: `TotalScore = 3317 + 12600 = 15917`, `Combo = 1`.
2. **Chart `#2` — Active Skill on Card 1 (`combo = 1 -> comboF = 1020`, `audF = 1050`)**:
   - **Stamina fee**: `step1 = floor(200 * 1500 / 1000) = 300`; `fee = floor(300 * 1000 / 1000) = 300` -> `Stamina = 5000 - 300 = 4700`.
   - **Activation probability**:
     - Client preview (`EstimateClientSkillRate`): `occ = 1.0`, `rate = min(1, 1.0 * float32(1800 / (2000 * 1.2))) = 0.750000`.
     - Runtime (`checkMainSkillProbability`): `basePpm = floor(1800 * 10^9 / (2000 * 1200)) = 750000` ppm (`75.0%`; `prob == 1000`, so `prob` multiplication is skipped).
   - **Critical probability** (`checkCritical`):
     - `T_crit = min(2000, 3150) = 2000`, `D = 20000 * 2000 = 40000000`.
     - `p_crit = (1200 * 1000) / 40000000 = 0.03` (`3.0%`).
   - **Score** (`fired = true`, `crit = true`, `draw = 1000`):
     - `laneAttr = Vocal = 10000`, `rate = 5000`, `questW = 1200`, `bonus = 1000 + 100 = 1100`, `critF = 1500 + 150 = 1650` (`1.65x`).
     - `floor(10000 * 5000 * 1200 * 1050 * 1020 * 1100 * 1650 * 1000 / 1000^7) + 20 = floor(116631.9) + 20 = 116651`.
   - **Final Solo result**: `TotalScore = 15917 + 116651 = 132568`, `Combo = 2`, `Cleared = true` (`132568 >= 10000`).
3. **Battle Clash variant (same Chart `#2`, Card 1 `Vocal = 10000` vs Card 6 `Vocal = 8000`, full stamina `b = 20 -> 1000‰`, `Status 13 = 0`)**:
   - `clashPwr(Card 1) = 10000 * 1000 = 10,000,000 > clashPwr(Card 6) = 8000 * 1000 = 8,000,000`.
   - Card 1 wins and executes `syn-a-1`; Card 6 records `BattleFailureOpponentActivation (type = 6)`.

---

## 7. Empirical Scope and Confirmed Limitations

### Verification Modes and Build Attribution

Empirical development evidence is strictly separated across three verification modes and attributed to the exact source build on which each check actually ran. Sealed blind holdout sets remain untouched (`0` contact).

| Verification Mode | What It Establishes | Recorded Result & Tested Source Build |
|---|---|---|
| **Cleaned Public Candidate Core (this release)** | Independent clean-room build, static analysis, synthetic unit/acceptance/CLI/HTTP checks, and manifest integrity (`0` private fixtures) | **Public core tree SHA-256** (`13` scoring files in `engine/`): `95ae83204c1c648689fc30fe4ee8c164dc1506fa44a42232b4feaa05f137cc2f` (`14` `engine/*.go` incl. `core_manifest.go`: `c9948a9d14bda6cc7788390c2ca0c24137b17b51f42e48aa98f33c6baeca6a37`). Verified on this build: `go vet ./...`, `go build`, `go test -count=1 ./...`, `python3 test/run.py go -- -count=1`, and the bundled synthetic CLI and HTTP examples. Historical multi-thousand-match private-archive runs below were executed on the prior full-engine builds listed below and were not re-run on this pruned public copy. |
| **Conditional Replay (prior full-engine builds)** | Scoring formulas, state transitions, cooldowns, buffs, and discrete draw reachability given observed activation/critical/clash flags (cannot recover the original server PRNG seed or unconditioned random draw sequence) | - **Solo** (prior full-engine tree `cab706cf6a56d3e9f855bad62e91e51447abbbd7476e061c7b88a1b8b811eb1b`, 201 `engine/*.go` files, 2026-11-30): `4,036 / 4,036` matches (`2,975,834` discrete score checks).<br>- **Battle** (prior build `be9ca025…`, 2026-11-23): Team 1 `274 / 274`; observable both-sides 10-card on the original 274-match manifest `256 / 274`.<br>- **Battle PvE `eff 5` subset** (prior build `d574e740…`, 2026-11-28): `15` PvE battles drawn from that **same** 274-match manifest with per-card 3-tier catalog fans injected resolved `15 / 15` 10-card conditional checks, with `41 / 41` `eff 5` official scores reachable within legal integer draws (`0 / 41` at fixed `1000‰`). |
| **Autonomous Statistical Validation (prior full-engine builds)** | Forward seeded PRNG distributions (critical rate, activation rate, score quantiles, PIT, clash priority, win rate) | - **Solo Beat critical rate** (`cab706cf…`, 2026-11-30): `2,852,919` stable-state Beats had `20.7939%` observed vs. `20.8064%` Go mean predicted critical rate.<br>- **Solo Monte Carlo** (`99a54669…`): `40,000` runs (`S1..S5` passed, `KS p = 0.9099`).<br>- **Battle Monte Carlo & Clash** (`be9ca025…`): `7/7` checks passed (`B-Clash 5,284/5,284`, `10,800` MC runs, `Brier = 0.0177`, `54` 1-match-per-quest IID stages). |
| **Complete Both-Sides Pre-Match Reconstruction** | Deriving both teams' inputs solely from evidence available before each historical match | **Battle: `0 / 274`** (`0 / 15` on the effect `5` subset). All `271` PvE match starts record resolved NPC opening attributes. The pre-match catalogs provide rosters and fan counts but omit the parameters needed to derive those attributes independently. The `3` human PvP matches lack opponent equipment. |

The [NPC team file](../data/pve-npc/teams.json) covers 97 stages (24 Main Story, 23 regular VENUS Tower, and 50 group tower stages). Its resolved stats and skills were consistent across 601 recorded openings (271 account match starts and 330 recent-clear references, totaling 3,005 NPC card slots). All 54 account-played stages also matched an independent recent-clear record. The other 43 stages have reference coverage only. Starting stamina equaled maximum stamina in every observed slot. Validation of effect `5` used the account matches listed above.

### Confirmed Limitations & Evidence Boundaries

| Area | Classification | Status & Gap Description |
|---|---|---|
| `SkillEfficacy 108` (`Status 56`) & `109` (`Status 57`) | **Unsupported (fail-closed)** | `18` MasterDB details (`0` live captures); explicitly rejected (`IsUnsupportedRule(err) == true`) in [`solo_master.go:977`](../engine/solo_master.go#L977). `executeBeats` retains a `Status 57` beat-bonus branch ([`solo_engine.go:2117`](../engine/solo_engine.go#L2117)), which remains unreachable while `eff 109` is rejected at parse time. |
| `SkillRewrite`, `PhotoAbility 24`, `PhotoAbility 27..30` edge cases, `Status 59` missing `capDelta` | **Unsupported (fail-closed)** | Explicitly rejected rather than approximated; requires live captures before enabling. |
| Unverified legacy music (`music-hsm-007-gwhs-01`) | **Fail-closed auto-derivation / caller assumption** | Automatic `DerivePrestartBeatRatePermille` fails closed (`unsupported Music`, [`solo_master.go:405`](../engine/solo_master.go#L405)) when the bundled supplement is loaded. Supplying an explicit positive `beat_rate_permille` bypasses automatic derivation ([`solo_engine.go:941`](../engine/solo_engine.go#L941), [`battle_engine.go:221`](../engine/battle_engine.go#L221)) and runs as a caller-supplied assumption. |
| Low-Mental A/SP activation, `Status 14` penalty, and passive probability | **Limited empirical support** | All `4,036` archived Solo matches were full-house; across `65,998` comparable A/SP chances, only `56` events across `4` matches fell below cap under at least one reference model, and all `65,998` had `1000‰` native skill probability. `checkMainSkillProbability` omits any `Status 14` (`tension_up`) low-Mental penalty because live evidence is insufficient to calibrate a per-grade term. Legacy card-passive evidence at `Status 13 = 300‰` observed only `3 / 21` activations (insufficient to distinguish `10%` vs `13%`). |
| `eff 54` partial occupation (`totalAud < maxCapacity`) & `Status 15` `< 1000‰` | **Inferred (unverified branch)** | Implemented (`totalAud / MaxCapacity` scaling and `rng.Intn(1000) < Value`), but `0` real partial-occupation `eff 54` matches and `0` sub-`1000‰` `Status 15` matches were observed (all `22` MasterDB `eff 40` definitions grant grade 10 = `1000‰`). |
| Server-only MasterDB columns (`beat_rate_permille`, `T_crit`) | **Calibrated supplement** | Absent from client MasterDB; supplied via external JSON (`13` legacy music overrides; `551` elevated tower `T_crit` overrides extended across `3` tower regimes). |
| Calibrated internal constants (`eff 36`, `eff 39`, `eff 43`, `eff 4`, `eff 68`, `Status 44`, `Status 11` G9) | **Calibrated** | Empirically estimated on development captures rather than read from client MasterDB columns. |
| Server PRNG & PvE retry seed reuse | **Unobserved** | Autonomous mode uses Go's seeded PRNG; it cannot recover the original server seed. Repeated PvE Battle retries on live servers exhibited seed reuse (`35 / 41` repeated quests `>10%` draw overlap), so Battle IID checks used `1-match-per-quest` (`54` quests). |
| MasterDB detail-level empirical coverage | **Limited empirical coverage** | Type-level coverage on the frozen Solo + Battle development archive is `94 / 99` `SkillEfficacy` (`92` Team-1 verified, `2` opponent-only; `[105, 110, 111]` awaiting capture, `[108, 109]` fail-closed), `19 / 30` `SkillTrigger` (+`[18]` negative-only; `10` awaiting including unit-tested `[43]`), `27 / 28` `SkillTarget` (`[10]` uncarried), and `19 / 24` `PhotoAbility` (`[30]` separately checked via A/B screenshot control). Only `1,067 / 23,566` (~`4.53%`) individual skill-level details have strict Team-1 match hits (`12` orphan, `18` fail-closed, `22,469` awaiting live capture). |
