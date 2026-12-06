# team-memory

**Reviewed, shared knowledge for AI coding agents.**

team-memory lets an engineering organization teach its coding agents the things
that are not written in the code: business rules, past decisions and their reasons,
known pitfalls, and procedures that work. Lessons are proposed by agents, approved
by people, reviewed like code, and searched automatically before every task.

---

## The problem

AI coding agents are fast, but every session starts from zero. An agent can read
your code; it cannot read the conversation in which your team decided *why* the
code is the way it is.

That knowledge usually lives in people's heads, old chat threads and incident
write-ups. So the same things go wrong again and again:

- An agent "simplifies" a refund flow and removes a check that finance requires
  for audit reasons. Nothing in the code said why the check was there.
- A developer spends an afternoon rediscovering that the payment provider sends
  the same webhook twice, which a colleague already learned last quarter.
- A new hire, or their agent, reverses a design decision without knowing the
  team already tried the alternative and why it failed.

Telling the agent once doesn't help. The next session, or the next developer,
starts from zero again.

## The idea

Give every repository a small, trusted body of knowledge that agents consult
before they act, and make adding to it part of the normal workflow.

```
  1. CAPTURE              2. REVIEW                    3. RECALL
  ──────────              ─────────                    ─────────
  At the end of a         The lesson is a Markdown     Before each task, every
  session, the agent      file in the repository.      developer's agent searches
  drafts lessons.    ──►  It goes through a pull  ──►  the approved lessons and
  A developer approves    request, reviewed by the     follows the ones that
  them and adds the       owner of that area.          apply.
  "why".
```

Three principles hold this together:

1. **People decide what is remembered.** Agents are good at noticing what happened
   and bad at judging what matters to the business. Nothing becomes shared
   knowledge without a named approver and a code-owner review.
2. **Knowledge lives with the code.** Lessons are plain Markdown files in git:
   versioned, reviewable, readable without any tool, and governed by the same
   branch protections and CODEOWNERS rules as the code itself.
3. **Recall is cheap and predictable.** Searching runs locally and calls no
   language model, so checking team knowledge adds milliseconds to a task, not
   cost or latency.

## What a lesson looks like

Each lesson is one file, such as `knowledge/billing/refunds-over-30-days-need-finance-approval.md`:

```markdown
---
title: Refunds on orders older than 30 days need finance approval
type: business-rule
status: active
domain: billing
tags: [refunds, finance, approval]
when: "Changing refund logic, or a support request asks for a refund on an old order"
owner: "@priya"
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

A few fields do most of the work:

| Field | Why it matters |
|---|---|
| `when` | Describes the *situation*, so a task worded differently still finds the lesson. |
| `## Why` | The context the code can't show. Without it, a lesson gets misapplied. |
| `owner`, `approved_by` | Every lesson has someone accountable who can answer questions. |
| `review_by` | Knowledge goes stale. CI flags lessons past their review date. |
| `type` | `business-rule`, `decision`, `gotcha`, `playbook` or `reference`. |

The [`examples/acme-shop/knowledge`](examples/acme-shop/knowledge) folder has one
lesson of each type, including a decision that was later replaced.

## Built for teams

| Concern | How team-memory handles it |
|---|---|
| **Governance** | Shared lessons need a named approver, and CODEOWNERS routes each knowledge area to its owner for review. |
| **Auditability** | Lessons are never silently overwritten. A replaced lesson is marked `superseded` and kept, so you can see what the team believed before and why it changed. |
| **Accuracy over time** | Every lesson has a review date. A weekly CI job flags overdue ones for their owners. Experts who disagree can mark a lesson `disputed`, and agents treat it as an open question. |
| **Security** | Both the write tool and CI refuse text that looks like a credential (cloud keys, tokens, private keys, connection strings). Lessons say *where* a secret lives, never what it is. |
| **Data residency** | Lessons are files in your own repositories; personal notes and caches stay on each developer's machine. There is no hosted service. Optional semantic search uses an embeddings endpoint you choose, including one hosted inside your network. |
| **Least privilege** | `tm serve --read-only` lets agents search and read lessons without being able to write them. |
| **No lock-in** | Plain Markdown and git. If you stop using the tool, the knowledge stays readable. |

## Getting started

### 1. Install the `tm` command

Requires Go 1.22 or newer.

```sh
go install github.com/hariya99/team-memory/cmd/tm@latest
```

### 2. Add team-memory to a repository

```sh
cd your-repository
tm init
```

`tm init` adds the following. It never overwrites existing files; configuration
files you already have are extended rather than replaced.

| File | Purpose |
|---|---|
| `knowledge/` | Where lessons live, with a README and a template. |
| `.mcp.json` | Connects Claude Code to team-memory's search tools. |
| `.claude/settings.json` | Shows the agent a map of current lessons when a session starts. |
| `.claude/skills/lesson/SKILL.md` | The `/lesson` command for capturing lessons. |
| `CLAUDE.md` | A short section telling the agent to search before starting work. |
| `.github/CODEOWNERS` | Who reviews lessons in each area. **Edit this.** |
| `.github/workflows/team-memory.yml` | Checks lessons on every pull request and flags overdue reviews weekly. |
| `.github/pull_request_template.md` | A review checklist for lesson pull requests. |

### 3. Roll it out

1. Set real owners in `.github/CODEOWNERS`, ideally one per knowledge area
   (`/knowledge/billing/ @finance-eng`).
2. Commit and merge the files.
3. Ask each developer to install `tm`. The first time Claude Code opens the
   repository, it asks them to trust the team-memory server.

## Day to day

**As a developer**

1. **Start a session as usual.** The agent sees a one-line map of current lessons
   and searches for the ones that match your task.
