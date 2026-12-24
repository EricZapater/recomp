package gamification

import "testing"

func hasEvent(events []DayEvent, suffix string) bool {
	for _, ev := range events {
		if ev.KeySuffix == suffix {
			return true
		}
	}
	return false
}

func TestLevelCurveAndRanks(t *testing.T) {
	l1 := LevelFromTotalXP(0)
	if l1.Level != 1 || l1.Rank != "Iniciat" || l1.NextLevelXP != 100 || l1.ProgressPct != 0 {
		t.Fatalf("unexpected level 1: %+v", l1)
	}

	l2 := LevelFromTotalXP(100)
	if l2.Level != 2 || l2.CurrentLevelXP != 0 || l2.NextLevelXP != 140 {
		t.Fatalf("unexpected level 2 at 100 XP: %+v", l2)
	}

	l3 := LevelFromTotalXP(240) // 100 + 140
	if l3.Level != 3 || l3.Rank != "Constant" {
		t.Fatalf("unexpected level 3 at 240 XP: %+v", l3)
	}

	if got := RankForLevel(25); got != "Mestre Recomp" {
		t.Fatalf("expected Mestre Recomp at level 25, got %s", got)
	}
}

func TestEvaluateDayHonestTrackingAndOvereat(t *testing.T) {
	targets := TargetsInput{KcalTarget: 2100, ProteinGTarget: 180, StepsTarget: 7500, StrengthSessionsTarget: 4}
	sleep := 455

	day := DayData{
		Date:               "2026-12-16",
		MealsCount:         3,
		ConsumedKcal:       2900, // >130% -> VIT -5
		ConsumedProteinG:   170,  // >=90% -> VIT +3
		StrengthWorkouts:   1,
		MaxSessionVolumeKG: 8200,
		PriorMaxVolumeKG:   7800,
		PlannedSessionType: "strength",
		Steps:              9800, // >= 1.25 * 7500 (9375)
		SleepMinutes:       &sleep,
		HasWeighIn:         true,
	}

	events := EvaluateDay(day, targets, true)

	// Honest tracking ALWAYS rewards INT even with high calorie surplus
	if !hasEvent(events, "honest_meals") {
		t.Fatalf("expected honest_meals INT reward even when overeating")
	}
	if !hasEvent(events, "kcal_over_high") {
		t.Fatalf("expected kcal_over_high VIT penalty")
	}
	if !hasEvent(events, "strength_done") || !hasEvent(events, "volume_pr") {
		t.Fatalf("expected strength_done and volume_pr events")
	}
	if !hasEvent(events, "steps_target") || !hasEvent(events, "steps_bonus") {
		t.Fatalf("expected steps_target and steps_bonus events")
	}
	if !hasEvent(events, "sleep_good") || !hasEvent(events, "sleep_optimal") {
		t.Fatalf("expected sleep_good and sleep_optimal events")
	}
	if !hasEvent(events, "hybrid_bonus") {
		t.Fatalf("expected hybrid_bonus +15%% XP event")
	}

	var totalINT, totalVIT int
	for _, ev := range events {
		totalINT += ev.INTDelta
		totalVIT += ev.VITDelta
	}
	if totalINT <= 0 {
		t.Fatalf("expected positive INT delta, got %d", totalINT)
	}
	if totalVIT != -2 { // -5 kcal_over_high + 3 protein_target
		t.Fatalf("expected VIT delta -2, got %d", totalVIT)
	}
}

func TestEvaluateDayFlexAndPausedModes(t *testing.T) {
	targets := TargetsInput{KcalTarget: 2100, ProteinGTarget: 180, StepsTarget: 7500}

	flexDay := DayData{
		Date:               "2026-12-16",
		MealsCount:         2,
		ConsumedKcal:       3100,
		ConsumedProteinG:   90, // <70%
		PlannedSessionType: "strength",
		Steps:              2000, // <60%
		IsFlexDay:          true,
	}
	flexEvents := EvaluateDay(flexDay, targets, false)
	if !hasEvent(flexEvents, "flex_protected") {
		t.Fatalf("expected flex_protected note on flex day")
	}
	for _, ev := range flexEvents {
		if ev.VITDelta < 0 || ev.STRDelta < 0 || ev.ENDDelta < 0 {
			t.Fatalf("did not expect negative stat delta on flex day, got %+v", ev)
		}
	}

	pausedDay := flexDay
	pausedDay.IsPaused = true
	if evs := EvaluateDay(pausedDay, targets, false); len(evs) != 0 {
		t.Fatalf("expected zero events when paused, got %+v", evs)
	}
}

func TestArchetypeBottleneckAndWeeklyMissionSelection(t *testing.T) {
	p := Profile{STR: 72, END: 44, VIT: 38, REC: 51, INT: 80}

	arch := ComputeArchetype(p)
	if arch.Code != "data_strategist" || arch.HybridBonus {
		t.Fatalf("unexpected archetype: %+v", arch)
	}

	bn := ComputeBottleneck(p)
	if bn.Stat != "vit" || bn.Score != 38 {
		t.Fatalf("expected vit bottleneck (38), got %+v", bn)
	}

	missions := SelectWeeklyMissions(p, 4)
	if len(missions) != 3 {
		t.Fatalf("expected 3 weekly missions, got %d", len(missions))
	}
	// Weakest stats are VIT (38), END (44), REC (51)
	if missions[0].Category != "vit" || missions[1].Category != "end" || missions[2].Category != "rec" {
		t.Fatalf("expected missions ordered by weakest stats [vit end rec], got [%s %s %s]",
			missions[0].Category, missions[1].Category, missions[2].Category)
	}

	hybrid := Profile{STR: 75, END: 71, VIT: 70, REC: 74, INT: 82}
	hArch := ComputeArchetype(hybrid)
	if hArch.Code != "hybrid_athlete" || !hArch.HybridBonus {
		t.Fatalf("expected hybrid_athlete with HybridBonus=true, got %+v", hArch)
	}
}

