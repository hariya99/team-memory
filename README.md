# team-memory

Shared, human-approved memory for coding agents.

Every Claude Code session starts with an empty context. team-memory gives a project
a memory that outlives sessions and is shared by every contributor: business rules,
decisions and their reasons, gotchas, and playbooks that worked. The agent drafts the
lessons. People with domain knowledge decide what is worth keeping and add the context
only they have. Approved lessons are reviewed like code and searched by every
contributor's agent before it starts work.

```
 session ──► /lesson ──► agent drafts candidates ──► you approve, edit, add the "why"
                                                            │
                     personal note (only you) ◄─────────────┤
                                                            ▼
                                      knowledge/<domain>/<lesson>.md ──► pull request
                                                                          │
                                         domain owner reviews (CODEOWNERS) ◄┘
                                                            │
 next session, any contributor ◄── agent searches before starting work ◄─┘
```

## Why it is built this way

- **People decide what is remembered.** Agents are good at noticing what happened and
  bad at judging what matters to the business. Nothing becomes shared memory without
  an approver, and project lessons also pass the domain owner's PR review.
- **Lessons are plain Markdown in git.** They are versioned with the code, reviewable,
  readable without any tool, and they move with the repository.
- **Search is cheap and predictable.** Keyword (BM25) search always runs. Semantic
  search is optional. No language model is called while searching, so recall adds
  milliseconds, not model calls, to every task.
- **Nothing is silently forgotten.** A changed lesson supersedes the old one instead
  of overwriting it, so you can always see what the team believed before and why it
  changed. Every note has an owner and a review date.
- **Narrowest scope wins.** A personal note can override a project note with the same
  ID, which can override an organization note, and search reports what was overridden.
- **Secrets are stopped at the door.** The write tool and CI both refuse text that
  looks like a credential.

## Install

You need Go 1.22 or newer.

```sh
go install github.com/hariya99/team-memory/cmd/tm@latest
```

Or build from a checkout: `go build -o ~/go/bin/tm ./cmd/tm`.

## Add it to a project

```sh
cd your-project
tm init
```

This adds, without overwriting anything you already have:

| File | Purpose |
|---|---|
| `knowledge/` | where lessons live, with a README and a note template |
| `.claude/skills/lesson/SKILL.md` | the `/lesson` command: draft, ask, write, open a PR |
| `.claude/settings.json` | a session-start hook that shows the agent the knowledge map |
| `.mcp.json` | registers the `tm serve` MCP server with Claude Code |
| `CLAUDE.md` | a short "Team memory" section telling the agent to search first |
| `.github/CODEOWNERS` | who reviews lessons in each domain: edit this |
| `.github/workflows/team-memory.yml` | lints lessons on PRs and flags overdue reviews weekly |
| `.github/pull_request_template.md` | a checklist for lesson PRs |

Commit these. Each contributor installs `tm` once. The first time Claude Code sees
`.mcp.json` it asks whether to trust the server.

## Daily use

1. **Start a session.** The hook shows the agent a one-line map of current lessons,
   and the agent searches for ones that match the task.
2. **Work.** If a lesson was used, the agent records whether it helped.
3. **End with `/lesson`.** The agent proposes up to three lessons and asks what went
   well. You keep, edit or drop each one, supply the business reason, and choose
   *personal* or *project*.
4. **Review.** Project lessons arrive as a pull request for the domain owner.

From a terminal:

```sh
tm search "issue a refund for an order from last quarter"
tm read billing/refunds-over-30-days-need-finance-approval
tm map        # every current lesson, one line each
tm lint       # what CI runs
tm stats      # which lessons get used and whether they help
```

## Scopes

| Scope | Where | Shared with |
|---|---|---|
| personal | `~/.team-memory/personal/` | only you; never committed |
| project | `<repo>/knowledge/` | everyone working on the repo, via PRs |
| org | `$TM_ORG_DIR` (a checkout of a shared knowledge repo) | the whole organization |

