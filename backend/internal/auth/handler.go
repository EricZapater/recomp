package auth

import (
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"

	"recomp/backend/internal/settings"
)

// Handler exposes HTTP endpoints for authentication and initial setup.
type Handler struct {
	service *Service
}

// NewHandler creates an auth Handler.
func NewHandler(service *Service) *Handler {
	return &Handler{service: service}
}

func (h *Handler) SetupStatus(c *gin.Context) {
	needsSetup, err := h.service.NeedsSetup(c.Request.Context())
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "No s'ha pogut comprovar l'estat del sistema"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"needs_setup": needsSetup})
}

type setupRequest struct {
	Email          string                         `json:"email" binding:"required,email"`
	Name           string                         `json:"name" binding:"required"`
	Password       string                         `json:"password" binding:"required,min=8"`
	ImportDefaults settings.ImportDefaultsOptions `json:"import_defaults"`
}

func (h *Handler) Setup(c *gin.Context) {
	var req setupRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Dades no vàlides: comprova email, nom i contrasenya (mínim 8 caràcters)"})
		return
	}
	res, err := h.service.SetupMaster(c.Request.Context(), req.Email, req.Name, req.Password, req.ImportDefaults)
	if errors.Is(err, ErrSetupAlreadyDone) {
		c.JSON(http.StatusConflict, gin.H{"error": err.Error()})
		return
	}
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusCreated, res)
}

type loginRequest struct {
	Email    string `json:"email" binding:"required,email"`
	Password string `json:"password" binding:"required"`
}

func (h *Handler) Login(c *gin.Context) {
	var req loginRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Cal indicar correu i contrasenya"})
		return
	}
	res, err := h.service.Login(c.Request.Context(), req.Email, req.Password)
	if errors.Is(err, ErrInvalidCreds) {
		c.JSON(http.StatusUnauthorized, gin.H{"error": err.Error()})
		return
	}
	if errors.Is(err, ErrUserInactive) {
		c.JSON(http.StatusForbidden, gin.H{"error": err.Error()})
		return
	}
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Error intern d'autenticació"})
		return
	}
	c.JSON(http.StatusOK, res)
}

type refreshRequest struct {
	RefreshToken string `json:"refresh_token" binding:"required"`
}

func (h *Handler) Refresh(c *gin.Context) {
	var req refreshRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "refresh_token requerit"})
		return
	}
	res, err := h.service.Refresh(c.Request.Context(), req.RefreshToken)
	if errors.Is(err, ErrInvalidRefresh) {
		c.JSON(http.StatusUnauthorized, gin.H{"error": err.Error()})
		return
	}
	if errors.Is(err, ErrUserInactive) {
		c.JSON(http.StatusForbidden, gin.H{"error": err.Error()})
		return
	}
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Error renovant sessió"})
		return
	}
	c.JSON(http.StatusOK, res)
}

type logoutRequest struct {
	RefreshToken string `json:"refresh_token"`
}

func (h *Handler) Logout(c *gin.Context) {
	var req logoutRequest
	_ = c.ShouldBindJSON(&req)
	_ = h.service.Logout(c.Request.Context(), req.RefreshToken)
	c.JSON(http.StatusOK, gin.H{"ok": true})
}

func (h *Handler) Me(c *gin.Context) {
	userID := c.GetString(ContextUserIDKey)
	u, err := h.service.GetMe(c.Request.Context(), userID)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "Usuari no trobat"})
		return
	}
	c.JSON(http.StatusOK, u)
}

type changePasswordRequest struct {
	CurrentPassword string `json:"current_password" binding:"required"`
	NewPassword     string `json:"new_password" binding:"required,min=8"`
}

func (h *Handler) ChangePassword(c *gin.Context) {
	var req changePasswordRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "La nova contrasenya ha de tenir almenys 8 caràcters"})
		return
	}
	userID := c.GetString(ContextUserIDKey)
	err := h.service.ChangePassword(c.Request.Context(), userID, req.CurrentPassword, req.NewPassword)
	if errors.Is(err, ErrInvalidCreds) {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "La contrasenya actual no és correcta"})
		return
	}
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"ok": true})
}
