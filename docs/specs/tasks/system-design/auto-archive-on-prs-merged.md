---
status: current
system: tasks
requirements:
  - REQ-TASKS-AUTO-ARCHIVE-ON-PRS-MERGED-001
created: 2026-12-29
updated: 2026-12-30
owners:
  - kandev
---

# Task Auto-Archive When All PRs Merge System Design

## Purpose and boundaries

This design adds a provider-agnostic, task-scoped auto-archive preference and
orchestrator consumer that archives a task once all of its linked GitHub pull
requests and GitLab merge requests are merged and its agent sessions are idle
with empty queues.

It intentionally avoids any new database table or migration by reusing the
existing `tasks.metadata` JSON column and public metadata projection (the same
pattern used by `MetaKeyPortForwardingEnabled` and
`PATCH /api/v1/tasks/:id/port-forwarding`). It reuses `allTaskChanges` in the
orchestrator for unified GitHub/GitLab PR enumeration and
`HandoffService.ArchiveTaskTree(ctx, taskID, false)` for single-task archive
with cascade stamping, workspace cleanup, and unarchive safety.

## Requirement mapping

| Acceptance criteria | Design section |
| --- | --- |
| `AC-TASKS-AUTO-ARCHIVE-ON-PRS-MERGED-001.1` | Persistence and HTTP contract |
| `AC-TASKS-AUTO-ARCHIVE-ON-PRS-MERGED-001.2` | Merge event evaluation; Archive execution |
| `AC-TASKS-AUTO-ARCHIVE-ON-PRS-MERGED-001.3` | Merge event evaluation; Failure and retry |
| `AC-TASKS-AUTO-ARCHIVE-ON-PRS-MERGED-001.4` | Persistence and HTTP contract; Eligibility and replay guard |
| `AC-TASKS-AUTO-ARCHIVE-ON-PRS-MERGED-001.5` | Busy-agent deferral and idle settlement |
| `AC-TASKS-AUTO-ARCHIVE-ON-PRS-MERGED-001.6` | Eligibility and replay guard; Archive execution |
| `AC-TASKS-AUTO-ARCHIVE-ON-PRS-MERGED-001.7` | Frontend automation menu and responsive UI |

## Persistence and HTTP contract

### Task metadata keys

In `apps/backend/internal/task/models/models.go`, define four metadata keys on
`tasks.metadata`:

- `MetaKeyAutoArchiveOnPRsMerged = "auto_archive_on_prs_merged"` (`bool`):
  user-facing toggle, default `false`. Included in
  `apps/backend/internal/task/models/public_metadata.go` alongside
  `MetaKeyPortForwardingEnabled` so HTTP DTOs and `task.updated` WebSocket
  payloads project it to `kanban`, `kanbanMulti`, and `taskOverview` store
  slices automatically.
The three keys below are server-owned. `PublicTaskMetadata` removes them.

- `MetaKeyAutoArchiveOnPRsMergedEnabledAt = "auto_archive_on_prs_merged_enabled_at"`
  (`string`, RFC3339Nano UTC): server-owned timestamp written when the toggle
  transitions `false -> true`. Cleared (`nil`) when disabled.
- `MetaKeyAutoArchiveOnPRsMergedPending = "auto_archive_on_prs_merged_pending"`
  (`bool`): durable marker set while an eligible task waits to be idle. Removed
  when the task no longer qualifies or is archived.
- `MetaKeyAutoArchiveOnPRsMergedLastTriggeredAt = "auto_archive_on_prs_merged_last_triggered_at"`
  (`string`, RFC3339Nano UTC): records the `latestMergedAt` that caused an
  auto-archive commit. Survives unarchive so previously merged PRs cannot
  replay auto-archive after a task is unarchived.

### HTTP endpoint

Register `PATCH /api/v1/tasks/:id/auto-archive-on-prs-merged` in
`apps/backend/internal/task/handlers/task_handlers.go` alongside
`PATCH /api/v1/tasks/:id/port-forwarding`:

- Handler `httpUpdateTaskAutoArchiveOnPRsMerged` decodes
  `{"enabled": boolean}` with `json.NewDecoder` + `DisallowUnknownFields()` and
  checks for trailing tokens (mirroring `httpUpdateTaskPortForwarding`).
  Invalid JSON, missing/null/non-boolean `enabled`, unknown fields, or trailing
  tokens return `400 Bad Request`.
