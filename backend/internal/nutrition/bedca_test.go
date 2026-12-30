package nutrition

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"math"
	"net/http"
	"os"
	"strings"
	"testing"
)

func TestParseBEDCACSVRealDataset(t *testing.T) {
	f, err := os.Open("../../../data/bedca_foods.csv")
	if err != nil {
		t.Fatalf("failed to open bedca_foods.csv: %v", err)
	}
	defer f.Close()

	foods, err := ParseBEDCACSV(f)
	if err != nil {
		t.Fatalf("ParseBEDCACSV returned error: %v", err)
	}
	if len(foods) < 900 || len(foods) > 1000 {
		t.Fatalf("unexpected BEDCA row count: %d (expected ~957)", len(foods))
	}
	for _, fd := range foods {
		if fd.Source != FoodSourceBEDCA {
			t.Fatalf("food %s has source %q, want %q", fd.NameES, fd.Source, FoodSourceBEDCA)
		}
		if fd.BEDCAID == nil || *fd.BEDCAID <= 0 {
			t.Fatalf("food %s missing valid bedca_id", fd.NameES)
		}
		if fd.SearchText == "" {
			t.Fatalf("food %s missing search_text", fd.NameES)
		}
	}
}

func TestParseBEDCACSVEnergyConversionAndFallback(t *testing.T) {
	csvData := strings.Join([]string{
		"f_id,f_ori_name,f_eng_name,edible_portion,ENERC,PROT,CHO,FAT,ALC,FIBT,SUGAR,FASAT",
		"1,Pollo pechuga,Chicken breast,1.0,460.24,22.0,0,2.5,0,0,0,0.6",
		"2,Alimento sin energia,Food no energy,0.9,,10,20,5,0,,,",
		"3,,Missing Spanish Name,1.0,100,1,1,1,0,,,",
		"0,Bad ID,Bad ID,1.0,100,1,1,1,0,,,",
	}, "\n")

	foods, err := ParseBEDCACSV(strings.NewReader(csvData))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(foods) != 2 {
		t.Fatalf("got %d foods, want 2", len(foods))
	}

	// 460.24 kJ / 4.184 = 110 kcal
	if math.Abs(foods[0].KcalPer100g-110.0) > 0.1 {
		t.Fatalf("food[0] kcal = %v, want ~110", foods[0].KcalPer100g)
	}
	// Atwater fallback: 10*4 + 20*4 + 5*9 = 165 kcal
	if math.Abs(foods[1].KcalPer100g-165.0) > 0.1 {
		t.Fatalf("food[1] kcal = %v, want 165", foods[1].KcalPer100g)
	}
	if foods[1].FiberPer100 != nil || foods[1].SugarPer100 != nil || foods[1].SatFatPer100 != nil {
		t.Fatalf("expected nil optional nutrients for blank CSV cells, got %+v", foods[1])
	}
}

func TestNormalizeFoodText(t *testing.T) {
	got := NormalizeFoodText("  Peçuga de Pollo, cocida / a la plancha! (100%) ")
	want := "pecuga de pollo cocida a la plancha 100"
	if got != want {
		t.Fatalf("NormalizeFoodText = %q, want %q", got, want)
	}
}

func TestMatchLocalFoodQueriesStatesAndStrictMiss(t *testing.T) {
	bedca1 := 101
	bedca2 := 102
	bedca3 := 103
	candidates := []Food{
		{
			ID: 1, Source: FoodSourceBEDCA, BEDCAID: &bedca1,
			NameES: "Arroz blanco, crudo", NameEN: "Rice, white, raw",
			KcalPer100g: 360, ProteinPer100: 7, CarbsPer100: 79, FatPer100: 0.7,
		},
		{
			ID: 2, Source: FoodSourceBEDCA, BEDCAID: &bedca2,
			NameES: "Arroz blanco, cocido", NameEN: "Rice, white, cooked",
			KcalPer100g: 130, ProteinPer100: 2.7, CarbsPer100: 28, FatPer100: 0.3,
		},
		{
			ID: 3, Source: FoodSourceBEDCA, BEDCAID: &bedca3,
			NameES: "Pollo, pechuga, sin piel, plancha", NameEN: "Chicken, breast, grilled",
			KcalPer100g: 165, ProteinPer100: 31, CarbsPer100: 0, FatPer100: 3.6,
		},
	}

	// Spanish cooked rice must prefer cooked over raw.
	match, _ := MatchLocalFood("arroz blanco cocido", "Arròs blanc cuit", "white rice cooked", candidates)
	if match == nil || match.ID != 2 {
		t.Fatalf("expected cooked rice (ID 2), got %+v", match)
	}

	// Raw rice query must prefer raw over cooked.
	match, _ = MatchLocalFood("arroz blanco crudo", "Arròs blanc cru", "white rice raw", candidates)
	if match == nil || match.ID != 1 {
		t.Fatalf("expected raw rice (ID 1), got %+v", match)
	}

	// English fallback matches NameEN.
	match, _ = MatchLocalFood("", "Pit de pollastre", "chicken breast grilled", candidates)
	if match == nil || match.ID != 3 {
		t.Fatalf("expected grilled chicken breast (ID 3), got %+v", match)
	}

	// Unrelated food must strictly miss so caller cascades to USDA / AI inferred.
	match, _ = MatchLocalFood("proteina de suero en polvo", "Whey protein", "whey protein powder", candidates)
	if match != nil {
		t.Fatalf("expected strict miss for whey protein powder, got %+v", match)
	}
}

