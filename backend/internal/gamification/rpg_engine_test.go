package gamification

import (
	"testing"
	"time"
)

func TestComputeDailyAP(t *testing.T) {
	targets := TargetsInput{
		KcalTarget:     2000,
		ProteinGTarget: 160,
		StepsTarget:    10000,
	}

	// Empty day -> guaranteed 1 PA base
	ap, bd, heal := ComputeDailyAP(DayData{}, targets)
	if ap != 1 || heal != 0 {
		t.Fatalf("empty day = (%d PA, %d heal), want (1, 0)", ap, heal)
	}
	if len(bd) != 6 {
		t.Fatalf("expected 6 breakdown sources, got %d", len(bd))
	}

	// Off-day -> 2 PA + 15 HP tavern heal
	ap, bd, heal = ComputeDailyAP(DayData{OffDaySkipMeals: true, OffDayLabel: "Vacances"}, targets)
	if ap != 2 || heal != 15 || len(bd) != 1 {
		t.Fatalf("off day = (%d PA, %d heal, %d bd), want (2, 15, 1)", ap, heal, len(bd))
	}

	// Partial macros (protein only) + steps + strength
	ap, _, _ = ComputeDailyAP(DayData{
		MealsCount:       3,
		ConsumedKcal:     2600,
		ConsumedProteinG: 155,
		Steps:            10500,
		StrengthWorkouts: 1,
	}, targets)
	// base 1 + steps 2 + partial macros 1 + strength 2 = 6
	if ap != 6 {
		t.Fatalf("partial day AP = %d, want 6", ap)
	}

	// Full perfect day -> 1 + 2 + 2 + 2 + 2 + 1 = 10 PA (capped at 10)
	sleep := 450
	ap, _, _ = ComputeDailyAP(DayData{
		MealsCount:       4,
		ConsumedKcal:     2000,
		ConsumedProteinG: 165,
		Steps:            12000,
		StrengthWorkouts: 1,
		CardioWorkouts:   1,
		SleepMinutes:     &sleep,
	}, targets)
	if ap != 10 {
		t.Fatalf("perfect day AP = %d, want 10", ap)
	}
}

func TestStatModifierAndSuccessPct(t *testing.T) {
	c := DefaultRPGCampaign("u1", "Eric")
	// Default starter item grants +1 STR
	p := Profile{STR: 61, END: 45, VIT: 45, REC: 45, INT: 45}
	// base STR: round((61-45)/8) = 2; +1 item = 3
	if got := StatModifier(p, &c, "STR"); got != 3 {
		t.Fatalf("StatModifier STR = %d, want 3", got)
	}

	// Scar penalty reduces modifier by 1
	c.Scars = append(c.Scars, RPGScar{Name: "Test scar", StatPenalty: "STR"})
	if got := StatModifier(p, &c, "STR"); got != 2 {
		t.Fatalf("StatModifier STR with scar = %d, want 2", got)
	}

	// Probability sanity check: natural 1 always fails, natural 20 always succeeds
	pct := EstimatedSuccessPct(100, 0)
	if pct != 5 {
		t.Fatalf("impossible DC pct = %d, want 5", pct)
	}
	pctEasy := EstimatedSuccessPct(1, 5)
	if pctEasy != 95 {
		t.Fatalf("trivial DC pct = %d, want 95", pctEasy)
	}
}

