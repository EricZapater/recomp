package nutrition

import (
	"context"
	"fmt"
	"log"
	"math"
	"strings"
	"sync"
	"unicode"
)

// FoodResolver resolves meal composition ingredients using a 3-tier waterfall:
// Tier 1: Local DB (user-saved foods + BEDCA)
// Tier 2: Live USDA FoodData Central API (marked suggest_add_to_db=true)
// Tier 3: AI inferred estimate (marked suggest_add_to_db=true)
type FoodResolver struct {
	repo       *Repository
	usdaClient *USDAClient

	mu          sync.RWMutex
	bedcaCached []Food
}

// NewFoodResolver constructs a FoodResolver.
func NewFoodResolver(repo *Repository, usdaClient *USDAClient) *FoodResolver {
	return &FoodResolver{
		repo:       repo,
		usdaClient: usdaClient,
	}
}

func (r *FoodResolver) loadBEDCACached(ctx context.Context) []Food {
	if r == nil || r.repo == nil {
		return nil
	}
	r.mu.RLock()
	cached := r.bedcaCached
	r.mu.RUnlock()
	if len(cached) > 0 {
		return cached
	}

	loaded, err := r.repo.ListGlobalBEDCAFoods(ctx)
	if err != nil {
		log.Printf("food_resolver: error carregant BEDCA: %v", err)
		return nil
	}
	r.mu.Lock()
	r.bedcaCached = loaded
	r.mu.Unlock()
	return loaded
}

var foodStopwords = map[string]bool{
	// English
	"with": true, "and": true, "of": true, "in": true, "the": true, "a": true, "an": true, "or": true, "to": true, "for": true, "on": true, "at": true, "without": true,
	// Spanish / Catalan
	"de": true, "del": true, "la": true, "las": true, "el": true, "los": true, "en": true, "con": true, "sin": true,
	"al": true, "por": true, "para": true, "un": true, "una": true, "unos": true, "unas": true, "y": true, "o": true,
	"amb": true, "sense": true, "i": true, "les": true, "els": true, "l": true, "d": true,
	"parte": true, "tipo": true, "generico": true, "generica": true, "comun": true, "natural": true,
	"se": true, "s": true, "e": true,
}

var rawStateTokens = map[string]bool{
	"raw": true, "crudo": true, "cruda": true, "cru": true, "crua": true, "uncooked": true, "fresh": true, "fresco": true, "fresca": true,
}

var cookedStateTokens = map[string]bool{
	"cooked": true, "grilled": true, "boiled": true, "roasted": true, "baked": true,
	"steamed": true, "poached": true, "sauteed": true, "fried": true, "toasted": true,
	"scrambled": true, "stewed": true, "braised": true, "broiled": true, "simmered": true,
	"cocido": true, "cocida": true, "cuit": true, "cuita": true,
	"hervido": true, "hervida": true, "bullit": true, "bullida": true,
	"plancha": true, "parrilla": true, "asado": true, "asada": true, "rostit": true,
	"horno": true, "forn": true, "frito": true, "frita": true, "fregit": true,
	"vapor": true, "rehogado": true, "salteado": true, "saltejada": true, "tostado": true, "tostada": true, "torrat": true,
	"escalfado": true, "revuelto": true, "guisado": true, "estofado": true,
}

var foodPenaltyModifiers = []string{
	"frito", "frita", "rebozado", "empanado", "almibar", "conserva", "ahumado", "ahumada",
	"dulce", "azucar", "en polvo", "polvo", "deshidratado", "salado", "salada", "salsa", "escabeche", "crema", "helado", "chocolate", "precocinado",
	"fried", "breaded", "battered", "syrup", "sweetened", "smoked", "powder", "candied", "frosted", "canned",
}

func foldAccent(r rune) rune {
	switch r {
	case 'á', 'à', 'ä', 'â', 'ã', 'å':
		return 'a'
	case 'é', 'è', 'ë', 'ê':
		return 'e'
	case 'í', 'ì', 'ï', 'î':
		return 'i'
	case 'ó', 'ò', 'ö', 'ô', 'õ':
		return 'o'
	case 'ú', 'ù', 'ü', 'û':
		return 'u'
	case 'ñ':
		return 'n'
	case 'ç':
		return 'c'
	default:
		return r
	}
}

