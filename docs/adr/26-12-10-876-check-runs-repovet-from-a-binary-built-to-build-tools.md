# 26-12-10-876 — check runs repovet from a binary built to build/tools

- **Status**: Accepted
- **Date**: 2026-12-10

Accepted by the owner on #14, to land with its fix.

## Context

[ADR 26-12-04-503](26-12-04-503-go-repos-run-the-analyzers-golangci-lint-lacks-through-a-repostd-vet-tool.md)
runs repovet as `go vet -vettool=<path>`, the path from a task var set by
`sh: go tool -n repovet` (its §1 and §4). That passed locally and failed
on every CI run of `main` after it landed:

```
go: …/go-build…/b001/exe/repovet -flags failed: fork/exec …: no such file or directory
```

`go tool -n` prints the path of an executable it keeps in the build
cache, and the go command keeps one there only when the cache is its own
on-disk cache (`cmd/go/internal/work/buildid.go`, Go 1.27.5). Depot's CI
runners set `GOCACHEPROG`
([ADR 26-11-02-818](26-11-02-818-go-ci-caches-through-depot-cache-and-only-pull-requests-and-branch-pushes-share-it.md)),
so there the go command links repovet in its temporary work directory,
prints that path, and deletes the directory when it exits, before go vet
runs. A local run with a cache program reproduces it.

## Decision

1. **A Go repo builds repovet to a path it owns.** The starter's
   `build:vet-tool` runs `go build -o build/tools/{{.VET_BIN}}
   github.com/discobox-ai/repostd/cmd/repovet`, as `build:lint-tool` does
   for golangci-lint, and `check:vet` depends on it and runs `go vet
   -vettool=build/tools/{{.VET_BIN}} ./...`. A build that fails fails the
   task, so go vet never runs with an empty or missing vet tool.
2. **`env.taskfile-targets` requires that shape.** A task runs go vet with
   a `-vettool` path that a task it runs first (a dep, or an earlier
   `task:` command) builds from `cmd/repovet`. Any `go tool -n repovet` in
   the Taskfile is refused, with the reason.

This supersedes §1 and §4 of ADR 26-12-04-503 on where the path comes
from. The rest of both stands: repovet is a `unitchecker` run through
`go vet`, and every Go repo's `check` runs it.

## Alternatives rejected

- **Keep `go tool -n repovet` and clear `GOCACHEPROG` for the step.** The
  go command would then keep the executable in the runner's local cache,
  which starts empty each job, so repovet and its dependencies would
  compile cold on every CI run instead of from Depot Cache. A Taskfile
  that has to know about one CI cache to work is also the kind of
  environment coupling the starter avoids.
- **`go install` repovet into `GOBIN`.** It writes outside the checkout,
  into a directory shared by every repo on the machine, so two repos
  pinning different repostd versions overwrite each other's repovet.
- **`go run` repovet as the vet tool.** go vet takes a path to an
  executable, not a command line.

## Consequences

- Every Go repo on the old starter fails `env.taskfile-targets` until its
  `check:vet` builds repovet to `build/tools` and runs it from there. The
  finding says how.
- `check:vet` links repovet each run; compiling it still comes from the
  build cache.
- A repo's `build/` must stay ignored by git, as it already is for
  golangci-lint.
