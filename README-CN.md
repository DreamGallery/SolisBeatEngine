# SolisBeatEngine

[English](README.md) · **简体中文**

SolisBeatEngine 是面向《IDOLY PRIDE アイドリープライド》单人 Live 与 5v5 Live 对战的离线 Go 算分与状态模拟引擎。输入解码后的 MasterDB JSON 表与赛前队伍数据，即可计算开场属性、逐拍 Beat、主动技（A）、特殊技（SP）、被动技（P）与关卡 LiveBonus 结算、体力与冷却流转、状态效果投影、对战轨道抢位、逐事件得分以及通关/胜负结果。

完整公式、取整规则、结算顺序、实证范围与合成算例详见 [docs/scoring-model.md](docs/scoring-model.md)（英文）。

## 核心能力

- **开场属性与候选观众**：依据赛前账户快照和 MasterDB 计算逐卡 Dance/Vocal/Visual/体力/精神/技巧、静态得分/暴击/固定值加成、开场技能冷却缩减及加权候选观众（`BuildDeckAttributes`、`BuildAudienceCandidates`、`BuildSoloAudienceCandidates`）。
- **单人 Live 模拟（5 卡）**逐拍结算 `pre_main` 被动与关卡 LiveBonus、普通拍（含节拍增益及其体力消耗）或 A/SP 技能及 `before_critical` 被动。拍末更新体力、冷却和状态时长，再结算 `post_main` 被动（`EvaluateSoloLive`）。
- **5v5 Live 对战模拟（10 卡）**结算轨道抢位（`battleClashPower`）、对手 A 技后触发的被动（`after_opp_active`），以及属性降低反射、掩护（`Status 26`）、弱化防止（`Status 15`）和强化上限压制（`Status 1008`）。每卡的开场计分观众以关卡容量的十分之一向下取整为上限，随后按集目和隐身重分配双方 10 张卡的观众（`SimulateBattleLive`）。
- **自主模拟与条件回放**：
  - **自主模拟**按 `int64` 种子抽取 A/SP 发动、Beat/A/SP 暴击、卡面与写真被动发动，以及各效果的 `950..1050‰` 得分浮动。两个单场 CLI 命令和 HTTP 服务均支持自主模拟。并行蒙特卡洛命令 `solo-monte-carlo`、`battle-monte-carlo` 要求决策表为空，可省略 `decisions` 或传入 `{}`、`null`。
  - **条件回放**按给定的逐拍决策复算发动、暴击、抢位和得分浮动。单场 CLI 命令 `solo-simulate`、`battle-simulate` 读取输入中的 `decisions`。直接调用 Go 函数 `EvaluateSoloLive`、`SimulateBattleLive` 时，设置输入结构体的 `Decisions` 字段即可。两个单场 CLI 命令均可用 `--include-draw-spectrum` 列出从 `950‰` 到 `1050‰` 的 101 个浮动值各自对应的得分。
- **客户端赛前技能成功率预览**使用 `solis-score client-skill-rate`，输入精神、精神门槛、压力权重、已分配的观众数和容量。JSON 中的上座率为 `estimate.occupation_rate`，技能成功率为 `estimate.skill_success_rate`。`estimate` 还包含规则版本、适用范围和 `server_equivalence_verified`（当前为 `false`）。外层对象包含格式版本，以及输入和模型源码的 SHA-256 摘要。效果 `5` 的逐卡核心粉丝率由 Go 函数 `engine.ClientCoreFanRatePermille` 单独提供，参数为该卡对应的三档粉丝数。

## 环境依赖与输入说明

- **Go 1.27 及以上**（`go.mod` 目标为 `go 1.27.0`；仅依赖 Go 标准库，零第三方模块）。
- **Python 3**（可选，仅用于通过 `go test ./...` 或 `test/run.py` 运行分离覆盖的 Go 测试）。
- **数据来源** 构建程序、运行合成示例与测试均无需提供 `User.Get.json` 或真实 MasterDB。模拟实际关卡时，请提供解码后的 MasterDB 表。账户快照、对局记录、完整 MasterDB 和游戏资源包保留在仓库之外。

### MasterDB JSON 目录（`--master-dir`）

