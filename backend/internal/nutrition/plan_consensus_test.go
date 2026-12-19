package nutrition

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"recomp/backend/internal/ai"
	"recomp/backend/internal/config"
	"recomp/backend/internal/gemini"
)

type mockLogRecorder struct {
	entries []ai.ConsensusLogEntry
}

func (m *mockLogRecorder) Record(_ context.Context, entry ai.ConsensusLogEntry) (int64, error) {
	m.entries = append(m.entries, entry)
	return int64(len(m.entries)), nil
}

func TestPlanConsensusTextDualConvergesRound2(t *testing.T) {
	var gCalls, cfCalls int32

	gClient := gemini.NewClientWithHTTPClient("g-key", "https://gemini.test", &http.Client{
		Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
			if atomic.AddInt32(&gCalls, 1) == 1 {
				return wrapGeminiJSON(t, PlanConsensusProposal{
					KcalTarget:     2000,
					ProteinGTarget: 160,
					CarbsGTarget:   200,
					FatGTarget:     62,
					MealTemplates: []ImportedMealTemplate{
						{MealType: "lunch", Name: "Pollastre i arròs", Description: "200g pollastre, 150g arròs", Kcal: 520, ProteinG: 50, CarbsG: 45, FatG: 12},
					},
					Agreed: false,
				}), nil
			}
			return wrapGeminiJSON(t, PlanConsensusProposal{
				KcalTarget:     2150,
				ProteinGTarget: 170,
				CarbsGTarget:   215,
				FatGTarget:     68,
				MealTemplates: []ImportedMealTemplate{
					{MealType: "lunch", Name: "Pollastre i arròs", Description: "200g pollastre, 150g arròs", Kcal: 520, ProteinG: 50, CarbsG: 45, FatG: 12},
					{MealType: "dinner", Name: "Salmó i verdura", Description: "180g salmó", Kcal: 420, ProteinG: 36, CarbsG: 10, FatG: 26},
				},
				Agreed:           true,
				ConsensusComment: "Afegit el sopar de salmó que faltava.",
			}), nil
		}),
	})

	cfClient := ai.NewCloudflareClientWithHTTPClient("acc", "cf-key", "https://cf.test/accounts", &http.Client{
		Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
			if atomic.AddInt32(&cfCalls, 1) == 1 {
				return wrapCFJSON(t, PlanConsensusProposal{
					KcalTarget:     2200,
					ProteinGTarget: 175,
					CarbsGTarget:   220,
					FatGTarget:     70,
					MealTemplates: []ImportedMealTemplate{
						{MealType: "lunch", Name: "Pollastre i arròs", Description: "200g pollastre, 150g arròs", Kcal: 520, ProteinG: 50, CarbsG: 45, FatG: 12},
						{MealType: "dinner", Name: "Salmó i verdura", Description: "180g salmó", Kcal: 420, ProteinG: 36, CarbsG: 10, FatG: 26},
					},
					Agreed: false,
				}), nil
			}
			return wrapCFJSON(t, PlanConsensusProposal{
				KcalTarget:     2150,
				ProteinGTarget: 170,
				CarbsGTarget:   215,
				FatGTarget:     68,
				MealTemplates: []ImportedMealTemplate{
					{MealType: "lunch", Name: "Pollastre i arròs", Description: "200g pollastre, 150g arròs", Kcal: 520, ProteinG: 50, CarbsG: 45, FatG: 12},
					{MealType: "dinner", Name: "Salmó i verdura", Description: "180g salmó", Kcal: 420, ProteinG: 36, CarbsG: 10, FatG: 26},
				},
				Agreed:           true,
				ConsensusComment: "Pauta acordada.",
			}), nil
		}),
	})

	router := ai.NewRouter(gClient, cfClient, &config.Config{
		GeminiMealModel:     "gemini-3.5-flash-lite",
		CloudflareMealModel: "@cf/meta/llama-4-scout-17b-16e-instruct",
	})
	rec := &mockLogRecorder{}
	svc := NewService(nil, nil)
	svc.ConfigureAI(router, filepath.Join("..", "..", ".."))
	svc.ConfigureConsensusLogs(rec)

	resp, err := svc.ParseNutritionPlan(context.Background(), "user-1", "Dinar: pollastre i arròs. Sopar: salmó.", nil)
	if err != nil {
		t.Fatalf("ParseNutritionPlan failed: %v", err)
	}
	if resp.Consensus == nil || resp.Consensus.Iterations != 2 || !resp.Consensus.Agreed {
		t.Fatalf("expected round 2 consensus, got %+v", resp.Consensus)
	}
	if resp.Provider != "consensus" || len(resp.Plan.MealTemplates) != 2 {
		t.Fatalf("unexpected resp: provider=%s templates=%d", resp.Provider, len(resp.Plan.MealTemplates))
	}
	if resp.ConsensusLogID == nil || *resp.ConsensusLogID != 1 || len(rec.entries) != 1 || rec.entries[0].TaskType != ai.ConsensusTaskNutritionPlan {
		t.Fatalf("expected recorded nutrition_plan log, got logID=%v entries=%+v", resp.ConsensusLogID, rec.entries)
	}
}

