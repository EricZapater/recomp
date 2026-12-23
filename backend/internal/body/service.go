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
	RecordedAt          string                `json:"recorded_at"`
	WeightKG            *float64              `json:"weight_kg"`
	WaistCM             *float64              `json:"waist_cm"`
	BodyFatEstPct       *float64              `json:"body_fat_est_pct"`
	BodyFatRange        *string               `json:"body_fat_range"`
	Measurements        *BodyTapeMeasurements `json:"measurements"`
	ReplaceMeasurements bool                  `json:"replace_measurements"`
	Notes               *string               `json:"notes"`
	SyncToHevy          bool                  `json:"sync_to_hevy"`
}

// Service implements body metrics tracking and multi-provider visual progress analysis.
type Service struct {
	repo          *Repository
	settingsRepo  *settings.Repository
	storage       *storage.Storage
	aiRouter      *ai.Router
	consensusLogs ai.ConsensusLogRecorder
	hevySync      HevyMeasurementsSyncer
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

	hevyConfigured := false
	if s.hevySync != nil {
		hevyConfigured = s.hevySync.IsHevyConfigured(ctx, userID)
	}

	return &BodyMetricsListResponse{
		Metrics:           descMetrics,
		Trends:            trends,
		Milestones:        userCfg.Milestones,
		InitialWeightKG:   userCfg.InitialWeightKG,
		InitialBodyFatPct: userCfg.InitialBodyFatPct,
		HevyConfigured:    hevyConfigured,
	}, nil
}

func validateMeasurementRange(label string, v *float64, min, max float64) error {
	if v != nil && (*v < min || *v > max) {
		return fmt.Errorf("%s fora de rang (%.0f–%.0f)", label, min, max)
	}
	return nil
}

func validateTapeMeasurements(m BodyTapeMeasurements) error {
	checks := []struct {
		label string
		val   *float64
		min   float64
		max   float64
	}{
		{"Massa magra (kg)", m.LeanMassKG, 15, 250},
		{"Coll (cm)", m.NeckCM, 20, 80},
		{"Espatlles (cm)", m.ShoulderCM, 60, 220},
		{"Pit (cm)", m.ChestCM, 50, 220},
		{"Bíceps esquerre (cm)", m.LeftBicepCM, 15, 80},
		{"Bíceps dret (cm)", m.RightBicepCM, 15, 80},
		{"Avantbraç esquerre (cm)", m.LeftForearmCM, 12, 65},
		{"Avantbraç dret (cm)", m.RightForearmCM, 12, 65},
		{"Cintura (cm)", m.WaistCM, 35, 250},
		{"Abdomen (cm)", m.AbdomenCM, 35, 250},
		{"Malucs (cm)", m.HipsCM, 35, 250},
		{"Cuixa esquerra (cm)", m.LeftThighCM, 25, 130},
		{"Cuixa dreta (cm)", m.RightThighCM, 25, 130},
		{"Bessó esquerre (cm)", m.LeftCalfCM, 18, 85},
		{"Bessó dret (cm)", m.RightCalfCM, 18, 85},
	}
	for _, c := range checks {
		if err := validateMeasurementRange(c.label, c.val, c.min, c.max); err != nil {
			return err
		}
	}
	return nil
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

	if err := validateMeasurementRange("pes corporal", in.WeightKG, 25, 350); err != nil {
		return nil, err
	}
	if err := validateMeasurementRange("perímetre de cintura", in.WaistCM, 35, 250); err != nil {
		return nil, err
	}
	if err := validateMeasurementRange("percentatge de greix", in.BodyFatEstPct, 2, 70); err != nil {
		return nil, err
	}

	var meas BodyTapeMeasurements
	if in.Measurements != nil {
		meas = *in.Measurements
	}
	// Mirror waist_cm <-> measurements.waist_cm
	waist := in.WaistCM
	if waist != nil {
		v := *waist
		meas.WaistCM = &v
	} else if meas.WaistCM != nil {
		v := *meas.WaistCM
		waist = &v
	}

	if err := validateTapeMeasurements(meas); err != nil {
		return nil, err
	}

	saved, err := s.repo.UpsertMetric(ctx, BodyMetric{
		UserID:        userID,
		RecordedAt:    normDate,
		WeightKG:      in.WeightKG,
		WaistCM:       waist,
		BodyFatEstPct: in.BodyFatEstPct,
		BodyFatRange:  in.BodyFatRange,
		Measurements:  meas,
		Notes:         in.Notes,
	}, in.ReplaceMeasurements)
	if err != nil {
		return nil, err
	}

	if in.SyncToHevy && s.hevySync != nil && s.hevySync.IsHevyConfigured(ctx, userID) {
		if saved.WeightKG != nil || saved.BodyFatEstPct != nil || saved.WaistCM != nil || saved.Measurements.HasAny() {
			if pushErr := s.hevySync.PushBodyMeasurement(ctx, userID, saved.RecordedAt, metricToHevyData(saved)); pushErr != nil {
				log.Printf("hevy body sync failed user_id=%s date=%s err=%v", userID, saved.RecordedAt, pushErr)
				msg := pushErr.Error()
				saved.HevySyncError = &msg
			} else if synced, markErr := s.repo.MarkHevySynced(ctx, userID, saved.RecordedAt, time.Now().UTC()); markErr == nil {
				saved = synced
			} else {
				log.Printf("hevy body mark synced failed user_id=%s date=%s err=%v", userID, saved.RecordedAt, markErr)
			}
		}
	}

	list := []BodyMetric{*saved}
	s.attachPresignedURLs(ctx, list)
	return &list[0], nil
}

