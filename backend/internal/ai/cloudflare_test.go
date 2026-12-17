package ai

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"

	"recomp/backend/internal/config"
	"recomp/backend/internal/gemini"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) {
	return f(r)
}

func TestCloudflareGenerateStructuredJSON(t *testing.T) {
	hc := &http.Client{
		Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
			if r.URL.Path != "/accounts/acc-1/ai/v1/chat/completions" {
				t.Fatalf("unexpected path: %s", r.URL.Path)
			}
			if got := r.Header.Get("Authorization"); got != "Bearer cf-secret" {
				t.Fatalf("unexpected auth header: %q", got)
			}
			body, _ := io.ReadAll(r.Body)
			var req map[string]any
			if err := json.Unmarshal(body, &req); err != nil {
				t.Fatalf("invalid request JSON: %v", err)
			}
			msgs := req["messages"].([]any)
			userMsg := msgs[1].(map[string]any)
			parts := userMsg["content"].([]any)
			imgPart := parts[1].(map[string]any)
			if imgPart["type"] != "image_url" {
				t.Fatalf("expected image_url part, got %+v", imgPart)
			}
			rf := req["response_format"].(map[string]any)
			if rf["type"] != "json_schema" {
				t.Fatalf("expected json_schema response_format, got %v", rf["type"])
			}
			js := rf["json_schema"].(map[string]any)
			schema := js["schema"].(map[string]any)
			if schema["type"] != "object" {
				t.Fatalf("expected lowercase schema type, got %v", schema["type"])
			}

			return &http.Response{
				StatusCode: http.StatusOK,
				Header:     http.Header{"Content-Type": []string{"application/json"}},
				Body: io.NopCloser(strings.NewReader(`{
					"choices":[{"message":{"content":"{\"kcal\":520,\"protein_g\":42}"}}]
				}`)),
			}, nil
		}),
	}

	cf := NewCloudflareClientWithHTTPClient("acc-1", "cf-secret", "https://cf.test/accounts", hc)
	out, err := cf.GenerateStructuredJSON(
		context.Background(),
		"@cf/meta/llama-4-scout-17b-16e-instruct",
		"system prompt",
		[]gemini.Part{gemini.NewTextPart("analitza"), gemini.NewImagePart("image/jpeg", []byte("jpegbytes"))},
		json.RawMessage(`{"type":"OBJECT"}`),
	)
	if err != nil {
		t.Fatalf("GenerateStructuredJSON failed: %v", err)
	}
	if string(out) != `{"kcal":520,"protein_g":42}` {
		t.Fatalf("unexpected output: %s", string(out))
	}
}

func TestCloudflareStreamChatTextAndToolCalls(t *testing.T) {
	sse := strings.Join([]string{
		`data: {"choices":[{"delta":{"tool_calls":[{"index":0,"id":"call_cf_1","type":"function","function":{"name":"get_today_summary","arguments":"{\"da"}}]}}]}`,
		`data: {"choices":[{"delta":{"tool_calls":[{"index":0,"function":{"arguments":"te\":\"2026-12-16\"}"}}]}}]}`,
		`data: {"choices":[{"delta":{"content":"Hola "}}]}`,
		`data: {"choices":[{"delta":{"content":"Campió!"}}]}`,
		`data: [DONE]`,
	}, "\n")

	hc := &http.Client{
		Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
			return &http.Response{
				StatusCode: http.StatusOK,
				Header:     http.Header{"Content-Type": []string{"text/event-stream"}},
				Body:       io.NopCloser(strings.NewReader(sse)),
			}, nil
		}),
	}

	cf := NewCloudflareClientWithHTTPClient("acc-1", "cf-secret", "https://cf.test/accounts", hc)
	var chunks []string
	res, err := cf.StreamChat(
		context.Background(),
		"@cf/meta/llama-4-scout-17b-16e-instruct",
		[]CFMessage{{Role: "user", Content: "Com va?"}},
		[]gemini.ToolDeclaration{{Type: "function", Name: "get_today_summary"}},
		func(txt string) error {
			chunks = append(chunks, txt)
			return nil
		},
	)
	if err != nil {
		t.Fatalf("StreamChat failed: %v", err)
	}
	if res.FullText != "Hola Campió!" || strings.Join(chunks, "") != "Hola Campió!" {
		t.Fatalf("unexpected text: %q", res.FullText)
	}
	if len(res.ToolCalls) != 1 || res.ToolCalls[0].ID != "call_cf_1" || res.ToolCalls[0].Name != "get_today_summary" || string(res.ToolCalls[0].Arguments) != `{"date":"2026-12-16"}` {
		t.Fatalf("unexpected tool calls: %+v", res.ToolCalls)
	}
}

