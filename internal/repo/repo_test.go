package repo_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/discobox-ai/repostd/internal/repo"
)

func gitCmd(t *testing.T, dir string, args ...string) string {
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

func TestResolveUpstreamReadsMainCommitAndTags(t *testing.T) {
	dir := t.TempDir()
	gitCmd(t, dir, "init", "-q", "-b", "main")
	if err := os.WriteFile(filepath.Join(dir, "a.txt"), []byte("one\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	gitCmd(t, dir, "add", "a.txt")
	gitCmd(t, dir, "commit", "-q", "-m", "first")
	gitCmd(t, dir, "tag", "v0.1.0")

	if err := os.WriteFile(filepath.Join(dir, "a.txt"), []byte("two\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	gitCmd(t, dir, "add", "a.txt")
	gitCmd(t, dir, "commit", "-q", "-m", "second")
	tip := gitCmd(t, dir, "rev-parse", "HEAD")
	gitCmd(t, dir, "tag", "v0.2.0")
	gitCmd(t, dir, "tag", "-a", "v0.2.0-ann", "-m", "annotated release")

	got := repo.ResolveUpstream(t.Context(), dir)
	if got.Err != nil {
		t.Fatalf("ResolveUpstream error: %v", got.Err)
	}
	if got.Commit != tip {
		t.Errorf("Commit = %q, want %q", got.Commit, tip)
	}
	wantTags := []string{"v0.2.0", "v0.2.0-ann"}
	if !slices.Equal(got.Tags, wantTags) {
		t.Errorf("Tags = %v, want %v", got.Tags, wantTags)
	}
}

func TestResolveUpstreamReportsMissingMainBranch(t *testing.T) {
	dir := t.TempDir()
	gitCmd(t, dir, "init", "-q", "-b", "other")
	if err := os.WriteFile(filepath.Join(dir, "a.txt"), []byte("one\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	gitCmd(t, dir, "add", "a.txt")
	gitCmd(t, dir, "commit", "-q", "-m", "first")

	got := repo.ResolveUpstream(t.Context(), dir)
	if got.Err == nil || !strings.Contains(got.Err.Error(), "refs/heads/main") {
		t.Errorf("Err = %v, want refs/heads/main not found", got.Err)
	}
}
