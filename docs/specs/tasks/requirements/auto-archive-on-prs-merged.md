---
status: active
system: tasks
created: 2026-12-29
updated: 2026-12-29
owners:
  - kandev
---

# Task Auto-Archive When All PRs Merge Requirements

## Overview

When all pull requests or merge requests linked to a task have been merged,
users still have to remember to archive the task manually to keep the board
clean and reclaim managed worktrees. Existing workflow step events
([Workflow PR Lifecycle Events](workflow-pr-lifecycle-events.md)) move a task
between workflow steps, and scheduled auto-archive waits for a fixed step-level
delay, neither of which gives the user a quick per-task toggle right where they
already manage PR automation above the chat input.

This capability adds a task-level **Auto-archive when all PRs merge** toggle in
the PR/MR automation menu above the task discussion input. When enabled,
Kandev automatically archives the task after a subsequent merge leaves every
linked pull request and merge request merged, waiting until any active agent
turn and queued messages finish before archiving.

## Terminology

- **Linked PR:** A GitHub pull request attached to the task and not detached
  (excluding observation-only links), or a GitLab merge request attached to the
  task. A task can have several linked PRs across one or both providers.
- **Task idle with empty queue:** No session of the task is starting or running
  an active turn, and no non-terminal session of the task has pending queued
  messages.
- **Future merge:** A merge whose merge timestamp (or observation time when the
  provider omits a merge timestamp) is at or after the moment the user enabled
  auto-archive for the task, and strictly after any prior auto-archive already
  triggered on that task.

## Requirements

### REQ-TASKS-AUTO-ARCHIVE-ON-PRS-MERGED-001: Auto-archive task when all linked PRs merge

**Intent:** Let users opt a task into automatic archiving once every linked PR
or MR has merged, without interrupting active agent work or retroactively
archiving tasks whose PRs were already merged before opting in.

#### Acceptance criteria

- **AC-TASKS-AUTO-ARCHIVE-ON-PRS-MERGED-001.1:** A task shall persist a
  task-level `auto_archive_on_prs_merged` preference (default `false`) across
  restarts, exposed through a workspace-authorized task preference update
  endpoint (`PATCH /api/v1/tasks/:id/auto-archive-on-prs-merged` accepting
  `{"enabled": boolean}`) and propagated to connected clients on task update
  events. Invalid payloads shall return `400 Bad Request`, viewers shall
  receive `403 Forbidden`, and non-members or missing tasks shall receive
  `404 Not Found`.
- **AC-TASKS-AUTO-ARCHIVE-ON-PRS-MERGED-001.2:** When
  `auto_archive_on_prs_merged` is enabled for an active task and a future merge
  causes every linked PR of the task (across GitHub and GitLab) to be in the
  `merged` state, and the task has at least one linked PR, Kandev shall archive
  the task through the standard single-task archive lifecycle once the task is
  idle with an empty queue.
- **AC-TASKS-AUTO-ARCHIVE-ON-PRS-MERGED-001.3:** While any linked PR of the
  task is open, closed without merging, or unreadable due to a provider/store
  read error, or when the task has zero linked PRs, Kandev shall not
  auto-archive the task. Transient evaluation or archive failures shall retry a
  bounded number of times and stop if the task or PR state no longer qualifies.
- **AC-TASKS-AUTO-ARCHIVE-ON-PRS-MERGED-001.4:** Enabling
  `auto_archive_on_prs_merged` when every linked PR is already merged shall not
  immediately archive the task, and later poller refreshes of those already
  merged PRs shall not archive it. Only a merge occurring at or after the
  preference was enabled shall qualify.
- **AC-TASKS-AUTO-ARCHIVE-ON-PRS-MERGED-001.5:** When all linked PRs become
  merged while any session of the task is starting or running a turn or has
  pending queued messages, Kandev shall not interrupt the active turn or drop
  queued messages. It shall record a durable pending auto-archive state and
  archive the task once all sessions of the task settle idle with empty queues,
  re-verifying that the task is still active, the preference is still enabled,
  and all linked PRs are still merged. If the preference is disabled or a new
  non-merged PR is linked before settlement, Kandev shall clear the pending
  state without archiving.
- **AC-TASKS-AUTO-ARCHIVE-ON-PRS-MERGED-001.6:** Ephemeral tasks, already
  archived tasks, and agent-project coordinator root tasks shall not be
  auto-archived. If an auto-archived task is later unarchived, previously
  merged PRs shall not replay auto-archive; only a new merge strictly after the
  prior trigger shall qualify again.
- **AC-TASKS-AUTO-ARCHIVE-ON-PRS-MERGED-001.7:** On desktop and mobile, the
  Automation section of the PR status popover/drawer above the task chat input
  (GitHub `PRCIAutomationControls` and GitLab `MRAutomationControls`) shall
  present a task-level switch for **Auto-archive when all PRs merge** (or MRs
  on GitLab) with an on-demand help affordance (hover tooltip on fine pointers,
  tap popover on coarse pointers) and screen-reader description explaining that
  it applies to the whole task, waits for active turns and queued messages, and
  only reacts to future merges. Toggling the switch shall persist via the task
  endpoint, update all PR/MR tabs for that task without reload, include the
  option in the collapsed Automation enabled count, meet touch-target height
  requirements (`min-h-11` on phone/coarse pointers), and roll back with an
  error toast when the save fails. All new user-facing copy shall be localized
  in all supported web locales.

## Out of scope

- Archiving tasks when a PR is closed without merging.
- Retroactively archiving tasks whose PRs were already merged prior to enabling
  the toggle.
- Cascade-archiving child tasks (only the owning task is archived, matching
  single-task archive).
- Changing workspace or workflow-step `auto_archive_after_hours` schedules or
  the Office `github_pr_merged` automation trigger.
- Adding a global workspace default that auto-enables this option on newly
  created tasks.
- Adding new MCP tools for this toggle (can be evaluated separately if agents
  need programmatic access).
