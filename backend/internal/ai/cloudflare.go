package ai

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"strings"
	"time"

	"recomp/backend/internal/gemini"
)

const defaultCloudflareBaseURL = "https://api.cloudflare.com/client/v4/accounts"

var ErrCloudflareNotConfigured = errors.New("CLOUDFLARE_ACCOUNT_ID o CLOUDFLARE_AI_API_TOKEN no configurats al servidor")

// CFMessage represents one message in an OpenAI-compatible Cloudflare Workers AI conversation.
type CFMessage struct {
	Role       string       `json:"role"`
	Content    any          `json:"content,omitempty"`
	ToolCalls  []CFToolCall `json:"tool_calls,omitempty"`
	ToolCallID string       `json:"tool_call_id,omitempty"`
	Name       string       `json:"name,omitempty"`
}

// CFToolCall mirrors OpenAI-format tool calls in assistant messages.
type CFToolCall struct {
	ID       string         `json:"id"`
	Type     string         `json:"type"`
	Function CFFunctionCall `json:"function"`
}

// CFFunctionCall holds the function name and JSON-encoded arguments string.
type CFFunctionCall struct {
	Name      string `json:"name"`
	Arguments string `json:"arguments"`
}

// StreamRoundResult summarizes one round of Cloudflare Workers AI chat streaming.
type StreamRoundResult struct {
	FullText  string
	ToolCalls []gemini.FunctionCall
}

// cfFlexString decodes JSON strings as well as bare JSON numbers/booleans
// emitted by Cloudflare Workers AI when a single streamed token is numeric or boolean.
type cfFlexString string

func (s *cfFlexString) UnmarshalJSON(b []byte) error {
	trimmed := bytes.TrimSpace(b)
	if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")) {
		*s = ""
		return nil
	}
	if trimmed[0] == '"' {
		var str string
		if err := json.Unmarshal(trimmed, &str); err != nil {
			return err
		}
		*s = cfFlexString(str)
		return nil
	}
	*s = cfFlexString(string(trimmed))
	return nil
}

// CloudflareClient calls Cloudflare Workers AI via the OpenAI-compatible /ai/v1/chat/completions endpoint.
type CloudflareClient struct {
	accountID  string
	apiToken   string
	baseURL    string
	httpClient *http.Client
}

// NewCloudflareClient creates a CloudflareClient using the default Cloudflare API v4 base URL.
func NewCloudflareClient(accountID, apiToken string) *CloudflareClient {
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.ResponseHeaderTimeout = 90 * time.Second
	return &CloudflareClient{
		accountID: strings.TrimSpace(accountID),
		apiToken:  strings.TrimSpace(apiToken),
		baseURL:   defaultCloudflareBaseURL,
		httpClient: &http.Client{
			Timeout:   120 * time.Second,
			Transport: transport,
		},
	}
}

// NewCloudflareClientWithHTTPClient creates a CloudflareClient with a custom baseURL and http.Client (useful for tests).
func NewCloudflareClientWithHTTPClient(accountID, apiToken, baseURL string, hc *http.Client) *CloudflareClient {
	c := NewCloudflareClient(accountID, apiToken)
	if clean := strings.TrimRight(strings.TrimSpace(baseURL), "/"); clean != "" {
		c.baseURL = clean
	}
	if hc != nil {
		c.httpClient = hc
	}
	return c
}

// IsConfigured reports whether both Account ID and API token are configured.
func (c *CloudflareClient) IsConfigured() bool {
	return c != nil && c.accountID != "" && c.apiToken != ""
}

func (c *CloudflareClient) streamHTTPClient() *http.Client {
	clone := *c.httpClient
	clone.Timeout = 0
	return &clone
}

func (c *CloudflareClient) completionsURL() string {
	return fmt.Sprintf("%s/%s/ai/v1/chat/completions", c.baseURL, c.accountID)
}

type cfContentPart struct {
	Type     string      `json:"type"`
	Text     string      `json:"text,omitempty"`
	ImageURL *cfImageURL `json:"image_url,omitempty"`
}

