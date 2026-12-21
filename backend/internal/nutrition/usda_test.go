package nutrition

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) {
	return f(r)
}

func jsonResponse(status int, body string) *http.Response {
	return &http.Response{
		StatusCode: status,
		Header:     http.Header{"Content-Type": []string{"application/json"}},
		Body:       io.NopCloser(strings.NewReader(body)),
	}
}

func TestUSDASearchFoodFoundationEnergy2048And2047(t *testing.T) {
	hc := &http.Client{
		Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
			if r.URL.Path != "/fdc/v1/foods/search" {
				t.Fatalf("unexpected path: %s", r.URL.Path)
			}
			if got := r.URL.Query().Get("api_key"); got != "test-key" {
				t.Fatalf("unexpected api_key: %q", got)
			}
			return jsonResponse(http.StatusOK, `{
				"foods": [
					{
						"fdcId": 2646170,
						"description": "Chicken, broiler or fryers, breast, skinless, boneless, meat only, cooked, grilled",
						"dataType": "Foundation",
						"foodNutrients": [
							{"nutrientId": 2048, "nutrientName": "Energy (Atwater Specific Factors)", "unitName": "KCAL", "value": 165},
							{"nutrientId": 2047, "nutrientName": "Energy (Atwater General Factors)", "unitName": "KCAL", "value": 169},
							{"nutrientId": 1003, "nutrientName": "Protein", "nutrientNumber": "203", "unitName": "G", "value": 31.02},
							{"nutrientId": 1004, "nutrientName": "Total lipid (fat)", "nutrientNumber": "204", "unitName": "G", "value": 3.57},
							{"nutrientId": 1005, "nutrientName": "Carbohydrate, by difference", "nutrientNumber": "205", "unitName": "G", "value": 0}
						]
					}
				]
			}`), nil
		}),
	}

	client := NewUSDAClientWithHTTPClient("test-key", "https://usda.test/fdc/v1", hc)
	match, err := client.SearchFood(context.Background(), "chicken breast cooked grilled")
	if err != nil {
		t.Fatalf("SearchFood failed: %v", err)
	}
	if match == nil {
		t.Fatal("expected match, got nil")
	}
	if match.FdcID != 2646170 || match.DataType != "Foundation" {
		t.Fatalf("unexpected match metadata: %+v", match)
	}
	if match.Per100g.Kcal != 165 || match.Per100g.ProteinG != 31.02 || match.Per100g.FatG != 3.57 {
		t.Fatalf("unexpected per100g: %+v", match.Per100g)
	}

	// Verify 2047 fallback when both 1008 and 2048 are absent.
	hc2 := &http.Client{
		Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
			return jsonResponse(http.StatusOK, `{
				"foods": [
					{
						"fdcId": 999,
						"description": "Oats, cooked",
						"dataType": "Foundation",
						"foodNutrients": [
							{"nutrientId": 2047, "unitName": "KCAL", "value": 71},
							{"nutrientId": 1003, "unitName": "G", "value": 2.5},
							{"nutrientId": 1005, "unitName": "G", "value": 12.0},
							{"nutrientId": 1004, "unitName": "G", "value": 1.5}
						]
					}
				]
			}`), nil
		}),
	}
	client2 := NewUSDAClientWithHTTPClient("test-key", "https://usda.test/fdc/v1", hc2)
	match2, err := client2.SearchFood(context.Background(), "oats cooked")
	if err != nil || match2 == nil || match2.Per100g.Kcal != 71 {
		t.Fatalf("expected 2047 kcal=71, got match=%+v err=%v", match2, err)
	}
}