func TestCloudflareStreamChatNumericAndBoolTokens(t *testing.T) {
	sse := strings.Join([]string{
		`data: {"choices":[{"delta":{"content":"Data: "}}]}`,
		`data: {"choices":[{"delta":{"content":2026}}]}`,
		`data: {"choices":[{"delta":{"content":"-"}}]}`,
		`data: {"choices":[{"delta":{"content":12}}]}`,
		`data: {"choices":[{"delta":{"content":"-"}}]}`,
		`data: {"choices":[{"delta":{"content":16}}]}`,
		`data: {"choices":[{"delta":{"content":", "}}]}`,
		`data: {"choices":[{"delta":{"content":2404}}]}`,
		`data: {"choices":[{"delta":{"content":" kcal, "}}]}`,
		`data: {"choices":[{"delta":{"content":198.5}}]}`,
		`data: {"choices":[{"delta":{"content":"g, "}}]}`,
		`data: {"choices":[{"delta":{"content":0}}]}`,
		`data: {"choices":[{"delta":{"content":" sessions, ok="}}]}`,
		`data: {"choices":[{"delta":{"content":true}}]}`,
		`data: {"choices":[{"delta":{"content":null}}]}`,
		`data: [DONE]`,
	}, "\n")

	hc := &http.Client{
		Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
			return &http.Response{
				StatusCode: http.StatusOK,
				Header:     http.Header{"Content-Type": []string{"text/event-stream"}},
				Body:       io.NopCloser(strings.NewReader(sse)),
			}, nil
		}),
	}

	cf := NewCloudflareClientWithHTTPClient("acc-1", "cf-secret", "https://cf.test/accounts", hc)
	var chunks []string
	res, err := cf.StreamChat(
		context.Background(),
		"@cf/meta/llama-4-scout-17b-16e-instruct",
		[]CFMessage{{Role: "user", Content: "Resum"}},
		nil,
		func(txt string) error {
			chunks = append(chunks, txt)
			return nil
		},
	)
	if err != nil {
		t.Fatalf("StreamChat failed: %v", err)
	}
	want := "Data: 2026-12-16, 2404 kcal, 198.5g, 0 sessions, ok=true"
	if res.FullText != want || strings.Join(chunks, "") != want {
		t.Fatalf("got %q (chunks %q), want %q", res.FullText, strings.Join(chunks, ""), want)
	}
}

func TestRouterDualAndFallbackModes(t *testing.T) {
	gClient := gemini.NewClientWithHTTPClient("g-key", "https://gemini.test", &http.Client{
		Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
			return &http.Response{
				StatusCode: http.StatusServiceUnavailable,
				Header:     http.Header{"Content-Type": []string{"application/json"}},
				Body:       io.NopCloser(strings.NewReader(`{"error":{"message":"high demand"}}`)),
			}, nil
		}),
	})

	cfClient := NewCloudflareClientWithHTTPClient("acc-1", "cf-secret", "https://cf.test/accounts", &http.Client{
		Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
			return &http.Response{
				StatusCode: http.StatusOK,
				Header:     http.Header{"Content-Type": []string{"application/json"}},
				Body:       io.NopCloser(strings.NewReader(`{"choices":[{"message":{"content":"{\"ok\":true}"}}]}`)),
			}, nil
		}),
	})

	router := NewRouter(gClient, cfClient, &config.Config{
		GeminiMealModel:     "gemini-3.5-flash-lite",
		CloudflareMealModel: "@cf/meta/llama-4-scout-17b-16e-instruct",
	})

	// Dual mode returns both outcomes even when Gemini returns 503
	dualOutcomes, err := router.RunStructured(context.Background(), ModeDual, "meal", "sys", []gemini.Part{gemini.NewTextPart("plat")}, json.RawMessage(`{"type":"OBJECT"}`))
	if err != nil {
		t.Fatalf("expected dual mode to succeed with partial failure, got %v", err)
	}
	if len(dualOutcomes) != 2 {
		t.Fatalf("expected 2 outcomes, got %d", len(dualOutcomes))
	}
	if dualOutcomes[0].Provider != ProviderGemini || dualOutcomes[0].Error == "" {
		t.Fatalf("expected Gemini error outcome first, got %+v", dualOutcomes[0])
	}
	if dualOutcomes[1].Provider != ProviderCloudflare || string(dualOutcomes[1].RawJSON) != `{"ok":true}` {
		t.Fatalf("expected Cloudflare success second, got %+v", dualOutcomes[1])
	}

	// Fallback mode retries with Cloudflare silently when Gemini 503s
	fbOutcomes, err := router.RunStructured(context.Background(), ModeFallback, "meal", "sys", []gemini.Part{gemini.NewTextPart("plat")}, json.RawMessage(`{"type":"OBJECT"}`))
	if err != nil {
		t.Fatalf("expected fallback mode to succeed, got %v", err)
	}
	if len(fbOutcomes) != 1 || fbOutcomes[0].Provider != ProviderCloudflare {
		t.Fatalf("expected 1 Cloudflare outcome, got %+v", fbOutcomes)
	}
}
