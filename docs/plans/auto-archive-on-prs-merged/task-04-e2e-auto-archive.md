---
id: "04-e2e-auto-archive"
specification_version: 1
title: "Desktop and mobile Playwright E2E verification"
status: done
wave: 3
depends_on:
  - "02-orchestrator-auto-archive"
  - "03-automation-menu-ui"
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-TASKS-AUTO-ARCHIVE-ON-PRS-MERGED-001
acceptance_criteria:
  - AC-TASKS-AUTO-ARCHIVE-ON-PRS-MERGED-001.1
  - AC-TASKS-AUTO-ARCHIVE-ON-PRS-MERGED-001.2
  - AC-TASKS-AUTO-ARCHIVE-ON-PRS-MERGED-001.4
  - AC-TASKS-AUTO-ARCHIVE-ON-PRS-MERGED-001.5
  - AC-TASKS-AUTO-ARCHIVE-ON-PRS-MERGED-001.7
system_design:
  - ../../specs/tasks/system-design/auto-archive-on-prs-merged.md
---

# Task 04: Desktop and mobile Playwright E2E verification

## Summary

Add integrated desktop (`chromium`) and phone (`mobile-chrome`) Playwright E2E
specs covering toggling **Auto-archive when all PRs merge** from the PR
popover/drawer, persistence across reload, future-merges-only behavior,
multi-PR all-merged auto-archive, and waiting until a busy agent turn finishes.

## In scope

- Add `apps/web/e2e/tests/pr/auto-archive-on-prs-merged.spec.ts` (`chromium`):
  1. Toggle on in PR popover Automation section, verify `1 enabled` summary and
     persistence across page reload.
  2. Multi-PR task: merging PR #1 while PR #2 remains open does not archive;
     merging PR #2 archives the task automatically.
  3. Already-merged PR: enabling the toggle does not archive retroactively.
  4. Busy agent: merging the final PR while a turn is running defers archive
     until the turn completes, then archives the task.
- Add `apps/web/e2e/tests/pr/mobile-auto-archive-on-prs-merged.spec.ts`
  (`mobile-chrome`):
  1. Tap PR status chip to open bottom drawer, expand Automation, tap help `(i)`
     popover, toggle switch on with touch target check and zero horizontal
     overflow, then merge and verify the archive.

## Out of scope

- Production code changes (unless a defect is discovered during E2E execution).

## Acceptance

- Desktop E2E suite proves toggle persistence, multi-PR all-merged archive,
  future-merges-only gating, and wait-until-idle settlement end to end.
- Mobile-chrome E2E suite proves touch-target compliance, tap help popover,
  zero horizontal overflow, and persistence. Unit tests cover error rollback.

## ASCII UI preview

