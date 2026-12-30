package orchestrator

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/events"
	"github.com/kandev/kandev/internal/events/bus"
	"github.com/kandev/kandev/internal/github"
	"github.com/kandev/kandev/internal/gitlab"
	"github.com/kandev/kandev/internal/task/models"
	sqliterepo "github.com/kandev/kandev/internal/task/repository/sqlite"
	taskservice "github.com/kandev/kandev/internal/task/service"
)

const (
	autoArchiveTaskID    = "task-auto-archive"
	autoArchiveSessionID = "session-auto-archive"
	autoArchiveSettle    = 5 * time.Millisecond
	autoArchiveWait      = 3 * time.Second
	autoArchiveTick      = 5 * time.Millisecond
	// autoArchiveQuiet spans many settle checks, so an archive that was going
	// to happen has happened.
	autoArchiveQuiet = 100 * time.Millisecond
)

type fakeAutoArchiver struct {
	mu       sync.Mutex
	repo     *sqliterepo.Repository
	calls    []string
	cascades []bool
	failures int
}

func (f *fakeAutoArchiver) ArchiveTaskTree(ctx context.Context, rootID string, cascade bool) (*taskservice.CascadeOutcome, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, rootID)
	f.cascades = append(f.cascades, cascade)
	if f.failures > 0 {
		f.failures--
		return nil, errors.New("archive failed")
	}
	if err := f.repo.ArchiveTask(ctx, rootID); err != nil {
		return nil, err
	}
	return &taskservice.CascadeOutcome{ArchivedTaskIDs: []string{rootID}}, nil
}

func (f *fakeAutoArchiver) count() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.calls)
}

// linkedPRStore is the fixture's PR association rows, safe to change while the
// settle worker reads them.
type linkedPRStore struct {
	mu  sync.Mutex
	prs []*github.TaskPR
	err error
}

func (s *linkedPRStore) set(prs ...*github.TaskPR) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.prs = prs
}

func (s *linkedPRStore) fail(err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.err = err
}

func (s *linkedPRStore) list(_ context.Context, taskIDs []string) (map[string][]*github.TaskPR, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.err != nil {
		return nil, s.err
	}
	result := make(map[string][]*github.TaskPR, len(taskIDs))
	for _, taskID := range taskIDs {
		result[taskID] = append(result[taskID], s.prs...)
	}
	return result, nil
}

type autoArchiveFixture struct {
	prs      *linkedPRStore
	svc      *Service
	repo     *sqliterepo.Repository
	github   *mockGitHubService
	archiver *fakeAutoArchiver
}

func newAutoArchiveFixture(t *testing.T, state models.TaskSessionState) *autoArchiveFixture {
	t.Helper()
	repo := setupTestRepo(t)
	seedTaskAndSession(t, repo, autoArchiveTaskID, autoArchiveSessionID, state)
	svc := createTestService(repo, newMockStepGetter(), newMockTaskRepo())
	prs := &linkedPRStore{}
	gh := &mockGitHubService{taskPRListFunc: prs.list}
	svc.SetGitHubService(gh)
	archiver := &fakeAutoArchiver{repo: repo}
	svc.SetTaskAutoArchiver(archiver)
	svc.autoArchivePRsSettleDelay = autoArchiveSettle
	svc.taskPRWorkflowRetryDelays = []time.Duration{autoArchiveSettle}
	t.Cleanup(svc.stopCIAutomationWorkers)
	f := &autoArchiveFixture{prs: prs, svc: svc, repo: repo, github: gh, archiver: archiver}
	f.setMetadata(t, models.MetaKeyAutoArchiveOnPRsMerged, true)
	f.setMetadata(t, models.MetaKeyAutoArchiveOnPRsMergedEnabledAt,
		time.Now().UTC().Add(-time.Hour).Format(time.RFC3339Nano))
	return f
}

func (f *autoArchiveFixture) setMetadata(t *testing.T, key string, value interface{}) {
	t.Helper()
	require.NoError(t, f.repo.SetTaskMetadataKey(context.Background(), autoArchiveTaskID, key, value))
}