// NormalizeFoodText lowercases, strips accents, and replaces punctuation with single spaces.
func NormalizeFoodText(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	var b strings.Builder
	b.Grow(len(s))
	lastSpace := true
	for _, r := range s {
		r = foldAccent(r)
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(r)
			lastSpace = false
		} else if !lastSpace {
			b.WriteByte(' ')
			lastSpace = true
		}
	}
	return strings.TrimSpace(b.String())
}

// SignificantFoodTokens extracts normalized non-stopword tokens with length >= 2.
func SignificantFoodTokens(s string) []string {
	norm := NormalizeFoodText(s)
	if norm == "" {
		return nil
	}
	parts := strings.Fields(norm)
	seen := make(map[string]bool, len(parts))
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if len(p) < 2 || foodStopwords[p] || seen[p] {
			continue
		}
		seen[p] = true
		out = append(out, p)
	}
	return out
}

func tokenMatches(qt, dt string) bool {
	if qt == dt {
		return true
	}
	if len(qt) >= 4 && len(dt) >= 4 {
		// Handle Spanish/Catalan/English plural and gender inflections (e.g., cocido/cocida, huevo/huevos, pollo/pollos)
		if strings.HasPrefix(dt, qt) || strings.HasPrefix(qt, dt) {
			shorter, longer := len(qt), len(dt)
			if shorter > longer {
				shorter, longer = longer, shorter
			}
			if longer-shorter <= 3 {
				return true
			}
		}
		if len(qt) >= 5 && len(dt) >= 5 && qt[:len(qt)-1] == dt[:len(dt)-1] {
			return true
		}
	}
	return false
}

func hasStateToken(tokens []string, dict map[string]bool) bool {
	for _, t := range tokens {
		if dict[t] {
			return true
		}
	}
	return false
}

func stripStateTokens(tokens []string) []string {
	out := make([]string, 0, len(tokens))
	for _, t := range tokens {
		if rawStateTokens[t] || cookedStateTokens[t] {
			continue
		}
		out = append(out, t)
	}
	return out
}

func scoreSinglePair(query string, target string, isUserFood bool) (score float64, coreCoverage float64, matchedCore int) {
	normQ := NormalizeFoodText(query)
	normT := NormalizeFoodText(target)
	if normQ == "" || normT == "" {
		return math.Inf(-1), 0, 0
	}

	qTokens := SignificantFoodTokens(normQ)
	tTokens := SignificantFoodTokens(normT)
	if len(qTokens) == 0 || len(tTokens) == 0 {
		return math.Inf(-1), 0, 0
	}

	qCore := stripStateTokens(qTokens)
	if len(qCore) == 0 {
		qCore = qTokens
	}
	tCore := stripStateTokens(tTokens)
	if len(tCore) == 0 {
		tCore = tTokens
	}

	for _, qt := range qCore {
		for _, dt := range tCore {
			if tokenMatches(qt, dt) {
				matchedCore++
				break
			}
		}
	}
	coreCoverage = float64(matchedCore) / float64(len(qCore))
	if coreCoverage < 0.60 {
		return math.Inf(-1), coreCoverage, matchedCore
	}
	if len(qCore) >= 2 && matchedCore < 2 {
		return math.Inf(-1), coreCoverage, matchedCore
	}

	score = 16.0 * coreCoverage

	// Exact normalized phrase bonus
	if normQ == normT {
		score += 12.0
	} else if strings.Contains(normT, normQ) {
		score += 5.0
	}

	// Primary noun alignment bonus (first non-state token of food name, e.g. "Pollo, pechuga..." -> "pollo")
	if len(tCore) > 0 && len(qCore) > 0 && tokenMatches(qCore[0], tCore[0]) {
		score += 3.5
	}

	// Reward tighter matches with fewer extraneous words
	extraTokens := len(tCore) - matchedCore
	if extraTokens > 0 {
		score -= math.Min(6.0, float64(extraTokens)*0.9)
	}

	// Cooking state alignment
	qCooked := hasStateToken(qTokens, cookedStateTokens)
	tCooked := hasStateToken(tTokens, cookedStateTokens)
	qRaw := hasStateToken(qTokens, rawStateTokens)
	tRaw := hasStateToken(tTokens, rawStateTokens)
	if qCooked {
		if tCooked {
			score += 5.0
		} else if tRaw {
			score -= 6.0
		}
	} else if qRaw {
		if tRaw {
			score += 5.0
		} else if tCooked {
			score -= 6.0
		}
	}

	// Penalize unrequested preparation modifiers
	for _, mod := range foodPenaltyModifiers {
		if strings.Contains(normT, mod) && !strings.Contains(normQ, mod) {
			score -= 5.5
		}
	}

	// Slight preference for user-saved foods (customized / learned from prior meals)
	if isUserFood {
		score += 3.0
	}

	return score, coreCoverage, matchedCore
}