Verifies [UI-01 (desktop) and UI-02 (phone) in plan.md](plan.md#ascii-ui-preview)
(`AC-TASKS-AUTO-ARCHIVE-ON-PRS-MERGED-001.7`).

## Scenarios

```json
{"version":1,"inputs":["docs/public/integrations.md","apps/backend/internal/backendapp/helpers.go","apps/backend/internal/orchestrator/event_handlers_auto_archive_prs.go","apps/backend/internal/orchestrator/event_handlers_auto_archive_prs_test.go","apps/backend/internal/orchestrator/event_handlers_github.go","apps/backend/internal/orchestrator/event_handlers_gitlab.go","apps/backend/internal/orchestrator/service.go","apps/backend/internal/task/handlers/task_auto_archive_handlers.go","apps/backend/internal/task/handlers/task_auto_archive_on_prs_merged_test.go","apps/backend/internal/task/handlers/task_handlers.go","apps/backend/internal/task/handlers/task_http_handlers.go","apps/backend/internal/task/models/models.go","apps/backend/internal/task/models/public_metadata.go","apps/backend/internal/task/models/public_metadata_test.go","apps/backend/internal/task/service/service_auto_archive_prs.go","apps/web/components/github/pr-ci-automation-controls.test.tsx","apps/web/components/github/pr-ci-automation-controls.tsx","apps/web/components/github/pr-ci-automation-rows.tsx","apps/web/components/github/pr-ci-popover.automation.test.tsx","apps/web/components/github/pr-ci-task-automation.tsx","apps/web/components/gitlab/mr-automation-controls.automation.test.tsx","apps/web/components/gitlab/mr-automation-controls.test.tsx","apps/web/components/gitlab/mr-automation-controls.tsx","apps/web/components/gitlab/mr-automation-rows.tsx","apps/web/e2e/helpers/api-client.ts","apps/web/e2e/helpers/auto-archive-prs.ts","apps/web/e2e/tests/pr/auto-archive-on-prs-merged.spec.ts","apps/web/e2e/tests/pr/mobile-auto-archive-on-prs-merged.spec.ts","apps/web/hooks/domains/task/use-task-auto-archive-on-prs-merged.test.tsx","apps/web/hooks/domains/task/use-task-auto-archive-on-prs-merged.ts","apps/web/lib/api/domains/kanban-api.auto-archive.test.ts","apps/web/lib/api/domains/kanban-api.ts","apps/web/src/locales/en/github.json","apps/web/src/locales/en/gitlab.json","apps/web/src/locales/fr/github.json","apps/web/src/locales/fr/gitlab.json","apps/web/src/locales/ja/github.json","apps/web/src/locales/ja/gitlab.json","apps/web/src/locales/ko/github.json","apps/web/src/locales/ko/gitlab.json","apps/web/src/locales/pseudo/github.json","apps/web/src/locales/pseudo/gitlab.json","apps/web/src/locales/pt-pt/github.json","apps/web/src/locales/pt-pt/gitlab.json","apps/web/src/locales/zh-cn/github.json","apps/web/src/locales/zh-cn/gitlab.json","apps/web/src/locales/zh-hk/github.json","apps/web/src/locales/zh-hk/gitlab.json","apps/web/src/locales/zh-tw/github.json","apps/web/src/locales/zh-tw/gitlab.json"],"scenarios":[{"id":"e2e-auto-archive-desktop-and-phone","ac":["AC-TASKS-AUTO-ARCHIVE-ON-PRS-MERGED-001.1","AC-TASKS-AUTO-ARCHIVE-ON-PRS-MERGED-001.2","AC-TASKS-AUTO-ARCHIVE-ON-PRS-MERGED-001.4","AC-TASKS-AUTO-ARCHIVE-ON-PRS-MERGED-001.5","AC-TASKS-AUTO-ARCHIVE-ON-PRS-MERGED-001.7"],"owner":"04-e2e-auto-archive","cadence":"integrated","setup":"managed Playwright run with mock GitHub provider and mock-agent","action":"enable auto-archive in the desktop popover and phone drawer, reload, merge single and multiple PRs while idle and busy, and refresh a PR merged before enabling","expected":"task archives only after all linked PRs merge with one after enabling and the active turn finishes; phone drawer shows tap help with no overflow","check":"managed Playwright chromium and mobile-chrome runs","surfaces":["desktop/popover","phone/drawer"]}]}
```

## Verification

Highest-risk journey: merging the final linked PR while a mock-agent turn is in
progress must not interrupt the turn and must archive the task automatically
once the turn settles idle.

```bash
(cd apps/web && pnpm e2e:run --host --shards 1 --project chromium tests/pr/auto-archive-on-prs-merged.spec.ts)
(cd apps/web && pnpm e2e:run --host --shards 1 --project mobile-chrome tests/pr/mobile-auto-archive-on-prs-merged.spec.ts)
```

## Files likely touched

- `apps/web/e2e/tests/pr/auto-archive-on-prs-merged.spec.ts`
- `apps/web/e2e/tests/pr/mobile-auto-archive-on-prs-merged.spec.ts`
- `apps/web/e2e/helpers/auto-archive-prs.ts`
- `apps/web/e2e/helpers/api-client.ts`

## Dependencies

- `02-orchestrator-auto-archive`
- `03-automation-menu-ui`

## Risks

- Mock GitHub PR state updates in E2E must advance `merged_at` past the server's
  `enabled_at` timestamp (use current wall-clock time rather than a hardcoded
  past date).

## Parallelism

`sequential`

## Inputs

- `docs/specs/tasks/requirements/auto-archive-on-prs-merged.md`
- `docs/specs/tasks/system-design/auto-archive-on-prs-merged.md`
- `apps/web/e2e/tests/pr/ci-automation-options.spec.ts`
- `apps/web/e2e/tests/pr/mobile-ci-automation-options.spec.ts`

## Results

```json
[{"id":"e2e-auto-archive-desktop-and-phone","attempt":1,"revision":"01e62e0778+uncommitted","digest":"b92e11b1084791cd779b85804b6746b707c81c312151e33fbc2c69d6fcbcc200","observed":"Managed Playwright runs passed: two chromium journeys and one mobile-chrome journey","evidence":["~/.cache/kdev-control/runs/auto-archive-on-prs-merged/e2e-desktop.log","~/.cache/kdev-control/runs/auto-archive-on-prs-merged/e2e-mobile.log"],"sha256":{"~/.cache/kdev-control/runs/auto-archive-on-prs-merged/e2e-desktop.log":"6e7e066dedb97c0050c8d7ee7547e2c7689537de8859ac5e6f8ffb46292c0859","~/.cache/kdev-control/runs/auto-archive-on-prs-merged/e2e-mobile.log":"a23748da6e33b70fb1e4e0f100db4beb8be3183390d2cee66a1495708a3ad785","~/.cache/kdev-control/runs/auto-archive-on-prs-merged/desktop.png":"4b70e6a506d9124066206bf5991b6cefca38b9a607b3372f33a7a0c3945d8858","~/.cache/kdev-control/runs/auto-archive-on-prs-merged/phone.png":"c59d481205238811f1871c82a807234403fbe791faa94114005e58bfe5c80523"},"verdict":"pass","review":{"desktop/popover":{"capture":"~/.cache/kdev-control/runs/auto-archive-on-prs-merged/desktop.png","simplicity_verdict":"pass","simplicity":"One switch under the per-PR options, grouped by a Task heading","visual_verdict":"pass","visual":"Aligned with the other rows in the popover without clipping"},"phone/drawer":{"capture":"~/.cache/kdev-control/runs/auto-archive-on-prs-merged/phone.png","simplicity_verdict":"pass","simplicity":"One tap toggles it; help is a tap popover next to the label","visual_verdict":"pass","visual":"Full-width row in the drawer with no horizontal overflow"}}}]
```
