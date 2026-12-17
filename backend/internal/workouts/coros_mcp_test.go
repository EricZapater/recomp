package workouts

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"
)

func newMockHTTPClient(handler http.Handler) *http.Client {
	return &http.Client{
		Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
			rec := httptest.NewRecorder()
			handler.ServeHTTP(rec, r)
			return rec.Result(), nil
		}),
	}
}

func TestCorosOAuthDiscoveryDCRAndTokenExchange(t *testing.T) {
	const srvURL = "https://coros.mock.local"
	mux := http.NewServeMux()
	mux.HandleFunc("/.well-known/oauth-protected-resource", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"resource":              srvURL,
			"authorization_servers": []string{srvURL},
			"scopes_supported":      []string{"openid", "mcp.tools", "offline_access"},
		})
	})
	mux.HandleFunc("/.well-known/oauth-authorization-server", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"authorization_endpoint": srvURL + "/oauth2/authorize",
			"token_endpoint":         srvURL + "/oauth2/token",
			"registration_endpoint":  srvURL + "/connect/register",
			"scopes_supported":       []string{"openid", "mcp.tools", "offline_access"},
		})
	})
	mux.HandleFunc("/connect/register", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			t.Fatalf("expected POST to register, got %s", r.Method)
		}
		var body map[string]any
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Fatalf("invalid DCR body: %v", err)
		}
		if body["token_endpoint_auth_method"] != "none" {
			t.Fatalf("expected auth_method none, got %v", body["token_endpoint_auth_method"])
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		_ = json.NewEncoder(w).Encode(map[string]any{
			"client_id": "coros-dyn-client-123",
		})
	})
	mux.HandleFunc("/oauth2/token", func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		grant := r.Form.Get("grant_type")
		w.Header().Set("Content-Type", "application/json")
		switch grant {
		case "authorization_code":
			if r.Form.Get("code") != "auth-code-xyz" || r.Form.Get("code_verifier") == "" {
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]any{
				"access_token":  "acc-1",
				"refresh_token": "ref-1",
				"expires_in":    3600,
			})
		case "refresh_token":
			if r.Form.Get("refresh_token") != "ref-1" {
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]any{
				"access_token":  "acc-2",
				"refresh_token": "ref-2",
				"expires_in":    7200,
			})
		default:
			w.WriteHeader(http.StatusBadRequest)
		}
	})

	client := NewCorosMCPClient(srvURL + "/mcp")
	client.httpClient = newMockHTTPClient(mux)
	ctx := context.Background()

	meta, err := client.DiscoverOAuth(ctx, srvURL+"/mcp")
	if err != nil {
		t.Fatalf("DiscoverOAuth failed: %v", err)
	}
	if meta.TokenEndpoint != srvURL+"/oauth2/token" || meta.RegistrationEndpoint != srvURL+"/connect/register" {
		t.Fatalf("unexpected OAuth metadata: %+v", meta)
	}

	cid, csec, err := client.RegisterDynamicClient(ctx, meta.RegistrationEndpoint, "https://recomp.ericzapater.cat/api/integrations/coros/callback")
	if err != nil {
		t.Fatalf("RegisterDynamicClient failed: %v", err)
	}
	if cid != "coros-dyn-client-123" || csec != "" {
		t.Fatalf("unexpected client registration result: id=%q sec=%q", cid, csec)
	}

	tok1, err := client.postTokenForm(ctx, meta.TokenEndpoint, url.Values{
		"grant_type":    {"authorization_code"},
		"code":          {"auth-code-xyz"},
		"client_id":     {cid},
		"code_verifier": {"sample-pkce-verifier"},
		"redirect_uri":  {"https://recomp.ericzapater.cat/api/integrations/coros/callback"},
	})
	if err != nil {
		t.Fatalf("code exchange failed: %v", err)
	}
	if tok1.AccessToken != "acc-1" || tok1.RefreshToken != "ref-1" {
		t.Fatalf("unexpected token response: %+v", tok1)
	}

	tok2, err := client.postTokenForm(ctx, meta.TokenEndpoint, url.Values{
		"grant_type":    {"refresh_token"},
		"refresh_token": {tok1.RefreshToken},
		"client_id":     {cid},
	})
	if err != nil {
		t.Fatalf("refresh token failed: %v", err)
	}
	if tok2.AccessToken != "acc-2" || tok2.RefreshToken != "ref-2" {
		t.Fatalf("unexpected refreshed token: %+v", tok2)
	}
}

