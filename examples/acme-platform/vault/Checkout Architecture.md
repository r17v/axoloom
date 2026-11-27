---
title: Checkout Architecture
project: checkout
status: Active
tags:
  - architecture
  - billing
  - ledger
---

# Checkout Architecture

Defines the idempotent payment capture pipeline for the Acme Platform. Related policy: [[Refund & Dispute SOP]].

> [!important] Permanent Checkout Guardrails
> 1. Store all monetary values as integer minor units (`int64` cents), never floating-point numbers.
> 2. Every capture inside `CapturePayment` must write a balanced row to `payment_ledger` within the same transaction.

## Execution Flow

1. Incoming HTTP `POST /api/checkout/capture` enters `HandleCaptureOrder`.
2. `HandleCaptureOrder` validates request idempotency keys and calls `CapturePayment`.
3. `CapturePayment` persists entries into `payment_ledger` and emits settlement receipts.

```mermaid
flowchart LR
    Client["Client Checkout"] --> Route["HandleCaptureOrder"]
    Route --> Core["CapturePayment"]
    Core --> DB["payment_ledger"]
```
