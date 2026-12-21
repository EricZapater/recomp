package nutrition

import (
	"math"
	"strings"
)

type localUSDAFood struct {
	fdcID       int
	description string
	per100g     MacroPer100g
	aliases     []string
}

// Curated subset of official USDA SR Legacy / Foundation food compositions (per 100g)
// used strictly as a resilience fallback when the live USDA FoodData Central API returns errors.
var localUSDAReferenceFoods = []localUSDAFood{
	// Poultry & meats
	{171477, "Chicken, broilers or fryers, breast, meat only, cooked, grilled", MacroPer100g{165, 31.0, 0.0, 3.6}, []string{"chicken breast cooked", "chicken breast grilled", "grilled chicken", "chicken breast"}},
	{171077, "Chicken, broilers or fryers, breast, meat only, raw", MacroPer100g{120, 22.5, 0.0, 2.6}, []string{"chicken breast raw"}},
	{172386, "Chicken, broilers or fryers, thigh, meat only, cooked, roasted", MacroPer100g{209, 26.0, 0.0, 10.9}, []string{"chicken thigh cooked", "chicken thigh roasted", "chicken thigh"}},
	{171499, "Turkey, all classes, breast, meat only, cooked, roasted", MacroPer100g{135, 30.1, 0.0, 1.0}, []string{"turkey breast cooked", "turkey breast grilled", "turkey breast", "turkey"}},
	{174036, "Beef, ground, 93% lean meat / 7% fat, crumbles, cooked, pan-browned", MacroPer100g{182, 26.1, 0.0, 8.0}, []string{"lean ground beef cooked", "ground beef cooked", "minced beef cooked", "beef cooked"}},
	{174032, "Beef, ground, 93% lean meat / 7% fat, raw", MacroPer100g{152, 20.9, 0.0, 7.0}, []string{"lean ground beef raw", "ground beef raw"}},
	{171790, "Beef, tenderloin, steak, separable lean only, cooked, grilled", MacroPer100g{199, 29.0, 0.0, 8.2}, []string{"beef steak cooked", "steak grilled", "beef tenderloin cooked"}},
	{167820, "Pork, fresh, loin, tenderloin, separable lean only, cooked, roasted", MacroPer100g{143, 26.2, 0.0, 3.5}, []string{"pork loin cooked", "pork tenderloin cooked", "pork loin"}},
	{174570, "Pork, cured, ham, sliced, extra lean", MacroPer100g{120, 19.5, 1.5, 3.5}, []string{"ham cooked", "sliced ham", "jamon", "york ham"}},
	{168265, "Pork, cured, jamon serrano", MacroPer100g{241, 31.0, 0.0, 13.0}, []string{"serrano ham", "cured ham", "iberico ham", "prosciutto"}},

	// Fish & seafood
	{175168, "Fish, salmon, Atlantic, farmed, cooked, dry heat", MacroPer100g{206, 22.1, 0.0, 12.4}, []string{"salmon cooked", "salmon baked", "salmon grilled", "salmon"}},
	{175167, "Fish, salmon, Atlantic, farmed, raw", MacroPer100g{208, 20.4, 0.0, 13.4}, []string{"salmon raw", "smoked salmon"}},
	{175159, "Fish, tuna, light, canned in water, drained solids", MacroPer100g{116, 25.5, 0.0, 0.8}, []string{"tuna canned water", "canned tuna", "tuna drained", "tuna"}},
	{173706, "Fish, tuna, light, canned in oil, drained solids", MacroPer100g{198, 29.1, 0.0, 8.2}, []string{"tuna canned oil", "tuna in oil"}},
	{171956, "Fish, cod, Atlantic, cooked, dry heat", MacroPer100g{105, 22.8, 0.0, 0.9}, []string{"cod cooked", "hake cooked", "white fish cooked", "merluza cooked"}},
	{175180, "Crustaceans, shrimp, cooked, moist heat", MacroPer100g{99, 24.0, 0.2, 0.3}, []string{"shrimp cooked", "prawns cooked", "shrimp", "gambas"}},
	{174223, "Mollusks, squid, cooked", MacroPer100g{175, 17.9, 7.8, 7.5}, []string{"squid cooked", "calamari cooked"}},
	{175139, "Fish, sardine, Atlantic, canned in oil, drained solids", MacroPer100g{208, 24.6, 0.0, 11.5}, []string{"sardines canned", "sardines"}},

	// Eggs & dairy
	{173424, "Egg, whole, cooked, hard-boiled", MacroPer100g{155, 12.6, 1.1, 10.6}, []string{"egg boiled", "hard boiled egg", "egg cooked", "egg"}},
	{172187, "Egg, whole, cooked, scrambled", MacroPer100g{149, 10.0, 1.6, 11.0}, []string{"egg scrambled cooked", "scrambled eggs", "omelette"}},
	{171287, "Egg, whole, raw, fresh", MacroPer100g{143, 12.6, 0.7, 9.5}, []string{"egg raw"}},
	{172183, "Egg, white, raw, fresh", MacroPer100g{52, 10.9, 0.7, 0.2}, []string{"egg white", "egg whites cooked", "egg whites"}},
	{170903, "Yogurt, Greek, plain, nonfat", MacroPer100g{59, 10.2, 3.6, 0.4}, []string{"greek yogurt plain nonfat", "greek yogurt nonfat", "skyr yogurt", "skyr"}},
	{171304, "Yogurt, Greek, plain, whole milk", MacroPer100g{97, 9.0, 3.6, 5.0}, []string{"greek yogurt", "plain yogurt", "yogurt"}},
	{172186, "Cheese, cottage, lowfat, 1% milkfat", MacroPer100g{72, 12.4, 2.7, 1.0}, []string{"cottage cheese", "fresh cheese", "queso fresco batido"}},
	{170845, "Cheese, mozzarella, part skim milk", MacroPer100g{254, 24.3, 2.8, 15.9}, []string{"mozzarella cheese", "mozzarella"}},
	{173414, "Cheese, cheddar", MacroPer100g{403, 22.8, 3.1, 33.3}, []string{"cheddar cheese", "cheddar", "cheese"}},
	{171265, "Milk, reduced fat, fluid, 2% milkfat", MacroPer100g{50, 3.3, 4.8, 2.0}, []string{"semi skimmed milk", "milk 2%", "milk"}},
	{171267, "Milk, nonfat, fluid, with added vitamin A and vitamin D", MacroPer100g{34, 3.4, 5.0, 0.1}, []string{"skim milk", "skimmed milk", "nonfat milk"}},
	{173410, "Butter, salted", MacroPer100g{717, 0.9, 0.1, 81.1}, []string{"butter"}},
	{173170, "Beverages, Whey protein powder, isolate", MacroPer100g{370, 80.0, 6.0, 3.0}, []string{"whey protein", "whey protein powder", "whey protein powder isolate", "protein powder", "whey isolate"}},
	{174741, "Cheese, parmesan, grated", MacroPer100g{420, 28.4, 13.9, 27.8}, []string{"parmesan cheese", "parmesan"}},

	// Grains, starches & legumes
	{168878, "Rice, white, long-grain, regular, enriched, cooked", MacroPer100g{130, 2.7, 28.2, 0.3}, []string{"white rice cooked", "rice cooked", "basmati rice cooked", "jasmine rice cooked", "white rice"}},
	{168877, "Rice, white, long-grain, regular, raw, enriched", MacroPer100g{365, 7.1, 80.0, 0.7}, []string{"white rice raw", "rice raw"}},
	{168875, "Rice, brown, long-grain, cooked", MacroPer100g{123, 2.7, 25.6, 1.0}, []string{"brown rice cooked", "brown rice"}},
	{168936, "Pasta, cooked, enriched, without added salt", MacroPer100g{158, 5.8, 30.9, 0.9}, []string{"pasta cooked", "spaghetti cooked", "macaroni cooked", "noodles cooked", "pasta"}},
	{168928, "Pasta, whole-wheat, cooked", MacroPer100g{124, 5.3, 26.5, 0.5}, []string{"whole wheat pasta cooked", "whole grain pasta cooked"}},
	{170032, "Potatoes, boiled, cooked in skin, flesh, without salt", MacroPer100g{87, 1.9, 20.1, 0.1}, []string{"potato boiled", "potatoes boiled", "potato cooked", "potato"}},
	{170028, "Potatoes, baked, flesh and skin, without salt", MacroPer100g{93, 2.5, 21.2, 0.1}, []string{"potato baked", "potato roasted", "french fries oven"}},
	{168483, "Sweet potato, cooked, baked in skin, flesh, without salt", MacroPer100g{90, 2.0, 20.7, 0.2}, []string{"sweet potato cooked", "sweet potato baked", "sweet potato roasted", "sweet potato"}},
	{173904, "Cereals, oats, regular and quick, not fortified, dry", MacroPer100g{389, 16.9, 66.3, 6.9}, []string{"oats raw", "rolled oats", "oatmeal dry", "oats"}},
	{173905, "Cereals, oats, regular and quick, unenriched, cooked with water", MacroPer100g{71, 2.5, 12.0, 1.5}, []string{"oats cooked", "oatmeal cooked", "porridge"}},
	{172688, "Bread, whole-wheat, commercially prepared", MacroPer100g{247, 13.0, 41.3, 3.4}, []string{"whole wheat bread", "whole grain bread", "toast whole wheat", "bread whole"}},
	{172687, "Bread, white, commercially prepared", MacroPer100g{266, 8.9, 49.4, 3.3}, []string{"white bread", "bread", "toast", "baguette"}},
	{168917, "Quinoa, cooked", MacroPer100g{120, 4.4, 21.3, 1.9}, []string{"quinoa cooked", "quinoa"}},
	{172421, "Lentils, mature seeds, cooked, boiled, without salt", MacroPer100g{116, 9.0, 20.1, 0.4}, []string{"lentils cooked", "lentils boiled", "lentils"}},
	{173757, "Chickpeas (garbanzo beans), mature seeds, cooked, boiled", MacroPer100g{164, 8.9, 27.4, 2.6}, []string{"chickpeas cooked", "chickpeas boiled", "garbanzo beans", "chickpeas"}},
	{173735, "Beans, black, mature seeds, cooked, boiled", MacroPer100g{132, 8.9, 23.7, 0.5}, []string{"black beans cooked", "beans cooked", "kidney beans cooked"}},
	{174289, "Hummus, commercial", MacroPer100g{166, 7.9, 14.3, 9.6}, []string{"hummus"}},
	{172475, "Tofu, firm, prepared with calcium sulfate", MacroPer100g{144, 17.3, 2.8, 8.7}, []string{"tofu firm", "tofu cooked", "tofu"}},
	{170285, "Corn, sweet, yellow, canned, drained", MacroPer100g{86, 3.2, 19.0, 1.2}, []string{"corn canned", "sweet corn"}},
	{170420, "Peas, green, cooked, boiled", MacroPer100g{84, 5.4, 15.6, 0.2}, []string{"green peas cooked", "peas cooked", "peas"}},
	{172803, "Tortillas, ready-to-bake or -fry, flour", MacroPer100g{306, 8.2, 51.6, 7.1}, []string{"tortilla wrap", "wheat tortilla", "wrap"}},

	// Fats, nuts & seeds
	{171413, "Oil, olive, salad or cooking", MacroPer100g{884, 0.0, 0.0, 100.0}, []string{"olive oil", "extra virgin olive oil", "cooking oil", "oil"}},
	{171705, "Avocados, raw, all commercial varieties", MacroPer100g{160, 2.0, 8.5, 14.7}, []string{"avocado raw", "avocado"}},
	{170567, "Nuts, almonds", MacroPer100g{579, 21.2, 21.6, 49.9}, []string{"almonds", "almond"}},
	{170187, "Nuts, walnuts, english", MacroPer100g{654, 15.2, 13.7, 65.2}, []string{"walnuts", "walnut"}},
	{172470, "Peanut butter, smooth style, without salt", MacroPer100g{588, 25.1, 20.0, 50.4}, []string{"peanut butter"}},
	{170554, "Seeds, chia seeds, dried", MacroPer100g{486, 16.5, 42.1, 30.7}, []string{"chia seeds", "chia"}},
	{170162, "Nuts, cashew nuts, raw", MacroPer100g{553, 18.2, 30.2, 43.9}, []string{"cashews", "cashew"}},
	{170581, "Nuts, pistachio nuts, dry roasted", MacroPer100g{560, 20.2, 27.2, 45.3}, []string{"pistachios"}},
	{170273, "Chocolate, dark, 70-85% cacao solids", MacroPer100g{598, 7.8, 45.9, 42.6}, []string{"dark chocolate", "chocolate 85%", "chocolate 70%"}},
	{169640, "Honey", MacroPer100g{304, 0.3, 82.4, 0.0}, []string{"honey"}},
	{171346, "Mayonnaise, regular", MacroPer100g{680, 1.0, 0.6, 74.9}, []string{"mayonnaise", "mayo"}},

	// Fruits
	{173944, "Bananas, raw", MacroPer100g{89, 1.1, 22.8, 0.3}, []string{"banana raw", "banana"}},
	{171688, "Apples, raw, with skin", MacroPer100g{52, 0.3, 13.8, 0.2}, []string{"apple raw", "apple"}},
	{169097, "Oranges, raw, all commercial varieties", MacroPer100g{47, 0.9, 11.8, 0.1}, []string{"orange raw", "orange"}},
	{167762, "Strawberries, raw", MacroPer100g{32, 0.7, 7.7, 0.3}, []string{"strawberries raw", "strawberries", "strawberry"}},
	{171711, "Blueberries, raw", MacroPer100g{57, 0.7, 14.5, 0.3}, []string{"blueberries raw", "blueberries", "blueberry"}},
	{168153, "Kiwi fruit, green, raw", MacroPer100g{61, 1.1, 14.7, 0.5}, []string{"kiwi raw", "kiwi"}},
	{169910, "Mango, raw", MacroPer100g{60, 0.8, 15.0, 0.4}, []string{"mango raw", "mango"}},
	{169124, "Pineapple, raw, all varieties", MacroPer100g{50, 0.5, 13.1, 0.1}, []string{"pineapple raw", "pineapple"}},
	{169118, "Pears, raw", MacroPer100g{57, 0.4, 15.2, 0.1}, []string{"pear raw", "pear"}},
	{174683, "Grapes, red or green, raw", MacroPer100g{69, 0.7, 18.1, 0.2}, []string{"grapes raw", "grapes"}},
	{167765, "Watermelon, raw", MacroPer100g{30, 0.6, 7.6, 0.2}, []string{"watermelon raw", "watermelon"}},

	// Vegetables
	{170379, "Broccoli, cooked, boiled, drained, without salt", MacroPer100g{35, 2.4, 7.2, 0.4}, []string{"broccoli boiled", "broccoli cooked", "broccoli steamed", "broccoli"}},
	{170378, "Broccoli, raw", MacroPer100g{34, 2.8, 6.6, 0.4}, []string{"broccoli raw"}},
	{168462, "Spinach, raw", MacroPer100g{23, 2.9, 3.6, 0.4}, []string{"spinach raw", "spinach"}},
	{168463, "Spinach, cooked, boiled, drained", MacroPer100g{23, 3.0, 3.8, 0.3}, []string{"spinach cooked", "spinach boiled"}},
	{170457, "Tomatoes, red, ripe, raw", MacroPer100g{18, 0.9, 3.9, 0.2}, []string{"tomato raw", "tomatoes", "tomato", "cherry tomato"}},
	{169249, "Lettuce, romaine, raw", MacroPer100g{17, 1.2, 3.3, 0.3}, []string{"lettuce raw", "lettuce", "salad greens", "mixed salad"}},
	{168409, "Cucumber, with peel, raw", MacroPer100g{15, 0.7, 3.6, 0.1}, []string{"cucumber raw", "cucumber"}},
	{169291, "Squash, summer, zucchini, includes skin, raw", MacroPer100g{17, 1.2, 3.1, 0.3}, []string{"zucchini raw", "zucchini cooked", "zucchini grilled", "courgette", "zucchini"}},
	{170108, "Peppers, sweet, red, raw", MacroPer100g{31, 1.0, 6.0, 0.3}, []string{"red bell pepper", "bell pepper", "pepper raw", "pepper cooked"}},
	{170393, "Carrots, raw", MacroPer100g{41, 0.9, 9.6, 0.2}, []string{"carrot raw", "carrots", "carrot"}},
	{170000, "Onions, raw", MacroPer100g{40, 1.1, 9.3, 0.1}, []string{"onion raw", "onion cooked", "onion"}},
	{169251, "Mushrooms, white, raw", MacroPer100g{22, 3.1, 3.3, 0.3}, []string{"mushrooms raw", "mushrooms cooked", "mushrooms", "mushroom"}},
	{169961, "Beans, snap, green, cooked, boiled, drained", MacroPer100g{35, 1.9, 7.9, 0.2}, []string{"green beans cooked", "green beans boiled", "green beans"}},
	{168389, "Asparagus, cooked, boiled, drained", MacroPer100g{22, 2.4, 4.1, 0.2}, []string{"asparagus cooked", "asparagus grilled", "asparagus"}},
	{169228, "Eggplant, cooked, boiled", MacroPer100g{35, 0.8, 8.7, 0.2}, []string{"eggplant cooked", "eggplant grilled", "aubergine"}},
	{169986, "Cauliflower, cooked, boiled", MacroPer100g{23, 1.8, 4.1, 0.5}, []string{"cauliflower cooked", "cauliflower"}},
	{169975, "Cabbage, raw", MacroPer100g{25, 1.3, 5.8, 0.1}, []string{"cabbage raw", "cabbage"}},
	{169230, "Garlic, raw", MacroPer100g{149, 6.4, 33.1, 0.5}, []string{"garlic"}},

	// Beverages & pantry
	{171890, "Beverages, coffee, brewed, prepared with tap water", MacroPer100g{1, 0.1, 0.0, 0.0}, []string{"coffee", "espresso", "black coffee"}},
	{171892, "Beverages, coffee, instant, regular, powder", MacroPer100g{353, 12.2, 75.4, 0.5}, []string{"coffee instant powder", "instant coffee powder", "instant coffee", "soluble coffee"}},
	{173647, "Beverages, water, tap, drinking", MacroPer100g{0, 0.0, 0.0, 0.0}, []string{"water", "tap water", "drinking water", "mineral water"}},
	{171917, "Beverages, tea, green, brewed", MacroPer100g{1, 0.2, 0.0, 0.0}, []string{"green tea", "tea"}},
	{172420, "Soy sauce made from soy and wheat (shoyu)", MacroPer100g{53, 8.1, 4.9, 0.6}, []string{"soy sauce"}},
	{171186, "Catsup (ketchup)", MacroPer100g{101, 1.0, 27.4, 0.1}, []string{"ketchup"}},
	{171654, "Vinegar, balsamic", MacroPer100g{88, 0.5, 17.0, 0.0}, []string{"balsamic vinegar", "vinegar"}},
	{170460, "Sauce, tomato, canned", MacroPer100g{29, 1.3, 7.0, 0.2}, []string{"tomato sauce", "passata"}},
}

