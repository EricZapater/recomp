package nutrition

import (
	"errors"
	"io"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"

	"recomp/backend/internal/gemini"
)

// Handler exposes HTTP endpoints for meal templates, carb equivalents, and logged meals.
type Handler struct {
	service *Service
}

// NewHandler creates a nutrition Handler.
func NewHandler(service *Service) *Handler {
	return &Handler{service: service}
}

func parseIDParam(c *gin.Context) (int64, bool) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id <= 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Identificador no vàlid"})
		return 0, false
	}
	return id, true
}

// --- Meal Templates ---

func (h *Handler) ListTemplates(c *gin.Context) {
	userID := c.GetString("user_id")
	mealType := c.Query("meal_type")
	includeInactive := c.Query("include_inactive") == "true"

	items, err := h.service.ListTemplates(c.Request.Context(), userID, mealType, includeInactive)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"templates": items})
}

func (h *Handler) CreateTemplate(c *gin.Context) {
	var in TemplateInput
	if err := c.ShouldBindJSON(&in); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Dades de plantilla no vàlides"})
		return
	}
	userID := c.GetString("user_id")
	created, err := h.service.CreateTemplate(c.Request.Context(), userID, in)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusCreated, created)
}

func (h *Handler) UpdateTemplate(c *gin.Context) {
	id, ok := parseIDParam(c)
	if !ok {
		return
	}
	var in TemplateInput
	if err := c.ShouldBindJSON(&in); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Dades de plantilla no vàlides"})
		return
	}
	userID := c.GetString("user_id")
	updated, err := h.service.UpdateTemplate(c.Request.Context(), userID, id, in)
	if errors.Is(err, ErrTemplateNotFound) {
		c.JSON(http.StatusNotFound, gin.H{"error": err.Error()})
		return
	}
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, updated)
}

func (h *Handler) DeleteTemplate(c *gin.Context) {
	id, ok := parseIDParam(c)
	if !ok {
		return
	}
	userID := c.GetString("user_id")
	err := h.service.DeleteTemplate(c.Request.Context(), userID, id)
	if errors.Is(err, ErrTemplateNotFound) {
		c.JSON(http.StatusNotFound, gin.H{"error": err.Error()})
		return
	}
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "No s'ha pogut eliminar la plantilla"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"ok": true})
}

// --- Carb Equivalents ---

func (h *Handler) ListCarbEquivalents(c *gin.Context) {
	userID := c.GetString("user_id")
	items, err := h.service.ListCarbEquivalents(c.Request.Context(), userID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "No s'han pogut carregar les equivalències"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"equivalents": items})
}

func (h *Handler) CreateCarbEquivalent(c *gin.Context) {
	var in CarbInput
	if err := c.ShouldBindJSON(&in); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Dades d'equivalència no vàlides"})
		return
	}
	userID := c.GetString("user_id")
	created, err := h.service.CreateCarbEquivalent(c.Request.Context(), userID, in)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusCreated, created)
}

func (h *Handler) UpdateCarbEquivalent(c *gin.Context) {
	id, ok := parseIDParam(c)
	if !ok {
		return
	}
	var in CarbInput
	if err := c.ShouldBindJSON(&in); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Dades d'equivalència no vàlides"})
		return
	}
	userID := c.GetString("user_id")
	updated, err := h.service.UpdateCarbEquivalent(c.Request.Context(), userID, id, in)
	if errors.Is(err, ErrCarbNotFound) {
		c.JSON(http.StatusNotFound, gin.H{"error": err.Error()})
		return
	}
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, updated)
}

func (h *Handler) DeleteCarbEquivalent(c *gin.Context) {
	id, ok := parseIDParam(c)
	if !ok {
		return
	}
	userID := c.GetString("user_id")
	err := h.service.DeleteCarbEquivalent(c.Request.Context(), userID, id)
	if errors.Is(err, ErrCarbNotFound) {
		c.JSON(http.StatusNotFound, gin.H{"error": err.Error()})
		return
	}
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "No s'ha pogut eliminar l'equivalència"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"ok": true})
}

// --- Meals ---

func (h *Handler) ListMeals(c *gin.Context) {
	userID := c.GetString("user_id")
	dateStr := c.Query("date")
	res, err := h.service.ListMealsByDate(c.Request.Context(), userID, dateStr)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, res)
}

func (h *Handler) ListRecentMeals(c *gin.Context) {
	userID := c.GetString("user_id")
	days, _ := strconv.Atoi(c.Query("days"))
	limit, _ := strconv.Atoi(c.Query("limit"))

	items, err := h.service.ListRecentMeals(c.Request.Context(), userID, days, limit)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "No s'han pogut carregar els àpats recents"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"meals": items})
}

func (h *Handler) CreateMeal(c *gin.Context) {
	var in CreateMealInput
	if err := c.ShouldBindJSON(&in); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Dades d'àpat no vàlides"})
		return
	}
	userID := c.GetString("user_id")
	created, err := h.service.CreateMeal(c.Request.Context(), userID, in)
	if errors.Is(err, ErrTemplateNotFound) {
		c.JSON(http.StatusNotFound, gin.H{"error": err.Error()})
		return
	}
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusCreated, created)
}

func (h *Handler) UpdateMeal(c *gin.Context) {
	id, ok := parseIDParam(c)
	if !ok {
		return
	}
	var in UpdateMealInput
	if err := c.ShouldBindJSON(&in); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Dades d'actualització no vàlides"})
		return
	}
	userID := c.GetString("user_id")
	updated, err := h.service.UpdateMeal(c.Request.Context(), userID, id, in)
	if errors.Is(err, ErrMealNotFound) {
		c.JSON(http.StatusNotFound, gin.H{"error": err.Error()})
		return
	}
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, updated)
}

