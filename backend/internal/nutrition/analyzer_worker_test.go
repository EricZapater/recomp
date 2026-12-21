package nutrition

import (
	"context"
	"net/http"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"recomp/backend/internal/ai"
	"recomp/backend/internal/config"
	"recomp/backend/internal/gemini"
)

type fakeConsensusLogRecorder struct {
	entries []ai.ConsensusLogEntry
	nextID  int64
}

func (f *fakeConsensusLogRecorder) Record(_ context.Context, entry ai.ConsensusLogEntry) (int64, error) {
	f.nextID++
	f.entries = append(f.entries, entry)
	return f.nextID, nil
}

func TestNextAnalysisRetryBackoff(t *testing.T) {
	cases := []struct {
		attempt int
		want    time.Duration
	}{
		{0, 30 * time.Second},
		{1, 30 * time.Second},
		{2, 1 * time.Minute},
		{3, 2 * time.Minute},
		{4, 4 * time.Minute},
		{5, 5 * time.Minute},
		{8, 5 * time.Minute},
	}
	for _, tc := range cases {
		if got := nextAnalysisRetryBackoff(tc.attempt); got != tc.want {
			t.Errorf("nextAnalysisRetryBackoff(%d) = %s, want %s", tc.attempt, got, tc.want)
		}
	}
}

func TestMealAnalysisStatusConstants(t *testing.T) {
	seen := map[string]bool{}
	for _, status := range []string{
		MealAnalysisPending,
		MealAnalysisProcessing,
		MealAnalysisCompleted,
		MealAnalysisFailed,
	} {
		if strings.TrimSpace(status) == "" {
			t.Fatal("status constant must not be empty")
		}
		if seen[status] {
			t.Fatalf("duplicate status constant: %q", status)
		}
		seen[status] = true
	}
	if PendingPhotoPlaceholder == "" {
		t.Fatal("PendingPhotoPlaceholder must not be empty")
	}
}

func TestRunMealAnalysisPipelineSuccessAndFailure(t *testing.T) {
	assetsDir := filepath.Join("..", "..", "..")

	// Success case
	gOK := gemini.NewClientWithHTTPClient("g-key", "https://gemini.test/v1beta", &http.Client{
		Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
			return wrapGeminiJSON(t, MealCompositionProposal{
				MealSummary: "Pollastre amb arròs",
				Items: []MealCompositionItem{
					{Name: "Pit de pollastre", USDAQuery: "chicken breast cooked", EstimatedGrams: 150, Kcal: 240, ProteinG: 45, CarbsG: 0, FatG: 5},
					{Name: "Arròs blanc", USDAQuery: "white rice cooked", EstimatedGrams: 150, Kcal: 195, ProteinG: 4, CarbsG: 42, FatG: 0.4},
				},
				Confidence:       "high",
				Agreed:           true,
				ConsensusComment: "OK",
			}), nil
		}),
	})
	cfOK := ai.NewCloudflareClientWithHTTPClient("acc", "cf-tok", "https://cf.test/client/v4", &http.Client{
		Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
			return wrapCFJSON(t, MealCompositionProposal{
				MealSummary: "Pollastre amb arròs",
				Items: []MealCompositionItem{
					{Name: "Pit de pollastre", USDAQuery: "chicken breast cooked", EstimatedGrams: 150, Kcal: 245, ProteinG: 46, CarbsG: 0, FatG: 5},
					{Name: "Arròs blanc", USDAQuery: "white rice cooked", EstimatedGrams: 150, Kcal: 195, ProteinG: 4, CarbsG: 42, FatG: 0.5},
				},
				Confidence:       "high",
				Agreed:           true,
				ConsensusComment: "OK",
			}), nil
		}),
	})
	routerOK := ai.NewRouter(gOK, cfOK, &config.Config{
		GeminiMealModel:     "gemini-3.1-flash-lite",
		CloudflareMealModel: "@cf/meta/llama-4-scout-17b-16e-instruct",
	})

	recOK := &fakeConsensusLogRecorder{nextID: 10}
	svcOK := &Service{
		repo:          NewRepository(nil),
		aiRouter:      routerOK,
		usdaClient:    newMockUSDAForChickenRice(),
		consensusLogs: recOK,
		assetsDir:     assetsDir,
	}

	res, logID, err := svcOK.runMealAnalysisPipeline(context.Background(), "user-1", "Pollastre amb arròs", "lunch", nil, nil, nil)
	if err != nil {
		t.Fatalf("expected pipeline success, got err: %v", err)
	}
	if res == nil || res.Analysis.Totals.Kcal <= 0 {
		t.Fatalf("expected positive kcal totals, got res=%+v", res)
	}
	if logID == nil || *logID != 11 {
		t.Fatalf("expected logID=11, got %v", logID)
	}
	if len(recOK.entries) != 1 || !recOK.entries[0].Agreed {
		t.Fatalf("expected 1 agreed consensus log entry, got %+v", recOK.entries)
	}

	// Failure case: both providers fail -> returns error AND recorded failed logID.
	gFail := gemini.NewClientWithHTTPClient("g-key", "https://gemini.test/v1beta", &http.Client{
		Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
			return jsonResponse(http.StatusUnauthorized, `{"error":{"message":"invalid key"}}`), nil
		}),
	})
	cfFail := ai.NewCloudflareClientWithHTTPClient("acc", "cf-tok", "https://cf.test/client/v4", &http.Client{
		Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
			return jsonResponse(http.StatusUnauthorized, `{"errors":[{"message":"bad token"}]}`), nil
		}),
	})
	routerFail := ai.NewRouter(gFail, cfFail, &config.Config{
		GeminiMealModel:     "gemini-3.1-flash-lite",
		CloudflareMealModel: "@cf/meta/llama-4-scout-17b-16e-instruct",
	})
	recFail := &fakeConsensusLogRecorder{nextID: 20}
	svcFail := &Service{
		repo:          NewRepository(nil),
		aiRouter:      routerFail,
		usdaClient:    newMockUSDAForChickenRice(),
		consensusLogs: recFail,
		assetsDir:     assetsDir,
	}

	resFail, failLogID, errFail := svcFail.runMealAnalysisPipeline(context.Background(), "user-1", "Cafè amb proteïna", "breakfast", nil, nil, nil)
	if errFail == nil {
		t.Fatal("expected pipeline failure, got nil")
	}
	if resFail != nil {
		t.Fatalf("expected nil response on failure, got %+v", resFail)
	}
	if failLogID == nil || *failLogID != 21 {
		t.Fatalf("expected failed logID=21, got %v", failLogID)
	}
	if len(recFail.entries) != 1 || recFail.entries[0].Agreed {
		t.Fatalf("expected 1 failed consensus log entry, got %+v", recFail.entries)
	}
}
