package main

import (
	"bytes"
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"
)

func serviceFixture(t *testing.T) request {
	t.Helper()
	var req request
	err := json.Unmarshal([]byte(`{"version":1,"mode":"solo","seed":"9223372036854775807","master":{
 "Quests":{"q":{"id":"q","musicId":"m","musicChartPatternId":"chart","maxCapacity":1000,"clearScore":1,"beatVocalWeightPermil":1000,"questAudienceAdvantageId":"aud"}},
 "Musics":{"m":{"id":"m","comboAdvantageId":"combo"}},
 "MusicCharts":{"chart":[{"id":"chart","number":1,"type":1}]},
 "ComboAdvantages":[{"id":"combo","comboCount":0,"advantagePermil":1000}],
 "AudienceAdv":[{"id":"aud","audienceAmount":0,"advantagePermil":1000}]}}`), &req)
	if err != nil {
		t.Fatal(err)
	}
	cards := make([]map[string]any, 5)
	for i := range cards {
		cards[i] = map[string]any{"card_index": i + 1, "card_id": "synthetic", "character_id": "synthetic", "role_type": 1, "vocal": 10000, "dance": 10000, "visual": 10000, "stamina": 10000, "max_stamina": 10000, "skills": []any{}}
	}
	req.Input, err = json.Marshal(map[string]any{"quest_id": "q", "cards": cards, "total_audience_amount": 1000, "card_audiences": []int{200, 200, 200, 200, 200}, "beat_rate_permille": 100})
	if err != nil {
		t.Fatal(err)
	}
	return req
}

func TestServiceDeterministicLiveAndIntegerEncoding(t *testing.T) {
	req := serviceFixture(t)
	data, err := json.Marshal(req)
	if err != nil {
		t.Fatal(err)
	}
	var previous []byte
	for i := 0; i < 2; i++ {
		response := httptest.NewRecorder()
		handler(response, httptest.NewRequest("POST", "/v1/live", bytes.NewReader(data)))
		if response.Code != 200 {
			t.Fatalf("status %d: %s", response.Code, response.Body.String())
		}
		var decoded struct {
			Version int `json:"version"`
			Result  struct {
				Score string   `json:"total_score"`
				Cards []string `json:"card_scores"`
			} `json:"result"`
		}
		if err := json.Unmarshal(response.Body.Bytes(), &decoded); err != nil {
			t.Fatal(err)
		}
		if decoded.Version != 1 || decoded.Result.Score == "" || len(decoded.Result.Cards) != 5 {
			t.Fatal("incomplete live result")
		}
		if i > 0 && !bytes.Equal(previous, response.Body.Bytes()) {
			t.Fatal("same input and seed produced a different report")
		}
		previous = append([]byte(nil), response.Body.Bytes()...)
	}
}

func TestServiceRejectsRecordedOutcomesAndInvalidEnvelope(t *testing.T) {
	for _, variant := range []string{"seed-overflow", "numeric-seed", "mode", "version", "cards", "decisions"} {
		t.Run(variant, func(t *testing.T) {
			req := serviceFixture(t)
			switch variant {
			case "seed-overflow":
				req.Seed = "9223372036854775808"
			case "mode":
				req.Mode = "other"
			case "version":
				req.Version = 2
			case "cards":
				req.Mode = "battle"
			case "decisions":
				var input map[string]any
				json.Unmarshal(req.Input, &input)
				input["decisions"] = map[string]any{"1": map[string]any{}}
				req.Input, _ = json.Marshal(input)
			}
			data, _ := json.Marshal(req)
			if variant == "numeric-seed" {
				data = bytes.Replace(data, []byte(`"seed":"9223372036854775807"`), []byte(`"seed":9223372036854775807`), 1)
			}
			response := httptest.NewRecorder()
			handler(response, httptest.NewRequest("POST", "/v1/live", bytes.NewReader(data)))
			if response.Code < 400 {
				t.Fatalf("invalid input accepted: %s", variant)
			}
		})
	}
	for _, data := range []string{"{", `{} {}`} {
		response := httptest.NewRecorder()
		handler(response, httptest.NewRequest("POST", "/v1/live", strings.NewReader(data)))
		if response.Code != 400 {
			t.Fatalf("malformed JSON returned %d", response.Code)
		}
	}
}

func TestServiceReadmeSoloExample(t *testing.T) {
	payload := `{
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
	}`
	response := httptest.NewRecorder()
	handler(response, httptest.NewRequest("POST", "/v1/live", strings.NewReader(payload)))
	if response.Code != 200 {
		t.Fatalf("README HTTP example failed: status=%d body=%s", response.Code, response.Body.String())
	}
	var decoded struct {
		Version int `json:"version"`
		Result  struct {
			TotalScore string `json:"total_score"`
			Cleared    bool   `json:"cleared"`
		} `json:"result"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &decoded); err != nil {
		t.Fatal(err)
	}
	if decoded.Version != 1 || !decoded.Result.Cleared || decoded.Result.TotalScore != "5018" {
		t.Fatalf("unexpected README HTTP example result: %+v", decoded)
	}
}

func TestServiceBattleAudience(t *testing.T) {
	master := serviceFixture(t).Master
	cards := make([]map[string]any, 10)
	for i := range cards {
		cards[i] = map[string]any{
			"card_index": i + 1, "card_id": "syn", "character_id": "syn-ch",
			"role_type": 1, "vocal": 10000, "dance": 10000, "visual": 10000,
			"stamina": 5000, "max_stamina": 5000, "skills": []any{},
		}
	}
	for _, tc := range []struct {
		name         string
		audience     int
		wantStatus   int
		wantAudience string
	}{
		{"negative", -1, 422, ""},
		{"zero uses capacity", 0, 200, "1000"},
		{"positive below capacity", 500, 200, "500"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			payload, err := json.Marshal(map[string]any{
				"version": 1, "mode": "battle", "seed": "7", "master": master,
				"input": map[string]any{
					"quest_id": "q", "cards": cards, "beat_rate_permille": 100,
					"total_audience_amount": tc.audience,
				},
			})
			if err != nil {
				t.Fatal(err)
			}
			response := httptest.NewRecorder()
			handler(response, httptest.NewRequest("POST", "/v1/live", bytes.NewReader(payload)))
			if response.Code != tc.wantStatus {
				t.Fatalf("status=%d, want %d; body=%s", response.Code, tc.wantStatus, response.Body.String())
			}
			if tc.wantStatus == 422 {
				if !strings.Contains(response.Body.String(), "negative total_audience_amount") {
					t.Fatalf("expected an audience validation error, got %s", response.Body.String())
				}
				return
			}
			var decoded struct {
				Version int `json:"version"`
				Result  struct {
					TotalAudience string `json:"total_audience_amount"`
				} `json:"result"`
			}
			if err := json.Unmarshal(response.Body.Bytes(), &decoded); err != nil {
				t.Fatal(err)
			}
			if decoded.Version != 1 || decoded.Result.TotalAudience != tc.wantAudience {
				t.Fatalf("got version %d and audience %q, want version 1 and audience %q",
					decoded.Version, decoded.Result.TotalAudience, tc.wantAudience)
			}
		})
	}
}
