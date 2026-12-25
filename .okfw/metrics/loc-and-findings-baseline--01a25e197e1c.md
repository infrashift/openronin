---
x-okfw-id: "01a25e19-7e1c-7153-b41c-0b1b541bd429"
title: "LOC and findings baseline"
type: "Metric"
tags:
  - "metrics"
  - "loc"
x-okfw-created: "2026-12-09T21:57:38-06:00"
x-okfw-timestamp: "2026-12-09T21:57:38-06:00"
description: "Line counts and lint findings at the start and after each phase."
---

# LOC and findings baseline

## How to measure

Run `scripts/loc-report.sh`. It counts the lines of the files that git tracks.

## Results

| Phase | Commit | Handwritten Go | Go tests | Generated Go | Other text | Binary files | Tracked files |
|---|---|---|---|---|---|---|---|
| Start (Nomad 1.6.1) | `515895c` | 280,793 | 294,206 | 266,719 | 282,782 | 67 | 5,163 |
| End of Phase 1 | `a70dbee` | 262,240 | 286,712 | 11,135 | 147,425 | 37 | 3,187 |
| Phase 2, after the CSI removal | the CSI commit | 229,813 | 255,373 | 9,846 | 15,436 | 21 | 1,699 |
| Phase 2, after the external plugin removal | the dead code commit | 225,743 | 253,160 | 8,134 | 15,140 | 21 | 1,672 |
| End of Phase 2 | `b10c5f6` | 223,116 | 249,779 | 8,134 | 15,275 | 17 | 1,665 |
| End of Phase 2b (the CVE fixes add 566 lines) | `e78cd44` | 223,682 | 250,881 | 8,134 | 15,376 | 17 | 1,679 |
| End of Phase 2c (the bug fixes add 852 lines) | `bdde576` | 224,534 | 254,075 | 8,134 | 16,002 | 17 | 1,731 |
| End of Phase 2d (the two helpers add 725 lines; the executor protobuf code goes) | `e4faedf` | 225,259 | 254,692 | 6,403 | 15,975 | 17 | 1,734 |
| End of Phase 2e (the user namespace rules add 267 lines) | `bb98b80` | 225,526 | 254,892 | 6,403 | 16,018 | 17 | 1,736 |
| End of Phase 3 (the rename changes names only; the test fixes add 24 lines) | `19d1d12` | 225,550 | 255,039 | 6,403 | 16,163 | 17 | 1,739 |
| End of Phase 3b (no Go change; the HashiCorp release files go) | `083157b` | 225,550 | 255,039 | 6,403 | 16,119 | 16 | 1,730 |
| End of Phase 4 (the driver protobuf goes; the new `retry_join` parser, the EC2 metadata client and the subdirectory copy add lines) | `1b2a03e` | 225,802 | 255,972 | 1,600 | 14,754 | 16 | 1,739 |
| End of Phase 4b (the slog helpers add lines; the split functions add 600 lines) | `ddfa4d2` | 226,915 | 256,325 | 1,600 | 14,787 | 16 | 1,747 |
| End of Phase 5 (HCL2, HIL, `hclspec` and `cty` removed; CUE and JSON parsers and the smoke suite added) | `b984ec0` | 223,719 | 254,193 | 476 | 14,089 | 16 | 1,739 |
| End of Phase 5b (the HCL agent loader, 58 agent flags and the 22 `Merge` functions go; the CUE loader and the token files add lines) | `85990aa` | 221,891 | 252,310 | 476 | 13,588 | 16 | 1,725 |
| End of Phase 5c (the RBD claims, the scheduler and plan checks, the client manager, block mode for QEMU and the fence add lines) | `c03ef38` | 224,506 | 254,290 | 476 | 13,924 | 16 | 1,758 |
| Phase 6, after the Vault token flow removal (ADR-0039) | the ADR-0039 commit | 223,072 | 251,738 | 476 | 14,262 | 16 | 1,776 |
| End of Phase 6 (the key set endpoint, named identities and the JWT login add lines; the Vault token flow goes) | `c330473` | 223,072 | 251,738 | 476 | 14,330 | 16 | 1,777 |
| Phase 7, the audit log (ADR-0041) | the ADR-0041 commit | 223,865 | 252,169 | 476 | 14,469 | 16 | 1,786 |
| End of Phase 7 (the audit log adds lines) | `407aea0` | 223,866 | 252,180 | 476 | 14,473 | 16 | 1,786 |
| Phase 8, non-voting servers (ADR-0042) | the ADR-0042 commit | 223,976 | 252,421 | 476 | 14,585 | 16 | 1,788 |
| End of Phase 8 (the promoter adds lines) | `e49a2cc` | 223,976 | 252,421 | 476 | 14,585 | 16 | 1,788 |
| Phase 9, quotas and admission policies (ADR-0043, ADR-0044) | the ADR-0044 commit | 227,690 | 253,606 | 476 | 14,955 | 16 | 1,820 |
| End of Phase 9 | `da511cb` | 227,690 | 253,606 | 476 | 14,955 | 16 | 1,820 |
| Phase 5c leftovers, fence of orphaned RBD claims (ADR-0045) | the ADR-0045 commit | 228,435 | 254,138 | 476 | 15,090 | 16 | 1,829 |
| Phase 5c step 7, Ceph test cluster and map output fix (ADR-0023) | the step 7 commit | 228,445 | 254,181 | 476 | 15,362 | 16 | 1,833 |
| Phase 2e root checks, and the Connect fixes (ADR-0024) | the root checks commit | 228,474 | 254,736 | 476 | 15,770 | 16 | 1,839 |
| Phase 2e bridge network check in place of the Consul test (ADR-0024) | the bridge check commit | 228,474 | 254,680 | 476 | 15,760 | 16 | 1,839 |
| Phase 10, step 1 (OpenMiso and Miso Template) | the step 1 commit | 227,980 | 254,201 | 476 | 15,025 | 16 | 1,837 |
| Phase 10, step 2 (the `Miso` names) | the step 2 commit | 227,940 | 254,265 | 476 | 15,073 | 16 | 1,837 |
| Phase 10, step 3 (OpenMiso login, ADR-0046) | the step 3 commits | 227,139 | 253,899 | 476 | 15,406 | 16 | 1,849 |
| End of Phase 10 | `e827de8` | 227,139 | 253,899 | 476 | 15,406 | 16 | 1,849 |
| Phase 12, the `rbd_volume` ACL rule (ADR-0048) | the ADR-0048 commit | 227,376 | 254,606 | 476 | 15,749 | 16 | 1,863 |
| Phase 13, dynamic host volumes (ADR-0049) | the ADR-0049 commit | 232,331 | 256,872 | 476 | 16,105 | 16 | 1,905 |
| Phase 15, OpenMiso tokens of tasks and services and their refresh (ADR-0050, ADR-0051) | the ADR-0051 commit | 232,861 | 257,061 | 476 | 16,384 | 16 | 1,909 |
| Phase 17, the gateway entries with a login token (ADR-0052) | the ADR-0052 commit | 233,147 | 257,327 | 476 | 16,710 | 16 | 1,914 |
| Phase 19, the gateway token without `mesh:write` (OpenMiso ADR-0037) | the Phase 19 commit | 233,147 | 257,357 | 476 | 16,763 | 16 | 1,914 |
| Phase 21, HTTP request bodies refuse unknown fields (ADR-0053) | the ADR-0053 commit | 233,173 | 257,446 | 476 | 16,841 | 16 | 1,915 |
| Phase 23, low ports in group networks (ADR-0054) and each postrun hook runs | the Phase 23 commit | 233,266 | 257,532 | 476 | 16,918 | 16 | 1,917 |
| Phase 25, Envoy drain strategy (ADR-0055) | the Phase 25 commit | 233,274 | 257,631 | 476 | 17,015 | 16 | 1,918 |
| Phase 27, the TLS expiry metrics | the Phase 27 commit | 233,453 | 257,886 | 476 | 17,084 | 16 | 1,923 |
| Phase 29, the end of stdin in `alloc exec` | the Phase 29 commit | 233,479 | 257,969 | 476 | 17,102 | 16 | 1,924 |
| Phase 31, a job starts again after a stop or a purge | the Phase 31 commit | 233,496 | 258,193 | 476 | 17,159 | 16 | 1,926 |
| Phase 33, a sysbatch job runs again after a stop | the Phase 33 commit | 233,534 | 258,257 | 476 | 17,174 | 16 | 1,926 |

