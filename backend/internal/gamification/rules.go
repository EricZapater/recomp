package gamification

import (
	"fmt"
	"math"
	"sort"
	"strings"
)

// XPRequiredForNextLevel returns the XP needed to advance from `level` to `level + 1`.
func XPRequiredForNextLevel(level int) int {
	if level < 1 {
		level = 1
	}
	return 100 + (level-1)*40
}

// RankForLevel returns the Catalan RPG title for a given level.
func RankForLevel(level int) string {
	switch {
	case level >= 25:
		return "Mestre Recomp"
	case level >= 15:
		return "Híbrid"
	case level >= 10:
		return "Atleta"
	case level >= 6:
		return "Disciplinat"
	case level >= 3:
		return "Constant"
	default:
		return "Iniciat"
	}
}

// LevelFromTotalXP computes level and XP bar progress from cumulative XP.
func LevelFromTotalXP(totalXP int) LevelProgress {
	if totalXP < 0 {
		totalXP = 0
	}
	level := 1
	rem := totalXP
	for {
		req := XPRequiredForNextLevel(level)
		if rem < req {
			pct := 0
			if req > 0 {
				pct = int(math.Round((float64(rem) / float64(req)) * 100))
			}
			if pct > 100 {
				pct = 100
			}
			return LevelProgress{
				Level:          level,
				Rank:           RankForLevel(level),
				CurrentLevelXP: rem,
				NextLevelXP:    req,
				ProgressPct:    pct,
				TotalXP:        totalXP,
			}
		}
		rem -= req
		level++
	}
}

// ClampStat keeps an RPG attribute strictly within [0, 100].
func ClampStat(v int) int {
	if v < 0 {
		return 0
	}
	if v > 100 {
		return 100
	}
	return v
}

// IsHybridBalanced reports whether all 5 attributes are >= 60, unlocking the +15% XP bonus.
func IsHybridBalanced(p Profile) bool {
	return IsHybridBalancedForTargets(p, 4)
}

// IsHybridBalancedForTargets adapts balance checks when strength sessions target is 0 (e.g. steps/cardio-only).
func IsHybridBalancedForTargets(p Profile, strengthGoal int) bool {
	if strengthGoal <= 0 {
		return p.END >= 60 && p.VIT >= 60 && p.REC >= 60 && p.INT >= 60
	}
	return p.STR >= 60 && p.END >= 60 && p.VIT >= 60 && p.REC >= 60 && p.INT >= 60
}

// ComputeArchetype derives the live RPG archetype from the user's 5 attributes.
func ComputeArchetype(p Profile) ArchetypeInfo {
	return ComputeArchetypeForTargets(p, 4)
}

// ComputeArchetypeForTargets derives the live RPG archetype accounting for active training pillars.
func ComputeArchetypeForTargets(p Profile, strengthGoal int) ArchetypeInfo {
	hybrid := IsHybridBalancedForTargets(p, strengthGoal)
	allHigh := p.END >= 70 && p.VIT >= 70 && p.REC >= 70 && p.INT >= 70 && (strengthGoal <= 0 || p.STR >= 70)
	if allHigh {
		return ArchetypeInfo{
			Code:        "hybrid_athlete",
			Name:        "Atleta Híbrid",
			Description: "Domines resistència, nutrició, descans i registre amb equilibri complet (+15% XP).",
			HybridBonus: true,
		}
	}

	vals := []struct {
		code  string
		score int
	}{
		{"end", p.END},
		{"vit", p.VIT},
		{"rec", p.REC},
		{"int", p.INT},
	}
	if strengthGoal > 0 {
		vals = append([]struct {
			code  string
			score int
		}{{"str", p.STR}}, vals...)
	}

	minScore, maxScore, sum := vals[0].score, vals[0].score, 0
	bestCode := vals[0].code
	for _, item := range vals {
		sum += item.score
		if item.score < minScore {
			minScore = item.score
		}
		if item.score > maxScore {
			maxScore = item.score
			bestCode = item.code
		}
	}
	avg := float64(sum) / float64(len(vals))
	if maxScore-minScore <= 10 && avg >= 55 {
		return ArchetypeInfo{
			Code:        "balanced",
			Name:        "Equilibrat",
			Description: "Progresses de manera homogènia en totes les dimensions sense descuidar cap pilar.",
			HybridBonus: hybrid,
		}
	}

	switch bestCode {
	case "str":
		return ArchetypeInfo{
			Code:        "iron_titan",
			Name:        "Tità de Ferro",
			Description: "La constància amb les càrregues al gimnàs és el teu punt fort principal.",
			HybridBonus: hybrid,
		}
	case "end":
		return ArchetypeInfo{
			Code:        "trail_runner",
			Name:        "Corredor de Fons",
			Description: "Brilles en NEAT diari, passos i treball cardiovascular.",
			HybridBonus: hybrid,
		}
	case "vit":
		return ArchetypeInfo{
			Code:        "nutrition_metronome",
			Name:        "Metrònom Nutricional",
			Description: "Claves calories i proteïna amb una precisió exemplar.",
			HybridBonus: hybrid,
		}
	case "rec":
		return ArchetypeInfo{
			Code:        "rest_master",
			Name:        "Mestre del Descans",
			Description: "Prioritzes el son i la recuperació per rendir al màxim.",
			HybridBonus: hybrid,
		}
	default:
		return ArchetypeInfo{
			Code:        "data_strategist",
			Name:        "Estratega de Dades",
			Description: "El teu registre honest i constant et dona control real del procés.",
			HybridBonus: hybrid,
		}
	}
}

