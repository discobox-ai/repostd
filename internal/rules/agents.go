package rules

import (
	"bytes"
	"fmt"
	"slices"
	"strings"

	"golang.org/x/mod/module"

	"github.com/discobox-ai/repostd/internal/managed"
	"github.com/discobox-ai/repostd/internal/repo"
)

var agentsRules = []Rule{
	{
		ID:      "agents.skills-symlink",
		Summary: ".claude/skills is a symlink to ../.agents/skills.",
		Check: func(r *repo.Repo) []Issue {
			const p = ".claude/skills"
			target, link := r.Readlink(p)
			switch {
			case !r.Exists(p):
				return []Issue{issue(p, "missing symlink to ../.agents/skills (run repocheck sync)")}
			case !link:
				return []Issue{issue(p, "real directory; move its skills to .agents/skills and symlink it")}
			case target != "../.agents/skills":
				return []Issue{issue(p, "points at %q, not ../.agents/skills", target)}
			}
			return nil
		},
	},
	{
		ID:      "agents.no-settings-local",
		Summary: ".claude/settings.local.json is not committed.",
		Check: func(r *repo.Repo) []Issue {
			var out []Issue
			for _, f := range r.Match("settings.local.json") {
				out = append(out, issue(f, "per-user settings are committed; untrack and ignore it"))
			}
			return out
		},
	},
}

var lintRules = []Rule{
	{
		ID:      "managed.files",
		Summary: "Managed files match repostd (.golangci.yml and oxfmt.config.ts outside their local blocks).",
		Check: func(r *repo.Repo) []Issue {
			want, err := managed.Expected(r)
			if err != nil {
				return []Issue{issue("", "computing managed files: %v", err)}
			}
			var out []Issue
			for _, f := range want {
				if f.Path == managed.ADRReadme {
					continue // adr.index reports it.
				}
				if dropped := managed.Dropped(r, f.Path); len(dropped) > 0 {
					out = append(out, issue(f.Path, "local blocks %s are no longer in the standard, and sync will not drop their lines; move them into a remaining local block", strings.Join(dropped, ", ")))
					continue
				}
				got, ok := r.Read(f.Path)
				switch {
				case !ok:
					out = append(out, issue(f.Path, "missing managed file (run repocheck sync)"))
				case !bytes.Equal(got, f.Data):
					out = append(out, issue(f.Path, "differs from repostd (run repocheck sync; change it upstream, not here)"))
				}
			}
			return out
		},
	},
	{
		ID:      "managed.repostd-latest",
		Summary: "In CI, the repo's pinned repostd version matches github.com/discobox-ai/repostd@main.",
		Check: func(r *repo.Repo) []Issue {
			if r.Upstream == nil {
				return nil
			}
			if r.Mod != nil && r.Mod.Module != nil && r.Mod.Module.Mod.Path == repo.RepostdModule {
				return nil
			}
			loc := "go.mod"
			if r.Stack == repo.Node {
				loc = ciWorkflow
			}
			if r.Upstream.Err != nil {
				return []Issue{issue(loc, "cannot check %s@main: %v", repo.RepostdModule, r.Upstream.Err)}
			}
			short := shortSHA(r.Upstream.Commit)
			if r.Stack == repo.Node {
				ver, ok := nodeRepocheckVersion(r)
				if !ok || ver == "main" {
					return nil
				}
				if versionMatchesUpstream(ver, r.Upstream, true) {
					return nil
				}
				return []Issue{issue(ciWorkflow, "repocheck version %q is behind repostd main (%s); update it to %s (or main) and run repocheck sync", ver, short, short)}
			}
			if r.Mod == nil {
				return nil
			}
			for _, req := range r.Mod.Require {
				if req.Mod.Path != repo.RepostdModule {
					continue
				}
				if versionMatchesUpstream(req.Mod.Version, r.Upstream, false) {
					return nil
				}
				return []Issue{issue("go.mod", "repostd %s is behind main (%s); run `env GOPROXY=direct go get %s@main && go mod tidy && go tool repocheck sync`", req.Mod.Version, short, repo.RepostdModule)}
			}
			return nil
		},
	},
}

func shortSHA(sha string) string {
	if len(sha) > 12 {
		return sha[:12]
	}
	return sha
}

func versionMatchesUpstream(v string, u *repo.UpstreamRef, allowCommit bool) bool {
	if module.IsPseudoVersion(v) {
		rev, err := module.PseudoVersionRev(v)
		return err == nil && len(rev) >= 7 && strings.HasPrefix(u.Commit, rev)
	}
	if slices.Contains(u.Tags, v) {
		return true
	}
	if allowCommit && isHexCommit(v) && strings.HasPrefix(u.Commit, strings.ToLower(v)) {
		return true
	}
	return false
}

func isHexCommit(s string) bool {
	if len(s) < 7 || len(s) > 40 {
		return false
	}
	for i := range len(s) {
		c := s[i]
		if (c < '0' || c > '9') && (c < 'a' || c > 'f') && (c < 'A' || c > 'F') {
			return false
		}
	}
	return true
}

func nodeRepocheckVersion(r *repo.Repo) (string, bool) {
	w, err := loadWorkflow(r, ciWorkflow)
	if err != nil {
		return "", false
	}
	j, ok := w.Jobs[RepocheckJob]
	if !ok {
		return "", false
	}
	for _, s := range j.Steps {
		if s.Uses != repocheckAction {
			continue
		}
		raw, ok := s.With["version"]
		if !ok || raw == nil {
			return "", false
		}
		v := strings.TrimSpace(fmt.Sprint(raw))
		if v == "" {
			return "", false
		}
		return v, true
	}
	return "", false
}
