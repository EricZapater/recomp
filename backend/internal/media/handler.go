package media

import (
	"net/http"
	"os"
	"strings"

	"github.com/gin-gonic/gin"

	"recomp/backend/internal/storage"
)

// Handler serves authenticated private media objects scoped to the requesting user.
type Handler struct {
	storage *storage.Storage
}

// NewHandler creates a media Handler.
func NewHandler(st *storage.Storage) *Handler {
	return &Handler{storage: st}
}

// GetObject serves an object from R2 or local fallback if it belongs to the authenticated user.
func (h *Handler) GetObject(c *gin.Context) {
	userID := c.GetString("user_id")
	key := strings.TrimPrefix(c.Param("key"), "/")
	expectedPrefix := "users/" + userID + "/"

	if key == "" || strings.Contains(key, "..") || !strings.HasPrefix(key, expectedPrefix) {
		c.JSON(http.StatusForbidden, gin.H{"error": "Accés denegat al recurs multimèdia"})
		return
	}

	data, contentType, err := h.storage.GetBytes(c.Request.Context(), key)
	if err != nil {
		if os.IsNotExist(err) {
			c.JSON(http.StatusNotFound, gin.H{"error": "Fitxer no trobat"})
			return
		}
		c.JSON(http.StatusNotFound, gin.H{"error": "No s'ha pogut recuperar el fitxer"})
		return
	}

	c.Header("Cache-Control", "private, max-age=300")
	c.Data(http.StatusOK, contentType, data)
}
