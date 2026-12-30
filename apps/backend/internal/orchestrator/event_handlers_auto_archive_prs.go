package orchestrator

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"go.uber.org/zap"

	"github.com/kandev/kandev/internal/task/models"
	taskrepo "github.com/kandev/kandev/internal/task/repository/sqlite"
	taskservice "github.com/kandev/kandev/internal/task/service"
)

const (
	// defaultAutoArchivePRsSettleDelay is the spacing of the idle checks.
	defaultAutoArchivePRsSettleDelay = 5 * time.Second
	// autoArchiveCreatedSessionGrace covers a new session that stays CREATED
	// while its environment launches. An older one was never started.
	autoArchiveCreatedSessionGrace = 2 * time.Minute
)

// taskAutoArchiver runs the standard task archive lifecycle.
type taskAutoArchiver interface {
	ArchiveTaskTree(ctx context.Context, rootID string, cascade bool) (*taskservice.CascadeOutcome, error)
}

// SetTaskAutoArchiver enables archiving tasks whose linked PRs all merged.
func (s *Service) SetTaskAutoArchiver(archiver taskAutoArchiver) {
	s.taskAutoArchiver = archiver
}

type autoArchiveCheck int

const (
	// autoArchiveSettled means there is nothing left to wait for.
	autoArchiveSettled autoArchiveCheck = iota
	autoArchiveBusy
	autoArchiveIdle
)

// prAutoArchiveRuns keeps one settle worker per task. A signal that arrives
// while a worker runs makes that worker check once more before it exits.
type prAutoArchiveRuns struct {
	mu    sync.Mutex
	again map[string]bool
}

// begin reports whether the caller must start a worker.
func (r *prAutoArchiveRuns) begin(taskID string) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, running := r.again[taskID]; running {
		r.again[taskID] = true
		return false
	}
	if r.again == nil {
		r.again = make(map[string]bool)
	}
	r.again[taskID] = false
	return true
}

// finish reports whether the worker may exit.
func (r *prAutoArchiveRuns) finish(taskID string) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.again[taskID] {
		r.again[taskID] = false
		return false
	}
	delete(r.again, taskID)
	return true
}

func (r *prAutoArchiveRuns) abandon(taskID string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	delete(r.again, taskID)
}

// handleTaskPRAutoArchiveEvent starts the settle worker when a merged PR or MR
// is reported for a task that asked to be archived.
func (s *Service) handleTaskPRAutoArchiveEvent(ctx context.Context, change taskChange) {
	if s.taskAutoArchiver == nil || change.taskID == "" || !isMergedTaskPRState(change.state) {
		return
	}
	// A failed read still starts the worker, which retries it.
	task, err := s.repo.GetTask(ctx, change.taskID)
	if err == nil && !autoArchiveRequested(task) {
		return
	}
	s.startPRAutoArchive(change.taskID)
}

// recoverPendingPRAutoArchives resumes waits that a restart interrupted.
func (s *Service) recoverPendingPRAutoArchives(ctx context.Context) {
	lister, ok := s.repo.(interface {
		ListTasksWithMetadataKey(context.Context, string) ([]*models.Task, error)
	})
	if !ok || s.taskAutoArchiver == nil {
		return
	}
	tasks, err := lister.ListTasksWithMetadataKey(ctx, models.MetaKeyAutoArchiveOnPRsMergedPending)
	if err != nil {
		s.logger.Warn("failed to list pending PR auto-archives", zap.Error(err))
		return
	}
	for _, task := range tasks {
		if task.Metadata[models.MetaKeyAutoArchiveOnPRsMergedPending] == true {
			s.startPRAutoArchive(task.ID)
		}
	}
}

// startPRAutoArchive runs the settle worker on the CI automation worker
// lifecycle, so service shutdown cancels it.
func (s *Service) startPRAutoArchive(taskID string) {
	if !s.prAutoArchiveRuns.begin(taskID) {
		return
	}
	s.ciAutomationMu.Lock()
	defer s.ciAutomationMu.Unlock()
	if s.ciAutomationStopped {
		s.prAutoArchiveRuns.abandon(taskID)
		return
	}
	if s.ciAutomationCtx == nil {
		s.ciAutomationCtx, s.ciAutomationCancel = context.WithCancel(context.Background())
	}
	workerCtx := s.ciAutomationCtx
	s.ciAutomationWorkers.Add(1)
	go func() {
		defer s.ciAutomationWorkers.Done()
		s.runPRAutoArchive(workerCtx, taskID)
	}()
}

