---
id: "03-automation-menu-ui"
specification_version: 1
title: "PR and MR automation menu UI toggle and localization"
status: done
wave: 2
depends_on:
  - "01-task-preference-api"
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-TASKS-AUTO-ARCHIVE-ON-PRS-MERGED-001
acceptance_criteria:
  - AC-TASKS-AUTO-ARCHIVE-ON-PRS-MERGED-001.7
system_design:
  - ../../specs/tasks/system-design/auto-archive-on-prs-merged.md
---

# Task 03: PR and MR automation menu UI toggle and localization

## Summary

Expose the task-level **Auto-archive when all PRs merge** (and MRs on GitLab)
switch in the Automation section of `PRCIAutomationControls` and
`MRAutomationControls`, wired to `PATCH /api/v1/tasks/:id/auto-archive-on-prs-merged`,
with responsive touch targets, on-demand help affordance, collapsed summary
counting, error rollback, and full web localization.

## In scope

- Add `updateTaskAutoArchiveOnPRsMerged(taskId, enabled)` in
  `apps/web/lib/api/domains/kanban-api.ts` and unit test in
  `apps/web/lib/api/domains/kanban-api.auto-archive.test.ts`.
- Add `useTaskAutoArchiveOnPRsMerged(taskId)` in
  `apps/web/hooks/domains/task/use-task-auto-archive-on-prs-merged.ts` reading
  `task.metadata?.auto_archive_on_prs_merged` from the store, managing
  optimistic toggle + rollback + toast on error.
- Render the task-scoped switch row in
  `apps/web/components/github/pr-ci-automation-controls.tsx` /
  `pr-ci-automation-rows.tsx` (counting it in `countEnabledAutomation`) and in
  `apps/web/components/gitlab/mr-automation-controls.tsx` /
  `mr-automation-rows.tsx`.
- Add localized keys to all supported locales in `apps/web/src/locales/*/github.json`
  and `apps/web/src/locales/*/gitlab.json`, and regenerate `pseudo` via
  `pnpm run i18n:pseudo`.
- Extend component unit tests in `pr-ci-automation-controls.test.tsx` and
  `mr-automation-controls.automation.test.tsx`.

## Out of scope

- Backend endpoint and orchestrator logic (`01`, `02`).
- Playwright E2E specs (`04`).

## Acceptance

- Both GitHub `PRCIAutomationControls` and GitLab `MRAutomationControls` render
  the task-scoped auto-archive switch with accessible label, screen-reader
  description, and fine-pointer tooltip / coarse-pointer tap popover help.
- Toggling persists via `PATCH /api/v1/tasks/:id/auto-archive-on-prs-merged`,
  updates the collapsed `Automation` summary count, and rolls back with an
  error toast on HTTP failure.
- All supported web locales contain the new keys and web typecheck/lint/unit
  tests pass.

## ASCII UI preview

