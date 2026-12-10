# Architecture Decision Records

Nygard-style ADRs: the decision, its context, and the alternatives rejected.
Follow `template.md` and the `repostd` skill.

- Write one only when a plausible alternative was rejected for a non-obvious
  reason, or something was deferred with a condition for revisiting it.
- Land it as `Proposed` before implementation; flipping it to `Accepted` is
  the decision gate.
- Amend while nothing has shipped against it; supersede after.
- ADRs are history. `DESIGN.md` is current state.

## Index

<!-- repostd:adr-index -->
| ADR | Title | Status |
|---|---|---|
| [0001](0001-one-standard-enforced-by-repocheck-and-a-skill.md) | One standard for discobox-ai repos, enforced by repocheck and a skill | Accepted |
| [0002](0002-a-node-repo-follows-the-standard-with-its-own-tools.md) | A node repo follows the standard with its own tools | Accepted |
| [26-10-08-974](26-10-08-974-adr-ids-are-a-date-and-a-random-suffix.md) | ADR IDs are a date and a random suffix | Accepted |
| [26-10-10-265](26-10-10-265-a-status-carries-a-note-when-part-of-an-adr-is-superseded.md) | A status carries a note when part of an ADR is superseded | Accepted |
| [26-10-15-260](26-10-15-260-review-notes-are-written-by-the-author-and-read-by-every-reviewer.md) | Review notes are written by the author and read by every reviewer | Accepted |
| [26-11-02-818](26-11-02-818-go-ci-caches-through-depot-cache-and-only-pull-requests-and-branch-pushes-share-it.md) | Go CI caches through Depot Cache, and only pull requests and branch pushes share it | Accepted |
| [26-12-02-889](26-12-02-889-actionlint-runs-through-a-versioned-go-run-not-the-flake-or-go-mod.md) | actionlint runs through a versioned `go run`, not the flake or go.mod | Proposed |
| [26-12-04-503](26-12-04-503-go-repos-run-the-analyzers-golangci-lint-lacks-through-a-repostd-vet-tool.md) | Go repos run the analyzers golangci-lint lacks through a repostd vet tool | Accepted (§1, §4 superseded by [26-12-10-876](26-12-10-876-check-runs-repovet-from-a-binary-built-to-build-tools.md)) |
| [26-12-10-876](26-12-10-876-check-runs-repovet-from-a-binary-built-to-build-tools.md) | check runs repovet from a binary built to build/tools | Accepted |
<!-- /repostd:adr-index -->