// lookupLocalUSDAReference finds a high-confidence match from the embedded official USDA SR Legacy table.
// Returns nil when no strong match exists so unknown or complex dishes fall back to AI estimates.
func lookupLocalUSDAReference(query string) *USDAFoodMatch {
	cleanQuery := strings.ToLower(strings.TrimSpace(query))
	if cleanQuery == "" {
		return nil
	}
	qTokens := significantTokens(cleanQuery)
	if len(qTokens) == 0 {
		return nil
	}
	qSet := make(map[string]bool, len(qTokens))
	for _, t := range qTokens {
		qSet[t] = true
	}
	qCooked := hasCookedToken(qSet)
	qRaw := qSet["raw"]

	var best *localUSDAFood
	bestScore := 0.0

	for i := range localUSDAReferenceFoods {
		cand := &localUSDAReferenceFoods[i]
		score := 0.0

		// Exact alias match gets highest score.
		for _, alias := range cand.aliases {
			if cleanQuery == alias {
				score = 100
				break
			}
			aTokens := significantTokens(alias)
			if len(aTokens) == 0 {
				continue
			}
			matched := 0
			for _, qt := range qTokens {
				for _, at := range aTokens {
					if qt == at {
						matched++
						break
					}
				}
			}
			if matched == 0 {
				continue
			}
			qCov := float64(matched) / float64(len(qTokens))
			aCov := float64(matched) / float64(len(aTokens))
			s := 10.0*qCov + 8.0*aCov
			if s > score {
				score = s
			}
		}

		// Also score against official USDA description tokens.
		dTokens := significantTokens(cand.description)
		dSet := make(map[string]bool, len(dTokens))
		for _, dt := range dTokens {
			dSet[dt] = true
		}
		matchedDesc := 0
		for _, qt := range qTokens {
			if dSet[qt] {
				matchedDesc++
			}
		}
		if len(qTokens) > 0 && matchedDesc > 0 {
			ds := 14.0 * (float64(matchedDesc) / float64(len(qTokens)))
			if ds > score {
				score = ds
			}
		}

		// Alignment on raw vs cooked state.
		dCooked := hasCookedToken(dSet)
		dRaw := dSet["raw"]
		if score > 0 && score < 100 {
			if qCooked {
				if dRaw && !dCooked {
					score -= 10
				} else if dCooked {
					score += 3
				}
			} else if qRaw {
				if dRaw {
					score += 3
				} else if dCooked {
					score -= 10
				}
			}
		}

		if score > bestScore {
			bestScore = score
			best = cand
		}
	}

	// Require a strong match so arbitrary unknown dishes stay ai_fallback.
	if best == nil || math.IsNaN(bestScore) || bestScore < 13.5 {
		return nil
	}

	return &USDAFoodMatch{
		FdcID:       best.fdcID,
		Description: best.description,
		DataType:    "SR Legacy (offline)",
		Per100g:     best.per100g,
	}
}
