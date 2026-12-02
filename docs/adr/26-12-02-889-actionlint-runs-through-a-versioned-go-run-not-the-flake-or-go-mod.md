# 26-12-02-889 — actionlint runs through a versioned `go run`, not the flake or go.mod

- **Status**: Proposed
- **Date**: 2026-12-02

## Context

A Go repo's `check:actions` ran a bare `actionlint`, which only the flake's
devShell provided. The starter `.discobox/hooks/90-review-check.sh` runs
`go tool task check`, and discobox runs hooks in the box's environment, not
in the devShell, so the hook failed wherever actionlint was not installed
system-wide (discobox-ai/repostd#9).

The standard already says Go programs are pinned by `go.mod` `tool`
directives, never the flake, and actionlint is a Go program. But
`github.com/rhysd/actionlint` v1.7.12, its latest release and its `main`,
requires `go.yaml.in/yaml/v4` v4.0.0-rc.3. golangci-lint, a required tool,
pulls rc.6 through gosec, and rc.6 changed the API actionlint uses. In one
module graph actionlint does not compile. The upstream fix
(rhysd/actionlint#735) is open, and upstream is inactive.

## Decision

`check:actions` runs
`go run github.com/rhysd/actionlint/cmd/actionlint@v<version>`, the command
the node repocheck action already runs. `go run` with a version builds in its
own module graph, so it cannot conflict with `go.mod`, and needs only Go.

- The starter flake no longer installs actionlint, and `env.flake-go-tools`
  flags `pkgs.actionlint`.
- The shared Renovate preset updates `go run <module>@v<version>` in files
  a repo owns: its `Taskfile.yml`, and in repostd the embedded `.tmpl`
  files. It leaves managed files alone, because `managed.files` would fail a
  bump made there; repostd's own templates carry it to them.

## Alternatives rejected

- **A `go.mod` `tool` directive.** It does not compile next to
  golangci-lint, as above.
- **A `replace` to a fork that bumps the yaml dependency.** Every repo would
  inherit the replace and depend on an unreleased fork.
- **Keep actionlint in the flake and run hooks in the devShell.** That belongs
  to discobox, not repostd, and needs nix in every box that runs a hook.

## Consequences

- actionlint's version is a string in the Taskfile, not in `go.mod`, so it
  needs its own Renovate manager.
- The first `check:actions` in a fresh box downloads and builds actionlint;
  after that the Go build cache makes it a few seconds.
- Existing Go repos get an `env.flake-go-tools` finding until they drop
  `pkgs.actionlint` and change `check:actions`.

## Deferred

Making actionlint a `go.mod` `tool` directive, like every other Go tool.
Revisit once an actionlint release builds against the `go.yaml.in/yaml/v4`
that golangci-lint requires.
