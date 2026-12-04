package rules

import (
	"errors"
	"regexp"
	"strings"

	"go.yaml.in/yaml/v3"

	"github.com/discobox-ai/repostd/internal/repo"
)

// WatchTool is the watch-and-build loop a `dev` target runs.
const WatchTool = "github.com/discobox-ai/watchnbuild/cmd/watchnbuild"

// RepovetTool is the vet tool that runs the analyzers gopls reports and
// golangci-lint cannot run (ADR 26-12-04-503).
const RepovetTool = "github.com/discobox-ai/repostd/cmd/repovet"

// RequiredTools are the go.mod tool directives every repo has.
var RequiredTools = []string{
	"github.com/go-task/task/v3/cmd/task",
	"github.com/golangci/golangci-lint/v2/cmd/golangci-lint",
	"github.com/discobox-ai/repostd/cmd/repocheck",
	RepovetTool,
	WatchTool,
}

// RequiredTargets are the Taskfile targets every repo has.
var RequiredTargets = []string{"build", "dev", "test", "check", "fmt", "tidy", "generate", "verify", "ci"}

// wnbConfigRE matches a watchnbuild config name: .wnb.yaml, or .wnb.<name>.yaml
// for a second loop.
var wnbConfigRE = regexp.MustCompile(`\.wnb(?:\.[a-z0-9-]+)?\.yaml`)

// repocheckRunRE matches a Taskfile command running repocheck's checks.
var repocheckRunRE = regexp.MustCompile(`(?m)go tool repocheck(\s+check)?\s*$`)

// repovetRunRE matches a go vet command taking its vet tool from a var, and
// repovetSubstRE one substituting repovet's path in the command, which
// passes when `go tool -n repovet` fails: go vet then gets an empty
// -vettool, runs its defaults, and passes.
var (
	repovetRunRE   = regexp.MustCompile(`\bgo vet\b.*-vettool[= ]"?\{\{\s*\.(\w+)\s*\}\}`)
	repovetSubstRE = regexp.MustCompile(`\$\(\s*go tool -n repovet\s*\)`)
)

// flakeGoTools matches nixpkgs attributes for Go programs, which go.mod or a
// versioned `go run` pins instead.
var flakeGoTools = regexp.MustCompile(`\bpkgs\.(go-task|golangci-lint|actionlint|ogen|gopls)\b`)

