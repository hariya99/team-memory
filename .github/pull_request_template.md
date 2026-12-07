<!--
PR title: a Conventional Commit. PRs are squash-merged, so the title becomes the
commit on main and release-please reads it to choose the next version.

  type(scope): short imperative subject

  feat      a new capability                 → minor release
  fix       a bug fix                        → patch release
  perf      a performance improvement        → patch release
  revert    reverts an earlier commit        → patch release
  docs, refactor, test, build, ci, chore     → no release on its own

Breaking change: add "!" after the type or scope, e.g. "feat(mcp)!: rename the
search tool". That bumps the major version (the minor while below 1.0).

Scope is optional: a package or area, e.g. mcp, search, lint, note, cli, scaffold.
Only feat, fix, perf and revert appear in CHANGELOG.md, so write their titles for
users: what changed for them, not how.
-->

## Why

<!-- The problem this solves or the reason for the change. Link issues: "Fixes #12". -->

## What changed

<!-- The main changes, briefly. Reviewers read the diff; say what it doesn't show. -->

## Behavior change

<!--
Anything a user or agent would notice: CLI output or flags, MCP tools and their
schemas, note format, files `tm init` writes, config, defaults. Write "None" if
there is none. For a breaking change, say what breaks and how to migrate.
-->

## Testing

<!-- How you checked it: tests added, commands run, what you tried by hand. -->

## Checklist

- [ ] The title is a Conventional Commit, with `!` if anything breaks
- [ ] `go build ./...`, `go vet ./...`, `go test ./...` and `gofmt -l .` pass
- [ ] `TM_PROJECT_DIR=examples/acme-shop/knowledge go run ./cmd/tm lint` passes
- [ ] New and changed code has Go doc comments that describe it as it is now
- [ ] No new module dependency, or this PR adds only that one and explains it against the dependency policy
- [ ] Nothing reachable from `tm serve` writes to stdout
- [ ] Tests use `t.TempDir()` and `httptest`, not `~/.team-memory` or the network
- [ ] No version written into the code or tags: release-please and GoReleaser handle releases
