package gemini

import (
	"bufio"
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"strings"
	"time"
)

const defaultBaseURL = "https://generativelanguage.googleapis.com/v1beta"

var ErrNotConfigured = errors.New("GEMINI_API_KEY no configurada al servidor")

// InlineData represents base64-encoded binary media passed to Gemini.
type InlineData struct {
	MimeType string `json:"mimeType"`
	Data     string `json:"data"`
}

// Part represents a text or inlineData part in a user input block.
type Part struct {
	Text       string      `json:"text,omitempty"`
	InlineData *InlineData `json:"inlineData,omitempty"`
}

// NewTextPart builds a text Part.
func NewTextPart(text string) Part {
	return Part{Text: text}
}

// NewImagePart builds a base64-encoded inlineData Part.
func NewImagePart(mimeType string, data []byte) Part {
	return Part{
		InlineData: &InlineData{
			MimeType: mimeType,
			Data:     base64.StdEncoding.EncodeToString(data),
		},
	}
}

// NewFilePart builds a base64-encoded inlineData Part for documents such as PDF.
func NewFilePart(mimeType string, data []byte) Part {
	return Part{
		InlineData: &InlineData{
			MimeType: mimeType,
			Data:     base64.StdEncoding.EncodeToString(data),
		},
	}
}

// ToolDeclaration represents a function tool formatted for the Gemini Interactions API.
type ToolDeclaration struct {
	Type        string          `json:"type"`
	Name        string          `json:"name"`
	Description string          `json:"description,omitempty"`
	Parameters  json.RawMessage `json:"parameters,omitempty"`
}

// StepContentPart represents a text or media block inside a step_list item or function_result.
type StepContentPart struct {
	Type     string `json:"type"`
	Text     string `json:"text,omitempty"`
	MimeType string `json:"mime_type,omitempty"`
	Data     string `json:"data,omitempty"`
}

// StepInput represents one step in a step_list input array for the Interactions API.
type StepInput struct {
	Type    string            `json:"type"`
	Content []StepContentPart `json:"content"`
}

// NewTextStep builds a StepInput containing a single text block ("user_input" or "model_output").
func NewTextStep(stepType, text string) StepInput {
	return StepInput{
		Type:    stepType,
		Content: []StepContentPart{{Type: "text", Text: text}},
	}
}

// FunctionResultInput returns a tool execution result back to an interaction.
type FunctionResultInput struct {
	Type   string            `json:"type"`
	Name   string            `json:"name"`
	CallID string            `json:"call_id"`
	Result []StepContentPart `json:"result"`
}

// NewFunctionResultStep serializes a tool payload into a function_result step.
func NewFunctionResultStep(callID, name string, payload any) (FunctionResultInput, error) {
	var text string
	switch v := payload.(type) {
	case string:
		text = v
	default:
		b, err := json.Marshal(v)
		if err != nil {
			return FunctionResultInput{}, err
		}
		text = string(b)
	}
	return FunctionResultInput{
		Type:   "function_result",
		Name:   name,
		CallID: callID,
		Result: []StepContentPart{{Type: "text", Text: text}},
	}, nil
}

// FunctionCall represents a tool invocation emitted by Gemini.
type FunctionCall struct {
	ID        string          `json:"id"`
	Name      string          `json:"name"`
	Arguments json.RawMessage `json:"arguments"`
}

// InteractionStreamRequest configures a streaming Interactions API call.
type InteractionStreamRequest struct {
	Model                 string
	SystemInstruction     string
	Input                 any
	PreviousInteractionID string
	Tools                 []ToolDeclaration
	Store                 *bool
}

// InteractionStreamResult summarizes the output of one streaming interaction round.
type InteractionStreamResult struct {
	InteractionID string
	FullText      string
	ToolCalls     []FunctionCall
}

// Client calls the Google Gemini Interactions REST API (v1beta/interactions).
type Client struct {
	apiKey     string
	baseURL    string
	httpClient *http.Client
	retryDelay time.Duration
}

