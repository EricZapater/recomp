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