// ComputeBottleneck identifies the lowest attribute and suggests how to improve it.
func ComputeBottleneck(p Profile) BottleneckInfo {
	return ComputeBottleneckForTargets(p, 4, 0)
}

// ComputeBottleneckForTargets identifies the lowest active attribute given strength and cardio targets.
func ComputeBottleneckForTargets(p Profile, strengthGoal, cardioGoal int) BottleneckInfo {
	endHint := "Assoleix l'objectiu diari de passos NEAT."
	if cardioGoal > 0 {
		endHint = fmt.Sprintf("Assoleix l'objectiu diari de passos i completa les %d sessions de cardio setmanals (córrer, bici, piscina...).", cardioGoal)
	}
	candidates := []BottleneckInfo{
		{
			Stat:  "end",
			Label: "Resistència (END)",
			Score: p.END,
			Hint:  endHint,
		},
		{
			Stat:  "vit",
			Label: "Forma / Disciplina (VIT)",
			Score: p.VIT,
			Hint:  "Quadra les calories dins ±10% i garanteix almenys el 90% de l'objectiu de proteïna.",
		},
		{
			Stat:  "rec",
			Label: "Recuperació (REC)",
			Score: p.REC,
			Hint:  "Apunta a dormir ≥7 hores per nit i aprofita els dies de descans actiu.",
		},
		{
			Stat:  "int",
			Label: "Intel·ligència (INT)",
			Score: p.INT,
			Hint:  "Registra tots els àpats (encara que no siguin perfectes) i mantén els pesatges al dia.",
		},
	}
	if strengthGoal > 0 {
		candidates = append([]BottleneckInfo{{
			Stat:  "str",
			Label: "Força (STR)",
			Score: p.STR,
			Hint:  "Completa les sessions de força planificades a la setmana i cerca progressió de volum o càrrega.",
		}}, candidates...)
	}

	lowest := candidates[0]
	for _, c := range candidates[1:] {
		if c.Score < lowest.Score {
			lowest = c
		}
	}
	return lowest
}

