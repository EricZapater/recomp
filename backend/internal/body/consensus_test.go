package body

import (
	"context"
	"encoding/json"
	"io"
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

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) {
	return f(r)
}

func jsonResp(status int, body string) *http.Response {
	return &http.Response{
		StatusCode: status,
		Header:     http.Header{"Content-Type": []string{"application/json"}},
		Body:       io.NopCloser(strings.NewReader(body)),
	}
}

func wrapGeminiBody(t *testing.T, v any) *http.Response {
	t.Helper()
	raw, _ := json.Marshal(v)
	env, _ := json.Marshal(map[string]any{
		"outputs": []map[string]any{{"type": "text", "text": string(raw)}},
	})
	return jsonResp(http.StatusOK, string(env))
}

func wrapCFBody(t *testing.T, v any) *http.Response {
	t.Helper()
	raw, _ := json.Marshal(v)
	env, _ := json.Marshal(map[string]any{
		"choices": []map[string]any{{"message": map[string]any{"content": string(raw)}}},
	})
	return jsonResp(http.StatusOK, string(env))
}

func loadBodyPromptsAndSchema(t *testing.T) (string, string, json.RawMessage) {
	t.Helper()
	assets := filepath.Join("..", "..", "..")
	p1, err := os.ReadFile(filepath.Join(assets, "prompts", "body_progress.txt"))
	if err != nil {
		t.Fatalf("read body_progress.txt: %v", err)
	}
	p2, err := os.ReadFile(filepath.Join(assets, "prompts", "body_progress_consensus.txt"))
	if err != nil {
		t.Fatalf("read body_progress_consensus.txt: %v", err)
	}
	s, err := os.ReadFile(filepath.Join(assets, "schemas", "body_progress_consensus_schema.json"))
	if err != nil {
		t.Fatalf("read body_progress_consensus_schema.json: %v", err)
	}
	return string(p1), string(p2), json.RawMessage(s)
}

func TestBodyConsensusConvergesInRound2(t *testing.T) {
	var gCalls, cfCalls int32
	gClient := gemini.NewClientWithHTTPClient("g-key", "https://gemini.test", &http.Client{
		Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
			if atomic.AddInt32(&gCalls, 1) == 1 {
				return wrapGeminiBody(t, BodyConsensusProposal{
					EstimatedBodyFatPct: 24.0,
					BodyFatRange:        "22.0% - 26.0%",
					ReportMarkdown:      "Ronda 1 Gemini",
					Agreed:              false,
				}), nil
			}
			return wrapGeminiBody(t, BodyConsensusProposal{
				EstimatedBodyFatPct: 25.5,
				BodyFatRange:        "23.5% - 27.5%",
				ReportMarkdown:      "Informe consensuat Gemini",
				Agreed:              true,
				ConsensusComment:    "Ajustat cap a 25.5% segons plec lateral.",
			}), nil
		}),
	})
	cfClient := ai.NewCloudflareClientWithHTTPClient("acc", "cf-key", "https://cf.test/accounts", &http.Client{
		Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
			if atomic.AddInt32(&cfCalls, 1) == 1 {
				return wrapCFBody(t, BodyConsensusProposal{
					EstimatedBodyFatPct: 27.5,
					BodyFatRange:        "25.5% - 29.5%",
					ReportMarkdown:      "Ronda 1 CF",
					Agreed:              false,
				}), nil
			}
			return wrapCFBody(t, BodyConsensusProposal{
				EstimatedBodyFatPct: 26.0,
				BodyFatRange:        "24.0% - 28.0%",
				ReportMarkdown:      "Informe consensuat CF",
				Agreed:              true,
				ConsensusComment:    "Convergim prop del 25.8%.",
			}), nil
		}),
	})

	router := ai.NewRouter(gClient, cfClient, &config.Config{
		GeminiProgressModel:     "gemini-3.5-flash-lite",
		CloudflareProgressModel: "@cf/meta/llama-4-scout-17b-16e-instruct",
	})
	svc := NewService(nil, nil, nil, router, filepath.Join("..", "..", ".."))
	p1, p2, schema := loadBodyPromptsAndSchema(t)

	res, summary, err := svc.runBodyConsensus(context.Background(), ai.ModeDual, []gemini.Part{gemini.NewTextPart("context")}, p1, p2, schema)
	if err != nil {
		t.Fatalf("runBodyConsensus failed: %v", err)
	}
	if summary.Iterations != 2 || !summary.Agreed || len(summary.Rounds) != 2 {
		t.Fatalf("expected convergence in round 2, got %+v", summary)
	}
	if atomic.LoadInt32(&gCalls) != 2 || atomic.LoadInt32(&cfCalls) != 2 {
		t.Fatalf("expected 2 calls per provider, got g=%d cf=%d", gCalls, cfCalls)
	}
	if res.EstimatedBodyFatPct != 25.8 {
		t.Fatalf("expected reconciled avg 25.8, got %+v", res)
	}
}

