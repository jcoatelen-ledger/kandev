package handlers

import (
	"encoding/json"
	"io"
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/kandev/kandev/internal/task/dto"
)

const errEnabledMustBeBoolean = "enabled must be a boolean"

type httpUpdateTaskAutoArchiveOnPRsMergedRequest struct {
	Enabled *bool `json:"enabled"`
}

func (h *TaskHandlers) httpUpdateTaskAutoArchiveOnPRsMerged(c *gin.Context) {
	var body httpUpdateTaskAutoArchiveOnPRsMergedRequest
	decoder := json.NewDecoder(c.Request.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&body); err != nil || body.Enabled == nil ||
		decoder.Decode(&struct{}{}) != io.EOF {
		c.JSON(http.StatusBadRequest, gin.H{dependencyKeyError: errEnabledMustBeBoolean})
		return
	}
	task, err := h.service.UpdateTaskAutoArchiveOnPRsMerged(c.Request.Context(), c.Param("id"), *body.Enabled)
	if err != nil {
		handleNotFound(c, h.logger, err, "task not updated")
		return
	}
	c.JSON(http.StatusOK, dto.FromTask(task))
}
