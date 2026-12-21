package nutrition

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"recomp/backend/internal/ai"
	"recomp/backend/internal/config"
	"recomp/backend/internal/gemini"
)

func wrapGeminiJSON(t *testing.T, v any) *http.Response {
	t.Helper()
	raw, err := json.Marshal(v)
	if err != nil {
		t.Fatalf("marshal failed: %v", err)
	}
	envelope, _ := json.Marshal(map[string]any{
		"outputs": []map[string]any{
			{"type": "text", "text": string(raw)},
		},
	})
	return jsonResponse(http.StatusOK, string(envelope))
}

func wrapCFJSON(t *testing.T, v any) *http.Response {
	t.Helper()
	raw, err := json.Marshal(v)
	if err != nil {
		t.Fatalf("marshal failed: %v", err)
	}
	envelope, _ := json.Marshal(map[string]any{
		"choices": []map[string]any{
			{"message": map[string]any{"content": string(raw)}},
		},
	})
	return jsonResponse(http.StatusOK, string(envelope))
}

func loadRepoPromptAndSchema(t *testing.T) (string, string, json.RawMessage) {
	t.Helper()
	assetsDir := filepath.Join("..", "..", "..")
	comp, err := os.ReadFile(filepath.Join(assetsDir, "prompts", "meal_composition.txt"))
	if err != nil {
		t.Fatalf("read meal_composition.txt: %v", err)
	}
	cons, err := os.ReadFile(filepath.Join(assetsDir, "prompts", "meal_consensus.txt"))
	if err != nil {
		t.Fatalf("read meal_consensus.txt: %v", err)
	}
	schema, err := os.ReadFile(filepath.Join(assetsDir, "schemas", "meal_composition_schema.json"))
	if err != nil {
		t.Fatalf("read meal_composition_schema.json: %v", err)
	}
	return string(comp), string(cons), json.RawMessage(schema)
}

func newMockUSDAForChickenRice() *USDAClient {
	return NewUSDAClientWithHTTPClient("usda-key", "https://usda.test/fdc/v1", &http.Client{
		Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
			var req usdaSearchRequest
			_ = json.NewDecoder(r.Body).Decode(&req)
			q := strings.ToLower(req.Query)
			switch {
			case strings.Contains(q, "chicken"):
				return jsonResponse(http.StatusOK, `{
					"foods": [{
						"fdcId": 1001,
						"description": "Chicken, breast, meat only, cooked, grilled",
						"dataType": "Foundation",
						"foodNutrients": [
							{"nutrientId": 2048, "unitName": "KCAL", "value": 165},
							{"nutrientId": 1003, "unitName": "G", "value": 31},
							{"nutrientId": 1005, "unitName": "G", "value": 0},
							{"nutrientId": 1004, "unitName": "G", "value": 3.6}
						]
					}]
				}`), nil
			case strings.Contains(q, "rice"):
				return jsonResponse(http.StatusOK, `{
					"foods": [{
						"fdcId": 1002,
						"description": "Rice, white, cooked",
						"dataType": "SR Legacy",
						"foodNutrients": [
							{"nutrientId": 1008, "unitName": "KCAL", "value": 130},
							{"nutrientId": 1003, "unitName": "G", "value": 2.7},
							{"nutrientId": 1005, "unitName": "G", "value": 28.2},
							{"nutrientId": 1004, "unitName": "G", "value": 0.3}
						]
					}]
				}`), nil
			default:
				return jsonResponse(http.StatusOK, `{"foods":[]}`), nil
			}
		}),
	})
}