type cfImageURL struct {
	URL string `json:"url"`
}

type cfOpenAITool struct {
	Type     string           `json:"type"`
	Function cfOpenAIFunction `json:"function"`
}

type cfOpenAIFunction struct {
	Name        string          `json:"name"`
	Description string          `json:"description,omitempty"`
	Parameters  json.RawMessage `json:"parameters,omitempty"`
}

type cfResponseFormat struct {
	Type       string        `json:"type"`
	JSONSchema *cfJSONSchema `json:"json_schema,omitempty"`
}

type cfJSONSchema struct {
	Name   string          `json:"name"`
	Schema json.RawMessage `json:"schema"`
}

type cfChatRequest struct {
	Model          string            `json:"model"`
	Messages       []CFMessage       `json:"messages"`
	Tools          []cfOpenAITool    `json:"tools,omitempty"`
	ResponseFormat *cfResponseFormat `json:"response_format,omitempty"`
	Stream         bool              `json:"stream,omitempty"`
	MaxTokens      int               `json:"max_tokens,omitempty"`
}

type cfErrorEnvelope struct {
	Error *struct {
		Message string `json:"message"`
		Code    any    `json:"code"`
	} `json:"error"`
	Errors []struct {
		Message string `json:"message"`
		Code    any    `json:"code"`
	} `json:"errors"`
}

func parseCFError(statusCode int, body []byte) error {
	var env cfErrorEnvelope
	if json.Unmarshal(body, &env) == nil {
		if env.Error != nil && env.Error.Message != "" {
			return fmt.Errorf("error Cloudflare AI (%d): %s", statusCode, env.Error.Message)
		}
		if len(env.Errors) > 0 && env.Errors[0].Message != "" {
			return fmt.Errorf("error Cloudflare AI (%d): %s", statusCode, env.Errors[0].Message)
		}
	}
	return fmt.Errorf("error Cloudflare AI (HTTP %d): %s", statusCode, strings.TrimSpace(string(body)))
}

// GenerateStructuredJSON sends a multimodal prompt to Cloudflare Workers AI and returns validated JSON.
func (c *CloudflareClient) GenerateStructuredJSON(
	ctx context.Context,
	model string,
	systemPrompt string,
	userParts []gemini.Part,
	responseSchema json.RawMessage,
) (json.RawMessage, error) {
	if !c.IsConfigured() {
		return nil, ErrCloudflareNotConfigured
	}
	cleanModel := strings.TrimSpace(model)
	if cleanModel == "" {
		return nil, fmt.Errorf("model Cloudflare AI no configurat")
	}

	normSchema, err := gemini.NormalizeJSONSchema(responseSchema)
	if err != nil {
		return nil, err
	}

	contentParts := make([]cfContentPart, 0, len(userParts))
	for _, p := range userParts {
		if p.InlineData != nil {
			contentParts = append(contentParts, cfContentPart{
				Type: "image_url",
				ImageURL: &cfImageURL{
					URL: fmt.Sprintf("data:%s;base64,%s", p.InlineData.MimeType, p.InlineData.Data),
				},
			})
		} else if p.Text != "" {
			contentParts = append(contentParts, cfContentPart{
				Type: "text",
				Text: p.Text,
			})
		}
	}

	var rf *cfResponseFormat
	if len(normSchema) > 0 {
		rf = &cfResponseFormat{
			Type: "json_schema",
			JSONSchema: &cfJSONSchema{
				Name:   "recomp_output",
				Schema: normSchema,
			},
		}
	}

	raw, statusCode, respBytes, err := c.doStructuredRequest(ctx, cleanModel, systemPrompt, contentParts, rf)
	if err != nil && statusCode == http.StatusBadRequest && rf != nil && rf.Type == "json_schema" {
		// Fallback for models that only accept json_object instead of json_schema
		fallbackSys := strings.TrimSpace(systemPrompt) + "\n\nRespon EXCLUSIVAMENT amb JSON vàlid seguint aquest esquema:\n" + string(normSchema)
		raw2, _, _, err2 := c.doStructuredRequest(ctx, cleanModel, fallbackSys, contentParts, &cfResponseFormat{Type: "json_object"})
		if err2 == nil {
			log.Printf("cloudflare structured model=%s json_schema returned HTTP 400; json_object fallback succeeded", cleanModel)
			return raw2, nil
		}
		_ = respBytes
		log.Printf("cloudflare structured error model=%s fallback=json_object err=%v", cleanModel, err2)
		return nil, err2
	}
	if err != nil {
		log.Printf("cloudflare structured error model=%s status=%d err=%v", cleanModel, statusCode, err)
		return nil, err
	}
	return raw, nil
}

