// solis-score exposes the offline Go scoring and simulation engine as a CLI.
package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"solis-live-scoring/engine"
)

var masterNames = []string{
	"Setting", "Card", "CardParameter", "CardRarity", "LiveAbility",
	"StaffLevel", "Accessory", "PhotoAbility", "PhotoAbilityTarget", "Character",
	"CompanyEnjoyCharacterLevel",
}

func main() { os.Exit(run(os.Args[1:], os.Stdout, os.Stderr)) }

func run(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 || args[0] == "help" || args[0] == "--help" || args[0] == "-h" {
		fmt.Fprintln(stdout, "Usage: solis-score <attributes|audience-candidates> --account User.Get.json --master-dir decoded --deck NUMBER [--live-type score|battle] [--output PATH]")
		fmt.Fprintln(stdout, "       solis-score client-skill-rate --input parameters.json [--output PATH]")
		fmt.Fprintln(stdout, "       solis-score solo-simulate --account User.Get.json --master-dir decoded --deck NUMBER --input solo.json [--music-supplement PATH] [--quest-critical-supplement PATH] [--output PATH]")
		fmt.Fprintln(stdout, "       solis-score solo-monte-carlo --account User.Get.json --master-dir decoded --deck NUMBER --input solo.json --count K [--seed-start S] [--music-supplement PATH] [--quest-critical-supplement PATH] [--output PATH]")
		fmt.Fprintln(stdout, "       solis-score battle-simulate --master-dir decoded --input battle.json [--account User.Get.json --deck NUMBER] [--music-supplement PATH] [--quest-critical-supplement PATH] [--output PATH]")
		fmt.Fprintln(stdout, "       solis-score battle-monte-carlo --master-dir decoded --input battle.json --count K [--seed-start S] [--account User.Get.json --deck NUMBER] [--music-supplement PATH] [--quest-critical-supplement PATH] [--output PATH]")
		fmt.Fprintln(stdout, "       solis-score score-model-identity")
		fmt.Fprintln(stdout, "Calculates opening attributes, audience candidates, client skill-rate previews, and Solo or Battle Live simulations offline.")
		return 0
	}
	switch args[0] {
	case "score-model-identity":
		if len(args) != 1 {
			fmt.Fprintln(stderr, "score-model-identity accepts no arguments")
			return 2
		}
		return writeRuntimeTrace(map[string]any{
			"schema_version":            1,
			"score_model_version":       engine.CoreModelVersion,
			"core_engine_sha256":        engine.CoreEngineTreeSHA256(),
			"score_model_source_sha256": runtimeModelSourceHashes(),
		}, "", stdout, stderr)
	case "client-skill-rate":
		return runClientSkillRate(args[1:], stdout, stderr)
	case "solo-simulate":
		return runSoloSimulate(args[1:], stdout, stderr)
	case "solo-monte-carlo":
		return runSoloMonteCarlo(args[1:], stdout, stderr)
	case "battle-simulate":
		return runBattleSimulate(args[1:], stdout, stderr)
	case "battle-monte-carlo":
		return runBattleMonteCarlo(args[1:], stdout, stderr)
	}
	command := args[0]
	if command != "attributes" && command != "audience-candidates" {
		fmt.Fprintln(stderr, "unknown command; use solis-score --help")
		return 2
	}
	flags := flag.NewFlagSet(command, flag.ContinueOnError)
	flags.SetOutput(stderr)
	accountPath := flags.String("account", "", "raw pre-Live User.Get JSON")
	masterDir := flags.String("master-dir", "", "directory of decoded master table JSON files")
	deck := flags.Int64("deck", 0, "deck number from User.Get")
	liveType := flags.String("live-type", "", "score or battle; required if a photo has a Live-type condition")
	outputPath := flags.String("output", "", "write a new private JSON file; default stdout")
	if err := flags.Parse(args[1:]); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	if flags.NArg() != 0 || *accountPath == "" || *masterDir == "" || *deck <= 0 {
		fmt.Fprintln(stderr, "--account, --master-dir and a positive --deck are required; positional arguments are not accepted")
		return 2
	}
	options := engine.BuildOptions{}
	switch *liveType {
	case "":
	case "score":
		options.LiveType = 1
	case "battle":
		options.LiveType = 2
	default:
		fmt.Fprintln(stderr, "--live-type must be score or battle")
		return 2
	}
	data, err := os.ReadFile(*accountPath)
	if err != nil {
		fmt.Fprintln(stderr, "cannot read account input:", err)
		return 1
	}
	account, err := engine.DecodeAccountSnapshot(data)
	if err != nil {
		return reportError(stderr, err)
	}
	master, err := readMaster(*masterDir)
	if err != nil {
		return reportError(stderr, err)
	}
	var value any
	if command == "attributes" {
		value, err = engine.BuildDeckAttributes(account, master, *deck, options)
	} else {
		value, err = engine.BuildAudienceCandidates(account, master, *deck)
	}
	if err != nil {
		return reportError(stderr, err)
	}
	encoded, err := json.MarshalIndent(struct {
		SchemaVersion int    `json:"schema_version"`
		Kind          string `json:"kind"`
		Result        any    `json:"result"`
	}{1, command, value}, "", "  ")
	if err != nil {
		fmt.Fprintln(stderr, "cannot encode result")
		return 1
	}
	encoded = append(encoded, '\n')
	if *outputPath == "" {
		_, err = stdout.Write(encoded)
	} else {
		err = writeNew(*outputPath, encoded)
	}
	if err != nil {
		fmt.Fprintln(stderr, "cannot write result:", err)
		return 1
	}
	return 0
}

