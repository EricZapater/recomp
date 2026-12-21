package nutrition

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"math"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
	"unicode"
)

const (
	defaultUSDABaseURL  = "https://api.nal.usda.gov/fdc/v1"
	usdaDemoKey         = "DEMO_KEY"
	usdaCacheTTL        = 24 * time.Hour
	usdaCacheMaxEntries = 500
	usdaMaxConcurrency  = 4
)

// MacroPer100g represents nutrient values normalized per 100g of food.
type MacroPer100g struct {
	Kcal     float64 `json:"kcal"`
	ProteinG float64 `json:"protein_g"`
	CarbsG   float64 `json:"carbs_g"`
	FatG     float64 `json:"fat_g"`
}

// USDAFoodMatch holds a ranked food match from USDA FoodData Central.
type USDAFoodMatch struct {
	FdcID       int          `json:"fdc_id"`
	Description string       `json:"description"`
	DataType    string       `json:"data_type"`
	Per100g     MacroPer100g `json:"per_100g"`
}

type usdaCacheEntry struct {
	match     *USDAFoodMatch
	expiresAt time.Time
}

// USDAClient queries the USDA FoodData Central REST API v1 with TTL caching.
type USDAClient struct {
	apiKey     string
	baseURL    string
	httpClient *http.Client

	mu    sync.RWMutex
	cache map[string]usdaCacheEntry
}

// NewUSDAClient creates a USDAClient using defaults when apiKey or baseURL are blank.
func NewUSDAClient(apiKey, baseURL string) *USDAClient {
	key := strings.TrimSpace(apiKey)
	if key == "" {
		key = usdaDemoKey
	}
	base := strings.TrimRight(strings.TrimSpace(baseURL), "/")
	if base == "" {
		base = defaultUSDABaseURL
	}
	return &USDAClient{
		apiKey:  key,
		baseURL: base,
		httpClient: &http.Client{
			Timeout: 15 * time.Second,
		},
		cache: make(map[string]usdaCacheEntry),
	}
}

// NewUSDAClientWithHTTPClient creates a USDAClient with a custom http.Client (useful for tests).
func NewUSDAClientWithHTTPClient(apiKey, baseURL string, hc *http.Client) *USDAClient {
	c := NewUSDAClient(apiKey, baseURL)
	if hc != nil {
		c.httpClient = hc
	}
	return c
}

// IsUsingDemoKey reports whether requests use USDA's rate-limited DEMO_KEY.
func (c *USDAClient) IsUsingDemoKey() bool {
	return c == nil || c.apiKey == "" || strings.EqualFold(c.apiKey, usdaDemoKey)
}

type usdaSearchRequest struct {
	Query    string   `json:"query"`
	DataType []string `json:"dataType,omitempty"`
	PageSize int      `json:"pageSize"`
}

type usdaFoodNutrient struct {
	NutrientID     int     `json:"nutrientId"`
	NutrientName   string  `json:"nutrientName"`
	NutrientNumber string  `json:"nutrientNumber"`
	UnitName       string  `json:"unitName"`
	Value          float64 `json:"value"`
}

type usdaFoodItem struct {
	FdcID         int                `json:"fdcId"`
	Description   string             `json:"description"`
	DataType      string             `json:"dataType"`
	FoodNutrients []usdaFoodNutrient `json:"foodNutrients"`
}

type usdaSearchResponse struct {
	Foods []usdaFoodItem `json:"foods"`
}

var usdaPreferredDataTypes = []string{"Foundation", "SR Legacy", "Survey (FNDDS)"}

var usdaStopwords = map[string]bool{
	"with": true, "and": true, "of": true, "in": true, "the": true, "a": true, "an": true, "or": true, "to": true, "for": true, "on": true, "at": true,
	"de": true, "la": true, "el": true, "amb": true, "i": true, "generic": true,
}

var usdaCookedWords = map[string]bool{
	"cooked": true, "grilled": true, "boiled": true, "roasted": true, "baked": true,
	"steamed": true, "poached": true, "sauteed": true, "sautéed": true, "pan-fried": true,
	"fried": true, "broiled": true, "braised": true, "stewed": true, "scrambled": true,
	"simmered": true, "toasted": true,
}

var usdaPenaltyModifiers = []string{
	"breaded", "battered", "fried", "sweetened", "syrup",
	"babyfood", "baby", "fast food", "restaurant", "candied", "frosted", "powder",
}

