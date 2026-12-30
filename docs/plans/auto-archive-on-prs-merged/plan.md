---
created: 2026-12-29
status: implemented
requirements:
  - REQ-TASKS-AUTO-ARCHIVE-ON-PRS-MERGED-001
system_design:
  - ../../specs/tasks/system-design/auto-archive-on-prs-merged.md
legacy_specs: []
---

# Implementation Plan: Task Auto-Archive When All PRs Merge

## Overview

Add a task-level **Auto-archive when all PRs merge** toggle to the PR/MR
automation menu above the task chat input, backed by task metadata persistence
and an orchestrator consumer that archives the task once every linked PR/MR is
merged (at least one after enabling) and all agent turns, queued messages and PR
automation have finished.

Implementation order:
1. Task metadata keys, public metadata projection, service toggle logic, and
   `PATCH /api/v1/tasks/:id/auto-archive-on-prs-merged` (`task-01`).
2. Orchestrator merge-event evaluation, per-task settle worker, busy check,
   startup recovery, and `HandoffService.ArchiveTaskTree` wiring
   (`task-02`, depends on `task-01`).
3. Frontend API client, task hook, GitHub `PRCIAutomationControls` and GitLab
   `MRAutomationControls` switch + help affordance + summary count + i18n
   (`task-03`, depends on `task-01`, parallel-safe with `task-02`).
4. Integrated desktop (`chromium`) and phone (`mobile-chrome`) Playwright E2E
   verification (`task-04`, depends on `task-02` and `task-03`).

## Scope

### In scope

- `REQ-TASKS-AUTO-ARCHIVE-ON-PRS-MERGED-001` (`AC-TASKS-AUTO-ARCHIVE-ON-PRS-MERGED-001.1` through `.7`).
- Task metadata persistence and `PATCH /api/v1/tasks/:id/auto-archive-on-prs-merged`.
- Unified GitHub PR and GitLab MR merge evaluation via `allTaskChanges`, future-merges-only gating, busy/queue deferral, settle worker, unarchive replay protection, and bounded retries.
- Desktop and phone UI switch in `PRCIAutomationControls` and `MRAutomationControls` with help affordance, collapsed summary count, error rollback, and full web localization.
- Unit, integration, and Playwright E2E coverage (desktop and phone).

### Out of scope

- Archiving on PR closed without merging.
- Retroactive archiving of tasks whose PRs were already merged before enabling.
- Cascade-archiving child tasks.
- Workspace-wide auto-enable defaults or new MCP tools.
- Publication is deferred to the assigned PR step.

## Technical approach

- **Persistence (zero-migration KISS):** Reuse `tasks.metadata` JSON with four
  keys (`auto_archive_on_prs_merged`, `auto_archive_on_prs_merged_enabled_at`,
  `auto_archive_on_prs_merged_pending`,
  `auto_archive_on_prs_merged_last_triggered_at`), mirroring
  `MetaKeyPortForwardingEnabled` in `apps/backend/internal/task/models/models.go`
  and `public_metadata.go`. No SQLite/PostgreSQL schema migration is needed, and
  `task.updated` WebSocket events automatically keep all store projections in
  sync.
- **HTTP API:** Add `PATCH /api/v1/tasks/:id/auto-archive-on-prs-merged` in
  `apps/backend/internal/task/handlers/task_handlers.go` /
  `task_http_handlers.go` with strict JSON decoding (`DisallowUnknownFields`)
  and workspace write authorization, delegating to
  `Service.UpdateTaskAutoArchiveOnPRsMerged`.
- **Orchestrator consumer:** Add
  `apps/backend/internal/orchestrator/event_handlers_auto_archive_prs.go`,
  invoked from `handleTaskPRUpdated` and `handleTaskMRUpdated`. It reuses
  `allTaskChanges` for unified GitHub+GitLab evaluation and runs one settle
  worker per task on the CI automation worker lifecycle. The worker archives on
  the second consecutive idle check, five seconds apart, through a narrow
  `taskAutoArchiver` interface wired to
  `HandoffService.ArchiveTaskTree(ctx, id, false)`. Startup recovery restarts
  workers for tasks that carry the pending key.