func TestResolveItemsWithCandidatesWaterfall(t *testing.T) {
	hc := &http.Client{
		Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
			var req struct {
				Query string `json:"query"`
			}
			if r.Body != nil {
				_ = json.NewDecoder(r.Body).Decode(&req)
			}
			var payload map[string]any
			if strings.Contains(strings.ToLower(req.Query), "whey protein") {
				payload = map[string]any{
					"foods": []map[string]any{
						{
							"fdcId":       999001,
							"description": "Whey protein powder isolate",
							"dataType":    "SR Legacy",
							"foodNutrients": []map[string]any{
								{"nutrientId": 1008, "value": 380.0},
								{"nutrientId": 1003, "value": 82.0},
								{"nutrientId": 1005, "value": 4.0},
								{"nutrientId": 1004, "value": 1.5},
							},
						},
					},
				}
			} else {
				payload = map[string]any{"foods": []any{}}
			}
			b, _ := json.Marshal(payload)
			return &http.Response{
				StatusCode: http.StatusOK,
				Header:     http.Header{"Content-Type": []string{"application/json"}},
				Body:       io.NopCloser(bytes.NewReader(b)),
				Request:    r,
			}, nil
		}),
	}

	usdaClient := NewUSDAClientWithHTTPClient("TEST_KEY", "http://usda.mock", hc)
	resolver := NewFoodResolver(nil, usdaClient)

	bedcaID := 200
	userID := "user-123"
	candidates := []Food{
		{
			ID: 10, Source: FoodSourceBEDCA, BEDCAID: &bedcaID,
			NameES: "Pollo, pechuga, plancha", NameEN: "Chicken breast, grilled",
			KcalPer100g: 160, ProteinPer100: 30, CarbsPer100: 0, FatPer100: 4,
		},
		{
			ID: 20, UserID: &userID, Source: FoodSourceAIInferred,
			NameES: "Kéfir proteico Hacendado", NameEN: "Protein kefir",
			KcalPer100g: 60, ProteinPer100: 10, CarbsPer100: 4, FatPer100: 0.2,
		},
	}

	items := []MealCompositionItem{
		{
			Name: "Pit de pollastre planxa", BEDCAQuery: "pollo pechuga plancha", USDAQuery: "chicken breast grilled",
			EstimatedGrams: 200, Kcal: 999, ProteinG: 99, CarbsG: 99, FatG: 99,
		},
		{
			Name: "Kéfir proteico Hacendado", BEDCAQuery: "kefir proteico hacendado", USDAQuery: "protein kefir",
			EstimatedGrams: 150, Kcal: 999, ProteinG: 99, CarbsG: 99, FatG: 99,
		},
		{
			Name: "Batut whey", BEDCAQuery: "proteina suero whey", USDAQuery: "whey protein powder",
			EstimatedGrams: 30, Kcal: 120, ProteinG: 24, CarbsG: 2, FatG: 1,
		},
		{
			Name: "Salsa secreta casolana", BEDCAQuery: "salsa secreta casolana xzy", USDAQuery: "mystery homemade glaze zzz",
			EstimatedGrams: 20, Kcal: 50, ProteinG: 1, CarbsG: 6, FatG: 2.5,
		},
	}

	resolved, totals, summary := resolver.ResolveItemsWithCandidates(context.Background(), candidates, items)
	if len(resolved) != 4 {
		t.Fatalf("got %d resolved items, want 4", len(resolved))
	}

	// 1. BEDCA hit
	if resolved[0].Source != FoodSourceBEDCA || !resolved[0].FromLocalDB || resolved[0].SuggestAddToDB {
		t.Fatalf("item 0 (BEDCA) unexpected metadata: %+v", resolved[0])
	}
	if resolved[0].Kcal != 320 || resolved[0].ProteinG != 60 {
		t.Fatalf("item 0 (BEDCA) macros = %d kcal / %.1fg P, want 320 / 60", resolved[0].Kcal, resolved[0].ProteinG)
	}

	// 2. User-saved custom food preserves its original source and suppresses suggestion
	if resolved[1].Source != FoodSourceAIInferred || !resolved[1].FromLocalDB || resolved[1].SuggestAddToDB {
		t.Fatalf("item 1 (user food) unexpected metadata: %+v", resolved[1])
	}
	if resolved[1].Kcal != 90 || resolved[1].ProteinG != 15 {
		t.Fatalf("item 1 (user food) macros = %d kcal / %.1fg P, want 90 / 15", resolved[1].Kcal, resolved[1].ProteinG)
	}

	// 3. Tier 2 live USDA hit
	if resolved[2].Source != FoodSourceUSDA || resolved[2].FromLocalDB || !resolved[2].SuggestAddToDB {
		t.Fatalf("item 2 (USDA) unexpected metadata: %+v", resolved[2])
	}
	if resolved[2].USDAFdcID != 999001 || resolved[2].Kcal != 114 {
		t.Fatalf("item 2 (USDA) unexpected match/macros: %+v", resolved[2])
	}

	// 4. Tier 3 AI inferred fallback
	if resolved[3].Source != FoodSourceAIInferred || resolved[3].FromLocalDB || !resolved[3].SuggestAddToDB {
		t.Fatalf("item 3 (AI inferred) unexpected metadata: %+v", resolved[3])
	}
	if resolved[3].Kcal != 50 || resolved[3].ProteinG != 1 || resolved[3].CarbsG != 6 || resolved[3].FatG != 2.5 {
		t.Fatalf("item 3 (AI inferred) macros altered: %+v", resolved[3])
	}

	if summary.BEDCAItems != 1 || summary.LocalCustomItems != 1 || summary.USDAItems != 1 || summary.AIInferredItems != 1 {
		t.Fatalf("unexpected summary counts: %+v", summary)
	}
	if totals.Kcal != 320+90+114+50 {
		t.Fatalf("totals.Kcal = %d, want %d", totals.Kcal, 320+90+114+50)
	}
}