func TestUSDAValidateItemsSRLegacyScalingAndTotals(t *testing.T) {
	hc := &http.Client{
		Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
			var req usdaSearchRequest
			_ = json.NewDecoder(r.Body).Decode(&req)
			switch req.Query {
			case "white rice cooked":
				return jsonResponse(http.StatusOK, `{
					"foods": [
						{
							"fdcId": 168878,
							"description": "Rice, white, long-grain, regular, enriched, cooked",
							"dataType": "SR Legacy",
							"foodNutrients": [
								{"nutrientId": 1008, "nutrientNumber": "208", "unitName": "KCAL", "value": 130},
								{"nutrientId": 1003, "nutrientNumber": "203", "unitName": "G", "value": 2.69},
								{"nutrientId": 1005, "nutrientNumber": "205", "unitName": "G", "value": 28.17},
								{"nutrientId": 1004, "nutrientNumber": "204", "unitName": "G", "value": 0.28}
							]
						}
					]
				}`), nil
			case "olive oil":
				return jsonResponse(http.StatusOK, `{
					"foods": [
						{
							"fdcId": 171413,
							"description": "Oil, olive, salad or cooking",
							"dataType": "SR Legacy",
							"foodNutrients": [
								{"nutrientId": 1008, "nutrientNumber": "208", "unitName": "KCAL", "value": 884},
								{"nutrientId": 1003, "nutrientNumber": "203", "unitName": "G", "value": 0},
								{"nutrientId": 1005, "nutrientNumber": "205", "unitName": "G", "value": 0},
								{"nutrientId": 1004, "nutrientNumber": "204", "unitName": "G", "value": 100}
							]
						}
					]
				}`), nil
			default:
				return jsonResponse(http.StatusOK, `{"foods":[]}`), nil
			}
		}),
	}

	client := NewUSDAClientWithHTTPClient("k", "https://usda.test/fdc/v1", hc)
	items := []MealCompositionItem{
		{Name: "Arròs blanc cuit", USDAQuery: "white rice cooked", EstimatedGrams: 180, Kcal: 200, ProteinG: 4, CarbsG: 45, FatG: 1},
		{Name: "Oli d'oliva", USDAQuery: "olive oil", EstimatedGrams: 10, Kcal: 90, ProteinG: 0, CarbsG: 0, FatG: 10},
	}

	validated, totals, summary := client.ValidateItems(context.Background(), items)
	if summary.ValidatedItems != 2 || summary.FallbackItems != 0 || summary.TotalItems != 2 {
		t.Fatalf("unexpected summary: %+v", summary)
	}
	if validated[0].Source != "usda" || validated[0].Kcal != 234 || validated[0].CarbsG != 50.7 || validated[0].ProteinG != 4.8 || validated[0].FatG != 0.5 {
		t.Fatalf("unexpected rice scaling: %+v", validated[0])
	}
	if validated[1].Source != "usda" || validated[1].Kcal != 88 || validated[1].FatG != 10 {
		t.Fatalf("unexpected oil scaling: %+v", validated[1])
	}
	if totals.Kcal != 322 || totals.ProteinG != 4.8 || totals.CarbsG != 50.7 || totals.FatG != 10.5 {
		t.Fatalf("unexpected totals: %+v", totals)
	}
}

func TestUSDARawVsCookedDisambiguation(t *testing.T) {
	hc := &http.Client{
		Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
			return jsonResponse(http.StatusOK, `{
				"foods": [
					{
						"fdcId": 1,
						"description": "Chicken, breast, raw",
						"dataType": "Foundation",
						"foodNutrients": [
							{"nutrientId": 1008, "unitName": "KCAL", "value": 120},
							{"nutrientId": 1003, "unitName": "G", "value": 22.5},
							{"nutrientId": 1004, "unitName": "G", "value": 2.6}
						]
					},
					{
						"fdcId": 2,
						"description": "Chicken, breast, breaded, fried, cooked",
						"dataType": "SR Legacy",
						"foodNutrients": [
							{"nutrientId": 1008, "unitName": "KCAL", "value": 260},
							{"nutrientId": 1003, "unitName": "G", "value": 24},
							{"nutrientId": 1004, "unitName": "G", "value": 13}
						]
					},
					{
						"fdcId": 3,
						"description": "Chicken, broilers or fryers, breast, meat only, cooked, grilled",
						"dataType": "SR Legacy",
						"foodNutrients": [
							{"nutrientId": 1008, "unitName": "KCAL", "value": 165},
							{"nutrientId": 1003, "unitName": "G", "value": 31},
							{"nutrientId": 1004, "unitName": "G", "value": 3.6}
						]
					}
				]
			}`), nil
		}),
	}

	client := NewUSDAClientWithHTTPClient("k", "https://usda.test/fdc/v1", hc)
	match, err := client.SearchFood(context.Background(), "chicken breast cooked")
	if err != nil || match == nil {
		t.Fatalf("expected match, got match=%+v err=%v", match, err)
	}
	if match.FdcID != 3 {
		t.Fatalf("expected cooked grilled breast (fdcId 3), got %d (%s)", match.FdcID, match.Description)
	}
}

