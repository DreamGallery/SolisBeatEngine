package acceptance

import (
	"bytes"
	"encoding/json"
	"os"
	"reflect"
	"testing"

	"solis-live-scoring/engine"
)

// The company answers here are hand-calculated from synthetic point/threshold
// vectors, not copied from either engine's predictions or real Live outputs.
func companyFixture(t *testing.T) (map[string]any, map[string]any) {
	t.Helper()
	payload, err := os.ReadFile("../engine/vectors/synthetic_deck.json")
	if err != nil {
		t.Fatal(err)
	}
	var fixture map[string]any
	decoder := json.NewDecoder(bytes.NewReader(payload))
	decoder.UseNumber()
	if err := decoder.Decode(&fixture); err != nil {
		t.Fatal(err)
	}
	if fixture["origin"] != "synthetic" {
		t.Fatal("fixture is not synthetic")
	}
	inputs := fixture["inputs"].(map[string]any)
	a, m := inputs["account_snapshot"].(map[string]any), inputs["master_tables"].(map[string]any)
	characters := a["characters"].([]any)
	definitions := make([]any, 0, len(characters)+1)
	for _, raw := range characters {
		row := raw.(map[string]any)
		row["companyEnjoyPoint"] = "0"
		definitions = append(definitions, map[string]any{"id": row["characterId"], "type": 1})
	}
	// The complete UserCharacter collection, including one without any owned
	// card, supplies seven normal characters. Only four are in the deck.
	characters[0].(map[string]any)["companyEnjoyPoint"] = "9999999"
	characters[0].(map[string]any)["companyBonusParameterInfos"] = []any{map[string]any{"bonusParameterType": 1, "bonusParameterUpPermil": "999999"}}
	definitions[0].(map[string]any)["type"] = 4
	characters[5].(map[string]any)["companyEnjoyPoint"] = "4"
	characters[6].(map[string]any)["companyEnjoyPoint"] = "14"
	characters = append(characters, map[string]any{"characterId": "ch-no-owned-card", "companyEnjoyPoint": "45", "companyBonusParameterInfos": []any{}})
	definitions = append(definitions, map[string]any{"id": "ch-no-owned-card", "type": 1})
	a["characters"], m["Character"] = characters, definitions
	m["CompanyEnjoyCharacterLevel"] = []any{
		companyLevel(1, "0", 0, "0"),
		companyLevel(2, "1", 2, "30"),
		companyLevel(3, "2", 3, "40"),
		companyLevel(4, "3", 4, "50"),
		companyLevel(5, "4", 5, "60"),
		companyLevel(6, "5", 6, "70"),
		companyLevel(7, "9", 1, "100"),
		companyLevel(8, "10", 1, "200"),
	}
	return a, m
}

func companyLevel(key int, point string, typ int, bonus string) map[string]any {
	return map[string]any{"levelKey": key, "requiredPoint": point, "bonusParameterType": typ, "bonusParameterUpPermil": bonus}
}

func buildCompany(t *testing.T, a, m map[string]any) (engine.DeckAttributes, error) {
	t.Helper()
	accountJSON, err := json.Marshal(a)
	if err != nil {
		t.Fatal(err)
	}
	masterJSON, err := json.Marshal(m)
	if err != nil {
		t.Fatal(err)
	}
	account, err := engine.DecodeAccountSnapshot(accountJSON)
	if err != nil {
		return engine.DeckAttributes{}, err
	}
	master, err := engine.DecodeMasterTables(masterJSON)
	if err != nil {
		return engine.DeckAttributes{}, err
	}
	beforeA, _ := json.Marshal(account)
	beforeM, _ := json.Marshal(master)
	result, err := engine.BuildDeckAttributes(account, master, 42, engine.BuildOptions{LiveType: 1})
	afterA, _ := json.Marshal(account)
	afterM, _ := json.Marshal(master)
	if !bytes.Equal(beforeA, afterA) || !bytes.Equal(beforeM, afterM) {
		t.Fatal("company derivation changed caller inputs")
	}
	return result, err
}

