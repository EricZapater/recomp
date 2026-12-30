package chat

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"

	"recomp/backend/internal/ai"
	"recomp/backend/internal/gemini"
	"recomp/backend/internal/settings"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) {
	return f(r)
}

func TestBuildProviderHistoryIncludesConsensusMessages(t *testing.T) {
	hist := []ChatMessage{
		{Role: "user", Content: "Com va la setmana?"},
		{Role: "assistant", Provider: "consensus", Content: "Resposta unificada."},
		{Role: "assistant", Provider: "gemini", Content: "Només Gemini."},
		{Role: "assistant", Provider: "cloudflare", Content: "Només Cloudflare."},
	}

	gemHist := buildProviderHistory(hist, ai.ProviderGemini)
	if len(gemHist) != 3 {
		t.Fatalf("gemini history len = %d, want 3 (user + consensus + gemini)", len(gemHist))
	}

	cfHist := buildProviderHistory(hist, ai.ProviderCloudflare)
	if len(cfHist) != 3 {
		t.Fatalf("cloudflare history len = %d, want 3 (user + consensus + cloudflare)", len(cfHist))
	}
}

func TestParseCoachOutcomeAndSelection(t *testing.T) {
	badOut := ai.StructuredOutcome{
		Provider: ai.ProviderGemini,
		Label:    "Gemini",
		RawJSON:  json.RawMessage(`{"final_message":"   ","agreed":true}`),
	}
	pp, parsed := parseCoachOutcome(badOut)
	if parsed != nil || pp.Error == "" {
		t.Fatalf("expected error on empty final_message, got pp=%+v parsed=%+v", pp, parsed)
	}

	goodOut := ai.StructuredOutcome{
		Provider: ai.ProviderCloudflare,
		Label:    "Cloudflare AI",
		RawJSON:  json.RawMessage(`{"final_message":"Anàlisi clara i directa.","key_points":["Proteïna ferma","Més passos"],"agreed":true,"consensus_comment":"D'acord."}`),
	}
	pp2, parsed2 := parseCoachOutcome(goodOut)
	if parsed2 == nil || !pp2.Agreed || pp2.FinalMessage != "Anàlisi clara i directa." || len(pp2.KeyPoints) != 2 {
		t.Fatalf("unexpected parsed coach proposal: %+v", pp2)
	}

	msg, agreed := selectBestCoachMessage([]CoachProviderProposal{pp, pp2}, "fallback")
	if !agreed || msg != "Anàlisi clara i directa." {
		t.Fatalf("selectBestCoachMessage = (%q, %v), want agreed Cloudflare message", msg, agreed)
	}
}

func TestRunCoachDebateConvergesInRound2(t *testing.T) {
	gemPayload := map[string]any{
		"final_message":     "Ahir vas clavar la proteïna però el son curt pesa. Avui prioritza dormir 7,5h i tancar una sessió de força.",
		"key_points":        []string{"Mantén proteïna", "Prioritza son", "Força avui"},
		"agreed":            true,
		"consensus_comment": "Hem eliminat el to condescendent i alineat el focus en son i força.",
	}
	gemJSON, _ := json.Marshal(gemPayload)
	gemResp, _ := json.Marshal(map[string]any{
		"outputs": []map[string]any{
			{
				"type":    "model_output",
				"content": []map[string]any{{"type": "text", "text": string(gemJSON)}},
			},
		},
	})

	gemClient := gemini.NewClientWithHTTPClient("TEST_GEM", "https://gem.mock", &http.Client{
		Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
			return &http.Response{
				StatusCode: http.StatusOK,
				Header:     http.Header{"Content-Type": []string{"application/json"}},
				Body:       io.NopCloser(bytes.NewReader(gemResp)),
				Request:    r,
			}, nil
		}),
	})

	cfResp, _ := json.Marshal(map[string]any{
		"result": map[string]any{
			"response": string(gemJSON),
		},
	})
	cfClient := ai.NewCloudflareClientWithHTTPClient("acc", "tok", "https://cf.mock", &http.Client{
		Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
			return &http.Response{
				StatusCode: http.StatusOK,
				Header:     http.Header{"Content-Type": []string{"application/json"}},
				Body:       io.NopCloser(bytes.NewReader(cfResp)),
				Request:    r,
			}, nil
		}),
	})

	router := &ai.Router{
		Gemini:              gemClient,
		Cloudflare:          cfClient,
		GeminiCoachModel:    "gemini-3.5-flash-lite",
		CloudflareCoachModel: "@cf/meta/llama-4-scout-17b-16e-instruct",
	}

	drafts := []coachInitialDraft{
		{Provider: ai.ProviderGemini, Model: "gem", Text: "Esborrany 1 de Gemini."},
		{Provider: ai.ProviderCloudflare, Model: "cf", Text: "Esborrany 1 de Cloudflare."},
	}

	goal := "Recomposició"
	finalText, finalProvider, summary := runCoachDebate(
		context.Background(),
		router,
		"../../..",
		&settings.UserSettings{GoalSummary: &goal},
		"Resum matinal",
		`{"yesterday":"sample"}`,
		drafts,
		3,
	)

	if finalProvider != ProviderConsensus {
		t.Fatalf("finalProvider = %q, want %q", finalProvider, ProviderConsensus)
	}
	if !summary.Agreed || summary.Iterations != 2 || len(summary.Rounds) != 2 {
		t.Fatalf("expected convergence in round 2, got summary=%+v", summary)
	}
	if !strings.Contains(finalText, "proteïna") {
		t.Fatalf("unexpected finalText: %q", finalText)
	}
}
