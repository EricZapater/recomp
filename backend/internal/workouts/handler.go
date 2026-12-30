package workouts

import (
	"errors"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
)

// Handler exposes HTTP endpoints for Hevy/Garmin/COROS/Health Connect syncing, workouts history, daily activity, and workout plans.
type Handler struct {
	service    *Service
	appBaseURL string
}

// NewHandler creates a workouts Handler.
func NewHandler(service *Service) *Handler {
	return &Handler{service: service}
}

// SetAppBaseURL configures fallback external URL for OAuth callbacks and webhook hints.
func (h *Handler) SetAppBaseURL(baseURL string) {
	h.appBaseURL = strings.TrimRight(strings.TrimSpace(baseURL), "/")
}

func resolveExternalBaseURL(c *gin.Context, fallback string) string {
	host := strings.TrimSpace(c.GetHeader("X-Forwarded-Host"))
	if host == "" {
		host = strings.TrimSpace(c.Request.Host)
	}
	if host != "" && !strings.HasPrefix(host, "recomp-backend") {
		proto := strings.TrimSpace(c.GetHeader("X-Forwarded-Proto"))
		if c.Request.TLS != nil {
			proto = "https"
		} else if !strings.HasPrefix(host, "localhost") && !strings.HasPrefix(host, "127.0.0.1") {
			proto = "https"
		} else if proto == "" {
			proto = "http"
		}
		return proto + "://" + host
	}
	return strings.TrimRight(strings.TrimSpace(fallback), "/")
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

func (h *Handler) DiscoverHevySources(c *gin.Context) {
	userID := c.GetString("user_id")
	res, err := h.service.DiscoverHevySources(c.Request.Context(), userID)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, res)
}

func (h *Handler) GetWorkoutPlanConfig(c *gin.Context) {
	userID := c.GetString("user_id")
	res, err := h.service.GetWorkoutPlanConfigState(c.Request.Context(), userID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "No s'ha pogut carregar la configuració del pla"})
		return
	}
	c.JSON(http.StatusOK, res)
}

func (h *Handler) SaveWorkoutPlanConfig(c *gin.Context) {
	var in SaveWorkoutPlanConfigInput
	if err := c.ShouldBindJSON(&in); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Configuració del pla no vàlida"})
		return
	}
	userID := c.GetString("user_id")
	res, err := h.service.SaveWorkoutPlanConfig(c.Request.Context(), userID, in)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, res)
}

type selectRotationRequest struct {
	RoutineID string `json:"routine_id"`
	Advance   bool   `json:"advance"`
}

func (h *Handler) SelectRotationSession(c *gin.Context) {
	var req selectRotationRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Petició no vàlida"})
		return
	}
	userID := c.GetString("user_id")
	res, err := h.service.SelectRotationRoutine(c.Request.Context(), userID, req.RoutineID, req.Advance)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, res)
}

// --- COROS MCP OAuth & Sync ---

func (h *Handler) StartCorosOAuth(c *gin.Context) {
	userID := c.GetString("user_id")
	baseURL := resolveExternalBaseURL(c, h.appBaseURL)
	if baseURL == "" {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "No s'ha pogut determinar la URL base del servidor"})
		return
	}
	redirectURI := baseURL + "/api/integrations/coros/callback"
	authURL, err := h.service.StartCorosOAuth(c.Request.Context(), userID, redirectURI)
	if err != nil {
		c.JSON(http.StatusBadGateway, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"authorize_url": authURL})
}

func (h *Handler) CorosOAuthCallback(c *gin.Context) {
	if oauthErr := strings.TrimSpace(c.Query("error")); oauthErr != "" {
		desc := strings.TrimSpace(c.Query("error_description"))
		if desc == "" {
			desc = oauthErr
		}
		c.Redirect(http.StatusFound, "/settings?coros=error&msg="+url.QueryEscape(desc))
		return
	}
	code := strings.TrimSpace(c.Query("code"))
	state := strings.TrimSpace(c.Query("state"))
	if code == "" || state == "" {
		c.Redirect(http.StatusFound, "/settings?coros=error&msg="+url.QueryEscape("Falten paràmetres OAuth de COROS"))
		return
	}
	if _, err := h.service.CompleteCorosOAuth(c.Request.Context(), code, state); err != nil {
		c.Redirect(http.StatusFound, "/settings?coros=error&msg="+url.QueryEscape(err.Error()))
		return
	}
	c.Redirect(http.StatusFound, "/settings?coros=connected")
}

func (h *Handler) DisconnectCoros(c *gin.Context) {
	userID := c.GetString("user_id")
	if err := h.service.DisconnectCoros(c.Request.Context(), userID); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Error desconnectant COROS"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"ok": true})
}

type syncCorosRequest struct {
	Days int `json:"days"`
}

func (h *Handler) SyncCoros(c *gin.Context) {
	var req syncCorosRequest
	_ = c.ShouldBindJSON(&req)
	userID := c.GetString("user_id")
	res, err := h.service.SyncCorosForUser(c.Request.Context(), userID, req.Days)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, res)
}

// --- Google Health Connect Webhook & Importer ---

