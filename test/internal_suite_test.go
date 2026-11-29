package test

import (
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// Plain `go test ./...` must also run the package-private suites. The child
// explicitly names engine and CLI, so it cannot recursively invoke this test.
func TestInternalSuites(t *testing.T) {
	// The parent test cache cannot see files opened by a subprocess. Register
	// its sources and fixtures as parent inputs so editing a private test or
	// production file also invalidates `go test ./...`'s wrapper result.
	for _, directory := range []string{"../engine", "../cmd", "../data/supplements", "."} {
		err := filepath.WalkDir(directory, func(path string, entry fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if entry.IsDir() {
				if entry.Name() == "__pycache__" || entry.Name() != "." && strings.HasPrefix(entry.Name(), ".") {
					return filepath.SkipDir
				}
				return nil
			}
			_, err = os.ReadFile(path)
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	command := exec.Command("python3", "run.py", "go-internal")
	command.Env = append(os.Environ(), "GO_BINARY="+filepath.Join(runtime.GOROOT(), "bin", "go"))
	output, err := command.CombinedOutput()
	if err != nil {
		t.Fatalf("internal Go suites failed: %v\n%s", err, output)
	}
	t.Log(string(output))
}
