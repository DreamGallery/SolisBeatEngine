# SolisBeatEngine

**English** · [简体中文](README-CN.md)

SolisBeatEngine is an offline Go Live scoring and state-simulation engine for `IDOLY PRIDE アイドリープライド` Solo Live and 5v5 Live Battle matches. Given decoded MasterDB JSON tables and pre-match team inputs, it calculates opening card attributes, per-chart Beat, Active (A), Special (SP), Passive (P), and LiveBonus skill resolution, stamina and cooldown transitions, status-effect projections, Battle lane clashes, per-event scores, and match clear or win/loss outcomes.

For exact formulas, rounding rules, evaluation order, empirical scope, and a worked synthetic calculation, see [docs/scoring-model.md](docs/scoring-model.md).

## What It Calculates

- **Opening attributes & audience candidates**: Computes per-card Vocal, Dance, Visual, Stamina, Mental, Technique, static score/critical/flat bonuses, initial skill cooldown reductions, and weighted audience candidates from a pre-Live account snapshot and MasterDB (`BuildDeckAttributes`, `BuildAudienceCandidates`, `BuildSoloAudienceCandidates`).
- **Solo Live simulation (5 cards)** resolves `pre_main` passives and Live Bonuses, ordinary Beats (including Beat Boost and its stamina cost) or A/SP skills, and `before_critical` passives. At chart end it updates stamina, cooldowns and status durations before resolving `post_main` passives (`EvaluateSoloLive`).
- **Live Battle simulation (5v5, 10 cards)** resolves lane clashes (`battleClashPower`), `after_opp_active` passives, and cross-team status interactions including attribute-down reflection, Cover (`Status 26`), weakness prevention (`Status 15`), and strength-grade caps (`Status 1008`). Before redistributing the audience across ten cards, the engine caps each card’s opening scoring audience at `floor(venue capacity / 10)` (`SimulateBattleLive`).
- **Autonomous & replay modes**:
  - **Autonomous simulation** uses an `int64` seed to sample A/SP activation, Beat/A/SP critical hits, card and photo passive activations, and per-detail score draws from `950‰` to `1050‰`. Both single-match CLI commands and the HTTP service support this mode. The parallel `solo-monte-carlo` and `battle-monte-carlo` commands require an empty decision map. Omit `decisions` or pass `{}` or `null`.
  - **Conditional replay** uses per-chart decisions to reproduce activations, critical hits, lane clashes, and score draws. Supply `decisions` to `solo-simulate` or `battle-simulate`, or set the input's `Decisions` field when calling `EvaluateSoloLive` or `SimulateBattleLive` in Go. Both single-match CLI commands accept `--include-draw-spectrum` to list the scores for all 101 draw values from `950‰` through `1050‰`.
- **Client pre-Live skill-rate preview.** `solis-score client-skill-rate` takes Mental, Mental threshold, pressure weight, allocated audience, and capacity. Read the occupancy and skill success rates at `estimate.occupation_rate` and `estimate.skill_success_rate`. The `estimate` object also includes the rule version, scope, and `server_equivalence_verified` (currently `false`). The outer object includes the schema version and SHA-256 hashes for the input and model sources. To calculate a card's core fan rate for effect 5, pass its three fan counts to the Go function `engine.ClientCoreFanRatePermille`.

## Prerequisites

- **Go 1.27 or newer** (`go.mod` targets `go 1.27.0`; standard library only, zero third-party Go modules).
- **Python 3** (optional, required only to invoke the separated overlay Go tests via `go test ./...` or `test/run.py`).
- **Game data.** You can build both programs and run the synthetic examples and tests without `User.Get.json` or a real MasterDB dump. Supply decoded MasterDB tables for real stages. Account snapshots, match recordings, full MasterDB dumps, and game asset bundles stay outside the repository.

## Required MasterDB Inputs & Supplements

### MasterDB JSON Directory (`--master-dir`)

All four Solo and Battle simulation commands require `--master-dir`. The Solo commands (`solo-simulate` and `solo-monte-carlo`) also require a pre-Live account snapshot via `--account` and a positive `--deck` number. For Battle, supply resolved opening attributes and skills for all ten cards, or use the same account flags to resolve your five cards and supply the opposing five in the match input.