func TestPlanConsensusPDFRound3WithCloudflareAudit(t *testing.T) {
	var gCalls, cfCalls int32

	gClient := gemini.NewClientWithHTTPClient("g-key", "https://gemini.test", &http.Client{
		Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
			n := atomic.AddInt32(&gCalls, 1)
			if n == 1 {
				return wrapGeminiJSON(t, PlanConsensusProposal{
					KcalTarget:     2100,
					ProteinGTarget: 170,
					CarbsGTarget:   210,
					FatGTarget:     65,
					MealTemplates: []ImportedMealTemplate{
						{MealType: "lunch", Name: "Pollastre", Description: "200g pollastre", Kcal: 330, ProteinG: 62, CarbsG: 0, FatG: 7},
					},
					SourceTranscript: "Objectiu: 2100 kcal, 170P, 210C, 65G. Dinar: 200g pollastre. Sopar: truita 3 ous.",
					Agreed:           false,
				}), nil
			}
			// Round 3: Gemini re-checks PDF and adds missing dinner
			return wrapGeminiJSON(t, PlanConsensusProposal{
				KcalTarget:     2100,
				ProteinGTarget: 170,
				CarbsGTarget:   210,
				FatGTarget:     65,
				MealTemplates: []ImportedMealTemplate{
					{MealType: "lunch", Name: "Pollastre", Description: "200g pollastre", Kcal: 330, ProteinG: 62, CarbsG: 0, FatG: 7},
					{MealType: "dinner", Name: "Truita 3 ous", Description: "3 ous a la planxa", Kcal: 240, ProteinG: 19, CarbsG: 1, FatG: 18},
				},
				Agreed:           true,
				ConsensusComment: "Confirmat al PDF i afegit el sopar.",
			}), nil
		}),
	})

	cfClient := ai.NewCloudflareClientWithHTTPClient("acc", "cf-key", "https://cf.test/accounts", &http.Client{
		Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
			bodyBytes, _ := io.ReadAll(r.Body)
			if strings.Contains(string(bodyBytes), "application/pdf") {
				t.Fatalf("PDF payload must NEVER be sent to Cloudflare AI!")
			}
			var req map[string]any
			_ = json.Unmarshal(bodyBytes, &req)
			n := atomic.AddInt32(&cfCalls, 1)
			if n == 1 {
				// Round 2: Cloudflare flags missing dinner based on source_transcript
				return wrapCFJSON(t, PlanConsensusProposal{
					KcalTarget:     2100,
					ProteinGTarget: 170,
					CarbsGTarget:   210,
					FatGTarget:     65,
					MealTemplates: []ImportedMealTemplate{
						{MealType: "lunch", Name: "Pollastre", Description: "200g pollastre", Kcal: 330, ProteinG: 62, CarbsG: 0, FatG: 7},
						{MealType: "dinner", Name: "Truita 3 ous", Description: "3 ous a la planxa", Kcal: 240, ProteinG: 19, CarbsG: 1, FatG: 18},
					},
					Agreed:           false,
					ConsensusComment: "Falta el sopar de truita de 3 ous que consta a la transcripció.",
				}), nil
			}
			// Round 3: agrees
			return wrapCFJSON(t, PlanConsensusProposal{
				KcalTarget:     2100,
				ProteinGTarget: 170,
				CarbsGTarget:   210,
				FatGTarget:     65,
				MealTemplates: []ImportedMealTemplate{
					{MealType: "lunch", Name: "Pollastre", Description: "200g pollastre", Kcal: 330, ProteinG: 62, CarbsG: 0, FatG: 7},
					{MealType: "dinner", Name: "Truita 3 ous", Description: "3 ous a la planxa", Kcal: 240, ProteinG: 19, CarbsG: 1, FatG: 18},
				},
				Agreed:           true,
				ConsensusComment: "D'acord amb la pauta completa.",
			}), nil
		}),
	})

	router := ai.NewRouter(gClient, cfClient, &config.Config{
		GeminiMealModel:     "gemini-3.5-flash-lite",
		CloudflareMealModel: "@cf/meta/llama-4-scout-17b-16e-instruct",
	})
	rec := &mockLogRecorder{}
	svc := NewService(nil, nil)
	svc.ConfigureAI(router, filepath.Join("..", "..", ".."))
	svc.ConfigureConsensusLogs(rec)

	files := []UploadedPlanFile{
		{Filename: "pauta.pdf", MimeType: "application/pdf", Data: []byte("%PDF-1.4 fake")},
	}
	resp, err := svc.ParseNutritionPlan(context.Background(), "user-1", "", files)
	if err != nil {
		t.Fatalf("ParseNutritionPlan PDF failed: %v", err)
	}
	if resp.Consensus == nil || !resp.Consensus.HasPDF || resp.Consensus.Iterations != 3 || !resp.Consensus.Agreed {
		t.Fatalf("expected PDF round 3 consensus, got %+v", resp.Consensus)
	}
	if len(resp.Plan.MealTemplates) != 2 {
		t.Fatalf("expected 2 reconciled templates, got %+v", resp.Plan.MealTemplates)
	}
	if atomic.LoadInt32(&gCalls) != 2 || atomic.LoadInt32(&cfCalls) != 2 {
		t.Fatalf("expected 2 Gemini + 2 CF calls across 3 rounds, got g=%d cf=%d", gCalls, cfCalls)
	}
	if len(rec.entries) != 1 || rec.entries[0].TaskType != ai.ConsensusTaskNutritionPlan {
		t.Fatalf("expected consensus log recorded, got %+v", rec.entries)
	}
}

