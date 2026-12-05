---
title: Refunds on orders older than 30 days need finance approval
type: business-rule
status: active
domain: billing
tags: [refunds, finance, approval, orders]
when: "Changing refund logic, or a support request asks for a refund on an old order"
owner: "@priya"
author: "@sam"
approved_by: "@priya"
created: 2026-11-20
review_by: 2027-05-20
evidence: ["https://github.com/acme/shop/pull/412"]
---

## Lesson

The API must not auto-approve a refund when the order is more than 30 days old.
Create the refund with `status=pending_finance` and let the finance queue approve it.

## Why

Card networks charge a higher dispute fee after 30 days, and our auditors require a
second person to sign off on those refunds. This rule comes from the 2025 audit, not
from the code, which is why it keeps getting "simplified" away.

## Example

`RefundService.create(order, amount)` checks `order.paid_at < now - 30d` and routes to
`FinanceQueue` instead of `PaymentGateway.refund`.
