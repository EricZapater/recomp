package webpush

import (
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
)

// Handler exposes HTTP endpoints for VAPID key discovery, subscription management, and test push delivery.
type Handler struct {
	service *Service
	repo    *Repository
}

// NewHandler creates a webpush Handler.
func NewHandler(service *Service, repo *Repository) *Handler {
	return &Handler{service: service, repo: repo}
}

func (h *Handler) GetVAPIDKey(c *gin.Context) {
	if h.service == nil || h.service.PublicKey() == "" {
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "Servei Web Push no disponible"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"public_key": h.service.PublicKey()})
}

func (h *Handler) GetStatus(c *gin.Context) {
	userID := c.GetString("user_id")
	count, err := h.repo.CountSubscriptionsByUser(c.Request.Context(), userID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Error consultant estat push"})
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"vapid_configured":    h.service != nil && h.service.PublicKey() != "",
		"subscriptions_count": count,
	})
}

type subscribeRequest struct {
	Endpoint string `json:"endpoint" binding:"required"`
	Keys     *struct {
		P256dh string `json:"p256dh"`
		Auth   string `json:"auth"`
	} `json:"keys"`
	P256dh     string `json:"p256dh"`
	AuthSecret string `json:"auth_secret"`
}

func (h *Handler) Subscribe(c *gin.Context) {
	var req subscribeRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Subscripció push no vàlida"})
		return
	}

	p256dh := strings.TrimSpace(req.P256dh)
	authSecret := strings.TrimSpace(req.AuthSecret)
	if req.Keys != nil {
		if strings.TrimSpace(req.Keys.P256dh) != "" {
			p256dh = strings.TrimSpace(req.Keys.P256dh)
		}
		if strings.TrimSpace(req.Keys.Auth) != "" {
			authSecret = strings.TrimSpace(req.Keys.Auth)
		}
	}

	endpoint := strings.TrimSpace(req.Endpoint)
	if endpoint == "" || p256dh == "" || authSecret == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Calen endpoint, p256dh i auth"})
		return
	}

	userID := c.GetString("user_id")
	if err := h.repo.UpsertSubscription(
		c.Request.Context(),
		userID,
		endpoint,
		p256dh,
		authSecret,
		c.Request.UserAgent(),
	); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "No s'ha pogut desar la subscripció push"})
		return
	}

	c.JSON(http.StatusOK, gin.H{"ok": true})
}

type unsubscribeRequest struct {
	Endpoint string `json:"endpoint"`
}

func (h *Handler) Unsubscribe(c *gin.Context) {
	endpoint := strings.TrimSpace(c.Query("endpoint"))
	if endpoint == "" {
		var req unsubscribeRequest
		_ = c.ShouldBindJSON(&req)
		endpoint = strings.TrimSpace(req.Endpoint)
	}
	if endpoint == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Cal indicar l'endpoint a eliminar"})
		return
	}

	userID := c.GetString("user_id")
	if err := h.repo.DeleteUserSubscription(c.Request.Context(), userID, endpoint); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "No s'ha pogut eliminar la subscripció"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"ok": true})
}

func (h *Handler) SendTest(c *gin.Context) {
	if h.service == nil {
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "Servei Web Push no disponible"})
		return
	}
	userID := c.GetString("user_id")
	sent, failed, err := h.service.SendTestToUser(c.Request.Context(), userID)
	if err != nil {
		if strings.Contains(err.Error(), "cap dispositiu") {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		c.JSON(http.StatusBadGateway, gin.H{"error": err.Error(), "sent": sent, "failed": failed})
		return
	}
	c.JSON(http.StatusOK, gin.H{"sent": sent, "failed": failed})
}