func TestBodyConsensusCapsAtThreeIterations(t *testing.T) {
	var gCalls, cfCalls int32
	gClient := gemini.NewClientWithHTTPClient("g-key", "https://gemini.test", &http.Client{
		Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
			atomic.AddInt32(&gCalls, 1)
			return wrapGeminiBody(t, BodyConsensusProposal{
				EstimatedBodyFatPct: 20.0,
				BodyFatRange:        "18.0% - 22.0%",
				ReportMarkdown:      "Gemini 20%",
				Agreed:              false,
			}), nil
		}),
	})
	cfClient := ai.NewCloudflareClientWithHTTPClient("acc", "cf-key", "https://cf.test/accounts", &http.Client{
		Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
			atomic.AddInt32(&cfCalls, 1)
			return wrapCFBody(t, BodyConsensusProposal{
				EstimatedBodyFatPct: 26.0,
				BodyFatRange:        "24.0% - 28.0%",
				ReportMarkdown:      "CF 26%",
				Agreed:              false,
			}), nil
		}),
	})

	router := ai.NewRouter(gClient, cfClient, &config.Config{
		GeminiProgressModel:     "gemini-3.5-flash-lite",
		CloudflareProgressModel: "@cf/meta/llama-4-scout-17b-16e-instruct",
	})
	svc := NewService(nil, nil, nil, router, filepath.Join("..", "..", ".."))
	p1, p2, schema := loadBodyPromptsAndSchema(t)

	res, summary, err := svc.runBodyConsensus(context.Background(), ai.ModeDual, []gemini.Part{gemini.NewTextPart("context")}, p1, p2, schema)
	if err != nil {
		t.Fatalf("runBodyConsensus failed: %v", err)
	}
	if summary.Iterations != 3 || summary.MaxIterations != 3 || summary.Agreed {
		t.Fatalf("expected cap at 3 rounds without full agreement, got %+v", summary)
	}
	if atomic.LoadInt32(&gCalls) != 3 || atomic.LoadInt32(&cfCalls) != 3 {
		t.Fatalf("expected 3 calls per provider, got g=%d cf=%d", gCalls, cfCalls)
	}
	if res.EstimatedBodyFatPct != 23.0 || res.BodyFatRange != "21.0% - 25.0%" {
		t.Fatalf("expected reconciled 23.0%% (21.0%% - 25.0%%), got %+v", res)
	}
}

func TestBodyConsensusSingleProviderSkipsDebate(t *testing.T) {
	var gCalls int32
	gClient := gemini.NewClientWithHTTPClient("g-key", "https://gemini.test", &http.Client{
		Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
			atomic.AddInt32(&gCalls, 1)
			return wrapGeminiBody(t, BodyConsensusProposal{
				EstimatedBodyFatPct: 22.5,
				BodyFatRange:        "20.5% - 24.5%",
				ReportMarkdown:      "Només Gemini",
				Agreed:              false,
			}), nil
		}),
	})

	router := ai.NewRouter(gClient, nil, &config.Config{
		GeminiProgressModel: "gemini-3.5-flash-lite",
	})
	svc := NewService(nil, nil, nil, router, filepath.Join("..", "..", ".."))
	p1, p2, schema := loadBodyPromptsAndSchema(t)

	res, summary, err := svc.runBodyConsensus(context.Background(), ai.ModeGemini, []gemini.Part{gemini.NewTextPart("context")}, p1, p2, schema)
	if err != nil {
		t.Fatalf("runBodyConsensus failed: %v", err)
	}
	if summary.Iterations != 1 || !summary.Agreed || len(summary.Providers) != 1 {
		t.Fatalf("unexpected single-provider summary: %+v", summary)
	}
	if atomic.LoadInt32(&gCalls) != 1 {
		t.Fatalf("expected 1 Gemini call, got %d", gCalls)
	}
	if res.EstimatedBodyFatPct != 22.5 {
		t.Fatalf("expected 22.5%%, got %+v", res)
	}
}