func (c *USDAClient) getCached(key string) (*USDAFoodMatch, bool) {
	c.mu.RLock()
	entry, ok := c.cache[key]
	c.mu.RUnlock()
	if !ok {
		return nil, false
	}
	if time.Now().After(entry.expiresAt) {
		c.mu.Lock()
		delete(c.cache, key)
		c.mu.Unlock()
		return nil, false
	}
	if entry.match == nil {
		return nil, true
	}
	cp := *entry.match
	return &cp, true
}

func (c *USDAClient) setCached(key string, match *USDAFoodMatch) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if len(c.cache) >= usdaCacheMaxEntries {
		now := time.Now()
		for k, v := range c.cache {
			if now.After(v.expiresAt) {
				delete(c.cache, k)
			}
		}
		if len(c.cache) >= usdaCacheMaxEntries {
			c.cache = make(map[string]usdaCacheEntry)
		}
	}
	var cp *USDAFoodMatch
	if match != nil {
		m := *match
		cp = &m
	}
	c.cache[key] = usdaCacheEntry{
		match:     cp,
		expiresAt: time.Now().Add(usdaCacheTTL),
	}
}

func redactUSDAError(err error) error {
	if err == nil {
		return nil
	}
	var urlErr *url.Error
	if errors.As(err, &urlErr) {
		parsed, parseErr := url.Parse(urlErr.URL)
		if parseErr != nil {
			return fmt.Errorf("%s %v", urlErr.Op, urlErr.Err)
		}
		q := parsed.Query()
		if q.Has("api_key") {
			q.Set("api_key", "REDACTED")
			parsed.RawQuery = q.Encode()
		}
		return &url.Error{Op: urlErr.Op, URL: parsed.String(), Err: urlErr.Err}
	}
	return err
}

func parseUSDAErrorBody(statusCode int, body []byte) error {
	var parsed struct {
		Error   any    `json:"error"`
		Message string `json:"message"`
	}
	detail := strings.TrimSpace(string(body))
	if json.Unmarshal(body, &parsed) == nil {
		if m := strings.TrimSpace(parsed.Message); m != "" {
			detail = m
		} else if s, ok := parsed.Error.(string); ok && strings.TrimSpace(s) != "" {
			detail = strings.TrimSpace(s)
		} else if obj, ok := parsed.Error.(map[string]any); ok {
			if m, ok := obj["message"].(string); ok && strings.TrimSpace(m) != "" {
				detail = strings.TrimSpace(m)
			} else if code, ok := obj["code"].(string); ok && strings.TrimSpace(code) != "" {
				detail = strings.TrimSpace(code)
			}
		}
	}
	if len(detail) > 200 {
		detail = detail[:200] + "..."
	}
	if statusCode == http.StatusTooManyRequests {
		if detail != "" {
			return fmt.Errorf("límit de peticions assolit a USDA API (HTTP 429): %s", detail)
		}
		return fmt.Errorf("límit de peticions assolit a USDA API (HTTP 429)")
	}
	if detail != "" {
		return fmt.Errorf("error USDA API (HTTP %d): %s", statusCode, detail)
	}
	return fmt.Errorf("error USDA API (HTTP %d)", statusCode)
}

func (c *USDAClient) doSearchGet(ctx context.Context, query string) ([]usdaFoodItem, error) {
	params := url.Values{}
	params.Set("api_key", c.apiKey)
	params.Set("query", query)
	params.Set("pageSize", "8")
	endpoint := fmt.Sprintf("%s/foods/search?%s", c.baseURL, params.Encode())

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "Recomp/1.0")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("error connectant amb USDA API: %w", redactUSDAError(err))
	}
	defer resp.Body.Close()

	respBytes, err := io.ReadAll(io.LimitReader(resp.Body, 4*1024*1024))
	if err != nil {
		return nil, err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, parseUSDAErrorBody(resp.StatusCode, respBytes)
	}

	var parsed usdaSearchResponse
	if err := json.Unmarshal(respBytes, &parsed); err != nil {
		return nil, fmt.Errorf("resposta JSON no vàlida de USDA API: %w", err)
	}
	return parsed.Foods, nil
}

