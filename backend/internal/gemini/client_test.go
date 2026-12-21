package gemini

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) {
	return f(r)
}

func TestNormalizeJSONSchema(t *testing.T) {
	in := json.RawMessage(`{
		"type": "OBJECT",
		"properties": {
			"items": {
				"type": "ARRAY",
				"items": {
					"type": "OBJECT",
					"properties": {
						"name": { "type": "STRING" },
						"kcal": { "type": "INTEGER" }
					}
				}
			}
		}
	}`)

	out, err := NormalizeJSONSchema(in)
	if err != nil {
		t.Fatalf("NormalizeJSONSchema failed: %v", err)
	}

	s := string(out)
	if strings.Contains(s, `"OBJECT"`) || strings.Contains(s, `"ARRAY"`) || strings.Contains(s, `"STRING"`) || strings.Contains(s, `"INTEGER"`) {
		t.Fatalf("expected all uppercase schema types lowered, got: %s", s)
	}
}

func TestGenerateStructuredJSONInteractions(t *testing.T) {
	unconfigured := NewClient("")
	if _, err := unconfigured.GenerateStructuredJSON(context.Background(), "gemini-3.5-flash-lite", "sys", []Part{NewTextPart("hi")}, json.RawMessage(`{"type":"OBJECT"}`)); !errors.Is(err, ErrNotConfigured) {
		t.Fatalf("expected ErrNotConfigured, got %v", err)
	}

	httpClient := &http.Client{
		Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
			if r.URL.Path != "/interactions" {
				t.Fatalf("unexpected path: %s", r.URL.Path)
			}
			if got := r.Header.Get("x-goog-api-key"); got != "secret-key" {
				t.Fatalf("unexpected api key header: %q", got)
			}
			body, _ := io.ReadAll(r.Body)
			var req map[string]any
			if err := json.Unmarshal(body, &req); err != nil {
				t.Fatalf("invalid request JSON: %v", err)
			}
			if req["model"] != "gemini-3.5-flash-lite" {
				t.Fatalf("unexpected model: %v", req["model"])
			}
			if req["store"] != false {
				t.Fatalf("expected store=false for stateless privacy")
			}
			inputs := req["input"].([]any)
			if len(inputs) != 2 {
				t.Fatalf("expected 2 input items, got %d", len(inputs))
			}
			imgItem := inputs[1].(map[string]any)
			if imgItem["type"] != "image" || imgItem["mime_type"] != "image/jpeg" {
				t.Fatalf("unexpected image input item: %+v", imgItem)
			}
			rf := req["response_format"].(map[string]any)
			schema := rf["schema"].(map[string]any)
			if schema["type"] != "object" {
				t.Fatalf("expected normalized lowercase schema type, got %v", schema["type"])
			}

			return &http.Response{
				StatusCode: http.StatusOK,
				Header:     http.Header{"Content-Type": []string{"application/json"}},
				Body: io.NopCloser(strings.NewReader(`{
					"id": "int_1",
					"status": "completed",
					"outputs": [{ "type": "text", "text": "{\"ok\":true,\"kcal\":450}" }]
				}`)),
			}, nil
		}),
	}

	client := NewClientWithHTTPClient("secret-key", "https://gemini.test", httpClient)
	out, err := client.GenerateStructuredJSON(
		context.Background(),
		"models/gemini-3.5-flash-lite",
		"system prompt",
		[]Part{NewTextPart("describe"), NewImagePart("image/jpeg", []byte("fakejpeg"))},
		json.RawMessage(`{"type":"OBJECT"}`),
	)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if string(out) != `{"ok":true,"kcal":450}` {
		t.Fatalf("unexpected JSON output: %s", string(out))
	}
}

