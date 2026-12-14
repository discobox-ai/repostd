package rules_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
	"testing"

	"github.com/discobox-ai/repostd/internal/canon"
	"github.com/discobox-ai/repostd/internal/managed"
	"github.com/discobox-ai/repostd/internal/repo"
	"github.com/discobox-ai/repostd/internal/rules"
)

const goMod = `module github.com/discobox-ai/example

go 1.27.1

tool (
	github.com/discobox-ai/repostd/cmd/repocheck
	github.com/discobox-ai/repostd/cmd/repovet
	github.com/discobox-ai/watchnbuild/cmd/watchnbuild
	github.com/go-task/task/v3/cmd/task
	github.com/golangci/golangci-lint/v2/cmd/golangci-lint
)
`

// conforming returns a git repo that init has brought to the standard.
func conforming(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	git(t, dir, "init", "-q")
	write(t, dir, "go.mod", goMod)
	write(t, dir, "flake.lock", "{}\n")
	write(t, dir, "cmd/example/main.go", "package main\n\nfunc main() {}\n")

	r := load(t, dir)
	starter, err := canon.Starter(repo.Go, canon.Vars{Module: "github.com/discobox-ai/example", Name: "example", Year: 2026})
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range starter {
		if err := r.Write(f.Path, f.Data); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := managed.Sync(load(t, dir)); err != nil {
		if strings.Contains(err.Error(), "symlink") {
			t.Skipf("symlinks unavailable: %v", err)
		}
		t.Fatal(err)
	}
	return dir
}

func git(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.CommandContext(t.Context(), "git", args...)
	cmd.Dir = dir
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
}

func write(t *testing.T, dir, p, data string) {
	t.Helper()
	abs := filepath.Join(dir, filepath.FromSlash(p))
	if err := os.MkdirAll(filepath.Dir(abs), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(abs, []byte(data), 0o600); err != nil {
		t.Fatal(err)
	}
}

func load(t *testing.T, dir string) *repo.Repo {
	t.Helper()
	r, err := repo.Load(t.Context(), dir)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

// failing returns the IDs of rules with unwaived findings in dir.
func failing(t *testing.T, dir string) []string {
	t.Helper()
	seen := map[string]bool{}
	for _, f := range rules.Run(load(t, dir)) {
		if !f.Waived() && f.Severity == rules.Error {
			seen[f.Rule] = true
		}
	}
	var ids []string
	for id := range seen {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	return ids
}

func TestAnInitializedRepoConformsToTheStandard(t *testing.T) {
	dir := conforming(t)
	for _, f := range rules.Run(load(t, dir)) {
		t.Errorf("unexpected finding: %s", f)
	}
}

// env.taskfile-targets accepts repovet's build and go vet commands in
// either YAML form, quoted, and with or without a leading ./, and the build
// run first as a dep or a `task:` command.
func TestRepovetIsFoundInEitherYAMLForm(t *testing.T) {
	vet := "      - go vet -vettool=build/tools/{{.VET_BIN}} {{.PACKAGES}}\n"
	for name, edit := range map[string]func(string) string{
		"a cmd mapping": func(tf string) string {
			return strings.Replace(tf, vet, "      - cmd: go vet -vettool=build/tools/{{.VET_BIN}} {{.PACKAGES}}\n", 1)
		},
		"a quoted path with ./": func(tf string) string {
			return strings.Replace(tf, vet, "      - go vet -vettool=\"./build/tools/{{.VET_BIN}}\" {{.PACKAGES}}\n", 1)
		},
		"a dep as a mapping": func(tf string) string {
			return strings.Replace(tf, "    deps:\n      - build:vet-tool\n", "    deps:\n      - task: build:vet-tool\n", 1)
		},
		"a task command before go vet": func(tf string) string {
			return strings.Replace(tf, "    deps:\n      - build:vet-tool\n    cmds:\n", "    cmds:\n      - task: build:vet-tool\n", 1)
		},
	} {
		t.Run(name, func(t *testing.T) {
			dir := conforming(t)
			tf := starterWith(t, "Taskfile.yml", vet, vet)
			edited := edit(tf)
			if edited == tf {
				t.Fatal("the edit changed nothing")
			}
			write(t, dir, "Taskfile.yml", edited)
			if got := failing(t, dir); slices.Contains(got, "env.taskfile-targets") {
				t.Errorf("env.taskfile-targets reported; failing rules: %v", got)
			}
		})
	}
}

func TestEachViolationIsReportedByItsRule(t *testing.T) {
	adr := func(n, title, status, extra string) string {
		return "# " + n + " — " + title + "\n\n- **Status**: " + status + "\n- **Date**: 2026-09-22\n" + extra +
			"\n## Context\n\nc\n\n## Decision\n\nd\n\n## Alternatives rejected\n\na\n\n## Consequences\n\nc\n"
	}
	tests := []struct {
		name  string
		files map[string]string
		// remove lists paths to delete from the conforming repo.
		remove []string
		want   string
	}{
		{name: "a package directory at the root", files: map[string]string{"proxy/proxy.go": "package proxy\n"}, want: "layout.root-dirs"},
		{name: "a Go file at the root", files: map[string]string{"generate.go": "package example\n"}, want: "layout.root-go"},
		{name: "a go.work", files: map[string]string{"go.work": "go 1.27.1\n"}, want: "layout.go-work"},
		{name: "a Makefile", files: map[string]string{"Makefile": "all:\n"}, want: "layout.no-makefile"},
		{name: "a tools.go", files: map[string]string{"internal/tools/tools.go": "//go:build tools\n\npackage tools\n"}, want: "layout.no-tools-go"},
		{name: "a goreleaser config", files: map[string]string{".goreleaser.yaml": "version: 2\n"}, want: "layout.no-goreleaser"},
		{name: "a regular CLAUDE.md", remove: []string{"CLAUDE.md"}, files: map[string]string{"CLAUDE.md": "# hi\n"}, want: "docs.agents-symlink"},
		{name: "an AGENTS.md without its sections", files: map[string]string{"AGENTS.md": "# Repository Guidelines\n"}, want: "docs.agents-sections"},
		{name: "no SECURITY.md", remove: []string{"SECURITY.md"}, want: "docs.required-files"},
		{name: "a design doc in docs/", remove: []string{"DESIGN.md"}, files: map[string]string{"docs/design.md": "# design\n"}, want: "docs.required-files"},
		{name: "a non-Apache LICENSE", files: map[string]string{"LICENSE": "MIT License\n"}, want: "docs.license"},
		{name: "a REVIEW.md without a DESIGN.md", files: map[string]string{"internal/x/REVIEW.md": "- rule\n"}, want: "docs.review-design"},
		{name: "a 700-line DESIGN.md", files: map[string]string{"DESIGN.md": strings.Repeat("line\n", 700)}, want: "docs.design-length"},
		{name: "a plan document", files: map[string]string{"docs/tasks/plan.md": "- [ ] do it\n"}, want: "docs.no-plans"},
		{name: "a mermaid block with no diagram type", files: map[string]string{"docs/x.md": "```mermaid\nA --> B\n```\n"}, want: "docs.mermaid"},
		{name: "an ADR with a dated name", files: map[string]string{"docs/adr/2026-09-22-x.md": adr("0001", "X", "Accepted", "")}, want: "adr.format"},
		{name: "an ADR with an unknown status", files: map[string]string{"docs/adr/0001-x.md": adr("0001", "X", "Done", "")}, want: "adr.format"},
		{name: "an ADR missing Alternatives rejected", files: map[string]string{"docs/adr/0001-x.md": strings.Replace(adr("0001", "X", "Accepted", ""), "## Alternatives rejected", "## Alternatives", 1)}, want: "adr.format"},
		{name: "two ADRs with one number", files: map[string]string{"docs/adr/0001-x.md": adr("0001", "X", "Accepted", ""), "docs/adr/0001-y.md": adr("0001", "Y", "Accepted", "")}, want: "adr.unique"},
		{name: "a one-way supersede", files: map[string]string{"docs/adr/0001-x.md": adr("0001", "X", "Superseded by 0002", ""), "docs/adr/0002-y.md": adr("0002", "Y", "Accepted", "")}, want: "adr.supersede"},
		{name: "a supersede of a missing ADR", files: map[string]string{"docs/adr/0001-x.md": adr("0001", "X", "Superseded by 0009", "")}, want: "adr.supersede"},
		{name: "a stale ADR index", files: map[string]string{"docs/adr/0001-x.md": adr("0001", "X", "Accepted", "")}, want: "adr.index"},
		{name: "a real .claude/skills directory", remove: []string{".claude/skills"}, files: map[string]string{".claude/skills/x/SKILL.md": "x\n"}, want: "agents.skills-symlink"},
		{name: "committed per-user settings", files: map[string]string{".claude/settings.local.json": "{}\n"}, want: "agents.no-settings-local"},
		{name: "no flake.lock", remove: []string{"flake.lock"}, want: "env.flake"},
		{name: "an .envrc without the flake", files: map[string]string{".envrc": "dotenv\n"}, want: "env.envrc"},
		{name: "no repocheck tool directive", files: map[string]string{"go.mod": strings.Replace(goMod, "\tgithub.com/discobox-ai/repostd/cmd/repocheck\n", "", 1)}, want: "env.go-tools"},
		{name: "golangci-lint in the flake", files: map[string]string{"flake.nix": "{ packages = [ pkgs.golangci-lint ]; }\n"}, want: "env.flake-go-tools"},
		{name: "actionlint in the flake", files: map[string]string{"flake.nix": "{ packages = [ pkgs.actionlint ]; }\n"}, want: "env.flake-go-tools"},
		{name: "a Taskfile without ci", files: map[string]string{"Taskfile.yml": "version: \"3\"\ntasks:\n  build: {cmds: [go build]}\n"}, want: "env.taskfile-targets"},
		{name: "tests without -race", files: map[string]string{"Taskfile.yml": starterWith(t, "Taskfile.yml", "{{.RACE}} ", "")}, want: "env.test-race"},
		{name: "a hand-edited golangci config", files: map[string]string{".golangci.yml": "version: \"2\"\n"}, want: "managed.files"},
		{name: "a golangci local block the standard dropped", files: map[string]string{".golangci.yml": golangciWith(t, "# repostd:local gone\n    - gocritic\n# repostd:end\n")}, want: "managed.files"},
		{name: "testify in go.mod", files: map[string]string{"go.mod": goMod + "\nrequire github.com/stretchr/testify v1.10.0\n"}, want: "tests.no-testify"},
		{name: "an integration build tag", files: map[string]string{"internal/x/x_test.go": "//go:build integration\n\npackage x\n"}, want: "tests.no-integration-tags"},
		{name: "a test env var no test reads", files: map[string]string{"Taskfile.yml": starterWith(t, "Taskfile.yml", "  test:\n", "  test:e2e:\n    env: {EXAMPLE_E2E: \"1\"}\n    cmds: [go test ./...]\n\n  test:\n")}, want: "tests.env-read"},
		{name: "a test env var that only appears as data", files: map[string]string{
			"Taskfile.yml":         starterWith(t, "Taskfile.yml", "  test:\n", "  test:e2e:\n    cmds: [EXAMPLE_E2E=1 go test ./...]\n\n  test:\n"),
			"internal/x/x_test.go": "package x\n\nvar env = map[string]string{\"EXAMPLE_E2E\": \"true\"}\n",
		}, want: "tests.env-read"},
		{name: "a GitHub-hosted runner in matrix.include", files: map[string]string{".github/workflows/build.yml": "on: push\npermissions:\n  contents: read\njobs:\n  build:\n    strategy:\n      matrix:\n        include:\n          - runs-on: depot-ubuntu-24.04-4\n          - runs-on: macos-15\n    runs-on: ${{ matrix.runs-on }}\n    steps:\n      - run: go tool task build\n"}, want: "ci.runners"},
		{name: "no dev target", files: map[string]string{"Taskfile.yml": starterWith(t, "Taskfile.yml", "  dev:\n", "  watch:\n")}, want: "env.taskfile-targets"},
		{name: "a dev target without watchnbuild", files: map[string]string{"Taskfile.yml": starterWith(t, "Taskfile.yml", "go tool watchnbuild -config .wnb.yaml", "go run ./cmd/example")}, want: "env.dev-watch"},
		{name: "a dev target without a .wnb.yaml", remove: []string{".wnb.yaml"}, want: "env.dev-watch"},
		{name: "an orphaned watchnbuild config", files: map[string]string{".wnb.cli.yaml": "build:\n  command: go build ./...\n"}, want: "env.dev-watch"},
		{name: "a dev target using a config that does not exist", files: map[string]string{
			"Taskfile.yml": starterWith(t, "Taskfile.yml", "  test:\n", "  dev:cli:\n    cmds: [go tool watchnbuild -config .wnb.cli.yaml]\n\n  test:\n"),
		}, want: "env.dev-watch"},
		{name: "repovet not pinned", files: map[string]string{"go.mod": strings.Replace(goMod, "\tgithub.com/discobox-ai/repostd/cmd/repovet\n", "", 1)}, want: "env.go-tools"},
		{name: "a check that does not run repovet", files: map[string]string{"Taskfile.yml": starterWith(t, "Taskfile.yml", "go vet -vettool=build/tools/{{.VET_BIN}} {{.PACKAGES}}", "go vet {{.PACKAGES}}")}, want: "env.taskfile-targets"},
		{name: "a vet tool built from something else", files: map[string]string{"Taskfile.yml": starterWith(t, "Taskfile.yml", "github.com/discobox-ai/repostd/cmd/repovet", "example.com/othervet")}, want: "env.taskfile-targets"},
		{name: "a vet tool run from a path nothing builds", files: map[string]string{"Taskfile.yml": starterWith(t, "Taskfile.yml", "go vet -vettool=build/tools/{{.VET_BIN}}", "go vet -vettool=bin/{{.VET_BIN}}")}, want: "env.taskfile-targets"},
		{name: "a vet task that does not build repovet first", files: map[string]string{"Taskfile.yml": starterWith(t, "Taskfile.yml", "    deps:\n      - build:vet-tool\n    cmds:\n      - go vet", "    cmds:\n      - go vet")}, want: "env.taskfile-targets"},
		{name: "repovet built after go vet runs", files: map[string]string{"Taskfile.yml": starterWith(t, "Taskfile.yml", "    deps:\n      - build:vet-tool\n    cmds:\n      - go vet -vettool=build/tools/{{.VET_BIN}} {{.PACKAGES}}\n", "    cmds:\n      - go vet -vettool=build/tools/{{.VET_BIN}} {{.PACKAGES}}\n      - task: build:vet-tool\n")}, want: "env.taskfile-targets"},
		{name: "repovet's path from go tool -n", files: map[string]string{"Taskfile.yml": starterWith(t, "Taskfile.yml", "  test:\n", "  vet:\n    vars:\n      REPOVET:\n        sh: go tool -n repovet\n    cmds:\n      - go vet -vettool=\"{{.REPOVET}}\" ./...\n\n  test:\n")}, want: "env.taskfile-targets"},
		{name: "watchnbuild not pinned", files: map[string]string{"go.mod": strings.Replace(goMod, "\tgithub.com/discobox-ai/watchnbuild/cmd/watchnbuild\n", "", 1)}, want: "env.go-tools"},
		{name: "a server taking a config flag", files: map[string]string{
			"cmd/example-server/main.go": "package main\n\nimport \"flag\"\n\nfunc main() {\n\tflag.String(\"listen\", \":8080\", \"address\")\n}\n",
			"config.schema.json":         "{}\n",
			"server.example.yaml":        "# example\n",
		}, want: "config.no-flags"},
		{name: "a server without a generated schema", files: map[string]string{
			"cmd/example-server/main.go": "package main\n\nfunc main() {}\n",
		}, want: "config.schema"},
		{name: "a hook running a tool directly", files: map[string]string{".discobox/hooks/50-x.sh": "#!/bin/bash\n#---\n# name: X\n# type: file\n# pattern: \"**/*.go\"\n#---\n\ngo test ./...\n"}, want: "discobox.hooks"},
		{name: "a hook without frontmatter", files: map[string]string{".discobox/hooks/50-x.sh": "#!/bin/bash\n\ngo tool task test\n"}, want: "discobox.hooks"},
		{name: "no hooks at all", remove: []string{".discobox/hooks"}, want: "discobox.hooks"},
		{name: "a dev target with no service", remove: []string{".discobox/services"}, want: "discobox.dev-service"},
		{name: "a service without frontmatter", files: map[string]string{".discobox/services/10-api.sh": "#!/bin/bash\n\nexec go tool task dev\n"}, want: "discobox.services"},
		{name: "a job on a GitHub-hosted runner", files: map[string]string{".github/workflows/ci.yml": starterWith(t, ".github/workflows/ci.yml", "depot-ubuntu-24.04-4", "ubuntu-latest")}, want: "ci.runners"},
		{name: "setup-go on Linux", files: map[string]string{".github/workflows/ci.yml": starterWith(t, ".github/workflows/ci.yml", "depot-windows-2025-4", "depot-ubuntu-24.04-4")}, want: "ci.no-setup"},
		{name: "actions/cache in a workflow", files: map[string]string{".github/workflows/ci.yml": starterWith(t, ".github/workflows/ci.yml", "      - run: go tool task test\n", "      - uses: actions/cache@55cc8345863c7cc4c66a329aec7e433d2d1c52a9 # v6.1.0\n        with:\n          path: ~/.cache/go-build\n          key: go\n      - run: go tool task test\n")}, want: "ci.no-actions-cache"},
		{name: "actions/cache/restore in a local action", files: map[string]string{".github/actions/restore/action.yml": "name: Restore\nruns:\n  using: composite\n  steps:\n    - uses: actions/cache/restore@55cc8345863c7cc4c66a329aec7e433d2d1c52a9 # v6.1.0\n      with:\n        path: ~/go/pkg/mod\n        key: go\n"}, want: "ci.no-actions-cache"},
		{name: "setup-go with its cache on", files: map[string]string{".github/workflows/ci.yml": starterWith(t, ".github/workflows/ci.yml", "          cache: false\n", "")}, want: "ci.no-actions-cache"},
		{name: "actions/cache in mixed case", files: map[string]string{".github/workflows/ci.yml": starterWith(t, ".github/workflows/ci.yml", "      - run: go tool task test\n", "      - uses: Actions/Cache@55cc8345863c7cc4c66a329aec7e433d2d1c52a9 # v6.1.0\n        with:\n          path: ~/.cache/go-build\n          key: go\n      - run: go tool task test\n")}, want: "ci.no-actions-cache"},
		{name: "a local action that does not parse", files: map[string]string{".github/actions/broken/action.yml": "runs:\n  steps: [\n"}, want: "ci.no-actions-cache"},
		{name: "a job setting GOCACHEPROG", files: map[string]string{".github/workflows/ci.yml": starterWith(t, ".github/workflows/ci.yml", "    timeout-minutes: 30\n", "    timeout-minutes: 30\n    env:\n      GOCACHEPROG: depot gocache\n")}, want: "ci.shared-cache"},
		{name: "a workflow clearing GOLANGCI_LINT_CACHEPROG itself", files: map[string]string{".github/workflows/ci.yml": starterWith(t, ".github/workflows/ci.yml", "permissions:\n", "env:\n  GOLANGCI_LINT_CACHEPROG: \"\"\npermissions:\n")}, want: "ci.shared-cache"},
		{name: "a local action step setting GOCACHEPROG", files: map[string]string{".github/actions/build/action.yml": "name: Build\nruns:\n  using: composite\n  steps:\n    - shell: bash\n      run: nix develop -c go tool task build\n      env:\n        GOCACHEPROG: depot gocache\n"}, want: "ci.shared-cache"},
		{name: "a release run without the task action", files: map[string]string{".github/workflows/release.yml": "on:\n  push:\n    tags: [\"v*\"]\npermissions:\n  contents: read\njobs:\n  release:\n    runs-on: depot-ubuntu-24.04-4\n    steps:\n      - run: nix develop -c go tool task release:build\n"}, want: "ci.shared-cache"},
		{name: "a run step before the task action", files: map[string]string{".github/workflows/ci.yml": starterWith(t, ".github/workflows/ci.yml", "      - uses: ./.github/actions/task\n        with:\n          target: verify\n", "      - run: nix develop -c go tool task generate\n      - uses: ./.github/actions/task\n        with:\n          target: verify\n")}, want: "ci.shared-cache"},
		{name: "a job env from an expression", files: map[string]string{".github/workflows/ci.yml": starterWith(t, ".github/workflows/ci.yml", "    timeout-minutes: 30\n", "    timeout-minutes: 30\n    env: ${{ fromJSON(vars.CI_ENV) }}\n")}, want: "ci.shared-cache"},
		{name: "a local action before the task action", files: map[string]string{".github/workflows/ci.yml": starterWith(t, ".github/workflows/ci.yml", "      - uses: ./.github/actions/task\n        with:\n          target: verify\n", "      - uses: ./.github/actions/build\n      - uses: ./.github/actions/task\n        with:\n          target: verify\n")}, want: "ci.shared-cache"},
		{name: "a third-party action with no task action", files: map[string]string{".github/workflows/lint.yml": "on: pull_request\npermissions:\n  contents: read\njobs:\n  lint:\n    runs-on: depot-ubuntu-24.04-4\n    steps:\n      - uses: actions/checkout@3d3c42e5aac5ba805825da76410c181273ba90b1 # v7.0.1\n        with:\n          persist-credentials: false\n      - uses: golangci/golangci-lint-action@1e7e51e771db61008b38414a730f564565cf7c20 # v9.2.0\n"}, want: "ci.shared-cache"},
		{name: "a run step after a conditional task action", files: map[string]string{".github/workflows/ci.yml": starterWith(t, ".github/workflows/ci.yml", "      - uses: ./.github/actions/task\n        with:\n          target: verify\n", "      - if: github.event_name == 'pull_request'\n        uses: ./.github/actions/task\n        with:\n          target: verify\n      - run: nix develop -c go tool task generate\n")}, want: "ci.shared-cache"},
		{name: "build logic in a workflow", files: map[string]string{".github/workflows/ci.yml": starterWith(t, ".github/workflows/ci.yml", "run: go tool task test", "run: go test ./...")}, want: "ci.run-steps"},
		{name: "an action pinned by tag", files: map[string]string{".github/workflows/ci.yml": strings.ReplaceAll(starterWith(t, ".github/workflows/ci.yml", "", ""), "actions/checkout@3d3c42e5aac5ba805825da76410c181273ba90b1 # v7.0.1", "actions/checkout@v7")}, want: "ci.pinned"},
		{name: "write permissions at the top level", files: map[string]string{".github/workflows/ci.yml": starterWith(t, ".github/workflows/ci.yml", "contents: read", "contents: write")}, want: "ci.permissions"},
		{name: "persisted checkout credentials", files: map[string]string{".github/workflows/ci.yml": strings.ReplaceAll(starterWith(t, ".github/workflows/ci.yml", "", ""), "persist-credentials: false", "persist-credentials: true")}, want: "ci.checkout-credentials"},
		{name: "a missing ci job", files: map[string]string{".github/workflows/ci.yml": starterWith(t, ".github/workflows/ci.yml", "target: verify", "target: fmt")}, want: "ci.workflow"},
		{name: "a release running a non-release target", files: map[string]string{".github/workflows/release.yml": "on:\n  push:\n    tags: [\"v*\"]\npermissions:\n  contents: read\njobs:\n  release:\n    runs-on: depot-ubuntu-24.04-4\n    steps:\n      - run: go tool task build\n"}, want: "ci.release"},
		{name: "a renovate config without the preset", files: map[string]string{"renovate.json": "{\"extends\": [\"config:recommended\"]}\n"}, want: "ci.renovate"},
		{name: "CRLF line endings", files: map[string]string{".gitattributes": "* text=auto\n"}, want: "git.attributes"},
		{name: "an unignored build directory", files: map[string]string{".gitignore": ".direnv/\n.env\nresult\n"}, want: "git.ignore"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := conforming(t)
			for _, p := range tt.remove {
				if err := os.RemoveAll(filepath.Join(dir, filepath.FromSlash(p))); err != nil {
					t.Fatal(err)
				}
			}
			for p, data := range tt.files {
				write(t, dir, p, data)
			}
			if got := failing(t, dir); !slices.Contains(got, tt.want) {
				t.Errorf("failing rules = %v, want %s among them", got, tt.want)
			}
		})
	}
}

// starterWith returns the starter file p with the first old replaced by new.
func starterWith(t *testing.T, p, old, replacement string) string {
	t.Helper()
	files, err := canon.Starter(repo.Go, canon.Vars{Module: "github.com/discobox-ai/example", Name: "example", Year: 2026})
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range files {
		if f.Path == p {
			s := string(f.Data)
			if old != "" && !strings.Contains(s, old) {
				t.Fatalf("starter %s has no %q", p, old)
			}
			return strings.Replace(s, old, replacement, 1)
		}
	}
	t.Fatalf("no starter file %s", p)
	return ""
}

func TestSyncKeepsAGolangciBlockTheStandardDropped(t *testing.T) {
	dir := conforming(t)
	edited := golangciWith(t, "# repostd:local gone\n    - gocritic\n# repostd:end\n")
	write(t, dir, ".golangci.yml", edited)

	_, err := managed.Sync(load(t, dir))
	if err == nil || !strings.Contains(err.Error(), "gone") {
		t.Errorf("Sync error = %v, want one naming block gone", err)
	}
	if got, _ := load(t, dir).Read(".golangci.yml"); string(got) != edited {
		t.Errorf("Sync rewrote .golangci.yml and dropped the block:\n%s", got)
	}
}

// golangciWith returns the managed .golangci.yml with extra appended.
func golangciWith(t *testing.T, extra string) string {
	t.Helper()
	f, ok := canon.ManagedFile(repo.Go, ".golangci.yml")
	if !ok {
		t.Fatal("no managed .golangci.yml")
	}
	return string(f.Data) + extra
}

func TestAWaiverSilencesOnlyItsRuleAndPath(t *testing.T) {
	dir := conforming(t)
	write(t, dir, "proxy/proxy.go", "package proxy\n")
	write(t, dir, "api/api.go", "package api\n")
	write(t, dir, repo.WaiverFile, "waivers:\n  - rule: layout.root-dirs\n    path: proxy\n    reason: migrating later\n")

	var unwaived []string
	for _, f := range rules.Run(load(t, dir)) {
		if !f.Waived() {
			unwaived = append(unwaived, f.Path)
		}
	}
	if !slices.Equal(unwaived, []string{"api"}) {
		t.Errorf("unwaived finding paths = %v, want [api]", unwaived)
	}
}

func TestAWaiverWithoutAReasonIsRejected(t *testing.T) {
	dir := conforming(t)
	write(t, dir, repo.WaiverFile, "waivers:\n  - rule: layout.go-work\n")
	if _, err := repo.Load(t.Context(), dir); err == nil {
		t.Error("Load accepted a waiver without a reason")
	}
}

var citedRE = regexp.MustCompile("`((?:layout|docs|adr|agents|env|config|discobox|managed|tests|ci|git)\\.[a-z-]+)`")

func TestTheSkillCitesExactlyTheRulesThatExist(t *testing.T) {
	skill, ok := canon.ManagedFile(repo.Go, ".agents/skills/repostd/SKILL.md")
	if !ok {
		t.Fatal("no managed skill")
	}
	cited := map[string]bool{}
	for _, m := range citedRE.FindAllStringSubmatch(string(skill.Data), -1) {
		cited[m[1]] = true
	}
	exist := map[string]bool{}
	for _, r := range rules.All() {
		exist[r.ID] = true
		if !cited[r.ID] {
			t.Errorf("rule %s is not cited in the skill", r.ID)
		}
	}
	for id := range cited {
		if !exist[id] {
			t.Errorf("the skill cites %s, which is not a rule", id)
		}
	}
}

func TestAnEnvVarReadThroughAConstantCounts(t *testing.T) {
	dir := conforming(t)
	write(t, dir, "Taskfile.yml", starterWith(t, "Taskfile.yml", "  test:\n", "  test:e2e:\n    cmds: [EXAMPLE_E2E=1 go test ./...]\n\n  test:\n"))
	write(t, dir, "internal/x/x_e2e_test.go", "package x\n\nconst e2eEnv = \"EXAMPLE_E2E\"\n")
	if got := failing(t, dir); slices.Contains(got, "tests.env-read") {
		t.Errorf("failing rules = %v; a const-declared env var is a read", got)
	}
}

func TestLoadFromASubdirectoryChecksTheWholeRepo(t *testing.T) {
	dir := conforming(t)
	r, err := repo.Load(t.Context(), filepath.Join(dir, "cmd", "example"))
	if err != nil {
		t.Fatal(err)
	}
	if !r.Has("AGENTS.md") {
		t.Errorf("Files = %v, want paths relative to the repo root", r.Files)
	}
}

func TestLoadOutsideAGitRepositoryFailsClearly(t *testing.T) {
	_, err := repo.Load(t.Context(), t.TempDir())
	if err == nil || !strings.Contains(err.Error(), "not inside a git repository") {
		t.Errorf("err = %v, want \"not inside a git repository\"", err)
	}
}

func TestAServerConfiguredByFileAndEnvPasses(t *testing.T) {
	dir := conforming(t)
	write(t, dir, "cmd/example-server/main.go", "package main\n\nimport \"flag\"\n\nfunc main() {\n\tflag.String(\"config\", \"\", \"config file\")\n\tflag.Bool(\"check-config\", false, \"validate and exit\")\n\tflag.Bool(\"version\", false, \"print the version\")\n}\n")
	write(t, dir, "config.schema.json", "{}\n")
	write(t, dir, "server.example.yaml", "# example\n")
	for _, id := range failing(t, dir) {
		if strings.HasPrefix(id, "config.") {
			t.Errorf("failing rule %s; this server conforms", id)
		}
	}
}

func TestASecondDevLoopWithItsConfigPasses(t *testing.T) {
	dir := conforming(t)
	write(t, dir, "Taskfile.yml", starterWith(t, "Taskfile.yml", "  test:\n", "  dev:cli:\n    cmds: [go tool watchnbuild -config .wnb.cli.yaml]\n\n  test:\n"))
	write(t, dir, ".wnb.cli.yaml", "build:\n  command: go build ./...\n")
	for _, id := range failing(t, dir) {
		if strings.HasPrefix(id, "discobox.") || id == "env.dev-watch" {
			t.Errorf("failing rule %s; this dev loop conforms", id)
		}
	}
}

func TestAToolNamedInAHooksErrorMessageIsNotARun(t *testing.T) {
	dir := conforming(t)
	write(t, dir, ".discobox/hooks/50-check.sh", "#!/bin/bash\n#---\n# name: Check\n# type: file\n# pattern: \"**/*.go\"\n#---\n\ngo tool task check || {\n\tcat >&2 <<'EOF'\ngolangci-lint could not apply its config; clean the cache:\n\tgo tool golangci-lint cache clean\nEOF\n\texit 1\n}\n")
	for _, id := range failing(t, dir) {
		if id == "discobox.hooks" {
			t.Error("a tool named inside a heredoc was read as the hook running it")
		}
	}
}

// A release job enters the task action first; the run steps after it see
// the cache it chose. A Windows job's runner sets no GOCACHEPROG.
func TestARunStepAfterTheTaskActionPasses(t *testing.T) {
	dir := conforming(t)
	write(t, dir, ".github/workflows/release.yml", "on:\n  push:\n    tags: [\"v*\"]\npermissions:\n  contents: read\njobs:\n  release:\n    runs-on: depot-ubuntu-24.04-4\n    steps:\n      - uses: actions/checkout@3d3c42e5aac5ba805825da76410c181273ba90b1 # v7.0.1\n        with:\n          persist-credentials: false\n      - uses: ./.github/actions/task\n        with:\n          target: release:build\n      - run: nix develop -c go tool task release:publish\n")
	for _, id := range failing(t, dir) {
		t.Errorf("unexpected failing rule %s", id)
	}
}

// An env: expression is not an unmarshal error: the workflow still parses,
// so the other rules still check it, and only ci.shared-cache reports it.
func TestAnEnvExpressionStillParses(t *testing.T) {
	dir := conforming(t)
	ci := starterWith(t, ".github/workflows/ci.yml", "    timeout-minutes: 30\n", "    timeout-minutes: 30\n    env: ${{ fromJSON(vars.CI_ENV) }}\n")
	ci = strings.Replace(ci, "      - run: go tool task test\n", "      - run: go tool task test\n        env: ${{ fromJSON(vars.TEST_ENV) }}\n", 1)
	ci = strings.Replace(ci, "persist-credentials: false", "persist-credentials: true", 1)
	write(t, dir, ".github/workflows/ci.yml", ci)
	write(t, dir, ".github/actions/build/action.yml", "name: Build\nruns:\n  using: composite\n  steps:\n    - shell: bash\n      run: nix develop -c go tool task build\n      env: ${{ fromJSON(inputs.env) }}\n")
	if got, want := failing(t, dir), []string{"ci.checkout-credentials", "ci.shared-cache"}; !slices.Equal(got, want) {
		t.Errorf("failing rules = %v, want %v", got, want)
	}
	var shared int
	for _, f := range rules.Run(load(t, dir)) {
		if f.Rule == "ci.shared-cache" {
			shared++
		}
	}
	if shared != 3 {
		t.Errorf("ci.shared-cache reported %d findings, want 3 (job, step, action step)", shared)
	}
}

// A publish job logs in and fetches artifacts before its release target;
// none of that runs Go. An empty env: is no env.
func TestAPublishJobsSetupBeforeTheTaskActionPasses(t *testing.T) {
	dir := conforming(t)
	write(t, dir, ".github/workflows/release.yml", `on:
  push:
    tags: ["v*"]
permissions:
  contents: read
env:
jobs:
  images:
    runs-on: depot-ubuntu-24.04-4
    env:
    steps:
      - uses: actions/checkout@3d3c42e5aac5ba805825da76410c181273ba90b1 # v7.0.1
        with:
          persist-credentials: false
      - uses: Depot/Setup-Action@91bc8495a33ebfc504ffc89e5674379ccf23c29c # v1.7.2
      - uses: docker/login-action@74a5d142397b4f367a81961eba4e8cd7edddf772 # v3.4.0
        env:
      - uses: actions/download-artifact@d3f86a106a0bac45b974a628896c90dbdf5c8093 # v4.3.0
      - uses: ./.github/actions/task
        with:
          target: release:images
`)
	for _, id := range failing(t, dir) {
		t.Errorf("unexpected failing rule %s", id)
	}
}

func TestRepostdLatestChecksGoRepoAgainstUpstream(t *testing.T) {
	const tip = "11223344556677889900aabbccddeeff00112233"
	const older = "ffeeddccbbaa00998877665544332211ffeeddcc"

	dir := conforming(t)
	withReq := func(ver string) *repo.Repo {
		write(t, dir, "go.mod", goMod+"\nrequire github.com/discobox-ai/repostd "+ver+"\n")
		r := load(t, dir)
		r.Upstream = &repo.UpstreamRef{Commit: tip, Tags: []string{"v1.2.3"}}
		return r
	}

	// Matching pseudo-version passes.
	for _, f := range rules.Run(withReq("v0.0.0-20261213220000-" + tip[:12])) {
		if f.Rule == "managed.repostd-latest" {
			t.Errorf("matching pseudo-version reported: %s", f)
		}
	}
	// Matching tag passes.
	for _, f := range rules.Run(withReq("v1.2.3")) {
		if f.Rule == "managed.repostd-latest" {
			t.Errorf("matching tag reported: %s", f)
		}
	}
	// Stale pseudo-version fails.
	var stale bool
	for _, f := range rules.Run(withReq("v0.0.0-20261201000000-" + older[:12])) {
		if f.Rule == "managed.repostd-latest" && !f.Waived() {
			stale = true
		}
	}
	if !stale {
		t.Error("stale repostd version did not trigger managed.repostd-latest")
	}
	// Lookup error fails closed.
	r := withReq("v0.0.0-20261213220000-" + tip[:12])
	r.Upstream = &repo.UpstreamRef{Err: os.ErrDeadlineExceeded}
	var errReported bool
	for _, f := range rules.Run(r) {
		if f.Rule == "managed.repostd-latest" && strings.Contains(f.Message, "cannot check") {
			errReported = true
		}
	}
	if !errReported {
		t.Error("upstream lookup error was not reported by managed.repostd-latest")
	}
}
