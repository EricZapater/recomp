package chat

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"recomp/backend/internal/gemini"
	"recomp/backend/internal/settings"
)

const maxToolRounds = 5
const contextMessageLimit = 20

// StreamEmitter emits named SSE events to the HTTP response stream.
type StreamEmitter func(eventName string, data any) error

// Service orchestrates Coach sessions, prompts, tool calling loops, and streaming.
type Service struct {
	repo         *Repository
	settingsRepo *settings.Repository
	toolExec     *ToolExecutor
	gemini       *gemini.Client
	assetsDir    string
	coachModel   string
}

// NewService creates a chat Service.
func NewService(
	repo *Repository,
	settingsRepo *settings.Repository,
	toolExec *ToolExecutor,
	g *gemini.Client,
	assetsDir string,
	coachModel string,
) *Service {
	return &Service{
		repo:         repo,
		settingsRepo: settingsRepo,
		toolExec:     toolExec,
		gemini:       g,
		assetsDir:    assetsDir,
		coachModel:   coachModel,
	}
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

// StreamMessage saves the user message, runs Gemini Interactions API tool-calling loop, streams deltas, and persists the assistant reply.
func (s *Service) StreamMessage(ctx context.Context, userID, sessionID, userContent string, retry bool, emit StreamEmitter) error {
	if s.gemini == nil || !s.gemini.IsConfigured() {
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

	skipInsert := false
	if retry {
		lastMsgs, err := s.repo.ListMessages(ctx, userID, sessionID, 1)
		if err == nil && len(lastMsgs) == 1 && lastMsgs[0].Role == "user" && strings.TrimSpace(lastMsgs[0].Content) == cleanContent {
			skipInsert = true
		}
	}
	if !skipInsert {
		if _, err := s.repo.InsertMessage(ctx, sessionID, userID, "user", cleanContent, nil); err != nil {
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

	userCfg, err := s.settingsRepo.GetSettings(ctx, userID)
	if err != nil {
		return err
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
	steps := make([]gemini.StepInput, 0, len(history))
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

	for round := 0; round < maxToolRounds; round++ {
		res, err := s.gemini.StreamInteraction(
			ctx,
			gemini.InteractionStreamRequest{
				Model:                 s.coachModel,
				SystemInstruction:     systemPrompt,
				Input:                 nextInput,
				PreviousInteractionID: prevInteractionID,
				Tools:                 tools,
			},
			func(deltaText string) error {
				assistantText.WriteString(deltaText)
				return emit("delta", map[string]any{"text": deltaText})
			},
		)
		if err != nil {
			return err
		}

		if len(res.ToolCalls) == 0 {
			break
		}
		if res.InteractionID == "" {
			return fmt.Errorf("manca interaction_id per continuar les crides d'eines")
		}
		prevInteractionID = res.InteractionID

		funcResults := make([]gemini.FunctionResultInput, 0, len(res.ToolCalls))
		for _, tc := range res.ToolCalls {
			label := ToolDisplayLabel(tc.Name)
			_ = emit("tool_start", map[string]any{"name": tc.Name, "label": label})

			toolOut, toolErr := eExec(ctx, s.toolExec, userID, tc)
			ok := toolErr == nil
			if toolErr != nil {
				toolOut = map[string]any{"error": toolErr.Error()}
			}
			recordedTools = append(recordedTools, ToolCallSummary{
				Name:  tc.Name,
				Label: label,
				Args:  tc.Arguments,
				OK:    ok,
			})
			_ = emit("tool_end", map[string]any{"name": tc.Name, "label": label, "ok": ok})

			funcResult, err := gemini.NewFunctionResultStep(tc.ID, tc.Name, toolOut)
			if err != nil {
				return err
			}
			funcResults = append(funcResults, funcResult)
		}

		nextInput = funcResults
	}

	finalContent := strings.TrimSpace(assistantText.String())
	if finalContent == "" {
		finalContent = "No he pogut generar una resposta completa en aquest torn."
		_ = emit("delta", map[string]any{"text": finalContent})
	}

	savedMsg, err := s.repo.InsertMessage(ctx, sessionID, userID, "assistant", finalContent, recordedTools)
	if err != nil {
		return err
	}
	_ = s.repo.TouchSession(ctx, userID, sessionID)

	return emit("done", map[string]any{
		"message":       savedMsg,
		"session_title": sessionTitle,
	})
}

func eExec(ctx context.Context, exec *ToolExecutor, userID string, tc gemini.FunctionCall) (any, error) {
	return exec.Execute(ctx, userID, tc.Name, tc.Arguments)
}