// NewClient creates a Gemini Client using the default v1beta endpoint.
func NewClient(apiKey string) *Client {
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.ResponseHeaderTimeout = 90 * time.Second
	return &Client{
		apiKey:  strings.TrimSpace(apiKey),
		baseURL: defaultBaseURL,
		httpClient: &http.Client{
			Timeout:   120 * time.Second,
			Transport: transport,
		},
		retryDelay: 500 * time.Millisecond,
	}
}

func (c *Client) streamHTTPClient() *http.Client {
	clone := *c.httpClient
	clone.Timeout = 0
	return &clone
}

// NewClientWithBaseURL creates a Gemini Client with a custom endpoint (useful for tests).
func NewClientWithBaseURL(apiKey, baseURL string) *Client {
	c := NewClient(apiKey)
	if clean := strings.TrimRight(strings.TrimSpace(baseURL), "/"); clean != "" {
		c.baseURL = clean
	}
	return c
}

// NewClientWithHTTPClient creates a Gemini Client with a custom http.Client (useful for tests).
func NewClientWithHTTPClient(apiKey, baseURL string, httpClient *http.Client) *Client {
	c := NewClientWithBaseURL(apiKey, baseURL)
	c.retryDelay = 0
	if httpClient != nil {
		c.httpClient = httpClient
	}
	return c
}

func isRetriableStatus(statusCode int) bool {
	switch statusCode {
	case http.StatusTooManyRequests,
		http.StatusInternalServerError,
		http.StatusBadGateway,
		http.StatusServiceUnavailable,
		http.StatusGatewayTimeout:
		return true
	default:
		return false
	}
}

func isModelFallbackStatus(statusCode int) bool {
	return statusCode == http.StatusNotFound || isRetriableStatus(statusCode)
}

func modelFallbackChain(primary string) []string {
	var extras []string
	if strings.Contains(strings.ToLower(primary), "lite") {
		extras = []string{"gemini-3.1-flash-lite", "gemini-flash-lite-latest", "gemini-3-flash-preview"}
	} else {
		extras = []string{"gemini-3-flash-preview", "gemini-3.1-flash-lite", "gemini-flash-lite-latest"}
	}
	chain := make([]string, 0, len(extras)+1)
	seen := make(map[string]bool, len(extras)+1)
	for _, m := range append([]string{primary}, extras...) {
		if m != "" && !seen[m] {
			seen[m] = true
			chain = append(chain, m)
		}
	}
	return chain
}

func sleepWithContext(ctx context.Context, d time.Duration) error {
	if d <= 0 {
		return nil
	}
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}

// IsConfigured reports whether an API key is configured.
func (c *Client) IsConfigured() bool {
	return c != nil && c.apiKey != ""
}

// NormalizeJSONSchema converts uppercase Gemini schema types ("OBJECT", "STRING", ...) to lowercase JSON Schema types.
func NormalizeJSONSchema(raw json.RawMessage) (json.RawMessage, error) {
	if len(bytes.TrimSpace(raw)) == 0 {
		return nil, nil
	}
	var node any
	if err := json.Unmarshal(raw, &node); err != nil {
		return nil, fmt.Errorf("esquema JSON no vàlid: %w", err)
	}
	normalizeSchemaNode(node)
	out, err := json.Marshal(node)
	if err != nil {
		return nil, err
	}
	return json.RawMessage(out), nil
}

func normalizeSchemaNode(v any) {
	switch typed := v.(type) {
	case map[string]any:
		if t, ok := typed["type"].(string); ok {
			typed["type"] = strings.ToLower(strings.TrimSpace(t))
		}
		for _, child := range typed {
			normalizeSchemaNode(child)
		}
	case []any:
		for _, item := range typed {
			normalizeSchemaNode(item)
		}
	}
}

