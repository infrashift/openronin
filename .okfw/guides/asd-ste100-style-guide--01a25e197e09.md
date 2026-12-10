---
x-okfw-id: "01a25e19-7e09-74cf-9b4a-8684ba6aedf8"
title: "ASD-STE100 style guide"
type: "Guide"
tags:
  - "ste"
  - "docs"
  - "standards"
x-okfw-created: "2026-12-09T21:57:38-06:00"
x-okfw-timestamp: "2026-12-09T21:58:15-06:00"
description: "The ASD-STE100 rules for OpenRonin documents and code comments, and the lexiscope gate."
---

# ASD-STE100 style guide

## Rules

- Write a procedure sentence with a maximum of 20 words. Write a description sentence with a maximum of 25 words.
- Write one instruction in each sentence.
- Use the active voice.
- Use each word only as the dictionary approves it.
- Use the same term for the same thing each time.
- A Go doc comment starts with the name of the identifier.

## Tool

`zmake lint-docs` runs lexiscope. It checks Markdown files, the OKF wiki concepts and the Go comments.

## Technical terms

Add each project technical term to the `--allow-term` list in `scripts/lint-docs.sh`. Examples: allocation, evaluation, isolation, scheduler, namespace, driver, client, server.

## Dictionary

ASD owns the ASD-STE100 dictionary. Do not copy its text into this repository.

Related: [ADR-0011](/decisions/adr-0011-build-system-and-quality-gates--01a25e197e89.md).
