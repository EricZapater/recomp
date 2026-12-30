package settings

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"recomp/backend/internal/ai"
	"recomp/backend/internal/config"
	"recomp/backend/internal/crypto"
)

// UpdateSettingsInput holds user-editable settings fields.
type UpdateSettingsInput struct {
	Sex                    *string         `json:"sex"`
	Age                    *int            `json:"age"`
	HeightCM               *int            `json:"height_cm"`
	InitialWeightKG        *float64        `json:"initial_weight_kg"`
	InitialBodyFatPct      *float64        `json:"initial_body_fat_pct"`
	GoalSummary            *string         `json:"goal_summary"`
	Milestones             []Milestone     `json:"milestones"`
	KcalTarget             int                  `json:"kcal_target"`
	ProteinGTarget         int                  `json:"protein_g_target"`
	CarbsGTarget           int                  `json:"carbs_g_target"`
	FatGTarget             int                  `json:"fat_g_target"`
	NutritionDayTargets    *NutritionDayTargets `json:"nutrition_day_targets,omitempty"`
	StepsTarget            int                  `json:"steps_target"`
	StrengthSessionsTarget int             `json:"strength_sessions_target"`
	CardioSessionsTarget   int             `json:"cardio_sessions_target"`
	Timezone               string          `json:"timezone"`
	RemindersEnabled       bool            `json:"reminders_enabled"`
	RemindersPausedUntil   *string         `json:"reminders_paused_until"`
	ReminderConfig         json.RawMessage `json:"reminder_config"`
	AIMode                 string          `json:"ai_mode"`
	LeaderboardOptIn       bool            `json:"leaderboard_opt_in"`
	LeaderboardAlias       *string         `json:"leaderboard_alias"`
	NutritionistNotes      *string         `json:"nutritionist_notes"`
}

// UpdateIntegrationsInput updates encrypted API keys, credentials, and per-provider sync toggles.
type UpdateIntegrationsInput struct {
	HevyAPIKey           *string      `json:"hevy_api_key"`
	ClearHevy            bool         `json:"clear_hevy"`
	GarminEmail          *string      `json:"garmin_email"`
	GarminPassword       *string      `json:"garmin_password"`
	ClearGarmin          bool         `json:"clear_garmin"`
	HevyEnabled          *bool        `json:"hevy_enabled"`
	GarminEnabled        *bool        `json:"garmin_enabled"`
	CorosEnabled         *bool        `json:"coros_enabled"`
	HealthConnectEnabled *bool        `json:"health_connect_enabled"`
	SyncSources          *SyncSources `json:"sync_sources"`
}

// Service validates and coordinates settings and integration updates.
type Service struct {
	repo          *Repository
	cipher        *crypto.Cipher
	assetsDir     string
	hasGemini     bool
	hasCloudflare bool
}

// NewService creates a settings Service.
func NewService(repo *Repository, cipher *crypto.Cipher, cfg *config.Config) *Service {
	return &Service{
		repo:          repo,
		cipher:        cipher,
		assetsDir:     cfg.AssetsDir,
		hasGemini:     strings.TrimSpace(cfg.GeminiAPIKey) != "",
		hasCloudflare: strings.TrimSpace(cfg.CloudflareAccountID) != "" && strings.TrimSpace(cfg.CloudflareAIAPIToken) != "",
	}
}

func (s *Service) attachAvailability(cfg *UserSettings) *UserSettings {
	if cfg != nil {
		cfg.AIProvidersAvailable = &AIProvidersAvailable{
			Gemini:     s.hasGemini,
			Cloudflare: s.hasCloudflare,
		}
	}
	return cfg
}

func (s *Service) GetSettings(ctx context.Context, userID string) (*UserSettings, error) {
	cfg, err := s.repo.GetSettings(ctx, userID)
	if err != nil {
		return nil, err
	}
	return s.attachAvailability(cfg), nil
}

