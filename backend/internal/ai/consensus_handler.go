package ai

import (
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
)

// ConsensusLogHandler exposes authenticated endpoints for per-user AI consensus logs.
type ConsensusLogHandler struct {
	reader ConsensusLogReader
}

// NewConsensusLogHandler creates a ConsensusLogHandler.
func NewConsensusLogHandler(reader ConsensusLogReader) *ConsensusLogHandler {
	return &ConsensusLogHandler{reader: reader}
}

func parseLogID(c *gin.Context) (int64, bool) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id <= 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Identificador de log no vàlid"})
		return 0, false
	}
	return id, true
}

func (h *ConsensusLogHandler) ListLogs(c *gin.Context) {
	userID := c.GetString("user_id")
	taskType := strings.TrimSpace(c.Query("task_type"))
	if taskType != "" && !IsValidConsensusTaskType(taskType) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Tipus de tasca no vàlid (meal, body o nutrition_plan)"})
		return
	}
	limit, _ := strconv.Atoi(c.Query("limit"))
	offset, _ := strconv.Atoi(c.Query("offset"))

	items, total, err := h.reader.ListByUser(c.Request.Context(), userID, taskType, limit, offset)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "No s'han pogut carregar els logs de consens"})
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"logs":  items,
		"total": total,
	})
}

func (h *ConsensusLogHandler) GetLog(c *gin.Context) {
	id, ok := parseLogID(c)
	if !ok {
		return
	}
	userID := c.GetString("user_id")
	entry, err := h.reader.GetByID(c.Request.Context(), userID, id)
	if errors.Is(err, ErrConsensusLogNotFound) {
		c.JSON(http.StatusNotFound, gin.H{"error": err.Error()})
		return
	}
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "No s'ha pogut carregar el log de consens"})
		return
	}
	c.JSON(http.StatusOK, entry)
}

func (h *ConsensusLogHandler) DeleteLog(c *gin.Context) {
	id, ok := parseLogID(c)
	if !ok {
		return
	}
	userID := c.GetString("user_id")
	err := h.reader.DeleteByID(c.Request.Context(), userID, id)
	if errors.Is(err, ErrConsensusLogNotFound) {
		c.JSON(http.StatusNotFound, gin.H{"error": err.Error()})
		return
	}
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "No s'ha pogut eliminar el log de consens"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"ok": true})
}
