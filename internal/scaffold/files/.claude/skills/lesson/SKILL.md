---
name: lesson
description: Capture what went well or what was learned in this session as a reviewed lesson in team memory. Use when the user runs /lesson, says "remember this for the team", "record this", "save this lesson", or at the end of a session in which something worth keeping was learned.
---

# Record a lesson

Team memory only holds lessons a person has approved. Your job is to draft
candidates; the user decides what is worth keeping and supplies the business
context you cannot see. Never write a note the user has not approved word for word.

## 1. Draft candidates

Look back over this session and pick at most three candidates. Good candidates:

- a **business rule** the code does not explain (a compliance reason, a customer
  commitment, a pricing or approval rule)
- a **decision** and the reason for it, including options that were rejected
- a **gotcha**: something that looked right but broke, and how to tell
- a **playbook**: steps that worked and should be repeated
- a **reference**: where something lives or who to ask

Skip anything the code, its tests or its README already make obvious, anything
true only for this one task, and anything that did not actually work.

Before drafting, call the team-memory `search` tool for each candidate. If a note
already covers it, propose an update that supersedes that note rather than a duplicate.

## 2. Ask the user

Show each candidate in this shape and ask the user to approve, edit or drop it:

```
Title:   <one specific sentence stating the lesson>
Type:    business-rule | decision | gotcha | playbook | reference
Domain:  <area, e.g. billing>
When:    <one sentence: the situation in which this applies>
Lesson:  <what to do or avoid, concretely>
Why:     <the reason: ask the user for business context you do not know>
Example: <optional command, snippet or case>
Evidence:<PR, issue, incident or doc links, if any>
```

Then ask, in one message:

1. Which candidates to keep, and any edits. Ask directly for the "why" when the
   reason is business knowledge you cannot infer.
2. Whether each kept lesson is **personal** (only for them, stays on this machine)
   or **project** (shared with every contributor through a pull request).
3. For project lessons: their GitHub handle as the approver, and who owns the
   domain if not them.

Also ask what went well in the session that is worth repeating; that is often the
most useful lesson and the one you are least likely to spot yourself.

## 3. Write approved lessons

For each approved lesson, call the team-memory `propose` tool with the exact
approved text. Set `approved_by` to the user's handle for project lessons, and
`supersedes` when it replaces an older note.

Never put secrets, credentials, customer data or personal information in a lesson.
Say where a secret lives instead ("the key is in the payments vault"). The tool
refuses text that looks like a credential.

## 4. Share project lessons

Project lessons are files under `knowledge/`. If the user agrees:

1. Create a branch `lessons/<short-topic>` and commit only the new or changed
   files under `knowledge/`, with a message like `lesson: refunds over 30 days need finance approval`.
2. Push and open a pull request (with `gh pr create` if available). The domain's
   code owner reviews it like any other change.

If the user prefers, leave the files uncommitted and tell them where they are.

## 5. Close

Report in one or two lines what was saved where. If you used existing lessons
during the session, call `feedback` for each with whether it helped.
