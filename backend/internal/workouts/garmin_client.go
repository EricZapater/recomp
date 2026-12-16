package workouts

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

// GarminDailyPayload mirrors one daily_activity entry returned by garmin-worker.
type GarminDailyPayload struct {
	ActivityDate string `json:"activity_date"`
	Steps        int    `json:"steps"`
	ActiveKcal   int    `json:"active_kcal"`
	SleepMinutes *int   `json:"sleep_minutes"`
	RestingHR    *int   `json:"resting_hr"`
}

// GarminActivityPayload mirrors one activity returned by garmin-worker.
type GarminActivityPayload struct {
	ExternalID      string          `json:"external_id"`
	ActivityType    string          `json:"activity_type"`
	Title           string          `json:"title"`
	StartedAt       string          `json:"started_at"`
	DurationMinutes int             `json:"duration_minutes"`
	AvgHR           *int            `json:"avg_hr"`
	CaloriesBurned  *int            `json:"calories_burned"`
	RawPayload      json.RawMessage `json:"raw_payload"`
}

// GarminWorkerResponse mirrors /sync and /mfa/submit responses.
type GarminWorkerResponse struct {
	Status        string                  `json:"status"`
	DailyActivity []GarminDailyPayload    `json:"daily_activity"`
	Activities    []GarminActivityPayload `json:"activities"`
}

// GarminClient calls the internal Python garmin-worker microservice.
type GarminClient struct {
	baseURL    string
	secret     string
	httpClient *http.Client
}

// NewGarminClient creates a GarminClient.
func NewGarminClient(baseURL, secret string) *GarminClient {
	return &GarminClient{
		baseURL:    strings.TrimRight(strings.TrimSpace(baseURL), "/"),
		secret:     secret,
		httpClient: &http.Client{Timeout: 60 * time.Second},
	}
}

func (c *GarminClient) postJSON(ctx context.Context, path string, payload any) (*GarminWorkerResponse, error) {
	if c.baseURL == "" {
		return nil, fmt.Errorf("GARMIN_WORKER_URL no configurat")
	}
	bodyBytes, err := json.Marshal(payload)
	if err != nil {
		return nil, err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+path, bytes.NewReader(bodyBytes))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	if c.secret != "" {
		req.Header.Set("X-Worker-Secret", c.secret)
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("error connectant amb garmin-worker: %w", err)
	}
	defer resp.Body.Close()

	respBytes, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		var errBody struct {
			Detail string `json:"detail"`
		}
		if json.Unmarshal(respBytes, &errBody) == nil && errBody.Detail != "" {
			return nil, fmt.Errorf("%s", errBody.Detail)
		}
		return nil, fmt.Errorf("error de garmin-worker (HTTP %d): %s", resp.StatusCode, string(respBytes))
	}

	var parsed GarminWorkerResponse
	if err := json.Unmarshal(respBytes, &parsed); err != nil {
		return nil, fmt.Errorf("error parsejant resposta garmin-worker: %w", err)
	}
	return &parsed, nil
}

func (c *GarminClient) Sync(ctx context.Context, userID, email, password string, days int) (*GarminWorkerResponse, error) {
	return c.postJSON(ctx, "/sync", map[string]any{
		"user_id":  userID,
		"email":    email,
		"password": password,
		"days":     days,
	})
}

func (c *GarminClient) SubmitMFA(ctx context.Context, userID, mfaCode string) (*GarminWorkerResponse, error) {
	return c.postJSON(ctx, "/mfa/submit", map[string]any{
		"user_id":  userID,
		"mfa_code": mfaCode,
	})
}