2. **Work.** When the agent relies on a lesson, it records whether the lesson helped.
3. **Finish with `/lesson`.** The agent suggests up to three lessons from the
   session and asks what went well. You keep, edit or drop each one, add the
   business reason, and choose whether it is *personal* or for the *project*.
4. **Open the pull request.** Project lessons go through review like any change.

**As a knowledge owner**

- Review lesson pull requests for your area, like code.
- When a lesson's review date passes, confirm it, update it, or replace it with a
  new one.
- Use `tm stats` to see which lessons are used and whether they help.

**From the terminal**

```sh
tm search "issue a refund for an order from last quarter"
tm read billing/refunds-over-30-days-need-finance-approval
tm map      # every current lesson, one line each
tm lint     # the checks CI runs
tm stats    # how often each lesson is found, read and rated helpful
```

## Where knowledge lives: scopes

Lessons come from up to three places. When the same lesson exists in more than
one, the most specific wins, and search shows what it overrode.

| Scope | Location | Who sees it | Typical use |
|---|---|---|---|
| **personal** | `~/.team-memory/personal/` | Only you. Never committed. | Private notes and drafts that are not ready to share. |
| **project** | `<repository>/knowledge/` | Everyone working on the repository. | Rules and decisions specific to this codebase. |
| **org** | A checkout of a shared knowledge repository (`TM_ORG_DIR`) | The whole organization. | Standards that apply across teams, such as security or release policy. |

To keep project lessons somewhere other than `knowledge/`, or to point every
developer at the organization's knowledge repository, add `.team-memory.json` to
the repository root:

```json
{ "knowledge_dir": "docs/knowledge", "org_dir": "~/src/org-knowledge/knowledge" }
```

## How search works

Search combines two techniques:

- **Keyword search** (always on) finds lessons that share words with the task, and
  gives extra weight to the title, `when` and tags.
- **Semantic search** (optional) finds lessons with the same *meaning* even when
  the words differ, so "customer wants their money back" finds the refund lesson.
  It uses an *embeddings model*, which turns text into numbers that capture meaning.

When both are on, their rankings are merged. Results show who owns each lesson,
who approved it and why it matched, so the agent and the developer can judge how
far to trust it.

To enable semantic search, point team-memory at any OpenAI-compatible embeddings
endpoint: an internal model gateway, a self-hosted model such as
[Ollama](https://ollama.com), or an approved cloud provider.

```sh
export TM_EMBED_URL=https://ai-gateway.internal.example.com/v1
export TM_EMBED_MODEL=nomic-embed-text   # the default
export TM_EMBED_KEY=...                  # only if the endpoint needs one
```

Some models, `nomic-embed-text` among them, are trained to see a task prefix such
as `search_query: ` or `search_document: ` before the text, and retrieve better
with it. team-memory adds the right prefixes for the models it knows
(`nomic-embed-text`, `mxbai-embed-large`) and none for others. For another model
that expects prefixes, set `TM_EMBED_QUERY_PREFIX` and `TM_EMBED_DOC_PREFIX` once,
next to `TM_EMBED_MODEL`.

Lesson text is sent to that endpoint, so choose one approved for your data.
Results are cached locally and recomputed only when a lesson changes. If the
endpoint is unreachable, search falls back to keywords and says so.

## Reference

### Agent tools (MCP)

team-memory talks to Claude Code through the
[Model Context Protocol](https://modelcontextprotocol.io) (MCP), a standard way for
agents to call external tools. `tm serve` provides these:

| Tool | What it does |
|---|---|
| `search` | Ranked lessons for a task description, optionally filtered by domain and type. |
| `read` | The full text of one lesson. Prefix a scope to choose one, as in `org:billing/refunds`. |
| `map` | Every current lesson, one line each. |
| `feedback` | Records whether a lesson helped. |
| `propose` | Writes an approved lesson to disk. It never commits or pushes. Not offered with `--read-only`. |

### Configuration

| Variable | Default | Purpose |
|---|---|---|
| `TM_PROJECT_DIR` | `<repository>/knowledge` | Project lessons folder. |
| `TM_ORG_DIR` | none | Organization knowledge repository checkout. |
| `TM_PERSONAL_DIR` | `~/.team-memory/personal` | Personal lessons folder. |
| `TM_STATE_DIR` | `~/.team-memory/state` | Local usage log and search cache. Never committed. |
| `TM_EMBED_URL` | none (keyword search only) | Embeddings endpoint for semantic search. |
| `TM_EMBED_MODEL` | `nomic-embed-text` | Embeddings model name. |
| `TM_EMBED_KEY` | none | API key for the embeddings endpoint. |

Environment variables take precedence over `.team-memory.json`.

## Try it in two minutes

The repository includes a sample knowledge base for a fictional shop:

```sh
git clone https://github.com/hariya99/team-memory && cd team-memory
go build -o tm ./cmd/tm
export TM_PROJECT_DIR=examples/acme-shop/knowledge
./tm search "payment provider sent the same event twice"
./tm map
```

## Roadmap

- Point-in-time questions ("what did we believe on 2026-06-01?") using git history
- A `tm review` command that sends overdue lessons to their owners
- Usage statistics shared across the team, not just per machine
- Turning frequently helpful lessons into Claude Code skills

## Contributing

The project prefers the Go standard library and adds a dependency only under the
policy in CLAUDE.md: pure Go, maintained, and solving a problem worth not solving
ourselves. Run `go test ./...` and `go vet ./...` before opening a pull request. [CLAUDE.md](CLAUDE.md) describes the
code layout, conventions and documentation standard, for people and agents alike.

## License

MIT
