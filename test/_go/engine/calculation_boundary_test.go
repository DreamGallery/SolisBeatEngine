package engine

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"go/ast"
	"go/parser"
	"go/token"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"testing"
)

// Public core engine files must never embed raw Go source files, carry
// match-specific validation scope guards, or hardcode concrete game IDs.
func TestCalculationLayerHasNoSampleSelectorsOrEmbeds(t *testing.T) {
	paths, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	sort.Strings(paths)
	fs := token.NewFileSet()
	identity := regexp.MustCompile(`^(card-[a-z]|sk-[a-z]{2,}-|skl-[a-z]|qt-|chart-|char-[a-z]|music-[a-z])`)
	for _, path := range paths {
		if strings.HasSuffix(path, "_test.go") {
			continue
		}
		if strings.HasPrefix(path, "validation_") {
			t.Errorf("unexpected private validation file in public engine: %s", path)
		}
		raw, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if bytes.Contains(raw, []byte("//go:embed")) {
			t.Errorf("%s must not use //go:embed", path)
		}
		file, err := parser.ParseFile(fs, path, raw, 0)
		if err != nil {
			t.Fatal(err)
		}
		ast.Inspect(file, func(node ast.Node) bool {
			if lit, ok := node.(*ast.BasicLit); ok && lit.Kind == token.STRING {
				value, _ := strconv.Unquote(lit.Value)
				if identity.MatchString(value) {
					t.Errorf("%s: concrete source selector %q", fs.Position(lit.Pos()), value)
				}
			}
			return true
		})
	}
}

func TestCoreModelManifestMatchesSource(t *testing.T) {
	manifest := CoreModelSourceSHA256()
	paths, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	sort.Strings(paths)
	tree := sha256.New()
	seen := 0
	for _, path := range paths {
		if strings.HasSuffix(path, "_test.go") || path == "core_manifest.go" {
			continue
		}
		raw, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		sum := sha256.Sum256(raw)
		want := hex.EncodeToString(sum[:])
		key := "engine/" + path
		if got := manifest[key]; got != want {
			t.Fatalf("manifest SHA-256 mismatch for %s: got %q, want %q", key, got, want)
		}
		tree.Write([]byte(path))
		tree.Write([]byte{0})
		tree.Write(sum[:])
		seen++
	}
	if seen != len(manifest) {
		t.Fatalf("manifest entry count=%d differs from core engine file count=%d", len(manifest), seen)
	}
	if got, want := CoreEngineTreeSHA256(), hex.EncodeToString(tree.Sum(nil)); got != want {
		t.Fatalf("CoreEngineTreeSHA256 mismatch: got %q, want %q", got, want)
	}
}

func TestSharedDependentScoreMathSyntheticBoundaries(t *testing.T) {
	// Low-combo scaling: 1 + 2 * (1 - combo/limit)^2, clamped to nominal at combo >= limit.
	if got := lowComboEffectiveRate(0, 5000, lowComboScoreLimit); got != 15000 {
		t.Fatalf("lowCombo(0, 5000, 150) = %d, want 15000", got)
	}
	if got := lowComboEffectiveRate(75, 7200, lowComboScoreLimit); got != 10800 {
		t.Fatalf("lowCombo(75, 7200, 150) = %d, want 10800", got)
	}
	if got := lowComboEffectiveRate(150, 7200, lowComboScoreLimit); got != 7200 {
		t.Fatalf("lowCombo(150, 7200, 150) = %d, want 7200", got)
	}

	// Activation-count scaling: floor(nominal * (1 + prior * 97 / 1000)).
	// At nominal=5000, prior=5, IEEE-754 binary64 yields 7424.999999999999 -> 7424.
	if got := activationCountEffectiveRate(5000, 0); got != 5000 {
		t.Fatalf("activationCount(5000, 0) = %d, want 5000", got)
	}
	if got := activationCountEffectiveRate(5000, 5); got != 7424 {
		t.Fatalf("activationCount(5000, 5) = %d, want 7424", got)
	}
	if got := activationCountEffectiveRate(4000, 10); got != 7880 {
		t.Fatalf("activationCount(4000, 10) = %d, want 7880", got)
	}

	// Cumulative stamina scaling: floor(nominal * (1 + 11 * paid / 100000)).
	if got := cumulativeStaminaEffectiveRate(5000, 1000); got != 5550 {
		t.Fatalf("cumulativeStamina(5000, 1000) = %d, want 5550", got)
	}
	if got := cumulativeStaminaEffectiveRate(4000, 2500); got != 5100 {
		t.Fatalf("cumulativeStamina(4000, 2500) = %d, want 5100", got)
	}

	// Logarithmic paid-stamina scaling: clamped at <=900 and >=9000.
	if got := staminaScoreRate(6000, 900); got != 6000 {
		t.Fatalf("staminaScoreRate(6000, 900) = %d, want 6000", got)
	}
	if got := staminaScoreRate(6000, 9000); got != 12000 {
		t.Fatalf("staminaScoreRate(6000, 9000) = %d, want 12000", got)
	}
	wantMid := Integer(math.Floor(6000.0 * (1.0 + math.Log10(2700.0/900.0))))
	if got := staminaScoreRate(6000, 2700); got != wantMid {
		t.Fatalf("staminaScoreRate(6000, 2700) = %d, want %d", got, wantMid)
	}

	// Remaining stamina quadratic scaling: floor(nominal * (5*max^2 + 4*rem^2) / (5*max^2)).
	if got, err := remainingStaminaScoreRate(5000, 500, 1000); err != nil || got != 6000 {
		t.Fatalf("remainingStaminaScoreRate(5000, 500, 1000) = (%d, %v), want (6000, nil)", got, err)
	}
	if got, err := remainingStaminaScoreRate(5000, 1000, 1000); err != nil || got != 9000 {
		t.Fatalf("remainingStaminaScoreRate(5000, 1000, 1000) = (%d, %v), want (9000, nil)", got, err)
	}

	// Core fan quadratic scaling and success-rate linear scaling.
	if got := coreFanEffectiveRate(5000, 1, 4); got != 5562 {
		t.Fatalf("coreFanEffectiveRate(5000, 1, 4) = %d, want 5562", got)
	}
	if got := successRateEffectiveRate(5000, 1000); got != 7400 {
		t.Fatalf("successRateEffectiveRate(5000, 1000) = %d, want 7400", got)
	}
}
