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

## Phase 2c triage of the upstream changelog

The "BUG FIXES" lines of the upstream changelog for 1.6.2 to 2.1.1 have 498 unique lines. The file [upstream-changelog-triage.tsv](upstream-changelog-triage.tsv) has one row for each line, with the verdict, the priority and the evidence in this tree.

- A script closed 150 lines: this fork removed the component, or the line is for Enterprise only. A person checked the matches.
- Four read-only agents triaged the other 348 lines. They read only the changelog text and this tree, and no upstream code, pull request or issue (ADR-0001).

| Verdict | Lines |
|---|---|
| applies | 158 |
| not-in-1.6.1 | 116 |
| removed | 141 |
| not-applicable (Enterprise only) | 22 |
| unclear | 42 |
| not-a-bug | 11 |
| upgrade | 8 |

An agent verdict is not a proof. A row in the register below is a valid bug only when a regression test shows the bug on the trunk. The rows of priority 1 to 3 are in the register. The rows of priority 4 to 6 stay in the data file until Phase 2c gets to them.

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
| Local: `TestRPC_TLS_Enforcement_RPC` and `TestRPC_TLS_Enforcement_Raft` cases fail in a full run of `nomad`, pass alone 8 times (Phase 2). Under a high load, 19 cases failed in one run, more than the limit of the test rerun 2026-12-11: in one full run of `nomad` the test failed all three tries; the client got `write: broken pipe`, not an error with "certificate". Alone it fails 1 in 6, with and without the TLS cipher change (worktree check). The server writes the RPC error for a bad name and keeps the connection open, so something closes it before the client writes. Find the cause in Phase 2c. | `nomad` RPC TLS test | 6 | fix | Fixed in Phase 2c (test only). The server refuses the certificate correctly. With TLS 1.3 the client completes its part of the handshake first, so its next write can fail with "broken pipe" before it reads the alert. The test helpers now read the alert after such a write error. Both tests passed 6 runs in a row. |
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
| Local: `TestClient_SaveRestoreState` (`client`) failed once in a client test run under load: the allocation stayed `pending` after the restore. It passed 3 times alone (Phase 2c). | `client` restore test | 6 | flaky | watch: a timeout under load |
| Local: `TestAPI_OperatorSchedulerGetSetConfiguration` (`internal/testing/apitests`) failed once in the quick group and passed on rerun (Phase 2c). | `api` test | 6 | flaky | watch: a timeout under load |
| Local: `TestLeader_RollRaftServer` failed once in a full run of `nomad` and passed 3 times alone (Phase 2c). | `nomad` leader test | 6 | flaky | watch: a timeout under load |
| Local: `TestTaskRunner_LogmonHook_ShutdownMidStart` failed once while a gate run loaded the machine: `Prestart` returned "plugin is shut down". It passed 11 times with the logmon reattach check and 8 times without it (Phase 2c). | `client` logmon hook test | 6 | flaky | watch: a timeout under load |
| Upstream 1.6.3: `cli: Fixed an unexpected behavior of the 'nomad acl token update' command that could cause a management token to be downgraded to client on update GH-18689` | cli | 1 | fix | Fixed in Phase 2c. `-type` has no default, and the command changes `Global` only when the user gives `-global`. Test: `TestACLTokenUpdateCommand_KeepsUnsetFields`. |
| Upstream 1.7.3: `acl: Fixed auth method hashing which meant changing some fields would be silently ignored GH-19677` | acl | 1 | fix | Fixed in Phase 2c. `SetHash` writes each config field, sorts map keys and separates values. Tests: `TestACLAuthMethod_SetHash_*` (`nomad/structs`). |
| Upstream 1.7.3: `core: Ensure job HCL submission data is persisted and restored during the FSM snapshot process GH-19605` | core | 1 | fix | Fixed in Phase 2c. The snapshot has the new type `JobSubmissionSnapshot` (29). Test: `TestFSM_SnapshotRestore_JobSubmissions`. |
| Upstream 1.8.3: `scaling: Fixed a bug where state store corruption could occur when writing scaling events GH-23673` | scaling | 1 | fix | Fixed in Phase 2c. `UpsertScalingEvent` changes a copy of the stored object and its map. Test: `TestStateStore_UpsertScalingEvent_DoesNotChangeStoredObject`. |
| Upstream 1.10.9: `state: Fixed a potential state store corruption bug in the service/batch scheduler and deployment watcher GH-27548` | state | 1 | fix | Fixed in Phase 2c. `latestStableJob` returns a copy, so `SetAllocHealth` no longer changes the stored job. `AppendStoppedAlloc` copies `AllocStates` before it appends. Tests: `TestWatcher_SetAllocHealth_Rollback_DoesNotChangeStoredJob`, `TestPlan_AppendStoppedAlloc_DoesNotShareStates`. |
| Upstream 1.10.17: `namespaces: Fixed a bug where an invalid replication token could delete namespaces in a federated follower region GH-28552` | namespaces | 1 | fix | Fixed in Phase 2c. Before a delete, replication asks the authoritative region (`ACL.WhoAmI`) whether the replication token is a management token. If not, it deletes nothing. The same fix covers ACL policies and roles. Test: `TestLeader_Replicate_WeakTokenDoesNotDelete`. |
| Upstream 1.10.17: `node pools: Fixed a bug where an invalid replication token could delete node pools in a federated follower region GH-28552` | node pools | 1 | fix | Fixed in Phase 2c. Before a delete, replication asks the authoritative region (`ACL.WhoAmI`) whether the replication token is a management token. If not, it deletes nothing. The same fix covers ACL policies and roles. Test: `TestLeader_Replicate_WeakTokenDoesNotDelete`. |
| Upstream 1.6.2: `client: Ignore stale server updates to prevent GCing allocations that should be running GH-18269` | client | 2 | to fix | suspected: write the test. The triage points to `client/client.go:2319` |
| Upstream 1.6.2: `fingerprint: fix 'default' alias not being added to interface specified by network_interface GH-18096` | fingerprint | 2 | to fix | suspected: write the test. The triage points to `client/fingerprint/network.go:245` |
| Upstream 1.6.2: `scheduler: Fixed a bug where device IDs were not correctly filtered in constraints GH-18141` | scheduler | 2 | to fix | suspected: write the test. The triage points to `scheduler/device.go:117` |
| Upstream 1.6.3: `client: prevent tasks from starting without the prestart hooks running GH-18662` | client | 2 | to fix | suspected: write the test. The triage points to `client/allocrunner/taskrunner/task_runner_hooks.go:183` |
| Upstream 1.6.3: `scheduler: Ensure duplicate allocation indexes are tracked and fixed when performing job updates GH-18873` | scheduler | 2 | to fix | suspected: write the test. The triage points to `scheduler/reconcile_util.go:622` |
| Upstream 1.8.1: `scheduler: Fixed a bug where rescheduled allocations that could not be placed would later ignore their reschedule policy limits GH-12319` | scheduler | 2 | to fix | suspected: write the test. The triage points to `scheduler/reconcile.go:783` |
| Upstream 1.8.3: `networking: The same static port can now be used more than once on host networks with multiple IPs GH-23693` | networking | 2 | to fix | suspected: write the test. The triage points to `nomad/structs/network.go:391` |
| Upstream 1.9.1: `scheduler: fixes reconnecting allocations not getting picked correctly when replacements failed GH-24165` | scheduler | 2 | to fix | suspected: write the test. The triage points to `scheduler/reconcile.go:1146` |
| Upstream 1.9.2: `scheduler: fixed a bug where resource calculation did not account correctly for poststart tasks GH-24297` | scheduler | 2 | to fix | suspected: write the test. The triage points to `nomad/structs/structs.go:3633` |
| Upstream 1.9.4: `scheduler: take all assigned cpu cores into account instead of only those part of the largest lifecycle GH-24304` | scheduler | 2 | to fix | suspected: write the test. The triage points to `nomad/structs/structs.go:3844` |
| Upstream 1.10.0: `scheduler: Fixed a bug that made affinity and spread updates destructive GH-25109` | scheduler | 2 | to fix | suspected: write the test. The triage points to `scheduler/util.go:236` |
| Upstream 1.10.1: `scheduler: Fixed a bug where draining a node with canaries could result in a stuck deployment GH-25726` | scheduler | 2 | to fix | suspected: write the test. The triage points to `nomad/deploymentwatcher/deployment_watcher.go:301` |
| Upstream 1.10.2: `client: Fixed a bug where disconnect.stop_on_client_after timeouts were extended or ignored GH-25946` | client | 2 | to fix | suspected: write the test. The triage points to `client/heartbeatstop.go:94` |
| Upstream 1.10.2: `disconnect: Fixed a bug where pending evals for reconnected allocs were not cancelled GH-25923` | disconnect | 2 | to fix | suspected: write the test. The triage points to `scheduler/reconcile.go:1047` |
| Upstream 1.10.2: `scheduler: Fixed a bug where a node with no affinity could be selected over a node with low affinity GH-25800` | scheduler | 2 | to fix | suspected: write the test. The triage points to `scheduler/rank.go:708` |
| Upstream 1.10.5: `dispatch: Fixed a bug where evaluations were not created atomically with dispatched jobs, which could prevent dispatch jobs from creating allocations GH-26710` | dispatch | 2 | to fix | suspected: write the test. The triage points to `nomad/job_endpoint.go:2037` |
| Upstream 1.10.6: `scheduler: fixes a bug selecting nodes for updated jobs with ephemeral disks when nodepool changes GH-26662` | scheduler | 2 | to fix | suspected: write the test. The triage points to `scheduler/generic_sched.go:849` |
| Upstream 1.10.11: `deployments: reset ProgressDeadline after pausing and do not fail while paused GH-27804` | deployments | 2 | to fix | suspected: write the test. The triage points to `nomad/deploymentwatcher/deployment_watcher.go:433` |
| Upstream 1.10.11: `scheduler: Fixed a bug where preemption of allocations by tasks that require devices could incorrectly fail placement GH-27880` | scheduler | 2 | to fix | suspected: write the test. The triage points to `scheduler/rank.go:400` |
| Upstream 1.10.15: `scheduler: Ensure deployment IDs are not written to an evaluation when the generated deployment is not persisted to state due to plan apply retries GH-28307` | scheduler | 2 | to fix | suspected: write the test. The triage points to `scheduler/generic_sched.go:194` |
| Upstream 1.10.16: `scheduler: Fixed a bug where task groups with  volumes could skip real feasibility checks for allocs after the first placement failure in the same task group GH-28422` | scheduler | 2 | to fix | suspected: write the test. The triage points to `scheduler/stack.go:254` |
| Upstream 1.10.17: `core: Fixed a bug where re-submitting an otherwise unchanged job with a different ACL token created a new job version and deployment GH-26810` | core | 2 | to fix | suspected: write the test. The triage points to `nomad/structs/structs.go:4759` |
| Upstream 2.1.0: `heartbeat: Fix bug allowing node heartbeats to be sent from other nodes GH-28598` | heartbeat | 2 | fix | Fixed in Phase 2c with the node identity fix: `Node.UpdateStatus` accepts only the node itself or a management token (see the CVE register). Test: `TestNode_UpdateStatus_CallerMustBeTheNode`. |
| Upstream 1.6.2: `cli: Fix panic in 'alloc logs' command when receiving empty stdout or stderr log frames GH-17815` | cli | 3 | fix | Fixed in Phase 2c. `printLogFrames` skips a nil frame and stops when both streams close. Test: `TestAllocLogs_PrintLogFrames_EmptyFrames`. |
| Upstream 1.7.0: `api: Fix panic in 'Allocation.Stub' method when 'Job' is unset GH-19115` | api | 3 | fix | Fixed in Phase 2c. `Stub` checks the job, its type and its version for nil. Test: `TestAllocation_Stub_NoJob` (`api`). |
| Upstream 1.7.0: `cli: Fixed a bug where the 'operator client-state' command would crash if it reads an allocation without a task state GH-18996` | cli | 3 | fix | Fixed in Phase 2c. The command shows a task with no local state or task handle, and an allocation with no job or task group. Test: `TestOperatorClientStateCommand_NoTaskState`. |
| Upstream 1.7.5: `exec: Fixed a bug in 'alloc exec' where closing websocket streams could cause a panic GH-19932` | exec | 3 | to fix | suspected: write the test. The triage points to `command/agent/alloc_endpoint.go:564` |
| Upstream 1.7.6: `client: Fixed a bug where corrupt client state could panic the client GH-19972` | client | 3 | fix | Fixed in Phase 2c. `getAllAllocations` reports an entry with no allocation as an error. Test: `TestBoltStateDB_GetAllAllocations_NilAlloc`. |
| Upstream 1.8.2: `server: Fixed a bug where expiring heartbeats for garbage collected nodes could panic the server GH-23383` | server | 3 | fix | Fixed in Phase 2c. `invalidateHeartbeat` returns when the node no longer exists. Test: `TestHeartbeat_InvalidateHeartbeat_GCedNode`. |
| Upstream 1.8.15: `encrypter: Fixes a bug where waiting for the active keyset wouldn't return correctly` | encrypter | 3 | fix | Fixed in Phase 2c. The `break` in the wait loop of `SignClaims` left only the `select`. When the key arrived, the loop continued to the timeout and returned an empty token with no error. The new `waitForActiveKeySet` returns as soon as it has the key. Test: `TestEncrypter_SignClaims_WaitsForKey`. |
| Upstream 1.9.4: `executor: validate executor on reattach to avoid possibility of killing non-Nomad processes GH-24538` | executor | 3 | fix | Fixed in Phase 2c. go-plugin v1.4.10 sends SIGKILL to the stored PID when it cannot connect to the stored socket (`client.go:832-837`). After a host restart, that PID can belong to any process. `ReattachToExecutor` now first checks that `/proc/<pid>/cmdline` is the executor of this task (subcommand `executor`, same log file). Tests: `TestReattachToExecutor_DoesNotKillOtherProcess` (failed on the old code: the `sleep` process got SIGKILL), `TestReattachToExecutor_ChecksTheExecutor`, `TestCheckExecutorCmdline`. |
| Upstream 1.9.5: `drivers: validate logmon plugin during reattach GH-24798` | drivers | 3 | fix | Fixed in Phase 2c. The same go-plugin kill as the executor row. The logmon command line has no data for each task, so `LaunchLogMon` checks that the process runs the `logmon` subcommand and that the stored socket accepts a connection. go-plugin kills only when that connection fails. Tests: `TestLaunchLogMon_ReattachDoesNotKillOtherProcess` (failed on the old code), `TestCheckLogmonCmdline`; the existing reattach tests of the logmon hook pass. |
| Upstream 1.9.7: `hcl: Avoid panics by checking null values on durations GH-25294` | hcl | 3 | fix | Fixed in Phase 2c. `decodeDuration` keeps a null duration unset and refuses an unknown value. Phase 5 removes `jobspec2`. Test: `TestParse_NullDuration`. |
| Upstream 1.10.7: `server: Fixed a bug where a large backlog of unblocking evals could cause backpressure on Raft writes GH-27184` | server | 3 | to fix | suspected: write the test. The triage points to `nomad/blocked_evals.go:427` |
| Upstream 1.10.10: `drivers: handle SIGPIPE in executor to handle possible write errors after client restart GH-27825` | drivers | 3 | fix | Fixed in Phase 2c. The Go runtime ends a process that writes to a broken pipe on fd 1 or 2. The executor and logmon (same problem: its logger writes to stderr) now call `sigpipe.Handle`, which uses `signal.Notify`. `signal.Ignore` is not used, because tasks would inherit an ignored SIGPIPE. Tests: `TestHandle_WriteToBrokenPipe` (fails without the handler), `TestHandle_ChildHasDefaultAction` (fails with `signal.Ignore`). |
| Upstream 1.10.13: `client: Fixed a bug where tasks could accidentally get killed mid-restart on template re-render GH-27960` | client | 3 | to fix | suspected: write the test. The triage points to `client/allocrunner/taskrunner/template/template.go:509` |
| Upstream 1.10.15: `client: Fixed a bug where the previous allocation watcher would retry forever when the server returned a permanent error during data migration GH-28191` | client | 3 | fix | Fixed in Phase 2c. `remotePrevAlloc.Wait` and `getNodeAddr` stop at a permanent error (permission denied, token not found, expired or invalid, unknown method) and retry other errors. A migration error stays a soft failure; a wait error fails the prestart of the new allocation. Test: `TestRemotePrevAlloc_PermanentError`. |
