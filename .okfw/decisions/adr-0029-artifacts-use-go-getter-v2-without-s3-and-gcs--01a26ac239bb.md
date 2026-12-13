---
x-okfw-id: "01a26ac2-39bb-7670-9e8e-702962b188f1"
title: "ADR-0029: Artifacts use go-getter v2 without S3 and GCS"
type: "ADR"
tags:
  - "adr"
  - "artifacts"
  - "security"
  - "dependencies"
x-okfw-created: "2026-12-12T08:57:23-06:00"
x-okfw-timestamp: "2026-12-12T08:57:23-06:00"
description: "Artifacts use go-getter v2 with http, https, git and hg. OpenRonin copies the artifact subdirectory itself (CVE-2025-8959)."
---

# ADR-0029: Artifacts use go-getter v2 without S3 and GCS

# ADR-0029: Artifacts use go-getter v2 without S3 and GCS

**Status:** Accepted
**Date:** 2026-12-12

## Context

OpenRonin 1.6.1 code uses go-getter v1.7.0. Six go-getter advisories apply to it (see the [CVE register](/security/cve-register--01a25e197df7.md)). go-getter v1.8.10 fixes all of them. But v1.8.10 uses the AWS SDK v2 and a new Google Cloud Storage client. The `ronin` binary grows from 91.5 MB to 127.9 MB.

go-getter v2 (MPL-2.0, v2.2.6) keeps the S3 and GCS getters in separate modules. The v2 release notes and the advisories give this state for v2.2.6:

| Advisory | State in v2.2.6 |
|---|---|
| CVE-2024-3817 | v2 does not ask the remote for its default branch. The code that had the bug is not in v2. |
| CVE-2024-6257 | Fixed in v2.2.3. |
| CVE-2025-8959 | Not fixed. v2 copies a subdirectory (`//sub`) that is a link to a directory out of the download. |
| CVE-2026-4660 | The advisory says that v2 is not affected. |
| CVE-2026-88922 | Fixed in v2.2.4. |
| CVE-2026-19585 | Fixed in v2.2.5. |

## Decision

- The client and the CLI use go-getter v2.2.6 with the http, https, git and hg getters. The CLI also has the file getter for local job files.
- OpenRonin does not get `s3::` or `gcs::` sources. Use an https URL, for example a presigned URL.
- Remove the `gcs_timeout` and `s3_timeout` settings of the `artifact` block. A configuration that has them does not load.
- For CVE-2025-8959, OpenRonin does the subdirectory step itself. It downloads the whole source to a temporary directory in the task directory. Then `copySubdir` copies the subdirectory through `os.Root`. It refuses a link at each level and a path out of the download.

## Consequences

- The binary is 88.1 MB, smaller than before.
- A job with an S3 or GCS artifact fails at download.
- OpenRonin keeps the subdirectory fix until go-getter v2 has one.
- The OpenBao client module ([ADR-0026](/decisions/adr-0026-use-the-openbao-client-module--01a261216ab3.md)) is a separate change.