func TestStreamInteractionTextAndToolCalls(t *testing.T) {
	sseStream := strings.Join([]string{
		`event: interaction.created`,
		`data: {"event_type":"interaction.created","interaction":{"id":"int_abc","status":"in_progress"}}`,
		``,
		`event: step.delta`,
		`data: {"event_type":"step.delta","delta":{"type":"text","text":"Hola "}}`,
		``,
		`event: step.delta`,
		`data: {"event_type":"step.delta","delta":{"type":"text","text":"Eric!"}}`,
		``,
		`event: interaction.completed`,
		`data: {"event_type":"interaction.completed","interaction":{"id":"int_abc","status":"completed","steps":[{"type":"function_call","id":"call_1","name":"get_today_summary","arguments":{}}]}}`,
		``,
		`data: [DONE]`,
		``,
	}, "\n")

	httpClient := &http.Client{
		Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
			if r.URL.Path != "/interactions" {
				t.Fatalf("unexpected path: %s", r.URL.Path)
			}
			if r.URL.Query().Get("alt") != "sse" {
				t.Fatalf("expected ?alt=sse query parameter, got %q", r.URL.RawQuery)
			}
			body, _ := io.ReadAll(r.Body)
			var req map[string]any
			if err := json.Unmarshal(body, &req); err != nil {
				t.Fatalf("invalid request JSON: %v", err)
			}
			inputs, ok := req["input"].([]any)
			if !ok || len(inputs) != 3 {
				t.Fatalf("expected 3 step_list items, got %#v", req["input"])
			}
			expectedTypes := []string{"user_input", "model_output", "user_input"}
			for i, rawStep := range inputs {
				step, ok := rawStep.(map[string]any)
				if !ok {
					t.Fatalf("expected map step at %d", i)
				}
				if _, hasRole := step["role"]; hasRole {
					t.Fatalf("unexpected role field in step_list item %d: %+v", i, step)
				}
				if step["type"] != expectedTypes[i] {
					t.Fatalf("step %d type=%v, want %s", i, step["type"], expectedTypes[i])
				}
				content, ok := step["content"].([]any)
				if !ok || len(content) != 1 {
					t.Fatalf("step %d unexpected content: %#v", i, step["content"])
				}
				part := content[0].(map[string]any)
				if part["type"] != "text" || part["text"] == "" {
					t.Fatalf("step %d unexpected text part: %+v", i, part)
				}
			}

			return &http.Response{
				StatusCode: http.StatusOK,
				Header:     http.Header{"Content-Type": []string{"text/event-stream"}},
				Body:       io.NopCloser(strings.NewReader(sseStream)),
			}, nil
		}),
	}

	client := NewClientWithHTTPClient("secret-key", "https://gemini.test", httpClient)
	var chunks []string
	res, err := client.StreamInteraction(
		context.Background(),
		InteractionStreamRequest{
			Model: "gemini-3.5-flash-lite",
			Input: []StepInput{
				NewTextStep("user_input", "Com va avui?"),
				NewTextStep("model_output", "Tot bé!"),
				NewTextStep("user_input", "Resum d'avui"),
			},
		},
		func(text string) error {
			chunks = append(chunks, text)
			return nil
		},
	)
	if err != nil {
		t.Fatalf("StreamInteraction failed: %v", err)
	}
	if res.InteractionID != "int_abc" {
		t.Fatalf("got InteractionID %q, want int_abc", res.InteractionID)
	}
	if res.FullText != "Hola Eric!" || strings.Join(chunks, "") != "Hola Eric!" {
		t.Fatalf("unexpected streamed text: %q", res.FullText)
	}
	if len(res.ToolCalls) != 1 || res.ToolCalls[0].Name != "get_today_summary" || res.ToolCalls[0].ID != "call_1" {
		t.Fatalf("unexpected tool calls: %+v", res.ToolCalls)
	}
}