// BuildFunctionToolsFromDeclarations converts a JSON array of tool declarations into Interactions API function tools.
func BuildFunctionToolsFromDeclarations(raw json.RawMessage) ([]ToolDeclaration, error) {
	var decls []struct {
		Name        string          `json:"name"`
		Description string          `json:"description"`
		Parameters  json.RawMessage `json:"parameters"`
	}
	if err := json.Unmarshal(raw, &decls); err != nil {
		return nil, fmt.Errorf("error parsejant declaracions d'eines: %w", err)
	}

	tools := make([]ToolDeclaration, 0, len(decls))
	for _, d := range decls {
		normParams, err := NormalizeJSONSchema(d.Parameters)
		if err != nil {
			return nil, fmt.Errorf("error normalitzant paràmetres d'eina %s: %w", d.Name, err)
		}
		tools = append(tools, ToolDeclaration{
			Type:        "function",
			Name:        d.Name,
			Description: d.Description,
			Parameters:  normParams,
		})
	}
	return tools, nil
}

type interactionInputItem struct {
	Type     string `json:"type"`
	Text     string `json:"text,omitempty"`
	MimeType string `json:"mime_type,omitempty"`
	Data     string `json:"data,omitempty"`
}

type interactionResponseFormat struct {
	Type     string          `json:"type"`
	MimeType string          `json:"mime_type"`
	Schema   json.RawMessage `json:"schema,omitempty"`
}

type interactionRequest struct {
	Model                 string                     `json:"model"`
	SystemInstruction     string                     `json:"system_instruction,omitempty"`
	Input                 any                        `json:"input"`
	PreviousInteractionID string                     `json:"previous_interaction_id,omitempty"`
	Tools                 []ToolDeclaration          `json:"tools,omitempty"`
	ResponseFormat        *interactionResponseFormat `json:"response_format,omitempty"`
	Stream                bool                       `json:"stream,omitempty"`
	Store                 *bool                      `json:"store,omitempty"`
}

type interactionItem struct {
	Type      string          `json:"type"`
	ID        string          `json:"id,omitempty"`
	CallID    string          `json:"call_id,omitempty"`
	Text      string          `json:"text,omitempty"`
	Name      string          `json:"name,omitempty"`
	Arguments json.RawMessage `json:"arguments,omitempty"`
	Args      json.RawMessage `json:"args,omitempty"`
	Content   any             `json:"content,omitempty"`
}

type interactionResponse struct {
	ID      string            `json:"id"`
	Status  string            `json:"status"`
	Steps   []interactionItem `json:"steps"`
	Outputs []interactionItem `json:"outputs"`
	Error   *struct {
		Code    any    `json:"code"`
		Message string `json:"message"`
	} `json:"error,omitempty"`
}

func cleanModelName(model string) (string, error) {
	clean := strings.TrimPrefix(strings.TrimSpace(model), "models/")
	if clean == "" {
		return "", fmt.Errorf("model Gemini no configurat")
	}
	return clean, nil
}