| Usage | Required Tables | Optional Tables (loaded if present) |
|---|---|---|
| `solo-simulate`, `solo-monte-carlo`, `battle-simulate`, `battle-monte-carlo` (`LoadSoloMasterTables` + `Card.json`) | `Setting.json`, `Quest.json`, `QuestPressure.json`, `Music.json`, `MusicChartPattern.json`, `ComboAdvantage.json`, `QuestAudienceAdvantage.json`, `Skill.json`, `SkillEfficacy.json`, `SkillTarget.json`, `SkillTrigger.json`, `Card.json` | `CharacterGroup.json`, `LiveBonusGroup.json`, `LiveBonus.json`, `LiveAbility.json`, `QuestCharacterAdvantage.json`, `Character.json` |
| Account-based opening resolution (`--account` + `--deck`, `attributes`, `audience-candidates`) | `Setting.json`, `Card.json`, `CardParameter.json`, `CardRarity.json`, `LiveAbility.json`, `StaffLevel.json`, `Accessory.json`, `PhotoAbility.json`, `PhotoAbilityTarget.json`, `Character.json`, `CompanyEnjoyCharacterLevel.json` | — |

The HTTP service (`solis-live-service`) accepts the resolved per-match `SoloMasterTables` subset inline in the JSON request body (`master`).

### PvE NPC teams

For 24 Main Story stages, 23 regular VENUS Tower stages, and 50 group tower stages, look up `quests[quest_id]` in the optional data file. [NPC teams](data/pve-npc/teams.json)

<details>
<summary>Card fields and Battle input</summary>

