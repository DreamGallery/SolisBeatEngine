# SolisBeatEngine Scoring Model

This reference specifies how `SolisBeatEngine` calculates Solo Live (`EvaluateSoloLive`) and 5v5 Live Battle (`SimulateBattleLive`) scores, skill activations, critical hits, stamina fees, audience/buff projections, and Battle lane clashes.

Rates use **permille (`‰`, `1000 = 1.0`)** unless stated otherwise. For nonnegative integers, division truncates toward zero. Rules are labelled **MasterDB-driven**, **Inferred** (from reports or client code), **Calibrated** (fitted constants or supplements), or **Unsupported** (fail-closed).

Scoring, activation and critical-hit formulas read each status’s effective `Grade`, `Value` or `Value2` at the point of calculation. [Status projection](#stamina--buff-projection)

---

## Compact Formula Table

| Rule | Equation / Decision | Caps & Rounding | Provenance | Go Implementation |
|---|---|---|---|---|
| **Pre-start `beat_rate_permille`** | External override for `musicId`, else `floor((16000 + t1 + 1) / (2 * (t1 + 1)))` using Type-1 Beat count `t1` of standard `-001` pattern (falling back to current pattern if `-001` is absent). In Battle with empty `musicId`, uses `floor(8000 / currentBeatCount)` | Round half up for a quest with `musicId`. A positive `beat_rate_permille` overrides automatic derivation. | Inferred + Calibrated supplement | [`DerivePrestartBeatRatePermille`](../engine/solo_master.go#L395), [`SimulateBattleLive`](../engine/battle_engine.go#L234) |
| **Client pre-Live A/SP rate** | `occ = min(1, float32(aud)/float32(cap))` (`0.0` if `aud == 0` or `cap == 0`); `rate = min(1, occ * float32(float64(Mental) / (float64(MentalThreshold) * (float64(Pressure) / 1000))))` | `float32` rounding after `double` division; capped at `1.0`; preview only (`ServerEquivalenceVerified = false`) | Inferred (client 6.1.0 `CalcSkillRate`) | [`ClientOccupationRate`](../engine/client_skill_rate.go#L28), [`ClientSkillSuccessRate`](../engine/client_skill_rate.go#L42) |
| **Runtime A/SP activation** | With a positive Mental threshold, `basePpm = floor(Mental * 10^9 * occNum / (MentalThreshold * Pressure * occDen))`. Add `1000 * Status13.Value`, then scale by `prob / 1000` and truncate only if `prob < 1000`. | Use `occNum/occDen = totalAud/MaxCapacity` for `0 < totalAud < MaxCapacity`, otherwise `1`. Cap at `10^6` ppm. Nonpositive thresholds use `checkProbability`. | Inferred (documented `Status 14` penalty omitted pending calibration) | [`checkMainSkillProbability`](../engine/solo_engine.go#L1466) |
| **Runtime Card/Photo Passive (`P`)** | Eligibility (trigger, CT, remain count, stamina, no `Status 1009`), then `checkProbability(prob)`: if `prob >= 1000`, `true`; else `eff = floor(prob * (1000 + Status13) / 1000)`, fires if `rng.Intn(1000) < eff`. Autonomous `crit = false`; replay honors `Activated` & `Critical` overrides | Integer permille truncation; Mental-invariant; `0` autonomous crits | Inferred | [`checkProbability`](../engine/solo_engine.go#L1447), [`scanCardPassives`](../engine/solo_engine.go#L1835) |
| **Stage `LiveBonus`** | Ignores `level.ProbabilityPermille` (fires even at `0‰` once trigger, CT, and remain-count gates pass); always `crit = false`; replay honors only `DrawPermil` / `DetailDrawPermils` (ignores `Activated` & `Critical`) | No probability roll; no stamina fee; never crits | Inferred | [`runLiveBonusScan`](../engine/solo_engine.go#L1752) |
| **Critical probability (Beat, A, SP)** | `p = min(1, min(0.5, max(0, Technique) / (20 * T_crit)) + Status7.Value / 1000)`. Use the first positive threshold from input, supplement or `min(MentalThreshold, 3150)`. | Exact rational draw with denominator `20000 * T_crit` (`10^9` ppb on overflow). With no threshold, use `clamp(Technique / 50, 0, 500) + Status7.Value` in permille. | Inferred + Calibrated supplement | [`checkCritical`](../engine/solo_engine.go#L1507) |
| **Critical score multiplier** | `critF = 1000` if non-crit, else `1500 + StaticCritBonus + Status8.Value` | Uncapped integer permille | MasterDB + Inferred | [`computeBeatScoreDirect`](../engine/solo_engine.go#L2211), [`computeSkillDetailScoreWithScale`](../engine/solo_engine.go#L3064) |
| **Per-event random draw** | `draw = 950 + (rng.Intn(200) + 1) / 2` (exact rounded continuous `Uniform(950.0, 1050.0)`) | Endpoints `950, 1050` weight `1/200`; `951..1049` weight `1/100`; independent per Beat, scoring detail, and `Status 23` implicit score | Inferred | [`drawPermilChecked`](../engine/solo_engine.go#L1570) |
| **Beat score** | `base = sum_{c in {D,V,Vi}} floor(stat_c * beatWeight_c / 1000)`. `bonus = 1000 + StaticBeatBonus + Status4 + Status5 + fundedBoost`. `score = floor(base * beatRate * audF * comboF * bonus * critF [* charAdv] * draw / 1000^k) + StaticFlatBeatAdd` | `fundedBoost = 150 * grade` when the card pays the `Status 57` cost of `2 * grade`, otherwise `0`. Floor each axis in `base`, then the full product once (`k = 6`, or `7` with character advantage). | MasterDB + Inferred | [`executeBeats`](../engine/solo_engine.go#L2092), [`computeBeatScoreDirect`](../engine/solo_engine.go#L2211), [`floorPermilleProductWithFlat`](../engine/score_math.go#L23) |
| **Skill detail score (A, SP, P)** | `score = floor(laneAttr * effRate * questW * audF * comboF * bonus * critF [* charAdv] * draw / 1000^k) + flatAdd` | Single exact `big.Int` `floor` over `k = 7` (`k = 8` if `charAdv != 1000`), then `+ flatAdd`; `eff 70` uses target's `cardScore` without `audF`/`comboF` (`k = 5` or `6`) | MasterDB + Inferred / Calibrated per efficacy | [`computeSkillDetailScore`](../engine/solo_engine.go#L3059), [`computeSkillDetailScoreWithScale`](../engine/solo_engine.go#L3064) |
| **Stamina fee** | `base = level.Stamina + floor(level.StaminaPermille * maxStamina / 1000)`; `w = skillStaminaWeightPermil` if `> 0`, else `1000`; `step1 = floor(base * w / 1000)`; `fee = floor(step1 * max(0, 1000 - St9 + St1005 + St18/19/20.Value2) / 1000)` | Missing or non-positive `skillStaminaWeightPermil` defaults to `1000‰`; two-step integer `floor` (intermediate truncation required); factor floored at `0` | MasterDB + Inferred | [`staminaConsumptionFactor`](../engine/solo_engine.go#L1408), [`staminaFee`](../engine/solo_engine.go#L1427) |
| **Audience factor** | `w[j] = max(0, seat[j] * (1000 + St11_j.Value - St1006_j.Value))`. For `pool > 0`, `sumW > 0` and `sumW != pool * 1000`, `effSeat = ceil(w[slot] * pool / sumW)`, otherwise `floor(w[slot] / 1000)`. Look up `QuestAudienceAdvantage(effSeat)` and add `directBonus`. | Battle caps opening score seats per card at `floor(maxCapacity / 10)` for positive capacity. Redistribution uses an exact `big.Int` ceiling. `directBonus` sums the card’s `St11.Value2` and the other cards’ `St1006.Value2`. | MasterDB + Inferred (client preview and conditional Battle replays) | [`initBattleScoreSeats`](../engine/battle_engine.go#L197), [`audienceFactor`](../engine/solo_engine.go#L1643) |
| **Attribute projection** | `stat = floor(baseAttr * max(0, 1000 + Up - Down + Boost) / 1000)` per axis (Dance/Vocal/Visual) | Factor clamped `>= 0`; integer truncation per axis | MasterDB + Inferred | [`reprojectCard`](../engine/solo_engine.go#L1383) |
| **Battle clash power** | `clashPwr = int64(laneAttr) * int64(battleClashStaminaPermil(st, maxSt) + Status13.Value2)` | The 5%-step stamina multiplier ranges from `300` to `1000‰`. `Status13.Value2` includes the separately rounded amplifier contribution. Power is snapshotted before `pre_main`. Autonomous ties go to Team 1. | Inferred | [`battleClashStaminaPermil`](../engine/battle_engine.go#L623), [`battleClashPower`](../engine/battle_engine.go#L649) |
| **Core fan rate (`eff 5`)** | `corePermil = floor(1000 * (middle + 2 * heavy) / (2 * (light + middle + heavy)))` (`0` if total fans `0`) | Exact integer truncation (`int32` domain check on `2 * total`); Go library function only (not in `client-skill-rate` CLI) | Inferred (client 6.1.0 `UserCharacter`) | [`ClientCoreFanRatePermille`](../engine/client_skill_rate.go#L12) |

---

## 1. Execution Lifecycle & Evaluation Order

Both [`EvaluateSoloLive`](../engine/solo_engine.go#L916) (5 cards, slots `0..4`, `card_index 1..5`) and [`SimulateBattleLive`](../engine/battle_engine.go#L234) (10 cards, Team 1 slots `0..4` / `1..5`, Team 2 slots `5..9` / `6..10`) share `soloLiveState` and iterate over `MusicChartPattern` rows sorted ascending by `number` (skipping `type == 0`).

The Go API derives an omitted or zero `beat_rate_permille` only on charts with Type-1 Beats.
- For a quest with `MusicID`, use its supplement override or reject it if listed as unverified. Otherwise count Type-1 Beats (`t1`) in the standard `-001` pattern, falling back to the current chart, and round `8000 / (t1 + 1)` half up. [Derivation](../engine/solo_master.go#L395)
- Battle with empty `MusicID` uses `floor(8000 / currentBeatCount)`. Solo requires a `MusicID` for derivation. [Battle fallback](../engine/battle_engine.go#L283)
- A positive input supplies the rate directly. The CLI rejects explicit zero and requires `--music-supplement` when the rate is omitted in Solo or in Battle with a `MusicID`.

### Per-Chart Evaluation Order

1. **Wake held buffs.** A charts restore the lane card’s `heldBeforeA` buffs (`eff 45`), and SP charts restore `heldBeforeSP` (`eff 46`). Battle reprojects both lane cards before the clash. [Chart start](../engine/solo_engine.go#L1135)
2. **Pre-`pre_main` lock or clash snapshot**:
   - **Solo** reserves an eligible A/SP skill before `pre_main`. A stamina drop alone preserves the attempt, even at zero stamina. The engine rechecks the lock, cooldown and remaining uses before the activation roll. [Candidate recheck](../engine/solo_engine.go#L1067)
   - **Battle** snapshots both lane cards’ clash power after held buffs wake and before `pre_main` passives. [Clash snapshot](../engine/battle_engine.go#L369)
3. **Chart-start `pre_main` passive & LiveBonus scan** ([`runPassiveScan`](../engine/solo_engine.go#L2022) with `soloTrigFilterExcludeBeforeCrit`):
   - Stage `LiveBonus` skills (`card_index 999` Team 1, `1000` Team 2) run first via [`runLiveBonusScan`](../engine/solo_engine.go#L1752).
   - Card/photo passives (`CategoryType == 3`) run via [`scanCardPassives`](../engine/solo_engine.go#L1835) in **descending current `Mental` order** (ties broken by lower `slot` index), skipping cards with `Status 1009` (`passive_skill_impossible`). Each card may fire at most one native passive (`SkillIndex < 1000`) and one photo passive (`SkillIndex >= 1000`) per chart (`actedChart[slot][kindIdx]`).
4. **Main chart action**:
   - **Beat (`type == 1`)** ([`executeBeats`](../engine/solo_engine.go#L2092)): Loops `slot = 0..n-1`. For each card:
     1. Evaluates `crit = checkCritical(slot)` (unless explicit decision provided).
     2. If `crit == true`, immediately runs `runPassiveScan(..., soloTrigFilterOnlyBeforeCrit)` (`Trigger 7/8` and eligible triggerless passives), tagging emitted passives with `before_beat_card_index = slot + 1`.
     3. Samples `draw = drawPermilChecked()` and reads the effects after `before_critical`. If the card can pay the active Beat Boost cost, it spends the stamina before scoring this Beat. [Beat score](#41-beat-score-executebeats--computebeatscoredirect)
     4. After all cards finish, credits **all** Beat scores to `userScores` and `cardScores` together (so beat-interleaved `before_critical` passives observe pre-beat `userScores`), then increments team combo(s) by `+1`.
   - **A (`type == 2`) / SP (`type == 3`)**:
     - **Battle only**: [`resolveBattleClash`](../engine/battle_engine.go#L517) determines `(winnerSlot, winSkill, laneFailures)` (Section 5).
     - [`executeMainWithBeforePassives`](../engine/solo_engine.go#L2300):
       1. *(Battle only, `skipPass1=false`)* Runs Pass 1 `pre_main` passives with `MainActorSlot = winnerSlot` (`Trigger 5/6/37` `before_active`/`before_special`).
       2. Computes `fee = staminaFee(mainSlot, chosen.level)`, deducts `fee` (clamped at `0`), and adds unclamped `fee` to `cumStaminaPaid[mainSlot]` **before** checking activation or running Pass 2.
       3. Evaluates `fired = checkMainSkillProbability(...)`; if `fired`, evaluates `crit = checkCritical(...)`.
       4. If `fired && crit`, runs Pass 2 `before_critical` passives (`soloTrigFilterOnlyBeforeCrit`: `Trigger 7/8` and eligible triggerless passives) before scoring.
       5. On a miss, record `BattleFailureMiss (7)` and reset the acting team’s combo, plus the opposing lane’s team combo in Battle. `Status 10` protects its holder’s team. On a hit, increment `actCounts`, consume one limited use, resolve the details, set cooldown (zero after the last limited use), then increment the acting team’s combo. [Main outcome](../engine/solo_engine.go#L2361)
       6. *(Battle A-skill only)* If the A-skill succeeded, scans `after_opp_active` passives (`Trigger 43` `tg-after_active_skill_by_opponent_someone`).
     - If no card qualifies, the engine records the failures. Each affected team loses its combo unless the lane card holds `Status 10`.
5. **End-of-chart tick** ([`tickEndOfChart`](../engine/solo_engine.go#L3368)):
   - For each card: sums `Status 24` continuous recovery (`recSum`) and `Status 1007` continuous drain (`drainSum`, scaled with the same two-step floor as `staminaFee`), adds unclamped `drainSum` to `cumStaminaPaid[slot]`, marks `teamRec` / `chartRecoveredSlots` whenever `recSum > 0`, and applies `stamina = clamp(stamina + recSum - drainSum, 0, maxStamina)` **net before clamping**.
   - Active status durations and skill/LiveBonus cooldowns tick once per processed row. Expired sources are removed before `post_main`.
6. **`post_main` passive & LiveBonus scan** ([`runPassiveScan`](../engine/solo_engine.go#L2022) with `soloTrigFilterAll`):
   - Runs non-recovery LiveBonus and card/photo passives, then runs recovery-triggered (`Trigger 26` `tg-someone_recovered`) LiveBonus and card/photo passives using `teamRec` and `chartRecoveredSlots`.
7. **Match outcome**:
   - **Solo**: `Cleared = (TotalScore >= Quest.ClearScore)`.
   - **Battle**: `Cleared = (UserScores[0] > UserScores[1])`.

### Inside `applySkillDetailsFull`

Card and photo skills resolve their details in this order. [`applySkillDetailsFull`](../engine/solo_engine.go#L2423)

1. Detail triggers and the original targets of non-scoring effects use the pre-skill snapshot. Defensive effects use the state when the hit resolves. [Skill effect targets and defensive priority](#skill-effect-targets-and-defensive-priority)
2. **Score details (`soloCatScore`) execute before non-score details**, preserving original `EfficacyIndex` order within each group.
3. Each scoring detail takes its draw, computes the score and immediately credits the card and team. Later scoring details can read that updated card score.
4. A card or photo passive computes its `Status 23.Value` implicit score before explicit details and credits it afterward. A same-skill `eff 70` reads the earlier balance. [Implicit score](../engine/solo_engine.go#L1957) · [Score credit](../engine/solo_engine.go#L1997)

---

## 2. Activation Probability, Card/Photo Passives, and Stage `LiveBonus`

### 2.1 Client Pre-Live Preview vs. Runtime A/SP Activation

1. **Client pre-Live preview (`EstimateClientSkillRate` / `ClientSkillSuccessRate`)** ([`engine/client_skill_rate.go:28`](../engine/client_skill_rate.go#L28)):
   - Read `estimate.occupation_rate` and `estimate.skill_success_rate` from `solis-score client-skill-rate`. [CLI output](../cmd/solis-score/client_skill_rate.go#L49)
   - Computes `occupation = min(1.0, float32(audienceAmount) / float32(capacity))` (`0.0` if `capacity == 0` or `audienceAmount == 0`), computes `mentalRate = float32(float64(mental) / (float64(threshold) * (float64(pressurePermille) / 1000.0)))` (rounding `double` to `float32` **before** multiplying `occupation`), and returns `min(float32(1), occupation * mentalRate)`.
   - Sets `ServerEquivalenceVerified = false` — static UI preview only, never called by the runtime simulation.

2. **Runtime A/SP activation (`checkMainSkillProbability`)** ([`engine/solo_engine.go:1466`](../engine/solo_engine.go#L1466)):
   - If an explicit replay override `explicit != nil` is supplied, returns `*explicit`.
   - **Non-positive Mental threshold (`Quest.MentalThreshold <= 0`)**: Delegates directly to [`checkProbability`](../engine/solo_engine.go#L1447) using `level.ProbabilityPermille` and `Status 13`.
   - **Positive Mental threshold (`Quest.MentalThreshold > 0`)**: Computes exact integer parts-per-million (`1,000,000 = 100%`) using `big.Int`:
     - `press = QuestPressures[Quest.QuestPressureID]` (defaults to `1000` when `QuestPressureID == ""`; missing or `<= 0` rows for a non-empty `QuestPressureID` fail closed in `validateQuestRules`).
     - **Occupation scaling**: Multiplies numerator by `totalAud` and denominator by `MaxCapacity` **only when `MaxCapacity > 0 && totalAud > 0 && totalAud < MaxCapacity`**. Consequently, when `totalAud == 0`, runtime `checkMainSkillProbability` skips occupation reduction (unlike client preview `EstimateClientSkillRate`, which returns `0.0`).
     - `basePpm = floor(Mental * 1,000,000,000 [* totalAud] / (MentalThreshold * press [* MaxCapacity]))`.
     - `totalPpm = basePpm + Status13.Value * 1000`.
     - **Skill probability scaling**: Multiplies **only when `level.ProbabilityPermille < 1000`**: `totalPpm = floor(totalPpm * level.ProbabilityPermille / 1000)` ([`solo_engine.go:1494`](../engine/solo_engine.go#L1494)). When `level.ProbabilityPermille >= 1000`, this multiplication is skipped.
     - **Cap (`100%`)**: Always returns `true` when `totalPpm >= 1,000,000`, `false` when `totalPpm <= 0`, otherwise `rng.Int63n(1,000,000) < totalPpm`. (Contrast with `eff 54`'s `2000‰` scoring cap in Section 4.2.)
   - **Status 14 (`tension_up`).** In-game Help states that Tension Up slightly lowers A/SP success and that sufficient Mental can still give a 100% success rate. The runtime omits this penalty pending calibration.

### 2.2 Card & Photo Passives (`scanCardPassives`) vs. Stage `LiveBonus` (`runLiveBonusScan`)

- **Card & Photo Passives** ([`scanCardPassives`](../engine/solo_engine.go#L1835)):
  - **Eligibility**: `CategoryType == 3`, `CoolTime == 0`, `!actedChart[slot][kindIdx]`, `LimitCount == 0 || RemainCount > 0`, `!hasProjectedStatus(slot, 1009)`, phase-matched trigger (`evaluateSoloTrigger == true`), and `Stamina >= staminaFee(slot, level)`.
  - **Phase routing** ([`soloPassiveTriggerMatchesPhase`](../engine/solo_engine.go#L2072)):
    - `pre_main`: Trigger types `1` (`tg-beat`), `2` (`tg-live_start`, `ChartIndex == 0`), `5` (`before_active`), `6` (`before_special`), `7` (`before_critical`), `8` (`before_critical_by_someone`), `37` (`before_special_skill`), and `tg-stamina_higher-100` (`type 13` on `ChartIndex > 0`).
    - `after_opp_active`: Trigger type `43` (`tg-after_active_skill_by_opponent_someone`, Battle only).
    - `post_main`: All other triggers (including `3/33` combo, `4` allied character count, `9` critical, `10/11/19/20/41` status, `12/13/14` stamina, `15` fan engage, `16/21/22/23/28/29` position/lane, `17` mood, `18` music, and `26` `tg-someone_recovered`).
    - Triggerless passives can roll in `pre_main`, before a critical hit or in `post_main`, until one of that kind fires. On later A/SP rows, `pre_main` requires a selected actor.
  - **Probability**: Calls `checkProbability(level.ProbabilityPermille, slot, actPtr)` ([`solo_engine.go:1924`](../engine/solo_engine.go#L1924)): returns `true` for `prob >= 1000`, else `rng.Intn(1000) < floor(prob * (1000 + Status13.Value) / 1000)` (Mental-invariant).
  - **Critical**: Always `false` in autonomous mode (`crit = false`, [`solo_engine.go:1938`](../engine/solo_engine.go#L1938)).
  - **Replay overrides**: Honors `Activated`, `Critical`, `DrawPermil`, `DetailDrawPermils`, and `ImplicitDrawPermil`.

- **Stage `LiveBonus`** ([`runLiveBonusScan`](../engine/solo_engine.go#L1752)):
  - **Eligibility.** Stage skills require zero cooldown and an available use if limited. Triggerless skills can fire on Beats or in `post_main`. On later A/SP rows they need a selected actor for `pre_main`. Triggered skills skip `pre_main` when an actor is selected. Stage skills charge no stamina.
  - **Probability**: **Ignores `level.ProbabilityPermille`** completely — even a `0‰` LiveBonus executes whenever its trigger, cooldown, and remaining-count gates pass.
  - **Critical**: Always executes with `crit = false` ([`solo_engine.go:1809`](../engine/solo_engine.go#L1809)).
  - **Replay overrides**: Reads **only** `DrawPermil` and `DetailDrawPermils` from matching `SoloPassiveDecision` entries ([`solo_engine.go:1799-1824`](../engine/solo_engine.go#L1799)); `Activated` and `Critical` flags in replay decisions are ignored on this path.

---

## 3. Critical Hits & Random Draws

### Critical Probability (`checkCritical`)

- **Beat, A, and SP** ([`checkCritical`](../engine/solo_engine.go#L1507)):
  - Resolves threshold `T_crit` in priority order:
    1. Explicit `input.CriticalThreshold` (`> 0`),
    2. External supplement `master.QuestCriticalThresholds[quest.ID]` (`> 0`),
    3. Default `min(Quest.MentalThreshold, 3150)` (`> 0`).
  - With `T_crit > 0`, forms exact `big.Int` denominator `D = 20,000 * T_crit`:
    - `baseNum = min(max(0, Technique) * 1000, 10,000 * T_crit)` — exact **`50%` base cap**.
    - `st7Num = Status7.Value * 20 * T_crit` — additive `Status 7` contribution.
    - `totalNum = baseNum + st7Num` — exact **`100%` total cap** (`totalNum >= D` always returns `true`; `totalNum <= 0` always returns `false`).
    - For `0 < totalNum < D`, draw `rng.Int63n(D) < totalNum` when `D` fits in `int64`. For larger denominators, use `rng.Int63n(10^9) < floor(totalNum * 10^9 / D)`. [Critical draw](../engine/solo_engine.go#L1545)
  - With no positive threshold, roll `rng.Intn(1000) < clamp(floor(Technique / 50), 0, 500) + Status7.Value`. Rates at or beyond 0% and 100% resolve without a draw.
- **Card/Photo Passives**: Always `crit = false` autonomously; explicit `Critical` override allowed in replay.
- **Stage `LiveBonus`**: Always `crit = false` in both autonomous and replay modes.

### Critical Score Multiplier

Applied identically to Beat, A, SP, and `eff 70` (and to card/photo P only when a replay decision sets `critical: true`):

```text
critF = 1000                                                  (if !critical)
critF = 1500 + StaticCritBonus + Status8.Value                (if critical)
```

`StaticCritBonus` comes from the card input or a pre-Live type `23` bonus. Accessories affect attributes such as Technique. `Status8.Value` includes its Status 50 amplifier. [Opening bonuses](../engine/solo_engine.go#L628)

### Independent Per-Event Score Draw (`drawPermilChecked`)

Each Beat, scoring detail and `Status 23` implicit score draws independently in autonomous play. Replay draws can be set per skill, detail or implicit score. `1000‰` gives the nominal score multiplier. [Draw selection](../engine/solo_engine.go#L1570)

```text
draw = 950 + (rng.Intn(200) + 1) / 2
```

This reproduces rounded continuous `Uniform(950.0, 1050.0)` with zero floating-point arithmetic (`P(950) = P(1050) = 1/200`, `P(951..1049) = 1/100`, variance `833.5`).

---

## 4. Beat & Skill Scoring Formulas

### 4.1 Beat Score (`executeBeats` / `computeBeatScoreDirect`)

For card `slot` on a Type-1 Beat chart ([`solo_engine.go:2141-2250`](../engine/solo_engine.go#L2141)):

```text
weightedBase = floor(Dance * BeatDanceWeightPermil / 1000)
             + floor(Vocal * BeatVocalWeightPermil / 1000)
             + floor(Visual * BeatVisualWeightPermil / 1000)

boostCost    = Status57.Value2               // 2 * effective grade
fundedBoost  = Status57.Value if boostCost > 0 and stamina >= boostCost else 0
bonus        = 1000 + StaticBeatBonus + Status4.Value + Status5.Value + fundedBoost
audF         = audBase + audDelta          // from audienceFactor(slot, totalAud)
comboF       = comboFactor(slot)           // ComboAdvantage(teamCombo), adjusted by Status 16
charAdv      = characterAdvantageFactor(slot)
```

Beat Boost (`eff 109`, `Status 57`) takes its target, grade, cap and duration from MasterDB. `Status57.Value` is `150‰` per effective grade. Each card pays `boostCost` once per ordinary Beat if it can afford the full amount. If stamina is insufficient, the boost contributes zero and spends zero stamina. A/SP charts advance the duration without a charge. [`ComputeSoloStatusValue`](../engine/solo_master.go#L1188) · [Beat Boost payment](../engine/solo_engine.go#L2150)

Score via exact `big.Int` numerator / denominator ([`floorPermilleProductWithFlat`](../engine/score_math.go#L23)):

```text
if charAdv == 1000:
    score = floor(weightedBase * beatRate * audF * comboF * bonus * critF * draw / 1000^6) + StaticFlatBeatAdd
else:
    score = floor(weightedBase * beatRate * audF * comboF * bonus * critF * charAdv * draw / 1000^7) + StaticFlatBeatAdd
```

### 4.2 Standard & State-Dependent Skill Score (`computeSkillDetailScoreWithScale`)

The engine selects an effective rate for each scoring detail and then applies its category modifiers. [`computeSkillDetailScoreWithScale`](../engine/solo_engine.go#L3064)

1. **Effective Rate (`effRate`) by `SkillEfficacy.Type`** (starting from nominal `rate` parsed from MasterDB `SkillEfficacy.id`):

| `Type` | Rule | Formula & Rounding | Provenance |
|---:|---|---|---|
| `1` | Fixed rate | `rate` | MasterDB |
| `4` | Less fan share | Use allocated seats (equal shares if omitted) and Status 11/1006 weights. If `sumW = 0`, keep `rate`. Otherwise `rem = 1000 − floor(1000 * w[slot] / sumW)` and `effRate = floor(rate * (10^9 + 450 * rem²) / 10^9)`. | Calibrated (`450`) |
| `5` | Core fan rate | `perm = ClientCoreFanRatePermille(LightFans, MiddleFans, HeavyFans)` (falls back to `FanEngagePermil[team]` only when all three card fan counts are `0`); `rate + floor(9 * rate * perm^2 / (5 * 1000^2))` ([`coreFanEffectiveRate`](../engine/score_math.go#L38)) | Inferred |
| `6` | Remaining stamina | `floor(rate * (5 * maxSt^2 + 4 * stamina^2) / (5 * maxSt^2))` (`big.Int`, [`remainingStaminaScoreRate`](../engine/score_math.go#L56)) | Inferred |
| `7` | Missing stamina | Same as Type `6` with `deficit = maxSt - stamina` | Inferred |
| `8` | More combo | `floor(rate * (110 + teamCombo) / 110)` (`big.Int`, [`skillScoreRateFromCombo`](../engine/score_math.go#L11)) | Inferred |
| `9` | Strength buff count | `n` counts distinct active `StrengthSt` types, once per type regardless of the number of grants or grade reductions. Cap `n` at `9` plus the largest active `Status 59` increase. `int64(float64(rate) * (1.0 + float64(140*n)/1000.0))` | Inferred |
| `10` | Alternate trigger | `altRate` if `evaluateSoloTrigger(altTriggerID)` matches, else `rate` | MasterDB |
| `36` | Status grade | `grade` is the named status’s effective grade after caps and reductions. `int64(float64(rate) * (1.0 + float64(step * grade)/1000.0))`, with `step = 63` (`St 6,8`), `67` (`St 7`), `70` (`St 11`), otherwise `60` | Calibrated (`step`) |
| `39` | Prior skill activations | `prior = max(0, actCounts[slot] - 1)` counts earlier successful A, SP, card and photo passive activations on this card. `int64(float64(rate) * (1.0 + float64(prior) * 97.0 / 1000.0))` ([`activationCountEffectiveRate`](../engine/score_math.go#L98)) | Calibrated (`97`, `float64`) |
| `43` | Cumulative stamina paid | Non-FMA `float64`: `add = float64(11 * cumStaminaPaid) / 100000.0`; `int64(float64(rate) * float64(1.0 + add))` ([`cumulativeStaminaEffectiveRate`](../engine/score_math.go#L86)) | Calibrated (`11/1e5`, non-FMA) |
| `54` | Skill success rate | For a positive Mental threshold, `baseSR = floor(Mental * 10^6 * occNum / (MentalThreshold * press * occDen))` using the pressure and occupancy rules in Section 2. Otherwise use the skill’s `ProbabilityPermille`, promoted to `2000` at or above `1000`. With `sr = min(2000, baseSR + Status13.Value)`, return `floor(rate * (25000 + 12 * sr) / 25000)`. [Go formula](../engine/score_math.go#L92) | MasterDB + Inferred |
| `55` | Current skill fee | `rate` if `fee <= 900`, `2 * rate` if `fee >= 9000`, else `floor(rate * (1 + log10(fee / 900)))` ([`staminaScoreRate`](../engine/score_math.go#L73)) | Inferred |
| `67` | Less combo (`limit = 150`) | `rate` if `combo >= 150`; else non-FMA `float64`: `r = 1.0 - float64(combo)/150.0`, `sq = float64(r*r)`, `add = float64(2.0*sq)`, `int64(float64(rate) * float64(1.0 + add))` ([`lowComboEffectiveRate`](../engine/score_math.go#L45)) | Inferred (non-FMA) |
| `68` | Character group count | Count `cnt` ally slots in `CharacterGroups[token]`; `floor(rate * (1000 + 330 * cnt) / 1000)` | Calibrated (`330`) |
| `70` | Ratio of target score | Read the first card selected by `SkillTarget` and use its score already credited when this detail runs (`0` for an empty selection). Cover does not redirect scoring. Omit `audF` and `comboF`. A positive `Status 21`/`22` doubles `StaticFlatSPAdd`/`StaticFlatAAdd` for its category. | Inferred |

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

3. **Target score ratio (`eff 70`).** Use the nominal `rate` with the caster’s category bonus and quest weight. `flatAdd70` is zero for passives.

   ```text
   score = floor(targetCardScore * rate * questW * bonus * critF [* charAdv] * draw / 1000^k) + flatAdd70
   ```

   Use `k = 5` when `charAdv == 1000` and `k = 6` otherwise. [Target score calculation](../engine/solo_engine.go#L3233)

---

## 5. MasterDB, Audience, Stamina, Buffs, and Battle Clashes

### MasterDB Parameters & Supplements

- **Opening attributes** combine `CardParameter`, `CardRarity`, `StaffLevel`, `CompanyEnjoyCharacterLevel`, `Accessory`, and `PhotoAbility`. A nonempty `UserPhoto.characterIds` list must include the wearer's `Card.characterId`, and a nonempty `Accessory.characterId` must equal it. A mismatch returns `InvalidInput`. Accessories grant flat and per-mille attribute bonuses. Photos can also grant static score or critical bonuses, cooldown reductions (`31..33`), and strength modifiers (`27..30`). [Deck attribute calculation](../engine/attributes.go#L619) · [Accessory bonuses](../engine/attributes.go#L397) · [Photo bonuses](../engine/attributes.go#L499)
- **Combo factor.** Use the largest threshold at or below `teamCombo` in the music’s `ComboAdvantage` group (all rows if its ID is empty). Default to `1000‰`. Status 16 gives `1000 + floor((base − 1000) * (1000 + Status16.Value) / 1000)`. [Combo lookup](../engine/solo_engine.go#L1671)
- **`QuestCharacterAdvantage`** ([`characterAdvantageFactor`](../engine/solo_engine.go#L669)): Matches `CharacterIDs` or `CharacterGroups[CharacterGroupID]`; applies `AdvantagePermil` to Beat, A/SP/P, and `eff 70`. Missing group or non-positive `AdvantagePermil` fails closed.

### PvE NPC team input

The optional [NPC team file](../data/pve-npc/teams.json) is keyed by quest ID and identifies the snapshot date and MasterDB version. Each entry records the stage type and area ID. Its `roster` lists card level, rarity, and evolution level by slot. Its `cards` are resolved Battle inputs for slots 6–10. Cards start at full stamina with zero skill cooldown and the use limit for their skill level in MasterDB. Team-wide skills use the same initial state. Match audience, beat-zero activations, and random decisions are determined separately for each battle.

Given `battle-player.json` with a covered `quest_id`, the player’s five resolved cards (slots 1–5), and a positive `total_audience_amount`, this command builds an input for `battle-simulate`. For a replay, `card_audiences` records the actual allocation. Supply pre-allocation candidates or per-card fan counts where available, especially in a full venue.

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
- **Opening seats and redistribution** use a per-card opening count and a shared pool. [`initBattleScoreSeats`](../engine/battle_engine.go#L197) · [`seatAudience`](../engine/solo_engine.go#L1593) · [`audienceFactor`](../engine/solo_engine.go#L1643)
  - Solo uses the supplied `card_audiences` or an equal share of `total_audience_amount`. Its redistribution pool is total attendance.
  - With positive Battle capacity, each card starts at `min(candidate, floor(maxCapacity / 10))`. A `card_candidates` vector with any nonzero entry supplies all ten values. Otherwise each card uses its `score_audience_candidate` (including explicit zero), then weighted fans if available, then its allocated seat or equal share.
  - In Battle, `pool` is the sum of the capped opening score seats. With non-positive capacity, the engine uses allocated seats or equal shares and sets `pool = totalAud`. With no per-card inputs and attendance within capacity, it also keeps equal shares and `pool = totalAud`. Occupancy and fan-share skills use the attendance inputs separately.
  - For every slot `j`, `w[j] = max(0, seat[j] * (1000 + Status11_j.Value - Status1006_j.Value))` and `sumW = sum_j w[j]`.
  - If `pool > 0`, `sumW > 0` and `sumW != pool * 1000`, `effSeat = ceil(w[slot] * pool / sumW)`. Otherwise `effSeat = floor(w[slot] / 1000)`. A card can exceed its opening quota after redistribution.
  - `audBase` is the advantage at the highest qualifying `audienceAmount <= effSeat` in the quest’s audience table, defaulting to `1000‰`; `audDelta` adds `Status 11.Value2` on `j == slot` plus `Status 1006.Value2` on every other slot `j != slot` (across both teams in Battle).
- **Audience input by entry point.** The Battle CLI requires a positive `total_audience_amount` for both [`battle-simulate`](../cmd/solis-score/battle.go#L144) and [`battle-monte-carlo`](../cmd/solis-score/battle.go#L373). In Go, [`SimulateBattleLive`](../engine/battle_engine.go#L234) rejects negative values with `InvalidInput` and [replaces zero with `quest.MaxCapacity`](../engine/battle_engine.go#L296). The HTTP Battle service uses the same rule and [returns HTTP `422` on invalid input](../cmd/solis-live-service/main.go#L115). Solo `EvaluateSoloLive` preserves zero, which skips the occupation reduction in `checkMainSkillProbability`.
- **Battle inputs and per-card fans.** Battle takes resolved opening attributes and skills for all ten cards. Effect `5` uses each card’s `LightFans`, `MiddleFans` and `HeavyFans`. If all three are zero, it uses `FanEngagePermil[team]`, which defaults to `0‰`. [Core fan rate](../engine/client_skill_rate.go#L12) · [Effect 5 fallback](../engine/solo_engine.go#L3096)

### Stamina & Buff Projection

- **Stamina.** Apply the quest weight (default `1000‰`) and consumption factor with separate integer floors. Fixed recovery (`eff 23`) reads the amount from the description, then falls back to the ID. `cumStaminaPaid` includes full A/SP and passive fees, `eff 49` drain on the recipient, continuous drain (`1007`) and funded Beat Boost costs (`57`). [Skill fee](../engine/solo_engine.go#L1427) · [Recovery amount](../engine/solo_master.go#L1107)
- **Status projection** ([`projectEffects`](../engine/solo_engine.go#L1317), [`ComputeSoloStatusValue`](../engine/solo_master.go#L1188)):
  - `current = max(0, sum(active grants) − sum(active reductions))`. Effective grade is `min(current, cap)`. Cap releases add their stored grades, each up to its own maximum, to `MaxGrade`, up to `LimitBreakMaxGrade` where available. Trigger 41 reads the effective grade. The displayed timer follows the first active source. [Grade trigger](../engine/solo_targets_triggers.go#L188)
  - Amplifiers (`eff 93..105, 110`) add `Value` and `Value2` once per type. Status 13 and its amplifier each contribute `floor(3 × own Value / 4)`. Other base values include `Status11.Value2 = 48` at grade 9, `Status1006.Value2 = round(1000 × V / (3 × (5000 − V)))` for normal positive `V = Value`, and `Status44.Value = 125`. [Status values](../engine/solo_master.go#L1188)
  - **Skill locks**: `Status 1004` (`eff 29`) blocks A/SP main skills. `Status 1009` (`eff 74`) blocks card and photo passives.
- **Weakness inversion (`eff 44`)** converts each active Dance, Vocal or Visual Down (`1001–1003`) into its matching Up (`1–3`, +50‰ per grade), Increased Stamina Cost (`1005`) into Reduced Stamina Cost (`9`, −50‰ per grade), and Continuous Stamina Drain (`1007`) into Continuous Recovery (`24`, 15 stamina per grade per tick). Each source keeps its own grade and remaining beats and credits the inverter. A subsequent duration extension in the same skill also applies to the converted grant. [Go conversion](../engine/solo_engine.go#L2644)
  - A/SP Lock (`1004`) clears and reduces the holder’s cooldowns by the longest remaining lock duration, to a minimum of zero. Passive Skill Lock (`1009`) clears without changing cooldowns. Stealth (`1006`) stays active. [Lock and cooldown tests](../test/_go/engine/battle_inversion_test.go#L93) · [Stealth and passive lock](../test/_go/engine/battle_inversion_test.go#L168)
- **Battle grade restriction (`Status 1008`)** caps each graded strength at `ceil(M × (1000 − rate) / 1000)`. `M` is its maximum with active cap release, before restriction. Both MasterDB skills grant 10 of 10 grades at every level, giving `rate = 500` (50%). Go tracks each application separately and applies the same 50% while either full grant is active. [Cap projection](../engine/solo_engine.go#L1360)
  - Cap-release statuses (`27–43`) are strengths too. A 50% restriction caps released Dance Up at 15 of 30 and a release with maximum 5 at 3. [Released-cap example](https://note.com/2i6/n/nde112666bfd9#:~:text=ダンス上昇30段)
  - Grants from skills and photos, increases and reductions update `current` under restriction. On expiry, surviving sources determine the grade under the restored cap.
  - Inversion removes all `1008` sources. Each active strength with `Grade > 0` and `unit1 > 0` gains `ceil(M × rate / 1000)` from the inverter. Go allocates the bonus by descending remaining duration, awarding only the incremental grades per source. Two full restrictions give one 50% bonus until the longer remainder expires. Original buffs keep their timers. [Mechanics guide](https://note.com/aipuralovelove/n/n2d050eb9e4af#:~:text=これを反転した場合) · [Grade calculation](../engine/solo_engine.go#L2959)
- **Strength grade decrease (`eff 111`).** Subtract once from each graded strength’s stored grade, including prevention, amplifiers and cap releases. At cap 20, `40 − 4 = 36` still projects to 20. A partial debit inherits the longest positive grant’s source and expiry. A strength reaching zero disappears. [Grade decrease](../engine/solo_engine.go#L3001)
- **Strength grade increase (`eff 26`)** adds its grade amount once per eligible strength type. It uses the longest remaining grant of that type with `Grade > 0` and `unit1 > 0`. [Grade increase](../engine/solo_engine.go#L2726)
- **Photo buff grades and durations** apply to the matching `StatusType`.
  - `PhotoAbility` types `27` (recipient) and `29` (caster) add their full bonuses to the stored grades of matching ordinary buffs at grant time, including grades above the current cap. Gradeless buffs, amplifiers and cap releases receive no photo grade bonus. [Photo grade tests](../test/_go/engine/photo_strength_test.go#L98)
  - Types `28` and `30` extend a buff when it is granted. Duration-extension skills (`eff 25`) extend an active buff. Both can extend the duration beyond `999` beats. [`extendStatusDuration`](../engine/solo_engine.go#L1726)

### Skill Effect Targets and Defensive Priority

MasterDB’s `SkillTarget` selects the original cards for non-scoring effects. When Cover redirects several hits of the same status to one card, `target_card_indexes` lists the card once and `statusReasons` records each applied hit. [Target selection](../engine/solo_targets_triggers.go#L416) · [Skill detail resolution](../engine/solo_engine.go#L2423)

```mermaid
flowchart TD
    accTitle: Defensive priority for one skill hit
    accDescr: A direct weakness checks reflection, Cover and prevention in order. An opposing card's attribute reduction can reflect to its caster. Instant drain, delay and erase can be covered. Conversion and grade decrease act on the original holder.
    T["Original target"] -->|Direct weakness| R{"Positive Status 56 value and an<br/>opposing card's attribute reduction?"}
    R -->|Yes| A["Reflect to the caster"]
    R -->|No| C["Resolve Cover (Status 26)"]
    C --> P{"Blocked by recipient's<br/>Status 15?"}
    P -->|Yes| B["Omit this hit"]
    P -->|No| D["Apply the weakness"]
    T -->|eff 49, 50, 51, 65| I["Resolve Cover, then<br/>drain, delay or erase"]
    T -->|eff 72, 111| E["Convert status or lower grades<br/>on the original holder"]
```

1. **Attribute-down reflection (`Status 56`).** In Go a positive effective value returns an opposing card’s Dance, Vocal or Visual Down to its caster. MasterDB lists these statuses in `statusEffectTypeWeaknessDownList`. The reflected hit keeps its original skill, grade and duration. Stage and same-team reductions proceed to Cover. [Reflection check](../engine/solo_engine.go#L1240) · [Effect scope and priority](#confirmed-limitations--evidence-boundaries)
2. **Cover (`Status 26`)** redirects each eligible hit to one other teammate of the original target. This applies to self-inflicted, stage and opposing area weaknesses. If several teammates can cover, the lowest lane rank wins. [Cover selection](../engine/solo_engine.go#L1229)
3. **Weakness prevention (`Status 15`)** checks the final recipient of each unreflected direct weakness. A nonpositive `Value` lets the hit land, and `Value >= 1000` blocks it. Only intermediate values consume a draw, one per hit with block probability `Value / 1000`. [Prevention check](../engine/solo_engine.go#L1240) · [Routing tests](../test/_go/engine/effect_routing_test.go)

**Instant effects.** Stamina drain (`eff 49`), cooldown increase (`eff 50`), single-strength erase (`eff 51`) and all-strength erase (`eff 65`) bind all recipients through Cover before applying the first hit of the detail. Each hit still applies when several share a recipient. Effect 49 reports the total drain per recipient in `target_card_infos`. Status conversion (`eff 72`) and grade decrease (`eff 111`) act directly on the original holder. [Instant hit routing](../engine/solo_engine.go#L2504) · [Status conversion](../engine/solo_engine.go#L2852) · [Grade decrease](../engine/solo_engine.go#L3001)

#### Lane Priority

From Team 1’s view, the five lanes have ranks `4, 2, 1, 3, 5` from left to right. Rank 1 has first priority for Cover. Each column pairs the two opposing card indexes on that lane. [Lane mapping test](../test/_go/engine/effect_routing_test.go#L196)

```mermaid
flowchart LR
    accTitle: Lane ranks and opposing card indexes
    accDescr: From left to right the ranks are 4, 2, 1, 3 and 5. Team 1 cards 4, 2, 1, 3 and 5 face Team 2 cards 9, 7, 6, 8 and 10 respectively.
    L["Outer left<br/>Rank 4<br/>Team 1 · 4<br/>Team 2 · 9"] ~~~ IL["Inner left<br/>Rank 2<br/>Team 1 · 2<br/>Team 2 · 7"]
    IL ~~~ M["Center<br/>Rank 1<br/>Team 1 · 1<br/>Team 2 · 6"]
    M ~~~ IR["Inner right<br/>Rank 3<br/>Team 1 · 3<br/>Team 2 · 8"]
    IR ~~~ R["Outer right<br/>Rank 5<br/>Team 1 · 5<br/>Team 2 · 10"]
```

### Battle Clashes (`SimulateBattleLive`)

On Battle A/SP charts, `mainPos = chart.position − 1`. The opposing slots are `s0 = mainPos` and `s1 = 5 + mainPos`.

1. **Snapshot clash power before `pre_main`** ([`battleClashPower`](../engine/battle_engine.go#L649)):
   ```text
   clashPwr(slot) = int64(laneAttr) * int64(battleClashStaminaPermil(stamina, maxStamina) + Status13.Value2)
   ```
   For `maxSt > 0` and `st > 0`, the bucket is `b = min(20, ceil(20 × st / maxSt))`. The multiplier is `1000 − 25 × (20 − b)` for `b >= 10` and `max(300, 750 − 50 × (10 − b))` for lower buckets. Zero stamina gives `300‰` with a positive maximum. A nonpositive maximum gives `1000‰`. [Stamina multiplier](../engine/battle_engine.go#L623)
2. **Three-stage resolution** ([`resolveBattleClash`](../engine/battle_engine.go#L517)):
   - **Stage 1 (Hard disqualifiers)**: Checks `Status 1004` (`BattleFailureInSkillImpossibleEffect = 5`) and missing category skill (`BattleFailureNotHaveSkill = 4`) in `[s0, s1]` order **before** clash ranking and before `type = 0` (`BattleFailureOther`) failures.
   - **Stage 2 (Ranking).** Higher power goes first. Ties go to Team 1. Replays can set `clash_first_card_index`, then fall back to a nonzero `clash_winner_card_index`. [Clash order](../engine/battle_engine.go#L564)
   - **Stage 3 (Sequential trial).** The first eligible card attempts activation. If the first qualifies, the other records `OpponentActivation (6)`. Otherwise each ineligible card records its failure in trial order. A replay winner must match eligibility (`0` for mutual failure). [Resolution](../engine/battle_engine.go#L588)

---

## 6. Worked Synthetic Example

The [worked-example test](../test/_go/engine/scoring_model_synthetic_test.go#L9) checks the Solo total and the Battle clash.

### Inputs

- **Quest (`syn-quest`)**: `Position1AttributeType = 2` (Vocal), `BeatWeights = (1000, 1000, 1000)`, `ActiveSkillWeightPermil = 1200`, `SkillStaminaWeightPermil = 1500`, `MaxCapacity = 1000`, `ClearScore = 10000`, `MentalThreshold = 2000`, `QuestPressure = 1200‰`, `TotalAudience = 1000` (`seat = 1000 / 5 = 200`), `beat_rate_permille = 100` (explicit).
- **Tables**: `QuestAudienceAdvantage` gives `1050‰` at `>= 200` audience; `ComboAdvantage` gives `1000‰` at combo `0` and `1020‰` at combo `1`.
- **Solo chart (`syn-chart-001`).** A noncritical Beat for all five cards (`type = 1`) is followed by a successful critical A skill (`type = 2`, `position = 1`). Use `draw = 1000` throughout.
- **Cards `1..5`**: All have `Vocal = Dance = Visual = 10000`, `Stamina = MaxStamina = 5000`, `Mental = 1800`, `Technique = 1200`. Card 1 additionally has `StaticBeatBonus = 50`, `StaticABonus = 100`, `StaticCritBonus = 150`, `StaticFlatBeatAdd = 10`, `StaticFlatAAdd = 20`, and A-skill `syn-a-1` (`stamina = 200`, `probabilityPermil = 1000`, `ef-score_get-5000` -> `rate = 5000‰`).

### Step-by-Step Calculation

1. **Beat.** At `combo = 0` and `seat = 200`, use `comboF = 1000` and `audF = 1050`.
   - `weightedBase = floor(10000*1000/1000) * 3 = 30000`.
   - **Card 1** (`bonus = 1000 + 50 = 1050`, `critF = 1000`):
     `floor(30000 * 100 * 1050 * 1000 * 1050 * 1000 * 1000 / 1000^6) + 10 = floor(3307.5) + 10 = 3317`.
   - **Cards 2–5** (`bonus = 1000`, `flat = 0`):
     `floor(30000 * 100 * 1050 * 1000 * 1000 * 1000 * 1000 / 1000^6) = 3150` each (`4 * 3150 = 12600`).
   - `TotalScore = 3317 + 12600 = 15917`, `Combo = 1`.
2. **Card 1’s A skill.** At `combo = 1`, use `comboF = 1020` and `audF = 1050`.
   - **Stamina fee**: `step1 = floor(200 * 1500 / 1000) = 300`; `fee = floor(300 * 1000 / 1000) = 300` -> `Stamina = 5000 - 300 = 4700`.
   - **Activation probability**:
     - Client preview (`EstimateClientSkillRate`): `occ = 1.0`, `rate = min(1, 1.0 * float32(1800 / (2000 * 1.2))) = 0.750000`.
     - Runtime (`checkMainSkillProbability`): `basePpm = floor(1800 * 10^9 / (2000 * 1200)) = 750000` ppm (`75.0%`; `prob == 1000`, so `prob` multiplication is skipped).
   - **Critical probability** (`checkCritical`):
     - `T_crit = min(2000, 3150) = 2000`, `D = 20000 * 2000 = 40000000`.
     - `p_crit = (1200 * 1000) / 40000000 = 0.03` (`3.0%`).
   - **Score**
     - `laneAttr = Vocal = 10000`, `rate = 5000`, `questW = 1200`, `bonus = 1000 + 100 = 1100`, `critF = 1500 + 150 = 1650` (`1.65x`).
     - `floor(10000 * 5000 * 1200 * 1050 * 1020 * 1100 * 1650 * 1000 / 1000^7) + 20 = floor(116631.9) + 20 = 116651`.
   - **Final Solo result**: `TotalScore = 15917 + 116651 = 132568`, `Combo = 2`, `Cleared = true` (`132568 >= 10000`).
3. **Battle clash.** Card 6 has `Vocal = 8000`. Both lane cards have full stamina (`b = 20`, multiplier `1000‰`) and `Status 13 = 0`.
   - `clashPwr(Card 1) = 10000 * 1000 = 10,000,000 > clashPwr(Card 6) = 8000 * 1000 = 8,000,000`.
   - Card 1 wins and executes `syn-a-1`; Card 6 records `BattleFailureOpponentActivation (type = 6)`.

---

## 7. Empirical Scope and Confirmed Limitations

### Verification Modes and Build Attribution

| Verification Mode | What It Establishes | Recorded Result & Tested Source Build |
|---|---|---|
| **Public Go core** | Build, synthetic tests and conditional state replay | Core SHA-256 `1f896147603c2411d1fb6718ea4e2b9d578c1ab66feb3d1735fadeb628d703b8` covers 13 files. The clean build passed `go vet`, Go tests and both README examples. With recorded activations and criticals and autonomous clash order, all 693,483 chart events matched in number, type and action order. All 353,457 skill details matched in type, targets and duration. Full card states matched in 4,036/4,036 Solo, 271/271 PvE and 2/3 human PvP matches. At fixed `1000‰`, 48 Solo clear outcomes differed, with each recorded total between the `950‰` and `1050‰` runs. |
| **Conditional Replay (prior full-engine builds)** | State transitions and score reachability with recorded activations, criticals and clash decisions | **Solo** (`cab706cf6a56d3e9f855bad62e91e51447abbbd7476e061c7b88a1b8b811eb1b`, 201 engine files, 2026-11-30) passed `4,036/4,036` matches (`2,975,834` discrete score checks).<br>**Battle** (`be9ca025…`, 2026-11-23) passed Team 1 checks in `274/274` matches and observable ten-card checks in `256/274`.<br>**PvE subset** (`d574e740…`, 2026-11-28) passed ten-card checks in `15/15` matches using per-card fan counts from the catalog. Legal integer draws could reproduce `41/41` effect `5` scores (`0/41` at fixed `1000‰`). |
| **Autonomous Statistical Validation (prior full-engine builds)** | Critical and activation rates, score quantiles, PIT, clash priority and win probability under Go’s seeded PRNG | **Solo Beat criticals** (`cab706cf…`) occurred on `20.7939%` of `2,852,919` stable-state Beats, compared with a predicted `20.8064%`.<br>**Solo Monte Carlo** (`99a54669…`) passed `S1..S5` in `40,000` runs (`KS p = 0.9099`).<br>**Battle** (`be9ca025…`) passed `7/7` checks, including `5,284/5,284` clash decisions. The `10,800` simulations used one recorded match per quest across `54` quests (`Brier = 0.0177`). |
| **Complete Both-Sides Pre-Match Reconstruction** | Deriving both teams’ inputs from pre-match records alone | **Battle `0/274`.** PvE catalogs record rosters and fan counts but omit inputs needed to derive NPC opening attributes. Human PvP records lack opponent equipment. |

Resolved NPC opening stats and skills match across account and recent-clear records on 54 of 97 stages. The remaining 43 have recent-clear coverage only. [NPC team file](../data/pve-npc/teams.json)

### Confirmed Limitations & Evidence Boundaries

| Area | Classification | Status & Gap Description |
|---|---|---|
| Attribute-down reflection (`eff 108`, `Status 56`) | **Synthetic coverage** | No replay shows an off-lane reflection or establishes whether reflection takes priority over the target’s own weakness prevention. [Off-lane test](../test/_go/engine/attribute_down_reflection_test.go#L141) · [Priority test](../test/_go/engine/attribute_down_reflection_test.go#L258) |
| Weakness inversion (`eff 44`, `Status 1008`) | **Synthetic coverage** | Replay evidence is missing for released caps, odd-cap rounding, overlapping restrictions and the expiry of grades granted by inversion. [Released cap](../test/_go/engine/battle_inversion_test.go#L125) · [Overlaps](../test/_go/engine/battle_inversion_test.go#L260) |
| Debuff amplifiers under inversion (`eff 44`) | **Missing replay evidence** | Go keeps Dance Down amplification (`1010`) active. Its behavior under inversion is unconfirmed. |
| Legacy music (`music-hsm-007-gwhs-01`) | **Unverified beat rate** | Automatic derivation with the bundled supplement returns `Unsupported`. Supply a positive `beat_rate_permille` in Solo or Battle. [Automatic derivation](../engine/solo_master.go#L395) |
| Low-Mental A/SP activation (`Status 14`) | **Uncalibrated** | The A/SP activation penalty per grade at low Mental remains unmeasured. |
| Card passive probability (`Status 13`) | **Limited evidence** | The activation-rate increase for card passives with a base probability below `1000‰` remains unconfirmed. |
| Effect 54 at partial attendance | **Full attendance verified** | No account replay shows a scoring activation below full attendance. |
| Weakness prevention (`Status 15`) below `1000‰` | **Synthetic coverage** | The per-hit block rate at `0 < Status15.Value < 1000` remains unmeasured in live matches. [Per-hit prevention test](../test/_go/engine/effect_routing_test.go#L72) |
| `beat_rate_permille` and `T_crit` overrides | **Calibrated supplements** | The supplements supply `13` legacy music rates and `551` tower quest thresholds missing from MasterDB. [Music rates](../data/supplements/music_beat_rate_supplement.json) · [Critical thresholds](../data/supplements/quest_critical_threshold_supplement.json) |
| Calibrated internal constants (`eff 36`, `eff 39`, `eff 43`, `eff 4`, `eff 68`, `Status 44`, `Status 11` G9) | **Calibrated** | The scoring coefficients and status values were fitted to development captures. |
| Server PRNG and repeated PvE Battles | **Server seed unknown** | The cause of identical score draws in some PvE rematches remains unknown. |
| MasterDB coverage | **Implemented by type** | Account evidence from both Battle teams and Solo covers **96/99 skill effects**, **19/30 triggers**, **27/28 targets** and **20/24 photo abilities** (19 in replays, one in an equipment comparison). Recent clears also cover effect `111`, bringing skill effects to **at least 97/99**. Account Team 1 covers **at least 1,078/23,566** distinct skill-level effect slots. |