// EvaluateDay computes deterministic RPG events for one day based on real logged data.
func EvaluateDay(day DayData, targets TargetsInput, isHybridBonus bool) []DayEvent {
	if day.IsPaused {
		return nil
	}

	kcalTarget := targets.KcalTarget
	if kcalTarget <= 0 {
		kcalTarget = 2100
	}
	protTarget := targets.ProteinGTarget
	if protTarget <= 0 {
		protTarget = 180
	}
	stepsTarget := targets.StepsTarget
	if stepsTarget <= 0 {
		stepsTarget = 7500
	}

	var events []DayEvent

	// --- INT: Honest tracking ---
	if day.MealsCount > 0 {
		events = append(events, DayEvent{
			KeySuffix:   "honest_meals",
			Category:    "int",
			Title:       "Registre honest d'àpats",
			Description: fmt.Sprintf("%d àpat(s) registrats independentment dels macros.", day.MealsCount),
			XPDelta:     20,
			RCDelta:     5,
			INTDelta:    4,
		})
	}
	if day.HasWeighIn {
		events = append(events, DayEvent{
			KeySuffix:   "weigh_in",
			Category:    "int",
			Title:       "Pesatge registrat",
			Description: "Dada corporal afegida per a la tendència real.",
			XPDelta:     15,
			RCDelta:     5,
			INTDelta:    3,
		})
	}
	if day.HasVisualLog {
		events = append(events, DayEvent{
			KeySuffix:   "visual_check",
			Category:    "int",
			Title:       "Control visual i cintura",
			Description: "Seguiment fotogràfic / perímetre completat.",
			XPDelta:     30,
			RCDelta:     15,
			INTDelta:    6,
		})
	}
	if day.HasCoachChat {
		events = append(events, DayEvent{
			KeySuffix:   "coach_chat",
			Category:    "int",
			Title:       "Consulta amb el Coach",
			Description: "Revisió tàctica del dia al xat.",
			XPDelta:     5,
			INTDelta:    1,
		})
	}
	if day.MealsCount == 0 && day.StrengthWorkouts == 0 && day.CardioWorkouts == 0 && !day.HasWeighIn && !day.IsFlexDay && !day.IsOffDay() {
		events = append(events, DayEvent{
			KeySuffix:   "no_tracking",
			Category:    "int",
			Title:       "Dia en blanc sense registre",
			Description: "No s'ha registrat cap àpat, entrenament ni pesatge.",
			INTDelta:    -3,
		})
	}

	offLabelSuffix := ""
	if strings.TrimSpace(day.OffDayLabel) != "" {
		offLabelSuffix = fmt.Sprintf(" (%s)", strings.TrimSpace(day.OffDayLabel))
	}

	// --- VIT: Nutrition quality (only if meals were logged) ---
	if day.MealsCount > 0 {
		if day.OffDaySkipMeals {
			events = append(events, DayEvent{
				KeySuffix:   "off_day_meals_extra",
				Category:    "int",
				Title:       "Extra en dia lliure (àpats)",
				Description: fmt.Sprintf("Has registrat %d àpat(s) tot i ser dia lliure%s.", day.MealsCount, offLabelSuffix),
				XPDelta:     15,
				RCDelta:     5,
				INTDelta:    2,
			})
		}
		kcalRatio := float64(day.ConsumedKcal) / float64(kcalTarget)
		protRatio := day.ConsumedProteinG / float64(protTarget)
		kcalInTarget := kcalRatio >= 0.90 && kcalRatio <= 1.10
		protInTarget := protRatio >= 0.90

		if kcalInTarget {
			events = append(events, DayEvent{
				KeySuffix:   "kcal_target",
				Category:    "vit",
				Title:       "Calories en rang (±10%)",
				Description: fmt.Sprintf("%d / %d kcal.", day.ConsumedKcal, kcalTarget),
				XPDelta:     25,
				RCDelta:     5,
				VITDelta:    4,
			})
		} else if kcalRatio > 1.30 {
			if day.OffDaySkipMeals {
				// Off day: no nutrition penalty
			} else if day.IsFlexDay {
				events = append(events, DayEvent{
					KeySuffix:   "flex_protected",
					Category:    "vit",
					Title:       "Dia Flexible protegit",
					Description: fmt.Sprintf("Superàvit (%d / %d kcal) sense penalització de Forma.", day.ConsumedKcal, kcalTarget),
				})
			} else {
				events = append(events, DayEvent{
					KeySuffix:   "kcal_over_high",
					Category:    "vit",
					Title:       "Excés calòric alt (>30%)",
					Description: fmt.Sprintf("%d / %d kcal.", day.ConsumedKcal, kcalTarget),
					VITDelta:    -5,
				})
			}
		} else if kcalRatio > 1.15 {
			if day.OffDaySkipMeals {
				// Off day: no nutrition penalty
			} else if day.IsFlexDay {
				events = append(events, DayEvent{
					KeySuffix:   "flex_protected",
					Category:    "vit",
					Title:       "Dia Flexible protegit",
					Description: fmt.Sprintf("Excés moderat (%d / %d kcal) sense penalització.", day.ConsumedKcal, kcalTarget),
				})
			} else {
				events = append(events, DayEvent{
					KeySuffix:   "kcal_over",
					Category:    "vit",
					Title:       "Excés calòric (>15%)",
					Description: fmt.Sprintf("%d / %d kcal.", day.ConsumedKcal, kcalTarget),
					VITDelta:    -3,
				})
			}
		} else if kcalRatio < 0.70 && !day.OffDaySkipMeals {
			events = append(events, DayEvent{
				KeySuffix:   "kcal_too_low",
				Category:    "vit",
				Title:       "Ingesta massa baixa (<70%)",
				Description: fmt.Sprintf("%d / %d kcal (dèficit excessiu o registre incomplet).", day.ConsumedKcal, kcalTarget),
				VITDelta:    -2,
			})
		}

		if protInTarget {
			events = append(events, DayEvent{
				KeySuffix:   "protein_target",
				Category:    "vit",
				Title:       "Proteïna assolida (≥90%)",
				Description: fmt.Sprintf("%.1fg / %dg.", day.ConsumedProteinG, protTarget),
				XPDelta:     20,
				RCDelta:     5,
				VITDelta:    3,
			})
		} else if protRatio < 0.70 && !day.IsFlexDay && !day.OffDaySkipMeals {
			events = append(events, DayEvent{
				KeySuffix:   "protein_low",
				Category:    "vit",
				Title:       "Proteïna baixa (<70%)",
				Description: fmt.Sprintf("%.1fg / %dg.", day.ConsumedProteinG, protTarget),
				VITDelta:    -2,
			})
		}

		if kcalInTarget && protInTarget {
			events = append(events, DayEvent{
				KeySuffix:   "macro_combo",
				Category:    "vit",
				Title:       "Combo calories + proteïna",
				Description: "Doble objectiu nutricional complert en un mateix dia.",
				XPDelta:     15,
				RCDelta:     5,
				VITDelta:    2,
			})
		}
	}

	// --- STR: Strength ---
	if day.StrengthWorkouts > 0 {
		events = append(events, DayEvent{
			KeySuffix:   "strength_done",
			Category:    "str",
			Title:       "Sessió de força completada",
			Description: fmt.Sprintf("%d sessió(ns) de força registrada(es).", day.StrengthWorkouts),
			XPDelta:     35,
			RCDelta:     10,
			STRDelta:    4,
		})
		if day.MaxSessionVolumeKG > 0 && day.PriorMaxVolumeKG > 0 && day.MaxSessionVolumeKG > day.PriorMaxVolumeKG {
			events = append(events, DayEvent{
				KeySuffix:   "volume_pr",
				Category:    "str",
				Title:       "Rècord de volum en força",
				Description: fmt.Sprintf("%.0f kg (supera l'anterior rècord de %.0f kg).", day.MaxSessionVolumeKG, day.PriorMaxVolumeKG),
				XPDelta:     25,
				RCDelta:     10,
				STRDelta:    3,
			})
		}
	} else if day.PlannedSessionType == "strength" && !day.IsFlexDay && !day.OffDaySkipWorkouts {
		events = append(events, DayEvent{
			KeySuffix:   "strength_missed",
			Category:    "str",
			Title:       "Sessió de força pendent",
			Description: "Tocava entrenament de força segons la rutina planificada.",
			STRDelta:    -2,
		})
	}

	// --- END: NEAT & Cardio ---
	if day.Steps > 0 {
		if day.Steps >= stepsTarget {
			events = append(events, DayEvent{
				KeySuffix:   "steps_target",
				Category:    "end",
				Title:       "Objectiu de passos assolit",
				Description: fmt.Sprintf("%d / %d passos NEAT.", day.Steps, stepsTarget),
				XPDelta:     20,
				RCDelta:     5,
				ENDDelta:    3,
			})
			bonusThreshold := int(math.Round(float64(stepsTarget) * 1.25))
			if day.Steps >= bonusThreshold {
				events = append(events, DayEvent{
					KeySuffix:   "steps_bonus",
					Category:    "end",
					Title:       "Extra de passos (+25%)",
					Description: fmt.Sprintf("%d passos (≥ %d).", day.Steps, bonusThreshold),
					XPDelta:     10,
					ENDDelta:    1,
				})
			}
		} else if day.Steps < int(math.Round(float64(stepsTarget)*0.60)) && !day.IsFlexDay && !day.OffDaySkipWorkouts {
			events = append(events, DayEvent{
				KeySuffix:   "steps_low",
				Category:    "end",
				Title:       "Passos baixos (<60%)",
				Description: fmt.Sprintf("%d / %d passos.", day.Steps, stepsTarget),
				ENDDelta:    -2,
			})
		}
	}

	if day.CardioWorkouts > 0 {
		events = append(events, DayEvent{
			KeySuffix:   "cardio_done",
			Category:    "end",
			Title:       "Sessió cardiovascular completada",
			Description: fmt.Sprintf("%d activitat(s) de cardio sincronitzada(es).", day.CardioWorkouts),
			XPDelta:     30,
			RCDelta:     10,
			ENDDelta:    4,
		})
	} else if day.PlannedSessionType == "cardio" && !day.IsFlexDay && !day.OffDaySkipWorkouts {
		events = append(events, DayEvent{
			KeySuffix:   "cardio_missed",
			Category:    "end",
			Title:       "Cardio planificat pendent",
			Description: "Tocava sessió de cardio segons la rutina.",
			ENDDelta:    -2,
		})
	}

	if day.OffDaySkipWorkouts && (day.StrengthWorkouts > 0 || day.CardioWorkouts > 0) {
		cat := "end"
		strBonus := 0
		endBonus := 0
		if day.StrengthWorkouts > 0 {
			cat = "str"
			strBonus = 2
		}
		if day.CardioWorkouts > 0 {
			endBonus = 2
		}
		events = append(events, DayEvent{
			KeySuffix:   "off_day_workout_extra",
			Category:    cat,
			Title:       "Extra en dia lliure (entrenament)",
			Description: fmt.Sprintf("Entrenament completat en un dia lliure%s — puntuació extra!", offLabelSuffix),
			XPDelta:     25,
			RCDelta:     10,
			STRDelta:    strBonus,
			ENDDelta:    endBonus,
		})
	}

	// --- REC: Sleep & Active Rest ---
	if day.SleepMinutes != nil && *day.SleepMinutes > 0 {
		sm := *day.SleepMinutes
		hrs := sm / 60
		mins := sm % 60
		if sm >= 420 {
			events = append(events, DayEvent{
				KeySuffix:   "sleep_good",
				Category:    "rec",
				Title:       "Son reparador (≥7h)",
				Description: fmt.Sprintf("%dh %02dm registrats a Garmin.", hrs, mins),
				XPDelta:     15,
				RCDelta:     5,
				RECDelta:    3,
			})
			if sm >= 450 {
				events = append(events, DayEvent{
					KeySuffix:   "sleep_optimal",
					Category:    "rec",
					Title:       "Bonus de descans (≥7h30)",
					Description: fmt.Sprintf("%dh %02dm de son òptim.", hrs, mins),
					XPDelta:     5,
					RECDelta:    1,
				})
			}
		} else if sm < 300 && !day.IsOffDay() {
			events = append(events, DayEvent{
				KeySuffix:   "sleep_very_low",
				Category:    "rec",
				Title:       "Dèficit sever de son (<5h)",
				Description: fmt.Sprintf("%dh %02dm registrats.", hrs, mins),
				RECDelta:    -4,
			})
		} else if sm < 360 && !day.IsOffDay() {
			events = append(events, DayEvent{
				KeySuffix:   "sleep_low",
				Category:    "rec",
				Title:       "Son curt (<6h)",
				Description: fmt.Sprintf("%dh %02dm registrats.", hrs, mins),
				RECDelta:    -2,
			})
		}
	}

	if day.PlannedSessionType == "rest" &&
		(day.SleepMinutes == nil || *day.SleepMinutes >= 420) &&
		day.Steps >= int(math.Round(float64(stepsTarget)*0.80)) {
		events = append(events, DayEvent{
			KeySuffix:   "active_rest",
			Category:    "rec",
			Title:       "Descans actiu respectat",
			Description: "Bon descans i activitat suau en dia sense força.",
			XPDelta:     10,
			RECDelta:    2,
		})
	}

	// --- Hybrid Balance XP Bonus (+15%) ---
	if isHybridBonus {
		posXP := 0
		for _, ev := range events {
			if ev.XPDelta > 0 {
				posXP += ev.XPDelta
			}
		}
		if posXP > 0 {
			bonusXP := int(math.Round(float64(posXP) * 0.15))
			if bonusXP < 1 {
				bonusXP = 1
			}
			events = append(events, DayEvent{
				KeySuffix:   "hybrid_bonus",
				Category:    "system",
				Title:       "Bonus Atleta Híbrid (+15% XP)",
				Description: "Tots 5 atributs ≥ 60.",
				XPDelta:     bonusXP,
			})
		}
	}

	if day.IsOffDay() && len(events) == 0 {
		title := "Dia lliure"
		if strings.TrimSpace(day.OffDayLabel) != "" {
			title = "Dia lliure: " + strings.TrimSpace(day.OffDayLabel)
		}
		events = append(events, DayEvent{
			KeySuffix:   "off_day_rest",
			Category:    "system",
			Title:       title,
			Description: "Sense obligació de report ni penalitzacions. Tot el que facis compta com a extra.",
		})
	}

	return events
}