单人和对战的四个模拟命令都需要 `--master-dir`。`solo-simulate` 和 `solo-monte-carlo` 还需要用 `--account` 指定赛前账户快照，用 `--deck` 指定正数编队编号。两个对战命令可直接读取双方十张卡的开场属性与技能，也可以用这两个账户参数解析己方五张卡，并从对战输入中读取对手五张卡。

| 用途 | 必需表 | 可选表（存在时加载） |
|---|---|---|
| `solo-simulate`、`solo-monte-carlo`、`battle-simulate`、`battle-monte-carlo`（`LoadSoloMasterTables` + `Card.json`） | `Setting.json`、`Quest.json`、`QuestPressure.json`、`Music.json`、`MusicChartPattern.json`、`ComboAdvantage.json`、`QuestAudienceAdvantage.json`、`Skill.json`、`SkillEfficacy.json`、`SkillTarget.json`、`SkillTrigger.json`、`Card.json` | `CharacterGroup.json`、`LiveBonusGroup.json`、`LiveBonus.json`、`LiveAbility.json`、`QuestCharacterAdvantage.json`、`Character.json` |
| 基于账户的开场属性解析（`--account` + `--deck`、`attributes`、`audience-candidates`） | `Setting.json`、`Card.json`、`CardParameter.json`、`CardRarity.json`、`LiveAbility.json`、`StaffLevel.json`、`Accessory.json`、`PhotoAbility.json`、`PhotoAbilityTarget.json`、`Character.json`、`CompanyEnjoyCharacterLevel.json` | — |

HTTP 服务（`solis-live-service`）从每次请求正文的 `master` 字段读取这场对局所需的 `SoloMasterTables` 子集。

### PvE 的 NPC 队伍

主线 24 关、VENUS 普通塔 23 关、组合塔 50 关的 NPC 队伍可按 `quests[quest_id]` 查询。[NPC 队伍数据](data/pve-npc/teams.json)

<details>
<summary>卡片字段与对战输入</summary>