func TestConsensusConvergesInRound2AndValidatesUSDA(t *testing.T) {
	var gCalls, cfCalls int32

	gClient := gemini.NewClientWithHTTPClient("g-key", "https://gemini.test", &http.Client{
		Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
			n := atomic.AddInt32(&gCalls, 1)
			if n == 1 {
				// Round 1: disagrees significantly on rice grams
				return wrapGeminiJSON(t, MealCompositionProposal{
					MealSummary: "Pollastre amb arròs",
					Items: []MealCompositionItem{
						{Name: "Pit de pollastre", USDAQuery: "chicken breast cooked grilled", EstimatedGrams: 200, Kcal: 330, ProteinG: 62, CarbsG: 0, FatG: 7},
						{Name: "Arròs blanc", USDAQuery: "white rice cooked", EstimatedGrams: 150, Kcal: 195, ProteinG: 4, CarbsG: 42, FatG: 0.5},
					},
					Confidence: "medium",
					Agreed:     false,
				}), nil
			}
			// Round 2: converges at 200g chicken, 180g rice
			return wrapGeminiJSON(t, MealCompositionProposal{
				MealSummary: "Pollastre a la planxa amb arròs blanc",
				Items: []MealCompositionItem{
					{Name: "Pit de pollastre", USDAQuery: "chicken breast cooked grilled", EstimatedGrams: 200, Kcal: 330, ProteinG: 62, CarbsG: 0, FatG: 7},
					{Name: "Arròs blanc cuit", USDAQuery: "white rice cooked", EstimatedGrams: 180, Kcal: 234, ProteinG: 5, CarbsG: 50, FatG: 0.5},
				},
				Confidence:       "high",
				Agreed:           true,
				ConsensusComment: "Ajusto l'arròs a 180g; d'acord amb la composició.",
			}), nil
		}),
	})

	cfClient := ai.NewCloudflareClientWithHTTPClient("acc-1", "cf-key", "https://cf.test/accounts", &http.Client{
		Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
			n := atomic.AddInt32(&cfCalls, 1)
			if n == 1 {
				return wrapCFJSON(t, MealCompositionProposal{
					MealSummary: "Pollastre i arròs",
					Items: []MealCompositionItem{
						{Name: "Pollastre", USDAQuery: "chicken breast cooked grilled", EstimatedGrams: 200, Kcal: 330, ProteinG: 62, CarbsG: 0, FatG: 7},
						{Name: "Arròs", USDAQuery: "white rice cooked", EstimatedGrams: 210, Kcal: 273, ProteinG: 5.5, CarbsG: 59, FatG: 0.6},
					},
					Confidence: "medium",
					Agreed:     false,
				}), nil
			}
			return wrapCFJSON(t, MealCompositionProposal{
				MealSummary: "Pollastre amb arròs blanc",
				Items: []MealCompositionItem{
					{Name: "Pit de pollastre", USDAQuery: "chicken breast cooked grilled", EstimatedGrams: 200, Kcal: 330, ProteinG: 62, CarbsG: 0, FatG: 7},
					{Name: "Arròs blanc cuit", USDAQuery: "white rice cooked", EstimatedGrams: 180, Kcal: 234, ProteinG: 5, CarbsG: 50, FatG: 0.5},
				},
				Confidence:       "high",
				Agreed:           true,
				ConsensusComment: "Convergim en 200g de pollastre i 180g d'arròs.",
			}), nil
		}),
	})

	router := ai.NewRouter(gClient, cfClient, &config.Config{
		GeminiMealModel:     "gemini-3.5-flash-lite",
		CloudflareMealModel: "@cf/meta/llama-4-scout-17b-16e-instruct",
	})
	svc := NewService(nil, nil)
	svc.ConfigureAI(router, filepath.Join("..", "..", ".."))
	usda := newMockUSDAForChickenRice()
	svc.ConfigureUSDA(usda)

	compPrompt, consPrompt, schema := loadRepoPromptAndSchema(t)
	agreed, summary, err := svc.runMealConsensus(
		context.Background(),
		ai.ModeDual,
		[]gemini.Part{gemini.NewTextPart("pollastre amb arròs")},
		compPrompt,
		consPrompt,
		schema,
	)
	if err != nil {
		t.Fatalf("runMealConsensus failed: %v", err)
	}
	if summary.Iterations != 2 || !summary.Agreed || len(summary.Rounds) != 2 {
		t.Fatalf("expected convergence at round 2, got %+v", summary)
	}
	if atomic.LoadInt32(&gCalls) != 2 || atomic.LoadInt32(&cfCalls) != 2 {
		t.Fatalf("expected 2 calls per provider, got g=%d cf=%d", gCalls, cfCalls)
	}

	items, totals, usdaSummary := usda.ValidateItems(context.Background(), agreed.Items)
	if usdaSummary.ValidatedItems != 2 || usdaSummary.FallbackItems != 0 {
		t.Fatalf("expected 2 USDA validated items, got %+v", usdaSummary)
	}
	// Chicken 200g: 330 kcal, 62P, 0C, 7.2F; Rice 180g: 234 kcal, 4.9P, 50.8C, 0.5F
	if totals.Kcal != 564 || totals.ProteinG != 66.9 || totals.CarbsG != 50.8 || totals.FatG != 7.7 {
		t.Fatalf("unexpected deterministic totals: %+v (items=%+v)", totals, items)
	}
}

