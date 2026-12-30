package chat

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"recomp/backend/internal/ai"
	"recomp/backend/internal/gemini"
	"recomp/backend/internal/settings"
)

const maxToolRounds = 5
const contextMessageLimit = 24

// StreamEmitter emits named SSE events to the HTTP response stream.
type StreamEmitter func(eventName string, data any) error

// Service orchestrates Coach sessions, prompts, tool calling loops, and multi-provider streaming.
type Service struct {
	repo          *Repository
	settingsRepo  *settings.Repository
	toolExec      *ToolExecutor
	aiRouter      *ai.Router
	consensusLogs ai.ConsensusLogRecorder
	assetsDir     string
}

// NewService creates a chat Service.
func NewService(
	repo *Repository,
	settingsRepo *settings.Repository,
	toolExec *ToolExecutor,
	aiRouter *ai.Router,
	assetsDir string,
) *Service {
	return &Service{
		repo:         repo,
		settingsRepo: settingsRepo,
		toolExec:     toolExec,
		aiRouter:     aiRouter,
		assetsDir:    assetsDir,
	}
}

// ConfigureConsensusLogs attaches persistent storage for Coach AI debate transcripts.
func (s *Service) ConfigureConsensusLogs(store ai.ConsensusLogRecorder) {
	s.consensusLogs = store
}

func (s *Service) ListSessions(ctx context.Context, userID string) ([]ChatSession, error) {
	return s.repo.ListSessions(ctx, userID, 30)
}

func (s *Service) CreateSession(ctx context.Context, userID, title string) (*ChatSession, error) {
	return s.repo.CreateSession(ctx, userID, title)
}

func (s *Service) DeleteSession(ctx context.Context, userID, sessionID string) error {
	return s.repo.DeleteSession(ctx, userID, sessionID)
}

func (s *Service) ListMessages(ctx context.Context, userID, sessionID string) ([]ChatMessage, error) {
	if _, err := s.repo.GetSession(ctx, userID, sessionID); err != nil {
		return nil, err
	}
	return s.repo.ListMessages(ctx, userID, sessionID, 100)
}

func summarizeTitle(content string) string {
	clean := strings.Join(strings.Fields(strings.TrimSpace(content)), " ")
	runes := []rune(clean)
	if len(runes) > 54 {
		return string(runes[:51]) + "..."
	}
	if clean == "" {
		return "Nova conversa"
	}
	return clean
}

func shouldSkipRetryInsert(history []ChatMessage, cleanContent, targetProvider string) bool {
	for i := len(history) - 1; i >= 0; i-- {
		m := history[i]
		if m.Role == "user" {
			return strings.TrimSpace(m.Content) == cleanContent
		}
		if m.Role == "assistant" {
			if targetProvider == "" || m.Provider == targetProvider {
				return false
			}
		}
	}
	return false
}

func buildProviderHistory(history []ChatMessage, provider string) []ChatMessage {
	filtered := make([]ChatMessage, 0, len(history))
	for _, m := range history {
		if m.Role == "user" {
			filtered = append(filtered, m)
			continue
		}
		if m.Role == "assistant" && (m.Provider == "" || m.Provider == ProviderConsensus || m.Provider == provider) {
			filtered = append(filtered, m)
		}
	}
	return filtered
}

