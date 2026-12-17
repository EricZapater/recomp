package workouts

import (
	"errors"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"
)

// Handler exposes HTTP endpoints for Hevy/Garmin syncing, workouts history, daily activity, and workout plans.
type Handler struct {
	service *Service
}

// NewHandler creates a workouts Handler.
func NewHandler(service *Service) *Handler {
	return &Handler{service: service}
}

type syncHevyRequest struct {
	Days int `json:"days"`
}

func (h *Handler) SyncHevy(c *gin.Context) {
	var req syncHevyRequest
	_ = c.ShouldBindJSON(&req)
	userID := c.GetString("user_id")
	res, err := h.service.SyncHevyForUser(c.Request.Context(), userID, req.Days)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, res)
}

type syncGarminRequest struct {
	Days int `json:"days"`
}

func (h *Handler) SyncGarmin(c *gin.Context) {
	var req syncGarminRequest
	_ = c.ShouldBindJSON(&req)
	userID := c.GetString("user_id")
	res, err := h.service.SyncGarminForUser(c.Request.Context(), userID, req.Days)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, res)
}

type submitMFARequest struct {
	MFACode string `json:"mfa_code" binding:"required"`
}

func (h *Handler) SubmitGarminMFA(c *gin.Context) {
	var req submitMFARequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Cal introduir el codi MFA"})
		return
	}
	userID := c.GetString("user_id")
	res, err := h.service.SubmitGarminMFA(c.Request.Context(), userID, req.MFACode)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, res)
}

func (h *Handler) ListWorkouts(c *gin.Context) {
	userID := c.GetString("user_id")
	days, _ := strconv.Atoi(c.Query("days"))
	source := c.Query("source")

	items, err := h.service.ListWorkouts(c.Request.Context(), userID, days, source)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"workouts": items})
}

func (h *Handler) GetWorkout(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id <= 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Identificador no vàlid"})
		return
	}
	userID := c.GetString("user_id")
	w, err := h.service.GetWorkout(c.Request.Context(), userID, id)
	if errors.Is(err, ErrWorkoutNotFound) {
		c.JSON(http.StatusNotFound, gin.H{"error": err.Error()})
		return
	}
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Error carregant entrenament"})
		return
	}
	c.JSON(http.StatusOK, w)
}

func (h *Handler) ListDailyActivity(c *gin.Context) {
	userID := c.GetString("user_id")
	days, _ := strconv.Atoi(c.Query("days"))
	items, err := h.service.ListDailyActivity(c.Request.Context(), userID, days)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Error carregant activitat diària"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"activity": items})
}

func (h *Handler) ListWorkoutPlans(c *gin.Context) {
	userID := c.GetString("user_id")
	items, err := h.service.ListWorkoutPlans(c.Request.Context(), userID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Error carregant rutina setmanal"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"plan": items})
}

func (h *Handler) UpsertWorkoutPlanDay(c *gin.Context) {
	day := c.Param("day")
	var in UpsertPlanDayInput
	if err := c.ShouldBindJSON(&in); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Dades del dia de rutina no vàlides"})
		return
	}
	userID := c.GetString("user_id")
	saved, err := h.service.UpsertWorkoutPlanDay(c.Request.Context(), userID, day, in)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, saved)
}

func (h *Handler) DeleteWorkoutPlanDay(c *gin.Context) {
	day := c.Param("day")
	userID := c.GetString("user_id")
	err := h.service.DeleteWorkoutPlanDay(c.Request.Context(), userID, day)
	if errors.Is(err, ErrWorkoutPlanNotFound) {
		c.JSON(http.StatusNotFound, gin.H{"error": err.Error()})
		return
	}
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"ok": true})
}

func (h *Handler) ListHevyRoutines(c *gin.Context) {
	userID := c.GetString("user_id")
	routines, err := h.service.ListHevyRoutinesForUser(c.Request.Context(), userID)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"routines": routines})
}

type importHevyRoutinesRequest struct {
	Assignments []ImportRoutineAssignment `json:"assignments" binding:"required"`
}

func (h *Handler) ImportHevyRoutines(c *gin.Context) {
	var req importHevyRoutinesRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Cal indicar les rutines i dies a importar"})
		return
	}
	userID := c.GetString("user_id")
	plan, err := h.service.ImportHevyRoutinesToPlan(c.Request.Context(), userID, req.Assignments)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"plan": plan})
}
