---
x-okfw-id: "01a25e19-7e7e-7907-88c9-85021908b2d9"
title: "ADR-0010: Remove the website and write STE documents"
type: "ADR"
tags:
  - "adr"
x-okfw-created: "2026-12-09T21:57:38-06:00"
x-okfw-timestamp: "2026-12-09T21:57:38-06:00"
description: "The Nomad website goes, and new documents in docs/ obey ASD-STE100."
---

# ADR-0010: Remove the website and write STE documents

**Status:** Accepted
**Date:** 2026-12-09

## Context

The `website/` directory has about 113,000 lines of Nomad documentation. Most pages show HCL and Nomad names, and most sentences do not obey ASD-STE100.

## Decision

- Remove `website/`.
- Write new documentation in Markdown in `docs/`. Obey ASD-STE100.
- Keep design decisions and runbooks in this OKF wiki.

## Consequences

- Most features have no documentation at first. Write a page when a feature is stable.