Phase 1 removed 18,553 lines of handwritten Go (6.6%), 255,584 generated lines (codecgen) and 1,976 files.

Phase 2 removed 39,124 lines of handwritten Go (14.9% of the Phase 1 end), 36,933 lines of Go tests and 1,522 files. Since the fork, OpenRonin has 57,677 fewer lines of handwritten Go (20.5%).

## semscope findings (nasa-p10 and the `.semscope` overlay)

Run: `semscope scan -r nasa-p10 -r .semscope --fail-level none .` on commit `515895c`, with Go 1.27.5.

| Rule | Severity | Start |
|---|---|---|
| 01 no goto or recursion | error | 110 |
| 02 bounded loops | error | 342 |
| 03 no dynamic allocation | warning | 3,488 |
| 04 short functions | error | 644 |
| 05 assertion density | error | 33 assertions in 11,284 functions |
| 06 smallest scope | error | 767 |
| 07 checked returns | error | 399 |
| 09 pointer indirection | error | 309 |
| 10 zero warnings | error | 9 |

## govulncheck (reachable vulnerabilities)

| Phase | Main module | `api` | `tools` |
|---|---|---|---|
| Start, Go 1.27.5 | 40 (17 modules) | 1 | 0 |
| End of Phase 2b | 32 | 0 | 0 |
| End of Phase 4 (strict gate) | 0 | 0 | 0 |

## whac (secret findings in the work tree)

| Phase | Findings | Critical |
|---|---|---|
| Start | 1,422 | 20 (test keys, demo keys, example keys in the docs site) |
