---
title: Publish domain events right after the database commit
type: decision
status: superseded
domain: architecture
tags: [events, kafka, messaging]
when: "Emitting events when data changes"
owner: "@sam"
author: "@sam"
approved_by: "@sam"
created: 2026-03-01
review_by: 2026-09-01
superseded_by: architecture/use-transactional-outbox-for-events
---

## Lesson

Call `events.publish()` immediately after `tx.commit()`.

## Why

Simplest option at the time.
