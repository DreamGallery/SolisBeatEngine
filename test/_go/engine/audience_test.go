package engine

import (
	"encoding/json"
	"os"
	"testing"
)

func TestSyntheticAudienceVectors(t *testing.T) {
	data, err := os.ReadFile("../test/engine/vectors/audience_candidates.json")
	if err != nil {
		t.Fatal(err)
	}
	var fixture struct {
		ScalarCases []struct {
			ID     string `json:"id"`
			Inputs struct {
				Light        Integer `json:"light_fans"`
				Middle       Integer `json:"middle_fans"`
				Heavy        Integer `json:"heavy_fans"`
				LightWeight  Integer `json:"light_weight_permille"`
				MiddleWeight Integer `json:"middle_weight_permille"`
				HeavyWeight  Integer `json:"heavy_weight_permille"`
				Minimum      Integer `json:"minimum"`
			} `json:"inputs"`
			Expected      Integer `json:"expected"`
			ExpectedError string  `json:"expected_error"`
		} `json:"scalar_cases"`
		BuilderCase struct {
			Inputs struct {
				Account    json.RawMessage `json:"account_snapshot"`
				Master     json.RawMessage `json:"master_tables"`
				DeckNumber Integer         `json:"deck_number"`
			} `json:"inputs"`
			Expected struct {
				Raw              []Integer `json:"raw_candidates"`
				Modified         []Integer `json:"client_modified_candidates"`
				Average          Integer   `json:"normal_character_average_candidate"`
				UsesAverage      []bool    `json:"uses_normal_character_average"`
				ServerAllocation bool      `json:"server_allocation_supported"`
			} `json:"expected"`
		} `json:"builder_case"`
	}
	if err := json.Unmarshal(data, &fixture); err != nil {
		t.Fatal(err)
	}
	for _, c := range fixture.ScalarCases {
		t.Run(c.ID, func(t *testing.T) {
			i := c.Inputs
			got, err := ComputeAudienceCandidate(int64(i.Light), int64(i.Middle), int64(i.Heavy), int64(i.LightWeight), int64(i.MiddleWeight), int64(i.HeavyWeight), int64(i.Minimum))
			if c.ExpectedError != "" {
				if !IsUnsupportedRule(err) {
					t.Fatalf("expected unsupported, got %v", err)
				}
				return
			}
			if err != nil || Integer(got) != c.Expected {
				t.Fatalf("got %d, %v", got, err)
			}
		})
	}
	account, err := DecodeAccountSnapshot(fixture.BuilderCase.Inputs.Account)
	if err != nil {
		t.Fatal(err)
	}
	master, err := DecodeMasterTables(fixture.BuilderCase.Inputs.Master)
	if err != nil {
		t.Fatal(err)
	}
	actual, err := BuildAudienceCandidates(account, master, int64(fixture.BuilderCase.Inputs.DeckNumber))
	if err != nil {
		t.Fatal(err)
	}
	want := fixture.BuilderCase.Expected
	if len(actual.Cards) != 5 || actual.NormalCharacterAverageCandidate != want.Average || actual.ServerAllocationSupported {
		t.Fatal("unexpected average or server-allocation claim")
	}
	for i, card := range actual.Cards {
		if card.RawCandidate != want.Raw[i] || card.ClientModifiedCandidate != want.Modified[i] || card.UsesNormalCharacterAverage != want.UsesAverage[i] {
			t.Fatalf("candidate %d disagrees with fixed vector", i)
		}
	}
	account.Characters[0].AudienceCandidateAmount = 999
	if _, err := BuildAudienceCandidates(account, master, int64(fixture.BuilderCase.Inputs.DeckNumber)); !IsInvalidInput(err) {
		t.Fatalf("expected observed-candidate check, got %v", err)
	}
}

func TestAudienceInvalidFans(t *testing.T) {
	if _, err := ComputeAudienceCandidate(-1, 0, 0, 50, 200, 500, 0); !IsInvalidInput(err) {
		t.Fatalf("negative fan accepted: %v", err)
	}
	if _, err := ComputeAudienceCandidate(1<<62, 0, 0, 4, 0, 0, 0); !IsUnsupportedRule(err) {
		t.Fatalf("weighted overflow accepted: %v", err)
	}
}