> 每关提供五张卡的开场属性、装配技能和逐卡三档粉丝数。
>
> 将该条目的 `cards` 放到对战输入的 6–10 号位，将 `live_bonus_skills` 放到第二队的 `live_bonus_skills[1]`。己方编队和当场观众数另行提供。[对战输入示例](docs/scoring-model.md#pve-npc-team-input)

</details>

### 外部版本化补充参数

客户端 MasterDB 缺失的两项服务端参数通过仓库附带的 JSON 文件加载：

- **曲目拍分系数**（`--music-supplement`）记录了 13 首 2023 年 3 月前曲目的 `beat_rate_permille` 覆盖值，以及 1 首自动推导时须拒算的未验证曲目（`music-hsm-007-gwhs-01`）。其余曲目按标准 `-001` 谱面的 Beat 数推导，缺少标准谱时使用当前谱面。[曲目补充表](data/supplements/music_beat_rate_supplement.json)

  输入省略 `beat_rate_permille` 时，单人 CLI 一律需要 `--music-supplement`，对战 CLI 在关卡的 `musicId` 非空时需要它。对战 CLI 从内联 `quest` 读取该字段，省略 `quest` 时按 `quest_id` 从 MasterDB 查找关卡。如果 `musicId` 为空且当前谱面有 Beat，自动推导的系数为 `8000 / 当前谱面 Beat 数` 的整数商。
- [data/supplements/quest_critical_threshold_supplement.json](data/supplements/quest_critical_threshold_supplement.json)（CLI 使用 `--quest-critical-supplement`，HTTP 服务使用 `--critical-supplement`）：包含 `551` 个高楼层爬塔关卡的校准暴击门槛 `T_crit`；其余关卡默认采用 `min(Quest.mentalThreshold, 3150)`。

## 构建

在仓库根目录构建离线 CLI（`solis-score`）与 HTTP 服务（`solis-live-service`），Go 模块名为 `solis-live-scoring`：

```sh
go build -trimpath -o ./bin/solis-score ./cmd/solis-score
go build -trimpath -o ./bin/solis-live-service ./cmd/solis-live-service
```

## 快速上手（可直接运行的合成示例）

声明为 `engine.Integer` 的字段（如 `total_audience_amount`）接受 JSON 整数或十进制字符串，输出时使用十进制字符串以保留 64 位精度。`card_index` 的类型是 `int32`，请使用 JSON 数字，例如 `"card_index": 1`。

### 1. 5v5 Live 对战 CLI 示例（`solis-score`）

这组合成对战样例包含关卡 ID、双方十张卡的开场属性与技能，以及固定的随机种子。配套的 13 张合成 MasterDB 表提供关卡、谱面和技能等规则数据。[5v5 对战输入](test/fixtures/battle_5v5/battle.json) · [配套 MasterDB 表](test/fixtures/battle_5v5/master/)

```sh
./bin/solis-score battle-simulate \
  --master-dir test/fixtures/battle_5v5/master \
  --music-supplement data/supplements/music_beat_rate_supplement.json \
  --quest-critical-supplement data/supplements/quest_critical_threshold_supplement.json \
  --input test/fixtures/battle_5v5/battle.json
```

合成谱面共有 13 个事件，其中 10 个是 Beat，2 个是主动技（A）事件，1 个是特殊技（SP）事件。引擎用 10 个 Beat 推导出 `beat_rate_permille = 727`。在 `rng_seed = 7` 时，卡位 `1..5` 对 `6..10` 的结果为 `"user_scores": ["1312226", "1167326"]`、`"cleared": true`。

用同一组样例数据执行 200 次并行蒙特卡洛模拟，结果为 200 次全部通关（`count: 200`、`cleared_count: 200`）。

```sh
./bin/solis-score battle-monte-carlo \
  --master-dir test/fixtures/battle_5v5/master \
  --music-supplement data/supplements/music_beat_rate_supplement.json \
  --quest-critical-supplement data/supplements/quest_critical_threshold_supplement.json \
  --input test/fixtures/battle_5v5/battle.json \
  --count 200 --seed-start 1 --output ./battle-mc.json
```

单人模拟（`solo-simulate`、`solo-monte-carlo`）与辅助子命令（`attributes`、`audience-candidates`、`client-skill-rate`、`score-model-identity`）沿用相同参数约定，运行 `./bin/solis-score --help` 查看完整用法。

### 2. HTTP 服务示例（`solis-live-service`）

`solis-live-service` 通过本机 HTTP 提供单人（5 卡）与对战（10 卡）的自主模拟。请求可省略 `input.decisions` 或传入 `{}`、`null`。决策表包含至少一条拍点记录时，服务返回 HTTP `422`。

启动服务：

```sh
./bin/solis-live-service \
  --listen 127.0.0.1:8091 \
  --music-supplement data/supplements/music_beat_rate_supplement.json \
  --critical-supplement data/supplements/quest_critical_threshold_supplement.json
```

健康检查（返回 `ok`）与合成单人请求（`POST /v1/live`，请求体上限 8 MiB；返回 `HTTP 200` 且 `"total_score": "5018"`）：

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

响应将 `EvaluateSoloLive` 或 `SimulateBattleLive` 结果包装为 `{"version": 1, "result": ...}`。使用 `"mode": "battle"` 时，在 `input.cards` 中提供 10 张卡（`card_index` 为 `1..10`）。

## 运行测试

测试源码和合成测试数据均在 `test/` 目录，运行测试无需 `User.Get.json` 或外部数据。Go 通过 `-overlay` 将 `test/_go/` 下的包内测试编入对应的 `engine/` 和 `cmd/` 包。

```sh
go vet ./...
python3 test/run.py go -- -count=1
go test -count=1 ./...
```

（`go test ./...` 会运行 `test/internal_suite_test.go` 调用 `python3 test/run.py go-internal`，并同步执行 `./test/acceptance`。）

## 主要限制与边界

<details>
<summary><strong>TODO:</strong> <strong>补齐技能和写真规则。</strong></summary>

> 待补规则包括技能改写（`RewrittenEfficacyIDs`、`PossessionType == 3`、卡面 `LiveAbilityID`）、`PhotoAbility 24`（`AudienceAmountUp`）及 `PhotoAbility 27..30` 的部分交互。[规则覆盖范围](docs/scoring-model.md#7-empirical-scope-and-confirmed-limitations)

</details>

<details>
<summary><strong>TODO:</strong> <strong>核实历史曲目 <code>music-hsm-007-gwhs-01</code> 的拍分系数。</strong></summary>

> 用该曲目的原服对局验证系数后更新补充表。加载现有补充表时，`DerivePrestartBeatRatePermille` 返回 `unsupported Music`。显式传入正数 `beat_rate_permille` 可按调用方假设运行。

</details>

<details>
<summary><strong>TODO:</strong> <strong>验证低精神下状态 14 对 A/SP 发动率的影响。</strong></summary>

> 在精神、关卡压力和上座率相同的条件下，对比不同 `Status 14`（`tension_up`）等级的独立发动记录。`checkMainSkillProbability` 当前未计入这一项。

</details>

<details>
<summary><strong>TODO:</strong> <strong>验证效果 54 的未满席得分。</strong></summary>

> 当关卡精神门槛为正且 `0 < totalAud < maxCapacity` 时，现有公式会按上座率折减基础技能成功率。仍需用满足该条件且实际触发效果 `54` 的对局逐拍核对得分。

</details>

<details>
<summary><strong>不可观测：</strong> <strong>原服随机种子。</strong></summary>

> 自主模拟可用调用方给定的 Go `int64` 种子复现本地结果。现有战报未提供原服 PRNG 种子，无法据此还原单场完整的随机序列。

</details>

<details>
<summary><strong>暂定规则：</strong> <strong>反射与弱化防止的结算顺序。</strong></summary>

> 当目标同时持有反射（状态 56）和弱化防止（状态 15）时，引擎先结算反射。这一顺序仍需用两种状态同时生效时的原服战报验证。

</details>

<details>
<summary><strong>实证受限：</strong> <strong>状态 15 低于 <code>1000‰</code> 时的弱化防止概率。</strong></summary>

> 已核查的 22 条效果 `40` 定义均直接施加 10 阶状态（`1000‰`）。引擎已实现概率分支，现有战报缺少在有效值低于 `1000‰` 时触发弱化判定的记录。

</details>

<details>
<summary><strong>验证边界：</strong> <strong>仅凭赛前资料独立复原双方全部输入。</strong></summary>

> 原 274 场对战中，271 场 PvE 有 NPC 开场面板，仍缺独立推导该面板的参数。另 3 场真人 PvP 缺对手装备。这项验收为 `0/274`。使用已记录的面板和赛前逐卡粉丝数后，15 场 PvE 的双方十卡条件验算全部通过，效果 `5` 的 41 次原服得分均可由合法随机取值产生。[历史构建与验证范围](docs/scoring-model.md#7-empirical-scope-and-confirmed-limitations)

</details>

<details>
<summary><strong>输入约定：</strong> <strong>5v5 编队与效果 5。</strong></summary>

> 双方十张卡的已结算开场属性和技能足以运行模拟。若卡片三档粉丝数（`light_fans`、`middle_fans`、`heavy_fans`）全为零，效果 `5` 使用队伍的 `fan_engage_permil`。队伍值省略或为零时按 `0‰` 计算。

</details>

<details>
<summary><strong>输入约定：</strong> <strong>状态 59 的强化效果数量上限。</strong></summary>

> 效果 `113` 的定义需要正的上限增量。结算效果 `9` 时，若 `Status 59` 已生效却缺少正增量，引擎返回 `unsupported`。

</details>

<details>
<summary><strong>输入约定：</strong> <strong>零值与负观众数。</strong></summary>

> 对战 CLI（`battle-simulate`、`battle-monte-carlo`）要求 `total_audience_amount > 0`，输入零时退出码为 `1`。Go 对战入口 `SimulateBattleLive` 和 HTTP 对战入口将零替换为 `quest.MaxCapacity`。单人 CLI、Go（`EvaluateSoloLive`）和 HTTP 均保留零，此时 `checkMainSkillProbability` 跳过上座率折减。单人和对战均拒绝负数，对应 CLI 退出码 `1`、Go 错误 `InvalidInput` 和 HTTP `422`。[单人上座率规则](docs/scoring-model.md#21-client-pre-live-preview-vs-runtime-asp-activation)

</details>
