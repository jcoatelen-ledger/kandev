package handlers

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/kandev/kandev/internal/auth/authn"
	"github.com/kandev/kandev/internal/task/dto"
	"github.com/kandev/kandev/internal/task/models"
	"github.com/stretchr/testify/require"
)

const autoArchivePath = "/api/v1/tasks/protocol-fields/auto-archive-on-prs-merged"

func patchAutoArchive(ctx context.Context, f fieldProtocolFixture, path, body string) *httptest.ResponseRecorder {
	request := httptest.NewRequest(http.MethodPatch, path, strings.NewReader(body)).WithContext(ctx)
	response := httptest.NewRecorder()
	f.router.ServeHTTP(response, request)
	return response
}

func storedTask(t *testing.T, f fieldProtocolFixture) *models.Task {
	t.Helper()
	task, err := f.gate.Repository.GetTask(context.Background(), "protocol-fields")
	require.NoError(t, err)
	return task
}

// @covers AC-TASKS-AUTO-ARCHIVE-ON-PRS-MERGED-001.1, AC-TASKS-AUTO-ARCHIVE-ON-PRS-MERGED-001.4
func TestHTTPUpdateTaskAutoArchiveOnPRsMerged(t *testing.T) {
	gin.SetMode(gin.TestMode)
	f := fieldProtocolPair(t)[0]
	ctx := context.Background()
	before := time.Now().UTC()

	response := patchAutoArchive(ctx, f, autoArchivePath, `{"enabled":true}`)
	require.Equal(t, http.StatusOK, response.Code, response.Body.String())
	var body dto.TaskDTO
	require.NoError(t, json.Unmarshal(response.Body.Bytes(), &body))
	require.Equal(t, true, body.Metadata[models.MetaKeyAutoArchiveOnPRsMerged])
	require.NotContains(t, body.Metadata, models.MetaKeyAutoArchiveOnPRsMergedEnabledAt)
	require.NotEmpty(t, f.published, "the change must be broadcast")

	enabled := storedTask(t, f)
	require.Equal(t, "current", enabled.Metadata["keep"])
	enabledAt, ok := enabled.Metadata[models.MetaKeyAutoArchiveOnPRsMergedEnabledAt].(string)
	require.True(t, ok, "enabled_at must be stored")
	parsed, err := time.Parse(time.RFC3339Nano, enabledAt)
	require.NoError(t, err)
	require.False(t, parsed.Before(before))

	require.Equal(t, http.StatusOK, patchAutoArchive(ctx, f, autoArchivePath, `{"enabled":true}`).Code)
	require.Equal(t, enabledAt, storedTask(t, f).Metadata[models.MetaKeyAutoArchiveOnPRsMergedEnabledAt],
		"re-enabling must keep the original boundary")

	require.NoError(t, f.gate.SetTaskMetadataKey(ctx, "protocol-fields", models.MetaKeyAutoArchiveOnPRsMergedPending, true))
	require.Equal(t, http.StatusOK, patchAutoArchive(ctx, f, autoArchivePath, `{"enabled":false}`).Code)
	disabled := storedTask(t, f)
	require.Equal(t, false, disabled.Metadata[models.MetaKeyAutoArchiveOnPRsMerged])
	require.Nil(t, disabled.Metadata[models.MetaKeyAutoArchiveOnPRsMergedEnabledAt])
	require.Equal(t, false, disabled.Metadata[models.MetaKeyAutoArchiveOnPRsMergedPending])
}

// @covers AC-TASKS-AUTO-ARCHIVE-ON-PRS-MERGED-001.1
func TestHTTPUpdateTaskAutoArchiveOnPRsMergedErrors(t *testing.T) {
	gin.SetMode(gin.TestMode)
	f := fieldProtocolPair(t, "owner")[0]
	ctx := context.Background()
	before := storedTask(t, f)

	for _, body := range []string{`{}`, `{"enabled":null}`, `{"enabled":"true"}`, `{"enabled":true,"x":1}`, `{"enabled":`, `{"enabled":true} {}`} {
		require.Equal(t, http.StatusBadRequest, patchAutoArchive(ctx, f, autoArchivePath, body).Code, body)
	}
	require.NoError(t, f.gate.UpsertWorkspaceMember(ctx, &models.WorkspaceMember{WorkspaceID: "protocol-ws", UserID: "viewer", Role: "viewer"}))
	for _, tt := range []struct {
		user, path string
		status     int
	}{
		{"viewer", autoArchivePath, http.StatusForbidden},
		{"foreign", autoArchivePath, http.StatusNotFound},
		{"foreign", "/api/v1/tasks/missing/auto-archive-on-prs-merged", http.StatusNotFound},
	} {
		identity := authn.WithIdentity(ctx, authn.Identity{UserID: tt.user, Role: authn.RoleMember})
		response := patchAutoArchive(identity, f, tt.path, `{"enabled":true}`)
		require.Equal(t, tt.status, response.Code, response.Body.String())
	}
	require.Equal(t, before, storedTask(t, f))
	require.Empty(t, f.published)
}