func (c *USDAClient) doSearch(ctx context.Context, query string, dataTypes []string) ([]usdaFoodItem, error) {
	endpoint := fmt.Sprintf("%s/foods/search?api_key=%s", c.baseURL, url.QueryEscape(c.apiKey))
	body, err := json.Marshal(usdaSearchRequest{
		Query:    query,
		DataType: dataTypes,
		PageSize: 8,
	})
	if err != nil {
		return nil, err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "Recomp/1.0")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		safeErr := redactUSDAError(err)
		log.Printf("usda search connect error method=POST query=%q demo_key=%t err=%v", query, c.IsUsingDemoKey(), safeErr)
		return nil, fmt.Errorf("error connectant amb USDA API: %w", safeErr)
	}
	defer resp.Body.Close()

	respBytes, err := io.ReadAll(io.LimitReader(resp.Body, 4*1024*1024))
	if err != nil {
		return nil, err
	}
	if resp.StatusCode == http.StatusBadRequest {
		// USDA's gateway occasionally rejects POST JSON with 400; retry once via clean GET.
		if getFoods, getErr := c.doSearchGet(ctx, query); getErr == nil {
			log.Printf("usda search POST returned HTTP 400 for query=%q; GET fallback succeeded (results=%d)", query, len(getFoods))
			return getFoods, nil
		} else {
			postErr := parseUSDAErrorBody(resp.StatusCode, respBytes)
			log.Printf("usda search failed query=%q demo_key=%t post_err=%v get_err=%v", query, c.IsUsingDemoKey(), postErr, getErr)
			return nil, postErr
		}
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		apiErr := parseUSDAErrorBody(resp.StatusCode, respBytes)
		log.Printf("usda search failed method=POST query=%q status=%d demo_key=%t err=%v", query, resp.StatusCode, c.IsUsingDemoKey(), apiErr)
		return nil, apiErr
	}

	var parsed usdaSearchResponse
	if err := json.Unmarshal(respBytes, &parsed); err != nil {
		log.Printf("usda search invalid JSON method=POST query=%q err=%v", query, err)
		return nil, fmt.Errorf("resposta JSON no vàlida de USDA API: %w", err)
	}
	return parsed.Foods, nil
}

// SearchFood looks up a single ingredient query in USDA FoodData Central and returns the best scored match.
func (c *USDAClient) SearchFood(ctx context.Context, query string) (*USDAFoodMatch, error) {
	cleanQuery := strings.TrimSpace(query)
	if cleanQuery == "" {
		return nil, nil
	}
	cacheKey := strings.ToLower(cleanQuery)
	if cached, hit := c.getCached(cacheKey); hit {
		return cached, nil
	}

	// 1. Preferred generic datasets (Foundation, SR Legacy, Survey)
	foods, err := c.doSearch(ctx, cleanQuery, usdaPreferredDataTypes)
	if err != nil {
		return nil, err
	}
	if best := pickBestUSDAMatch(cleanQuery, foods); best != nil {
		c.setCached(cacheKey, best)
		return best, nil
	}

	// 2. Fallback without dataType filter (allows Branded)
	foods, err = c.doSearch(ctx, cleanQuery, nil)
	if err != nil {
		return nil, err
	}
	if best := pickBestUSDAMatch(cleanQuery, foods); best != nil {
		c.setCached(cacheKey, best)
		return best, nil
	}

	// 3. Simplified query (first 2 significant tokens) against preferred datasets
	tokens := significantTokens(cleanQuery)
	if len(tokens) > 2 {
		simplified := strings.Join(tokens[:2], " ")
		foods, err = c.doSearch(ctx, simplified, usdaPreferredDataTypes)
		if err != nil {
			return nil, err
		}
		if best := pickBestUSDAMatch(cleanQuery, foods); best != nil {
			c.setCached(cacheKey, best)
			return best, nil
		}
	}

	return nil, nil
}

func tokenizeWords(s string) []string {
	var tokens []string
	var cur strings.Builder
	flush := func() {
		if cur.Len() > 0 {
			tokens = append(tokens, cur.String())
			cur.Reset()
		}
	}
	for _, r := range strings.ToLower(s) {
		if unicode.IsLetter(r) || unicode.IsDigit(r) || r == '-' {
			cur.WriteRune(r)
		} else {
			flush()
		}
	}
	flush()
	return tokens
}

func significantTokens(s string) []string {
	raw := tokenizeWords(s)
	out := make([]string, 0, len(raw))
	seen := make(map[string]bool, len(raw))
	for _, tok := range raw {
		if tok == "-" || len(tok) <= 1 || usdaStopwords[tok] || seen[tok] {
			continue
		}
		seen[tok] = true
		out = append(out, tok)
	}
	return out
}

