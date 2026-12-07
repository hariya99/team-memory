# CLAUDE.md

team-memory (`tm`) gives coding agents shared, human-approved memory: lessons are
Markdown notes in git, searched over MCP. See README.md for the product; this file
covers working on the code.

## Commands

```sh
go build ./...
go test ./...                 # includes the doc comment check (internal/doccheck)
go vet ./...
gofmt -l .                    # must print nothing
TM_PROJECT_DIR=examples/acme-shop/knowledge go run ./cmd/tm lint
go run golang.org/x/vuln/cmd/govulncheck@latest ./...   # known vulnerabilities
```

CI (`.github/workflows/ci.yml`) runs exactly these, on both the minimum Go version in
go.mod and the latest stable release. Run them all before committing.

Try the CLI against the examples:

```sh
TM_PROJECT_DIR=examples/acme-shop/knowledge go run ./cmd/tm search "duplicate webhook events"
```

## Hard rules

- **Dependencies only by the policy below.** Prefer the standard library; add a
  module only when it meets every point of the dependency policy.
- **Go 1.26 is the minimum** (go.mod): the oldest release the Go team still supports.
  Don't use language or library features newer than that. When Go stops supporting
  it (a new major release comes out about every six months), raise the minimum to the
  next one in its own pull request. The `go` line keeps the `.0` release; the
  `toolchain` line names the latest patch release of that version, so source builds
  get its security fixes without excluding anyone. Raise it when Go publishes a patch.
- **Never write to stdout from code reachable by `tm serve`.** Stdout carries the
  MCP protocol; anything else corrupts it. Report problems through `App.Warn`,
  which writes to stderr.
- **Nothing in tm commits, pushes or shares.** `propose` only writes files; sharing a
  lesson goes through a human-reviewed pull request. Keep it that way.
- **Usage tracking never fails an operation.** `usage.Log` swallows errors, and a nil
  `*Log` or nil `*embed.Client` means the feature is off. Keep both nil-safe.

## Dependency policy

tm runs on every developer's machine, in agent sessions and in CI, and reads their
code, so every dependency is code they must trust. The standard library is the
default. A module dependency is allowed only when all of these hold:

1. **It solves a real problem.** The standard library can't do it reasonably, and
   writing it ourselves would be a correctness or maintenance risk: a protocol that
   keeps changing, a format users write by hand, security-critical rules. Small,
   stable code (BM25, the embeddings client) stays ours.
2. **Pure Go, no cgo.** tm stays one static binary that cross-compiles everywhere.
3. **Works with tm's minimum Go version** (go.mod). Check the module's own go.mod.
4. **Widely used and maintained**: recent releases, issues answered, not archived.
5. **License compatible with MIT** (MIT, BSD, Apache-2.0 or similar).
6. **Few transitive dependencies.** Check `go mod graph` before and after adding it.

Add each dependency in its own pull request, saying which problem it solves and why
writing it ourselves is worse. `govulncheck` in CI checks for known
vulnerabilities, and Dependabot proposes updates.

## Documentation standard

Every package, function, method and type, exported or not, has a Go doc comment:
full sentences that start with the name, describing purpose and behavior (returns,
defaults, edge cases, and why when not obvious). Describe the code as it is now;
never write changelog comments ("now does X", "changed to Y"). `go test ./...`
fails on a missing comment or one that doesn't start with the name.

## Layout

```
cmd/tm/              CLI: one run<Command> function per subcommand
internal/app/        operations shared by the CLI and the MCP server
internal/mcp/        MCP server over stdio, on the official Go SDK
  server.go          the SDK server: instructions, capabilities, annotations
  tools.go           the tools: argument structs, handlers, the toolset table
  schema.go          input schemas inferred from argument structs, plus enums
internal/note/       note format: parse, render; allowed Types, Statuses, Scopes
internal/search/     BM25 + optional semantic ranking, rank fusion, scope resolution
internal/store/      where each scope's folder is; loads notes narrowest first
internal/lint/       note checks and secret detection
internal/embed/      OpenAI-compatible embeddings client with a disk cache
internal/usage/      local JSONL usage log and stats
internal/scaffold/   files that `tm init` installs into other projects
internal/doccheck/   test that enforces the documentation standard
examples/acme-shop/  demo knowledge base, also used as test fixtures
```

## Common changes

- **Add an MCP tool:** in `internal/mcp/tools.go`, add an argument struct, a
  `(*Server)` method taking it and returning text, and an entry in `toolset`. Fields
  without `omitempty` in their `json` tag are required; `jsonschema:"..."` is the
  description and `enum:"<key>"` the allowed values. The SDK infers the schema and
  validates calls against it; don't hand-write one. New enum lists go in `enums` in
  `schema.go`, pointing at the canonical slice.
- **Add a note type, status or scope:** edit the lists in `internal/note/note.go`.
  Lint, propose and the MCP schemas read them from there.
- **Add a CLI command:** a `run<Name>` function in `cmd/tm/main.go`, a case in `main`,
  and a line in `usageText`.
- **Change `internal/scaffold/files/`:** these are templates copied into users'
  projects by `tm init`, not files for this repo. Keep `Install` idempotent: running
  it twice must not duplicate anything.
- **Edit `examples/acme-shop/`:** the search, lint and mcp tests assert on these
  notes, so run `go test ./...` and update the tests with intent, not to silence them.

## Testing

- Tests must not touch the real `~/.team-memory`: build configs with `t.TempDir()`
  (see `server` in `internal/mcp/server_test.go`).
- Tests must not need a network or a real embeddings model; use `httptest` (see the
  fake endpoint in `internal/search/search_test.go`).
- Prefer exercising MCP behavior end to end through `Serve` with JSON-RPC lines
  (see `session` in `internal/mcp/server_test.go`).

## Git

- One concern per pull request, on a branch named for the change
  (e.g. `docs/go-doc-comments`, `mcp/tool-registry`).
- Commit messages and PR titles are [Conventional Commits](https://www.conventionalcommits.org):
  `type(scope): short imperative subject`, then a body explaining why. PRs are
  squash-merged, so the PR title becomes the commit on `main`; the `pr-title`
  workflow checks it.
- The type decides the next release: `fix` and `perf` bump the patch, `feat` the
  minor, and `!` after the type (or a `BREAKING CHANGE:` footer) the major (the
  minor while below 1.0). `docs`, `refactor`, `test`, `build`, `ci` and `chore`
  don't release on their own.
- Releases are cut by release-please: it keeps a release PR open that bumps the
  version and updates `CHANGELOG.md`; merging it tags `vX.Y.Z` and creates the
  GitHub release. GoReleaser (`.goreleaser.yaml`) then builds the binaries,
  attaches them and updates the Homebrew tap (`hariya99/homebrew-tap`). The tag is
  the only source of the version: GoReleaser sets `main.version` from it, so never
  write a version into the code or tag by hand. Check GoReleaser changes with
  `goreleaser check` and `goreleaser release --snapshot --clean`.
- Behavior changes, however small, are called out in the PR description.