func (c *CloudflareClient) doStructuredRequest(
	ctx context.Context,
	model string,
	systemPrompt string,
	contentParts []cfContentPart,
	rf *cfResponseFormat,
) (json.RawMessage, int, []byte, error) {
	messages := make([]CFMessage, 0, 2)
	if sys := strings.TrimSpace(systemPrompt); sys != "" {
		messages = append(messages, CFMessage{Role: "system", Content: sys})
	}
	messages = append(messages, CFMessage{Role: "user", Content: contentParts})

	reqBody := cfChatRequest{
		Model:          model,
		Messages:       messages,
		ResponseFormat: rf,
		Stream:         false,
		MaxTokens:      4096,
	}

	payload, err := json.Marshal(reqBody)
	if err != nil {
		return nil, 0, nil, err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.completionsURL(), bytes.NewReader(payload))
	if err != nil {
		return nil, 0, nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+c.apiToken)

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, 0, nil, fmt.Errorf("error connectant amb Cloudflare AI: %w", err)
	}
	defer resp.Body.Close()

	respBytes, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, resp.StatusCode, nil, err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, resp.StatusCode, respBytes, parseCFError(resp.StatusCode, respBytes)
	}

	var parsed struct {
		Choices []struct {
			Message struct {
				Content string `json:"content"`
			} `json:"message"`
		} `json:"choices"`
		Result struct {
			Response string `json:"response"`
		} `json:"result"`
	}
	if err := json.Unmarshal(respBytes, &parsed); err != nil {
		return nil, resp.StatusCode, respBytes, fmt.Errorf("resposta JSON no vàlida de Cloudflare AI: %w", err)
	}

	var text string
	if len(parsed.Choices) > 0 {
		text = parsed.Choices[0].Message.Content
	} else if parsed.Result.Response != "" {
		text = parsed.Result.Response
	}

	clean := stripMarkdownFences(text)
	if clean == "" {
		return nil, resp.StatusCode, respBytes, fmt.Errorf("resposta buida de Cloudflare AI")
	}
	if !json.Valid([]byte(clean)) {
		return nil, resp.StatusCode, respBytes, fmt.Errorf("la resposta de Cloudflare AI no és JSON vàlid")
	}
	return json.RawMessage(clean), resp.StatusCode, respBytes, nil
}