// GenerateStructuredJSON sends a stateless multimodal prompt to /v1beta/interactions and enforces response_format JSON schema.
func (c *Client) GenerateStructuredJSON(
	ctx context.Context,
	model string,
	systemPrompt string,
	userParts []Part,
	responseSchema json.RawMessage,
) (json.RawMessage, error) {
	if !c.IsConfigured() {
		return nil, ErrNotConfigured
	}
	cleanModel, err := cleanModelName(model)
	if err != nil {
		return nil, err
	}

	normSchema, err := NormalizeJSONSchema(responseSchema)
	if err != nil {
		return nil, err
	}

	inputItems := make([]interactionInputItem, 0, len(userParts))
	for _, p := range userParts {
		if p.InlineData != nil {
			itemType := "image"
			if strings.EqualFold(strings.TrimSpace(p.InlineData.MimeType), "application/pdf") {
				itemType = "document"
			}
			inputItems = append(inputItems, interactionInputItem{
				Type:     itemType,
				MimeType: p.InlineData.MimeType,
				Data:     p.InlineData.Data,
			})
		} else if p.Text != "" {
			inputItems = append(inputItems, interactionInputItem{
				Type: "text",
				Text: p.Text,
			})
		}
	}

	chain := modelFallbackChain(cleanModel)
	var lastErr error
	for i, modelName := range chain {
		raw, status, callErr := c.doStructuredAttempt(ctx, modelName, systemPrompt, inputItems, normSchema)
		if callErr == nil {
			return raw, nil
		}
		lastErr = callErr
		if i == 0 && isRetriableStatus(status) {
			if err := sleepWithContext(ctx, c.retryDelay); err != nil {
				return nil, lastErr
			}
			raw2, status2, callErr2 := c.doStructuredAttempt(ctx, modelName, systemPrompt, inputItems, normSchema)
			if callErr2 == nil {
				return raw2, nil
			}
			lastErr = callErr2
			status = status2
		}
		if !isModelFallbackStatus(status) {
			log.Printf("gemini structured error model=%s status=%d err=%v", modelName, status, lastErr)
			return nil, lastErr
		}
		if i+1 < len(chain) {
			log.Printf("gemini structured %s failed (HTTP %d); falling back to %s", modelName, status, chain[i+1])
		}
	}
	log.Printf("gemini structured exhausted chain=%v last_err=%v", chain, lastErr)
	return nil, lastErr
}

func (c *Client) doStructuredAttempt(
	ctx context.Context,
	cleanModel string,
	systemPrompt string,
	inputItems []interactionInputItem,
	normSchema json.RawMessage,
) (json.RawMessage, int, error) {
	storeFalse := false
	reqBody := interactionRequest{
		Model:             cleanModel,
		SystemInstruction: strings.TrimSpace(systemPrompt),
		Input:             inputItems,
		Store:             &storeFalse,
		ResponseFormat: &interactionResponseFormat{
			Type:     "text",
			MimeType: "application/json",
			Schema:   normSchema,
		},
	}

	payload, err := json.Marshal(reqBody)
	if err != nil {
		return nil, 0, err
	}

	endpoint := fmt.Sprintf("%s/interactions", c.baseURL)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(payload))
	if err != nil {
		return nil, 0, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("x-goog-api-key", c.apiKey)

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, 0, fmt.Errorf("error connectant amb Gemini Interactions API: %w", err)
	}
	defer resp.Body.Close()

	respBytes, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, resp.StatusCode, err
	}

	var parsed interactionResponse
	_ = json.Unmarshal(respBytes, &parsed)

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		if parsed.Error != nil && parsed.Error.Message != "" {
			return nil, resp.StatusCode, fmt.Errorf("error Gemini API (%d): %s", resp.StatusCode, parsed.Error.Message)
		}
		return nil, resp.StatusCode, fmt.Errorf("error Gemini API (HTTP %d): %s", resp.StatusCode, string(respBytes))
	}

	text := extractTextFromInteraction(&parsed)
	rawText := stripMarkdownFences(text)
	if rawText == "" {
		return nil, resp.StatusCode, fmt.Errorf("resposta buida de Gemini Interactions API")
	}
	if !json.Valid([]byte(rawText)) {
		return nil, resp.StatusCode, fmt.Errorf("la resposta de Gemini no és JSON vàlid")
	}
	return json.RawMessage(rawText), resp.StatusCode, nil
}

func extractTextFromInteraction(ir *interactionResponse) string {
	var sb strings.Builder
	collect := func(items []interactionItem) {
		for _, item := range items {
			if item.Type == "thought" {
				continue
			}
			if item.Text != "" && (item.Type == "" || item.Type == "text" || item.Type == "model_output") {
				sb.WriteString(item.Text)
				continue
			}
			if item.Content != nil {
				switch c := item.Content.(type) {
				case string:
					sb.WriteString(c)
				case []any:
					for _, sub := range c {
						if m, ok := sub.(map[string]any); ok {
							if txt, ok := m["text"].(string); ok {
								sb.WriteString(txt)
							}
						}
					}
				}
			}
		}
	}

	if len(ir.Outputs) > 0 {
		collect(ir.Outputs)
	}
	if sb.Len() == 0 && len(ir.Steps) > 0 {
		collect(ir.Steps)
	}
	return sb.String()
}

