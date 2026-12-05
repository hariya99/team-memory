---
title: Postgres pool exhaustion shows up as random request timeouts under load
type: gotcha
status: active
domain: database
tags: [postgres, pool, timeouts, pgbouncer, performance]
when: "Requests time out or the database seems to drop connections during traffic spikes"
owner: "@lee"
author: "@lee"
approved_by: "@lee"
created: 2026-09-14
review_by: 2027-03-14
---

## Lesson

Check `pool_wait_count` on the dashboard before blaming the network. The fix is
almost always a long transaction holding a connection (look for HTTP calls inside
a transaction), not a bigger pool.

## Why

The pool is sized to stay under PgBouncer's limit of 200 server connections across
all pods. Raising it per pod made things worse twice.