// AchievementCatalog returns all 10 permanent trophies available in Recomp.
func AchievementCatalog() []AchievementDef {
	return []AchievementDef{
		{
			Code:        "first_meal_logged",
			Category:    "int",
			Title:       "Primer Registre Honest",
			Description: "Registra el teu primer àpat a Recomp.",
			Icon:        "utensils",
			RewardXP:    40,
			RewardRC:    15,
		},
		{
			Code:        "honest_streak_7",
			Category:    "int",
			Title:       "7 Dies d'Honestedat",
			Description: "Mantén una ratxa de 7 dies seguits registrant dades.",
			Icon:        "flame",
			RewardXP:    120,
			RewardRC:    40,
		},
		{
			Code:        "honest_streak_30",
			Category:    "int",
			Title:       "Mestre de la Constància",
			Description: "Arriba a una ratxa de 30 dies de registre.",
			Icon:        "crown",
			RewardXP:    350,
			RewardRC:    120,
		},
		{
			Code:        "first_strength_week",
			Category:    "str",
			Title:       "Setmana de Ferro",
			Description: "Completa l'objectiu setmanal de sessions de força.",
			Icon:        "dumbbell",
			RewardXP:    150,
			RewardRC:    50,
		},
		{
			Code:        "first_cardio_week",
			Category:    "end",
			Title:       "Motor Aeròbic",
			Description: "Completa l'objectiu setmanal de sessions de cardio.",
			Icon:        "activity",
			RewardXP:    150,
			RewardRC:    50,
		},
		{
			Code:        "steps_10k_day",
			Category:    "end",
			Title:       "Passos de 10K",
			Description: "Supera els 10.000 passos en un sol dia.",
			Icon:        "footprints",
			RewardXP:    100,
			RewardRC:    30,
		},
		{
			Code:        "protein_master_5",
			Category:    "vit",
			Title:       "Muralla Proteica",
			Description: "Assoleix el ≥90% de l'objectiu de proteïna durant 5 dies.",
			Icon:        "shield",
			RewardXP:    130,
			RewardRC:    40,
		},
		{
			Code:        "sleep_elite_5",
			Category:    "rec",
			Title:       "Recuperació Elit",
			Description: "Dorm 7 hores o més durant 5 nits seguides.",
			Icon:        "moon",
			RewardXP:    140,
			RewardRC:    45,
		},
		{
			Code:        "volume_10t",
			Category:    "str",
			Title:       "10 Tones Mogudes",
			Description: "Mou 10.000 kg o més en una mateixa sessió d'Hevy.",
			Icon:        "trophy",
			RewardXP:    180,
			RewardRC:    60,
		},
		{
			Code:        "weight_minus_3",
			Category:    "vit",
			Title:       "Primeres 3 Unitats",
			Description: "Redueix almenys 3 kg respecte al teu pes inicial.",
			Icon:        "trending-down",
			RewardXP:    250,
			RewardRC:    80,
		},
		{
			Code:        "hybrid_balance",
			Category:    "system",
			Title:       "Atleta Híbrid",
			Description: "Mantén tots 5 atributs RPG a 60 punts o més alhora.",
			Icon:        "sparkles",
			RewardXP:    220,
			RewardRC:    75,
		},
	}
}