func TestConsensusCapsAtThreeIterations(t *testing.T) {
	var gCalls, cfCalls int32

	gClient := gemini.NewClientWithHTTPClient("g-key", "https://gemini.test", &http.Client{
		Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
			atomic.AddInt32(&gCalls, 1)
			return wrapGeminiJSON(t, MealCompositionProposal{
				MealSummary: "Pollastre i arròs",
				Items: []MealCompositionItem{
					{Name: "Pit de pollastre", USDAQuery: "chicken breast cooked grilled", EstimatedGrams: 180, Kcal: 297, ProteinG: 55.8, CarbsG: 0, FatG: 6.5},
				},
				Confidence:       "low",
				Agreed:           false,
				ConsensusComment: "Mantinc 180g.",
			}), nil
		}),
	})

	cfClient := ai.NewCloudflareClientWithHTTPClient("acc-1", "cf-key", "https://cf.test/accounts", &http.Client{
		Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
			atomic.AddInt32(&cfCalls, 1)
			return wrapCFJSON(t, MealCompositionProposal{
				MealSummary: "Pollastre i arròs",
				Items: []MealCompositionItem{
					{Name: "Pit de pollastre", USDAQuery: "chicken breast cooked grilled", EstimatedGrams: 260, Kcal: 429, ProteinG: 80.6, CarbsG: 0, FatG: 9.4},
				},
				Confidence:       "low",
				Agreed:           false,
				ConsensusComment: "Mantinc 260g.",
			}), nil
		}),
	})

	router := ai.NewRouter(gClient, cfClient, &config.Config{
		GeminiMealModel:     "gemini-3.5-flash-lite",
		CloudflareMealModel: "@cf/meta/llama-4-scout-17b-16e-instruct",
	})
	svc := NewService(nil, nil)
	svc.ConfigureAI(router, filepath.Join("..", "..", ".."))
	usda := newMockUSDAForChickenRice()
	svc.ConfigureUSDA(usda)

	compPrompt, consPrompt, schema := loadRepoPromptAndSchema(t)
	agreed, summary, err := svc.runMealConsensus(
		context.Background(),
		ai.ModeDual,
		[]gemini.Part{gemini.NewTextPart("pollastre")},
		compPrompt,
		consPrompt,
		schema,
	)
	if err != nil {
		t.Fatalf("runMealConsensus failed: %v", err)
	}
	if summary.Iterations != 3 || summary.MaxIterations != 3 || summary.Agreed {
		t.Fatalf("expected max 3 rounds without full agreement, got %+v", summary)
	}
	if atomic.LoadInt32(&gCalls) != 3 || atomic.LoadInt32(&cfCalls) != 3 {
		t.Fatalf("expected strictly 3 calls per provider, got g=%d cf=%d", gCalls, cfCalls)
	}
	if len(agreed.Items) != 1 || agreed.Items[0].EstimatedGrams != 220 {
		t.Fatalf("expected reconciled average 220g, got %+v", agreed.Items)
	}

	_, totals, usdaSummary := usda.ValidateItems(context.Background(), agreed.Items)
	if usdaSummary.ValidatedItems != 1 || totals.Kcal != 363 {
		t.Fatalf("expected USDA validated 220g chicken = 363 kcal, got totals=%+v usda=%+v", totals, usdaSummary)
	}
}