func (f *autoArchiveFixture) task(t *testing.T) *models.Task {
	t.Helper()
	task, err := f.repo.GetTask(context.Background(), autoArchiveTaskID)
	require.NoError(t, err)
	return task
}

func autoArchivePR(number int, state string) *github.TaskPR {
	pr := &github.TaskPR{
		TaskID: autoArchiveTaskID, Owner: "acme", Repo: "widgets", PRNumber: number,
		PRURL: "https://github.com/acme/widgets/pull/1", State: state,
	}
	if state == taskPRStateMerged {
		mergedAt := time.Now().UTC()
		pr.MergedAt = &mergedAt
	}
	return pr
}

func (f *autoArchiveFixture) publish(t *testing.T, pr *github.TaskPR) {
	t.Helper()
	snapshot := *pr
	require.NoError(t, f.svc.handleTaskPRUpdated(context.Background(),
		bus.NewEvent(events.GitHubTaskPRUpdated, "test", &snapshot)))
}

func (f *autoArchiveFixture) requireArchived(t *testing.T) {
	t.Helper()
	require.Eventually(t, func() bool { return f.task(t).ArchivedAt != nil }, autoArchiveWait, autoArchiveTick)
}

func (f *autoArchiveFixture) requireNotArchived(t *testing.T) {
	t.Helper()
	time.Sleep(autoArchiveQuiet)
	require.Zero(t, f.archiver.count())
	require.Nil(t, f.task(t).ArchivedAt)
}

func (f *autoArchiveFixture) requirePending(t *testing.T) {
	t.Helper()
	require.Eventually(t, func() bool {
		return f.task(t).Metadata[models.MetaKeyAutoArchiveOnPRsMergedPending] == true
	}, autoArchiveWait, autoArchiveTick)
}

func (f *autoArchiveFixture) requireNotPending(t *testing.T) {
	t.Helper()
	require.Eventually(t, func() bool {
		_, ok := f.task(t).Metadata[models.MetaKeyAutoArchiveOnPRsMergedPending]
		return !ok
	}, autoArchiveWait, autoArchiveTick)
}

// @covers AC-TASKS-AUTO-ARCHIVE-ON-PRS-MERGED-001.2
func TestTaskPRAutoArchive_ArchivesOnceEveryLinkedPRMerged(t *testing.T) {
	f := newAutoArchiveFixture(t, models.TaskSessionStateWaitingForInput)
	first := autoArchivePR(1, "merged")
	second := autoArchivePR(2, "open")
	f.prs.set(first, second)

	f.publish(t, first)
	f.requireNotArchived(t)

	merged := autoArchivePR(2, "merged")
	f.prs.set(first, merged)
	f.publish(t, merged)

	f.requireArchived(t)
	require.Equal(t, []bool{false}, f.archiver.cascades)
	f.requireNotPending(t)
	require.Equal(t, merged.MergedAt.Format(time.RFC3339Nano),
		f.task(t).Metadata[models.MetaKeyAutoArchiveOnPRsMergedLastTriggeredAt])
}

// @covers AC-TASKS-AUTO-ARCHIVE-ON-PRS-MERGED-001.2, AC-TASKS-AUTO-ARCHIVE-ON-PRS-MERGED-001.3
func TestTaskPRAutoArchive_CountsGitLabMergeRequests(t *testing.T) {
	f := newAutoArchiveFixture(t, models.TaskSessionStateWaitingForInput)
	mrs := &mockGitLabMRAutomationService{}
	f.svc.SetGitLabMRAutomationService(mrs)
	pr := autoArchivePR(1, "merged")
	f.prs.set(pr)
	mr := linkedTaskMR(7, "opened")
	mr.TaskID = autoArchiveTaskID
	mrs.taskMRs = []*gitlab.TaskMR{mr}

	f.publish(t, pr)
	f.requireNotArchived(t)
	// The settle worker has exited, so the MR rows can change.
	f.svc.ciAutomationWorkers.Wait()

	merged := *mr
	mergedAt := time.Now().UTC()
	merged.State, merged.MergedAt = "merged", &mergedAt
	mrs.taskMRs = []*gitlab.TaskMR{&merged}
	delivered := merged
	require.NoError(t, f.svc.handleGitLabTaskMRUpdated(context.Background(), bus.NewEvent(
		events.GitLabTaskMRUpdated, "test", &gitlab.TaskMRUpdatedEvent{TaskMR: &delivered})))

	f.requireArchived(t)
}