- Calls `Service.UpdateTaskAutoArchiveOnPRsMerged(ctx, taskID, enabled)` in
  `apps/backend/internal/task/service/`:
  - Enforces workspace write authorization (`403 Forbidden` for viewers,
    `404 Not Found` for non-members or missing tasks), matching
    `UpdateTaskMetadata`.
  - Reads the current task metadata and applies an atomic metadata merge:
    - When `enabled == true`: sets `MetaKeyAutoArchiveOnPRsMerged = true`; if
      it was previously `false`, sets
      `MetaKeyAutoArchiveOnPRsMergedEnabledAt = now.UTC().Format(time.RFC3339Nano)`
      and `MetaKeyAutoArchiveOnPRsMergedPending = false`. An idempotent
      `true -> true` write preserves the existing `enabled_at` timestamp so
      merges that occurred after the first enable remain eligible.
    - When `enabled == false`: sets `MetaKeyAutoArchiveOnPRsMerged = false`,
      `MetaKeyAutoArchiveOnPRsMergedEnabledAt = nil`, and
      `MetaKeyAutoArchiveOnPRsMergedPending = false`.
  - Returns `200 OK` with `dto.FromTask(task)` and publishes `task.updated`.

## Merge event evaluation

The orchestrator already subscribes to `github.task_pr.updated`
(`Service.handleTaskPRUpdated` in `event_handlers_github.go`) and
`gitlab.task_mr.updated` (`Service.handleTaskMRUpdated` in
`event_handlers_gitlab.go`), and already converts both into `taskChange` via
`githubTaskChange` / `gitlabTaskChange` in
`event_handlers_pr_workflow_change.go`.

Add `s.handleTaskPRAutoArchiveEvent(ctx, change)` immediately after
`s.handleTaskPRWorkflowEvent(ctx, change)` in both handlers. Evaluation runs
through a new file
`apps/backend/internal/orchestrator/event_handlers_auto_archive_prs.go`:

1. **Event gate:** Ignore changes whose `taskID` is empty or whose normalized
   state is not `merged`.
2. **Task gate:** Skip tasks that are missing, archived, ephemeral,
   agent-project coordinator roots (`AgentProjectID != "" && ParentID == ""`),
   or without `auto_archive_on_prs_merged == true`.
3. **Linked set gate:** Read `allTaskChanges`, which excludes detached rows and
   observation PRs. A read error triggers bounded retry; the task is never
   archived from a partial read. Skip when the set is empty.
4. **All-merged gate:** Every entry must be `merged`. `latestMergedAt` is the
   maximum `taskPROutcomeTime(mergedAt)` across them.

## Eligibility and replay guard

Using `latestMergedAt` from step 4:

- Parse `enabledAt` from `MetaKeyAutoArchiveOnPRsMergedEnabledAt`. If missing
  or unparseable, skip (fail closed: never retroactively archive without a
  valid enable boundary). If `latestMergedAt` is before `enabledAt` truncated
  to the second (providers report merge times to the second), skip
  (`AC-TASKS-AUTO-ARCHIVE-ON-PRS-MERGED-001.4`).
- Parse `lastTriggeredAt` from `MetaKeyAutoArchiveOnPRsMergedLastTriggeredAt`.
  If present and `!latestMergedAt.After(lastTriggeredAt)`, skip so an
  unarchived task never replays a prior auto-archive
  (`AC-TASKS-AUTO-ARCHIVE-ON-PRS-MERGED-001.6`).

## Busy-agent deferral and idle settlement

A merge event only starts a settle worker for the task. The worker owns every
later decision, so no agent handler calls the archiver and no handler lock is
held while archiving.

### Settle worker

- `handleTaskPRAutoArchiveEvent` starts a worker when a merged change arrives
  for a task that requested auto-archive, or when the task cannot be read.
- One worker runs per task. A signal that arrives while it runs makes it check
  once more before it exits.
- Each check re-reads the task, its linked requests, and its sessions, then
  applies the task, all-merged, and replay gates. A task that no longer
  qualifies has its pending key removed and the worker exits.
- A qualifying task gets the pending key. The worker archives it only on the
  second consecutive idle check, spaced five seconds apart. A single idle
  observation can fall between a finished turn and the next dispatch.
- Workers run on the CI automation worker lifecycle, so shutdown cancels them.
- On startup, every active task that carries the pending key gets a worker.

### Busy check

A task is busy when any of these hold:

- A CI or MR automation pass for one of its requests is in flight. That pass
  can still send the agent a merged prompt.
- A session is `STARTING` or `RUNNING`.
- A session is `CREATED` and changed in the last two minutes, which covers
  environment launch without blocking on sessions that were never started.