// MatchLocalFood finds the best high-confidence match in candidates (user foods + BEDCA).
// Returns nil when no candidate meets the strict confidence threshold so callers can cascade to USDA.
func MatchLocalFood(bedcaQuery, name, usdaQuery string, candidates []Food) (*Food, float64) {
	if len(candidates) == 0 {
		return nil, 0
	}

	var best *Food
	bestScore := math.Inf(-1)
	const minScoreThreshold = 10.0

	for i := range candidates {
		cand := &candidates[i]
		isUser := cand.UserID != nil && *cand.UserID != ""
		candBest := math.Inf(-1)

		if bedcaQuery != "" {
			if sc, _, _ := scoreSinglePair(bedcaQuery, cand.NameES, isUser); sc > candBest {
				candBest = sc
			}
		}
		if name != "" && NormalizeFoodText(name) != NormalizeFoodText(bedcaQuery) {
			if sc, _, _ := scoreSinglePair(name, cand.NameES, isUser); sc > candBest {
				candBest = sc
			}
		}
		if usdaQuery != "" && cand.NameEN != "" {
			if sc, _, _ := scoreSinglePair(usdaQuery, cand.NameEN, isUser); sc > candBest {
				candBest = sc
			}
		}

		if candBest > bestScore {
			bestScore = candBest
			best = cand
		}
	}

	if best == nil || bestScore < minScoreThreshold {
		return nil, 0
	}
	cp := *best
	return &cp, bestScore
}

func derivePer100gFromTotal(kcal int, prot, carbs, fat float64, grams int) *MacroPer100g {
	if grams <= 0 {
		return nil
	}
	factor := 100.0 / float64(grams)
	return &MacroPer100g{
		Kcal:     round1(float64(kcal) * factor),
		ProteinG: round1(prot * factor),
		CarbsG:   round1(carbs * factor),
		FatG:     round1(fat * factor),
	}
}

// ResolveItems resolves every composition item through the 3-tier waterfall:
// 1. Local DB (user-saved foods + BEDCA)
// 2. Live USDA FoodData Central API
// 3. AI reserve macro estimate ("ai_inferred")
func (r *FoodResolver) ResolveItems(ctx context.Context, userID string, items []MealCompositionItem) ([]MealAnalysisItem, MacroTotals, USDAValidationSummary) {
	var userFoods, bedcaFoods []Food
	if r != nil && r.repo != nil {
		if uf, err := r.repo.ListUserFoods(ctx, userID); err == nil {
			userFoods = uf
		} else {
			log.Printf("food_resolver: error carregant aliments d'usuari %s: %v", userID, err)
		}
		bedcaFoods = r.loadBEDCACached(ctx)
	}
	candidates := make([]Food, 0, len(userFoods)+len(bedcaFoods))
	candidates = append(candidates, userFoods...)
	candidates = append(candidates, bedcaFoods...)

	return r.ResolveItemsWithCandidates(ctx, candidates, items)
}