func companyContributions(t *testing.T, result engine.DeckAttributes, index int) map[string]int64 {
	t.Helper()
	actual := map[string]int64{}
	for _, bonus := range result.Cards[index].Bonuses {
		if bonus.SourceKind == "company" {
			actual[bonus.Parameter] += int64(bonus.Permille)
		}
	}
	return actual
}

func TestCompanyUsesEntireNormalCollectionAndPreservesNormalCache(t *testing.T) {
	for _, specialType := range []int{3, 4} {
		a, m := companyFixture(t)
		m["Character"].([]any)[0].(map[string]any)["type"] = specialType
		actual, err := buildCompany(t, a, m)
		if err != nil {
			t.Fatal(err)
		}
		// (4+14+45)/7=9, threshold9 included and threshold10 excluded.
		want := map[string]int64{"dance": 100, "vocal": 30, "visual": 40, "stamina": 50, "mental": 60, "technique": 70}
		if !reflect.DeepEqual(companyContributions(t, actual, 0), want) {
			t.Fatalf("company values differ: %+v", companyContributions(t, actual, 0))
		}
		if actual.Cards[0].Parameters != (engine.ParameterValues{Dance: 727, Vocal: 687, Visual: 1041, Stamina: 2101, Mental: 7, Technique: 11}) {
			t.Fatal("independent integration vector differs")
		}
		if actual.Cards[1].Parameters.Dance != 455 || companyContributions(t, actual, 1)["dance"] != 200 {
			t.Fatal("ordinary character cache was replaced by average")
		}
		// An unowned, off-deck character moves the mean exactly to threshold10;
		// both same-type level contributions must now accumulate to300.
		a["characters"].([]any)[7].(map[string]any)["companyEnjoyPoint"] = "52"
		actual, err = buildCompany(t, a, m)
		if err != nil {
			t.Fatal(err)
		}
		if companyContributions(t, actual, 0)["dance"] != 300 || actual.Cards[0].Parameters.Dance != 794 {
			t.Fatal("new threshold or accumulated bonus is wrong")
		}
	}
}

func TestCompanyDoesNotDependOnSpecialCachedValuesOrRewardSetting(t *testing.T) {
	a, m := companyFixture(t)
	delete(a["characters"].([]any)[0].(map[string]any), "companyEnjoyPoint")
	delete(a["characters"].([]any)[0].(map[string]any), "companyBonusParameterInfos")
	m["CompanyEnjoyCharacterLevelSetting"] = []any{}
	actual, err := buildCompany(t, a, m)
	if err != nil {
		t.Fatal(err)
	}
	if actual.Cards[0].Parameters.Dance != 727 {
		t.Fatal("special cached fields or reward setting became fallback inputs")
	}
}

func TestCompanyNormalOnlyDoesNotRequireAverageSources(t *testing.T) {
	a, m := companyFixture(t)
	for _, row := range m["Character"].([]any) {
		row.(map[string]any)["type"] = 1
	}
	for _, row := range a["characters"].([]any) {
		delete(row.(map[string]any), "companyEnjoyPoint")
	}
	a["characters"].([]any)[0].(map[string]any)["companyBonusParameterInfos"] = []any{map[string]any{"bonusParameterType": 1, "bonusParameterUpPermil": "200"}}
	delete(m, "CompanyEnjoyCharacterLevel")
	actual, err := buildCompany(t, a, m)
	if err != nil {
		t.Fatal(err)
	}
	if actual.Cards[0].Parameters.Dance != 761 {
		t.Fatal("normal-only cache vector changed")
	}
}

func TestCompanyNormalCachedBonusRetainsInt64Domain(t *testing.T) {
	a, m := companyFixture(t)
	m["Character"].([]any)[0].(map[string]any)["type"] = 1
	a["characters"].([]any)[0].(map[string]any)["companyBonusParameterInfos"] = []any{
		map[string]any{"bonusParameterType": 1, "bonusParameterUpPermil": "2147483648"},
	}
	actual, err := buildCompany(t, a, m)
	if err != nil {
		t.Fatal(err)
	}
	// The cached protobuf field is int64, unlike the new global Master field.
	// The existing cap gives floor(333*(1000+1000000)/1000)+95=333428.
	if actual.Cards[0].Parameters.Dance != 333428 {
		t.Fatal("normal cache's int64 source domain or parameter cap changed")
	}
}

