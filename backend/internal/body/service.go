package body

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/google/uuid"

	"recomp/backend/internal/ai"
	"recomp/backend/internal/gemini"
	"recomp/backend/internal/nutrition"
	"recomp/backend/internal/settings"
	"recomp/backend/internal/storage"
)

// UpsertMetricInput defines manual body metric fields.
type UpsertMetricInput struct {
	RecordedAt    string   `json:"recorded_at"`
	WeightKG      *float64 `json:"weight_kg"`
	WaistCM       *float64 `json:"waist_cm"`
	BodyFatEstPct *float64 `json:"body_fat_est_pct"`
	BodyFatRange  *string  `json:"body_fat_range"`
	Notes         *string  `json:"notes"`
}

// Service implements body metrics tracking and multi-provider visual progress analysis.
type Service struct {
	repo          *Repository
	settingsRepo  *settings.Repository
	storage       *storage.Storage
	aiRouter      *ai.Router
	consensusLogs ai.ConsensusLogRecorder
	assetsDir     string
}

// ConfigureConsensusLogs attaches persistent per-user AI consensus logging.
func (s *Service) ConfigureConsensusLogs(store ai.ConsensusLogRecorder) {
	s.consensusLogs = store
}

// NewService creates a body Service.
func NewService(
	repo *Repository,
	settingsRepo *settings.Repository,
	st *storage.Storage,
	aiRouter *ai.Router,
	assetsDir string,
) *Service {
	return &Service{
		repo:         repo,
		settingsRepo: settingsRepo,
		storage:      st,
		aiRouter:     aiRouter,
		assetsDir:    assetsDir,
	}
}

func (s *Service) attachPresignedURLs(ctx context.Context, metrics []BodyMetric) {
	if s.storage == nil {
		return
	}
	for i := range metrics {
		if metrics[i].FrontPhotoKey != nil && *metrics[i].FrontPhotoKey != "" {
			if u, err := s.storage.PresignGet(ctx, *metrics[i].FrontPhotoKey, 30*time.Minute); err == nil {
				metrics[i].FrontPhotoURL = &u
			}
		}
		if metrics[i].SidePhotoKey != nil && *metrics[i].SidePhotoKey != "" {
			if u, err := s.storage.PresignGet(ctx, *metrics[i].SidePhotoKey, 30*time.Minute); err == nil {
				metrics[i].SidePhotoURL = &u
			}
		}
	}
}

func (s *Service) ListMetrics(ctx context.Context, userID string, limit int) (*BodyMetricsListResponse, error) {
	if limit <= 0 || limit > 365 {
		limit = 90
	}
	userCfg, err := s.settingsRepo.GetSettings(ctx, userID)
	if err != nil {
		return nil, err
	}

	descMetrics, err := s.repo.ListMetrics(ctx, userID, limit)
	if err != nil {
		return nil, err
	}
	s.attachPresignedURLs(ctx, descMetrics)

	ascMetrics, err := s.repo.ListAllMetricsAsc(ctx, userID)
	if err != nil {
		return nil, err
	}
	trends := ComputeMovingAvg7D(ascMetrics)

	return &BodyMetricsListResponse{
		Metrics:           descMetrics,
		Trends:            trends,
		Milestones:        userCfg.Milestones,
		InitialWeightKG:   userCfg.InitialWeightKG,
		InitialBodyFatPct: userCfg.InitialBodyFatPct,
	}, nil
}

func (s *Service) UpsertMetric(ctx context.Context, userID, dateOverride string, in UpsertMetricInput) (*BodyMetric, error) {
	userCfg, err := s.settingsRepo.GetSettings(ctx, userID)
	if err != nil {
		return nil, err
	}
	loc := nutrition.LoadUserLocation(userCfg.Timezone)

	rawDate := strings.TrimSpace(dateOverride)
	if rawDate == "" {
		rawDate = strings.TrimSpace(in.RecordedAt)
	}
	normDate, _, _, err := nutrition.DayBounds(rawDate, loc)
	if err != nil {
		return nil, err
	}

	if in.WeightKG != nil && (*in.WeightKG < 25 || *in.WeightKG > 350) {
		return nil, fmt.Errorf("pes corporal fora de rang")
	}
	if in.WaistCM != nil && (*in.WaistCM < 35 || *in.WaistCM > 250) {
		return nil, fmt.Errorf("perímetre de cintura fora de rang")
	}
	if in.BodyFatEstPct != nil && (*in.BodyFatEstPct < 2 || *in.BodyFatEstPct > 70) {
		return nil, fmt.Errorf("percentatge de greix fora de rang")
	}

	saved, err := s.repo.UpsertMetric(ctx, BodyMetric{
		UserID:        userID,
		RecordedAt:    normDate,
		WeightKG:      in.WeightKG,
		WaistCM:       in.WaistCM,
		BodyFatEstPct: in.BodyFatEstPct,
		BodyFatRange:  in.BodyFatRange,
		Notes:         in.Notes,
	})
	if err != nil {
		return nil, err
	}
	list := []BodyMetric{*saved}
	s.attachPresignedURLs(ctx, list)
	return &list[0], nil
}