func (h *Handler) DeleteMeal(c *gin.Context) {
	id, ok := parseIDParam(c)
	if !ok {
		return
	}
	userID := c.GetString("user_id")
	err := h.service.DeleteMeal(c.Request.Context(), userID, id)
	if errors.Is(err, ErrMealNotFound) {
		c.JSON(http.StatusNotFound, gin.H{"error": err.Error()})
		return
	}
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "No s'ha pogut eliminar l'àpat"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"ok": true})
}

func (h *Handler) QuickLogMeal(c *gin.Context) {
	userID := c.GetString("user_id")
	description := c.PostForm("description")
	mealType := c.PostForm("meal_type")
	eatenAt := c.PostForm("eaten_at")

	var imageReader io.Reader
	fileHeader, err := c.FormFile("image")
	if err == nil && fileHeader != nil {
		f, openErr := fileHeader.Open()
		if openErr != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "No s'ha pogut llegir la imatge pujada"})
			return
		}
		defer f.Close()
		imageReader = f
	}

	created, err := h.service.QuickLogMeal(c.Request.Context(), userID, description, mealType, eatenAt, imageReader)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusCreated, created)
}

func (h *Handler) TriggerMealAnalysis(c *gin.Context) {
	id, ok := parseIDParam(c)
	if !ok {
		return
	}
	userID := c.GetString("user_id")
	updated, err := h.service.TriggerMealAnalysis(c.Request.Context(), userID, id)
	if errors.Is(err, ErrMealNotFound) {
		c.JSON(http.StatusNotFound, gin.H{"error": err.Error()})
		return
	}
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusAccepted, updated)
}

func (h *Handler) AnalyzeMeal(c *gin.Context) {
	userID := c.GetString("user_id")
	description := c.PostForm("description")
	mealType := c.PostForm("meal_type")

	var imageReader io.Reader
	fileHeader, err := c.FormFile("image")
	if err == nil && fileHeader != nil {
		f, openErr := fileHeader.Open()
		if openErr != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "No s'ha pogut llegir la imatge pujada"})
			return
		}
		defer f.Close()
		imageReader = f
	}

	res, err := h.service.AnalyzeMeal(c.Request.Context(), userID, description, mealType, imageReader)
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

func (h *Handler) ParseNutritionPlan(c *gin.Context) {
	userID := c.GetString("user_id")
	rawText := c.PostForm("text")

	var files []UploadedPlanFile
	if form, err := c.MultipartForm(); err == nil && form != nil {
		for _, fh := range form.File["files"] {
			if fh == nil {
				continue
			}
			f, openErr := fh.Open()
			if openErr != nil {
				c.JSON(http.StatusBadRequest, gin.H{"error": "No s'ha pogut llegir un dels fitxers pujats"})
				return
			}
			data, readErr := io.ReadAll(io.LimitReader(f, maxPlanPDFBytes+1))
			f.Close()
			if readErr != nil {
				c.JSON(http.StatusBadRequest, gin.H{"error": "Error llegint fitxer pujat"})
				return
			}
			files = append(files, UploadedPlanFile{
				Filename: fh.Filename,
				MimeType: fh.Header.Get("Content-Type"),
				Data:     data,
			})
		}
	}

	res, err := h.service.ParseNutritionPlan(c.Request.Context(), userID, rawText, files)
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

func (h *Handler) ApplyNutritionPlan(c *gin.Context) {
	var in ApplyNutritionPlanInput
	if err := c.ShouldBindJSON(&in); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Dades de pauta nutricional no vàlides"})
		return
	}
	userID := c.GetString("user_id")
	res, err := h.service.ApplyNutritionPlan(c.Request.Context(), userID, in)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, res)
}

func (h *Handler) ListFoods(c *gin.Context) {
	userID := c.GetString("user_id")
	q := c.Query("q")
	source := c.Query("source")
	limit, _ := strconv.Atoi(c.DefaultQuery("limit", "40"))
	items, err := h.service.SearchFoods(c.Request.Context(), userID, q, source, limit)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "No s'han pogut cercar els aliments"})
		return
	}
	c.JSON(http.StatusOK, items)
}

func (h *Handler) CreateFood(c *gin.Context) {
	var in CreateFoodInput
	if err := c.ShouldBindJSON(&in); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Dades d'aliment no vàlides"})
		return
	}
	userID := c.GetString("user_id")
	created, err := h.service.CreateFood(c.Request.Context(), userID, in)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusCreated, created)
}

func (h *Handler) DeleteFood(c *gin.Context) {
	id, ok := parseIDParam(c)
	if !ok {
		return
	}
	userID := c.GetString("user_id")
	err := h.service.DeleteFood(c.Request.Context(), userID, id)
	if errors.Is(err, ErrFoodNotFound) {
		c.JSON(http.StatusNotFound, gin.H{"error": err.Error()})
		return
	}
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "No s'ha pogut eliminar l'aliment"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"ok": true})
}

func (h *Handler) DismissFoodSuggestion(c *gin.Context) {
	mealID, ok := parseIDParam(c)
	if !ok {
		return
	}
	idx, err := strconv.Atoi(c.Param("index"))
	if err != nil || idx < 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Índex d'ingredient no vàlid"})
		return
	}
	userID := c.GetString("user_id")
	if err := h.service.DismissMealFoodSuggestion(c.Request.Context(), userID, mealID, idx); err != nil {
		if errors.Is(err, ErrMealNotFound) {
			c.JSON(http.StatusNotFound, gin.H{"error": err.Error()})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "No s'ha pogut actualitzar l'avís"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"ok": true})
}