// UpdateNutritionPlanInput updates only macro targets, day-type deltas, and nutritionist notes.
type UpdateNutritionPlanInput struct {
	KcalTarget          int                 `json:"kcal_target"`
	ProteinGTarget      int                 `json:"protein_g_target"`
	CarbsGTarget        int                 `json:"carbs_g_target"`
	FatGTarget          int                 `json:"fat_g_target"`
	GoalSummary         *string             `json:"goal_summary"`
	NutritionistNotes   *string             `json:"nutritionist_notes"`
	NutritionDayTargets NutritionDayTargets `json:"nutrition_day_targets"`
}

func (s *Service) UpdateSettings(ctx context.Context, userID string, in UpdateSettingsInput) (*UserSettings, error) {
	if in.KcalTarget < 800 || in.KcalTarget > 8000 {
		return nil, fmt.Errorf("objectiu calòric fora de rang (800-8000 kcal)")
	}
	if in.ProteinGTarget < 20 || in.CarbsGTarget < 0 || in.FatGTarget < 10 {
		return nil, fmt.Errorf("objectius de macronutrients no vàlids")
	}
	if in.StepsTarget < 0 || in.StrengthSessionsTarget < 0 || in.StrengthSessionsTarget > 14 || in.CardioSessionsTarget < 0 || in.CardioSessionsTarget > 14 {
		return nil, fmt.Errorf("objectius d'activitat no vàlids")
	}
	tz := strings.TrimSpace(in.Timezone)
	if tz == "" {
		tz = "Europe/Madrid"
	}
	if _, err := time.LoadLocation(tz); err != nil {
		return nil, fmt.Errorf("zona horària no vàlida: %s", tz)
	}
	if in.RemindersPausedUntil != nil && strings.TrimSpace(*in.RemindersPausedUntil) != "" {
		if _, err := time.Parse("2006-01-02", strings.TrimSpace(*in.RemindersPausedUntil)); err != nil {
			return nil, fmt.Errorf("format de data de pausa invàlid (esperat YYYY-MM-DD)")
		}
	}

	aiMode := strings.ToLower(strings.TrimSpace(in.AIMode))
	if aiMode == "" {
		aiMode = ai.ModeDual
	} else if !ai.IsValidMode(aiMode) {
		return nil, fmt.Errorf("mode d'IA no vàlid (ha de ser dual, fallback, gemini o cloudflare)")
	}

	milestones := in.Milestones
	if milestones == nil {
		milestones = []Milestone{}
	}

	var dayTargets NutritionDayTargets
	if in.NutritionDayTargets != nil {
		dayTargets = *in.NutritionDayTargets
	} else if existing, err := s.repo.GetSettings(ctx, userID); err == nil && existing != nil {
		dayTargets = existing.NutritionDayTargets
	}

	updated, err := s.repo.UpsertSettings(ctx, &UserSettings{
		UserID:                 userID,
		Sex:                    in.Sex,
		Age:                    in.Age,
		HeightCM:               in.HeightCM,
		InitialWeightKG:        in.InitialWeightKG,
		InitialBodyFatPct:      in.InitialBodyFatPct,
		GoalSummary:            in.GoalSummary,
		Milestones:             milestones,
		KcalTarget:             in.KcalTarget,
		ProteinGTarget:         in.ProteinGTarget,
		CarbsGTarget:           in.CarbsGTarget,
		FatGTarget:             in.FatGTarget,
		NutritionDayTargets:    dayTargets,
		StepsTarget:            in.StepsTarget,
		StrengthSessionsTarget: in.StrengthSessionsTarget,
		CardioSessionsTarget:   in.CardioSessionsTarget,
		Timezone:               tz,
		RemindersEnabled:       in.RemindersEnabled,
		RemindersPausedUntil:   in.RemindersPausedUntil,
		ReminderConfig:         in.ReminderConfig,
		AIMode:                 aiMode,
		LeaderboardOptIn:       in.LeaderboardOptIn,
		LeaderboardAlias:       in.LeaderboardAlias,
		NutritionistNotes:      in.NutritionistNotes,
	})
	if err != nil {
		return nil, err
	}
	return s.attachAvailability(updated), nil
}

