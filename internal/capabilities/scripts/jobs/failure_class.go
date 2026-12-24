// Package jobs — failure_class.go: the ONE classifier for durable-run failures.
//
// The rules below are derived from the measured taxonomy of the 2026-11-17..20
// window (135 failed job docs, grouped by stage/code/message). They exist for
// one decision only: does a new attempt have any chance of a different outcome?
//
// The durable request is immutable across attempts by construction
// (buildDurableRunRequest returns the persisted run.Request, never a rebuilt
// envelope), so a contract failure CANNOT change on retry. That is why the
// deterministic classes are allowed to skip the run's scheduled retry instead
// of replaying it.
//
// Rules stay narrow and message-anchored on purpose: a code alone is too coarse
// (ENQUEUE_FAILED covers both "invalid overlay plan" and "overlay render
// failed"), and an over-broad rule would turn a transient provider outage into
// a permanent failure.
//
// Implementation: the ordered decision table lives in failure_class_rules.go
// (failureRules) and the evaluator is classifyRunFailure there. This file is
// intentionally documentation-only: the behaviour is data, and the data is
// pinned by failure_class_table_test.go.
package jobs
