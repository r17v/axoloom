---
title: Refund & Dispute SOP
project: checkout
status: In Progress
tags:
  - refunds
  - operations
---

# Refund & Dispute SOP

Operational and engineering rules for full or partial reversals linked to [[Checkout Architecture]].

## Reversal Rules

- Reversals call `IssueOrderRefund` and append a compensating negative row in `payment_ledger` rather than mutating historical capture rows.
- Verify idempotency keys before issuing gateway calls.