func TestUSDABrandedFallback(t *testing.T) {
	var calls int32
	hc := &http.Client{
		Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
			atomic.AddInt32(&calls, 1)
			var req usdaSearchRequest
			_ = json.NewDecoder(r.Body).Decode(&req)
			if len(req.DataType) > 0 {
				return jsonResponse(http.StatusOK, `{"foods":[]}`), nil
			}
			return jsonResponse(http.StatusOK, `{
				"foods": [
					{
						"fdcId": 555,
						"description": "SKYR ICELANDIC YOGURT PLAIN",
						"dataType": "Branded",
						"foodNutrients": [
							{"nutrientId": 1008, "unitName": "KCAL", "value": 63},
							{"nutrientId": 1003, "unitName": "G", "value": 11},
							{"nutrientId": 1005, "unitName": "G", "value": 4},
							{"nutrientId": 1004, "unitName": "G", "value": 0.2}
						]
					}
				]
			}`), nil
		}),
	}

	client := NewUSDAClientWithHTTPClient("k", "https://usda.test/fdc/v1", hc)
	match, err := client.SearchFood(context.Background(), "skyr yogurt")
	if err != nil || match == nil {
		t.Fatalf("expected branded match, got %+v err=%v", match, err)
	}
	if match.DataType != "Branded" || match.FdcID != 555 {
		t.Fatalf("unexpected match: %+v", match)
	}
	if atomic.LoadInt32(&calls) != 2 {
		t.Fatalf("expected 2 calls (generic then branded), got %d", calls)
	}
}

func TestUSDARateLimitFallbackAndCache(t *testing.T) {
	// Rate limit fallback
	hc429 := &http.Client{
		Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
			return jsonResponse(http.StatusTooManyRequests, `{"error":{"code":"OVER_RATE_LIMIT"}}`), nil
		}),
	}
	c429 := NewUSDAClientWithHTTPClient("", "https://usda.test/fdc/v1", hc429)
	if !c429.IsUsingDemoKey() {
		t.Fatal("expected IsUsingDemoKey() to be true when apiKey is empty")
	}
	items, totals, summary := c429.ValidateItems(context.Background(), []MealCompositionItem{
		{Name: "Arròs", USDAQuery: "white rice cooked", EstimatedGrams: 150, Kcal: 195, ProteinG: 4, CarbsG: 42, FatG: 0.4},
		{Name: "Salsa misteriosa", USDAQuery: "mystery local sauce xyz", EstimatedGrams: 30, Kcal: 80, ProteinG: 1, CarbsG: 5, FatG: 6},
	})
	if items[0].Source != "usda" || items[0].USDADataType != "SR Legacy (offline)" || items[0].Kcal != 195 {
		t.Fatalf("expected known staple to fall back to local USDA SR Legacy on 429, got %+v", items[0])
	}
	if items[1].Source != "ai_fallback" || items[1].Kcal != 80 {
		t.Fatalf("expected unknown item to fall back to AI macros, got %+v", items[1])
	}
	if totals.Kcal != 275 || summary.ValidatedItems != 1 || summary.FallbackItems != 1 || summary.Warning == "" {
		t.Fatalf("unexpected fallback summary/totals: totals=%+v summary=%+v", totals, summary)
	}

	// Cache avoids duplicate HTTP requests
	var hits int32
	hcCache := &http.Client{
		Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
			atomic.AddInt32(&hits, 1)
			return jsonResponse(http.StatusOK, `{
				"foods": [{
					"fdcId": 77,
					"description": "Broccoli, cooked, boiled",
					"dataType": "SR Legacy",
					"foodNutrients": [
						{"nutrientId": 1008, "unitName": "KCAL", "value": 35},
						{"nutrientId": 1003, "unitName": "G", "value": 2.4},
						{"nutrientId": 1005, "unitName": "G", "value": 7.2},
						{"nutrientId": 1004, "unitName": "G", "value": 0.4}
					]
				}]
			}`), nil
		}),
	}
	cCache := NewUSDAClientWithHTTPClient("k", "https://usda.test/fdc/v1", hcCache)
	if _, err := cCache.SearchFood(context.Background(), "Broccoli Boiled"); err != nil {
		t.Fatalf("first search failed: %v", err)
	}
	if _, err := cCache.SearchFood(context.Background(), "  broccoli boiled "); err != nil {
		t.Fatalf("second search failed: %v", err)
	}
	if atomic.LoadInt32(&hits) != 1 {
		t.Fatalf("expected cache hit with 1 HTTP call, got %d", hits)
	}
}