// @covers AC-TASKS-AUTO-ARCHIVE-ON-PRS-MERGED-001.3, AC-TASKS-AUTO-ARCHIVE-ON-PRS-MERGED-001.4, AC-TASKS-AUTO-ARCHIVE-ON-PRS-MERGED-001.6
func TestTaskPRAutoArchive_SkipsIneligibleTasks(t *testing.T) {
	future := time.Now().UTC().Add(time.Hour).Format(time.RFC3339Nano)
	cases := map[string]func(t *testing.T, f *autoArchiveFixture){
		"disabled": func(t *testing.T, f *autoArchiveFixture) {
			f.setMetadata(t, models.MetaKeyAutoArchiveOnPRsMerged, false)
		},
		"merged before enable": func(t *testing.T, f *autoArchiveFixture) {
			f.setMetadata(t, models.MetaKeyAutoArchiveOnPRsMergedEnabledAt, future)
		},
		"no enable boundary": func(t *testing.T, f *autoArchiveFixture) {
			f.setMetadata(t, models.MetaKeyAutoArchiveOnPRsMergedEnabledAt, "")
		},
		"already triggered": func(t *testing.T, f *autoArchiveFixture) {
			f.setMetadata(t, models.MetaKeyAutoArchiveOnPRsMergedLastTriggeredAt, future)
		},
		"ephemeral": func(t *testing.T, f *autoArchiveFixture) {
			_, err := f.repo.DB().Exec(`UPDATE tasks SET is_ephemeral = 1 WHERE id = ?`, autoArchiveTaskID)
			require.NoError(t, err)
		},
		"no linked PR": func(_ *testing.T, f *autoArchiveFixture) {
			f.prs.set()
		},
		"unreadable PRs": func(_ *testing.T, f *autoArchiveFixture) {
			f.prs.fail(errors.New("store unavailable"))
		},
	}
	for name, arrange := range cases {
		t.Run(name, func(t *testing.T) {
			f := newAutoArchiveFixture(t, models.TaskSessionStateWaitingForInput)
			merged := autoArchivePR(1, "merged")
			f.prs.set(merged)
			arrange(t, f)

			f.publish(t, merged)

			f.requireNotArchived(t)
		})
	}
}

// @covers AC-TASKS-AUTO-ARCHIVE-ON-PRS-MERGED-001.5
func TestTaskPRAutoArchive_WaitsForRunningTurn(t *testing.T) {
	f := newAutoArchiveFixture(t, models.TaskSessionStateRunning)
	merged := autoArchivePR(1, "merged")
	f.prs.set(merged)

	f.publish(t, merged)
	f.requirePending(t)
	f.requireNotArchived(t)

	require.NoError(t, f.repo.UpdateTaskSessionState(context.Background(), autoArchiveSessionID,
		models.TaskSessionStateWaitingForInput, ""))
	f.requireArchived(t)
}

// @covers AC-TASKS-AUTO-ARCHIVE-ON-PRS-MERGED-001.5
func TestTaskPRAutoArchive_WaitsForQueuedMessages(t *testing.T) {
	f := newAutoArchiveFixture(t, models.TaskSessionStateWaitingForInput)
	_, err := f.svc.messageQueue.QueueMessage(context.Background(), autoArchiveSessionID, autoArchiveTaskID,
		"one more thing", "", "user-1", false, nil)
	require.NoError(t, err)
	merged := autoArchivePR(1, "merged")
	f.prs.set(merged)

	f.publish(t, merged)
	f.requirePending(t)
	f.requireNotArchived(t)

	_, err = f.svc.messageQueue.PurgeTask(context.Background(), autoArchiveTaskID)
	require.NoError(t, err)
	f.requireArchived(t)
}

