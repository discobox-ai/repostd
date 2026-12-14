package canon_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/discobox-ai/repostd/internal/canon"
	"github.com/discobox-ai/repostd/internal/repo"
)

type renovatePreset struct {
	CustomManagers []struct {
		CustomType          string   `json:"customType"`
		ManagerFilePatterns []string `json:"managerFilePatterns"`
		MatchStrings        []string `json:"matchStrings"`
		DepNameTemplate     string   `json:"depNameTemplate"`
		DatasourceTemplate  string   `json:"datasourceTemplate"`
	} `json:"customManagers"`
}

func loadRenovatePreset(t *testing.T) renovatePreset {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("..", "..", "default.json"))
	if err != nil {
		t.Fatal(err)
	}
	var p renovatePreset
	if err := json.Unmarshal(data, &p); err != nil {
		t.Fatal(err)
	}
	return p
}

// compileRenovateRegex translates JS-style (?<name>...) named capture groups
// to RE2's (?P<name>...) so the test checks both RE2 compatibility and matching.
func compileRenovateRegex(t *testing.T, pattern string) *regexp.Regexp {
	t.Helper()
	p := strings.TrimPrefix(pattern, "/")
	if len(p) < len(pattern) {
		p = strings.TrimSuffix(p, "/")
	}
	p = strings.ReplaceAll(p, "(?<", "(?P<")
	re, err := regexp.Compile(p)
	if err != nil {
		t.Fatalf("compile regex %q: %v", pattern, err)
	}
	return re
}

func TestRenovatePresetNeverMatchesManagedFiles(t *testing.T) {
	preset := loadRenovatePreset(t)
	for _, m := range preset.CustomManagers {
		for _, fp := range m.ManagerFilePatterns {
			re := compileRenovateRegex(t, fp)
			for _, stack := range []repo.Stack{repo.Go, repo.Node} {
				for _, f := range canon.Managed(stack) {
					if re.MatchString(f.Path) {
						t.Errorf("custom manager pattern %q matches managed file %q", fp, f.Path)
					}
				}
			}
		}
	}
}

func TestRenovatePresetTracksNodeRepocheckVersion(t *testing.T) {
	preset := loadRenovatePreset(t)

	for _, wantVersion := range []string{"v0.0.0-20261212025128-28a54eead00d", "v1.2.3"} {
		files, err := canon.Starter(repo.Node, canon.Vars{
			Module:           "demo",
			Name:             "demo",
			Year:             2026,
			RepocheckVersion: wantVersion,
		})
		if err != nil {
			t.Fatal(err)
		}
		var ciContent string
		for _, f := range files {
			if f.Path == ".github/workflows/ci.yml" {
				ciContent = string(f.Data)
				break
			}
		}
		if ciContent == "" {
			t.Fatal("node starter missing .github/workflows/ci.yml")
		}

		matched := false
		for _, m := range preset.CustomManagers {
			if m.DepNameTemplate != "github.com/discobox-ai/repostd" || m.DatasourceTemplate != "go" {
				continue
			}
			fileMatch := false
			for _, fp := range m.ManagerFilePatterns {
				if compileRenovateRegex(t, fp).MatchString(".github/workflows/ci.yml") {
					fileMatch = true
					break
				}
			}
			if !fileMatch {
				continue
			}
			for _, ms := range m.MatchStrings {
				re := compileRenovateRegex(t, ms)
				sub := re.FindStringSubmatch(ciContent)
				if sub == nil {
					continue
				}
				idx := re.SubexpIndex("currentValue")
				if idx < 0 {
					t.Fatalf("matchString %q lacks currentValue capture group", ms)
				}
				if got := sub[idx]; got != wantVersion {
					t.Fatalf("currentValue = %q, want %q", got, wantVersion)
				}
				matched = true
			}
		}
		if !matched {
			t.Errorf("no custom manager matched node ci.yml with version %q", wantVersion)
		}
	}
}
