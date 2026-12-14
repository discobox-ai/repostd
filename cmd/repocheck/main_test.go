package main

import (
	"bytes"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/discobox-ai/repostd/internal/canon"
	"github.com/discobox-ai/repostd/internal/managed"
	"github.com/discobox-ai/repostd/internal/repo"
)

func gitExec(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.CommandContext(t.Context(), "git", args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(),
		"GIT_AUTHOR_NAME=Test",
		"GIT_AUTHOR_EMAIL=test@example.com",
		"GIT_COMMITTER_NAME=Test",
		"GIT_COMMITTER_EMAIL=test@example.com",
	)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

func TestCheckLatestFlagAndCIDefault(t *testing.T) {
	// Set up a local git repository standing in for repostd's remote.
	remote := t.TempDir()
	gitExec(t, remote, "init", "-q", "-b", "main")
	if err := os.WriteFile(filepath.Join(remote, "README.md"), []byte("repostd\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	gitExec(t, remote, "add", "README.md")
	gitExec(t, remote, "commit", "-q", "-m", "v1")
	oldSHA := gitExec(t, remote, "rev-parse", "HEAD")

	if err := os.WriteFile(filepath.Join(remote, "README.md"), []byte("repostd v2\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	gitExec(t, remote, "add", "README.md")
	gitExec(t, remote, "commit", "-q", "-m", "v2")
	tipSHA := gitExec(t, remote, "rev-parse", "HEAD")

	origRemote := upstreamRemote
	upstreamRemote = remote
	t.Cleanup(func() { upstreamRemote = origRemote })

	// Set up a conforming downstream Go repo pinned to oldSHA.
	dir := t.TempDir()
	gitExec(t, dir, "init", "-q", "-b", "main")
	writeMod := func(sha string) {
		t.Helper()
		mod := `module github.com/discobox-ai/example

go 1.27.1

require github.com/discobox-ai/repostd v0.0.0-20261213220000-` + sha[:12] + `

tool (
	github.com/discobox-ai/repostd/cmd/repocheck
	github.com/discobox-ai/repostd/cmd/repovet
	github.com/discobox-ai/watchnbuild/cmd/watchnbuild
	github.com/go-task/task/v3/cmd/task
	github.com/golangci/golangci-lint/v2/cmd/golangci-lint
)
`
		if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte(mod), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	writeMod(oldSHA)
	if err := os.WriteFile(filepath.Join(dir, "flake.lock"), []byte("{}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(dir, "cmd", "example"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "cmd", "example", "main.go"), []byte("package main\n\nfunc main() {}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	r, err := repo.Load(t.Context(), dir)
	if err != nil {
		t.Fatal(err)
	}
	starter, err := canon.Starter(repo.Go, canon.Vars{Module: "github.com/discobox-ai/example", Name: "example", Year: 2026})
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range starter {
		if err := r.Write(f.Path, f.Data); err != nil {
			t.Fatal(err)
		}
	}
	r, err = repo.Load(t.Context(), dir)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := managed.Sync(r); err != nil {
		if strings.Contains(err.Error(), "symlink") {
			t.Skipf("symlinks unavailable: %v", err)
		}
		t.Fatal(err)
	}

	// Without CI, freshness check is off so the stale pin passes.
	t.Setenv("CI", "")
	var buf bytes.Buffer
	if err := run(t.Context(), []string{"-C", dir}, &buf); err != nil {
		t.Fatalf("local run failed unexpectedly: %v\n%s", err, buf.String())
	}

	// With CI=true, freshness check runs by default and fails on oldSHA.
	t.Setenv("CI", "true")
	buf.Reset()
	err = run(t.Context(), []string{"-C", dir}, &buf)
	if !errors.Is(err, errFindings) || !strings.Contains(buf.String(), "managed.repostd-latest") {
		t.Fatalf("CI run = (%v, %q), want errFindings with managed.repostd-latest", err, buf.String())
	}

	// After bumping go.mod to tipSHA, CI=true passes.
	writeMod(tipSHA)
	buf.Reset()
	if err := run(t.Context(), []string{"-C", dir}, &buf); err != nil {
		t.Fatalf("CI run at tip failed: %v\n%s", err, buf.String())
	}
}
