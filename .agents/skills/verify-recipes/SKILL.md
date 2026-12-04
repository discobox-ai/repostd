---
name: verify-recipes
description: How to verify a repostd change at its surface, a downstream Go repo running repocheck and the Taskfile checks repostd distributes (repocheck rules, starter and managed files, repovet).
---

# Verifying repostd

repostd's surface is a repository that consumes it. Verify there, not in
repostd's own tree.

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

## Gotchas

- `nix develop` needs the nix daemon, and a box may not have one. Without
  it, actionlint isn't on PATH: run it as `go run
  github.com/rhysd/actionlint/cmd/actionlint@latest` from the repo root.
- For a screenshot, render captured output as HTML and use `chromium
  --headless --screenshot`. The box has no terminal-to-image tool.
