package ai

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"strings"
	"sync"

	"recomp/backend/internal/config"
	"recomp/backend/internal/gemini"
)

const (
	ProviderGemini     = "gemini"
	ProviderCloudflare = "cloudflare"

	ModeDual       = "dual"
	ModeFallback   = "fallback"
	ModeGemini     = "gemini"
	ModeCloudflare = "cloudflare"
)

// NormalizeMode returns a canonical AI mode string, defaulting to ModeDual.
func NormalizeMode(mode string) string {
	switch strings.ToLower(strings.TrimSpace(mode)) {
	case ModeDual, "":
		return ModeDual
	case ModeFallback:
		return ModeFallback
	case ModeGemini:
		return ModeGemini
	case ModeCloudflare:
		return ModeCloudflare
	default:
		return ModeDual
	}
}

// IsValidMode checks whether an AI mode value is supported.
func IsValidMode(mode string) bool {
	switch strings.ToLower(strings.TrimSpace(mode)) {
	case ModeDual, ModeFallback, ModeGemini, ModeCloudflare:
		return true
	default:
		return false
	}
}

// ProviderLabel returns the human-readable UI label for a provider identifier.
func ProviderLabel(provider string) string {
	switch strings.ToLower(strings.TrimSpace(provider)) {
	case ProviderGemini:
		return "Gemini"
	case ProviderCloudflare:
		return "Cloudflare AI"
	case "consensus":
		return "Consens IA"
	default:
		return provider
	}
}

// StructuredOutcome captures one provider's result (or error) from a structured JSON call.
type StructuredOutcome struct {
	Provider string
	Label    string
	Model    string
	RawJSON  json.RawMessage
	Error    string
}

// Router orchestrates Gemini and Cloudflare Workers AI clients according to user ai_mode.
type Router struct {
	Gemini     *gemini.Client
	Cloudflare *CloudflareClient

	GeminiMealModel         string
	GeminiProgressModel     string
	GeminiCoachModel        string
	CloudflareMealModel     string
	CloudflareProgressModel string
	CloudflareCoachModel    string
}

// NewRouter creates a unified AI Router from loaded configuration.
func NewRouter(g *gemini.Client, cf *CloudflareClient, cfg *config.Config) *Router {
	r := &Router{
		Gemini:     g,
		Cloudflare: cf,
	}
	if cfg != nil {
		r.GeminiMealModel = cfg.GeminiMealModel
		r.GeminiProgressModel = cfg.GeminiProgressModel
		r.GeminiCoachModel = cfg.GeminiCoachModel
		r.CloudflareMealModel = cfg.CloudflareMealModel
		r.CloudflareProgressModel = cfg.CloudflareProgressModel
		r.CloudflareCoachModel = cfg.CloudflareCoachModel
	}
	return r
}

// Availability reports which AI providers have credentials configured.
func (r *Router) Availability() (hasGemini bool, hasCloudflare bool) {
	if r == nil {
		return false, false
	}
	return r.Gemini != nil && r.Gemini.IsConfigured(), r.Cloudflare != nil && r.Cloudflare.IsConfigured()
}

// ModelFor returns the configured model ID for (provider, task) where task is "meal", "progress", or "coach".
func (r *Router) ModelFor(provider, task string) string {
	if provider == ProviderCloudflare {
		switch task {
		case "meal":
			return r.CloudflareMealModel
		case "progress":
			return r.CloudflareProgressModel
		default:
			return r.CloudflareCoachModel
		}
	}
	switch task {
	case "meal":
		return r.GeminiMealModel
	case "progress":
		return r.GeminiProgressModel
	default:
		return r.GeminiCoachModel
	}
}

