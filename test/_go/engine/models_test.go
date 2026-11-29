package engine

import (
	"encoding/json"
	"testing"
)

func TestIntegerJSONNeverPassesThroughFloat64(t *testing.T) {
	for _, data := range []string{`9007199254740999`, `"9007199254740999"`} {
		var v Integer
		if err := json.Unmarshal([]byte(data), &v); err != nil {
			t.Fatal(err)
		}
		if v != 9007199254740999 {
			t.Fatal("int64 input was rounded")
		}
		encoded, err := json.Marshal(v)
		if err != nil {
			t.Fatal(err)
		}
		if string(encoded) != `"9007199254740999"` {
			t.Fatal("JSON output must preserve integer precision")
		}
	}
	for _, data := range []string{`1.0`, `1e3`, `"1.0"`, `"1e3"`, `true`, `null`, `""`, `"+1"`} {
		var v Integer
		if err := json.Unmarshal([]byte(data), &v); !IsInvalidInput(err) {
			t.Fatalf("%s must be invalid, got %v", data, err)
		}
	}
	var v Integer
	if err := json.Unmarshal([]byte(`"9223372036854775808"`), &v); !IsUnsupportedRule(err) {
		t.Fatalf("expected range error, got %v", err)
	}
}

func TestAccountDecoderAcceptsOnlyRawUserGetShape(t *testing.T) {
	for _, data := range []string{`null`, `{}`, `{"account_snapshot":{}}`, `{"effective_input":{"cards":[]}}`, `{"cards":[],"deckPositions":[],"characters":[],"staffs":[],"photos":[]} {}`} {
		if _, err := DecodeAccountSnapshot([]byte(data)); !IsInvalidInput(err) {
			t.Fatalf("wrong shape accepted, error %v", err)
		}
	}
	if _, err := DecodeAccountSnapshot([]byte(`{"cards":[],"deckPositions":[],"characters":[],"staffs":[],"photos":[]}`)); err != nil {
		t.Fatal(err)
	}
}

func TestMissingRawZeroIsDifferentFromExplicitZero(t *testing.T) {
	account, master, _ := syntheticDeck(t)
	card := account.Cards[0]
	card.Mental = 0
	master.Settings[0].CardDefaultMental = 0
	if _, err := BuildCardParameters(card, master, false); err != nil {
		t.Fatal(err)
	}
	data, err := json.Marshal(card)
	if err != nil {
		t.Fatal(err)
	}
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(data, &raw); err != nil {
		t.Fatal(err)
	}
	delete(raw, "mental")
	data, err = json.Marshal(raw)
	if err != nil {
		t.Fatal(err)
	}
	var omitted UserCard
	if err := json.Unmarshal(data, &omitted); err != nil {
		t.Fatal(err)
	}
	if _, err := BuildCardParameters(omitted, master, false); !IsInvalidInput(err) {
		t.Fatalf("missing mental silently became zero: %v", err)
	}
}
