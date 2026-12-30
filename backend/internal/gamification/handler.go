package gamification

import (
	"errors"
	"log"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"
)

// Handler exposes HTTP endpoints for RPG gamification overview, turn-based RPG campaign, flex shields, history recalculation, and rewards shop.
type Handler struct {
	service *Service
}

// NewHandler creates a gamification Handler.
func NewHandler(service *Service) *Handler {
	return &Handler{service: service}
}

func parseRewardID(c *gin.Context) (int64, bool) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id <= 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Identificador de recompensa no vàlid"})
		return 0, false
	}
	return id, true
}

func (h *Handler) GetOverview(c *gin.Context) {
	userID := c.GetString("user_id")
	res, err := h.service.GetOverview(c.Request.Context(), userID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "No s'ha pogut carregar l'estat RPG"})
		return
	}
	c.JSON(http.StatusOK, res)
}

func (h *Handler) Recalculate(c *gin.Context) {
	userID := c.GetString("user_id")
	res, err := h.service.RecalculateHistory(c.Request.Context(), userID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "No s'ha pogut recalcular l'històric RPG"})
		return
	}
	c.JSON(http.StatusOK, res)
}

func (h *Handler) ActivateFlexDay(c *gin.Context) {
	userID := c.GetString("user_id")
	res, err := h.service.ActivateFlexDayWithShield(c.Request.Context(), userID)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, res)
}

func (h *Handler) CreateReward(c *gin.Context) {
	var in RewardInput
	if err := c.ShouldBindJSON(&in); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Dades de recompensa no vàlides"})
		return
	}
	userID := c.GetString("user_id")
	created, err := h.service.CreateReward(c.Request.Context(), userID, in)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusCreated, created)
}

func (h *Handler) UpdateReward(c *gin.Context) {
	id, ok := parseRewardID(c)
	if !ok {
		return
	}
	var in RewardInput
	if err := c.ShouldBindJSON(&in); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Dades de recompensa no vàlides"})
		return
	}
	userID := c.GetString("user_id")
	updated, err := h.service.UpdateReward(c.Request.Context(), userID, id, in)
	if errors.Is(err, ErrRewardNotFound) {
		c.JSON(http.StatusNotFound, gin.H{"error": err.Error()})
		return
	}
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, updated)
}

func (h *Handler) DeleteReward(c *gin.Context) {
	id, ok := parseRewardID(c)
	if !ok {
		return
	}
	userID := c.GetString("user_id")
	err := h.service.DeleteReward(c.Request.Context(), userID, id)
	if errors.Is(err, ErrRewardNotFound) {
		c.JSON(http.StatusNotFound, gin.H{"error": err.Error()})
		return
	}
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "No s'ha pogut eliminar la recompensa"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"ok": true})
}

func (h *Handler) RedeemReward(c *gin.Context) {
	id, ok := parseRewardID(c)
	if !ok {
		return
	}
	userID := c.GetString("user_id")
	res, err := h.service.RedeemReward(c.Request.Context(), userID, id)
	if errors.Is(err, ErrRewardNotFound) {
		c.JSON(http.StatusNotFound, gin.H{"error": err.Error()})
		return
	}
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, res)
}

func (h *Handler) GetLeaderboard(c *gin.Context) {
	userID := c.GetString("user_id")
	res, err := h.service.GetLeaderboard(c.Request.Context(), userID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "No s'ha pogut carregar el rànquing RPG"})
		return
	}
	c.JSON(http.StatusOK, res)
}

func (h *Handler) UpdateLeaderboardPrefs(c *gin.Context) {
	var in LeaderboardPreferencesInput
	if err := c.ShouldBindJSON(&in); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Preferències de rànquing no vàlides"})
		return
	}
	userID := c.GetString("user_id")
	res, err := h.service.UpdateLeaderboardPrefs(c.Request.Context(), userID, in)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "No s'han pogut desar les preferències del rànquing"})
		return
	}
	c.JSON(http.StatusOK, res)
}

func (h *Handler) GetRPGState(c *gin.Context) {
	userID := c.GetString("user_id")
	res, err := h.service.GetRPGState(c.Request.Context(), userID)
	if err != nil {
		log.Printf("rpg: GetRPGState error user_id=%s err=%v", userID, err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "No s'ha pogut carregar l'aventura RPG"})
		return
	}
	c.JSON(http.StatusOK, res)
}

func (h *Handler) PlayRPGTurn(c *gin.Context) {
	var in RPGPlayInput
	if err := c.ShouldBindJSON(&in); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Jugada no vàlida"})
		return
	}
	userID := c.GetString("user_id")
	res, err := h.service.PlayRPGTurn(c.Request.Context(), userID, in.OptionID)
	if errors.Is(err, ErrRPGTurnNotFound) {
		c.JSON(http.StatusNotFound, gin.H{"error": err.Error()})
		return
	}
	if errors.Is(err, ErrRPGTurnAlreadyPlayed) || errors.Is(err, ErrRPGOptionNotFound) || errors.Is(err, ErrRPGInsufficientAP) {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	if err != nil {
		log.Printf("rpg: PlayRPGTurn error user_id=%s option=%s err=%v", userID, in.OptionID, err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "No s'ha pogut resoldre el torn"})
		return
	}
	c.JSON(http.StatusOK, res)
}

func (h *Handler) UpdateRPGHero(c *gin.Context) {
	var in RPGHeroUpdateInput
	if err := c.ShouldBindJSON(&in); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Dades de l'heroi no vàlides"})
		return
	}
	userID := c.GetString("user_id")
	res, err := h.service.UpdateRPGHero(c.Request.Context(), userID, in)
	if errors.Is(err, ErrRPGInvalidHeroName) {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	if err != nil {
		log.Printf("rpg: UpdateRPGHero error user_id=%s err=%v", userID, err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "No s'ha pogut actualitzar l'heroi"})
		return
	}
	c.JSON(http.StatusOK, res)
}
