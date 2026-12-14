package managed_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/discobox-ai/repostd/internal/managed"
	"github.com/discobox-ai/repostd/internal/repo"
)

func TestMergeLocalCarriesRepoBlocksIntoTheCanonicalFile(t *testing.T) {
	canonical := "a\n  # repostd:local enable\n  # repostd:end\nb\n  # repostd:local rules\n  # repostd:end\n"
	current := "old\n  # repostd:local enable\n    - gocritic\n  # repostd:end\n  # repostd:local gone\n    - x\n  # repostd:end\n"

	got := string(managed.MergeLocal([]byte(canonical), []byte(current)))
	want := "a\n  # repostd:local enable\n    - gocritic\n  # repostd:end\nb\n  # repostd:local rules\n  # repostd:end\n"
	if got != want {
		t.Errorf("MergeLocal =\n%s\nwant\n%s", got, want)
	}
}

func TestMergeLocalOfTheCanonicalFileIsTheCanonicalFile(t *testing.T) {
	canonical := "x\n# repostd:local a\n# repostd:end\n"
	if got := string(managed.MergeLocal([]byte(canonical), nil)); got != canonical {
		t.Errorf("MergeLocal = %q, want %q", got, canonical)
	}
	if blocks := managed.LocalBlocks([]byte(canonical)); strings.Join(mapKeys(blocks), ",") != "a" || blocks["a"] != "" {
		t.Errorf("LocalBlocks = %v, want one empty block a", blocks)
	}
}

func mapKeys(m map[string]string) []string {
	var out []string
	for k := range m {
		out = append(out, k)
	}
	return out
}

// A JavaScript config marks its local blocks with "//" comments, the same
// way a YAML one does with "#".
func TestMergeLocalReadsJavaScriptCommentMarkers(t *testing.T) {
	canonical := "export default [\n  // repostd:local config\n  // repostd:end\n]\n"
	current := "export default [\n  // repostd:local config\n  { rules: { eqeqeq: 'error' } },\n  // repostd:end\n]\n"
	got := string(managed.MergeLocal([]byte(canonical), []byte(current)))
	if got != current {
		t.Errorf("MergeLocal =\n%s\nwant\n%s", got, current)
	}
}

func TestSyncSkipsWaivedManagedFiles(t *testing.T) {
	dir := t.TempDir()
	custom := "# custom task action for macOS and Windows\n"
	actionPath := filepath.Join(dir, ".github", "actions", "task", "action.yml")
	if err := os.MkdirAll(filepath.Dir(actionPath), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(actionPath, []byte(custom), 0o600); err != nil {
		t.Fatal(err)
	}
	r := &repo.Repo{
		Root:  dir,
		Stack: repo.Go,
		Waivers: []repo.Waiver{
			{Rule: "managed.files", Path: ".github/actions/task/action.yml", Reason: "needs macOS and Windows support"},
		},
	}
	if _, err := managed.Sync(r); err != nil && !strings.Contains(err.Error(), "symlink") {
		t.Fatalf("Sync: %v", err)
	}
	got, err := os.ReadFile(actionPath)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != custom {
		t.Errorf("Sync overwrote waived file:\n%s", got)
	}
}