func TestPlanConsensusPDFGeminiOnlySingleIteration(t *testing.T) {
	var gCalls int32
	gClient := gemini.NewClientWithHTTPClient("g-key", "https://gemini.test", &http.Client{
		Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
			atomic.AddInt32(&gCalls, 1)
			return wrapGeminiJSON(t, PlanConsensusProposal{
				KcalTarget:     1950,
				ProteinGTarget: 150,
				MealTemplates: []ImportedMealTemplate{
					{MealType: "breakfast", Name: "Iogurt", Description: "Iogurt grec", Kcal: 200, ProteinG: 15, CarbsG: 10, FatG: 10},
				},
				Agreed: false,
			}), nil
		}),
	})

	router := ai.NewRouter(gClient, nil, &config.Config{
		GeminiMealModel: "gemini-3.5-flash-lite",
	})
	svc := NewService(nil, nil)
	svc.ConfigureAI(router, filepath.Join("..", "..", ".."))

	files := []UploadedPlanFile{
		{Filename: "dieta.pdf", MimeType: "application/pdf", Data: []byte("%PDF-1.4 fake")},
	}
	resp, err := svc.ParseNutritionPlan(context.Background(), "user-1", "", files)
	if err != nil {
		t.Fatalf("ParseNutritionPlan PDF gemini-only failed: %v", err)
	}
	if resp.Consensus == nil || resp.Consensus.Iterations != 1 || !resp.Consensus.Agreed || resp.Provider != ai.ProviderGemini {
		t.Fatalf("unexpected gemini-only PDF resp: %+v", resp)
	}
	if atomic.LoadInt32(&gCalls) != 1 {
		t.Fatalf("expected 1 Gemini call, got %d", gCalls)
	}
}