func TestResolveTurnActionCriticalSuccessComplicationAndRollover(t *testing.T) {
	p := Profile{STR: 50, END: 50, VIT: 50, REC: 50, INT: 50}

	// 1. Insufficient AP rejected
	c1 := DefaultRPGCampaign("u1", "Eric")
	turnLow := BuildDeterministicFallbackTurn(&c1, p, 2, nil, "2026-12-30", "2026-12-29")
	if err := ResolveTurnAction(&c1, p, &turnLow, "D", func() int { return 20 }); err != ErrRPGInsufficientAP {
		t.Fatalf("expected ErrRPGInsufficientAP, got %v", err)
	}

	// 2. Critical success heals scar, grants gold, faction rep, and loot item
	c2 := DefaultRPGCampaign("u1", "Eric")
	c2.HP = 70
	c2.Scars = []RPGScar{{Name: "Ferida vella", StatPenalty: "VIT"}}
	turnCrit := BuildDeterministicFallbackTurn(&c2, p, 6, nil, "2026-12-30", "2026-12-29")
	if err := ResolveTurnAction(&c2, p, &turnCrit, "D", func() int { return 20 }); err != nil {
		t.Fatalf("critical resolve failed: %v", err)
	}
	if turnCrit.Outcome == nil || *turnCrit.Outcome != RPGOutcomeCritical {
		t.Fatalf("outcome = %v, want critical", turnCrit.Outcome)
	}
	if c2.HP != 80 || c2.Gold != 43 || len(c2.Scars) != 0 || len(c2.Inventory) != 2 {
		t.Fatalf("unexpected campaign state after crit: hp=%d gold=%d scars=%d inv=%d",
			c2.HP, c2.Gold, len(c2.Scars), len(c2.Inventory))
	}
	// Double play rejected
	if err := ResolveTurnAction(&c2, p, &turnCrit, "A", func() int { return 15 }); err != ErrRPGTurnAlreadyPlayed {
		t.Fatalf("expected ErrRPGTurnAlreadyPlayed, got %v", err)
	}

	// 3. Complication at low HP rescues to 25 HP, adds scar, AND STILL advances chapter/scene
	c3 := DefaultRPGCampaign("u1", "Eric")
	c3.ChapterNumber = 4
	c3.SceneNumber = RPGChapterScenes // boss of final chapter
	c3.HP = 10
	turnBoss := BuildDeterministicFallbackTurn(&c3, p, 6, nil, "2026-12-30", "2026-12-29")
	if err := ResolveTurnAction(&c3, p, &turnBoss, "D", func() int { return 1 }); err != nil {
		t.Fatalf("complication resolve failed: %v", err)
	}
	if turnBoss.Outcome == nil || *turnBoss.Outcome != RPGOutcomeComplication {
		t.Fatalf("outcome = %v, want complication", turnBoss.Outcome)
	}
	if turnBoss.StateDeltas == nil || !turnBoss.StateDeltas.Rescued || !turnBoss.StateDeltas.ChapterCompleted || !turnBoss.StateDeltas.SagaCompleted {
		t.Fatalf("expected rescue + chapter + saga completion flags, got %+v", turnBoss.StateDeltas)
	}
	if c3.SagaNumber != 2 || c3.ChapterNumber != 1 || c3.SceneNumber != 1 || c3.HP != c3.MaxHP {
		t.Fatalf("unexpected saga rollover state: saga=%d ch=%d sc=%d hp=%d",
			c3.SagaNumber, c3.ChapterNumber, c3.SceneNumber, c3.HP)
	}
	if len(c3.Scars) != 1 {
		t.Fatalf("expected 1 scar after complication, got %d", len(c3.Scars))
	}
}

func TestBuildDeterministicFallbackTurnAllChaptersAndScenes(t *testing.T) {
	p := Profile{STR: 55, END: 55, VIT: 55, REC: 55, INT: 55}
	for ch := 1; ch <= RPGSagaChapters; ch++ {
		for sc := 1; sc <= RPGChapterScenes; sc++ {
			c := DefaultRPGCampaign("u1", "Eric")
			c.ChapterNumber = ch
			c.SceneNumber = sc
			turn := BuildDeterministicFallbackTurn(&c, p, 4, nil, "2026-12-30", "2026-12-29")
			if turn.Title == "" || turn.Narrative == "" || len(turn.Options) != 4 {
				t.Fatalf("invalid fallback turn for ch=%d sc=%d: %+v", ch, sc, turn)
			}
			if turn.Options[0].CostAP != 1 || turn.Options[3].CostAP != 6 {
				t.Fatalf("unexpected AP escalation for ch=%d sc=%d: %v", ch, sc, turn.Options)
			}
			if turn.Options[0].Locked || !turn.Options[3].Locked {
				t.Fatalf("expected option A unlocked and D locked at 4 PA for ch=%d sc=%d", ch, sc)
			}
		}
	}
}

func TestIsRPGTurnPrepDue(t *testing.T) {
	loc := time.UTC
	if IsRPGTurnPrepDue(time.Date(2026, 12, 31, 3, 59, 0, 0, loc)) {
		t.Fatal("expected 03:59 not to be due for nightly RPG prep")
	}
	if !IsRPGTurnPrepDue(time.Date(2026, 12, 31, 4, 0, 0, 0, loc)) {
		t.Fatal("expected 04:00 to be due for nightly RPG prep")
	}
	if !IsRPGTurnPrepDue(time.Date(2026, 12, 31, 9, 30, 0, 0, loc)) {
		t.Fatal("expected 09:30 to be due for nightly RPG prep")
	}
}
