// SPDX-License-Identifier: MPL-2.0

// Package scheduler finds the nodes for the allocations of a job. A server
// worker gives an evaluation to a scheduler. The scheduler compares the job
// with its allocations and makes a plan of allocations to place, update and
// stop. The leader applies the plan.
package scheduler
