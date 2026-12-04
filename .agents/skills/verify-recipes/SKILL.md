---
name: verify-recipes
description: Verify repocheck, downstream Go checks including repovet, and discobox hooks at runtime.
---

# Verifying repostd

repostd's surfaces are the `repocheck` CLI and the files it writes (starter
Taskfile, flake, `.discobox/hooks`) and the checks downstream repos run.

## repocheck against a repo

```bash
S=<scratch dir>
go build -o $S/repocheck ./cmd/repocheck
$S/repocheck -C <repo>            # findings, exit 1 on errors
$S/repocheck show Taskfile.yml    # a starter as this repo would get it
```

For "before" behaviour, or a repo still on the old standard, check out the
base beside the tree: `git worktree add $S/before main`, and run the new
binary against it (`-C $S/before`). Remove it afterwards with
`git worktree remove $S/before`.

## A downstream repo on this checkout

In a scratch directory outside the repo:

```bash
git init -q && cat > go.mod <<'MOD'
module github.com/discobox-ai/down

go 1.27.1

replace github.com/discobox-ai/repostd => /workspace/repostd
MOD
go get -tool github.com/discobox-ai/repostd/cmd/repocheck \
  github.com/discobox-ai/repostd/cmd/repovet
# Pin these at the versions repostd's go.mod has; @latest pulls newer deps.
go get -tool github.com/go-task/task/v3/cmd/task@<v> \
  github.com/golangci/golangci-lint/v2/cmd/golangci-lint@<v> \
  github.com/discobox-ai/watchnbuild/cmd/watchnbuild@<v>
mkdir -p cmd/down && printf 'package main\n\nfunc main() {}\n' > cmd/down/main.go
echo '{}' > flake.lock
go tool repocheck init && go tool repocheck   # a fresh init conforms: exit 0
```

The `replace` makes every `go tool repocheck`/`repovet` build from the
working tree, so edits show up on the next run without reinstalling.

## Flows worth driving

- **A rule:** break the file it checks in the downstream repo (or restore an
  older starter file) and read `go tool repocheck`'s message. A repo should
  be able to fix it from the message alone, so apply the fix it suggests
  and run repocheck again.
- **A starter file:** `go tool repocheck show <path>` prints it as this repo
  would get it. Write it over the old one and run the target.
- **repovet:** put the pattern in a package and run `go tool task
  check:vet`. Exit 201 with the findings is a failure. Drop the tool
  directive (`go mod edit -droptool .../cmd/repovet`) to check that a
  repovet that cannot build fails the task.

## A hook as discobox runs it

discobox runs `.discobox/hooks/*.sh` in the box's environment, not in
`nix develop`. Use the box's own Go (`/usr/local/go/bin`, not the devShell's
nix Go) and none of the devShell's variables, such as `GOTOOLCHAIN`. Keep the
proxy variables, or `go run` and module downloads fail with `EOF` from the
proxy:

```bash
env -i HOME=$HOME PATH="/usr/local/go/bin:/usr/bin:/bin" \
  HTTPS_PROXY=$HTTPS_PROXY https_proxy=$https_proxy NO_PROXY=$NO_PROXY no_proxy=$no_proxy \
  bash .discobox/hooks/90-review-check.sh
```

## Gotchas

- `discobox-hooks` is not installed in every box; running the hook script
  directly as above is the same command the daemon runs.
- `/usr/bin/shellcheck` exists in the discobox image, so a stripped `PATH`
  still has shellcheck; actionlint has no system copy.
- Screenshot CLI output by writing it into an HTML page and running
  `chromium --headless --no-sandbox --screenshot=<png> file://<html>`.