- A non-terminal session has a cancel, queued dispatch, or steer in flight, a
  queued message, a live clarification, or a held turn guard.

Agent background processes do not count as busy, so a long-running dev server
left by the agent does not block archiving.

## Archive execution

Wire a narrow interface on `orchestrator.Service`:

```go
type taskAutoArchiver interface {
    ArchiveTaskTree(ctx context.Context, rootID string, cascade bool) (*taskservice.CascadeOutcome, error)
}
```

`apps/backend/internal/backendapp/helpers.go` wires
`SetTaskAutoArchiver(handoffSvc)` before the orchestrator starts.

The worker calls `ArchiveTaskTree(ctx, task.ID, false)`, which is the
single-task archive path: it stops lingering resources, removes managed
worktrees per
[Dirty Worktree Task Archive](../../tasks/requirements/dirty-worktree-archive.md),
purges queues, publishes `task.archived`, and keeps unarchive support. If it
returns an error but the task row is archived, the archive committed and only
cleanup failed. After a committed archive the worker records
`auto_archive_on_prs_merged_last_triggered_at` and removes the pending key.

Metadata writes by the worker use the repository's single-key operations, so
they cannot replace unrelated keys.

## Failure and retry

A failed read or archive is retried after `5s`, `30s`, and `2m`
(`defaultTaskPRWorkflowRetryDelays`), then logged as an error. A pending key
that remains is picked up by the next merge event or restart. Every retry
re-reads state, so it stops if the user disabled the toggle, archived the task,
or linked a new open PR.

## Frontend automation menu and responsive UI

### API & state

- Add `updateTaskAutoArchiveOnPRsMerged(taskId: string, enabled: boolean)` in
  `apps/web/lib/api/domains/kanban-api.ts` calling
  `PATCH /api/v1/tasks/${taskId}/auto-archive-on-prs-merged` with `{ enabled }`
  (mirroring `updateTaskPortForwarding`).
- Add a small hook `useTaskAutoArchiveOnPRsMerged(taskId: string)` in
  `apps/web/hooks/domains/task/use-task-auto-archive-on-prs-merged.ts`:
  - Reads `Boolean(task?.metadata?.auto_archive_on_prs_merged)` from the task
    store (`taskOverview.byId[taskId]` / `kanban.tasks` / `kanbanMulti` via
    existing task selectors) with local optimistic state while saving.
  - On toggle, calls `updateTaskAutoArchiveOnPRsMerged(taskId, checked)`. On
    success, the returned `Task` and `task.updated` WS event keep every PR/MR
    tab and open client synchronized. On failure, rolls back optimistic state
    and displays an error toast.

### GitHub & GitLab popover / drawer controls

- **GitHub (`apps/web/components/github/pr-ci-automation-controls.tsx` and
  `pr-ci-task-automation.tsx`):**
  - Render a task-scoped row below the per-PR `Review follow-up` section (or
    separated by a subtle divider with a `Task` scope subtitle) inside
    `PRCIAutomationView` using the existing `CIAutomationRow` and
    `CIAutomationHelpButton` primitives.
  - Label: `t("github:autoArchiveWhenAllPrsMerge")` ("Auto-archive when all PRs merge").
  - Supporting/help copy: explains that this option applies to the whole task
    (all linked PRs/MRs), archives once every linked PR merges after the agent
    is idle and queued messages finish, and only applies to future merges.
  - Include `autoArchiveEnabled ? 1 : 0` in `countEnabledAutomation(...)` so
    the collapsed `Automation` trigger summary (`N enabled`) reflects it.
- **GitLab (`apps/web/components/gitlab/mr-automation-controls.tsx` and
  `mr-automation-rows.tsx`):**
  - Render the same task-scoped switch using `MRAutomationRow` and
    `MRAutomationHelpButton` with localized copy
    `t("gitlab:mrAutoArchiveWhenAllMrsMerge")` ("Auto-archive when all MRs merge")
    and matching help text.
- **Mobile parity:** Both components already render inside the phone bottom
  drawer (`ChangeRequestStatusDrawerContent`), use `min-h-11` touch targets on
  phone/coarse pointers, and swap `Tooltip` for a tap `Popover` on coarse
  pointers. No new popover or mobile overlay is introduced.
- **i18n:** Add all new keys to `en` and every supported locale in
  `apps/web/src/locales/<locale>/github.json` and `gitlab.json` (and regenerate
  `pseudo` via `pnpm run i18n:pseudo`).

## Observability

The `orchestrator` logger records `info` when a task is auto-archived, `warn`
for retried failures and archive cleanup errors, and `error` when retries are
exhausted.
