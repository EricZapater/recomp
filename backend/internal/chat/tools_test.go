package chat

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"recomp/backend/internal/gemini"
	"recomp/backend/internal/settings"
)

func TestBuildUserContextAndCoachToolsSchema(t *testing.T) {
	age := 45
	height := 182
	initW := 115.5
	initFat := 34.0
	sex := "Home"
	goal := "Baixar a 95 kg"

	ctxStr := BuildUserContext(&settings.UserSettings{
		Sex:                    &sex,
		Age:                    &age,
		HeightCM:               &height,
		InitialWeightKG:        &initW,
		InitialBodyFatPct:      &initFat,
		GoalSummary:            &goal,
		KcalTarget:             2100,
		ProteinGTarget:         180,
		CarbsGTarget:           185,
		FatGTarget:             70,
		StepsTarget:            7500,
		StrengthSessionsTarget: 4,
		CardioSessionsTarget:   2,
		Timezone:               "Europe/Madrid",
	})

	if !strings.Contains(ctxStr, "Home, 45 anys, 182 cm") || !strings.Contains(ctxStr, "2100 kcal") || !strings.Contains(ctxStr, "2 sessions de cardio/setmana") {
		t.Fatalf("unexpected user context string: %s", ctxStr)
	}

	stepsOnlyStr := BuildUserContext(&settings.UserSettings{
		KcalTarget:             1900,
		ProteinGTarget:         150,
		CarbsGTarget:           160,
		FatGTarget:             65,
		StepsTarget:            9000,
		StrengthSessionsTarget: 0,
		CardioSessionsTarget:   0,
		Timezone:               "Europe/Madrid",
	})
	if !strings.Contains(stepsOnlyStr, "només passos diaris") {
		t.Fatalf("expected steps-only summary in user context, got: %s", stepsOnlyStr)
	}

	if got := ToolDisplayLabel("get_workout_plan"); got == "" {
		t.Fatalf("expected non-empty label")
	}

	rawTools, err := os.ReadFile(filepath.Join("..", "..", "..", "schemas", "coach_tools.json"))
	if err != nil {
		t.Fatalf("failed reading coach_tools.json: %v", err)
	}
	tools, err := gemini.BuildFunctionToolsFromDeclarations(rawTools)
	if err != nil {
		t.Fatalf("BuildFunctionToolsFromDeclarations failed: %v", err)
	}
	if len(tools) != 6 {
		t.Fatalf("expected 6 coach tools, got %d", len(tools))
	}
	for _, tool := range tools {
		if tool.Type != "function" {
			t.Fatalf("expected type='function', got %q", tool.Type)
		}
		if strings.Contains(string(tool.Parameters), `"OBJECT"`) || strings.Contains(string(tool.Parameters), `"STRING"`) {
			t.Fatalf("expected lowercase schema types in %s: %s", tool.Name, string(tool.Parameters))
		}
	}
}

func TestCoachChatPromptGuardrails(t *testing.T) {
	rawPrompt, err := os.ReadFile(filepath.Join("..", "..", "..", "prompts", "coach_chat.txt"))
	if err != nil {
		t.Fatalf("failed reading coach_chat.txt: %v", err)
	}
	prompt := string(rawPrompt)

	required := []string{
		"{{USER_CONTEXT}}",
		"Àmbit estricte",
		"fora d'àmbit",
		"NO cridis cap eina",
	}
	for _, needle := range required {
		if !strings.Contains(prompt, needle) {
			t.Fatalf("coach_chat.txt missing required guardrail section/text: %q", needle)
		}
	}
}

func TestMorningBriefingPrompt(t *testing.T) {
	rawPrompt, err := os.ReadFile(filepath.Join("..", "..", "..", "prompts", "morning_briefing.txt"))
	if err != nil {
		t.Fatalf("failed reading morning_briefing.txt: %v", err)
	}
	prompt := string(rawPrompt)
	if !strings.Contains(prompt, "{{USER_CONTEXT}}") {
		t.Fatalf("morning_briefing.txt missing {{USER_CONTEXT}} placeholder")
	}
	if !strings.Contains(prompt, "Què ha anat bé") || !strings.Contains(prompt, "Què ha anat malament") || !strings.Contains(prompt, "Com enfocar-nos avui") {
		t.Fatalf("morning_briefing.txt missing unified Coach analysis sections")
	}
}