func TestUSDAPost400RetriesGetThenFallsBackToLocalReference(t *testing.T) {
	// Case 1: POST returns 400, GET returns 200 -> recovers cleanly via GET.
	var sawPost, sawGet bool
	hcGetOK := &http.Client{
		Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
			if r.Method == http.MethodPost {
				sawPost = true
				return jsonResponse(http.StatusBadRequest, `{"error":"Bad Request","message":"Invalid request. Please try again."}`), nil
			}
			sawGet = true
			return jsonResponse(http.StatusOK, `{
				"foods": [{
					"fdcId": 171477,
					"description": "Chicken, breast, cooked, grilled",
					"dataType": "SR Legacy",
					"foodNutrients": [
						{"nutrientId": 1008, "unitName": "KCAL", "value": 165},
						{"nutrientId": 1003, "unitName": "G", "value": 31},
						{"nutrientId": 1004, "unitName": "G", "value": 3.6}
					]
				}]
			}`), nil
		}),
	}
	cGetOK := NewUSDAClientWithHTTPClient("DEMO_KEY", "https://usda.test/fdc/v1", hcGetOK)
	match, err := cGetOK.SearchFood(context.Background(), "chicken breast cooked")
	if err != nil || match == nil || match.FdcID != 171477 {
		t.Fatalf("expected GET fallback success, got match=%+v err=%v", match, err)
	}
	if !sawPost || !sawGet {
		t.Fatalf("expected both POST and GET calls, sawPost=%v sawGet=%v", sawPost, sawGet)
	}

	// Case 2: Both POST and GET return 400 -> known food uses local USDA SR Legacy reference, unknown stays ai_fallback, Warning includes error detail.
	hcBoth400 := &http.Client{
		Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
			return jsonResponse(http.StatusBadRequest, `{"error":"Bad Request","message":"Invalid request. Please try again."}`), nil
		}),
	}
	cBoth400 := NewUSDAClientWithHTTPClient("DEMO_KEY", "https://usda.test/fdc/v1", hcBoth400)
	items, totals, summary := cBoth400.ValidateItems(context.Background(), []MealCompositionItem{
		{Name: "Pit de pollastre", USDAQuery: "chicken breast grilled cooked", EstimatedGrams: 200, Kcal: 300, ProteinG: 55, CarbsG: 0, FatG: 6},
		{Name: "Salsa secreta casa", USDAQuery: "ultra rare mystery sauce zzz", EstimatedGrams: 25, Kcal: 90, ProteinG: 0.5, CarbsG: 4, FatG: 8},
	})
	if items[0].Source != "usda" || items[0].USDADataType != "SR Legacy (offline)" || items[0].Kcal != 330 || items[0].ProteinG != 62 {
		t.Fatalf("expected local USDA match for chicken, got %+v", items[0])
	}
	if items[1].Source != "ai_fallback" || items[1].Kcal != 90 {
		t.Fatalf("expected ai_fallback for unknown sauce, got %+v", items[1])
	}
	if totals.Kcal != 420 || summary.ValidatedItems != 1 || summary.FallbackItems != 1 {
		t.Fatalf("unexpected totals/summary: totals=%+v summary=%+v", totals, summary)
	}
	if !strings.Contains(summary.Warning, "Invalid request. Please try again.") || !strings.Contains(summary.Warning, "HTTP 400") {
		t.Fatalf("expected detailed HTTP 400 warning, got %q", summary.Warning)
	}
}

func TestRedactUSDAErrorHidesAPIKey(t *testing.T) {
	orig := &url.Error{
		Op:  "Post",
		URL: "https://api.nal.usda.gov/fdc/v1/foods/search?api_key=super-secret-123&query=chicken",
		Err: errors.New("connection reset"),
	}
	redacted := redactUSDAError(orig)
	if redacted == nil {
		t.Fatal("expected non-nil redacted error")
	}
	msg := redacted.Error()
	if strings.Contains(msg, "super-secret-123") {
		t.Fatalf("expected api_key to be redacted, got %q", msg)
	}
	if !strings.Contains(msg, "api_key=REDACTED") {
		t.Fatalf("expected api_key=REDACTED in error message, got %q", msg)
	}
}

func TestUSDALocalReferenceMatchesCoffeeWaterWhey(t *testing.T) {
	cases := []struct {
		query string
		want  int
	}{
		{"coffee instant powder", 171892},
		{"water generic", 173647},
		{"whey protein powder isolate", 173170},
	}
	for _, tc := range cases {
		match := lookupLocalUSDAReference(tc.query)
		if match == nil {
			t.Fatalf("expected local USDA match for %q, got nil", tc.query)
		}
		if match.FdcID != tc.want {
			t.Fatalf("lookupLocalUSDAReference(%q) = fdcId %d (%s), want %d", tc.query, match.FdcID, match.Description, tc.want)
		}
	}
	if w := lookupLocalUSDAReference("water generic"); w.Per100g.Kcal != 0 {
		t.Fatalf("expected 0 kcal for water, got %+v", w.Per100g)
	}
}