func (h *Handler) GetHealthConnectToken(c *gin.Context) {
	userID := c.GetString("user_id")
	baseURL := resolveExternalBaseURL(c, h.appBaseURL)
	res, err := h.service.GetHealthConnectToken(c.Request.Context(), userID, baseURL)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Error consultant token de Health Connect"})
		return
	}
	c.JSON(http.StatusOK, res)
}

func (h *Handler) RegenerateHealthConnectToken(c *gin.Context) {
	userID := c.GetString("user_id")
	baseURL := resolveExternalBaseURL(c, h.appBaseURL)
	res, err := h.service.RegenerateHealthConnectToken(c.Request.Context(), userID, baseURL)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Error generant token de Health Connect"})
		return
	}
	c.JSON(http.StatusOK, res)
}

func (h *Handler) RevokeHealthConnectToken(c *gin.Context) {
	userID := c.GetString("user_id")
	if err := h.service.RevokeHealthConnectToken(c.Request.Context(), userID); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Error revocant token de Health Connect"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"ok": true})
}

func extractHealthTokenFromRequest(c *gin.Context) string {
	if auth := strings.TrimSpace(c.GetHeader("Authorization")); auth != "" {
		if len(auth) > 7 && strings.EqualFold(auth[:7], "Bearer ") {
			return strings.TrimSpace(auth[7:])
		}
		return auth
	}
	if hdr := strings.TrimSpace(c.GetHeader("X-Health-Token")); hdr != "" {
		return hdr
	}
	return strings.TrimSpace(c.Query("token"))
}

func (h *Handler) IngestHealthConnect(c *gin.Context) {
	tok := extractHealthTokenFromRequest(c)
	if tok == "" {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "Falta el token d'autenticació (Bearer o X-Health-Token)"})
		return
	}
	body, err := io.ReadAll(io.LimitReader(c.Request.Body, 10<<20))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Error llegint el cos de la petició"})
		return
	}
	res, err := h.service.IngestHealthPayloadByToken(c.Request.Context(), tok, body)
	if errors.Is(err, ErrHealthTokenInvalid) {
		c.JSON(http.StatusUnauthorized, gin.H{"error": err.Error()})
		return
	}
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, res)
}

func (h *Handler) ImportHealthConnectFile(c *gin.Context) {
	fileHeader, err := c.FormFile("file")
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Cal adjuntar un fitxer .json, .csv o .zip"})
		return
	}
	f, err := fileHeader.Open()
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "No s'ha pogut obrir el fitxer"})
		return
	}
	defer f.Close()

	data, err := io.ReadAll(io.LimitReader(f, 40<<20))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Error llegint el fitxer"})
		return
	}
	userID := c.GetString("user_id")
	res, err := h.service.ImportHealthConnectFile(c.Request.Context(), userID, fileHeader.Filename, data)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, res)
}

func (h *Handler) UpsertDailyActivity(c *gin.Context) {
	dateStr := c.Param("date")
	var in UpsertManualDailyActivityInput
	if err := c.ShouldBindJSON(&in); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Dades d'activitat diària no vàlides"})
		return
	}
	userID := c.GetString("user_id")
	saved, err := h.service.UpsertManualDailyActivity(c.Request.Context(), userID, dateStr, in)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, saved)
}

type syncAllRequest struct {
	Days int `json:"days"`
}

func (h *Handler) SyncAll(c *gin.Context) {
	var req syncAllRequest
	_ = c.ShouldBindJSON(&req)
	userID := c.GetString("user_id")
	res, err := h.service.SyncAllEnabledForUser(c.Request.Context(), userID, req.Days)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, res)
}

func (h *Handler) CreateManualWorkout(c *gin.Context) {
	var in CreateManualWorkoutInput
	if err := c.ShouldBindJSON(&in); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Dades de la sessió no vàlides"})
		return
	}
	userID := c.GetString("user_id")
	created, err := h.service.CreateManualWorkout(c.Request.Context(), userID, in)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusCreated, created)
}

func (h *Handler) DeleteManualWorkout(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id <= 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Identificador no vàlid"})
		return
	}
	userID := c.GetString("user_id")
	err = h.service.DeleteManualWorkout(c.Request.Context(), userID, id)
	if errors.Is(err, ErrWorkoutNotFound) {
		c.JSON(http.StatusNotFound, gin.H{"error": "Sessió manual no trobada o no es pot esborrar"})
		return
	}
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Error esborrant sessió"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"ok": true})
}

type updateWorkoutCategoryRequest struct {
	Category string `json:"category" binding:"required"`
}

func (h *Handler) UpdateWorkoutCategory(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id <= 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Identificador no vàlid"})
		return
	}
	var req updateWorkoutCategoryRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Cal indicar la categoria ('strength' o 'cardio')"})
		return
	}
	userID := c.GetString("user_id")
	updated, err := h.service.UpdateWorkoutCategory(c.Request.Context(), userID, id, req.Category)
	if errors.Is(err, ErrWorkoutNotFound) {
		c.JSON(http.StatusNotFound, gin.H{"error": err.Error()})
		return
	}
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, updated)
}