func TestSingleProviderSkipsDebateAndMixesUSDAFallback(t *testing.T) {
	var gCalls int32
	gClient := gemini.NewClientWithHTTPClient("g-key", "https://gemini.test", &http.Client{
		Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
			atomic.AddInt32(&gCalls, 1)
			return wrapGeminiJSON(t, MealCompositionProposal{
				MealSummary: "Pollastre amb salsa secreta",
				Items: []MealCompositionItem{
					{Name: "Pit de pollastre", USDAQuery: "chicken breast cooked grilled", EstimatedGrams: 100, Kcal: 150, ProteinG: 29, CarbsG: 0, FatG: 3},
					{Name: "Salsa casolana especial", USDAQuery: "mystery local sauce xyz", EstimatedGrams: 30, Kcal: 75, ProteinG: 1, CarbsG: 5, FatG: 5.5},
				},
				Confidence: "medium",
				Agreed:     false,
			}), nil
		}),
	})

	router := ai.NewRouter(gClient, nil, &config.Config{
		GeminiMealModel: "gemini-3.5-flash-lite",
	})
	svc := NewService(nil, nil)
	svc.ConfigureAI(router, filepath.Join("..", "..", ".."))
	usda := newMockUSDAForChickenRice()
	svc.ConfigureUSDA(usda)

	compPrompt, consPrompt, schema := loadRepoPromptAndSchema(t)
	agreed, summary, err := svc.runMealConsensus(
		context.Background(),
		ai.ModeGemini,
		[]gemini.Part{gemini.NewTextPart("pollastre amb salsa")},
		compPrompt,
		consPrompt,
		schema,
	)
	if err != nil {
		t.Fatalf("runMealConsensus failed: %v", err)
	}
	if summary.Iterations != 1 || !summary.Agreed || len(summary.Providers) != 1 || summary.Providers[0] != ai.ProviderGemini {
		t.Fatalf("unexpected single-provider summary: %+v", summary)
	}
	if atomic.LoadInt32(&gCalls) != 1 {
		t.Fatalf("expected 1 Gemini call, got %d", gCalls)
	}

	items, totals, usdaSummary := usda.ValidateItems(context.Background(), agreed.Items)
	if usdaSummary.ValidatedItems != 1 || usdaSummary.FallbackItems != 1 || usdaSummary.TotalItems != 2 {
		t.Fatalf("expected mixed 1 usda + 1 fallback, got %+v", usdaSummary)
	}
	if items[0].Source != "usda" || items[0].Kcal != 165 {
		t.Fatalf("expected item 0 from USDA (165 kcal), got %+v", items[0])
	}
	if items[1].Source != "ai_fallback" || items[1].Kcal != 75 {
		t.Fatalf("expected item 1 fallback (75 kcal), got %+v", items[1])
	}
	if totals.Kcal != 240 || totals.ProteinG != 32 || totals.CarbsG != 5 || totals.FatG != 9.1 {
		t.Fatalf("unexpected mixed totals: %+v", totals)
	}
}

func TestConsensusRound1FailurePopulatesErrorLogRound(t *testing.T) {
	gClient := gemini.NewClientWithHTTPClient("g-key", "https://gemini.test", &http.Client{
		Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
			return jsonResponse(http.StatusServiceUnavailable, `{"error":{"message":"high demand"}}`), nil
		}),
	})
	router := ai.NewRouter(gClient, nil, &config.Config{
		GeminiMealModel: "gemini-3.5-flash-lite",
	})
	svc := NewService(nil, nil)
	svc.ConfigureAI(router, filepath.Join("..", "..", ".."))
	compPrompt, consPrompt, schema := loadRepoPromptAndSchema(t)

	_, summary, err := svc.runMealConsensus(
		context.Background(),
		ai.ModeGemini,
		[]gemini.Part{gemini.NewTextPart("pollastre")},
		compPrompt,
		consPrompt,
		schema,
	)
	if err == nil {
		t.Fatal("expected error when provider fails all retries/fallbacks")
	}
	if summary.Iterations != 1 || len(summary.Rounds) != 1 || len(summary.Rounds[0].Proposals) != 1 {
		t.Fatalf("expected failed round 1 recorded in summary, got %+v", summary)
	}
	if !strings.Contains(summary.Rounds[0].Proposals[0].Error, "high demand") {
		t.Fatalf("expected provider error captured in proposal, got %+v", summary.Rounds[0].Proposals[0])
	}
}
