package nutrition

import (
	"context"
	"log"
	"strings"
	"time"
)

const (
	mealAnalysisWorkerConcurrency = 2
	mealAnalysisSweepInterval     = 30 * time.Second
	mealAnalysisStaleTimeout      = 4 * time.Minute
	mealAnalysisRunTimeout        = 4 * time.Minute
	mealAnalysisMaxAutoAttempts   = 8
)

func nextAnalysisRetryBackoff(attempt int) time.Duration {
	switch {
	case attempt <= 1:
		return 30 * time.Second
	case attempt == 2:
		return 1 * time.Minute
	case attempt == 3:
		return 2 * time.Minute
	case attempt == 4:
		return 4 * time.Minute
	default:
		return 5 * time.Minute
	}
}

// StartAnalysisWorker launches the in-process background worker that executes async meal
// analyses immediately when enqueued and retries today's pending/failed meals every 30s.
func (s *Service) StartAnalysisWorker(ctx context.Context) {
	s.workerMu.Lock()
	s.analyzeQueue = make(chan int64, 64)
	s.inFlight = make(map[int64]bool)
	s.workerSem = make(chan struct{}, mealAnalysisWorkerConcurrency)
	s.workerCtx = ctx
	queue := s.analyzeQueue
	s.workerMu.Unlock()

	go func() {
		ticker := time.NewTicker(mealAnalysisSweepInterval)
		defer ticker.Stop()

		s.sweepPendingMeals(ctx)

		for {
			select {
			case <-ctx.Done():
				return
			case mealID := <-queue:
				s.dispatchMealAnalysis(ctx, mealID)
			case <-ticker.C:
				s.sweepPendingMeals(ctx)
			}
		}
	}()

	log.Println("Worker d'anàlisi asíncrona d'àpats activat (reintents del dia cada 30s, concurrència 2).")
}

func (s *Service) enqueueMealAnalysis(mealID int64) {
	s.workerMu.Lock()
	queue := s.analyzeQueue
	s.workerMu.Unlock()
	if queue == nil {
		return
	}
	select {
	case queue <- mealID:
	default:
		log.Printf("meal async queue full; meal_id=%d will be picked up by next sweep", mealID)
	}
}

func (s *Service) dispatchMealAnalysis(ctx context.Context, mealID int64) {
	s.workerMu.Lock()
	if s.inFlight == nil {
		s.inFlight = make(map[int64]bool)
	}
	if s.inFlight[mealID] {
		s.workerMu.Unlock()
		return
	}
	s.inFlight[mealID] = true
	sem := s.workerSem
	s.workerMu.Unlock()

	go func() {
		if sem != nil {
			select {
			case sem <- struct{}{}:
				defer func() { <-sem }()
			case <-ctx.Done():
				s.workerMu.Lock()
				delete(s.inFlight, mealID)
				s.workerMu.Unlock()
				return
			}
		}
		defer func() {
			s.workerMu.Lock()
			delete(s.inFlight, mealID)
			s.workerMu.Unlock()
		}()
		s.processMealAnalysis(ctx, mealID)
	}()
}

func (s *Service) sweepPendingMeals(parentCtx context.Context) {
	ctx, cancel := context.WithTimeout(parentCtx, 15*time.Second)
	defer cancel()

	if resetCount, err := s.repo.ResetStaleProcessingMeals(ctx, mealAnalysisStaleTimeout); err != nil {
		log.Printf("meal async sweep reset stale error: %v", err)
	} else if resetCount > 0 {
		log.Printf("meal async sweep reset stale processing meals count=%d", resetCount)
	}

	ids, err := s.repo.ListPendingMealsForToday(ctx, mealAnalysisMaxAutoAttempts, 20)
	if err != nil {
		log.Printf("meal async sweep list pending error: %v", err)
		return
	}
	for _, id := range ids {
		s.dispatchMealAnalysis(parentCtx, id)
	}
}

