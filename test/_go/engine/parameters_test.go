package engine

import (
	"encoding/json"
	"os"
	"strconv"
	"testing"
)

// Expected values and errors are maintained independently by A1. These tests
// consume the same fixed vectors used to validate the research reference.
func TestIndependentParameterVectors(t *testing.T) {
	data, err := os.ReadFile("../test/acceptance/parameter_vectors.json")
	if err != nil {
		t.Fatal(err)
	}
	var fixture struct {
		Origin string `json:"origin"`
		Cases  []struct {
			ID            string   `json:"id"`
			Rule          string   `json:"rule"`
			Args          []string `json:"args"`
			Expected      string   `json:"expected"`
			ExpectedError string   `json:"expected_error"`
		} `json:"cases"`
	}
	if err := json.Unmarshal(data, &fixture); err != nil {
		t.Fatal(err)
	}
	if fixture.Origin != "synthetic" || len(fixture.Cases) != 19 {
		t.Fatal("unexpected independent vector fixture")
	}
	for _, c := range fixture.Cases {
		t.Run(c.ID, func(t *testing.T) {
			args := make([]int64, len(c.Args))
			for i, value := range c.Args {
				args[i], err = strconv.ParseInt(value, 10, 64)
				if err != nil {
					t.Fatal(err)
				}
			}
			var got int64
			var calcErr error
			switch c.Rule {
			case "P001":
				got, calcErr = ComputeCardParameter(args[0], args[1], args[2])
			case "P002":
				got, calcErr = ComputeDeckParameter(args[0], args[1], args[2], args[3])
			default:
				t.Fatal("unknown rule in fixture")
			}
			if c.ExpectedError != "" {
				matches := c.ExpectedError == "invalid" && IsInvalidInput(calcErr) ||
					c.ExpectedError == "unsupported" && IsUnsupportedRule(calcErr)
				if !matches {
					t.Fatalf("expected %s error, got %v", c.ExpectedError, calcErr)
				}
				return
			}
			if calcErr != nil {
				t.Fatal(calcErr)
			}
			if strconv.FormatInt(got, 10) != c.Expected {
				t.Fatalf("got %d, expected %s", got, c.Expected)
			}
		})
	}
}

func TestCardSourceInt32Domains(t *testing.T) {
	for _, args := range [][3]int64{{1, 1 << 31, 1000}, {1, 1000, 1 << 31}} {
		if _, err := ComputeCardParameter(args[0], args[1], args[2]); !IsInvalidInput(err) {
			t.Fatalf("expected source-domain InvalidInput, got %v", err)
		}
	}
}