func (s *Service) UpdateNutritionPlanSettings(ctx context.Context, userID string, in UpdateNutritionPlanInput) (*UserSettings, error) {
	if in.KcalTarget < 800 || in.KcalTarget > 8000 {
		return nil, fmt.Errorf("objectiu calòric fora de rang (800-8000 kcal)")
	}
	if in.ProteinGTarget < 20 || in.CarbsGTarget < 0 || in.FatGTarget < 10 {
		return nil, fmt.Errorf("objectius de macronutrients no vàlids")
	}
	dt := in.NutritionDayTargets
	if dt.TrainingKcalDelta < -1000 || dt.TrainingKcalDelta > 2000 {
		return nil, fmt.Errorf("diferencial calòric d'entreno fora de rang")
	}
	if dt.TrainingCarbsDelta < -200 || dt.TrainingCarbsDelta > 400 {
		return nil, fmt.Errorf("diferencial d'hidrats d'entreno fora de rang")
	}
	if dt.TrainingProteinDelta < -100 || dt.TrainingProteinDelta > 150 {
		return nil, fmt.Errorf("diferencial de proteïna d'entreno fora de rang")
	}
	if dt.TrainingFatDelta < -60 || dt.TrainingFatDelta > 100 {
		return nil, fmt.Errorf("diferencial de greix d'entreno fora de rang")
	}
	updated, err := s.repo.UpdateNutritionPlanSettings(
		ctx,
		userID,
		in.KcalTarget,
		in.ProteinGTarget,
		in.CarbsGTarget,
		in.FatGTarget,
		in.GoalSummary,
		in.NutritionistNotes,
		dt,
	)
	if err != nil {
		return nil, err
	}
	return s.attachAvailability(updated), nil
}

func (s *Service) ImportDefaults(ctx context.Context, userID string, opts ImportDefaultsOptions) (ImportResult, error) {
	if !opts.AnySelected() {
		return ImportResult{}, fmt.Errorf("cal seleccionar almenys un bloc per importar")
	}
	return s.repo.ImportDefaults(ctx, s.assetsDir, userID, opts)
}

func (s *Service) GetIntegrationsStatus(ctx context.Context, userID string) (*IntegrationsStatus, error) {
	return s.repo.GetIntegrationsStatus(ctx, userID)
}

func (s *Service) UpdateIntegrations(ctx context.Context, userID string, in UpdateIntegrationsInput) (*IntegrationsStatus, error) {
	var hevyEncPtr *string
	if in.HevyAPIKey != nil && strings.TrimSpace(*in.HevyAPIKey) != "" {
		enc, err := s.cipher.Encrypt(strings.TrimSpace(*in.HevyAPIKey))
		if err != nil {
			return nil, err
		}
		hevyEncPtr = &enc
	}

	var garminEmailPtr *string
	if in.GarminEmail != nil && strings.TrimSpace(*in.GarminEmail) != "" {
		v := strings.TrimSpace(*in.GarminEmail)
		garminEmailPtr = &v
	}

	var garminPassEncPtr *string
	if in.GarminPassword != nil && strings.TrimSpace(*in.GarminPassword) != "" {
		enc, err := s.cipher.Encrypt(*in.GarminPassword)
		if err != nil {
			return nil, err
		}
		garminPassEncPtr = &enc
	}

	return s.repo.UpdateIntegrations(ctx, userID, UpdateIntegrationsParams{
		HevyKeyEnc:           hevyEncPtr,
		ClearHevy:            in.ClearHevy,
		GarminEmail:          garminEmailPtr,
		GarminPassEnc:        garminPassEncPtr,
		ClearGarmin:          in.ClearGarmin,
		HevyEnabled:          in.HevyEnabled,
		GarminEnabled:        in.GarminEnabled,
		CorosEnabled:         in.CorosEnabled,
		HealthConnectEnabled: in.HealthConnectEnabled,
		SyncSources:          in.SyncSources,
	})
}