func TestStreamInteractionStepArgumentsDeltaAndFunctionResult(t *testing.T) {
	sseStream := strings.Join([]string{
		`event: interaction.created`,
		`data: {"event_type":"interaction.created","interaction":{"id":"int_step","status":"in_progress"}}`,
		``,
		`event: step.start`,
		`data: {"event_type":"step.start","index":1,"step":{"id":"call_xyz","type":"function_call","name":"get_meals"}}`,
		``,
		`event: step.delta`,
		`data: {"event_type":"step.delta","index":1,"delta":{"type":"arguments_delta","arguments_delta":"{\"days\":"}}`,
		``,
		`event: step.delta`,
		`data: {"event_type":"step.delta","index":1,"delta":{"type":"arguments_delta","arguments_delta":"7}"}}`,
		``,
		`event: step.complete`,
		`data: {"event_type":"step.complete","index":1,"step":{"id":"call_xyz","type":"function_call","name":"get_meals"}}`,
		``,
		`data: [DONE]`,
		``,
	}, "\n")

	httpClient := &http.Client{
		Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
			return &http.Response{
				StatusCode: http.StatusOK,
				Header:     http.Header{"Content-Type": []string{"text/event-stream"}},
				Body:       io.NopCloser(strings.NewReader(sseStream)),
			}, nil
		}),
	}

	client := NewClientWithHTTPClient("secret-key", "https://gemini.test", httpClient)
	res, err := client.StreamInteraction(
		context.Background(),
		InteractionStreamRequest{
			Model: "gemini-3.5-flash-lite",
			Input: []StepInput{NewTextStep("user_input", "Què he menjat?")},
		},
		nil,
	)
	if err != nil {
		t.Fatalf("StreamInteraction failed: %v", err)
	}
	if len(res.ToolCalls) != 1 {
		t.Fatalf("expected 1 tool call, got %+v", res.ToolCalls)
	}
	if res.ToolCalls[0].ID != "call_xyz" || res.ToolCalls[0].Name != "get_meals" || string(res.ToolCalls[0].Arguments) != `{"days":7}` {
		t.Fatalf("unexpected tool call: %+v", res.ToolCalls[0])
	}

	fr, err := NewFunctionResultStep("call_xyz", "get_meals", map[string]any{"count": 3})
	if err != nil {
		t.Fatalf("NewFunctionResultStep failed: %v", err)
	}
	raw, err := json.Marshal(fr)
	if err != nil {
		t.Fatalf("json.Marshal failed: %v", err)
	}
	var parsed map[string]any
	if err := json.Unmarshal(raw, &parsed); err != nil {
		t.Fatalf("json.Unmarshal failed: %v", err)
	}
	if parsed["type"] != "function_result" || parsed["call_id"] != "call_xyz" || parsed["name"] != "get_meals" {
		t.Fatalf("unexpected function_result fields: %+v", parsed)
	}
	resultArr, ok := parsed["result"].([]any)
	if !ok || len(resultArr) != 1 {
		t.Fatalf("expected result array with 1 text block, got %#v", parsed["result"])
	}
	block := resultArr[0].(map[string]any)
	if block["type"] != "text" || block["text"] != `{"count":3}` {
		t.Fatalf("unexpected result block: %+v", block)
	}
}