// StreamChat calls Cloudflare Workers AI /ai/v1/chat/completions with streaming and OpenAI tool calling support.
func (c *CloudflareClient) StreamChat(
	ctx context.Context,
	model string,
	messages []CFMessage,
	tools []gemini.ToolDeclaration,
	onDelta func(text string) error,
) (*StreamRoundResult, error) {
	if !c.IsConfigured() {
		return nil, ErrCloudflareNotConfigured
	}
	cleanModel := strings.TrimSpace(model)
	if cleanModel == "" {
		return nil, fmt.Errorf("model Cloudflare AI no configurat")
	}

	var openAITools []cfOpenAITool
	for _, t := range tools {
		openAITools = append(openAITools, cfOpenAITool{
			Type: "function",
			Function: cfOpenAIFunction{
				Name:        t.Name,
				Description: t.Description,
				Parameters:  t.Parameters,
			},
		})
	}

	reqBody := cfChatRequest{
		Model:     cleanModel,
		Messages:  messages,
		Tools:     openAITools,
		Stream:    true,
		MaxTokens: 2048,
	}
	payload, err := json.Marshal(reqBody)
	if err != nil {
		return nil, err
	}

	streamCtx := ctx
	var cancel context.CancelFunc
	if _, hasDeadline := ctx.Deadline(); !hasDeadline {
		streamCtx, cancel = context.WithTimeout(ctx, 5*time.Minute)
		defer cancel()
	}

	req, err := http.NewRequestWithContext(streamCtx, http.MethodPost, c.completionsURL(), bytes.NewReader(payload))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "text/event-stream")
	req.Header.Set("Authorization", "Bearer "+c.apiToken)

	startedAt := time.Now()
	resp, err := c.streamHTTPClient().Do(req)
	if err != nil {
		log.Printf("cloudflare stream connect error model=%s err=%v", cleanModel, err)
		return nil, fmt.Errorf("error connectant amb Cloudflare AI: %w", err)
	}
	defer resp.Body.Close()

	contentType := resp.Header.Get("Content-Type")
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		cfErr := parseCFError(resp.StatusCode, body)
		log.Printf("cloudflare stream error model=%s status=%d err=%v", cleanModel, resp.StatusCode, cfErr)
		return nil, cfErr
	}

	result := &StreamRoundResult{}

	// Non-SSE JSON fallback
	if strings.Contains(strings.ToLower(contentType), "application/json") {
		body, err := io.ReadAll(io.LimitReader(resp.Body, 8*1024*1024))
		if err != nil {
			log.Printf("cloudflare non-sse error model=%s status=%d err=%v", cleanModel, resp.StatusCode, err)
			return nil, fmt.Errorf("error llegint resposta JSON de Cloudflare AI: %w", err)
		}
		var parsed struct {
			Choices []struct {
				Message struct {
					Content   cfFlexString `json:"content"`
					ToolCalls []CFToolCall `json:"tool_calls"`
				} `json:"message"`
			} `json:"choices"`
		}
		if err := json.Unmarshal(body, &parsed); err != nil {
			log.Printf("cloudflare non-sse error model=%s status=%d err=%v", cleanModel, resp.StatusCode, err)
			return nil, fmt.Errorf("error parsejant JSON de Cloudflare AI: %w", err)
		}
		if len(parsed.Choices) > 0 {
			msg := parsed.Choices[0].Message
			for _, tc := range msg.ToolCalls {
				if tc.Function.Name == "" {
					continue
				}
				result.ToolCalls = append(result.ToolCalls, gemini.FunctionCall{
					ID:        tc.ID,
					Name:      tc.Function.Name,
					Arguments: normalizeJSONArgsString(tc.Function.Arguments),
				})
			}
			msgContent := string(msg.Content)
			if len(result.ToolCalls) == 0 && msgContent != "" {
				result.FullText = msgContent
				if onDelta != nil {
					if err := onDelta(msgContent); err != nil {
						return nil, err
					}
				}
			}
		}
		log.Printf("cloudflare non-sse ok model=%s status=%d text_len=%d tool_calls=%d elapsed=%s",
			cleanModel, resp.StatusCode, len(result.FullText), len(result.ToolCalls), time.Since(startedAt).Round(time.Millisecond))
		return result, nil
	}

	type partialCall struct {
		id      string
		name    string
		argsBuf strings.Builder
	}
	callsByIdx := map[int]*partialCall{}
	callIdxOrder := make([]int, 0)
	var fullText strings.Builder
	eventCount := 0

	scanner := bufio.NewScanner(resp.Body)
	scanner.Buffer(make([]byte, 64*1024), 1024*1024)

	streamDone := false
	for scanner.Scan() {
		line := strings.TrimRight(scanner.Text(), "\r")
		if line == "" || strings.HasPrefix(line, ":") || strings.HasPrefix(line, "event:") {
			continue
		}
		if !strings.HasPrefix(line, "data:") {
			continue
		}
		data := strings.TrimSpace(strings.TrimPrefix(line, "data:"))
		if data == "" {
			continue
		}
		if data == "[DONE]" {
			streamDone = true
			break
		}

		var chunk struct {
			Choices []struct {
				Delta struct {
					Content   cfFlexString `json:"content"`
					ToolCalls []struct {
						Index    int    `json:"index"`
						ID       string `json:"id"`
						Type     string `json:"type"`
						Function struct {
							Name      string       `json:"name"`
							Arguments cfFlexString `json:"arguments"`
						} `json:"function"`
					} `json:"tool_calls"`
				} `json:"delta"`
				FinishReason *string `json:"finish_reason"`
			} `json:"choices"`
			Error *struct {
				Message string `json:"message"`
			} `json:"error"`
		}

		if err := json.Unmarshal([]byte(data), &chunk); err != nil {
			continue
		}
		eventCount++
		if chunk.Error != nil && chunk.Error.Message != "" {
			cfErr := fmt.Errorf("error stream Cloudflare AI: %s", chunk.Error.Message)
			log.Printf("cloudflare sse error model=%s status=%d events=%d elapsed=%s err=%v",
				cleanModel, resp.StatusCode, eventCount, time.Since(startedAt).Round(time.Millisecond), cfErr)
			return nil, cfErr
		}
		if len(chunk.Choices) == 0 {
			continue
		}

		delta := chunk.Choices[0].Delta
		deltaContent := string(delta.Content)
		if deltaContent != "" {
			fullText.WriteString(deltaContent)
			if onDelta != nil {
				if err := onDelta(deltaContent); err != nil {
					return nil, err
				}
			}
		}

		for _, tc := range delta.ToolCalls {
			pc, exists := callsByIdx[tc.Index]
			if !exists {
				pc = &partialCall{}
				callsByIdx[tc.Index] = pc
				callIdxOrder = append(callIdxOrder, tc.Index)
			}
			if tc.ID != "" {
				pc.id = tc.ID
			}
			if tc.Function.Name != "" {
				pc.name += tc.Function.Name
			}
			if argsChunk := string(tc.Function.Arguments); argsChunk != "" {
				pc.argsBuf.WriteString(argsChunk)
			}
		}
	}

	if !streamDone {
		if err := scanner.Err(); err != nil {
			log.Printf("cloudflare sse error model=%s status=%d events=%d elapsed=%s err=%v",
				cleanModel, resp.StatusCode, eventCount, time.Since(startedAt).Round(time.Millisecond), err)
			return nil, fmt.Errorf("error llegint stream SSE de Cloudflare AI: %w", err)
		}
	}

	for _, idx := range callIdxOrder {
		pc := callsByIdx[idx]
		if pc.name == "" {
			continue
		}
		callID := pc.id
		if callID == "" {
			callID = fmt.Sprintf("cf_call_%d", idx)
		}
		result.ToolCalls = append(result.ToolCalls, gemini.FunctionCall{
			ID:        callID,
			Name:      pc.name,
			Arguments: normalizeJSONArgsString(pc.argsBuf.String()),
		})
	}
	result.FullText = fullText.String()
	log.Printf("cloudflare sse ok model=%s status=%d events=%d text_len=%d tool_calls=%d elapsed=%s",
		cleanModel, resp.StatusCode, eventCount, len(result.FullText), len(result.ToolCalls), time.Since(startedAt).Round(time.Millisecond))
	return result, nil
}

func normalizeJSONArgsString(s string) json.RawMessage {
	trimmed := strings.TrimSpace(s)
	if trimmed == "" || !json.Valid([]byte(trimmed)) {
		return json.RawMessage(`{}`)
	}
	return json.RawMessage(trimmed)
}

func stripMarkdownFences(s string) string {
	trimmed := strings.TrimSpace(s)
	if strings.HasPrefix(trimmed, "```") {
		if idx := strings.Index(trimmed, "\n"); idx != -1 {
			trimmed = trimmed[idx+1:]
		}
		trimmed = strings.TrimSuffix(trimmed, "```")
		trimmed = strings.TrimSpace(trimmed)
	}
	return trimmed
}
