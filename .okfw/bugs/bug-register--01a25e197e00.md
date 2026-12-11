---
x-okfw-id: "01a25e19-7e00-7385-8af2-baba518554a7"
title: "Bug register"
type: "Register"
tags:
  - "bugs"
x-okfw-created: "2026-12-09T21:57:38-06:00"
x-okfw-timestamp: "2026-12-09T21:57:38-06:00"
description: "Each upstream bug that can apply to Nomad 1.6.1, with its priority and state."
---

# Bug register

## Scope

This register lists the upstream bugs that can apply to Nomad 1.6.1. Phase 2c fills it.

## Sources

- The "BUG FIXES" lines of the upstream changelog for 1.6.2 and later.
- `hashicorp/nomad` bug issues that report 1.6.x or earlier.

## Rules

- Obey [ADR-0001](/decisions/adr-0001-hard-fork-and-clean-room-policy--01a25e197e25.md). Read the issue text and the changelog line only.
- A bug is valid only when a regression test shows the bug on the trunk.
- Priorities: 1 data loss, 2 scheduler correctness, 3 crash or deadlock, 4 resource leak, 5 wrong output, 6 cosmetic.

## Register

| Reference | Component | Priority | Group | State |
|---|---|---|---|---|
| Local: `TestHTTP_FreshClientAllocMetrics` fails under load (Phase 0) | `command/agent` metrics test | 6 | fix | fixed in Phase 0: the test ran in parallel, but go-metrics uses one global sink |
| Local: `TestLogmon_Start_restart` fails under load, passes on a rerun (Phase 0) | `client/logmon` test | 6 | to triage | open |
| Local: `TestHTTP_Alloc_Port_Response` fails under load, passes on a rerun (Phase 0) | `command/agent` test | 6 | to triage | open |
| Local: `TestServer_Reload_VaultConfig` fails one time in two, alone (Phase 1) | `command/agent` test | 6 | to triage | open |
| Local: `TestEquivalentToHCL1` fails at `515895c`: HCL1 and HCL2 give different template `Uid`, `Gid` and constraint `RTarget` values (Phase 1) | `jobspec2` test | 6 | deletion | closed: Phase 2 removed HCL1 and this test. The `quick` group now has `jobspec2`, and `verify` runs `missing` |
| Local: `TestChecker_Do_TCP/tcp_ok` fails under load, passes on a rerun (Phase 1) | `client/serviceregistration/checks` test | 6 | fix | closed: Phase 2 removed the client service checks and this test (ADR-0007). Before that, a fix in Phase 2 used `127.0.0.1`, because the host had no `localhost` line in `/etc/hosts` |
| Local: `TestIntegration_Command_RoundTripJob` hangs when the Docker job does not become healthy: `job run` follows the deployment and has no time limit (Phase 2) | `command` test | 3 | fix | fixed in Phase 2: the test runs `job run -detach`, and each CLI command stops after 2 minutes |
| Local: `TestTracker_Succeeded_PostStart_Healthy` fails under load, passes on a rerun (Phase 2) | `client/allochealth` test | 6 | to triage | open |
| Local: `TestConsul_Connect` fails under load, passes on a rerun (Phase 2) | `command/agent/consul` test | 6 | to triage | open |
| Local: `TestJobDispatchCommand_ACL/dispatch-job_allowed_and_can_monitor_eval_with_read-job` fails in a full run of `command` (Phase 2) | `command` test | 6 | to triage | open |
| Local: `TestVarPutCommand_KeyWarning/one_good_two_bad` fails in a full run of `command` (Phase 2) | `command` Variables test | 6 | deletion | closed: Phase 2 removed Variables and this test |
| Local: about 193 `command` tests stop their server with `defer` before their parallel subtests start (Phase 1) | `command` tests | 6 | fix | worked around: `scripts/test.sh` sets `CI=true`, as Nomad 1.6.1 CI did. Then `ci.Parallel` does not run them in parallel |
| Local: the `hostname` of a group network has no effect after the Docker removal (Phase 2) | `client/allocrunner` network hook | 5 | to triage | open: only the Docker driver set the hostname, through the labels of its pause container. Podman v0.5.1 has no `CreateNetwork` |
| Local: `TestNodeDrainWatcher_Update_IsDone` fails under load, passes on a rerun (Phase 2) | `nomad/drainer` test | 6 | to triage | open |
| Local: `TestCoreScheduler_EvalGC_StoppedJob_Reschedulable` fails in a full run of `nomad`, passes alone (Phase 2) | `nomad` core scheduler test | 6 | to triage | open |
| Local: `TestAgent_ForceLeave` fails in a full run of the `api` module, passes alone (Phase 2) | `api` test | 6 | to triage | open |
| Local: `TestKeyring_CRUD` fails one time in a full run of the `api` module (Phase 2) | `api` test | 6 | to triage | open: the first `List` returned index 0, before the leader wrote the bootstrap key. The test does not wait for the key |
| Local: `TestLeader_PeriodicDispatcher_Restore_Evals` fails in a full run of `nomad`, passes alone 8 times (Phase 2) | `nomad` leader test | 6 | to triage | open: the wait at `leader_test.go:535` ends before the condition is true |
| Local: `TestRPC_TLS_Enforcement_RPC` and `TestRPC_TLS_Enforcement_Raft` cases fail in a full run of `nomad`, pass alone 8 times (Phase 2). Under a high load, 19 cases failed in one run, more than the limit of the test rerun 2026-12-11: in one full run of `nomad` the test failed all three tries; the client got `write: broken pipe`, not an error with "certificate". Alone it fails 1 in 6, with and without the TLS cipher change (worktree check). The server writes the RPC error for a bad name and keeps the connection open, so something closes it before the client writes. Find the cause in Phase 2c. | `nomad` RPC TLS test | 6 | to triage | open: with TLS 1.3 the server checks the client certificate after the handshake. The client can get "broken pipe" before the alert, and the test looks only for "certificate" |
| Local: `TestServer_ReconcileMember` fails under load, passes on a rerun (Phase 2). The test reads the Raft configuration before the third server joins (`leader_test.go:1616`). | `nomad` test | 6 | to triage | open |
| Local: `TestDrainer_AllTypes_NoDeadline` fails often: 4 of 5 runs on `515895c` on this machine. The node keeps its drain strategy. The test wrote the client update of the batch allocations directly to the state store, outside Raft. | `nomad` test | 6 | fix: the test sends the update with the `Node.UpdateAlloc` RPC, as a client does; 0 failures in 10 runs | fixed |
| Local: `alloc stop -no-shutdown-delay` and `job restart -no-shutdown-delay` do not send the parameter. `Allocations().Stop` copied the query options into write options without the parameters (Phase 2) | `api` | 5 | fix | fixed in Phase 2: `WriteOptions` has `Params`; `TestSetWriteOptions` checks it. `TestJobRestartCommand_shutdownDelay_reschedule` expected the delay with `-no-shutdown-delay`; it now expects no delay |
| Local: a lost allocation that the scheduler stops has no `lost` record in `AllocStates`. The worker sends only a diff of the allocation, and the state store did not add the record. The scheduler test harness used the full allocation, so the tests did not find it (Phase 2) | `nomad/state` | 5 | fix | fixed in Phase 2: the state store adds the record with the modify time of the diff; `TestStateStore_UpsertPlanResults_StoppedLostState` |
| Local: `api` tests fail when their test server does not start under load. `TestNamespaces_Register` got "Error starting http server" (a port that a different server took first). `TestJobs_PrefixList` and `TestACLPolicies_Info` stopped at the time limit for a leader. All passed on a second run (Phase 2) | `api` test server (`api/internal/testutil`) | 6 | to triage | open: the free port helper can give a port that a different process takes before the agent binds it |
| Local: preemption for a network ask changes the node in the state store. `NodeResources.Comparable` shared the node networks, and `ComparableResources.Copy` shared them too. The preemptor added the bandwidth of each candidate allocation to the node network, so the bandwidth of the node increased in the memory of the server (Phase 2) | `nomad/structs`, `scheduler` | 2 | fix | fixed in Phase 2: both functions copy the networks; `TestNodeResources_Comparable_CopiesNetworks`, `TestComparableResources_Copy_Networks`, and `TestPreemption` checks the node after each case |
| Local: `TestDebug_EventStream` fails one time in a full run of the `command` package. `operator debug` runs for 5 seconds, and the test waits only 10 seconds for it to stop. It passed on a second run (Phase 2) | `command` test (`operator_debug_test.go:969`) | 6 | to triage | open |
| Local: `alloc status` shows `yes` in the `Dynamic` column of the "Allocation Addresses" table for each port, also for a static port. `formatAllocNetworkInfo` writes the value `yes` for all ports. Seen on a dev agent with a group port `static = 25000` (Phase 2) | `command` (`alloc_status.go`) | 5 | fix | open: Phase 2c |
| Local: `TestConsul_Integration` fails one time in a full `zmake verify` run: the script check `httpd-script-check` is `critical`, not `passing`, after the wait. It passed on the rerun and in 6 runs alone (Phase 2) | `command/agent/consul` test (`int_test.go:232`) | 6 | to triage | open |
| Local: `TestAutopilot_RollingUpdate` fails one time in a full run of the `nomad` package. It passed on the rerun and in 3 runs alone (Phase 2) | `nomad` test (`autopilot_test.go`) | 6 | to triage | open |
| Local: `TestWorker_dequeueEvaluation` stopped the `nomad` package at its 30 minute limit. `WaitForLeader` returns before the leader enables the eval broker. The broker drops an evaluation that the test adds before then, and the worker waits for it for ever. The 16 worker tests now wait until the broker is enabled, as other test files do (Phase 2) | `nomad` test (`worker_test.go`) | 6 | fixed in the test | closed |
| Local: `TestHTTP_Alloc_Port_Response` can stop with a panic. It reads the event of each allocation of the job. The scheduler also places an allocation of the job, and that allocation has no reserved port. The test now reads only the events of its own allocation (Phase 2) | `command/agent` test (`event_endpoint_test.go`) | 6 | fixed in the test | closed |
| Local: `TestOperator_SchedulerSetConfiguration` fails one time in a full `zmake verify` run: the test server does not answer on its HTTP port within 10 seconds. It passed on the rerun (Phase 2) | `api` test (`operator_test.go`) | 6 | to triage | open |
| Local: `TestEvalBroker_IntegrationTest` fails one time in a full run of the `nomad` package: the worker cannot ack an evaluation ("Not ready to serve consistent reads"), and the broker counts differ at `eval_broker_test.go:1621`. It passed on the rerun (Phase 2) | `nomad` test (`eval_broker_test.go`) | 6 | to triage | open |
| Local: `checkSubscriptionsAgainstACLChange` reads `subscriptions.byToken` with the broker lock only. `Unsubscribe` writes the map with the subscriptions lock. Go can stop the process on a concurrent map read and write. Found with the race detector in `TestEventBroker_AllNamespaces_ACL` (Phase 2b) | `nomad/stream` | 3 | fixed: `subscriptions.tokens` copies the keys with the lock | closed |
| Local: `TestEventStream_RegionForward` fails in 2 of 5 runs of the `TestEventStream` tests, also without the Phase 2b changes. It passes alone (Phase 2b) | `nomad` test (`event_endpoint_test.go`) | 6 | to triage | open |
| Local: `TestTracker_ConsulChecks_SlowCheckRegistration` failed once in the quick group and passed on rerun (Phase 2b) | `client/allochealth` test | 6 | to triage | open |
| Local: `TestHTTPServer_Limits_OK` (case `5-tls-true-timeout-0-limit-2`) failed once under load and passed on rerun (Phase 2b) | `command/agent` test | 6 | to triage | open |
| Local: `TestEvalEndpoint_Dequeue_WaitIndex_Eval` failed once in the `nomad` group and passed on rerun (Phase 2b) | `nomad` test | 6 | to triage | open |
| Local: `TestEvent_Stream` (`api`) failed once and passed on rerun. The test server did not start in time (`server.go:314`), so the test did not reach the stream code (Phase 2b) | `api` test harness | 6 | to triage | open |
| Local: `TestRegionsList` (`api`) failed once and passed on rerun. The test server did not start in time (`server.go:314`) (Phase 2b) | `api` test harness | 6 | to triage | open |
| Local: `TestSearch_PrefixSearch` (`api`) failed once and passed on rerun. The test server did not start in time (`server.go:314`) (Phase 2b) | `api` test harness | 6 | to triage | open |
| Local: `TestWatcher_FailDeployment_Running` failed once and passed on rerun: `watchersCount` was 0, not 1, right after `FailDeployment`. The watcher can stop the deployment before the check (Phase 2b) | `nomad/deploymentwatcher` test | 6 | to triage | open |
| Local: `TestOperator_MetricsSummary` (`api`) failed once and passed on rerun. It expects a gauge right after the test server starts, but the metrics interval can still be empty (Phase 2b) | `api` test | 6 | to triage | open |
