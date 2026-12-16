package chat

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"sync"

	"github.com/gin-gonic/gin"

	"recomp/backend/internal/gemini"
)

// Handler exposes HTTP endpoints for Coach chat sessions and SSE streaming.
type Handler struct {
	service *Service
}

// NewHandler creates a chat Handler.
func NewHandler(service *Service) *Handler {
	return &Handler{service: service}
}

func (h *Handler) ListSessions(c *gin.Context) {
	userID := c.GetString("user_id")
	sessions, err := h.service.ListSessions(c.Request.Context(), userID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "No s'han pogut llistar les converses"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"sessions": sessions})
}

type createSessionRequest struct {
	Title string `json:"title"`
}

func (h *Handler) CreateSession(c *gin.Context) {
	var req createSessionRequest
	_ = c.ShouldBindJSON(&req)
	userID := c.GetString("user_id")
	sess, err := h.service.CreateSession(c.Request.Context(), userID, req.Title)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "No s'ha pogut crear la conversa"})
		return
	}
	c.JSON(http.StatusCreated, sess)
}

func (h *Handler) DeleteSession(c *gin.Context) {
	userID := c.GetString("user_id")
	sessionID := c.Param("id")
	err := h.service.DeleteSession(c.Request.Context(), userID, sessionID)
	if errors.Is(err, ErrSessionNotFound) {
		c.JSON(http.StatusNotFound, gin.H{"error": err.Error()})
		return
	}
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "No s'ha pogut eliminar la conversa"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"ok": true})
}

func (h *Handler) ListMessages(c *gin.Context) {
	userID := c.GetString("user_id")
	sessionID := c.Param("id")
	msgs, err := h.service.ListMessages(c.Request.Context(), userID, sessionID)
	if errors.Is(err, ErrSessionNotFound) {
		c.JSON(http.StatusNotFound, gin.H{"error": err.Error()})
		return
	}
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Error carregant missatges"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"messages": msgs})
}

type sendMessageRequest struct {
	Content  string `json:"content" binding:"required"`
	Retry    bool   `json:"retry"`
	Provider string `json:"provider"`
}

func (h *Handler) StreamMessage(c *gin.Context) {
	var req sendMessageRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Cal indicar el contingut del missatge"})
		return
	}

	userID := c.GetString("user_id")
	sessionID := c.Param("id")

	c.Header("Content-Type", "text/event-stream")
	c.Header("Cache-Control", "no-cache")
	c.Header("Connection", "keep-alive")
	c.Header("X-Accel-Buffering", "no")

	flusher, hasFlusher := c.Writer.(http.Flusher)
	var emitMu sync.Mutex
	_, _ = fmt.Fprint(c.Writer, ": connected\n\n")
	if hasFlusher {
		flusher.Flush()
	}

	emit := func(eventName string, data any) error {
		raw, err := json.Marshal(data)
		if err != nil {
			return err
		}
		emitMu.Lock()
		defer emitMu.Unlock()
		if _, err := fmt.Fprintf(c.Writer, "event: %s\ndata: %s\n\n", eventName, string(raw)); err != nil {
			return err
		}
		if hasFlusher {
			flusher.Flush()
		}
		return nil
	}

	err := h.service.StreamMessage(c.Request.Context(), userID, sessionID, req.Content, req.Retry, req.Provider, emit)
	if err != nil {
		msg := err.Error()
		if errors.Is(err, gemini.ErrNotConfigured) {
			msg = gemini.ErrNotConfigured.Error()
		}
		_ = emit("error", map[string]any{"error": msg})
	}
}
