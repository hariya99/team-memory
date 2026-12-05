---
title: Payment webhooks can arrive more than once; dedupe by event ID
type: gotcha
status: active
domain: payments
tags: [webhooks, idempotency, duplicate, stripe]
when: "Writing or changing any handler for payment provider webhooks"
owner: "@sam"
author: "@sam"
approved_by: "@sam"
created: 2026-10-02
review_by: 2027-04-02
evidence: ["INC-231 double-shipped orders"]
---

## Lesson

Store the provider's event ID in `processed_webhooks` inside the same transaction as
the side effect, and return 200 early when it is already there.

## Why

The provider retries on any timeout, so a slow handler sees the same event two or
three times. In incident INC-231 this shipped 40 orders twice.