- **Frontend:** Add `updateTaskAutoArchiveOnPRsMerged` in
  `apps/web/lib/api/domains/kanban-api.ts` and
  `useTaskAutoArchiveOnPRsMerged` in
  `apps/web/hooks/domains/task/use-task-auto-archive-on-prs-merged.ts`. Render a
  task-scoped switch row using `CIAutomationRow`/`CIAutomationHelpButton` in
  `PRCIAutomationControls` and `MRAutomationRow`/`MRAutomationHelpButton` in
  `MRAutomationControls`, clearly indicating task-wide scope below the per-PR
  controls and counting it in the collapsed `Automation` summary.

## ASCII UI preview

### UI-01: Desktop PR CI popover (Automation expanded)

Entry point: Hover/click PR status chip above chat input -> click `Automation`
trigger. Fixed popover header/footer; scrollable body contains checks and
automation controls. Maps to `AC-TASKS-AUTO-ARCHIVE-ON-PRS-MERGED-001.7`.

```text
+--------------------------------------------------+
| PR #144  Add CI automation options        [Open] |  <- fixed header
+--------------------------------------------------+
| Checks: 3/3 passed                               |  <- scrollable body
| ------------------------------------------------ |
| Automation                    1 enabled        ^ |
|   Automation                           (i) [ed]  |
|   Applies to PR #144 only                        |
|   Auto-fix CI and address comments       [ off ] |
|   Auto-merge when ready                  [ off ] |
|   Review follow-up                             v |
|   - - - - - - - - - - - - - - - - - - - - - - -  |
|   Task                                           |  <- task-wide scope
|   Auto-archive when all PRs merge (i)    [ ON  ] |  <- new switch + tooltip
+--------------------------------------------------+
| Updated just now                                 |  <- fixed footer
+--------------------------------------------------+
```

### UI-02: Phone PR status drawer (Automation expanded)

Entry point: Tap PR status chip above chat input -> bottom sheet drawer -> tap
`Automation` trigger. Uses `min-h-11` touch targets and tap `Popover` for `(i)`
help (no hover tooltip on coarse pointers). Maps to
`AC-TASKS-AUTO-ARCHIVE-ON-PRS-MERGED-001.7`.

```text
+------------------------------------------+
|                  ----                    |  <- sheet handle
| PR #144  Add CI automation options       |
| ---------------------------------------- |
| Automation               1 enabled     ^ |  <- min-h-11 tap target
|   Automation                   (i)  [ed] |
|   Applies to PR #144 only                |
|   Auto-fix CI and address comments [off] |  <- min-h-11
|   Auto-merge when ready            [off] |  <- min-h-11
|   Review follow-up                     v |  <- min-h-11
|   - - - - - - - - - - - - - - - - - - -  |
|   Task                                   |
|   Auto-archive when all PRs merge        |  <- min-h-11, wraps cleanly
|   (i)                             [ ON ] |     (i) opens tap Popover
+------------------------------------------+
```

Structural requirements:
- The switch sits in the Automation section separated from per-PR switches by a
  subtle divider and `Task` scope heading so users do not confuse it with
  per-PR options in multi-PR tasks.
- Collapsed `Automation` summary count includes this option when enabled.
- Help `(i)` uses `CIAutomationHelpButton` / `MRAutomationHelpButton` (tooltip
  on fine pointer, tap popover on coarse pointer) plus `aria-describedby`.
- Exact spacing and border shades are illustrative; use existing tokens.

## Tests

- `AC-TASKS-AUTO-ARCHIVE-ON-PRS-MERGED-001.1`:
  - `apps/backend/internal/task/models/public_metadata_test.go` (`auto_archive_on_prs_merged` projected, internal timestamps excluded)
  - `apps/backend/internal/task/handlers/task_auto_archive_on_prs_merged_test.go` (200 merge/enable/disable/idempotent-enable, 400 invalid JSON, 403 viewer, 404 non-member/missing)