// StreamInteraction calls /v1beta/interactions with stream=true and emits incremental text chunks via onDelta.
func (c *Client) StreamInteraction(
	ctx context.Context,
	reqCfg InteractionStreamRequest,
	onDelta func(text string) error,
) (*InteractionStreamResult, error) {
	if !c.IsConfigured() {
		return nil, ErrNotConfigured
	}
	cleanModel, err := cleanModelName(reqCfg.Model)
	if err != nil {
		return nil, err
	}

	prevID := strings.TrimSpace(reqCfg.PreviousInteractionID)
	streamCtx := ctx
	var cancel context.CancelFunc
	if _, hasDeadline := ctx.Deadline(); !hasDeadline {
		streamCtx, cancel = context.WithTimeout(ctx, 5*time.Minute)
		defer cancel()
	}

	endpoint := fmt.Sprintf("%s/interactions?alt=sse", c.baseURL)
	openStream := func(modelName string) (*http.Response, error) {
		reqBody := interactionRequest{
			Model:                 modelName,
			SystemInstruction:     strings.TrimSpace(reqCfg.SystemInstruction),
			Input:                 reqCfg.Input,
			PreviousInteractionID: prevID,
			Tools:                 reqCfg.Tools,
			Stream:                true,
			Store:                 reqCfg.Store,
		}
		payload, err := json.Marshal(reqBody)
		if err != nil {
			return nil, err
		}
		req, err := http.NewRequestWithContext(streamCtx, http.MethodPost, endpoint, bytes.NewReader(payload))
		if err != nil {
			return nil, err
		}
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Accept", "text/event-stream")
		req.Header.Set("x-goog-api-key", c.apiKey)
		return c.streamHTTPClient().Do(req)
	}

	readStreamError := func(r *http.Response) error {
		body, _ := io.ReadAll(io.LimitReader(r.Body, 4096))
		var errResp interactionResponse
		if json.Unmarshal(body, &errResp) == nil && errResp.Error != nil && errResp.Error.Message != "" {
			return fmt.Errorf("error Gemini API (%d): %s", r.StatusCode, errResp.Error.Message)
		}
		return fmt.Errorf("error Gemini API (HTTP %d): %s", r.StatusCode, string(body))
	}

	chain := []string{cleanModel}
	if prevID == "" {
		chain = modelFallbackChain(cleanModel)
	}

	startedAt := time.Now()
	var resp *http.Response
	var lastErr error
	for i, modelName := range chain {
		r, doErr := openStream(modelName)
		if doErr != nil {
			log.Printf("gemini stream connect error model=%s err=%v", modelName, doErr)
			return nil, fmt.Errorf("error connectant amb Gemini Interactions API: %w", doErr)
		}
		if r.StatusCode >= 200 && r.StatusCode < 300 {
			resp = r
			cleanModel = modelName
			break
		}
		status := r.StatusCode
		lastErr = readStreamError(r)
		r.Body.Close()

		if i == 0 && isRetriableStatus(status) {
			if err := sleepWithContext(streamCtx, c.retryDelay); err != nil {
				return nil, lastErr
			}
			r2, doErr2 := openStream(modelName)
			if doErr2 != nil {
				log.Printf("gemini stream connect error model=%s err=%v", modelName, doErr2)
				return nil, fmt.Errorf("error connectant amb Gemini Interactions API: %w", doErr2)
			}
			if r2.StatusCode >= 200 && r2.StatusCode < 300 {
				resp = r2
				cleanModel = modelName
				break
			}
			status = r2.StatusCode
			lastErr = readStreamError(r2)
			r2.Body.Close()
		}
		if !isModelFallbackStatus(status) {
			log.Printf("gemini stream error model=%s status=%d err=%v", modelName, status, lastErr)
			return nil, lastErr
		}
		if i+1 < len(chain) {
			log.Printf("gemini stream %s failed (HTTP %d); falling back to %s", modelName, status, chain[i+1])
		}
	}
	if resp == nil {
		log.Printf("gemini stream exhausted chain=%v last_err=%v", chain, lastErr)
		return nil, lastErr
	}
	defer resp.Body.Close()

	contentType := resp.Header.Get("Content-Type")

	result := &InteractionStreamResult{}
	var fullText strings.Builder
	seenCalls := map[string]FunctionCall{}
	callOrder := make([]string, 0)
	stepIndexCallKey := map[int]string{}
	stepIndexArgBuf := map[int]*strings.Builder{}
	stepIndexType := map[int]string{}
	var lastInteraction *interactionResponse
	eventCount := 0
	lastEventType := ""

	recordCall := func(fc FunctionCall) string {
		if fc.Name == "" {
			return ""
		}
		key := fc.ID
		if key == "" {
			key = fc.Name + ":" + string(fc.Arguments)
		}
		if len(fc.Arguments) == 0 {
			fc.Arguments = json.RawMessage(`{}`)
		}
		if _, exists := seenCalls[key]; !exists {
			callOrder = append(callOrder, key)
		}
		seenCalls[key] = fc
		return key
	}

	collectItemCalls := func(items []interactionItem) {
		for _, item := range items {
			if item.Type == "function_call" {
				recordCall(toFunctionCall(item))
				continue
			}
			if item.Type == "model_output" {
				blocks, ok := item.Content.([]any)
				if !ok {
					continue
				}
				for _, rawBlock := range blocks {
					m, ok := rawBlock.(map[string]any)
					if !ok {
						continue
					}
					if t, _ := m["type"].(string); t != "function_call" {
						continue
					}
					if b, err := json.Marshal(m); err == nil {
						var nested interactionItem
						if json.Unmarshal(b, &nested) == nil {
							recordCall(toFunctionCall(nested))
						}
					}
				}
			}
		}
	}

	// Non-SSE JSON fallback in case the server returns application/json directly.
	if strings.Contains(strings.ToLower(contentType), "application/json") {
		body, err := io.ReadAll(io.LimitReader(resp.Body, 8*1024*1024))
		if err != nil {
			return nil, fmt.Errorf("error llegint resposta JSON de Gemini: %w", err)
		}
		var ir interactionResponse
		if err := json.Unmarshal(body, &ir); err != nil {
			return nil, fmt.Errorf("error parsejant resposta JSON de Gemini: %w", err)
		}
		result.InteractionID = ir.ID
		collectItemCalls(ir.Steps)
		collectItemCalls(ir.Outputs)
		if len(callOrder) == 0 {
			if text := extractTextFromInteraction(&ir); text != "" {
				fullText.WriteString(text)
				if onDelta != nil {
					if err := onDelta(text); err != nil {
						return nil, err
					}
				}
			}
		}
		result.FullText = fullText.String()
		for _, key := range callOrder {
			result.ToolCalls = append(result.ToolCalls, seenCalls[key])
		}
		log.Printf("gemini non-sse ok model=%s status=%d content_type=%q text_len=%d tool_calls=%d elapsed=%s",
			cleanModel, resp.StatusCode, contentType, len(result.FullText), len(result.ToolCalls), time.Since(startedAt).Round(time.Millisecond))
		return result, nil
	}

	processEvent := func(eventName string, dataStr string) (bool, error) {
		trimmed := strings.TrimSpace(dataStr)
		if trimmed == "" {
			return false, nil
		}
		if trimmed == "[DONE]" {
			return true, nil
		}

		var ev struct {
			EventType     string               `json:"event_type"`
			InteractionID string               `json:"interaction_id,omitempty"`
			Status        string               `json:"status,omitempty"`
			Index         *int                 `json:"index,omitempty"`
			Interaction   *interactionResponse `json:"interaction"`
			Step          *interactionItem     `json:"step"`
			Content       *interactionItem     `json:"content"`
			Delta         *struct {
				Type           string          `json:"type"`
				Text           string          `json:"text"`
				ID             string          `json:"id"`
				Name           string          `json:"name"`
				Arguments      json.RawMessage `json:"arguments"`
				Args           json.RawMessage `json:"args"`
				ArgumentsDelta string          `json:"arguments_delta,omitempty"`
			} `json:"delta"`
			Error *struct {
				Message string `json:"message"`
			} `json:"error"`
		}

		if err := json.Unmarshal([]byte(trimmed), &ev); err != nil {
			return false, nil
		}

		evType := ev.EventType
		if evType == "" {
			evType = eventName
		}
		eventCount++
		if evType != "" {
			lastEventType = evType
		}

		if evType == "error" || evType == "interaction.failed" {
			if ev.Error != nil && ev.Error.Message != "" {
				return false, fmt.Errorf("error stream Gemini: %s", ev.Error.Message)
			}
			return false, fmt.Errorf("error desconegut durant el stream de Gemini")
		}

		if ev.InteractionID != "" && result.InteractionID == "" {
			result.InteractionID = ev.InteractionID
		}

		if ev.Interaction != nil {
			lastInteraction = ev.Interaction
			if ev.Interaction.ID != "" {
				result.InteractionID = ev.Interaction.ID
			}
			collectItemCalls(ev.Interaction.Steps)
			collectItemCalls(ev.Interaction.Outputs)
		}

		if ev.Step != nil {
			if ev.Index != nil && ev.Step.Type != "" {
				stepIndexType[*ev.Index] = ev.Step.Type
			}
			if ev.Step.Type == "function_call" {
				fc := toFunctionCall(*ev.Step)
				if ev.Index != nil {
					if len(ev.Step.Arguments) == 0 && len(ev.Step.Args) == 0 {
						if buf := stepIndexArgBuf[*ev.Index]; buf != nil && buf.Len() > 0 {
							fc.Arguments = normalizeRawArguments(json.RawMessage(buf.String()))
						}
					}
				}
				if key := recordCall(fc); key != "" && ev.Index != nil {
					stepIndexCallKey[*ev.Index] = key
				}
			}
		}
		if ev.Content != nil && ev.Content.Type == "function_call" {
			recordCall(toFunctionCall(*ev.Content))
		}

		if ev.Delta != nil {
			if ev.Delta.Type == "text" && ev.Delta.Text != "" {
				isThought := ev.Index != nil && stepIndexType[*ev.Index] == "thought"
				if !isThought {
					fullText.WriteString(ev.Delta.Text)
					if onDelta != nil {
						if err := onDelta(ev.Delta.Text); err != nil {
							return false, err
						}
					}
				}
			} else if ev.Delta.Type == "arguments_delta" || ev.Delta.ArgumentsDelta != "" {
				stepIdx := -1
				if ev.Index != nil {
					stepIdx = *ev.Index
				}
				buf := stepIndexArgBuf[stepIdx]
				if buf == nil {
					buf = &strings.Builder{}
					stepIndexArgBuf[stepIdx] = buf
				}
				buf.WriteString(ev.Delta.ArgumentsDelta)
				if key, ok := stepIndexCallKey[stepIdx]; ok {
					rawArg := strings.TrimSpace(buf.String())
					if json.Valid([]byte(rawArg)) {
						fc := seenCalls[key]
						fc.Arguments = normalizeRawArguments(json.RawMessage(rawArg))
						seenCalls[key] = fc
					}
				}
			} else if ev.Delta.Type == "function_call" && ev.Delta.Name != "" {
				args := ev.Delta.Arguments
				if len(args) == 0 {
					args = ev.Delta.Args
				}
				key := recordCall(FunctionCall{
					ID:        ev.Delta.ID,
					Name:      ev.Delta.Name,
					Arguments: normalizeRawArguments(args),
				})
				if key != "" && ev.Index != nil {
					stepIndexCallKey[*ev.Index] = key
				}
			}
		}

		if evType == "interaction.complete" || evType == "interaction.completed" || evType == "interaction.cancelled" {
			return true, nil
		}
		return false, nil
	}

	scanner := bufio.NewScanner(resp.Body)
	scanner.Buffer(make([]byte, 64*1024), 1024*1024)

	var currentEvent string
	var dataLines []string

	flush := func() (bool, error) {
		if len(dataLines) == 0 {
			currentEvent = ""
			return false, nil
		}
		done, err := processEvent(currentEvent, strings.Join(dataLines, "\n"))
		currentEvent = ""
		dataLines = dataLines[:0]
		return done, err
	}

	streamDone := false
	for scanner.Scan() {
		line := strings.TrimRight(scanner.Text(), "\r")
		if line == "" {
			done, err := flush()
			if err != nil {
				return nil, err
			}
			if done {
				streamDone = true
				break
			}
			continue
		}
		if strings.HasPrefix(line, ":") {
			continue
		}
		if strings.HasPrefix(line, "event:") {
			currentEvent = strings.TrimSpace(strings.TrimPrefix(line, "event:"))
			continue
		}
		if strings.HasPrefix(line, "data:") {
			dataVal := strings.TrimSpace(strings.TrimPrefix(line, "data:"))
			if dataVal == "[DONE]" {
				if _, err := flush(); err != nil {
					return nil, err
				}
				streamDone = true
				break
			}
			dataLines = append(dataLines, dataVal)
		}
	}
	if !streamDone {
		if err := scanner.Err(); err != nil {
			log.Printf("gemini sse error model=%s status=%d content_type=%q events=%d last_event=%q elapsed=%s err=%v",
				cleanModel, resp.StatusCode, contentType, eventCount, lastEventType, time.Since(startedAt).Round(time.Millisecond), err)
			return nil, fmt.Errorf("error llegint stream SSE de Gemini: %w", err)
		}
		if _, err := flush(); err != nil {
			return nil, err
		}
	}

	for idx, key := range stepIndexCallKey {
		buf := stepIndexArgBuf[idx]
		if buf == nil || buf.Len() == 0 {
			continue
		}
		fc := seenCalls[key]
		if len(fc.Arguments) == 0 || string(fc.Arguments) == "{}" {
			fc.Arguments = normalizeRawArguments(json.RawMessage(buf.String()))
			seenCalls[key] = fc
		}
	}

	if fullText.Len() == 0 && len(callOrder) == 0 && lastInteraction != nil {
		if fallback := extractTextFromInteraction(lastInteraction); fallback != "" {
			fullText.WriteString(fallback)
			if onDelta != nil {
				if err := onDelta(fallback); err != nil {
					return nil, err
				}
			}
		}
	}

	result.FullText = fullText.String()
	for _, key := range callOrder {
		result.ToolCalls = append(result.ToolCalls, seenCalls[key])
	}
	log.Printf("gemini sse ok model=%s status=%d content_type=%q events=%d last_event=%q text_len=%d tool_calls=%d elapsed=%s",
		cleanModel, resp.StatusCode, contentType, eventCount, lastEventType, len(result.FullText), len(result.ToolCalls), time.Since(startedAt).Round(time.Millisecond))
	return result, nil
}

func toFunctionCall(item interactionItem) FunctionCall {
	id := item.ID
	if id == "" {
		id = item.CallID
	}
	args := item.Arguments
	if len(args) == 0 {
		args = item.Args
	}
	return FunctionCall{
		ID:        id,
		Name:      item.Name,
		Arguments: normalizeRawArguments(args),
	}
}

func normalizeRawArguments(raw json.RawMessage) json.RawMessage {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 {
		return json.RawMessage(`{}`)
	}
	// If the model/SDK encoded arguments as a JSON string, unwrap it
	if trimmed[0] == '"' {
		var unquoted string
		if err := json.Unmarshal(trimmed, &unquoted); err == nil && json.Valid([]byte(unquoted)) {
			return json.RawMessage(unquoted)
		}
	}
	return trimmed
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