func TestStreamInteractionStopsOnTerminalEventWithoutEOF(t *testing.T) {
	pr, pw := io.Pipe()
	defer pw.Close()

	go func() {
		defer pw.Close()
		chunks := []string{
			"event: interaction.created\ndata: {\"event_type\":\"interaction.created\",\"interaction\":{\"id\":\"int_pipe\",\"status\":\"in_progress\"}}\n\n",
			"event: step.start\ndata: {\"event_type\":\"step.start\",\"index\":0,\"step\":{\"type\":\"thought\"}}\n\n",
			"event: step.delta\ndata: {\"event_type\":\"step.delta\",\"index\":0,\"delta\":{\"type\":\"text\",\"text\":\"raonament intern\"}}\n\n",
			"event: step.stop\ndata: {\"event_type\":\"step.stop\",\"index\":0}\n\n",
			"event: step.start\ndata: {\"event_type\":\"step.start\",\"index\":1,\"step\":{\"type\":\"model_output\"}}\n\n",
			"event: step.delta\ndata: {\"event_type\":\"step.delta\",\"index\":1,\"delta\":{\"type\":\"text\",\"text\":\"Hola\"}}\n\n",
			"event: step.stop\ndata: {\"event_type\":\"step.stop\",\"index\":1}\n\n",
			"event: interaction.completed\ndata: {\"event_type\":\"interaction.completed\",\"interaction\":{\"id\":\"int_pipe\",\"status\":\"completed\"}}\n\n",
		}
		for _, ch := range chunks {
			if _, err := io.WriteString(pw, ch); err != nil {
				return
			}
		}
		// Keep pipe open intentionally to verify we exit on interaction.completed without waiting for EOF.
		time.Sleep(3 * time.Second)
	}()

	httpClient := &http.Client{
		Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
			return &http.Response{
				StatusCode: http.StatusOK,
				Header:     http.Header{"Content-Type": []string{"text/event-stream"}},
				Body:       pr,
			}, nil
		}),
	}

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	client := NewClientWithHTTPClient("secret-key", "https://gemini.test", httpClient)
	var deltas []string
	res, err := client.StreamInteraction(
		ctx,
		InteractionStreamRequest{
			Model: "gemini-3.5-flash-lite",
			Input: []StepInput{NewTextStep("user_input", "Hola")},
		},
		func(text string) error {
			deltas = append(deltas, text)
			return nil
		},
	)
	if err != nil {
		t.Fatalf("StreamInteraction failed: %v", err)
	}
	if res.InteractionID != "int_pipe" {
		t.Fatalf("got InteractionID %q, want int_pipe", res.InteractionID)
	}
	if res.FullText != "Hola" || strings.Join(deltas, "") != "Hola" {
		t.Fatalf("unexpected text (thought text should be ignored): full=%q deltas=%v", res.FullText, deltas)
	}
}

func TestGenerateStructuredJSONDocumentPDF(t *testing.T) {
	httpClient := &http.Client{
		Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
			body, _ := io.ReadAll(r.Body)
			var req map[string]any
			if err := json.Unmarshal(body, &req); err != nil {
				t.Fatalf("invalid request JSON: %v", err)
			}
			inputs := req["input"].([]any)
			if len(inputs) != 2 {
				t.Fatalf("expected 2 input items, got %d", len(inputs))
			}
			docItem := inputs[1].(map[string]any)
			if docItem["type"] != "document" || docItem["mime_type"] != "application/pdf" {
				t.Fatalf("expected document input with application/pdf, got %+v", docItem)
			}
			return &http.Response{
				StatusCode: http.StatusOK,
				Header:     http.Header{"Content-Type": []string{"application/json"}},
				Body: io.NopCloser(strings.NewReader(`{
					"status":"completed",
					"outputs":[{"type":"text","text":"{\"kcal_target\":2100}"}]
				}`)),
			}, nil
		}),
	}

	client := NewClientWithHTTPClient("secret-key", "https://gemini.test", httpClient)
	out, err := client.GenerateStructuredJSON(
		context.Background(),
		"gemini-3.5-flash-lite",
		"sys",
		[]Part{NewTextPart("extreu"), NewFilePart("application/pdf", []byte("%PDF-1.4"))},
		json.RawMessage(`{"type":"OBJECT"}`),
	)
	if err != nil {
		t.Fatalf("GenerateStructuredJSON failed: %v", err)
	}
	if string(out) != `{"kcal_target":2100}` {
		t.Fatalf("unexpected output: %s", string(out))
	}
}