- `AC-TASKS-AUTO-ARCHIVE-ON-PRS-MERGED-001.2` through `.6`:
  - `apps/backend/internal/orchestrator/event_handlers_auto_archive_prs_test.go` (single PR merge, multi-PR GitHub+GitLab all-merged vs partial-open/closed, future-merges-only gating, busy agent, queued message and PR automation deferral, startup recovery, disable-while-pending cancellation, new-open-PR-while-pending cancellation, unarchive no-replay, ephemeral/archived/coordinator-root skips, transient error bounded retry)
- `AC-TASKS-AUTO-ARCHIVE-ON-PRS-MERGED-001.7`:
  - `apps/web/lib/api/domains/kanban-api.auto-archive.test.ts` (`updateTaskAutoArchiveOnPRsMerged`)
  - `apps/web/hooks/domains/task/use-task-auto-archive-on-prs-merged.test.tsx` (optimistic save, rollback, remote update)
  - `apps/web/components/github/pr-ci-automation-controls.test.tsx` (switch render, summary count, toggle save, help affordance)
  - `apps/web/components/gitlab/mr-automation-controls.automation.test.tsx` (GitLab switch render, toggle save, help affordance)

## E2E tests

- `AC-TASKS-AUTO-ARCHIVE-ON-PRS-MERGED-001.1`, `.2`, `.4`, `.5`, `.7`:
  - Desktop (`chromium`): `apps/web/e2e/tests/pr/auto-archive-on-prs-merged.spec.ts`
  - Phone (`mobile-chrome`): `apps/web/e2e/tests/pr/mobile-auto-archive-on-prs-merged.spec.ts`

## Work orders

- [x] [Task 01: Task auto-archive preference persistence and HTTP endpoint](task-01-task-preference-api.md)
- [x] [Task 02: Orchestrator merge evaluation, idle deferral, and archive wiring](task-02-orchestrator-auto-archive.md)
- [x] [Task 03: PR and MR automation menu UI toggle and localization](task-03-automation-menu-ui.md)
- [x] [Task 04: Desktop and mobile Playwright E2E verification](task-04-e2e-auto-archive.md)

## Verification results

Run on 2026-12-30 from base `01e62e0778` with the implementation uncommitted.
Each work order records its scenario result.

- `make fmt` and `make typecheck` pass; typecheck needed
  `NODE_OPTIONS=--max-old-space-size=8192`.
- Backend, web, harness, spec and architecture lint pass.
- Backend tests: five tests fail the same way on the base commit
  (`agentctl/server/api`, `agentctl/server/process`, `agentctl/sshreconcile`
  and two usage-history tests in `backendapp`). Three others failed only under
  full-suite load and passed three of three runs alone. Full packages need
  `-timeout 40m` on this machine.
- Web tests: 36,896 pass. The one failure in `lib/utils.test.ts` depends on the
  local timezone and passes with `TZ=UTC`.
- Script tests: the failures in `web-native-toolchain`, `dev-prod-db-path` and
  the desktop launch smoke test also happen on the base commit.

## Risks

- **Idle detection is polled:** a turn can finish just before the next dispatch,
  so the worker needs two idle checks in a row. Archiving therefore lags idle by
  five to ten seconds.
- **Known limits:** startup recovery skips automation-origin tasks, and a task
  archived by hand while pending, then unarchived, can be archived again by a
  later merge event.
- **Clock skew on `enabled_at` vs GitHub `merged_at`:** GitHub's `merged_at`
  and the local clock can differ by a few seconds. Documented trade-off matching
  `workflow-pr-lifecycle-events.md`; re-enabling after a prior merge sets
  `enabled_at` to `now` so historical merges remain safely excluded.
- **Locale completeness:** Adding new copy to `github.json` and `gitlab.json`
  requires updating all supported web locales and running `pnpm run i18n:pseudo`
  so i18n lint checks pass.