func TestCompanyBinary64AverageDiffersFromIntegerDivision(t *testing.T) {
	a, m := companyFixture(t)
	for _, row := range m["Character"].([]any) {
		row.(map[string]any)["type"] = 4
	}
	m["Character"].([]any)[1].(map[string]any)["type"] = 1
	m["Character"].([]any)[2].(map[string]any)["type"] = 1
	a["characters"].([]any)[1].(map[string]any)["companyEnjoyPoint"] = "9007199254740995"
	// int64 sum -> binary64 rounds up to9007199254740996, then /2.
	// Exact integer division would give4503599627370497 and miss this level.
	m["CompanyEnjoyCharacterLevel"] = []any{companyLevel(1, "0", 0, "0"), companyLevel(2, "4503599627370498", 1, "100")}
	actual, err := buildCompany(t, a, m)
	if err != nil {
		t.Fatal(err)
	}
	if companyContributions(t, actual, 0)["dance"] != 100 || actual.Cards[0].Parameters.Dance != 727 {
		t.Fatal("binary64 average order was replaced with integer arithmetic")
	}
}

func TestCompanyValidZeroAndInputOrdering(t *testing.T) {
	a, m := companyFixture(t)
	for _, row := range a["characters"].([]any) {
		row.(map[string]any)["companyEnjoyPoint"] = "0"
	}
	levels := m["CompanyEnjoyCharacterLevel"].([]any)
	for i, j := 0, len(levels)-1; i < j; i, j = i+1, j-1 {
		levels[i], levels[j] = levels[j], levels[i]
	}
	actual, err := buildCompany(t, a, m)
	if err != nil {
		t.Fatal(err)
	}
	if actual.Cards[0].Parameters.Dance != 694 {
		t.Fatal("valid zero-point sentinel or arbitrary row order failed")
	}
}

