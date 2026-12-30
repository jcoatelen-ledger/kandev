---
id: "02-orchestrator-auto-archive"
specification_version: 1
title: "Orchestrator merge evaluation, idle deferral, and archive wiring"
status: done
wave: 2
depends_on:
  - "01-task-preference-api"
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-TASKS-AUTO-ARCHIVE-ON-PRS-MERGED-001
acceptance_criteria:
  - AC-TASKS-AUTO-ARCHIVE-ON-PRS-MERGED-001.2
  - AC-TASKS-AUTO-ARCHIVE-ON-PRS-MERGED-001.3
  - AC-TASKS-AUTO-ARCHIVE-ON-PRS-MERGED-001.4
  - AC-TASKS-AUTO-ARCHIVE-ON-PRS-MERGED-001.5
  - AC-TASKS-AUTO-ARCHIVE-ON-PRS-MERGED-001.6
system_design:
  - ../../specs/tasks/system-design/auto-archive-on-prs-merged.md
---

# Task 02: Orchestrator merge evaluation, idle deferral, and archive wiring

## Summary

Implement the orchestrator consumer for GitHub PR and GitLab MR merge updates
that verifies all linked PRs/MRs are merged after `enabled_at`, defers archive
while the task is busy, rechecks with a per-task settle worker, and archives via
`HandoffService.ArchiveTaskTree`.

## In scope

- Add `apps/backend/internal/orchestrator/event_handlers_auto_archive_prs.go`
  with merge evaluation, `enabled_at` / `last_triggered_at` gating, busy
  detection, the durable `pending` key, one settle worker per task on
  `ciAutomationWorkers`, and retries using `defaultTaskPRWorkflowRetryDelays`.
- Invoke `handleTaskPRAutoArchiveEvent` from `handleTaskPRUpdated`
  (`event_handlers_github.go`) and `handleTaskMRUpdated`
  (`event_handlers_gitlab.go`).
- Recover pending tasks from `startBackgroundRecovery` (`service.go`). No agent
  handler calls the archiver.
- Wire `taskAutoArchiver` (`HandoffService.ArchiveTaskTree(ctx, id, false)`) in
  `apps/backend/internal/backendapp/helpers.go`.
- Add comprehensive unit/integration tests in
  `apps/backend/internal/orchestrator/event_handlers_auto_archive_prs_test.go`.

## Out of scope

- Task HTTP endpoint (`01`).
- Frontend UI controls and localization (`03`).
- Browser E2E tests (`04`).

## Acceptance

- An idle task with `auto_archive_on_prs_merged = true` archives once every
  linked GitHub PR and GitLab MR is `merged` with `latestMergedAt >= enabledAt`,
  and skips when any PR is open/closed, unreadable, pre-enable, or already
  triggered before unarchive.
- A busy task records `pending = true` without interrupting the turn, and
  archives after two idle checks in a row (unless disabled or a new non-merged PR was linked).
- Ephemeral tasks, already archived tasks, and agent-project coordinator roots
  are skipped; transient errors retry with bounded backoff.

## Scenarios

```json
{"version":1,"inputs":["apps/backend/internal/orchestrator/service.go","apps/backend/internal/orchestrator/event_handlers_github.go","apps/backend/internal/orchestrator/event_handlers_gitlab.go","apps/backend/internal/orchestrator/event_handlers_auto_archive_prs.go","apps/backend/internal/orchestrator/event_handlers_auto_archive_prs_test.go","apps/backend/internal/backendapp/helpers.go"],"scenarios":[{"id":"orchestrator-auto-archive-lifecycle","ac":["AC-TASKS-AUTO-ARCHIVE-ON-PRS-MERGED-001.2","AC-TASKS-AUTO-ARCHIVE-ON-PRS-MERGED-001.3","AC-TASKS-AUTO-ARCHIVE-ON-PRS-MERGED-001.4","AC-TASKS-AUTO-ARCHIVE-ON-PRS-MERGED-001.5","AC-TASKS-AUTO-ARCHIVE-ON-PRS-MERGED-001.6"],"owner":"02-orchestrator-auto-archive","setup":"seed SQLite orchestrator service with mock GitHub/GitLab PR/MR lists, message queue, and recording taskAutoArchiver","action":"dispatch PR/MR merge updates across single/multi-PR, pre-enable, busy, queued, PR-automation, no-longer-eligible, replay, startup-recovery and failed-archive cases","expected":"archives only eligible idle tasks after all linked PRs merge; waits while busy; never replays a prior archive","check":"go test -trimpath -race on orchestrator auto-archive tests","surfaces":[]}]}
```

## Verification

Highest-risk check: a busy task must not be archived until it stays idle, with
no data race under `-race`, and unarchiving must never replay old merged PRs.

```bash
(cd apps/backend && go test -trimpath -race -count=1 ./internal/orchestrator -run TestTaskPRAutoArchive)
```

## Files likely touched

- `apps/backend/internal/orchestrator/service.go`
- `apps/backend/internal/orchestrator/event_handlers_github.go`
- `apps/backend/internal/orchestrator/event_handlers_gitlab.go`
- `apps/backend/internal/orchestrator/event_handlers_auto_archive_prs.go`
- `apps/backend/internal/orchestrator/event_handlers_auto_archive_prs_test.go`
- `apps/backend/internal/backendapp/helpers.go`

## Dependencies

- `01-task-preference-api`

## Risks

- A single idle observation can fall between a finished turn and the next
  dispatch, so require two in a row.
- Partial provider read must fail closed (return error for retry) and never
  archive based on only one provider's PR list.

## Parallelism

`parallel-safe` (with `03-automation-menu-ui`)

## Inputs

- `docs/specs/tasks/requirements/auto-archive-on-prs-merged.md` (`AC-TASKS-AUTO-ARCHIVE-ON-PRS-MERGED-001.2` through `.6`)
- `docs/specs/tasks/system-design/auto-archive-on-prs-merged.md`
- `apps/backend/internal/orchestrator/event_handlers_github_pr_workflow.go`

## Results

```json
[{"id":"orchestrator-auto-archive-lifecycle","attempt":1,"revision":"01e62e0778+uncommitted","digest":"9e002281880c6dc4b2ea2c42e79c7c7ee968f322d5f071a406b6dbc9a0163546","observed":"All ten TestTaskPRAutoArchive tests passed under -race","evidence":["~/.cache/kdev-control/runs/auto-archive-on-prs-merged/task-02.log"],"sha256":{"~/.cache/kdev-control/runs/auto-archive-on-prs-merged/task-02.log":"5008999335f3827ee63512b91b047cdbfc60e2e74d3feade3495623a67e587f7"},"verdict":"pass"}]
```