// ResolveItemsWithCandidates executes the 3-tier waterfall using an explicit candidate list (handy for unit tests).
func (r *FoodResolver) ResolveItemsWithCandidates(ctx context.Context, candidates []Food, items []MealCompositionItem) ([]MealAnalysisItem, MacroTotals, USDAValidationSummary) {
	validated := make([]MealAnalysisItem, len(items))
	summary := USDAValidationSummary{
		TotalItems:   len(items),
		UsingDemoKey: r == nil || r.usdaClient == nil || r.usdaClient.IsUsingDemoKey(),
	}
	if len(items) == 0 {
		return validated, MacroTotals{}, summary
	}

	sem := make(chan struct{}, usdaMaxConcurrency)
	var wg sync.WaitGroup
	var errMu sync.Mutex
	var firstErr string

	for i, item := range items {
		wg.Add(1)
		go func(idx int, it MealCompositionItem) {
			defer wg.Done()
			bedcaQ := strings.TrimSpace(it.BEDCAQuery)
			usdaQ := strings.TrimSpace(it.USDAQuery)
			if usdaQ == "" {
				usdaQ = strings.TrimSpace(it.Name)
			}

			out := MealAnalysisItem{
				Name:           it.Name,
				BEDCAQuery:     bedcaQ,
				USDAQuery:      usdaQ,
				EstimatedGrams: it.EstimatedGrams,
				Kcal:           it.Kcal,
				ProteinG:       round1(it.ProteinG),
				CarbsG:         round1(it.CarbsG),
				FatG:           round1(it.FatG),
				Source:         FoodSourceAIInferred,
				FromLocalDB:    false,
				SuggestAddToDB: true,
				Per100g:        derivePer100gFromTotal(it.Kcal, it.ProteinG, it.CarbsG, it.FatG, it.EstimatedGrams),
			}

			// Tier 1: Local DB (user-saved foods + BEDCA)
			if it.EstimatedGrams > 0 {
				if localFood, _ := MatchLocalFood(bedcaQ, it.Name, usdaQ, candidates); localFood != nil {
					factor := float64(it.EstimatedGrams) / 100.0
					out.Kcal = int(math.Round(localFood.KcalPer100g * factor))
					out.ProteinG = round1(localFood.ProteinPer100 * factor)
					out.CarbsG = round1(localFood.CarbsPer100 * factor)
					out.FatG = round1(localFood.FatPer100 * factor)
					out.Source = localFood.Source
					out.FromLocalDB = true
					out.SuggestAddToDB = false
					idCopy := localFood.ID
					out.FoodID = &idCopy
					out.BEDCAID = localFood.BEDCAID
					out.MatchedName = localFood.NameES
					out.Per100g = &MacroPer100g{
						Kcal:     round1(localFood.KcalPer100g),
						ProteinG: round1(localFood.ProteinPer100),
						CarbsG:   round1(localFood.CarbsPer100),
						FatG:     round1(localFood.FatPer100),
					}
					validated[idx] = out
					return
				}
			}

			// Tier 2: Live USDA API fallback
			if r != nil && r.usdaClient != nil && usdaQ != "" && it.EstimatedGrams > 0 {
				sem <- struct{}{}
				match, err := r.usdaClient.SearchFood(ctx, usdaQ)
				<-sem
				if err != nil {
					errMu.Lock()
					if firstErr == "" {
						firstErr = err.Error()
					}
					errMu.Unlock()
				} else if match != nil {
					factor := float64(it.EstimatedGrams) / 100.0
					out.Kcal = int(math.Round(match.Per100g.Kcal * factor))
					out.ProteinG = round1(match.Per100g.ProteinG * factor)
					out.CarbsG = round1(match.Per100g.CarbsG * factor)
					out.FatG = round1(match.Per100g.FatG * factor)
					out.Source = FoodSourceUSDA
					out.FromLocalDB = false
					out.SuggestAddToDB = true
					out.USDAFdcID = match.FdcID
					out.USDADescription = match.Description
					out.USDADataType = match.DataType
					out.MatchedName = match.Description
					p100 := match.Per100g
					out.Per100g = &p100
				}
			}

			validated[idx] = out
		}(i, item)
	}
	wg.Wait()

	var totals MacroTotals
	for _, it := range validated {
		totals.Kcal += it.Kcal
		totals.ProteinG += it.ProteinG
		totals.CarbsG += it.CarbsG
		totals.FatG += it.FatG
		if it.FromLocalDB {
			if it.Source == FoodSourceBEDCA {
				summary.BEDCAItems++
			} else {
				summary.LocalCustomItems++
			}
			summary.ValidatedItems++
		} else if it.Source == FoodSourceUSDA {
			summary.USDAItems++
			summary.ValidatedItems++
		} else {
			summary.AIInferredItems++
			summary.FallbackItems++
		}
	}
	totals.ProteinG = round1(totals.ProteinG)
	totals.CarbsG = round1(totals.CarbsG)
	totals.FatG = round1(totals.FatG)
	if firstErr != "" {
		summary.Warning = fmt.Sprintf("USDA no disponible per als ingredients fora de BEDCA (%s); s'ha usat inferència IA.", firstErr)
	}
	return validated, totals, summary
}