// StreamMessage saves the user message, runs Gemini and/or Cloudflare Coach loops, streams deltas, and persists replies.
func (s *Service) StreamMessage(
	ctx context.Context,
	userID, sessionID, userContent string,
	retry bool,
	targetProvider string,
	emit StreamEmitter,
) error {
	if s.aiRouter == nil {
		return gemini.ErrNotConfigured
	}
	cleanContent := strings.TrimSpace(userContent)
	if cleanContent == "" {
		return fmt.Errorf("el missatge no pot estar buit")
	}

	sess, err := s.repo.GetSession(ctx, userID, sessionID)
	if err != nil {
		return err
	}

	userCfg, err := s.settingsRepo.GetSettings(ctx, userID)
	if err != nil {
		return err
	}

	cleanTarget := strings.ToLower(strings.TrimSpace(targetProvider))
	var providers []string
	aiMode := ai.NormalizeMode(userCfg.AIMode)
	if cleanTarget != "" {
		if cleanTarget != ai.ProviderGemini && cleanTarget != ai.ProviderCloudflare {
			return fmt.Errorf("proveïdor d'IA no vàlid: %s", targetProvider)
		}
		providers, err = s.aiRouter.ResolveProviders(cleanTarget)
		if err != nil {
			return err
		}
	} else {
		providers, err = s.aiRouter.ResolveProviders(aiMode)
		if err != nil {
			return err
		}
	}

	historyBefore, _ := s.repo.ListMessages(ctx, userID, sessionID, 6)
	skipInsert := retry && shouldSkipRetryInsert(historyBefore, cleanContent, cleanTarget)
	if !skipInsert {
		if _, err := s.repo.InsertMessage(ctx, sessionID, userID, "user", "", cleanContent, nil); err != nil {
			return err
		}
	}

	sessionTitle := sess.Title
	if sessionTitle == "Nova conversa" {
		sessionTitle = summarizeTitle(cleanContent)
		_ = s.repo.UpdateSessionTitle(ctx, userID, sessionID, sessionTitle)
	} else {
		_ = s.repo.TouchSession(ctx, userID, sessionID)
	}

	promptRaw, err := os.ReadFile(filepath.Join(s.assetsDir, "prompts", "coach_chat.txt"))
	if err != nil {
		return fmt.Errorf("error carregant prompt coach_chat.txt: %w", err)
	}
	systemPrompt := strings.ReplaceAll(string(promptRaw), "{{USER_CONTEXT}}", BuildUserContext(userCfg))

	toolsRaw, err := os.ReadFile(filepath.Join(s.assetsDir, "schemas", "coach_tools.json"))
	if err != nil {
		return fmt.Errorf("error carregant esquema coach_tools.json: %w", err)
	}
	tools, err := gemini.BuildFunctionToolsFromDeclarations(toolsRaw)
	if err != nil {
		return err
	}

	history, err := s.repo.ListMessages(ctx, userID, sessionID, contextMessageLimit)
	if err != nil {
		return err
	}

	runOneProvider := func(provider string, emitProviderErr bool) (*ChatMessage, bool, error) {
		label := ai.ProviderLabel(provider)
		_ = emit("provider_start", map[string]any{
			"provider":       provider,
			"provider_label": label,
		})

		providerHist := buildProviderHistory(history, provider)
		var text string
		var recordedTools []ToolCallSummary
		var emittedText bool
		var runErr error

		if provider == ai.ProviderCloudflare {
			text, recordedTools, emittedText, runErr = s.runCloudflareCoach(ctx, userID, provider, systemPrompt, tools, providerHist, emit)
		} else {
			text, recordedTools, emittedText, runErr = s.runGeminiCoach(ctx, userID, provider, systemPrompt, tools, providerHist, emit)
		}

		if runErr != nil {
			if emitProviderErr {
				_ = emit("provider_error", map[string]any{
					"provider":       provider,
					"provider_label": label,
					"error":          runErr.Error(),
				})
			}
			return nil, emittedText, runErr
		}

		finalContent := strings.TrimSpace(text)
		if finalContent == "" {
			finalContent = "No he pogut generar una resposta completa en aquest torn."
			_ = emit("delta", map[string]any{
				"provider":       provider,
				"provider_label": label,
				"text":           finalContent,
			})
		}

		savedMsg, err := s.repo.InsertMessage(ctx, sessionID, userID, "assistant", provider, finalContent, recordedTools)
		if err != nil {
			if emitProviderErr {
				_ = emit("provider_error", map[string]any{
					"provider":       provider,
					"provider_label": label,
					"error":          err.Error(),
				})
			}
			return nil, emittedText, err
		}
		_ = s.repo.TouchSession(ctx, userID, sessionID)

		_ = emit("provider_done", map[string]any{
			"provider":       provider,
			"provider_label": label,
			"message":        savedMsg,
			"session_title":  sessionTitle,
		})
		return savedMsg, emittedText, nil
	}

	var savedMsgs []*ChatMessage

	if cleanTarget == "" && aiMode == ai.ModeFallback && len(providers) > 1 {
		msg, emitted, err1 := runOneProvider(providers[0], false)
		if err1 == nil {
			savedMsgs = append(savedMsgs, msg)
		} else if emitted {
			_ = emit("provider_error", map[string]any{
				"provider":       providers[0],
				"provider_label": ai.ProviderLabel(providers[0]),
				"error":          err1.Error(),
			})
			return err1
		} else {
			msg2, _, err2 := runOneProvider(providers[1], true)
			if err2 != nil {
				return fmt.Errorf("%s: %v | %s: %v", ai.ProviderLabel(providers[0]), err1, ai.ProviderLabel(providers[1]), err2)
			}
			savedMsgs = append(savedMsgs, msg2)
		}
	} else if cleanTarget == "" && aiMode == ai.ModeDual && len(providers) > 1 {
		// Dual Coach debate mode: gather independent tool-assisted drafts, debate, and emit ONE unified answer.
		debateStart := time.Now()
		var emitMu sync.Mutex
		safeEmit := func(eventName string, data any) error {
			emitMu.Lock()
			defer emitMu.Unlock()
			return emit(eventName, data)
		}

		consensusLabel := ai.ProviderLabel(ProviderConsensus)
		_ = safeEmit("provider_start", map[string]any{
			"provider":       ProviderConsensus,
			"provider_label": consensusLabel,
		})
		_ = safeEmit("tool_start", map[string]any{
			"provider":       ProviderConsensus,
			"provider_label": consensusLabel,
			"name":           "coach_drafts",
			"label":          "Consultant dades i elaborant propostes (Gemini + Cloudflare)...",
		})

		type draftResult struct {
			provider string
			text     string
			tools    []ToolCallSummary
			err      error
		}
		drafts := make([]draftResult, len(providers))
		var wg sync.WaitGroup
		for i, p := range providers {
			wg.Add(1)
			go func(idx int, prov string) {
				defer wg.Done()
				silentEmit := func(eventName string, data any) error {
					// Forward only tool_end so the user sees real tool usage without competing text deltas.
					if eventName == "tool_end" {
						if m, ok := data.(map[string]any); ok {
							copied := make(map[string]any, len(m)+2)
							for k, v := range m {
								copied[k] = v
							}
							copied["provider"] = ProviderConsensus
							copied["provider_label"] = consensusLabel
							return safeEmit(eventName, copied)
						}
					}
					return nil
				}
				providerHist := buildProviderHistory(history, prov)
				var text string
				var toolsUsed []ToolCallSummary
				var rErr error
				if prov == ai.ProviderCloudflare {
					text, toolsUsed, _, rErr = s.runCloudflareCoach(ctx, userID, prov, systemPrompt, tools, providerHist, silentEmit)
				} else {
					text, toolsUsed, _, rErr = s.runGeminiCoach(ctx, userID, prov, systemPrompt, tools, providerHist, silentEmit)
				}
				drafts[idx] = draftResult{
					provider: prov,
					text:     strings.TrimSpace(text),
					tools:    toolsUsed,
					err:      rErr,
				}
			}(i, p)
		}
		wg.Wait()

		_ = safeEmit("tool_end", map[string]any{
			"provider":       ProviderConsensus,
			"provider_label": consensusLabel,
			"name":           "coach_drafts",
			"label":          "Propostes inicials rebudes",
			"ok":             true,
		})

		initial := make([]coachInitialDraft, 0, len(drafts))
		combinedTools := make([]ToolCallSummary, 0)
		seenTool := make(map[string]bool)
		var errMsgs []string
		for _, d := range drafts {
			errStr := ""
			if d.err != nil {
				errStr = d.err.Error()
				errMsgs = append(errMsgs, fmt.Sprintf("%s: %v", ai.ProviderLabel(d.provider), d.err))
			}
			initial = append(initial, coachInitialDraft{
				Provider: d.provider,
				Model:    s.aiRouter.ModelFor(d.provider, "coach"),
				Text:     d.text,
				Error:    errStr,
			})
			for _, tc := range d.tools {
				if !seenTool[tc.Name] {
					seenTool[tc.Name] = true
					combinedTools = append(combinedTools, tc)
				}
			}
		}

		validCount := 0
		for _, d := range initial {
			if d.Error == "" && d.Text != "" {
				validCount++
			}
		}
		if validCount == 0 {
			errText := strings.Join(errMsgs, " | ")
			_ = safeEmit("provider_error", map[string]any{
				"provider":       ProviderConsensus,
				"provider_label": consensusLabel,
				"error":          errText,
			})
			return fmt.Errorf("%s", errText)
		}

		var finalContent, finalProvider string
		var summary CoachConsensusSummary
		if validCount >= 2 {
			_ = safeEmit("tool_start", map[string]any{
				"provider":       ProviderConsensus,
				"provider_label": consensusLabel,
				"name":           "coach_consensus",
				"label":          "Debatent i consensuant la resposta del Coach...",
			})
			contextBlock := fmt.Sprintf("Pregunta de l'usuari: %s", cleanContent)
			finalContent, finalProvider, summary = runCoachDebate(
				ctx, s.aiRouter, s.assetsDir, userCfg,
				"Xat Coach", contextBlock, initial, maxCoachChatIterations,
			)
			_ = safeEmit("tool_end", map[string]any{
				"provider":       ProviderConsensus,
				"provider_label": consensusLabel,
				"name":           "coach_consensus",
				"label":          fmt.Sprintf("Consens completat (%d/%d rondes)", summary.Iterations, summary.MaxIterations),
				"ok":             true,
			})
		} else {
			finalContent, finalProvider, summary = runCoachDebate(
				ctx, s.aiRouter, s.assetsDir, userCfg,
				"Xat Coach", cleanContent, initial, 1,
			)
		}

		if strings.TrimSpace(finalContent) == "" {
			finalContent = "No he pogut generar una resposta completa en aquest torn."
		}
		if finalProvider == "" {
			finalProvider = ProviderConsensus
		}

		if s.consensusLogs != nil && len(summary.Providers) >= 2 {
			_, _ = s.consensusLogs.Record(ctx, ai.ConsensusLogEntry{
				UserID:        userID,
				TaskType:      ai.ConsensusTaskCoach,
				AIMode:        aiMode,
				Providers:     summary.Providers,
				Iterations:    summary.Iterations,
				MaxIterations: summary.MaxIterations,
				Agreed:        summary.Agreed,
				InputSummary:  summarizeTitle(cleanContent),
				ResultSummary: fmt.Sprintf("Resposta consensuada (%d/%d rondes)", summary.Iterations, summary.MaxIterations),
				Rounds:        summary.Rounds,
				FinalResult:   map[string]any{"final_message": finalContent, "provider": finalProvider},
				DurationMS:    int(time.Since(debateStart).Milliseconds()),
			})
		}

		_ = safeEmit("delta", map[string]any{
			"provider":       ProviderConsensus,
			"provider_label": consensusLabel,
			"text":           finalContent,
		})

		savedMsg, saveErr := s.repo.InsertMessage(ctx, sessionID, userID, "assistant", finalProvider, finalContent, combinedTools)
		if saveErr != nil {
			_ = safeEmit("provider_error", map[string]any{
				"provider":       ProviderConsensus,
				"provider_label": consensusLabel,
				"error":          saveErr.Error(),
			})
			return saveErr
		}
		_ = s.repo.TouchSession(ctx, userID, sessionID)

		_ = safeEmit("provider_done", map[string]any{
			"provider":       ProviderConsensus,
			"provider_label": consensusLabel,
			"message":        savedMsg,
			"session_title":  sessionTitle,
		})
		savedMsgs = append(savedMsgs, savedMsg)
	} else {
		msg, _, rErr := runOneProvider(providers[0], true)
		if rErr != nil {
			return rErr
		}
		savedMsgs = append(savedMsgs, msg)
	}

	donePayload := map[string]any{
		"session_title": sessionTitle,
		"messages":      savedMsgs,
	}
	if len(savedMsgs) > 0 {
		donePayload["message"] = savedMsgs[0]
	}
	return emit("done", donePayload)
}

