package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"

	"solis-live-scoring/engine"
)

func runClientSkillRate(args []string, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("client-skill-rate", flag.ContinueOnError)
	flags.SetOutput(stderr)
	inputPath := flags.String("input", "", "Mental, threshold, pressure and allocated audience JSON")
	output := flags.String("output", "", "new private output JSON file; default stdout")
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	if flags.NArg() != 0 || *inputPath == "" {
		fmt.Fprintln(stderr, "--input is required; positional arguments are not accepted")
		return 2
	}
	raw, err := os.ReadFile(*inputPath)
	if err != nil {
		fmt.Fprintln(stderr, "cannot read client rate input:", err)
		return 1
	}
	fields, err := requiredInitialObject(raw, "mental", "mental_threshold", "pressure_weight_permille", "audience_amount", "capacity")
	if err != nil {
		fmt.Fprintln(stderr, "invalid client rate input:", err)
		return 1
	}
	var values [5]engine.Integer
	for i, name := range []string{"mental", "mental_threshold", "pressure_weight_permille", "audience_amount", "capacity"} {
		if err := json.Unmarshal(fields[name], &values[i]); err != nil {
			return reportError(stderr, err)
		}
	}
	estimate, err := engine.EstimateClientSkillRate(values[0], values[1], values[2], values[3], values[4])
	if err != nil {
		return reportError(stderr, err)
	}
	return writeRuntimeTrace(map[string]any{
		"schema_version": 1, "kind": "client-skill-rate", "input_sha256": traceHash(raw),
		"estimate":            estimate,
		"model_source_sha256": runtimeModelSourceHashes(),
	}, *output, stdout, stderr)
}
