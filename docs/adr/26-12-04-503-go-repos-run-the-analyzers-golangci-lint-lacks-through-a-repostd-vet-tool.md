# 26-12-04-503 — Go repos run the analyzers golangci-lint lacks through a repostd vet tool

- **Status**: Accepted (§1, §4 superseded by
  [26-12-10-876](26-12-10-876-check-runs-repovet-from-a-binary-built-to-build-tools.md))
- **Date**: 2026-12-04

## Context

An editor's gopls reports findings that the standard's CI never sees. In
discobox-ai/vm, gopls flags `[]byte(fmt.Sprintf(...))` (`fmtappendf`) and a
`bufio.Scanner` read in a `Scan` loop without a final `Err()` check
(`scannererr`). The standard's `.golangci.yml` already enables `modernize`
and runs `govet` with `enable-all`, and reports neither, and no setting
can change that:

- **`fmtappendf`** is left out of x/tools' `modernize.Suite` ("makes code
  less clear", golang/go#77581). golangci-lint v2.15.0 builds its
  `modernize` linter from `Suite` alone, and its settings can only disable
  analyzers. gopls v0.24.0 still runs `fmtappendf` by default.
- **`scannererr`** and **`sqlrowserr`** are in x/tools' vet suite
  (`go/analysis/suite/vet`), which gopls runs. golangci-lint v2.15.0's
  `govet` does not register them: they are the only vet-suite passes it
  lacks, so `enable-all` cannot reach them. `go vet` from Go 1.27.4 does not
  run them either.

So catching them needs a second analysis runner in CI. The Go starter's
`Taskfile.yml` is owned by each repo once written, so an existing repo
runs a new step only if a rule requires it.

## Decision

1. **repostd ships a vet tool, `cmd/repovet`.** It is a `unitchecker`
   binary running a fixed list of analyzers from x/tools: `fmtappendf`,
   `scannererr` and `sqlrowserr`. A repo runs it as `go vet
   -vettool=<path> ./...`, the path from `go tool -n repovet`, so the go
   command loads the packages and caches the results as it does for
   `go vet`.
2. **The list is chosen one by one, by a rule:** an analyzer gopls runs by
   default goes in when golangci-lint cannot run it under the standard's
   config. One that golangci-lint gains later moves to `.golangci.yml`
   and leaves repovet. gopls's analyzers still under evaluation do not go in.
3. **Findings in generated files are dropped**, by the rule
   `.golangci.yml`'s `generated: lax` uses, since nobody edits that code by
   hand. repovet reads no other part of `.golangci.yml`: a repo's
   `exclusion-paths` and `nolint` comments do not reach it. A finding is
   fixed, and a false positive is answered by dropping its analyzer from
   the list in repostd.
4. **Every Go repo runs it.** `env.go-tools` requires the `repovet` tool
   directive, and `env.taskfile-targets` requires a Taskfile command that
   runs it, with the path in a task var set by `sh: go tool -n repovet`. A
   `$(go tool -n repovet)` in the command is refused: when it fails, the
   shell passes go vet an empty `-vettool`, and go vet runs its defaults
   and passes. The Go starter runs it as `check:vet`, a step of `check`,
   so CI and the review hooks run it through `go tool task check`.

## Alternatives rejected

- **`gopls check` in CI.** The editor and CI would agree by construction,
  but CI would take on every gopls default, including the analyzers gopls
  still has under evaluation, and its findings would change with each
  gopls release rather than with a decision here.
- **A golangci-lint module plugin.** It keeps one lint config, but every
  repo would have to build a custom golangci-lint with `golangci-lint
  custom`, which clones and compiles golangci-lint, in CI and locally, and
  repostd would have to manage a `.custom-gcl.yml`.
- **A `repocheck vet` subcommand loading packages with `go/packages`.**
  It needs no new tool directive, but it type-checks every package from
  source on each run, which is slow on a repo the size of
  discobox-ai/discobox. A vet tool reuses the go command's export data and
  vet cache. It would also put code analysis in the tool that checks
  repository layout.
- **Wait for golangci-lint.** It may register `scannererr` and `sqlrowserr`
  in `govet` once it follows x/tools, but `fmtappendf` is out of the
  modernize suite on purpose and will not come back to golangci-lint.
- **Leave `fmtappendf` out, since upstream calls it less clear.** The
  owner asked for CI to fail where the editor warns, and gopls warns on it
  by default; an editor warning CI ignores is the gap this closes.

## Consequences

- CI fails on `fmtappendf`, `scannererr` and `sqlrowserr` findings, as the
  editor shows them.
- Every Go repo fails repocheck until it adds the `repovet` tool directive
  and a Taskfile step that runs it, then fixes what repovet reports.
- Each `check` runs one more `go vet` pass. Its results are cached like
  `go vet`'s, so an unchanged package costs nothing the second time.
- A repo cannot silence one finding in place. A false positive means
  dropping the analyzer from the list in repostd.
- repovet's analyzers come from the x/tools version the repo's own module
  graph selects: the highest that repostd or any other dependency
  requires. They can change when the repo upgrades something unrelated,
  and a repo whose graph selects an x/tools repovet no longer compiles
  against fails `check:vet` until repostd or the repo moves.