// SyncDateToHevy pushes the recorded body metric for dateStr to Hevy.
func (s *Service) SyncDateToHevy(ctx context.Context, userID, dateStr string) (*BodyMetric, error) {
	if s.hevySync == nil || !s.hevySync.IsHevyConfigured(ctx, userID) {
		return nil, fmt.Errorf("integració amb Hevy no configurada")
	}
	userCfg, err := s.settingsRepo.GetSettings(ctx, userID)
	if err != nil {
		return nil, err
	}
	loc := nutrition.LoadUserLocation(userCfg.Timezone)
	normDate, _, _, err := nutrition.DayBounds(dateStr, loc)
	if err != nil {
		return nil, err
	}
	metric, err := s.repo.GetMetricByDate(ctx, userID, normDate)
	if err != nil {
		return nil, err
	}
	if metric.WeightKG == nil && metric.BodyFatEstPct == nil && metric.WaistCM == nil && !metric.Measurements.HasAny() {
		return nil, fmt.Errorf("aquest registre no té mesures numèriques per pujar a Hevy")
	}
	if err := s.hevySync.PushBodyMeasurement(ctx, userID, normDate, metricToHevyData(metric)); err != nil {
		return nil, err
	}
	updated, err := s.repo.MarkHevySynced(ctx, userID, normDate, time.Now().UTC())
	if err != nil {
		return nil, err
	}
	list := []BodyMetric{*updated}
	s.attachPresignedURLs(ctx, list)
	return &list[0], nil
}

// ImportFromHevy pulls body measurements from Hevy and merges them into body_metrics.
func (s *Service) ImportFromHevy(ctx context.Context, userID string) (*HevyImportResult, error) {
	if s.hevySync == nil || !s.hevySync.IsHevyConfigured(ctx, userID) {
		return nil, fmt.Errorf("integració amb Hevy no configurada")
	}
	items, err := s.hevySync.PullBodyMeasurements(ctx, userID)
	if err != nil {
		return nil, err
	}
	now := time.Now().UTC()
	out := &HevyImportResult{UpdatedDates: make([]string, 0, len(items))}
	for _, it := range items {
		if strings.TrimSpace(it.Date) == "" {
			continue
		}
		if it.WeightKG == nil && it.FatPercent == nil && !it.Measurements.HasAny() {
			continue
		}
		_, err := s.repo.UpsertMetric(ctx, BodyMetric{
			UserID:        userID,
			RecordedAt:    it.Date,
			WeightKG:      it.WeightKG,
			WaistCM:       it.Measurements.WaistCM,
			BodyFatEstPct: it.FatPercent,
			Measurements:  it.Measurements,
			HevySyncedAt:  &now,
		}, false)
		if err != nil {
			log.Printf("hevy body import upsert failed user_id=%s date=%s err=%v", userID, it.Date, err)
			continue
		}
		out.Imported++
		out.UpdatedDates = append(out.UpdatedDates, it.Date)
	}
	return out, nil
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
	}, false)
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
		"recent_body_trends":    trends,
		"recent_weekly_volumes": volumes,
	}
	if saved.Measurements.HasAny() {
		contextPayload["latest_tape_measurements"] = saved.Measurements
	} else {
		for i := len(ascAll) - 1; i >= 0; i-- {
			if ascAll[i].Measurements.HasAny() {
				contextPayload["latest_tape_measurements"] = map[string]any{
					"recorded_at":  ascAll[i].RecordedAt,
					"measurements": ascAll[i].Measurements,
				}
				break
			}
		}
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
	}, false)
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