func (s *Service) DeleteMetric(ctx context.Context, userID, dateStr string) error {
	fk, sk, err := s.repo.DeleteMetric(ctx, userID, dateStr)
	if err != nil {
		return err
	}
	if s.storage != nil {
		if fk != "" {
			_ = s.storage.Delete(ctx, fk)
		}
		if sk != "" {
			_ = s.storage.Delete(ctx, sk)
		}
	}
	return nil
}

func (s *Service) DeletePhoto(ctx context.Context, userID, dateStr, side string) error {
	if side != "front" && side != "side" {
		return fmt.Errorf("costat no vàlid (ha de ser 'front' o 'side')")
	}
	oldKey, err := s.repo.ClearPhoto(ctx, userID, dateStr, side)
	if err != nil {
		return err
	}
	if oldKey != "" && s.storage != nil {
		_ = s.storage.Delete(ctx, oldKey)
	}
	return nil
}

func (s *Service) AnalyzeProgress(
	ctx context.Context,
	userID string,
	dateStr string,
	weightKG *float64,
	waistCM *float64,
	notes *string,
	frontReader io.Reader,
	sideReader io.Reader,
) (*BodyAnalyzeResponse, error) {
	if s.aiRouter == nil {
		return nil, gemini.ErrNotConfigured
	}
	startedAt := time.Now()

	userCfg, err := s.settingsRepo.GetSettings(ctx, userID)
	if err != nil {
		return nil, err
	}
	aiMode := ai.NormalizeMode(userCfg.AIMode)
	if _, err := s.aiRouter.ResolveProviders(aiMode); err != nil {
		return nil, err
	}
	loc := nutrition.LoadUserLocation(userCfg.Timezone)
	normDate, _, _, err := nutrition.DayBounds(dateStr, loc)
	if err != nil {
		return nil, err
	}

	// Check existing metric for this date so we can clean replaced photos or reuse existing ones
	existing, err := s.repo.GetMetricByDate(ctx, userID, normDate)
	if err != nil && !errors.Is(err, ErrMetricNotFound) {
		return nil, err
	}

	var frontKeyPtr, sideKeyPtr *string
	var currentFrontBytes, currentSideBytes []byte

	if frontReader != nil {
		jpegBytes, err := storage.ProcessToJPEG1024(frontReader)
		if err != nil {
			return nil, fmt.Errorf("foto frontal no vàlida: %w", err)
		}
		currentFrontBytes = jpegBytes
		key := fmt.Sprintf("users/%s/progress/%s/front_%s.jpg", userID, normDate, uuid.New().String())
		if s.storage != nil {
			if err := s.storage.PutBytes(ctx, key, jpegBytes, "image/jpeg"); err != nil {
				return nil, err
			}
			if existing != nil && existing.FrontPhotoKey != nil && *existing.FrontPhotoKey != "" {
				_ = s.storage.Delete(ctx, *existing.FrontPhotoKey)
			}
		}
		frontKeyPtr = &key
	}

	if sideReader != nil {
		jpegBytes, err := storage.ProcessToJPEG1024(sideReader)
		if err != nil {
			return nil, fmt.Errorf("foto lateral no vàlida: %w", err)
		}
		currentSideBytes = jpegBytes
		key := fmt.Sprintf("users/%s/progress/%s/side_%s.jpg", userID, normDate, uuid.New().String())
		if s.storage != nil {
			if err := s.storage.PutBytes(ctx, key, jpegBytes, "image/jpeg"); err != nil {
				return nil, err
			}
			if existing != nil && existing.SidePhotoKey != nil && *existing.SidePhotoKey != "" {
				_ = s.storage.Delete(ctx, *existing.SidePhotoKey)
			}
		}
		sideKeyPtr = &key
	}

	// Persist uploaded photos and metrics immediately
	saved, err := s.repo.UpsertMetric(ctx, BodyMetric{
		UserID:        userID,
		RecordedAt:    normDate,
		WeightKG:      weightKG,
		WaistCM:       waistCM,
		FrontPhotoKey: frontKeyPtr,
		SidePhotoKey:  sideKeyPtr,
		Notes:         notes,
	})
	if err != nil {
		return nil, err
	}

	// Load missing current photo bytes from storage if user re-analyzes an already uploaded photo
	if len(currentFrontBytes) == 0 && saved.FrontPhotoKey != nil && *saved.FrontPhotoKey != "" && s.storage != nil {
		if b, _, err := s.storage.GetBytes(ctx, *saved.FrontPhotoKey); err == nil {
			currentFrontBytes = b
		}
	}
	if len(currentSideBytes) == 0 && saved.SidePhotoKey != nil && *saved.SidePhotoKey != "" && s.storage != nil {
		if b, _, err := s.storage.GetBytes(ctx, *saved.SidePhotoKey); err == nil {
			currentSideBytes = b
		}
	}
	if len(currentFrontBytes) == 0 && len(currentSideBytes) == 0 {
		return nil, fmt.Errorf("cal pujar almenys una foto frontal o lateral per fer la revisió visual")
	}

	// Build chronological comparison blocks (Day 0, optional ~4 weeks, Current)
	withPhotos, err := s.repo.ListMetricsWithPhotosAsc(ctx, userID)
	if err != nil {
		return nil, err
	}
	day0, fourWeeks, mode := SelectComparisonCheckpoints(withPhotos, normDate)

	var parts []gemini.Part
	appendPhotoBlock := func(label string, m *BodyMetric) {
		parts = append(parts, gemini.NewTextPart(fmt.Sprintf("%s (%s):", label, m.RecordedAt)))
		if s.storage == nil {
			return
		}
		if m.FrontPhotoKey != nil && *m.FrontPhotoKey != "" {
			if b, _, err := s.storage.GetBytes(ctx, *m.FrontPhotoKey); err == nil {
				parts = append(parts, gemini.NewTextPart("Frontal:"), gemini.NewImagePart("image/jpeg", b))
			}
		}
		if m.SidePhotoKey != nil && *m.SidePhotoKey != "" {
			if b, _, err := s.storage.GetBytes(ctx, *m.SidePhotoKey); err == nil {
				parts = append(parts, gemini.NewTextPart("Lateral:"), gemini.NewImagePart("image/jpeg", b))
			}
		}
	}

	if day0 != nil {
		appendPhotoBlock("Bloc 1 - Fotos del Dia 0 (Estat inicial)", day0)
	}
	if fourWeeks != nil {
		appendPhotoBlock("Bloc 2 - Fotos de referència intermèdia (~4 setmanes)", fourWeeks)
	}

	currentBlockLabel := "Bloc actual"
	if mode == "day0" {
		currentBlockLabel = "Mode Dia 0 - Fotos actuals (estat inicial)"
	} else if mode == "short" {
		currentBlockLabel = "Bloc 2 - Fotos actuals"
	} else {
		currentBlockLabel = "Bloc 3 - Fotos actuals"
	}
	parts = append(parts, gemini.NewTextPart(fmt.Sprintf("%s (%s):", currentBlockLabel, normDate)))
	if len(currentFrontBytes) > 0 {
		parts = append(parts, gemini.NewTextPart("Frontal:"), gemini.NewImagePart("image/jpeg", currentFrontBytes))
	}
	if len(currentSideBytes) > 0 {
		parts = append(parts, gemini.NewTextPart("Lateral:"), gemini.NewImagePart("image/jpeg", currentSideBytes))
	}

	// Attach dynamic numerical context JSON
	ascAll, _ := s.repo.ListAllMetricsAsc(ctx, userID)
	trends := ComputeMovingAvg7D(ascAll)
	if len(trends) > 12 {
		trends = trends[len(trends)-12:]
	}
	volumes, _ := s.repo.GetRecentWeeklyVolumes(ctx, userID)

	contextPayload := map[string]any{
		"analysis_mode": mode,
		"current_date":  normDate,
		"user_profile": map[string]any{
			"sex":                  userCfg.Sex,
			"age":                  userCfg.Age,
			"height_cm":            userCfg.HeightCM,
			"initial_weight_kg":    userCfg.InitialWeightKG,
			"initial_body_fat_pct": userCfg.InitialBodyFatPct,
			"goal_summary":         userCfg.GoalSummary,
			"milestones":           userCfg.Milestones,
			"kcal_target":          userCfg.KcalTarget,
		},
		"recent_body_trends":     trends,
		"recent_weekly_volumes":  volumes,
	}
	ctxBytes, _ := json.Marshal(contextPayload)
	parts = append(parts, gemini.NewTextPart("Context numèric de l'usuari (JSON):\n"+string(ctxBytes)))

	promptBytes, err := os.ReadFile(filepath.Join(s.assetsDir, "prompts", "body_progress.txt"))
	if err != nil {
		return nil, fmt.Errorf("error carregant prompt body_progress.txt: %w", err)
	}
	consensusPromptBytes, err := os.ReadFile(filepath.Join(s.assetsDir, "prompts", "body_progress_consensus.txt"))
	if err != nil {
		return nil, fmt.Errorf("error carregant prompt body_progress_consensus.txt: %w", err)
	}
	schemaBytes, err := os.ReadFile(filepath.Join(s.assetsDir, "schemas", "body_progress_consensus_schema.json"))
	if err != nil {
		return nil, fmt.Errorf("error carregant esquema body_progress_consensus_schema.json: %w", err)
	}

	inputSummary := fmt.Sprintf("Revisió corporal %s (%s)", normDate, mode)
	finalRes, consensusSummary, err := s.runBodyConsensus(
		ctx,
		aiMode,
		parts,
		string(promptBytes),
		string(consensusPromptBytes),
		json.RawMessage(schemaBytes),
	)
	if err != nil {
		log.Printf("body consensus failed user_id=%s ai_mode=%s mode=%s iterations=%d duration_ms=%d err=%v",
			userID, aiMode, mode, consensusSummary.Iterations, time.Since(startedAt).Milliseconds(), err)
		if s.consensusLogs != nil {
			resMsg := "Error: " + err.Error()
			if len([]rune(resMsg)) > 220 {
				resMsg = string([]rune(resMsg)[:220]) + "..."
			}
			if _, logErr := s.consensusLogs.Record(ctx, ai.ConsensusLogEntry{
				UserID:        userID,
				TaskType:      ai.ConsensusTaskBody,
				AIMode:        aiMode,
				Providers:     consensusSummary.Providers,
				Iterations:    consensusSummary.Iterations,
				MaxIterations: consensusSummary.MaxIterations,
				Agreed:        false,
				InputSummary:  inputSummary,
				ResultSummary: resMsg,
				Rounds:        consensusSummary.Rounds,
				FinalResult:   map[string]any{"error": err.Error()},
				Metadata: map[string]any{
					"mode":        mode,
					"recorded_at": normDate,
				},
				DurationMS: int(time.Since(startedAt).Milliseconds()),
			}); logErr != nil {
				log.Printf("error registrant log de consens corporal fallit: %v", logErr)
			}
		}
		return nil, err
	}

	providerLabel := "consensus"
	if len(consensusSummary.Providers) == 1 {
		providerLabel = consensusSummary.Providers[0]
	}

	updated, err := s.repo.UpsertMetric(ctx, BodyMetric{
		UserID:           userID,
		RecordedAt:       normDate,
		BodyFatEstPct:    &finalRes.EstimatedBodyFatPct,
		BodyFatRange:     &finalRes.BodyFatRange,
		AIVisualAnalysis: &finalRes.ReportMarkdown,
	})
	if err != nil {
		return nil, err
	}

	var consensusLogID *int64
	if s.consensusLogs != nil {
		resultSummary := fmt.Sprintf("%.1f%% (%s)", finalRes.EstimatedBodyFatPct, finalRes.BodyFatRange)
		logID, logErr := s.consensusLogs.Record(ctx, ai.ConsensusLogEntry{
			UserID:        userID,
			TaskType:      ai.ConsensusTaskBody,
			AIMode:        aiMode,
			Providers:     consensusSummary.Providers,
			Iterations:    consensusSummary.Iterations,
			MaxIterations: consensusSummary.MaxIterations,
			Agreed:        consensusSummary.Agreed,
			InputSummary:  inputSummary,
			ResultSummary: resultSummary,
			Rounds:        consensusSummary.Rounds,
			FinalResult:   finalRes,
			Metadata: map[string]any{
				"mode":        mode,
				"recorded_at": normDate,
			},
			DurationMS: int(time.Since(startedAt).Milliseconds()),
		})
		if logErr != nil {
			log.Printf("error registrant log de consens corporal: %v", logErr)
		} else if logID > 0 {
			consensusLogID = &logID
		}
	}

	list := []BodyMetric{*updated}
	s.attachPresignedURLs(ctx, list)
	return &BodyAnalyzeResponse{
		Mode:           mode,
		AIMode:         aiMode,
		Provider:       providerLabel,
		Metric:         &list[0],
		Analysis:       finalRes,
		Consensus:      &consensusSummary,
		ConsensusLogID: consensusLogID,
	}, nil
}