// MissionTemplate defines a weekly mission blueprint tied to one RPG attribute.
type MissionTemplate struct {
	Code        string
	Category    string
	Title       string
	Description string
	TargetValue int
	RewardXP    int
	RewardRC    int
	StatBonus   int
}

// SelectWeeklyMissions chooses 3 weekly missions prioritized by the user's lowest attributes.
func SelectWeeklyMissions(p Profile, strengthGoal int) []MissionTemplate {
	return SelectWeeklyMissionsForTargets(p, strengthGoal, 0)
}

// SelectWeeklyMissionsForTargets chooses up to 3 weekly missions respecting strength=0 / cardio>0 targets.
func SelectWeeklyMissionsForTargets(p Profile, strengthGoal, cardioGoal int) []MissionTemplate {
	type missionCand struct {
		score    int
		template MissionTemplate
	}
	var candidates []missionCand

	if strengthGoal > 0 {
		candidates = append(candidates, missionCand{
			score: p.STR,
			template: MissionTemplate{
				Code:        "weekly_strength",
				Category:    "str",
				Title:       fmt.Sprintf("Setmana de Ferro (%d sessions)", strengthGoal),
				Description: fmt.Sprintf("Completa %d sessions de força aquesta setmana.", strengthGoal),
				TargetValue: strengthGoal,
				RewardXP:    200,
				RewardRC:    50,
				StatBonus:   5,
			},
		})
	}

	candidates = append(candidates, missionCand{
		score: p.VIT,
		template: MissionTemplate{
			Code:        "weekly_protein",
			Category:    "vit",
			Title:       "Proteïna blindada (5 dies)",
			Description: "Arriba al ≥90% del teu objectiu de proteïna 5 dies de la setmana.",
			TargetValue: 5,
			RewardXP:    150,
			RewardRC:    40,
			StatBonus:   5,
		},
	})

	if cardioGoal > 0 {
		candidates = append(candidates, missionCand{
			score: p.END,
			template: MissionTemplate{
				Code:        "weekly_cardio",
				Category:    "end",
				Title:       fmt.Sprintf("Motor Cardio (%d sessions)", cardioGoal),
				Description: fmt.Sprintf("Completa %d sessions de cardio (córrer, bici, piscina...) aquesta setmana.", cardioGoal),
				TargetValue: cardioGoal,
				RewardXP:    180,
				RewardRC:    45,
				StatBonus:   5,
			},
		})
	} else {
		candidates = append(candidates, missionCand{
			score: p.END,
			template: MissionTemplate{
				Code:        "weekly_steps",
				Category:    "end",
				Title:       "Motor NEAT actiu (5 dies)",
				Description: "Assoleix el teu objectiu diari de passos 5 dies aquesta setmana.",
				TargetValue: 5,
				RewardXP:    140,
				RewardRC:    35,
				StatBonus:   5,
			},
		})
	}

	candidates = append(candidates,
		missionCand{
			score: p.REC,
			template: MissionTemplate{
				Code:        "weekly_sleep",
				Category:    "rec",
				Title:       "Bateries al 100% (4 nits)",
				Description: "Dorm 7 hores o més almenys 4 nits aquesta setmana.",
				TargetValue: 4,
				RewardXP:    120,
				RewardRC:    30,
				StatBonus:   5,
			},
		},
		missionCand{
			score: p.INT,
			template: MissionTemplate{
				Code:        "weekly_honest_log",
				Category:    "int",
				Title:       "Registre total (6 dies)",
				Description: "Registra els teus àpats almenys 6 dies aquesta setmana.",
				TargetValue: 6,
				RewardXP:    130,
				RewardRC:    35,
				StatBonus:   5,
			},
		},
	)

	sort.SliceStable(candidates, func(i, j int) bool {
		return candidates[i].score < candidates[j].score
	})

	selected := make([]MissionTemplate, 0, 3)
	for i := 0; i < 3 && i < len(candidates); i++ {
		selected = append(selected, candidates[i].template)
	}
	return selected
}