func isZeroCalBeverageQuery(queryLower string) bool {
	return strings.Contains(queryLower, "water") ||
		strings.Contains(queryLower, "coffee") ||
		strings.Contains(queryLower, "tea")
}

func extractPer100g(nutrients []usdaFoodNutrient) MacroPer100g {
	var m MacroPer100g
	var kcal1008 float64
	var has1008 bool
	var kcal2048 float64
	var has2048 bool
	var kcal2047 float64
	var has2047 bool
	var kjVal float64
	var hasKJ bool

	for _, n := range nutrients {
		unit := strings.ToUpper(strings.TrimSpace(n.UnitName))
		switch {
		case n.NutrientID == 1003 || n.NutrientNumber == "203":
			if n.Value > m.ProteinG {
				m.ProteinG = n.Value
			}
		case n.NutrientID == 1004 || n.NutrientNumber == "204":
			if n.Value > m.FatG {
				m.FatG = n.Value
			}
		case n.NutrientID == 1005 || n.NutrientNumber == "205":
			if n.Value > m.CarbsG {
				m.CarbsG = n.Value
			}
		case (n.NutrientID == 1008 || n.NutrientNumber == "208") && (unit == "KCAL" || unit == ""):
			kcal1008 = n.Value
			has1008 = true
		case n.NutrientID == 2048 && (unit == "KCAL" || unit == ""):
			kcal2048 = n.Value
			has2048 = true
		case n.NutrientID == 2047 && (unit == "KCAL" || unit == ""):
			kcal2047 = n.Value
			has2047 = true
		case n.NutrientID == 1062 || (n.NutrientID == 1008 && unit == "KJ") || (n.NutrientNumber == "268"):
			if n.Value > kjVal {
				kjVal = n.Value
				hasKJ = true
			}
		}
	}

	switch {
	case has1008 && kcal1008 > 0:
		m.Kcal = kcal1008
	case has2048 && kcal2048 > 0:
		m.Kcal = kcal2048
	case has2047 && kcal2047 > 0:
		m.Kcal = kcal2047
	case hasKJ && kjVal > 0:
		m.Kcal = kjVal / 4.184
	case m.ProteinG > 0 || m.CarbsG > 0 || m.FatG > 0:
		m.Kcal = 4*m.ProteinG + 4*m.CarbsG + 9*m.FatG
	}

	return m
}

func hasCookedToken(tokens map[string]bool) bool {
	for tok := range tokens {
		if usdaCookedWords[tok] {
			return true
		}
	}
	return false
}

func scoreUSDACandidate(query string, food usdaFoodItem, rankIdx int) float64 {
	score := math.Max(0, float64(8-rankIdx)) * 1.5

	switch food.DataType {
	case "Foundation":
		score += 6
	case "SR Legacy":
		score += 5
	case "Survey (FNDDS)":
		score += 3
	default:
		score += 0
	}

	qTokens := significantTokens(query)
	dTokensList := significantTokens(food.Description)
	qSet := make(map[string]bool, len(qTokens))
	for _, t := range qTokens {
		qSet[t] = true
	}
	dSet := make(map[string]bool, len(dTokensList))
	for _, t := range dTokensList {
		dSet[t] = true
	}

	if len(qSet) > 0 {
		matched := 0
		for qt := range qSet {
			if dSet[qt] {
				matched++
				continue
			}
			for dt := range dSet {
				if len(qt) >= 3 && len(dt) >= 3 && (strings.HasPrefix(dt, qt) || strings.HasPrefix(qt, dt)) {
					matched++
					break
				}
			}
		}
		score += 12.0 * (float64(matched) / float64(len(qSet)))
	}

	qCooked := hasCookedToken(qSet)
	dCooked := hasCookedToken(dSet)
	qRaw := qSet["raw"]
	dRaw := dSet["raw"]

	if qCooked {
		if dRaw && !dCooked {
			score -= 15
		} else if dCooked {
			score += 6
		}
	} else if qRaw {
		if dRaw {
			score += 6
		} else if dCooked {
			score -= 12
		}
	}

	qLower := strings.ToLower(query)
	dLower := strings.ToLower(food.Description)
	for _, mod := range usdaPenaltyModifiers {
		if strings.Contains(dLower, mod) && !strings.Contains(qLower, mod) {
			score -= 8
		}
	}

	return score
}