func (s *Service) processMealAnalysis(parentCtx context.Context, mealID int64) {
	ctx, cancel := context.WithTimeout(parentCtx, mealAnalysisRunTimeout)
	defer cancel()

	meal, err := s.repo.ClaimMealForAnalysis(ctx, mealID)
	if err != nil {
		log.Printf("meal async claim error meal_id=%d err=%v", mealID, err)
		return
	}
	if meal == nil {
		return
	}

	descForAI := ""
	if meal.UserDescription != nil {
		trimmed := strings.TrimSpace(*meal.UserDescription)
		if trimmed != "" && trimmed != PendingPhotoPlaceholder {
			descForAI = trimmed
		}
	}

	var jpegBytes []byte
	if meal.PhotoKey != nil && strings.TrimSpace(*meal.PhotoKey) != "" && s.storage != nil {
		data, _, getErr := s.storage.GetBytes(ctx, *meal.PhotoKey)
		if getErr != nil {
			backoff := nextAnalysisRetryBackoff(meal.AnalysisAttempts)
			nextRetry := time.Now().Add(backoff)
			dbCtx, dbCancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer dbCancel()
			if failErr := s.repo.FailMealAnalysis(dbCtx, meal.ID, meal.UserID, truncateSummary("Error llegint foto: "+getErr.Error(), 300), &nextRetry, nil); failErr != nil {
				log.Printf("meal async persist fail error meal_id=%d err=%v", meal.ID, failErr)
			}
			log.Printf("meal async analysis failed meal_id=%d user_id=%s attempt=%d/%d next_retry_in=%s err=%v",
				meal.ID, meal.UserID, meal.AnalysisAttempts, mealAnalysisMaxAutoAttempts, backoff, getErr)
			return
		}
		jpegBytes = data
	}

	res, logID, err := s.runMealAnalysisPipeline(ctx, meal.UserID, descForAI, meal.MealType, jpegBytes, meal.PhotoKey, nil)
	if err != nil {
		backoff := nextAnalysisRetryBackoff(meal.AnalysisAttempts)
		nextRetry := time.Now().Add(backoff)
		dbCtx, dbCancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer dbCancel()
		if failErr := s.repo.FailMealAnalysis(dbCtx, meal.ID, meal.UserID, truncateSummary(err.Error(), 300), &nextRetry, logID); failErr != nil {
			log.Printf("meal async persist fail error meal_id=%d err=%v", meal.ID, failErr)
		}
		log.Printf("meal async analysis failed meal_id=%d user_id=%s attempt=%d/%d next_retry_in=%s err=%v",
			meal.ID, meal.UserID, meal.AnalysisAttempts, mealAnalysisMaxAutoAttempts, backoff, err)
		return
	}

	var newDesc *string
	if descForAI == "" && strings.TrimSpace(res.Analysis.MealSummary) != "" {
		summary := strings.TrimSpace(res.Analysis.MealSummary)
		newDesc = &summary
	}

	dbCtx, dbCancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer dbCancel()
	updated, err := s.repo.CompleteMealAnalysis(
		dbCtx,
		meal.ID,
		meal.UserID,
		newDesc,
		res.Analysis.Totals.Kcal,
		res.Analysis.Totals.ProteinG,
		res.Analysis.Totals.CarbsG,
		res.Analysis.Totals.FatG,
		res.RawJSON,
		logID,
	)
	if err != nil {
		log.Printf("meal async complete db error meal_id=%d user_id=%s err=%v", meal.ID, meal.UserID, err)
		return
	}

	usdaValidated, usdaTotal := 0, 0
	if res.USDAValidation != nil {
		usdaValidated = res.USDAValidation.ValidatedItems
		usdaTotal = res.USDAValidation.TotalItems
	}
	log.Printf("meal async analysis completed meal_id=%d user_id=%s updated=%t kcal=%d usda=%d/%d",
		meal.ID, meal.UserID, updated, res.Analysis.Totals.Kcal, usdaValidated, usdaTotal)
}