func TestCompanyIncompleteUnknownAndOverflowInputsFailClosed(t *testing.T) {
	cases := []struct {
		name, kind string
		mutate     func(map[string]any, map[string]any)
	}{
		{"missing master character", "invalid", func(a, m map[string]any) { delete(m, "Character") }},
		{"missing required normal point", "invalid", func(a, m map[string]any) { delete(a["characters"].([]any)[7].(map[string]any), "companyEnjoyPoint") }},
		{"negative normal point", "invalid", func(a, m map[string]any) { a["characters"].([]any)[7].(map[string]any)["companyEnjoyPoint"] = "-1" }},
		{"boolean normal point", "invalid", func(a, m map[string]any) { a["characters"].([]any)[7].(map[string]any)["companyEnjoyPoint"] = true }},
		{"fractional normal point", "invalid", func(a, m map[string]any) { a["characters"].([]any)[7].(map[string]any)["companyEnjoyPoint"] = 1.5 }},
		{"null normal point", "invalid", func(a, m map[string]any) { a["characters"].([]any)[7].(map[string]any)["companyEnjoyPoint"] = nil }},
		{"empty normal collection", "invalid", func(a, m map[string]any) {
			for _, r := range m["Character"].([]any) {
				r.(map[string]any)["type"] = 4
			}
		}},
		{"unknown deck character type", "unsupported", func(a, m map[string]any) { m["Character"].([]any)[0].(map[string]any)["type"] = 99 }},
		{"unreviewed type2 deck", "unsupported", func(a, m map[string]any) { m["Character"].([]any)[0].(map[string]any)["type"] = 2 }},
		{"unknown nondeck type", "unsupported", func(a, m map[string]any) { m["Character"].([]any)[7].(map[string]any)["type"] = 99 }},
		{"duplicate user character", "invalid", func(a, m map[string]any) { rows := a["characters"].([]any); a["characters"] = append(rows, rows[7]) }},
		{"missing level table", "invalid", func(a, m map[string]any) { delete(m, "CompanyEnjoyCharacterLevel") }},
		{"empty level table", "invalid", func(a, m map[string]any) { m["CompanyEnjoyCharacterLevel"] = []any{} }},
		{"missing threshold", "invalid", func(a, m map[string]any) {
			delete(m["CompanyEnjoyCharacterLevel"].([]any)[1].(map[string]any), "requiredPoint")
		}},
		{"duplicate level", "invalid", func(a, m map[string]any) {
			rows := m["CompanyEnjoyCharacterLevel"].([]any)
			m["CompanyEnjoyCharacterLevel"] = append(rows, rows[1])
		}},
		{"negative threshold", "invalid", func(a, m map[string]any) {
			m["CompanyEnjoyCharacterLevel"].([]any)[1].(map[string]any)["requiredPoint"] = "-1"
		}},
		{"negative bonus", "invalid", func(a, m map[string]any) {
			m["CompanyEnjoyCharacterLevel"].([]any)[1].(map[string]any)["bonusParameterUpPermil"] = "-1"
		}},
		{"unknown parameter even unreached", "unsupported", func(a, m map[string]any) {
			row := m["CompanyEnjoyCharacterLevel"].([]any)[7].(map[string]any)
			row["requiredPoint"] = "999999"
			row["bonusParameterType"] = 99
		}},
		{"nonzero None bonus", "unsupported", func(a, m map[string]any) {
			m["CompanyEnjoyCharacterLevel"].([]any)[0].(map[string]any)["bonusParameterUpPermil"] = "1"
		}},
		{"threshold decreases with level", "unsupported", func(a, m map[string]any) {
			rows := m["CompanyEnjoyCharacterLevel"].([]any)
			rows[6].(map[string]any)["requiredPoint"] = "10"
			rows[7].(map[string]any)["requiredPoint"] = "9"
		}},
		{"equal thresholds make current level ambiguous", "unsupported", func(a, m map[string]any) {
			m["CompanyEnjoyCharacterLevel"].([]any)[7].(map[string]any)["requiredPoint"] = "9"
		}},
		{"sum overflow", "unsupported", func(a, m map[string]any) {
			a["characters"].([]any)[7].(map[string]any)["companyEnjoyPoint"] = "9223372036854775807"
		}},
		{"rounded out of int64", "unsupported", func(a, m map[string]any) {
			for _, r := range m["Character"].([]any) {
				r.(map[string]any)["type"] = 4
			}
			m["Character"].([]any)[7].(map[string]any)["type"] = 1
			a["characters"].([]any)[7].(map[string]any)["companyEnjoyPoint"] = "9223372036854775807"
		}},
		{"level outside source int32", "invalid", func(a, m map[string]any) {
			m["CompanyEnjoyCharacterLevel"].([]any)[7].(map[string]any)["levelKey"] = "2147483648"
		}},
		{"level bonus outside source int32", "invalid", func(a, m map[string]any) {
			m["CompanyEnjoyCharacterLevel"].([]any)[7].(map[string]any)["bonusParameterUpPermil"] = "2147483648"
		}},
		{"normal cached bonus addition overflow", "unsupported", func(a, m map[string]any) {
			m["Character"].([]any)[0].(map[string]any)["type"] = 1
			a["characters"].([]any)[0].(map[string]any)["companyBonusParameterInfos"] = []any{
				map[string]any{"bonusParameterType": 1, "bonusParameterUpPermil": "9223372036854775807"},
				map[string]any{"bonusParameterType": 1, "bonusParameterUpPermil": "1"},
			}
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			a, m := companyFixture(t)
			tc.mutate(a, m)
			_, err := buildCompany(t, a, m)
			if tc.kind == "invalid" && !engine.IsInvalidInput(err) || tc.kind == "unsupported" && !engine.IsUnsupportedRule(err) {
				t.Fatalf("want %s, got %T: %v", tc.kind, err, err)
			}
		})
	}
}
