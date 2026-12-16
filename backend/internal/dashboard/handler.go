package dashboard

import (
	"net/http"

	"github.com/gin-gonic/gin"
)

// Handler exposes HTTP endpoint for the daily and weekly dashboard.
type Handler struct {
	service *Service
}

// NewHandler creates a dashboard Handler.
func NewHandler(service *Service) *Handler {
	return &Handler{service: service}
}

func (h *Handler) GetDashboard(c *gin.Context) {
	userID := c.GetString("user_id")
	dateStr := c.Query("date")
	res, err := h.service.GetDashboard(c.Request.Context(), userID, dateStr)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, res)
}
