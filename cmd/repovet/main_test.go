package main_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// go vet with repovet as its vet tool fails on what an editor's gopls flags
// and the standard's .golangci.yml cannot catch.
func TestGoVetWithRepovetFailsWhereGoplsWarns(t *testing.T) {
	if testing.Short() {
		t.Skip("builds repovet and runs go vet")
	}
	// Windows runs a program only by its .exe name.
	name := "repovet"
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	tool := filepath.Join(t.TempDir(), name)
	build := exec.CommandContext(t.Context(), "go", "build", "-o", tool, ".")
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("go build: %v\n%s", err, out)
	}

	dir := t.TempDir()
	files := map[string]string{
		"go.mod": "module example.com/fixture\n\ngo 1.25\n",
		"fixture.go": `// Package fixture holds what gopls flags.
package fixture

import (
	"bufio"
	"fmt"
	"io"
)

// Label formats n.
func Label(n int) []byte {
	return []byte(fmt.Sprintf("n=%d", n))
}

// Lines counts the lines of r.
func Lines(r io.Reader) int {
	s := bufio.NewScanner(r)
	n := 0
	for s.Scan() {
		n++
	}
	return n
}
`,
	}
	for name, data := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(data), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	vet := exec.CommandContext(t.Context(), "go", "vet", "-vettool", tool, "./...")
	vet.Dir = dir
	out, err := vet.CombinedOutput()
	if err == nil {
		t.Errorf("go vet passed; want it to fail on the findings")
	}
	for _, want := range []string{
		"fixture.go:12:9: Replace []byte(fmt.Sprintf...) with fmt.Appendf",
		"fixture.go:17:7: bufio.Scanner \"s\" is used in Scan loop at line 19 without final check of s.Err()",
	} {
		if !strings.Contains(string(out), want) {
			t.Errorf("go vet did not report %q; output:\n%s", want, out)
		}
	}
}
