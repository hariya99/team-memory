# Semantic search: ideas backlog

Ideas for improving semantic search, collected while discussing the default
embeddings model (`nomic-embed-text`) and, from there, the implementation
language. None is committed to; each entry gives
enough of the trade-off to decide later. Status is one of **proposed**,
**in review**, **done** or **rejected**.

Background in one paragraph: semantic search is optional. Today it needs an
OpenAI-compatible embeddings endpoint (`TM_EMBED_URL`), such as a local Ollama
or a company gateway. Without one, search is keyword-only (BM25). The ideas
below are about search quality, about making semantic search work without
anything external, and about whether tm should move to Rust.

## Summary

| # | Idea | Effort | Status | Depends on |
|---|---|---|---|---|
| 1 | Task prefixes for models that expect them | Small | Done (#5) | — |
| 2 | Measure prefix impact with the real model | Small | Proposed | 1 |
| 3 | Document the Ollama quick start | Small | Proposed | — |
| 4 | Extend the prefix table to more models | Small | Proposed | 1 |
| 5 | Spike: pure-Go embedder, measure speed and accuracy | Half a day | Proposed (alternative to 9) | — |
| 6 | Built-in pure-Go embedder (`bge-small-en-v1.5`) | Large | Proposed | 5 |
| 7 | Python embedder sidecar recipe | Small | Proposed | — |
| 8 | Rewrite tm in Python | Very large | Rejected | — |
| 9 | Rust embedder sidecar (`tm-embed`) | Medium | Proposed | — |
| 10 | Port tm to Rust | Large | Proposed, conditional | 9 |

Suggested order: 2 → 3, then 9 for built-in embeddings, and decide on 10 with
what 9 taught. 5 and 6 remain the route if tm should stay a single Go binary.

## 1. Task prefixes for models that expect them

Status: done, merged in #5.

`nomic-embed-text` is trained to see `search_query: ` before queries and
`search_document: ` before documents. tm sent raw text. #5 added a
prefix table keyed by model name, overrides via `TM_EMBED_QUERY_PREFIX` and
`TM_EMBED_DOC_PREFIX`, and a cache file name that includes the document prefix
so old and new vectors never mix.

Pros
- Better retrieval from the default model at no runtime cost.
- Zero configuration for teams on known models; teams pick a model once.

Cons
- Every user on `nomic-embed-text` re-embeds their notes once after upgrading.
- Improvement is only verified against a fake endpoint so far (see 2).

## 2. Measure prefix impact with the real model

Run the `acme-shop` example queries, plus a few paraphrased ones, against a
local Ollama with and without prefixes, and compare rankings.

Pros
- Confirms 1 improves ranking with evidence, not benchmark claims.
- The query set could become a repeatable evaluation for later ideas (4, 6).

Cons
- Needs a machine with Ollama; can't run in CI (tests must not need a model).
- Twenty example notes is a small sample; differences may be noise.

## 3. Document the Ollama quick start

A short README section: install Ollama, `ollama pull nomic-embed-text`, set
`TM_EMBED_URL=http://localhost:11434/v1`.

Pros
- The cheapest route to local semantic search with the best default model.
- Fast (llama.cpp kernels), no code to maintain.

Cons
- Still an extra program to install and keep running; not "batteries included".
- Some company machines can't install it.

## 4. Extend the prefix table to more models

Add recommended prefixes for other common models, such as `bge-*-en-v1.5`
(query prefix "Represent this sentence for searching relevant passages: "),
the `e5` family (`query: ` / `passage: `) and `snowflake-arctic-embed`.

Pros
- More teams get the quality gain without setting variables.

Cons
- Each entry must be checked against the model card; some families change
  prefixes between versions (arctic v1 and v2 differ), and a wrong prefix can
  hurt results.
- Name matching by substring can catch unintended models; needs care with
  short names like `e5`.

## 5. Spike: pure-Go embedder

Half a day: load `bge-small-en-v1.5` weights (safetensors) in pure Go, run one
forward pass, and measure time per lesson and cosine agreement with vectors
from the reference Python implementation.

Pros
- Answers the only real open question for 6 (is pure Go fast enough?) before
  committing to it.
- Cheap to throw away.

Cons
- Half a day that produces a number, not a feature.

Decision rule: continue to 6 if a 300-token lesson embeds in about a second or
less on a typical laptop and agreement is above 0.999.

## 6. Built-in pure-Go embedder

Run an embedding model inside tm, with no Ollama or endpoint, in pure Go. Proposed model: `bge-small-en-v1.5` (33M
parameters, 384 dimensions, MIT licence, about 65 MB in fp16), chosen over
`nomic-embed-text` because it is plain BERT and four to five times cheaper.

Shape:
- `internal/model`: WordPiece tokenizer, safetensors loader, fp16 conversion,
  BERT forward pass with goroutine-parallel matrix multiplies, mean pooling.
- `tm model pull` downloads weights to `~/.team-memory/models/`, checked
  against a SHA-256 pinned in the code. `TM_EMBED_MODEL_PATH` for machines
  that can't reach Hugging Face.
- Precedence: `TM_EMBED_URL` if set, else the built-in model if its weights
  are present, else keyword-only. Never download on first search.
- Test against committed reference vectors; skipped when weights are absent.

Pros
- Semantic search with nothing else to install: one binary plus one command.
- Works offline and on locked-down machines (with `TM_EMBED_MODEL_PATH`).
- Lesson text never leaves the machine.
- Keeps tm a single static Go binary with no cgo.

Cons
- Largest piece of the project: roughly 800–1,200 lines of numerical code
  that the team maintains.
- Pure Go has no SIMD: a first build of 200 lessons takes minutes (cached
  afterwards), far slower than Ollama.
- Smaller model than the default; somewhat lower quality than
  `nomic-embed-text` (BM25 fusion narrows the gap for short lessons).
- Subtle numerical bugs are possible; the reference-vector test guards this.

## 7. Python embedder sidecar recipe

A documented ~30-line Python script using `fastembed` (ONNX, no PyTorch) that
serves `/v1/embeddings` locally. tm uses it like any other endpoint.

Pros
- Near-Ollama speed and any model fastembed supports, with no change to tm.
- Good fit for teams already using Python and `uv`.

Cons
- Another process to run, like Ollama; not batteries included.
- A script in the README is something the project has to keep working.

## 8. Rewrite tm in Python (rejected)

Considered because Python could run the model in-process with existing
libraries and has an official MCP SDK.

Why rejected
- tm runs in session hooks, CI lint jobs and every developer's machine; a
  single static binary with millisecond startup suits that better than a
  Python environment with ~0.5–1 s startup plus model load.
- Install size grows from about 10 MB to 100 MB+ (1–2 GB with PyTorch), and
  the dependency tree needs security review.
- Model weights still need a download, so the main gap isn't closed.
- The endpoint design already lets Python serve embeddings where wanted (7).

Revisit if semantic search becomes the core of the product rather than an
optional layer. Rust, which avoids most of these costs, is weighed in 9 and 10.

## 9. Rust embedder sidecar

A small `tm-embed` binary in Rust that runs an embedding model in-process with
Hugging Face's `candle` and `tokenizers` crates and serves `/v1/embeddings` on
localhost. tm uses it like any other endpoint, with no change to tm. Same
model choice, `tm-embed pull` for weights, and reference-vector test as 6.

Pros
- Fast: `candle` has SIMD matrix kernels, so lessons embed in milliseconds,
  close to Ollama, without the pure-Go speed problem of 6.
- Pure Rust, no C++ runtime: one static binary, like tm.
- Self-contained (a few hundred lines) and useful on its own.
- The part of tm where Rust has a real technical advantage, so it is the
  cheapest honest test of Rust for this project (see 10).
- A good first Rust project for the maintainer: crates, error handling, a
  little async, and building and releasing a binary.

Cons
- Two binaries to build, release and install, and a process to start.
- A second language and toolchain in the project, with its own CI.
- Weights still need a download, as with every option.

Replaces 5 and 6 as the suggested route to built-in embeddings, unless keeping
tm a single Go binary matters more than speed.

## 10. Port tm to Rust

Rewrite tm (about 2,900 lines of Go including tests) in Rust as one binary
with the embedder built in.

Weighed against Go once the dependency rule is relaxed, which removes Rust's
main drawback (a small standard library forcing many crates on a
zero-dependency project):

Pros
- One fast binary with built-in embeddings; nothing else to install.
- Stronger compile-time correctness guarantees.
- Official MCP SDK (`rmcp`).
- The maintainer is learning Rust and would contribute more actively. For a
  project's long-term health, sustained maintenance matters more than most
  technical differences.
- The codebase is small, so the port is weeks of part-time work, not months.

Cons
- Most of tm (files, parsing, CLI, JSON-RPC) gains nothing technical from
  Rust; Go already fits it well.
- Features stop while porting; learning while porting slows it further and
  early code will be less idiomatic.
- Slower compiles; harder for other contributors to pick up than Go.
- `rmcp` is async (tokio), extra complexity for a stdio tool.
- YAML crates are less settled: the most-used one, `serde_yaml`, is archived.

Decide after 9, with three questions:
1. Is the maintainer productive in Rust and enjoying it?
2. Is `tm-embed` fast and accurate (reference vectors agree above 0.999)?
3. Are two binaries awkward enough to justify one?

Port only if all three are yes. Do it in steps. The MCP tests already drive
the server with JSON-RPC lines and check the responses; adapted to run the
`tm serve` binary instead of calling `Serve` in-process, they become a
language-neutral conformance suite: run them against the Rust binary until it
behaves exactly like the Go one.
