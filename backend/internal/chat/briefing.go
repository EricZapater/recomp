package chat

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"recomp/backend/internal/ai"
	"recomp/backend/internal/gemini"
	"recomp/backend/internal/nutrition"
	"recomp/backend/internal/workouts"
)

// MorningBriefingResult captures the created Coach session and assistant replies for a morning briefing.
type MorningBriefingResult struct {
	Session    *ChatSession   `json:"session"`
	Messages   []*ChatMessage `json:"messages"`
	SyncNotes  []string       `json:"sync_notes"`
	Errors     []string       `json:"errors,omitempty"`
	PushSent   int            `json:"push_sent,omitempty"`
	PushFailed int            `json:"push_failed,omitempty"`
	PushError  string         `json:"push_error,omitempty"`
}

// GenerateMorningBriefing builds yesterday's snapshot + global goals + today's plan,
// queries configured AI providers, and saves a new Coach thread.
func (s *Service) GenerateMorningBriefing(
	ctx context.Context,
	userID string,
	localNow time.Time,
	syncNotes []string,
	gamificationSummary any,
) (*MorningBriefingResult, error) {
	if s.aiRouter == nil {
		return nil, gemini.ErrNotConfigured
	}
	if s.toolExec == nil {
		return nil, fmt.Errorf("executor d'eines no configurat")
	}

	userCfg, err := s.settingsRepo.GetSettings(ctx, userID)
	if err != nil {
		return nil, err
	}

	loc := nutrition.LoadUserLocation(userCfg.Timezone)
	if localNow.IsZero() {
		localNow = time.Now().In(loc)
	} else {
		localNow = localNow.In(loc)
	}

	aiMode := ai.NormalizeMode(userCfg.AIMode)
	providers, err := s.aiRouter.ResolveProviders(aiMode)
	if err != nil {
		return nil, err
	}

	todayDate := localNow.Format("2006-01-02")
	yesterdayDate := localNow.AddDate(0, 0, -1).Format("2006-01-02")

	yesterdayData := map[string]any{
		"date": yesterdayDate,
	}
	if yDash, yErr := s.toolExec.dashboardSvc.GetDashboard(ctx, userID, yesterdayDate); yErr == nil {
		mealsCompact := make([]map[string]any, 0, len(yDash.Meals))
		for _, m := range yDash.Meals {
			mealsCompact = append(mealsCompact, map[string]any{
				"meal_type":   m.MealType,
				"description": m.UserDescription,
				"kcal":        m.Kcal,
				"protein_g":   m.ProteinG,
				"carbs_g":     m.CarbsG,
				"fat_g":       m.FatG,
			})
		}
		yesterdayData["consumed"] = yDash.Daily.Consumed
		yesterdayData["remaining"] = yDash.Daily.Remaining
		yesterdayData["targets"] = yDash.Targets
		yesterdayData["activity"] = yDash.Daily.Activity
		yesterdayData["meals"] = mealsCompact
	} else {
		yesterdayData["dashboard_error"] = yErr.Error()
	}

	type exSummary struct {
		Title     string   `json:"title"`
		SetsCount int      `json:"sets_count"`
		MaxWeight *float64 `json:"max_weight_kg,omitempty"`
	}
	var yesterdayWorkouts []map[string]any
	if recentWorkouts, wErr := s.toolExec.workoutsSvc.ListWorkouts(ctx, userID, 4, "all"); wErr == nil {
		for _, w := range recentWorkouts {
			if w.StartedAt.In(loc).Format("2006-01-02") != yesterdayDate {
				continue
			}
			var hevyPayload struct {
				Exercises []workouts.HevyExercise `json:"exercises"`
			}
			var exSummaries []exSummary
			if json.Unmarshal(w.RawPayload, &hevyPayload) == nil && len(hevyPayload.Exercises) > 0 {
				for _, ex := range hevyPayload.Exercises {
					var maxW *float64
					for _, set := range ex.Sets {
						if set.WeightKG != nil && (maxW == nil || *set.WeightKG > *maxW) {
							val := *set.WeightKG
							maxW = &val
						}
					}
					exSummaries = append(exSummaries, exSummary{
						Title:     ex.Title,
						SetsCount: len(ex.Sets),
						MaxWeight: maxW,
					})
				}
			}
			yesterdayWorkouts = append(yesterdayWorkouts, map[string]any{
				"started_at":       w.StartedAt.In(loc).Format(time.RFC3339),
				"source":           w.Source,
				"activity_type":    w.ActivityType,
				"title":            w.Title,
				"duration_minutes": w.DurationMinutes,
				"total_volume_kg":  w.TotalVolumeKG,
				"avg_hr":           w.AvgHR,
				"calories_burned":  w.CaloriesBurned,
				"exercises":        exSummaries,
			})
		}
	}
	yesterdayData["workouts"] = yesterdayWorkouts

	wd := localNow.Weekday()
	dayNum := localNow.Day()
	todayData := map[string]any{
		"date":    todayDate,
		"weekday": strings.ToLower(wd.String()),
		"scheduled_checks": map[string]any{
			"is_weigh_in_day":        wd == time.Monday || wd == time.Wednesday || wd == time.Friday || wd == time.Sunday,
			"is_progress_photo_day":  dayNum == 1 || dayNum == 15,
		},
	}
	if tDash, tErr := s.toolExec.dashboardSvc.GetDashboard(ctx, userID, todayDate); tErr == nil {
		todayData["plan"] = tDash.TodayPlan
		todayData["targets"] = tDash.Targets
		todayData["weekly_adherence"] = tDash.Weekly
	} else {
		todayData["dashboard_error"] = tErr.Error()
	}

	bodyProgress, bodyErr := s.toolExec.getLatestBodyAnalysis(ctx, userID)
	if bodyErr != nil {
		bodyProgress = map[string]any{"has_data": false, "error": bodyErr.Error()}
	}

	if syncNotes == nil {
		syncNotes = []string{}
	}

	snapshot := map[string]any{
		"today_date":     todayDate,
		"today_weekday":  strings.ToLower(wd.String()),
		"yesterday_date": yesterdayDate,
		"yesterday":      yesterdayData,
		"today":          todayData,
		"body_progress":  bodyProgress,
		"sync_notes":     syncNotes,
	}
	if gamificationSummary != nil {
		snapshot["gamification"] = gamificationSummary
	}
	if yOff, yErr := s.settingsRepo.GetOffDay(ctx, userID, yesterdayDate); yErr == nil && yOff != nil {
		snapshot["yesterday_off_day"] = yOff
	}
	if tOff, tErr := s.settingsRepo.GetOffDay(ctx, userID, todayDate); tErr == nil && tOff != nil {
		snapshot["today_off_day"] = tOff
	}

	promptRaw, err := os.ReadFile(filepath.Join(s.assetsDir, "prompts", "morning_briefing.txt"))
	if err != nil {
		return nil, fmt.Errorf("error carregant prompt morning_briefing.txt: %w", err)
	}
	systemPrompt := strings.ReplaceAll(string(promptRaw), "{{USER_CONTEXT}}", BuildUserContext(userCfg))

	snapshotBytes, err := json.Marshal(snapshot)
	if err != nil {
		return nil, fmt.Errorf("error serialitzant resum matinal: %w", err)
	}
	userPrompt := "Genera el resum matinal d'avui a partir d'aquestes dades reals (JSON):\n\n" + string(snapshotBytes)

	generateOne := func(provider string) (string, error) {
		if provider == ai.ProviderCloudflare {
			res, cfErr := s.aiRouter.Cloudflare.StreamChat(
				ctx,
				s.aiRouter.ModelFor(ai.ProviderCloudflare, "coach"),
				[]ai.CFMessage{
					{Role: "system", Content: systemPrompt},
					{Role: "user", Content: userPrompt},
				},
				nil,
				nil,
			)
			if cfErr != nil {
				return "", cfErr
			}
			return strings.TrimSpace(res.FullText), nil
		}

		res, gErr := s.aiRouter.Gemini.StreamInteraction(
			ctx,
			gemini.InteractionStreamRequest{
				Model:             s.aiRouter.ModelFor(ai.ProviderGemini, "coach"),
				SystemInstruction: systemPrompt,
				Input:             []gemini.StepInput{gemini.NewTextStep("user_input", userPrompt)},
			},
			nil,
		)
		if gErr != nil {
			return "", gErr
		}
		return strings.TrimSpace(res.FullText), nil
	}

	texts := make([]string, len(providers))
	errs := make([]error, len(providers))

	if aiMode == ai.ModeFallback && len(providers) > 1 {
		txt, callErr := generateOne(providers[0])
		if callErr == nil && txt != "" {
			texts[0] = txt
		} else {
			errs[0] = callErr
			txt2, callErr2 := generateOne(providers[1])
			texts[1] = txt2
			errs[1] = callErr2
		}
	} else if len(providers) > 1 {
		var wg sync.WaitGroup
		for i, p := range providers {
			wg.Add(1)
			go func(idx int, prov string) {
				defer wg.Done()
				texts[idx], errs[idx] = generateOne(prov)
			}(i, p)
		}
		wg.Wait()
	} else {
		texts[0], errs[0] = generateOne(providers[0])
	}

	type providerReply struct {
		provider string
		text     string
	}
	var replies []providerReply
	var providerErrs []string

	for i, prov := range providers {
		if errs[i] != nil {
			providerErrs = append(providerErrs, fmt.Sprintf("%s: %v", ai.ProviderLabel(prov), errs[i]))
			continue
		}
		if strings.TrimSpace(texts[i]) != "" {
			replies = append(replies, providerReply{
				provider: prov,
				text:     strings.TrimSpace(texts[i]),
			})
		}
	}

	if len(replies) == 0 {
		if len(providerErrs) > 0 {
			return nil, fmt.Errorf("%s", strings.Join(providerErrs, " | "))
		}
		return nil, fmt.Errorf("cap proveïdor d'IA ha generat el resum matinal")
	}

	sessionTitle := fmt.Sprintf("Resum matinal · %02d/%02d", localNow.Day(), int(localNow.Month()))
	session, err := s.repo.CreateSession(ctx, userID, sessionTitle)
	if err != nil {
		return nil, err
	}

	savedMsgs := make([]*ChatMessage, 0, len(replies))
	for _, rep := range replies {
		msg, insErr := s.repo.InsertMessage(ctx, session.ID, userID, "assistant", rep.provider, rep.text, nil)
		if insErr != nil {
			return nil, insErr
		}
		savedMsgs = append(savedMsgs, msg)
	}
	_ = s.repo.TouchSession(ctx, userID, session.ID)

	return &MorningBriefingResult{
		Session:   session,
		Messages:  savedMsgs,
		SyncNotes: syncNotes,
		Errors:    providerErrs,
	}, nil
}
