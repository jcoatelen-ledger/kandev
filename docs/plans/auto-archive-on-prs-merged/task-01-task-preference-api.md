---
id: "01-task-preference-api"
specification_version: 1
title: "Task auto-archive preference persistence and HTTP endpoint"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-TASKS-AUTO-ARCHIVE-ON-PRS-MERGED-001
acceptance_criteria:
  - AC-TASKS-AUTO-ARCHIVE-ON-PRS-MERGED-001.1
  - AC-TASKS-AUTO-ARCHIVE-ON-PRS-MERGED-001.4
system_design:
  - ../../specs/tasks/system-design/auto-archive-on-prs-merged.md
---

# Task 01: Task auto-archive preference persistence and HTTP endpoint

## Summary

Add the task metadata keys, public metadata projection, service update method,
and workspace-authorized `PATCH /api/v1/tasks/:id/auto-archive-on-prs-merged`
HTTP handler. Server-owned timestamps record when auto-archive was enabled so
only future merges qualify.

## In scope

- Define `MetaKeyAutoArchiveOnPRsMerged`,
  `MetaKeyAutoArchiveOnPRsMergedEnabledAt`,
  `MetaKeyAutoArchiveOnPRsMergedPending`, and
  `MetaKeyAutoArchiveOnPRsMergedLastTriggeredAt` in
  `apps/backend/internal/task/models/models.go`.
- Project `MetaKeyAutoArchiveOnPRsMerged` in
  `apps/backend/internal/task/models/public_metadata.go` (keeping internal
  timestamp/pending keys private).
- Add `UpdateTaskAutoArchiveOnPRsMerged(ctx, taskID, enabled)` in
  `apps/backend/internal/task/service/` with idempotent `enabled_at` semantics
  (set on `false -> true`, preserved on `true -> true`, cleared on `false`
  along with `pending`).
- Register and implement `PATCH /api/v1/tasks/:id/auto-archive-on-prs-merged`
  with strict JSON validation and workspace write authorization, mirroring
  `httpUpdateTaskPortForwarding`.
- Add unit and HTTP handler tests covering persistence, projection, idempotency,
  400/403/404 responses, and `task.updated` broadcast.

## Out of scope

- Orchestrator merge evaluation, idle settlement, and archive execution (`02`).
- Frontend API client, hook, and UI controls (`03`).
- Playwright E2E tests (`04`).

## Acceptance

- `PATCH /api/v1/tasks/:id/auto-archive-on-prs-merged` persists
  `auto_archive_on_prs_merged`, sets `enabled_at` only on `false -> true`,
  clears `enabled_at` and `pending` on `false`, and returns `200` with
  `dto.FromTask(task)`.
- Invalid JSON/types/unknown fields return `400`, viewers return `403`, and
  non-members or missing tasks return `404` without mutating task metadata.
- `public_metadata.go` projects `auto_archive_on_prs_merged` to HTTP/WS task
  payloads while omitting internal timestamp keys.

## Scenarios

```json
{"version":1,"inputs":["apps/backend/internal/task/models/models.go","apps/backend/internal/task/models/public_metadata.go","apps/backend/internal/task/models/public_metadata_test.go","apps/backend/internal/task/service/service_auto_archive_prs.go","apps/backend/internal/task/handlers/task_handlers.go","apps/backend/internal/task/handlers/task_http_handlers.go","apps/backend/internal/task/handlers/task_auto_archive_handlers.go","apps/backend/internal/task/handlers/task_auto_archive_on_prs_merged_test.go"],"scenarios":[{"id":"task-preference-http-and-projection","ac":["AC-TASKS-AUTO-ARCHIVE-ON-PRS-MERGED-001.1","AC-TASKS-AUTO-ARCHIVE-ON-PRS-MERGED-001.4"],"owner":"01-task-preference-api","setup":"seed workspace, task, member/viewer/foreign identities","action":"PATCH /api/v1/tasks/:id/auto-archive-on-prs-merged with valid enable/re-enable/disable and invalid/unauthorized payloads","expected":"200 persists metadata and preserves enabled_at on idempotent true; disable clears enabled_at and pending; public metadata projects boolean only; 400/403/404 leave task unchanged","check":"go test -trimpath -race on task models and handlers","surfaces":[]}]}
```

## Verification

Highest-risk check: concurrent/unauthorized metadata mutation must not overwrite
unrelated task metadata or clobber `enabled_at` on idempotent re-enable.

```bash
(cd apps/backend && go test -trimpath -race -count=1 ./internal/task/models -run TestPublicMetadata)
(cd apps/backend && go test -trimpath -race -count=1 ./internal/task/handlers -run TestHTTPUpdateTaskAutoArchiveOnPRsMerged)
```

## Files likely touched

- `apps/backend/internal/task/models/models.go`
- `apps/backend/internal/task/models/public_metadata.go`
- `apps/backend/internal/task/models/public_metadata_test.go`
- `apps/backend/internal/task/service/service_auto_archive_prs.go`
- `apps/backend/internal/task/handlers/task_auto_archive_handlers.go`
- `apps/backend/internal/task/handlers/task_handlers.go`
- `apps/backend/internal/task/handlers/task_http_handlers.go`
- `apps/backend/internal/task/handlers/task_auto_archive_on_prs_merged_test.go`

## Dependencies

None

## Risks

- Metadata merge must not drop sibling keys (such as `port_forwarding_enabled`
  or workspace metadata). Reuse `UpdateTaskMetadata` atomic merge path.

## Parallelism

`sequential`

## Inputs

- `docs/specs/tasks/requirements/auto-archive-on-prs-merged.md` (`AC-TASKS-AUTO-ARCHIVE-ON-PRS-MERGED-001.1`, `.4`)
- `docs/specs/tasks/system-design/auto-archive-on-prs-merged.md` (Persistence and HTTP contract)
- `apps/backend/internal/task/handlers/task_port_forwarding_test.go`

## Results

```json
[{"id":"task-preference-http-and-projection","attempt":1,"revision":"01e62e0778+uncommitted","digest":"b681013ac2e3c60fca61b6455f6f36c04e12cb38c4c58429278e7a597d608ca0","observed":"go test -race for the models projection and the HTTP handler success and error tests passed","evidence":["~/.cache/kdev-control/runs/auto-archive-on-prs-merged/task-01.log"],"sha256":{"~/.cache/kdev-control/runs/auto-archive-on-prs-merged/task-01.log":"6c1593604ed5b85ecba3b6f7f3f213f0e9c05e3d7b9783cabbca4a8714affef5"},"verdict":"pass"}]
```