var envRules = []Rule{
	{
		ID:      "env.flake",
		Stacks:  goOnly,
		Summary: "flake.nix and flake.lock exist.",
		Check: func(r *repo.Repo) []Issue {
			var out []Issue
			for _, f := range []string{"flake.nix", "flake.lock"} {
				if !r.Has(f) {
					out = append(out, issue(f, "missing %s; CI and dev get every non-Go tool from the flake", f))
				}
			}
			return out
		},
	},
	{
		ID:      "env.envrc",
		Stacks:  goOnly,
		Summary: ".envrc uses the flake.",
		Check: func(r *repo.Repo) []Issue {
			data, ok := r.Read(".envrc")
			if !ok {
				return []Issue{issue(".envrc", "missing .envrc with `use flake`")}
			}
			for l := range strings.Lines(string(data)) {
				if strings.TrimSpace(l) == "use flake" {
					return nil
				}
			}
			return []Issue{issue(".envrc", "no `use flake` line")}
		},
	},
	{
		ID:      "env.go-tools",
		Stacks:  goOnly,
		Summary: "go.mod pins task, golangci-lint, repocheck, repovet, and watchnbuild as tool directives.",
		Check: func(r *repo.Repo) []Issue {
			if r.Mod == nil {
				return []Issue{issue("go.mod", "missing go.mod")}
			}
			have := map[string]bool{}
			for _, t := range r.Mod.Tool {
				have[t.Path] = true
			}
			var out []Issue
			for _, t := range RequiredTools {
				if !have[t] {
					out = append(out, issue("go.mod", "missing tool directive %s (go get -tool %s)", t, t))
				}
			}
			return out
		},
	},
	{
		ID:      "env.flake-go-tools",
		Stacks:  goOnly,
		Summary: "The flake does not pin Go programs; go.mod or a versioned go run does.",
		Check: func(r *repo.Repo) []Issue {
			data, ok := r.Read("flake.nix")
			if !ok {
				return nil
			}
			var out []Issue
			for _, m := range flakeGoTools.FindAllStringSubmatch(string(data), -1) {
				// actionlint cannot be a go.mod tool: it does not compile against
				// the go.yaml.in/yaml/v4 golangci-lint requires (ADR 26-12-02-889).
				if m[1] == "actionlint" {
					out = append(out, issue("flake.nix", "pkgs.actionlint: drop it, and have check:actions run actionlint through a versioned `go run`, as the starter Taskfile does (`go tool repocheck show Taskfile.yml`)"))
					continue
				}
				out = append(out, issue("flake.nix", "pkgs.%s: Go programs are pinned by go.mod tool directives, not the flake", m[1]))
			}
			return out
		},
	},
	{
		ID:      "env.taskfile-targets",
		Stacks:  goOnly,
		Summary: "Taskfile.yml defines the standard targets and runs repocheck and repovet.",
		Check: func(r *repo.Repo) []Issue {
			tasks, raw, err := taskfile(r)
			if err != nil {
				return []Issue{issue("Taskfile.yml", "%v", err)}
			}
			var out []Issue
			for _, t := range RequiredTargets {
				if _, ok := tasks[t]; !ok {
					out = append(out, issue("Taskfile.yml", "missing target %q", t))
				}
			}
			if !strings.Contains(raw, "go tool repocheck sync") {
				out = append(out, issue("Taskfile.yml", "no target runs `go tool repocheck sync` (verify must)"))
			}
			if !repocheckRunRE.MatchString(raw) {
				out = append(out, issue("Taskfile.yml", "no target runs `go tool repocheck` (check must)"))
			}
			if !runsRepovet(tasks) {
				out = append(out, issue("Taskfile.yml", "no target runs go vet with repovet (check must): give that task the var `REPOVET: {sh: go tool -n repovet}` and run `go vet -vettool=\"{{.REPOVET}}\" ./...`"))
			}
			if repovetSubstRE.MatchString(raw) {
				out = append(out, issue("Taskfile.yml", "`$(go tool -n repovet)` in a command: when it fails go vet runs without repovet and passes; take the path from a task var with `sh: go tool -n repovet`"))
			}
			return out
		},
	},
	{
		ID:      "env.dev-watch",
		Stacks:  goOnly,
		Summary: "The dev target is watchnbuild against a .wnb.yaml, and no config is orphaned.",
		Check: func(r *repo.Repo) []Issue {
			tasks, raw, err := taskfile(r)
			if err != nil {
				return nil // env.taskfile-targets reports it.
			}
			if _, ok := tasks["dev"]; !ok {
				return nil // env.taskfile-targets reports it.
			}

			var out []Issue
			// A repo may have helper dev:* targets that do not watch, so this
			// asks only that the loop exists and is wired up.
			switch {
			case !strings.Contains(raw, "watchnbuild"):
				out = append(out, issue("Taskfile.yml", "no dev target runs watchnbuild; the dev loop is `go tool watchnbuild -config <file>`"))
			case !r.Has(".wnb.yaml"):
				out = append(out, issue(".wnb.yaml", "dev target without a .wnb.yaml"))
			}
			used := map[string]bool{}
			for _, c := range wnbConfigRE.FindAllString(raw, -1) {
				used[c] = true
				if !r.Has(c) {
					out = append(out, issue("Taskfile.yml", "a dev target uses %s, which does not exist", c))
				}
			}
			for _, c := range r.Match(".wnb*.yaml") {
				// .wnb.yaml is watchnbuild's default, so it needs no mention.
				if c != ".wnb.yaml" && !used[c] {
					out = append(out, issue(c, "no dev target uses this config"))
				}
			}
			return out
		},
	},
	{
		ID:      "env.test-race",
		Stacks:  goOnly,
		Summary: "The test target runs the race detector.",
		Check: func(r *repo.Repo) []Issue {
			tasks, raw, err := taskfile(r)
			if err != nil {
				return nil // env.taskfile-targets reports it.
			}
			node, ok := tasks["test"]
			if !ok {
				return nil
			}
			// Either inline, or through a variable (the starter's RACE, which
			// is empty on Windows, where the race detector needs cgo).
			body, _ := yaml.Marshal(&node)
			inline := strings.Contains(string(body), "-race")
			viaVar := strings.Contains(string(body), "{{.RACE}}") && strings.Contains(raw, "-race")
			if !inline && !viaVar {
				return []Issue{issue("Taskfile.yml", "the test target does not use -race")}
			}
			return nil
		},
	},
}

// taskfile parses Taskfile.yml and returns its tasks and raw text.
func taskfile(r *repo.Repo) (map[string]yaml.Node, string, error) {
	data, ok := r.Read("Taskfile.yml")
	if !ok {
		return nil, "", errMissingTaskfile
	}
	var tf struct {
		Tasks map[string]yaml.Node `yaml:"tasks"`
	}
	if err := yaml.Unmarshal(data, &tf); err != nil {
		return nil, "", err
	}
	return tf.Tasks, string(data), nil
}

var errMissingTaskfile = errors.New("missing Taskfile.yml")

// runsRepovet reports whether a task runs go vet with its vet tool from one
// of its own vars set by `sh: go tool -n repovet`, which fails the task when
// repovet does not build.
func runsRepovet(tasks map[string]yaml.Node) bool {
	for _, node := range tasks {
		var t struct {
			Vars map[string]yaml.Node `yaml:"vars"`
			Cmds []yaml.Node          `yaml:"cmds"`
		}
		if node.Decode(&t) != nil {
			continue
		}
		for _, c := range t.Cmds {
			cmd := c.Value
			if c.Kind == yaml.MappingNode {
				var m struct {
					Cmd string `yaml:"cmd"`
				}
				if c.Decode(&m) != nil {
					continue
				}
				cmd = m.Cmd
			}
			m := repovetRunRE.FindStringSubmatch(cmd)
			if m == nil {
				continue
			}
			v, ok := t.Vars[m[1]]
			if !ok {
				continue
			}
			var dyn struct {
				Sh string `yaml:"sh"`
			}
			if v.Kind == yaml.MappingNode && v.Decode(&dyn) == nil && strings.TrimSpace(dyn.Sh) == "go tool -n repovet" {
				return true
			}
		}
	}
	return false
}