See [UI-01 and UI-02 in plan.md](plan.md#ascii-ui-preview) (`AC-TASKS-AUTO-ARCHIVE-ON-PRS-MERGED-001.7`).

```text
  Review follow-up                               v
  - - - - - - - - - - - - - - - - - - - - - - - -
  Task
  Auto-archive when all PRs merge (i)      [ ON  ]
```

## Scenarios

```json
{"version":1,"inputs":["apps/web/components/github/pr-ci-automation-controls.test.tsx","apps/web/components/github/pr-ci-automation-controls.tsx","apps/web/components/github/pr-ci-popover.automation.test.tsx","apps/web/components/github/pr-ci-task-automation.tsx","apps/web/components/gitlab/mr-automation-controls.automation.test.tsx","apps/web/components/gitlab/mr-automation-controls.test.tsx","apps/web/components/gitlab/mr-automation-controls.tsx","apps/web/components/gitlab/mr-automation-rows.tsx","apps/web/hooks/domains/task/use-task-auto-archive-on-prs-merged.test.tsx","apps/web/hooks/domains/task/use-task-auto-archive-on-prs-merged.ts","apps/web/lib/api/domains/kanban-api.auto-archive.test.ts","apps/web/lib/api/domains/kanban-api.ts","apps/web/src/locales/en/github.json","apps/web/src/locales/en/gitlab.json","apps/web/src/locales/fr/github.json","apps/web/src/locales/fr/gitlab.json","apps/web/src/locales/ja/github.json","apps/web/src/locales/ja/gitlab.json","apps/web/src/locales/ko/github.json","apps/web/src/locales/ko/gitlab.json","apps/web/src/locales/pseudo/github.json","apps/web/src/locales/pseudo/gitlab.json","apps/web/src/locales/pt-pt/github.json","apps/web/src/locales/pt-pt/gitlab.json","apps/web/src/locales/zh-cn/github.json","apps/web/src/locales/zh-cn/gitlab.json","apps/web/src/locales/zh-hk/github.json","apps/web/src/locales/zh-hk/gitlab.json","apps/web/src/locales/zh-tw/github.json","apps/web/src/locales/zh-tw/gitlab.json","apps/web/components/github/pr-ci-automation-rows.tsx"],"scenarios":[{"id":"automation-menu-ui-unit","ac":["AC-TASKS-AUTO-ARCHIVE-ON-PRS-MERGED-001.7"],"owner":"03-automation-menu-ui","setup":"render PRCIAutomationControls and MRAutomationControls with mocked store and API client","action":"expand Automation, toggle auto-archive switch on/off, simulate PATCH failure, inspect summary count and help affordance","expected":"calls PATCH /api/v1/tasks/:id/auto-archive-on-prs-merged, increments Automation summary count, renders accessible help, rolls back with error toast on failure","check":"vitest unit tests, typecheck, and oxlint in apps/web","surfaces":["desktop","phone"]}]}
```

## Verification

Highest-risk check: multi-PR tabs must share task-scoped switch state without
duplicate DOM `id`/`htmlFor` collisions (`prAutomationScopeKey`), and all web
locales must pass i18n parity checks.

```bash
(cd apps && pnpm --filter @kandev/web exec vitest run lib/api/domains/kanban-api.auto-archive.test.ts hooks/domains/task/use-task-auto-archive-on-prs-merged.test.tsx components/github/pr-ci-automation-controls.test.tsx components/gitlab/mr-automation-controls.automation.test.tsx)
(cd apps && pnpm --filter @kandev/web run typecheck && pnpm --filter @kandev/web run lint)
```

## Files likely touched

- `apps/web/lib/api/domains/kanban-api.ts`
- `apps/web/lib/api/domains/kanban-api.auto-archive.test.ts`
- `apps/web/components/github/pr-ci-task-automation.tsx`
- `apps/web/hooks/domains/task/use-task-auto-archive-on-prs-merged.ts`
- `apps/web/components/github/pr-ci-automation-controls.tsx`
- `apps/web/components/github/pr-ci-automation-rows.tsx`
- `apps/web/components/github/pr-ci-automation-controls.test.tsx`
- `apps/web/components/gitlab/mr-automation-controls.tsx`
- `apps/web/components/gitlab/mr-automation-rows.tsx`
- `apps/web/components/gitlab/mr-automation-controls.automation.test.tsx`
- `apps/web/src/locales/*/github.json`
- `apps/web/src/locales/*/gitlab.json`

## Dependencies

- `01-task-preference-api`

## Risks

- Keep `pr-ci-automation-controls.tsx` and `pr-ci-automation-rows.tsx` under
  Oxlint's 600-line / 100-line-function limits by extracting a small helper row
  component if needed.

## Parallelism

`parallel-safe` (with `02-orchestrator-auto-archive`)

## Inputs

- `docs/specs/tasks/requirements/auto-archive-on-prs-merged.md` (`AC-TASKS-AUTO-ARCHIVE-ON-PRS-MERGED-001.7`)
- `docs/specs/tasks/system-design/auto-archive-on-prs-merged.md` (Frontend automation menu and responsive UI)
- `apps/web/LOCALIZATION.md`

## Results

```json
[{"id":"automation-menu-ui-unit","attempt":1,"revision":"01e62e0778+uncommitted","digest":"5fbea10dc38ad40184cf2d270398aeef967cd1c1f459ff258334812683466515","observed":"50 vitest tests in six files, web oxlint and tsc passed; screenshots from a temporary capture spec that is not committed","evidence":["~/.cache/kdev-control/runs/auto-archive-on-prs-merged/task-03.log"],"sha256":{"~/.cache/kdev-control/runs/auto-archive-on-prs-merged/task-03.log":"e583144125030fc45e33efa4a0713328793cf3d8dae41f2ba15a8efe8bea96ff","~/.cache/kdev-control/runs/auto-archive-on-prs-merged/desktop.png":"4b70e6a506d9124066206bf5991b6cefca38b9a607b3372f33a7a0c3945d8858","~/.cache/kdev-control/runs/auto-archive-on-prs-merged/phone.png":"c59d481205238811f1871c82a807234403fbe791faa94114005e58bfe5c80523"},"verdict":"pass","review":{"desktop":{"capture":"~/.cache/kdev-control/runs/auto-archive-on-prs-merged/desktop.png","simplicity_verdict":"pass","simplicity":"One switch under the per-PR options, grouped by a Task heading","visual_verdict":"pass","visual":"Aligned with the other rows in the popover without clipping"},"phone":{"capture":"~/.cache/kdev-control/runs/auto-archive-on-prs-merged/phone.png","simplicity_verdict":"pass","simplicity":"One tap toggles it; help is a tap popover next to the label","visual_verdict":"pass","visual":"Full-width row in the drawer with no horizontal overflow"}}}]
```
