---
title: Hotfix playbook for production incidents
type: playbook
status: active
domain: releases
tags: [hotfix, release, incident, deploy]
when: "Shipping an urgent fix to production outside the weekly release"
owner: "@lee"
author: "@priya"
approved_by: "@lee"
created: 2026-11-02
review_by: 2027-05-02
---

## Lesson

1. Branch from the release tag, not from `main`.
2. Add a failing test that reproduces the incident first.
3. Get one reviewer from the owning team; skip the full QA pass.
4. Deploy to the canary pool for 15 minutes and watch the error rate.
5. Cherry-pick the fix back to `main` the same day.

## Why

Branching from `main` once shipped half-finished features in a hotfix. Steps 4 and 5
are where the last two hotfixes went wrong.