// runPRAutoArchive checks the task until it is archived or stops qualifying.
// It archives only on the second consecutive idle check, so the gap between a
// finished turn and the next dispatch does not count as idle.
func (s *Service) runPRAutoArchive(ctx context.Context, taskID string) {
	retryDelays := s.taskPRWorkflowRetryDelays
	if retryDelays == nil {
		retryDelays = defaultTaskPRWorkflowRetryDelays
	}
	settleDelay := s.autoArchivePRsSettleDelay
	if settleDelay <= 0 {
		settleDelay = defaultAutoArchivePRsSettleDelay
	}
	wasIdle, failures := false, 0
	for {
		delay := settleDelay
		check, err := s.checkPRAutoArchive(ctx, taskID, wasIdle)
		wasIdle = err == nil && check == autoArchiveIdle
		switch {
		case err != nil:
			if failures >= len(retryDelays) {
				s.logger.Error("PR auto-archive failed after retries", zap.String("task_id", taskID), zap.Error(err))
				s.prAutoArchiveRuns.abandon(taskID)
				return
			}
			s.logger.Warn("PR auto-archive failed; retrying", zap.String("task_id", taskID), zap.Error(err))
			delay = retryDelays[failures]
			failures++
		case check == autoArchiveBusy:
			failures = 0
		case check == autoArchiveSettled && s.prAutoArchiveRuns.finish(taskID):
			return
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(delay):
		}
	}
}

// checkPRAutoArchive re-reads the task, its linked requests, and its sessions.
// With archiveIfIdle it archives an idle task.
func (s *Service) checkPRAutoArchive(ctx context.Context, taskID string, archiveIfIdle bool) (autoArchiveCheck, error) {
	task, err := s.repo.GetTask(ctx, taskID)
	if errors.Is(err, taskrepo.ErrTaskNotFound) {
		return autoArchiveSettled, nil
	}
	if err != nil {
		return autoArchiveSettled, fmt.Errorf("load task: %w", err)
	}
	mergedAt, eligible, err := s.prAutoArchiveMergedAt(ctx, task)
	if err != nil {
		return autoArchiveSettled, err
	}
	if !eligible {
		return autoArchiveSettled, s.clearPRAutoArchivePending(ctx, task)
	}
	if err := s.markPRAutoArchivePending(ctx, task); err != nil {
		return autoArchiveSettled, err
	}
	busy, err := s.taskBusyForAutoArchive(ctx, taskID)
	if err != nil || busy {
		return autoArchiveBusy, err
	}
	if !archiveIfIdle {
		return autoArchiveIdle, nil
	}
	return autoArchiveSettled, s.archivePRMergedTask(ctx, task, mergedAt)
}

func autoArchiveRequested(task *models.Task) bool {
	if task == nil || task.ArchivedAt != nil || task.IsEphemeral {
		return false
	}
	if task.AgentProjectID != "" && task.ParentID == "" {
		return false
	}
	return task.Metadata[models.MetaKeyAutoArchiveOnPRsMerged] == true
}

// prAutoArchiveMergedAt returns the latest merge time of the task's linked
// requests, and whether that merge qualifies the task for archiving.
func (s *Service) prAutoArchiveMergedAt(ctx context.Context, task *models.Task) (time.Time, bool, error) {
	if !autoArchiveRequested(task) {
		return time.Time{}, false, nil
	}
	linked, err := s.allTaskChanges(ctx, task.ID)
	if err != nil || len(linked) == 0 {
		return time.Time{}, false, err
	}
	var latest time.Time
	for _, change := range linked {
		if !isMergedTaskPRState(change.state) {
			return time.Time{}, false, nil
		}
		if at := taskPROutcomeTime(change.mergedAt); at.After(latest) {
			latest = at
		}
	}
	// Providers report merge times to the second.
	enabledAt, ok := taskMetadataTime(task, models.MetaKeyAutoArchiveOnPRsMergedEnabledAt)
	if !ok || latest.Before(enabledAt.Truncate(time.Second)) {
		return time.Time{}, false, nil
	}
	triggeredAt, ok := taskMetadataTime(task, models.MetaKeyAutoArchiveOnPRsMergedLastTriggeredAt)
	if ok && !latest.After(triggeredAt) {
		return time.Time{}, false, nil
	}
	return latest, true, nil
}

func isMergedTaskPRState(state string) bool {
	return strings.EqualFold(strings.TrimSpace(state), taskPRStateMerged)
}

