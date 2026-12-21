package settings

import (
	"net/http"

	"github.com/gin-gonic/gin"
)

// Handler exposes HTTP endpoints for user settings, default data import, and integrations.
type Handler struct {
	service *Service
}

// NewHandler creates a settings Handler.
func NewHandler(service *Service) *Handler {
	return &Handler{service: service}
}

func (h *Handler) GetSettings(c *gin.Context) {
	userID := c.GetString("user_id")
	res, err := h.service.GetSettings(c.Request.Context(), userID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "No s'ha pogut carregar la configuració"})
		return
	}
	c.JSON(http.StatusOK, res)
}

func (h *Handler) UpdateSettings(c *gin.Context) {
	var in UpdateSettingsInput
	if err := c.ShouldBindJSON(&in); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Format de configuració no vàlid"})
		return
	}
	userID := c.GetString("user_id")
	res, err := h.service.UpdateSettings(c.Request.Context(), userID, in)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, res)
}

func (h *Handler) UpdateNutritionPlan(c *gin.Context) {
	var in UpdateNutritionPlanInput
	if err := c.ShouldBindJSON(&in); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Format de pauta nutricional no vàlid"})
		return
	}
	userID := c.GetString("user_id")
	res, err := h.service.UpdateNutritionPlanSettings(c.Request.Context(), userID, in)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, res)
}

func (h *Handler) ImportDefaults(c *gin.Context) {
	var opts ImportDefaultsOptions
	if err := c.ShouldBindJSON(&opts); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Opcions d'importació no vàlides"})
		return
	}
	userID := c.GetString("user_id")
	res, err := h.service.ImportDefaults(c.Request.Context(), userID, opts)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, res)
}

func (h *Handler) GetIntegrations(c *gin.Context) {
	userID := c.GetString("user_id")
	res, err := h.service.GetIntegrationsStatus(c.Request.Context(), userID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "No s'ha pogut consultar l'estat d'integracions"})
		return
	}
	c.JSON(http.StatusOK, res)
}

func (h *Handler) UpdateIntegrations(c *gin.Context) {
	var in UpdateIntegrationsInput
	if err := c.ShouldBindJSON(&in); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Dades d'integració no vàlides"})
		return
	}
	userID := c.GetString("user_id")
	res, err := h.service.UpdateIntegrations(c.Request.Context(), userID, in)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "No s'han pogut desar les integracions"})
		return
	}
	c.JSON(http.StatusOK, res)
}