func TestStepsOnlyAndCardioModesInGamification(t *testing.T) {
	// Steps-only mode (strength=0, cardio=0): no strength mission, STR excluded from bottleneck & hybrid balance
	stepsOnly := Profile{STR: 20, END: 72, VIT: 75, REC: 71, INT: 78}
	if !IsHybridBalancedForTargets(stepsOnly, 0) {
		t.Fatalf("expected 4-stat hybrid balance when strengthGoal=0")
	}
	bn := ComputeBottleneckForTargets(stepsOnly, 0, 0)
	if bn.Stat == "str" {
		t.Fatalf("did not expect STR as bottleneck when strengthGoal=0, got %+v", bn)
	}
	missions := SelectWeeklyMissionsForTargets(stepsOnly, 0, 0)
	for _, m := range missions {
		if m.Code == "weekly_strength" {
			t.Fatalf("did not expect weekly_strength mission when strengthGoal=0")
		}
	}

	// Cardio target > 0 selects weekly_cardio for END when END is low
	cardioProf := Profile{STR: 70, END: 35, VIT: 65, REC: 60, INT: 80}
	cMissions := SelectWeeklyMissionsForTargets(cardioProf, 0, 3)
	foundCardio := false
	for _, m := range cMissions {
		if m.Code == "weekly_cardio" && m.TargetValue == 3 {
			foundCardio = true
		}
	}
	if !foundCardio {
		t.Fatalf("expected weekly_cardio mission with target 3, got %+v", cMissions)
	}
}

func TestEvaluateDayOffDayModes(t *testing.T) {
	targets := TargetsInput{KcalTarget: 2100, ProteinGTarget: 180, StepsTarget: 7500}
	shortSleep := 320

	// 1. Full off day with zero activity -> no penalties, neutral rest event
	restOff := DayData{
		Date:               "2026-12-25",
		PlannedSessionType: "strength",
		OffDaySkipMeals:    true,
		OffDaySkipWorkouts: true,
		OffDayLabel:        "Nadal",
	}
	restEvents := EvaluateDay(restOff, targets, false)
	if len(restEvents) != 1 || restEvents[0].KeySuffix != "off_day_rest" {
		t.Fatalf("expected single off_day_rest event, got %+v", restEvents)
	}
	for _, ev := range restEvents {
		if ev.INTDelta < 0 || ev.VITDelta < 0 || ev.STRDelta < 0 || ev.ENDDelta < 0 || ev.RECDelta < 0 {
			t.Fatalf("did not expect any negative delta on off day, got %+v", ev)
		}
	}

	// 2. Full off day with overeat, low protein, and short sleep -> zero penalties + extra meal bonus
	mealOff := DayData{
		Date:               "2026-12-24",
		MealsCount:         3,
		ConsumedKcal:       3200,
		ConsumedProteinG:   80,
		SleepMinutes:       &shortSleep,
		PlannedSessionType: "strength",
		OffDaySkipMeals:    true,
		OffDaySkipWorkouts: true,
		OffDayLabel:        "Nit de Nadal",
	}
	mealEvents := EvaluateDay(mealOff, targets, false)
	if !hasEvent(mealEvents, "honest_meals") || !hasEvent(mealEvents, "off_day_meals_extra") {
		t.Fatalf("expected honest_meals and off_day_meals_extra, got %+v", mealEvents)
	}
	for _, ev := range mealEvents {
		if ev.INTDelta < 0 || ev.VITDelta < 0 || ev.STRDelta < 0 || ev.ENDDelta < 0 || ev.RECDelta < 0 {
			t.Fatalf("did not expect negative delta on full off day, got %+v", ev)
		}
	}

	// 3. Off day with strength workout -> normal strength reward + off_day_workout_extra
	wkOff := DayData{
		Date:               "2026-12-31",
		StrengthWorkouts:   1,
		OffDaySkipMeals:    false,
		OffDaySkipWorkouts: true,
		OffDayLabel:        "Cap d'Any",
	}
	wkEvents := EvaluateDay(wkOff, targets, false)
	if !hasEvent(wkEvents, "strength_done") || !hasEvent(wkEvents, "off_day_workout_extra") {
		t.Fatalf("expected strength_done and off_day_workout_extra, got %+v", wkEvents)
	}
	var extra EventCheck
	for _, ev := range wkEvents {
		if ev.KeySuffix == "off_day_workout_extra" {
			extra = EventCheck{ev.XPDelta, ev.RCDelta, ev.STRDelta}
		}
	}
	if extra.xp != 25 || extra.rc != 10 || extra.str != 2 {
		t.Fatalf("unexpected workout extra bonus: %+v", extra)
	}

	// 4. Partial off day (meals skipped, workouts NOT skipped) -> suppresses meal penalties, keeps strength_missed
	partialOff := DayData{
		Date:               "2026-12-26",
		MealsCount:         2,
		ConsumedKcal:       3100,
		ConsumedProteinG:   70,
		PlannedSessionType: "strength",
		OffDaySkipMeals:    true,
		OffDaySkipWorkouts: false,
	}
	partialEvents := EvaluateDay(partialOff, targets, false)
	if hasEvent(partialEvents, "kcal_over_high") || hasEvent(partialEvents, "protein_low") {
		t.Fatalf("did not expect meal penalties on meals-off day, got %+v", partialEvents)
	}
	if !hasEvent(partialEvents, "strength_missed") {
		t.Fatalf("expected strength_missed when only meals are skipped, got %+v", partialEvents)
	}
}

type EventCheck struct{ xp, rc, str int }
