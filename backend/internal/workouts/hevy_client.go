package workouts

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"
)

const hevyDefaultBaseURL = "https://api.hevyapp.com/v1"

// HevyWorkout represents one workout returned by the Hevy REST API.
type HevyWorkout struct {
	ID          string          `json:"id"`
	Title       string          `json:"title"`
	RoutineID   *string         `json:"routine_id"`
	Description string          `json:"description"`
	StartTime   time.Time       `json:"start_time"`
	EndTime     time.Time       `json:"end_time"`
	Exercises   []HevyExercise  `json:"exercises"`
	RawJSON     json.RawMessage `json:"-"`
}

type hevyWorkoutsPage struct {
	Page      int               `json:"page"`
	PageCount int               `json:"page_count"`
	Workouts  []json.RawMessage `json:"workouts"`
}

// HevyClient consumes Hevy REST API v1.
type HevyClient struct {
	baseURL    string
	httpClient *http.Client
}

// NewHevyClient creates a HevyClient.
func NewHevyClient() *HevyClient {
	return &HevyClient{
		baseURL:    hevyDefaultBaseURL,
		httpClient: &http.Client{Timeout: 30 * time.Second},
	}
}

// FetchWorkoutsSince fetches paginated Hevy workouts starting on or after cutoff.
func (c *HevyClient) FetchWorkoutsSince(ctx context.Context, apiKey string, cutoff time.Time) ([]HevyWorkout, error) {
	var result []HevyWorkout
	page := 1

	for {
		url := fmt.Sprintf("%s/workouts?page=%d&pageSize=10", c.baseURL, page)
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
		if err != nil {
			return nil, err
		}
		req.Header.Set("api-key", apiKey)
		req.Header.Set("Accept", "application/json")

		resp, err := c.httpClient.Do(req)
		if err != nil {
			return nil, fmt.Errorf("error connectant amb Hevy API: %w", err)
		}

		body, readErr := io.ReadAll(resp.Body)
		resp.Body.Close()
		if readErr != nil {
			return nil, readErr
		}
		if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden {
			return nil, fmt.Errorf("clau API de Hevy rebutjada (HTTP %d)", resp.StatusCode)
		}
		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			return nil, fmt.Errorf("error de Hevy API (HTTP %d): %s", resp.StatusCode, string(body))
		}

		var parsed hevyWorkoutsPage
		if err := json.Unmarshal(body, &parsed); err != nil {
			return nil, fmt.Errorf("error parsejant resposta Hevy: %w", err)
		}

		reachedCutoff := false
		for _, raw := range parsed.Workouts {
			var w HevyWorkout
			if err := json.Unmarshal(raw, &w); err != nil {
				continue
			}
			w.RawJSON = raw
			if !cutoff.IsZero() && w.StartTime.Before(cutoff) {
				reachedCutoff = true
				continue
			}
			result = append(result, w)
		}

		if reachedCutoff || parsed.Page >= parsed.PageCount || len(parsed.Workouts) == 0 || page >= 50 {
			break
		}
		page++
	}

	return result, nil
}

// HevyRepRange represents a target rep range on a Hevy routine set.
type HevyRepRange struct {
	Start *int `json:"start"`
	End   *int `json:"end"`
}

// HevyRoutineSet represents one set inside a Hevy routine exercise.
type HevyRoutineSet struct {
	Index    int           `json:"index"`
	Type     string        `json:"type"`
	Reps     *int          `json:"reps"`
	RepRange *HevyRepRange `json:"rep_range"`
}

// HevyRoutineExercise represents an exercise template in a Hevy routine.
type HevyRoutineExercise struct {
	Index       int              `json:"index"`
	Title       string           `json:"title"`
	Notes       string           `json:"notes"`
	RestSeconds int              `json:"rest_seconds"`
	Sets        []HevyRoutineSet `json:"sets"`
}

// HevyRoutineFolder represents a routine folder fetched from Hevy REST API /v1/routine_folders.
type HevyRoutineFolder struct {
	ID        int    `json:"id"`
	Index     int    `json:"index"`
	Title     string `json:"title"`
	UpdatedAt string `json:"updated_at"`
}

type hevyRoutineFoldersPage struct {
	Page           int                 `json:"page"`
	PageCount      int                 `json:"page_count"`
	RoutineFolders []HevyRoutineFolder `json:"routine_folders"`
}

// HevyRoutine represents one routine fetched from Hevy REST API /v1/routines.
type HevyRoutine struct {
	ID        string                `json:"id"`
	Title     string                `json:"title"`
	FolderID  *int                  `json:"folder_id"`
	Exercises []HevyRoutineExercise `json:"exercises"`
	UpdatedAt string                `json:"updated_at"`
}

// HevyRoutineSummary is a UI-ready workout plan template converted from a Hevy routine.
type HevyRoutineSummary struct {
	ID              string                `json:"id"`
	Title           string                `json:"title"`
	FolderID        *int                  `json:"folder_id,omitempty"`
	DurationMinutes int                   `json:"duration_minutes"`
	Exercises       []WorkoutPlanExercise `json:"exercises"`
}

