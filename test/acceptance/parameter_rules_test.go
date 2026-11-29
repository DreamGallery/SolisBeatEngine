package acceptance

import (
	"encoding/json"
	"errors"
	"os"
	"strconv"
	"testing"

	"solis-live-scoring/engine"
)

// These fixed answers predate the Go implementation. They come from the
// documented arithmetic rules and an independent Decimal calculation, never
// from either candidate engine's output. They are not official Live evidence.
func TestIndependentParameterVectors(t *testing.T) {
	payload, err := os.ReadFile("parameter_vectors.json")
	if err != nil {
		t.Fatal(err)
	}
	var vectors struct {
		Format        string `json:"format"`
		FormatVersion int    `json:"format_version"`
		Origin        string `json:"origin"`
		Cases         []struct {
			ID            string   `json:"id"`
			Rule          string   `json:"rule"`
			Args          []string `json:"args"`
			Expected      *string  `json:"expected"`
			ExpectedError string   `json:"expected_error"`
		} `json:"cases"`
	}
	if err := json.Unmarshal(payload, &vectors); err != nil {
		t.Fatal(err)
	}
	if vectors.Format != "solis-parameter-rule-vectors" || vectors.FormatVersion != 1 || vectors.Origin != "synthetic" || len(vectors.Cases) == 0 {
		t.Fatal("invalid independent vector format or origin")
	}
	seen := make(map[string]bool)
	for _, vector := range vectors.Cases {
		if vector.ID == "" || seen[vector.ID] {
			t.Fatal("missing or duplicate vector ID")
		}
		seen[vector.ID] = true
		t.Run(vector.ID, func(t *testing.T) {
			if (vector.Expected == nil) == (vector.ExpectedError == "") {
				t.Fatal("vector must declare exactly one expected result or error")
			}
			args := make([]int64, len(vector.Args))
			for i, value := range vector.Args {
				parsed, err := strconv.ParseInt(value, 10, 64)
				if err != nil {
					t.Fatal(err)
				}
				args[i] = parsed
			}
			var got int64
			var err error
			switch vector.Rule {
			case "P001":
				if len(args) != 3 {
					t.Fatal("invalid P001 argument count")
				}
				got, err = engine.ComputeCardParameter(args[0], args[1], args[2])
			case "P002":
				if len(args) != 4 {
					t.Fatal("invalid P002 argument count")
				}
				got, err = engine.ComputeDeckParameter(args[0], args[1], args[2], args[3])
			default:
				t.Fatalf("unknown independent rule %q", vector.Rule)
			}
			switch vector.ExpectedError {
			case "":
				if err != nil {
					t.Fatalf("unexpected error: %v", err)
				}
				if strconv.FormatInt(got, 10) != *vector.Expected {
					t.Fatalf("got %d, want %s", got, *vector.Expected)
				}
			case "invalid":
				var target *engine.InvalidInput
				if !errors.As(err, &target) {
					t.Fatalf("want InvalidInput, got %T: %v", err, err)
				}
			case "unsupported":
				var target *engine.UnsupportedRule
				if !errors.As(err, &target) {
					t.Fatalf("want UnsupportedRule, got %T: %v", err, err)
				}
			default:
				t.Fatalf("unknown expected error %q", vector.ExpectedError)
			}
		})
	}
}
