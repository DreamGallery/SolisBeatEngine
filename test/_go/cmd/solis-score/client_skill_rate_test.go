package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"solis-live-scoring/engine"
)

func TestClientSkillRateCLI(t *testing.T) {
	dir := t.TempDir()
	input, output := filepath.Join(dir, "rate.json"), filepath.Join(dir, "estimate.json")
	raw := []byte(`{"mental":400,"mental_threshold":1000,"pressure_weight_permille":1000,"audience_amount":500,"capacity":1000}`)
	if err := os.WriteFile(input, raw, 0600); err != nil {
		t.Fatal(err)
	}
	var stdout, stderr bytes.Buffer
	args := []string{"client-skill-rate", "--input", input, "--output", output}
	if code := run(args, &stdout, &stderr); code != 0 {
		t.Fatalf("code %d: %s", code, &stderr)
	}
	data, err := os.ReadFile(output)
	if err != nil {
		t.Fatal(err)
	}
	var result struct {
		InputSHA string                         `json:"input_sha256"`
		Estimate engine.ClientSkillRateEstimate `json:"estimate"`
		Sources  map[string]string              `json:"model_source_sha256"`
	}
	if err := json.Unmarshal(data, &result); err != nil {
		t.Fatal(err)
	}
	if result.InputSHA != traceHash(raw) || result.Estimate.SkillSuccessRate != float32(.2) || result.Estimate.Scope != "client_pre_live_estimate" || result.Estimate.ServerEquivalenceVerified || result.Sources["engine/client_skill_rate.go"] != runtimeModelSourceHashes()["engine/client_skill_rate.go"] {
		t.Fatalf("unbound estimate: %+v", result)
	}
	info, _ := os.Stat(output)
	if info.Mode().Perm() != 0600 {
		t.Fatal("output permissions changed")
	}
	if run(args, &stdout, &stderr) == 0 {
		t.Fatal("existing estimate overwritten")
	}
	for _, bad := range []string{
		strings.Replace(string(raw), `"mental":400`, `"mental":400,"mental":400`, 1),
		strings.Replace(string(raw), `"mental":400`, `"mental":null`, 1),
		strings.Replace(string(raw), `"mental":400`, `"mental":400.0`, 1),
		strings.Replace(string(raw), `"mental":400`, `"mental":400,"target_score":123`, 1),
		strings.Replace(string(raw), `"mental_threshold":1000`, `"mental_threshold":0`, 1),
		strings.Replace(string(raw), `"audience_amount":500,`, ``, 1), string(raw) + `{}`,
	} {
		if err := os.WriteFile(input, []byte(bad), 0600); err != nil {
			t.Fatal(err)
		}
		stdout.Reset()
		stderr.Reset()
		if run([]string{"client-skill-rate", "--input", input}, &stdout, &stderr) == 0 || stdout.Len() != 0 {
			t.Fatal("invalid input emitted estimate", bad)
		}
	}
}

func TestScoreModelIdentityAndCLIManifestMatchSource(t *testing.T) {
	var stdout, stderr bytes.Buffer
	if code := run([]string{"score-model-identity"}, &stdout, &stderr); code != 0 {
		t.Fatalf("score-model-identity failed: code=%d stderr=%s", code, &stderr)
	}
	var out struct {
		SchemaVersion int               `json:"schema_version"`
		ModelVersion  string            `json:"score_model_version"`
		CoreSHA256    string            `json:"core_engine_sha256"`
		Sources       map[string]string `json:"score_model_source_sha256"`
	}
	if err := json.Unmarshal(stdout.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	if out.SchemaVersion != 1 || out.ModelVersion != engine.CoreModelVersion || out.CoreSHA256 != engine.CoreEngineTreeSHA256() {
		t.Fatalf("unexpected identity payload: %+v", out)
	}
	// Verify every non-manifest, non-test .go file in cmd/solis-score is accurately hashed
	// and that no //go:embed directive exists in cmd/solis-score/*.go.
	entries, err := os.ReadDir(".")
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		name := entry.Name()
		if entry.IsDir() || !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			continue
		}
		raw, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		if bytes.Contains(raw, []byte("//go:embed")) {
			t.Fatalf("cmd/solis-score/%s must not use //go:embed", name)
		}
		if name == "model_manifest.go" {
			continue
		}
		key := "cmd/solis-score/" + name
		if got := out.Sources[key]; got != traceHash(raw) {
			t.Fatalf("manifest mismatch for %s: got %q, want %q", key, got, traceHash(raw))
		}
	}
}