func TestCorosMCPStreamableHTTPJSONAndSSE(t *testing.T) {
	const mcpEndpoint = "https://coros.mock.local/mcp"
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer test-token" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		var req mcpRPCRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		switch req.Method {
		case "initialize":
			w.Header().Set("Content-Type", "application/json")
			w.Header().Set("Mcp-Session-Id", "sess-abc")
			_ = json.NewEncoder(w).Encode(map[string]any{
				"jsonrpc": "2.0",
				"id":      req.ID,
				"result": map[string]any{
					"protocolVersion": "2025-03-26",
				},
			})
		case "notifications/initialized":
			w.WriteHeader(http.StatusAccepted)
		case "tools/call":
			if r.Header.Get("Mcp-Session-Id") != "sess-abc" {
				t.Fatalf("expected Mcp-Session-Id sess-abc, got %q", r.Header.Get("Mcp-Session-Id"))
			}
			// Reply using SSE stream
			w.Header().Set("Content-Type", "text/event-stream")
			payload, _ := json.Marshal(map[string]any{
				"jsonrpc": "2.0",
				"id":      req.ID,
				"result": map[string]any{
					"content": []map[string]any{
						{"type": "text", "text": "2026-12-16\nSteps: 9850\nCalories: 410 kcal\nResting Heart Rate: 54 bpm"},
					},
				},
			})
			_, _ = w.Write([]byte("event: message\ndata: " + string(payload) + "\n\n"))
		}
	})

	client := NewCorosMCPClient(mcpEndpoint)
	client.httpClient = newMockHTTPClient(handler)
	sess, err := client.OpenSession(context.Background(), mcpEndpoint, "test-token")
	if err != nil {
		t.Fatalf("OpenSession failed: %v", err)
	}
	out, err := sess.CallTool(context.Background(), "queryDailyHealthData", map[string]any{"days": 1})
	if err != nil {
		t.Fatalf("CallTool failed: %v", err)
	}
	if !strings.Contains(out, "9850") {
		t.Fatalf("unexpected tool output: %q", out)
	}
}

func TestParseCorosDailyHealthSleepAndSportRecords(t *testing.T) {
	healthText := `
Daily Health Data (2026-12-15 to 2026-12-16)
2026-12-15
Steps: 8420 | Calories: 390 kcal
Resting Heart Rate: 55 bpm

2026-12-16
Steps: 10210 | Active Calories: 480 kcal
Resting HR: 53 bpm
`
	days := ParseCorosDailyHealth(healthText)
	if len(days) != 2 {
		t.Fatalf("expected 2 daily entries, got %d (%+v)", len(days), days)
	}
	if days[0].ActivityDate != "2026-12-15" || days[0].Steps != 8420 || days[0].ActiveKcal != 390 || days[0].RestingHR == nil || *days[0].RestingHR != 55 {
		t.Fatalf("unexpected day[0]: %+v", days[0])
	}
	if days[1].ActivityDate != "2026-12-16" || days[1].Steps != 10210 || days[1].ActiveKcal != 480 || days[1].RestingHR == nil || *days[1].RestingHR != 53 {
		t.Fatalf("unexpected day[1]: %+v", days[1])
	}

	sleepText := `
Sleep Overview

2026-12-16
Sleep Score: 88
Daily Sleep: 7h 45min (incl. naps)
Main Sleep (asleep): 7h 45min
`
	sleeps := ParseCorosSleepOverview(sleepText)
	if len(sleeps) != 1 || sleeps[0].SleepMinutes == nil || *sleeps[0].SleepMinutes != 465 {
		t.Fatalf("expected 465 sleep minutes on 2026-12-16, got %+v", sleeps)
	}

	sportText := `
Sport Records — 2026-12-15 to 2026-12-16 (2 records)

1. Strength Training — 2026-12-15
   labelId: lbl_str_1 | sportType: 600 | startTimestamp: 1797336000
   Duration: 0:52:10

2. Outdoor Run — 2026-12-16
   labelId: lbl_run_2 | sportType: 100 | startTimestamp: 1797411600
   Duration: 0:41:00 | Distance: 8.10 km
`
	records := ParseCorosSportRecords(sportText, time.UTC)
	if len(records) != 2 {
		t.Fatalf("expected 2 sport records, got %d", len(records))
	}
	if records[0].LabelID != "lbl_str_1" || records[0].ActivityType != "strength_training" || records[0].DurationMinutes != 52 {
		t.Fatalf("unexpected record[0]: %+v", records[0])
	}
	if !IsWearableStrengthType(records[0].ActivityType) {
		t.Fatalf("expected record[0] to be recognized as strength for Hevy fusion")
	}

	ParseCorosActivitySummary(&records[0], "Average Heart Rate: 128 bpm\nCalories: 315 kcal")
	if records[0].AvgHR == nil || *records[0].AvgHR != 128 || records[0].CaloriesBurned == nil || *records[0].CaloriesBurned != 315 {
		t.Fatalf("expected summary enrichment, got %+v", records[0])
	}
}
