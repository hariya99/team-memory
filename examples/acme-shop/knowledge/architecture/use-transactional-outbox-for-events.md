---
title: Use the transactional outbox for domain events
type: decision
status: active
domain: architecture
tags: [events, kafka, messaging, outbox, consistency]
when: "Emitting events when data changes"
owner: "@sam"
author: "@sam"
approved_by: "@priya"
created: 2026-08-12
review_by: 2027-02-12
evidence: ["ADR-007", "INC-198 lost order events"]
---

## Lesson

Write events to the `outbox` table in the same transaction as the change; the relay
publishes them. Never publish directly from request handlers.

## Why

Publishing after commit lost events whenever a pod died between the commit and the
publish (INC-198). We considered two-phase commit with Kafka and rejected it as too
complex to operate.
