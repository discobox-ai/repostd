---
name: verify-recipes
description: How to verify a repostd change at runtime — the repocheck CLI (check, show, init) and the discobox hooks it ships, run outside the nix devShell the way discobox runs them.
---

# Verifying repostd

repostd's surfaces are the `repocheck` CLI and the files it writes (starter
Taskfile, flake, `.discobox/hooks`). Drive those, not `go test`.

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
