package service

import (
	"context"
	"time"

	"github.com/kandev/kandev/internal/authz"
	"github.com/kandev/kandev/internal/task/models"
)

// UpdateTaskAutoArchiveOnPRsMerged persists the task's auto-archive preference.
// The enable boundary is written only when the preference turns on, so merges
// observed before it never qualify.
func (s *Service) UpdateTaskAutoArchiveOnPRsMerged(ctx context.Context, id string, enabled bool) (*models.Task, error) {
	if err := s.authorizeTaskScope(ctx, id, authz.ScopeTaskWrite); err != nil {
		return nil, err
	}
	task, err := s.tasks.GetTask(ctx, id)
	if err != nil {
		return nil, err
	}
	patch := map[string]interface{}{models.MetaKeyAutoArchiveOnPRsMerged: enabled}
	switch {
	case !enabled:
		patch[models.MetaKeyAutoArchiveOnPRsMergedEnabledAt] = nil
		patch[models.MetaKeyAutoArchiveOnPRsMergedPending] = false
	case task.Metadata[models.MetaKeyAutoArchiveOnPRsMerged] != true:
		patch[models.MetaKeyAutoArchiveOnPRsMergedEnabledAt] = time.Now().UTC().Format(time.RFC3339Nano)
		patch[models.MetaKeyAutoArchiveOnPRsMergedPending] = false
	}
	return s.UpdateTaskMetadata(ctx, id, patch)
}
