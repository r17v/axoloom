---
title: Identity & Passkey Auth Spec
project: identity-auth
status: Active
tags:
  - auth
  - security
  - passkeys
---

# Identity & Passkey Auth Spec

Defines session issuance and token verification for the Acme Platform. Connects to [[Checkout Architecture]] and [[Personal Engineering Journal]].

> [!important] Permanent Auth Guardrails
> 1. Validate WebAuthn assertions inside `VerifyPasskeyAssertion` before minting short-lived JWTs in `IssueSessionToken`.
> 2. Persist revocation records in `auth_sessions` so revoked tokens fail closed immediately.

## Core Symbols

- Controller route `AuthController` exposes `/api/auth/verify` and `/api/auth/session`.
- Service methods `VerifyPasskeyAssertion` and `IssueSessionToken` read and write `auth_sessions` and `users`.