// @covers AC-TASKS-AUTO-ARCHIVE-ON-PRS-MERGED-001.5
func TestTaskPRAutoArchive_WaitsForRunningPRAutomation(t *testing.T) {
	f := newAutoArchiveFixture(t, models.TaskSessionStateWaitingForInput)
	f.github.ciOptionsStarted = make(chan struct{})
	f.github.ciOptionsBlock = make(chan struct{})
	merged := autoArchivePR(1, "merged")
	f.prs.set(merged)

	f.publish(t, merged)
	<-f.github.ciOptionsStarted
	f.requireNotArchived(t)

	close(f.github.ciOptionsBlock)
	f.requireArchived(t)
}

// @covers AC-TASKS-AUTO-ARCHIVE-ON-PRS-MERGED-001.5
func TestTaskPRAutoArchive_PendingClearedWhenNoLongerEligible(t *testing.T) {
	cases := map[string]func(t *testing.T, f *autoArchiveFixture, merged *github.TaskPR){
		"preference disabled": func(t *testing.T, f *autoArchiveFixture, _ *github.TaskPR) {
			f.setMetadata(t, models.MetaKeyAutoArchiveOnPRsMerged, false)
		},
		"new open PR linked": func(_ *testing.T, f *autoArchiveFixture, merged *github.TaskPR) {
			f.prs.set(merged, autoArchivePR(2, "open"))
		},
	}
	for name, change := range cases {
		t.Run(name, func(t *testing.T) {
			f := newAutoArchiveFixture(t, models.TaskSessionStateRunning)
			merged := autoArchivePR(1, "merged")
			f.prs.set(merged)
			f.publish(t, merged)
			f.requirePending(t)

			change(t, f, merged)

			f.requireNotPending(t)
			require.NoError(t, f.repo.UpdateTaskSessionState(context.Background(), autoArchiveSessionID,
				models.TaskSessionStateWaitingForInput, ""))
			f.requireNotArchived(t)
		})
	}
}

// @covers AC-TASKS-AUTO-ARCHIVE-ON-PRS-MERGED-001.3
func TestTaskPRAutoArchive_RetriesFailedArchive(t *testing.T) {
	f := newAutoArchiveFixture(t, models.TaskSessionStateWaitingForInput)
	f.archiver.failures = 1
	merged := autoArchivePR(1, "merged")
	f.prs.set(merged)

	f.publish(t, merged)

	f.requireArchived(t)
	require.Equal(t, 2, f.archiver.count())
}

// @covers AC-TASKS-AUTO-ARCHIVE-ON-PRS-MERGED-001.5
func TestTaskPRAutoArchive_RecoversPendingTaskOnStartup(t *testing.T) {
	f := newAutoArchiveFixture(t, models.TaskSessionStateWaitingForInput)
	merged := autoArchivePR(1, "merged")
	f.prs.set(merged)
	f.setMetadata(t, models.MetaKeyAutoArchiveOnPRsMergedPending, true)

	f.svc.recoverPendingPRAutoArchives(context.Background())

	f.requireArchived(t)
}

// @covers AC-TASKS-AUTO-ARCHIVE-ON-PRS-MERGED-001.6
func TestTaskPRAutoArchive_NotRequestedForCoordinatorRoot(t *testing.T) {
	task := &models.Task{
		AgentProjectID: "project-1",
		Metadata:       map[string]interface{}{models.MetaKeyAutoArchiveOnPRsMerged: true},
	}
	require.False(t, autoArchiveRequested(task))
	task.ParentID = "coordinator"
	require.True(t, autoArchiveRequested(task), "a project worker can be auto-archived")
}
