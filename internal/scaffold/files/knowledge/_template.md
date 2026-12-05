---
title: One specific sentence stating the lesson
type: business-rule        # business-rule | decision | gotcha | playbook | reference
status: active             # active | disputed | superseded
domain: billing            # folder name; one domain per area of the system or business
tags: [refunds, finance]
when: "One sentence: the situation in which this lesson applies"
owner: "@github-handle"    # answers questions; reviews changes to this note
author: "@github-handle"
approved_by: "@github-handle"
created: 2026-01-31
review_by: 2026-07-31      # when someone should confirm it is still true
superseded_by:             # ID of the replacing note, when status is superseded
evidence: ["https://github.com/org/repo/pull/123"]
---

## Lesson

What to do, or what to avoid. Be concrete enough that someone new could act on it.

## Why

The reason. This is the most valuable part: business rules, customer commitments,
compliance requirements, past incidents, options that were tried and rejected.

## Example

Optional: a command, snippet, query or real case that shows the lesson applied.
