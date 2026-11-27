---
title: Personal Engineering Journal
project: checkout
status: Active
tags:
  - second-brain
  - study-notes
  - decisions
---

# Personal Engineering Journal

Daily architecture notes, debugging takeaways, and reading highlights woven into [[Checkout Architecture]], [[Identity & Passkey Auth Spec]], and [[Refund & Dispute SOP]].

## Key Design Decisions

- Keeping personal study notes in the same Markdown vault lets AI coding agents recall *why* `CapturePayment` uses integer cents and why `VerifyPasskeyAssertion` enforces strict origin checks without re-explaining context every session.
- Analytics ingestion in `ingest_settlement_batch` reads settled rows from `payment_ledger` and aggregates daily metrics into `daily_revenue_rollup`.
