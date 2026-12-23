package body

import (
	"errors"
	"io"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"

	"recomp/backend/internal/gemini"
)

// Handler exposes HTTP endpoints for body metrics and Gemini visual progress reviews.
type Handler struct {
	service *Service
}

// NewHandler creates a body Handler.
func NewHandler(service *Service) *Handler {
	return &Handler{service: service}
}

func (h *Handler) ListMetrics(c *gin.Context) {
	userID := c.GetString("user_id")
	limit, _ := strconv.Atoi(c.Query("limit"))
	res, err := h.service.ListMetrics(c.Request.Context(), userID, limit)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "No s'han pogut carregar les mètriques corporals"})
		return
	}
	c.JSON(http.StatusOK, res)
}

func (h *Handler) UpsertMetric(c *gin.Context) {
	var in UpsertMetricInput
	if err := c.ShouldBindJSON(&in); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Dades corporals no vàlides"})
		return
	}
	userID := c.GetString("user_id")
	dateParam := c.Param("date")
	saved, err := h.service.UpsertMetric(c.Request.Context(), userID, dateParam, in)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, saved)
}

func (h *Handler) DeleteMetric(c *gin.Context) {
	userID := c.GetString("user_id")
	dateParam := c.Param("date")
	err := h.service.DeleteMetric(c.Request.Context(), userID, dateParam)
	if errors.Is(err, ErrMetricNotFound) {
		c.JSON(http.StatusNotFound, gin.H{"error": err.Error()})
		return
	}
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "No s'ha pogut eliminar el registre"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"ok": true})
}

func (h *Handler) DeletePhoto(c *gin.Context) {
	userID := c.GetString("user_id")
	dateParam := c.Param("date")
	side := c.Param("side")
	err := h.service.DeletePhoto(c.Request.Context(), userID, dateParam, side)
	if errors.Is(err, ErrMetricNotFound) {
		c.JSON(http.StatusNotFound, gin.H{"error": err.Error()})
		return
	}
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"ok": true})
}

func parseOptionalFloat(raw string) (*float64, error) {
	if raw == "" {
		return nil, nil
	}
	v, err := strconv.ParseFloat(raw, 64)
	if err != nil {
		return nil, err
	}
	return &v, nil
}

func (h *Handler) AnalyzeProgress(c *gin.Context) {
	userID := c.GetString("user_id")
	recordedAt := c.PostForm("recorded_at")

	weightPtr, err := parseOptionalFloat(c.PostForm("weight_kg"))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Pes no vàlid"})
		return
	}
	waistPtr, err := parseOptionalFloat(c.PostForm("waist_cm"))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Perímetre de cintura no vàlid"})
		return
	}

	var notesPtr *string
	if n := c.PostForm("notes"); n != "" {
		notesPtr = &n
	}

	var frontReader io.Reader
	if fh, err := c.FormFile("front_photo"); err == nil && fh != nil {
		f, openErr := fh.Open()
		if openErr != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "No s'ha pogut llegir la foto frontal"})
			return
		}
		defer f.Close()
		frontReader = f
	}

	var sideReader io.Reader
	if fh, err := c.FormFile("side_photo"); err == nil && fh != nil {
		f, openErr := fh.Open()
		if openErr != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "No s'ha pogut llegir la foto lateral"})
			return
		}
		defer f.Close()
		sideReader = f
	}

	res, err := h.service.AnalyzeProgress(
		c.Request.Context(),
		userID,
		recordedAt,
		weightPtr,
		waistPtr,
		notesPtr,
		frontReader,
		sideReader,
	)
	if errors.Is(err, gemini.ErrNotConfigured) {
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": err.Error()})
		return
	}
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, res)
}

func (h *Handler) SyncDateToHevy(c *gin.Context) {
	userID := c.GetString("user_id")
	dateParam := c.Param("date")
	updated, err := h.service.SyncDateToHevy(c.Request.Context(), userID, dateParam)
	if errors.Is(err, ErrMetricNotFound) {
		c.JSON(http.StatusNotFound, gin.H{"error": err.Error()})
		return
	}
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, updated)
}

func (h *Handler) ImportFromHevy(c *gin.Context) {
	userID := c.GetString("user_id")
	res, err := h.service.ImportFromHevy(c.Request.Context(), userID)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, res)
}