> Each entry includes the five NPC cards’ opening stats, equipped skills, and individual light, middle, and heavy fan counts.
>
> Use its `cards` as slots 6–10 and its `live_bonus_skills` as team 2 (`live_bonus_skills[1]`). Supply your own team and the match audience separately. [Battle input example](docs/scoring-model.md#pve-npc-team-input)

</details>

### External Versioned Supplements

Two server-side MasterDB parameters absent from client MasterDB exports are loaded from external JSON files:

- **Music beat rates** (`--music-supplement`). The supplement supplies `beat_rate_permille` overrides for 13 songs from before March 2023 and flags one unverified song (`music-hsm-007-gwhs-01`) for which automatic derivation returns an error. For other songs the engine counts Beat events in the standard `-001` chart, falling back to the current chart if the standard chart is missing. [Music supplement](data/supplements/music_beat_rate_supplement.json)

  When the input omits `beat_rate_permille`, supply `--music-supplement` for both Solo CLI commands and for any Battle quest with a nonempty `musicId`. The Battle CLI reads this field from the inline `quest` if present, otherwise from the MasterDB quest identified by `quest_id`. If `musicId` is empty and the current chart has Beat events, automatic derivation uses integer division, `8000 / currentBeatCount`.
- [data/supplements/quest_critical_threshold_supplement.json](data/supplements/quest_critical_threshold_supplement.json) (`--quest-critical-supplement` on CLI, `--critical-supplement` on HTTP service): Calibrated `T_crit` overrides for `551` elevated high-floor tower quests; all other quests default to `min(Quest.mentalThreshold, 3150)`.

## Build

Build both binaries (Go module `solis-live-scoring`):

```sh
go build -trimpath -o ./bin/solis-score ./cmd/solis-score
go build -trimpath -o ./bin/solis-live-service ./cmd/solis-live-service
```

## Quick Start (Runnable Synthetic Examples)

Fields declared as `engine.Integer`, such as `total_audience_amount`, accept a JSON integer or a decimal string and serialize as decimal strings to preserve 64-bit precision. The `card_index` field is an `int32` and takes a JSON number, for example `"card_index": 1`.

### 1. Copy-Paste 5v5 Live Battle CLI (`solis-score`)

The synthetic 5v5 example supplies the quest ID, opening attributes and skills for all ten cards, and a fixed seed. Its 13 synthetic MasterDB tables provide the quest, chart, and skill data used by the simulation. The CLI test suite runs this example. [Battle input](test/fixtures/battle_5v5/battle.json) · [Matching MasterDB tables](test/fixtures/battle_5v5/master/)

```sh
./bin/solis-score battle-simulate \
  --master-dir test/fixtures/battle_5v5/master \
  --music-supplement data/supplements/music_beat_rate_supplement.json \
  --quest-critical-supplement data/supplements/quest_critical_threshold_supplement.json \
  --input test/fixtures/battle_5v5/battle.json
```

Of the 13 events on the synthetic chart, 10 are Beats, 2 are Active (A) skill events, and 1 is a Special (SP) skill event. The 10 Beat events give `beat_rate_permille = 727`. With `rng_seed = 7`, slots `1..5` play against `6..10` and produce `"user_scores": ["1312226", "1167326"]` and `"cleared": true`.

Running 200 parallel Monte Carlo simulations on the same input yields 200 clears (`count: 200`, `cleared_count: 200`).

```sh
./bin/solis-score battle-monte-carlo \
  --master-dir test/fixtures/battle_5v5/master \
  --music-supplement data/supplements/music_beat_rate_supplement.json \
  --quest-critical-supplement data/supplements/quest_critical_threshold_supplement.json \
  --input test/fixtures/battle_5v5/battle.json \
  --count 200 --seed-start 1 --output ./battle-mc.json
```

Solo simulation (`solo-simulate`, `solo-monte-carlo`) and utility commands (`attributes`, `audience-candidates`, `client-skill-rate`, `score-model-identity`) follow the same flag conventions; run `./bin/solis-score --help` for full usage.

### 2. Copy-Paste HTTP Service (`solis-live-service`)

`solis-live-service` runs autonomous Solo (5 cards) and Battle (10 cards) matches over localhost HTTP. Omit `input.decisions` or pass `{}` or `null`. A decision map containing at least one chart entry returns HTTP `422`.

Start the service:

```sh
./bin/solis-live-service \
  --listen 127.0.0.1:8091 \
  --music-supplement data/supplements/music_beat_rate_supplement.json \
  --critical-supplement data/supplements/quest_critical_threshold_supplement.json
```

Health check and synthetic Solo request (`POST /v1/live`, max body 8 MiB; returns HTTP `200` with `"total_score": "5018"`):

```sh
curl -sS http://127.0.0.1:8091/health
```

```sh
curl -sS -X POST http://127.0.0.1:8091/v1/live \
  -H 'Content-Type: application/json' \
  -d '{
    "version": 1,
    "mode": "solo",
    "seed": "42",
    "master": {
      "Quests": {"syn-quest": {"id": "syn-quest", "musicId": "syn-music", "musicChartPatternId": "syn-chart-001", "maxCapacity": 1000, "clearScore": 1, "beatVocalWeightPermil": 1000, "questAudienceAdvantageId": "syn-aud"}},
      "Musics": {"syn-music": {"id": "syn-music", "comboAdvantageId": "syn-combo"}},
      "MusicCharts": {"syn-chart-001": [{"id": "syn-chart-001", "number": 1, "type": 1}]},
      "ComboAdvantages": [{"id": "syn-combo", "comboCount": 0, "advantagePermil": 1000}],
      "AudienceAdv": [{"id": "syn-aud", "audienceAmount": 0, "advantagePermil": 1000}]
    },
    "input": {
      "quest_id": "syn-quest",
      "total_audience_amount": 1000,
      "card_audiences": [200, 200, 200, 200, 200],
      "beat_rate_permille": 100,
      "cards": [
        {"card_index": 1, "card_id": "syn-1", "character_id": "syn-c1", "role_type": 1, "vocal": 10000, "dance": 10000, "visual": 10000, "stamina": 5000, "max_stamina": 5000, "skills": []},
        {"card_index": 2, "card_id": "syn-2", "character_id": "syn-c2", "role_type": 1, "vocal": 10000, "dance": 10000, "visual": 10000, "stamina": 5000, "max_stamina": 5000, "skills": []},
        {"card_index": 3, "card_id": "syn-3", "character_id": "syn-c3", "role_type": 1, "vocal": 10000, "dance": 10000, "visual": 10000, "stamina": 5000, "max_stamina": 5000, "skills": []},
        {"card_index": 4, "card_id": "syn-4", "character_id": "syn-c4", "role_type": 1, "vocal": 10000, "dance": 10000, "visual": 10000, "stamina": 5000, "max_stamina": 5000, "skills": []},
        {"card_index": 5, "card_id": "syn-5", "character_id": "syn-c5", "role_type": 1, "vocal": 10000, "dance": 10000, "visual": 10000, "stamina": 5000, "max_stamina": 5000, "skills": []}
      ]
    }
  }'
```

The response wraps `EvaluateSoloLive` or `SimulateBattleLive` output as `{"version": 1, "result": ...}`. For `"mode": "battle"`, supply 10 cards (`card_index` `1..10`) inside `input.cards`.

## Running Tests

All test source files and synthetic fixtures live under `test/`. Package-private Go tests in `test/_go/` compile against production packages via Go `-overlay` so `engine/` and `cmd/` stay free of `*_test.go` files:

```sh
go vet ./...
python3 test/run.py go -- -count=1
go test -count=1 ./...
```

(`go test ./...` runs `test/internal_suite_test.go`, which invokes `python3 test/run.py go-internal`, alongside `./test/acceptance`.)

## Main Limitations

<details>
<summary><strong>TODO:</strong> <strong>Implement the remaining skill and photo rules.</strong></summary>

> Card skill rewrites (`RewrittenEfficacyIDs`, `PossessionType == 3`, card `LiveAbilityID`), `PhotoAbility 24` (`AudienceAmountUp`), and some interactions of `PhotoAbility 27..30` remain open. [Rule coverage](docs/scoring-model.md#7-empirical-scope-and-confirmed-limitations)

</details>

<details>
<summary><strong>TODO:</strong> <strong>Verify the beat rate for legacy song <code>music-hsm-007-gwhs-01</code>.</strong></summary>

> Check the coefficient against a server match for this song before updating the supplement. With the current supplement loaded, `DerivePrestartBeatRatePermille` returns `unsupported Music`. An explicit positive `beat_rate_permille` runs the match with the caller's assumed value.

</details>

<details>
<summary><strong>TODO:</strong> <strong>Measure how Status 14 affects A/SP activation at low Mental.</strong></summary>

> Compare independent activation attempts across `Status 14` (`tension_up`) grades while holding Mental, quest pressure, and occupancy constant. `checkMainSkillProbability` currently omits this term.

</details>

<details>
<summary><strong>TODO:</strong> <strong>Verify effect 54 scores at partial occupancy.</strong></summary>

> For a positive Mental threshold and `0 < totalAud < maxCapacity`, the formula already scales the base skill success rate by occupancy. Check the per-event scores against a match where effect `54` triggers under those conditions.

</details>

<details>
<summary><strong>Unobservable:</strong> <strong>Original server PRNG seed.</strong></summary>

> A caller-supplied Go `int64` seed reproduces local runs. The available match records omit the server seed, so they cannot reproduce an original match's full sequence of random draws.

</details>

<details>
<summary><strong>Provisional:</strong> <strong>Priority when reflection and weakness prevention overlap.</strong></summary>

> When the target has both Status 56 and Status 15, the engine reflects an incoming attribute reduction first. This order still needs confirmation from a Battle record with both statuses active on the same target.

</details>

<details>
<summary><strong>Limited evidence:</strong> <strong>Status 15 weakness prevention below <code>1000‰</code>.</strong></summary>

> All 22 examined effect `40` definitions grant grade 10 (`1000‰`). The engine implements the probabilistic branch, but the archive has no recorded weakness application attempt at a lower effective value.

</details>

<details>
<summary><strong>Validation scope:</strong> <strong>Reconstructing both teams solely from pre-match data.</strong></summary>

> The 271 historical PvE matches include resolved NPC opening attributes but lack the parameters to derive them independently. The 3 human PvP matches lack opponent equipment. This check stands at `0/274`. With recorded opening attributes and pre-match fan counts per card, all 15 PvE matches in the effect `5` subset passed conditional checks for all ten cards. Legal random draws could reproduce all 41 official effect scores. [Historical builds and validation scope](docs/scoring-model.md#7-empirical-scope-and-confirmed-limitations)

</details>

<details>
<summary><strong>Input contract:</strong> <strong>Battle teams and effect 5.</strong></summary>

> Resolved opening attributes and skills for all ten cards suffice to run a 5v5 Battle. If a card's `light_fans`, `middle_fans`, and `heavy_fans` are all zero, effect `5` uses the team's `fan_engage_permil`. An omitted or zero team rate contributes `0‰`.

</details>

<details>
<summary><strong>Input contract:</strong> <strong>Status 59 strength-effect count cap.</strong></summary>

> Effect `113` requires a positive cap increase in its definition. When scoring effect `9`, the engine returns `unsupported` if `Status 59` is active and no positive increase is available.

</details>

<details>
<summary><strong>Input contract:</strong> <strong>Zero and negative audience counts.</strong></summary>

> The Battle CLI commands (`battle-simulate` and `battle-monte-carlo`) require `total_audience_amount > 0` and exit with code `1` on zero. In Go (`SimulateBattleLive`) and HTTP Battle requests, zero uses `quest.MaxCapacity`. Solo preserves zero in the CLI, Go (`EvaluateSoloLive`), and HTTP, and `checkMainSkillProbability` skips the occupancy reduction. Both modes reject negative values with CLI exit code `1`, Go `InvalidInput`, or HTTP `422`. [Solo occupancy rule](docs/scoring-model.md#21-client-pre-live-preview-vs-runtime-asp-activation)

</details>