func TestGenerateStructuredJSONFallbackOn503(t *testing.T) {
	var seenModels []string
	httpClient := &http.Client{
		Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
			body, _ := io.ReadAll(r.Body)
			var req map[string]any
			_ = json.Unmarshal(body, &req)
			model, _ := req["model"].(string)
			seenModels = append(seenModels, model)

			if model == "gemini-3.5-flash-lite" {
				return &http.Response{
					StatusCode: http.StatusServiceUnavailable,
					Header:     http.Header{"Content-Type": []string{"application/json"}},
					Body:       io.NopCloser(strings.NewReader(`{"error":{"message":"high demand","code":"service_unavailable"}}`)),
				}, nil
			}
			// Return a thought step before model_output to verify thought text is skipped.
			return &http.Response{
				StatusCode: http.StatusOK,
				Header:     http.Header{"Content-Type": []string{"application/json"}},
				Body: io.NopCloser(strings.NewReader(`{
					"status":"completed",
					"steps":[
						{"type":"thought","text":"NOT_JSON_THOUGHT"},
						{"type":"model_output","content":[{"type":"text","text":"{\"ok\":true,\"model\":\"fallback\"}"}]}
					]
				}`)),
			}, nil
		}),
	}

	client := NewClientWithHTTPClient("secret-key", "https://gemini.test", httpClient)
	out, err := client.GenerateStructuredJSON(
		context.Background(),
		"gemini-3.5-flash-lite",
		"sys",
		[]Part{NewTextPart("hi")},
		json.RawMessage(`{"type":"OBJECT"}`),
	)
	if err != nil {
		t.Fatalf("expected fallback to succeed, got %v", err)
	}
	if string(out) != `{"ok":true,"model":"fallback"}` {
		t.Fatalf("unexpected output: %s", string(out))
	}
	if len(seenModels) != 3 || seenModels[0] != "gemini-3.5-flash-lite" || seenModels[1] != "gemini-3.5-flash-lite" || seenModels[2] != "gemini-3.1-flash-lite" {
		t.Fatalf("expected retry on primary then fallback to gemini-3.1-flash-lite, got %v", seenModels)
	}
}

func TestStreamInteractionFallbackOn503(t *testing.T) {
	var seenModels []string
	httpClient := &http.Client{
		Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
			body, _ := io.ReadAll(r.Body)
			var req map[string]any
			_ = json.Unmarshal(body, &req)
			model, _ := req["model"].(string)
			seenModels = append(seenModels, model)

			if model == "gemini-3.5-flash" {
				return &http.Response{
					StatusCode: http.StatusServiceUnavailable,
					Header:     http.Header{"Content-Type": []string{"application/json"}},
					Body:       io.NopCloser(strings.NewReader(`{"error":{"message":"high demand"}}`)),
				}, nil
			}
			sse := strings.Join([]string{
				`event: step.delta`,
				`data: {"event_type":"step.delta","delta":{"type":"text","text":"Tot llest!"}}`,
				``,
				`event: interaction.completed`,
				`data: {"event_type":"interaction.completed","interaction":{"id":"int_fb","status":"completed"}}`,
				``,
			}, "\n")
			return &http.Response{
				StatusCode: http.StatusOK,
				Header:     http.Header{"Content-Type": []string{"text/event-stream"}},
				Body:       io.NopCloser(strings.NewReader(sse)),
			}, nil
		}),
	}

	client := NewClientWithHTTPClient("secret-key", "https://gemini.test", httpClient)
	res, err := client.StreamInteraction(
		context.Background(),
		InteractionStreamRequest{
			Model: "gemini-3.5-flash",
			Input: []StepInput{NewTextStep("user_input", "Hola")},
		},
		nil,
	)
	if err != nil {
		t.Fatalf("expected stream fallback to succeed, got %v", err)
	}
	if res.FullText != "Tot llest!" || res.InteractionID != "int_fb" {
		t.Fatalf("unexpected stream result: %+v", res)
	}
	if len(seenModels) != 3 || seenModels[2] != "gemini-3-flash-preview" {
		t.Fatalf("expected retry then fallback to gemini-3-flash-preview, got %v", seenModels)
	}
}