Use a different folder for project notes with `.team-memory.json` at the repo root:
`{"knowledge_dir": "docs/knowledge", "org_dir": "~/src/org-knowledge/knowledge"}`.

## A lesson

```markdown
---
title: Refunds on orders older than 30 days need finance approval
type: business-rule        # business-rule | decision | gotcha | playbook | reference
status: active             # active | disputed | superseded
domain: billing
tags: [refunds, finance, approval]
when: "Changing refund logic, or a support request asks for a refund on an old order"
owner: "@priya"
author: "@sam"
approved_by: "@priya"
created: 2026-11-20
review_by: 2027-05-20
evidence: ["https://github.com/acme/shop/pull/412"]
---

## Lesson
Don't auto-approve refunds on orders older than 30 days; route them to the finance queue.

## Why
Card networks charge a higher dispute fee after 30 days, and auditors require a second
sign-off. The rule comes from the 2025 audit, not the code.
```

The `when` line matters most for retrieval: it describes the situation, so a new task
that looks different on the surface still finds the lesson. See
[`examples/acme-shop/knowledge`](examples/acme-shop/knowledge) for one of each type,
including a superseded decision.

## Semantic search (optional)

Keyword search finds a lesson when the words overlap. Semantic search also finds it
when they don't: "customer wants their money back" matches a lesson about refunds.
It needs an embeddings model, which turns text into numbers that capture meaning.

The free, private option is [Ollama](https://ollama.com), on your laptop or a home server:

```sh
ollama pull nomic-embed-text
export TM_EMBED_URL=http://localhost:11434/v1
```

Any OpenAI-compatible endpoint works the same way (`TM_EMBED_MODEL`, `TM_EMBED_KEY`).
Lesson text is sent to that endpoint, so prefer a local model for private knowledge.
Vectors are cached in `~/.team-memory/state/` and only recomputed when a note changes.
If the endpoint is unreachable, search falls back to keywords and says so.

For a model on another machine, start Ollama there with `OLLAMA_HOST=0.0.0.0` and
point `TM_EMBED_URL` at it over your private network (for example, a Tailscale address).

## MCP tools

| Tool | What it does |
|---|---|
| `search` | ranked lessons for a task description, filterable by domain and type |
| `read` | the full lesson; `org:billing/x` picks a scope |
| `map` | every current lesson, one line each |
| `feedback` | records whether a lesson helped (local usage log) |
| `propose` | writes an approved lesson to disk; never commits or pushes |

`tm serve --read-only` drops `propose`, for contributors who should only read.

## Try it on the examples

```sh
git clone https://github.com/hariya99/team-memory && cd team-memory
go build -o tm ./cmd/tm
TM_PROJECT_DIR=examples/acme-shop/knowledge ./tm search "payment provider sent the same event twice"
TM_PROJECT_DIR=examples/acme-shop/knowledge ./tm map
```

## Development

```sh
go test ./...
go vet ./...
```

No dependencies outside the Go standard library.

Every package, function, method and type, exported or not, needs a doc
comment that starts with its name and says what it is for and how it
behaves. Describe the code as it is now; change history belongs in commits.
`go test ./...` enforces this (see `internal/doccheck`).

Layout:

```
cmd/tm/              CLI entry point
internal/note/       note format: parse and render
internal/search/     BM25, rank fusion, scope resolution
internal/embed/      OpenAI-compatible embeddings client and cache
internal/lint/       note checks and secret detection
internal/mcp/        MCP server over stdio
internal/app/        operations shared by CLI and server
internal/scaffold/   files installed by `tm init`
internal/doccheck/   test that enforces the doc comment standard
examples/            a demo knowledge folder
```

## Roadmap

- Point-in-time queries ("what did we believe on 2026-06-01?") using git history
- A `tm review` command that opens overdue lessons for their owners
- Promote frequently helpful lessons into Claude Code skills
- Usage stats shared across the team, not just per machine

## License

MIT