func readMaster(dir string) (engine.MasterTables, error) {
	tables := make(map[string]json.RawMessage, len(masterNames))
	for _, name := range masterNames {
		data, err := os.ReadFile(filepath.Join(dir, name+".json"))
		if err != nil {
			return engine.MasterTables{}, fmt.Errorf("cannot read master %s: %w", name, err)
		}
		tables[name] = data
	}
	data, err := json.Marshal(tables)
	if err != nil {
		return engine.MasterTables{}, fmt.Errorf("master table is not valid JSON")
	}
	return engine.DecodeMasterTables(data)
}

func reportError(stderr io.Writer, err error) int {
	if engine.IsUnsupportedRule(err) {
		fmt.Fprintln(stderr, "unsupported rule:", err)
		return 3
	}
	fmt.Fprintln(stderr, "invalid input:", err)
	return 1
}

func writeNew(path string, data []byte) error {
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return err
	}
	if _, err = f.Write(data); err == nil {
		err = f.Sync()
	}
	closeErr := f.Close()
	if err == nil {
		err = closeErr
	}
	if err != nil {
		_ = os.Remove(path)
	}
	return err
}

func writeRuntimeTrace(value map[string]any, output string, stdout, stderr io.Writer) int {
	raw, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		fmt.Fprintln(stderr, "cannot encode JSON output")
		return 1
	}
	raw = append(raw, '\n')
	if output == "" {
		_, err = stdout.Write(raw)
	} else {
		err = writeNew(output, raw)
	}
	if err != nil {
		fmt.Fprintln(stderr, "cannot write JSON output:", err)
		return 1
	}
	return 0
}

func traceHash(raw []byte) string {
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
}

func requiredInitialObject(raw []byte, fields ...string) (map[string]json.RawMessage, error) {
	d := json.NewDecoder(bytes.NewReader(raw))
	token, err := d.Token()
	if err != nil || token != json.Delim('{') {
		return nil, fmt.Errorf("input must be a JSON object")
	}
	allowed := make(map[string]bool, len(fields))
	for _, name := range fields {
		allowed[name] = true
	}
	values := make(map[string]json.RawMessage, len(fields))
	for d.More() {
		token, err := d.Token()
		if err != nil {
			return nil, fmt.Errorf("invalid JSON object")
		}
		key, ok := token.(string)
		if !ok || !allowed[key] || values[key] != nil {
			return nil, fmt.Errorf("object contains an unknown or duplicate field")
		}
		var value json.RawMessage
		if err := d.Decode(&value); err != nil || bytes.Equal(bytes.TrimSpace(value), []byte("null")) {
			return nil, fmt.Errorf("fields must be explicit and non-null")
		}
		values[key] = value
	}
	if token, err := d.Token(); err != nil || token != json.Delim('}') {
		return nil, fmt.Errorf("invalid JSON object terminator")
	}
	if _, err := d.Token(); !errors.Is(err, io.EOF) {
		return nil, fmt.Errorf("input must contain one JSON value")
	}
	for _, name := range fields {
		if _, ok := values[name]; !ok {
			return nil, fmt.Errorf("object is missing required fields")
		}
	}
	return values, nil
}