func taskMetadataTime(task *models.Task, key string) (time.Time, bool) {
	value, ok := task.Metadata[key].(string)
	if !ok {
		return time.Time{}, false
	}
	at, err := time.Parse(time.RFC3339Nano, value)
	return at, err == nil
}

func (s *Service) markPRAutoArchivePending(ctx context.Context, task *models.Task) error {
	if task.Metadata[models.MetaKeyAutoArchiveOnPRsMergedPending] == true {
		return nil
	}
	_, err := s.repo.SetTaskMetadataKeyIfNotArchived(ctx, task.ID, models.MetaKeyAutoArchiveOnPRsMergedPending, true)
	return err
}

func (s *Service) clearPRAutoArchivePending(ctx context.Context, task *models.Task) error {
	if _, ok := task.Metadata[models.MetaKeyAutoArchiveOnPRsMergedPending]; !ok {
		return nil
	}
	_, err := s.repo.RemoveTaskMetadataKey(ctx, task.ID, models.MetaKeyAutoArchiveOnPRsMergedPending)
	return err
}

// taskBusyForAutoArchive reports whether an agent turn, a queued message, or a
// PR automation pass that may still prompt the agent is outstanding.
func (s *Service) taskBusyForAutoArchive(ctx context.Context, taskID string) (bool, error) {
	if s.taskPRAutomationInFlight(taskID) {
		return true, nil
	}
	sessions, err := s.repo.ListTaskSessions(ctx, taskID)
	if err != nil {
		return false, fmt.Errorf("list task sessions: %w", err)
	}
	for _, session := range sessions {
		if session != nil && s.sessionBusyForAutoArchive(ctx, session) {
			return true, nil
		}
	}
	return false, nil
}

func (s *Service) sessionBusyForAutoArchive(ctx context.Context, session *models.TaskSession) bool {
	switch session.State {
	case models.TaskSessionStateStarting, models.TaskSessionStateRunning:
		return true
	case models.TaskSessionStateCreated:
		if time.Since(session.UpdatedAt) < autoArchiveCreatedSessionGrace {
			return true
		}
	}
	if isTerminalSessionState(session.State) {
		return false
	}
	if s.isCancelInFlight(session.ID) || s.isQueuedDispatchInFlight(session.ID) || s.isSteerInFlight(session.ID) {
		return true
	}
	if s.messageQueue != nil && len(s.messageQueue.GetStatus(ctx, session.ID).Entries) > 0 {
		return true
	}
	return s.sessionHasLiveClarification(ctx, session.ID) || s.sessionTurnGuardHeld(session.ID)
}

// sessionTurnGuardHeld reports whether a turn boundary is being processed.
func (s *Service) sessionTurnGuardHeld(sessionID string) bool {
	lock, release := s.acquireCancelInFlightGuard(sessionID)
	defer release()
	if !lock.TryLock() {
		return true
	}
	lock.Unlock()
	return false
}

func (s *Service) taskPRAutomationInFlight(taskID string) bool {
	if s.ciAutomationInFlight.HasTask(taskID) {
		return true
	}
	found := false
	s.mrAutomationInFlight.Range(func(key, _ any) bool {
		name, ok := key.(string)
		found = ok && strings.HasPrefix(name, taskID+"|")
		return !found
	})
	return found
}

// archivePRMergedTask archives the single task and records the merge that
// caused it, so unarchiving does not replay it.
func (s *Service) archivePRMergedTask(ctx context.Context, task *models.Task, mergedAt time.Time) error {
	if _, err := s.taskAutoArchiver.ArchiveTaskTree(ctx, task.ID, false); err != nil {
		// Cleanup can fail after the archive committed.
		current, loadErr := s.repo.GetTask(ctx, task.ID)
		if loadErr != nil || current == nil || current.ArchivedAt == nil {
			return fmt.Errorf("archive task: %w", err)
		}
		s.logger.Warn("task archived with cleanup errors", zap.String("task_id", task.ID), zap.Error(err))
	}
	s.logger.Info("archived task after all linked PRs merged", zap.String("task_id", task.ID))
	if err := s.repo.SetTaskMetadataKey(ctx, task.ID,
		models.MetaKeyAutoArchiveOnPRsMergedLastTriggeredAt, mergedAt.Format(time.RFC3339Nano)); err != nil {
		return fmt.Errorf("record auto-archive trigger: %w", err)
	}
	if _, err := s.repo.RemoveTaskMetadataKey(ctx, task.ID, models.MetaKeyAutoArchiveOnPRsMergedPending); err != nil {
		return fmt.Errorf("clear pending auto-archive: %w", err)
	}
	return nil
}