// ResolveProviders resolves the ordered list of configured providers for a given ai_mode.
func (r *Router) ResolveProviders(mode string) ([]string, error) {
	hasGemini, hasCF := r.Availability()
	switch NormalizeMode(mode) {
	case ModeGemini:
		if !hasGemini {
			return nil, gemini.ErrNotConfigured
		}
		return []string{ProviderGemini}, nil
	case ModeCloudflare:
		if !hasCF {
			return nil, ErrCloudflareNotConfigured
		}
		return []string{ProviderCloudflare}, nil
	default: // dual or fallback
		var list []string
		if hasGemini {
			list = append(list, ProviderGemini)
		}
		if hasCF {
			list = append(list, ProviderCloudflare)
		}
		if len(list) == 0 {
			return nil, fmt.Errorf("no hi ha cap proveïdor d'IA configurat (GEMINI_API_KEY o CLOUDFLARE_AI_API_TOKEN)")
		}
		return list, nil
	}
}

// RunStructuredProvider executes a structured JSON generation call against a single specified provider.
func (r *Router) RunStructuredProvider(
	ctx context.Context,
	provider string,
	task string,
	systemPrompt string,
	parts []gemini.Part,
	schema json.RawMessage,
) StructuredOutcome {
	model := r.ModelFor(provider, task)
	var raw json.RawMessage
	var callErr error
	if provider == ProviderCloudflare {
		if r.Cloudflare == nil {
			callErr = ErrCloudflareNotConfigured
		} else {
			raw, callErr = r.Cloudflare.GenerateStructuredJSON(ctx, model, systemPrompt, parts, schema)
		}
	} else {
		if r.Gemini == nil {
			callErr = gemini.ErrNotConfigured
		} else {
			raw, callErr = r.Gemini.GenerateStructuredJSON(ctx, model, systemPrompt, parts, schema)
		}
	}
	out := StructuredOutcome{
		Provider: provider,
		Label:    ProviderLabel(provider),
		Model:    model,
		RawJSON:  raw,
	}
	if callErr != nil {
		log.Printf("ai structured provider failed provider=%s model=%s task=%s err=%v", provider, model, task, callErr)
		out.Error = callErr.Error()
	}
	return out
}

// RunStructured executes a structured JSON generation task across Gemini and/or Cloudflare according to mode.
func (r *Router) RunStructured(
	ctx context.Context,
	mode string,
	task string,
	systemPrompt string,
	parts []gemini.Part,
	schema json.RawMessage,
) ([]StructuredOutcome, error) {
	providers, err := r.ResolveProviders(mode)
	if err != nil {
		return nil, err
	}
	normMode := NormalizeMode(mode)

	runOne := func(provider string) StructuredOutcome {
		return r.RunStructuredProvider(ctx, provider, task, systemPrompt, parts, schema)
	}

	if normMode == ModeDual && len(providers) > 1 {
		outcomes := make([]StructuredOutcome, len(providers))
		var wg sync.WaitGroup
		for i, p := range providers {
			wg.Add(1)
			go func(idx int, prov string) {
				defer wg.Done()
				outcomes[idx] = runOne(prov)
			}(i, p)
		}
		wg.Wait()

		var errs []string
		successCount := 0
		for _, o := range outcomes {
			if o.Error == "" && len(o.RawJSON) > 0 {
				successCount++
			} else if o.Error != "" {
				errs = append(errs, fmt.Sprintf("%s: %s", o.Label, o.Error))
			}
		}
		if successCount == 0 {
			return outcomes, fmt.Errorf("%s", strings.Join(errs, " | "))
		}
		return outcomes, nil
	}

	if normMode == ModeFallback && len(providers) > 1 {
		first := runOne(providers[0])
		if first.Error == "" && len(first.RawJSON) > 0 {
			return []StructuredOutcome{first}, nil
		}
		second := runOne(providers[1])
		if second.Error == "" && len(second.RawJSON) > 0 {
			return []StructuredOutcome{second}, nil
		}
		return []StructuredOutcome{first, second}, fmt.Errorf("%s: %s | %s: %s", first.Label, first.Error, second.Label, second.Error)
	}

	single := runOne(providers[0])
	if single.Error != "" {
		return []StructuredOutcome{single}, fmt.Errorf("%s", single.Error)
	}
	return []StructuredOutcome{single}, nil
}