type hevyRoutinesPage struct {
	Page      int           `json:"page"`
	PageCount int           `json:"page_count"`
	Routines  []HevyRoutine `json:"routines"`
}

// FetchRoutineFolders fetches the user's Hevy routine folders via GET /v1/routine_folders.
func (c *HevyClient) FetchRoutineFolders(ctx context.Context, apiKey string) ([]HevyRoutineFolder, error) {
	var result []HevyRoutineFolder
	page := 1

	for {
		url := fmt.Sprintf("%s/routine_folders?page=%d&pageSize=10", c.baseURL, page)
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
		if err != nil {
			return nil, err
		}
		req.Header.Set("api-key", apiKey)
		req.Header.Set("Accept", "application/json")

		resp, err := c.httpClient.Do(req)
		if err != nil {
			return nil, fmt.Errorf("error connectant amb Hevy API: %w", err)
		}

		body, readErr := io.ReadAll(resp.Body)
		resp.Body.Close()
		if readErr != nil {
			return nil, readErr
		}
		if resp.StatusCode == http.StatusNotFound {
			return []HevyRoutineFolder{}, nil
		}
		if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden {
			return nil, fmt.Errorf("clau API de Hevy rebutjada (HTTP %d)", resp.StatusCode)
		}
		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			return nil, fmt.Errorf("error de Hevy API (HTTP %d): %s", resp.StatusCode, string(body))
		}

		var parsed hevyRoutineFoldersPage
		if err := json.Unmarshal(body, &parsed); err != nil {
			return nil, fmt.Errorf("error parsejant carpetes d'Hevy: %w", err)
		}

		result = append(result, parsed.RoutineFolders...)

		if parsed.Page >= parsed.PageCount || len(parsed.RoutineFolders) == 0 || page >= 10 {
			break
		}
		page++
	}

	return result, nil
}

// FetchRoutines fetches the user's saved Hevy routines via GET /v1/routines.
func (c *HevyClient) FetchRoutines(ctx context.Context, apiKey string) ([]HevyRoutine, error) {
	var result []HevyRoutine
	page := 1

	for {
		url := fmt.Sprintf("%s/routines?page=%d&pageSize=10", c.baseURL, page)
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
		if err != nil {
			return nil, err
		}
		req.Header.Set("api-key", apiKey)
		req.Header.Set("Accept", "application/json")

		resp, err := c.httpClient.Do(req)
		if err != nil {
			return nil, fmt.Errorf("error connectant amb Hevy API: %w", err)
		}

		body, readErr := io.ReadAll(resp.Body)
		resp.Body.Close()
		if readErr != nil {
			return nil, readErr
		}
		if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden {
			return nil, fmt.Errorf("clau API de Hevy rebutjada (HTTP %d)", resp.StatusCode)
		}
		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			return nil, fmt.Errorf("error de Hevy API (HTTP %d): %s", resp.StatusCode, string(body))
		}

		var parsed hevyRoutinesPage
		if err := json.Unmarshal(body, &parsed); err != nil {
			return nil, fmt.Errorf("error parsejant rutines Hevy: %w", err)
		}

		result = append(result, parsed.Routines...)

		if parsed.Page >= parsed.PageCount || len(parsed.Routines) == 0 || page >= 10 {
			break
		}
		page++
	}

	return result, nil
}

// ConvertHevyRoutineToPlan maps a HevyRoutine into a Recomp WorkoutPlanDay preview.
func ConvertHevyRoutineToPlan(r HevyRoutine) HevyRoutineSummary {
	exercises := make([]WorkoutPlanExercise, 0, len(r.Exercises))
	totalSets := 0

	for _, ex := range r.Exercises {
		normalSets := 0
		var repSet *HevyRoutineSet
		for i := range ex.Sets {
			s := &ex.Sets[i]
			if s.Type == "" || s.Type == "normal" {
				normalSets++
				if repSet == nil {
					repSet = s
				}
			}
		}
		if normalSets == 0 {
			normalSets = len(ex.Sets)
			if len(ex.Sets) > 0 {
				repSet = &ex.Sets[0]
			}
		}
		if normalSets <= 0 {
			normalSets = 3
		}
		totalSets += normalSets

		reps := "8-12"
		if repSet != nil {
			if repSet.RepRange != nil && repSet.RepRange.Start != nil && repSet.RepRange.End != nil {
				reps = fmt.Sprintf("%d-%d", *repSet.RepRange.Start, *repSet.RepRange.End)
			} else if repSet.Reps != nil && *repSet.Reps > 0 {
				reps = fmt.Sprintf("%d", *repSet.Reps)
			}
		}

		rest := ex.RestSeconds
		if rest <= 0 {
			rest = 90
		}

		exercises = append(exercises, WorkoutPlanExercise{
			Name:    ex.Title,
			Sets:    normalSets,
			Reps:    reps,
			RestSec: rest,
		})
	}

	dur := totalSets * 3
	if dur < 30 {
		dur = 30
	}

	return HevyRoutineSummary{
		ID:              r.ID,
		Title:           r.Title,
		FolderID:        r.FolderID,
		DurationMinutes: dur,
		Exercises:       exercises,
	}
}