func pickBestUSDAMatch(query string, foods []usdaFoodItem) *USDAFoodMatch {
	qLower := strings.ToLower(strings.TrimSpace(query))
	allowZero := isZeroCalBeverageQuery(qLower)

	var best *USDAFoodMatch
	bestScore := math.Inf(-1)

	for i, food := range foods {
		if food.FdcID <= 0 || strings.TrimSpace(food.Description) == "" {
			continue
		}
		per100 := extractPer100g(food.FoodNutrients)
		if !allowZero && per100.Kcal == 0 && per100.ProteinG == 0 && per100.CarbsG == 0 && per100.FatG == 0 {
			continue
		}
		sc := scoreUSDACandidate(query, food, i)
		if sc > bestScore {
			bestScore = sc
			best = &USDAFoodMatch{
				FdcID:       food.FdcID,
				Description: strings.TrimSpace(food.Description),
				DataType:    strings.TrimSpace(food.DataType),
				Per100g:     per100,
			}
		}
	}
	return best
}

func round1(v float64) float64 {
	return math.Round(v*10) / 10
}

// ValidateItems resolves each composition item against USDA FoodData Central concurrently,
// scales per-100g macros to EstimatedGrams, falls back to AI estimates per item on miss/error,
// and deterministically computes totals.
func (c *USDAClient) ValidateItems(ctx context.Context, items []MealCompositionItem) ([]MealAnalysisItem, MacroTotals, USDAValidationSummary) {
	validated := make([]MealAnalysisItem, len(items))
	summary := USDAValidationSummary{
		TotalItems:   len(items),
		UsingDemoKey: c.IsUsingDemoKey(),
	}

	if len(items) == 0 {
		return validated, MacroTotals{}, summary
	}

	sem := make(chan struct{}, usdaMaxConcurrency)
	var wg sync.WaitGroup
	var errMu sync.Mutex
	var firstErr string
	var usedLocalFallback bool

	for i, item := range items {
		wg.Add(1)
		go func(idx int, it MealCompositionItem) {
			defer wg.Done()
			query := strings.TrimSpace(it.USDAQuery)
			if query == "" {
				query = strings.TrimSpace(it.Name)
			}

			out := MealAnalysisItem{
				Name:           it.Name,
				USDAQuery:      query,
				EstimatedGrams: it.EstimatedGrams,
				Kcal:           it.Kcal,
				ProteinG:       round1(it.ProteinG),
				CarbsG:         round1(it.CarbsG),
				FatG:           round1(it.FatG),
				Source:         "ai_fallback",
			}

			if c != nil && query != "" && it.EstimatedGrams > 0 {
				sem <- struct{}{}
				match, err := c.SearchFood(ctx, query)
				<-sem
				if err != nil {
					errMu.Lock()
					if firstErr == "" {
						firstErr = err.Error()
					}
					errMu.Unlock()
					// Fall back to curated official USDA SR Legacy reference ONLY on live API error.
					if localMatch := lookupLocalUSDAReference(query); localMatch != nil {
						match = localMatch
						errMu.Lock()
						usedLocalFallback = true
						errMu.Unlock()
					}
				}
				if match != nil {
					factor := float64(it.EstimatedGrams) / 100.0
					out.Kcal = int(math.Round(match.Per100g.Kcal * factor))
					out.ProteinG = round1(match.Per100g.ProteinG * factor)
					out.CarbsG = round1(match.Per100g.CarbsG * factor)
					out.FatG = round1(match.Per100g.FatG * factor)
					out.Source = "usda"
					out.USDAFdcID = match.FdcID
					out.USDADescription = match.Description
					out.USDADataType = match.DataType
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
		if it.Source == "usda" {
			summary.ValidatedItems++
		} else {
			summary.FallbackItems++
		}
	}
	totals.ProteinG = round1(totals.ProteinG)
	totals.CarbsG = round1(totals.CarbsG)
	totals.FatG = round1(totals.FatG)
	if firstErr != "" {
		log.Printf("usda validate degraded total=%d validated=%d fallback=%d local_ref=%t demo_key=%t err=%s",
			summary.TotalItems, summary.ValidatedItems, summary.FallbackItems, usedLocalFallback, summary.UsingDemoKey, firstErr)
	}
	if firstErr != "" && usedLocalFallback {
		summary.Warning = fmt.Sprintf("API USDA en directe no disponible (%s); s'han usat valors oficials USDA locals quan ha estat possible.", firstErr)
	} else {
		summary.Warning = firstErr
	}

	return validated, totals, summary
}