func (s *Service) runGeminiCoach(
	ctx context.Context,
	userID, provider, systemPrompt string,
	tools []gemini.ToolDeclaration,
	history []ChatMessage,
	emit StreamEmitter,
) (string, []ToolCallSummary, bool, error) {
	label := ai.ProviderLabel(provider)
	steps := make([]gemini.StepInput, 0, len(history)+1)
	if len(history) > 0 && history[0].Role == "assistant" {
		steps = append(steps, gemini.NewTextStep("user_input", "Genera el resum matinal d'ahir i el pla d'avui."))
	}
	for _, msg := range history {
		switch msg.Role {
		case "user":
			steps = append(steps, gemini.NewTextStep("user_input", msg.Content))
		case "assistant":
			steps = append(steps, gemini.NewTextStep("model_output", msg.Content))
		}
	}

	var assistantText strings.Builder
	var recordedTools []ToolCallSummary
	var nextInput any = steps
	prevInteractionID := ""
	emittedText := false

	for round := 0; round < maxToolRounds; round++ {
		res, err := s.aiRouter.Gemini.StreamInteraction(
			ctx,
			gemini.InteractionStreamRequest{
				Model:                 s.aiRouter.ModelFor(ai.ProviderGemini, "coach"),
				SystemInstruction:     systemPrompt,
				Input:                 nextInput,
				PreviousInteractionID: prevInteractionID,
				Tools:                 tools,
			},
			func(deltaText string) error {
				emittedText = true
				assistantText.WriteString(deltaText)
				return emit("delta", map[string]any{
					"provider":       provider,
					"provider_label": label,
					"text":           deltaText,
				})
			},
		)
		if err != nil {
			return "", recordedTools, emittedText, err
		}

		if len(res.ToolCalls) == 0 {
			break
		}
		if res.InteractionID == "" {
			return "", recordedTools, emittedText, fmt.Errorf("manca interaction_id per continuar les crides d'eines")
		}
		prevInteractionID = res.InteractionID

		funcResults := make([]gemini.FunctionResultInput, 0, len(res.ToolCalls))
		for _, tc := range res.ToolCalls {
			toolLabel := ToolDisplayLabel(tc.Name)
			_ = emit("tool_start", map[string]any{
				"provider":       provider,
				"provider_label": label,
				"name":           tc.Name,
				"label":          toolLabel,
			})

			toolOut, toolErr := eExec(ctx, s.toolExec, userID, tc)
			ok := toolErr == nil
			if toolErr != nil {
				toolOut = map[string]any{"error": toolErr.Error()}
			}
			recordedTools = append(recordedTools, ToolCallSummary{
				Name:  tc.Name,
				Label: toolLabel,
				Args:  tc.Arguments,
				OK:    ok,
			})
			_ = emit("tool_end", map[string]any{
				"provider":       provider,
				"provider_label": label,
				"name":           tc.Name,
				"label":          toolLabel,
				"ok":             ok,
			})

			funcResult, err := gemini.NewFunctionResultStep(tc.ID, tc.Name, toolOut)
			if err != nil {
				return "", recordedTools, emittedText, err
			}
			funcResults = append(funcResults, funcResult)
		}

		nextInput = funcResults
	}

	return assistantText.String(), recordedTools, emittedText, nil
}

