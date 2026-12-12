---
x-okfw-id: "01a26967-26b3-7684-b5bd-c0ce37ae17e0"
title: "Go 1.27 language version: loop variables and GODEBUG"
type: "note"
tags:
  - "go"
x-okfw-created: "2026-12-12T02:38:17-06:00"
x-okfw-timestamp: "2026-12-12T02:38:37-06:00"
description: "The effects of go 1.27 in go.mod on loop variables, GODEBUG defaults and vet."
---

# Go 1.27 language version: loop variables and GODEBUG

## Summary

Phase 4 step 1 changes the `go` line of `go.mod` and `api/go.mod` from 1.20 to 1.27. The `go` line sets two things:

- The loop variable rule of Go 1.22: each iteration of a `for` loop has its own variable.
- The default of each GODEBUG setting that changed between Go 1.21 and Go 1.27.

This page records the check of both. The toolchain was already Go 1.27.5 before the change.

## Loop variables

`go build -gcflags=<module>/...=-d=loopvar=2` lists each loop that the new rule changes.

- Code that is not a test: 7 loops. Only `iface` in `client/fingerprint/network.go` goes to the heap, and `Addrs` only reads it. In the other 6 loops, each closure runs in the same iteration (`t.Run`, `must.Wait`, `sort.Slice`), or the code uses a pointer at once. The in-place loop in `scheduler/util.go` changes `i` through a pointer. Go copies the variable to the next iteration before the `i++` step, so the result is the same.
- Tests: 36 loop variables go to the heap. The full test run found no change.

## GODEBUG settings

Go 1.27 removed `asynctimerchan`, `tls10server`, `tlsrsakex`, `tls3des`, `tlsunsafeekm`, `x509keypairleaf` and `gotypesalias`. Their new behaviour applied before the change, with the old `go` line.

The change to 1.27 sets these settings to the new value. Source: `internal/godebugs/table.go` of Go 1.27.5.

| Setting | Go | Effect on OpenRonin |
|---|---|---|
| `httpmuxgo121` | 1.22 | The HTTP mux redirects a path with an empty segment and keeps the method. Go 1.21 changed the method to GET. `TestJobs_ScaleInvalidAction` changed from 404 to 400. No pattern uses `{name}` or a method, so the routes do not change. |
| `panicnil` | 1.21 | `panic(nil)` gives a `*runtime.PanicNilError`, and `recover()` returns it. No effect found. |
| `httplaxcontentlength` | 1.22 | The server refuses an empty `Content-Length` header. |
| `httpservecontentkeepheaders`, `httpservecontentmaxranges` | 1.23, 1.26 | Smaller changes to `http.ServeContent`. |
| `httpcookiemaxnum`, `urlmaxqueryparams` | 1.24 | Limits on the number of cookies and query values. |
| `multipathtcp` | 1.24 | A listener uses Multipath TCP when the kernel allows it. A client that does not use it connects with TCP. |
| `randseednop` | 1.24 | `rand.Seed` does nothing. No first-party code calls it. |
| `rsa1024min` | 1.24 | RSA keys of fewer than 1024 bits are refused. The test certificates use larger keys. |
| `tlsmlkem`, `tlssecpmlkem` | 1.24, 1.26 | TLS offers the post-quantum key exchanges. No code sets `CurvePreferences`. |
| `tlssha1` | 1.25 | TLS 1.2 refuses SHA-1 signatures. |
| `x509negativeserial`, `x509usepolicies`, `x509rsacrt`, `x509sha256skid` | 1.23 to 1.25 | Stricter certificate parse and check. `ronin tls` certificates get a SHA-256 subject key ID. |
| `x509sslcertoverrideplatform` | 1.27 | Not used on Linux. |
| `containermaxprocs`, `updatemaxprocs` | 1.25 | `GOMAXPROCS` obeys the CPU limit of the cgroup and follows changes. `ronin-executor` and `ronin-logmon` run in the cgroup of the task, so they use the CPU limit of the task. |
| `cryptocustomrand` | 1.26 | The crypto functions ignore a custom random reader. No effect on the tests. |
| `urlstrictcolons` | 1.26 | `url.Parse` refuses a host with a wrong colon. |
| `decoratemappings`, `tracebacklabels` | 1.25, 1.27 | Diagnostic output only. |
| `gotestjsonbuildtext` | 1.24 | `go test -json` only. |

## vet

The `go` line also turns on the printf check of Go 1.24: a format string must be a constant. It found 17 calls. Two were real bugs. An offset in `client/allocdir` printed as a quoted character (`%q` with an `int64`). The Podman driver used the error text of a container as a format string.
