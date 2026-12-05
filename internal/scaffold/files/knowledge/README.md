# Team knowledge

Lessons this project's contributors have learned and approved: business rules,
decisions and their reasons, gotchas, and playbooks that worked. Coding agents
search this folder before they start work, so a lesson recorded once helps every
contributor and every session after it.

Managed with [team-memory](https://github.com/hariya99/team-memory).

## How a lesson gets here

1. At the end of a Claude Code session, run `/lesson`.
2. The agent drafts candidates from the session; you keep, edit or drop them and
   add the business context only you know.
3. Approved project lessons are written here and go through a pull request.
4. The domain's code owner (see `.github/CODEOWNERS`) reviews it like code.

You can also write a note by hand: copy `_template.md`.

## Layout

```
knowledge/
  <domain>/<lesson-slug>.md   one lesson per file; the path is its ID
  _template.md                files and folders starting with _ are not indexed
```

## Keeping it true

- **Changed your mind?** Don't edit history away. Write the new lesson and mark
  the old one `status: superseded` with `superseded_by: <new id>`. `/lesson` does
  this for you.
- **Two experts disagree?** Mark the note `status: disputed` and explain both
  views in it. Agents treat disputed notes as open questions.
- **Review dates.** Every note has `review_by`. A weekly CI job lists notes that
  are overdue so their owner can confirm, update or supersede them.
- **No secrets or personal data.** CI blocks anything that looks like a credential.
  Say where a secret lives, not what it is.

## Searching by hand

```sh
tm search "issue a refund for an old order"
tm read billing/refunds-over-30-days-need-finance-approval
tm map
```