func (s *Service) runCloudflareCoach(
	ctx context.Context,
	userID, provider, systemPrompt string,
	tools []gemini.ToolDeclaration,
	history []ChatMessage,
	emit StreamEmitter,
) (string, []ToolCallSummary, bool, error) {
	label := ai.ProviderLabel(provider)
	cfMessages := make([]ai.CFMessage, 0, len(history)+1)
	cfMessages = append(cfMessages, ai.CFMessage{
		Role:    "system",
		Content: systemPrompt,
	})
	if len(history) > 0 && history[0].Role == "assistant" {
		cfMessages = append(cfMessages, ai.CFMessage{
			Role:    "user",
			Content: "Genera el resum matinal d'ahir i el pla d'avui.",
		})
	}
	for _, msg := range history {
		if msg.Role == "user" || msg.Role == "assistant" {
			cfMessages = append(cfMessages, ai.CFMessage{
				Role:    msg.Role,
				Content: msg.Content,
			})
		}
	}

	var assistantText strings.Builder
	var recordedTools []ToolCallSummary
	emittedText := false
	model := s.aiRouter.ModelFor(ai.ProviderCloudflare, "coach")

	for round := 0; round < maxToolRounds; round++ {
		res, err := s.aiRouter.Cloudflare.StreamChat(
			ctx,
			model,
			cfMessages,
			tools,
			func(deltaText string) error {
				emittedText = true
				assistantText.WriteString(deltaText)
				return emit("delta", map[string]any{
					"provider":       provider,
					"provider_label": label,
					"text":           deltaText,
				})
			},
		)
		if err != nil {
			return "", recordedTools, emittedText, err
		}

		if len(res.ToolCalls) == 0 {
			break
		}

		cfCalls := make([]ai.CFToolCall, 0, len(res.ToolCalls))
		for _, tc := range res.ToolCalls {
			argStr := strings.TrimSpace(string(tc.Arguments))
			if argStr == "" {
				argStr = "{}"
			}
			cfCalls = append(cfCalls, ai.CFToolCall{
				ID:   tc.ID,
				Type: "function",
				Function: ai.CFFunctionCall{
					Name:      tc.Name,
					Arguments: argStr,
				},
			})
		}
		cfMessages = append(cfMessages, ai.CFMessage{
			Role:      "assistant",
			Content:   res.FullText,
			ToolCalls: cfCalls,
		})

		for _, tc := range res.ToolCalls {
			toolLabel := ToolDisplayLabel(tc.Name)
			_ = emit("tool_start", map[string]any{
				"provider":       provider,
				"provider_label": label,
				"name":           tc.Name,
				"label":          toolLabel,
			})

			toolOut, toolErr := eExec(ctx, s.toolExec, userID, tc)
			ok := toolErr == nil
			if toolErr != nil {
				toolOut = map[string]any{"error": toolErr.Error()}
			}
			recordedTools = append(recordedTools, ToolCallSummary{
				Name:  tc.Name,
				Label: toolLabel,
				Args:  tc.Arguments,
				OK:    ok,
			})
			_ = emit("tool_end", map[string]any{
				"provider":       provider,
				"provider_label": label,
				"name":           tc.Name,
				"label":          toolLabel,
				"ok":             ok,
			})

			rawResult, err := json.Marshal(toolOut)
			if err != nil {
				return "", recordedTools, emittedText, err
			}
			cfMessages = append(cfMessages, ai.CFMessage{
				Role:       "tool",
				ToolCallID: tc.ID,
				Name:       tc.Name,
				Content:    string(rawResult),
			})
		}
	}

	return assistantText.String(), recordedTools, emittedText, nil
}

func eExec(ctx context.Context, exec *ToolExecutor, userID string, tc gemini.FunctionCall) (any, error) {
	return exec.Execute(ctx, userID, tc.Name, tc.Arguments)
}
